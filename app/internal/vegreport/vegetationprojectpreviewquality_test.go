package vegreport

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"testing"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

func TestProjectOwnedPreviewQualityRetainsOriginalSUAndExistencePruning(t *testing.T) {
	t.Parallel()
	for _, external := range []bool{false, true} {
		service, state, scope := projectPreviewFixture(t, external, false, false)
		ctx := context.Background()
		owner := service.contexts.Projects.Sqlite
		project, err := sql.Open("sqlite3", sqlutil.SqliteFileURI(state.ProjectPath, "rw"))
		if err != nil {
			t.Fatal(err)
		}
		_, err = project.Exec(`DELETE FROM Sample_Env WHERE rowid=2; DELETE FROM Sample_Admin WHERE rowid=2`)
		if err = errors.Join(err, project.Close()); err != nil {
			t.Fatal(err)
		}
		lists, err := sql.Open("sqlite3", sqlutil.SqliteFileURI(owner.Attachments["VLists"], "rw"))
		if err != nil {
			t.Fatal(err)
		}
		_, err = lists.Exec(`DELETE FROM USysTableOfLists WHERE ListName='DataQuality';
			INSERT INTO USysTableOfLists(ListName,Item,ItemOrder)
			VALUES('DataQuality','Poor',1),('DataQuality','Fair',2),('DataQuality','Good',3),('DataQuality','Good',3)`)
		if err = errors.Join(err, lists.Close()); err != nil {
			t.Fatal(err)
		}
		if err := service.contexts.Projects.Preferences.Update("ReportOptions", map[string]any{
			"DataQualityFilterEnforceLV": true,
			"DataQualityFilterSiteLV":    "Good", "DataQualityFilterVegLV": "Good", "DataQualityFilterSoilLV": "Good",
		}); err != nil {
			t.Fatal(err)
		}
		scope, err = service.BuildLongVegetationProjectScope(ctx, state.ContextID, scope.Revision)
		if err != nil {
			t.Fatal(err)
		}
		before := vprotest.DatabaseBytes(t, owner.Attachments)
		preview, err := service.PreviewLongVegetationProject(ctx, state.ContextID, projectReadJSON(t, scope))
		if err != nil || preview.Preview.Report.Quality == nil ||
			len(preview.Preview.Report.Quality.Occurrences) != 8 || len(preview.Preview.Report.ProjectUnits) != 1 ||
			len(preview.Preview.Report.Units) != 1 || preview.Preview.Report.Units[0].NumPlots != 1 ||
			len(preview.Scope.Build.ProjectTuples) != 2 {
			t.Fatal("original full project Build must stay separate from QCLV existence-pruned output", preview, err)
		}
		if *preview.Preview.Report.ProjectUnits[0].PlotNumber.Text != "108050" ||
			len(preview.Preview.Report.Units[0].MembershipIDs) != 0 {
			t.Fatal("quality fanout changed project unit identity or denominator", preview)
		}
		vprotest.AssertProfileSUFiles(t, service.contexts, before)
	}
}

func TestProjectOwnedPreviewStaleScopeAndRetiredContextRemainUnavailable(t *testing.T) {
	t.Parallel()
	service, state, scope := projectPreviewFixture(t, true, true, false)
	ctx := context.Background()
	request := projectReadJSON(t, scope)
	if _, err := service.SetLongVegetationReportScope(ctx, state.ContextID,
		projectScopeRequestJSON(t, scope.Revision, vprocore.VegetationProjectAllScope)); err != nil {
		t.Fatal(err)
	}
	if preview, err := service.PreviewLongVegetationProject(ctx, state.ContextID, request); err == nil || !reflect.DeepEqual(preview, LongVegetationProjectPreview{}) {
		t.Fatal("old project source2 request passed under source3 intent", preview, err)
	}
	if _, err := service.contexts.SwitchContext(state.ContextID, vprotest.ContextSelection(state)); err != nil {
		t.Fatal(err)
	}
	if preview, err := service.PreviewLongVegetationProject(ctx, state.ContextID, request); err == nil || !reflect.DeepEqual(preview, LongVegetationProjectPreview{}) {
		t.Fatal("retired owner supplied project report under old Build", preview, err)
	}
}
