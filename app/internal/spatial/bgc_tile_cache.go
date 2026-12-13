package spatial

import (
	"container/list"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/boostao/vpro/app/internal/sqlutil"
)

const (
	// DefaultBGCTileServerURL is the live BC Ministry of Forests BEC v13 vector tile template.
	DefaultBGCTileServerURL = "https://tileserver.thebeczone.ca/data/BC_BGC_v13_26/{z}/{x}/{y}.pbf"

	// BGCTileServerURLEnvVar overrides the live BGC vector tile URL template when set.
	BGCTileServerURLEnvVar = "VPRO_BGC_TILESERVER_URL"

	// BGCTileCacheFileName is the local SQLite MBTiles cache filename under <dataDir>/maps/.
	BGCTileCacheFileName = "bgc-v13-26-cache.sqlite"

	// BGCTileVectorLayerName is the MVT layer name served by tileserver.thebeczone.ca.
	BGCTileVectorLayerName = "BC_BGC_v13_26"

	// BGCTileMinZoom is the minimum zoom level available from BC_BGC_v13_26.
	BGCTileMinZoom = 5

	// BGCTileMaxZoom is the maximum zoom cached locally; MapLibre overzooms smoothly beyond z14.
	BGCTileMaxZoom = 14

	// BGCTilePreCacheOverviewMinZoom and MaxZoom bound the provincial BC overview preset.
	BGCTilePreCacheOverviewMinZoom = 5
	BGCTilePreCacheOverviewMaxZoom = 9

	// BGCTilePreCacheAreaMaxZoom caps fieldwork AOI pre-caching zoom depth.
	BGCTilePreCacheAreaMaxZoom = 12

	// BGCTilePreCacheMaxTiles enforces a polite safety ceiling on batch pre-cache operations.
	BGCTilePreCacheMaxTiles = 2500

	// BGCTilePreCacheWorkers bounds concurrent upstream tile fetches during pre-caching.
	BGCTilePreCacheWorkers = 4

	// BGCTileFetchTimeout caps each upstream vector tile HTTP request.
	BGCTileFetchTimeout = 10 * time.Second

	// BGCTileMaxBodyBytes caps any single vector tile payload at 4 MiB.
	BGCTileMaxBodyBytes = 4 * 1024 * 1024

	// BGCTileEmptyTTL controls how long cached empty (204/404) tiles are reused before re-checking.
	BGCTileEmptyTTL = 7 * 24 * time.Hour

	// BGCTileCacheMaxEntries caps total rows in bgc-v13-26-cache.sqlite before oldest high-zoom tiles are evicted.
	BGCTileCacheMaxEntries = 25000

	// BGCTileHotCacheMaxEntries caps in-memory LRU tile entries sitting in front of SQLite.
	BGCTileHotCacheMaxEntries = 1024

	// BGCTileHotCacheMaxBytes caps total in-memory tile payload bytes in the LRU cache (32 MiB).
	BGCTileHotCacheMaxBytes = 32 * 1024 * 1024

	bgcTileCachePruneInterval = 64
	bgcTileCacheUserAgent     = "VPro/2.0 (BC Ministry of Forests BEC Tile Cache)"
	bgcTileCacheMaxRedirects  = 5
	bgcTileCacheMaxRetries    = 2
	bgcTileCacheRetryDelay    = 120 * time.Millisecond
)

// BCProvincialBounds holds the verified geographic bounding box [minLon, minLat, maxLon, maxLat] for BC_BGC_v13_26.
var BCProvincialBounds = [4]float64{-139.061302, 48.296809, -114.054151, 60.001928}

// ErrInvalidBGCTileCoords reports an out-of-range or malformed vector tile coordinate request.
var ErrInvalidBGCTileCoords = errors.New("invalid BGC vector tile coordinates")

// BGCTileCacheStatus reports the current state of the local SQLite MBTiles BGC v13 tile cache.
type BGCTileCacheStatus struct {
	Available      bool   `json:"available"`
	CachePath      string `json:"cachePath"`
	UpstreamURL    string `json:"upstreamUrl"`
	TileCount      int    `json:"tileCount"`
	EmptyTileCount int    `json:"emptyTileCount"`
	MinZoom        int    `json:"minZoom"`
	MaxZoom        int    `json:"maxZoom"`
	SizeBytes      int64  `json:"sizeBytes"`
	UpdatedAt      string `json:"updatedAt,omitempty"`
	OverviewCached bool   `json:"overviewCached"`
}

// BGCTileCacheOpResult summarizes a bounded offline BGC tile pre-cache run.
type BGCTileCacheOpResult struct {
	Downloaded    int                `json:"downloaded"`
	SkippedCached int                `json:"skippedCached"`
	Empty         int                `json:"empty"`
	Failed        int                `json:"failed"`
	TotalTiles    int                `json:"totalTiles"`
	TotalBytes    int64              `json:"totalBytes"`
	Status        BGCTileCacheStatus `json:"status"`
}

type bgcTileKey struct {
	z int
	x int
	y int
}

type bgcTileMemEntry struct {
	key      bgcTileKey
	data     []byte
	etag     string
	isEmpty  bool
	cachedAt int64
	size     int64
}

func computeBGCTileETag(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	sum := sha256.Sum256(data)
	return `"bgc-` + hex.EncodeToString(sum[:8]) + `"`
}

// bgcTileMemLRU is a bounded thread-safe in-memory LRU hot cache sitting in front of SQLite.
// Entries are tagged with the BGCTileCache generation so Clear() or SQLite eviction atomically
// invalidates all cached entries on the next access without requiring cross-file locking.
type bgcTileMemLRU struct {
	mu         sync.Mutex
	maxEntries int
	maxBytes   int64
	gen        uint64
	curBytes   int64
	ll         *list.List
	items      map[bgcTileKey]*list.Element
	hits       atomic.Uint64
	misses     atomic.Uint64
}

func newBGCTileMemLRU(maxEntries int, maxBytes int64) *bgcTileMemLRU {
	return &bgcTileMemLRU{
		maxEntries: maxEntries,
		maxBytes:   maxBytes,
		ll:         list.New(),
		items:      make(map[bgcTileKey]*list.Element),
	}
}

func (m *bgcTileMemLRU) resetLocked(gen uint64) {
	m.gen = gen
	m.curBytes = 0
	m.ll.Init()
	clear(m.items)
}

func (m *bgcTileMemLRU) removeElemLocked(elem *list.Element) {
	entry := elem.Value.(*bgcTileMemEntry)
	m.ll.Remove(elem)
	delete(m.items, entry.key)
	m.curBytes -= entry.size
	if m.curBytes < 0 {
		m.curBytes = 0
	}
}

func (m *bgcTileMemLRU) evictKeys(newGen uint64, keys []bgcTileKey) {
	if m == nil {
		return
	}
	m.mu.Lock()
	if newGen > m.gen {
		m.gen = newGen
	}
	for _, k := range keys {
		if elem, ok := m.items[k]; ok {
			m.removeElemLocked(elem)
		}
	}
	m.mu.Unlock()
}

func (m *bgcTileMemLRU) invalidate(gen uint64) {
	if m == nil {
		return
	}
	m.mu.Lock()
	if gen >= m.gen {
		m.resetLocked(gen)
	}
	m.mu.Unlock()
}

func (m *bgcTileMemLRU) clearAll() {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.curBytes = 0
	m.ll.Init()
	clear(m.items)
	m.mu.Unlock()
}

func (m *bgcTileMemLRU) stats() (entries int, bytes int64, hits, misses uint64) {
	if m == nil {
		return 0, 0, 0, 0
	}
	m.mu.Lock()
	entries = len(m.items)
	bytes = m.curBytes
	m.mu.Unlock()
	return entries, bytes, m.hits.Load(), m.misses.Load()
}

func (m *bgcTileMemLRU) getView(gen uint64, key bgcTileKey, now time.Time, maxCachedZoom int32) ([]byte, string, bool, bool) {
	if m == nil || m.maxEntries <= 0 || m.maxBytes <= 0 {
		return nil, "", false, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	if gen < m.gen {
		m.misses.Add(1)
		return nil, "", false, false
	}
	if gen > m.gen {
		m.resetLocked(gen)
		m.misses.Add(1)
		return nil, "", false, false
	}
	elem, ok := m.items[key]
	if !ok {
		m.misses.Add(1)
		return nil, "", false, false
	}
	entry := elem.Value.(*bgcTileMemEntry)
	if entry.isEmpty {
		if entry.cachedAt <= 0 || now.Sub(time.Unix(entry.cachedAt, 0)) >= BGCTileEmptyTTL {
			m.removeElemLocked(elem)
			m.misses.Add(1)
			return nil, "", false, false
		}
		m.ll.MoveToFront(elem)
		m.hits.Add(1)
		return nil, "", true, true
	}
	// If Clear() or eviction emptied all non-empty tiles after a concurrent SQLite read, drop stale LRU state.
	if maxCachedZoom == 0 {
		m.resetLocked(gen)
		m.misses.Add(1)
		return nil, "", false, false
	}
	m.ll.MoveToFront(elem)
	m.hits.Add(1)
	return entry.data, entry.etag, false, true
}

func (m *bgcTileMemLRU) get(gen uint64, key bgcTileKey, now time.Time, maxCachedZoom int32) ([]byte, bool, bool) {
	data, _, isEmpty, hit := m.getView(gen, key, now, maxCachedZoom)
	if !hit || isEmpty || len(data) == 0 {
		return nil, isEmpty, hit
	}
	cp := make([]byte, len(data))
	copy(cp, data)
	return cp, false, true
}

func (m *bgcTileMemLRU) has(gen uint64, key bgcTileKey, now time.Time, maxCachedZoom int32) bool {
	if m == nil || m.maxEntries <= 0 || m.maxBytes <= 0 {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	if gen < m.gen {
		return false
	}
	if gen > m.gen {
		m.resetLocked(gen)
		return false
	}
	elem, ok := m.items[key]
	if !ok {
		return false
	}
	entry := elem.Value.(*bgcTileMemEntry)
	if entry.isEmpty {
		if entry.cachedAt <= 0 || now.Sub(time.Unix(entry.cachedAt, 0)) >= BGCTileEmptyTTL {
			m.removeElemLocked(elem)
			return false
		}
		m.ll.MoveToFront(elem)
		return true
	}
	if maxCachedZoom == 0 {
		m.resetLocked(gen)
		return false
	}
	m.ll.MoveToFront(elem)
	return true
}

func (m *bgcTileMemLRU) putIfGen(expectedGen uint64, currentGen *atomic.Uint64, key bgcTileKey, data []byte, isEmpty bool, cachedAt int64) {
	if m == nil || m.maxEntries <= 0 || m.maxBytes <= 0 {
		return
	}
	var stored []byte
	var etag string
	var size int64
	if isEmpty || len(data) == 0 {
		isEmpty = true
	} else {
		size = int64(len(data))
		if size > m.maxBytes {
			// Never store an entry larger than the entire byte ceiling, and evict any stale entry for key.
			m.mu.Lock()
			if currentGen != nil {
				latestGen := currentGen.Load()
				if latestGen != expectedGen {
					if latestGen > m.gen {
						m.resetLocked(latestGen)
					}
					m.mu.Unlock()
					return
				}
			}
			if expectedGen < m.gen {
				m.mu.Unlock()
				return
			}
			if expectedGen > m.gen {
				m.resetLocked(expectedGen)
			}
			if elem, exists := m.items[key]; exists {
				m.removeElemLocked(elem)
			}
			m.mu.Unlock()
			return
		}
		stored = make([]byte, len(data))
		copy(stored, data)
		etag = computeBGCTileETag(stored)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if currentGen != nil {
		latestGen := currentGen.Load()
		if latestGen != expectedGen {
			if latestGen > m.gen {
				m.resetLocked(latestGen)
			}
			return
		}
	}
	if expectedGen < m.gen {
		return
	}
	if expectedGen > m.gen {
		m.resetLocked(expectedGen)
	}

	if elem, exists := m.items[key]; exists {
		entry := elem.Value.(*bgcTileMemEntry)
		m.curBytes += size - entry.size
		entry.data = stored
		entry.etag = etag
		entry.isEmpty = isEmpty
		entry.cachedAt = cachedAt
		entry.size = size
		m.ll.MoveToFront(elem)
	} else {
		entry := &bgcTileMemEntry{
			key:      key,
			data:     stored,
			etag:     etag,
			isEmpty:  isEmpty,
			cachedAt: cachedAt,
			size:     size,
		}
		elem := m.ll.PushFront(entry)
		m.items[key] = elem
		m.curBytes += size
	}

	for len(m.items) > m.maxEntries || m.curBytes > m.maxBytes {
		back := m.ll.Back()
		if back == nil {
			break
		}
		m.removeElemLocked(back)
	}
}

type bgcInflightCall struct {
	done        chan struct{}
	waiters     int
	cancelFetch context.CancelFunc
	data        []byte
	etag        string
	empty       bool
	err         error
}

// BGCTileCache caches live BC_BGC_v13_26 vector tiles in a local SQLite WAL MBTiles database
// with singleflight request deduplication and bounded fieldwork pre-caching.
type BGCTileCache struct {
	dataDir     string
	cachePath   string
	upstreamURL string
	httpClient  *http.Client
	nowFn       func() time.Time
	maxEntries  int

	dbMu             sync.RWMutex
	db               *sql.DB
	readDB           *sql.DB
	closed           bool
	closedAtomic     atomic.Bool
	generation       atomic.Uint64
	maxCachedZoom    atomic.Int32 // -1 = unprobed, 0 = empty, 5..14 = highest non-empty cached zoom
	writesSincePrune atomic.Int64
	pruneMu          sync.Mutex
	pruneRunning     atomic.Bool
	pruneWG          sync.WaitGroup
	memLRU           *bgcTileMemLRU

	inflightMu sync.Mutex
	inflight   map[bgcTileKey]*bgcInflightCall
}

// NormalizeBGCTileServerURL validates and normalizes a BGC tile URL template,
// auto-upgrading http://tileserver.thebeczone.ca to HTTPS and requiring HTTPS
// for all non-loopback hosts.
func NormalizeBGCTileServerURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		trimmed = strings.TrimSpace(os.Getenv(BGCTileServerURLEnvVar))
	}
	if trimmed == "" {
		trimmed = DefaultBGCTileServerURL
	}

	if !strings.Contains(trimmed, "{z}") || !strings.Contains(trimmed, "{x}") || !strings.Contains(trimmed, "{y}") {
		return "", errors.New("BGC tile server URL template must contain {z}, {x}, and {y} placeholders")
	}

	probe := strings.NewReplacer("{z}", "5", "{x}", "4", "{y}", "10").Replace(trimmed)
	parsedProbe, err := url.Parse(probe)
	if err != nil {
		return "", fmt.Errorf("invalid BGC tile server URL %q: %w", trimmed, err)
	}
	if parsedProbe.User != nil {
		return "", errors.New("BGC tile server URL must not contain embedded credentials")
	}
	// Auto-upgrade legacy http://tileserver.thebeczone.ca links strictly when host matches exactly.
	if strings.EqualFold(parsedProbe.Scheme, "http") && strings.EqualFold(parsedProbe.Hostname(), "tileserver.thebeczone.ca") {
		if idx := strings.Index(trimmed, "://"); idx > 0 {
			trimmed = "https" + trimmed[idx:]
			probe = strings.NewReplacer("{z}", "5", "{x}", "4", "{y}", "10").Replace(trimmed)
		}
	}

	if _, err := validateBGCTileHTTPURL(probe); err != nil {
		return "", err
	}
	return trimmed, nil
}

func validateBGCTileHTTPURL(raw string) (*url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, errors.New("BGC tile server URL must not be empty")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("invalid BGC tile server URL %q: %w", trimmed, err)
	}
	if parsed.User != nil {
		return nil, errors.New("BGC tile server URL must not contain embedded credentials")
	}
	if parsed.Host == "" || parsed.Hostname() == "" {
		return nil, fmt.Errorf("BGC tile server URL %q is missing a host", trimmed)
	}
	scheme := strings.ToLower(parsed.Scheme)
	switch scheme {
	case "https":
		return parsed, nil
	case "http":
		if isLoopbackHost(parsed.Hostname()) {
			return parsed, nil
		}
		return nil, fmt.Errorf("BGC tile server requires HTTPS (plain HTTP is only allowed for loopback testing; got %q)", trimmed)
	default:
		return nil, fmt.Errorf("BGC tile server requires HTTPS (unsupported scheme %q)", parsed.Scheme)
	}
}

func newBGCTileCacheHTTPClient() *http.Client {
	return newBGCTileCacheHTTPClientWithRetry(bgcTileCacheMaxRetries, bgcTileCacheRetryDelay)
}

func newBGCTileCacheHTTPClientWithRetry(maxRetries int, baseDelay time.Duration) *http.Client {
	transport := newSpatialResilientTransport(8 * time.Second)
	var rt http.RoundTripper = transport
	if maxRetries > 0 {
		rt = &retryingTileRoundTripper{
			base:       transport,
			maxRetries: maxRetries,
			baseDelay:  baseDelay,
		}
	}
	return &http.Client{
		Timeout:   BGCTileFetchTimeout,
		Transport: rt,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= bgcTileCacheMaxRedirects {
				return fmt.Errorf("BGC tile fetch exceeded maximum redirect limit (%d)", bgcTileCacheMaxRedirects)
			}
			targetURL, err := validateBGCTileHTTPURL(req.URL.String())
			if err != nil {
				return fmt.Errorf("redirect blocked: %w", err)
			}
			if len(via) > 0 && via[0] != nil && via[0].URL != nil {
				origin := via[0].URL
				if strings.EqualFold(origin.Scheme, "https") && !strings.EqualFold(targetURL.Scheme, "https") {
					return errors.New("redirect blocked: HTTPS downgrade is not permitted")
				}
				if !isLoopbackHost(origin.Hostname()) && isLoopbackHost(targetURL.Hostname()) {
					return errors.New("redirect blocked: remote tile server may not redirect to loopback")
				}
			}
			return nil
		},
	}
}

// NewBGCTileCache creates a SQLite MBTiles BGC v13 tile cache rooted at <dataDir>/maps/bgc-v13-26-cache.sqlite.
// The SQLite file is opened lazily on first cache access so unused instances consume zero file descriptors.
func NewBGCTileCache(dataDir, upstreamURL string) (*BGCTileCache, error) {
	normalizedURL, err := NormalizeBGCTileServerURL(upstreamURL)
	if err != nil {
		return nil, err
	}
	trimmedDir := strings.TrimSpace(dataDir)
	cachePath := ""
	if trimmedDir != "" {
		cachePath = filepath.Join(trimmedDir, "maps", BGCTileCacheFileName)
	}
	c := &BGCTileCache{
		dataDir:     trimmedDir,
		cachePath:   cachePath,
		upstreamURL: normalizedURL,
		httpClient:  newBGCTileCacheHTTPClient(),
		nowFn:       time.Now,
		maxEntries:  BGCTileCacheMaxEntries,
		memLRU:      newBGCTileMemLRU(BGCTileHotCacheMaxEntries, BGCTileHotCacheMaxBytes),
		inflight:    make(map[bgcTileKey]*bgcInflightCall),
	}
	c.maxCachedZoom.Store(-1)
	return c, nil
}

// CachePath returns the absolute path of the SQLite MBTiles cache file, or "" if dataDir was empty.
func (c *BGCTileCache) CachePath() string {
	if c == nil {
		return ""
	}
	return c.cachePath
}

// UpstreamURL returns the normalized upstream tile URL template.
func (c *BGCTileCache) UpstreamURL() string {
	if c == nil {
		return DefaultBGCTileServerURL
	}
	return c.upstreamURL
}

// Generation returns a monotonically increasing counter bumped whenever Clear or eviction runs.
func (c *BGCTileCache) Generation() uint64 {
	if c == nil {
		return 0
	}
	return c.generation.Load()
}

// MaxCachedZoom returns the highest zoom level containing at least one non-empty tile
// in the local cache (0 when empty or unavailable), avoiding wasted high-zoom PIP probes.
func (c *BGCTileCache) MaxCachedZoom() int {
	if c == nil || c.cachePath == "" {
		return 0
	}
	if v := c.maxCachedZoom.Load(); v >= 0 {
		return int(v)
	}
	var maxZ int
	err := c.withReadDB(func(db *sql.DB) error {
		return db.QueryRow(`SELECT COALESCE(MAX(zoom_level), 0) FROM tiles WHERE is_empty = 0`).Scan(&maxZ)
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.maxCachedZoom.CompareAndSwap(-1, 0)
		}
		return 0
	}
	c.maxCachedZoom.CompareAndSwap(-1, int32(maxZ))
	return int(c.maxCachedZoom.Load())
}

func (c *BGCTileCache) noteCachedNonEmptyZoom(z int) {
	if c == nil || z <= 0 {
		return
	}
	for {
		cur := c.maxCachedZoom.Load()
		if int(cur) >= z {
			return
		}
		if c.maxCachedZoom.CompareAndSwap(cur, int32(z)) {
			return
		}
	}
}

func (c *BGCTileCache) now() time.Time {
	if c != nil && c.nowFn != nil {
		return c.nowFn().UTC()
	}
	return time.Now().UTC()
}

// Close closes the underlying SQLite connections and idle HTTP connections if open. Safe to call multiple times.
func (c *BGCTileCache) Close() error {
	if c == nil {
		return nil
	}
	c.closedAtomic.Store(true)
	c.pruneMu.Lock()
	c.pruneMu.Unlock()
	c.pruneWG.Wait()

	if c.httpClient != nil {
		c.httpClient.CloseIdleConnections()
	}
	c.dbMu.Lock()
	defer c.dbMu.Unlock()
	c.closed = true
	if c.memLRU != nil {
		c.memLRU.clearAll()
	}
	var err error
	if c.readDB != nil {
		err = errors.Join(err, c.readDB.Close())
		c.readDB = nil
	}
	if c.db != nil {
		err = errors.Join(err, c.db.Close())
		c.db = nil
	}
	return err
}

func initBGCTileCacheSchema(db *sql.DB, upstreamURL string) error {
	const ddl = `
PRAGMA synchronous = NORMAL;
CREATE TABLE IF NOT EXISTS metadata (
	name TEXT PRIMARY KEY,
	value TEXT
);
CREATE TABLE IF NOT EXISTS tiles (
	zoom_level INTEGER NOT NULL,
	tile_column INTEGER NOT NULL,
	tile_row INTEGER NOT NULL,
	tile_data BLOB,
	cached_at INTEGER NOT NULL DEFAULT 0,
	is_empty INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (zoom_level, tile_column, tile_row)
);
DROP INDEX IF EXISTS idx_tiles_zoom_empty;
CREATE INDEX IF NOT EXISTS idx_tiles_stats ON tiles (is_empty, zoom_level, cached_at);
CREATE INDEX IF NOT EXISTS idx_tiles_evict ON tiles (cached_at, zoom_level);
`
	if _, err := db.Exec(ddl); err != nil {
		return fmt.Errorf("initialize BGC tile cache schema: %w", err)
	}
	defaults := [][2]string{
		{"name", BGCTileVectorLayerName},
		{"format", "pbf"},
		{"bounds", fmt.Sprintf("%.6f,%.6f,%.6f,%.6f", BCProvincialBounds[0], BCProvincialBounds[1], BCProvincialBounds[2], BCProvincialBounds[3])},
		{"minzoom", strconv.Itoa(BGCTileMinZoom)},
		{"maxzoom", strconv.Itoa(BGCTileMaxZoom)},
		{"type", "overlay"},
		{"version", "13.26"},
		{"description", "BC Biogeoclimatic Ecosystem Classification (BGC v13) cached vector tiles"},
	}
	for _, kv := range defaults {
		if _, err := db.Exec(`INSERT OR IGNORE INTO metadata(name, value) VALUES(?, ?)`, kv[0], kv[1]); err != nil {
			return fmt.Errorf("seed BGC tile cache metadata %q: %w", kv[0], err)
		}
	}
	if upstreamURL != "" {
		if _, err := db.Exec(`INSERT OR REPLACE INTO metadata(name, value) VALUES('upstream_url', ?)`, upstreamURL); err != nil {
			return fmt.Errorf("record BGC tile cache upstream_url: %w", err)
		}
	}
	return nil
}

// withReadDB runs fn against a concurrent query-only WAL read pool (MaxOpenConns=4)
// while holding a read lock against Close/Clear.
func (c *BGCTileCache) withReadDB(fn func(db *sql.DB) error) error {
	if c == nil {
		return errors.New("BGC tile cache is unavailable")
	}
	c.dbMu.RLock()
	if c.closed || c.closedAtomic.Load() {
		c.dbMu.RUnlock()
		return errors.New("BGC tile cache is closed")
	}
	if c.readDB != nil {
		err := fn(c.readDB)
		c.dbMu.RUnlock()
		return err
	}
	c.dbMu.RUnlock()

	if c.cachePath == "" {
		return errors.New("BGC tile cache requires a non-empty dataDir")
	}
	if _, err := os.Stat(c.cachePath); err != nil {
		if os.IsNotExist(err) {
			return sql.ErrNoRows
		}
		return err
	}

	// Ensure schema/WAL initialization has run if DB was never opened yet in this process.
	c.dbMu.Lock()
	if c.closed || c.closedAtomic.Load() {
		c.dbMu.Unlock()
		return errors.New("BGC tile cache is closed")
	}
	if c.db == nil {
		db, err := sqlutil.OpenWALCreateSQLite(c.cachePath)
		if err != nil {
			c.dbMu.Unlock()
			return fmt.Errorf("open BGC tile cache database: %w", err)
		}
		if err := initBGCTileCacheSchema(db, c.upstreamURL); err != nil {
			_ = db.Close()
			c.dbMu.Unlock()
			return err
		}
		c.db = db
	}
	if c.readDB == nil {
		rdb, err := sql.Open("sqlite3", sqlutil.SqliteQueryOnlyDSN(c.cachePath))
		if err != nil {
			c.dbMu.Unlock()
			return fmt.Errorf("open BGC tile cache read pool: %w", err)
		}
		rdb.SetMaxOpenConns(4)
		rdb.SetMaxIdleConns(4)
		sqlutil.ApplySQLitePerfPragmas(context.Background(), rdb)
		c.readDB = rdb
	}
	c.dbMu.Unlock()

	c.dbMu.RLock()
	defer c.dbMu.RUnlock()
	if c.closed || c.readDB == nil {
		return errors.New("BGC tile cache is closed")
	}
	return fn(c.readDB)
}

// withDB ensures the SQLite database is opened and runs fn while holding a read lock against Close.
func (c *BGCTileCache) withDB(createIfMissing bool, fn func(db *sql.DB) error) error {
	if c == nil {
		return errors.New("BGC tile cache is unavailable")
	}
	c.dbMu.RLock()
	if c.closed {
		c.dbMu.RUnlock()
		return errors.New("BGC tile cache is closed")
	}
	if c.db != nil {
		err := fn(c.db)
		c.dbMu.RUnlock()
		return err
	}
	c.dbMu.RUnlock()

	if c.cachePath == "" {
		return errors.New("BGC tile cache requires a non-empty dataDir")
	}
	if !createIfMissing {
		if _, err := os.Stat(c.cachePath); err != nil {
			if os.IsNotExist(err) {
				return sql.ErrNoRows
			}
			return err
		}
	}

	c.dbMu.Lock()
	if c.closed {
		c.dbMu.Unlock()
		return errors.New("BGC tile cache is closed")
	}
	if c.db == nil {
		if err := os.MkdirAll(filepath.Dir(c.cachePath), 0o755); err != nil {
			c.dbMu.Unlock()
			return fmt.Errorf("create maps cache directory: %w", err)
		}
		db, err := sqlutil.OpenWALCreateSQLite(c.cachePath)
		if err != nil {
			c.dbMu.Unlock()
			return fmt.Errorf("open BGC tile cache database: %w", err)
		}
		if err := initBGCTileCacheSchema(db, c.upstreamURL); err != nil {
			_ = db.Close()
			c.dbMu.Unlock()
			return err
		}
		c.db = db
	}
	c.dbMu.Unlock()

	c.dbMu.RLock()
	defer c.dbMu.RUnlock()
	if c.closed || c.db == nil {
		return errors.New("BGC tile cache is closed")
	}
	return fn(c.db)
}
