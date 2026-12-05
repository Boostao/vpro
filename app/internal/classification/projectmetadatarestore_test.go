package classification

import (
	"context"
	"database/sql"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

func metadataRestorationFixture(t *testing.T) (*vprocore.ContextService, vprocore.ProjectState, vprocore.ProjectMetadataEdit, ProjectMetadataRestoreReview) {
	t.Helper()
	service, state, request := classificationMetadataEditFixture(t)
	request.Changes = []vprocore.ProjectMetadataChange{{Column: "Notes", Value: vprotest.MetadataText("")}, {Column: "StartDate", Value: vprotest.MetadataInteger("2026")}}
	if err := service.SaveProjectMetadata(t.Context(), state.ContextID, request); err != nil {
		t.Fatal(err)
	}
	review, err := ReviewProjectMetadataRestoration(service, t.Context(), state.ContextID, request.PlotNumber, "1")
	if err != nil {
		t.Fatal(err)
	}
	return service, state, request, review
}

func TestProjectMetadataRestorationAll70FieldsAndListedExactHistory(t *testing.T) {
	t.Parallel()
	service, state, request := classificationMetadataEditFixture(t)
	db := vprotest.MetadataHistoryDatabase(t, service)
	if _, err := db.Exec(`UPDATE Sample_Metadata SET CollectedSite=2 WHERE ID=-200`); err != nil {
		t.Fatal(err)
	}
	request = vprotest.ReloadMetadataEdit(t, service, state, request)
	empty, err := ListProjectMetadataRestoreHistory(service, t.Context(), state.ContextID, "META1")
	if err != nil || empty.HistoryPresent || len(empty.Events) != 0 {
		t.Fatal("absent typed history was not distinguished", empty, err)
	}
	request.Changes = nil
	for column, field := range vprocore.ProjectMetadataFields {
		cell := vprotest.MetadataText("  Literal \U0001f600 restored by typed provenance  ")
		if field.Kind == "integer" {
			cell = vprotest.MetadataInteger("7")
			if field.Options {
				cell = vprotest.MetadataInteger("3")
			}
		}
		if field.LimitToList {
			cell = vprocore.ProjectMetadataCell{Storage: "null"}
		}
		request.Changes = append(request.Changes, vprocore.ProjectMetadataChange{Column: column, Value: cell})
	}
	if err := service.SaveProjectMetadata(t.Context(), state.ContextID, request); err != nil {
		t.Fatal(err)
	}
	list, err := ListProjectMetadataRestoreHistory(service, t.Context(), state.ContextID, "META1")
	if err != nil || !list.HistoryPresent || len(list.Events) != 1 ||
		list.Events[0].HistoryID != "1" || list.Events[0].RowID != "-200" || list.Events[0].ID != -200 {
		t.Fatal("typed history omitted exact technical/metadata identities", list, err)
	}
	review, err := ReviewProjectMetadataRestoration(service, t.Context(), state.ContextID, "META1", "1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreProjectMetadata(service, t.Context(), state.ContextID,
		ProjectMetadataRestore{review, vprocore.AuditRestorePrune, true}); err != nil {
		t.Fatal(err)
	}
	actual := vprotest.ReloadMetadataEdit(t, service, state, request)
	if !reflect.DeepEqual(actual.Original, request.Original) {
		t.Fatal("batched fields/stamps did not restore their original typed cells")
	}
}

func TestProjectMetadataRestorationCancellationAndHistoricalInvalidOriginal(t *testing.T) {
	t.Parallel()
	service, state, _, review := metadataRestorationFixture(t)
	before := vprotest.MetadataFileBytes(t, service)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := RestoreProjectMetadata(service, ctx, state.ContextID,
		ProjectMetadataRestore{review, vprocore.AuditRestorePrune, true}); err == nil {
		t.Fatal("cancelled restoration mutated data")
	}
	vprotest.AssertMetadataFileBytes(t, service, before, "")
	service.Projects.Sqlite.LockForTest()
	ctx, cancel = context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := RestoreProjectMetadata(service, ctx, state.ContextID, ProjectMetadataRestore{review, vprocore.AuditRestorePrune, true})
		done <- err
	}()
	cancel()
	err := <-done
	service.Projects.Sqlite.UnlockForTest()
	if err == nil {
		t.Fatal("busy coordinator ignored cancellation")
	}
	vprotest.AssertMetadataFileBytes(t, service, before, "")
	service, state, request := classificationMetadataEditFixture(t)
	db := vprotest.MetadataHistoryDatabase(t, service)
	if _, err := db.Exec(`UPDATE Sample_Metadata SET ProjectTitle=? WHERE ID=-200`, strings.Repeat("x", 256)); err != nil {
		t.Fatal(err)
	}
	request = vprotest.ReloadMetadataEdit(t, service, state, request)
	request.Changes = []vprocore.ProjectMetadataChange{{Column: "ProjectTitle", Value: vprotest.MetadataText("New valid title")}}
	if err := service.SaveProjectMetadata(t.Context(), state.ContextID, request); err != nil {
		t.Fatal(err)
	}
	before = vprotest.MetadataFileBytes(t, service)
	if _, err := ReviewProjectMetadataRestoration(service, t.Context(), state.ContextID, "META1", "1"); err == nil {
		t.Fatal("restoration accepted a new overlength assignment from historical invalid storage")
	}
	vprotest.AssertMetadataFileBytes(t, service, before, "")
}

func TestProjectMetadataRestorationReferenceMembershipAndRetainedRetry(t *testing.T) {
	t.Parallel()
	service, state, request := classificationMetadataEditFixture(t)
	db := vprotest.MetadataHistoryDatabase(t, service)
	ref, err := sql.Open("sqlite3", sqlutil.SqliteFileURI(service.Projects.Sqlite.Attachments["VLists"], "rw"))
	if err != nil {
		t.Fatal(err)
	}
	defer ref.Close()
	if _, err := ref.Exec(`INSERT INTO USysTableOfLists(ListName,Item,Note,ItemOrder)
		VALUES('PlotQualitySite','OLD_RESTORE','Old literal quality',20000),
		('PlotQualitySite','NEW_RESTORE','New literal quality',20001)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE Sample_Metadata SET DataQualityVeg='Old literal quality' WHERE ID=-200`); err != nil {
		t.Fatal(err)
	}
	request = vprotest.ReloadMetadataEdit(t, service, state, request)
	request.Changes = []vprocore.ProjectMetadataChange{{Column: "DataQualityVeg", Value: vprotest.MetadataText("New literal quality")}}
	if err := service.SaveProjectMetadata(t.Context(), state.ContextID, request); err != nil {
		t.Fatal(err)
	}
	review, err := ReviewProjectMetadataRestoration(service, t.Context(), state.ContextID, "META1", "1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ref.Exec(`DELETE FROM USysTableOfLists WHERE Item='OLD_RESTORE'`); err != nil {
		t.Fatal(err)
	}
	before := vprotest.MetadataFileBytes(t, service)
	if _, err := RestoreProjectMetadata(service, t.Context(), state.ContextID,
		ProjectMetadataRestore{review, vprocore.AuditRestorePrune, true}); err == nil {
		t.Fatal("missing reference membership was silently accepted")
	}
	vprotest.AssertMetadataFileBytes(t, service, before, "")
	if _, err := ref.Exec(`INSERT INTO USysTableOfLists(ListName,Item,Note,ItemOrder)
		VALUES('PlotQualitySite','OLD_RESTORE','Old literal quality',20000)`); err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreProjectMetadata(service, t.Context(), state.ContextID,
		ProjectMetadataRestore{review, vprocore.AuditRestorePrune, true}); err != nil {
		t.Fatal("restored independent definition did not permit retained retry:", err)
	}
}
func TestProjectMetadataRestorationRetainPruneCancelAndIndependentIdentity(t *testing.T) {
	t.Parallel()
	for _, action := range []vprocore.AuditRestoreAction{vprocore.AuditRestoreRetain, vprocore.AuditRestorePrune} {
		t.Run(string(action), func(t *testing.T) {
			t.Parallel()
			service, state, request, review := metadataRestorationFixture(t)
			db := vprotest.MetadataHistoryDatabase(t, service)
			before := vprotest.MetadataFileBytes(t, service)
			cancelled, err := RestoreProjectMetadata(service, t.Context(), state.ContextID,
				ProjectMetadataRestore{review, vprocore.AuditRestoreCancel, false})
			if err != nil || !cancelled.Cancelled {
				t.Fatal("explicit Cancel failed", cancelled, err)
			}
			vprotest.AssertMetadataFileBytes(t, service, before, "")
			result, err := RestoreProjectMetadata(service, t.Context(), state.ContextID,
				ProjectMetadataRestore{review, action, true})
			if err != nil || result.RestoredRows != len(review.Audits) || result.CleanedVegRows != 0 {
				t.Fatal("typed metadata restoration failed", result, err)
			}
			wantPruned := 0
			if action == vprocore.AuditRestorePrune {
				wantPruned = len(review.Audits)
			}
			if result.PrunedAuditRows != wantPruned {
				t.Fatal("prune count did not match only the proven event")
			}
			actual := vprotest.ReloadMetadataEdit(t, service, state, request)
			if !reflect.DeepEqual(actual.Original, request.Original) {
				t.Fatal("typed restoration did not preserve original NULL/text/integer and row identity")
			}
			vprotest.AssertMetadataFileBytes(t, service, before, "project")
			var events int
			if err := db.QueryRow(`SELECT COUNT(*) FROM __VPRO_MetadataEditHistory`).Scan(&events); err != nil || events != 1 {
				t.Fatal("restoration overwrote/appended its retained technical provenance", events, err)
			}
			list, err := ListProjectMetadataRestoreHistory(service, t.Context(), state.ContextID, request.PlotNumber)
			if err != nil || len(list.Events) != 1 || !list.Events[0].Restored {
				t.Fatal("restoration receipt did not explicitly retire its original event", list, err)
			}
			var receipt string
			if err := db.QueryRow(`SELECT Restored FROM __VPRO_MetadataEditHistory WHERE ID=1`).Scan(&receipt); err != nil {
				t.Fatal(err)
			}
			var sealed struct {
				Review ProjectMetadataRestoreReview
				Action vprocore.AuditRestoreAction
			}
			if err := json.Unmarshal([]byte(receipt), &sealed); err != nil || !reflect.DeepEqual(sealed.Review, review) || sealed.Action != action {
				t.Fatal("retained receipt does not seal the exact independently confirmed restoration", err)
			}
			after := vprotest.MetadataFileBytes(t, service)
			if _, err := RestoreProjectMetadata(service, t.Context(), state.ContextID,
				ProjectMetadataRestore{review, action, true}); err == nil {
				t.Fatal("completed restoration was replayed")
			}
			vprotest.AssertMetadataFileBytes(t, service, after, "")
		})
	}
}

func TestProjectMetadataRestorationRefusesPartialUnauditedRestore(t *testing.T) {
	t.Parallel()
	// UX-ADMIN-002: at AuditStrength 1 the NULL->value FieldLeader edit has no
	// audit row; restoration must refuse instead of silently restoring a subset.
	service, state, request := classificationMetadataEditFixture(t)
	if err := service.Plots.SetAuditStrength(1); err != nil {
		t.Fatal(err)
	}
	request.Changes = []vprocore.ProjectMetadataChange{{Column: "Notes", Value: vprotest.MetadataText("Explicit existing-value edit")},
		{Column: "FieldLeader", Value: vprotest.MetadataText("Unaudited addition remains")}}
	if err := service.SaveProjectMetadata(t.Context(), state.ContextID, request); err != nil {
		t.Fatal(err)
	}
	before := vprotest.MetadataFileBytes(t, service)
	if _, err := ReviewProjectMetadataRestoration(service, t.Context(), state.ContextID, request.PlotNumber, "1"); err == nil ||
		!strings.Contains(err.Error(), "FieldLeader") {
		t.Fatalf("partial unaudited restoration was offered: %v", err)
	}
	vprotest.AssertMetadataFileBytes(t, service, before, "")
}

func TestProjectMetadataRestorationDefaultStrengthRestoresNullAddition(t *testing.T) {
	t.Parallel()
	service, state, request := classificationMetadataEditFixture(t)
	if err := service.Plots.SetAuditStrength(3); err != nil {
		t.Fatal(err)
	}
	request.Changes = []vprocore.ProjectMetadataChange{{Column: "Notes", Value: vprotest.MetadataText("Explicit existing-value edit")},
		{Column: "FieldLeader", Value: vprotest.MetadataText("Audited addition")}}
	if err := service.SaveProjectMetadata(t.Context(), state.ContextID, request); err != nil {
		t.Fatal(err)
	}
	review, err := ReviewProjectMetadataRestoration(service, t.Context(), state.ContextID, request.PlotNumber, "1")
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]bool{}
	for _, audit := range review.Audits {
		fields[audit.EditField] = true
	}
	if !fields["Notes"] || !fields["FieldLeader"] {
		t.Fatalf("restoration review omitted audited fields: %v", fields)
	}
	if _, err := RestoreProjectMetadata(service, t.Context(), state.ContextID,
		ProjectMetadataRestore{review, vprocore.AuditRestorePrune, true}); err != nil {
		t.Fatal(err)
	}
	actual := vprotest.ReloadMetadataEdit(t, service, state, request)
	for i, column := range actual.Columns {
		if (column.Name == "Notes" || column.Name == "FieldLeader") && !reflect.DeepEqual(actual.Original.Cells[i], request.Original.Cells[i]) {
			t.Fatalf("%s did not restore to its original value", column.Name)
		}
	}
}

func TestProjectMetadataRestorationAliasesDriftRollbackAndRetry(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]string{
		"parent":     `UPDATE Sample_Env SET ProjectID='Independent parent' WHERE PlotNumber='META1'`,
		"metadata":   `UPDATE Sample_Metadata SET FieldLeader='Independent metadata' WHERE ID=-200`,
		"audit":      `UPDATE Sample_Audit SET AfterEdit='Independent audit' WHERE "Table"='_Metadata'`,
		"provenance": `UPDATE __VPRO_MetadataEditHistory SET Proposal='{}'`,
		"duplicate": `ALTER TABLE Sample_Metadata RENAME TO MetadataBefore;
			CREATE TABLE Sample_Metadata AS SELECT * FROM MetadataBefore;
			INSERT INTO Sample_Metadata(ID,ProjectID) VALUES(-200,'Foreign identity'); DROP TABLE MetadataBefore`,
		"trigger": `CREATE TRIGGER restoration_abort BEFORE UPDATE ON Sample_Metadata BEGIN SELECT RAISE(ABORT,'independent rejection'); END`,
		"late-prune-target": `CREATE TRIGGER restoration_late_target AFTER DELETE ON Sample_Audit
			WHEN OLD."Table"='_Metadata' BEGIN UPDATE Sample_Metadata SET Notes='Unreviewed late prune' WHERE ID=-200; END`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			service, state, request, review := metadataRestorationFixture(t)
			db := vprotest.MetadataHistoryDatabase(t, service)
			if _, err := db.Exec(change); err != nil {
				t.Fatal(err)
			}
			before := vprotest.MetadataFileBytes(t, service)
			if _, err := RestoreProjectMetadata(service, t.Context(), state.ContextID,
				ProjectMetadataRestore{review, vprocore.AuditRestorePrune, true}); err == nil {
				t.Fatal("independent drift/rejection was accepted")
			}
			vprotest.AssertMetadataFileBytes(t, service, before, "")
			if name == "trigger" || name == "late-prune-target" {
				trigger := "restoration_abort"
				if name == "late-prune-target" {
					trigger = "restoration_late_target"
				}
				if _, err := db.Exec(`DROP TRIGGER ` + trigger); err != nil {
					t.Fatal(err)
				}
				if _, err := RestoreProjectMetadata(service, t.Context(), state.ContextID,
					ProjectMetadataRestore{review, vprocore.AuditRestorePrune, true}); err != nil {
					t.Fatal("retained proposal could not retry:", err)
				}
				actual := vprotest.ReloadMetadataEdit(t, service, state, request)
				if !reflect.DeepEqual(actual.Original, request.Original) {
					t.Fatal("retry did not restore exactly one original row")
				}
			}
		})
	}
	for _, alias := range []string{"_metadata", "Sample_Metadata", "sAMPLE_mETADATA"} {
		t.Run(alias, func(t *testing.T) {
			t.Parallel()
			service, state, _, _ := metadataRestorationFixture(t)
			db := vprotest.MetadataHistoryDatabase(t, service)
			if _, err := db.Exec(`UPDATE Sample_Audit SET "Table"=? WHERE "Table"='_Metadata'`, alias); err != nil {
				t.Fatal(err)
			}
			review, err := ReviewProjectMetadataRestoration(service, t.Context(), state.ContextID, "META1", "1")
			if err != nil {
				t.Fatal("explicit restoration alias rejected:", err)
			}
			if _, err := RestoreProjectMetadata(service, t.Context(), state.ContextID,
				ProjectMetadataRestore{review, vprocore.AuditRestorePrune, true}); err != nil {
				t.Fatal("explicit restoration alias did not restore:", err)
			}
		})
	}
}

func TestProjectMetadataRestorationStrictTransportStaleContextAndLegacyHistory(t *testing.T) {
	t.Parallel()
	service, state, _, review := metadataRestorationFixture(t)
	before := vprotest.MetadataFileBytes(t, service)
	raw, err := json.Marshal(ProjectMetadataRestore{review, vprocore.AuditRestoreRetain, true})
	if err != nil {
		t.Fatal(err)
	}
	for _, payload := range []string{`{}`, `{"review":null,"action":"retain","confirmed":true}`,
		strings.TrimSuffix(string(raw), "}") + `,"extra":true}`,
		strings.Replace(string(raw), `"META1"`, `"\ud800"`, 1)} {
		var request ProjectMetadataRestore
		if err := json.Unmarshal([]byte(payload), &request); err == nil {
			t.Fatal("malformed/unknown restoration transport accepted")
		}
	}
	if _, err := RestoreProjectMetadata(service, t.Context(), "stale",
		ProjectMetadataRestore{review, vprocore.AuditRestoreRetain, true}); err == nil {
		t.Fatal("stale restoration context accepted")
	}
	for _, historyID := range []string{"01", "+1", "1.0", "9223372036854775808", "999999"} {
		if _, err := ReviewProjectMetadataRestoration(service, t.Context(), state.ContextID, "META1", historyID); err == nil {
			t.Fatal("nonexact or nonexistent technical identity accepted")
		}
	}
	if _, err := ReviewProjectMetadataRestoration(service, t.Context(), state.ContextID, "META2", "1"); err == nil {
		t.Fatal("another parent consumed this event")
	}
	for _, mutate := range []func(*ProjectMetadataRestore){
		func(r *ProjectMetadataRestore) { r.Confirmed = false },
		func(r *ProjectMetadataRestore) { r.Action = "unknown" },
		func(r *ProjectMetadataRestore) { r.Review.ID = 1 },
		func(r *ProjectMetadataRestore) { r.Review.ContextID = "old" },
		func(r *ProjectMetadataRestore) { r.Review.Restored.RowID = "1" },
	} {
		request := ProjectMetadataRestore{review, vprocore.AuditRestoreRetain, true}
		mutate(&request)
		if _, err := RestoreProjectMetadata(service, t.Context(), state.ContextID, request); err == nil {
			t.Fatal("unconfirmed/foreign/tampered review accepted")
		}
	}
	vprotest.AssertMetadataFileBytes(t, service, before, "")
	db := vprotest.MetadataHistoryDatabase(t, service)
	if _, err := db.Exec(`DROP TABLE __VPRO_MetadataEditHistory`); err != nil {
		t.Fatal(err)
	}
	before = vprotest.MetadataFileBytes(t, service)
	if _, err := ReviewProjectMetadataRestoration(service, t.Context(), state.ContextID, "META1", "1"); err == nil {
		t.Fatal("legacy plaintext audit was guessed without typed provenance")
	}
	vprotest.AssertMetadataFileBytes(t, service, before, "")
}
