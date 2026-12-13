package spatial

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/boostao/vpro/app/internal/sqlutil"
)

func gzipBytesForTest(t *testing.T, raw []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(raw); err != nil {
		t.Fatalf("gzip write: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	return buf.Bytes()
}

func makeSyntheticBGCLiveTile(t *testing.T, bgcCode string, gzipped bool) []byte {
	t.Helper()
	raw := encodeSyntheticMVTTile([]syntheticMVTLayer{
		{
			name:   BGCTileVectorLayerName,
			extent: 4096,
			features: []syntheticMVTFeature{
				{
					id:         1,
					x0:         0,
					y0:         0,
					x1:         4096,
					y1:         4096,
					properties: map[string]string{"BGC": bgcCode},
				},
			},
		},
	})
	if gzipped {
		return gzipBytesForTest(t, raw)
	}
	return raw
}

func TestNormalizeBGCTileServerURL(t *testing.T) {
	t.Setenv(BGCTileServerURLEnvVar, "")

	def, err := NormalizeBGCTileServerURL("")
	if err != nil || def != DefaultBGCTileServerURL {
		t.Fatalf("default URL = (%q, %v), want %q", def, err, DefaultBGCTileServerURL)
	}

	upgraded, err := NormalizeBGCTileServerURL("http://tileserver.thebeczone.ca/data/BC_BGC_v13_26/{z}/{x}/{y}.pbf")
	if err != nil || upgraded != DefaultBGCTileServerURL {
		t.Fatalf("http upgrade = (%q, %v), want %q", upgraded, err, DefaultBGCTileServerURL)
	}

	t.Setenv(BGCTileServerURLEnvVar, "https://cdn.example.ca/bgc/{z}/{x}/{y}.pbf")
	envURL, err := NormalizeBGCTileServerURL("")
	if err != nil || envURL != "https://cdn.example.ca/bgc/{z}/{x}/{y}.pbf" {
		t.Fatalf("env override = (%q, %v)", envURL, err)
	}

	loopback, err := NormalizeBGCTileServerURL("http://127.0.0.1:9999/tiles/{z}/{x}/{y}.pbf")
	if err != nil || loopback != "http://127.0.0.1:9999/tiles/{z}/{x}/{y}.pbf" {
		t.Fatalf("loopback URL = (%q, %v)", loopback, err)
	}

	for _, bad := range []string{
		"http://example.com/data/{z}/{x}/{y}.pbf",
		"http://192.168.1.50/data/{z}/{x}/{y}.pbf",
		"http://tileserver.thebeczone.ca.evil.com/data/{z}/{x}/{y}.pbf",
		"http://tileserver.thebeczone.ca:secret@evil.com/data/{z}/{x}/{y}.pbf",
		"https://user:pass@tileserver.thebeczone.ca/data/{z}/{x}/{y}.pbf",
		"ftp://tileserver.thebeczone.ca/data/{z}/{x}/{y}.pbf",
		"https://tileserver.thebeczone.ca/data/missing-placeholders.pbf",
	} {
		if _, err := NormalizeBGCTileServerURL(bad); err == nil {
			t.Fatalf("expected invalid BGC tile URL %q to be rejected", bad)
		}
	}
}

func TestBGCTileCacheFetchSingleflightOfflineEmptyTTLAndTMS(t *testing.T) {
	t.Setenv(BGCTileServerURLEnvVar, "")
	dataDir := t.TempDir()
	gzTile := makeSyntheticBGCLiveTile(t, "CWHvm1", true)

	var fetchCalls atomic.Int32
	var emptyCalls atomic.Int32
	gate := make(chan struct{})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/data/BC_BGC_v13_26/5/4/10.pbf":
			fetchCalls.Add(1)
			<-gate
			w.Header().Set("Content-Type", "application/x-protobuf")
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(gzTile)
		case "/data/BC_BGC_v13_26/5/3/9.pbf":
			emptyCalls.Add(1)
			w.WriteHeader(http.StatusNoContent)
		case "/data/BC_BGC_v13_26/5/5/11.pbf":
			w.WriteHeader(http.StatusNotFound)
		case "/data/BC_BGC_v13_26/5/4/9.pbf":
			// Exceeds 4 MiB body cap
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(bytes.Repeat([]byte{'A'}, BGCTileMaxBodyBytes+10))
		case "/data/BC_BGC_v13_26/5/4/11.pbf":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cache, err := NewBGCTileCache(dataDir, srv.URL+"/data/BC_BGC_v13_26/{z}/{x}/{y}.pbf")
	if err != nil {
		t.Fatalf("NewBGCTileCache: %v", err)
	}
	defer cache.Close()

	curTime := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	cache.nowFn = func() time.Time { return curTime }

	ctx := context.Background()

	// 1. Invalid coordinates rejected
	for _, tc := range [][3]int{{4, 0, 0}, {15, 0, 0}, {5, -1, 10}, {5, 32, 10}, {5, 4, 32}} {
		if _, _, err := cache.GetOrFetchTile(ctx, tc[0], tc[1], tc[2]); !errors.Is(err, ErrInvalidBGCTileCoords) {
			t.Fatalf("expected ErrInvalidBGCTileCoords for %v, got %v", tc, err)
		}
	}

	// 2. Outside-BC coordinates return empty without touching upstream
	if data, empty, err := cache.GetOrFetchTile(ctx, 5, 0, 0); err != nil || !empty || len(data) != 0 {
		t.Fatalf("outside-BC tile = (len=%d, empty=%v, err=%v), want empty nil", len(data), empty, err)
	}

	// 3. Singleflight deduplication: 16 concurrent goroutines -> strictly 1 upstream HTTP request
	const workers = 16
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, empty, gErr := cache.GetOrFetchTile(ctx, 5, 4, 10)
			if gErr != nil {
				errs <- gErr
				return
			}
			if empty || !bytes.Equal(got, gzTile) {
				errs <- fmt.Errorf("unexpected tile payload len=%d empty=%v", len(got), empty)
			}
		}()
	}
	time.Sleep(25 * time.Millisecond)
	close(gate)
	wg.Wait()
	close(errs)
	for gErr := range errs {
		t.Fatalf("concurrent GetOrFetchTile failed: %v", gErr)
	}
	if got := fetchCalls.Load(); got != 1 {
		t.Fatalf("singleflight upstream calls = %d, want 1", got)
	}

	// 4. Verify standard MBTiles SQLite WAL schema and TMS tile_row = (1<<5)-1-10 = 21
	db, err := sqlutil.OpenQueryOnlySQLite(cache.CachePath())
	if err != nil {
		t.Fatalf("open cache SQLite: %v", err)
	}
	var journalMode string
	if err := db.QueryRow(`PRAGMA journal_mode`).Scan(&journalMode); err != nil {
		t.Fatalf("PRAGMA journal_mode: %v", err)
	}
	if !strings.EqualFold(journalMode, "wal") {
		t.Fatalf("journal_mode = %q, want wal", journalMode)
	}
	var metaName string
	if err := db.QueryRow(`SELECT value FROM metadata WHERE name = 'name'`).Scan(&metaName); err != nil || metaName != BGCTileVectorLayerName {
		t.Fatalf("metadata name = (%q, %v), want %q", metaName, err, BGCTileVectorLayerName)
	}
	var storedTMSRow int
	if err := db.QueryRow(`SELECT tile_row FROM tiles WHERE zoom_level = 5 AND tile_column = 4`).Scan(&storedTMSRow); err != nil || storedTMSRow != 21 {
		t.Fatalf("stored TMS tile_row = (%d, %v), want 21", storedTMSRow, err)
	}
	_ = db.Close()

	// 5. Empty tile caching (204 & 404) with 7-day TTL
	if _, empty, err := cache.GetOrFetchTile(ctx, 5, 3, 9); err != nil || !empty {
		t.Fatalf("204 tile = (empty=%v, err=%v), want empty nil", empty, err)
	}
	if _, empty, err := cache.GetOrFetchTile(ctx, 5, 3, 9); err != nil || !empty {
		t.Fatalf("cached 204 tile = (empty=%v, err=%v), want empty nil", empty, err)
	}
	if emptyCalls.Load() != 1 {
		t.Fatalf("expected 1 upstream call for cached empty tile within 7d, got %d", emptyCalls.Load())
	}
	curTime = curTime.Add(BGCTileEmptyTTL + time.Minute)
	if _, empty, err := cache.GetOrFetchTile(ctx, 5, 3, 9); err != nil || !empty {
		t.Fatalf("expired 204 tile re-fetch = (empty=%v, err=%v)", empty, err)
	}
	if emptyCalls.Load() != 2 {
		t.Fatalf("expected re-fetch after 7d TTL expiry, got %d calls", emptyCalls.Load())
	}
	if _, empty, err := cache.GetOrFetchTile(ctx, 5, 5, 11); err != nil || !empty {
		t.Fatalf("404 tile = (empty=%v, err=%v), want empty nil", empty, err)
	}

	// 6. Oversized body (> 4 MiB) and 500 server error must fail and NOT be cached
	if _, _, err := cache.GetOrFetchTile(ctx, 5, 4, 9); err == nil {
		t.Fatal("expected > 4 MiB tile to fail")
	}
	if _, _, err := cache.GetOrFetchTile(ctx, 5, 4, 11); err == nil {
		t.Fatal("expected HTTP 500 tile to fail")
	}

	// 7. Close upstream server completely -> cached tile still serves 100% offline with 0 network!
	srv.Close()
	offlineTile, empty, err := cache.GetOrFetchTile(ctx, 5, 4, 10)
	if err != nil || empty || !bytes.Equal(offlineTile, gzTile) {
		t.Fatalf("offline cache hit failed: len=%d empty=%v err=%v", len(offlineTile), empty, err)
	}

	// 8. Status & Clear
	st := cache.Status()
	if !st.Available || st.TileCount != 1 || st.EmptyTileCount != 2 || st.MinZoom != 5 || st.MaxZoom != 5 || st.SizeBytes <= 0 || st.UpdatedAt == "" {
		t.Fatalf("unexpected cache status: %+v", st)
	}
	cleared, err := cache.Clear()
	if err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if cleared.TileCount != 0 || cleared.EmptyTileCount != 0 || cleared.OverviewCached {
		t.Fatalf("expected empty status after Clear, got %+v", cleared)
	}
}

func TestBGCTileCachePreCacheOverviewAreaCeilingAndCancellation(t *testing.T) {
	t.Setenv(BGCTileServerURLEnvVar, "")
	dataDir := t.TempDir()
	tileBytes := makeSyntheticBGCLiveTile(t, "ESSFdc1", true)

	var reqCount atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqCount.Add(1)
		// Treat odd x at z=9 as empty ocean/neighbouring tile to verify empty accounting
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/tiles/"), "/")
		if len(parts) == 3 && parts[0] == "9" {
			if x, err := strconv.Atoi(parts[1]); err == nil && x%5 == 0 {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		w.Header().Set("Content-Type", "application/x-protobuf")
		w.Header().Set("Content-Encoding", "gzip")
		_, _ = w.Write(tileBytes)
	}))
	defer srv.Close()

	cache, err := NewBGCTileCache(dataDir, srv.URL+"/tiles/{z}/{x}/{y}.pbf")
	if err != nil {
		t.Fatalf("NewBGCTileCache: %v", err)
	}
	defer cache.Close()

	ctx := context.Background()

	// 1. PreCacheArea enforces 2500-tile safety ceiling on full BC at z12 with clear plain-language error
	if _, err := cache.PreCacheArea(ctx, BCProvincialBounds[0], BCProvincialBounds[1], BCProvincialBounds[2], BCProvincialBounds[3], 12); err == nil || !strings.Contains(strings.ToLower(err.Error()), "zoom in") {
		t.Fatalf("expected zoom-in ceiling error for oversized z12 area, got %v", err)
	}

	// 2. Outside-BC bounds rejected with clear error
	if _, err := cache.PreCacheArea(ctx, -80.0, 43.0, -79.0, 44.0, 10); err == nil {
		t.Fatal("expected error for area outside BC")
	}

	// 3. Fieldwork AOI preset (around Prince George) clamps maxZoom > 12 to 12 and caches cleanly
	areaRes, err := cache.PreCacheArea(ctx, -123.0, 53.7, -122.4, 54.1, 15)
	if err != nil {
		t.Fatalf("PreCacheArea: %v", err)
	}
	if areaRes.TotalTiles == 0 || areaRes.Downloaded == 0 || areaRes.Failed != 0 || areaRes.TotalBytes <= 0 {
		t.Fatalf("unexpected PreCacheArea result: %+v", areaRes)
	}
	if areaRes.Status.MaxZoom != 12 {
		t.Fatalf("expected maxZoom clamped to 12, got %d", areaRes.Status.MaxZoom)
	}

	// 4. Re-running same area skips 100% cached tiles with zero new upstream hits
	beforeRetry := reqCount.Load()
	areaRetry, err := cache.PreCacheArea(ctx, -123.0, 53.7, -122.4, 54.1, 12)
	if err != nil {
		t.Fatalf("PreCacheArea retry: %v", err)
	}
	if areaRetry.Downloaded != 0 || areaRetry.SkippedCached != areaRes.TotalTiles {
		t.Fatalf("expected all %d tiles skipped on retry, got %+v", areaRes.TotalTiles, areaRetry)
	}
	if reqCount.Load() != beforeRetry {
		t.Fatalf("retry triggered unexpected upstream requests: before=%d after=%d", beforeRetry, reqCount.Load())
	}

	// 5. Provincial overview preset (z5..z9) marks OverviewCached=true
	ovRes, err := cache.PreCacheOverview(ctx)
	if err != nil {
		t.Fatalf("PreCacheOverview: %v", err)
	}
	if ovRes.Failed != 0 || !ovRes.Status.OverviewCached || ovRes.Downloaded+ovRes.SkippedCached+ovRes.Empty != ovRes.TotalTiles {
		t.Fatalf("unexpected PreCacheOverview result: %+v", ovRes)
	}

	// 6. Context cancellation returns cleanly
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := cache.PreCacheBounds(cancelCtx, BCProvincialBounds, 5, 6, 100); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestDynamicPMTilesAssetHandlerBGCTilesRoute(t *testing.T) {
	t.Setenv(BGCTileServerURLEnvVar, "")
	dataDir := t.TempDir()
	gzTile := makeSyntheticBGCLiveTile(t, "BAFAun", true)
	rawTile := makeSyntheticBGCLiveTile(t, "BGxh1", false)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bgc/5/4/10.pbf":
			w.Header().Set("Content-Type", "application/x-protobuf")
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(gzTile)
		case "/bgc/5/5/10.pbf":
			w.Header().Set("Content-Type", "application/x-protobuf")
			_, _ = w.Write(rawTile)
		case "/bgc/5/3/10.pbf":
			w.WriteHeader(http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()

	cache, err := NewBGCTileCache(dataDir, srv.URL+"/bgc/{z}/{x}/{y}.pbf")
	if err != nil {
		t.Fatalf("NewBGCTileCache: %v", err)
	}
	defer cache.Close()

	h := NewDynamicPMTilesAssetHandler(http.NotFoundHandler(), dataDir, nil, cache)

	// 1. Gzipped tile sets Content-Encoding: gzip + Content-Type: application/x-protobuf + Vary + Cache-Control + ETag (and 304)
	recGz := httptest.NewRecorder()
	reqGz := httptest.NewRequest(http.MethodGet, "/bgc-tiles/5/4/10.pbf", nil)
	reqGz.Header.Set("Accept-Encoding", "gzip")
	h.ServeHTTP(recGz, reqGz)
	if recGz.Code != http.StatusOK {
		t.Fatalf("gzip tile status = %d, want 200", recGz.Code)
	}
	if recGz.Header().Get("Content-Encoding") != "gzip" || recGz.Header().Get("Content-Type") != "application/x-protobuf" ||
		!strings.Contains(recGz.Header().Get("Vary"), "Accept-Encoding") ||
		recGz.Header().Get("Cache-Control") == "" || recGz.Header().Get("ETag") == "" {
		t.Fatalf("unexpected gzip tile headers: %+v", recGz.Header())
	}
	if !bytes.Equal(recGz.Body.Bytes(), gzTile) {
		t.Fatalf("gzip tile body mismatch")
	}

	// 1b. Non-gzip clients (empty Accept-Encoding and gzip;q=0.0) receive decompressed MVT + Vary: Accept-Encoding
	wantDecompGzTile, err := gunzipBoundedTilePayload(gzTile)
	if err != nil {
		t.Fatalf("gunzip test tile: %v", err)
	}
	for _, ae := range []string{"", "identity", "gzip;q=0", "gzip;q=0.0"} {
		recPlain := httptest.NewRecorder()
		reqPlain := httptest.NewRequest(http.MethodGet, "/bgc-tiles/5/4/10.pbf", nil)
		if ae != "" {
			reqPlain.Header.Set("Accept-Encoding", ae)
		}
		h.ServeHTTP(recPlain, reqPlain)
		if recPlain.Code != http.StatusOK || recPlain.Header().Get("Content-Encoding") != "" ||
			recPlain.Header().Get("Content-Type") != "application/x-protobuf" ||
			!strings.Contains(recPlain.Header().Get("Vary"), "Accept-Encoding") ||
			!bytes.Equal(recPlain.Body.Bytes(), wantDecompGzTile) {
			t.Fatalf("non-gzip bgc-tile (AE=%q) mismatch: code=%d headers=%+v len=%d", ae, recPlain.Code, recPlain.Header(), recPlain.Body.Len())
		}
	}

	req304 := httptest.NewRequest(http.MethodGet, "/bgc-tiles/5/4/10.pbf", nil)
	req304.Header.Set("If-None-Match", recGz.Header().Get("ETag"))
	rec304 := httptest.NewRecorder()
	h.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified || !strings.Contains(rec304.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatalf("bgc-tile 304 status = %d vary=%q, want 304 + Vary", rec304.Code, rec304.Header().Get("Vary"))
	}

	// 2. Uncompressed tile omits Content-Encoding header and still includes Vary: Accept-Encoding
	recRaw := httptest.NewRecorder()
	h.ServeHTTP(recRaw, httptest.NewRequest(http.MethodGet, "/bgc-tiles/5/5/10.pbf", nil))
	if recRaw.Code != http.StatusOK || recRaw.Header().Get("Content-Encoding") != "" ||
		recRaw.Header().Get("Content-Type") != "application/x-protobuf" ||
		!strings.Contains(recRaw.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatalf("unexpected raw tile response: code=%d headers=%+v", recRaw.Code, recRaw.Header())
	}
	if !bytes.Equal(recRaw.Body.Bytes(), rawTile) {
		t.Fatalf("raw tile body mismatch")
	}

	// 3. HEAD request returns negotiated headers with empty body
	recHead := httptest.NewRecorder()
	reqHead := httptest.NewRequest(http.MethodHead, "/bgc-tiles/5/4/10.pbf", nil)
	reqHead.Header.Set("Accept-Encoding", "gzip")
	h.ServeHTTP(recHead, reqHead)
	if recHead.Code != http.StatusOK || recHead.Body.Len() != 0 || recHead.Header().Get("Content-Encoding") != "gzip" ||
		!strings.Contains(recHead.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatalf("HEAD response unexpected: code=%d len=%d headers=%+v", recHead.Code, recHead.Body.Len(), recHead.Header())
	}

	// 4. Empty upstream 404/204 -> 204 No Content (zero MapLibre console errors)
	recEmpty := httptest.NewRecorder()
	h.ServeHTTP(recEmpty, httptest.NewRequest(http.MethodGet, "/bgc-tiles/5/3/10.pbf", nil))
	if recEmpty.Code != http.StatusNoContent {
		t.Fatalf("empty tile status = %d, want 204", recEmpty.Code)
	}

	// 5. Outside-BC tile -> 204 No Content
	recOutside := httptest.NewRecorder()
	h.ServeHTTP(recOutside, httptest.NewRequest(http.MethodGet, "/bgc-tiles/5/0/0.pbf", nil))
	if recOutside.Code != http.StatusNoContent {
		t.Fatalf("outside-BC tile status = %d, want 204", recOutside.Code)
	}

	// 6. Invalid coords & path traversal -> 400; POST -> 405
	for _, badPath := range []string{
		"/bgc-tiles/4/2/5.pbf",
		"/bgc-tiles/15/100/100.pbf",
		"/bgc-tiles/5/abc/10.pbf",
		"/bgc-tiles/5/../10.pbf",
		"/bgc-tiles/5/%2e%2e/10.pbf",
		"/bgc-tiles/5/4/10.png",
	} {
		recBad := httptest.NewRecorder()
		h.ServeHTTP(recBad, httptest.NewRequest(http.MethodGet, badPath, nil))
		if recBad.Code != http.StatusBadRequest {
			t.Fatalf("bad path %q status = %d, want 400", badPath, recBad.Code)
		}
	}
	recPost := httptest.NewRecorder()
	h.ServeHTTP(recPost, httptest.NewRequest(http.MethodPost, "/bgc-tiles/5/4/10.pbf", nil))
	if recPost.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST status = %d, want 405", recPost.Code)
	}

	// 7. Offline serve after upstream server shuts down
	srv.Close()
	recOffline := httptest.NewRecorder()
	reqOffline := httptest.NewRequest(http.MethodGet, "/bgc-tiles/5/4/10.pbf", nil)
	reqOffline.Header.Set("Accept-Encoding", "gzip")
	h.ServeHTTP(recOffline, reqOffline)
	if recOffline.Code != http.StatusOK || recOffline.Header().Get("Content-Encoding") != "gzip" || !bytes.Equal(recOffline.Body.Bytes(), gzTile) {
		t.Fatalf("offline tile serve failed: code=%d ce=%q len=%d", recOffline.Code, recOffline.Header().Get("Content-Encoding"), recOffline.Body.Len())
	}
}

func TestParseBGCUnitCodeAll16Zones(t *testing.T) {
	cases := []struct {
		raw      string
		wantZone string
		wantSub  string
		wantMap  string
	}{
		// 4-letter zones
		{"BAFAun", "BAFA", "un", "BAFAun"},
		{"BWBSmw", "BWBS", "mw", "BWBSmw"},
		{"ESSFdc1", "ESSF", "dc1", "ESSFdc1"},
		{"SBPSxc", "SBPS", "xc", "SBPSxc"},
		// 3-letter zones
		{"CDFmm", "CDF", "mm", "CDFmm"},
		{"CMAun", "CMA", "un", "CMAun"},
		{"CWHvm1", "CWH", "vm1", "CWHvm1"},
		{"ICHvk2", "ICH", "vk2", "ICHvk2"},
		{"IDFdk3", "IDF", "dk3", "IDFdk3"},
		{"IMAun", "IMA", "un", "IMAun"},
		{"SBSmk1", "SBS", "mk1", "SBSmk1"},
		{"SWBmk", "SWB", "mk", "SWBmk"},
		// 2-letter zones
		{"BGxh1", "BG", "xh1", "BGxh1"},
		{"MHmm1", "MH", "mm1", "MHmm1"},
		{"MSdk", "MS", "dk", "MSdk"},
		{"PPxh1", "PP", "xh1", "PPxh1"},
		// Spacing & mixed-case prefix normalization
		{" cwh vm 1 ", "CWH", "vm1", "CWHvm1"},
	}
	for _, tc := range cases {
		got := ParseBGCUnitCode(tc.raw)
		if got.Zone != tc.wantZone || got.SubZone != tc.wantSub || got.MapLabel != tc.wantMap || got.ZoneName == "" {
			t.Fatalf("ParseBGCUnitCode(%q) = %+v, want Zone=%q SubZone=%q MapLabel=%q with non-empty ZoneName",
				tc.raw, got, tc.wantZone, tc.wantSub, tc.wantMap)
		}
	}
}

func TestOfflinePIPUsesCachedBGCTileCacheHighestZoomFirst(t *testing.T) {
	t.Setenv(BGCTileServerURLEnvVar, "")
	dataDir := t.TempDir()

	// Prince George coordinates: seed z=10 with SBSmk1 and z=12 with ESSFdc1 to verify highest zoom wins!
	const lat, lon = 53.9171, -122.7497
	tx10, ty10, _, _ := LatLonToWebMercatorTile(lat, lon, 10, 4096)
	tx12, ty12, _, _ := LatLonToWebMercatorTile(lat, lon, 12, 4096)
	tileZ10 := makeSyntheticBGCLiveTile(t, "SBSmk1", false)
	tileZ12 := makeSyntheticBGCLiveTile(t, "ESSFdc1", true)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case fmt.Sprintf("/tiles/10/%d/%d.pbf", tx10, ty10):
			_, _ = w.Write(tileZ10)
		case fmt.Sprintf("/tiles/12/%d/%d.pbf", tx12, ty12):
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(tileZ12)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()

	cache, err := NewBGCTileCache(dataDir, srv.URL+"/tiles/{z}/{x}/{y}.pbf")
	if err != nil {
		t.Fatalf("NewBGCTileCache: %v", err)
	}
	defer cache.Close()

	ctx := context.Background()
	if _, _, err := cache.GetOrFetchTile(ctx, 10, int(tx10), int(ty10)); err != nil {
		t.Fatalf("seed z10: %v", err)
	}
	if _, _, err := cache.GetOrFetchTile(ctx, 12, int(tx12), int(ty12)); err != nil {
		t.Fatalf("seed z12: %v", err)
	}

	// Shut down upstream server completely so PIP is proven 100% offline.
	srv.Close()

	// 1. Wired attributor with shared cache picks highest cached zoom (z12 -> ESSFdc1)
	attr := NewPMTilesAttributor(dataDir)
	attr.SetBGCTileCache(cache)
	defer attr.Close()

	sug, err := attr.SuggestSpatialAttributes(lat, lon)
	if err != nil {
		t.Fatalf("SuggestSpatialAttributes (wired cache): %v", err)
	}
	if sug.BGCSource != BGCTileCacheFileName || sug.BGCZoom != 12 {
		t.Fatalf("expected source=%q zoom=12, got source=%q zoom=%d", BGCTileCacheFileName, sug.BGCSource, sug.BGCZoom)
	}
	if sug.Zone != "ESSF" || sug.SubZone != "dc1" || sug.VProSubZone != "dc1" || sug.MapLabel != "ESSFdc1" || sug.GISBGC != "ESSFdc1" {
		t.Fatalf("unexpected parsed BGC fields: %+v", sug)
	}
	if sug.ZoneName == "" || sug.ExpectedElevationMinM == nil || sug.ExpectedElevationMaxM == nil {
		t.Fatalf("expected zone name and elevation envelope populated: %+v", sug)
	}

	// 2. Standalone NewPMTilesAttributor(dataDir) discovers <dataDir>/maps/bgc-v13-26-cache.sqlite on disk
	standalone := NewPMTilesAttributor(dataDir)
	defer standalone.Close()
	sugDisk, err := standalone.SuggestSpatialAttributes(lat, lon)
	if err != nil {
		t.Fatalf("SuggestSpatialAttributes (disk cache): %v", err)
	}
	if sugDisk.BGCSource != BGCTileCacheFileName || sugDisk.BGCZoom != 12 || sugDisk.GISBGC != "ESSFdc1" {
		t.Fatalf("disk fallback mismatch: %+v", sugDisk)
	}

	// 3. Clearing cache invalidates decoded cache and falls back cleanly to embedded bc-overview.pmtiles
	if _, err := cache.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	sugAfterClear, err := attr.SuggestSpatialAttributes(lat, lon)
	if err != nil {
		t.Fatalf("SuggestSpatialAttributes after clear: %v", err)
	}
	if sugAfterClear.BGCSource == BGCTileCacheFileName {
		t.Fatalf("expected PIP to fall back after Clear(), still returned %q", sugAfterClear.BGCSource)
	}

	// 4. Verify database file path stays strictly inside <dataDir>/maps/bgc-v13-26-cache.sqlite
	wantPath := filepath.Join(dataDir, "maps", BGCTileCacheFileName)
	if cache.CachePath() != wantPath {
		t.Fatalf("CachePath = %q, want %q", cache.CachePath(), wantPath)
	}
	_ = sql.ErrNoRows // keep sql import used if needed
}

func TestBGCTileCacheClearGenerationFencingAndSingleflightCancel(t *testing.T) {
	t.Setenv(BGCTileServerURLEnvVar, "")
	dataDir := t.TempDir()
	tileBytes := makeSyntheticBGCLiveTile(t, "CWHvm1", true)

	// Part A: In-flight fetch started before Clear() must NEVER repopulate tiles after Clear().
	inFlightStarted := make(chan struct{})
	releaseInFlight := make(chan struct{})
	var reqNum atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := reqNum.Add(1)
		if r.URL.Path == "/tiles/5/4/10.pbf" && n == 1 {
			close(inFlightStarted)
			<-releaseInFlight
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(tileBytes)
			return
		}
		if r.URL.Path == "/tiles/5/4/11.pbf" && n == 2 {
			// Slow first attempt whose caller cancels
			select {
			case <-r.Context().Done():
				return
			case <-time.After(2 * time.Second):
			}
			_, _ = w.Write(tileBytes)
			return
		}
		w.Header().Set("Content-Encoding", "gzip")
		_, _ = w.Write(tileBytes)
	}))
	defer srv.Close()

	cache, err := NewBGCTileCache(dataDir, srv.URL+"/tiles/{z}/{x}/{y}.pbf")
	if err != nil {
		t.Fatalf("NewBGCTileCache: %v", err)
	}
	defer cache.Close()

	// Seed an initial tile so DB exists before Clear()
	if _, _, err := cache.GetOrFetchTile(context.Background(), 5, 5, 10); err != nil {
		t.Fatalf("seed tile: %v", err)
	}
	reqNum.Store(0)

	fetchDone := make(chan struct{})
	go func() {
		defer close(fetchDone)
		_, _, _ = cache.GetOrFetchTile(context.Background(), 5, 4, 10)
	}()

	<-inFlightStarted
	clearedStatus, err := cache.Clear()
	if err != nil {
		t.Fatalf("Clear: %v", err)
	}
	close(releaseInFlight)
	<-fetchDone

	if clearedStatus.TileCount != 0 || clearedStatus.EmptyTileCount != 0 {
		t.Fatalf("expected 0 tiles right after Clear, got %+v", clearedStatus)
	}
	afterStatus := cache.Status()
	if afterStatus.TileCount != 0 || afterStatus.EmptyTileCount != 0 || cache.MaxCachedZoom() != 0 {
		t.Fatalf("in-flight fetch resurrected tiles after Clear: status=%+v maxZ=%d", afterStatus, cache.MaxCachedZoom())
	}

	// Part B: Cancelling the last waiter removes the singleflight entry so a fresh caller immediately succeeds.
	reqNum.Store(1) // next request becomes n=2 (slow)
	cancelCtx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	if _, _, err := cache.GetOrFetchTile(cancelCtx, 5, 4, 11); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded on cancelled caller, got %v", err)
	}

	// Immediate follow-up caller must NOT join the cancelled call; it starts n=3 and succeeds.
	freshData, empty, err := cache.GetOrFetchTile(context.Background(), 5, 4, 11)
	if err != nil || empty || !bytes.Equal(freshData, tileBytes) {
		t.Fatalf("follow-up fetch after cancellation failed: len=%d empty=%v err=%v", len(freshData), empty, err)
	}
}

func TestBGCTileCacheStatusCoveringIndexAndLRUEviction(t *testing.T) {
	t.Setenv(BGCTileServerURLEnvVar, "")
	dataDir := t.TempDir()
	tileBytes := makeSyntheticBGCLiveTile(t, "SBSmk1", true)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Encoding", "gzip")
		_, _ = w.Write(tileBytes)
	}))
	defer srv.Close()

	cache, err := NewBGCTileCache(dataDir, srv.URL+"/tiles/{z}/{x}/{y}.pbf")
	if err != nil {
		t.Fatalf("NewBGCTileCache: %v", err)
	}
	defer cache.Close()

	curTime := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	cache.nowFn = func() time.Time { return curTime }
	cache.maxEntries = 10

	ctx := context.Background()
	// Seed 4 BC Overview tiles (z=5..z=6) first (oldest timestamps)
	overviewCoords := [][3]int{{5, 4, 10}, {5, 4, 11}, {6, 8, 20}, {6, 9, 20}}
	for _, c := range overviewCoords {
		curTime = curTime.Add(time.Minute)
		if _, _, err := cache.GetOrFetchTile(ctx, c[0], c[1], c[2]); err != nil {
			t.Fatalf("seed overview %v: %v", c, err)
		}
	}

	// Verify EXPLAIN QUERY PLAN for Status() uses covering index idx_tiles_stats (zero BLOB table scan).
	db, err := sqlutil.OpenQueryOnlySQLite(cache.CachePath())
	if err != nil {
		t.Fatalf("open query-only sqlite: %v", err)
	}
	rows, err := db.Query(`
		EXPLAIN QUERY PLAN
		SELECT
			COALESCE(SUM(CASE WHEN is_empty = 0 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN is_empty != 0 THEN 1 ELSE 0 END), 0),
			COALESCE(MIN(CASE WHEN is_empty = 0 THEN zoom_level END), 0),
			COALESCE(MAX(CASE WHEN is_empty = 0 THEN zoom_level END), 0),
			COALESCE(MAX(cached_at), 0)
		FROM tiles
	`)
	if err != nil {
		_ = db.Close()
		t.Fatalf("EXPLAIN QUERY PLAN: %v", err)
	}
	var planLines []string
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if sErr := rows.Scan(&id, &parent, &notused, &detail); sErr == nil {
			planLines = append(planLines, detail)
		}
	}
	_ = rows.Close()
	_ = db.Close()
	joinedPlan := strings.Join(planLines, " | ")
	if !strings.Contains(joinedPlan, "COVERING INDEX idx_tiles_stats") {
		t.Fatalf("Status() query did not use COVERING INDEX idx_tiles_stats; plan=%q", joinedPlan)
	}

	// Seed 10 high-zoom (z=12) tiles around Prince George to exceed maxEntries=10
	tx12, ty12 := lonLatToTileXY(-122.75, 53.92, 12)
	for i := 0; i < 10; i++ {
		curTime = curTime.Add(time.Minute)
		if _, _, err := cache.GetOrFetchTile(ctx, 12, tx12+i, ty12); err != nil {
			t.Fatalf("seed z12 #%d: %v", i, err)
		}
	}
	cache.pruneIfNeeded()

	st := cache.Status()
	if st.TileCount > cache.maxEntries {
		t.Fatalf("expected LRU pruning to enforce TileCount <= %d, got %d", cache.maxEntries, st.TileCount)
	}
	// All 4 BC Overview tiles (zoom <= 9) must remain pinned even though they had the oldest timestamps!
	for _, c := range overviewCoords {
		found, err := cache.hasCachedTile(ctx, c[0], c[1], c[2])
		if err != nil || !found {
			t.Fatalf("BC overview tile %v was unexpectedly evicted (found=%v err=%v)", c, found, err)
		}
	}
	if cache.MaxCachedZoom() != 12 {
		t.Fatalf("expected MaxCachedZoom=12 after partial high-zoom eviction, got %d", cache.MaxCachedZoom())
	}
}

func TestBGCTileCacheRedirectSecurity(t *testing.T) {
	client := newBGCTileCacheHTTPClient()
	originHTTPS, _ := http.NewRequest(http.MethodGet, "https://tileserver.thebeczone.ca/data/BC_BGC_v13_26/5/4/10.pbf", nil)

	// 1. Block HTTPS -> HTTP downgrade
	httpDowngrade, _ := http.NewRequest(http.MethodGet, "http://tileserver.thebeczone.ca/data/BC_BGC_v13_26/5/4/10.pbf", nil)
	if err := client.CheckRedirect(httpDowngrade, []*http.Request{originHTTPS}); err == nil {
		t.Fatal("expected HTTPS->HTTP redirect downgrade to be blocked")
	}

	// 2. Block remote HTTPS -> loopback HTTP SSRF
	ssrfLoopbackHTTP, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:8080/internal", nil)
	if err := client.CheckRedirect(ssrfLoopbackHTTP, []*http.Request{originHTTPS}); err == nil {
		t.Fatal("expected remote HTTPS -> loopback HTTP redirect to be blocked")
	}

	// 3. Block remote HTTPS -> loopback HTTPS SSRF
	ssrfLoopbackHTTPS, _ := http.NewRequest(http.MethodGet, "https://localhost:8443/internal", nil)
	if err := client.CheckRedirect(ssrfLoopbackHTTPS, []*http.Request{originHTTPS}); err == nil {
		t.Fatal("expected remote HTTPS -> loopback HTTPS redirect to be blocked")
	}

	// 4. Allow remote HTTPS -> remote HTTPS redirect
	validHTTPS, _ := http.NewRequest(http.MethodGet, "https://cdn.thebeczone.ca/data/BC_BGC_v13_26/5/4/10.pbf", nil)
	if err := client.CheckRedirect(validHTTPS, []*http.Request{originHTTPS}); err != nil {
		t.Fatalf("expected remote HTTPS->HTTPS redirect to be allowed, got %v", err)
	}
}

func TestBGCTileCacheMemLRUHotHitsCopySafetyTTLBoundsAndInvalidation(t *testing.T) {
	t.Setenv(BGCTileServerURLEnvVar, "")

	// 1. Verify bumped HTTP/2 connection pool sizing & retry wrapper
	client := newBGCTileCacheHTTPClient()
	var tr *http.Transport
	switch wrapped := client.Transport.(type) {
	case *http.Transport:
		tr = wrapped
	case *retryingTileRoundTripper:
		var ok bool
		tr, ok = wrapped.base.(*http.Transport)
		if !ok {
			t.Fatalf("expected *http.Transport inside retryingTileRoundTripper, got %T", wrapped.base)
		}
	default:
		t.Fatalf("expected *http.Transport or *retryingTileRoundTripper, got %T", client.Transport)
	}
	if tr.MaxIdleConns != 32 || tr.MaxIdleConnsPerHost != 16 || !tr.ForceAttemptHTTP2 || tr.Proxy == nil {
		t.Fatalf("unexpected HTTP transport pool config: MaxIdleConns=%d MaxIdleConnsPerHost=%d ForceAttemptHTTP2=%v ProxySet=%v",
			tr.MaxIdleConns, tr.MaxIdleConnsPerHost, tr.ForceAttemptHTTP2, tr.Proxy != nil)
	}

	dataDir := t.TempDir()
	tileA := makeSyntheticBGCLiveTile(t, "CWHvm1", true)
	tileB := makeSyntheticBGCLiveTile(t, "SBSmk1", true)
	tileC := makeSyntheticBGCLiveTile(t, "ESSFdc1", true)

	var upstreamHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamHits.Add(1)
		switch r.URL.Path {
		case "/tiles/5/4/10.pbf":
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(tileA)
		case "/tiles/5/4/11.pbf":
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(tileB)
		case "/tiles/5/5/10.pbf":
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(tileC)
		case "/tiles/5/3/9.pbf":
			w.WriteHeader(http.StatusNoContent)
		default:
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(tileA)
		}
	}))
	defer srv.Close()

	cache, err := NewBGCTileCache(dataDir, srv.URL+"/tiles/{z}/{x}/{y}.pbf")
	if err != nil {
		t.Fatalf("NewBGCTileCache: %v", err)
	}
	defer cache.Close()

	var clockMu sync.Mutex
	curTime := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	cache.nowFn = func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return curTime
	}

	ctx := context.Background()

	// 2. Fetch tileA once -> populates both SQLite and memLRU; repeat reads hit memLRU with copy safety.
	got1, empty, err := cache.GetOrFetchTile(ctx, 5, 4, 10)
	if err != nil || empty || !bytes.Equal(got1, tileA) {
		t.Fatalf("first fetch tileA failed: len=%d empty=%v err=%v", len(got1), empty, err)
	}
	if _, _, hits, _ := cache.memLRU.stats(); hits != 0 {
		t.Fatalf("expected 0 memLRU hits on initial miss, got %d", hits)
	}
	// Mutate caller slice to verify defensive copy isolation.
	got1[0] ^= 0xff

	got2, empty, err := cache.GetOrFetchTile(ctx, 5, 4, 10)
	if err != nil || empty || !bytes.Equal(got2, tileA) {
		t.Fatalf("second fetch tileA corrupted or missed: empty=%v err=%v", empty, err)
	}
	got2[0] ^= 0xaa
	got3, empty, found, err := cache.GetCachedTile(ctx, 5, 4, 10)
	if err != nil || empty || !found || !bytes.Equal(got3, tileA) {
		t.Fatalf("third cached read tileA failed: found=%v empty=%v err=%v", found, empty, err)
	}
	if entries, curBytes, hits, _ := cache.memLRU.stats(); entries != 1 || curBytes != int64(len(tileA)) || hits != 2 {
		t.Fatalf("unexpected memLRU stats after hot hits: entries=%d bytes=%d hits=%d", entries, curBytes, hits)
	}
	if upstreamHits.Load() != 1 {
		t.Fatalf("expected strictly 1 upstream fetch, got %d", upstreamHits.Load())
	}

	// 3. Empty marker caching in memLRU & TTL expiry
	if _, empty, err := cache.GetOrFetchTile(ctx, 5, 3, 9); err != nil || !empty {
		t.Fatalf("empty tile fetch failed: empty=%v err=%v", empty, err)
	}
	if _, empty, found, err := cache.GetCachedTile(ctx, 5, 3, 9); err != nil || !empty || !found {
		t.Fatalf("empty tile hot hit failed: found=%v empty=%v err=%v", found, empty, err)
	}
	if _, _, hits, _ := cache.memLRU.stats(); hits != 3 {
		t.Fatalf("expected memLRU hit for unexpired empty marker (hits=3), got %d", hits)
	}
	clockMu.Lock()
	curTime = curTime.Add(BGCTileEmptyTTL + time.Second)
	clockMu.Unlock()
	if _, _, found, err := cache.GetCachedTile(ctx, 5, 3, 9); err != nil || found {
		t.Fatalf("expected expired empty marker miss in memLRU & SQLite, got found=%v err=%v", found, err)
	}

	// 4. Cold second instance warms memLRU from SQLite on first read, then serves from memLRU on second read,
	//    without poisoning unprobed MaxCachedZoom() when reading a lower-zoom tile first.
	tx12Seed, ty12Seed := lonLatToTileXY(-122.75, 53.92, 12)
	if _, _, err := cache.GetOrFetchTile(ctx, 12, tx12Seed, ty12Seed); err != nil {
		t.Fatalf("seed z12 tile before reopen: %v", err)
	}
	cache2, err := NewBGCTileCache(dataDir, srv.URL+"/tiles/{z}/{x}/{y}.pbf")
	if err != nil {
		t.Fatalf("second NewBGCTileCache: %v", err)
	}
	if got, empty, found, err := cache2.GetCachedTile(ctx, 5, 4, 10); err != nil || empty || !found || !bytes.Equal(got, tileA) {
		t.Fatalf("cold SQLite read failed: found=%v empty=%v err=%v", found, empty, err)
	}
	if _, _, hits, misses := cache2.memLRU.stats(); hits != 0 || misses != 1 {
		t.Fatalf("expected 0 hits / 1 miss on cold SQLite read, got hits=%d misses=%d", hits, misses)
	}
	if got, empty, found, err := cache2.GetCachedTile(ctx, 5, 4, 10); err != nil || empty || !found || !bytes.Equal(got, tileA) {
		t.Fatalf("warm memLRU read failed: found=%v empty=%v err=%v", found, empty, err)
	}
	if _, _, hits, _ := cache2.memLRU.stats(); hits != 1 {
		t.Fatalf("expected 1 memLRU hit after SQLite warm-up, got %d", hits)
	}
	if maxZ := cache2.MaxCachedZoom(); maxZ != 12 {
		t.Fatalf("MaxCachedZoom after reading z=5 on reopened DB = %d, want 12", maxZ)
	}
	// Close() clears memLRU and returns closed error on subsequent reads.
	if err := cache2.Close(); err != nil {
		t.Fatalf("cache2.Close: %v", err)
	}
	if entries, curBytes, _, _ := cache2.memLRU.stats(); entries != 0 || curBytes != 0 {
		t.Fatalf("expected memLRU cleared on Close, got entries=%d bytes=%d", entries, curBytes)
	}
	if _, _, _, err := cache2.GetCachedTile(ctx, 5, 4, 10); err == nil {
		t.Fatal("expected closed error after Close()")
	}

	// 5. Entry ceiling & LRU ordering + byte ceiling enforcement
	smallLRU := newBGCTileMemLRU(2, int64(len(tileA)+len(tileB)+len(tileC)))
	now := time.Now().UTC()
	var gen atomic.Uint64
	kA := bgcTileKey{z: 5, x: 4, y: 10}
	kB := bgcTileKey{z: 5, x: 4, y: 11}
	kC := bgcTileKey{z: 5, x: 5, y: 10}
	smallLRU.putIfGen(0, &gen, kA, tileA, false, now.Unix())
	smallLRU.putIfGen(0, &gen, kB, tileB, false, now.Unix())
	// Touch kA so kB becomes least recently used.
	if _, _, hit := smallLRU.get(0, kA, now, 5); !hit {
		t.Fatal("expected hit on kA")
	}
	smallLRU.putIfGen(0, &gen, kC, tileC, false, now.Unix())
	if _, _, hit := smallLRU.get(0, kB, now, 5); hit {
		t.Fatal("expected kB to be evicted as LRU")
	}
	if _, _, hit := smallLRU.get(0, kA, now, 5); !hit {
		t.Fatal("expected recently touched kA to remain cached")
	}
	if _, _, hit := smallLRU.get(0, kC, now, 5); !hit {
		t.Fatal("expected newly inserted kC to be cached")
	}
	// Byte ceiling strictly enforced & oversized single tile skipped.
	byteBounded := newBGCTileMemLRU(16, int64(len(tileA)))
	byteBounded.putIfGen(0, &gen, kA, tileA, false, now.Unix())
	byteBounded.putIfGen(0, &gen, kB, tileB, false, now.Unix())
	if entries, curBytes, _, _ := byteBounded.stats(); entries > 1 || curBytes > int64(len(tileA)) {
		t.Fatalf("byte ceiling violated: entries=%d bytes=%d cap=%d", entries, curBytes, len(tileA))
	}
	oversized := bytes.Repeat([]byte{'Z'}, len(tileA)+10)
	byteBounded.putIfGen(0, &gen, kC, oversized, false, now.Unix())
	if _, _, hit := byteBounded.get(0, kC, now, 5); hit {
		t.Fatal("expected tile larger than maxBytes not to be cached")
	}

	// 6. Clear() bumps generation and atomically invalidates memLRU
	if _, _, err := cache.GetOrFetchTile(ctx, 5, 4, 11); err != nil {
		t.Fatalf("fetch tileB: %v", err)
	}
	if _, err := cache.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if _, _, found, err := cache.GetCachedTile(ctx, 5, 4, 10); err != nil || found {
		t.Fatalf("expected tileA miss immediately after Clear, got found=%v err=%v", found, err)
	}
	if _, _, found, err := cache.GetCachedTile(ctx, 5, 4, 11); err != nil || found {
		t.Fatalf("expected tileB miss immediately after Clear, got found=%v err=%v", found, err)
	}

	// 7. SQLite pruneIfNeeded() eviction bumps generation and evicts only pruned keys from memLRU (keeping hot tiles intact)
	cache.maxEntries = 4
	tx12, ty12 := lonLatToTileXY(-122.75, 53.92, 12)
	for i := 0; i < 6; i++ {
		clockMu.Lock()
		curTime = curTime.Add(time.Minute)
		clockMu.Unlock()
		if _, _, err := cache.GetOrFetchTile(ctx, 12, tx12+i, ty12); err != nil {
			t.Fatalf("seed z12 #%d: %v", i, err)
		}
	}
	genBeforePrune := cache.Generation()
	cache.pruneIfNeeded()
	if cache.Generation() <= genBeforePrune {
		t.Fatalf("expected pruneIfNeeded to bump generation (before=%d after=%d)", genBeforePrune, cache.Generation())
	}
	if entries, _, _, _ := cache.memLRU.stats(); entries == 0 {
		t.Fatalf("expected non-evicted hot tiles to remain in memLRU after pruneIfNeeded, got entries=0")
	}
	// Oldest evicted z12 tile must not be served stale from memLRU.
	if _, _, found, err := cache.GetCachedTile(ctx, 12, tx12, ty12); err != nil || found {
		t.Fatalf("expected evicted oldest z12 tile to miss after pruneIfNeeded, got found=%v err=%v", found, err)
	}
	// Newest non-evicted z12 tile must still hit memLRU without SQLite I/O.
	if _, _, found, err := cache.GetCachedTile(ctx, 12, tx12+5, ty12); err != nil || !found {
		t.Fatalf("expected surviving z12 tile to remain cached after pruneIfNeeded, got found=%v err=%v", found, err)
	}

	// 8. Monotonic generation: stale gen < m.gen calls (get/has/invalidate/putIfGen) must never roll m.gen backwards
	//    or wipe valid entries stored at a newer generation.
	monoLRU := newBGCTileMemLRU(16, int64(len(tileA)*4))
	var monoGen atomic.Uint64
	monoGen.Store(2)
	monoLRU.putIfGen(2, &monoGen, kA, tileA, false, now.Unix())

	if _, _, hit := monoLRU.get(1, kA, now, 5); hit {
		t.Fatal("stale get(gen=1) must miss when m.gen=2")
	}
	if monoLRU.has(1, kA, now, 5) {
		t.Fatal("stale has(gen=1) must return false when m.gen=2")
	}
	monoLRU.invalidate(1)
	monoLRU.putIfGen(1, nil, kB, tileB, false, now.Unix())
	monoLRU.putIfGen(1, nil, kA, bytes.Repeat([]byte{'X'}, len(tileA)*5), false, now.Unix())

	// Newer gen=2 entry kA must still be intact and m.gen must remain 2.
	if got, empty, hit := monoLRU.get(2, kA, now, 5); !hit || empty || !bytes.Equal(got, tileA) {
		t.Fatalf("stale gen=1 operations rolled back or cleared gen=2 entry kA: hit=%v empty=%v len=%d", hit, empty, len(got))
	}
	if monoLRU.has(2, kB, now, 5) {
		t.Fatal("stale putIfGen(gen=1) should not have inserted kB into gen=2")
	}
	// Advancing invalidate(2) (gen >= m.gen) DOES clear gen=2 cleanly.
	monoLRU.invalidate(2)
	if entries, curBytes, _, _ := monoLRU.stats(); entries != 0 || curBytes != 0 {
		t.Fatalf("invalidate(2) should clear gen=2, got entries=%d bytes=%d", entries, curBytes)
	}
}

func TestBGCTileCacheMemLRUConcurrentRace(t *testing.T) {
	t.Setenv(BGCTileServerURLEnvVar, "")
	dataDir := t.TempDir()
	tileBytes := makeSyntheticBGCLiveTile(t, "CWHvm1", true)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Encoding", "gzip")
		_, _ = w.Write(tileBytes)
	}))
	defer srv.Close()

	cache, err := NewBGCTileCache(dataDir, srv.URL+"/tiles/{z}/{x}/{y}.pbf")
	if err != nil {
		t.Fatalf("NewBGCTileCache: %v", err)
	}
	defer cache.Close()
	cache.maxEntries = 12

	tx12, ty12 := lonLatToTileXY(-122.75, 53.92, 12)
	ctx := context.Background()

	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				x := tx12 + (worker+i)%8
				_, _, _ = cache.GetOrFetchTile(ctx, 12, x, ty12)
				_, _, _, _ = cache.GetCachedTile(ctx, 12, x, ty12)
				_, _ = cache.hasCachedTile(ctx, 12, x, ty12)
				if i%7 == 0 && worker == 0 {
					_, _ = cache.Clear()
				}
				if i%5 == 0 && worker == 1 {
					cache.pruneIfNeeded()
				}
			}
		}(g)
	}
	wg.Wait()
}
