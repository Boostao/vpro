package integration

import (
	"database/sql"
	"reflect"
	"testing"

	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

func seedLegacyHeaderClear(t *testing.T, service *vprocore.PlotService, db *sql.DB, header vprocore.FS882Header) {
	t.Helper()
	cleared := vprocore.FS882Header{PlotNumber: header.PlotNumber, SpeciesListComplete: header.SpeciesListComplete}
	if err := service.SavePlot(cleared); err != nil {
		t.Fatal(err)
	}
	// Old NULL-after receipts remain restorable, but the current writer must not create them.
	if _, err := db.Exec(`UPDATE Sample_Env SET SpeciesListComplete=NULL WHERE PlotNumber=?`, header.PlotNumber); err != nil {
		t.Fatal(err)
	}
	restoreAuditFixture(t, db, header.PlotNumber, "_Env", "SpeciesListComplete", nil, *header.SpeciesListComplete, nil)
}

func TestPlotHeader_RestoreAllMappedFields(t *testing.T) {
	t.Parallel()
	for _, qualified := range []bool{false, true} {
		t.Run(map[bool]string{false: "suffix-table", true: "project-table"}[qualified], func(t *testing.T) {
			t.Parallel()
			s, db := vprotest.HeaderFixture(t)
			h := fullHeader("HDRUNDO")
			if err := s.SavePlot(h); err != nil {
				t.Fatal(err)
			}
			seedLegacyHeaderClear(t, s, db, h)
			if _, err := db.Exec(`UPDATE Sample_Audit SET Restore = 1 WHERE PlotNumber = ? AND BeforeEdit IS NOT NULL AND AfterEdit IS NULL`, h.PlotNumber); err != nil {
				t.Fatal(err)
			}
			if qualified {
				if _, err := db.Exec(`UPDATE Sample_Audit SET "Table" = 'Sample' || "Table" WHERE PlotNumber = ? AND Restore = 1`, h.PlotNumber); err != nil {
					t.Fatal(err)
				}
			}
			before := vprotest.AuditCount(t, db, h.PlotNumber)
			if err := s.RestoreAuditRecords(h.PlotNumber, true); err != nil {
				t.Fatal(err)
			}
			got, err := s.GetPlot(h.PlotNumber)
			if err != nil || !reflect.DeepEqual(*got, h) {
				t.Fatalf("header restore roundtrip: %#v %v", got, err)
			}
			if remaining := vprotest.AuditCount(t, db, h.PlotNumber); remaining != before-(len(vprocore.HeaderFields)-2) {
				t.Fatalf("unselected audits removed: before %d remaining %d", before, remaining)
			}
		})
	}
}

func TestPlotHeader_RestoreNullAndRetainAudit(t *testing.T) {
	t.Parallel()
	s, db := vprotest.HeaderFixture(t)
	h := fullHeader("HDRNULL")
	if err := s.SavePlot(h); err != nil {
		t.Fatal(err)
	}
	// Identity rows are not restorable (allowlist); restore the field audits only.
	vprotest.DeleteCreationIdentityAudits(t, db, h.PlotNumber)
	if _, err := db.Exec(`UPDATE Sample_Audit SET Restore = 1 WHERE PlotNumber = ?`, h.PlotNumber); err != nil {
		t.Fatal(err)
	}
	if err := s.RestoreAuditRecords(h.PlotNumber, false); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetPlot(h.PlotNumber)
	if err != nil || !reflect.DeepEqual(*got, vprocore.FS882Header{PlotNumber: h.PlotNumber}) {
		t.Fatalf("initial audit NULL restoration: %#v %v", got, err)
	}
	if count := vprotest.AuditCount(t, db, h.PlotNumber); count != len(vprocore.HeaderFields)-2 {
		t.Fatalf("audit rows not retained: %d", count)
	}
}

func TestPlotHeader_RestoreRollbackAndAllowlist(t *testing.T) {
	t.Parallel()
	for _, failure := range []string{"env-trigger", "identity-field", "unverified-field", "missing-admin"} {
		t.Run(failure, func(t *testing.T) {
			t.Parallel()
			s, db := vprotest.HeaderFixture(t)
			h := fullHeader("HDRREST")
			if err := s.SavePlot(h); err != nil {
				t.Fatal(err)
			}
			seedLegacyHeaderClear(t, s, db, h)
			if _, err := db.Exec(`UPDATE Sample_Audit SET Restore = 1 WHERE PlotNumber = ? AND BeforeEdit IS NOT NULL AND AfterEdit IS NULL`, h.PlotNumber); err != nil {
				t.Fatal(err)
			}
			query := ""
			switch failure {
			case "env-trigger":
				query = `CREATE TRIGGER fail_restore BEFORE UPDATE ON Sample_Env BEGIN SELECT RAISE(ABORT, 'restore Env failure'); END`
			case "identity-field":
				query = `UPDATE Sample_Audit SET EditField = 'PlotNumber' WHERE PlotNumber = 'HDRREST' AND Restore = 1 AND EditField = 'SiteNotes'`
			case "unverified-field":
				query = `UPDATE Sample_Audit SET EditField = 'Location"; SELECT 1; --' WHERE PlotNumber = 'HDRREST' AND Restore = 1 AND EditField = 'SiteNotes'`
			case "missing-admin":
				query = `DELETE FROM Sample_Admin WHERE Plot = 'HDRREST'`
			}
			if _, err := db.Exec(query); err != nil {
				t.Fatal(err)
			}
			before := vprotest.AuditCount(t, db, h.PlotNumber)
			if err := s.RestoreAuditRecords(h.PlotNumber, true); err == nil {
				t.Fatal("expected restore failure")
			}
			if count := vprotest.AuditCount(t, db, h.PlotNumber); count != before {
				t.Fatal("failed restore deleted audits")
			}
			var location, office sql.NullString
			if err := db.QueryRow(`SELECT Location FROM Sample_Env WHERE PlotNumber = ?`, h.PlotNumber).Scan(&location); err != nil {
				t.Fatal(err)
			}
			if location.Valid {
				t.Fatal("failed restore left Env changed")
			}
			if failure != "missing-admin" {
				if err := db.QueryRow(`SELECT OfficeNotes FROM Sample_Admin WHERE Plot = ?`, h.PlotNumber).Scan(&office); err != nil {
					t.Fatal(err)
				}
				if office.Valid {
					t.Fatal("failed restore left Admin changed")
				}
			}
		})
	}
}
