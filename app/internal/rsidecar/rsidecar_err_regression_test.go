package rsidecar

import (
	"context"
	"strings"
	"testing"

	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

func TestBuildQuartoVegSummary_AccessBooleanTextVariantsAndLumpErrors(t *testing.T) {
	svc, state := vprotest.ContextServiceFixture(t)
	ctx := context.Background()

	// Seed Sample_Lump using mixed Access boolean representations: text 'true', '-1', 'yes', '1',
	// integer -1, and falsy 'false', '0', 0, NULL.
	vprotest.MutateContextFixture(t, state.ProjectPath, `
		INSERT INTO "Sample_Env" ("PlotNumber") VALUES ('QBOOL1');
		INSERT INTO "Sample_Admin" ("Plot") VALUES ('QBOOL1');
		INSERT INTO "Sample_Veg" ("PlotNumber", "ID", "Species", "Cover6") VALUES
			('QBOOL1', 9801, 'SPP_TXT_TRUE', 10.0),
			('QBOOL1', 9802, 'SPP_TXT_NEG1', 12.0),
			('QBOOL1', 9803, 'SPP_TXT_YES', 8.0),
			('QBOOL1', 9804, 'SPP_INT_NEG1', 5.0),
			('QBOOL1', 9805, 'SPP_TXT_FALSE', 15.0),
			('QBOOL1', 9806, 'SPP_NULL_USE', 20.0);
		CREATE TABLE IF NOT EXISTS "Sample_Lump" (
			"LumpCode" TEXT,
			"SppCode" TEXT,
			"Use" ANY
		);
		DELETE FROM "Sample_Lump";
		INSERT INTO "Sample_Lump" ("LumpCode", "SppCode", "Use") VALUES
			('FOLD_T', 'SPP_TXT_TRUE', 'true'),
			('FOLD_N', 'SPP_TXT_NEG1', '-1'),
			('FOLD_Y', 'SPP_TXT_YES', 'yes'),
			('FOLD_I', 'SPP_INT_NEG1', -1),
			('NO_FOLD_F', 'SPP_TXT_FALSE', 'false'),
			('NO_FOLD_N', 'SPP_NULL_USE', NULL);
	`)

	rows, err := buildQuartoVegSummary(ctx, svc.Projects.Sqlite, []string{"QBOOL1"}, true, 0.0)
	if err != nil {
		t.Fatalf("buildQuartoVegSummary with text/int Access booleans failed: %v", err)
	}
	seen := make(map[string]bool, len(rows))
	for _, r := range rows {
		seen[r.Species] = true
	}
	for _, want := range []string{"FOLD_T", "FOLD_N", "FOLD_Y", "FOLD_I", "SPP_TXT_FALSE", "SPP_NULL_USE"} {
		if !seen[want] {
			t.Fatalf("expected species %q in lumped summary, got %+v", want, seen)
		}
	}
	for _, unwanted := range []string{"SPP_TXT_TRUE", "SPP_TXT_NEG1", "SPP_TXT_YES", "SPP_INT_NEG1", "NO_FOLD_F", "NO_FOLD_N"} {
		if seen[unwanted] {
			t.Fatalf("did not expect species %q in lumped summary, got %+v", unwanted, seen)
		}
	}

	// Trigger a genuine mid-scan rows.Err() on Sample_Lump row 2 via a VIRTUAL generated column
	// calling json_extract on malformed JSON: applyLump=true must fail rather than silently returning partial lumping.
	vprotest.MutateContextFixture(t, state.ProjectPath, `
		DROP TABLE "Sample_Lump";
		CREATE TABLE "Sample_Lump" (
			"RawJSON" TEXT,
			"SppCode" TEXT,
			"Use" INTEGER
		);
		INSERT INTO "Sample_Lump" ("RawJSON", "SppCode", "Use") VALUES
			('{"lump":"FOLD_T"}', 'SPP_TXT_TRUE', -1),
			('{malformed-json', 'SPP_TXT_NEG1', -1);
		ALTER TABLE "Sample_Lump"
			ADD COLUMN "LumpCode" TEXT GENERATED ALWAYS AS (json_extract("RawJSON", '$.lump')) VIRTUAL;
	`)
	if _, err := buildQuartoVegSummary(ctx, svc.Projects.Sqlite, []string{"QBOOL1"}, true, 0.0); err == nil {
		t.Fatal("expected buildQuartoVegSummary(applyLump=true) to fail on mid-scan Sample_Lump rows.Err()")
	} else if !strings.Contains(err.Error(), "Sample_Lump") {
		t.Fatalf("expected error referencing Sample_Lump, got: %v", err)
	}
}

func TestReadScopedEnvPlots_PropagatesAdminAndContextErrors(t *testing.T) {
	svc, state := vprotest.ContextServiceFixture(t)
	ctx := context.Background()

	// Canceled context must propagate cleanly.
	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := readScopedEnvPlots(canceledCtx, svc.Projects.Sqlite, false, "", "", nil); err == nil {
		t.Fatal("expected readScopedEnvPlots to fail on canceled context")
	}

	// Trigger a genuine mid-scan rows.Err() on Sample_Admin row 2 via a VIRTUAL generated column
	// calling json_extract on malformed JSON so readScopedEnvPlots cannot silently drop GIS_BGC.
	vprotest.MutateContextFixture(t, state.ProjectPath, `
		DROP TABLE "Sample_Admin";
		CREATE TABLE "Sample_Admin" (
			"Plot" TEXT,
			"RawJSON" TEXT
		);
		INSERT INTO "Sample_Admin" ("Plot", "RawJSON") VALUES
			('108050', '{"bgc":"CWHvm1"}'),
			('00337', '{malformed-json');
		ALTER TABLE "Sample_Admin"
			ADD COLUMN "GIS_BGC" TEXT GENERATED ALWAYS AS (json_extract("RawJSON", '$.bgc')) VIRTUAL;
	`)
	if _, err := readScopedEnvPlots(ctx, svc.Projects.Sqlite, false, "", "", nil); err == nil {
		t.Fatal("expected readScopedEnvPlots to fail on mid-scan Sample_Admin rows.Err()")
	} else if !strings.Contains(err.Error(), "Sample_Admin") {
		t.Fatalf("expected error referencing Sample_Admin, got: %v", err)
	}
}
