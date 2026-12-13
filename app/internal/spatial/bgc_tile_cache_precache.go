package spatial

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/boostao/vpro/app/internal/sqlutil"
)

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

dispatchLoop:
	for _, tile := range tiles {
		select {
		case <-ctx.Done():
			break dispatchLoop
		case jobs <- tile:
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
	err := c.withReadDB(func(db *sql.DB) error {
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
	if c.readDB != nil {
		_ = c.readDB.Close()
		c.readDB = nil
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
	if c.memLRU != nil {
		c.memLRU.invalidate(c.generation.Load())
	}
	c.maxCachedZoom.Store(0)
	c.writesSincePrune.Store(0)
	c.dbMu.Unlock()

	return c.Status(), nil
}
