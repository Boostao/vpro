package spatial

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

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

// GetCachedTile reads a tile from the in-memory hot LRU cache or local SQLite MBTiles cache
// without any network I/O. Expired empty tiles (>= 7 days old) are reported as a cache miss (found=false).
func (c *BGCTileCache) GetCachedTile(ctx context.Context, z, x, y int) (data []byte, isEmpty bool, found bool, err error) {
	view, _, isEmpty, found, err := c.getCachedTileView(ctx, z, x, y)
	if err != nil || !found || isEmpty || len(view) == 0 {
		return nil, isEmpty, found, err
	}
	cp := make([]byte, len(view))
	copy(cp, view)
	return cp, false, true, nil
}

// getCachedTileView returns a read-only tile slice (callers MUST NOT mutate the returned bytes).
func (c *BGCTileCache) getCachedTileView(ctx context.Context, z, x, y int) (data []byte, etag string, isEmpty bool, found bool, err error) {
	if c == nil {
		return nil, "", false, false, errors.New("BGC tile cache is unavailable")
	}
	if err := validateBGCTileCoords(z, x, y); err != nil {
		return nil, "", false, false, err
	}
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, "", false, false, err
		}
	}
	if c.closedAtomic.Load() {
		return nil, "", false, false, errors.New("BGC tile cache is closed")
	}

	key := bgcTileKey{z: z, x: x, y: y}
	now := c.now()
	startGen := c.generation.Load()
	if c.memLRU != nil {
		if memData, memETag, memEmpty, hit := c.memLRU.getView(startGen, key, now, c.maxCachedZoom.Load()); hit {
			return memData, memETag, memEmpty, true, nil
		}
	}

	tmsY := xyzToTMSY(z, y)
	var raw []byte
	var resETag string
	var resEmpty bool
	var resFound bool
	err = c.withReadDB(func(db *sql.DB) error {
		qCtx := ctx
		if qCtx == nil {
			qCtx = context.Background()
		}
		var dbBytes []byte
		var cachedAt int64
		var emptyFlag int
		if qErr := db.QueryRowContext(
			qCtx,
			`SELECT tile_data, cached_at, is_empty FROM tiles WHERE zoom_level = ? AND tile_column = ? AND tile_row = ?`,
			z, x, tmsY,
		).Scan(&dbBytes, &cachedAt, &emptyFlag); qErr != nil {
			return qErr
		}
		if emptyFlag != 0 || len(dbBytes) == 0 {
			if cachedAt > 0 && now.Sub(time.Unix(cachedAt, 0)) < BGCTileEmptyTTL {
				resEmpty = true
				resFound = true
				if c.memLRU != nil && c.generation.Load() == startGen {
					c.memLRU.putIfGen(startGen, &c.generation, key, nil, true, cachedAt)
				}
			}
			return nil
		}
		raw = dbBytes
		resETag = computeBGCTileETag(raw)
		resFound = true
		if c.memLRU != nil && c.generation.Load() == startGen {
			c.memLRU.putIfGen(startGen, &c.generation, key, raw, false, cachedAt)
		}
		return nil
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", false, false, nil
	}
	if err != nil {
		return nil, "", false, false, err
	}
	return raw, resETag, resEmpty, resFound, nil
}

// hasCachedTile performs a metadata-only cache existence check (zero tile_data BLOB reads or copies).
func (c *BGCTileCache) hasCachedTile(ctx context.Context, z, x, y int) (bool, error) {
	if c == nil {
		return false, errors.New("BGC tile cache is unavailable")
	}
	if err := validateBGCTileCoords(z, x, y); err != nil {
		return false, err
	}
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return false, err
		}
	}
	if c.closedAtomic.Load() {
		return false, errors.New("BGC tile cache is closed")
	}
	now := c.now()
	if c.memLRU != nil && c.memLRU.has(c.generation.Load(), bgcTileKey{z: z, x: x, y: y}, now, c.maxCachedZoom.Load()) {
		return true, nil
	}
	tmsY := xyzToTMSY(z, y)
	var cachedAt int64
	var emptyFlag int
	err := c.withReadDB(func(db *sql.DB) error {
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
		return cachedAt > 0 && now.Sub(time.Unix(cachedAt, 0)) < BGCTileEmptyTTL, nil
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
		if emptyInt == 0 {
			c.noteCachedNonEmptyZoom(z)
		}
		if c.memLRU != nil {
			c.memLRU.putIfGen(startGen, &c.generation, bgcTileKey{z: z, x: x, y: y}, payload, emptyInt != 0, nowUnix)
		}
		return nil
	})
	if err != nil || !wrote {
		return err
	}
	if c.maxEntries > 0 && c.writesSincePrune.Add(1)%bgcTileCachePruneInterval == 0 {
		c.schedulePrune()
	}
	return nil
}

func (c *BGCTileCache) schedulePrune() {
	if c == nil || c.maxEntries <= 0 || c.closedAtomic.Load() {
		return
	}
	c.pruneMu.Lock()
	if c.closedAtomic.Load() || !c.pruneRunning.CompareAndSwap(false, true) {
		c.pruneMu.Unlock()
		return
	}
	c.pruneWG.Add(1)
	c.pruneMu.Unlock()

	go func() {
		defer c.pruneWG.Done()
		defer c.pruneRunning.Store(false)
		c.pruneIfNeeded()
	}()
}

// pruneIfNeeded enforces a soft entry ceiling on bgc-v13-26-cache.sqlite by evicting the oldest
// cached tiles down to 90% of maxEntries while preferring high-zoom (> z9) tiles so the BC Overview stays pinned.
// Only evicted tile keys are removed from memLRU, keeping remaining hot tiles intact.
func (c *BGCTileCache) pruneIfNeeded() {
	if c == nil || c.maxEntries <= 0 || c.closedAtomic.Load() {
		return
	}
	startGen := c.generation.Load()
	_ = c.withDB(false, func(db *sql.DB) error {
		if c.closedAtomic.Load() || c.generation.Load() != startGen {
			return nil
		}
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
		if c.closedAtomic.Load() || c.generation.Load() != startGen {
			_ = tx.Rollback()
			return nil
		}

		deletedKeys := make([]bgcTileKey, 0, excess)
		rows, err := tx.Query(`
			SELECT zoom_level, tile_column, tile_row FROM tiles
			ORDER BY CASE WHEN zoom_level > ? THEN 0 ELSE 1 END ASC, cached_at ASC
			LIMIT ?
		`, BGCTilePreCacheOverviewMaxZoom, excess)
		if err != nil {
			_ = tx.Rollback()
			return err
		}
		for rows.Next() {
			var z, x, tmsY int
			if sErr := rows.Scan(&z, &x, &tmsY); sErr == nil {
				deletedKeys = append(deletedKeys, bgcTileKey{z: z, x: x, y: xyzToTMSY(z, tmsY)})
			}
		}
		if rErr := rows.Err(); rErr != nil {
			_ = rows.Close()
			_ = tx.Rollback()
			return rErr
		}
		_ = rows.Close()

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
		newGen := c.generation.Add(1)
		if c.memLRU != nil {
			c.memLRU.evictKeys(newGen, deletedKeys)
		}
		return nil
	})
}

func (c *BGCTileCache) fetchAndStoreTile(ctx context.Context, z, x, y int) ([]byte, string, bool, error) {
	startGen := c.generation.Load()
	tileURL := strings.NewReplacer(
		"{z}", strconv.Itoa(z),
		"{x}", strconv.Itoa(x),
		"{y}", strconv.Itoa(y),
	).Replace(c.upstreamURL)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, tileURL, nil)
	if err != nil {
		return nil, "", false, fmt.Errorf("construct BGC tile request: %w", err)
	}
	req.Header.Set("User-Agent", bgcTileCacheUserAgent)
	req.Header.Set("Accept", "application/x-protobuf, application/vnd.mapbox-vector-tile, */*;q=0.1")
	req.Header.Set("Accept-Encoding", "gzip")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, "", false, fmt.Errorf("fetch BGC tile %d/%d/%d: %w", z, x, y, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusNotFound {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = c.storeTile(startGen, z, x, y, nil, true)
		return nil, "", true, nil
	}
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, "", false, fmt.Errorf("BGC tile server returned HTTP %d for %d/%d/%d", resp.StatusCode, z, x, y)
	}

	encoding := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Encoding")))
	if encoding != "" && encoding != "identity" && encoding != "gzip" {
		return nil, "", false, fmt.Errorf("unsupported BGC tile Content-Encoding %q", encoding)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, BGCTileMaxBodyBytes+1))
	if err != nil {
		return nil, "", false, fmt.Errorf("read BGC tile %d/%d/%d body: %w", z, x, y, err)
	}
	if len(body) > BGCTileMaxBodyBytes {
		return nil, "", false, fmt.Errorf("BGC tile %d/%d/%d exceeded maximum allowed size (%d bytes)", z, x, y, BGCTileMaxBodyBytes)
	}
	if len(body) == 0 {
		_ = c.storeTile(startGen, z, x, y, nil, true)
		return nil, "", true, nil
	}

	if err := c.storeTile(startGen, z, x, y, body, false); err != nil {
		return nil, "", false, fmt.Errorf("cache BGC tile %d/%d/%d: %w", z, x, y, err)
	}
	return body, computeBGCTileETag(body), false, nil
}

func (c *BGCTileCache) fetchTileSingleflightView(ctx context.Context, z, x, y int) ([]byte, string, bool, error) {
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
			data, etag, empty, err := c.fetchAndStoreTile(fetchCtx, z, x, y)
			c.inflightMu.Lock()
			call.data = data
			call.etag = etag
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
			return nil, "", false, call.err
		}
		if call.empty || len(call.data) == 0 {
			return nil, "", true, nil
		}
		return call.data, call.etag, false, nil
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
		return nil, "", false, ctx.Err()
	}
}

func (c *BGCTileCache) fetchTileSingleflight(ctx context.Context, z, x, y int) ([]byte, bool, error) {
	data, _, empty, err := c.fetchTileSingleflightView(ctx, z, x, y)
	if err != nil || empty || len(data) == 0 {
		return nil, empty, err
	}
	cp := make([]byte, len(data))
	copy(cp, data)
	return cp, false, nil
}

// getOrFetchTileView returns a read-only tile slice and ETag without copying cached bytes.
func (c *BGCTileCache) getOrFetchTileView(ctx context.Context, z, x, y int) ([]byte, string, bool, error) {
	if c == nil {
		return nil, "", false, errors.New("BGC tile cache is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, "", false, err
	}
	if err := validateBGCTileCoords(z, x, y); err != nil {
		return nil, "", false, err
	}
	if !tileIntersectsBBox(z, x, y, BCProvincialBounds) {
		return nil, "", true, nil
	}

	if data, etag, isEmpty, found, err := c.getCachedTileView(ctx, z, x, y); err == nil && found {
		return data, etag, isEmpty, nil
	}
	return c.fetchTileSingleflightView(ctx, z, x, y)
}

// GetOrFetchTile returns the raw vector tile bytes (gzipped or uncompressed PBF) for (z, x, y).
// On local SQLite cache hit, returns immediately with zero network traffic.
// On cache miss, deduplicates concurrent fetches for the same tile, downloads from upstream,
// stores the tile (or empty marker on 204/404) in SQLite, and returns it.
func (c *BGCTileCache) GetOrFetchTile(ctx context.Context, z, x, y int) ([]byte, bool, error) {
	view, _, isEmpty, err := c.getOrFetchTileView(ctx, z, x, y)
	if err != nil || isEmpty || len(view) == 0 {
		return nil, isEmpty, err
	}
	cp := make([]byte, len(view))
	copy(cp, view)
	return cp, false, nil
}
