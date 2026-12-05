package classification

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

func TestProjectProfilingExternalProjectAndSelectedSUScopePreserveFiles(t *testing.T) {
	t.Parallel()
	service, old, _ := profileRunFixture(t)
	db, _, release, err := service.Plots.GetActiveDB()
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE Preview_SU(PlotNumber TEXT,SiteUnit TEXT);
		INSERT INTO Preview_SU VALUES('108050','A'),('9003104','A'),('off-project','A');
		PRAGMA wal_checkpoint(PASSIVE)`)
	release()
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(old.ProjectPath)
	if err != nil {
		t.Fatal(err)
	}
	external := filepath.Join(t.TempDir(), "external ' # \u00e9.db")
	if err := os.WriteFile(external, original, 0600); err != nil {
		t.Fatal(err)
	}
	selection := vprotest.ContextSelection(old)
	selection.ProjectPath, selection.SU, selection.SUPath = external, "Preview", external
	state, err := service.SwitchContext(old.ContextID, selection)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	review, err := ReviewProjectPlotProfile(service, ctx, state.ContextID)
	if err != nil {
		t.Fatal(err)
	}
	lump, err := ReviewProjectPlotProfileLump(service, ctx, state.ContextID)
	if err != nil {
		t.Fatal(err)
	}
	files := vprotest.DatabaseBytes(t, service.Projects.Sqlite.Attachments)
	request := ProjectPlotProfileRunRequest{OriginalRules: review.Rules, ProjectLump: &lump}
	for _, combine := range []bool{false, true} {
		request.Subvarieties = combine
		result, err := RunProjectPlotProfile(service, ctx, state.ContextID, request)
		if err != nil || result.TotalPlots != 2 || result.SU != "Preview" ||
			!reflect.DeepEqual(result.PlotNumbers, []string{"108050", "9003104"}) {
			t.Fatal("external owned context/SU scope was broadened or changed", combine, result, err)
		}
	}
	for role, before := range files {
		after, err := os.ReadFile(service.Projects.Sqlite.Attachments[role])
		if err != nil || !bytes.Equal(before, after) {
			t.Fatal("scoped preview changed attached data", role, err)
		}
	}
	after, err := os.ReadFile(old.ProjectPath)
	if err != nil || !bytes.Equal(original, after) {
		t.Fatal("external preview changed the previously selected managed project", err)
	}
}
