package accessimport

import (
	"archive/zip"
	"context"
	"database/sql"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/boostao/vpro/app/internal/accessreader"
	"github.com/boostao/vpro/app/internal/accessreader/accesstest"
	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/testfixtures"
)

type fakeMensurationSource struct {
	cols        []accessreader.Column
	rows        []accessreader.Row
	idx         int
	quarantined []accessreader.QuarantinedRow
	err         error
}

func (f *fakeMensurationSource) ColumnsList() []accessreader.Column { return f.cols }
func (f *fakeMensurationSource) EnableRowQuarantine()               {}
func (f *fakeMensurationSource) Next() bool {
	if f.idx >= len(f.rows) {
		return false
	}
	f.idx++
	return true
}
func (f *fakeMensurationSource) Row() accessreader.Row { return f.rows[f.idx-1] }
func (f *fakeMensurationSource) Err() error            { return f.err }
func (f *fakeMensurationSource) QuarantinedRows() []accessreader.QuarantinedRow {
	return f.quarantined
}
func (f *fakeMensurationSource) Close() error { return nil }

func TestStreamMensurationSourceAdaptationBooleansAndQuarantine(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "mens.db")
	db, err := sqlutil.OpenWALCreateSQLite(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	if err := ensureTargetMensurationTable(ctx, tx, "Demo", "TreePlot"); err != nil {
		t.Fatal(err)
	}
	if err := ensureTargetMensurationTable(ctx, tx, "Demo", "Trees"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `CREATE TABLE "__VPRO_Quarantine" (
		"ID" INTEGER PRIMARY KEY AUTOINCREMENT,
		"SourceTable" TEXT NOT NULL,
		"RowOrdinal" INTEGER NOT NULL,
		"PlotNumber" TEXT,
		"Reason" TEXT NOT NULL,
		"RawJSON" TEXT NOT NULL
	)`); err != nil {
		t.Fatal(err)
	}
	qStmt, err := tx.PrepareContext(ctx, `INSERT INTO "__VPRO_Quarantine" ("SourceTable","RowOrdinal","PlotNumber","Reason","RawJSON") VALUES (?,?,?,?,?)`)
	if err != nil {
		t.Fatal(err)
	}
	defer qStmt.Close()

	tpSrc := &fakeMensurationSource{
		cols: []accessreader.Column{
			{Name: "PlotNumber", Type: "text"},
			{Name: "SubPlot", Type: "text"},
			{Name: "MeasurementID", Type: "integer"},
			{Name: "Date", Type: "datetime"},
			{Name: "CruisePlot", Type: "boolean"},
			{Name: "CWDPlot", Type: "boolean"},
			{Name: "WildlifePlot", Type: "boolean"},
			{Name: "InformalPlot", Type: "boolean"},
			{Name: "SiteIndexPlot", Type: "boolean"},
			{Name: "BAF", Type: "real"},
		},
		rows: []accessreader.Row{
			{"0002801", "1", int64(1), time.Date(2000, 9, 19, 0, 0, 0, 0, time.UTC), true, false, true, false, true, 8.0},
			// Overlong PlotNumber (> 7 UTF-16 chars) should be quarantined.
			{"OVERLONG8", "1", int64(1), nil, false, false, false, false, false, 4.0},
		},
	}
	imported, malformed, err := streamMensurationSourceIntoSQLite(ctx, tpSrc, tx, qStmt, "Src_TreePlot", "Demo_TreePlot", treePlotUTF16Limits)
	if err != nil {
		t.Fatalf("stream TreePlot failed: %v", err)
	}
	if imported != 1 || malformed != 1 {
		t.Fatalf("expected imported=1 malformed=1 for TreePlot, got %d/%d", imported, malformed)
	}

	treesSrc := &fakeMensurationSource{
		cols: []accessreader.Column{
			{Name: "PlotNumber", Type: "text"},
			{Name: "SubPlot", Type: "text"},
			{Name: "MeasurementID", Type: "integer"},
			{Name: "TreeNum", Type: "integer"},
			{Name: "TreeSpp", Type: "text"},
			{Name: "DBH", Type: "real"},
			{Name: "SI50", Type: "real"},
		},
		rows: []accessreader.Row{
			{"0002801", "1", int64(1), int64(1), "Pl", 16.1, 21.2},
			// Overlong TreeSpp (> 3 UTF-16 chars) should be quarantined.
			{"0002801", "1", int64(1), int64(2), "TOOLONG", 14.0, 20.0},
		},
	}
	tImported, tMalformed, err := streamMensurationSourceIntoSQLite(ctx, treesSrc, tx, qStmt, "Src_Trees", "Demo_Trees", treesUTF16Limits)
	if err != nil {
		t.Fatalf("stream Trees failed: %v", err)
	}
	if tImported != 1 || tMalformed != 1 {
		t.Fatalf("expected imported=1 malformed=1 for Trees, got %d/%d", tImported, tMalformed)
	}

	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	var plotType string
	var plotNum string
	var cruise, cwd int64
	if err := db.QueryRow(`SELECT typeof(PlotNumber), PlotNumber, CruisePlot, CWDPlot FROM Demo_TreePlot`).Scan(&plotType, &plotNum, &cruise, &cwd); err != nil {
		t.Fatal(err)
	}
	if plotType != "text" || plotNum != "0002801" || cruise != -1 || cwd != 0 {
		t.Fatalf("unexpected Demo_TreePlot row: type=%s plot=%q cruise=%d cwd=%d", plotType, plotNum, cruise, cwd)
	}

	var qCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM "__VPRO_Quarantine"`).Scan(&qCount); err != nil {
		t.Fatal(err)
	}
	if qCount != 2 {
		t.Fatalf("expected 2 quarantined rows, got %d", qCount)
	}
}

func TestDiscoverAndImportMensurationSyntheticACCDB(t *testing.T) {
	accdbPath := accesstest.WriteSynthMensurationACCDB(t, "SIBEC_Synth")

	// 1. Discover standalone tree-only candidate (no _Env table).
	candidates, err := DiscoverMensurationTablesInFile(accdbPath)
	if err != nil {
		t.Fatalf("DiscoverMensurationTablesInFile failed: %v", err)
	}
	if len(candidates) != 1 {
		t.Fatalf("expected 1 mensuration candidate, got %+v", candidates)
	}
	c := candidates[0]
	if c.SourceProject != "SIBEC_Synth" || !c.HasTreePlot || !c.HasTrees || !c.StandaloneTreeOnly || c.HasEnvTable ||
		c.TreePlotTable != "SIBEC_Synth_TreePlot" || c.TreesTable != "SIBEC_Synth_Trees" {
		t.Fatalf("unexpected synthetic mensuration candidate metadata: %+v", c)
	}

	// 2. Import into a fresh SQLite DB: row #1 ('0002801') and row #3 ('0002803') import;
	// malformed legacy date row #2 ('0002802') is deterministically quarantined.
	ctx := context.Background()
	destDB := filepath.Join(t.TempDir(), "SIBEC_Synth_Imported.db")
	res, err := ImportMensurationFromAccess(ctx, accdbPath, destDB, ImportMensurationOptions{
		TargetProject:         "SIBECSynth",
		CreateTablesIfMissing: true,
		RecordQuarantine:      true,
	})
	if err != nil {
		t.Fatalf("ImportMensurationFromAccess failed: %v", err)
	}
	if res.SourceProject != "SIBEC_Synth" || res.TargetProject != "SIBECSynth" || !res.StandaloneTreeOnly {
		t.Fatalf("unexpected mensuration import metadata: %+v", res)
	}
	if res.TreePlotRowsImported != 2 || res.TreePlotMalformedRows != 1 {
		t.Fatalf("expected TreePlot imported=2 malformed=1, got %+v", res)
	}
	if res.TreesRowsImported != 3 || res.TreesMalformedRows != 0 {
		t.Fatalf("expected Trees imported=3 malformed=0, got %+v", res)
	}

	// 3. Verify leading-zero '0002801', valid row #3 '0002803', -1/0 booleans, quarantine row #2, and _Trees rows.
	checkDB, err := sql.Open("sqlite3", sqlutil.SqliteFileURI(destDB, "ro"))
	if err != nil {
		t.Fatal(err)
	}
	defer checkDB.Close()

	var tpCount, treesCount, qCount int
	if err := checkDB.QueryRow(`SELECT COUNT(*) FROM "SIBECSynth_TreePlot"`).Scan(&tpCount); err != nil {
		t.Fatal(err)
	}
	if err := checkDB.QueryRow(`SELECT COUNT(*) FROM "SIBECSynth_Trees"`).Scan(&treesCount); err != nil {
		t.Fatal(err)
	}
	if err := checkDB.QueryRow(`SELECT COUNT(*) FROM "__VPRO_Quarantine"`).Scan(&qCount); err != nil {
		t.Fatal(err)
	}
	if tpCount != 2 || treesCount != 3 || qCount != 1 {
		t.Fatalf("SQLite row counts mismatch: tp=%d (want 2) trees=%d (want 3) q=%d (want 1)", tpCount, treesCount, qCount)
	}

	var plotType, zone string
	var cruise, cwd, siPlot int64
	if err := checkDB.QueryRow(`
		SELECT typeof("PlotNumber"), "Zone", "CruisePlot", "CWDPlot", "SiteIndexPlot"
		FROM "SIBECSynth_TreePlot"
		WHERE typeof("PlotNumber") = 'text' AND CAST("PlotNumber" AS BLOB) = CAST('0002801' AS BLOB)
	`).Scan(&plotType, &zone, &cruise, &cwd, &siPlot); err != nil {
		t.Fatalf("leading-zero plot '0002801' lookup failed: %v", err)
	}
	if plotType != "text" || zone != "CWH" || cruise != -1 || cwd != 0 || siPlot != -1 {
		t.Fatalf("unexpected row #1 ('0002801'): type=%s zone=%q cruise=%d cwd=%d siPlot=%d", plotType, zone, cruise, cwd, siPlot)
	}

	if err := checkDB.QueryRow(`
		SELECT typeof("PlotNumber"), "Zone", "CruisePlot", "CWDPlot", "SiteIndexPlot"
		FROM "SIBECSynth_TreePlot"
		WHERE typeof("PlotNumber") = 'text' AND CAST("PlotNumber" AS BLOB) = CAST('0002803' AS BLOB)
	`).Scan(&plotType, &zone, &cruise, &cwd, &siPlot); err != nil {
		t.Fatalf("valid row #3 ('0002803') lookup failed: %v", err)
	}
	if plotType != "text" || zone != "SBS" || cruise != 0 || cwd != -1 || siPlot != -1 {
		t.Fatalf("unexpected row #3 ('0002803'): type=%s zone=%q cruise=%d cwd=%d siPlot=%d", plotType, zone, cruise, cwd, siPlot)
	}

	var row2Count int
	if err := checkDB.QueryRow(`SELECT COUNT(*) FROM "SIBECSynth_TreePlot" WHERE "PlotNumber" = '0002802'`).Scan(&row2Count); err != nil || row2Count != 0 {
		t.Fatalf("quarantined row #2 ('0002802') must not appear in SIBECSynth_TreePlot: got %d (err=%v)", row2Count, err)
	}

	var qSrcTable, qReason string
	var qOrdinal int
	if err := checkDB.QueryRow(`SELECT "SourceTable", "RowOrdinal", "Reason" FROM "__VPRO_Quarantine"`).Scan(&qSrcTable, &qOrdinal, &qReason); err != nil {
		t.Fatalf("quarantine entry lookup failed: %v", err)
	}
	if qSrcTable != "SIBEC_Synth_TreePlot" || qOrdinal != 2 || !strings.HasPrefix(qReason, "access_decode:") {
		t.Fatalf("unexpected quarantine entry: table=%q ordinal=%d reason=%q", qSrcTable, qOrdinal, qReason)
	}

	var trueCruiseCount, falseCruiseCount, invalidBoolCount int
	if err := checkDB.QueryRow(`SELECT COUNT(*) FROM "SIBECSynth_TreePlot" WHERE "CruisePlot" = -1`).Scan(&trueCruiseCount); err != nil {
		t.Fatal(err)
	}
	if err := checkDB.QueryRow(`SELECT COUNT(*) FROM "SIBECSynth_TreePlot" WHERE "CruisePlot" = 0`).Scan(&falseCruiseCount); err != nil {
		t.Fatal(err)
	}
	if err := checkDB.QueryRow(`SELECT COUNT(*) FROM "SIBECSynth_TreePlot" WHERE "CruisePlot" NOT IN (-1, 0)`).Scan(&invalidBoolCount); err != nil {
		t.Fatal(err)
	}
	if trueCruiseCount != 1 || falseCruiseCount != 1 || invalidBoolCount != 0 {
		t.Fatalf("expected Access -1/0 booleans on CruisePlot, got true=%d false=%d invalid=%d", trueCruiseCount, falseCruiseCount, invalidBoolCount)
	}

	var trees0002801, trees0002803 int
	if err := checkDB.QueryRow(`SELECT COUNT(*) FROM "SIBECSynth_Trees" WHERE typeof("PlotNumber")='text' AND CAST("PlotNumber" AS BLOB)=CAST('0002801' AS BLOB)`).Scan(&trees0002801); err != nil || trees0002801 != 2 {
		t.Fatalf("expected 2 _Trees rows for '0002801', got %d (err=%v)", trees0002801, err)
	}
	if err := checkDB.QueryRow(`SELECT COUNT(*) FROM "SIBECSynth_Trees" WHERE typeof("PlotNumber")='text' AND CAST("PlotNumber" AS BLOB)=CAST('0002803' AS BLOB)`).Scan(&trees0002803); err != nil || trees0002803 != 1 {
		t.Fatalf("expected 1 _Trees row for '0002803', got %d (err=%v)", trees0002803, err)
	}
}

func TestImportMensurationFromRealClientSIBECArchiveOracle(t *testing.T) {
	zipPath := testfixtures.RequireOracle(t, "sibec_all_2026_zip")

	tmpDir := t.TempDir()
	accdbPath := filepath.Join(tmpDir, "sibec_trees.accdb")
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	defer zr.Close()
	if len(zr.File) == 0 {
		t.Fatal("zip archive is empty")
	}
	rc, err := zr.File[0].Open()
	if err != nil {
		t.Fatalf("open zip entry: %v", err)
	}
	outFile, err := os.Create(accdbPath)
	if err != nil {
		rc.Close()
		t.Fatalf("create temp accdb: %v", err)
	}
	if _, err := io.Copy(outFile, rc); err != nil {
		rc.Close()
		outFile.Close()
		t.Fatalf("extract accdb: %v", err)
	}
	rc.Close()
	if err := outFile.Close(); err != nil {
		t.Fatal(err)
	}

	// 1. Discover standalone tree-only candidate.
	candidates, err := DiscoverMensurationTablesInFile(accdbPath)
	if err != nil {
		t.Fatalf("DiscoverMensurationTablesInFile failed: %v", err)
	}
	if len(candidates) != 1 {
		t.Fatalf("expected 1 mensuration candidate, got %+v", candidates)
	}
	c := candidates[0]
	if c.SourceProject != "SIBEC_All_2026" || !c.HasTreePlot || !c.HasTrees || !c.StandaloneTreeOnly || c.HasEnvTable {
		t.Fatalf("unexpected candidate metadata: %+v", c)
	}

	// 2. Import all 7,101 TreePlot rows and 11,849 Trees rows into a fresh SQLite DB.
	ctx := context.Background()
	destDB := filepath.Join(tmpDir, "SIBEC_Imported.db")
	res, err := ImportMensurationFromAccess(ctx, accdbPath, destDB, ImportMensurationOptions{
		TargetProject:         "SIBEC2026",
		CreateTablesIfMissing: true,
		RecordQuarantine:      true,
	})
	if err != nil {
		t.Fatalf("ImportMensurationFromAccess failed: %v", err)
	}
	// Row 2395 in the real SIBEC archive has a legacy 3-digit year ("713-07-01") which accessreader quarantines.
	if res.TreePlotRowsImported+res.TreePlotMalformedRows != 7101 || res.TreePlotRowsImported < 7100 {
		t.Fatalf("expected 7101 total TreePlot rows (>=7100 imported), got %+v", res)
	}
	if res.TreesRowsImported != 11849 || res.TreesMalformedRows != 0 {
		t.Fatalf("expected 11849 imported / 0 malformed Trees rows, got %+v", res)
	}
	if !res.StandaloneTreeOnly {
		t.Fatalf("expected StandaloneTreeOnly=true, got %+v", res)
	}

	// 3. Verify leading-zero PlotNumber '0002801', quarantine ledger, and Access -1/0 booleans in SQLite.
	checkDB, err := sql.Open("sqlite3", sqlutil.SqliteFileURI(destDB, "ro"))
	if err != nil {
		t.Fatal(err)
	}
	defer checkDB.Close()

	var tpCount, treesCount, qCount int
	if err := checkDB.QueryRow(`SELECT COUNT(*) FROM SIBEC2026_TreePlot`).Scan(&tpCount); err != nil {
		t.Fatal(err)
	}
	if err := checkDB.QueryRow(`SELECT COUNT(*) FROM SIBEC2026_Trees`).Scan(&treesCount); err != nil {
		t.Fatal(err)
	}
	if err := checkDB.QueryRow(`SELECT COUNT(*) FROM "__VPRO_Quarantine"`).Scan(&qCount); err != nil {
		t.Fatal(err)
	}
	if tpCount != res.TreePlotRowsImported || treesCount != 11849 || qCount != res.TreePlotMalformedRows {
		t.Fatalf("SQLite row counts mismatch: tp=%d (want %d) trees=%d q=%d (want %d)", tpCount, res.TreePlotRowsImported, treesCount, qCount, res.TreePlotMalformedRows)
	}

	var plotType, zone string
	if err := checkDB.QueryRow(`SELECT typeof(PlotNumber), Zone FROM SIBEC2026_TreePlot WHERE PlotNumber = '0002801' AND typeof(PlotNumber)='text'`).Scan(&plotType, &zone); err != nil {
		t.Fatalf("leading-zero plot '0002801' lookup failed: %v", err)
	}
	if plotType != "text" || zone != "CWH" {
		t.Fatalf("unexpected row for '0002801': type=%s zone=%q", plotType, zone)
	}

	var trueCruiseCount, invalidBoolCount int
	if err := checkDB.QueryRow(`SELECT COUNT(*) FROM SIBEC2026_TreePlot WHERE CruisePlot = -1`).Scan(&trueCruiseCount); err != nil {
		t.Fatal(err)
	}
	if err := checkDB.QueryRow(`SELECT COUNT(*) FROM SIBEC2026_TreePlot WHERE CruisePlot NOT IN (-1, 0)`).Scan(&invalidBoolCount); err != nil {
		t.Fatal(err)
	}
	if trueCruiseCount == 0 || invalidBoolCount != 0 {
		t.Fatalf("expected Access -1/0 booleans on CruisePlot, got true=%d invalid=%d", trueCruiseCount, invalidBoolCount)
	}
}
