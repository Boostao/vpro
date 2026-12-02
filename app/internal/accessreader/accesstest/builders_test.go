//go:build !vpro_headless && (linux || windows || darwin)

package accesstest_test

import (
	"fmt"
	"math"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/boostao/vpro/app/internal/accessreader"
	"github.com/boostao/vpro/app/internal/accessreader/accesstest"
)

func indexCols(cols []accessreader.Column) map[string]int {
	m := make(map[string]int, len(cols))
	for i, c := range cols {
		m[c.Name] = i
	}
	return m
}

func tableMap(t *testing.T, db *accessreader.DB) map[string]accessreader.Table {
	t.Helper()
	tables, err := db.Tables()
	if err != nil {
		t.Fatalf("db.Tables(): %v", err)
	}
	m := make(map[string]accessreader.Table, len(tables))
	for _, tbl := range tables {
		if tbl.Linked {
			t.Fatalf("unexpected linked table %q", tbl.Name)
		}
		m[tbl.Name] = tbl
	}
	return m
}

func TestMultiTableAllColumnTypesAndLvPropDescriptionsBothFormats(t *testing.T) {
	cols := []accesstest.ColumnDef{
		accesstest.LongIntCol("ID"),
		accesstest.ByteCol("SmallCode"),
		accesstest.IntCol("Elevation"),
		accesstest.FloatCol("Slope"),
		accesstest.DoubleCol("Cover"),
		accesstest.MoneyCol("Fee"),
		accesstest.NumericCol("ExactDec", 10, 2),
		accesstest.DateTimeCol("ObservedAt"),
		accesstest.BoolCol("BEC_Use"),
		accesstest.TextCol("PlotNumber", 14),
		accesstest.MemoCol("Notes"),
		accesstest.BinaryCol("RawBytes", 16),
		accesstest.OLECol("PhotoBlob"),
	}

	row1 := []accesstest.Cell{
		accesstest.Int32Cell(101),
		accesstest.ByteCell(7),
		accesstest.Int16Cell(1245),
		accesstest.Float32Cell(12.5),
		accesstest.Float64Cell(99.999996),
		accesstest.MoneyCell(1234500),
		accesstest.NumericCell(false, 4250),
		accesstest.DateTimeCell(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)),
		accesstest.BoolCell(true),
		accesstest.TextCell("00337"),
		accesstest.MemoCell("upland Tsuga plot"),
		accesstest.BinaryCell([]byte{0xde, 0xad}),
		accesstest.OLECell([]byte{0xca, 0xfe, 0xba, 0xbe}),
	}
	row2 := []accesstest.Cell{
		accesstest.Int32Cell(102),
		accesstest.NullCell(),
		accesstest.Int16Cell(-15),
		accesstest.NullCell(),
		accesstest.Float64Cell(0.5),
		accesstest.MoneyCell(-50000),
		accesstest.NumericCell(true, 105),
		accesstest.DateTimeCell(time.Date(2024, 1, 2, 12, 0, 0, 0, time.UTC)),
		accesstest.BoolCell(false),
		accesstest.TextCell("337"),
		accesstest.NullCell(),
		accesstest.NullCell(),
		accesstest.NullCell(),
	}

	emptyCols := []accesstest.ColumnDef{
		accesstest.TextCol("PlotNumber", 7),
		accesstest.TextCol("SiteUnit", 50),
	}

	for _, tc := range []struct {
		name     string
		format   accesstest.Format
		filename string
	}{
		{"Jet4_ACCDB", accesstest.FormatJet4, "multi_all_types.accdb"},
		{"Jet3_MDB", accesstest.FormatJet3, "multi_all_types.mdb"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := accesstest.WriteDatabase(t, tc.filename, accesstest.DatabaseSpec{
				Format: tc.format,
				Tables: []accesstest.TableSpec{
					{Name: "Alpha_Env", Description: "VP08", Columns: cols, Rows: [][]accesstest.Cell{row1, row2}},
					{Name: "Alpha_SU", Description: "VP04", Columns: emptyCols, Rows: nil},
					{Name: "NoDesc_Table", Description: "", Columns: emptyCols, Rows: [][]accesstest.Cell{
						{accesstest.TextCell("00337"), accesstest.TextCell("CWHvm1/01")},
					}},
				},
			})

			db, err := accessreader.Open(path)
			if err != nil {
				t.Fatalf("Open: %v", err)
			}

			tmap := tableMap(t, db)
			if len(tmap) != 3 {
				t.Fatalf("expected 3 tables, got %+v", tmap)
			}
			if tmap["Alpha_Env"].Description != "VP08" {
				t.Fatalf("Alpha_Env.Description = %q, want VP08", tmap["Alpha_Env"].Description)
			}
			if tmap["Alpha_SU"].Description != "VP04" {
				t.Fatalf("Alpha_SU.Description = %q, want VP04", tmap["Alpha_SU"].Description)
			}
			if tmap["NoDesc_Table"].Description != "" {
				t.Fatalf("NoDesc_Table.Description = %q, want empty", tmap["NoDesc_Table"].Description)
			}

			descs, err := db.TableDescriptions()
			if err != nil || len(descs) != 3 {
				t.Fatalf("TableDescriptions: len=%d err=%v", len(descs), err)
			}
			for _, d := range descs {
				switch d.Name {
				case "Alpha_Env", "Alpha_SU":
					if d.MetadataState != "parsed" || d.PropertyState != "recorded" || len(d.Entries) != 1 {
						t.Fatalf("unexpected description observation for %s: %+v", d.Name, d)
					}
				case "NoDesc_Table":
					if d.MetadataState != "unavailable" || len(d.Entries) != 0 {
						t.Fatalf("unexpected description observation for %s: %+v", d.Name, d)
					}
				}
			}

			gotCols, gotRows, err := db.ReadAll("Alpha_Env")
			if err != nil {
				t.Fatalf("ReadAll(Alpha_Env): %v", err)
			}
			if len(gotCols) != len(cols) || len(gotRows) != 2 {
				t.Fatalf("Alpha_Env got %d cols / %d rows, want %d / 2", len(gotCols), len(gotRows), len(cols))
			}

			wantRow1 := accessreader.Row{
				int64(101), int64(7), int64(1245), float64(12.5), float64(99.999996),
				"123.4500", "42.50", time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
				true, "00337", "upland Tsuga plot", []byte{0xde, 0xad}, []byte{0xca, 0xfe, 0xba, 0xbe},
			}
			wantRow2 := accessreader.Row{
				int64(102), nil, int64(-15), nil, float64(0.5),
				"-5.0000", "-1.05", time.Date(2024, 1, 2, 12, 0, 0, 0, time.UTC),
				false, "337", nil, nil, nil,
			}
			for rIdx, want := range []accessreader.Row{wantRow1, wantRow2} {
				for cIdx := range want {
					if cIdx == 4 {
						gotF := gotRows[rIdx][cIdx].(float64)
						if math.Abs(gotF-want[cIdx].(float64)) > 1e-5 {
							t.Fatalf("row %d Cover = %v, want ~%v", rIdx, gotF, want[cIdx])
						}
						continue
					}
					if !reflect.DeepEqual(gotRows[rIdx][cIdx], want[cIdx]) {
						t.Fatalf("row %d col %s = %#v (%T), want %#v (%T)",
							rIdx, gotCols[cIdx].Name, gotRows[rIdx][cIdx], gotRows[rIdx][cIdx], want[cIdx], want[cIdx])
					}
				}
			}

			// Verify 0-row table scans cleanly without error.
			suCols, suRows, err := db.ReadAll("Alpha_SU")
			if err != nil || len(suCols) != 2 || len(suRows) != 0 {
				t.Fatalf("ReadAll(Alpha_SU): cols=%d rows=%d err=%v", len(suCols), len(suRows), err)
			}

			// Verify 1-row table without LvProp reads cleanly.
			_, ndRows, err := db.ReadAll("NoDesc_Table")
			if err != nil || len(ndRows) != 1 || ndRows[0][0] != "00337" || ndRows[0][1] != "CWHvm1/01" {
				t.Fatalf("ReadAll(NoDesc_Table): rows=%+v err=%v", ndRows, err)
			}
		})
	}
}

func TestJet3WideRowsJumpTablesAndMultiPageTableDef(t *testing.T) {
	// 80 columns in Jet3 exercises both multi-page TableDef (>2048 bytes) and Jet3 row jump tables:
	// - Row 0: eod < 256, total rowLen >= 256 (dummy trailing jump byte)
	// - Row 1: eod in [256, 511] (1 real jump)
	// - Row 2: eod >= 600 with a single >300-byte text column crossing two 256-byte thresholds at once
	cols := make([]accesstest.ColumnDef, 0, 80)
	cols = append(cols, accesstest.LongIntCol("RowID"))
	for i := 1; i < 80; i++ {
		cols = append(cols, accesstest.TextCol(fmt.Sprintf("Col_%02d", i), 255))
	}

	makeWideRow := func(id int32, fills map[string]string) []accesstest.Cell {
		m := map[string]accesstest.Cell{"RowID": accesstest.Int32Cell(id)}
		for k, v := range fills {
			m[k] = accesstest.TextCell(v)
		}
		return accesstest.MapRow(cols, m)
	}

	bigChunk := strings.Repeat("ABCDEFGH", 40) // 320 bytes -> crosses two 256-byte boundaries in one column
	rows := [][]accesstest.Cell{
		// Row 0: eod ~= 1 + 4 + 180 = 185 (<256), trailer ~= 80 + 1 + 10 + 1 = 92 => rowLen ~= 277 (>=256, dummy jump!)
		makeWideRow(1, map[string]string{
			"Col_01": strings.Repeat("a", 90),
			"Col_40": strings.Repeat("b", 90),
			"Col_79": "end0",
		}),
		// Row 1: eod ~= 1 + 4 + 300 = 305 (1 real jump)
		makeWideRow(2, map[string]string{
			"Col_05": strings.Repeat("x", 150),
			"Col_50": strings.Repeat("y", 150),
			"Col_79": "end1",
		}),
		// Row 2: eod > 600 (2 real jumps, including a double jump across Col_20)
		makeWideRow(3, map[string]string{
			"Col_01": strings.Repeat("p", 210),
			"Col_20": bigChunk,
			"Col_70": strings.Repeat("q", 95),
			"Col_79": "end2",
		}),
	}

	path := accesstest.WriteDatabase(t, "jet3_wide_jumps.mdb", accesstest.DatabaseSpec{
		Format: accesstest.FormatJet3,
		Tables: []accesstest.TableSpec{
			{Name: "Wide_Env", Description: "VP05", Columns: cols, Rows: rows},
		},
	})

	db, err := accessreader.Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	tmap := tableMap(t, db)
	if tmap["Wide_Env"].Description != "VP05" {
		t.Fatalf("Description = %q, want VP05", tmap["Wide_Env"].Description)
	}
	nativeCols, err := db.NativeColumns("Wide_Env")
	if err != nil || len(nativeCols) != 80 {
		t.Fatalf("NativeColumns: len=%d err=%v", len(nativeCols), err)
	}
	gotCols, gotRows, err := db.ReadAll("Wide_Env")
	if err != nil {
		t.Fatalf("ReadAll(Wide_Env): %v", err)
	}
	if len(gotCols) != 80 || len(gotRows) != 3 {
		t.Fatalf("got %d cols / %d rows, want 80 / 3", len(gotCols), len(gotRows))
	}
	idx := indexCols(gotCols)
	if gotRows[0][idx["RowID"]] != int64(1) || gotRows[0][idx["Col_40"]] != strings.Repeat("b", 90) || gotRows[0][idx["Col_79"]] != "end0" {
		t.Fatalf("row 0 mismatch: id=%v col40=%v col79=%v", gotRows[0][idx["RowID"]], gotRows[0][idx["Col_40"]], gotRows[0][idx["Col_79"]])
	}
	if gotRows[1][idx["RowID"]] != int64(2) || gotRows[1][idx["Col_50"]] != strings.Repeat("y", 150) || gotRows[1][idx["Col_79"]] != "end1" {
		t.Fatalf("row 1 mismatch: id=%v col50=%v col79=%v", gotRows[1][idx["RowID"]], gotRows[1][idx["Col_50"]], gotRows[1][idx["Col_79"]])
	}
	if gotRows[2][idx["RowID"]] != int64(3) || gotRows[2][idx["Col_20"]] != bigChunk || gotRows[2][idx["Col_79"]] != "end2" {
		t.Fatalf("row 2 mismatch: id=%v len(col20)=%d col79=%v", gotRows[2][idx["RowID"]], len(fmt.Sprint(gotRows[2][idx["Col_20"]])), gotRows[2][idx["Col_79"]])
	}
}

func TestWriteSynthVP08ProjectCoreAndOptions(t *testing.T) {
	// 1. Default options: strictly 8 core tables with Description="VP08".
	basicPath := accesstest.WriteSynthVP08Project(t, "DemoVP08", accesstest.VP08Options{})
	if filepath.Ext(basicPath) != ".accdb" {
		t.Fatalf("expected .accdb extension, got %s", basicPath)
	}
	basicDB, err := accessreader.Open(basicPath)
	if err != nil {
		t.Fatalf("Open(VP08 basic): %v", err)
	}
	basicTables := tableMap(t, basicDB)
	coreSuffixes := []string{"Env", "Admin", "Veg", "Humus", "Mineral", "Other", "Audit", "Metadata"}
	if len(basicTables) != len(coreSuffixes) {
		t.Fatalf("expected %d core VP08 tables, got %d (%+v)", len(coreSuffixes), len(basicTables), basicTables)
	}
	for _, sfx := range coreSuffixes {
		name := "DemoVP08_" + sfx
		tbl, ok := basicTables[name]
		if !ok {
			t.Fatalf("missing table %s", name)
		}
		if tbl.Description != "VP08" {
			t.Fatalf("%s.Description = %q, want VP08", name, tbl.Description)
		}
		cols, rows, err := basicDB.ReadAll(name)
		if err != nil || len(cols) == 0 || len(rows) == 0 {
			t.Fatalf("ReadAll(%s): cols=%d rows=%d err=%v", name, len(cols), len(rows), err)
		}
	}

	// 2. Full options: companions + orphan veg + 1,200 extra veg rows (multi-page data scan).
	fullPath := accesstest.WriteSynthVP08Project(t, "Sample", accesstest.VP08Options{
		IncludeCompanions: true,
		IncludeOrphanVeg:  true,
		ExtraVegRows:      1200,
	})
	fullDB, err := accessreader.Open(fullPath)
	if err != nil {
		t.Fatalf("Open(VP08 full): %v", err)
	}
	fullTables := tableMap(t, fullDB)
	if len(fullTables) != 12 {
		t.Fatalf("expected 12 tables with companions, got %d", len(fullTables))
	}

	wantCompanionDesc := map[string]string{
		"Sample_Hierarchy": "VP04",
		"Sample_Lump":      "VP05",
		"Sample_Profile":   "VP05",
		"Sample_SU":        "VP04",
	}
	for name, wantDesc := range wantCompanionDesc {
		tbl, ok := fullTables[name]
		if !ok {
			t.Fatalf("missing companion table %s", name)
		}
		if tbl.Description != wantDesc {
			t.Fatalf("%s.Description = %q, want %q", name, tbl.Description, wantDesc)
		}
		_, rows, err := fullDB.ReadAll(name)
		if err != nil || len(rows) == 0 {
			t.Fatalf("ReadAll(%s): rows=%d err=%v", name, len(rows), err)
		}
	}

	// Verify Env leading-zero plot "00337", plot "108050", and booleans.
	envCols, envRows, err := fullDB.ReadAll("Sample_Env")
	if err != nil || len(envRows) != 2 {
		t.Fatalf("ReadAll(Sample_Env): rows=%d err=%v", len(envRows), err)
	}
	eIdx := indexCols(envCols)
	if envRows[0][eIdx["PlotNumber"]] != "00337" || envRows[1][eIdx["PlotNumber"]] != "108050" {
		t.Fatalf("unexpected Env PlotNumbers: %v, %v", envRows[0][eIdx["PlotNumber"]], envRows[1][eIdx["PlotNumber"]])
	}
	if envRows[0][eIdx["SpeciesListComplete"]] != true || envRows[0][eIdx["Flag"]] != false ||
		envRows[1][eIdx["SpeciesListComplete"]] != false || envRows[1][eIdx["Flag"]] != true {
		t.Fatalf("unexpected Env boolean polarity")
	}

	// Verify Veg has 4 base + 1 orphan ("99999") + 1200 extra = 1205 rows via Scan.
	vegReader, err := fullDB.Scan("Sample_Veg")
	if err != nil {
		t.Fatalf("Scan(Sample_Veg): %v", err)
	}
	defer vegReader.Close()
	if vegReader.EstimatedRowCount() != 1205 {
		t.Fatalf("EstimatedRowCount(Sample_Veg) = %d, want 1205", vegReader.EstimatedRowCount())
	}
	vIdx := indexCols(vegReader.Columns)
	vegCount := 0
	foundOrphan := false
	for vegReader.Next() {
		vegCount++
		if vegReader.Row()[vIdx["PlotNumber"]] == "99999" {
			foundOrphan = true
		}
	}
	if err := vegReader.Err(); err != nil {
		t.Fatalf("Sample_Veg Scan err: %v", err)
	}
	if vegCount != 1205 || !foundOrphan {
		t.Fatalf("Sample_Veg count=%d foundOrphan=%v, want 1205 / true", vegCount, foundOrphan)
	}

	// Verify Audit has entries for leading-zero plot "00337".
	auditCols, auditRows, err := fullDB.ReadAll("Sample_Audit")
	if err != nil || len(auditRows) < 2 {
		t.Fatalf("ReadAll(Sample_Audit): rows=%d err=%v", len(auditRows), err)
	}
	aIdx := indexCols(auditCols)
	if auditRows[0][aIdx["PlotNumber"]] != "00337" || auditRows[0][aIdx["Project"]] != "Sample" {
		t.Fatalf("unexpected Audit row 0: %+v", auditRows[0])
	}
}

func TestWriteSynthVP07Project(t *testing.T) {
	path := accesstest.WriteSynthVP07Project(t, "VPro15")
	db, err := accessreader.Open(path)
	if err != nil {
		t.Fatalf("Open(VP07): %v", err)
	}
	tmap := tableMap(t, db)
	wantTables := []string{"VPro15_Env", "VPro15_Veg", "VPro15_Other", "VPro15_Humus", "VPro15_Mineral", "VPro15_Audit", "VPro15_Metadata"}
	if len(tmap) != len(wantTables) {
		t.Fatalf("expected %d VP07 tables, got %d (%+v)", len(wantTables), len(tmap), tmap)
	}
	for _, name := range wantTables {
		tbl, ok := tmap[name]
		if !ok {
			t.Fatalf("missing VP07 table %s", name)
		}
		if tbl.Description != "VP07" {
			t.Fatalf("%s.Description = %q, want VP07", name, tbl.Description)
		}
		cols, rows, err := db.ReadAll(name)
		if err != nil || len(cols) == 0 || len(rows) == 0 {
			t.Fatalf("ReadAll(%s): cols=%d rows=%d err=%v", name, len(cols), len(rows), err)
		}
	}

	envCols, envRows, err := db.ReadAll("VPro15_Env")
	if err != nil || len(envRows) != 2 {
		t.Fatalf("ReadAll(VPro15_Env): rows=%d err=%v", len(envRows), err)
	}
	eIdx := indexCols(envCols)
	for _, reqCol := range []string{"PlotNumber", "PolygonNumber", "FloodPlain", "ActiveLayerDepth", "StartDate", "GIS_BGC_ver"} {
		if _, ok := eIdx[reqCol]; !ok {
			t.Fatalf("VPro15_Env missing expected VP07 column %q", reqCol)
		}
	}
	if envRows[0][eIdx["PlotNumber"]] != "00337" || envRows[0][eIdx["PolygonNumber"]] != "POLY-1501" {
		t.Fatalf("unexpected VP07 Env row 0 values: plot=%v poly=%v", envRows[0][eIdx["PlotNumber"]], envRows[0][eIdx["PolygonNumber"]])
	}
	if got := envRows[1][eIdx["ActiveLayerDepth"]].(float64); math.Abs(got-42.5) > 1e-4 {
		t.Fatalf("VP07 Env row 1 ActiveLayerDepth = %v, want 42.5", got)
	}

	_, auditRows, err := db.ReadAll("VPro15_Audit")
	if err != nil || len(auditRows) != 3 {
		t.Fatalf("VPro15_Audit rows=%d err=%v, want 3", len(auditRows), err)
	}
}

func TestWriteSynthVP06Project(t *testing.T) {
	path := accesstest.WriteSynthVP06Project(t, "VPro13")
	db, err := accessreader.Open(path)
	if err != nil {
		t.Fatalf("Open(VP06): %v", err)
	}
	tmap := tableMap(t, db)
	wantTables := []string{"VPro13_Env", "VPro13_Veg", "VPro13_Other", "VPro13_Humus", "VPro13_Mineral", "VPro13_Audit"}
	if len(tmap) != len(wantTables) {
		t.Fatalf("expected %d VP06 tables, got %d (%+v)", len(wantTables), len(tmap), tmap)
	}
	for _, name := range wantTables {
		tbl, ok := tmap[name]
		if !ok {
			t.Fatalf("missing VP06 table %s", name)
		}
		if tbl.Description != "VP06" {
			t.Fatalf("%s.Description = %q, want VP06", name, tbl.Description)
		}
		cols, rows, err := db.ReadAll(name)
		if err != nil || len(cols) == 0 || len(rows) == 0 {
			t.Fatalf("ReadAll(%s): cols=%d rows=%d err=%v", name, len(cols), len(rows), err)
		}
	}

	envCols, envRows, err := db.ReadAll("VPro13_Env")
	if err != nil || len(envRows) != 2 {
		t.Fatalf("ReadAll(VPro13_Env): rows=%d err=%v", len(envRows), err)
	}
	eIdx := indexCols(envCols)
	wantDate := time.Date(2013, 7, 4, 0, 0, 0, 0, time.UTC)
	if gotDate := envRows[0][eIdx["Date"]]; !reflect.DeepEqual(gotDate, wantDate) {
		t.Fatalf("VPro13_Env row 0 Date = %#v, want %#v", gotDate, wantDate)
	}

	auditCols, auditRows, err := db.ReadAll("VPro13_Audit")
	if err != nil || len(auditRows) < 2 {
		t.Fatalf("ReadAll(VPro13_Audit): rows=%d err=%v", len(auditRows), err)
	}
	for _, c := range auditCols {
		if strings.EqualFold(c.Name, "Project") {
			t.Fatalf("VP06 legacy _Audit must not contain Project column, found %+v", auditCols)
		}
	}
}

func TestWriteSynthVP05Project(t *testing.T) {
	path := accesstest.WriteSynthVP05Project(t, "VPro03")
	if filepath.Ext(path) != ".mdb" {
		t.Fatalf("expected Jet3 .mdb extension, got %s", path)
	}
	db, err := accessreader.Open(path)
	if err != nil {
		t.Fatalf("Open(VP05): %v", err)
	}
	tmap := tableMap(t, db)
	wantTables := []string{"VPro03_Env", "VPro03_Veg", "VPro03_Other", "VPro03_Humus", "VPro03_Mineral", "VPro03_Audit"}
	if len(tmap) != len(wantTables) {
		t.Fatalf("expected %d VP05 tables, got %d (%+v)", len(wantTables), len(tmap), tmap)
	}
	for _, name := range wantTables {
		tbl, ok := tmap[name]
		if !ok {
			t.Fatalf("missing VP05 table %s", name)
		}
		if tbl.Description != "VP05" {
			t.Fatalf("%s.Description = %q, want VP05", name, tbl.Description)
		}
		cols, rows, err := db.ReadAll(name)
		if err != nil || len(cols) == 0 || len(rows) == 0 {
			t.Fatalf("ReadAll(%s): cols=%d rows=%d err=%v", name, len(cols), len(rows), err)
		}
	}

	envCols, envRows, err := db.ReadAll("VPro03_Env")
	if err != nil || len(envRows) != 2 {
		t.Fatalf("ReadAll(VPro03_Env): rows=%d err=%v", len(envRows), err)
	}
	eIdx := indexCols(envCols)
	for _, col := range []string{
		"PlotNumber", "SiteNumber", "ProjectName", "Region",
		"LatitudeDegrees", "LatitudeMinutes", "LatitudeSeconds",
		"LongitudeDegrees", "LongitudeMinutes", "LongitudeSeconds",
	} {
		if _, ok := eIdx[col]; !ok {
			t.Fatalf("VPro03_Env missing VP05 column %q", col)
		}
	}
	if envRows[0][eIdx["PlotNumber"]] != "00337" ||
		envRows[0][eIdx["SiteNumber"]] != "S00337" ||
		envRows[0][eIdx["ProjectName"]] != "VPro03" ||
		envRows[0][eIdx["Region"]] != "RWC.DSI" {
		t.Fatalf("unexpected VP05 row 0 identity fields: %+v", envRows[0])
	}
	if envRows[0][eIdx["LatitudeDegrees"]] != float64(49) ||
		envRows[0][eIdx["LatitudeMinutes"]] != float64(30) ||
		envRows[0][eIdx["LongitudeDegrees"]] != float64(123) ||
		envRows[0][eIdx["LongitudeMinutes"]] != float64(15) ||
		envRows[0][eIdx["LongitudeSeconds"]] != float64(36) {
		t.Fatalf("unexpected VP05 DMS values in row 0")
	}
}

func TestWriteSynthVenus5MDB(t *testing.T) {
	path := accesstest.WriteSynthVenus5MDB(t)
	if filepath.Ext(path) != ".mdb" {
		t.Fatalf("expected .mdb extension, got %s", path)
	}
	db, err := accessreader.Open(path)
	if err != nil {
		t.Fatalf("Open(VENUS 5): %v", err)
	}
	tmap := tableMap(t, db)
	wantTables := []string{
		"USysVersion", "tblProjectManager", "tblPlotData", "tblSoil",
		"tblVegMain", "tblVegLayer", "tblVegSpecies", "tblOrganicHorizons", "tblMineralHorizons",
	}
	for _, name := range wantTables {
		if _, ok := tmap[name]; !ok {
			t.Fatalf("missing VENUS 5.0 table %s", name)
		}
		cols, rows, err := db.ReadAll(name)
		if err != nil || len(cols) == 0 || len(rows) == 0 {
			t.Fatalf("ReadAll(%s): cols=%d rows=%d err=%v", name, len(cols), len(rows), err)
		}
	}

	vCols, vRows, err := db.ReadAll("USysVersion")
	if err != nil || len(vRows) != 1 {
		t.Fatalf("ReadAll(USysVersion): rows=%d err=%v", len(vRows), err)
	}
	vIdx := indexCols(vCols)
	if ver := fmt.Sprint(vRows[0][vIdx["Version"]]); !strings.HasPrefix(ver, "5") {
		t.Fatalf("USysVersion.Version = %q, want prefix 5", ver)
	}

	pCols, pRows, err := db.ReadAll("tblPlotData")
	if err != nil || len(pRows) != 2 {
		t.Fatalf("ReadAll(tblPlotData): rows=%d err=%v", len(pRows), err)
	}
	pIdx := indexCols(pCols)
	if pRows[0][pIdx["PlotNumber"]] != "00337" || pRows[1][pIdx["PlotNumber"]] != "108050" {
		t.Fatalf("unexpected VENUS plot numbers: %v, %v", pRows[0][pIdx["PlotNumber"]], pRows[1][pIdx["PlotNumber"]])
	}
}

func TestWriteSynthMensurationACCDBAndQuarantine(t *testing.T) {
	path := accesstest.WriteSynthMensurationACCDB(t, "SIBEC_Synth")
	if filepath.Ext(path) != ".accdb" {
		t.Fatalf("expected .accdb extension, got %s", path)
	}
	db, err := accessreader.Open(path)
	if err != nil {
		t.Fatalf("Open(Mensuration): %v", err)
	}
	tmap := tableMap(t, db)
	if len(tmap) != 2 {
		t.Fatalf("expected standalone 2-table mensuration DB (no _Env), got %+v", tmap)
	}
	if _, ok := tmap["SIBEC_Synth_TreePlot"]; !ok {
		t.Fatal("missing SIBEC_Synth_TreePlot")
	}
	if _, ok := tmap["SIBEC_Synth_Trees"]; !ok {
		t.Fatal("missing SIBEC_Synth_Trees")
	}

	// Fail-closed ReadAll without row quarantine must reject row 2's malformed legacy date.
	if _, _, err := db.ReadAll("SIBEC_Synth_TreePlot"); err == nil {
		t.Fatal("expected fail-closed ReadAll(SIBEC_Synth_TreePlot) to fail on malformed date row")
	}

	// With EnableRowQuarantine, row 1 ("0002801") and row 3 ("0002803") decode intact while row 2 is quarantined.
	reader, err := db.Scan("SIBEC_Synth_TreePlot")
	if err != nil {
		t.Fatalf("Scan(SIBEC_Synth_TreePlot): %v", err)
	}
	defer reader.Close()
	reader.EnableRowQuarantine()
	cIdx := indexCols(reader.Columns)

	var validRows []accessreader.Row
	for reader.Next() {
		validRows = append(validRows, reader.Row())
	}
	if err := reader.Err(); err != nil {
		t.Fatalf("quarantined Scan(SIBEC_Synth_TreePlot) err: %v", err)
	}
	if len(validRows) != 2 || len(reader.Quarantined) != 1 || reader.Quarantined[0].RowNumber != 2 {
		t.Fatalf("expected 2 valid rows and 1 quarantined row (#2), got valid=%d quarantined=%+v", len(validRows), reader.Quarantined)
	}
	if validRows[0][cIdx["PlotNumber"]] != "0002801" ||
		validRows[0][cIdx["Zone"]] != "CWH" ||
		validRows[0][cIdx["CruisePlot"]] != true {
		t.Fatalf("unexpected row 1 values: plot=%v zone=%v cruise=%v",
			validRows[0][cIdx["PlotNumber"]], validRows[0][cIdx["Zone"]], validRows[0][cIdx["CruisePlot"]])
	}
	if validRows[1][cIdx["PlotNumber"]] != "0002803" ||
		validRows[1][cIdx["Zone"]] != "SBS" ||
		validRows[1][cIdx["CruisePlot"]] != false {
		t.Fatalf("unexpected row 3 values: plot=%v zone=%v cruise=%v",
			validRows[1][cIdx["PlotNumber"]], validRows[1][cIdx["Zone"]], validRows[1][cIdx["CruisePlot"]])
	}

	// Verify all 3 Trees rows decode cleanly without quarantine.
	tCols, tRows, err := db.ReadAll("SIBEC_Synth_Trees")
	if err != nil || len(tCols) == 0 || len(tRows) != 3 {
		t.Fatalf("ReadAll(SIBEC_Synth_Trees): cols=%d rows=%d err=%v", len(tCols), len(tRows), err)
	}
	tIdx := indexCols(tCols)
	if tRows[0][tIdx["PlotNumber"]] != "0002801" || tRows[0][tIdx["TreeSpp"]] != "Hw" {
		t.Fatalf("unexpected Trees row 0: plot=%v spp=%v", tRows[0][tIdx["PlotNumber"]], tRows[0][tIdx["TreeSpp"]])
	}
}
