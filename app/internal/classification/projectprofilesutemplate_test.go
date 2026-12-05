package classification

import (
	"context"
	"database/sql"
	"testing"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

func TestProfileSURejectsChangedPhysicalTemplateWithoutRepair(t *testing.T) {
	t.Parallel()
	for _, change := range []string{
		`DROP INDEX uidx_USysSuTable_PlotNumber`,
		`ALTER TABLE USysSuTable ADD COLUMN Extra TEXT`,
		`INSERT INTO USysSuTable(PlotNumber) VALUES('A')`,
		`DROP TABLE USysSuTable; CREATE TABLE USysSuTable(PlotNumber VARCHAR DEFAULT 'A',SiteUnit VARCHAR);
		 CREATE UNIQUE INDEX uidx_USysSuTable_PlotNumber ON USysSuTable(PlotNumber);
		 CREATE INDEX idx_USysSuTable_SiteUnit ON USysSuTable(SiteUnit)`,
		`DROP TABLE USysSuTable; CREATE VIEW USysSuTable AS SELECT PlotNumber,SiteUnit FROM Sample_SU`,
		`DROP TABLE USysSuTable;
		 CREATE TABLE "USysSuTable" ("PlotNumber" VARCHAR CHECK(length(PlotNumber)<3),"SiteUnit" VARCHAR);
		 CREATE UNIQUE INDEX uidx_USysSuTable_PlotNumber ON USysSuTable(PlotNumber);
		 CREATE INDEX idx_USysSuTable_SiteUnit ON USysSuTable(SiteUnit)`,
	} {
		t.Run(change, func(t *testing.T) {
			t.Parallel()
			service, state, request := profileSUFixture(t)
			db, err := sql.Open("sqlite3", sqlutil.SqliteFileURI(service.Projects.Sqlite.Attachments["VPro64"], "rw"))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if _, err := db.Exec(change); err != nil {
				t.Fatal(err)
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			before := vprotest.DatabaseBytes(t, service.Projects.Sqlite.Attachments)
			if _, err := ReviewProjectPlotProfileSU(service, context.Background(), state.ContextID, request.Review.Filter); err == nil {
				t.Fatal("altered/unavailable template silently repaired or offered")
			}
			if _, err := SaveProjectPlotProfileSU(service, context.Background(), state.ContextID, request); err == nil {
				t.Fatal("old template snapshot authorized destination creation")
			}
			vprotest.AssertProfileSUFiles(t, service, before)
		})
	}
}
