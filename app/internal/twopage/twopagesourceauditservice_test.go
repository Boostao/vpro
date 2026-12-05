package twopage

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
	"github.com/mattn/go-sqlite3"
)

func sourceAuditFixture(t *testing.T, external bool, affinity string) (*TwoPageSourceAuditService, vprocore.ProjectState, *sql.DB) {
	t.Helper()
	var (
		contexts *vprocore.ContextService
		state    vprocore.ProjectState
		db       *sql.DB
	)
	if affinity == "TEXT" {
		tpl, err := twopageTemplatesOnce()
		if err != nil {
			t.Fatal(err)
		}
		var extSU []byte
		if external {
			extSU = tpl.externalReportSU
		}
		contexts, state = vprotest.StageContextServiceFixture(t, vprotest.StagedFixtureOptions{
			SampleBytes:     tpl.sourceAuditSample[external],
			SUName:          "Report",
			ExternalSUBytes: extSU,
			FamilyOverrides: map[string][]byte{"VLists": tpl.compactVLists},
		})
		db = openProjectRW(t, contexts)
	} else {
		contexts, state, db = twopageSoilReadFixture(t, external, "TEXT")
		if _, err := db.Exec(`DROP TABLE IF EXISTS Sample_Audit;
			CREATE TABLE Sample_Audit(Project TEXT,User,PlotNumber ` + affinity + `,
			"Table",EditField,EditWhen,BeforeEdit,AfterEdit,Restore,Flag,ID)`); err != nil {
			t.Fatal(err)
		}
	}
	service, err := NewTwoPageSourceAuditService(contexts)
	if err != nil {
		t.Fatal(err)
	}
	return service, state, db
}

func TestTwoPageSourceAuditTypedRowsOrderAndZeroWrites(t *testing.T) {
	t.Parallel()
	for _, external := range []bool{false, true} {
		t.Run(map[bool]string{false: "embedded", true: "external"}[external], func(t *testing.T) {
			t.Parallel()
			service, state, db := sourceAuditFixture(t, external, "TEXT")
			if _, err := db.Exec(`INSERT INTO Sample_Audit VALUES
				('Sample','historical','108050','_Env','Latitude','2020-02-01',NULL,'',-1,0,NULL),
				('Sample','','108050','_Veg','Species','2020-01-01','',NULL,0,-1,-2147483648),
				('Sample',NULL,'108050','_Veg','Species','2020-01-01',X'FF00',2.5,NULL,NULL,'01'),
				('Sample','outside','other','_Env','Latitude',NULL,NULL,NULL,0,0,NULL)`); err != nil {
				t.Fatal(err)
			}
			before := vprotest.DatabaseBytes(t, service.contexts.Projects.Sqlite.Attachments)
			for _, form := range []string{"FS882-8x6XL", "FS882-8x6XL-CHARS"} {
				got, err := service.GetOriginal(context.Background(), state.ContextID, "108050", form)
				if err != nil {
					t.Fatal(err)
				}
				if got.ContextID != state.ContextID || got.Project != "Sample" || got.Plot != "108050" ||
					got.Form != form || got.RecordSource != "UsysAuditTrail" || got.Table != "Sample_Audit" {
					t.Fatalf("source ownership = %+v", got)
				}
				ids := []string{}
				for _, row := range got.Records.Rows {
					ids = append(ids, row.RowID)
				}
				if !reflect.DeepEqual(ids, []string{"2", "3", "1"}) {
					t.Fatalf("source ascending storage order/tie identity = %v", ids)
				}
				row := got.Records.Rows[2].Cells
				if row[6].Storage != "null" || !reflect.DeepEqual(row[7], vprotest.MetadataText("")) ||
					!reflect.DeepEqual(row[8], vprotest.MetadataInteger("-1")) || !reflect.DeepEqual(row[9], vprotest.MetadataInteger("0")) ||
					row[10].Storage != "null" {
					t.Fatalf("before/after/BOOLEAN/ID distinctions = %+v", row)
				}
				if !reflect.DeepEqual(got.Records.Rows[0].Cells[10], vprotest.MetadataInteger("-2147483648")) ||
					!reflect.DeepEqual(got.Records.Rows[1].Cells[10], vprotest.MetadataText("01")) ||
					got.Records.Rows[1].Cells[6].Storage != "blob" || *got.Records.Rows[1].Cells[6].BlobHex != "ff00" {
					t.Fatalf("historical tagged physical values = %+v", got.Records.Rows)
				}
			}
			if !reflect.DeepEqual(before, vprotest.DatabaseBytes(t, service.contexts.Projects.Sqlite.Attachments)) {
				t.Fatal("readonly audit changed physical database bytes")
			}
		})
	}
}

func TestTwoPageSourceAuditLiteralScopeAcrossAffinities(t *testing.T) {
	t.Parallel()
	for _, affinity := range []string{"TEXT", "BLOB", "", "INTEGER", "NUMERIC", "REAL"} {
		t.Run(affinity, func(t *testing.T) {
			t.Parallel()
			service, state, db := sourceAuditFixture(t, false, affinity)
			if _, err := db.Exec(`INSERT INTO Sample_Audit(Project,PlotNumber,EditWhen) VALUES
				('Sample','108050','a'),('Sample',108050,'b'),('Sample',CAST('108050' AS BLOB),'c')`); err != nil {
				t.Fatal(err)
			}
			got, err := service.GetOriginal(context.Background(), state.ContextID, "108050", "FS882-8x6XL")
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]int{"TEXT": 2, "BLOB": 1, "": 1, "INTEGER": 0, "NUMERIC": 0, "REAL": 0}[affinity]
			if len(got.Records.Rows) != want {
				t.Fatalf("literal storage scope returned %d rows, want %d", len(got.Records.Rows), want)
			}
		})
	}
}

func TestTwoPageSourceAuditGuardsAndCorrection(t *testing.T) {
	t.Parallel()
	for _, failure := range []string{"foreign", "malformed", "schema", "view", "hidden", "shadow"} {
		t.Run(failure, func(t *testing.T) {
			t.Parallel()
			service, state, db := sourceAuditFixture(t, false, "TEXT")
			if _, err := db.Exec(`INSERT INTO Sample_Audit(Project,PlotNumber) VALUES('Sample','108050')`); err != nil {
				t.Fatal(err)
			}
			sqlText := map[string]string{
				"foreign":   `UPDATE Sample_Audit SET Project='Other'`,
				"malformed": `UPDATE Sample_Audit SET BeforeEdit=CAST(X'FF' AS TEXT)`,
				"schema":    `ALTER TABLE Sample_Audit RENAME COLUMN AfterEdit TO Unavailable`,
				"view":      `ALTER TABLE Sample_Audit RENAME TO Archived_Audit; CREATE VIEW Sample_Audit AS SELECT * FROM Archived_Audit`,
				"hidden":    `ALTER TABLE Sample_Audit ADD COLUMN Hidden TEXT GENERATED ALWAYS AS ('hidden') VIRTUAL`,
				"shadow":    `ALTER TABLE Sample_Audit RENAME TO Sample_Audit_orig; CREATE TABLE Sample_Audit AS SELECT *, 'x' AS rowid FROM Sample_Audit_orig`,
			}[failure]
			if _, err := db.Exec(sqlText); err != nil {
				t.Fatal(err)
			}
			if got, err := service.GetOriginal(context.Background(), state.ContextID, "108050", "FS882-8x6XL"); err == nil || got != nil {
				t.Fatalf("invalid source crossed audit boundary: %+v, %v", got, err)
			}
			if failure == "malformed" {
				if _, err := db.Exec(`UPDATE Sample_Audit SET BeforeEdit=''`); err != nil {
					t.Fatal(err)
				}
				got, err := service.GetOriginal(context.Background(), state.ContextID, "108050", "FS882-8x6XL")
				if err != nil || !reflect.DeepEqual(got.Records.Rows[0].Cells[6], vprotest.MetadataText("")) {
					t.Fatalf("corrected source cannot retry: %+v, %v", got, err)
				}
			}
		})
	}
	service, state, _ := sourceAuditFixture(t, false, "TEXT")
	for _, request := range []struct{ context, plot, form string }{
		{"stale", "108050", "FS882-8x6XL"}, {state.ContextID, "outside", "FS882-8x6XL"},
		{state.ContextID, "", "FS882-8x6XL"}, {state.ContextID, "\xff", "FS882-8x6XL"},
		{state.ContextID, "108050", "FS882-6x4XL"},
	} {
		if got, err := service.GetOriginal(context.Background(), request.context, request.plot, request.form); err == nil || got != nil {
			t.Fatalf("invalid request inherited read ownership: %+v, %v", got, err)
		}
	}
	if _, err := NewTwoPageSourceAuditService(nil); err == nil {
		t.Fatal("nil context owner accepted")
	}
}

func TestTwoPageSourceAuditInFlightCancellationRetainsOwnedCoordinator(t *testing.T) {
	t.Parallel()
	service, state, _ := sourceAuditFixture(t, false, "TEXT")
	owner := service.contexts.Projects.Sqlite
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	if err := owner.CoordinatorWhileLocked().Raw(func(driver any) error {
		conn, ok := driver.(*sqlite3.SQLiteConn)
		if !ok {
			return errors.New("audit cancellation fixture requires actual SQLite")
		}

		return conn.RegisterFunc("sourceAuditReadBarrier", func(value any) any {
			once.Do(func() { close(entered) })
			<-release
			return value
		}, false)
	}); err != nil {
		t.Fatal(err)
	}
	var originalView string
	if err := owner.CoordinatorWhileLocked().QueryRowContext(context.Background(), `SELECT sql FROM sqlite_temp_master WHERE name='USysEnv'`).Scan(&originalView); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.CoordinatorWhileLocked().ExecContext(context.Background(), `DROP VIEW USysEnv;
		CREATE TEMP VIEW USysEnv AS SELECT sourceAuditReadBarrier(PlotNumber) PlotNumber FROM project.Sample_Env`); err != nil {
		t.Fatal(err)
	}
	finished := make(chan error, 1)
	go func() {
		got, err := service.GetOriginal(ctx, state.ContextID, "108050", "FS882-8x6XL")
		if got != nil {
			err = errors.Join(err, errors.New("cancelled audit returned data"))
		}
		finished <- err
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("actual audit read did not enter SQLite barrier")
	}
	cancel()
	close(release)
	select {
	case err := <-finished:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("in-flight cancellation = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("audit cancellation did not settle")
	}
	if _, err := owner.CoordinatorWhileLocked().ExecContext(context.Background(), `DROP VIEW USysEnv; `+
		strings.Replace(originalView, "CREATE VIEW", "CREATE TEMP VIEW", 1)); err != nil {
		t.Fatalf("cancelled audit lost pinned coordinator: %v", err)
	}
	if got, err := service.GetOriginal(context.Background(), state.ContextID, "108050", "FS882-8x6XL"); err != nil || got == nil || len(got.Records.Rows) != 0 {
		t.Fatalf("same-context retry after actual cancellation = %+v, %v", got, err)
	}
}
