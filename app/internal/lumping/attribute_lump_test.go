package lumping_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/boostao/vpro/app/internal/lumping"
	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

func TestAttributeLumpWetlandIndAquaticsAndDeduplication(t *testing.T) {
	service, state := vprotest.ContextServiceFixture(t)
	ctx := context.Background()

	// 1. List allowlisted species attribute fields from real VLists.db
	fields, err := lumping.ListSpeciesAttributeFields(service, ctx, state.ContextID)
	if err != nil {
		t.Fatalf("ListSpeciesAttributeFields failed: %v", err)
	}
	if len(fields) < 15 {
		t.Fatalf("expected curated species attribute fields (16+ incl. Wetland_Ind, Est_ASMR, Climate, Lifeform), got %d", len(fields))
	}
	hasWetland, hasSCR := false, false
	for _, f := range fields {
		if f.Field == "Wetland_Ind" {
			hasWetland = true
			if f.DistinctValues != 4 || f.PopulatedCount < 1000 {
				t.Fatalf("unexpected Wetland_Ind stats: %+v", f)
			}
		}
		if strings.EqualFold(f.Field, "SCR") {
			hasSCR = true
		}
	}
	if !hasWetland {
		t.Fatalf("Wetland_Ind missing from ListSpeciesAttributeFields: %+v", fields)
	}
	if hasSCR {
		t.Fatalf("non-physical SCR column must NOT appear in allowlisted fields")
	}

	// 2. List distinct values for Wetland_Ind (1, 2, 3, 4)
	values, err := lumping.ListSpeciesAttributeValues(service, ctx, state.ContextID, "Wetland_Ind")
	if err != nil {
		t.Fatalf("ListSpeciesAttributeValues(Wetland_Ind) failed: %v", err)
	}
	if len(values) != 4 || values[0].Value != "1" || values[0].SpeciesCount != 120 {
		t.Fatalf("unexpected Wetland_Ind values (want 1=120, 2, 3, 4): %+v", values)
	}

	// 3. Preview 2004 Wetlands Tutorial Step 16: Wetland_Ind = 1 -> Aquatics
	preview, err := lumping.PreviewAttributeLump(service, ctx, state.ContextID, lumping.AttributeLumpRequest{
		Field:          "Wetland_Ind",
		Operator:       "=",
		Value:          "1",
		TargetLumpCode: "Aquatics",
	})
	if err != nil {
		t.Fatalf("PreviewAttributeLump(Wetland_Ind = 1) failed: %v", err)
	}
	if preview.TargetLumpCode != "AQUATICS" || preview.MatchedCount != 120 || len(preview.Matches) != 120 {
		t.Fatalf("expected 120 unique obligate wetland species mapped to AQUATICS, got count=%d target=%q", preview.MatchedCount, preview.TargetLumpCode)
	}
	// Verify botanical enrichment from USysAllSpecs (e.g. ACORAME -> Acorus americanus, Lifeform 7)
	foundAcorame := false
	for _, m := range preview.Matches {
		if m.SppCode == "ACORAME" {
			foundAcorame = true
			if m.ScientificName != "Acorus americanus" || m.Lifeform == nil || *m.Lifeform != 7 {
				t.Fatalf("unexpected ACORAME taxonomy enrichment: %+v", m)
			}
		}
	}
	if !foundAcorame {
		t.Fatalf("expected ACORAME in Wetland_Ind = 1 preview matches")
	}

	// 4. Create a fresh lump table and apply Wetland_Ind = 1 -> Aquatics
	if _, err := lumping.CreateLumpTable(service, ctx, state.ContextID, "Wetlands2026"); err != nil {
		t.Fatalf("CreateLumpTable failed: %v", err)
	}
	// Pre-seed one duplicate row (ACORAME -> CUSTOM) to verify non-duplicate merge preserves existing row by default!
	if _, err := lumping.UpsertLumpRow(service, ctx, state.ContextID, "Wetlands2026", lumping.LumpRowInput{
		LumpCode: "CUSTOM",
		SppCode:  "ACORAME",
		Use:      true,
	}); err != nil {
		t.Fatalf("UpsertLumpRow pre-seed failed: %v", err)
	}

	applied, err := lumping.ApplyAttributeLump(service, ctx, state.ContextID, "Wetlands2026", lumping.AttributeLumpRequest{
		Field:          "Wetland_Ind",
		Operator:       "=",
		Value:          "1",
		TargetLumpCode: "Aquatics",
	})
	if err != nil {
		t.Fatalf("ApplyAttributeLump failed: %v", err)
	}
	if applied.TableName != "Wetlands2026_Lump" || applied.InsertedCount != 119 || applied.SkippedCount != 1 || applied.UpdatedCount != 0 || applied.AuditRowID <= 0 {
		t.Fatalf("unexpected ApplyAttributeLump counts/audit: %+v", applied)
	}

	// Verify Access BOOLEAN -1 storage and Sample_Audit entry!
	db, err := sqlutil.OpenReadOnly(state.ProjectPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var acorameLump string
	var rawUse int
	if err := db.QueryRow(`SELECT LumpCode, CAST("Use" AS INTEGER) FROM Wetlands2026_Lump WHERE SppCode='ACORAME'`).Scan(&acorameLump, &rawUse); err != nil {
		t.Fatal(err)
	}
	if acorameLump != "CUSTOM" || rawUse != -1 {
		t.Fatalf("non-duplicate merge altered pre-existing ACORAME row: lump=%q use=%d", acorameLump, rawUse)
	}
	var auditTable, editField, afterEdit string
	if err := db.QueryRow(`SELECT "Table", EditField, AfterEdit FROM Sample_Audit WHERE rowid=?`, applied.AuditRowID).Scan(&auditTable, &editField, &afterEdit); err != nil {
		t.Fatalf("missing Sample_Audit row %d: %v", applied.AuditRowID, err)
	}
	if auditTable != "Wetlands2026_Lump" || editField != "AttributeLump" || !strings.Contains(afterEdit, "inserted=119") {
		t.Fatalf("unexpected audit entry: table=%q field=%q after=%q", auditTable, editField, afterEdit)
	}

	// 5. Re-running with OverwriteExisting=true updates ACORAME -> AQUATICS and skips the other 119 already matching!
	overwritten, err := lumping.ApplyAttributeLump(service, ctx, state.ContextID, "Wetlands2026", lumping.AttributeLumpRequest{
		Field:             "Wetland_Ind",
		Operator:          "=",
		Value:             "1",
		TargetLumpCode:    "Aquatics",
		OverwriteExisting: true,
	})
	if err != nil {
		t.Fatalf("ApplyAttributeLump overwrite failed: %v", err)
	}
	if overwritten.InsertedCount != 0 || overwritten.UpdatedCount != 1 || overwritten.SkippedCount != 119 {
		t.Fatalf("expected 0 inserted, 1 updated, 119 skipped on overwrite pass, got %+v", overwritten)
	}
}

func TestAttributeLumpOperatorsSQLInjectionAndDirectDBHelpers(t *testing.T) {
	service, state := vprotest.ContextServiceFixture(t)
	ctx := context.Background()

	// 1. Reject SQL injection and non-allowlisted field names across all entrypoints
	for _, badField := range []string{
		"",
		"Wetland_Ind; DROP TABLE USysSppAttributes",
		"1=1 OR Wetland_Ind",
		`Wetland_Ind" UNION SELECT Code FROM USysAllSpecs --`,
		"SCR",
		"ID",
		"Flag",
		"NonExistentField",
	} {
		if _, err := lumping.ListSpeciesAttributeValues(service, ctx, state.ContextID, badField); err == nil {
			t.Fatalf("ListSpeciesAttributeValues accepted invalid/injected field %q", badField)
		}
		if _, err := lumping.PreviewAttributeLump(service, ctx, state.ContextID, lumping.AttributeLumpRequest{
			Field:          badField,
			Operator:       "=",
			Value:          "1",
			TargetLumpCode: "TESTGRP",
		}); err == nil {
			t.Fatalf("PreviewAttributeLump accepted invalid/injected field %q", badField)
		}
	}

	// Reject unsupported operator and overlong TargetLumpCode (> 50 UTF-16 units)
	if _, err := lumping.PreviewAttributeLump(service, ctx, state.ContextID, lumping.AttributeLumpRequest{
		Field:          "Wetland_Ind",
		Operator:       "DROP",
		Value:          "1",
		TargetLumpCode: "AQUATICS",
	}); err == nil {
		t.Fatal("expected invalid operator to be rejected")
	}
	if _, err := lumping.PreviewAttributeLump(service, ctx, state.ContextID, lumping.AttributeLumpRequest{
		Field:          "Wetland_Ind",
		Operator:       "=",
		Value:          "1",
		TargetLumpCode: strings.Repeat("A", 51),
	}); err == nil {
		t.Fatal("expected >50 char TargetLumpCode to be rejected")
	}

	// 2. Test IN, !=, LIKE, and NOT_NULL operators
	inPrev, err := lumping.PreviewAttributeLump(service, ctx, state.ContextID, lumping.AttributeLumpRequest{
		Field:          "WeedStatus",
		Operator:       "IN",
		Values:         []string{"I", "P"},
		TargetLumpCode: "WEEDS",
	})
	if err != nil || inPrev.MatchedCount != 85 { // 54 I + 31 P in VLists.db
		t.Fatalf("WeedStatus IN (I, P): err=%v count=%d, want 85", err, inPrev.MatchedCount)
	}

	notNullPrev, err := lumping.PreviewAttributeLump(service, ctx, state.ContextID, lumping.AttributeLumpRequest{
		Field:          "WeedStatus",
		Operator:       "NOT_NULL",
		TargetLumpCode: "ALLWEEDS",
	})
	if err != nil || notNullPrev.MatchedCount != 116 { // 54 I + 31 P + 31 R
		t.Fatalf("WeedStatus NOT_NULL: err=%v count=%d, want 116", err, notNullPrev.MatchedCount)
	}

	neqPrev, err := lumping.PreviewAttributeLump(service, ctx, state.ContextID, lumping.AttributeLumpRequest{
		Field:          "WeedStatus",
		Operator:       "!=",
		Value:          "R",
		TargetLumpCode: "WEEDS_IP",
	})
	if err != nil || neqPrev.MatchedCount != 85 {
		t.Fatalf("WeedStatus != R: err=%v count=%d, want 85", err, neqPrev.MatchedCount)
	}

	likePrev, err := lumping.PreviewAttributeLump(service, ctx, state.ContextID, lumping.AttributeLumpRequest{
		Field:          "Native",
		Operator:       "LIKE",
		Value:          "E*",
		TargetLumpCode: "EXOTICS",
	})
	if err != nil || likePrev.MatchedCount == 0 {
		t.Fatalf("Native LIKE E*: err=%v count=%d", err, likePrev.MatchedCount)
	}

	// 3. Test Lifeform field (sourced from USysAllSpecs) and direct *sql.DB helpers
	lfPrev, err := lumping.PreviewAttributeLump(service, ctx, state.ContextID, lumping.AttributeLumpRequest{
		Field:          "Lifeform",
		Operator:       "=",
		Value:          "9",
		TargetLumpCode: "MOSSES",
	})
	if err != nil || lfPrev.MatchedCount == 0 {
		t.Fatalf("Lifeform = 9 preview failed: err=%v count=%d", err, lfPrev.MatchedCount)
	}

	// 4. Direct *sql.DB round-trip using ApplyAttributeLumpToDB (including UTF-16 >8 species filtering)
	vlistsPath := service.Projects.Sqlite.Attachments["VLists"]
	vlistsDB, err := sqlutil.OpenReadOnly(vlistsPath)
	if err != nil {
		t.Fatal(err)
	}
	defer vlistsDB.Close()

	dbFields, err := lumping.ListSpeciesAttributeFieldsFromDB(ctx, vlistsDB)
	if err != nil || len(dbFields) == 0 {
		t.Fatalf("ListSpeciesAttributeFieldsFromDB failed: %v", err)
	}
	dbVals, err := lumping.ListSpeciesAttributeValuesFromDB(ctx, vlistsDB, "WeedStatus")
	if err != nil || !slices.ContainsFunc(dbVals, func(v lumping.SpeciesAttributeValueCount) bool { return v.Value == "I" && v.SpeciesCount == 54 }) {
		t.Fatalf("ListSpeciesAttributeValuesFromDB(WeedStatus) = %+v, err=%v", dbVals, err)
	}

	if _, err := lumping.CreateLumpTable(service, ctx, state.ContextID, "DirectWeeds"); err != nil {
		t.Fatal(err)
	}
	projDB, err := sql.Open("sqlite3", sqlutil.SqliteFileURI(state.ProjectPath, "rw"))
	if err != nil {
		t.Fatal(err)
	}
	defer projDB.Close()

	directRes, err := lumping.ApplyAttributeLumpToDB(ctx, projDB, vlistsDB, "Sample", "DirectWeeds", "Tester", lumping.AttributeLumpRequest{
		Field:          "WeedStatus",
		Operator:       "=",
		Value:          "P",
		TargetLumpCode: "PROHWEED",
	})
	if err != nil || directRes.InsertedCount != 31 || directRes.AuditRowID <= 0 {
		t.Fatalf("ApplyAttributeLumpToDB failed: res=%+v err=%v", directRes, err)
	}

	// 5. ScopeToProjectSpecies filters strictly to active project species
	vprotest.MutateContextFixture(t, state.ProjectPath, `
		DELETE FROM Sample_Veg WHERE PlotNumber='108050';
		INSERT INTO Sample_Veg (PlotNumber, ID, Species, Cover6) VALUES ('108050', 9501, 'ACORAME', 15.0);
	`)
	scopedPrev, err := lumping.PreviewAttributeLump(service, ctx, state.ContextID, lumping.AttributeLumpRequest{
		Field:                 "Wetland_Ind",
		Operator:              "=",
		Value:                 "1",
		TargetLumpCode:        "AQUATICS",
		ScopeToProjectSpecies: true,
	})
	if err != nil || scopedPrev.MatchedCount == 0 || scopedPrev.MatchedCount >= 120 {
		t.Fatalf("expected ScopeToProjectSpecies to narrow matches (0 < n < 120), got count=%d err=%v", scopedPrev.MatchedCount, err)
	}

	// 6. Enforce UTF-16 Species <= 8 bound (9-char synthetic code skipped) and strict JSON rejection
	synthVLists, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer synthVLists.Close()
	if _, err := synthVLists.Exec(`
		CREATE TABLE USysSppAttributeFieldList (OriginalName TEXT, Field TEXT, ShortName TEXT, Attribute TEXT);
		INSERT INTO USysSppAttributeFieldList VALUES ('Wetland_Ind', 'Wetland_Ind', 'Wetlnd-', 'Y');
		CREATE TABLE USysSppAttributes (Code TEXT, Wetland_Ind TEXT);
		INSERT INTO USysSppAttributes VALUES ('VALID1', '1'), ('TOOLONG99', '1'), ('AQUATICS', '1');
		CREATE TABLE USysAllSpecs (Code TEXT, OldCode TEXT, ScientificName TEXT, EnglishName TEXT, Lifeform INTEGER, Codetype TEXT);
		INSERT INTO USysAllSpecs VALUES ('VALID1', NULL, 'Validus one', 'valid one', 7, 'U');
	`); err != nil {
		t.Fatal(err)
	}
	synthPrev, err := lumping.PreviewAttributeLumpFromDB(ctx, synthVLists, lumping.AttributeLumpRequest{
		Field:          "Wetland_Ind",
		Operator:       "=",
		Value:          "1",
		TargetLumpCode: "AQUATICS",
	})
	if err != nil || synthPrev.MatchedCount != 1 || synthPrev.Matches[0].SppCode != "VALID1" {
		t.Fatalf("expected only VALID1 (skipping >8-char TOOLONG99 and self-map AQUATICS), got %+v err=%v", synthPrev, err)
	}

	var decoded lumping.AttributeLumpRequest
	if err := json.Unmarshal([]byte(`{"field":"Wetland_Ind","operator":"=","value":"1","targetLumpCode":"AQUATICS","bogus":true}`), &decoded); err == nil {
		t.Fatal("expected strict JSON decoding to reject unknown field on AttributeLumpRequest")
	}
}

func TestListSpeciesAttributeFieldsSinglePassParityAndEdgeCases(t *testing.T) {
	service, _ := vprotest.ContextServiceFixture(t)
	ctx := context.Background()

	// 1. Exact field-by-field parity on real VLists.db against per-column reference COUNT(DISTINCT) SQL.
	vlistsPath := service.Projects.Sqlite.Attachments["VLists"]
	vlistsDB, err := sqlutil.OpenReadOnly(vlistsPath)
	if err != nil {
		t.Fatal(err)
	}
	defer vlistsDB.Close()

	fields, err := lumping.ListSpeciesAttributeFieldsFromDB(ctx, vlistsDB)
	if err != nil {
		t.Fatalf("ListSpeciesAttributeFieldsFromDB: %v", err)
	}
	if len(fields) < 15 {
		t.Fatalf("expected 15+ allowlisted fields, got %d", len(fields))
	}
	for _, f := range fields {
		var refDistinct, refPopulated int
		qCol := `"` + strings.ReplaceAll(f.Field, `"`, `""`) + `"`
		qTbl := `"` + strings.ReplaceAll(f.SourceTable, `"`, `""`) + `"`
		extraWhere := ""
		if f.SourceTable == "USysAllSpecs" {
			extraWhere = ` AND UPPER(COALESCE(Codetype, 'U')) <> 'S'`
		}
		refSQL := `SELECT COUNT(DISTINCT TRIM(CAST(` + qCol + ` AS TEXT))), COUNT(DISTINCT UPPER(TRIM(Code)))
			FROM ` + qTbl + `
			WHERE Code IS NOT NULL AND TRIM(Code) <> ''` + extraWhere + `
			  AND ` + qCol + ` IS NOT NULL AND TRIM(CAST(` + qCol + ` AS TEXT)) <> ''`
		if err := vlistsDB.QueryRowContext(ctx, refSQL).Scan(&refDistinct, &refPopulated); err != nil {
			t.Fatalf("reference SQL for %s.%s failed: %v", f.SourceTable, f.Field, err)
		}
		if f.DistinctValues != refDistinct || f.PopulatedCount != refPopulated {
			t.Fatalf("single-pass parity mismatch on %s.%s: got (distinct=%d, populated=%d), want (%d, %d)",
				f.SourceTable, f.Field, f.DistinctValues, f.PopulatedCount, refDistinct, refPopulated)
		}
	}

	// 2. Duplicate normalized Code rows (case + whitespace) and empty/NULL Codes trigger GROUP BY dedup cleanly.
	dupDB, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer dupDB.Close()
	if _, err := dupDB.Exec(`
		CREATE TABLE USysSppAttributeFieldList (OriginalName TEXT, Field TEXT, ShortName TEXT);
		INSERT INTO USysSppAttributeFieldList VALUES
			('Wetland_Ind', 'Wetland_Ind', 'Wetlnd'),
			('Lifeform', 'Lifeform', 'LF'),
			('WeedStatus', 'WeedStatus', 'Weed'),
			('Native', 'Native', 'Nat');
		CREATE TABLE USysSppAttributes (Code TEXT, Wetland_Ind TEXT, WeedStatus TEXT, Native TEXT);
		INSERT INTO USysSppAttributes VALUES
			('ABIEAMA', '1', NULL, ' N '),
			(' abieama ', '2', 'I', '   '),
			('THUJPLI', '1', '', 'N'),
			('   ', '9', 'X', 'E'),
			(NULL, '8', 'Y', 'E');
		CREATE TABLE USysAllSpecs (Code TEXT, Lifeform INTEGER, Codetype TEXT);
		INSERT INTO USysAllSpecs VALUES
			('ABIEAMA', 1, 'U'),
			(' abieama ', 1, 'U'),
			('THUJPLI', 1, 'U'),
			('OLDSYN', 2, 'S');
	`); err != nil {
		t.Fatal(err)
	}
	dupFields, err := lumping.ListSpeciesAttributeFieldsFromDB(ctx, dupDB)
	if err != nil {
		t.Fatalf("ListSpeciesAttributeFieldsFromDB(dupDB): %v", err)
	}
	wantDup := []struct {
		field     string
		table     string
		distinct  int
		populated int
	}{
		{"Wetland_Ind", "USysSppAttributes", 2, 2},
		{"Lifeform", "USysAllSpecs", 1, 2},
		{"WeedStatus", "USysSppAttributes", 1, 1},
		{"Native", "USysSppAttributes", 1, 2},
	}
	if len(dupFields) != len(wantDup) {
		t.Fatalf("got %d fields, want %d: %+v", len(dupFields), len(wantDup), dupFields)
	}
	for i, w := range wantDup {
		got := dupFields[i]
		if got.Field != w.field || got.SourceTable != w.table || got.DistinctValues != w.distinct || got.PopulatedCount != w.populated {
			t.Fatalf("field[%d] = %+v, want %+v", i, got, w)
		}
	}

	// 3. Empty USysSppAttributes table returns 0/0 cleanly without NULL scan errors.
	if _, err := dupDB.Exec(`DELETE FROM USysSppAttributes; DELETE FROM USysAllSpecs;`); err != nil {
		t.Fatal(err)
	}
	emptyFields, err := lumping.ListSpeciesAttributeFieldsFromDB(ctx, dupDB)
	if err != nil {
		t.Fatalf("ListSpeciesAttributeFieldsFromDB(empty): %v", err)
	}
	for _, f := range emptyFields {
		if f.DistinctValues != 0 || f.PopulatedCount != 0 {
			t.Fatalf("expected 0/0 on empty tables for %s, got %+v", f.Field, f)
		}
	}
}
