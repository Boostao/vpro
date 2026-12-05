package classification

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

func profileSUProjectFixture(t *testing.T) (*vprocore.ContextService, vprocore.ProjectState, ProfileSUProjectCreation) {
	t.Helper()
	service, state, file := profileSUFixture(t)
	review, err := ReviewProjectPlotProfileSUInProject(service, context.Background(), state.ContextID, file.Review.Filter)
	if err != nil {
		t.Fatal(err)
	}
	return service, state, ProfileSUProjectCreation{Review: review, Name: "InProject", Confirmed: true}
}

func TestProfileSUProjectPreservesExistingDataDescriptionsAndIndependentSelection(t *testing.T) {
	t.Parallel()
	service, state, request := profileSUProjectFixture(t)
	c, ctx := service.Projects.Sqlite, context.Background()
	files := vprotest.DatabaseBytes(t, c.Attachments)
	config, err := os.ReadFile(service.Projects.Preferences.Path)
	if err != nil {
		t.Fatal(err)
	}
	schema, err := vprocore.ReadSQLiteStorageRows(ctx, c.CoordinatorWhileLocked(), "project", "sqlite_master", "", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	before := map[string]vprocore.ProjectMetadataTable{}
	for _, row := range schema.Rows {
		if row.Cells[0].Text != nil && *row.Cells[0].Text == "table" {
			name := *row.Cells[1].Text
			before[name], err = vprocore.ReadSQLiteStorageRows(ctx, c.CoordinatorWhileLocked(), "project", name, "", nil, "")
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	result, err := SaveProjectPlotProfileSUInProject(service, ctx, state.ContextID, request)
	if err != nil || result.Name != request.Name || result.Path != state.ProjectPath || result.PlotCount != 11 {
		t.Fatal("reviewed existing-project SU not created", result, err)
	}
	if service.Projects.Sqlite != c || service.Projects.ContextID != state.ContextID {
		t.Fatal("SU creation implicitly selected/attached the new table")
	}
	afterConfig, err := os.ReadFile(service.Projects.Preferences.Path)
	if err != nil || !bytes.Equal(config, afterConfig) {
		t.Fatal("SU creation wrote YAML", err)
	}
	afterSchema, err := vprocore.ReadSQLiteStorageRows(ctx, c.CoordinatorWhileLocked(), "project", "sqlite_master", "", nil, "")
	if err != nil || len(afterSchema.Rows) != len(schema.Rows)+4 || !reflect.DeepEqual(schema.Rows, afterSchema.Rows[:len(schema.Rows)]) {
		t.Fatal("existing schema/indexes/views/triggers changed", err)
	}
	for name, original := range before {
		current, err := vprocore.ReadSQLiteStorageRows(ctx, c.CoordinatorWhileLocked(), "project", name, "", nil, "")
		if err != nil || !reflect.DeepEqual(current, original) {
			t.Fatal("existing data/descriptions changed", name, err)
		}
	}
	for role, original := range files {
		if vprocore.SameDesktopPath(c.Attachments[role], state.ProjectPath) {
			continue
		}
		current, err := os.ReadFile(c.Attachments[role])
		if err != nil || !bytes.Equal(current, original) {
			t.Fatal("independent support/source file changed", role, err)
		}
	}
	var raw string
	if err := c.CoordinatorWhileLocked().QueryRowContext(ctx, `SELECT Proposal FROM project.__VPRO_ProfileSUHistory WHERE ID=1`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var saved ProfileSUProjectCreation
	if err := json.Unmarshal([]byte(raw), &saved); err != nil || !reflect.DeepEqual(saved, request) {
		t.Fatal("creation history lost the complete destination/description/source proposal", err)
	}
	next, err := service.SwitchContext(state.ContextID, vprocore.ContextSelection{Project: state.ActiveProject, ProjectPath: state.ProjectPath,
		SU: result.Name, SUPath: result.Path, Hierarchy: state.ActiveHierarchy, HierarchyPath: state.HierarchyPath})
	if err != nil || next.ActiveSU != result.Name {
		t.Fatal("created existing-file SU cannot be selected independently", next, err)
	}
	plots, err := service.Projects.ListPlots(ctx, 0, 25)
	if err != nil || plots.Total != 11 {
		t.Fatal("created existing-file SU cannot filter the selected project", plots, err)
	}
}

func TestProfileSUProjectRejectsStaleTransportDestinationAndCollision(t *testing.T) {
	t.Parallel()
	service, state, request := profileSUProjectFixture(t)
	before := vprotest.DatabaseBytes(t, service.Projects.Sqlite.Attachments)
	for _, alter := range []func(*ProfileSUProjectCreation){
		func(value *ProfileSUProjectCreation) { value.Confirmed = false },
		func(value *ProfileSUProjectCreation) { value.Name = "None" },
		func(value *ProfileSUProjectCreation) { value.Name = "Sample" },
		func(value *ProfileSUProjectCreation) { value.Review.Path = "C:\\foreign.db" },
		func(value *ProfileSUProjectCreation) { value.Review.Project = "Foreign" },
		func(value *ProfileSUProjectCreation) { value.Review.Metadata.Rows = nil },
	} {
		invalid := request
		alter(&invalid)
		if _, err := SaveProjectPlotProfileSUInProject(service, context.Background(), state.ContextID, invalid); err == nil {
			t.Fatal("invalid/stale destination accepted")
		}
	}
	for _, raw := range []string{`{}`, `{"review":null,"name":"Good","confirmed":true}`,
		`{"review":{},"name":"\ud800","confirmed":true}`,
		`{"review":{},"name":"Good","confirmed":true,"overwrite":true}`,
		`{"review":{"su":{},"project":"Sample","path":"C:\\p.db","metadata":{}},"name":"Good","confirmed":true}`} {
		var decoded ProfileSUProjectCreation
		if err := json.Unmarshal([]byte(raw), &decoded); err == nil {
			t.Fatal("partial/repaired/unsupported transport accepted", raw)
		}
	}
	if _, err := SaveProjectPlotProfileSUInProject(service, context.Background(), "stale", request); err == nil {
		t.Fatal("stale context created an SU")
	}
	vprotest.AssertProfileSUFiles(t, service, before)
	db, err := sql.Open("sqlite3", sqlutil.SqliteFileURI(state.ProjectPath, "rw"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE VIEW inproject_su AS SELECT 'Protected' AS PlotNumber`); err != nil {
		t.Fatal(err)
	}
	before = vprotest.DatabaseBytes(t, service.Projects.Sqlite.Attachments)
	if _, err := SaveProjectPlotProfileSUInProject(service, context.Background(), state.ContextID, request); err == nil {
		t.Fatal("case-insensitive view collision replaced an existing object")
	}
	vprotest.AssertProfileSUFiles(t, service, before)
	if _, err := db.Exec(`DROP VIEW inproject_su; CREATE TABLE __VPRO_ProfileSUHistory(Protected TEXT)`); err != nil {
		t.Fatal(err)
	}
	before = vprotest.DatabaseBytes(t, service.Projects.Sqlite.Attachments)
	if _, err := SaveProjectPlotProfileSUInProject(service, context.Background(), state.ContextID, request); err == nil {
		t.Fatal("incompatible history committed staged SU rows/indexes")
	}
	vprotest.AssertProfileSUFiles(t, service, before)
	if _, err := db.Exec(`DROP TABLE __VPRO_ProfileSUHistory`); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveProjectPlotProfileSUInProject(service, context.Background(), state.ContextID, request); err != nil {
		t.Fatal("retained proposal cannot retry", err)
	}
}

func TestProfileSUProjectAppendsIndependentCreationProposals(t *testing.T) {
	t.Parallel()
	service, state, request := profileSUProjectFixture(t)
	ctx := context.Background()
	for _, name := range []string{"First", "Second"} {
		request.Name = name
		if _, err := SaveProjectPlotProfileSUInProject(service, ctx, state.ContextID, request); err != nil {
			t.Fatal("independent creation could not append to retained provenance", name, err)
		}
	}
	rows, err := service.Projects.Sqlite.CoordinatorWhileLocked().QueryContext(ctx, `SELECT ID,Proposal FROM project.__VPRO_ProfileSUHistory ORDER BY ID`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for i, name := range []string{"First", "Second"} {
		if !rows.Next() {
			t.Fatal("missing creation event", name, rows.Err())
		}
		var id int
		var raw string
		if err := rows.Scan(&id, &raw); err != nil {
			t.Fatal(err)
		}
		var saved ProfileSUProjectCreation
		if err := json.Unmarshal([]byte(raw), &saved); err != nil {
			t.Fatal(err)
		}
		request.Name = name
		if id != i+1 || !reflect.DeepEqual(saved, request) {
			t.Fatal("creation event lost its independent identity/proposal", id, name)
		}
	}
	if rows.Next() || rows.Err() != nil {
		t.Fatal("unexpected creation history", rows.Err())
	}
}

func TestProfileSUProjectLateCancellationAndSourceDriftRollBackEverything(t *testing.T) {
	t.Parallel()
	for _, cancelLate := range []bool{true, false} {
		t.Run(fmt.Sprint(cancelLate), func(t *testing.T) {
			t.Parallel()
			service, state, request := profileSUProjectFixture(t)
			before := vprotest.DatabaseBytes(t, service.Projects.Sqlite.Attachments)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			_, err := SaveProfileSUInProject(service, ctx, state.ContextID, request, func(tx *sql.Tx) error {
				var count int
				if err := tx.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM InProject_SU`).Scan(&count); err != nil || count != 11 {
					t.Fatal("late boundary did not observe staged rows", count, err)
				}

				if cancelLate {
					cancel()
					return nil
				}
				_, err := tx.ExecContext(ctx, `UPDATE Sample_Env SET SiteSurveyor='late source change' WHERE PlotNumber='108050'`)
				return err
			})
			if err == nil || cancelLate && !errors.Is(err, context.Canceled) {
				t.Fatal("late cancellation/source drift committed or lost cause", err)
			}
			vprotest.AssertProfileSUFiles(t, service, before)
			if _, err := SaveProjectPlotProfileSUInProject(service, context.Background(), state.ContextID, request); err != nil {
				t.Fatal("retained rolled-back proposal cannot retry", err)
			}
		})
	}
}
