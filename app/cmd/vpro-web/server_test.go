package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/boostao/vpro/app/internal/authserver"
	"github.com/boostao/vpro/app/internal/spatial"
)

func newTestDevSampleServer(t *testing.T, mutateCfg func(*WebConfig)) *WebServer {
	t.Helper()
	shared, err := getSharedDevSampleFixture()
	if err != nil {
		t.Fatalf("shared dev-sample snapshot failed: %v", err)
	}
	exportDir := t.TempDir()
	stageSharedRefCatalogs(t, exportDir, shared.refFiles)
	cfg := WebConfig{
		Env:               "dev",
		ListenAddr:        ":0",
		InternalAddr:      "127.0.0.1:0",
		DataDir:           shared.snapshotDir,
		PMTilesDir:        t.TempDir(),
		ExportDir:         exportDir,
		ExportConcurrency: 3,
		ExportTimeout:     120 * time.Second,
		RConcurrency:      2,
		RTimeout:          60 * time.Second,
		PoolSlots:         2,
		MaxPools:          16,
		CacheMaxMB:        32,
	}
	if mutateCfg != nil {
		mutateCfg(&cfg)
	}
	srv, err := NewWebServer(context.Background(), cfg)
	if err != nil {
		t.Fatalf("NewWebServer failed: %v", err)
	}
	t.Cleanup(srv.Close)
	return srv
}

func doRPC(t *testing.T, handler http.Handler, sessionID, service, method string, args ...any) *httptest.ResponseRecorder {
	t.Helper()
	if args == nil {
		args = []any{}
	}
	body, err := json.Marshal(map[string]any{"args": args})
	if err != nil {
		t.Fatalf("marshal rpc args: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/rpc/"+service+"/"+method, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if sessionID != "" {
		req.Header.Set("X-VPro-Session", sessionID)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func decodeRPCResult[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var env struct {
		Result T `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode rpc result: %v (body=%s)", err, rec.Body.String())
	}
	return env.Result
}

func decodeDownloadResponse(t *testing.T, rec *httptest.ResponseRecorder) (outcome json.RawMessage, downloadURL, filename string) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200 for download RPC, got %d: %s", rec.Code, rec.Body.String())
	}
	var env struct {
		Outcome     json.RawMessage `json:"outcome"`
		DownloadURL string          `json:"downloadUrl"`
		Filename    string          `json:"filename"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode download response: %v (body=%s)", err, rec.Body.String())
	}
	if env.DownloadURL == "" || !strings.HasPrefix(env.DownloadURL, "/api/downloads/") {
		t.Fatalf("expected /api/downloads/... url, got %q", env.DownloadURL)
	}
	if env.Filename == "" {
		t.Fatalf("expected non-empty filename")
	}
	return env.Outcome, env.DownloadURL, env.Filename
}

func TestDirectImportsNoWailsOrAccessReader(t *testing.T) {
	t.Parallel()
	listArgs := []string{"list"}
	if testBuildTags != "" {
		listArgs = append(listArgs, "-tags", testBuildTags)
	}
	listArgs = append(listArgs, "-f", `{{join .Imports "\n"}}`, "./cmd/vpro-web")
	cmd := exec.Command("go", listArgs...)
	cmd.Dir = "../.."
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list imports failed: %v\n%s", err, string(out))
	}
	for _, line := range strings.Split(string(out), "\n") {
		imp := strings.TrimSpace(line)
		if strings.Contains(imp, "github.com/wailsapp/wails") ||
			strings.Contains(imp, "github.com/boostao/vpro/app/internal/accessreader") {
			t.Fatalf("cmd/vpro-web directly imports forbidden package %q", imp)
		}
	}
}

func TestConfigEnvContract(t *testing.T) {
	t.Parallel()
	envMap := map[string]string{
		"VPRO_WEB_ENV":                  "prod",
		"VPRO_WEB_LISTEN_ADDR":          ":8081",
		"VPRO_WEB_INTERNAL_ADDR":        "127.0.0.1:9091",
		"VPRO_WEB_DATA_DIR":             "/srv/vpro/data/current",
		"VPRO_WEB_PMTILES_DIR":          "/pmtiles",
		"VPRO_WEB_PMTILES_CDN_BASE_URL": "https://cdn.example.com/pmtiles/",
		"VPRO_WEB_PICTURES_DIR":         "/pictures",
		"VPRO_WEB_VPICS_PATH":           "/pictures/VPics.db",
		"VPRO_WEB_EXPORT_DIR":           "/tmp/vpro-exports",
		"VPRO_WEB_EXPORT_CONCURRENCY":   "4",
		"VPRO_WEB_EXPORT_TIMEOUT":       "90s",
		"VPRO_WEB_R_CONCURRENCY":        "2",
		"VPRO_WEB_R_TIMEOUT":            "180s",
		"VPRO_WEB_POOL_SLOTS":           "8",
		"VPRO_WEB_MAX_POOLS":            "20",
		"VPRO_WEB_CACHE_MAX_MB":         "128",
	}
	lookup := func(k string) (string, bool) { v, ok := envMap[k]; return v, ok }
	cfg, err := LoadWebConfig(lookup, false)
	if err != nil {
		t.Fatalf("LoadWebConfig failed: %v", err)
	}
	if cfg.Env != "prod" || cfg.ListenAddr != ":8081" || cfg.InternalAddr != "127.0.0.1:9091" {
		t.Fatalf("unexpected addr/env config: %+v", cfg)
	}
	if cfg.PMTilesCDNBaseURL != "https://cdn.example.com/pmtiles" {
		t.Fatalf("expected trimmed CDN URL, got %q", cfg.PMTilesCDNBaseURL)
	}
	if cfg.ExportConcurrency != 4 || cfg.ExportTimeout != 90*time.Second ||
		cfg.RConcurrency != 2 || cfg.RTimeout != 180*time.Second ||
		cfg.PoolSlots != 8 || cfg.MaxPools != 20 || cfg.CacheMaxMB != 128 {
		t.Fatalf("unexpected concurrency/cache config: %+v", cfg)
	}

	// Missing VPRO_WEB_DATA_DIR without --dev-sample must fail.
	if _, err := LoadWebConfig(func(string) (string, bool) { return "", false }, false); err == nil {
		t.Fatal("expected error when VPRO_WEB_DATA_DIR is missing and devSample=false")
	}
	// With --dev-sample, defaults should succeed.
	devCfg, err := LoadWebConfig(func(string) (string, bool) { return "", false }, true)
	if err != nil {
		t.Fatalf("LoadWebConfig(devSample=true) failed: %v", err)
	}
	if devCfg.ListenAddr != ":8080" || devCfg.InternalAddr != "127.0.0.1:9090" ||
		devCfg.ExportConcurrency != 3 || devCfg.RConcurrency != 2 ||
		devCfg.PoolSlots != 6 || devCfg.MaxPools != 16 || devCfg.CacheMaxMB != 256 {
		t.Fatalf("unexpected default config: %+v", devCfg)
	}
	// Invalid env must fail.
	if _, err := LoadWebConfig(func(k string) (string, bool) {
		if k == "VPRO_WEB_ENV" {
			return "staging", true
		}
		return "", false
	}, true); err == nil {
		t.Fatal("expected error for invalid VPRO_WEB_ENV")
	}
}

func TestAllowlist100PercentCoverageAnd403Rejection(t *testing.T) {
	t.Parallel()
	srv := sharedTestDevSampleServer(t)
	al, err := LoadWebRPCAllowlist()
	if err != nil {
		t.Fatalf("LoadWebRPCAllowlist: %v", err)
	}

	total := 0
	counts := map[string]int{}
	for svc, methods := range al.Services {
		for method, kind := range methods {
			total++
			counts[kind]++
			if !srv.router.HasHandler(svc, method) {
				t.Errorf("allowlisted method %s.%s (%s) has no registered handler", svc, method, kind)
			}
		}
	}
	if total != 314 {
		t.Fatalf("expected 314 allowlisted methods, got %d", total)
	}
	if srv.router.RegisteredCount() != total {
		t.Fatalf("registered count %d != allowlist total %d", srv.router.RegisteredCount(), total)
	}
	if counts["rpc"] != 236 || counts["prefs"] != 50 || counts["download"] != 28 {
		t.Fatalf("unexpected kind breakdown: %+v", counts)
	}

	pub := srv.PublicHandler()
	forbiddenRPCs := [][2]string{
		{"ContextService", "CreatePlot"},
		{"ContextService", "UpdatePlot"},
		{"ContextService", "SaveVegRecord"},
		{"ContextService", "DeleteVegRecord"},
		{"ContextService", "ListAuditEntries"},
		{"ContextService", "ListAuditReadEntries"},
		{"ContextService", "RestoreSelectedAuditRecords"},
		{"ContextService", "GetUserSetup"},
		{"ContextService", "SetUserName"},
		{"ContextService", "InspectExternalSQLiteFile"},
		{"ContextService", "ChooseAccessDatabaseFile"},
		{"ContextService", "RevealInFileExplorer"},
		{"ContextService", "SyncCloudProject"},
		{"ContextService", "CreateNewProject"},
		{"EnvironmentReportService", "PromoteClusterCandidateToSU"},
		{"VegetationReportService", "SaveSummaryVegetationFieldList"},
		{"ClassificationService", "AssignPlotsToSiteUnit"},
		{"ClassificationService", "CreateSUTable"},
		{"ClassificationService", "AddHierarchyNode"},
		{"ClassificationService", "ReassignSynthesisPlotUnit"},
		{"ClassificationService", "SaveUserSiteUnitEntry"},
		{"ImportExportService", "ImportAccessProject"},
		{"ImportExportService", "InspectAccessDatabase"},
		{"ImportExportService", "ImportTurboVeg"},
		{"ImportExportService", "CreateLumpTable"},
		{"ImportExportService", "DeleteLumpTable"},
		{"ImportExportService", "MaterializeLumpSpec"},
		{"DatasheetService", "ApplyDatasheetEdits"},
		{"DatasheetService", "InsertDatasheetChildRow"},
		{"DatasheetService", "DeleteDatasheetChildRow"},
		{"LifecycleService", "ResetStartupToSample"},
		{"LifecycleService", "ConfirmClose"},
		{"LifecycleService", "GetUserLogReview"},
		{"PictureService", "CreatePicture"},
		{"PictureService", "DeletePicture"},
		{"PictureService", "SaveMetadata"},
		{"SpatialService", "ApplySpatialAttributes"},
		{"SpatialService", "AssignSpatialAOIToSU"},
		{"ValidationService", "ApplyOptimizeVeg"},
		{"ValidationService", "QuarantineOrphanRecords"},
		{"HelpService", "ResetWorkspaceToSample"},
		{"CloseService", "ConfirmClose"},
		// Newly landed Wave 1 mutating, auth, workspace, spreadsheet-launch & dialog RPCs (strictly excluded)
		{"PlotEntryService", "EnsureMensurationTables"},
		{"PlotEntryService", "SaveTreePlot"},
		{"PlotEntryService", "DeleteTreePlot"},
		{"PlotEntryService", "SaveTreeRow"},
		{"PlotEntryService", "DeleteTreeRow"},
		{"ContextService", "AttachWorkspaceResource"},
		{"ContextService", "UnattachWorkspaceResource"},
		{"ContextService", "CreateWorkspaceResource"},
		{"ContextService", "ChooseAttachableFile"},
		{"ContextService", "BeginOIDCSignIn"},
		{"ContextService", "CompleteDevEvaluationSignIn"},
		{"ContextService", "RegisterAccount"},
		{"ContextService", "SignInWithPassword"},
		{"ContextService", "RequestPasswordReset"},
		{"ContextService", "ConfirmPasswordReset"},
		{"ContextService", "ListAuthUsers"},
		{"ContextService", "UpdateAuthUserRole"},
		{"ContextService", "SetAuthUserDisabled"},
		{"ContextService", "SignOut"},
		{"ContextService", "RecordAppActivity"},
		{"ContextService", "SetSpreadsheetAppPreference"},
		{"ContextService", "OpenReportInSpreadsheet"},
		{"ImportExportService", "ChooseVPro64ExportFile"},
		{"SpatialService", "SyncLatestBGCMap"},
		{"SpatialService", "GetBGCTileCacheStatus"},
		{"SpatialService", "PreCacheBGCOverview"},
		{"SpatialService", "PreCacheBGCArea"},
		{"SpatialService", "ClearBGCTileCache"},
		{"VegetationReportService", "SetSpreadsheetAppPreference"},
		{"VegetationReportService", "OpenReportInSpreadsheet"},
		{"EnvironmentReportService", "SetSpreadsheetAppPreference"},
		{"EnvironmentReportService", "OpenReportInSpreadsheet"},
		// Newly landed Wave 2A mutating & desktop-only RPCs (strictly excluded)
		{"ContextService", "CopyPlot"},
		{"ImportExportService", "ImportAccessStandaloneMensuration"},
		{"ImportExportService", "ImportAccessStandaloneSU"},
		{"ImportExportService", "ImportAccessStandaloneHierarchy"},
		{"LifecycleService", "GetUserSettings"},
		{"LifecycleService", "SaveUserSettings"},
		{"LifecycleService", "DetectRscriptPath"},
		{"LifecycleService", "TestRscriptPath"},
		{"LifecycleService", "ChooseDirectory"},
		{"LifecycleService", "OpenFileInDefaultApp"},
		{"LifecycleService", "OpenFileWithOSDefault"},
		// Newly landed Option C Wave 2A mutating & desktop-only filesystem RPCs (strictly excluded)
		{"ClassificationService", "ApplyAttributeLump"},
		{"ClassificationService", "SetHierarchyBreaksOnChildren"},
		{"ClassificationService", "SaveHierarchyUnderNode"},
		{"ClassificationService", "MergeHierarchyTables"},
		{"PictureService", "ScanBulkPhotoFolder"},
		{"PictureService", "ImportBulkPhotos"},
		{"PictureService", "UndoBulkPhotoImport"},
	}

	for _, pair := range forbiddenRPCs {
		rec := doRPC(t, pub, "sec-sess", pair[0], pair[1])
		if rec.Code != http.StatusForbidden {
			t.Errorf("expected 403 Forbidden for %s.%s, got %d (%s)", pair[0], pair[1], rec.Code, rec.Body.String())
		}
		var errBody map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil || errBody["error"] == "" {
			t.Errorf("expected JSON error body for %s.%s, got %q", pair[0], pair[1], rec.Body.String())
		}
	}
}

func TestExternalPathTraversalGuardsAndExportDestinationOverride(t *testing.T) {
	t.Parallel()
	srv := sharedTestDevSampleServer(t)
	pub := srv.PublicHandler()

	// Acquire a valid contextID via ContextService.GetState.
	stateRec := doRPC(t, pub, "guard-sess", "ContextService", "GetState")
	state := decodeRPCResult[struct {
		ContextID string `json:"contextId"`
	}](t, stateRec)
	if state.ContextID == "" {
		t.Fatal("expected non-empty stateless contextId")
	}

	// 1. Reject external paths on ListPlotProfileSources, DiscoverLumpTables, GetLumpTableRows, PreviewLumpImpact.
	traversalChecks := []struct {
		service string
		method  string
		args    []any
	}{
		{"ContextService", "ListPlotProfileSources", []any{state.ContextID, "/etc/passwd"}},
		{"ClassificationService", "ListPlotProfileSources", []any{state.ContextID, "../../Sample.db"}},
		{"ImportExportService", "DiscoverLumpTables", []any{state.ContextID, []string{"/etc/passwd"}}},
		{"ImportExportService", "GetLumpTableRows", []any{state.ContextID, "Any_Lump", "/etc/passwd"}},
		{"ImportExportService", "PreviewLumpImpact", []any{state.ContextID, "Any_Lump", "../../evil.db"}},
		{"ContextService", "SwitchContext", []any{state.ContextID, map[string]any{"project": "Sample", "projectPath": "/etc/passwd", "su": "None", "hierarchy": "None"}}},
		{"ClassificationService", "ComputeSynthesisSnapshot", []any{state.ContextID, map[string]any{"lumpDbPath": "/etc/passwd"}}},
		{"ImportExportService", "ExportLongTidyCSV", []any{state.ContextID, map[string]any{"lumpDbPath": "/etc/passwd"}}},
	}
	for _, tc := range traversalChecks {
		rec := doRPC(t, pub, "guard-sess", tc.service, tc.method, tc.args...)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s.%s with external path: expected 403, got %d (%s)", tc.service, tc.method, rec.Code, rec.Body.String())
		}
	}

	// 2. Client-supplied outputPath / destinationPath on export downloads MUST be ignored,
	// never written on disk, and served strictly via /api/downloads/{token} (single-use!).
	forbiddenTargetDir := t.TempDir()
	evilPath := filepath.Join(forbiddenTargetDir, "must-not-exist.csv")

	expRec := doRPC(t, pub, "guard-sess", "ImportExportService", "ExportLongTidyCSV",
		state.ContextID,
		map[string]any{"destinationPath": evilPath},
	)
	_, dlURL, filename := decodeDownloadResponse(t, expRec)
	if !strings.HasSuffix(filename, ".csv") {
		t.Fatalf("expected .csv filename, got %q", filename)
	}
	if _, err := os.Stat(evilPath); !os.IsNotExist(err) {
		t.Fatalf("SECURITY FAILURE: client-supplied destinationPath %q was created!", evilPath)
	}

	// Download succeeds once with attachment header & CSV content.
	dlReq := httptest.NewRequest(http.MethodGet, dlURL, nil)
	dlRec := httptest.NewRecorder()
	pub.ServeHTTP(dlRec, dlReq)
	if dlRec.Code != http.StatusOK {
		t.Fatalf("GET %s failed: %d %s", dlURL, dlRec.Code, dlRec.Body.String())
	}
	if cd := dlRec.Header().Get("Content-Disposition"); !strings.Contains(cd, "attachment") {
		t.Fatalf("expected Content-Disposition attachment, got %q", cd)
	}
	if ct := dlRec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Fatalf("expected text/csv content type, got %q", ct)
	}
	if len(dlRec.Body.Bytes()) == 0 {
		t.Fatal("downloaded CSV was empty")
	}

	// Second fetch of the same single-use download token MUST return 404.
	dlRec2 := httptest.NewRecorder()
	pub.ServeHTTP(dlRec2, httptest.NewRequest(http.MethodGet, dlURL, nil))
	if dlRec2.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on second download of single-use token, got %d", dlRec2.Code)
	}

	// Verify GeoPackage export also ignores malicious destinationPath & produces valid SQLite GeoPackage.
	evilGpkg := filepath.Join(forbiddenTargetDir, "must-not-exist.gpkg")
	gpkgRec := doRPC(t, pub, "guard-sess", "ImportExportService", "ExportGeoPackage",
		state.ContextID,
		map[string]any{"destinationPath": evilGpkg, "crs": "EPSG:3005", "includeAttributeTables": true, "includeUnlocatedPlots": true},
	)
	_, gpkgURL, _ := decodeDownloadResponse(t, gpkgRec)
	if _, err := os.Stat(evilGpkg); !os.IsNotExist(err) {
		t.Fatalf("SECURITY FAILURE: client-supplied GeoPackage path %q was created!", evilGpkg)
	}
	gpkgDL := httptest.NewRecorder()
	pub.ServeHTTP(gpkgDL, httptest.NewRequest(http.MethodGet, gpkgURL, nil))
	if gpkgDL.Code != http.StatusOK || !bytes.HasPrefix(gpkgDL.Body.Bytes(), []byte("SQLite format 3\x00")) {
		t.Fatalf("expected valid SQLite GeoPackage download, got status=%d len=%d", gpkgDL.Code, gpkgDL.Body.Len())
	}

	// Verify VPro64 SQLite export also ignores malicious destinationPath & produces valid SQLite database.
	evilVPro64 := filepath.Join(forbiddenTargetDir, "must-not-exist-vpro64.db")
	vpro64Rec := doRPC(t, pub, "guard-sess", "ImportExportService", "ExportVPro64Database",
		state.ContextID,
		map[string]any{"destinationPath": evilVPro64, "includeActiveSU": true},
	)
	_, vpro64URL, vpro64Filename := decodeDownloadResponse(t, vpro64Rec)
	if !strings.HasSuffix(vpro64Filename, ".db") {
		t.Fatalf("expected .db filename, got %q", vpro64Filename)
	}
	if _, err := os.Stat(evilVPro64); !os.IsNotExist(err) {
		t.Fatalf("SECURITY FAILURE: client-supplied VPro64 export path %q was created!", evilVPro64)
	}
	vpro64DL := httptest.NewRecorder()
	pub.ServeHTTP(vpro64DL, httptest.NewRequest(http.MethodGet, vpro64URL, nil))
	if vpro64DL.Code != http.StatusOK || !bytes.HasPrefix(vpro64DL.Body.Bytes(), []byte("SQLite format 3\x00")) {
		t.Fatalf("expected valid SQLite VPro64 download, got status=%d len=%d", vpro64DL.Code, vpro64DL.Body.Len())
	}

	// Verify newly allowlisted read-only Wave 1 RPCs execute cleanly on dev-sample snapshot.
	mensRec := doRPC(t, pub, "guard-sess", "PlotEntryService", "GetPlotMensuration", state.ContextID, "108050")
	if mensRec.Code != http.StatusOK {
		t.Fatalf("PlotEntryService.GetPlotMensuration failed: %d %s", mensRec.Code, mensRec.Body.String())
	}
	filterOptsRec := doRPC(t, pub, "guard-sess", "SpatialService", "GetBECMasterFilterOptions", state.ContextID)
	if filterOptsRec.Code != http.StatusOK {
		t.Fatalf("SpatialService.GetBECMasterFilterOptions failed: %d %s", filterOptsRec.Code, filterOptsRec.Body.String())
	}
	filterPlotsRec := doRPC(t, pub, "guard-sess", "SpatialService", "FilterBECMasterPlots", state.ContextID, map[string]any{})
	if filterPlotsRec.Code != http.StatusOK {
		t.Fatalf("SpatialService.FilterBECMasterPlots failed: %d %s", filterPlotsRec.Code, filterPlotsRec.Body.String())
	}
	for _, htmlCall := range []struct {
		service string
		method  string
		args    []any
	}{
		{"VegetationReportService", "RenderSummaryVegetationHTMLReport", []any{state.ContextID, map[string]any{}}},
		{"VegetationReportService", "RenderLongVegetationHTMLReport", []any{state.ContextID, map[string]any{}}},
		{"VegetationReportService", "RenderLifeformHTMLReport", []any{state.ContextID, map[string]any{}}},
		{"EnvironmentReportService", "RenderLongEnvironmentHTMLReport", []any{state.ContextID, map[string]any{}}},
		{"EnvironmentReportService", "RenderSummaryEnvironmentHTMLReport", []any{state.ContextID, map[string]any{}}},
	} {
		rec := doRPC(t, pub, "guard-sess", htmlCall.service, htmlCall.method, htmlCall.args...)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s.%s failed: %d %s", htmlCall.service, htmlCall.method, rec.Code, rec.Body.String())
		}
	}
}

func TestEndpointsMetaHealthReadyPMTilesSPAAndCacheETag(t *testing.T) {
	t.Parallel()
	staticDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(staticDir, "index.html"), []byte("<!doctype html><title>VPro Web</title>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(staticDir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staticDir, "assets", "app.js"), []byte("console.log('vpro');"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(staticDir, "glyphs", "VPro-Sans-Bold"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staticDir, "glyphs", "VPro-Sans-Bold", "0-255.pbf"), []byte("pbf-glyphs"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(staticDir, "fonts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staticDir, "fonts", "inter.woff2"), []byte("woff2-font"), 0o644); err != nil {
		t.Fatal(err)
	}

	srv := newTestDevSampleServer(t, func(c *WebConfig) {
		c.StaticDir = staticDir
		c.PMTilesCDNBaseURL = "https://tiles.example.org/pmtiles"
	})
	pub := srv.PublicHandler()
	internal := srv.InternalHandler()

	// /healthz & /readyz
	for _, ep := range []string{"/healthz", "/readyz"} {
		rec := httptest.NewRecorder()
		pub.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, ep, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d: %s", ep, rec.Code, rec.Body.String())
		}
	}

	// /api/meta
	metaRec := httptest.NewRecorder()
	pub.ServeHTTP(metaRec, httptest.NewRequest(http.MethodGet, "/api/meta", nil))
	if metaRec.Code != http.StatusOK {
		t.Fatalf("GET /api/meta expected 200, got %d: %s", metaRec.Code, metaRec.Body.String())
	}
	var meta MetaResponse
	if err := json.Unmarshal(metaRec.Body.Bytes(), &meta); err != nil {
		t.Fatalf("decode /api/meta: %v", err)
	}
	if !meta.ReadOnly || meta.SnapshotID != "dev-sample" || len(meta.Datasets) != 1 || meta.Datasets[0].PlotCount <= 0 {
		t.Fatalf("unexpected /api/meta payload: %+v", meta)
	}
	if meta.PMTilesBaseURL != "https://tiles.example.org/pmtiles" {
		t.Fatalf("expected CDN base URL in /api/meta, got %q", meta.PMTilesBaseURL)
	}
	if meta.PMTilesManifest == nil || len(meta.PMTilesManifest.Ordered) == 0 {
		t.Fatalf("expected non-empty pmtilesManifest in /api/meta, got %+v", meta.PMTilesManifest)
	}

	// /pmtiles/bc-overview.pmtiles Range request (embedded overview fallback) + ETag + 304
	pmReq := httptest.NewRequest(http.MethodGet, "/pmtiles/bc-overview.pmtiles", nil)
	pmReq.Header.Set("Range", "bytes=0-126")
	pmRec := httptest.NewRecorder()
	pub.ServeHTTP(pmRec, pmReq)
	if pmRec.Code != http.StatusPartialContent || pmRec.Body.Len() != 127 {
		t.Fatalf("expected 206 Partial Content (127 bytes) for /pmtiles/bc-overview.pmtiles, got %d (%d bytes)", pmRec.Code, pmRec.Body.Len())
	}
	if !strings.Contains(pmRec.Header().Get("Cache-Control"), "immutable") || pmRec.Header().Get("ETag") == "" {
		t.Fatalf("expected immutable Cache-Control and ETag on /pmtiles, got cc=%q etag=%q", pmRec.Header().Get("Cache-Control"), pmRec.Header().Get("ETag"))
	}
	pm304Req := httptest.NewRequest(http.MethodGet, "/pmtiles/bc-overview.pmtiles", nil)
	pm304Req.Header.Set("If-None-Match", pmRec.Header().Get("ETag"))
	pm304Rec := httptest.NewRecorder()
	pub.ServeHTTP(pm304Rec, pm304Req)
	if pm304Rec.Code != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified for /pmtiles with matching ETag, got %d", pm304Rec.Code)
	}

	// SPA fallback, immutable glyphs/fonts, & /api/ 404 isolation
	spaRec := httptest.NewRecorder()
	pub.ServeHTTP(spaRec, httptest.NewRequest(http.MethodGet, "/plots/00001", nil))
	if spaRec.Code != http.StatusOK || !strings.Contains(spaRec.Body.String(), "VPro Web") {
		t.Fatalf("expected SPA index.html fallback, got %d %q", spaRec.Code, spaRec.Body.String())
	}
	assetRec := httptest.NewRecorder()
	pub.ServeHTTP(assetRec, httptest.NewRequest(http.MethodGet, "/assets/app.js", nil))
	if assetRec.Code != http.StatusOK || !strings.Contains(assetRec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("expected immutable asset response, got %d cc=%q", assetRec.Code, assetRec.Header().Get("Cache-Control"))
	}
	glyphRec := httptest.NewRecorder()
	pub.ServeHTTP(glyphRec, httptest.NewRequest(http.MethodGet, "/glyphs/VPro-Sans-Bold/0-255.pbf", nil))
	if glyphRec.Code != http.StatusOK || !strings.Contains(glyphRec.Header().Get("Cache-Control"), "immutable") || glyphRec.Header().Get("Content-Type") != "application/x-protobuf" {
		t.Fatalf("expected immutable protobuf glyph response, got %d cc=%q ct=%q", glyphRec.Code, glyphRec.Header().Get("Cache-Control"), glyphRec.Header().Get("Content-Type"))
	}
	fontRec := httptest.NewRecorder()
	pub.ServeHTTP(fontRec, httptest.NewRequest(http.MethodGet, "/fonts/inter.woff2", nil))
	if fontRec.Code != http.StatusOK || !strings.Contains(fontRec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("expected immutable font response, got %d cc=%q", fontRec.Code, fontRec.Header().Get("Cache-Control"))
	}
	api404 := httptest.NewRecorder()
	pub.ServeHTTP(api404, httptest.NewRequest(http.MethodGet, "/api/unknown", nil))
	if api404.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for /api/unknown, got %d", api404.Code)
	}

	// PreviewCache ETag + 304 Not Modified on cacheable RPC
	req1 := httptest.NewRequest(http.MethodPost, "/api/rpc/HelpService/GetHelpBundle", strings.NewReader(`{"args":[]}`))
	req1.Header.Set("Content-Type", "application/json")
	rec1 := httptest.NewRecorder()
	pub.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("GetHelpBundle failed: %d %s", rec1.Code, rec1.Body.String())
	}
	etag := rec1.Header().Get("ETag")
	if etag == "" || rec1.Header().Get("X-VPro-Cache") != "MISS" {
		t.Fatalf("expected ETag and MISS on first call, got etag=%q cache=%q", etag, rec1.Header().Get("X-VPro-Cache"))
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/rpc/HelpService/GetHelpBundle", strings.NewReader(`{"args":[]}`))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("If-None-Match", etag)
	rec2 := httptest.NewRecorder()
	pub.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified on matching ETag, got %d", rec2.Code)
	}

	// /internal/stats
	statsRec := httptest.NewRecorder()
	internal.ServeHTTP(statsRec, httptest.NewRequest(http.MethodGet, "/internal/stats", nil))
	if statsRec.Code != http.StatusOK || !strings.Contains(statsRec.Body.String(), `"snapshotId":"dev-sample"`) {
		t.Fatalf("unexpected /internal/stats: %d %s", statsRec.Code, statsRec.Body.String())
	}
}

func TestSessionPreferenceIsolationAndDownloadSweeper(t *testing.T) {
	t.Parallel()
	srv := sharedTestDevSampleServer(t)
	pub := srv.PublicHandler()

	// Session A sets coordinate mode to "dms"; Session B keeps default ("dd") / sets "dm".
	recSetA := doRPC(t, pub, "sess-alpha", "SpatialService", "SetCoordinateMode", "dms")
	if recSetA.Code != http.StatusNoContent {
		t.Fatalf("SetCoordinateMode(dms) expected 204, got %d: %s", recSetA.Code, recSetA.Body.String())
	}
	recSetB := doRPC(t, pub, "sess-beta", "SpatialService", "SetCoordinateMode", "dm")
	if recSetB.Code != http.StatusNoContent {
		t.Fatalf("SetCoordinateMode(dm) expected 204, got %d: %s", recSetB.Code, recSetB.Body.String())
	}

	modeA := decodeRPCResult[string](t, doRPC(t, pub, "sess-alpha", "SpatialService", "GetCoordinateMode"))
	modeB := decodeRPCResult[string](t, doRPC(t, pub, "sess-beta", "SpatialService", "GetCoordinateMode"))
	modeC := decodeRPCResult[string](t, doRPC(t, pub, "sess-gamma", "SpatialService", "GetCoordinateMode"))
	if modeA != "dms" || modeB != "dm" || modeC != "dd" {
		t.Fatalf("session preference leak detected: A=%q B=%q C=%q", modeA, modeB, modeC)
	}

	// Verify WorkingUnit master choices & per-session working unit mode work cleanly on read-only snapshot.
	masterChoices := decodeRPCResult[[]any](t, doRPC(t, pub, "sess-alpha", "ClassificationService", "GetMasterWorkingUnitChoices"))
	if len(masterChoices) == 0 {
		t.Fatal("expected non-empty master working unit choices")
	}
	wuMode := decodeRPCResult[struct {
		Mode string `json:"mode"`
	}](t, doRPC(t, pub, "sess-alpha", "ClassificationService", "SetWorkingUnitMode", "env"))
	if wuMode.Mode != "env" {
		t.Fatalf("expected WorkingUnitMode=env, got %q", wuMode.Mode)
	}

	// Verify DownloadStore sweeper deletes expired files.
	ds, err := NewDownloadStore(t.TempDir(), 120*time.Millisecond)
	if err != nil {
		t.Fatalf("NewDownloadStore: %v", err)
	}
	defer ds.Close()
	fp, dp, cleanup, err := ds.MintTempPath("ephemeral.txt")
	if err != nil {
		t.Fatalf("MintTempPath: %v", err)
	}
	if err := os.WriteFile(fp, []byte("hello"), 0o600); err != nil {
		cleanup()
		t.Fatal(err)
	}
	token, _, _, err := ds.Register(fp, dp, "ephemeral.txt")
	if err != nil {
		cleanup()
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(fp); os.IsNotExist(err) && ds.ActiveCount() == 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if _, err := os.Stat(fp); !os.IsNotExist(err) {
		t.Fatalf("expected expired download temp file %q to be swept", fp)
	}
	rec := httptest.NewRecorder()
	ds.ServeDownload(rec, httptest.NewRequest(http.MethodGet, "/api/downloads/"+token, nil), token)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after sweep, got %d", rec.Code)
	}
}

func TestSemaphoreBackpressureReturns503WithRetryAfter(t *testing.T) {
	t.Parallel()
	srv := newTestDevSampleServer(t, func(c *WebConfig) {
		c.ExportConcurrency = 1
		c.ExportTimeout = 80 * time.Millisecond
		c.RConcurrency = 1
		c.RTimeout = 80 * time.Millisecond
	})
	pub := srv.PublicHandler()

	state := decodeRPCResult[struct {
		ContextID string `json:"contextId"`
	}](t, doRPC(t, pub, "bp-sess", "ContextService", "GetState"))

	// Saturate export semaphore.
	srv.exportSem <- struct{}{}
	defer func() { <-srv.exportSem }()

	rec := doRPC(t, pub, "bp-sess", "ImportExportService", "ExportLongTidyCSV",
		state.ContextID,
		map[string]any{},
	)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when export semaphore is saturated, got %d (%s)", rec.Code, rec.Body.String())
	}
	if ra := rec.Header().Get("Retry-After"); ra != "5" {
		t.Fatalf("expected Retry-After: 5, got %q", ra)
	}

	// Saturate R semaphore.
	srv.rSem <- struct{}{}
	defer func() { <-srv.rSem }()

	rRec := doRPC(t, pub, "bp-sess", "EnvironmentReportService", "DetectRRuntime")
	if rRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when R semaphore is saturated, got %d (%s)", rRec.Code, rRec.Body.String())
	}
	if ra := rRec.Header().Get("Retry-After"); ra != "5" {
		t.Fatalf("expected Retry-After: 5 on R backpressure, got %q", ra)
	}
}

func TestQuickRunWorkbookDownloadEndpointsUnderActiveSUNone(t *testing.T) {
	t.Parallel()
	srv := sharedTestDevSampleServer(t)
	pub := srv.PublicHandler()

	stateRec := doRPC(t, pub, "quickrun-sess", "ContextService", "GetState")
	state := decodeRPCResult[struct {
		ContextID       string `json:"contextId"`
		ActiveProject   string `json:"activeProject"`
		ActiveSU        string `json:"activeSU"`
		ActiveHierarchy string `json:"activeHierarchy"`
		ProjectPath     string `json:"projectPath"`
		Hierarchies     []struct {
			Name string `json:"name"`
			Path string `json:"path"`
		} `json:"hierarchies"`
	}](t, stateRec)
	if state.ContextID == "" {
		t.Fatal("expected non-empty contextId")
	}
	if state.ActiveSU != "None" {
		t.Fatalf("expected default ActiveSU=None, got %q", state.ActiveSU)
	}

	// Ensure a physical hierarchy is selected while ActiveSU remains "None" so all 6 QuickRun*Workbook RPCs execute.
	activeContextID := state.ContextID
	if state.ActiveHierarchy == "None" && len(state.Hierarchies) > 0 {
		switchRec := doRPC(t, pub, "quickrun-sess", "ContextService", "SwitchContext", state.ContextID, map[string]any{
			"project":       state.ActiveProject,
			"projectPath":   state.ProjectPath,
			"su":            "None",
			"suPath":        "",
			"hierarchy":     state.Hierarchies[0].Name,
			"hierarchyPath": state.Hierarchies[0].Path,
		})
		if switchRec.Code != http.StatusOK {
			t.Fatalf("SwitchContext to attach hierarchy failed: %d %s", switchRec.Code, switchRec.Body.String())
		}
		switched := decodeRPCResult[struct {
			ContextID string `json:"contextId"`
		}](t, switchRec)
		activeContextID = switched.ContextID
	}

	escapeDir := t.TempDir()
	cases := []struct {
		service string
		method  string
		req     map[string]any
	}{
		{
			service: "VegetationReportService",
			method:  "QuickRunSummaryVegetationWorkbook",
			req: map[string]any{
				"destinationPath":   filepath.Join(escapeDir, "escape_sum_veg.xlsx"),
				"savePreferences":   true,
				"openInSpreadsheet": true,
			},
		},
		{
			service: "VegetationReportService",
			method:  "QuickRunLongVegetationWorkbook",
			req: map[string]any{
				"destinationPath":   filepath.Join(escapeDir, "escape_long_veg.xlsx"),
				"savePreferences":   true,
				"openInSpreadsheet": true,
			},
		},
		{
			service: "VegetationReportService",
			method:  "QuickRunLifeformWorkbook",
			req: map[string]any{
				"destinationPath":   filepath.Join(escapeDir, "escape_lifeform.xlsx"),
				"openInSpreadsheet": true,
			},
		},
		{
			service: "EnvironmentReportService",
			method:  "QuickRunLongEnvironmentWorkbook",
			req: map[string]any{
				"destinationPath":   filepath.Join(escapeDir, "escape_long_env.xlsx"),
				"savePreferences":   true,
				"openInSpreadsheet": true,
			},
		},
		{
			service: "EnvironmentReportService",
			method:  "QuickRunSummaryEnvironmentWorkbook",
			req: map[string]any{
				"destinationPath":   filepath.Join(escapeDir, "escape_sum_env.xlsx"),
				"savePreferences":   true,
				"openInSpreadsheet": true,
			},
		},
		{
			service: "EnvironmentReportService",
			method:  "QuickRunSubzoneMatrixWorkbook",
			req: map[string]any{
				"destinationPath":   filepath.Join(escapeDir, "escape_subzone.xlsx"),
				"openInSpreadsheet": true,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.service+"."+tc.method, func(t *testing.T) {
			t.Parallel()
			rec := doRPC(t, pub, "quickrun-sess", tc.service, tc.method, activeContextID, tc.req)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s.%s expected 200, got %d: %s", tc.service, tc.method, rec.Code, rec.Body.String())
			}
			rawOutcome, dlURL, filename := decodeDownloadResponse(t, rec)
			var outcome struct {
				Path                string `json:"path"`
				PreferencesSaved    bool   `json:"preferencesSaved"`
				OpenedInSpreadsheet bool   `json:"openedInSpreadsheet"`
				SpreadsheetNotice   string `json:"spreadsheetNotice"`
				Bytes               int    `json:"bytes"`
			}
			if err := json.Unmarshal(rawOutcome, &outcome); err != nil {
				t.Fatalf("decode outcome: %v (%s)", err, string(rawOutcome))
			}
			if dlURL == "" || !strings.HasSuffix(filename, ".xlsx") {
				t.Fatalf("expected .xlsx downloadUrl/filename, got url=%q filename=%q", dlURL, filename)
			}
			if outcome.PreferencesSaved {
				t.Fatalf("expected SavePreferences forced false, got PreferencesSaved=true")
			}
			if outcome.OpenedInSpreadsheet || outcome.SpreadsheetNotice != "" {
				t.Fatalf("expected OpenInSpreadsheet forced false, got opened=%v notice=%q",
					outcome.OpenedInSpreadsheet, outcome.SpreadsheetNotice)
			}
			if strings.Contains(outcome.Path, string(filepath.Separator)) || strings.Contains(outcome.Path, escapeDir) {
				t.Fatalf("expected scrubbed basename outcome.Path, got %q", outcome.Path)
			}
			if outcome.Bytes == 0 {
				t.Fatalf("expected non-zero workbook bytes")
			}

			// Verify client-supplied escape destination was strictly ignored.
			if dest, ok := tc.req["destinationPath"].(string); ok {
				if _, err := os.Stat(dest); !os.IsNotExist(err) {
					t.Fatalf("server wrote to client-supplied path %q!", dest)
				}
			}

			// Download the artifact and verify ZIP/XLSX magic header (PK\x03\x04).
			dlRec := httptest.NewRecorder()
			pub.ServeHTTP(dlRec, httptest.NewRequest(http.MethodGet, dlURL, nil))
			if dlRec.Code != http.StatusOK {
				t.Fatalf("GET %s expected 200, got %d", dlURL, dlRec.Code)
			}
			body := dlRec.Body.Bytes()
			if len(body) < 4 || body[0] != 'P' || body[1] != 'K' || body[2] != 0x03 || body[3] != 0x04 {
				t.Fatalf("downloaded %s is not a valid XLSX/ZIP archive (len=%d)", filename, len(body))
			}
		})
	}
}

type testWebResetMailer struct {
	mu       sync.Mutex
	lastCode string
	ch       chan string
}

func (m *testWebResetMailer) SendPasswordReset(_ context.Context, _, _, code string, _ time.Duration) error {
	m.mu.Lock()
	m.lastCode = code
	ch := m.ch
	m.mu.Unlock()
	if ch != nil {
		select {
		case ch <- code:
		default:
		}
	}
	return nil
}

func (m *testWebResetMailer) waitCode(t *testing.T) string {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		code := m.lastCode
		m.mu.Unlock()
		if code != "" {
			return code
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("timed out waiting for async password reset code email")
	return ""
}

func TestAuthConfigEnvContractAndDSNRedaction(t *testing.T) {
	t.Parallel()
	envMap := map[string]string{
		"VPRO_WEB_ENV":               "prod",
		"VPRO_WEB_DATA_DIR":          "/srv/vpro/data/current",
		"VPRO_AUTH_PG_DSN":           "postgres://auth_user:SuperSecretPGPass@127.0.0.1:5432/vpro?sslmode=require",
		"VPRO_AUTH_SIGNING_KEY_FILE": "/srv/vpro/auth/signing.key",
		"VPRO_AUTH_BOOTSTRAP_ADMINS": "will@gov.bc.ca,kiri@gov.bc.ca",
		"VPRO_AUTH_MAILER":           "resend",
		"VPRO_AUTH_FROM_EMAIL":       "VPro <noreply@boostao.ca>",
		"VPRO_AUTH_RESEND_API_KEY":   "re_test_placeholder_key",
		"VPRO_AUTH_SMTP_HOST":        "smtp.example.com",
		"VPRO_AUTH_SMTP_PORT":        "587",
		"VPRO_AUTH_SMTP_USER":        "mailer",
		"VPRO_AUTH_SMTP_PASS":        "smtp_placeholder",
	}
	cfg, err := LoadWebConfig(func(k string) (string, bool) { v, ok := envMap[k]; return v, ok }, false)
	if err != nil {
		t.Fatalf("LoadWebConfig with VPRO_AUTH_* failed: %v", err)
	}
	if !cfg.Auth.Enabled() || cfg.Auth.MailerMode != "resend" || cfg.Auth.SMTPPort != 587 ||
		cfg.Auth.BootstrapAdmins != "will@gov.bc.ca,kiri@gov.bc.ca" {
		t.Fatalf("unexpected Auth config: %+v", cfg.Auth)
	}

	// Invalid VPRO_AUTH_MAILER fails cleanly.
	if _, err := LoadWebConfig(func(k string) (string, bool) {
		if k == "VPRO_AUTH_MAILER" {
			return "carrier_pigeon", true
		}
		return "", false
	}, true); err == nil {
		t.Fatal("expected error for invalid VPRO_AUTH_MAILER")
	}

	// VPRO_AUTH_ALLOW_INSECURE_PG_TLS=true is unconditionally rejected in prod.
	if _, err := LoadWebConfig(func(k string) (string, bool) {
		switch k {
		case "VPRO_WEB_ENV":
			return "prod", true
		case "VPRO_WEB_DATA_DIR":
			return "/srv/vpro/data/current", true
		case "VPRO_AUTH_ALLOW_INSECURE_PG_TLS":
			return "true", true
		default:
			return "", false
		}
	}, false); err == nil {
		t.Fatal("expected error when VPRO_AUTH_ALLOW_INSECURE_PG_TLS=true in prod")
	}

	// Invalid/unreachable VPRO_AUTH_PG_DSN must redact DSN and password from returned error.
	shared, err := getSharedDevSampleFixture()
	if err != nil {
		t.Fatalf("shared dev-sample snapshot failed: %v", err)
	}
	badExportDir := t.TempDir()
	stageSharedRefCatalogs(t, badExportDir, shared.refFiles)
	badDSN := "postgres://vpro_auth:TopSecretPassword999@127.0.0.1:1/vpro?sslmode=disable"
	_, err = NewWebServer(context.Background(), WebConfig{
		Env:               "dev",
		ListenAddr:        ":0",
		InternalAddr:      "127.0.0.1:0",
		DataDir:           shared.snapshotDir,
		PMTilesDir:        t.TempDir(),
		ExportDir:         badExportDir,
		ExportConcurrency: 1,
		ExportTimeout:     30 * time.Second,
		RConcurrency:      1,
		RTimeout:          30 * time.Second,
		PoolSlots:         1,
		MaxPools:          4,
		CacheMaxMB:        8,
		Auth: AuthServerConfig{
			PGDSN: badDSN,
		},
	})
	if err == nil {
		t.Fatal("expected NewWebServer to fail when VPRO_AUTH_PG_DSN cannot connect")
	}
	if strings.Contains(err.Error(), "TopSecretPassword999") || strings.Contains(err.Error(), "vpro_auth:") {
		t.Fatalf("SECURITY FAILURE: VPRO_AUTH_PG_DSN secret leaked in error: %v", err)
	}
}

func TestWebServerAuthDisabledByDefaultAndEnabledEndpoints(t *testing.T) {
	t.Parallel()
	// 1. Default server without VPRO_AUTH_PG_DSN: authEnabled=false, /api/auth/* -> 404.
	disabledSrv := sharedTestDevSampleServer(t)
	disabledPub := disabledSrv.PublicHandler()

	metaRec := httptest.NewRecorder()
	disabledPub.ServeHTTP(metaRec, httptest.NewRequest(http.MethodGet, "/api/meta", nil))
	if metaRec.Code != http.StatusOK {
		t.Fatalf("GET /api/meta expected 200, got %d", metaRec.Code)
	}
	var disabledMeta MetaResponse
	if err := json.Unmarshal(metaRec.Body.Bytes(), &disabledMeta); err != nil {
		t.Fatalf("decode /api/meta: %v", err)
	}
	if disabledMeta.AuthEnabled {
		t.Fatal("expected authEnabled=false when VPRO_AUTH_PG_DSN is empty")
	}

	pk404 := httptest.NewRecorder()
	disabledPub.ServeHTTP(pk404, httptest.NewRequest(http.MethodGet, "/api/auth/public-key", nil))
	if pk404.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on /api/auth/public-key when auth is disabled, got %d", pk404.Code)
	}

	// 2. Auth-enabled server mounts /api/auth/* and exposes authEnabled=true in /api/meta and /internal/stats.
	mailer := &testWebResetMailer{}
	keyFile := filepath.Join(t.TempDir(), "auth-signing.key")
	enabledSrv := newTestDevSampleServer(t, func(c *WebConfig) {
		c.Auth = AuthServerConfig{
			Store:           authserver.NewMemoryStore(),
			Mailer:          mailer,
			SigningKeyFile:  keyFile,
			BootstrapAdmins: "will@gov.bc.ca",
		}
	})
	pub := enabledSrv.PublicHandler()
	internal := enabledSrv.InternalHandler()

	metaRec2 := httptest.NewRecorder()
	pub.ServeHTTP(metaRec2, httptest.NewRequest(http.MethodGet, "/api/meta", nil))
	var enabledMeta MetaResponse
	if err := json.Unmarshal(metaRec2.Body.Bytes(), &enabledMeta); err != nil {
		t.Fatalf("decode enabled /api/meta: %v", err)
	}
	if !enabledMeta.AuthEnabled {
		t.Fatal("expected authEnabled=true when auth server is configured")
	}

	statsRec := httptest.NewRecorder()
	internal.ServeHTTP(statsRec, httptest.NewRequest(http.MethodGet, "/internal/stats", nil))
	if statsRec.Code != http.StatusOK || !strings.Contains(statsRec.Body.String(), `"authEnabled":true`) {
		t.Fatalf("expected authEnabled:true in /internal/stats, got %d %s", statsRec.Code, statsRec.Body.String())
	}

	postJSON := func(path, bearer string, body any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		rec := httptest.NewRecorder()
		pub.ServeHTTP(rec, req)
		return rec
	}

	// Public key
	pkRec := httptest.NewRecorder()
	pub.ServeHTTP(pkRec, httptest.NewRequest(http.MethodGet, "/api/auth/public-key", nil))
	if pkRec.Code != http.StatusOK || !strings.Contains(pkRec.Body.String(), `"alg":"EdDSA"`) {
		t.Fatalf("unexpected /api/auth/public-key response: %d %s", pkRec.Code, pkRec.Body.String())
	}

	// Register bootstrap admin -> 201 custodian
	regRec := postJSON("/api/auth/register", "", map[string]any{
		"email":       "will@gov.bc.ca",
		"displayName": "Will",
		"password":    "StrongVProPassword123!",
		"machineId":   "web-browser-1",
		"deviceLabel": "Chrome",
	})
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register expected 201, got %d: %s", regRec.Code, regRec.Body.String())
	}
	var adminAuth authserver.AuthResponse
	if err := json.Unmarshal(regRec.Body.Bytes(), &adminAuth); err != nil {
		t.Fatalf("decode register response: %v", err)
	}
	if adminAuth.User.Role != authserver.RoleCustodian {
		t.Fatalf("expected bootstrap custodian role, got %q", adminAuth.User.Role)
	}

	// Admin users list via mounted /api/auth/admin/users
	listReq := httptest.NewRequest(http.MethodGet, "/api/auth/admin/users", nil)
	listReq.Header.Set("Authorization", "Bearer "+adminAuth.AccessToken)
	listRec := httptest.NewRecorder()
	pub.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK || !strings.Contains(listRec.Body.String(), "will@gov.bc.ca") {
		t.Fatalf("GET /api/auth/admin/users failed: %d %s", listRec.Code, listRec.Body.String())
	}

	// Forgot + reset password end-to-end through vpro-web public handler
	fpRec := postJSON("/api/auth/forgot-password", "", map[string]any{"email": "will@gov.bc.ca"})
	resetCode := mailer.waitCode(t)
	if fpRec.Code != http.StatusOK || resetCode == "" {
		t.Fatalf("forgot-password failed: code=%d resetCode=%q", fpRec.Code, resetCode)
	}
	resetRec := postJSON("/api/auth/reset-password", "", map[string]any{
		"email":       "will@gov.bc.ca",
		"code":        resetCode,
		"newPassword": "UpdatedVProPassword456!",
		"machineId":   "web-browser-2",
	})
	if resetRec.Code != http.StatusOK {
		t.Fatalf("reset-password failed: %d %s", resetRec.Code, resetRec.Body.String())
	}
}

func TestDownloadStoreHEADPreservesSingleUseTokenAndFile(t *testing.T) {
	t.Parallel()
	store, err := NewDownloadStore(t.TempDir(), time.Minute)
	if err != nil {
		t.Fatalf("NewDownloadStore: %v", err)
	}
	defer store.Close()

	artifactPath, workDir, _, err := store.MintTempPath("report.csv")
	if err != nil {
		t.Fatalf("MintTempPath: %v", err)
	}
	payload := []byte("single-use export payload bytes")
	if err := os.WriteFile(artifactPath, payload, 0o600); err != nil {
		t.Fatalf("write artifact: %v", err)
	}

	token, _, safeName, err := store.Register(artifactPath, workDir, "report.csv")
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	// Two consecutive HEAD requests must succeed with full metadata and NOT consume the token or delete the file.
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodHead, "/api/downloads/"+token, nil)
		rec := httptest.NewRecorder()
		store.ServeDownload(rec, req, token)
		if rec.Code != http.StatusOK {
			t.Fatalf("HEAD #%d expected 200, got %d: %s", i+1, rec.Code, rec.Body.String())
		}
		if rec.Body.Len() != 0 {
			t.Fatalf("HEAD #%d expected empty body, got %d bytes", i+1, rec.Body.Len())
		}
		if got := rec.Header().Get("Content-Length"); got != "31" {
			t.Fatalf("HEAD #%d Content-Length = %q, want 31", i+1, got)
		}
		if !strings.Contains(rec.Header().Get("Content-Disposition"), safeName) {
			t.Fatalf("HEAD #%d unexpected Content-Disposition: %q", i+1, rec.Header().Get("Content-Disposition"))
		}
		if _, err := os.Stat(artifactPath); err != nil {
			t.Fatalf("HEAD #%d must not delete artifact file: %v", i+1, err)
		}
	}

	// Subsequent GET must still stream the full body and then consume/delete the token & temp file.
	getReq := httptest.NewRequest(http.MethodGet, "/api/downloads/"+token, nil)
	getRec := httptest.NewRecorder()
	store.ServeDownload(getRec, getReq, token)
	if getRec.Code != http.StatusOK || getRec.Body.String() != string(payload) {
		t.Fatalf("GET after HEAD failed: code=%d body=%q", getRec.Code, getRec.Body.String())
	}
	if _, err := os.Stat(artifactPath); !os.IsNotExist(err) {
		t.Fatalf("GET must delete artifact file, stat err=%v", err)
	}

	// After GET consumption, both HEAD and GET must return 404.
	for _, method := range []string{http.MethodHead, http.MethodGet} {
		req := httptest.NewRequest(method, "/api/downloads/"+token, nil)
		rec := httptest.NewRecorder()
		store.ServeDownload(rec, req, token)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s after GET consumption expected 404, got %d", method, rec.Code)
		}
	}
}

func TestWebRPCListPlotCatalogAndListAllPlotNumbers(t *testing.T) {
	t.Parallel()
	srv := sharedTestDevSampleServer(t)
	pub := srv.PublicHandler()

	stateRec := doRPC(t, pub, "catalog-sess", "ContextService", "GetState")
	state := decodeRPCResult[struct {
		ContextID string `json:"contextId"`
	}](t, stateRec)
	if state.ContextID == "" {
		t.Fatal("expected non-empty contextId")
	}

	catRec := doRPC(t, pub, "catalog-sess", "ContextService", "ListPlotCatalog", state.ContextID, 2000)
	cat := decodeRPCResult[struct {
		Total int `json:"total"`
		Plots []struct {
			PlotNumber string `json:"plotNumber"`
		} `json:"plots"`
	}](t, catRec)
	if cat.Total == 0 || len(cat.Plots) != cat.Total {
		t.Fatalf("unexpected ListPlotCatalog result: total=%d len=%d", cat.Total, len(cat.Plots))
	}

	allRec := doRPC(t, pub, "catalog-sess", "ContextService", "ListAllPlotNumbers", state.ContextID)
	allPlots := decodeRPCResult[[]string](t, allRec)
	if len(allPlots) != cat.Total {
		t.Fatalf("ListAllPlotNumbers len=%d, want %d", len(allPlots), cat.Total)
	}
}

func TestWebROOptionCEndpointsAndDownloadSecurity(t *testing.T) {
	t.Parallel()
	srv := sharedTestDevSampleServer(t)
	pub := srv.PublicHandler()

	stateRec := doRPC(t, pub, "optc-sess", "ContextService", "GetState")
	state := decodeRPCResult[struct {
		ContextID string `json:"contextId"`
	}](t, stateRec)
	if state.ContextID == "" {
		t.Fatal("expected non-empty contextId")
	}

	// 1. 6-table ListProjectPlotProfileChoices returns humusFields, mineralFields, adminFields.
	choicesRec := doRPC(t, pub, "optc-sess", "ClassificationService", "ListProjectPlotProfileChoices", state.ContextID)
	choices := decodeRPCResult[struct {
		EnvFields     []string `json:"envFields"`
		HumusFields   []string `json:"humusFields"`
		MineralFields []string `json:"mineralFields"`
		AdminFields   []string `json:"adminFields"`
	}](t, choicesRec)
	if len(choices.EnvFields) == 0 || len(choices.HumusFields) == 0 || len(choices.MineralFields) == 0 || len(choices.AdminFields) == 0 {
		t.Fatalf("expected non-empty 6-table profile choices over Web RO, got %+v", choices)
	}

	// 2. Attribute-Query Bulk Lumping RO endpoints: ListSpeciesAttributeFields, ListSpeciesAttributeValues, PreviewAttributeLump.
	fieldsRec := doRPC(t, pub, "optc-sess", "ClassificationService", "ListSpeciesAttributeFields", state.ContextID)
	fields := decodeRPCResult[[]struct {
		Field          string `json:"field"`
		DistinctValues int    `json:"distinctValues"`
	}](t, fieldsRec)
	if len(fields) == 0 {
		t.Fatal("expected non-empty ListSpeciesAttributeFields response")
	}
	var chosenField, chosenVal string
	for _, f := range fields {
		if f.DistinctValues > 0 {
			valsRec := doRPC(t, pub, "optc-sess", "ClassificationService", "ListSpeciesAttributeValues", state.ContextID, f.Field)
			vals := decodeRPCResult[[]struct {
				Value        string `json:"value"`
				SpeciesCount int    `json:"speciesCount"`
			}](t, valsRec)
			if len(vals) > 0 {
				chosenField = f.Field
				chosenVal = vals[0].Value
				break
			}
		}
	}
	if chosenField == "" {
		t.Fatalf("expected at least one populated attribute field over Web RO, got %+v", fields)
	}
	prevRec := doRPC(t, pub, "optc-sess", "ClassificationService", "PreviewAttributeLump", state.ContextID, map[string]any{
		"field":          chosenField,
		"operator":       "=",
		"value":          chosenVal,
		"targetLumpCode": "WEBLUMP",
	})
	prev := decodeRPCResult[struct {
		MatchedCount int `json:"matchedCount"`
	}](t, prevRec)
	if prev.MatchedCount == 0 {
		t.Fatalf("expected non-zero PreviewAttributeLump match count for %s=%q", chosenField, chosenVal)
	}

	// 3. Table of SUs with Plots RO endpoints: BuildSUsWithPlotsReport, RenderSUsWithPlotsHTML, ExportSUsWithPlotsWorkbook.
	repRec := doRPC(t, pub, "optc-sess", "EnvironmentReportService", "BuildSUsWithPlotsReport", state.ContextID, map[string]any{
		"title":             "Web SUs with Plots",
		"includeUnassigned": true,
	})
	rep := decodeRPCResult[struct {
		Title             string `json:"title"`
		TotalProjectPlots int    `json:"totalProjectPlots"`
	}](t, repRec)
	if rep.Title != "Web SUs with Plots" || rep.TotalProjectPlots == 0 {
		t.Fatalf("unexpected BuildSUsWithPlotsReport result: %+v", rep)
	}

	htmlRec := doRPC(t, pub, "optc-sess", "EnvironmentReportService", "RenderSUsWithPlotsHTML", state.ContextID, map[string]any{
		"title": "Web SUs HTML",
	})
	htmlRes := decodeRPCResult[struct {
		HTML string `json:"html"`
	}](t, htmlRec)
	if !strings.Contains(htmlRes.HTML, "Web SUs HTML") {
		t.Fatalf("RenderSUsWithPlotsHTML missing expected title")
	}

	// Workbook export MUST ignore client-supplied destinationPath and serve single-use .xlsx download.
	evilPath := filepath.Join(t.TempDir(), "must-not-exist-sus.xlsx")
	expRec := doRPC(t, pub, "optc-sess", "EnvironmentReportService", "ExportSUsWithPlotsWorkbook", state.ContextID, map[string]any{
		"title":             "Web SUs Export",
		"destinationPath":   evilPath,
		"openInSpreadsheet": true,
	})
	_, dlURL, filename := decodeDownloadResponse(t, expRec)
	if !strings.HasSuffix(filename, ".xlsx") {
		t.Fatalf("expected .xlsx filename, got %q", filename)
	}
	if _, err := os.Stat(evilPath); !os.IsNotExist(err) {
		t.Fatalf("SECURITY FAILURE: client-supplied destinationPath %q was written!", evilPath)
	}

	dlRec := httptest.NewRecorder()
	pub.ServeHTTP(dlRec, httptest.NewRequest(http.MethodGet, dlURL, nil))
	if dlRec.Code != http.StatusOK || !bytes.HasPrefix(dlRec.Body.Bytes(), []byte("PK\x03\x04")) {
		t.Fatalf("expected valid XLSX download, got code=%d len=%d", dlRec.Code, dlRec.Body.Len())
	}
	dlRec2 := httptest.NewRecorder()
	pub.ServeHTTP(dlRec2, httptest.NewRequest(http.MethodGet, dlURL, nil))
	if dlRec2.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on second fetch of single-use XLSX download, got %d", dlRec2.Code)
	}
}

func TestPMTilesDirectVectorTileServing(t *testing.T) {
	t.Parallel()
	srv := sharedTestDevSampleServer(t)
	pub := srv.PublicHandler()

	// Prince George (53.9171, -122.7497) at z=5 -> x=5, y=10 in Web Mercator
	tileURL := "/pmtiles/bc-overview/5/5/10.pbf"
	req := httptest.NewRequest(http.MethodGet, tileURL, nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	pub.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s status=%d body=%s", tileURL, rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Content-Type") != "application/x-protobuf" {
		t.Fatalf("expected application/x-protobuf, got %q", rec.Header().Get("Content-Type"))
	}
	if rec.Header().Get("Cache-Control") != "public, max-age=3600, must-revalidate" {
		t.Fatalf("embedded-overview tile must return must-revalidate Cache-Control, got %q", rec.Header().Get("Cache-Control"))
	}
	etag := rec.Header().Get("ETag")
	if etag == "" || rec.Body.Len() == 0 {
		t.Fatalf("expected non-empty ETag and body, got etag=%q len=%d", etag, rec.Body.Len())
	}
	if rec.Header().Get("Content-Encoding") != "gzip" || !strings.Contains(rec.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatalf("expected gzip + Vary: Accept-Encoding on negotiated PMTiles route, got ce=%q vary=%q", rec.Header().Get("Content-Encoding"), rec.Header().Get("Vary"))
	}

	// Non-gzip client receives decompressed MVT without Content-Encoding + Vary: Accept-Encoding
	recPlain := httptest.NewRecorder()
	pub.ServeHTTP(recPlain, httptest.NewRequest(http.MethodGet, tileURL, nil))
	if recPlain.Code != http.StatusOK || recPlain.Header().Get("Content-Encoding") != "" ||
		!strings.Contains(recPlain.Header().Get("Vary"), "Accept-Encoding") || recPlain.Body.Len() == 0 ||
		spatial.IsGzipPayload(recPlain.Body.Bytes()) {
		t.Fatalf("non-gzip PMTiles route mismatch: code=%d ce=%q vary=%q len=%d",
			recPlain.Code, recPlain.Header().Get("Content-Encoding"), recPlain.Header().Get("Vary"), recPlain.Body.Len())
	}

	// HEAD returns headers with empty body
	headRec := httptest.NewRecorder()
	headReq := httptest.NewRequest(http.MethodHead, "/maps/bc-overview/5/5/10.pbf", nil)
	headReq.Header.Set("Accept-Encoding", "gzip")
	pub.ServeHTTP(headRec, headReq)
	if headRec.Code != http.StatusOK || headRec.Body.Len() != 0 || headRec.Header().Get("ETag") != etag ||
		!strings.Contains(headRec.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatalf("HEAD /maps/bc-overview/5/5/10.pbf unexpected: code=%d len=%d etag=%q vary=%q",
			headRec.Code, headRec.Body.Len(), headRec.Header().Get("ETag"), headRec.Header().Get("Vary"))
	}

	// If-None-Match -> 304 Not Modified
	req304 := httptest.NewRequest(http.MethodGet, tileURL, nil)
	req304.Header.Set("If-None-Match", etag)
	rec304 := httptest.NewRecorder()
	pub.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified || !strings.Contains(rec304.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatalf("expected 304 Not Modified + Vary on matching ETag, got %d vary=%q", rec304.Code, rec304.Header().Get("Vary"))
	}

	// Out-of-zoom / empty tile -> 204 No Content with must-revalidate Cache-Control (embedded-overview)
	recOOB := httptest.NewRecorder()
	pub.ServeHTTP(recOOB, httptest.NewRequest(http.MethodGet, "/pmtiles/bc-overview/20/0/0.pbf", nil))
	if recOOB.Code != http.StatusNoContent || recOOB.Header().Get("Cache-Control") != "public, max-age=3600, must-revalidate" {
		t.Fatalf("expected 204 + must-revalidate for embedded-overview out-of-zoom tile, got %d cc=%q", recOOB.Code, recOOB.Header().Get("Cache-Control"))
	}

	// Invalid path/coords -> 400; missing archive -> 404; POST -> 405
	for _, tc := range []struct {
		method string
		path   string
		want   int
	}{
		{http.MethodGet, "/pmtiles/bc-overview/5/99/0.pbf", http.StatusBadRequest},
		{http.MethodGet, "/pmtiles/bc-overview/5/%2e%2e/0.pbf", http.StatusBadRequest},
		{http.MethodGet, "/pmtiles/bc-overview/5/abc/0.pbf", http.StatusBadRequest},
		{http.MethodGet, "/pmtiles/does-not-exist/5/5/10.pbf", http.StatusNotFound},
		{http.MethodPost, tileURL, http.StatusMethodNotAllowed},
	} {
		r := httptest.NewRecorder()
		pub.ServeHTTP(r, httptest.NewRequest(tc.method, tc.path, nil))
		if r.Code != tc.want {
			t.Fatalf("%s %s -> %d, want %d", tc.method, tc.path, r.Code, tc.want)
		}
	}
}

func TestClientAcceptsGzipAndGzipAPIMiddlewareVary(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		header string
		want   bool
	}{
		{"", false},
		{"gzip;q=0", false},
		{"gzip;q=0.0", false},
		{"gzip;q=0.00", false},
		{"*;q=0", false},
		{"gzip;q=0, *", false},
		{"gzip;q=0.5", true},
		{"gzip", true},
		{"deflate, gzip", true},
		{"*", true},
	} {
		if got := clientAcceptsGzip(tc.header); got != tc.want {
			t.Errorf("clientAcceptsGzip(%q) = %v, want %v", tc.header, got, tc.want)
		}
	}

	largeBody := strings.Repeat(`{"plot":"00337","bgc":"SBSmk1"}`, 60) // > 1024 B
	smallBody := `{"ok":true}`                                         // < 1024 B
	mw := gzipAPIMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/test/large":
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(largeBody))
		case "/api/test/small":
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(smallBody))
		case "/api/test/not-modified":
			w.Header().Set("ETag", `"v1"`)
			w.WriteHeader(http.StatusNotModified)
		case "/api/test/binary":
			w.Header().Set("Content-Type", "application/octet-stream")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(largeBody))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))

	// 1. Large compressible + gzip;q=0.5 -> gzipped + single Vary: Accept-Encoding
	reqGz := httptest.NewRequest(http.MethodGet, "/api/test/large", nil)
	reqGz.Header.Set("Accept-Encoding", "gzip;q=0.5")
	recGz := httptest.NewRecorder()
	mw.ServeHTTP(recGz, reqGz)
	if recGz.Code != http.StatusOK || recGz.Header().Get("Content-Encoding") != "gzip" ||
		len(recGz.Header().Values("Vary")) != 1 || recGz.Header().Get("Vary") != "Accept-Encoding" {
		t.Fatalf("large gzip response mismatch: code=%d headers=%+v", recGz.Code, recGz.Header())
	}

	// 2. Large compressible + gzip;q=0.00 or omitted -> uncompressed + Vary: Accept-Encoding
	for _, ae := range []string{"", "gzip;q=0", "gzip;q=0.0", "gzip;q=0.00"} {
		req := httptest.NewRequest(http.MethodGet, "/api/test/large", nil)
		if ae != "" {
			req.Header.Set("Accept-Encoding", ae)
		}
		rec := httptest.NewRecorder()
		mw.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Encoding") != "" ||
			rec.Header().Get("Vary") != "Accept-Encoding" || rec.Body.String() != largeBody {
			t.Fatalf("non-gzip /api/test/large (AE=%q) mismatch: code=%d headers=%+v len=%d", ae, rec.Code, rec.Header(), rec.Body.Len())
		}
	}

	// 3. Small compressible (< 1024 B) with Accept-Encoding: gzip -> uncompressed + Vary: Accept-Encoding
	reqSmall := httptest.NewRequest(http.MethodGet, "/api/test/small", nil)
	reqSmall.Header.Set("Accept-Encoding", "gzip")
	recSmall := httptest.NewRecorder()
	mw.ServeHTTP(recSmall, reqSmall)
	if recSmall.Code != http.StatusOK || recSmall.Header().Get("Content-Encoding") != "" ||
		recSmall.Header().Get("Vary") != "Accept-Encoding" || recSmall.Body.String() != smallBody {
		t.Fatalf("small /api/test/small mismatch: code=%d headers=%+v body=%q", recSmall.Code, recSmall.Header(), recSmall.Body.String())
	}

	// 4. 304 Not Modified (both with and without Accept-Encoding) -> Vary: Accept-Encoding
	for _, ae := range []string{"", "gzip"} {
		req304 := httptest.NewRequest(http.MethodGet, "/api/test/not-modified", nil)
		if ae != "" {
			req304.Header.Set("Accept-Encoding", ae)
		}
		rec304 := httptest.NewRecorder()
		mw.ServeHTTP(rec304, req304)
		if rec304.Code != http.StatusNotModified || rec304.Header().Get("Vary") != "Accept-Encoding" {
			t.Fatalf("304 /api/test/not-modified (AE=%q) mismatch: code=%d headers=%+v", ae, rec304.Code, rec304.Header())
		}
	}

	// 5. Non-compressible binary /api/* response -> no Content-Encoding, no Vary
	reqBin := httptest.NewRequest(http.MethodGet, "/api/test/binary", nil)
	reqBin.Header.Set("Accept-Encoding", "gzip")
	recBin := httptest.NewRecorder()
	mw.ServeHTTP(recBin, reqBin)
	if recBin.Code != http.StatusOK || recBin.Header().Get("Content-Encoding") != "" || recBin.Header().Get("Vary") != "" {
		t.Fatalf("binary /api/test/binary should not be gzipped or vary: code=%d headers=%+v", recBin.Code, recBin.Header())
	}
}
