package vegreport

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

func TestLongVegetationGroupPreferencesInvalidateWorkbookApproval(t *testing.T) {
	t.Parallel()
	externalModes := []bool{false, true}
	if testing.Short() {
		externalModes = []bool{false}
	}
	for _, external := range externalModes {
		t.Run(map[bool]string{false: "attached", true: "external"}[external], func(t *testing.T) {
			t.Parallel()
			private, state := vegetationWorkbookServiceFixture(t, external)
			workbooks := &VegetationWorkbookService{Private: private}
			preferences := NewLongVegetationGroupPreferencesService(private.contexts)
			beforeDB := vprotest.DatabaseBytes(t, private.contexts.Projects.Sqlite.Attachments)
			for _, mode := range []struct {
				value int
				label string
			}{{2, "strata"}, {3, "lifeform"}, {4, "none"}, {1, "layer"}} {
				old, err := workbooks.GetReview(context.Background(), state.ContextID, `{"scope":"unlumped"}`)
				if err != nil {
					t.Fatal(err)
				}
				current, err := preferences.GetLongVegetationGroupPreferences(context.Background(), state.ContextID)
				if err != nil {
					t.Fatal(err)
				}
				result := preferences.SaveLongVegetationGroupPreferences(context.Background(), state.ContextID,
					vegetationGroupRequest(t, current.Values.GroupBy, mode.value))
				if !result.Committed || result.ErrorMessage != "" {
					t.Fatal(result)
				}
				destination := filepath.Join(t.TempDir(), "grouping.xlsx")
				stale, err := workbooks.ExportReviewed(context.Background(), state.ContextID,
					vprotest.WorkbookRequest(t, vegetationWorkbookExportRequest{"unlumped", old.CreatedDate, old.ApprovalHash, destination}))
				if err == nil && (stale == nil || stale.Status != "not-published" || stale.ErrorMessage == "") {
					t.Fatal("changed grouping published stale approval", mode, stale, err)
				}
				if _, err := os.Stat(destination); !os.IsNotExist(err) {
					t.Fatal("stale grouping approval wrote output", err)
				}
				fresh, err := workbooks.GetReview(context.Background(), state.ContextID, `{"scope":"unlumped"}`)
				if err != nil || fresh.ApprovalHash == old.ApprovalHash || fresh.Preview.Settings.Grouping != mode.label {
					t.Fatal("saved grouping did not propagate", fresh, err)
				}
				settings := fresh.Preview.Settings
				settings.Grouping = old.Preview.Settings.Grouping
				if !reflect.DeepEqual(settings, old.Preview.Settings) {
					t.Fatal("grouping Save changed unrelated settings")
				}
			}
			if !reflect.DeepEqual(beforeDB, vprotest.DatabaseBytes(t, private.contexts.Projects.Sqlite.Attachments)) {
				t.Fatal("grouping Save changed data/audits")
			}
		})
	}
}
