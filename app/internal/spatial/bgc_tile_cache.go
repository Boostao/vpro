package spatial

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"math"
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

	bgcTileCachePruneInterval = 64
	bgcTileCacheUserAgent     = "VPro/2.0 (BC Ministry of Forests BEC Tile Cache)"
	bgcTileCacheMaxRedirects  = 5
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

type bgcInflightCall struct {
	done        chan struct{}
	waiters     int
	cancelFetch context.CancelFunc
	data        []byte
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
	closed           bool
	generation       atomic.Uint64
	maxCachedZoom    atomic.Int32 // -1 = unprobed, 0 = empty, 5..14 = highest non-empty cached zoom
	writesSincePrune atomic.Int64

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
	transport := &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		MaxIdleConns:        16,
		MaxIdleConnsPerHost: BGCTilePreCacheWorkers * 2,
		IdleConnTimeout:     60 * time.Second,
		ForceAttemptHTTP2:   true,
	}
	return &http.Client{
		Timeout:   BGCTileFetchTimeout,
		Transport: transport,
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
	err := c.withDB(false, func(db *sql.DB) error {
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

// Close closes the underlying SQLite connection and idle HTTP connections if open. Safe to call multiple times.
func (c *BGCTileCache) Close() error {
	if c == nil {
		return nil
	}
	if c.httpClient != nil {
		c.httpClient.CloseIdleConnections()
	}
	c.dbMu.Lock()
	defer c.dbMu.Unlock()
	c.closed = true
	if c.db == nil {
		return nil
	}
	err := c.db.Close()
	c.db = nil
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

// validateBGCTileCoords verifies zoom is within [5, 14] and (x, y) are valid XYZ indices for z.
func validateBGCTileCoords(z, x, y int) error {
	if z < BGCTileMinZoom || z > BGCTileMaxZoom {
		return fmt.Errorf("%w: zoom %d outside supported range %d..%d", ErrInvalidBGCTileCoords, z, BGCTileMinZoom, BGCTileMaxZoom)
	}
	limit := 1 << uint(z)
	if x < 0 || x >= limit || y < 0 || y >= limit {
		return fmt.Errorf("%w: tile (%d/%d/%d) out of range [0..%d]", ErrInvalidBGCTileCoords, z, x, y, limit-1)
	}
	return nil
}

// xyzToTMSY converts standard XYZ slippy-map Y to MBTiles TMS tile_row.
func xyzToTMSY(z, xyzY int) int {
	return (1 << uint(z)) - 1 - xyzY
}

// tileIntersectsBBox reports whether XYZ tile (z, x, y) overlaps bbox [minLon, minLat, maxLon, maxLat].
func tileIntersectsBBox(z, x, y int, bbox [4]float64) bool {
	n := float64(uint64(1) << uint(z))
	tileMinLon := float64(x)/n*360.0 - 180.0
	tileMaxLon := float64(x+1)/n*360.0 - 180.0
	tileMaxLat := math.Atan(math.Sinh(math.Pi*(1.0-2.0*float64(y)/n))) * 180.0 / math.Pi
	tileMinLat := math.Atan(math.Sinh(math.Pi*(1.0-2.0*float64(y+1)/n))) * 180.0 / math.Pi
	return tileMaxLon >= bbox[0] && tileMinLon <= bbox[2] && tileMaxLat >= bbox[1] && tileMinLat <= bbox[3]
}

// IsGzipPayload reports whether data starts with the RFC 1952 gzip magic bytes 0x1f 0x8b.
func IsGzipPayload(data []byte) bool {
	return len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b
}

// GetCachedTile reads a tile directly from the local SQLite MBTiles cache without any network I/O.
// Expired empty tiles (>= 7 days old) are reported as a cache miss (found=false).
func (c *BGCTileCache) GetCachedTile(ctx context.Context, z, x, y int) (data []byte, isEmpty bool, found bool, err error) {
	if err := validateBGCTileCoords(z, x, y); err != nil {
		return nil, false, false, err
	}
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, false, false, err
		}
	}
	tmsY := xyzToTMSY(z, y)
	var raw []byte
	var cachedAt int64
	var emptyFlag int
	err = c.withDB(false, func(db *sql.DB) error {
		qCtx := ctx
		if qCtx == nil {
			qCtx = context.Background()
		}
		return db.QueryRowContext(
			qCtx,
			`SELECT tile_data, cached_at, is_empty FROM tiles WHERE zoom_level = ? AND tile_column = ? AND tile_row = ?`,
			z, x, tmsY,
		).Scan(&raw, &cachedAt, &emptyFlag)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, false, nil
	}
	if err != nil {
		return nil, false, false, err
	}
	if emptyFlag != 0 || len(raw) == 0 {
		if cachedAt > 0 && c.now().Sub(time.Unix(cachedAt, 0)) < BGCTileEmptyTTL {
			return nil, true, true, nil
		}
		return nil, false, false, nil
	}
	cp := make([]byte, len(raw))
	copy(cp, raw)
	return cp, false, true, nil
}

// hasCachedTile performs a metadata-only cache existence check (zero tile_data BLOB reads or copies).
func (c *BGCTileCache) hasCachedTile(ctx context.Context, z, x, y int) (bool, error) {
	if err := validateBGCTileCoords(z, x, y); err != nil {
		return false, err
	}
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return false, err
		}
	}
	tmsY := xyzToTMSY(z, y)
	var cachedAt int64
	var emptyFlag int
	err := c.withDB(false, func(db *sql.DB) error {
		qCtx := ctx
		if qCtx == nil {
			qCtx = context.Background()
		}
		return db.QueryRowContext(
			qCtx,
			`SELECT cached_at, is_empty FROM tiles WHERE zoom_level = ? AND tile_column = ? AND tile_row = ?`,
			z, x, tmsY,
		).Scan(&cachedAt, &emptyFlag)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if emptyFlag != 0 {
		return cachedAt > 0 && c.now().Sub(time.Unix(cachedAt, 0)) < BGCTileEmptyTTL, nil
	}
	return true, nil
}

func (c *BGCTileCache) storeTile(startGen uint64, z, x, y int, data []byte, isEmpty bool) error {
	tmsY := xyzToTMSY(z, y)
	nowUnix := c.now().Unix()
	emptyInt := 0
	var payload []byte
	if isEmpty || len(data) == 0 {
		emptyInt = 1
		payload = nil
	} else {
		payload = data
	}
	wrote := false
	err := c.withDB(true, func(db *sql.DB) error {
		// Re-check generation inside dbMu.RLock so Clear() (which bumps generation and holds dbMu.Lock)
		// forms a strict linearizability barrier against stale in-flight fetches.
		if c.generation.Load() != startGen {
			return nil
		}
		if _, err := db.Exec(
			`INSERT OR REPLACE INTO tiles(zoom_level, tile_column, tile_row, tile_data, cached_at, is_empty) VALUES(?, ?, ?, ?, ?, ?)`,
			z, x, tmsY, payload, nowUnix, emptyInt,
		); err != nil {
			return err
		}
		wrote = true
		return nil
	})
	if err != nil || !wrote {
		return err
	}
	if emptyInt == 0 {
		c.noteCachedNonEmptyZoom(z)
	}
	if c.maxEntries > 0 && c.writesSincePrune.Add(1)%bgcTileCachePruneInterval == 0 {
		c.pruneIfNeeded()
	}
	return nil
}

// pruneIfNeeded enforces a soft entry ceiling on bgc-v13-26-cache.sqlite by evicting the oldest
// cached tiles down to 90% of maxEntries while preferring high-zoom (> z9) tiles so the BC Overview stays pinned.
func (c *BGCTileCache) pruneIfNeeded() {
	if c == nil || c.maxEntries <= 0 {
		return
	}
	evicted := false
	_ = c.withDB(false, func(db *sql.DB) error {
		var total int
		if err := db.QueryRow(`SELECT COUNT(*) FROM tiles`).Scan(&total); err != nil || total <= c.maxEntries {
			return err
		}
		target := (c.maxEntries * 9) / 10
		if target < 1 {
			target = 1
		}
		excess := total - target
		if excess <= 0 {
			return nil
		}
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`
			DELETE FROM tiles
			WHERE rowid IN (
				SELECT rowid FROM tiles
				ORDER BY CASE WHEN zoom_level > ? THEN 0 ELSE 1 END ASC, cached_at ASC
				LIMIT ?
			)
		`, BGCTilePreCacheOverviewMaxZoom, excess); err != nil {
			_ = tx.Rollback()
			return err
		}
		var newMaxZ int
		_ = tx.QueryRow(`SELECT COALESCE(MAX(zoom_level), 0) FROM tiles WHERE is_empty = 0`).Scan(&newMaxZ)
		if err := tx.Commit(); err != nil {
			return err
		}
		c.maxCachedZoom.Store(int32(newMaxZ))
		evicted = true
		return nil
	})
	if evicted {
		c.generation.Add(1)
	}
}

func (c *BGCTileCache) fetchAndStoreTile(ctx context.Context, z, x, y int) ([]byte, bool, error) {
	startGen := c.generation.Load()
	tileURL := strings.NewReplacer(
		"{z}", strconv.Itoa(z),
		"{x}", strconv.Itoa(x),
		"{y}", strconv.Itoa(y),
	).Replace(c.upstreamURL)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, tileURL, nil)
	if err != nil {
		return nil, false, fmt.Errorf("construct BGC tile request: %w", err)
	}
	req.Header.Set("User-Agent", bgcTileCacheUserAgent)
	req.Header.Set("Accept", "application/x-protobuf, application/vnd.mapbox-vector-tile, */*;q=0.1")
	req.Header.Set("Accept-Encoding", "gzip")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, false, fmt.Errorf("fetch BGC tile %d/%d/%d: %w", z, x, y, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusNotFound {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = c.storeTile(startGen, z, x, y, nil, true)
		return nil, true, nil
	}
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, false, fmt.Errorf("BGC tile server returned HTTP %d for %d/%d/%d", resp.StatusCode, z, x, y)
	}

	encoding := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Encoding")))
	if encoding != "" && encoding != "identity" && encoding != "gzip" {
		return nil, false, fmt.Errorf("unsupported BGC tile Content-Encoding %q", encoding)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, BGCTileMaxBodyBytes+1))
	if err != nil {
		return nil, false, fmt.Errorf("read BGC tile %d/%d/%d body: %w", z, x, y, err)
	}
	if len(body) > BGCTileMaxBodyBytes {
		return nil, false, fmt.Errorf("BGC tile %d/%d/%d exceeded maximum allowed size (%d bytes)", z, x, y, BGCTileMaxBodyBytes)
	}
	if len(body) == 0 {
		_ = c.storeTile(startGen, z, x, y, nil, true)
		return nil, true, nil
	}

	if err := c.storeTile(startGen, z, x, y, body, false); err != nil {
		return nil, false, fmt.Errorf("cache BGC tile %d/%d/%d: %w", z, x, y, err)
	}
	return body, false, nil
}

func (c *BGCTileCache) fetchTileSingleflight(ctx context.Context, z, x, y int) ([]byte, bool, error) {
	key := bgcTileKey{z: z, x: x, y: y}
	c.inflightMu.Lock()
	call, exists := c.inflight[key]
	if exists {
		call.waiters++
		c.inflightMu.Unlock()
	} else {
		fetchCtx, cancelFetch := context.WithTimeout(context.Background(), BGCTileFetchTimeout)
		call = &bgcInflightCall{
			done:        make(chan struct{}),
			waiters:     1,
			cancelFetch: cancelFetch,
		}
		c.inflight[key] = call
		c.inflightMu.Unlock()

		go func() {
			defer cancelFetch()
			data, empty, err := c.fetchAndStoreTile(fetchCtx, z, x, y)
			c.inflightMu.Lock()
			call.data = data
			call.empty = empty
			call.err = err
			if c.inflight[key] == call {
				delete(c.inflight, key)
			}
			close(call.done)
			c.inflightMu.Unlock()
		}()
	}

	select {
	case <-call.done:
		if call.err != nil {
			return nil, false, call.err
		}
		if call.empty || len(call.data) == 0 {
			return nil, true, nil
		}
		cp := make([]byte, len(call.data))
		copy(cp, call.data)
		return cp, false, nil
	case <-ctx.Done():
		c.inflightMu.Lock()
		call.waiters--
		shouldCancel := call.waiters <= 0
		cancelFn := call.cancelFetch
		if shouldCancel && c.inflight[key] == call {
			delete(c.inflight, key)
		}
		c.inflightMu.Unlock()
		if shouldCancel && cancelFn != nil {
			cancelFn()
		}
		return nil, false, ctx.Err()
	}
}

// GetOrFetchTile returns the raw vector tile bytes (gzipped or uncompressed PBF) for (z, x, y).
// On local SQLite cache hit, returns immediately with zero network traffic.
// On cache miss, deduplicates concurrent fetches for the same tile, downloads from upstream,
// stores the tile (or empty marker on 204/404) in SQLite, and returns it.
func (c *BGCTileCache) GetOrFetchTile(ctx context.Context, z, x, y int) ([]byte, bool, error) {
	if c == nil {
		return nil, false, errors.New("BGC tile cache is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if err := validateBGCTileCoords(z, x, y); err != nil {
		return nil, false, err
	}
	if !tileIntersectsBBox(z, x, y, BCProvincialBounds) {
		return nil, true, nil
	}

	if data, isEmpty, found, err := c.GetCachedTile(ctx, z, x, y); err == nil && found {
		return data, isEmpty, nil
	}
	return c.fetchTileSingleflight(ctx, z, x, y)
}

func lonLatToTileXY(lon, lat float64, z int) (int, int) {
	clampedLat := math.Max(-85.05112878, math.Min(85.05112878, lat))
	n := float64(uint64(1) << uint(z))
	fx := (lon + 180.0) / 360.0 * n
	latRad := clampedLat * math.Pi / 180.0
	fy := (1.0 - math.Asinh(math.Tan(latRad))/math.Pi) / 2.0 * n
	maxIdx := (1 << uint(z)) - 1
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	if ix < 0 {
		ix = 0
	} else if ix > maxIdx {
		ix = maxIdx
	}
	if iy < 0 {
		iy = 0
	} else if iy > maxIdx {
		iy = maxIdx
	}
	return ix, iy
}

func countTilesInBBox(bbox [4]float64, minZ, maxZ int) int64 {
	var total int64
	for z := minZ; z <= maxZ; z++ {
		xMin, yMin := lonLatToTileXY(bbox[0], bbox[3], z)
		xMax, yMax := lonLatToTileXY(bbox[2], bbox[1], z)
		if xMin > xMax {
			xMin, xMax = xMax, xMin
		}
		if yMin > yMax {
			yMin, yMax = yMax, yMin
		}
		total += int64(xMax-xMin+1) * int64(yMax-yMin+1)
	}
	return total
}

func enumerateTilesInBBox(bbox [4]float64, minZ, maxZ int, capacity int) []bgcTileKey {
	coords := make([]bgcTileKey, 0, capacity)
	for z := minZ; z <= maxZ; z++ {
		xMin, yMin := lonLatToTileXY(bbox[0], bbox[3], z)
		xMax, yMax := lonLatToTileXY(bbox[2], bbox[1], z)
		if xMin > xMax {
			xMin, xMax = xMax, xMin
		}
		if yMin > yMax {
			yMin, yMax = yMax, yMin
		}
		for x := xMin; x <= xMax; x++ {
			for y := yMin; y <= yMax; y++ {
				coords = append(coords, bgcTileKey{z: z, x: x, y: y})
			}
		}
	}
	return coords
}

// PreCacheBounds downloads and caches all BGC tiles covering bbox across zoom levels [minZ..maxZ]
// using a polite bounded worker pool (4 workers), skipping already-cached tiles.
func (c *BGCTileCache) PreCacheBounds(ctx context.Context, bbox [4]float64, minZ, maxZ, maxTiles int) (BGCTileCacheOpResult, error) {
	if c == nil {
		return BGCTileCacheOpResult{}, errors.New("BGC tile cache is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return BGCTileCacheOpResult{Status: c.Status()}, err
	}
	for _, v := range bbox {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return BGCTileCacheOpResult{Status: c.Status()}, errors.New("map bounds must be valid geographic coordinates")
		}
	}
	minLon, maxLon := math.Min(bbox[0], bbox[2]), math.Max(bbox[0], bbox[2])
	minLat, maxLat := math.Min(bbox[1], bbox[3]), math.Max(bbox[1], bbox[3])

	// Clip requested bounds to BC provincial bounds so ocean/neighbouring provinces never consume tile budget.
	clipMinLon := math.Max(minLon, BCProvincialBounds[0])
	clipMinLat := math.Max(minLat, BCProvincialBounds[1])
	clipMaxLon := math.Min(maxLon, BCProvincialBounds[2])
	clipMaxLat := math.Min(maxLat, BCProvincialBounds[3])
	if clipMinLon > clipMaxLon || clipMinLat > clipMaxLat {
		return BGCTileCacheOpResult{Status: c.Status()}, errors.New("The current map area is outside British Columbia. Pan over British Columbia before caching tiles.")
	}

	if minZ < BGCTileMinZoom {
		minZ = BGCTileMinZoom
	}
	if minZ > BGCTileMaxZoom {
		minZ = BGCTileMaxZoom
	}
	if maxZ < minZ {
		maxZ = minZ
	}
	if maxZ > BGCTileMaxZoom {
		maxZ = BGCTileMaxZoom
	}

	clippedBBox := [4]float64{clipMinLon, clipMinLat, clipMaxLon, clipMaxLat}
	tileCount := countTilesInBBox(clippedBBox, minZ, maxZ)
	if maxTiles > 0 && tileCount > int64(maxTiles) {
		return BGCTileCacheOpResult{
				TotalTiles: int(tileCount),
				Status:     c.Status(),
			}, fmt.Errorf(
				"This map area covers %d tiles, which is above the %d-tile limit for one download. Zoom in closer to your fieldwork area and try again.",
				tileCount,
				maxTiles,
			)
	}
	tiles := enumerateTilesInBBox(clippedBBox, minZ, maxZ, int(tileCount))

	// Ensure database is initialized once up front before workers fan out.
	if err := c.withDB(true, func(_ *sql.DB) error { return nil }); err != nil {
		return BGCTileCacheOpResult{TotalTiles: len(tiles), Status: c.Status()}, err
	}

	var downloaded atomic.Int64
	var skippedCached atomic.Int64
	var emptyCount atomic.Int64
	var failed atomic.Int64
	var totalBytes atomic.Int64

	workerCount := BGCTilePreCacheWorkers
	if len(tiles) < workerCount {
		workerCount = len(tiles)
	}
	if workerCount < 1 {
		workerCount = 1
	}

	jobs := make(chan bgcTileKey, workerCount*2)
	var wg sync.WaitGroup
	for i := 0; i < workerCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for tile := range jobs {
				if ctx.Err() != nil {
					return
				}
				if found, err := c.hasCachedTile(ctx, tile.z, tile.x, tile.y); err == nil && found {
					skippedCached.Add(1)
					continue
				}
				data, isEmpty, err := c.fetchTileSingleflight(ctx, tile.z, tile.x, tile.y)
				if err != nil {
					if ctx.Err() != nil {
						return
					}
					failed.Add(1)
					continue
				}
				if isEmpty {
					emptyCount.Add(1)
				} else {
					downloaded.Add(1)
					totalBytes.Add(int64(len(data)))
				}
			}
		}()
	}

	for _, tile := range tiles {
		select {
		case <-ctx.Done():
			break
		case jobs <- tile:
		}
		if ctx.Err() != nil {
			break
		}
	}
	close(jobs)
	wg.Wait()

	c.pruneIfNeeded()

	res := BGCTileCacheOpResult{
		Downloaded:    int(downloaded.Load()),
		SkippedCached: int(skippedCached.Load()),
		Empty:         int(emptyCount.Load()),
		Failed:        int(failed.Load()),
		TotalTiles:    len(tiles),
		TotalBytes:    totalBytes.Load(),
		Status:        c.Status(),
	}
	if err := ctx.Err(); err != nil {
		return res, err
	}
	return res, nil
}

// PreCacheOverview caches the full BC provincial overview tiles across z5..z9 for offline travel.
func (c *BGCTileCache) PreCacheOverview(ctx context.Context) (BGCTileCacheOpResult, error) {
	res, err := c.PreCacheBounds(ctx, BCProvincialBounds, BGCTilePreCacheOverviewMinZoom, BGCTilePreCacheOverviewMaxZoom, BGCTilePreCacheMaxTiles)
	if err != nil {
		return res, err
	}
	if res.Failed == 0 {
		_ = c.withDB(true, func(db *sql.DB) error {
			_, mErr := db.Exec(`INSERT OR REPLACE INTO metadata(name, value) VALUES('overview_cached', '1')`)
			return mErr
		})
		res.Status = c.Status()
	}
	return res, nil
}

// PreCacheArea caches BGC tiles for a fieldwork area of interest up to maxZoom (clamped to [5, 12]),
// enforcing the 2,500-tile safety ceiling.
func (c *BGCTileCache) PreCacheArea(ctx context.Context, minLon, minLat, maxLon, maxLat float64, maxZoom int) (BGCTileCacheOpResult, error) {
	if maxZoom < BGCTileMinZoom {
		maxZoom = BGCTileMinZoom
	}
	if maxZoom > BGCTilePreCacheAreaMaxZoom {
		maxZoom = BGCTilePreCacheAreaMaxZoom
	}
	return c.PreCacheBounds(ctx, [4]float64{minLon, minLat, maxLon, maxLat}, BGCTileMinZoom, maxZoom, BGCTilePreCacheMaxTiles)
}

func bgcTileCacheDiskSize(cachePath string) int64 {
	if cachePath == "" {
		return 0
	}
	var total int64
	for _, path := range []string{cachePath, cachePath + "-wal", cachePath + "-shm"} {
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			total += info.Size()
		}
	}
	return total
}

// Status reports cached tile counts, zoom coverage, on-disk size, and overview readiness.
func (c *BGCTileCache) Status() BGCTileCacheStatus {
	if c == nil {
		return BGCTileCacheStatus{
			UpstreamURL: DefaultBGCTileServerURL,
		}
	}
	status := BGCTileCacheStatus{
		Available:   c.cachePath != "",
		CachePath:   c.cachePath,
		UpstreamURL: c.upstreamURL,
		SizeBytes:   bgcTileCacheDiskSize(c.cachePath),
	}
	if c.cachePath == "" {
		return status
	}

	var tileCount, emptyCount, minZ, maxZ int
	var maxCachedAt int64
	var overviewVal string
	err := c.withDB(false, func(db *sql.DB) error {
		if qErr := db.QueryRow(`
			SELECT
				COALESCE(SUM(CASE WHEN is_empty = 0 THEN 1 ELSE 0 END), 0),
				COALESCE(SUM(CASE WHEN is_empty != 0 THEN 1 ELSE 0 END), 0),
				COALESCE(MIN(CASE WHEN is_empty = 0 THEN zoom_level END), 0),
				COALESCE(MAX(CASE WHEN is_empty = 0 THEN zoom_level END), 0),
				COALESCE(MAX(cached_at), 0)
			FROM tiles
		`).Scan(&tileCount, &emptyCount, &minZ, &maxZ, &maxCachedAt); qErr != nil {
			return qErr
		}
		_ = db.QueryRow(`SELECT value FROM metadata WHERE name = 'overview_cached'`).Scan(&overviewVal)
		return nil
	})
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			return status
		}
		return status
	}
	status.TileCount = tileCount
	status.EmptyTileCount = emptyCount
	status.MinZoom = minZ
	status.MaxZoom = maxZ
	status.SizeBytes = bgcTileCacheDiskSize(c.cachePath)
	if maxCachedAt > 0 {
		status.UpdatedAt = time.Unix(maxCachedAt, 0).UTC().Format(time.RFC3339)
	}
	status.OverviewCached = overviewVal == "1" && (tileCount+emptyCount) > 0
	return status
}

// Clear removes all cached BGC tiles and reclaims SQLite disk space.
// Bumps generation and cancels in-flight fetches BEFORE deleting under exclusive dbMu
// so no pre-Clear upstream response can repopulate the cleared database.
func (c *BGCTileCache) Clear() (BGCTileCacheStatus, error) {
	if c == nil {
		return BGCTileCacheStatus{}, errors.New("BGC tile cache is unavailable")
	}
	if c.cachePath == "" {
		return c.Status(), errors.New("BGC tile cache requires a non-empty dataDir")
	}

	// 1. Fence all pre-Clear in-flight fetches BEFORE touching SQLite.
	c.generation.Add(1)
	c.inflightMu.Lock()
	var cancels []context.CancelFunc
	for key, call := range c.inflight {
		if call.cancelFetch != nil {
			cancels = append(cancels, call.cancelFetch)
		}
		delete(c.inflight, key)
	}
	c.inflightMu.Unlock()
	for _, fn := range cancels {
		fn()
	}

	// 2. Acquire exclusive dbMu so any storeTile already inside dbMu.RLock completes before DELETE.
	c.dbMu.Lock()
	if c.closed {
		c.dbMu.Unlock()
		return c.Status(), errors.New("BGC tile cache is closed")
	}
	if c.db == nil {
		if _, statErr := os.Stat(c.cachePath); statErr != nil {
			if os.IsNotExist(statErr) {
				c.maxCachedZoom.Store(0)
				c.writesSincePrune.Store(0)
				c.dbMu.Unlock()
				return c.Status(), nil
			}
			c.dbMu.Unlock()
			return c.Status(), statErr
		}
		db, openErr := sqlutil.OpenWALCreateSQLite(c.cachePath)
		if openErr != nil {
			c.dbMu.Unlock()
			return c.Status(), fmt.Errorf("open BGC tile cache for clear: %w", openErr)
		}
		if schemaErr := initBGCTileCacheSchema(db, c.upstreamURL); schemaErr != nil {
			_ = db.Close()
			c.dbMu.Unlock()
			return c.Status(), schemaErr
		}
		c.db = db
	}
	db := c.db
	tx, err := db.Begin()
	if err != nil {
		c.dbMu.Unlock()
		return c.Status(), fmt.Errorf("clear BGC tile cache: %w", err)
	}
	if _, err := tx.Exec(`DELETE FROM tiles`); err != nil {
		_ = tx.Rollback()
		c.dbMu.Unlock()
		return c.Status(), fmt.Errorf("clear BGC tile cache: %w", err)
	}
	if _, err := tx.Exec(`INSERT OR REPLACE INTO metadata(name, value) VALUES('overview_cached', '0')`); err != nil {
		_ = tx.Rollback()
		c.dbMu.Unlock()
		return c.Status(), fmt.Errorf("clear BGC tile cache: %w", err)
	}
	if err := tx.Commit(); err != nil {
		c.dbMu.Unlock()
		return c.Status(), fmt.Errorf("clear BGC tile cache: %w", err)
	}
	_, _ = db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	_, _ = db.Exec(`VACUUM`)
	c.maxCachedZoom.Store(0)
	c.writesSincePrune.Store(0)
	c.dbMu.Unlock()

	return c.Status(), nil
}
