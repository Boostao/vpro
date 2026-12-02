//go:build !vpro_headless

package interchange

import (
	"context"
	"database/sql"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/boostao/vpro/app/internal/accessreader"
	"github.com/boostao/vpro/app/internal/accessreader/accesstest"
	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/testfixtures"
	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

func assertSQLiteWAL(t *testing.T, dbPath string) {
	t.Helper()
	ro, oErr := sql.Open("sqlite3", sqlutil.SqliteFileURI(dbPath, "ro"))
	if oErr != nil {
		t.Fatalf("open %s for WAL check: %v", dbPath, oErr)
	}
	defer ro.Close()
	var mode string
	if qErr := ro.QueryRow("PRAGMA journal_mode;").Scan(&mode); qErr != nil || !strings.EqualFold(mode, "wal") {
		t.Fatalf("expected WAL journal_mode on %s, got %q (%v)", filepath.Base(dbPath), mode, qErr)
	}
}

type accessImportCaseSpec struct {
	sourcePath    string
	sourceProject string
	targetProject string
	wantVersion   string
	wantPlots     int
	activate      bool
}

func runInspectAndImportAccessProject(
	t *testing.T,
	service *vprocore.ContextService,
	contextID string,
	destDir string,
	tc accessImportCaseSpec,
) (AccessProjectImportResult, string) {
	t.Helper()

	inspection, err := InspectAccessDatabase(service, context.Background(), contextID, tc.sourcePath)
	if err != nil {
		t.Fatalf("InspectAccessDatabase: %v", err)
	}
	var found *AccessProjectCandidate
	for i := range inspection.Projects {
		if strings.EqualFold(inspection.Projects[i].SourceProject, tc.sourceProject) {
			found = &inspection.Projects[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("project %s not found in %+v", tc.sourceProject, inspection.Projects)
	}
	if !found.Compatible || found.SourceVersion != tc.wantVersion || found.PlotCount != tc.wantPlots {
		t.Fatalf("unexpected candidate metadata: %+v", *found)
	}

	destFile := filepath.Join(destDir, tc.targetProject+".db")
	res, err := ImportAccessProject(service, context.Background(), contextID, AccessProjectImportRequest{
		SourcePath:        tc.sourcePath,
		SourceProject:     tc.sourceProject,
		TargetProject:     tc.targetProject,
		DestinationPath:   destFile,
		ActivateOnSuccess: tc.activate,
	})
	if err != nil {
		t.Fatalf("ImportAccessProject: %v", err)
	}
	if res.TargetProject != tc.targetProject || res.PlotCount != tc.wantPlots || res.SourceVersion != tc.wantVersion {
		t.Fatalf("unexpected import result: %+v", res)
	}
	assertSQLiteWAL(t, destFile)
	actualSHA, shaErr := streamFileSHA256(destFile)
	if shaErr != nil || actualSHA != res.DestinationSHA {
		t.Fatalf("DestinationSHA mismatch after WAL init: got %q want %q (%v)", actualSHA, res.DestinationSHA, shaErr)
	}

	nextContextID := contextID
	if tc.activate {
		if !res.Activated || res.State == nil || res.State.ActiveProject != tc.targetProject {
			t.Fatalf("expected activated state for %s, got %+v", tc.targetProject, res.State)
		}
		nextContextID = res.State.ContextID
		page, err := service.Projects.ListPlots(context.Background(), 0, 10)
		if err != nil || page.Total != tc.wantPlots {
			t.Fatalf("ListPlots after activation: total=%d want=%d err=%v", page.Total, tc.wantPlots, err)
		}
		for _, pl := range page.Plots {
			audits, aErr := service.ListAuditReadEntries(context.Background(), nextContextID, pl.PlotNumber)
			if aErr != nil {
				t.Fatalf("ListAuditReadEntries(%s/%s) failed: %v", tc.targetProject, pl.PlotNumber, aErr)
			}
			for _, entry := range audits {
				if entry.Project != tc.targetProject {
					t.Fatalf("expected normalized Audit.Project=%q, got %q", tc.targetProject, entry.Project)
				}
			}
		}
	}
	return res, nextContextID
}

func TestConvertLongLatToDeg(t *testing.T) {
	if got := convertLongLatToDeg(nil, int64(30), float64(0)); got != nil {
		t.Fatalf("expected nil when degrees is nil, got %v", got)
	}
	got, ok := convertLongLatToDeg(float64(123), float64(30), float64(0)).(float64)
	if !ok || math.Abs(got-123.5) > 1e-9 {
		t.Fatalf("expected 123.5, got %v", got)
	}
	got2, ok := convertLongLatToDeg(float64(49), nil, nil).(float64)
	if !ok || math.Abs(got2-49.0) > 1e-9 {
		t.Fatalf("expected 49.0, got %v", got2)
	}
}

func TestInspectExternalSQLiteFile(t *testing.T) {
	service, state := vprotest.ContextServiceFixture(t)
	inspection, err := service.InspectExternalSQLiteFile(context.Background(), state.ContextID, state.ProjectPath)
	if err != nil {
		t.Fatal(err)
	}
	if !vprocore.SameDesktopPath(inspection.SelectedPath, state.ProjectPath) {
		t.Fatalf("selectedPath = %q, want %q", inspection.SelectedPath, state.ProjectPath)
	}
	if len(inspection.Projects) != 1 || inspection.Projects[0].Name != "Sample" || !inspection.Projects[0].Compatible {
		t.Fatalf("unexpected projects: %+v", inspection.Projects)
	}
	if len(inspection.SUs) == 0 || inspection.SUs[0].Name != "Sample" {
		t.Fatalf("unexpected SUs: %+v", inspection.SUs)
	}
}

func TestInspectAndImportAccessProjectsAllVersionsSynthetic(t *testing.T) {
	service, state := vprotest.ContextServiceFixture(t)
	destDir := t.TempDir()

	if err := service.Projects.EnsureActiveProjectWAL(context.Background()); err != nil {
		t.Fatalf("EnsureActiveProjectWAL on Sample.db: %v", err)
	}
	assertSQLiteWAL(t, state.ProjectPath)

	currentContextID := state.ContextID

	t.Run("VP08_Synthetic", func(t *testing.T) {
		srcPath := accesstest.WriteSynthVP08Project(t, "Sample", accesstest.VP08Options{
			IncludeCompanions: true,
			IncludeOrphanVeg:  true,
		})
		res, nextCtxID := runInspectAndImportAccessProject(t, service, currentContextID, destDir, accessImportCaseSpec{
			sourcePath:    srcPath,
			sourceProject: "Sample",
			targetProject: "ImportedVP08",
			wantVersion:   "VP08",
			wantPlots:     2,
			activate:      true,
		})
		currentContextID = nextCtxID

		if res.QuarantinedOrphanRows != 1 || res.QuarantinedMalformedRow != 0 {
			t.Fatalf("expected 1 quarantined orphan row and 0 malformed rows, got orphan=%d malformed=%d",
				res.QuarantinedOrphanRows, res.QuarantinedMalformedRow)
		}
		if !slices.Contains(res.ImportedSUs, "Sample") {
			t.Fatalf("expected ImportedSUs to include Sample, got %v", res.ImportedSUs)
		}

		db, err := sqlutil.OpenReadOnly(res.DestinationPath)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		var plotType, zone, subZone, polyNum string
		var sppComplete, flag int64
		if err := db.QueryRow(`
			SELECT typeof("PlotNumber"), "Zone", "SubZone", "SV_PolygonNumber",
			       CAST("SpeciesListComplete" AS INTEGER), CAST("Flag" AS INTEGER)
			FROM "ImportedVP08_Env"
			WHERE typeof("PlotNumber") = 'text' AND CAST("PlotNumber" AS BLOB) = CAST('00337' AS BLOB)
		`).Scan(&plotType, &zone, &subZone, &polyNum, &sppComplete, &flag); err != nil {
			t.Fatalf("leading-zero VP08 plot '00337' lookup failed: %v", err)
		}
		if plotType != "text" || zone != "CWH" || subZone != "vm1" || polyNum != "POLY-001" || sppComplete != -1 || flag != 0 {
			t.Fatalf("unexpected VP08 plot '00337' values: type=%s zone=%q subzone=%q poly=%q sppComplete=%d flag=%d",
				plotType, zone, subZone, polyNum, sppComplete, flag)
		}

		var vegCount, orphanInVeg int
		if err := db.QueryRow(`SELECT COUNT(*) FROM "ImportedVP08_Veg"`).Scan(&vegCount); err != nil || vegCount != 4 {
			t.Fatalf("expected 4 valid ImportedVP08_Veg rows (orphan excluded), got %d (err=%v)", vegCount, err)
		}
		if err := db.QueryRow(`SELECT COUNT(*) FROM "ImportedVP08_Veg" WHERE "PlotNumber" = '99999'`).Scan(&orphanInVeg); err != nil || orphanInVeg != 0 {
			t.Fatalf("orphan plot '99999' must not be inserted into ImportedVP08_Veg: got %d (err=%v)", orphanInVeg, err)
		}

		var qPlot, qReason string
		if err := db.QueryRow(`SELECT "PlotNumber", "Reason" FROM "__VPRO_ImportQuarantine" WHERE "PlotNumber" = '99999'`).Scan(&qPlot, &qReason); err != nil {
			t.Fatalf("expected orphan Veg row '99999' in __VPRO_ImportQuarantine: %v", err)
		}
		if qPlot != "99999" || qReason != "orphan_missing_env_plot" {
			t.Fatalf("unexpected quarantine record: plot=%q reason=%q", qPlot, qReason)
		}

		var reservedOrphanID bool
		qVeg := vprocore.QuoteHeaderIdentifier("ImportedVP08_Veg")
		if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM "__VPRO_ChildIdentity" WHERE "ChildTable" = ? AND "ID" = 5)`, qVeg).Scan(&reservedOrphanID); err != nil || !reservedOrphanID {
			t.Fatalf("expected quarantined orphan Veg ID=5 reserved in __VPRO_ChildIdentity for %s (err=%v)", qVeg, err)
		}
	})

	t.Run("VP07_Synthetic", func(t *testing.T) {
		srcPath := accesstest.WriteSynthVP07Project(t, "VPro15")
		res, nextCtxID := runInspectAndImportAccessProject(t, service, currentContextID, destDir, accessImportCaseSpec{
			sourcePath:    srcPath,
			sourceProject: "VPro15",
			targetProject: "ConvertedVP07",
			wantVersion:   "VP07",
			wantPlots:     2,
			activate:      true,
		})
		currentContextID = nextCtxID

		db, err := sqlutil.OpenReadOnly(res.DestinationPath)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		var svPoly string
		var svFlood int64
		var svHeight, activeLayer float64
		if err := db.QueryRow(`
			SELECT "SV_PolygonNumber", CAST("SV_FloodPlain" AS INTEGER), "SV_StandHeight", "ActiveLayerDepth"
			FROM "ConvertedVP07_Env"
			WHERE typeof("PlotNumber") = 'text' AND CAST("PlotNumber" AS BLOB) = CAST('00337' AS BLOB)
		`).Scan(&svPoly, &svFlood, &svHeight, &activeLayer); err != nil {
			t.Fatalf("VP07 mapped Env row '00337' lookup failed: %v", err)
		}
		if svPoly != "POLY-1501" || svFlood != 0 || math.Abs(svHeight-38.0) > 1e-4 || math.Abs(activeLayer-55.0) > 1e-4 {
			t.Fatalf("unexpected VP07 Env mapping for '00337': poly=%q flood=%d height=%v activeLayer=%v",
				svPoly, svFlood, svHeight, activeLayer)
		}

		var startDate, quality, userSU, gisBGC string
		var updated int64
		if err := db.QueryRow(`
			SELECT CAST("StartDate" AS TEXT), "SitePlotQuality", "UserSiteUnit", "GIS_BGC", CAST("UpdatedFromCards" AS INTEGER)
			FROM "ConvertedVP07_Admin"
			WHERE typeof("Plot") = 'text' AND CAST("Plot" AS BLOB) = CAST('00337' AS BLOB)
		`).Scan(&startDate, &quality, &userSU, &gisBGC, &updated); err != nil {
			t.Fatalf("VP07 split Admin row '00337' lookup failed: %v", err)
		}
		if startDate != "2015" || quality != "G" || userSU != "CWHvm1/01" || gisBGC != "CWHvm1" || updated != -1 {
			t.Fatalf("unexpected VP07 Admin split row: startDate=%q quality=%q userSU=%q gisBGC=%q updated=%d",
				startDate, quality, userSU, gisBGC, updated)
		}

		var metaCount, auditCount, foreignAuditCount int
		if err := db.QueryRow(`SELECT COUNT(*) FROM "ConvertedVP07_Metadata"`).Scan(&metaCount); err != nil || metaCount != 0 {
			t.Fatalf("expected empty ConvertedVP07_Metadata per ImportVPro07 contract, got %d (err=%v)", metaCount, err)
		}
		if err := db.QueryRow(`SELECT COUNT(*) FROM "ConvertedVP07_Audit"`).Scan(&auditCount); err != nil || auditCount != 3 {
			t.Fatalf("expected 3 rows in ConvertedVP07_Audit, got %d (err=%v)", auditCount, err)
		}
		if err := db.QueryRow(`SELECT COUNT(*) FROM "ConvertedVP07_Audit" WHERE "Project" IS NULL OR "Project" <> 'ConvertedVP07'`).Scan(&foreignAuditCount); err != nil || foreignAuditCount != 0 {
			t.Fatalf("expected 0 foreign Project rows in ConvertedVP07_Audit, got %d (err=%v)", foreignAuditCount, err)
		}
	})

	t.Run("VP06_Synthetic", func(t *testing.T) {
		srcPath := accesstest.WriteSynthVP06Project(t, "VPro13")
		res, nextCtxID := runInspectAndImportAccessProject(t, service, currentContextID, destDir, accessImportCaseSpec{
			sourcePath:    srcPath,
			sourceProject: "VPro13",
			targetProject: "ConvertedVP06",
			wantVersion:   "VP06",
			wantPlots:     2,
			activate:      true,
		})
		currentContextID = nextCtxID

		db, err := sqlutil.OpenReadOnly(res.DestinationPath)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		var startDate, quality, userSU, notes string
		var updated int64
		if err := db.QueryRow(`
			SELECT CAST("StartDate" AS TEXT), "SitePlotQuality", "UserSiteUnit", "OfficeNotes", CAST("UpdatedFromCards" AS INTEGER)
			FROM "ConvertedVP06_Admin"
			WHERE typeof("Plot") = 'text' AND CAST("Plot" AS BLOB) = CAST('00337' AS BLOB)
		`).Scan(&startDate, &quality, &userSU, &notes, &updated); err != nil {
			t.Fatalf("VP06 split Admin row '00337' lookup failed: %v", err)
		}
		if !strings.HasPrefix(startDate, "2013-07-04") || quality != "G" || userSU != "CWHvm1/01" || notes != "VP06 plot 00337" || updated != -1 {
			t.Fatalf("unexpected VP06 Admin split row: startDate=%q quality=%q userSU=%q notes=%q updated=%d",
				startDate, quality, userSU, notes, updated)
		}

		// Legacy VP06 _Audit has no Project column; import must synthesize TargetProject ownership.
		var auditCount, foreignAuditCount int
		if err := db.QueryRow(`SELECT COUNT(*) FROM "ConvertedVP06_Audit"`).Scan(&auditCount); err != nil || auditCount != 2 {
			t.Fatalf("expected 2 rows in ConvertedVP06_Audit, got %d (err=%v)", auditCount, err)
		}
		if err := db.QueryRow(`SELECT COUNT(*) FROM "ConvertedVP06_Audit" WHERE "Project" IS NULL OR "Project" <> 'ConvertedVP06'`).Scan(&foreignAuditCount); err != nil || foreignAuditCount != 0 {
			t.Fatalf("expected synthesized Project='ConvertedVP06' on all _Audit rows, found %d mismatched (err=%v)", foreignAuditCount, err)
		}
	})

	t.Run("VP05_Synthetic", func(t *testing.T) {
		srcPath := accesstest.WriteSynthVP05Project(t, "VPro03")
		res, nextCtxID := runInspectAndImportAccessProject(t, service, currentContextID, destDir, accessImportCaseSpec{
			sourcePath:    srcPath,
			sourceProject: "VPro03",
			targetProject: "ConvertedVP05",
			wantVersion:   "VP05",
			wantPlots:     2,
			activate:      true,
		})
		currentContextID = nextCtxID

		db, err := sqlutil.OpenReadOnly(res.DestinationPath)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		var fieldNum, projID, region, surfShape, bedrock, cfLith, photo string
		var lat, lon float64
		if err := db.QueryRow(`
			SELECT "FieldNumber", "ProjectID", "FSRegionDistrict", "SurfaceShape",
			       "BedrockGeology1", "CoarseFragLith1", "Photo", "Latitude", "Longitude"
			FROM "ConvertedVP05_Env"
			WHERE typeof("PlotNumber") = 'text' AND CAST("PlotNumber" AS BLOB) = CAST('00337' AS BLOB)
		`).Scan(&fieldNum, &projID, &region, &surfShape, &bedrock, &cfLith, &photo, &lat, &lon); err != nil {
			t.Fatalf("VP05 mapped Env row '00337' lookup failed: %v", err)
		}
		if fieldNum != "S00337" || projID != "VPro03" || region != "RWC.DSI" ||
			surfShape != "ST" || bedrock != "GR" || cfLith != "GR" || photo != "R01-12" {
			t.Fatalf("unexpected VP05 remapped columns: field=%q proj=%q region=%q surf=%q bedrock=%q cf=%q photo=%q",
				fieldNum, projID, region, surfShape, bedrock, cfLith, photo)
		}
		if math.Abs(lat-49.5) > 1e-6 || math.Abs(lon-123.26) > 1e-6 {
			t.Fatalf("unexpected VP05 DMS->DD conversion for '00337': lat=%v (want 49.5) lon=%v (want 123.26)", lat, lon)
		}

		var quality, userSU string
		var humusThick float64
		if err := db.QueryRow(`
			SELECT "SitePlotQuality", "UserSiteUnit", "HumusThickness"
			FROM "ConvertedVP05_Admin"
			WHERE typeof("Plot") = 'text' AND CAST("Plot" AS BLOB) = CAST('00337' AS BLOB)
		`).Scan(&quality, &userSU, &humusThick); err != nil {
			t.Fatalf("VP05 synthesized Admin row '00337' lookup failed: %v", err)
		}
		if quality != "G" || userSU != "CWHvm1/01" || math.Abs(humusThick-7.5) > 1e-4 {
			t.Fatalf("unexpected VP05 Admin values: quality=%q userSU=%q humusThick=%v", quality, userSU, humusThick)
		}

		var auditCount, foreignAuditCount int
		if err := db.QueryRow(`SELECT COUNT(*) FROM "ConvertedVP05_Audit"`).Scan(&auditCount); err != nil || auditCount != 2 {
			t.Fatalf("expected 2 rows in ConvertedVP05_Audit, got %d (err=%v)", auditCount, err)
		}
		if err := db.QueryRow(`SELECT COUNT(*) FROM "ConvertedVP05_Audit" WHERE "Project" IS NULL OR "Project" <> 'ConvertedVP05'`).Scan(&foreignAuditCount); err != nil || foreignAuditCount != 0 {
			t.Fatalf("expected synthesized Project='ConvertedVP05' on all _Audit rows, found %d mismatched (err=%v)", foreignAuditCount, err)
		}
	})
}

func TestInspectAndImportAccessProjectsAllVersionsOracle(t *testing.T) {
	cases := []struct {
		name          string
		fixtureKey    string
		sourceProject string
		targetProject string
		wantVersion   string
		wantPlots     int
		activate      bool
	}{
		{
			name:          "VP08_VPro64_Sample",
			fixtureKey:    "vpro64_accdb",
			sourceProject: "Sample",
			targetProject: "ImportedVP08",
			wantVersion:   "VP08",
			wantPlots:     52,
			activate:      true,
		},
		{
			name:          "VP08_Haida_Gwaii_2019",
			fixtureKey:    "haida_gwaii_2019_accdb",
			sourceProject: "Haida_Gwaii_VPro19_2019",
			targetProject: "Haida2019",
			wantVersion:   "VP08",
			wantPlots:     21,
			activate:      true,
		},
		{
			name:          "VP08_Manning_TEM",
			fixtureKey:    "manning_tem_vpro19_accdb",
			sourceProject: "Manning_TEM_Vpro19",
			targetProject: "ManningTEM",
			wantVersion:   "VP08",
			wantPlots:     61,
			activate:      true,
		},
		{
			name:          "VP07_TemplateVPro15",
			fixtureKey:    "template_vpro15_accdb",
			sourceProject: "VPro15",
			targetProject: "ConvertedVP07",
			wantVersion:   "VP07",
			wantPlots:     0,
			activate:      false,
		},
		{
			name:          "VP06_TemplateVPro13",
			fixtureKey:    "template_vpro13_accdb",
			sourceProject: "VPro13",
			targetProject: "ConvertedVP06",
			wantVersion:   "VP06",
			wantPlots:     0,
			activate:      false,
		},
		{
			name:          "VP05_TemplateVPro03",
			fixtureKey:    "template_vpro03_mdb",
			sourceProject: "VPro03",
			targetProject: "ConvertedVP05",
			wantVersion:   "VP05",
			wantPlots:     0,
			activate:      false,
		},
		{
			name:          "VP05_TemplateVProXP",
			fixtureKey:    "template_vproxp_mdb",
			sourceProject: "VProXP",
			targetProject: "ConvertedXP",
			wantVersion:   "VP05",
			wantPlots:     0,
			activate:      false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srcPath := testfixtures.RequireOracle(t, tc.fixtureKey)
			service, state := vprotest.ContextServiceFixture(t)
			destDir := t.TempDir()
			runInspectAndImportAccessProject(t, service, state.ContextID, destDir, accessImportCaseSpec{
				sourcePath:    srcPath,
				sourceProject: tc.sourceProject,
				targetProject: tc.targetProject,
				wantVersion:   tc.wantVersion,
				wantPlots:     tc.wantPlots,
				activate:      tc.activate,
			})
		})
	}
}

func assertRenamedVP08AuditChildIdentityAndCompanions(t *testing.T, srcPath string, expectSUAndOrphan bool) {
	t.Helper()
	ctx := context.Background()
	service, state := vprotest.ContextServiceFixture(t)

	destFile := filepath.Join(t.TempDir(), "RenamedTarget.db")
	res, err := ImportAccessProject(service, ctx, state.ContextID, AccessProjectImportRequest{
		SourcePath:        srcPath,
		SourceProject:     "Sample",
		TargetProject:     "RenamedTarget",
		DestinationPath:   destFile,
		ActivateOnSuccess: true,
	})
	if err != nil {
		t.Fatalf("ImportAccessProject(Sample -> RenamedTarget): %v", err)
	}
	activeCtxID := res.State.ContextID

	// 1. Audit Project ownership normalized to "RenamedTarget" so ListAuditEntries & ListAuditReadEntries succeed!
	entries, err := service.ListAuditEntries(ctx, activeCtxID, "00337")
	if err != nil || len(entries) == 0 {
		t.Fatalf("ListAuditEntries('00337') failed on renamed Access import: entries=%d err=%v", len(entries), err)
	}
	readEntries, err := service.ListAuditReadEntries(ctx, activeCtxID, "00337")
	if err != nil || len(readEntries) == 0 {
		t.Fatalf("ListAuditReadEntries('00337') failed on renamed Access import: entries=%d err=%v", len(readEntries), err)
	}
	for _, entry := range readEntries {
		if entry.Project != "RenamedTarget" {
			t.Fatalf("expected normalized Audit.Project='RenamedTarget', got %q", entry.Project)
		}
	}

	db, err := sqlutil.OpenReadOnly(destFile)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var foreignAuditCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM "RenamedTarget_Audit" WHERE "Project" IS NULL OR "Project" <> 'RenamedTarget'`).Scan(&foreignAuditCount); err != nil || foreignAuditCount != 0 {
		t.Fatalf("expected 0 foreign Project rows in RenamedTarget_Audit, got %d (err=%v)", foreignAuditCount, err)
	}

	// 2. Binary PlotNumber index on <Target>_Audit must exist!
	var hasAuditIdx bool
	if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='index' AND name='idx_vpro_bin_RenamedTarget_Audit_PlotNumber')`).Scan(&hasAuditIdx); err != nil || !hasAuditIdx {
		t.Fatalf("missing idx_vpro_bin_RenamedTarget_Audit_PlotNumber on RenamedTarget.db (err=%v)", err)
	}

	// 3. __VPRO_ChildIdentity must exist and seed positive IDs from _Veg, _Humus, _Mineral, _Other, _Metadata, and _Audit!
	childSuffixes := []string{"Veg", "Humus", "Mineral"}
	if expectSUAndOrphan {
		childSuffixes = append(childSuffixes, "Other", "Metadata", "Audit")
	}
	for _, suffix := range childSuffixes {
		qChild := vprocore.QuoteHeaderIdentifier("RenamedTarget_" + suffix)
		var cnt int
		if err := db.QueryRow(`SELECT COUNT(*) FROM "__VPRO_ChildIdentity" WHERE "ChildTable" = ? AND "ID" > 0`, qChild).Scan(&cnt); err != nil || cnt == 0 {
			t.Fatalf("expected seeded __VPRO_ChildIdentity entries for %s, got %d (err=%v)", qChild, cnt, err)
		}
	}

	// 4. Companion tables *_Hierarchy (VP04), *_Lump (VP05), *_Profile (VP05-2 / VP05), and *_SU (VP04) must be discovered and imported!
	companions := []struct {
		table      string
		descPrefix string
	}{
		{"Sample_Hierarchy", "VP04"},
		{"Sample_Lump", "VP05"},
		{"Sample_Profile", "VP05"},
	}
	if expectSUAndOrphan {
		companions = append(companions, struct {
			table      string
			descPrefix string
		}{"Sample_SU", "VP04"})
	}
	for _, comp := range companions {
		var rowCnt int
		if err := db.QueryRow(`SELECT COUNT(*) FROM ` + vprocore.QuoteHeaderIdentifier(comp.table)).Scan(&rowCnt); err != nil || rowCnt == 0 {
			t.Fatalf("expected imported companion table %s with rows > 0, got %d (err=%v)", comp.table, rowCnt, err)
		}
		var desc string
		if err := db.QueryRow(`SELECT "description" FROM "_table_metadata" WHERE "table_name" = ?`, comp.table).Scan(&desc); err != nil || !strings.HasPrefix(desc, comp.descPrefix) {
			t.Fatalf("companion table %s _table_metadata description = %q (err=%v), want prefix %q", comp.table, desc, err, comp.descPrefix)
		}
	}

	if expectSUAndOrphan {
		if res.QuarantinedOrphanRows != 1 {
			t.Fatalf("expected 1 quarantined orphan _Veg row, got %d", res.QuarantinedOrphanRows)
		}
		var suPlotType, suVal string
		if err := db.QueryRow(`
			SELECT typeof("PlotNumber"), "SiteUnit" FROM "Sample_SU"
			WHERE typeof("PlotNumber") = 'text' AND CAST("PlotNumber" AS BLOB) = CAST('00337' AS BLOB)
		`).Scan(&suPlotType, &suVal); err != nil || suPlotType != "text" || suVal != "CWHvm1/01" {
			t.Fatalf("expected Sample_SU row for leading-zero '00337', got type=%q su=%q err=%v", suPlotType, suVal, err)
		}
		var hasBreakpoint bool
		if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM "Sample_Hierarchy" WHERE "Name" = '~CWHvm1/01')`).Scan(&hasBreakpoint); err != nil || !hasBreakpoint {
			t.Fatalf("expected '~CWHvm1/01' breakpoint preserved in Sample_Hierarchy (err=%v)", err)
		}
	}
}

func TestImportAccessProjectAuditOwnershipChildIdentityAndCompanionsSynthetic(t *testing.T) {
	srcPath := accesstest.WriteSynthVP08Project(t, "Sample", accesstest.VP08Options{
		IncludeCompanions: true,
		IncludeOrphanVeg:  true,
	})
	assertRenamedVP08AuditChildIdentityAndCompanions(t, srcPath, true)
}

func TestImportAccessProjectAuditOwnershipChildIdentityAndCompanionsOracle(t *testing.T) {
	srcPath := testfixtures.RequireOracle(t, "vpro64_accdb")
	assertRenamedVP08AuditChildIdentityAndCompanions(t, srcPath, false)
}

func TestSeedImportedChildIdentitiesBlocksDeletedAuditIDReuse(t *testing.T) {
	ctx := context.Background()
	service, state := vprotest.ContextServiceFixture(t)

	// Simulate an imported project where Sample_Veg only has ID=2, while Sample_Audit records deleted ID=1!
	vprotest.MutateContextFixture(t, state.ProjectPath, `
		DELETE FROM Sample_Veg;
		DROP TABLE IF EXISTS "__VPRO_ChildIdentity";
		INSERT INTO Sample_Veg (PlotNumber, Species, ID, Cover1, Flag) VALUES ('00337', 'PSEUMEN', 2, 25.0, 0);
		INSERT INTO Sample_Audit ("Project", "User", "PlotNumber", "Table", "EditField", "EditWhen", "Restore", "Flag", "ID")
		VALUES ('Sample', 'VPro', '00337', '_Veg', 'Delete record', '2024-01-01 00:00:00', 0, 0, 1);
	`)

	rwDB, err := sql.Open("sqlite3", sqlutil.SqliteFileURI(state.ProjectPath, "rw"))
	if err != nil {
		t.Fatal(err)
	}
	tx, err := rwDB.BeginTx(ctx, nil)
	if err != nil {
		rwDB.Close()
		t.Fatal(err)
	}
	if err := seedImportedChildIdentities(ctx, tx, "OldSource", "Sample"); err != nil {
		_ = tx.Rollback()
		rwDB.Close()
		t.Fatalf("seedImportedChildIdentities: %v", err)
	}
	if err := tx.Commit(); err != nil {
		rwDB.Close()
		t.Fatal(err)
	}
	rwDB.Close()

	// Refresh context file profile after direct test setup mutation, then create a new Veg row (ID=0 -> auto-allocate):
	// AllocateChildID MUST skip deleted historical ID=1 and existing ID=2, assigning ID=3!
	state, err = service.SwitchContext(state.ContextID, vprotest.ContextSelection(state))
	if err != nil {
		t.Fatal(err)
	}
	cov := 12.0
	if err := service.Edit(state.ContextID, func(plots *vprocore.PlotService) error {
		return plots.SaveVegRecord(vprocore.VegRecord{
			PlotNumber: "00337",
			Species:    "TSUGHET",
			Cover1:     &cov,
		})
	}); err != nil {
		t.Fatalf("SaveVegRecord: %v", err)
	}

	roDB, err := sqlutil.OpenReadOnly(state.ProjectPath)
	if err != nil {
		t.Fatal(err)
	}
	defer roDB.Close()
	var newID int64
	if err := roDB.QueryRow(`SELECT "ID" FROM Sample_Veg WHERE PlotNumber='00337' AND Species='TSUGHET'`).Scan(&newID); err != nil {
		t.Fatal(err)
	}
	if newID == 1 || newID != 3 {
		t.Fatalf("deleted historical child ID=1 was reused or unexpected ID allocated: got %d, want 3", newID)
	}
}

type fakeAccessRowSource struct {
	cols []accessreader.Column
	rows []accessreader.Row
	pos  int
}

func (f *fakeAccessRowSource) ColumnsList() []accessreader.Column             { return f.cols }
func (f *fakeAccessRowSource) EnableRowQuarantine()                           {}
func (f *fakeAccessRowSource) Next() bool                                     { f.pos++; return f.pos <= len(f.rows) }
func (f *fakeAccessRowSource) Row() accessreader.Row                          { return f.rows[f.pos-1] }
func (f *fakeAccessRowSource) Err() error                                     { return nil }
func (f *fakeAccessRowSource) QuarantinedRows() []accessreader.QuarantinedRow { return nil }
func (f *fakeAccessRowSource) Close() error                                   { return nil }

func TestLegacyAuditImportSynthesizesMissingProjectColumn(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "LegacyAuditNoProj.db")
	sqlDB, err := sql.Open("sqlite3", sqlutil.SqliteFileURI(dbPath, "rwc"))
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()

	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `CREATE TABLE "ConvertedVP06_Audit" (
		"Project" VARCHAR,
		"User" VARCHAR,
		"PlotNumber" VARCHAR,
		"Table" VARCHAR,
		"EditField" VARCHAR,
		"EditWhen" VARCHAR,
		"BeforeEdit" VARCHAR,
		"AfterEdit" VARCHAR,
		"Restore" BOOLEAN,
		"Flag" BOOLEAN,
		"ID" INTEGER
	)`); err != nil {
		t.Fatal(err)
	}

	// Legacy VP05/VP06/VP07 _Audit source table WITHOUT a "Project" column:
	src := &fakeAccessRowSource{
		cols: []accessreader.Column{
			{Name: "User", Type: "text"},
			{Name: "PlotNumber", Type: "text"},
			{Name: "Table", Type: "text"},
			{Name: "EditField", Type: "text"},
			{Name: "EditWhen", Type: "text"},
			{Name: "BeforeEdit", Type: "text"},
			{Name: "AfterEdit", Type: "text"},
			{Name: "Restore", Type: "boolean"},
			{Name: "Flag", Type: "boolean"},
			{Name: "ID", Type: "integer"},
		},
		rows: []accessreader.Row{
			{"LegacyUser", "00337", "_Env", "Zone", "2014-05-01 10:00:00", "IDF", "CWH", nil, false, int64(42)},
		},
	}

	pairs := make([][2]string, len(legacyAuditColumns))
	for i, c := range legacyAuditColumns {
		pairs[i] = [2]string{c, c}
	}
	coalesceFalseBool := func(v any) any {
		if v == nil {
			return int64(0)
		}
		return v
	}
	auditOverrides := map[string]func(any) any{
		"Project": func(any) any { return "ConvertedVP06" },
		"Restore": coalesceFalseBool,
		"Flag":    coalesceFalseBool,
	}

	m, err := streamAccessSourceIntoSQLite(ctx, src, tx, nil, nil, "OldVP06_Audit", nil, []streamInsertSpec{
		{
			targetTable:     "ConvertedVP06_Audit",
			targetToSource:  pairs,
			columnOverrides: auditOverrides,
		},
	})
	if err != nil {
		t.Fatalf("legacy _Audit lacking Project column failed to synthesize Project: %v", err)
	}
	if m.importedRows != 1 {
		t.Fatalf("expected 1 imported _Audit row, got %d", m.importedRows)
	}

	var gotProj, gotPlot, gotUser string
	var gotRestore, gotFlag, gotID int64
	if err := tx.QueryRowContext(ctx,
		`SELECT "Project", "User", "PlotNumber", CAST("Restore" AS INTEGER), CAST("Flag" AS INTEGER), "ID" FROM "ConvertedVP06_Audit"`,
	).Scan(&gotProj, &gotUser, &gotPlot, &gotRestore, &gotFlag, &gotID); err != nil {
		t.Fatal(err)
	}
	if gotProj != "ConvertedVP06" || gotUser != "LegacyUser" || gotPlot != "00337" || gotRestore != 0 || gotFlag != 0 || gotID != 42 {
		t.Fatalf("unexpected synthesized _Audit row: proj=%q user=%q plot=%q restore=%d flag=%d id=%d",
			gotProj, gotUser, gotPlot, gotRestore, gotFlag, gotID)
	}

	// Also verify computed["Project"] synthesizes Project cleanly when targetToSource is legacyAuditColumns or nil!
	src.pos = 0
	if _, err := tx.ExecContext(ctx, `DELETE FROM "ConvertedVP06_Audit"`); err != nil {
		t.Fatal(err)
	}
	m2, err := streamAccessSourceIntoSQLite(ctx, src, tx, nil, nil, "OldVP06_Audit", nil, []streamInsertSpec{
		{
			targetTable:    "ConvertedVP06_Audit",
			targetToSource: pairs,
			computed: map[string]func([]any, map[string]int) any{
				"Project": func([]any, map[string]int) any { return "ComputedVP06" },
			},
			columnOverrides: auditOverrides,
		},
	})
	if err != nil || m2.importedRows != 1 {
		t.Fatalf("computed Project synthesis failed: rows=%d err=%v", m2.importedRows, err)
	}
	if err := tx.QueryRowContext(ctx, `SELECT "Project" FROM "ConvertedVP06_Audit"`).Scan(&gotProj); err != nil || gotProj != "ComputedVP06" {
		t.Fatalf("expected computed Project='ComputedVP06', got %q (err=%v)", gotProj, err)
	}
}
