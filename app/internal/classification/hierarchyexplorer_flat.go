package classification

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/boostao/vpro/app/internal/vprocore"
)

// SaveFlatHierarchyRows synchronizes edited wide phytosociological rank rows
// (Superclass | Class | Subclass | Order | SubOrder | Alliance | SubAlliance | Association | SubAssociation | Facies | WorkingUnit | SiteSeries)
// back into the <Name>_Hierarchy adjacency list inside an atomic BEGIN IMMEDIATE transaction.
func SaveFlatHierarchyRows(ctx context.Context, contexts *vprocore.ContextService, contextID string, request SaveFlatHierarchyRequest) (*HierarchyMutationResult, error) {
	return withHierarchyWriter(ctx, contexts, contextID, "hierarchy_save_flat_rows", func(_ *vprocore.SqliteContext, tx *sql.Tx, _, tableName string) (*HierarchyMutationResult, any, error) {
		qTable := vprocore.QuoteHeaderIdentifier(tableName)
		hasTag := hierarchyTableHasTagColumn(ctx, tx, tableName)

		// Preserve existing node IDs by clean/raw name for stability, and ensure deleted IDs stay reserved.
		if err := vprocore.SeedHierarchyNodeIDs(ctx, tx, hierarchyIdentityTable, tableName); err != nil {
			return nil, nil, err
		}

		tagExpr := `''`
		if hasTag {
			tagExpr = `COALESCE(CAST("Tag" AS TEXT), '')`
		}
		rows, err := tx.QueryContext(ctx,
			`SELECT "ID", COALESCE(CAST("Name" AS TEXT), ''), "Parent", COALESCE("Level", 11), `+tagExpr+
				` FROM main.`+qTable+` ORDER BY "ID"`)
		if err != nil {
			return nil, nil, err
		}
		var existingRecords []rawHierarchyRecord
		existingIDs := map[int64]bool{}
		if err := func() (scanErr error) {
			defer func() { scanErr = errors.Join(scanErr, rows.Close()) }()
			for rows.Next() {
				var rec rawHierarchyRecord
				var parent sql.NullInt64
				if err := rows.Scan(&rec.id, &rec.name, &parent, &rec.level, &rec.tag); err != nil {

					return err
				}
				if parent.Valid {
					v := parent.Int64
					rec.parent = &v
				}
				existingRecords = append(existingRecords, rec)
				existingIDs[rec.id] = true
			}
			return rows.Err()
		}(); err != nil {
			return nil, nil, err
		}

		finalNodes, preservedUnrepIDs, err := ensureFlatHierarchyRoundTrips(existingRecords, request.Rows, func() (int64, error) {
			return allocateHierarchyNodeID(ctx, tx, tableName)
		})
		if err != nil {
			return nil, nil, err
		}

		// Diffed synchronization inside tx: DELETE removed, UPDATE existing represented nodes
		// (preserving legacy MyOrder, ChildID, StartChild, LastChild, Flag, and non-working Tag),
		// keep untouched non-flat/inverted nodes verbatim, and INSERT added nodes.
		finalByID := make(map[int64]*flatPlannedNode, len(finalNodes))
		for _, n := range finalNodes {
			finalByID[n.id] = n
		}
		var removedIDs []int64
		for id := range existingIDs {
			if finalByID[id] == nil {
				removedIDs = append(removedIDs, id)
			}
		}
		slices.Sort(removedIDs)
		for _, id := range removedIDs {
			if _, err := tx.ExecContext(ctx, `DELETE FROM main.`+qTable+` WHERE "ID" = ?`, id); err != nil {
				return nil, nil, err
			}
		}
		for _, n := range finalNodes {
			if preservedUnrepIDs[n.id] {
				continue
			}
			if existingIDs[n.id] {
				if hasTag {
					if _, err := tx.ExecContext(ctx,
						`UPDATE main.`+qTable+` SET "Name" = ?, "Parent" = ?, "Level" = ?, "Tag" = ? WHERE "ID" = ?`,
						n.name, n.parent, n.level, nullStringIfEmpty(n.tag), n.id,
					); err != nil {
						return nil, nil, err
					}
				} else {
					if _, err := tx.ExecContext(ctx,
						`UPDATE main.`+qTable+` SET "Name" = ?, "Parent" = ?, "Level" = ? WHERE "ID" = ?`,
						n.name, n.parent, n.level, n.id,
					); err != nil {
						return nil, nil, err
					}
				}
				continue
			}
			if hasTag {
				if _, err := tx.ExecContext(ctx,
					`INSERT INTO main.`+qTable+` ("ID","Name","Parent","Level","Tag") VALUES (?,?,?,?,?)`,
					n.id, n.name, n.parent, n.level, nullStringIfEmpty(n.tag),
				); err != nil {
					return nil, nil, err
				}
			} else {
				if _, err := tx.ExecContext(ctx,
					`INSERT INTO main.`+qTable+` ("ID","Name","Parent","Level") VALUES (?,?,?,?)`,
					n.id, n.name, n.parent, n.level,
				); err != nil {
					return nil, nil, err
				}
			}
		}

		return &HierarchyMutationResult{
			AffectedRows: len(finalNodes),
		}, request, nil
	})
}

func nullStringIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

func sameInt64Ptr(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func copyInt64Ptr(p *int64) *int64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

type flatPlannedNode struct {
	id     int64
	name   string
	parent *int64
	level  int64
	tag    string
}

// planFlatHierarchyNodes turns flat rank rows into the desired node set, keyed
// by lower-case clean name, reusing existing IDs and allocating new ones.
func planFlatHierarchyNodes(rows []FlatHierarchyRow, existingIDByClean map[string]int64, allocate func() (int64, error)) (map[string]*flatPlannedNode, []string, error) {
	desiredByClean := map[string]*flatPlannedNode{}
	desiredOrder := []string{}
	for rowIdx, flat := range rows {
		steps := []struct {
			raw   string
			level int64
			tag   string
		}{
			{flat.Superclass, 1, ""},
			{flat.Class, 2, ""},
			{flat.Subclass, 3, ""},
			{flat.Order, 4, ""},
			{flat.SubOrder, 5, ""},
			{flat.Alliance, 6, ""},
			{flat.SubAlliance, 7, ""},
			{flat.Association, 8, ""},
			{flat.SubAssociation, 9, ""},
			{flat.Facies, 10, ""},
			{flat.WorkingUnit, 10, "working"},
			{flat.SiteSeries, 11, ""},
		}
		var parentID *int64
		for _, step := range steps {
			if strings.TrimSpace(step.raw) == "" {
				continue
			}
			validatedName, vErr := validateHierarchyNodeName(step.raw, false)
			if vErr != nil {
				return nil, nil, fmt.Errorf("flat row %d: %w", rowIdx+1, vErr)
			}
			clean, _ := SplitBreakpointPrefix(validatedName)
			key := strings.ToLower(clean)
			if existing := desiredByClean[key]; existing != nil {
				if !sameInt64Ptr(existing.parent, parentID) {
					return nil, nil, fmt.Errorf("flat row %d places node %q under conflicting parents in the same hierarchy", rowIdx+1, clean)
				}
				if existing.level != step.level || existing.tag != step.tag {
					return nil, nil, fmt.Errorf("flat row %d places node %q at conflicting ranks in the same hierarchy", rowIdx+1, clean)
				}
				if strings.HasPrefix(validatedName, "~") {
					existing.name = validatedName
				}
				idCopy := existing.id
				parentID = &idCopy
				continue
			}
			id, ok := existingIDByClean[key]
			if !ok {
				allocated, aErr := allocate()
				if aErr != nil {
					return nil, nil, aErr
				}
				id = allocated
			}
			desiredByClean[key] = &flatPlannedNode{id: id, name: validatedName, parent: copyInt64Ptr(parentID), level: step.level, tag: step.tag}
			desiredOrder = append(desiredOrder, key)
			idCopy := id
			parentID = &idCopy
		}
	}
	return desiredByClean, desiredOrder, nil
}

// ensureFlatHierarchyRoundTrips reconciles requested flat rows with the stored
// hierarchy: existing non-flat/inverted subtrees (such as a legacy Level-1 node
// nested below Level-5 in Sample_Hierarchy) are preserved intact whenever their
// surrounding parent-child paths remain intact, while genuinely lossy edits
// (clean-name twins, broken links/cycles, or edits that would detach, bypass,
// or delete non-flat nodes) are refused without mutating the database.
func ensureFlatHierarchyRoundTrips(
	existingRecords []rawHierarchyRecord,
	rows []FlatHierarchyRow,
	allocate func() (int64, error),
) ([]*flatPlannedNode, map[int64]bool, error) {
	cycles, orphans, blanks := DetectHierarchyCyclesAndOrphans(existingRecords)
	if blanks > 0 || len(orphans) > 0 || len(cycles) > 0 {
		return nil, nil, errors.New("this hierarchy cannot be edited in the Flat Rank Table because it contains blank names, orphan links, or cycles; use the Hierarchy Tree view")
	}

	existingByID := make(map[int64]rawHierarchyRecord, len(existingRecords))
	existingIDByClean := make(map[string]int64, len(existingRecords))
	childrenCount := make(map[int64]int, len(existingRecords))
	minExistingID := int64(math.MinInt32)
	for _, rec := range existingRecords {
		existingByID[rec.id] = rec
		if rec.id < minExistingID {
			minExistingID = rec.id
		}
		if rec.parent != nil {
			childrenCount[*rec.parent]++
		}
		clean, _ := SplitBreakpointPrefix(rec.name)
		key := strings.ToLower(clean)
		if prevID, dup := existingIDByClean[key]; dup {
			prevClean, _ := SplitBreakpointPrefix(existingByID[prevID].name)
			if prevClean == "" {
				prevClean = fmt.Sprintf("ID %d", prevID)
			}
			return nil, nil, fmt.Errorf(
				"this hierarchy cannot be edited in the Flat Rank Table without losing node %q (duplicate or '~' twin names with %q); use the Hierarchy Tree view",
				prevClean, rec.name,
			)
		}
		existingIDByClean[key] = rec.id
	}

	_, _, baselineFlatRows, _ := buildHierarchyTreeAndFlatRows(existingRecords)
	baseTemp := minExistingID - 1
	baselineByClean, _, bErr := planFlatHierarchyNodes(baselineFlatRows, existingIDByClean, func() (int64, error) {
		baseTemp--
		return baseTemp, nil
	})
	if bErr != nil {
		return nil, nil, fmt.Errorf("this hierarchy cannot be edited in the Flat Rank Table (%v); use the Hierarchy Tree view", bErr)
	}
	baselineByID := make(map[int64]*flatPlannedNode, len(baselineByClean))
	for _, n := range baselineByClean {
		baselineByID[n.id] = n
	}

	unrepresentedIDs := map[int64]bool{}
	for _, rec := range existingRecords {
		baseNode := baselineByID[rec.id]
		if baseNode == nil || (rec.level >= 1 && rec.level <= 11 && baseNode.level != rec.level) {
			unrepresentedIDs[rec.id] = true
		}
	}

	nextTempID := minExistingID - 1
	tempIDs := map[int64]bool{}
	desiredByClean, desiredOrder, err := planFlatHierarchyNodes(rows, existingIDByClean, func() (int64, error) {
		nextTempID--
		tempIDs[nextTempID] = true
		return nextTempID, nil
	})
	if err != nil {
		return nil, nil, err
	}

	finalNodes := make([]*flatPlannedNode, 0, len(desiredOrder)+len(unrepresentedIDs))
	finalByID := make(map[int64]*flatPlannedNode, len(desiredOrder)+len(unrepresentedIDs))
	for _, key := range desiredOrder {
		n := desiredByClean[key]
		if unrepresentedIDs[n.id] {
			orig := existingByID[n.id]
			clean, _ := SplitBreakpointPrefix(orig.name)
			return nil, nil, fmt.Errorf(
				"this hierarchy cannot be edited in the Flat Rank Table without losing node %q (already exists as a non-flat Level %d node); use the Hierarchy Tree view",
				clean, orig.level,
			)
		}
		if orig, existed := existingByID[n.id]; existed {
			if n.tag == "" && !strings.EqualFold(strings.TrimSpace(orig.tag), "working") {
				n.tag = orig.tag
			}
			if orig.parent != nil && unrepresentedIDs[*orig.parent] {
				baseNode := baselineByID[n.id]
				if baseNode == nil || !sameInt64Ptr(n.parent, baseNode.parent) {
					hiddenClean, _ := SplitBreakpointPrefix(existingByID[*orig.parent].name)
					return nil, nil, fmt.Errorf(
						"this hierarchy cannot be edited in the Flat Rank Table without losing node %q (cannot reparent %q across a non-flat rank chain); use the Hierarchy Tree view",
						hiddenClean, orig.name,
					)
				}
				n.parent = copyInt64Ptr(orig.parent)
			}
		}
		finalNodes = append(finalNodes, n)
		finalByID[n.id] = n
	}

	requestLeafIDs := map[int64]bool{}
	for _, r := range rows {
		if r.LeafID != 0 {
			requestLeafIDs[r.LeafID] = true
		}
	}

	for _, rec := range existingRecords {
		if !unrepresentedIDs[rec.id] {
			continue
		}
		preserved := &flatPlannedNode{
			id:     rec.id,
			name:   rec.name,
			parent: copyInt64Ptr(rec.parent),
			level:  rec.level,
			tag:    rec.tag,
		}
		finalNodes = append(finalNodes, preserved)
		finalByID[rec.id] = preserved
	}

	if len(unrepresentedIDs) > 0 {
		survivingKids := make(map[int64]int, len(unrepresentedIDs))
		for _, n := range finalNodes {
			if n.parent != nil {
				survivingKids[*n.parent]++
			}
		}
		for _, rec := range existingRecords {
			if !unrepresentedIDs[rec.id] {
				continue
			}
			clean, _ := SplitBreakpointPrefix(rec.name)
			if clean == "" {
				clean = fmt.Sprintf("ID %d", rec.id)
			}
			if rec.parent != nil && finalByID[*rec.parent] == nil {
				return nil, nil, fmt.Errorf(
					"this hierarchy cannot be edited in the Flat Rank Table without losing node %q (its parent was removed); use the Hierarchy Tree view",
					clean,
				)
			}
			if childrenCount[rec.id] > 0 && survivingKids[rec.id] == 0 {
				return nil, nil, fmt.Errorf(
					"this hierarchy cannot be edited in the Flat Rank Table without losing node %q (same-rank or inverted-level nesting); use the Hierarchy Tree view",
					clean,
				)
			}
			if childrenCount[rec.id] == 0 && !requestLeafIDs[rec.id] {
				return nil, nil, fmt.Errorf(
					"this hierarchy cannot be edited in the Flat Rank Table without losing node %q (non-flat leaf rank); use the Hierarchy Tree view",
					clean,
				)
			}
		}

		collectUnrepAncestors := func(startID int64, parentOf func(int64) *int64) []int64 {
			var chain []int64
			seen := map[int64]bool{startID: true}
			curr := parentOf(startID)
			for curr != nil && !seen[*curr] {
				seen[*curr] = true
				if unrepresentedIDs[*curr] {
					chain = append(chain, *curr)
				}
				curr = parentOf(*curr)
			}
			return chain
		}
		origParentOf := func(id int64) *int64 {
			r, ok := existingByID[id]
			if !ok {
				return nil
			}
			return r.parent
		}
		finalParentOf := func(id int64) *int64 {
			n := finalByID[id]
			if n == nil {
				return nil
			}
			return n.parent
		}
		for _, rec := range existingRecords {
			if finalByID[rec.id] == nil {
				continue
			}
			before := collectUnrepAncestors(rec.id, origParentOf)
			after := collectUnrepAncestors(rec.id, finalParentOf)
			if !slices.Equal(before, after) {
				lostID := rec.id
				if len(before) > 0 {
					lostID = before[0]
				}
				clean, _ := SplitBreakpointPrefix(existingByID[lostID].name)
				return nil, nil, fmt.Errorf(
					"this hierarchy cannot be edited in the Flat Rank Table without losing node %q (same-rank or inverted-level nesting); use the Hierarchy Tree view",
					clean,
				)
			}
		}
	}

	if len(tempIDs) > 0 {
		realByTemp := make(map[int64]int64, len(tempIDs))
		for _, n := range finalNodes {
			if tempIDs[n.id] {
				allocated, aErr := allocate()
				if aErr != nil {
					return nil, nil, aErr
				}
				realByTemp[n.id] = allocated
				n.id = allocated
			}
		}
		for _, n := range finalNodes {
			if n.parent != nil {
				if realID, mapped := realByTemp[*n.parent]; mapped {
					v := realID
					n.parent = &v
				}
			}
		}
	}

	return finalNodes, unrepresentedIDs, nil
}
