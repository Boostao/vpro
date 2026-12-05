package diagnostics

import (
	"context"
	"testing"

	"github.com/boostao/vpro/app/internal/sqlutil"
)

func TestLoadUnitLongNamesForOwner_DoesNotPoisonCacheOnErrorOrStampDrift(t *testing.T) {
	env := buildSynthesisFixture(t, 0)
	owner := env.service.Projects.Sqlite

	// Reset package cache so this test observes cold-cache behavior deterministically.
	diagCatalogCacheMu.Lock()
	cachedUnitNamesMap = nil
	cachedUnitNamesKey = supportFileStampKey{}
	diagCatalogCacheMu.Unlock()

	preStamp, preOK := buildSupportStampKey(owner)
	if !preOK {
		t.Fatal("expected valid support stamp key")
	}

	// 1. Canceled context must return an error and must NOT populate cachedUnitNamesMap.
	tx, err := owner.BeginReadSnapshot(env.ctx)
	if err != nil {
		t.Fatalf("BeginReadSnapshot: %v", err)
	}
	canceledCtx, cancel := context.WithCancel(env.ctx)
	cancel()
	if _, err := loadUnitLongNamesForOwner(canceledCtx, tx, owner, preStamp, preOK); err == nil {
		_ = tx.Rollback()
		t.Fatal("expected error from loadUnitLongNamesForOwner with canceled context")
	}
	_ = tx.Rollback()

	diagCatalogCacheMu.Lock()
	poisoned := cachedUnitNamesMap != nil
	diagCatalogCacheMu.Unlock()
	if poisoned {
		t.Fatal("cachedUnitNamesMap was poisoned after failed query")
	}

	// 2. If support DB changes after preTxStamp, result is returned without caching under stale stamp.
	tx2, err := owner.BeginReadSnapshot(env.ctx)
	if err != nil {
		t.Fatalf("BeginReadSnapshot(2): %v", err)
	}
	staleStamp := preStamp
	staleStamp.vuser.mtimeNano--
	names, err := loadUnitLongNamesForOwner(env.ctx, tx2, owner, staleStamp, true)
	_ = tx2.Rollback()
	if err != nil {
		t.Fatalf("loadUnitLongNamesForOwner with stale preTxStamp failed: %v", err)
	}
	if len(names) == 0 {
		t.Fatal("expected MasterSiteUnitList unit long names from VLists")
	}
	diagCatalogCacheMu.Lock()
	cachedAfterDrift := cachedUnitNamesMap != nil
	diagCatalogCacheMu.Unlock()
	if cachedAfterDrift {
		t.Fatal("cachedUnitNamesMap must not store results when postStamp != preTxStamp")
	}

	// 3. Matching pre/post stamp caches cleanly.
	tx3, err := owner.BeginReadSnapshot(env.ctx)
	if err != nil {
		t.Fatalf("BeginReadSnapshot(3): %v", err)
	}
	freshStamp, freshOK := buildSupportStampKey(owner)
	names2, err := loadUnitLongNamesForOwner(env.ctx, tx3, owner, freshStamp, freshOK)
	_ = tx3.Rollback()
	if err != nil {
		t.Fatalf("loadUnitLongNamesForOwner fresh failed: %v", err)
	}
	if len(names2) == 0 {
		t.Fatal("expected unit long names on clean load")
	}
	diagCatalogCacheMu.Lock()
	cachedOK := cachedUnitNamesMap != nil && cachedUnitNamesKey == freshStamp
	diagCatalogCacheMu.Unlock()
	if !cachedOK {
		t.Fatal("expected cachedUnitNamesMap to be populated when pre and post stamps match")
	}
}

func TestReadSynthesisUndoStatus_FailClosedOnCanceledContext(t *testing.T) {
	env := buildSynthesisFixture(t, 0)

	// Perform a reassignment so __VPRO_SynthesisSUHistory contains an active undoable record.
	_, err := ReassignSynthesisPlotUnit(env.ctx, env.service, env.state.ContextID, ReassignSynthesisPlotRequest{
		PlotNumber:     "00337",
		TargetSiteUnit: "CWHvm1/05",
		Options:        SynthesisOptions{},
	})
	if err != nil {
		t.Fatalf("ReassignSynthesisPlotUnit failed: %v", err)
	}

	owner := env.service.Projects.Sqlite
	tx, err := owner.BeginReadSnapshot(env.ctx)
	if err != nil {
		t.Fatalf("BeginReadSnapshot: %v", err)
	}
	defer tx.Rollback()

	// Normal context sees the undo entry.
	canUndo, depth, latest := readSynthesisUndoStatus(env.ctx, tx, owner.Selection.SU)
	if !canUndo || depth != 1 || latest == nil {
		t.Fatalf("expected active undo entry, got canUndo=%v depth=%d latest=%+v", canUndo, depth, latest)
	}

	// Canceled context must fail closed rather than returning partial stack state.
	canceledCtx, cancel := context.WithCancel(env.ctx)
	cancel()
	canUndo, depth, latest = readSynthesisUndoStatus(canceledCtx, tx, owner.Selection.SU)
	if canUndo || depth != 0 || latest != nil {
		t.Fatalf("expected fail-closed undo status on canceled ctx, got canUndo=%v depth=%d latest=%+v", canUndo, depth, latest)
	}
	_ = tx.Rollback()

	// Mid-scan rows.Err() after row 1 (an active reassignment) must fail closed rather than falsely
	// reporting canUndo=true when a subsequent undo row could not be scanned.
	rwDB, err := sqlutil.OpenWALWriteSQLite(env.state.ProjectPath)
	if err != nil {
		t.Fatalf("open project rw: %v", err)
	}
	var existingRow1 string
	if err := rwDB.QueryRow(`SELECT Proposal FROM "__VPRO_SynthesisSUHistory" WHERE ID = 1`).Scan(&existingRow1); err != nil {
		_ = rwDB.Close()
		t.Fatalf("read row 1 proposal: %v", err)
	}
	if _, err := rwDB.Exec(`
		DROP TABLE "__VPRO_SynthesisSUHistory";
		CREATE TABLE "__VPRO_SynthesisSUHistory" (
			ID INTEGER PRIMARY KEY,
			Created TEXT NOT NULL,
			RawBlob TEXT NOT NULL
		);
		INSERT INTO "__VPRO_SynthesisSUHistory" (ID, Created, RawBlob) VALUES
			(1, '2026-12-05T00:00:00Z', ?),
			(2, '2026-12-05T00:00:01Z', '{malformed-json');
		ALTER TABLE "__VPRO_SynthesisSUHistory"
			ADD COLUMN Proposal TEXT GENERATED ALWAYS AS (json(RawBlob)) VIRTUAL;
	`, existingRow1); err != nil {
		_ = rwDB.Close()
		t.Fatalf("seed mid-scan failing history table: %v", err)
	}
	if err := rwDB.Close(); err != nil {
		t.Fatalf("close project rw: %v", err)
	}

	txMid, err := owner.BeginReadSnapshot(env.ctx)
	if err != nil {
		t.Fatalf("BeginReadSnapshot mid-scan: %v", err)
	}
	defer txMid.Rollback()
	canUndo, depth, latest = readSynthesisUndoStatus(env.ctx, txMid, owner.Selection.SU)
	if canUndo || depth != 0 || latest != nil {
		t.Fatalf("expected fail-closed undo status on mid-scan rows.Err(), got canUndo=%v depth=%d latest=%+v", canUndo, depth, latest)
	}
}

func TestLoadFullSpeciesCatalogAndListLumpTables_PropagateContextCancel(t *testing.T) {
	env := buildSynthesisFixture(t, 0)
	owner := env.service.Projects.Sqlite

	canceledCtx, cancel := context.WithCancel(env.ctx)
	cancel()

	if _, err := ListSynthesisLumpTables(canceledCtx, env.service, env.state.ContextID); err == nil {
		t.Fatal("expected ListSynthesisLumpTables to fail on canceled context")
	}

	tx, err := owner.BeginReadSnapshot(env.ctx)
	if err != nil {
		t.Fatalf("BeginReadSnapshot: %v", err)
	}
	_, loadErr := loadFullSpeciesCatalog(canceledCtx, tx)
	_ = tx.Rollback()
	if loadErr == nil {
		t.Fatal("expected loadFullSpeciesCatalog to fail on canceled context")
	}

	// Verify ListSynthesisLumpTables counts mixed Access booleans accurately when ctx is active.
	rwDB, err := sqlutil.OpenWALWriteSQLite(env.state.ProjectPath)
	if err != nil {
		t.Fatalf("open project rw: %v", err)
	}
	if _, err := rwDB.Exec(`
		CREATE TABLE "MixedBool_Lump" ("LumpCode" TEXT, "SppCode" TEXT, "Use" ANY);
		INSERT INTO "MixedBool_Lump" VALUES ('L1', 'S1', -1), ('L1', 'S2', 'true'), ('L1', 'S3', '-1'), ('L1', 'S4', 'false'), ('L1', 'S5', NULL);
	`); err != nil {
		_ = rwDB.Close()
		t.Fatalf("create MixedBool_Lump: %v", err)
	}
	if err := rwDB.Close(); err != nil {
		t.Fatalf("close project rw: %v", err)
	}

	lumps, err := ListSynthesisLumpTables(env.ctx, env.service, env.state.ContextID)
	if err != nil {
		t.Fatalf("ListSynthesisLumpTables failed: %v", err)
	}
	found := false
	for _, opt := range lumps {
		if opt.TableName == "MixedBool_Lump" {
			found = true
			if opt.RowCount != 5 || opt.ActiveCount != 3 {
				t.Fatalf("expected MixedBool_Lump RowCount=5 ActiveCount=3, got %+v", opt)
			}
		}
	}
	if !found {
		t.Fatalf("expected MixedBool_Lump in ListSynthesisLumpTables, got %+v", lumps)
	}
}
