package integration

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

func TestSoilDrainageScopedEditsRetainOwnedCatalogueFailures(t *testing.T) {
	t.Parallel()
	service, state := vprotest.ContextServiceFixture(t)
	if err := service.CreatePlot(state.ContextID, vprocore.FS882Header{PlotNumber: "DRNSCOP"}); err != nil {
		t.Fatal(err)
	}
	header, err := service.GetPlot(context.Background(), state.ContextID, "DRNSCOP")
	if err != nil {
		t.Fatal(err)
	}
	code := "w"
	if header.SoilDrainage != nil && *header.SoilDrainage == code {
		code = "r"
	}
	header.SoilDrainage = &code
	service.Plots.ParentCodesError = errors.New("owned drainage reference failure")
	if err := service.UpdatePlot(state.ContextID, *header); err == nil || !strings.Contains(err.Error(), "owned drainage reference failure") {
		t.Fatal("scoped operation bypassed the owned catalogue error", err)
	}
}

func TestSoilDrainageCanonicalMembershipAllRoutesAndRawUnicode(t *testing.T) {
	t.Parallel()
	s, db := vprotest.HeaderFixture(t)
	h := vprocore.FS882Header{PlotNumber: "DRAIN", SoilDrainage: vprotest.QualityString("w")}
	if err := s.CreatePlot(h); err != nil {
		t.Fatal(err)
	}
	rows, err := s.DrainageChoices()
	if err != nil || len(rows) != 14 {
		t.Fatal("frozen drainage definitions changed", len(rows), err)
	}
	for _, row := range rows {
		if !row.Selectable {
			continue
		}
		h.SoilDrainage = row.Code
		if err := s.UpdatePlot(h); err != nil {
			t.Fatal("canonical Item rejected", *row.Code, err)
		}
	}
	before := vprotest.SubstrateSnapshot(t, db)
	for _, value := range []string{"", " ", "     ", "abcdef", "1234\U0001F600", "w\x00", string([]byte{0xff})} {
		next := h
		next.SoilDrainage = &value
		for _, save := range []func(vprocore.FS882Header) error{s.UpdatePlot, s.SavePlot} {
			if err := save(next); err == nil {
				t.Fatal("physically invalid SoilDrainage accepted", value)
			}
			vprotest.AssertSubstrateSnapshot(t, db, before)
		}
		next.PlotNumber = "DRAIN-NEW"
		if err := s.CreatePlot(next); err == nil {
			t.Fatal("physically invalid SoilDrainage created", value)
		}
		vprotest.AssertSubstrateSnapshot(t, db, before)
	}
	for _, raw := range []string{`"\ud800"`, `"\udfff"`, `"\ud800\u0041"`} {
		header := vprocore.FS882Header{PlotNumber: "unchanged"}
		if err := json.Unmarshal([]byte(`{"SOILDRAINAGE":`+raw+`,"soilDrainage":"w"}`), &header); err == nil || header.PlotNumber != "unchanged" {
			t.Fatal("duplicate-key malformed Unicode was repaired")
		}
	}
}

func TestSoilDrainageCustomCodesAndCanonicalNormalization(t *testing.T) {
	t.Parallel()
	s, db := vprotest.HeaderFixture(t)
	s.SetAuditStrength(3)

	// (a) Custom non-standard SoilDrainage codes within 5 UTF-16 units save verbatim.
	h := vprocore.FS882Header{PlotNumber: "DRNCUST", SoilDrainage: vprotest.QualityString("pax")}
	if err := s.CreatePlot(h); err != nil {
		t.Fatalf("CreatePlot rejected custom SoilDrainage code: %v", err)
	}
	got, err := s.GetPlot("DRNCUST")
	if err != nil || got.SoilDrainage == nil || *got.SoilDrainage != "pax" {
		t.Fatalf("custom SoilDrainage code did not persist verbatim: %#v %v", got, err)
	}
	for _, custom := range []string{"C1", "?????", "123\U0001F600", "D-99"} {
		h.SoilDrainage = vprotest.QualityString(custom)
		if err := s.UpdatePlot(h); err != nil {
			t.Fatalf("UpdatePlot rejected custom SoilDrainage %q: %v", custom, err)
		}
		got, err := s.GetPlot("DRNCUST")
		if err != nil || got.SoilDrainage == nil || *got.SoilDrainage != custom {
			t.Fatalf("custom SoilDrainage %q did not persist verbatim: %#v %v", custom, got, err)
		}
	}

	// (b) Known SoilDrainage codes normalize case-insensitively to canonical items on Create, Update, and Save.
	norm := vprocore.FS882Header{PlotNumber: "DRNNORM", SoilDrainage: vprotest.QualityString("W")}
	if err := s.CreatePlot(norm); err != nil {
		t.Fatalf("CreatePlot rejected case-variant SoilDrainage: %v", err)
	}
	got, err = s.GetPlot("DRNNORM")
	if err != nil || got.SoilDrainage == nil || *got.SoilDrainage != "w" {
		t.Fatalf("CreatePlot did not normalize SoilDrainage 'W' -> 'w': %#v %v", got, err)
	}
	auditsBefore := vprotest.AuditCount(t, db, "DRNNORM")
	got.SoilDrainage = vprotest.QualityString("W")
	if err := s.UpdatePlot(*got); err != nil {
		t.Fatalf("UpdatePlot case-only canonical noop failed: %v", err)
	}
	if vprotest.AuditCount(t, db, "DRNNORM") != auditsBefore {
		t.Fatalf("canonical case-only noop emitted unexpected audit")
	}
	for raw, want := range map[string]string{"PA": "pa", "Pa": "pa", " w": "w", "w ": "w", "HU": "hu"} {
		got.SoilDrainage = vprotest.QualityString(raw)
		if err := s.SavePlot(*got); err != nil {
			t.Fatalf("SavePlot rejected case-variant SoilDrainage %q: %v", raw, err)
		}
		reloaded, err := s.GetPlot("DRNNORM")
		if err != nil || reloaded.SoilDrainage == nil || *reloaded.SoilDrainage != want {
			t.Fatalf("SoilDrainage %q normalized to %#v, want %q (err=%v)", raw, reloaded, want, err)
		}
		got = reloaded
	}

	// (c) Over-length (> 5 UTF-16 units) and whitespace-only values remain strictly rejected.
	before := vprotest.SubstrateSnapshot(t, db)
	for _, bad := range []string{"", " ", "     ", "abcdef", "1234\U0001F600", string([]byte{0xff})} {
		attempt := *got
		attempt.SoilDrainage = vprotest.QualityString(bad)
		if err := s.UpdatePlot(attempt); err == nil || !strings.Contains(err.Error(), "SoilDrainage") {
			t.Fatalf("invalid SoilDrainage %q accepted: %v", bad, err)
		}
		vprotest.AssertSubstrateSnapshot(t, db, before)
	}
}

func TestSoilDrainageHistoricalOmissionAvailabilityAndAuditRollback(t *testing.T) {
	t.Parallel()
	s, db := vprotest.HeaderFixture(t)
	h := vprocore.FS882Header{PlotNumber: "DRAIN-HISTORY"}
	if err := s.CreatePlot(h); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE Sample_Env SET SoilDrainage='historical-long' WHERE PlotNumber='DRAIN-HISTORY';
      CREATE TRIGGER drainage_unchanged BEFORE UPDATE OF SoilDrainage ON Sample_Env BEGIN SELECT RAISE(ABORT,'unchanged drainage assigned'); END`); err != nil {
		t.Fatal(err)
	}
	stored, err := s.GetPlot(h.PlotNumber)
	if err != nil {
		t.Fatal(err)
	}
	s.ParentCodesError = errors.New("drainage reference unavailable")
	stored.OfficeNotes = vprotest.QualityString("unrelated")
	if err := s.UpdatePlot(*stored); err != nil {
		t.Fatal("historical value was reassigned or needed reference availability", err)
	}
	if _, err := db.Exec(`DROP TRIGGER drainage_unchanged`); err != nil {
		t.Fatal(err)
	}
	before := vprotest.SubstrateSnapshot(t, db)
	stored.SoilDrainage = vprotest.QualityString("w")
	if err := s.UpdatePlot(*stored); err == nil || !strings.Contains(err.Error(), "drainage reference unavailable") {
		t.Fatal("new member bypassed reference failure", err)
	}
	vprotest.AssertSubstrateSnapshot(t, db, before)
	stored.SoilDrainage = nil
	if err := s.UpdatePlot(*stored); err != nil {
		t.Fatal("NULL incorrectly requires membership", err)
	}
	s.ParentCodesError = nil
	stored.SoilDrainage = vprotest.QualityString("w")
	if _, err := db.Exec(`CREATE TRIGGER drainage_audit_reject BEFORE INSERT ON Sample_Audit WHEN NEW.EditField='SoilDrainage' BEGIN SELECT RAISE(ABORT,'drainage audit rollback'); END`); err != nil {
		t.Fatal(err)
	}
	before = vprotest.SubstrateSnapshot(t, db)
	if err := s.UpdatePlot(*stored); err == nil || !strings.Contains(err.Error(), "drainage audit rollback") {
		t.Fatal("audit failure did not reject save", err)
	}
	vprotest.AssertSubstrateSnapshot(t, db, before)
	if _, err := db.Exec(`DROP TRIGGER drainage_audit_reject`); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdatePlot(*stored); err != nil {
		t.Fatal("retry rejected", err)
	}
}

func TestSoilDrainageRestoreAliasesEnforceMembershipAndNull(t *testing.T) {
	t.Parallel()
	for _, alias := range []string{"_Env", "Sample_Env"} {
		t.Run(alias, func(t *testing.T) {
			t.Parallel()
			s, db := restoreFixture(t)
			if _, err := db.Exec(`UPDATE Sample_Env SET SoilDrainage='r' WHERE PlotNumber='CHILD1'`); err != nil {
				t.Fatal(err)
			}
			bad := restoreAuditFixture(t, db, "CHILD1", alias, "SoilDrainage", nil, "abcdef", "r")
			before := vprotest.SubstrateSnapshot(t, db)
			if _, err := s.RestoreSelectedAuditRecords("CHILD1", []string{bad}, vprocore.AuditRestorePrune); err == nil || !strings.Contains(err.Error(), "SoilDrainage") {
				t.Fatal("restore alias bypassed SoilDrainage physical length bound", err)
			}
			vprotest.AssertSubstrateSnapshot(t, db, before)
			if _, err := db.Exec(`DELETE FROM Sample_Audit WHERE rowid=?`, bad); err != nil {
				t.Fatal(err)
			}
			custom := restoreAuditFixture(t, db, "CHILD1", alias, "SoilDrainage", nil, "pax", "r")
			if _, err := s.RestoreSelectedAuditRecords("CHILD1", []string{custom}, vprocore.AuditRestorePrune); err != nil {
				t.Fatal("custom SoilDrainage restoration rejected", err)
			}
			assertRestoreField(t, db, "Env", "SoilDrainage", "CHILD1", nil, "pax")
			good := restoreAuditFixture(t, db, "CHILD1", alias, "SoilDrainage", nil, "w", "pax")
			if _, err := s.RestoreSelectedAuditRecords("CHILD1", []string{good}, vprocore.AuditRestorePrune); err != nil {
				t.Fatal("canonical restoration rejected", err)
			}
			assertRestoreField(t, db, "Env", "SoilDrainage", "CHILD1", nil, "w")
			clear := restoreAuditFixture(t, db, "CHILD1", alias, "SoilDrainage", nil, nil, "w")
			s.ParentCodesError = errors.New("unavailable")
			if _, err := s.RestoreSelectedAuditRecords("CHILD1", []string{clear}, vprocore.AuditRestorePrune); err != nil {
				t.Fatal("NULL restoration requires reference", err)
			}
		})
	}
}
