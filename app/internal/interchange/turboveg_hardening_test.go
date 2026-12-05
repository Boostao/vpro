package interchange

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/boostao/vpro/app/internal/sqlutil"
)

func TestImportTurboVegNilContextServiceDoesNotPanic(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	xmlPath := filepath.Join(dir, "minimal.xml")
	xmlBody := `<?xml version="1.0" encoding="UTF-8"?>
<Plot_package>
  <Plots>
    <Plot releve_nr="1">
      <header_data>
        <standard_record releve_nr="1" coverscale="00"/>
        <udf_record name="vpro_plot_number" value="00001"/>
      </header_data>
      <species_data>
        <species><standard_record nr="1" cover="25" layer="1"/></species>
      </species_data>
    </Plot>
  </Plots>
  <Lookup_tables>
    <Species_list>
      <species_record nr="1" code="PSEUMEN" name="Pseudotsuga menziesii" synonym="no"/>
    </Species_list>
  </Lookup_tables>
</Plot_package>`
	if err := os.WriteFile(xmlPath, []byte(xmlBody), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := ImportTurboVeg(nil, ctx, "", TurboVegImportRequest{
		SourcePath:              xmlPath,
		Format:                  TurboVegFormatXML,
		TargetProject:           "NilSvc",
		DestinationPath:         filepath.Join(dir, "NilSvc.db"),
		ResolveVProCodeSynonyms: true,
	})
	if err == nil {
		t.Fatal("expected error when ContextService is nil, got nil")
	}
}

func TestWriteTurboVeg3SQLiteStreamingSHA256AndVerifyForeignKeys(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	dest := filepath.Join(dir, "tv3_stream.sqlite")
	lat := 49.25
	lon := -123.1
	ds := tvDataset{
		ProjectName: "StreamHash",
		Species: []tvSpeciesItem{
			{SpeciesNR: 1, SpeciesCode: "PSEUMEN", LetterCode: "PSEUMEN", ScientificName: "Pseudotsuga menziesii"},
		},
		Plots: []tvExportPlot{
			{
				Header: tvPlotHeader{
					PlotID:     1,
					GUID:       newTurboVegUUID(),
					PlotNumber: "00001",
					Latitude:   &lat,
					Longitude:  &lon,
				},
				Observations: []tvExportObs{
					{SpeciesNR: 1, SpeciesCode: "PSEUMEN", SciName: "Pseudotsuga menziesii", TVLayerID: 1, VProLayer: "A1", Cover: 45},
				},
			},
		},
	}

	writtenPath, shaHex, err := writeTurboVeg3SQLite(ctx, dest, ds)
	if err != nil {
		t.Fatalf("writeTurboVeg3SQLite: %v", err)
	}
	raw, err := os.ReadFile(writtenPath)
	if err != nil {
		t.Fatal(err)
	}
	want := sha256.Sum256(raw)
	if shaHex != hex.EncodeToString(want[:]) {
		t.Fatalf("streaming SHA-256 mismatch: got %s, want %x", shaHex, want)
	}

	// Verify verifyTV3ForeignKeys returns errors on both FK violations and canceled contexts.
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`
		CREATE TABLE parent (id INTEGER PRIMARY KEY);
		CREATE TABLE child (id INTEGER PRIMARY KEY, pid INTEGER REFERENCES parent(id));
		INSERT INTO child (id, pid) VALUES (1, 999);
	`); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyTV3ForeignKeys(ctx, tx); err == nil {
		t.Fatal("expected verifyTV3ForeignKeys to report foreign key violation")
	}
	_ = tx.Rollback()

	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()
	tx2, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx2.Rollback() }()
	if err := verifyTV3ForeignKeys(canceledCtx, tx2); err == nil {
		t.Fatal("expected verifyTV3ForeignKeys to return error on canceled context")
	}
}

func TestTurboVegRejectsNonFiniteFloatsInSQLiteReadAndTransfer(t *testing.T) {
	ctx := context.Background()

	// Unit checks on tv3HeaderRowValues, applyTV3SpeciesObsAttr, resolveTV3CoverPercent, lookupXMLObservationCover.
	for _, bad := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		row := tv3HeaderRowValues{valFloat: sql.NullFloat64{Float64: bad, Valid: true}}
		if got := row.floatPtr(); got != nil {
			t.Fatalf("floatPtr(%v) = %v, want nil", bad, *got)
		}
		if got := row.intPtr(); got != nil {
			t.Fatalf("intPtr(%v) = %v, want nil", bad, *got)
		}
		if got := resolveTV3HeaderTextValue(row); got != "" {
			t.Fatalf("resolveTV3HeaderTextValue(%v) = %q, want empty", bad, got)
		}
		attr := &tv3SpeciesObsAttr{}
		applyTV3SpeciesObsAttr(attr, "HEIGHT", "", sql.NullInt64{}, sql.NullFloat64{Float64: bad, Valid: true})
		if attr.height != nil {
			t.Fatalf("applyTV3SpeciesObsAttr HEIGHT(%v) = %v, want nil", bad, *attr.height)
		}
		if _, err := resolveTV3CoverPercent(1, sql.NullFloat64{Float64: bad, Valid: true}, ""); err == nil {
			t.Fatalf("resolveTV3CoverPercent(%v) expected error, got nil", bad)
		}
	}
	for _, badStr := range []string{"NaN", "Inf", "+Inf", "-Inf", "Infinity"} {
		attr := &tv3SpeciesObsAttr{}
		applyTV3SpeciesObsAttr(attr, "HEIGHT", badStr, sql.NullInt64{}, sql.NullFloat64{})
		if attr.height != nil {
			t.Fatalf("applyTV3SpeciesObsAttr HEIGHT(%q) = %v, want nil", badStr, *attr.height)
		}
		if _, ok := lookupXMLObservationCover(badStr, "00", nil); ok {
			t.Fatalf("lookupXMLObservationCover(%q) = ok, want false", badStr)
		}
		if _, err := resolveTV3CoverPercent(1, sql.NullFloat64{}, badStr); err == nil {
			t.Fatalf("resolveTV3CoverPercent(code=%q) expected error, got nil", badStr)
		}
	}
	if _, ok := lookupXMLObservationCover("Z9", "01", map[string]float64{"Z9": math.NaN(), "z9": math.Inf(1)}); ok {
		t.Fatal("lookupXMLObservationCover accepted non-finite scaleMap value")
	}

	// End-to-end SQLite file with +Inf/-Inf in plotobservationheaderdata (valuefloat = 9e999 / -9e999).
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "tv3_nonfinite.sqlite")
	lat := 50.0
	lon := -122.0
	pSize := 400.0
	ds := tvDataset{
		ProjectName: "NonFinite",
		Species:     []tvSpeciesItem{{SpeciesNR: 1, SpeciesCode: "PSEUMEN", LetterCode: "PSEUMEN", ScientificName: "Pseudotsuga menziesii"}},
		Plots: []tvExportPlot{{
			Header:       tvPlotHeader{PlotID: 1, GUID: newTurboVegUUID(), PlotNumber: "00001", Latitude: &lat, Longitude: &lon, PlotSize: &pSize},
			Observations: []tvExportObs{{SpeciesNR: 1, SpeciesCode: "PSEUMEN", SciName: "Pseudotsuga menziesii", TVLayerID: 1, VProLayer: "A1", Cover: 25}},
		}},
	}
	if _, _, err := writeTurboVeg3SQLite(ctx, dbPath, ds); err != nil {
		t.Fatalf("seed tv3 sqlite: %v", err)
	}
	rwDB, err := sql.Open("sqlite3", sqlutil.SqliteFileURI(dbPath, "rw"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rwDB.Exec(`
		UPDATE locations SET the_geom = 'POINT EMPTY';
		UPDATE plotobservationheaderdata SET valuefloat = 9e999, valuestring = NULL
		WHERE fieldid IN (SELECT id FROM fields WHERE UPPER(fieldname) IN ('LATITUDE', 'DEG_LAT', 'SURF_AREA', 'PLOT_SIZE'));
		UPDATE plotobservationheaderdata SET valuefloat = -9e999, valuestring = NULL
		WHERE fieldid IN (SELECT id FROM fields WHERE UPPER(fieldname) IN ('LONGITUDE', 'DEG_LON'));
	`); err != nil {
		rwDB.Close()
		t.Fatal(err)
	}
	rwDB.Close()

	plots, err := readTurboVeg3SQLiteFile(ctx, dbPath, nil)
	if err != nil {
		t.Fatalf("readTurboVeg3SQLiteFile: %v", err)
	}
	if len(plots) != 1 {
		t.Fatalf("expected 1 plot, got %d", len(plots))
	}
	if plots[0].Header.Latitude != nil || plots[0].Header.Longitude != nil || plots[0].Header.PlotSize != nil {
		t.Fatalf("expected non-finite Latitude/Longitude/PlotSize to be rejected as nil, got lat=%v lon=%v size=%v",
			plots[0].Header.Latitude, plots[0].Header.Longitude, plots[0].Header.PlotSize)
	}

	// Direct populateVP08FromTVPlots check: non-finite Latitude, Longitude, PlotSize must return an error.
	for _, tc := range []struct {
		name string
		hdr  tvPlotHeader
	}{
		{"Latitude NaN", tvPlotHeader{PlotID: 1, PlotNumber: "P1", Latitude: ptrFloat(math.NaN())}},
		{"Longitude Inf", tvPlotHeader{PlotID: 1, PlotNumber: "P1", Longitude: ptrFloat(math.Inf(1))}},
		{"PlotSize -Inf", tvPlotHeader{PlotID: 1, PlotNumber: "P1", PlotSize: ptrFloat(math.Inf(-1))}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stageDB, err := sql.Open("sqlite3", ":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer stageDB.Close()
			if _, err := stageDB.Exec(`
				CREATE TABLE "T_Env" ("PlotNumber" TEXT,"FieldNumber" TEXT,"ProjectID" TEXT,"Date" TEXT,"Latitude" REAL,"Longitude" REAL,"Elevation" INTEGER,"SlopeGradient" REAL,"Aspect" INTEGER,"Zone" TEXT,"SubZone" TEXT,"SiteSeries" TEXT,"MoistureRegime" TEXT,"NutrientRegime" TEXT,"MesoSlopePosition" TEXT,"SurfaceShape" TEXT,"SoilDrainage" TEXT,"HumusForm" TEXT,"SiteSurveyor" TEXT,"Location" TEXT,"SiteNotes" TEXT,"VegNotes" TEXT,"SoilNotes" TEXT);
				CREATE TABLE "T_Admin" ("Plot" TEXT,"PlotType" TEXT,"PlotSize" REAL,"UserSiteUnit" TEXT);
				CREATE TABLE "T_Veg" ("ID" INTEGER,"PlotNumber" TEXT,"Species" TEXT,"Collected" TEXT,"Cover1" REAL,"Height1" REAL,"Cover2" REAL,"Height2" REAL,"Cover3" REAL,"Height3" REAL,"TotalA" REAL,"HeightA" REAL,"Cover4" REAL,"Height4" REAL,"Cover5" REAL,"Height5" REAL,"Cover5a" REAL,"Height5a" REAL,"Cover5b" REAL,"Height5b" REAL,"Cover5c" REAL,"Height5c" REAL,"TotalB" REAL,"HeightB" TEXT,"Cover6" REAL,"Height6" REAL,"Cover7" REAL,"Cover8" REAL,"Cover9" REAL,"Cover10" REAL);
				CREATE TABLE "T_Metadata" ("ID" INTEGER,"ProjectID" TEXT,"ProjectTitle" TEXT,"NumberOfFS882Plots" INTEGER,"VegCoverMethod" TEXT,"Datum" TEXT);
			`); err != nil {
				t.Fatal(err)
			}
			tx, err := stageDB.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback() }()
			if _, _, err := populateVP08FromTVPlots(ctx, tx, "T", []tvImportPlot{{Header: tc.hdr}}); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

type cancelAfterSubstrReader struct {
	data     []byte
	pos      int
	trigger  string
	canceled bool
	cancel   context.CancelFunc
}

func (r *cancelAfterSubstrReader) Read(p []byte) (int, error) {
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}
	// Feed in small chunks so cancellation fires right after the trigger string is consumed.
	chunk := 32
	if len(p) < chunk {
		chunk = len(p)
	}
	rem := len(r.data) - r.pos
	if rem < chunk {
		chunk = rem
	}
	n := copy(p, r.data[r.pos:r.pos+chunk])
	r.pos += n
	if !r.canceled && strings.Contains(string(r.data[:r.pos]), r.trigger) {
		r.canceled = true
		r.cancel()
	}
	return n, nil
}

func TestTurboVegXMLCapsAndPerPlotContextCancellation(t *testing.T) {
	dir := t.TempDir()

	// 1. File-size cap
	t.Run("FileSizeCap", func(t *testing.T) {
		orig := maxTurboVegXMLFileBytes
		maxTurboVegXMLFileBytes = 64
		defer func() { maxTurboVegXMLFileBytes = orig }()

		p := filepath.Join(dir, "oversize.xml")
		body := `<Plot_package><Plots><Plot releve_nr="1"><header_data><standard_record releve_nr="1"/></header_data></Plot></Plots></Plot_package>`
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := parseTurboVegXMLFile(context.Background(), p, nil); err == nil || !strings.Contains(err.Error(), "exceeds maximum allowed") {
			t.Fatalf("expected file size cap error, got %v", err)
		}
	})

	// 2. Element cap
	t.Run("ElementCap", func(t *testing.T) {
		orig := maxTurboVegXMLElements
		maxTurboVegXMLElements = 5
		defer func() { maxTurboVegXMLElements = orig }()

		body := `<Plot_package><Plots><Plot releve_nr="1"><header_data><standard_record releve_nr="1"/><udf_record name="zone" value="CWH"/></header_data></Plot></Plots></Plot_package>`
		dec := xml.NewDecoder(strings.NewReader(body))
		if _, err := streamXMLPlotPackage(context.Background(), dec); err == nil || !strings.Contains(err.Error(), "element count exceeds") {
			t.Fatalf("expected element cap error, got %v", err)
		}
	})

	// 3. Nesting depth cap inside <Plot>
	t.Run("DepthCap", func(t *testing.T) {
		orig := maxTurboVegXMLDepth
		maxTurboVegXMLDepth = 4
		defer func() { maxTurboVegXMLDepth = orig }()

		body := `<Plot_package><Plots><Plot releve_nr="1"><a><b><c><d/></c></b></a></Plot></Plots></Plot_package>`
		dec := xml.NewDecoder(strings.NewReader(body))
		if _, err := streamXMLPlotPackage(context.Background(), dec); err == nil || !strings.Contains(err.Error(), "nesting depth exceeds") {
			t.Fatalf("expected nesting depth cap error, got %v", err)
		}
	})

	// 4. Per-plot ctx.Err() check fires on Plot #2 (not waiting for plot 128).
	t.Run("PerPlotCancel", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		body := `<Plot_package><Plots>` +
			`<Plot releve_nr="1"><header_data><standard_record releve_nr="1"/></header_data></Plot>` +
			`<Plot releve_nr="2"><header_data><standard_record releve_nr="2"/></header_data></Plot>` +
			`<Plot releve_nr="3"><header_data><standard_record releve_nr="3"/></header_data></Plot>` +
			`</Plots></Plot_package>`
		rdr := &cancelAfterSubstrReader{
			data:    []byte(body),
			trigger: `</Plot>`,
			cancel:  cancel,
		}
		dec := xml.NewDecoder(rdr)
		_, err := streamXMLPlotPackage(ctx, dec)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled on per-plot check, got %v", err)
		}
	})
}

func ptrFloat(v float64) *float64 { return &v }
