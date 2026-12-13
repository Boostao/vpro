package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	lifecyclepkg "github.com/boostao/vpro/app/internal/lifecycle"
	spatialpkg "github.com/boostao/vpro/app/internal/spatial"
)

func TestSpatialServiceBGCTileCacheRPCsAndHandlerWiring(t *testing.T) {
	// Minimal gzipped payload for local test tile server
	var gzBuf bytes.Buffer
	zw := gzip.NewWriter(&gzBuf)
	_, _ = zw.Write([]byte("synthetic-pbf-payload"))
	_ = zw.Close()
	tilePayload := gzBuf.Bytes()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".pbf") {
			w.Header().Set("Content-Type", "application/x-protobuf")
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(tilePayload)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	dataDir := t.TempDir()
	configDir := t.TempDir()
	refs := openReferenceCatalogBundle(dataDir)
	cloud := NewCloudSyncManager(configDir)
	closeSvc, err := lifecyclepkg.NewCloseService(func(string) bool { return false }, func() {})
	if err != nil {
		refs.Close()
		cloud.Close()
		t.Fatalf("NewCloseService: %v", err)
	}

	envLookup := func(key string) (string, bool) {
		if key == spatialpkg.BGCTileServerURLEnvVar {
			return srv.URL + "/data/BC_BGC_v13_26/{z}/{x}/{y}.pbf", true
		}
		return "", false
	}

	services, graph := buildDesktopServices(dataDir, configDir, refs, cloud, closeSvc, envLookup)
	t.Cleanup(func() {
		graph.tracker.shutdown(refs, cloud)
		if graph.bgcTileCache != nil {
			_ = graph.bgcTileCache.Close()
		}
	})

	spatialSvc := findRegisteredService[SpatialService](t, services)
	ctx := context.Background()

	// 1. Initial status is available with 0 tiles and custom upstream URL from lookupEnv
	st0, err := spatialSvc.GetBGCTileCacheStatus(ctx)
	if err != nil {
		t.Fatalf("GetBGCTileCacheStatus: %v", err)
	}
	if !st0.Available || st0.TileCount != 0 || st0.OverviewCached || !strings.HasPrefix(st0.UpstreamURL, srv.URL) {
		t.Fatalf("unexpected initial BGC tile cache status: %+v", st0)
	}

	// 2. PreCacheBGCArea caches a fieldwork bounding box cleanly
	areaRes, err := spatialSvc.PreCacheBGCArea(ctx, -123.6, 48.35, -123.2, 48.6, 9)
	if err != nil {
		t.Fatalf("PreCacheBGCArea: %v", err)
	}
	if areaRes.Downloaded == 0 || areaRes.Failed != 0 || areaRes.Status.TileCount != areaRes.Downloaded {
		t.Fatalf("unexpected PreCacheBGCArea result: %+v", areaRes)
	}

	// 3. Asset handler serves /bgc-tiles/{z}/{x}/{y}.pbf from the shared cache with negotiated gzip & Vary
	hdl := NewDynamicPMTilesAssetHandler(http.NotFoundHandler(), dataDir, graph.tracker.currentExtraDirs, graph.bgcTileCache)
	rec := httptest.NewRecorder()
	reqGz := httptest.NewRequest(http.MethodGet, "/bgc-tiles/5/4/10.pbf", nil)
	reqGz.Header.Set("Accept-Encoding", "gzip")
	hdl.ServeHTTP(rec, reqGz)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Encoding") != "gzip" ||
		!strings.Contains(rec.Header().Get("Vary"), "Accept-Encoding") || !bytes.Equal(rec.Body.Bytes(), tilePayload) {
		t.Fatalf("asset handler /bgc-tiles gzip response unexpected: code=%d headers=%+v len=%d", rec.Code, rec.Header(), rec.Body.Len())
	}
	recPlain := httptest.NewRecorder()
	hdl.ServeHTTP(recPlain, httptest.NewRequest(http.MethodGet, "/bgc-tiles/5/4/10.pbf", nil))
	if recPlain.Code != http.StatusOK || recPlain.Header().Get("Content-Encoding") != "" ||
		!strings.Contains(recPlain.Header().Get("Vary"), "Accept-Encoding") || recPlain.Body.String() != "synthetic-pbf-payload" {
		t.Fatalf("asset handler /bgc-tiles non-gzip response unexpected: code=%d headers=%+v body=%q", recPlain.Code, recPlain.Header(), recPlain.Body.String())
	}

	// 4. PreCacheBGCOverview populates BC overview and sets OverviewCached=true
	ovRes, err := spatialSvc.PreCacheBGCOverview(ctx)
	if err != nil {
		t.Fatalf("PreCacheBGCOverview: %v", err)
	}
	if ovRes.Failed != 0 || !ovRes.Status.OverviewCached {
		t.Fatalf("unexpected PreCacheBGCOverview result: %+v", ovRes)
	}

	// 5. ClearBGCTileCache empties the cache cleanly
	cleared, err := spatialSvc.ClearBGCTileCache(ctx)
	if err != nil {
		t.Fatalf("ClearBGCTileCache: %v", err)
	}
	if cleared.TileCount != 0 || cleared.OverviewCached {
		t.Fatalf("expected cleared tile cache, got %+v", cleared)
	}

	// 6. Existing GetBGCMapSyncStatus remains intact
	syncSt, err := spatialSvc.GetBGCMapSyncStatus(ctx)
	if err != nil || syncSt.ArchiveName != spatialpkg.PMTilesBGCArchiveName {
		t.Fatalf("GetBGCMapSyncStatus regressed: status=%+v err=%v", syncSt, err)
	}
}
