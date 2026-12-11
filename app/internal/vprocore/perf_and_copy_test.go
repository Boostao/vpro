package vprocore

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/boostao/vpro/app/internal/sqlutil"
)

func setupUnitContext(t *testing.T) (*ContextService, ProjectState) {
	t.Helper()
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	cfgDir := filepath.Join(root, "config")
	for _, d := range []string{dataDir, cfgDir} {
		if err := os.MkdirAll(d, 0700); err != nil {
			t.Fatal(err)
		}
	}
	prefs, err := OpenDesktopConfig(dataDir, cfgDir)
	if err != nil {
		t.Fatal(err)
	}
	projects, err := NewSQLiteProjectService(dataDir, cfgDir, prefs)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = projects.CloseSQLiteContext() })
	plots, err := NewPlotServiceWithPreferences(projects)
	if err != nil {
		t.Fatal(err)
	}
	ctxSvc, err := NewContextService(projects, plots)
	if err != nil {
		t.Fatal(err)
	}
	state, err := projects.GetState(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return ctxSvc, state
}

func TestListPlotCatalogAndListAllPlotNumbers(t *testing.T) {
	ctxSvc, state := setupUnitContext(t)
	ctx := context.Background()

	// Untruncated single-query catalog (Sample.db has ~51 plots < 2000).
	fullPage, err := ctxSvc.ListPlotCatalog(ctx, state.ContextID, 2000)
	if err != nil {
		t.Fatalf("ListPlotCatalog(2000): %v", err)
	}
	if fullPage.Total == 0 || fullPage.Total != len(fullPage.Plots) {
		t.Fatalf("expected total == len(plots) > 0, got total=%d len=%d", fullPage.Total, len(fullPage.Plots))
	}

	// Truncated catalog (limit < total) must still report accurate Total.
	smallPage, err := ctxSvc.ListPlotCatalog(ctx, state.ContextID, 5)
	if err != nil {
		t.Fatalf("ListPlotCatalog(5): %v", err)
	}
	if len(smallPage.Plots) != 5 || smallPage.Total != fullPage.Total {
		t.Fatalf("expected len=5 total=%d, got len=%d total=%d", fullPage.Total, len(smallPage.Plots), smallPage.Total)
	}

	// ListAllPlotNumbers must return every Env plot in lexicographical order.
	allPlots, err := ctxSvc.ListAllPlotNumbers(ctx, state.ContextID)
	if err != nil {
		t.Fatalf("ListAllPlotNumbers: %v", err)
	}
	if len(allPlots) != fullPage.Total {
		t.Fatalf("expected %d plot numbers, got %d", fullPage.Total, len(allPlots))
	}
	if !slices.IsSorted(allPlots) {
		t.Fatalf("ListAllPlotNumbers returned unsorted slice")
	}
}

func TestCopyPlotAtomicWithChildrenMensurationAndAudit(t *testing.T) {
	ctxSvc, state := setupUnitContext(t)
	ctx := context.Background()

	allPlots, err := ctxSvc.ListAllPlotNumbers(ctx, state.ContextID)
	if err != nil || len(allPlots) == 0 {
		t.Fatalf("ListAllPlotNumbers: %v", err)
	}
	srcPlot := allPlots[0]

	// Ensure mensuration tables exist and seed 1 TreePlot + 2 Trees rows + lock Flag=-1 on source plot.
	db, err := ctxSvc.Projects.Sqlite.ProjectDatabase(ctx)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := EnsureMensurationTablesTx(ctx, tx, state.ActiveProject); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE "Sample_Env" SET "Flag" = -1 WHERE "PlotNumber" = ?`, srcPlot); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO "Sample_TreePlot" ("PlotNumber","SubPlot","MeasurementID","Zone","CruisePlot","BAF") VALUES (?,'1',1,'CWH',-1,8.0)`,
		srcPlot); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO "Sample_Trees" ("PlotNumber","SubPlot","MeasurementID","TreeNum","TreeSpp","DBH") VALUES (?,'1',1,1,'Hw',32.5),(?,'1',1,2,'Ba',27.0)`,
		srcPlot, srcPlot); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	// Count source children before copy.
	var srcVegCount, srcHumusCount, srcMinCount, srcOtherCount int
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM "Sample_Veg" WHERE "PlotNumber" = ?`, srcPlot).Scan(&srcVegCount)
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM "Sample_Humus" WHERE "PlotNumber" = ?`, srcPlot).Scan(&srcHumusCount)
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM "Sample_Mineral" WHERE "PlotNumber" = ?`, srcPlot).Scan(&srcMinCount)
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM "Sample_Other" WHERE "PlotNumber" = ?`, srcPlot).Scan(&srcOtherCount)

	// Copy to leading-zero plot "00999".
	copied, err := ctxSvc.CopyPlot(ctx, state.ContextID, srcPlot, "00999")
	if err != nil {
		t.Fatalf("CopyPlot: %v", err)
	}
	if copied == nil || copied.PlotNumber != "00999" {
		t.Fatalf("expected copied PlotNumber '00999', got %+v", copied)
	}

	// Copied plot must be unlocked (Flag = 0) and exact SQLite TEXT '00999'.
	var pType string
	var flag int64
	if err := db.QueryRowContext(ctx, `SELECT typeof("PlotNumber"), COALESCE("Flag", 0) FROM "Sample_Env" WHERE "PlotNumber" = '00999'`).Scan(&pType, &flag); err != nil {
		t.Fatal(err)
	}
	if pType != "text" || flag != 0 {
		t.Fatalf("expected copied plot TEXT with Flag=0, got type=%s flag=%d", pType, flag)
	}

	// Child and mensuration row counts must match source exactly.
	var dstVegCount, dstHumusCount, dstMinCount, dstOtherCount, dstTPCount, dstTreesCount, auditCount int
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM "Sample_Veg" WHERE "PlotNumber" = '00999'`).Scan(&dstVegCount)
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM "Sample_Humus" WHERE "PlotNumber" = '00999'`).Scan(&dstHumusCount)
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM "Sample_Mineral" WHERE "PlotNumber" = '00999'`).Scan(&dstMinCount)
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM "Sample_Other" WHERE "PlotNumber" = '00999'`).Scan(&dstOtherCount)
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM "Sample_TreePlot" WHERE "PlotNumber" = '00999'`).Scan(&dstTPCount)
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM "Sample_Trees" WHERE "PlotNumber" = '00999'`).Scan(&dstTreesCount)
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM "Sample_Audit" WHERE "PlotNumber" = '00999'`).Scan(&auditCount)

	if dstVegCount != srcVegCount || dstHumusCount != srcHumusCount || dstMinCount != srcMinCount || dstOtherCount != srcOtherCount {
		t.Fatalf("child copy count mismatch: veg %d/%d humus %d/%d mineral %d/%d other %d/%d",
			dstVegCount, srcVegCount, dstHumusCount, srcHumusCount, dstMinCount, srcMinCount, dstOtherCount, srcOtherCount)
	}
	if dstTPCount != 1 || dstTreesCount != 2 {
		t.Fatalf("expected mensuration copy 1 TreePlot & 2 Trees, got %d/%d", dstTPCount, dstTreesCount)
	}
	if auditCount < 2 {
		t.Fatalf("expected >=2 audit rows for copied plot, got %d", auditCount)
	}

	// Duplicate target must fail cleanly without altering DB.
	if _, err := ctxSvc.CopyPlot(ctx, state.ContextID, srcPlot, "00999"); err == nil {
		t.Fatal("expected error copying to existing plot number")
	}
}

func TestDiscoverSUsContextCaseInsensitiveSuffixAndLiteralUnderscore(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "mixed_su.db")
	db, err := sqlutil.OpenWALCreateSQLite(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, ddl := range []string{
		`CREATE TABLE "LowerUnits_su" ("PlotNumber" TEXT, "SiteUnit" TEXT)`,
		`CREATE TABLE "MixedUnits_Su" ("PlotNumber" TEXT, "SiteUnit" TEXT)`,
		`CREATE TABLE "NotAnXSU" ("PlotNumber" TEXT, "SiteUnit" TEXT)`,
	} {
		if _, err := db.ExecContext(ctx, ddl); err != nil {
			t.Fatal(err)
		}
	}
	_ = db.Close()

	svc := &ProjectService{Root: t.TempDir()}
	sus, err := svc.DiscoverSUsContext(ctx, ProjectInfo{Path: dbPath})
	if err != nil {
		t.Fatalf("DiscoverSUsContext: %v", err)
	}
	if len(sus) != 2 {
		t.Fatalf("expected exactly 2 SU tables (excluding NotAnXSU), got %+v", sus)
	}
	if sus[0].Name != "LowerUnits" || !sus[0].Compatible || sus[1].Name != "MixedUnits" || !sus[1].Compatible {
		t.Fatalf("unexpected discovered SUs: %+v", sus)
	}
	if name, ok := CutTableSuffixFold("Coast_hierarchy", "_Hierarchy"); !ok || name != "Coast" {
		t.Fatalf("expected CutTableSuffixFold to match Coast_hierarchy, got %q/%v", name, ok)
	}
}

func TestSQLiteContextPerfPragmasApplied(t *testing.T) {
	ctxSvc, _ := setupUnitContext(t)
	ctx := context.Background()

	db, err := ctxSvc.Projects.Sqlite.ProjectDatabase(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var cacheSize, syncMode, tempStore int
	if err := db.QueryRowContext(ctx, "PRAGMA cache_size;").Scan(&cacheSize); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, "PRAGMA synchronous;").Scan(&syncMode); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, "PRAGMA temp_store;").Scan(&tempStore); err != nil {
		t.Fatal(err)
	}
	if cacheSize != -32768 {
		t.Fatalf("expected cache_size=-32768, got %d", cacheSize)
	}
	if syncMode != 1 { // 1 == NORMAL
		t.Fatalf("expected WAL synchronous=NORMAL (1), got %d", syncMode)
	}
	if tempStore != 2 { // 2 == MEMORY
		t.Fatalf("expected temp_store=MEMORY (2), got %d", tempStore)
	}
}

func TestExactTextPlotPredicateUsesSQLiteIndexSeek(t *testing.T) {
	ctxSvc, _ := setupUnitContext(t)
	ctx := context.Background()

	db, err := ctxSvc.Projects.Sqlite.ProjectDatabase(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS "idx_test_env_plot_eqp" ON "Sample_Env" ("PlotNumber")`); err != nil {
		t.Fatal(err)
	}
	var id, parent, notUsed int
	var detail string
	if err := db.QueryRowContext(ctx,
		`EXPLAIN QUERY PLAN SELECT "PlotNumber" FROM "Sample_Env" WHERE `+ExactTextPlotPredicate(`"PlotNumber"`),
		"108050", "108050",
	).Scan(&id, &parent, &notUsed, &detail); err != nil {
		t.Fatal(err)
	}
	if detail == "" || detail[:6] != "SEARCH" {
		t.Fatalf("expected SQLite SEARCH index seek for ExactTextPlotPredicate, got query plan: %q", detail)
	}
}
