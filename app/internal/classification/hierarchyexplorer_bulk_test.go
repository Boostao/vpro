package classification

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
)

func stateSelectionWithHierarchy(sel vprocore.DesktopSelection, hierarchy, hierarchyPath string) vprocore.ContextSelection {
	return vprocore.ContextSelection{
		Project:       sel.Project,
		ProjectPath:   sel.ProjectPath,
		SU:            sel.SU,
		SUPath:        sel.SUPath,
		Hierarchy:     hierarchy,
		HierarchyPath: hierarchyPath,
	}
}

func TestHierarchyBulkBreaksDirectRecursiveIdempotentAndAudit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	service, state := classificationContextServiceFixture(t)

	created, err := CreateHierarchyTable(ctx, service, state.ContextID, CreateHierarchyTableRequest{
		Name:        "BulkBreak2026",
		Destination: "project",
		Activate:    true,
	})
	if err != nil || !created.Activated {
		t.Fatalf("CreateHierarchyTable: %+v %v", created, err)
	}
	ctxID := created.ContextID

	// Build: Class -> OrderA (already ~), OrderB (plain) -> AssocB1 (plain), AssocB2 (legacy ~~)
	nClass, err := AddHierarchyNode(ctx, service, ctxID, HierarchyAddNodeRequest{Name: "WetlandClass", Level: 2})
	if err != nil {
		t.Fatal(err)
	}
	nOrderA, err := AddHierarchyNode(ctx, service, ctxID, HierarchyAddNodeRequest{Name: "Fens", ParentID: int64PtrTest(nClass.NodeID), Level: 4, IsBreakpoint: true})
	if err != nil {
		t.Fatal(err)
	}
	nOrderB, err := AddHierarchyNode(ctx, service, ctxID, HierarchyAddNodeRequest{Name: "Bogs", ParentID: int64PtrTest(nClass.NodeID), Level: 4})
	if err != nil {
		t.Fatal(err)
	}
	nAssoc1, err := AddHierarchyNode(ctx, service, ctxID, HierarchyAddNodeRequest{Name: "Wb01", ParentID: int64PtrTest(nOrderB.NodeID), Level: 8})
	if err != nil {
		t.Fatal(err)
	}
	nAssoc2, err := AddHierarchyNode(ctx, service, ctxID, HierarchyAddNodeRequest{Name: "Wb02", ParentID: int64PtrTest(nOrderB.NodeID), Level: 8})
	if err != nil {
		t.Fatal(err)
	}

	// Inject a legacy double-tilde row directly to verify normalization without double '~~'.
	db, _, release, err := service.Plots.GetActiveDB()
	if err != nil {
		t.Fatal(err)
	}
	_, execErr := db.Exec(`UPDATE BulkBreak2026_Hierarchy SET Name = '~~Wb02' WHERE ID = ?; PRAGMA wal_checkpoint(PASSIVE)`, nAssoc2.NodeID)
	release()
	if execErr != nil {
		t.Fatal(execErr)
	}

	// 1. Direct children only under Class: sets break on OrderB, leaves OrderA (~Fens) unchanged, does NOT touch Assoc1/Assoc2 or Class!
	res1, err := SetHierarchyBreaksOnChildren(ctx, service, ctxID, SetHierarchyBreaksOnChildrenRequest{
		ParentNodeID: nClass.NodeID,
		SetBreak:     true,
		Recursive:    false,
	})
	if err != nil {
		t.Fatalf("SetHierarchyBreaksOnChildren direct set: %v", err)
	}
	if res1.AffectedRows != 1 || res1.UnchangedRows != 1 || res1.HistoryID <= 0 || res1.AuditRowID <= 0 {
		t.Fatalf("expected 1 updated (Bogs), 1 unchanged (~Fens), positive history/audit IDs; got %+v", res1)
	}

	view1, err := GetHierarchyExplorer(ctx, service, ctxID)
	if err != nil {
		t.Fatal(err)
	}
	byID1 := w1FlatNodeIDs(t, view1)
	if byID1[nClass.NodeID].Name != "WetlandClass" || byID1[nOrderA.NodeID].Name != "~Fens" || byID1[nOrderB.NodeID].Name != "~Bogs" || byID1[nAssoc1.NodeID].Name != "Wb01" {
		t.Fatalf("unexpected names after direct set: class=%q orderA=%q orderB=%q assoc1=%q",
			byID1[nClass.NodeID].Name, byID1[nOrderA.NodeID].Name, byID1[nOrderB.NodeID].Name, byID1[nAssoc1.NodeID].Name)
	}

	// 2. Idempotent re-run on direct children: 0 affected, 2 unchanged, NO double '~~'!
	res2, err := SetHierarchyBreaksOnChildren(ctx, service, ctxID, SetHierarchyBreaksOnChildrenRequest{
		ParentNodeID: nClass.NodeID,
		SetBreak:     true,
		Recursive:    false,
	})
	if err != nil || res2.AffectedRows != 0 || res2.UnchangedRows != 2 {
		t.Fatalf("expected idempotent no-op on re-run, got %+v err=%v", res2, err)
	}

	// 3. Recursive set under Class: sets ~Wb01 and normalizes ~~Wb02 -> ~Wb02 (no double ~~!).
	res3, err := SetHierarchyBreaksOnChildren(ctx, service, ctxID, SetHierarchyBreaksOnChildrenRequest{
		ParentNodeID: nClass.NodeID,
		SetBreak:     true,
		Recursive:    true,
	})
	if err != nil || res3.AffectedRows != 2 || res3.UnchangedRows != 2 {
		t.Fatalf("expected recursive set to update 2 (Wb01, ~~Wb02->~Wb02) and leave 2 unchanged, got %+v err=%v", res3, err)
	}
	view3, err := GetHierarchyExplorer(ctx, service, ctxID)
	if err != nil {
		t.Fatal(err)
	}
	byID3 := w1FlatNodeIDs(t, view3)
	if byID3[nAssoc1.NodeID].Name != "~Wb01" || byID3[nAssoc2.NodeID].Name != "~Wb02" {
		t.Fatalf("expected clean single '~' on descendants, got %q and %q", byID3[nAssoc1.NodeID].Name, byID3[nAssoc2.NodeID].Name)
	}

	// 4. Recursive clear under Class: clears all 4 descendants, leaves Class untouched.
	res4, err := SetHierarchyBreaksOnChildren(ctx, service, ctxID, SetHierarchyBreaksOnChildrenRequest{
		ParentNodeID: nClass.NodeID,
		SetBreak:     false,
		Recursive:    true,
	})
	if err != nil || res4.AffectedRows != 4 || res4.UnchangedRows != 0 {
		t.Fatalf("expected recursive clear to affect 4 nodes, got %+v err=%v", res4, err)
	}
	view4, err := GetHierarchyExplorer(ctx, service, ctxID)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range view4.FlatNodes {
		if strings.HasPrefix(n.Name, "~") {
			t.Fatalf("expected all '~' cleared, found %q", n.Name)
		}
	}

	// 5. Reject non-existent parent node ID and verify Sample_Audit recorded provenance.
	if _, err := SetHierarchyBreaksOnChildren(ctx, service, ctxID, SetHierarchyBreaksOnChildrenRequest{
		ParentNodeID: 99999,
		SetBreak:     true,
	}); err == nil {
		t.Fatal("expected non-existent ParentNodeID to fail")
	}

	roDB, err := sqlutil.OpenReadOnly(state.ProjectPath)
	if err != nil {
		t.Fatal(err)
	}
	defer roDB.Close()
	var auditCount int
	if err := roDB.QueryRow(`SELECT COUNT(*) FROM Sample_Audit WHERE "Table"='BulkBreak2026_Hierarchy' AND EditField='SetHierarchyBreaksOnChildren'`).Scan(&auditCount); err != nil || auditCount < 3 {
		t.Fatalf("expected >= 3 audit entries for SetHierarchyBreaksOnChildren, got %d (err=%v)", auditCount, err)
	}
}

func TestSaveHierarchyUnderNodeExtractsSubtreeStampsVP08AndPreservesBreakpoints(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	service, state := classificationContextServiceFixture(t)

	created, err := CreateHierarchyTable(ctx, service, state.ContextID, CreateHierarchyTableRequest{
		Name:        "Provincial2026",
		Destination: "project",
		Activate:    true,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctxID := created.ContextID

	// Tree:
	//   Class (L2)
	//     ├── OrderForest (L4) -> AssocForest (L8)
	//     └── ~OrderWetland (L4, breakpoint)
	//           ├── AllianceFen (L6) -> ~Wf01 (L11, breakpoint)
	//           └── AllianceBog (L6) -> Wb01 (L11)
	nClass, _ := AddHierarchyNode(ctx, service, ctxID, HierarchyAddNodeRequest{Name: "Vegetatio", Level: 2})
	nForest, _ := AddHierarchyNode(ctx, service, ctxID, HierarchyAddNodeRequest{Name: "ForestOrder", ParentID: int64PtrTest(nClass.NodeID), Level: 4})
	_, _ = AddHierarchyNode(ctx, service, ctxID, HierarchyAddNodeRequest{Name: "CWHvm1/01", ParentID: int64PtrTest(nForest.NodeID), Level: 11})
	nWetland, _ := AddHierarchyNode(ctx, service, ctxID, HierarchyAddNodeRequest{Name: "WetlandOrder", ParentID: int64PtrTest(nClass.NodeID), Level: 4, IsBreakpoint: true})
	nFen, _ := AddHierarchyNode(ctx, service, ctxID, HierarchyAddNodeRequest{Name: "FenAlliance", ParentID: int64PtrTest(nWetland.NodeID), Level: 6})
	_, _ = AddHierarchyNode(ctx, service, ctxID, HierarchyAddNodeRequest{Name: "Wf01", ParentID: int64PtrTest(nFen.NodeID), Level: 11, IsBreakpoint: true})
	nBog, _ := AddHierarchyNode(ctx, service, ctxID, HierarchyAddNodeRequest{Name: "BogAlliance", ParentID: int64PtrTest(nWetland.NodeID), Level: 6})
	_, _ = AddHierarchyNode(ctx, service, ctxID, HierarchyAddNodeRequest{Name: "Wb01", ParentID: int64PtrTest(nBog.NodeID), Level: 11})

	// Extract subtree under ~WetlandOrder into WetlandsSub_Hierarchy and activate it!
	saved, err := SaveHierarchyUnderNode(ctx, service, ctxID, SaveHierarchyUnderNodeRequest{
		RootNodeID: nWetland.NodeID,
		NewName:    "WetlandsSub",
		Activate:   true,
	})
	if err != nil {
		t.Fatalf("SaveHierarchyUnderNode failed: %v", err)
	}
	if saved.TableName != "WetlandsSub_Hierarchy" || saved.NodeCount != 5 || saved.NewRootID != 1 || !saved.Activated || saved.AuditRowID <= 0 {
		t.Fatalf("unexpected SaveHierarchyUnderNode result: %+v", saved)
	}

	// Verify _table_metadata is stamped 'VP08'
	roDB, err := sqlutil.OpenReadOnly(state.ProjectPath)
	if err != nil {
		t.Fatal(err)
	}
	defer roDB.Close()
	var metaDesc string
	if err := roDB.QueryRow(`SELECT description FROM _table_metadata WHERE table_name='WetlandsSub_Hierarchy'`).Scan(&metaDesc); err != nil || metaDesc != "VP08" {
		t.Fatalf("expected _table_metadata='VP08' for WetlandsSub_Hierarchy, got %q (err=%v)", metaDesc, err)
	}

	// Verify re-rooted tree structure, preserved relative levels (4 -> 6 -> 11), and '~' breakpoints!
	subView, err := GetHierarchyExplorer(ctx, service, saved.ContextID)
	if err != nil {
		t.Fatal(err)
	}
	if subView.Diagnostics.TotalNodes != 5 || len(subView.Roots) != 1 || len(subView.Diagnostics.OrphanNodes) != 0 || len(subView.Diagnostics.CycleNodeIDs) != 0 {
		t.Fatalf("unexpected extracted subtree diagnostics: %+v", subView.Diagnostics)
	}
	root := subView.Roots[0]
	if root.Name != "~WetlandOrder" || root.Parent != nil || root.Level != 4 || !root.IsBreakpoint || len(root.Children) != 2 {
		t.Fatalf("unexpected re-rooted node: %+v", root)
	}
	foundWf01 := false
	for _, n := range subView.FlatNodes {
		if n.CleanName == "Wf01" {
			foundWf01 = true
			if !n.IsBreakpoint || n.Level != 11 {
				t.Fatalf("expected ~Wf01 Level 11 preserved, got %+v", n)
			}
		}
		if n.CleanName == "ForestOrder" || n.CleanName == "Vegetatio" {
			t.Fatalf("unrelated node %q leaked into extracted subtree", n.CleanName)
		}
	}
	if !foundWf01 {
		t.Fatalf("expected Wf01 descendant in extracted subtree")
	}
}

func TestMergeHierarchyTablesSkipOverwriteCycleGuardAndMonotonicIDs(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	service, state := classificationContextServiceFixture(t)

	// 1. Create Target hierarchy: RootClass (L2) -> SharedOrder (L4) -> ExistingUnit (L11)
	targetCreated, err := CreateHierarchyTable(ctx, service, state.ContextID, CreateHierarchyTableRequest{
		Name:        "MergeTarget",
		Destination: "project",
		Activate:    true,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctxID := targetCreated.ContextID
	tClass, _ := AddHierarchyNode(ctx, service, ctxID, HierarchyAddNodeRequest{Name: "RootClass", Level: 2})
	tOrder, _ := AddHierarchyNode(ctx, service, ctxID, HierarchyAddNodeRequest{Name: "SharedOrder", ParentID: int64PtrTest(tClass.NodeID), Level: 4})
	_, _ = AddHierarchyNode(ctx, service, ctxID, HierarchyAddNodeRequest{Name: "ExistingUnit", ParentID: int64PtrTest(tOrder.NodeID), Level: 11})

	// 2. Create Source hierarchy: ~SharedOrder (L4, breakpoint!) -> NewUnitA (L11), plus SeparateOrder (L4) -> NewUnitB (L11)
	srcCreated, err := CreateHierarchyTable(ctx, service, ctxID, CreateHierarchyTableRequest{
		Name:        "MergeSource",
		Destination: "project",
		Activate:    true,
	})
	if err != nil {
		t.Fatal(err)
	}
	srcCtxID := srcCreated.ContextID
	sShared, _ := AddHierarchyNode(ctx, service, srcCtxID, HierarchyAddNodeRequest{Name: "SharedOrder", Level: 4, IsBreakpoint: true})
	_, _ = AddHierarchyNode(ctx, service, srcCtxID, HierarchyAddNodeRequest{Name: "NewUnitA", ParentID: int64PtrTest(sShared.NodeID), Level: 11})
	sSep, _ := AddHierarchyNode(ctx, service, srcCtxID, HierarchyAddNodeRequest{Name: "SeparateOrder", Level: 4})
	_, _ = AddHierarchyNode(ctx, service, srcCtxID, HierarchyAddNodeRequest{Name: "NewUnitB", ParentID: int64PtrTest(sSep.NodeID), Level: 11})

	// 3. Merge Source into Target with mode="skip_existing":
	//    - SharedOrder is skipped (stays "SharedOrder" without '~', under RootClass)
	//    - NewUnitA attaches cleanly under Target's SharedOrder!
	//    - SeparateOrder and NewUnitB are added with unique monotonic IDs!
	skipRes, err := MergeHierarchyTables(ctx, service, srcCtxID, MergeHierarchyTablesRequest{
		TargetHierarchy: "MergeTarget",
		SourceHierarchy: "MergeSource",
		Mode:            "skip_existing",
	})
	if err != nil {
		t.Fatalf("MergeHierarchyTables(skip_existing) failed: %v", err)
	}
	if skipRes.AddedCount != 3 || skipRes.SkippedCount != 1 || skipRes.OverwrittenCount != 0 || len(skipRes.Conflicts) != 1 || skipRes.AuditRowID <= 0 || skipRes.HistoryID <= 0 {
		t.Fatalf("unexpected skip_existing result: %+v", skipRes)
	}
	if skipRes.Conflicts[0].Resolution != "skipped" {
		t.Fatalf("expected skipped conflict record, got %+v", skipRes.Conflicts[0])
	}

	// Switch to MergeTarget and verify structure
	swState, err := service.SwitchContext(srcCtxID, stateSelectionWithHierarchy(service.Projects.Sqlite.Selection, "MergeTarget", state.ProjectPath))
	if err != nil {
		t.Fatal(err)
	}
	viewAfterSkip, err := GetHierarchyExplorer(ctx, service, swState.ContextID)
	if err != nil {
		t.Fatal(err)
	}
	if viewAfterSkip.Diagnostics.TotalNodes != 6 || len(viewAfterSkip.Diagnostics.CycleNodeIDs) != 0 || len(viewAfterSkip.Diagnostics.OrphanNodes) != 0 {
		t.Fatalf("unexpected post-skip diagnostics: %+v", viewAfterSkip.Diagnostics)
	}
	byNameSkip := map[string]HierarchyExplorerNode{}
	for _, n := range viewAfterSkip.FlatNodes {
		byNameSkip[n.CleanName] = n
	}
	if byNameSkip["SharedOrder"].IsBreakpoint {
		t.Fatalf("skip_existing should NOT have overwritten SharedOrder breakpoint: %+v", byNameSkip["SharedOrder"])
	}
	if byNameSkip["NewUnitA"].Parent == nil || *byNameSkip["NewUnitA"].Parent != byNameSkip["SharedOrder"].ID {
		t.Fatalf("NewUnitA should attach under existing SharedOrder (ID %d), got %+v", byNameSkip["SharedOrder"].ID, byNameSkip["NewUnitA"])
	}

	// 4. Now merge Source into Target with mode="overwrite_existing":
	//    - SharedOrder gets overwritten to "~SharedOrder" while staying attached under RootClass!
	//    - Existing NewUnitA, SeparateOrder, NewUnitB also overwritten cleanly with 0 new cycles!
	owRes, err := MergeHierarchyTables(ctx, service, swState.ContextID, MergeHierarchyTablesRequest{
		TargetHierarchy: "MergeTarget",
		SourceHierarchy: "MergeSource",
		Mode:            "overwrite_existing",
	})
	if err != nil {
		t.Fatalf("MergeHierarchyTables(overwrite_existing) failed: %v", err)
	}
	if owRes.AddedCount != 0 || owRes.OverwrittenCount != 4 || owRes.SkippedCount != 0 {
		t.Fatalf("unexpected overwrite_existing counts: %+v", owRes)
	}
	viewAfterOW, err := GetHierarchyExplorer(ctx, service, swState.ContextID)
	if err != nil {
		t.Fatal(err)
	}
	byNameOW := map[string]HierarchyExplorerNode{}
	for _, n := range viewAfterOW.FlatNodes {
		byNameOW[n.CleanName] = n
	}
	if !byNameOW["SharedOrder"].IsBreakpoint || byNameOW["SharedOrder"].Parent == nil || *byNameOW["SharedOrder"].Parent != byNameOW["RootClass"].ID {
		t.Fatalf("overwrite_existing should update SharedOrder to '~SharedOrder' while preserving RootClass parent, got %+v", byNameOW["SharedOrder"])
	}

	// 5. Cycle guard on overwrite_existing: create an inverted source where RootClass is a child of SharedOrder
	//    (RootClass -> SharedOrder in Target, while Source has SharedOrder [root] -> RootClass -> cycle!).
	invCreated, err := CreateHierarchyTable(ctx, service, swState.ContextID, CreateHierarchyTableRequest{
		Name:        "InvertedSrc",
		Destination: "project",
		Activate:    false,
	})
	if err != nil {
		t.Fatal(err)
	}
	db, _, release, err := service.Plots.GetActiveDB()
	if err != nil {
		t.Fatal(err)
	}
	_, seedErr := db.Exec(`
		INSERT INTO InvertedSrc_Hierarchy (ID, Name, Parent, Level) VALUES
			(1, 'SharedOrder', NULL, 4),
			(2, 'RootClass',   1,    2);
		PRAGMA wal_checkpoint(PASSIVE);
	`)
	release()
	if seedErr != nil {
		t.Fatal(seedErr)
	}
	if _, err := MergeHierarchyTables(ctx, service, swState.ContextID, MergeHierarchyTablesRequest{
		TargetHierarchy: "MergeTarget",
		SourceHierarchy: invCreated.Name,
		Mode:            "overwrite_existing",
	}); err == nil || !strings.Contains(strings.ToLower(err.Error()), "cycle") {
		t.Fatalf("expected cycle guard to reject inverted overwrite merge, got err=%v", err)
	}

	// 6. Reject merging a source table containing an internal cycle, and reject self-merge.
	cycCreated, err := CreateHierarchyTable(ctx, service, swState.ContextID, CreateHierarchyTableRequest{
		Name:        "CyclicSrc",
		Destination: "project",
		Activate:    false,
	})
	if err != nil {
		t.Fatal(err)
	}
	db2, _, release2, err := service.Plots.GetActiveDB()
	if err != nil {
		t.Fatal(err)
	}
	_, seedCycErr := db2.Exec(`
		INSERT INTO CyclicSrc_Hierarchy (ID, Name, Parent, Level) VALUES
			(1, 'CycA', 2, 2),
			(2, 'CycB', 1, 4);
		PRAGMA wal_checkpoint(PASSIVE);
	`)
	release2()
	if seedCycErr != nil {
		t.Fatal(seedCycErr)
	}
	if _, err := MergeHierarchyTables(ctx, service, swState.ContextID, MergeHierarchyTablesRequest{
		TargetHierarchy: "MergeTarget",
		SourceHierarchy: cycCreated.Name,
		Mode:            "skip_existing",
	}); err == nil || !strings.Contains(strings.ToLower(err.Error()), "cycle") {
		t.Fatalf("expected cyclic source merge to be rejected, got err=%v", err)
	}
	if _, err := MergeHierarchyTables(ctx, service, swState.ContextID, MergeHierarchyTablesRequest{
		TargetHierarchy: "MergeTarget",
		SourceHierarchy: "MergeTarget",
		Mode:            "skip_existing",
	}); err == nil {
		t.Fatal("expected self-merge to be rejected")
	}

	// 7. Monotonic ID guarantee: delete NewUnitB (note its ID), then merge a brand-new external .db hierarchy
	//    and verify the newly allocated ID is strictly greater than the deleted ID (never reused!).
	var deletedID int64
	for _, n := range viewAfterOW.FlatNodes {
		if n.CleanName == "NewUnitB" {
			deletedID = n.ID
			break
		}
	}
	if deletedID <= 0 {
		t.Fatal("failed to locate NewUnitB ID")
	}
	if _, err := DeleteHierarchyNode(ctx, service, swState.ContextID, HierarchyDeleteNodeRequest{NodeID: deletedID}); err != nil {
		t.Fatalf("DeleteHierarchyNode(NewUnitB): %v", err)
	}

	// Export subtree into an external .db file via SaveHierarchyUnderNode (Destination="new_file")
	extFile := filepath.Join(t.TempDir(), "ExtSubtree.db")
	extSaved, err := SaveHierarchyUnderNode(ctx, service, swState.ContextID, SaveHierarchyUnderNodeRequest{
		SourceHierarchy: "MergeTarget",
		RootNodeID:      byNameOW["SeparateOrder"].ID,
		NewName:         "ExtBranch",
		Destination:     "new_file",
		FilePath:        extFile,
	})
	if err != nil || extSaved.NodeCount != 1 {
		t.Fatalf("SaveHierarchyUnderNode(new_file) failed: %+v err=%v", extSaved, err)
	}
	// Add a brand-new child into ExtBranch_Hierarchy inside extFile and merge it back into MergeTarget!
	extDB, err := sqlutil.OpenWALCreateSQLite(extFile)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := extDB.Exec(`INSERT INTO ExtBranch_Hierarchy (ID, Name, Parent, Level) VALUES (2, 'FreshExtUnit', 1, 11)`); err != nil {
		extDB.Close()
		t.Fatal(err)
	}
	extDB.Close()

	extMerge, err := MergeHierarchyTables(ctx, service, swState.ContextID, MergeHierarchyTablesRequest{
		TargetHierarchy: "MergeTarget",
		SourceHierarchy: "ExtBranch",
		SourceDBPath:    extFile,
		Mode:            "skip_existing",
	})
	if err != nil || extMerge.AddedCount != 1 || extMerge.SkippedCount != 1 {
		t.Fatalf("external SourceDBPath merge failed: %+v err=%v", extMerge, err)
	}
	viewFinal, err := GetHierarchyExplorer(ctx, service, swState.ContextID)
	if err != nil {
		t.Fatal(err)
	}
	foundFresh := false
	for _, n := range viewFinal.FlatNodes {
		if n.CleanName == "FreshExtUnit" {
			foundFresh = true
			if n.ID <= deletedID {
				t.Fatalf("monotonic ID invariant violated: FreshExtUnit reused/lower ID %d <= deleted ID %d", n.ID, deletedID)
			}
		}
	}
	if !foundFresh {
		t.Fatal("FreshExtUnit missing after external merge")
	}

	// 8. Reject SaveHierarchyUnderNode on a cyclic subtree and verify strict JSON decoding on all 3 request structs.
	if _, err := SaveHierarchyUnderNode(ctx, service, swState.ContextID, SaveHierarchyUnderNodeRequest{
		SourceHierarchy: cycCreated.Name,
		RootNodeID:      1,
		NewName:         "ShouldFailCyc",
	}); err == nil || !strings.Contains(strings.ToLower(err.Error()), "cycle") {
		t.Fatalf("expected SaveHierarchyUnderNode to reject cyclic subtree, got err=%v", err)
	}

	var req1 SetHierarchyBreaksOnChildrenRequest
	if err := json.Unmarshal([]byte(`{"parentNodeId":1,"setBreak":true,"unknown":1}`), &req1); err == nil {
		t.Fatal("expected strict JSON rejection on SetHierarchyBreaksOnChildrenRequest")
	}
	var req2 SaveHierarchyUnderNodeRequest
	if err := json.Unmarshal([]byte(`{"rootNodeId":1,"newName":"X","unknown":1}`), &req2); err == nil {
		t.Fatal("expected strict JSON rejection on SaveHierarchyUnderNodeRequest")
	}
	var req3 MergeHierarchyTablesRequest
	if err := json.Unmarshal([]byte(`{"sourceHierarchy":"X","mode":"skip_existing","unknown":1}`), &req3); err == nil {
		t.Fatal("expected strict JSON rejection on MergeHierarchyTablesRequest")
	}
}

func TestHierarchyBulkOpsSupportNegativeAccessRandomAutoNumberIDs(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	service, state := classificationContextServiceFixture(t)

	// 1. Real bundled Sample_Hierarchy regression: RootNodeID = -768677056 (ClassB, child of -1316663489 Conifer Forests)
	//    contains interleaved negative and positive MS Access Random AutoNumber IDs and '~' breakpoints.
	sampleSub, err := SaveHierarchyUnderNode(ctx, service, state.ContextID, SaveHierarchyUnderNodeRequest{
		SourceHierarchy: "Sample",
		RootNodeID:      -768677056,
		NewName:         "SampleClassBSub",
		Destination:     "project",
		Activate:        false,
	})
	if err != nil {
		t.Fatalf("SaveHierarchyUnderNode on bundled Sample_Hierarchy negative ID -768677056 failed: %v", err)
	}
	if sampleSub.RootNodeID != -768677056 || sampleSub.NewRootID != 1 || sampleSub.NodeCount < 10 {
		t.Fatalf("unexpected Sample_Hierarchy subtree result: %+v", sampleSub)
	}

	// 2. Seed synthetic hierarchy using negative MS Access Random AutoNumber IDs mixed with positive IDs:
	//    -1316663489 NegRoot (L2)
	//      ├── -987654321 NegOrderA (L4)
	//      │     ├── -543210987 ~NegAssoc1 (L8, breakpoint)
	//      │     └── 420001 PosAssoc2 (L8) -> -111222333 ~~NegLeaf (L11, legacy double-tilde)
	//      └── -654321987 NegOrderB (L4)
	created, err := CreateHierarchyTable(ctx, service, state.ContextID, CreateHierarchyTableRequest{
		Name:        "NegAutoNum",
		Destination: "project",
		Activate:    true,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctxID := created.ContextID

	db, _, release, err := service.Plots.GetActiveDB()
	if err != nil {
		t.Fatal(err)
	}
	_, seedErr := db.Exec(`
		INSERT INTO NegAutoNum_Hierarchy (ID, Name, Parent, Level) VALUES
			(-1316663489, 'NegRoot',    NULL,        2),
			(-987654321,  'NegOrderA',  -1316663489, 4),
			(-543210987,  '~NegAssoc1', -987654321,  8),
			(420001,      'PosAssoc2',  -987654321,  8),
			(-111222333,  '~~NegLeaf',  420001,      11),
			(-654321987,  'NegOrderB',  -1316663489, 4);
		PRAGMA wal_checkpoint(PASSIVE);
	`)
	release()
	if seedErr != nil {
		t.Fatal(seedErr)
	}

	// 2a. SetHierarchyBreaksOnChildren: direct children under negative ParentNodeID (-1316663489)
	directRes, err := SetHierarchyBreaksOnChildren(ctx, service, ctxID, SetHierarchyBreaksOnChildrenRequest{
		ParentNodeID: -1316663489,
		SetBreak:     true,
		Recursive:    false,
	})
	if err != nil {
		t.Fatalf("SetHierarchyBreaksOnChildren(negative ParentNodeID direct) failed: %v", err)
	}
	if directRes.ParentNodeID != -1316663489 || directRes.AffectedRows != 2 || directRes.UnchangedRows != 0 {
		t.Fatalf("expected 2 direct children updated under -1316663489, got %+v", directRes)
	}
	viewDirect, err := GetHierarchyExplorer(ctx, service, ctxID)
	if err != nil {
		t.Fatal(err)
	}
	byIDDirect := w1FlatNodeIDs(t, viewDirect)
	if byIDDirect[-1316663489].Name != "NegRoot" || byIDDirect[-987654321].Name != "~NegOrderA" ||
		byIDDirect[-654321987].Name != "~NegOrderB" || byIDDirect[420001].Name != "PosAssoc2" {
		t.Fatalf("unexpected names after negative direct break set: root=%q orderA=%q orderB=%q pos=%q",
			byIDDirect[-1316663489].Name, byIDDirect[-987654321].Name, byIDDirect[-654321987].Name, byIDDirect[420001].Name)
	}

	// 2b. SetHierarchyBreaksOnChildren: recursive set under -1316663489 updates PosAssoc2 and normalizes ~~NegLeaf -> ~NegLeaf
	recSetRes, err := SetHierarchyBreaksOnChildren(ctx, service, ctxID, SetHierarchyBreaksOnChildrenRequest{
		ParentNodeID: -1316663489,
		SetBreak:     true,
		Recursive:    true,
	})
	if err != nil {
		t.Fatalf("SetHierarchyBreaksOnChildren(negative ParentNodeID recursive set) failed: %v", err)
	}
	if recSetRes.AffectedRows != 2 || recSetRes.UnchangedRows != 3 {
		t.Fatalf("expected 2 updated (PosAssoc2, ~~NegLeaf->~NegLeaf) and 3 unchanged, got %+v", recSetRes)
	}
	viewRecSet, err := GetHierarchyExplorer(ctx, service, ctxID)
	if err != nil {
		t.Fatal(err)
	}
	byIDRecSet := w1FlatNodeIDs(t, viewRecSet)
	if byIDRecSet[-1316663489].Name != "NegRoot" || byIDRecSet[420001].Name != "~PosAssoc2" || byIDRecSet[-111222333].Name != "~NegLeaf" {
		t.Fatalf("unexpected names after negative recursive set: root=%q pos=%q leaf=%q",
			byIDRecSet[-1316663489].Name, byIDRecSet[420001].Name, byIDRecSet[-111222333].Name)
	}

	// 2c. SetHierarchyBreaksOnChildren: ParentNodeID == 0 targets root-level negative-ID node(s)
	rootBreakRes, err := SetHierarchyBreaksOnChildren(ctx, service, ctxID, SetHierarchyBreaksOnChildrenRequest{
		ParentNodeID: 0,
		SetBreak:     true,
		Recursive:    false,
	})
	if err != nil || rootBreakRes.AffectedRows != 1 || rootBreakRes.UnchangedRows != 0 {
		t.Fatalf("expected ParentNodeID=0 direct to set break on negative root -1316663489, got %+v err=%v", rootBreakRes, err)
	}
	clearAllRes, err := SetHierarchyBreaksOnChildren(ctx, service, ctxID, SetHierarchyBreaksOnChildrenRequest{
		ParentNodeID: 0,
		SetBreak:     false,
		Recursive:    true,
	})
	if err != nil || clearAllRes.AffectedRows != 6 || clearAllRes.UnchangedRows != 0 {
		t.Fatalf("expected ParentNodeID=0 recursive clear to clear all 6 nodes, got %+v err=%v", clearAllRes, err)
	}

	// Non-existent negative ParentNodeID must still be rejected cleanly.
	if _, err := SetHierarchyBreaksOnChildren(ctx, service, ctxID, SetHierarchyBreaksOnChildrenRequest{
		ParentNodeID: -777777777,
		SetBreak:     true,
	}); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("expected non-existent negative ParentNodeID to fail with does not exist, got %v", err)
	}

	// Restore ~ breakpoint on -987654321 and -543210987 before subtree export.
	if _, err := ToggleHierarchyBreakpoint(ctx, service, ctxID, -987654321); err != nil {
		t.Fatal(err)
	}
	if _, err := ToggleHierarchyBreakpoint(ctx, service, ctxID, -543210987); err != nil {
		t.Fatal(err)
	}

	// 3. SaveHierarchyUnderNode with negative RootNodeID (-987654321) into both project and new_file,
	//    plus rejection of RootNodeID == 0 and non-existent negative RootNodeID.
	if _, err := SaveHierarchyUnderNode(ctx, service, ctxID, SaveHierarchyUnderNodeRequest{
		RootNodeID: 0,
		NewName:    "ShouldFailZeroRoot",
	}); err == nil {
		t.Fatal("expected SaveHierarchyUnderNode(RootNodeID=0) to fail")
	}
	if _, err := SaveHierarchyUnderNode(ctx, service, ctxID, SaveHierarchyUnderNodeRequest{
		RootNodeID: -777777777,
		NewName:    "ShouldFailMissingNeg",
	}); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("expected missing negative RootNodeID to fail, got %v", err)
	}

	subProj, err := SaveHierarchyUnderNode(ctx, service, ctxID, SaveHierarchyUnderNodeRequest{
		RootNodeID:  -987654321,
		NewName:     "NegSubtreeProj",
		Destination: "project",
		Activate:    true,
	})
	if err != nil {
		t.Fatalf("SaveHierarchyUnderNode(negative RootNodeID -> project) failed: %v", err)
	}
	if subProj.RootNodeID != -987654321 || subProj.NewRootID != 1 || subProj.NodeCount != 4 || !subProj.Activated {
		t.Fatalf("unexpected negative subtree project export result: %+v", subProj)
	}
	subView, err := GetHierarchyExplorer(ctx, service, subProj.ContextID)
	if err != nil {
		t.Fatal(err)
	}
	if subView.Diagnostics.TotalNodes != 4 || len(subView.Roots) != 1 || len(subView.Diagnostics.CycleNodeIDs) != 0 || len(subView.Diagnostics.OrphanNodes) != 0 {
		t.Fatalf("unexpected negative subtree diagnostics: %+v", subView.Diagnostics)
	}
	if subView.Roots[0].Name != "~NegOrderA" || subView.Roots[0].Parent != nil || subView.Roots[0].Level != 4 {
		t.Fatalf("unexpected re-rooted negative node: %+v", subView.Roots[0])
	}
	for _, n := range subView.FlatNodes {
		if n.CleanName == "NegRoot" || n.CleanName == "NegOrderB" {
			t.Fatalf("unrelated ancestor/sibling %q leaked into negative subtree", n.CleanName)
		}
	}

	extNegFile := filepath.Join(t.TempDir(), "NegSubtreeExt.db")
	subFile, err := SaveHierarchyUnderNode(ctx, service, subProj.ContextID, SaveHierarchyUnderNodeRequest{
		SourceHierarchy: "NegAutoNum",
		RootNodeID:      -987654321,
		NewName:         "NegSubtreeExt",
		Destination:     "new_file",
		FilePath:        extNegFile,
	})
	if err != nil || subFile.RootNodeID != -987654321 || subFile.NodeCount != 4 {
		t.Fatalf("SaveHierarchyUnderNode(negative RootNodeID -> new_file) failed: %+v err=%v", subFile, err)
	}
	extRO, err := sqlutil.OpenReadOnly(extNegFile)
	if err != nil {
		t.Fatal(err)
	}
	var extMeta string
	if err := extRO.QueryRow(`SELECT description FROM _table_metadata WHERE table_name='NegSubtreeExt_Hierarchy'`).Scan(&extMeta); err != nil || extMeta != "VP08" {
		extRO.Close()
		t.Fatalf("expected VP08 metadata stamp in new_file export, got %q (err=%v)", extMeta, err)
	}
	extRO.Close()

	// 4. Negative-ID cycle safety across SetHierarchyBreaksOnChildren, SaveHierarchyUnderNode, and MergeHierarchyTables.
	cycNeg, err := CreateHierarchyTable(ctx, service, subProj.ContextID, CreateHierarchyTableRequest{
		Name:        "NegCyclic",
		Destination: "project",
		Activate:    false,
	})
	if err != nil {
		t.Fatal(err)
	}
	dbCyc, _, relCyc, err := service.Plots.GetActiveDB()
	if err != nil {
		t.Fatal(err)
	}
	_, cycSeedErr := dbCyc.Exec(`
		INSERT INTO NegCyclic_Hierarchy (ID, Name, Parent, Level) VALUES
			(-3001, 'NegCycA', -3002, 2),
			(-3002, 'NegCycB', -3001, 4);
		PRAGMA wal_checkpoint(PASSIVE);
	`)
	relCyc()
	if cycSeedErr != nil {
		t.Fatal(cycSeedErr)
	}
	cycBreakRes, err := SetHierarchyBreaksOnChildren(ctx, service, subProj.ContextID, SetHierarchyBreaksOnChildrenRequest{
		TableName:    cycNeg.Name,
		ParentNodeID: -3001,
		SetBreak:     true,
		Recursive:    true,
	})
	if err != nil || cycBreakRes.AffectedRows != 1 || len(cycBreakRes.UpdatedIDs) != 1 || cycBreakRes.UpdatedIDs[0] != -3002 {
		t.Fatalf("expected cycle-safe recursive break under -3001 to update only -3002, got %+v err=%v", cycBreakRes, err)
	}
	if _, err := SaveHierarchyUnderNode(ctx, service, subProj.ContextID, SaveHierarchyUnderNodeRequest{
		SourceHierarchy: cycNeg.Name,
		RootNodeID:      -3001,
		NewName:         "NegCyclicFail",
	}); err == nil || !strings.Contains(strings.ToLower(err.Error()), "cycle") {
		t.Fatalf("expected SaveHierarchyUnderNode to reject negative-ID cyclic subtree, got err=%v", err)
	}

	// 5. MergeHierarchyTables with negative Random AutoNumber IDs in both Target and Source
	//    (skip_existing, overwrite_existing, inverted overwrite cycle guard, and cyclic source guard).
	mergeTgt, err := CreateHierarchyTable(ctx, service, subProj.ContextID, CreateHierarchyTableRequest{
		Name:        "NegMergeTarget",
		Destination: "project",
		Activate:    false,
	})
	if err != nil {
		t.Fatal(err)
	}
	mergeSrc, err := CreateHierarchyTable(ctx, service, subProj.ContextID, CreateHierarchyTableRequest{
		Name:        "NegMergeSource",
		Destination: "project",
		Activate:    false,
	})
	if err != nil {
		t.Fatal(err)
	}
	mergeInv, err := CreateHierarchyTable(ctx, service, subProj.ContextID, CreateHierarchyTableRequest{
		Name:        "NegMergeInv",
		Destination: "project",
		Activate:    false,
	})
	if err != nil {
		t.Fatal(err)
	}
	dbM, _, relM, err := service.Plots.GetActiveDB()
	if err != nil {
		t.Fatal(err)
	}
	_, mSeedErr := dbM.Exec(`
		INSERT INTO NegMergeTarget_Hierarchy (ID, Name, Parent, Level) VALUES
			(-1316663489, 'RootClass',    NULL,        2),
			(-987654321,  'SharedOrder',  -1316663489, 4),
			(-543210987,  'ExistingUnit', -987654321,  11);
		INSERT INTO NegMergeSource_Hierarchy (ID, Name, Parent, Level) VALUES
			(-888888888, '~SharedOrder',  NULL,       4),
			(-777777777, 'NewUnitA',      -888888888, 11),
			(-666666666, 'SeparateOrder', NULL,       4),
			(-555555555, 'NewUnitB',      -666666666, 11);
		INSERT INTO NegMergeInv_Hierarchy (ID, Name, Parent, Level) VALUES
			(-444444444, 'SharedOrder', NULL,       4),
			(-333333333, 'RootClass',   -444444444, 2);
		PRAGMA wal_checkpoint(PASSIVE);
	`)
	relM()
	if mSeedErr != nil {
		t.Fatal(mSeedErr)
	}

	skipRes, err := MergeHierarchyTables(ctx, service, subProj.ContextID, MergeHierarchyTablesRequest{
		TargetHierarchy: mergeTgt.Name,
		SourceHierarchy: mergeSrc.Name,
		Mode:            "skip_existing",
	})
	if err != nil {
		t.Fatalf("MergeHierarchyTables(negative IDs skip_existing) failed: %v", err)
	}
	if skipRes.AddedCount != 3 || skipRes.SkippedCount != 1 || skipRes.OverwrittenCount != 0 || len(skipRes.Conflicts) != 1 {
		t.Fatalf("unexpected negative skip_existing counts: %+v", skipRes)
	}
	if skipRes.Conflicts[0].SourceID != -888888888 || skipRes.Conflicts[0].TargetID != -987654321 {
		t.Fatalf("expected conflict IDs (-888888888 -> -987654321), got %+v", skipRes.Conflicts[0])
	}

	swTgt, err := service.SwitchContext(subProj.ContextID, stateSelectionWithHierarchy(service.Projects.Sqlite.Selection, mergeTgt.Name, state.ProjectPath))
	if err != nil {
		t.Fatal(err)
	}
	viewNegSkip, err := GetHierarchyExplorer(ctx, service, swTgt.ContextID)
	if err != nil {
		t.Fatal(err)
	}
	if viewNegSkip.Diagnostics.TotalNodes != 6 || len(viewNegSkip.Diagnostics.CycleNodeIDs) != 0 || len(viewNegSkip.Diagnostics.OrphanNodes) != 0 {
		t.Fatalf("unexpected post-merge negative target diagnostics: %+v", viewNegSkip.Diagnostics)
	}
	byNameNeg := map[string]HierarchyExplorerNode{}
	for _, n := range viewNegSkip.FlatNodes {
		byNameNeg[n.CleanName] = n
	}
	if byNameNeg["NewUnitA"].Parent == nil || *byNameNeg["NewUnitA"].Parent != -987654321 || byNameNeg["NewUnitA"].ID <= 0 {
		t.Fatalf("expected NewUnitA to attach under negative parent -987654321 with positive allocated ID, got %+v", byNameNeg["NewUnitA"])
	}

	owRes, err := MergeHierarchyTables(ctx, service, swTgt.ContextID, MergeHierarchyTablesRequest{
		TargetHierarchy: mergeTgt.Name,
		SourceHierarchy: mergeSrc.Name,
		Mode:            "overwrite_existing",
	})
	if err != nil || owRes.AddedCount != 0 || owRes.OverwrittenCount != 4 || owRes.SkippedCount != 0 {
		t.Fatalf("MergeHierarchyTables(negative IDs overwrite_existing) failed: %+v err=%v", owRes, err)
	}
	viewNegOW, err := GetHierarchyExplorer(ctx, service, swTgt.ContextID)
	if err != nil {
		t.Fatal(err)
	}
	byIDNegOW := w1FlatNodeIDs(t, viewNegOW)
	if !byIDNegOW[-987654321].IsBreakpoint || byIDNegOW[-987654321].Parent == nil || *byIDNegOW[-987654321].Parent != -1316663489 {
		t.Fatalf("expected overwrite_existing to set '~' on -987654321 while preserving negative parent -1316663489, got %+v", byIDNegOW[-987654321])
	}

	if _, err := MergeHierarchyTables(ctx, service, swTgt.ContextID, MergeHierarchyTablesRequest{
		TargetHierarchy: mergeTgt.Name,
		SourceHierarchy: mergeInv.Name,
		Mode:            "overwrite_existing",
	}); err == nil || !strings.Contains(strings.ToLower(err.Error()), "cycle") {
		t.Fatalf("expected inverted negative-ID overwrite merge to be rejected for cycle, got err=%v", err)
	}
	if _, err := MergeHierarchyTables(ctx, service, swTgt.ContextID, MergeHierarchyTablesRequest{
		TargetHierarchy: mergeTgt.Name,
		SourceHierarchy: cycNeg.Name,
		Mode:            "skip_existing",
	}); err == nil || !strings.Contains(strings.ToLower(err.Error()), "cycle") {
		t.Fatalf("expected negative-ID cyclic source merge to be rejected, got err=%v", err)
	}
}

func TestSaveHierarchyUnderNodeEnforcesEditLockForProjectAndNewFile(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	service, state := classificationContextServiceFixture(t)

	var mu sync.Mutex
	snap := vprocore.EditLockSnapshot{
		SignedIn:             false,
		OIDCConfigured:       true,
		DevFallbackAvailable: false,
	}
	setSnap := func(next vprocore.EditLockSnapshot) {
		mu.Lock()
		snap = next
		mu.Unlock()
	}
	vprocore.SetContextEditLockProvider(service, true, func() vprocore.EditLockSnapshot {
		mu.Lock()
		defer mu.Unlock()
		return snap
	})

	// 1. Unsigned + edit lock active: destination="new_file" must fail closed and NOT create the file.
	lockedFile := filepath.Join(t.TempDir(), "LockedSubtree.db")
	_, err := SaveHierarchyUnderNode(ctx, service, state.ContextID, SaveHierarchyUnderNodeRequest{
		SourceHierarchy: "Sample",
		RootNodeID:      -1316663489,
		NewName:         "LockedExt",
		Destination:     "new_file",
		FilePath:        lockedFile,
	})
	if !errors.Is(err, vprocore.ErrEditingLockedSignInRequired) {
		t.Fatalf("SaveHierarchyUnderNode(new_file) while unsigned = %v, want ErrEditingLockedSignInRequired", err)
	}
	if _, statErr := os.Stat(lockedFile); !os.IsNotExist(statErr) {
		t.Fatalf("expected locked new_file destination %q not to be created, statErr=%v", lockedFile, statErr)
	}

	// 2. Unsigned + edit lock active: destination="project" must also fail closed consistently.
	_, err = SaveHierarchyUnderNode(ctx, service, state.ContextID, SaveHierarchyUnderNodeRequest{
		SourceHierarchy: "Sample",
		RootNodeID:      -1316663489,
		NewName:         "LockedProj",
		Destination:     "project",
	})
	if !errors.Is(err, vprocore.ErrEditingLockedSignInRequired) {
		t.Fatalf("SaveHierarchyUnderNode(project) while unsigned = %v, want ErrEditingLockedSignInRequired", err)
	}

	// 3. Signed-in contributor on local working project: destination="new_file" succeeds with negative RootNodeID.
	setSnap(vprocore.EditLockSnapshot{
		SignedIn:         true,
		UserID:           "CONTRIB1",
		DisplayName:      "Field Ecologist",
		Role:             vprocore.AuthRoleContributor,
		IdentityProvider: "vpro_account",
	})
	unlockedFile := filepath.Join(t.TempDir(), "UnlockedSubtree.db")
	saved, err := SaveHierarchyUnderNode(ctx, service, state.ContextID, SaveHierarchyUnderNodeRequest{
		SourceHierarchy: "Sample",
		RootNodeID:      -1316663489,
		NewName:         "UnlockedExt",
		Destination:     "new_file",
		FilePath:        unlockedFile,
	})
	if err != nil {
		t.Fatalf("SaveHierarchyUnderNode(new_file) after sign-in failed: %v", err)
	}
	if saved.RootNodeID != -1316663489 || saved.NewRootID != 1 || saved.NodeCount != 43 {
		t.Fatalf("unexpected unlocked new_file result: %+v", saved)
	}

	// 4. Read-only context must reject destination="new_file" consistently without creating any file.
	roService, roState := classificationContextServiceFixture(t)
	roService.Projects.Sqlite.ReadOnly = true
	roFile := filepath.Join(t.TempDir(), "ReadOnlySubtree.db")
	_, err = SaveHierarchyUnderNode(ctx, roService, roState.ContextID, SaveHierarchyUnderNodeRequest{
		SourceHierarchy: "Sample",
		RootNodeID:      -1316663489,
		NewName:         "ROExt",
		Destination:     "new_file",
		FilePath:        roFile,
	})
	if !errors.Is(err, vprocore.ErrReadOnlyContext) {
		t.Fatalf("SaveHierarchyUnderNode(new_file) on ReadOnly context = %v, want ErrReadOnlyContext", err)
	}
	if _, statErr := os.Stat(roFile); !os.IsNotExist(statErr) {
		t.Fatalf("expected ReadOnly new_file destination %q not to be created, statErr=%v", roFile, statErr)
	}
}
