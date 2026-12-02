//go:build !vpro_headless

package interchange_test

import (
	"context"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/boostao/vpro/app/internal/accessreader/accesstest"
	"github.com/boostao/vpro/app/internal/interchange"
	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/testfixtures"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

func TestVenus50AccessMDBInspectionAndImport(t *testing.T) {
	t.Run("SyntheticVenus5MDB", func(t *testing.T) {
		ctx := context.Background()
		mdbPath := accesstest.WriteSynthVenus5MDB(t)
		service, state := vprotest.ReportServiceFixture(t, false)

		insp, err := interchange.InspectVenusSource(service, ctx, state.ContextID, mdbPath)
		if err != nil {
			t.Fatalf("InspectVenusSource(synthetic VENUS 5.0 .mdb): %v", err)
		}
		if insp.SourceFormat != "mdb" || !strings.HasPrefix(insp.VenusVersion, "5") || insp.SourceSHA256 == "" {
			t.Fatalf("unexpected VENUS 5.0 inspection metadata: %+v", insp)
		}
		if len(insp.Projects) != 1 {
			t.Fatalf("expected 1 VENUS project candidate, got %+v", insp.Projects)
		}
		proj := insp.Projects[0]
		if proj.ProjectID != "V5DEMO" || proj.ProjectName != "VenusDemo" ||
			proj.PlotCount != 2 || proj.VegObsCount != 3 || proj.HumusRowCount != 2 || proj.MineralRowCount != 2 {
			t.Fatalf("unexpected VENUS project candidate counts: %+v", proj)
		}

		destFile := filepath.Join(t.TempDir(), "VenusSynthVP08.db")
		res, err := interchange.ImportVenusProject(service, ctx, state.ContextID, interchange.VenusImportRequest{
			SourcePath:        mdbPath,
			SourceProject:     "VenusDemo",
			TargetProject:     "VenusSynthVP08",
			DestinationPath:   destFile,
			ActivateOnSuccess: true,
		})
		if err != nil {
			t.Fatalf("ImportVenusProject(synthetic VENUS 5.0 .mdb): %v", err)
		}
		if res.SourceFormat != "mdb" || !strings.HasPrefix(res.VenusVersion, "5") ||
			res.TargetProject != "VenusSynthVP08" || res.PlotCount != 2 ||
			res.VegRowCount != 3 || res.HumusRowCount != 2 || res.MineralRowCount != 2 ||
			!res.Activated || res.State == nil || res.State.ActiveProject != "VenusSynthVP08" {
			t.Fatalf("unexpected VENUS import result: %+v", res)
		}

		db, err := sqlutil.OpenReadOnly(res.DestinationPath)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		var plotType, zone, subZone, humusForm string
		var treeCover float64
		if err := db.QueryRow(`
			SELECT typeof("PlotNumber"), "Zone", "SubZone", "HumusForm", "StrataCoverTree"
			FROM "VenusSynthVP08_Env"
			WHERE typeof("PlotNumber") = 'text' AND CAST("PlotNumber" AS BLOB) = CAST('00337' AS BLOB)
		`).Scan(&plotType, &zone, &subZone, &humusForm, &treeCover); err != nil {
			t.Fatalf("leading-zero VENUS plot '00337' lookup failed: %v", err)
		}
		if plotType != "text" || zone != "CWH" || subZone != "vm1" || humusForm != "HR" || math.Abs(treeCover-60.0) > 1e-4 {
			t.Fatalf("unexpected VENUS '00337' Env row: type=%s zone=%q subzone=%q humus=%q treeCover=%v",
				plotType, zone, subZone, humusForm, treeCover)
		}

		var quality string
		var humusThick float64
		if err := db.QueryRow(`
			SELECT "SitePlotQuality", "HumusThickness"
			FROM "VenusSynthVP08_Admin"
			WHERE typeof("Plot") = 'text' AND CAST("Plot" AS BLOB) = CAST('00337' AS BLOB)
		`).Scan(&quality, &humusThick); err != nil {
			t.Fatalf("VENUS '00337' Admin row lookup failed: %v", err)
		}
		if quality != "G" || math.Abs(humusThick-8.0) > 1e-4 {
			t.Fatalf("unexpected VENUS Admin row: quality=%q humusThick=%v", quality, humusThick)
		}

		var tsugCover, gaulCover, piceCover float64
		var piceCollected string
		if err := db.QueryRow(`SELECT "Cover1" FROM "VenusSynthVP08_Veg" WHERE "PlotNumber"='00337' AND "Species"='TSUGHET'`).Scan(&tsugCover); err != nil || math.Abs(tsugCover-45.0) > 1e-4 {
			t.Fatalf("expected TSUGHET Cover1=45 on '00337', got %v (err=%v)", tsugCover, err)
		}
		if err := db.QueryRow(`SELECT "Cover5" FROM "VenusSynthVP08_Veg" WHERE "PlotNumber"='00337' AND "Species"='GAULSHA'`).Scan(&gaulCover); err != nil || math.Abs(gaulCover-25.0) > 1e-4 {
			t.Fatalf("expected GAULSHA Cover5=25 on '00337', got %v (err=%v)", gaulCover, err)
		}
		if err := db.QueryRow(`SELECT "Cover1", "Collected" FROM "VenusSynthVP08_Veg" WHERE "PlotNumber"='108050' AND "Species"='PICEENG'`).Scan(&piceCover, &piceCollected); err != nil || math.Abs(piceCover-40.0) > 1e-4 || piceCollected != "Y" {
			t.Fatalf("expected PICEENG Cover1=40 Collected='Y' on '108050', got cov=%v coll=%q (err=%v)", piceCover, piceCollected, err)
		}

		var hHz string
		var hUpper, hLower float64
		if err := db.QueryRow(`SELECT "Horizon", "UpperDepth", "LowerDepth" FROM "VenusSynthVP08_Humus" WHERE "PlotNumber"='00337'`).Scan(&hHz, &hUpper, &hLower); err != nil {
			t.Fatalf("VENUS humus lookup failed: %v", err)
		}
		if hHz != "Fm" || math.Abs(hUpper-6.0) > 1e-4 || math.Abs(hLower-0.0) > 1e-4 {
			t.Fatalf("unexpected VENUS humus row: hz=%q upper=%v lower=%v", hHz, hUpper, hLower)
		}

		var mHz, mTex string
		var mUpper, mLower float64
		if err := db.QueryRow(`SELECT "Horizon", "UpperDepth", "LowerDepth", "Texture" FROM "VenusSynthVP08_Mineral" WHERE "PlotNumber"='00337'`).Scan(&mHz, &mUpper, &mLower, &mTex); err != nil {
			t.Fatalf("VENUS mineral lookup failed: %v", err)
		}
		if mHz != "Bf" || math.Abs(mUpper-0.0) > 1e-4 || math.Abs(mLower-30.0) > 1e-4 || mTex != "SL" {
			t.Fatalf("unexpected VENUS mineral row: hz=%q upper=%v lower=%v tex=%q", mHz, mUpper, mLower, mTex)
		}
	})

	t.Run("OracleTemplateVenus5MDB", func(t *testing.T) {
		realVenusMDB := testfixtures.RequireOracle(t, "template_venus5_mdb")
		service, state := vprotest.ReportServiceFixture(t, false)
		mdbInsp, mdbErr := interchange.InspectVenusSource(service, context.Background(), state.ContextID, realVenusMDB)
		if mdbErr != nil {
			t.Fatalf("InspectVenusSource on real TemplateVENUS5.mdb failed: %v", mdbErr)
		}
		if mdbInsp.SourceFormat != "mdb" || !strings.HasPrefix(mdbInsp.VenusVersion, "5") {
			t.Fatalf("unexpected TemplateVENUS5.mdb inspection metadata: %+v", mdbInsp)
		}
	})
}
