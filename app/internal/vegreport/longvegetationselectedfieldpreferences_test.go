package vegreport

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

func TestLongVegetationSelectedFieldPhysicalDefinitionsAndOwnedCleanup(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, service := range []*LongVegetationSelectedFieldPreferencesService{nil, {}, NewLongVegetationSelectedFieldPreferencesService(nil)} {
		for _, requestContext := range []context.Context{nil, ctx, context.Background()} {
			if got, err := service.GetLongVegetationSelectedFieldPreferences(requestContext, "id"); got != nil || err == nil {
				t.Fatal(got, err)
			}
			if got := service.SaveLongVegetationSelectedFieldPreferences(requestContext, "id", "{}"); got.Changed || got.Committed || got.ErrorMessage == "" {
				t.Fatal(got)
			}
		}
	}
	contexts, state := vegreportPrepareKMLContextFixture(t)
	owner, store := contexts.Projects.Sqlite, contexts.Projects.Preferences
	lists, err := sql.Open("sqlite3", sqlutil.SqliteFileURI(owner.Attachments["VLists"], "rw"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := lists.Close(); err != nil {
			t.Error(err)
		}
	})
	if _, err := lists.Exec(`DROP TABLE USysAllSpecs;
		CREATE TABLE USysAllSpecs (
		Code TEXT, EnglishName TEXT, " Native " TEXT, ID INTEGER, IsAttribute BOOLEAN)`); err != nil {
		t.Fatal(err)
	}
	if err := store.Update("ReportOptions", map[string]any{"LVShowEnglishName": 4, "LVShowField": " absent field "}); err != nil {
		t.Fatal(err)
	}
	service := NewLongVegetationSelectedFieldPreferencesService(contexts)
	review, err := service.GetLongVegetationSelectedFieldPreferences(context.Background(), state.ContextID)
	definitions := []vprocore.ProjectMetadataColumn{{Name: "Code", DeclaredType: "TEXT"}, {Name: "EnglishName", DeclaredType: "TEXT"}, {Name: " Native ", DeclaredType: "TEXT"}, {Name: "ID", DeclaredType: "INTEGER"}, {Name: "IsAttribute", DeclaredType: "BOOLEAN"}}
	if err != nil || review.Values != (LongVegetationSelectedFieldPreferenceValues{4, " absent field "}) ||
		review.ContextID != state.ContextID || review.ProjectPath != state.ProjectPath ||
		review.Source != longVegetationSelectedFieldDefinitionsSource || !reflect.DeepEqual(review.Definitions, definitions) {
		t.Fatal("literal saved identity or physical declared metadata changed", review, err)
	}
	for _, id := range []string{"", "foreign"} {
		if got, err := service.GetLongVegetationSelectedFieldPreferences(context.Background(), id); got != nil || err == nil {
			t.Fatal(got, err)
		}
	}
	expected, proposed := review.Values, LongVegetationSelectedFieldPreferenceValues{4, ""}
	request := vegetationSelectedFieldRequest(t, expected, proposed)
	before, err := os.ReadFile(store.Path)
	if err != nil {
		t.Fatal(err)
	}
	for _, hooks := range []vprocore.PublicationReadSnapshotHooks{
		{CommitRead: func(*sql.Tx) error { return errors.New("read commit failure") }},
		{RollbackRead: func(*sql.Tx) error { return errors.New("cleanup failure") }},
	} {
		service.Snapshot = hooks
		if got, err := service.GetLongVegetationSelectedFieldPreferences(context.Background(), state.ContextID); got != nil || err == nil {
			t.Fatal(got, err)
		}
		if got := service.SaveLongVegetationSelectedFieldPreferences(context.Background(), state.ContextID, request); got.Committed || got.Changed || got.ErrorMessage == "" {
			t.Fatal(got)
		}
	}
	ctx, cancel = context.WithCancel(context.Background())
	service.Snapshot = vprocore.PublicationReadSnapshotHooks{CommitRead: func(*sql.Tx) error { cancel(); return nil }}
	if got := service.SaveLongVegetationSelectedFieldPreferences(ctx, state.ContextID, request); got.Committed || got.Changed || got.ErrorMessage == "" {
		t.Fatal(got)
	}
	service.Snapshot = vprocore.PublicationReadSnapshotHooks{}
	path := owner.Attachments["project"]
	owner.Attachments["project"] = path + ".unowned"
	got := service.SaveLongVegetationSelectedFieldPreferences(context.Background(), state.ContextID, request)
	owner.Attachments["project"] = path
	if got.Committed || got.Changed || got.ErrorMessage == "" {
		t.Fatal("unowned attachment authorized field save", got)
	}
	replace := store.Replace
	store.Replace = func(string, string) error { return errors.New("target collision") }
	got = service.SaveLongVegetationSelectedFieldPreferences(context.Background(), state.ContextID, request)
	store.Replace = replace
	after, err := os.ReadFile(store.Path)
	stages, stageErr := filepath.Glob(filepath.Join(filepath.Dir(store.Path), ".config-*.yml"))
	if got.Committed || got.Changed || !strings.Contains(got.ErrorMessage, "collision") ||
		err != nil || !bytes.Equal(before, after) || stageErr != nil || len(stages) != 0 {
		t.Fatal("failed field persistence changed source or staging", got, err, stageErr)
	}
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	store.Replace = func(from, to string) error {
		if err := replace(from, to); err != nil {
			return err
		}
		cancel()
		return nil
	}
	got = service.SaveLongVegetationSelectedFieldPreferences(ctx, state.ContextID, request)
	store.Replace = replace
	if !got.Committed || !got.Changed || !strings.Contains(got.ErrorMessage, "do not replay") {
		t.Fatal("committed field result lost", got)
	}
	review, err = service.GetLongVegetationSelectedFieldPreferences(context.Background(), state.ContextID)
	if err != nil || review.Values != proposed {
		t.Fatal("cancelled cleanup poisoned ownership or lost committed pair", review, err)
	}
	if got := service.SaveLongVegetationSelectedFieldPreferences(context.Background(), state.ContextID,
		vegetationSelectedFieldRequest(t, proposed, proposed)); got.Committed || got.Changed || got.ErrorMessage != "" {
		t.Fatal("observed committed retry replayed mutation", got)
	}
	if _, err := lists.Exec(`DROP TABLE USysAllSpecs;
		CREATE VIEW USysAllSpecs AS SELECT 'phantom' AS Code`); err != nil {
		t.Fatal(err)
	}
	if got, err := service.GetLongVegetationSelectedFieldPreferences(context.Background(), state.ContextID); got != nil || err == nil {
		t.Fatal("view became physical definitions", got, err)
	}
	if _, err := lists.Exec(`DROP VIEW USysAllSpecs;
		CREATE TABLE USysAllSpecs (Code TEXT, "rowid" INTEGER)`); err != nil {
		t.Fatal(err)
	}
	if got, err := service.GetLongVegetationSelectedFieldPreferences(context.Background(), state.ContextID); got != nil || err == nil {
		t.Fatal("shadowed identities became physical definitions", got, err)
	}
}

func vegetationSelectedFieldRequest(t *testing.T, expected, proposed LongVegetationSelectedFieldPreferenceValues) string {
	t.Helper()
	data, err := json.Marshal(LongVegetationSelectedFieldPreferencesRequest{Expected: expected, Proposed: proposed})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestLongVegetationSelectedFieldStrictGoClientWire(t *testing.T) {
	t.Parallel()
	raw, err := sqlutil.ReadWireFixture(filepath.Join("frontend", "tests", "fixtures", "longVegetationSelectedFieldWire.json"))
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		Review  LongVegetationSelectedFieldPreferencesReview  `json:"review"`
		Request LongVegetationSelectedFieldPreferencesRequest `json:"request"`
		Outcome LongVegetationSelectedFieldPreferencesOutcome `json:"outcome"`
	}
	if err := vprocore.DecodeStrictRequiredJSON(raw, &wire, "selected-field client wire", "review", "request", "outcome"); err != nil {
		t.Fatal(err)
	}
	if wire.Review.Values != (LongVegetationSelectedFieldPreferenceValues{1, " historical\u0000field "}) ||
		wire.Request.Expected != wire.Review.Values ||
		wire.Request.Proposed != (LongVegetationSelectedFieldPreferenceValues{4, "Native"}) ||
		wire.Review.Source != longVegetationSelectedFieldDefinitionsSource ||
		!reflect.DeepEqual(wire.Review.Definitions, []vprocore.ProjectMetadataColumn{
			{Name: "Code", DeclaredType: "TEXT"}, {Name: "Native", DeclaredType: "TEXT"}, {Name: "ID", DeclaredType: "INTEGER"}, {Name: "IsAttribute", DeclaredType: "BOOLEAN"},
		}) || wire.Outcome != (LongVegetationSelectedFieldPreferencesOutcome{
		ContextID: "selected-field-wire", Changed: true, Committed: true,
	}) {
		t.Fatal(wire)
	}
	roundtrip, err := json.Marshal(wire)
	if err != nil {
		t.Fatal(err)
	}
	var independent, returned any
	if err := json.Unmarshal(raw, &independent); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(roundtrip, &returned); err != nil || !reflect.DeepEqual(independent, returned) {
		t.Fatal("production Go selected-field wire differs from client fixture", err)
	}
}

func TestLongVegetationSelectedFieldSourceReachablePairsHistoricalNoopAndNamingCollision(t *testing.T) {
	t.Parallel()
	contexts, state := vegreportPrepareKMLContextFixture(t)
	store := contexts.Projects.Preferences
	service := NewLongVegetationSelectedFieldPreferencesService(contexts)
	beforeDB := vprotest.DatabaseBytes(t, contexts.Projects.Sqlite.Attachments)
	for _, mode := range []int{0, 1, 2, 4} {
		for _, oldField := range []string{"", " historical\u0000field ", "EnglishName"} {
			for _, field := range []string{"", "Native", " nonmember ", strings.Repeat("x", 300), "SQL ]; DROP TABLE x;--"} {
				if err := store.Update("ReportOptions", map[string]any{"LVShowEnglishName": mode, "LVShowField": oldField}); err != nil {
					t.Fatal(err)
				}
				expected := LongVegetationSelectedFieldPreferenceValues{mode, oldField}
				for _, proposed := range []LongVegetationSelectedFieldPreferenceValues{
					{mode, oldField}, {mode, field}, {4, field},
				} {
					allowed := proposed == expected || proposed.SelectedField != "" && proposed.Mode == 4 ||
						proposed.SelectedField == "" && (proposed.Mode == mode || proposed.Mode == 4)
					got := service.SaveLongVegetationSelectedFieldPreferences(context.Background(), state.ContextID,
						vegetationSelectedFieldRequest(t, expected, proposed))
					if allowed {
						if got.ErrorMessage != "" || got.Changed != (expected != proposed) || got.Committed != (expected != proposed) {
							t.Fatal(mode, oldField, proposed, got)
						}
					} else if got.Committed || got.Changed || got.ErrorMessage == "" {
						t.Fatal("unreachable source pair accepted", expected, proposed, got)
					}
					current, err := ReadLongVegetationSelectedFieldPreferences(store, context.Background())
					if err != nil || allowed && current != proposed || !allowed && current != expected {
						t.Fatal(current, proposed, allowed, err)
					}
					if err := store.Update("ReportOptions", map[string]any{"LVShowEnglishName": mode, "LVShowField": oldField}); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	}
	expected, proposed := LongVegetationSelectedFieldPreferenceValues{1, ""}, LongVegetationSelectedFieldPreferenceValues{4, "Native"}
	if err := store.Update("ReportOptions", map[string]any{"LVShowEnglishName": expected.Mode, "LVShowField": expected.SelectedField}); err != nil {
		t.Fatal(err)
	}
	request := vegetationSelectedFieldRequest(t, expected, proposed)
	got := service.SaveLongVegetationSelectedFieldPreferences(context.Background(), state.ContextID, request)
	if !got.Committed || got.ErrorMessage != "" {
		t.Fatal(got)
	}
	stale := service.SaveLongVegetationSelectedFieldPreferences(context.Background(), state.ContextID, request)
	if stale.Committed || stale.Changed || !strings.Contains(stale.ErrorMessage, "reload") {
		t.Fatal("selected-field stale pair accepted", stale)
	}
	naming := NewLongVegetationNamingPreferencesService(contexts)
	namingStale := naming.SaveLongVegetationNamingPreferences(context.Background(), state.ContextID,
		vegetationNamingRequest(t, LongVegetationNamingPreferenceValues(expected), LongVegetationNamingPreferenceValues{0, ""}))
	if namingStale.Committed || namingStale.Changed || !strings.Contains(namingStale.ErrorMessage, "reload") {
		t.Fatal("naming overwrote selected-field sibling", namingStale)
	}
	if !reflect.DeepEqual(beforeDB, vprotest.DatabaseBytes(t, contexts.Projects.Sqlite.Attachments)) {
		t.Fatal("field preference changed physical data or audits")
	}
}

func TestLongVegetationSelectedFieldStrictRequestsAndUnchangedInvalidOmission(t *testing.T) {
	t.Parallel()
	contexts, state := vegreportPrepareKMLContextFixture(t)
	store := contexts.Projects.Preferences
	service := NewLongVegetationSelectedFieldPreferencesService(contexts)
	expected := LongVegetationSelectedFieldPreferenceValues{1, " historical\u0000field "}
	if err := store.Update("ReportOptions", map[string]any{"LVShowEnglishName": expected.Mode, "LVShowField": expected.SelectedField}); err != nil {
		t.Fatal(err)
	}
	base := vegetationSelectedFieldRequest(t, expected, expected)
	before, err := os.ReadFile(store.Path)
	if err != nil {
		t.Fatal(err)
	}
	invalid := []string{"", "null", "[]", "{}", base + "{}",
		strings.Replace(base, `"expected":`, `"foreign":`, 1),
		strings.Replace(base, `"mode":1`, `"mode":1,"\u006dode":4`, 1),
		strings.Replace(base, `"selectedField":`, `"selectedField":"x","selectedField":`, 1),
		strings.Replace(base, `"mode":1`, `"mode":3`, 1),
		strings.Replace(base, `"mode":1`, `"mode":null`, 1),
		strings.Replace(base, `"mode":1`, `"mode":"1"`, 1),
		strings.Replace(base, `"mode":1`, `"mode":1.0`, 1),
		strings.Replace(base, `"selectedField":`, `"missing":`, 1),
		strings.Replace(base, `" historical\u0000field "`, `"\ud800"`, 1),
	}
	for _, field := range []string{"new\u0000field", string([]byte{0xff})} {
		if result, err := CompareAndSetLongVegetationSelectedFieldPreferences(store, context.Background(), expected,
			LongVegetationSelectedFieldPreferenceValues{4, field}); result.Committed || result.Changed || err == nil {
			t.Fatal("invalid new field survived direct boundary", result, err)
		}
	}
	for _, raw := range invalid {
		got := service.SaveLongVegetationSelectedFieldPreferences(context.Background(), state.ContextID, raw)
		after, err := os.ReadFile(store.Path)
		if got.Committed || got.Changed || got.ErrorMessage == "" || err != nil || !bytes.Equal(before, after) {
			t.Fatal(raw, got, err)
		}
	}
	noOp := service.SaveLongVegetationSelectedFieldPreferences(context.Background(), state.ContextID, base)
	after, err := os.ReadFile(store.Path)
	if noOp.Committed || noOp.Changed || noOp.ErrorMessage != "" || err != nil || !bytes.Equal(before, after) {
		t.Fatal("historical no-op changed file bytes", noOp, err)
	}
	modeOnly := LongVegetationSelectedFieldPreferenceValues{4, expected.SelectedField}
	got := service.SaveLongVegetationSelectedFieldPreferences(context.Background(), state.ContextID,
		vegetationSelectedFieldRequest(t, expected, modeOnly))
	if !got.Committed || got.ErrorMessage != "" {
		t.Fatal("unchanged invalid field blocked independent source mode assignment", got)
	}
	current, err := ReadLongVegetationSelectedFieldPreferences(store, context.Background())
	if err != nil || current != modeOnly {
		t.Fatal(current, err)
	}
}
