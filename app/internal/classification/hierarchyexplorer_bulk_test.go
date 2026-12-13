package classification

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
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
