package classification

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/boostao/vpro/app/internal/vprocore"
)

func TestProfileRuleDraftAcceptsAllSixTablesAndAliases(t *testing.T) {
	t.Parallel()
	_, _, request := profileRunFixture(t)
	text := func(value string) vprocore.ProjectMetadataCell {
		return vprocore.ProjectMetadataCell{Storage: "text", Text: &value}
	}

	for _, tc := range []struct {
		table    string
		field    string
		operator string
		criteria string
	}{
		{"Humus", "Horizon", "=", "Of"},
		{"SoilHumus", "UpperDepth", ">", "5"},
		{"soilhumus", "Horizon", "Like", "O*"},
		{"Mineral", "Texture", "Like", "Si%"},
		{"SoilMineral", "PercentCoarseFragsTotal", "<", "35"},
		{"soilmineral", "Texture", "Not Like", "S*"},
		{"Admin", "SitePlotQuality", "=", "Good"},
		{"admin", "OfficeNotes", "Like", "*wetland*"},
	} {
		draft := []profileRuleDraft{{RowID: "3", Changes: []vprocore.ProjectMetadataChange{
			{Column: "Table", Value: text(tc.table)},
			{Column: "Field", Value: text(tc.field)},
			{Column: "Operator", Value: text(tc.operator)},
			{Column: "Criteria", Value: text(tc.criteria)},
		}}}
		planned, assignments, err := prepareProfileRuleDrafts(request.OriginalRules, draft)
		if err != nil || len(assignments) == 0 {
			t.Fatalf("expected valid 6-table draft %+v to succeed, got err=%v", tc, err)
		}
		if !reflect.DeepEqual(planned.Rows[0].Cells[1], text(tc.table)) {
			t.Fatalf("draft altered literal stored Table spelling for %q: got %+v", tc.table, planned.Rows[0].Cells[1])
		}

		// Layer must still be rejected for non-veg field tables (Humus, Mineral, Admin).
		withLayer := []profileRuleDraft{{RowID: "3", Changes: []vprocore.ProjectMetadataChange{
			{Column: "Table", Value: text(tc.table)},
			{Column: "Layer", Value: text("Any")},
		}}}
		if _, _, err := prepareProfileRuleDrafts(request.OriginalRules, withLayer); err == nil {
			t.Fatalf("expected Layer assignment on field table %q to be rejected", tc.table)
		}
	}

	// Trailing whitespace or unknown table names remain rejected when assigning Operator or compiling.
	for _, badTable := range []string{"Humus ", "Mineral ", "Admin ", "Other", "SoilOther"} {
		draft := []profileRuleDraft{{RowID: "3", Changes: []vprocore.ProjectMetadataChange{
			{Column: "Table", Value: text(badTable)},
			{Column: "Operator", Value: text(">")},
		}}}
		if _, _, err := prepareProfileRuleDrafts(request.OriginalRules, draft); err == nil {
			t.Fatalf("expected invalid table %q to be rejected", badTable)
		}
	}
}

func TestListProjectPlotProfileChoicesIncludesSixTableFields(t *testing.T) {
	t.Parallel()
	service, state, _ := profileRunFixture(t)
	choices, err := ListProjectPlotProfileChoices(service, context.Background(), state.ContextID)
	if err != nil {
		t.Fatalf("ListProjectPlotProfileChoices failed: %v", err)
	}
	if !slices.Contains(choices.HumusFields, "Horizon") || !slices.Contains(choices.HumusFields, "UpperDepth") {
		t.Fatalf("expected HumusFields to include Horizon and UpperDepth, got %v", choices.HumusFields)
	}
	if !slices.Contains(choices.MineralFields, "Texture") || !slices.Contains(choices.MineralFields, "PercentCoarseFragsTotal") {
		t.Fatalf("expected MineralFields to include Texture and PercentCoarseFragsTotal, got %v", choices.MineralFields)
	}
	if !slices.Contains(choices.AdminFields, "SitePlotQuality") || !slices.Contains(choices.AdminFields, "Plot") {
		t.Fatalf("expected AdminFields to include SitePlotQuality and Plot, got %v", choices.AdminFields)
	}
}

func TestProjectProfilingSixTableParityHumusMineralAdminAndLeadingZeroPlots(t *testing.T) {
	t.Parallel()
	service, state := classificationContextServiceFixture(t)
	ctx := context.Background()

	db, _, release, err := service.Plots.GetActiveDB()
	if err != nil {
		t.Fatal(err)
	}
	// Seed a clean controlled 5-plot project including leading-zero '00337' vs '337' and case-distinct '00337a' vs '00337A',
	// plus an explicit EnvPlotQuality column on Sample_Admin and multi-row soil horizons.
	_, execErr := db.Exec(`
		ALTER TABLE Sample_Admin ADD COLUMN EnvPlotQuality VARCHAR;
		DELETE FROM Sample_Env;
		DELETE FROM Sample_Admin;
		DELETE FROM Sample_Humus;
		DELETE FROM Sample_Mineral;
		DELETE FROM Sample_Veg;
		DELETE FROM Sample_Profile;

		INSERT INTO Sample_Env (PlotNumber, Zone, SiteSurveyor, Elevation) VALUES
			('00337',  'SBS', 'Will MacKenzie', 720),
			('337',    'SBS', 'Russell Klassen', 810),
			('00337a', 'SBS', 'Russell Klassen', 650),
			('00337A', 'CWH', 'Jane Doe', 450),
			('P005',   'BWBS', 'Will MacKenzie', 900);

		INSERT INTO Sample_Admin (Plot, SitePlotQuality, EnvPlotQuality, UpdatedFromCards, EnteredBy) VALUES
			('00337',  'Good', 'Good', -1, 'WM'),
			('337',    'Poor', 'Poor',  0, 'RK'),
			('00337a', 'Good', 'Good', -1, 'RK'),
			('00337A', 'Fair', 'Fair',  0, 'JD'),
			('P005',   'Good', NULL,  NULL, 'WM');

		-- Multi-horizon Humus: '00337' has wetland Of (UpperDepth 15), '337' has Of (UpperDepth 2),
		-- '00337a' has upland L/F, '00337A' has only NULL HumusFormpH, 'P005' has NO humus rows.
		INSERT INTO Sample_Humus (PlotNumber, Horizon, UpperDepth, LowerDepth, HumusFormpH, ID) VALUES
			('00337',  'Of', 15.0, 35.0, 4.2, 1),
			('00337',  'Om', 35.0, 60.0, 4.5, 2),
			('337',    'Of',  2.0, 10.0, 5.1, 3),
			('00337a', 'L',   8.0,  6.0, NULL, 4),
			('00337a', 'F',   6.0,  2.0, 4.8, 5),
			('00337A', 'H',   4.0,  0.0, NULL, 6);

		-- Multi-horizon Mineral: '00337' has two Si* horizons (testing DISTINCT deduplication),
		-- '00337a' has SiL with high CoarseFrags, '337' has SL (not Si%), 'P005' has C with CoarseFrags=50.
		INSERT INTO Sample_Mineral (PlotNumber, Horizon, UpperDepth, LowerDepth, Texture, PercentCoarseFragsTotal, ID) VALUES
			('00337',  'Cg',  0.0, 20.0, 'SiL',  10, 1),
			('00337',  'C2', 20.0, 45.0, 'SiCL', 15, 2),
			('337',    'Bm',  0.0, 30.0, 'SL',   45, 3),
			('00337a', 'Bg',  0.0, 25.0, 'SiC',  30, 4),
			('00337A', 'Ae',  0.0, 10.0, 'LS',   NULL, 5),
			('P005',   'C',   0.0, 40.0, 'C',    50, 6);

		PRAGMA wal_checkpoint(PASSIVE);
	`)
	release()
	if execErr != nil {
		t.Fatalf("seed 6-table fixture: %v", execErr)
	}

	runRules := func(t *testing.T, insertSQL string) ProjectPlotProfileResult {
		t.Helper()
		db, _, rel, err := service.Plots.GetActiveDB()
		if err != nil {
			t.Fatal(err)
		}
		_, err = db.Exec(`DELETE FROM Sample_Profile; ` + insertSQL + `; PRAGMA wal_checkpoint(PASSIVE)`)
		rel()
		if err != nil {
			t.Fatalf("seed rules: %v", err)
		}
		review, err := ReviewProjectPlotProfile(service, ctx, state.ContextID)
		if err != nil {
			t.Fatalf("ReviewProjectPlotProfile: %v", err)
		}
		res, err := RunProjectPlotProfile(service, ctx, state.ContextID, ProjectPlotProfileRunRequest{
			OriginalRules: review.Rules,
		})
		if err != nil {
			t.Fatalf("RunProjectPlotProfile failed: %v", err)
		}
		return res
	}

	t.Run("Humus Horizon=Of and UpperDepth>10 with SoilHumus alias", func(t *testing.T) {
		res := runRules(t, `
			INSERT INTO Sample_Profile("Order","Table","Field","Operator","Criteria","Operation") VALUES
				(1, 'Humus',     'Horizon',    '=', 'Of', 'Add plots'),
				(2, 'SoilHumus', 'UpperDepth', '>', '10', 'Common plots')
		`)
		// Only '00337' has Horizon='Of' AND UpperDepth>10; leading-zero '00337' is strictly isolated from '337'.
		if !reflect.DeepEqual(res.PlotNumbers, []string{"00337"}) {
			t.Fatalf("Humus Of + UpperDepth>10 = %v, want [00337]", res.PlotNumbers)
		}
	})

	t.Run("ExactTextPlotJoin rejects integer PlotNumber coercion and case-folding on Humus/Mineral/Admin", func(t *testing.T) {
		conn := profileSQLFixture(t)
		if _, err := conn.ExecContext(ctx, `
			DELETE FROM USysEnv;
			INSERT INTO USysEnv (PlotNumber) VALUES ('00337'), ('337'), ('00337a'), ('00337A');
			CREATE TABLE USysHumus (PlotNumber, Horizon TEXT);
			INSERT INTO USysHumus (PlotNumber, Horizon) VALUES (337, 'Of'), ('00337', 'Of'), ('00337A', 'Of');
			CREATE TABLE USysAdmin (Plot, SitePlotQuality TEXT);
			INSERT INTO USysAdmin (Plot, SitePlotQuality) VALUES (337, 'Good'), ('00337a', 'Good');
		`); err != nil {
			t.Fatal(err)
		}
		schemas := profileTableSchemas{
			humus: []vprocore.ProjectMetadataColumn{{Name: "Horizon", DeclaredType: "TEXT"}},
			admin: []vprocore.ProjectMetadataColumn{{Name: "SitePlotQuality", DeclaredType: "TEXT"}},
		}
		hq, hargs := profileMatchQueryWithSchemas(plotProfileRule{table: "Humus", field: "Horizon", operator: "=", criterion: "Of"}, schemas, "")
		hPlots, err := queryProfilePlots(ctx, conn, hq+" ORDER BY e.PlotNumber COLLATE BINARY", hargs)
		if err != nil || !reflect.DeepEqual(hPlots, []string{"00337", "00337A"}) {
			t.Fatalf("Humus ExactTextPlotJoin = %v (err=%v), want [00337 00337A] (integer 337 excluded)", hPlots, err)
		}
		aq, aargs := profileMatchQueryWithSchemas(plotProfileRule{table: "Admin", field: "SitePlotQuality", operator: "=", criterion: "Good"}, schemas, "")
		aPlots, err := queryProfilePlots(ctx, conn, aq+" ORDER BY e.PlotNumber COLLATE BINARY", aargs)
		if err != nil || !reflect.DeepEqual(aPlots, []string{"00337a"}) {
			t.Fatalf("Admin ExactTextPlotJoin = %v (err=%v), want [00337a] (integer 337 & uppercase 00337A excluded)", aPlots, err)
		}
	})

	t.Run("Humus NULL parity with r/R/profiling.R (no non-null across all horizons including 0-row plots)", func(t *testing.T) {
		res := runRules(t, `
			INSERT INTO Sample_Profile("Order","Table","Field","Operator","Criteria","Operation") VALUES
				(1, 'Humus', 'HumusFormpH', '=', 'Null', 'Add')
		`)
		// '00337a' has NULL on L but 4.8 on F -> NOT null!
		// '00337A' has only NULL HumusFormpH; 'P005' has zero Humus rows -> both match IS NULL!
		if !reflect.DeepEqual(res.PlotNumbers, []string{"00337A", "P005"}) {
			t.Fatalf("Humus HumusFormpH IS NULL = %v, want [00337A P005]", res.PlotNumbers)
		}
	})

	t.Run("Mineral Texture LIKE Si% and PercentCoarseFragsTotal with SoilMineral alias and DISTINCT dedup", func(t *testing.T) {
		res := runRules(t, `
			INSERT INTO Sample_Profile("Order","Table","Field","Operator","Criteria","Operation") VALUES
				(1, 'Mineral',     'Texture',                 'Like', 'Si%', 'Add'),
				(2, 'SoilMineral', 'PercentCoarseFragsTotal', '>',    '20',  'Common')
		`)
		// Step 1 matches '00337' (2 Si* rows -> deduplicated to 1!) and '00337a' -> 2 plots.
		// Step 2 intersects with PercentCoarseFragsTotal > 20 ('337', '00337a', 'P005') -> ['00337a'].
		if res.Steps[0].PlotCount != 2 || !reflect.DeepEqual(res.PlotNumbers, []string{"00337a"}) {
			t.Fatalf("Mineral Texture LIKE Si%% & CoarseFrags>20: steps=%+v plots=%v, want [00337a]", res.Steps, res.PlotNumbers)
		}
	})

	t.Run("Admin EnvPlotQuality, SiteSurveyor, Access BOOLEAN, and Add/Common/Subtract combinators", func(t *testing.T) {
		res := runRules(t, `
			INSERT INTO Sample_Profile("Order","Table","Field","Operator","Criteria","Operation") VALUES
				(1, 'Admin', 'EnvPlotQuality', '=',    'Good',      'Add'),
				(2, 'Admin', 'SiteSurveyor',   'Like', '*Ru?sell*', 'Subtract'),
				(3, 'Admin', 'UpdatedFromCards', '=',  '-1',        'Common')
		`)
		// Step 1 (EnvPlotQuality = Good): ['00337', '00337a']
		// Step 2 (Subtract SiteSurveyor Like '*Ru?sell*' -> removes '00337a'): ['00337']
		// Step 3 (Common UpdatedFromCards = -1 -> keeps '00337'): ['00337']
		if !reflect.DeepEqual(res.PlotNumbers, []string{"00337"}) {
			t.Fatalf("Admin 3-step combinator = %v, want [00337]", res.PlotNumbers)
		}
	})

	t.Run("PRAGMA table_info column allowlist rejects SQL injection and cross-table leakage", func(t *testing.T) {
		for _, badRule := range []struct {
			table string
			field string
		}{
			{"Humus", "Horizon; DROP TABLE Sample_Humus"},
			{"Mineral", "Texture' OR 1=1 --"},
			{"Admin", "Plot; DELETE FROM Sample_Env"},
			{"Humus", "Elevation"},   // Env-only column must NOT leak into Humus!
			{"Mineral", "Elevation"}, // Env-only column must NOT leak into Mineral!
			{"Admin", "NoSuchColumn"},
		} {
			db, _, rel, err := service.Plots.GetActiveDB()
			if err != nil {
				t.Fatal(err)
			}
			_, err = db.Exec(`DELETE FROM Sample_Profile;
				INSERT INTO Sample_Profile("Order","Table","Field","Operator","Criteria","Operation")
				VALUES (1, ?, ?, '=', 'X', 'Add plots'); PRAGMA wal_checkpoint(PASSIVE)`, badRule.table, badRule.field)
			rel()
			if err != nil {
				t.Fatal(err)
			}
			review, err := ReviewProjectPlotProfile(service, ctx, state.ContextID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := RunProjectPlotProfile(service, ctx, state.ContextID, ProjectPlotProfileRunRequest{
				OriginalRules: review.Rules,
			}); err == nil {
				t.Fatalf("expected invalid/injected column %+v to be rejected", badRule)
			}
		}
	})
}
