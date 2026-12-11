package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

func TestVegetationSpeciesCanonicalContextUsesReadonlyFamilyNotProjectWriter(t *testing.T) {
	t.Parallel()
	service, state := vprotest.ContextServiceFixture(t)
	options, err := service.ListVegetationSpecies(context.Background(), state.ContextID, "SubVegAXL_BC")
	if err != nil || len(options) == 0 || options[0].Code == nil {
		t.Fatal("canonical source list unavailable:", err)
	}
	files := map[string][]byte{}
	for _, path := range service.Projects.Sqlite.Attachments {
		if path == state.ProjectPath {
			continue
		}
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		files[path] = content
	}
	if err := service.CreatePlot(state.ContextID, vprocore.FS882Header{PlotNumber: "SPEC001"}); err != nil {
		t.Fatal(err)
	}
	service.Plots.SetAuditStrength(3)
	db, _, release, err := service.Plots.GetActiveDB()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if _, err := db.Exec(`INSERT INTO Sample_Veg(PlotNumber,Species,ID,Cover1) VALUES ('SPEC001','RAW',-123,0)`); err != nil {
		t.Fatal(err)
	}
	before := vprotest.SubstrateSnapshot(t, db)
	audits := vprotest.AuditCount(t, db, "SPEC001")
	if err := service.UpdateVegetationSpecies(state.ContextID, "SPEC001", []vprocore.VegetationSpeciesUpdate{
		{ID: -123, Form: "SubVegAXL_BC", Expected: "RAW", Value: *options[0].Code},
	}); err != nil {
		t.Fatal("writer must validate against the owned canonical family:", err)
	}
	var stored string
	if err := db.QueryRow(`SELECT Species FROM Sample_Veg WHERE ID=-123`).Scan(&stored); err != nil || stored != *options[0].Code {
		t.Fatal("exact selected source code differs:", stored, err)
	}
	if vprotest.AuditCount(t, db, "SPEC001") != audits+1 {
		t.Fatal("species selection audit differs")
	}
	after := vprotest.SubstrateSnapshot(t, db)
	for table, rows := range before {
		if table != "Veg" && table != "Audit" && rows != after[table] {
			t.Fatal("canonical selection changed unrelated project table:", table)
		}
	}
	for path, content := range files {
		current, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(current, content) {
			t.Fatal("selection changed reference/support bytes:", path, err)
		}
	}
}

func TestVegetationSpeciesExplicitRawTransport(t *testing.T) {
	t.Parallel()
	for _, payload := range []string{
		`{}`, `{"id":0,"form":"SubVegAXL_BC","value":"A"}`,
		`{"id":null,"form":"SubVegAXL_BC","expected":"RAW","value":"A"}`,
		`{"id":0,"form":"SubVegAXL_BC","expected":null,"value":"A"}`,
		`{"id":0,"form":null,"expected":"RAW","value":"A"}`,
		`{"id":0,"form":"SubVegAXL_BC","expected":"RAW","value":null}`,
		`{"id":0.5,"form":"SubVegAXL_BC","expected":"RAW","value":"A"}`,
		`{"id":0,"form":"SubVegAXL_BC","expected":"\ud800","value":"A"}`,
		`{"id":0,"form":"SubVegAXL_BC","expected":"RAW","value":"A","VALUE":"\udfff"}`,
	} {
		if err := json.Unmarshal([]byte(payload), &vprocore.VegetationSpeciesUpdate{}); err == nil {
			t.Fatal("invalid species draft accepted:", payload)
		}
	}
	var update vprocore.VegetationSpeciesUpdate
	if err := json.Unmarshal([]byte(`{"id":0,"form":"SubVegAXL_BC","expected":"","value":"  RAW' "}`), &update); err != nil ||
		update.ID != 0 || update.Expected != "" || update.Value != "  RAW' " {
		t.Fatal("explicit zero, empty history or literal text lost:", update, err)
	}
}

func TestVegetationSpeciesAtomicMembershipSourceRowsAndHistoricalOmission(t *testing.T) {
	t.Parallel()
	s, db := vprotest.ChildFixture(t)
	s.SetAuditStrength(3)
	if _, err := db.Exec(`CREATE TABLE USysAllSpecs(Code TEXT,ScientificName TEXT,Lifeform INTEGER,EnglishName TEXT,Codetype TEXT);
		CREATE TABLE USysUserSpp(Code TEXT,ScientificName TEXT,Lifeform INTEGER,EnglishName TEXT,Codetype TEXT);
		INSERT INTO USysAllSpecs VALUES
		('A','A-name',3,NULL,'u'),('A','duplicate',3,'','U'),
		('C',NULL,12,NULL,'X'),('D',NULL,9,NULL,'U'),('SKIP',NULL,3,NULL,'s');
		INSERT INTO USysUserSpp VALUES ('USER',NULL,4,NULL,'U');
		INSERT INTO Sample_Veg(PlotNumber,Species,ID,Cover1,Cover6,Cover7) VALUES
		('CHILD1','RAW',0,0,0,0),('CHILD1','RAW',-9,0,0,0);
		INSERT INTO Sample_Veg(PlotNumber,Species,ID,Height1) VALUES ('CHILD1','RAW',-10,0)`); err != nil {
		t.Fatal(err)
	}

	t.Run("explicit source decisions and atomic retry", func(t *testing.T) {
		s, db := vprotest.ChildFixture(t)
		s.SetAuditStrength(3)
		text := func(value string) *string { return &value }
		if _, err := db.Exec(`CREATE TABLE USysAllSpecs(Code TEXT,ScientificName TEXT,Lifeform INTEGER,EnglishName TEXT,Codetype TEXT,OldCode TEXT);
			CREATE TABLE USysUserSpp(Code TEXT,ScientificName TEXT,Lifeform INTEGER,EnglishName TEXT,Codetype TEXT);
			INSERT INTO USysAllSpecs VALUES
			('new_a',NULL,99,NULL,'S','olddup'),('NEW_B','other',3,'','U','olddup'),
			(NULL,NULL,NULL,NULL,NULL,'NULLONLY'),('ÉLI',NULL,1,NULL,'U',NULL);
			INSERT INTO USysUserSpp VALUES ('Personal',NULL,99,'','S'),('olddup',NULL,1,NULL,'U');
			INSERT INTO Sample_Veg(PlotNumber,Species,ID,Cover1,Cover6,Cover7) VALUES
			('CHILD1','RAW',0,0,0,0),('CHILD1','RAW',-9,0,0,0),('CHILD1','RAW',-10,0,0,0)`); err != nil {
			t.Fatal(err)
		}
		replace := vprocore.VegetationSpeciesUpdate{ID: 0, Form: "SubVegAXL_BC", Expected: "RAW", Value: "NEW_A", Decision: "replace", Entered: text("OLDdup"), Selected: text("new_a")}
		keep := vprocore.VegetationSpeciesUpdate{ID: -9, Form: "SubVegCXL", Expected: "RAW", Value: "OLDDUP", Decision: "keep", Entered: text("olddup")}
		user := vprocore.VegetationSpeciesUpdate{ID: -10, Form: "SubVegDXL", Expected: "RAW", Value: "PERSONAL", Decision: "user", Entered: text("personal"), Selected: text("Personal")}
		before := vprotest.SubstrateSnapshot(t, db)
		for _, update := range []vprocore.VegetationSpeciesUpdate{
			{ID: 0, Form: replace.Form, Expected: "RAW", Value: "NEW_A", Entered: text("olddup")},
			{ID: 0, Form: replace.Form, Expected: "RAW", Value: "NEW_A", Decision: "automatic", Entered: text("olddup")},
			{ID: 0, Form: replace.Form, Expected: "RAW", Value: "NEW_A", Decision: "replace", Selected: text("new_a")},
			{ID: 0, Form: replace.Form, Expected: "RAW", Value: "new_a", Decision: "replace", Entered: text("olddup"), Selected: text("new_a")},
			{ID: 0, Form: replace.Form, Expected: "RAW", Value: "NEW_A", Decision: "replace", Entered: text("olddup"), Selected: text("NEW_A")},
			{ID: 0, Form: replace.Form, Expected: "RAW", Value: "PERSONAL", Decision: "replace", Entered: text("olddup"), Selected: text("Personal")},
			{ID: 0, Form: replace.Form, Expected: "RAW", Value: "OLDDUP", Decision: "keep", Entered: text("olddup"), Selected: text("new_a")},
			{ID: 0, Form: replace.Form, Expected: "RAW", Value: "UNKNOWN", Decision: "keep", Entered: text("unknown")},
			{ID: 0, Form: replace.Form, Expected: "RAW", Value: "NULLONLY", Decision: "keep", Entered: text("NULLONLY")},
			{ID: 0, Form: replace.Form, Expected: "RAW", Value: "OLDDUP", Decision: "user", Entered: text("olddup"), Selected: text("olddup")},
			{ID: 0, Form: replace.Form, Expected: "RAW", Value: "PERSONAL", Decision: "user", Entered: text("wrong"), Selected: text("Personal")},
			{ID: 0, Form: replace.Form, Expected: "RAW", Value: "ÉLI", Decision: "replace", Entered: text("olddup"), Selected: text("ÉLI")},
			{ID: 0, Form: replace.Form, Expected: "RAW", Value: "NEW_A", Decision: "replace", Entered: text("é"), Selected: text("new_a")},
			{ID: 0, Form: replace.Form, Expected: "RAW", Value: "NEW_A", Decision: "replace", Entered: text(" olddup "), Selected: text("new_a")},
			{ID: 0, Form: replace.Form, Expected: "RAW", Value: "NEW_A", Decision: "replace", Entered: text(string([]byte{0xff})), Selected: text("new_a")},
		} {
			if err := s.UpdateVegetationSpecies("CHILD1", []vprocore.VegetationSpeciesUpdate{update}); err == nil {
				t.Fatal("unavailable or altered source decision accepted:", update)
			}
			vprotest.AssertSubstrateSnapshot(t, db, before)
		}
		updates := []vprocore.VegetationSpeciesUpdate{replace, keep, user}
		if _, err := db.Exec(`CREATE TRIGGER fail_species_decision BEFORE INSERT ON Sample_Audit WHEN NEW.ID=-9
			BEGIN SELECT RAISE(ABORT,'injected decision audit failure'); END`); err != nil {
			t.Fatal(err)
		}
		if err := s.UpdateVegetationSpecies("CHILD1", updates); err == nil {
			t.Fatal("partially committed decisions")
		}
		vprotest.AssertSubstrateSnapshot(t, db, before)
		if _, err := db.Exec(`DROP TRIGGER fail_species_decision`); err != nil {
			t.Fatal(err)
		}
		if err := s.UpdateVegetationSpecies("CHILD1", updates); err != nil {
			t.Fatal("source replacement, keep and out-of-layer personal code rejected:", err)
		}
		if vprotest.AuditCount(t, db, "CHILD1") != 3 {
			t.Fatal("decision audit count differs")
		}
		before = vprotest.SubstrateSnapshot(t, db)
		if err := s.UpdateVegetationSpecies("CHILD1", updates); err == nil {
			t.Fatal("stale decision accepted")
		}
		vprotest.AssertSubstrateSnapshot(t, db, before)
		replace.Expected, replace.Value, replace.Selected = "NEW_A", "NEW_B", text("NEW_B")
		if _, err := db.Exec(`DELETE FROM USysAllSpecs WHERE Code='NEW_B'`); err != nil {
			t.Fatal(err)
		}
		if err := s.UpdateVegetationSpecies("CHILD1", []vprocore.VegetationSpeciesUpdate{replace}); err == nil {
			t.Fatal("replacement changed after review was accepted")
		}
		vprotest.AssertSubstrateSnapshot(t, db, before)
		if err := s.UpdateVegetationSpecies("CHILD1", []vprocore.VegetationSpeciesUpdate{
			{ID: 0, Form: "SubVegAXL_BC", Expected: "NEW_A", Value: "ÉLI"},
		}); err != nil {
			t.Fatal("literal non-ASCII list selection must not require event case conversion:", err)
		}
		for _, property := range []string{"entered", "selected"} {
			payload := `{"id":0,"form":"SubVegAXL_BC","expected":"RAW","value":"NEW_A","decision":"replace","` + property + `":"\ud800"}`
			if err := json.Unmarshal([]byte(payload), &vprocore.VegetationSpeciesUpdate{}); err == nil {
				t.Fatal("raw decision Unicode repaired:", payload)
			}
		}
	})
	before := vprotest.SubstrateSnapshot(t, db)
	for _, form := range []string{"SubVegAXL_BC", "SubVegAhtXL", "SubVegCXL", "SubVegChtXL", "SubVegDXL"} {
		code := "A"
		if strings.Contains(form, "VegC") {
			code = "C"
		} else if strings.Contains(form, "VegD") {
			code = "D"
		}
		if err := s.UpdateVegetationSpecies("CHILD1", []vprocore.VegetationSpeciesUpdate{{ID: 0, Form: form, Expected: "RAW", Value: code}}); err != nil {
			t.Fatal(form, err)
		}
		if _, err := db.Exec(`UPDATE Sample_Veg SET Species='RAW' WHERE ID=0; DELETE FROM Sample_Audit WHERE PlotNumber='CHILD1'`); err != nil {
			t.Fatal(err)
		}
	}
	for _, batch := range [][]vprocore.VegetationSpeciesUpdate{
		nil,
		{{ID: 0, Form: "SubVegA", Expected: "RAW", Value: "A"}},
		{{ID: 0, Form: "SubVegAXL_BC", Expected: "RAW", Value: " A"}},
		{{ID: 0, Form: "SubVegAXL_BC", Expected: "RAW", Value: "A "}},
		{{ID: 0, Form: "SubVegAXL_BC", Expected: "RAW", Value: ""}},
		{{ID: 0, Form: "SubVegAXL_BC", Expected: "RAW", Value: "   "}},
		{{ID: 0, Form: "SubVegAXL_BC", Expected: "RAW", Value: "123456789"}},
		{{ID: 0, Form: "SubVegAXL_BC", Expected: "RAW", Value: "1234567\U0001F600"}},
		{{ID: 0, Form: "SubVegAXL_BC", Expected: "RAW", Value: "A\x00B"}},
		{{ID: 0, Form: "SubVegAXL_BC", Expected: "RAW", Value: string([]byte{0xff})}},
		{{ID: 0, Form: "SubVegAXL_BC", Expected: "stale", Value: "A"}},
		{{ID: -10, Form: "SubVegAXL_BC", Expected: "RAW", Value: "A"}},
		{{ID: -10, Form: "SubVegChtXL", Expected: "RAW", Value: "C"}},
		{{ID: math.MaxInt32 + 1, Form: "SubVegAXL_BC", Expected: "RAW", Value: "A"}},
		{{ID: 0, Form: "SubVegAXL_BC", Expected: "RAW", Value: "A"}, {ID: 0, Form: "SubVegAXL_BC", Expected: "RAW", Value: "USER"}},
	} {
		if err := s.UpdateVegetationSpecies("CHILD1", batch); err == nil {
			t.Fatal("invalid source selection accepted:", batch)
		}
		vprotest.AssertSubstrateSnapshot(t, db, before)
	}
	updates := []vprocore.VegetationSpeciesUpdate{
		{ID: 0, Form: "SubVegAXL_BC", Expected: "RAW", Value: "A"},
		{ID: -9, Form: "SubVegAXL_BC", Expected: "RAW", Value: "USER"},
		{ID: -10, Form: "SubVegAhtXL", Expected: "RAW", Value: "A"},
	}
	if err := s.UpdateVegetationSpecies("CHILD2", updates); err == nil {
		t.Fatal("foreign plot accepted")
	}
	vprotest.AssertSubstrateSnapshot(t, db, before)
	if _, err := db.Exec(`CREATE TRIGGER fail_species BEFORE INSERT ON Sample_Audit
		WHEN NEW.ID=-9 BEGIN SELECT RAISE(ABORT,'injected species audit failure'); END`); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateVegetationSpecies("CHILD1", updates); err == nil {
		t.Fatal("partial species save accepted")
	}
	vprotest.AssertSubstrateSnapshot(t, db, before)
	if _, err := db.Exec(`DROP TRIGGER fail_species`); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateVegetationSpecies("CHILD1", updates); err != nil {
		t.Fatal("retry:", err)
	}
	if vprotest.AuditCount(t, db, "CHILD1") != 3 {
		t.Fatal("species audit count differs")
	}
	if _, err := db.Exec(`UPDATE Sample_Veg SET Species='historical invalid' WHERE ID=0;
		CREATE TRIGGER preserve_species BEFORE UPDATE OF Species ON Sample_Veg WHEN OLD.ID=0
		BEGIN SELECT RAISE(ABORT,'historical assignment must be omitted'); END;
		DROP TABLE USysUserSpp`); err != nil {
		t.Fatal(err)
	}
	before = vprotest.SubstrateSnapshot(t, db)
	if err := s.UpdateVegetationSpecies("CHILD1", []vprocore.VegetationSpeciesUpdate{
		{ID: 0, Form: "SubVegAXL_BC", Expected: "historical invalid", Value: "historical invalid"},
	}); err != nil {
		t.Fatal("unchanged historical species should not need a reference assignment:", err)
	}
	vprotest.AssertSubstrateSnapshot(t, db, before)
	if _, err := db.Exec(`ALTER TABLE USysAllSpecs ADD COLUMN OldCode TEXT`); err != nil {
		t.Fatal(err)
	}
	userEntered, userSelected := "user", "USER"
	if err := s.UpdateVegetationSpecies("CHILD1", []vprocore.VegetationSpeciesUpdate{
		{ID: -9, Form: "SubVegAXL_BC", Expected: "USER", Value: "USER", Decision: "user", Entered: &userEntered, Selected: &userSelected},
	}); err != nil {
		t.Fatal("unchanged species decision should be a clean noop:", err)
	}
	otherEntered, otherSelected := "other", "OTHER"
	if err := s.UpdateVegetationSpecies("CHILD1", []vprocore.VegetationSpeciesUpdate{
		{ID: -9, Form: "SubVegAXL_BC", Expected: "USER", Value: "OTHER", Decision: "user", Entered: &otherEntered, Selected: &otherSelected},
	}); err == nil || !strings.Contains(err.Error(), "references unavailable") {
		t.Fatal("explicit user decision reference failure was not explicit:", err)
	}
	vprotest.AssertSubstrateSnapshot(t, db, before)
}

func TestVegetationSpeciesCustomCrossLifeformSynonymAndLengthBounds(t *testing.T) {
	t.Parallel()
	service, state := vprotest.ContextServiceFixture(t)
	if err := service.CreatePlot(state.ContextID, vprocore.FS882Header{PlotNumber: "CUSTSP1"}); err != nil {
		t.Fatal(err)
	}
	service.Plots.SetAuditStrength(3)

	herbOptions, err := service.ListVegetationSpecies(context.Background(), state.ContextID, "SubVegCXL")
	if err != nil || len(herbOptions) == 0 || herbOptions[0].Code == nil {
		t.Fatal("herb reference options unavailable:", err)
	}
	crossLifeformCode := *herbOptions[0].Code

	// (a) CreateSourceVegetation accepts custom, cross-lifeform, and Codetype='S' synonym codes.
	cover := 12.5
	for _, code := range []string{"MYSP01", crossLifeformCode, "ARTHDIF", "123456\U0001F600"} {
		id, err := service.CreateSourceVegetation(state.ContextID, "CUSTSP1", vprocore.VegetationCreationRequest{
			Form:    "SubVegAXL_BC",
			Species: code,
			Values:  map[string]*float64{"cover1": &cover},
		})
		if err != nil || id <= 0 {
			t.Fatalf("CreateSourceVegetation rejected intentional species code %q: id=%d err=%v", code, id, err)
		}
	}

	// UpdateVegetationSpecies accepts custom, cross-lifeform, and synonym codes on existing rows.
	records, err := service.ListVegRecords(context.Background(), state.ContextID, "CUSTSP1")
	if err != nil || len(records) != 4 {
		t.Fatalf("unexpected created veg count: len=%d err=%v", len(records), err)
	}
	firstID := int(records[0].ID)
	current := records[0].Species
	for _, next := range []string{"NEWSPP", "AVENFLE", crossLifeformCode, "SP 1", "mysp02"} {
		if err := service.UpdateVegetationSpecies(state.ContextID, "CUSTSP1", []vprocore.VegetationSpeciesUpdate{
			{ID: firstID, Form: "SubVegAXL_BC", Expected: current, Value: next},
		}); err != nil {
			t.Fatalf("UpdateVegetationSpecies rejected intentional species code %q: %v", next, err)
		}
		current = next
	}

	// (b) Over-length (> 8 UTF-16 units), blank/whitespace, leading/trailing whitespace, NUL, and malformed UTF-8 remain strictly rejected.
	db, _, release, err := service.Plots.GetActiveDB()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	before := vprotest.SubstrateSnapshot(t, db)
	for _, bad := range []string{"", " ", "   ", " MYSP", "MYSP ", "123456789", "1234567\U0001F600", "A\x00B", string([]byte{0xff})} {
		if err := service.UpdateVegetationSpecies(state.ContextID, "CUSTSP1", []vprocore.VegetationSpeciesUpdate{
			{ID: firstID, Form: "SubVegAXL_BC", Expected: current, Value: bad},
		}); err == nil {
			t.Fatalf("UpdateVegetationSpecies accepted invalid species code %q", bad)
		}
		if id, err := service.CreateSourceVegetation(state.ContextID, "CUSTSP1", vprocore.VegetationCreationRequest{
			Form:    "SubVegAXL_BC",
			Species: bad,
			Values:  map[string]*float64{"cover1": &cover},
		}); err == nil || id != 0 {
			t.Fatalf("CreateSourceVegetation accepted invalid species code %q: id=%d", bad, id)
		}
		vprotest.AssertSubstrateSnapshot(t, db, before)
	}

	// (c) VP08 cover float32 narrowing invariant remains enforced on custom species creation.
	passCover := 99.999996
	if id, err := service.CreateSourceVegetation(state.ContextID, "CUSTSP1", vprocore.VegetationCreationRequest{
		Form:    "SubVegAXL_BC",
		Species: "CUSTOM96",
		Values:  map[string]*float64{"cover1": &passCover},
	}); err != nil || id <= 0 {
		t.Fatalf("cover 99.999996 should pass float32 narrowing: id=%d err=%v", id, err)
	}
	before = vprotest.SubstrateSnapshot(t, db)
	rejectCover := 99.999999
	if id, err := service.CreateSourceVegetation(state.ContextID, "CUSTSP1", vprocore.VegetationCreationRequest{
		Form:    "SubVegAXL_BC",
		Species: "CUSTOM99",
		Values:  map[string]*float64{"cover1": &rejectCover},
	}); err == nil || id != 0 {
		t.Fatalf("cover 99.999999 should fail float32 narrowing: id=%d err=%v", id, err)
	}
	vprotest.AssertSubstrateSnapshot(t, db, before)
}
