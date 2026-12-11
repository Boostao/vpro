package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/boostao/vpro/app/internal/accessreader/accesstest"
	lifecyclepkg "github.com/boostao/vpro/app/internal/lifecycle"
	spatialpkg "github.com/boostao/vpro/app/internal/spatial"
	vprocorepkg "github.com/boostao/vpro/app/internal/vprocore"
)

func TestWorkspaceAccessStandaloneSUAndHierarchyInspectAndAttach(t *testing.T) {
	ctx := context.Background()
	services, _, _, _ := openTestDesktopServices(t)
	ctxSvc := findRegisteredService[ContextService](t, services)
	ieSvc := findRegisteredService[ImportExportService](t, services)

	state, err := ctxSvc.GetState(ctx)
	if err != nil {
		t.Fatalf("GetState: %v", err)
	}

	suCols := []accesstest.ColumnDef{
		accesstest.TextCol("PlotNumber", 7),
		accesstest.TextCol("SiteUnit", 50),
	}
	hierCols := []accesstest.ColumnDef{
		accesstest.LongIntCol("ID"),
		accesstest.TextCol("Name", 50),
		accesstest.LongIntCol("Parent"),
		accesstest.IntCol("Level"),
		accesstest.TextCol("Tag", 20),
	}
	// Standalone Access DB with ZERO _Env tables — ONLY *_SU and *_Hierarchy!
	standalonePath := accesstest.WriteDatabase(t, "standalone_su_hier_wiring.accdb", accesstest.DatabaseSpec{
		Format: accesstest.FormatJet4,
		Tables: []accesstest.TableSpec{
			{
				Name:        "CoastClass_SU",
				Description: "VP04",
				Columns:     suCols,
				Rows: [][]accesstest.Cell{
					accesstest.MapRow(suCols, map[string]accesstest.Cell{"PlotNumber": accesstest.TextCell("00337"), "SiteUnit": accesstest.TextCell("CWHvm1/01")}),
					accesstest.MapRow(suCols, map[string]accesstest.Cell{"PlotNumber": accesstest.TextCell("108050"), "SiteUnit": accesstest.TextCell("CWHvm1/05")}),
				},
			},
			{
				Name:        "CoastTree_Hierarchy",
				Description: "VP04",
				Columns:     hierCols,
				Rows: [][]accesstest.Cell{
					accesstest.MapRow(hierCols, map[string]accesstest.Cell{"ID": accesstest.Int32Cell(1), "Name": accesstest.TextCell("CWH"), "Parent": accesstest.Int32Cell(0), "Level": accesstest.Int16Cell(1)}),
					accesstest.MapRow(hierCols, map[string]accesstest.Cell{"ID": accesstest.Int32Cell(2), "Name": accesstest.TextCell("CWHvm1/01"), "Parent": accesstest.Int32Cell(1), "Level": accesstest.Int16Cell(2)}),
				},
			},
		},
	})

	// 1. InspectAttachableFile surfaces standalone SU and Hierarchy entries without requiring _Env.
	insp, err := ctxSvc.InspectAttachableFile(ctx, state.ContextID, standalonePath)
	if err != nil {
		t.Fatalf("InspectAttachableFile: %v", err)
	}
	if insp.FileKind != "access" || !insp.RequiresConvert || len(insp.Projects) != 0 {
		t.Fatalf("unexpected Access inspection header: %+v", insp)
	}
	if len(insp.SUs) != 1 || insp.SUs[0].Name != "CoastClass" || !insp.SUs[0].Compatible {
		t.Fatalf("expected 1 standalone SU CoastClass in InspectAttachableFile, got %+v", insp.SUs)
	}
	if len(insp.Hierarchies) != 1 || insp.Hierarchies[0].Name != "CoastTree" || !insp.Hierarchies[0].Compatible {
		t.Fatalf("expected 1 standalone Hierarchy CoastTree in InspectAttachableFile, got %+v", insp.Hierarchies)
	}
	if insp.AccessInspection == nil || len(insp.AccessInspection.StandaloneSUs) != 1 || len(insp.AccessInspection.StandaloneHierarchies) != 1 {
		t.Fatalf("expected AccessInspection standalone lists populated, got %+v", insp.AccessInspection)
	}

	// 2. Attach standalone SU directly from Access DB and activate it!
	suAttach, err := ctxSvc.AttachWorkspaceResource(ctx, state.ContextID, AttachWorkspaceResourceRequest{
		Kind:     vprocorepkg.WorkspaceResourceSU,
		Path:     standalonePath,
		Name:     "CoastClass",
		Activate: true,
	})
	if err != nil {
		t.Fatalf("AttachWorkspaceResource(SU): %v", err)
	}
	if !suAttach.Converted || !suAttach.Activated || suAttach.State.ActiveSU != "CoastClass" {
		t.Fatalf("expected converted & activated CoastClass SU, got %+v", suAttach)
	}
	state = suAttach.State

	// 3. Attach standalone Hierarchy directly from Access DB and activate it!
	hierAttach, err := ctxSvc.AttachWorkspaceResource(ctx, state.ContextID, AttachWorkspaceResourceRequest{
		Kind:     vprocorepkg.WorkspaceResourceHierarchy,
		Path:     standalonePath,
		Name:     "CoastTree",
		Activate: true,
	})
	if err != nil {
		t.Fatalf("AttachWorkspaceResource(Hierarchy): %v", err)
	}
	if !hierAttach.Converted || !hierAttach.Activated || hierAttach.State.ActiveHierarchy != "CoastTree" {
		t.Fatalf("expected converted & activated CoastTree Hierarchy, got %+v", hierAttach)
	}
	nodes, err := ctxSvc.GetHierarchyNodes(ctx)
	if err != nil || len(nodes) != 2 {
		t.Fatalf("GetHierarchyNodes after standalone Access Hierarchy attach: len=%d err=%v", len(nodes), err)
	}

	// 4. Direct ImportExportService standalone SU / Hierarchy conversions also work cleanly.
	suOut := filepath.Join(t.TempDir(), "DirectCoast_SU.db")
	suRes, err := ieSvc.ImportAccessStandaloneSU(ctx, hierAttach.State.ContextID, AccessStandaloneSUImportRequest{
		SourcePath:      standalonePath,
		SourceSUName:    "CoastClass",
		TargetSUName:    "DirectCoast",
		DestinationPath: suOut,
	})
	if err != nil || suRes.TargetSUName != "DirectCoast" || suRes.RowCount != 2 {
		t.Fatalf("ImportAccessStandaloneSU failed: res=%+v err=%v", suRes, err)
	}
	hierOut := filepath.Join(t.TempDir(), "DirectTree_Hierarchy.db")
	hierRes, err := ieSvc.ImportAccessStandaloneHierarchy(ctx, hierAttach.State.ContextID, AccessStandaloneHierarchyImportRequest{
		SourcePath:          standalonePath,
		SourceHierarchyName: "CoastTree",
		TargetHierarchyName: "DirectTree",
		DestinationPath:     hierOut,
	})
	if err != nil || hierRes.TargetHierarchyName != "DirectTree" || hierRes.RowCount != 2 {
		t.Fatalf("ImportAccessStandaloneHierarchy failed: res=%+v err=%v", hierRes, err)
	}
}

func TestImportExportStandaloneMensurationIntoActiveProject(t *testing.T) {
	ctx := context.Background()
	services, _, _, _ := openTestDesktopServices(t)
	ctxSvc := findRegisteredService[ContextService](t, services)
	ieSvc := findRegisteredService[ImportExportService](t, services)
	plotEntrySvc := findRegisteredService[PlotEntryService](t, services)

	state, err := ctxSvc.GetState(ctx)
	if err != nil {
		t.Fatalf("GetState: %v", err)
	}

	tpCols := []accesstest.ColumnDef{
		accesstest.TextCol("PlotNumber", 7),
		accesstest.TextCol("SubPlot", 30),
		accesstest.LongIntCol("MeasurementID"),
		accesstest.BoolCol("CruisePlot"),
		accesstest.FloatCol("BAF"),
	}
	treesCols := []accesstest.ColumnDef{
		accesstest.TextCol("PlotNumber", 7),
		accesstest.TextCol("SubPlot", 30),
		accesstest.LongIntCol("MeasurementID"),
		accesstest.IntCol("TreeNum"),
		accesstest.TextCol("TreeSpp", 10),
		accesstest.FloatCol("DBH"),
	}
	treeOnlyPath := accesstest.WriteDatabase(t, "standalone_trees_wiring.accdb", accesstest.DatabaseSpec{
		Format: accesstest.FormatJet4,
		Tables: []accesstest.TableSpec{
			{
				Name:        "FieldTrees_TreePlot",
				Description: "Ver03",
				Columns:     tpCols,
				Rows: [][]accesstest.Cell{
					accesstest.MapRow(tpCols, map[string]accesstest.Cell{
						"PlotNumber":    accesstest.TextCell("108050"),
						"SubPlot":       accesstest.TextCell("A"),
						"MeasurementID": accesstest.Int32Cell(1),
						"CruisePlot":    accesstest.BoolCell(true),
						"BAF":           accesstest.Float32Cell(8.0),
					}),
					accesstest.MapRow(tpCols, map[string]accesstest.Cell{
						"PlotNumber":    accesstest.TextCell("9999999"),
						"SubPlot":       accesstest.TextCell("A"),
						"MeasurementID": accesstest.Int32Cell(1),
					}),
				},
			},
			{
				Name:        "FieldTrees_Trees",
				Description: "Ver03",
				Columns:     treesCols,
				Rows: [][]accesstest.Cell{
					accesstest.MapRow(treesCols, map[string]accesstest.Cell{
						"PlotNumber":    accesstest.TextCell("108050"),
						"SubPlot":       accesstest.TextCell("A"),
						"MeasurementID": accesstest.Int32Cell(1),
						"TreeNum":       accesstest.Int16Cell(1),
						"TreeSpp":       accesstest.TextCell("Fd"),
						"DBH":           accesstest.Float32Cell(42.5),
					}),
				},
			},
		},
	})

	insp, err := ieSvc.InspectAccessDatabase(ctx, state.ContextID, treeOnlyPath)
	if err != nil {
		t.Fatalf("InspectAccessDatabase: %v", err)
	}
	if len(insp.Projects) != 0 || len(insp.Mensuration) != 1 || !insp.Mensuration[0].StandaloneTreeOnly {
		t.Fatalf("expected 0 projects and 1 standalone mensuration candidate, got projects=%d mens=%+v", len(insp.Projects), insp.Mensuration)
	}

	res, err := ieSvc.ImportAccessStandaloneMensuration(ctx, state.ContextID, AccessStandaloneMensurationImportRequest{
		SourcePath: treeOnlyPath,
	})
	if err != nil {
		t.Fatalf("ImportAccessStandaloneMensuration: %v", err)
	}
	if !res.StandaloneTreeOnly || res.TreePlotRowsImported != 1 || res.TreesRowsImported != 1 || res.QuarantinedOrphanRows != 1 {
		t.Fatalf("unexpected standalone mensuration import result: %+v", res)
	}

	mens, err := plotEntrySvc.GetPlotMensuration(ctx, state.ContextID, "108050")
	if err != nil || mens == nil || !mens.HasTables || len(mens.TreePlots) != 1 || len(mens.Trees) != 1 {
		t.Fatalf("PlotEntryService.GetPlotMensuration after standalone import failed: mens=%+v err=%v", mens, err)
	}
}

func TestContextServiceListPlotCatalogListAllPlotNumbersAndCopyPlot(t *testing.T) {
	ctx := context.Background()
	services, _, _, _ := openTestDesktopServices(t)
	ctxSvc := findRegisteredService[ContextService](t, services)
	plotEntrySvc := findRegisteredService[PlotEntryService](t, services)

	state, err := ctxSvc.GetState(ctx)
	if err != nil {
		t.Fatalf("GetState: %v", err)
	}

	fullPage, err := ctxSvc.ListPlotCatalog(ctx, state.ContextID, 2000)
	if err != nil || fullPage.Total == 0 || len(fullPage.Plots) != fullPage.Total {
		t.Fatalf("ListPlotCatalog(2000) failed: page=%+v err=%v", fullPage, err)
	}
	smallPage, err := ctxSvc.ListPlotCatalog(ctx, state.ContextID, 3)
	if err != nil || len(smallPage.Plots) != 3 || smallPage.Total != fullPage.Total {
		t.Fatalf("ListPlotCatalog(3) failed: page=%+v err=%v", smallPage, err)
	}

	allNumbers, err := ctxSvc.ListAllPlotNumbers(ctx, state.ContextID)
	if err != nil || len(allNumbers) != fullPage.Total || !slices.IsSorted(allNumbers) {
		t.Fatalf("ListAllPlotNumbers failed: len=%d total=%d sorted=%v err=%v", len(allNumbers), fullPage.Total, slices.IsSorted(allNumbers), err)
	}
	if !slices.Contains(allNumbers, "108050") {
		t.Fatalf("expected Sample plot 108050 in ListAllPlotNumbers, got %v", allNumbers[:min(5, len(allNumbers))])
	}

	srcVeg, err := ctxSvc.ListVegRecords(ctx, state.ContextID, "108050")
	if err != nil {
		t.Fatalf("ListVegRecords(108050): %v", err)
	}
	copied, err := ctxSvc.CopyPlot(ctx, state.ContextID, "108050", "CPY001")
	if err != nil || copied == nil || copied.PlotNumber != "CPY001" {
		t.Fatalf("CopyPlot(108050 -> CPY001) failed: copied=%+v err=%v", copied, err)
	}
	if copied.Locked {
		t.Fatal("expected copied plot Locked (Flag) to reset to false")
	}
	copiedVeg, err := plotEntrySvc.ListVegRecords(ctx, "CPY001")
	if err != nil || len(copiedVeg) != len(srcVeg) {
		t.Fatalf("copied Veg record count = %d, want %d (err=%v)", len(copiedVeg), len(srcVeg), err)
	}
	afterNumbers, err := ctxSvc.ListAllPlotNumbers(ctx, state.ContextID)
	if err != nil || len(afterNumbers) != len(allNumbers)+1 || !slices.Contains(afterNumbers, "CPY001") {
		t.Fatalf("ListAllPlotNumbers did not include CPY001: len=%d err=%v", len(afterNumbers), err)
	}

	// Verify CopyPlot honors desktop edit-lock when auth lock is enabled.
	t.Run("CopyPlotAuthLock", func(t *testing.T) {
		dataDir := t.TempDir()
		configDir := t.TempDir()
		refs := openReferenceCatalogBundle(dataDir)
		cloud := NewCloudSyncManager(configDir)
		closeSvc, err := lifecyclepkg.NewCloseService(func(string) bool { return false }, func() {})
		if err != nil {
			refs.Close()
			cloud.Close()
			t.Fatal(err)
		}
		emptyEnv := func(string) (string, bool) { return "", false }
		lockedSvcs, graph := buildDesktopServicesWithAuthLock(dataDir, configDir, refs, cloud, closeSvc, emptyEnv, true)
		t.Cleanup(func() {
			graph.tracker.shutdown(refs, cloud)
		})
		lockedCtxSvc := findRegisteredService[ContextService](t, lockedSvcs)
		st, err := lockedCtxSvc.GetState(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := lockedCtxSvc.CopyPlot(ctx, st.ContextID, "108050", "LCKCPY"); !errors.Is(err, vprocorepkg.ErrEditingLockedSignInRequired) {
			t.Fatalf("unsigned CopyPlot = %v, want ErrEditingLockedSignInRequired", err)
		}
	})
}

func TestSettingsRPCsRRuntimeOptionsAboutInfoAndOSHelpers(t *testing.T) {
	ctx := context.Background()
	services, _, dataDir, configDir := openTestDesktopServices(t)
	lifecycleSvc := findRegisteredService[LifecycleService](t, services)
	envReportSvc := findRegisteredService[EnvironmentReportService](t, services)
	helpSvc := findRegisteredService[HelpService](t, services)

	// 1. AboutInfo includes OS and Arch.
	about, err := helpSvc.GetAboutInfo(ctx)
	if err != nil {
		t.Fatalf("GetAboutInfo: %v", err)
	}
	if about.OS != runtime.GOOS || about.Arch != runtime.GOARCH {
		t.Fatalf("AboutInfo OS/Arch = (%q, %q), want (%q, %q)", about.OS, about.Arch, runtime.GOOS, runtime.GOARCH)
	}

	// 2. GetUserSettings works on cold boot.
	initial, err := lifecycleSvc.GetUserSettings(ctx)
	if err != nil || initial == nil {
		t.Fatalf("GetUserSettings: %+v (%v)", initial, err)
	}
	if initial.DataDir != "" || initial.RscriptPath != "" {
		t.Fatalf("unexpected initial user settings: %+v", initial)
	}

	// 3. Create a synthetic Rscript executable stub to verify TestRscriptPath, SaveUserSettings,
	//    and EnvironmentReportService.rRuntimeOptions() reading System.RExeLocation!
	customDataDir := filepath.Join(t.TempDir(), "custom-vpro-data")
	fakeRscript := filepath.Join(t.TempDir(), "fake-rscript")
	if runtime.GOOS == "windows" {
		fakeRscript += ".bat"
		if err := os.WriteFile(fakeRscript, []byte("@echo Rscript (R) version 4.5.0 (2025-04-11)\r\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	} else {
		if err := os.WriteFile(fakeRscript, []byte("#!/bin/sh\necho 'Rscript (R) version 4.5.0 (2025-04-11)'\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	testRes, err := lifecycleSvc.TestRscriptPath(ctx, fakeRscript)
	if err != nil || testRes == nil || !testRes.OK || !strings.Contains(testRes.Version, "4.5.0") {
		t.Fatalf("TestRscriptPath(valid stub) failed: res=%+v err=%v", testRes, err)
	}
	badRes, err := lifecycleSvc.TestRscriptPath(ctx, filepath.Join(t.TempDir(), "missing-rscript"))
	if err != nil || badRes == nil || badRes.OK || badRes.Message == "" {
		t.Fatalf("TestRscriptPath(missing) expected OK=false with message, got res=%+v err=%v", badRes, err)
	}

	// Saving the already-active dataDir reports RestartRequired=false; changing to a new folder reports RestartRequired=true.
	sameDirSaved, err := lifecycleSvc.SaveUserSettings(ctx, dataDir, fakeRscript)
	if err != nil || sameDirSaved == nil || sameDirSaved.RestartRequired || sameDirSaved.RscriptPath != fakeRscript {
		t.Fatalf("SaveUserSettings(active dataDir) failed: saved=%+v err=%v", sameDirSaved, err)
	}

	saved, err := lifecycleSvc.SaveUserSettings(ctx, customDataDir, fakeRscript)
	if err != nil || saved == nil {
		t.Fatalf("SaveUserSettings: %v", err)
	}
	if saved.DataDir != customDataDir || saved.RscriptPath != fakeRscript || !saved.RestartRequired {
		t.Fatalf("unexpected saved user settings: %+v", saved)
	}

	// Verify EnvironmentReportService.rRuntimeOptions() picks up configured System.RExeLocation live!
	liveEnvReport, releaseEnv := envReportSvc.acquire()
	opts := liveEnvReport.rRuntimeOptions()
	releaseEnv()
	if len(opts) != 1 || opts[0].DataDir != dataDir || opts[0].RscriptPath != fakeRscript {
		t.Fatalf("EnvironmentReportService.rRuntimeOptions() = %+v, want DataDir=%q RscriptPath=%q", opts, dataDir, fakeRscript)
	}

	// Verify config.yml persisted both values and resetting clears them cleanly.
	rawCfg, err := os.ReadFile(filepath.Join(configDir, "config.yml"))
	if err != nil || !strings.Contains(string(rawCfg), "RExeLocation") || !strings.Contains(string(rawCfg), "DataDir") {
		t.Fatalf("expected persisted DataDir/RExeLocation in config.yml, err=%v", err)
	}
	reset, err := lifecycleSvc.SaveUserSettings(ctx, "", "")
	if err != nil || reset.DataDir != "" || reset.RscriptPath != "" {
		t.Fatalf("SaveUserSettings reset failed: %+v (%v)", reset, err)
	}

	// 4. DetectRscriptPath + ChooseDirectory cancellation + OpenFileInDefaultApp/OpenFileWithOSDefault validation.
	if _, err := lifecycleSvc.DetectRscriptPath(ctx); err != nil {
		t.Fatalf("DetectRscriptPath: %v", err)
	}
	cancelledCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := lifecycleSvc.ChooseDirectory(cancelledCtx, "Pick Dir", dataDir); !errors.Is(err, context.Canceled) {
		t.Fatalf("ChooseDirectory(cancelled) = %v, want context.Canceled", err)
	}
	if err := lifecycleSvc.OpenFileInDefaultApp(ctx, "https://example.com/evil.kml"); err == nil {
		t.Fatal("expected OpenFileInDefaultApp to reject URI scheme")
	}
	if err := lifecycleSvc.OpenFileWithOSDefault(ctx, filepath.Join(t.TempDir(), "missing.kml")); err == nil {
		t.Fatal("expected OpenFileWithOSDefault to reject missing file")
	}
}

func TestColdBootConstructsSinglePMTilesAttributor(t *testing.T) {
	origFactory := NewPMTilesAttributor
	var calls atomic.Int32
	NewPMTilesAttributor = func(dataDir string, extraDirs ...string) *spatialpkg.PMTilesAttributor {
		calls.Add(1)
		return origFactory(dataDir, extraDirs...)
	}
	t.Cleanup(func() {
		NewPMTilesAttributor = origFactory
	})

	// 1. Normal cold boot constructs NewPMTilesAttributor strictly once (no duplicate initialBundle + activateRuntime init).
	services, graph, _, _ := openTestDesktopServices(t)
	if got := calls.Load(); got != 1 {
		t.Fatalf("normal cold boot constructed PMTilesAttributor %d times, want strictly 1", got)
	}
	spatialSvc := findRegisteredService[SpatialService](t, services)
	if _, err := spatialSvc.SuggestSpatialAttributes(context.Background(), 54.0, -125.0); err != nil {
		t.Fatalf("SuggestSpatialAttributes on normal cold boot failed: %v", err)
	}
	_ = graph

	// 2. Broken-config recovery cold boot also constructs NewPMTilesAttributor strictly once (fallback only).
	calls.Store(0)
	recDataDir := t.TempDir()
	recConfigDir := t.TempDir()
	seedRecoveryBrokenConfig(t, recDataDir, recConfigDir)
	refs := openReferenceCatalogBundle(recDataDir)
	defer refs.Close()
	cloud := NewCloudSyncManager(recConfigDir)
	defer cloud.Close()
	recGraph := newWailsServiceGraph(recDataDir, recConfigDir, refs, cloud, nil, func(string) (string, bool) { return "", false })
	defer recGraph.tracker.shutdown(refs, cloud)

	if recGraph.lifecycle.GetStartupState().Ready {
		t.Fatal("expected recovery cold boot Ready=false")
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("recovery cold boot constructed PMTilesAttributor %d times, want strictly 1", got)
	}
	if _, err := recGraph.spatial.SuggestSpatialAttributes(context.Background(), 54.0, -125.0); err != nil {
		t.Fatalf("SuggestSpatialAttributes in recovery mode failed: %v", err)
	}
}
