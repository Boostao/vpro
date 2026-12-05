package vegreport

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"

	"github.com/boostao/vpro/app/internal/reports/reportcore"
	"github.com/boostao/vpro/app/internal/sourceform/sftest"
	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

func lifeformPreparedFixture() VegetationReportPreparation {
	result := VegetationReportPreparation{Project: "Project", SU: "Selected", CoverColumns: longVegetationCoverColumns(),
		Memberships: []reportcore.VegetationReportMembership{
			{RowID: "1", PlotNumber: vprotest.MetadataText("P"), SiteUnit: vprotest.MetadataText("U")},
			{RowID: "2", PlotNumber: vprotest.MetadataText("P"), SiteUnit: vprotest.MetadataText("U")},
			{RowID: "3", PlotNumber: vprotest.MetadataText("P"), SiteUnit: vprocore.ProjectMetadataCell{Storage: "null"}},
			{RowID: "4", PlotNumber: vprotest.MetadataText("Q"), SiteUnit: vprocore.ProjectMetadataCell{Storage: "null"}},
		}}
	covers := make([]vprocore.ProjectMetadataCell, len(result.CoverColumns))
	for i := range covers {
		covers[i] = vprocore.ProjectMetadataCell{Storage: "null"}
	}
	result.ReducedRows = []VegetationReportReducedRow{{PlotNumber: "P", Species: vprotest.MetadataText("A"), Covers: covers}}
	return result
}

func lifeformSetCover(prepared *VegetationReportPreparation, row int, name string, cell vprocore.ProjectMetadataCell) {
	for i, column := range prepared.CoverColumns {
		if name == column {
			prepared.ReducedRows[row].Covers[i] = cell
			return
		}
	}
	panic("unknown fixture cover")
}

func lifeformMasterFixture() vprocore.ProjectMetadataTable {
	return sftest.LifeformReferenceFixture(vprotest.LifeformReferenceRow("A", "Scientific A", vprotest.MetadataInteger("2"), vprotest.MetadataText("English A"), vprotest.MetadataText("U")))
}

func lifeformLayerFixture(codes ...string) vprocore.ProjectMetadataTable {
	result := vprocore.ProjectMetadataTable{Columns: []vprocore.ProjectMetadataColumn{{Name: "Layer1234567"}}}
	for i, code := range codes {
		result.Rows = append(result.Rows, vprocore.ProjectMetadataRow{RowID: reportcore.SiteUnitNumericString(float64(i + 1)), Cells: []vprocore.ProjectMetadataCell{vprotest.MetadataText(code)}})
	}
	return result
}

func lifeformUnionFixture(t *testing.T, master, personal vprocore.ProjectMetadataTable) vprocore.ProjectMetadataTable {
	t.Helper()
	result, err := reportcore.PrepareVegetationLifeformReferences(context.Background(), master, personal)
	if err != nil {
		t.Fatal(err)
	}
	return result.Table
}

func TestLongVegetationLifeformCoverSelectionAndThreeSingleAssignments(t *testing.T) {
	t.Parallel()
	master := lifeformMasterFixture()
	for _, name := range longVegetationCoverColumns() {
		prepared := lifeformPreparedFixture()
		lifeformSetCover(&prepared, 0, name, vprotest.StrataReal(3))
		result, err := prepareLongVegetationLifeforms(context.Background(), prepared, master)
		if err != nil || len(result.Observations) != 1 {
			t.Fatal(result, err)
		}
		want := 3.0
		if name == "Cover10" || name == "TotalA" || name == "TotalB" {
			want = 0
		}
		if *result.Observations[0].Cover.Real != want {
			t.Fatal("active source cover inclusion differs", name, result)
		}
	}
	for _, test := range []struct {
		a, b, want float64
	}{
		{16777217, -16777216, 0},   // First SINGLE assignment before exact addition.
		{1, math.Ldexp(1, -24), 1}, // SetTo99's parameter rounds a halfway sum.
		{99.9, 0, float64(float32(99.9))},
		{float64(math.Nextafter32(float32(99.9), 0)), 0, float64(math.Nextafter32(float32(99.9), 0))},
		{99.90001, 0, float64(float32(99.9))},
		{-1000, 0, -1000}, // No invented lower cap.
	} {
		prepared := lifeformPreparedFixture()
		lifeformSetCover(&prepared, 0, "Cover1", vprotest.StrataReal(test.a))
		lifeformSetCover(&prepared, 0, "Cover2", vprotest.StrataReal(test.b))
		result, err := prepareLongVegetationLifeforms(context.Background(), prepared, master)
		if err != nil || *result.Observations[0].Cover.Real != test.want {
			t.Fatal("SINGLE or 99.9 boundary differs", test, result, err)
		}
	}
	// Distinct five-column rows with the same insertion lifeform double the
	// Variant cap value before the last SINGLE assignment.
	master.Rows = append(master.Rows, vprocore.ProjectMetadataRow{RowID: "2",
		Cells: vprotest.LifeformReferenceRow("A", "Other", vprotest.MetadataInteger("2"), vprotest.MetadataText("Other"), vprotest.MetadataText("U"))})
	prepared := lifeformPreparedFixture()
	lifeformSetCover(&prepared, 0, "Cover1", vprotest.StrataReal(120))
	result, err := prepareLongVegetationLifeforms(context.Background(), prepared, master)
	if err != nil || *result.Observations[0].Cover.Real != float64(float32(199.8)) {
		t.Fatal("Variant cap or final grouped SINGLE assignment lost", result, err)
	}
}

func TestLongVegetationLifeformSelectedScopeMaxBeforeConversion(t *testing.T) {
	t.Parallel()
	veg := vprocore.ProjectMetadataTable{Columns: []vprocore.ProjectMetadataColumn{{Name: "PlotNumber"}, {Name: "Species"}}}
	for _, name := range longVegetationCoverColumns() {
		veg.Columns = append(veg.Columns, vprocore.ProjectMetadataColumn{Name: name})
	}
	for i, plot := range []string{"P", "P", "unselected"} {
		cells := []vprocore.ProjectMetadataCell{vprotest.MetadataText(plot), vprotest.MetadataText("A")}
		for _, name := range longVegetationCoverColumns() {
			cell := vprocore.ProjectMetadataCell{Storage: "null"}
			if i == 0 && name == "Cover1" {
				cell = vprotest.StrataReal(6)
			}
			if i == 1 && name == "Cover2" {
				cell = vprotest.StrataReal(7)
			}
			if i == 2 && name == "Cover1" {
				cell = vprotest.StrataReal(90)
			}
			cells = append(cells, cell)
		}
		veg.Rows = append(veg.Rows, vprocore.ProjectMetadataRow{RowID: reportcore.SiteUnitNumericString(float64(i + 1)), Cells: cells})
	}
	su := vprocore.ProjectMetadataTable{Columns: []vprocore.ProjectMetadataColumn{{Name: "PlotNumber"}, {Name: "SiteUnit"}},
		Rows: []vprocore.ProjectMetadataRow{{RowID: "1", Cells: []vprocore.ProjectMetadataCell{vprotest.MetadataText("P"), vprotest.MetadataText("U")}}}}
	prepared, err := prepareLongVegetation(context.Background(), "Project", "Selected", veg, su,
		vprocore.ProjectMetadataTable{Columns: []vprocore.ProjectMetadataColumn{{Name: "LayerText"}}})
	if err != nil {
		t.Fatal(err)
	}
	report, err := planLongVegetationLifeforms(context.Background(), prepared, lifeformMasterFixture(), lifeformMasterFixture(),
		lifeformLayerFixture("02"), layerTestOptions())
	if err != nil || len(report.Units) != 1 || len(report.Units[0].Rows) != 1 ||
		*report.Units[0].Rows[0].MeanCover != 13 || *report.Units[0].Rows[0].Presence != 1 {
		t.Fatal("scope or per-cover MAX before conversion differs", report, err)
	}
}

func TestLongVegetationLifeformFormatterAndMissingDefinitions(t *testing.T) {
	t.Parallel()
	null := vprocore.ProjectMetadataCell{Storage: "null"}
	for _, test := range []struct {
		cell vprocore.ProjectMetadataCell
		want string
	}{{vprotest.MetadataInteger("0"), "00"}, {vprotest.MetadataInteger("2"), "02"}, {vprotest.MetadataInteger("123"), "123"},
		{vprotest.MetadataInteger("-2"), "-02"}, {vprotest.MetadataInteger("-32768"), "-32768"}} {
		layer, err := vegetationLifeformInsertionLayer(test.cell)
		if err != nil || layer.Text == nil || *layer.Text != test.want {
			t.Fatal(test, layer, err)
		}
	}
	layer, err := vegetationLifeformInsertionLayer(null)
	if err != nil || layer.Storage != "text" || layer.Text == nil || *layer.Text != "?" {
		t.Fatal("SQL Format(NULL,'00') lost empty-to-question conversion", layer, err)
	}
	layer, err = vegetationLifeformNull2Question(null)
	if err != nil || !reflect.DeepEqual(layer, null) {
		t.Fatal("direct Null2Question(NULL) must preserve NULL", layer, err)
	}
	layer, err = vegetationLifeformNull2Question(vprotest.MetadataText(""))
	if err != nil || *layer.Text != "?" {
		t.Fatal("empty comparison lost", layer, err)
	}
	prepared := lifeformPreparedFixture()
	lifeformSetCover(&prepared, 0, "Cover1", vprotest.StrataReal(1))
	result, err := prepareLongVegetationLifeforms(context.Background(), prepared, sftest.LifeformReferenceFixture())
	if err != nil || len(result.Observations) != 1 || result.Observations[0].Layer.Text == nil ||
		*result.Observations[0].Layer.Text != "?" || *result.Observations[0].Cover.Real != 1 {
		t.Fatal("LEFT JOIN missing definition dropped observation", result, err)
	}
}

func TestLongVegetationLifeformNullableInsertionSourceRows(t *testing.T) {
	t.Parallel()
	null := vprocore.ProjectMetadataCell{Storage: "null"}
	for _, reference := range []struct {
		name  string
		table vprocore.ProjectMetadataTable
	}{
		{"missing", sftest.LifeformReferenceFixture()},
		{"nullable", sftest.LifeformReferenceFixture(vprotest.LifeformReferenceRow("A", "A", null, null, vprotest.MetadataText("U")))},
		{"nullable-fanout", sftest.LifeformReferenceFixture(
			vprotest.LifeformReferenceRow("A", "A", null, null, vprotest.MetadataText("U")),
			vprotest.LifeformReferenceRow("A", "Other", null, null, vprotest.MetadataText("U")))},
	} {
		for _, cover := range []struct {
			name string
			in   float64
			want float64
		}{
			{"all-null", 0, 0}, {"zero", 0, 0}, {"negative", -3, -3},
			{"single-three-tenths", 0.3, 0.30000001192092896},
			{"positive", 30, 30}, {"cap", 120, float64(float32(99.9))},
		} {
			t.Run(reference.name+"/"+cover.name, func(t *testing.T) {
				t.Parallel()
				prepared := lifeformPreparedFixture()
				if cover.name != "all-null" {
					lifeformSetCover(&prepared, 0, "Cover1", vprotest.StrataReal(cover.in))
				}
				result, err := prepareLongVegetationLifeforms(context.Background(), prepared, reference.table)
				if err != nil || len(result.Observations) != 1 {
					t.Fatal(result, err)
				}
				row := result.Observations[0]
				want := cover.want
				if reference.name == "nullable-fanout" {
					want *= 2
				}
				if row.PlotNumber != "P" || !reflect.DeepEqual(row.Species, vprotest.MetadataText("A")) ||
					!reflect.DeepEqual(row.Layer, vprotest.MetadataText("?")) ||
					row.Cover.Real == nil || *row.Cover.Real != want {
					t.Fatal("source question stage, retained cover or reference fanout differs", row, want)
				}
			})
		}
	}
}

func TestLongVegetationLifeformQuestionLayerJoinPreservesNullMasterGroup(t *testing.T) {
	t.Parallel()
	prepared := lifeformPreparedFixture()
	lifeformSetCover(&prepared, 0, "Cover1", vprotest.StrataReal(4))
	missing := sftest.LifeformReferenceFixture()
	options := layerTestOptions()
	options.ConstantSpeciesList = false
	options.PresenceGreaterThan, options.MeanCoverGreaterThan = -1, -100
	for _, test := range []struct {
		name   string
		layers vprocore.ProjectMetadataTable
		factor float64
	}{
		{"unmatched-question", lifeformLayerFixture(), 1},
		{"matched-question-fanout", lifeformLayerFixture("?", "?"), 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			report, err := planLongVegetationLifeforms(context.Background(), prepared, missing, missing, test.layers, options)
			if err != nil || len(report.Units) != 2 {
				t.Fatal(report, err)
			}
			for _, unit := range report.Units {
				if len(unit.Rows) != 1 {
					t.Fatal(unit)
				}
				row := unit.Rows[0]
				wantMean := 2 * test.factor
				if unit.Code.Text != nil {
					wantMean = 4 * test.factor
				}
				if row.Layer.Storage != "null" || !reflect.DeepEqual(row.Species, vprotest.MetadataText("A")) ||
					row.MeanCover == nil || *row.MeanCover != wantMean {
					t.Fatal("insertion key confused with nullable master report group", row, wantMean)
				}
			}
			found := false
			for _, diagnostic := range report.Diagnostics {
				if diagnostic.Code == "missing_layer_label" {
					if test.factor != 1 || diagnostic.Identity != reportcore.VegetationTextKey(vprotest.MetadataText("?")) {
						t.Fatal("missing-layer diagnostic lost physical question identity", diagnostic)
					}
					found = true
				}
			}
			if found != (test.factor == 1) {
				t.Fatal("question LayerCode join evidence differs", report.Diagnostics)
			}
		})
	}
}

func TestLongVegetationLifeformSeparateMasterLayerAndPhysicalFanout(t *testing.T) {
	t.Parallel()
	prepared := lifeformPreparedFixture()
	lifeformSetCover(&prepared, 0, "Cover1", vprotest.StrataReal(4))
	master := lifeformMasterFixture()
	personal := sftest.LifeformReferenceFixture(vprotest.LifeformReferenceRow("A", "Personal A", vprotest.MetadataInteger("3"), vprotest.MetadataText("Personal"), vprotest.MetadataText("U")))
	union := lifeformUnionFixture(t, master, personal)
	options := layerTestOptions()
	options.ConstantSpeciesList = false
	options.PresenceGreaterThan, options.MeanCoverGreaterThan = -1, -100
	report, err := planLongVegetationLifeforms(context.Background(), prepared, master, union, lifeformLayerFixture("02", "02", "03"), options)
	if err != nil || len(report.Units) != 2 {
		t.Fatal(report, err)
	}
	for _, unit := range report.Units {
		if unit.NumPlots != 2 || len(unit.Rows) != 1 {
			t.Fatal("physical duplicate/unassigned denominator lost", unit)
		}
		row := unit.Rows[0]
		wantMean, wantPivot := 6.0, 12.0
		if unit.Code.Text != nil {
			wantMean, wantPivot = 12, 24
		}
		if row.Layer.Integer == nil || *row.Layer.Integer != "2" || *row.Species.Text != "Scientific A" ||
			*row.MeanCover != wantMean || *row.Presence != 0.5 || *row.Plots[0].Cover != wantPivot {
			t.Fatal("insertion lifeform confused with later master or LayerCode fanout", row)
		}
	}
}

func TestLongVegetationLifeformEnglishConstantFanoutNullKeysAndOrder(t *testing.T) {
	t.Parallel()
	prepared := lifeformPreparedFixture()
	lifeformSetCover(&prepared, 0, "Cover1", vprotest.StrataReal(4))
	master := lifeformMasterFixture()
	master.Rows = append(master.Rows,
		vprocore.ProjectMetadataRow{RowID: "2", Cells: vprotest.LifeformReferenceRow("A", "Scientific A", vprotest.MetadataInteger("2"), vprotest.MetadataText("Other English"), vprotest.MetadataText("X"))},
		vprocore.ProjectMetadataRow{RowID: "3", Cells: vprotest.LifeformReferenceRow("A", "Scientific A", vprotest.MetadataInteger("10"), vprotest.MetadataText("English A"), vprotest.MetadataText("U"))},
		vprocore.ProjectMetadataRow{RowID: "4", Cells: vprotest.LifeformReferenceRow("A", "Scientific A", vprocore.ProjectMetadataCell{Storage: "null"}, vprotest.MetadataText("Null lifeform"), vprotest.MetadataText("U"))})
	union := lifeformUnionFixture(t, master, sftest.LifeformReferenceFixture())
	for _, order := range []string{"species", "presence"} {
		options := layerTestOptions()
		options.Order = order
		report, err := planLongVegetationLifeforms(context.Background(), prepared, master, union, lifeformLayerFixture(), options)
		if err != nil {
			t.Fatal(err)
		}
		for _, unit := range report.Units {
			if len(unit.Rows) != 6 || unit.Rows[0].Layer.Storage != "null" || unit.Rows[0].Presence != nil ||
				*unit.Rows[1].Layer.Integer != "2" || *unit.Rows[5].Layer.Integer != "10" {
				t.Fatal("constant nullable keys, English fanout or numeric 13/23 ordering lost", unit)
			}
			names := map[string]bool{}
			for _, row := range unit.Rows[1:5] {
				names[*row.EnglishName.Text+"/"+*row.MatchedName.Text] = true
			}
			if len(names) != 4 {
				t.Fatal("English names incorrectly matched in constant join", names)
			}
		}
	}
}

func TestLongVegetationLifeformErrorsAndCancellationAreAtomic(t *testing.T) {
	t.Parallel()
	master := lifeformMasterFixture()
	for _, bad := range []vprocore.ProjectMetadataCell{vprotest.MetadataText("12"), vprotest.StrataReal(math.MaxFloat64), {Storage: "null", Text: new(string)}} {
		prepared := lifeformPreparedFixture()
		lifeformSetCover(&prepared, 0, "Cover1", bad)
		report, err := planLongVegetationLifeforms(context.Background(), prepared, master, master, lifeformLayerFixture(), layerTestOptions())
		if err == nil || !reflect.DeepEqual(report, vegetationLayerReport{}) {
			t.Fatal("invalid cover produced partial output", report, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	report, err := planLongVegetationLifeforms(ctx, lifeformPreparedFixture(), master, master, lifeformLayerFixture(), layerTestOptions())
	if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(report, vegetationLayerReport{}) {
		t.Fatal(report, err)
	}
	for remaining := 1; remaining <= 25; remaining++ {
		ctx := &vprotest.VegetationCancelContext{Context: context.Background(), Remaining: remaining}
		report, err := planLongVegetationLifeforms(ctx, lifeformPreparedFixture(), master, master, lifeformLayerFixture(), layerTestOptions())
		if err != nil && (!errors.Is(err, context.Canceled) || !reflect.DeepEqual(report, vegetationLayerReport{})) {
			t.Fatal("mid-plan cancellation returned partial output", remaining, report, err)
		}
	}
	for _, form := range []vprocore.ProjectMetadataCell{vprotest.MetadataText("2"), vprotest.StrataReal(2), vprotest.MetadataInteger("32768"), vprotest.MetadataInteger("1000")} {
		bad := sftest.LifeformReferenceFixture(vprotest.LifeformReferenceRow("A", "A", form, vprotest.MetadataText("A"), vprotest.MetadataText("U")))
		report, err := planLongVegetationLifeforms(context.Background(), lifeformPreparedFixture(), bad, bad, lifeformLayerFixture(), layerTestOptions())
		if err == nil || !reflect.DeepEqual(report, vegetationLayerReport{}) {
			t.Fatal("invalid source INTEGER or insertion TEXT(3) accepted", form, report, err)
		}
	}
}

func TestLongVegetationLifeformMissingPersonalMasterAndNoInventedConstantMatch(t *testing.T) {
	t.Parallel()
	prepared := lifeformPreparedFixture()
	lifeformSetCover(&prepared, 0, "Cover1", vprotest.StrataReal(7))
	personal := sftest.LifeformReferenceFixture(vprotest.LifeformReferenceRow("A", "Personal", vprotest.MetadataInteger("3"), vprotest.MetadataText("Personal name"), vprotest.MetadataText("U")))
	master := sftest.LifeformReferenceFixture()
	union := lifeformUnionFixture(t, master, personal)
	options := layerTestOptions()
	report, err := planLongVegetationLifeforms(context.Background(), prepared, master, union, lifeformLayerFixture("03", "03"), options)
	if err != nil {
		t.Fatal(err)
	}
	for _, unit := range report.Units {
		if len(unit.Rows) != 1 || unit.Rows[0].Layer.Storage != "null" || *unit.Rows[0].Species.Text != "A" ||
			unit.Rows[0].MeanCover != nil || unit.Rows[0].EnglishName.Storage != "null" {
			t.Fatal("personal insertion definition leaked into separate master join or NULL constant matched", unit)
		}
	}
	options.ConstantSpeciesList = false
	options.MeanCoverGreaterThan, options.PresenceGreaterThan = -1, -1
	report, err = planLongVegetationLifeforms(context.Background(), prepared, master, union, lifeformLayerFixture("03", "03"), options)
	if err != nil {
		t.Fatal(err)
	}
	for _, unit := range report.Units {
		want := 7.0
		if unit.Code.Text != nil {
			want = 14
		}
		if *unit.Rows[0].MeanCover != want || unit.Rows[0].Layer.Storage != "null" {
			t.Fatal("missing master LEFT JOIN or LayerCode multiplicity lost", unit)
		}
	}
	// A NULL CodeType master is excluded from USysAllSpecies but is retained
	// by the later report's (<>'S' OR Is Null) predicate.
	master = sftest.LifeformReferenceFixture(vprotest.LifeformReferenceRow("A", "", vprotest.MetadataInteger("4"), vprotest.MetadataText(""), vprocore.ProjectMetadataCell{Storage: "null"}))
	union = lifeformUnionFixture(t, master, sftest.LifeformReferenceFixture())
	report, err = planLongVegetationLifeforms(context.Background(), prepared, master, union, lifeformLayerFixture("04", "04"), options)
	if err != nil || *report.Units[0].Rows[0].Layer.Integer != "4" || *report.Units[0].Rows[0].Species.Text != "" ||
		*report.Units[0].Rows[0].MeanCover != 3.5 {
		t.Fatal("UNION NULL exclusion vs later master NULL retention or NULL insertion Layer equality differs", report, err)
	}
}

func TestLongVegetationLifeformSpeciesAndPresenceOrdering13And23(t *testing.T) {
	t.Parallel()
	prepared := lifeformPreparedFixture()
	lifeformSetCover(&prepared, 0, "Cover1", vprotest.StrataReal(5))
	prepared.Memberships = []reportcore.VegetationReportMembership{
		{RowID: "1", PlotNumber: vprotest.MetadataText("P"), SiteUnit: vprotest.MetadataText("U")},
		{RowID: "2", PlotNumber: vprotest.MetadataText("Q"), SiteUnit: vprotest.MetadataText("U")},
		{RowID: "3", PlotNumber: vprotest.MetadataText("R"), SiteUnit: vprotest.MetadataText("U")},
	}
	for _, plot := range []string{"Q", "R"} {
		row := prepared.ReducedRows[0]
		row.PlotNumber = plot
		if plot == "R" {
			row.Species = vprotest.MetadataText("B")
		}
		prepared.ReducedRows = append(prepared.ReducedRows, row)
	}
	master := sftest.LifeformReferenceFixture(
		vprotest.LifeformReferenceRow("A", "Z name", vprotest.MetadataInteger("2"), vprotest.MetadataText(""), vprotest.MetadataText("U")),
		vprotest.LifeformReferenceRow("B", "A name", vprotest.MetadataInteger("2"), vprotest.MetadataText(""), vprotest.MetadataText("U")))
	for _, test := range []struct{ order, first string }{{"species", "A name"}, {"presence", "Z name"}} {
		options := layerTestOptions()
		options.ConstantSpeciesList, options.Order = false, test.order
		options.PresenceGreaterThan, options.MeanCoverGreaterThan = -1, -1
		report, err := planLongVegetationLifeforms(context.Background(), prepared, master, master, lifeformLayerFixture("02"), options)
		if err != nil || len(report.Units) != 1 || len(report.Units[0].Rows) != 2 ||
			*report.Units[0].Rows[0].Species.Text != test.first {
			t.Fatal("13/23 source ordering differs", test, report, err)
		}
		for _, row := range report.Units[0].Rows {
			want := 1.0 / 3
			if *row.Species.Text == "Z name" {
				want = 2.0 / 3
			}
			if *row.Presence != want {
				t.Fatal("source grouped plot presence differs", row)
			}
		}
	}
}
