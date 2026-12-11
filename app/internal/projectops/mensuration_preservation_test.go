package projectops

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

func seedMensurationRows(t *testing.T, dbPath, project string, plot1, plot2 string) {
	t.Helper()
	ctx := context.Background()
	db, err := sqlutil.OpenWALWriteSQLite(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := vprocore.EnsureMensurationTablesTx(ctx, tx, project); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE "_table_metadata" SET description='Ver03' WHERE table_name IN (?, ?)`,
		project+"_TreePlot", project+"_Trees"); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{plot1, plot2} {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO `+vprocore.QuoteHeaderIdentifier(project+"_TreePlot")+
				` ("PlotNumber","SubPlot","MeasurementID","Zone","CruisePlot","SiteIndexPlot","BAF") VALUES (?,?,1,'CWH',-1,-1,8.0)`,
			p, "1"); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO `+vprocore.QuoteHeaderIdentifier(project+"_Trees")+
				` ("PlotNumber","SubPlot","MeasurementID","TreeNum","TreeSpp","DBH","SI50") VALUES (?,'1',1,1,'Hw',30.5,24.2)`,
			p); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO `+vprocore.QuoteHeaderIdentifier(project+"_Trees")+
				` ("PlotNumber","SubPlot","MeasurementID","TreeNum","TreeSpp","DBH","SI50") VALUES (?,'1',1,2,'Ba',25.0,21.0)`,
			p); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func TestProjectOpsPreserveMensurationAcrossSaveAsSplinterCompareMerge(t *testing.T) {
	service, state := vprotest.ContextServiceFixture(t)
	ctx := context.Background()

	// Pick two existing plots from Sample.db
	page, err := service.Projects.ListPlots(ctx, 0, 10)
	if err != nil || len(page.Plots) < 2 {
		t.Fatalf("need >=2 plots in Sample.db: %v", err)
	}
	plot1, plot2 := page.Plots[0].PlotNumber, page.Plots[1].PlotNumber
	seedMensurationRows(t, state.ProjectPath, state.ActiveProject, plot1, plot2)

	// 1. SaveProjectAs must preserve _TreePlot and _Trees + 'Ver03' metadata!
	savedDest := filepath.Join(t.TempDir(), "SavedMens.db")
	savedRes, err := SaveProjectAs(service, ctx, state.ContextID, SaveProjectAsRequest{
		NewProjectName:  "SavedMens",
		DestinationPath: savedDest,
	})
	if err != nil {
		t.Fatalf("SaveProjectAs: %v", err)
	}
	savedDB, err := sqlutil.OpenReadOnlyContext(ctx, savedRes.DestinationPath)
	if err != nil {
		t.Fatal(err)
	}
	defer savedDB.Close()
	var tpCount, tCount int
	var tpDesc string
	if err := savedDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM "SavedMens_TreePlot"`).Scan(&tpCount); err != nil || tpCount != 2 {
		t.Fatalf("SaveProjectAs expected 2 TreePlot rows, got %d (%v)", tpCount, err)
	}
	if err := savedDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM "SavedMens_Trees"`).Scan(&tCount); err != nil || tCount != 4 {
		t.Fatalf("SaveProjectAs expected 4 Trees rows, got %d (%v)", tCount, err)
	}
	if err := savedDB.QueryRowContext(ctx, `SELECT description FROM "_table_metadata" WHERE table_name='SavedMens_TreePlot'`).Scan(&tpDesc); err != nil || tpDesc != "Ver03" {
		t.Fatalf("SaveProjectAs expected Ver03 metadata, got %q (%v)", tpDesc, err)
	}

	// 2. ExportSplinterProject for plot1 only must keep ONLY plot1's mensuration rows!
	splinterDest := filepath.Join(t.TempDir(), "SplinterMens.db")
	splinterRes, err := ExportSplinterProject(service, ctx, state.ContextID, ExportSplinterRequest{
		SplinterProject: "SplinterMens",
		DestinationPath: splinterDest,
		PlotNumbers:     []string{plot1},
	})
	if err != nil {
		t.Fatalf("ExportSplinterProject: %v", err)
	}
	splinterDB, err := sqlutil.OpenReadOnlyContext(ctx, splinterRes.DestinationPath)
	if err != nil {
		t.Fatal(err)
	}
	defer splinterDB.Close()
	if err := splinterDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM "SplinterMens_TreePlot"`).Scan(&tpCount); err != nil || tpCount != 1 {
		t.Fatalf("ExportSplinterProject expected 1 TreePlot row, got %d (%v)", tpCount, err)
	}
	if err := splinterDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM "SplinterMens_Trees"`).Scan(&tCount); err != nil || tCount != 2 {
		t.Fatalf("ExportSplinterProject expected 2 Trees rows, got %d (%v)", tCount, err)
	}
	if err := splinterDB.QueryRowContext(ctx, `SELECT description FROM "_table_metadata" WHERE table_name='SplinterMens_Trees'`).Scan(&tpDesc); err != nil || tpDesc != "Ver03" {
		t.Fatalf("ExportSplinterProject expected Ver03 metadata, got %q (%v)", tpDesc, err)
	}

	// 3. Modify SavedMens (staging) TreePlot BAF and add a 3rd tree on plot1, then Compare & 3-Way Merge into Sample!
	savedRW, err := sqlutil.OpenWALWriteSQLite(savedDest)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := savedRW.ExecContext(ctx, `UPDATE "SavedMens_TreePlot" SET "BAF" = 12.0 WHERE "PlotNumber" = ?`, plot1); err != nil {
		t.Fatal(err)
	}
	if _, err := savedRW.ExecContext(ctx, `INSERT INTO "SavedMens_Trees" ("PlotNumber","SubPlot","MeasurementID","TreeNum","TreeSpp","DBH","SI50") VALUES (?,'1',1,3,'Cw',45.0,26.5)`, plot1); err != nil {
		t.Fatal(err)
	}
	_ = savedRW.Close()

	cmp, err := CompareProjects(service, ctx, state.ContextID, CompareProjectsRequest{
		SourcePath:    savedDest,
		SourceProject: "SavedMens",
		TargetPath:    state.ProjectPath,
		TargetProject: state.ActiveProject,
	})
	if err != nil {
		t.Fatalf("CompareProjects: %v", err)
	}
	if cmp.ModifiedCount != 1 {
		t.Fatalf("expected 1 modified plot in CompareProjects, got %+v", cmp)
	}
	sawTreePlotDiff, sawTreesDiff := false, false
	for _, fd := range cmp.FieldDiffs {
		if fd.Table == "TreePlot" && fd.Field == "BAF" {
			sawTreePlotDiff = true
		}
		if fd.Table == "Trees" && fd.Field == "*" {
			sawTreesDiff = true
		}
	}
	if !sawTreePlotDiff || !sawTreesDiff {
		t.Fatalf("expected both TreePlot.BAF and Trees.* diffs, got %+v", cmp.FieldDiffs)
	}

	mergeRes, err := ExecuteThreeWayMerge(service, ctx, state.ContextID, ThreeWayMergeExecuteRequest{
		SourcePath:                savedDest,
		SourceProject:             "SavedMens",
		DefaultConflictResolution: MergeResolutionAcceptSource,
	})
	if err != nil {
		t.Fatalf("ExecuteThreeWayMerge: %v", err)
	}
	if mergeRes.UpdatedPlots != 1 {
		t.Fatalf("expected 1 updated plot from merge, got %+v", mergeRes)
	}

	// Verify target Sample.db received BAF=12.0 and the 3rd tree (TreeNum=3, Cw)!
	tgtRO, err := sqlutil.OpenReadOnlyContext(ctx, state.ProjectPath)
	if err != nil {
		t.Fatal(err)
	}
	defer tgtRO.Close()
	var gotBAF float64
	if err := tgtRO.QueryRowContext(ctx, `SELECT "BAF" FROM "Sample_TreePlot" WHERE "PlotNumber" = ?`, plot1).Scan(&gotBAF); err != nil || gotBAF != 12.0 {
		t.Fatalf("expected merged BAF=12.0, got %v (%v)", gotBAF, err)
	}
	var mergedTrees int
	if err := tgtRO.QueryRowContext(ctx, `SELECT COUNT(*) FROM "Sample_Trees" WHERE "PlotNumber" = ?`, plot1).Scan(&mergedTrees); err != nil || mergedTrees != 3 {
		t.Fatalf("expected 3 merged Trees rows for %s, got %d (%v)", plot1, mergedTrees, err)
	}
}
