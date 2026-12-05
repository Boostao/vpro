package integration

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

func fullHeader(plot string) vprocore.FS882Header {
	h := vprocore.FS882Header{PlotNumber: plot}
	v := reflect.ValueOf(&h).Elem()
	for i := 1; i < v.NumField(); i++ {
		field := v.Field(i)
		if field.Kind() != reflect.Pointer {
			continue
		}

		value := reflect.New(field.Type().Elem())
		if value.Elem().Kind() == reflect.Int {
			value.Elem().SetInt(int64(300 + i))
			if v.Type().Field(i).Name == "StartDate" {
				value.Elem().SetInt(2026)
			}
		} else if value.Elem().Kind() == reflect.Float64 {
			value.Elem().SetFloat(float64(300+i) + 0.25)
		} else if value.Elem().Kind() == reflect.Bool {
			value.Elem().SetBool(true)
		} else {
			text := "value-'quoted'-" + v.Type().Field(i).Tag.Get("json")
			if v.Type().Field(i).Name == "Date" {
				text = "2026-09-29"
			}
			switch v.Type().Field(i).Name {
			case "Zone":
				text = "BG"
			case "SubZone":
				text = "xh1"
			case "SiteSeries":
				text = "01"
			case "SitePlotQuality":
				text = "Good"
			case "VegPlotQuality":
				text = "Fair"
			case "SoilPlotQuality":
				text = "Poor"
			case "SiteDisturbance1", "SiteDisturbance2", "SiteDisturbance3":
				text = "manual"
			case "Exposure1", "Exposure2":
				text = "AT"
			case "FSRegionDistrict":
				text = "RCB.DCC"
			case "Ecosection":
				text = "ALR"
			case "SoilClassGroup":
				text = "1234"
			case "SoilClassSubGroup":
				text = "Z9"
			case "SoilDrainage":
				text = "w"
			case "BedrockGeology1", "BedrockGeology2", "BedrockGeology3":
				text = "AB"
			}
			if vprocore.IsParentCodeProperty(v.Type().Field(i).Tag.Get("json")) {
				text = "X"
			}
			if vprocore.IsOrdinaryProperty(v.Type().Field(i).Tag.Get("json")) {
				text = "raw q'X4"
			}
			if v.Type().Field(i).Name == "SnowCoverRegime" {
				text = "S"
			}
			value.Elem().SetString(text)
		}
		field.Set(value)
	}
	return h
}

func TestPlotHeader_StrictCreateUpdate(t *testing.T) {
	t.Parallel()
	service, db := vprotest.HeaderFixture(t)
	h := fullHeader("HDRMODE")
	if err := service.CreatePlot(h); err != nil {
		t.Fatal(err)
	}
	before, err := service.GetPlot(h.PlotNumber)
	if err != nil {
		t.Fatal(err)
	}
	audits := vprotest.AuditCount(t, db, h.PlotNumber)
	replacement := vprocore.FS882Header{PlotNumber: h.PlotNumber}
	if err := service.CreatePlot(replacement); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("duplicate create did not fail: %v", err)
	}
	after, err := service.GetPlot(h.PlotNumber)
	if err != nil || !reflect.DeepEqual(before, after) || vprotest.AuditCount(t, db, h.PlotNumber) != audits {
		t.Fatalf("duplicate create changed existing data or audit: %#v %v", after, err)
	}
	missing := vprocore.FS882Header{PlotNumber: "HDRGONE"}
	if err := service.UpdatePlot(missing); err == nil || !strings.Contains(err.Error(), "no longer exists") {
		t.Fatalf("missing update did not fail: %v", err)
	}
	for _, table := range []string{"Env", "Admin"} {
		key := "PlotNumber"
		if table == "Admin" {
			key = "Plot"
		}
		var count int
		if err := db.QueryRow(`SELECT COUNT(*) FROM Sample_`+table+` WHERE `+key+` = ?`, missing.PlotNumber).Scan(&count); err != nil || count != 0 {
			t.Fatalf("missing update created %s row: %d %v", table, count, err)
		}
	}
}

func TestPlotHeader_NonFiniteCoordinates(t *testing.T) {
	t.Parallel()
	service, db := vprotest.HeaderFixture(t)
	for _, value := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		for _, mapping := range vprocore.HeaderFields {
			field := mapping.Member
			member, _ := reflect.TypeOf(vprocore.FS882Header{}).FieldByName(field)
			if member.Type.Kind() != reflect.Pointer || member.Type.Elem().Kind() != reflect.Float64 {
				continue
			}
			h := vprocore.FS882Header{PlotNumber: "HDRNAN"}
			reflect.ValueOf(&h).Elem().FieldByName(field).Set(reflect.ValueOf(&value))
			if err := service.CreatePlot(h); err == nil || !strings.Contains(err.Error(), "finite") {
				t.Fatalf("%s accepted %v: %v", field, value, err)
			}
		}
	}
	if vprotest.AuditCount(t, db, "HDRNAN") != 0 {
		t.Fatal("invalid coordinates created audit rows")
	}
}

func TestPlotHeader_AllFieldsRoundTripAndAudit(t *testing.T) {
	t.Parallel()
	s, db := vprotest.HeaderFixture(t)
	caps, err := s.GetHeaderCapabilities()
	if err != nil {
		t.Fatal(err)
	}
	typ := reflect.TypeOf(vprocore.FS882Header{})
	if len(caps) != typ.NumField() {
		t.Fatalf("capabilities %d, DTO fields %d", len(caps), typ.NumField())
	}
	for i := 0; i < typ.NumField(); i++ {
		key := typ.Field(i).Tag.Get("json")
		supported, exists := caps[key]
		if !exists || supported != (key != "locked") {
			t.Errorf("capability %s: %v (exists %v)", key, supported, exists)
		}
	}
	h := fullHeader("HDRALL")
	if err := s.SavePlot(h); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetPlot(h.PlotNumber)
	if err != nil || !reflect.DeepEqual(*got, h) {
		t.Fatalf("roundtrip: got %#v, error %v", got, err)
	}
	// Independently assert persisted canonical aliases, not just symmetric
	// Save/Get behavior using the same mapping allowlist.
	wantColumns := map[string]any{
		"ProjectID": *h.ProjectID, "SiteSurveyor": *h.Surveyor, "Date": *h.Date,
		"FieldNumber": *h.FieldNo, "Location": *h.GeneralLocation, "NtsMapSheet": *h.MapSheet,
		"UTMZone": *h.UTMZone, "UTMEasting": *h.Easting, "UTMNorthing": *h.Northing,
		"LocationAccuracy": *h.Accuracy, "PlotRepresenting": *h.PlotRepresenting,
		"SiteSeries": *h.SiteSeries, "TransDistrib": *h.Transition, "MapUnit": *h.MapUnit,
		"MoistureRegime": *h.MoistureRegime, "NutrientRegime": *h.NutrientRegime,
		"SuccessionalStatus": *h.Successional, "StructuralStage": *h.StructuralStage,
		"StandAge": *h.StandAge, "Elevation": *h.Elevation, "SlopeGradient": *h.Slope,
		"Aspect": *h.Aspect, "MesoSlopePosition": *h.MesoSlopePos, "SurfaceShape": *h.SurfaceShape,
		"SurfaceTopographyType": *h.MicrotopType, "SurfaceTopographySize": *h.MicrotopSize,
		"SiteNotes": *h.FieldNotes, "OfficeNotes": *h.OfficeNotes, "StartDate": *h.StartDate,
		"SnowCoverregime": *h.SnowCoverRegime, "ActiveLayerDepth": *h.ActiveLayerDepth,
	}
	for column, want := range wantColumns {
		table := "Sample_Env"
		key := "PlotNumber"
		if column == "OfficeNotes" || column == "StartDate" {
			table, key = "Sample_Admin", "Plot"
		}
		var actual string
		query := `SELECT CAST(` + vprocore.QuoteHeaderIdentifier(column) + ` AS TEXT) FROM ` +
			vprocore.QuoteHeaderIdentifier(table) + ` WHERE ` + vprocore.QuoteHeaderIdentifier(key) + ` = ?`
		number := 0.0
		numeric := true
		switch want := want.(type) {
		case int:
			number = float64(want)
		case float64:
			number = want
		default:
			numeric = false
		}
		if numeric {
			var actualNumber float64
			if err := db.QueryRow(query, h.PlotNumber).Scan(&actualNumber); err != nil {
				t.Fatal(err)
			}
			if actualNumber != number {
				t.Errorf("%s.%s = %v, want %v", table, column, actualNumber, number)
			}
			continue
		}
		if err := db.QueryRow(query, h.PlotNumber).Scan(&actual); err != nil {
			t.Fatal(err)
		}
		if actual != vprocore.HeaderAuditValue(want) {
			t.Errorf("%s.%s = %q, want %v", table, column, actual, want)
		}
	}
	if _, err := db.Exec(`UPDATE Sample_Env SET Temporary = 'not header data' WHERE PlotNumber = ?`, h.PlotNumber); err != nil {
		t.Fatal(err)
	}
	fieldCount := typ.NumField() - 2 // identity and UI-only lock
	const identityAudits = 2         // creation audits Env.PlotNumber + Admin.Plot (UX-ENV-001)
	if count := vprotest.AuditCount(t, db, h.PlotNumber); count != fieldCount+identityAudits {
		t.Fatalf("initial audit count %d, want %d", count, fieldCount+identityAudits)
	}
	entries, err := s.ListAuditEntries(h.PlotNumber)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		identity := (entry.Table == "_Env" && entry.EditField == "PlotNumber") || (entry.Table == "_Admin" && entry.EditField == "Plot")
		if entry.BeforeEdit != nil || entry.AfterEdit == nil || entry.User != "Will MacKenzie" ||
			(identity && *entry.AfterEdit != h.PlotNumber) {
			t.Fatalf("invalid initial audit: %#v", entry)
		}
	}
	if err := s.SavePlot(*got); err != nil {
		t.Fatal(err)
	}
	if count := vprotest.AuditCount(t, db, h.PlotNumber); count != fieldCount+identityAudits {
		t.Fatalf("unchanged save audited: %d", count)
	}
	var unmanaged string
	if err := db.QueryRow(`SELECT Temporary FROM Sample_Env WHERE PlotNumber = ?`, h.PlotNumber).Scan(&unmanaged); err != nil || unmanaged != "not header data" {
		t.Fatalf("unmanaged column changed: %q %v", unmanaged, err)
	}
	// Update every supported string/number, including Admin fields.
	updated := fullHeader(h.PlotNumber)
	v := reflect.ValueOf(&updated).Elem()
	for i := 1; i < v.NumField(); i++ {
		f := v.Field(i)
		if f.Kind() != reflect.Pointer {
			continue
		}
		if f.Elem().Kind() == reflect.Int {
			f.Elem().SetInt(f.Elem().Int() + 1)
		} else if f.Elem().Kind() == reflect.Float64 {
			f.Elem().SetFloat(f.Elem().Float() + 0.125)
		} else if f.Elem().Kind() == reflect.Bool {
			f.Elem().SetBool(!f.Elem().Bool())
		} else {
			f.Elem().SetString(f.Elem().String() + "-updated")
			switch v.Type().Field(i).Name {
			case "Zone":
				f.Elem().SetString("CWH")
			case "SubZone":
				f.Elem().SetString("vh2")
			case "SiteSeries":
				f.Elem().SetString("Wm05")
			case "SiteDisturbance1", "SiteDisturbance2", "SiteDisturbance3":
				f.Elem().SetString("changed")
			case "Exposure1", "Exposure2":
				f.Elem().SetString("NA")
			case "FSRegionDistrict":
				f.Elem().SetString("RCB.DMH")
			case "Ecosection":
				f.Elem().SetString("BAU")
			case "SoilClassGroup":
				f.Elem().SetString("5678")
			case "SoilClassSubGroup":
				f.Elem().SetString("Q2")
			case "SoilDrainage":
				f.Elem().SetString("p")
			case "BedrockGeology1", "BedrockGeology2", "BedrockGeology3":
				f.Elem().SetString("aB")
			case "SnowCoverRegime":
				f.Elem().SetString("Z")
			}
			if vprocore.IsParentCodeProperty(v.Type().Field(i).Tag.Get("json")) {
				f.Elem().SetString("x")
			}
		}
	}
	if err := s.SavePlot(updated); err != nil {
		t.Fatal(err)
	}
	got, err = s.GetPlot(h.PlotNumber)
	if err != nil || !reflect.DeepEqual(*got, updated) {
		t.Fatalf("updated roundtrip: %#v, %v", got, err)
	}
	if count := vprotest.AuditCount(t, db, h.PlotNumber); count != 2*fieldCount+identityAudits {
		t.Fatalf("update audit count: %d", count)
	}
	beforeClear := vprotest.SubstrateSnapshot(t, db)
	if err := s.SavePlot(vprocore.FS882Header{PlotNumber: h.PlotNumber}); err == nil || !strings.Contains(err.Error(), "select No explicitly") {
		t.Fatalf("mixed clear accepted new Species NULL: %v", err)
	}
	vprotest.AssertSubstrateSnapshot(t, db, beforeClear)
	clearedHeader := vprocore.FS882Header{PlotNumber: h.PlotNumber, SpeciesListComplete: boolPointer(false)}
	if err := s.SavePlot(clearedHeader); err != nil {
		t.Fatal(err)
	}
	got, err = s.GetPlot(h.PlotNumber)
	if err != nil || !reflect.DeepEqual(*got, clearedHeader) {
		t.Fatalf("clear roundtrip: %#v, %v", got, err)
	}
	var cleared int
	if err := db.QueryRow(`SELECT COUNT(*) FROM Sample_Audit WHERE PlotNumber = ? AND BeforeEdit IS NOT NULL AND AfterEdit IS NULL`, h.PlotNumber).Scan(&cleared); err != nil {
		t.Fatal(err)
	}
	if cleared != fieldCount-1 || vprotest.AuditCount(t, db, h.PlotNumber) != 3*fieldCount-1+identityAudits {
		t.Fatalf("clear-to-null audit count: %d", cleared)
	}
}

func TestPlotHeader_AuditStrengths(t *testing.T) {
	t.Parallel()
	for strength := 0; strength <= 3; strength++ {
		t.Run(string(rune('0'+strength)), func(t *testing.T) {
			t.Parallel()
			s, db := vprotest.HeaderFixture(t)
			if err := s.SetAuditStrength(strength); err != nil {
				t.Fatal(err)
			}
			h := vprocore.FS882Header{PlotNumber: "HDRSTR"}
			if err := s.SavePlot(h); err != nil {
				t.Fatal(err)
			}
			vprotest.DeleteCreationIdentityAudits(t, db, h.PlotNumber)
			n := 0
			text := "" // non-null zero and empty text are values, not SQL NULL
			h.Elevation, h.OfficeNotes = &n, &text
			if err := s.SavePlot(h); err != nil {
				t.Fatal(err)
			}
			want := 0
			if strength >= 2 {
				want += 2
			}
			if count := vprotest.AuditCount(t, db, h.PlotNumber); count != want {
				t.Fatalf("NULL->value audit count %d, want %d", count, want)
			}
			nextN, nextText := 12, "office"
			h.Elevation, h.OfficeNotes = &nextN, &nextText
			if err := s.SavePlot(h); err != nil {
				t.Fatal(err)
			}
			if strength >= 1 {
				want += 2
			}
			if count := vprotest.AuditCount(t, db, h.PlotNumber); count != want {
				t.Fatalf("value->value audit count %d, want %d", count, want)
			}
			h.Elevation, h.OfficeNotes = nil, nil
			if err := s.SavePlot(h); err != nil {
				t.Fatal(err)
			}
			if strength == 3 {
				want += 2
			}
			if count := vprotest.AuditCount(t, db, h.PlotNumber); count != want {
				t.Fatalf("value->NULL audit count %d, want %d", count, want)
			}
		})
	}
}

func TestPlotHeader_UnsupportedSchemaAndValues(t *testing.T) {
	t.Parallel()
	s, db := vprotest.HeaderFixture(t)
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type = 'view'`)
	if err != nil {
		t.Fatal(err)
	}
	var views []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		views = append(views, name)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		t.Fatal(err)
	}
	for _, view := range views {
		if _, err := db.Exec(`DROP VIEW ` + vprocore.QuoteHeaderIdentifier(view)); err != nil {
			t.Fatal(err)
		}
	}
	// English-looking aliases and lock columns are NOT evidence-backed mappings.
	if _, err := db.Exec(`DROP TABLE Sample_Env; DROP TABLE Sample_Admin;
		CREATE TABLE Sample_Env (PlotNumber TEXT PRIMARY KEY, Elevation INTEGER, MapSheet TEXT, Locked INTEGER, UserSiteUnit TEXT);
		CREATE TABLE Sample_Admin (Plot TEXT UNIQUE, StartDate INTEGER, SoilNotes TEXT, SpeciesListComplete BOOLEAN)`); err != nil {
		t.Fatal(err)
	}
	caps, err := s.GetHeaderCapabilities()
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range vprocore.HeaderFields {
		want := field.Property == "plotNumber" || field.Property == "elevation" || field.Property == "startDate"
		if caps[field.Property] != want {
			t.Errorf("%s capability %v, want %v", field.Property, caps[field.Property], want)
		}
		if want {
			continue
		}
		h := vprocore.FS882Header{PlotNumber: "HDRUNS"}
		f := reflect.ValueOf(&h).Elem().FieldByName(field.Member)
		f.Set(reflect.ValueOf(fullHeader(h.PlotNumber)).FieldByName(field.Member))
		if field.Property == "locked" {
			f.SetBool(true)
		}
		if err := s.SavePlot(h); err == nil || !strings.Contains(err.Error(), field.Property) {
			t.Errorf("nondefault unsupported %s: %v", field.Property, err)
		}
		if count := vprotest.AuditCount(t, db, h.PlotNumber); count != 0 {
			t.Fatal("rejected input left audit writes")
		}
	}
	h := vprocore.FS882Header{PlotNumber: "HDRUNS"}
	empty, zero := "", 0
	zeroFloat := 0.0
	for _, unsupported := range []vprocore.FS882Header{
		{PlotNumber: h.PlotNumber, MapSheet: &empty},
		{PlotNumber: h.PlotNumber, Accuracy: &zero},
		{PlotNumber: h.PlotNumber, Easting: &zeroFloat},
		{PlotNumber: h.PlotNumber, Northing: &zeroFloat},
		{PlotNumber: h.PlotNumber, Slope: &zeroFloat},
		{PlotNumber: h.PlotNumber, SpeciesListComplete: boolPointer(false)},
		{PlotNumber: h.PlotNumber, UpdatedFromCards: boolPointer(false)},
	} {
		if err := s.SavePlot(unsupported); err == nil {
			t.Fatalf("explicit unsupported zero/empty value was silently discarded: %#v", unsupported)
		}
	}
	if err := s.SavePlot(h); err != nil {
		t.Fatalf("unsupported nil/default values: %v", err)
	}
	got, err := s.GetPlot(h.PlotNumber)
	if err != nil || !reflect.DeepEqual(*got, vprocore.FS882Header{PlotNumber: h.PlotNumber}) {
		t.Fatalf("unsupported values must remain nil/default: %#v %v", got, err)
	}
	if _, err := db.Exec(`ALTER TABLE Sample_Admin RENAME COLUMN Plot TO UnknownIdentity`); err != nil {
		t.Fatal(err)
	}
	caps, err = s.GetHeaderCapabilities()
	if err != nil || caps["plotNumber"] {
		t.Fatalf("missing identity capability: %#v %v", caps, err)
	}
	if err := s.SavePlot(vprocore.FS882Header{PlotNumber: "HDRBAD"}); err == nil {
		t.Fatal("save allowed without verified Admin identity")
	}
	if _, err := s.GetPlot("HDRUNS"); err == nil {
		t.Fatal("read allowed without verified Admin identity")
	}
}

func TestPlotHeader_Rollback(t *testing.T) {
	t.Parallel()
	for _, failure := range []string{"collision", "missing-admin", "admin-insert", "admin-update", "audit-insert"} {
		t.Run(failure, func(t *testing.T) {
			t.Parallel()
			s, db := vprotest.HeaderFixture(t)
			h := fullHeader("HDRFAIL")
			if failure == "admin-update" {
				if err := s.SavePlot(h); err != nil {
					t.Fatal(err)
				}

				if _, err := db.Exec(`CREATE TRIGGER fail_admin BEFORE UPDATE ON Sample_Admin BEGIN SELECT RAISE(ABORT, 'admin update failure'); END`); err != nil {
					t.Fatal(err)
				}
				h.GeneralLocation = nil
			} else {
				query := ""
				switch failure {
				case "collision":
					query = `PRAGMA foreign_keys=OFF; INSERT INTO Sample_Admin (Plot,OfficeNotes) VALUES ('HDRFAIL','existing'); PRAGMA foreign_keys=ON`
				case "missing-admin":
					query = `INSERT INTO Sample_Env (PlotNumber,Location) VALUES ('HDRFAIL','existing')`
				case "admin-insert":
					query = `CREATE TRIGGER fail_admin BEFORE INSERT ON Sample_Admin BEGIN SELECT RAISE(ABORT, 'admin insert failure'); END`
				case "audit-insert":
					query = `CREATE TRIGGER fail_audit BEFORE INSERT ON Sample_Audit BEGIN SELECT RAISE(ABORT, 'audit insert failure'); END`
				}
				if _, err := db.Exec(query); err != nil {
					t.Fatal(err)
				}
			}
			beforeAudit := vprotest.AuditCount(t, db, h.PlotNumber)
			if err := s.SavePlot(h); err == nil {
				t.Fatal("expected failure")
			}
			var envCount, adminCount int
			if err := db.QueryRow(`SELECT COUNT(*) FROM Sample_Env WHERE PlotNumber = ?`, h.PlotNumber).Scan(&envCount); err != nil {
				t.Fatal(err)
			}
			if err := db.QueryRow(`SELECT COUNT(*) FROM Sample_Admin WHERE Plot = ?`, h.PlotNumber).Scan(&adminCount); err != nil {
				t.Fatal(err)
			}
			wantEnv, wantAdmin := 0, 0
			switch failure {
			case "collision":
				wantAdmin = 1
			case "missing-admin":
				wantEnv = 1
			case "admin-update":
				wantEnv, wantAdmin = 1, 1
				got, err := s.GetPlot(h.PlotNumber)
				if err != nil || !reflect.DeepEqual(*got, fullHeader(h.PlotNumber)) {
					t.Fatalf("partial header persisted: %#v %v", got, err)
				}
			}
			if envCount != wantEnv || adminCount != wantAdmin || vprotest.AuditCount(t, db, h.PlotNumber) != beforeAudit {
				t.Fatalf("partial save: Env %d Admin %d", envCount, adminCount)
			}
		})
	}
}
