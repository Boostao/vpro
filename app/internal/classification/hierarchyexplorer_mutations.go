package classification

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
)

type HierarchyAddNodeRequest struct {
	Name         string `json:"name"`
	ParentID     *int64 `json:"parentId"`
	Level        int64  `json:"level"`
	Tag          string `json:"tag,omitempty"`
	IsBreakpoint bool   `json:"isBreakpoint"`
}

func (r *HierarchyAddNodeRequest) UnmarshalJSON(data []byte) error {
	type plain HierarchyAddNodeRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

type HierarchyRenameNodeRequest struct {
	NodeID  int64  `json:"nodeId"`
	NewName string `json:"newName"`
}

func (r *HierarchyRenameNodeRequest) UnmarshalJSON(data []byte) error {
	type plain HierarchyRenameNodeRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

type HierarchyReparentNodeRequest struct {
	NodeID      int64  `json:"nodeId"`
	NewParentID *int64 `json:"newParentId"`
	NewLevel    *int64 `json:"newLevel,omitempty"`
}

func (r *HierarchyReparentNodeRequest) UnmarshalJSON(data []byte) error {
	type plain HierarchyReparentNodeRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

type HierarchyDeleteNodeRequest struct {
	NodeID          int64 `json:"nodeId"`
	CascadeChildren bool  `json:"cascadeChildren"`
}

func (r *HierarchyDeleteNodeRequest) UnmarshalJSON(data []byte) error {
	type plain HierarchyDeleteNodeRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

type HierarchyMutationResult struct {
	ContextID    string `json:"contextId"`
	Hierarchy    string `json:"hierarchy"`
	TableName    string `json:"tableName"`
	NodeID       int64  `json:"nodeId,omitempty"`
	NodeName     string `json:"nodeName,omitempty"`
	AffectedRows int    `json:"affectedRows"`
}

type SaveFlatHierarchyRequest struct {
	Rows []FlatHierarchyRow `json:"rows"`
}

func (r *SaveFlatHierarchyRequest) UnmarshalJSON(data []byte) error {
	type plain SaveFlatHierarchyRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

func allocateHierarchyNodeID(ctx context.Context, tx *sql.Tx, tableName string) (int64, error) {
	return vprocore.AllocateHierarchyNodeID(ctx, tx, hierarchyIdentityTable, tableName)
}

func validateHierarchyNodeName(rawName string, isBreak bool) (string, error) {
	trimmed := strings.TrimSpace(rawName)
	if !utf8.ValidString(trimmed) || strings.ContainsRune(trimmed, 0) {
		return "", errors.New("hierarchy node name must be valid UTF-8 text without NUL")
	}
	clean, hasBreakPrefix := SplitBreakpointPrefix(trimmed)
	if clean == "" {
		return "", errors.New("hierarchy node name cannot be blank")
	}
	final := clean
	if isBreak || hasBreakPrefix {
		final = "~" + clean
	}
	if len(utf16.Encode([]rune(final))) > 255 {
		return "", errors.New("hierarchy node name cannot exceed 255 characters")
	}
	return final, nil
}

func withHierarchyWriter(
	ctx context.Context,
	contexts *vprocore.ContextService,
	contextID string,
	opName string,
	mutate func(owner *vprocore.SqliteContext, tx *sql.Tx, hierName, tableName string) (*HierarchyMutationResult, any, error),
) (*HierarchyMutationResult, error) {
	if ctx == nil {
		return nil, fmt.Errorf("%s requires a request context", opName)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if contexts == nil {
		return nil, errors.New("classification context service is unavailable")
	}
	return vprocore.WithContextPlotRequest(ctx, contexts, contextID, func(plots *vprocore.PlotService) (*HierarchyMutationResult, error) {
		owner := plots.Projects.Sqlite
		if owner.Selection.Hierarchy == "" || owner.Selection.Hierarchy == "None" {
			return nil, errors.New("an active Hierarchy table must be selected")
		}
		hierName := owner.Selection.Hierarchy
		tableName := hierName + "_Hierarchy"

		validateFiles := func() error {
			if err := owner.ValidateMetadataWriterFiles(); err != nil {
				return err
			}
			hInfo := owner.AttachmentInfo["hierarchy"]
			if hInfo == nil {
				return errors.New("active Hierarchy file is not attached")
			}
			for role, info := range owner.AttachmentInfo {
				if strings.HasPrefix(role, "V") && os.SameFile(hInfo, info) {
					return fmt.Errorf("hierarchy database shares a file with support role %s; writes are prohibited", role)
				}
			}
			return nil
		}

		var out *HierarchyMutationResult
		err := owner.WithSelectedFileWriter(ctx, "hierarchy", validateFiles, func(conn *sql.Conn) (txErr error) {
			tx, bErr := conn.BeginTx(ctx, nil) // BEGIN IMMEDIATE
			if bErr != nil {
				return bErr
			}
			defer func() {
				if rb := tx.Rollback(); rb != nil && !errors.Is(rb, sql.ErrTxDone) {
					txErr = errors.Join(txErr, rb)
				}
			}()

			beforeState, sErr := inspectHierarchyTableState(ctx, tx, tableName)
			if sErr != nil {
				return sErr
			}
			res, proposal, mErr := mutate(owner, tx, hierName, tableName)
			if mErr != nil {
				return mErr
			}
			afterState, aErr := inspectHierarchyTableState(ctx, tx, tableName)
			if aErr != nil {
				return aErr
			}
			if err := validateHierarchyMutationTransition(opName, res, beforeState, afterState); err != nil {
				return err
			}
			rawProp, jErr := json.Marshal(struct {
				Op       string `json:"op"`
				Proposal any    `json:"proposal"`
			}{opName, proposal})
			if jErr != nil {
				return jErr
			}
			if err := vprocore.AppendTechnicalProvenance(ctx, tx, hierarchyHistoryTable, hierarchyHistorySQL, string(rawProp), opName); err != nil {
				return err
			}
			if err := validateFiles(); err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := tx.Commit(); err != nil {
				return err
			}
			res.ContextID = contextID
			res.Hierarchy = hierName
			res.TableName = tableName
			out = res
			return nil
		})
		if err != nil {
			return nil, err
		}
		return out, nil
	})
}

type hierarchyDuplicatePair struct {
	firstID  int64
	secondID int64
	rawName  string
}

type hierarchyTableState struct {
	records   []rawHierarchyRecord
	byID      map[int64]rawHierarchyRecord
	cycleIDs  []int64
	cycleSet  map[int64]bool
	orphanIDs []int64
	orphanSet map[int64]bool
	blankIDs  map[int64]bool
	dupPairs  map[[2]int64]bool
	dups      []hierarchyDuplicatePair
}

func inspectHierarchyTableState(ctx context.Context, tx *sql.Tx, tableName string) (*hierarchyTableState, error) {
	rows, err := tx.QueryContext(ctx,
		`SELECT "ID", COALESCE(CAST("Name" AS TEXT), ''), "Parent", COALESCE("Level", 11)
		 FROM main.`+vprocore.QuoteHeaderIdentifier(tableName)+` ORDER BY "ID" ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	state := &hierarchyTableState{
		byID:      map[int64]rawHierarchyRecord{},
		cycleSet:  map[int64]bool{},
		orphanSet: map[int64]bool{},
		blankIDs:  map[int64]bool{},
		dupPairs:  map[[2]int64]bool{},
	}
	idsByClean := map[string][]int64{}
	for rows.Next() {
		var r rawHierarchyRecord
		var parent sql.NullInt64
		if err := rows.Scan(&r.id, &r.name, &parent, &r.level); err != nil {
			return nil, err
		}
		if parent.Valid {
			p := parent.Int64
			r.parent = &p
		}
		state.byID[r.id] = r
		cleanName, _ := SplitBreakpointPrefix(r.name)
		lowerName := strings.ToLower(strings.TrimSpace(cleanName))
		if lowerName == "" {
			state.blankIDs[r.id] = true
		} else {
			for _, prevID := range idsByClean[lowerName] {
				pairKey := [2]int64{min(prevID, r.id), max(prevID, r.id)}
				state.dupPairs[pairKey] = true
				state.dups = append(state.dups, hierarchyDuplicatePair{
					firstID:  prevID,
					secondID: r.id,
					rawName:  r.name,
				})
			}
			idsByClean[lowerName] = append(idsByClean[lowerName], r.id)
		}
		state.records = append(state.records, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	cycles, orphans, _ := DetectHierarchyCyclesAndOrphans(state.records)
	state.cycleIDs = cycles
	for _, id := range cycles {
		state.cycleSet[id] = true
	}
	state.orphanIDs = orphans
	for _, id := range orphans {
		state.orphanSet[id] = true
	}
	return state, nil
}

func validateHierarchyMutationTransition(
	opName string,
	res *HierarchyMutationResult,
	before *hierarchyTableState,
	after *hierarchyTableState,
) error {
	if opName == "hierarchy_save_flat_rows" {
		if len(after.dups) > 0 {
			d := after.dups[0]
			return fmt.Errorf("duplicate hierarchy node name %q (nodes %d and %d)", d.rawName, d.firstID, d.secondID)
		}
		if len(after.blankIDs) > 0 {
			return errors.New("hierarchy cannot contain blank node names")
		}
		if len(after.orphanIDs) > 0 {
			return fmt.Errorf("hierarchy contains orphan parent reference on node(s) %v", after.orphanIDs)
		}
		if len(after.cycleIDs) > 0 {
			return fmt.Errorf("hierarchy mutation rejected: cycle detected involving node(s) %v", after.cycleIDs)
		}
		return nil
	}

	var targetID int64
	if res != nil {
		targetID = res.NodeID
	}
	isNameEdit := opName == "hierarchy_add_node" || opName == "hierarchy_rename_node" || opName == "hierarchy_toggle_breakpoint"

	for _, d := range after.dups {
		pairKey := [2]int64{min(d.firstID, d.secondID), max(d.firstID, d.secondID)}
		if !before.dupPairs[pairKey] || (isNameEdit && (d.firstID == targetID || d.secondID == targetID)) {
			return fmt.Errorf("duplicate hierarchy node name %q (nodes %d and %d)", d.rawName, d.firstID, d.secondID)
		}
	}

	for id := range after.blankIDs {
		if !before.blankIDs[id] || (isNameEdit && id == targetID) {
			return errors.New("hierarchy cannot contain blank node names")
		}
	}

	var offendingOrphans []int64
	for _, id := range after.orphanIDs {
		if !before.orphanSet[id] || (opName == "hierarchy_reparent_node" && id == targetID) {
			offendingOrphans = append(offendingOrphans, id)
		}
	}
	if len(offendingOrphans) > 0 {
		return fmt.Errorf("hierarchy contains orphan parent reference on node(s) %v", offendingOrphans)
	}

	var newCycles []int64
	for _, id := range after.cycleIDs {
		if !before.cycleSet[id] {
			newCycles = append(newCycles, id)
		}
	}
	if len(newCycles) > 0 {
		return fmt.Errorf("hierarchy mutation rejected: cycle detected involving node(s) %v", after.cycleIDs)
	}

	if opName == "hierarchy_reparent_node" {
		if after.cycleSet[targetID] {
			return fmt.Errorf("hierarchy mutation rejected: cycle detected involving node(s) %v", after.cycleIDs)
		}
		if rec, ok := after.byID[targetID]; ok {
			visited := map[int64]bool{targetID: true}
			curr := rec.parent
			for curr != nil {
				if visited[*curr] || after.cycleSet[*curr] {
					return fmt.Errorf("hierarchy mutation rejected: cycle detected involving node(s) %v", after.cycleIDs)
				}
				next, exists := after.byID[*curr]
				if !exists {
					break
				}
				visited[*curr] = true
				curr = next.parent
			}
		}
	}
	return nil
}

func resolveSafePromoteParent(ctx context.Context, tx *sql.Tx, tableName string, nodeID int64, parent sql.NullInt64) (*int64, error) {
	if !parent.Valid || parent.Int64 == nodeID {
		return nil, nil
	}
	state, err := inspectHierarchyTableState(ctx, tx, tableName)
	if err != nil {
		return nil, err
	}
	if _, exists := state.byID[parent.Int64]; !exists {
		return nil, nil
	}
	visited := map[int64]bool{nodeID: true}
	curr := &parent.Int64
	for curr != nil {
		if visited[*curr] || state.cycleSet[*curr] {
			return nil, nil
		}
		rec, ok := state.byID[*curr]
		if !ok {
			break
		}
		visited[*curr] = true
		curr = rec.parent
	}
	p := parent.Int64
	return &p, nil
}

func hierarchyTableHasTagColumn(ctx context.Context, tx *sql.Tx, tableName string) bool {
	cols, err := vprocore.ReadSQLiteStorageColumns(ctx, tx, "main", tableName)
	if err != nil {
		return false
	}
	for _, c := range cols {
		if strings.EqualFold(c.Name, "Tag") {
			return true
		}
	}
	return false
}

func AddHierarchyNode(ctx context.Context, contexts *vprocore.ContextService, contextID string, request HierarchyAddNodeRequest) (*HierarchyMutationResult, error) {
	finalName, err := validateHierarchyNodeName(request.Name, request.IsBreakpoint)
	if err != nil {
		return nil, err
	}
	lvl := request.Level
	if lvl == 0 {
		lvl = 11
	}
	if lvl < 1 || lvl > 11 {
		return nil, fmt.Errorf("hierarchy Level must be between 1 and 11, got %d", lvl)
	}

	return withHierarchyWriter(ctx, contexts, contextID, "hierarchy_add_node", func(_ *vprocore.SqliteContext, tx *sql.Tx, _, tableName string) (*HierarchyMutationResult, any, error) {
		qTable := vprocore.QuoteHeaderIdentifier(tableName)
		if request.ParentID != nil {
			var pExists bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM main.`+qTable+` WHERE "ID" = ?)`, *request.ParentID).Scan(&pExists); err != nil {
				return nil, nil, err
			}
			if !pExists {
				return nil, nil, fmt.Errorf("parent hierarchy node %d does not exist", *request.ParentID)
			}
		}
		newID, err := allocateHierarchyNodeID(ctx, tx, tableName)
		if err != nil {
			return nil, nil, err
		}
		if hierarchyTableHasTagColumn(ctx, tx, tableName) && strings.TrimSpace(request.Tag) != "" {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO main.`+qTable+` ("ID","Name","Parent","Level","Tag") VALUES (?,?,?,?,?)`,
				newID, finalName, request.ParentID, lvl, strings.TrimSpace(request.Tag),
			); err != nil {
				return nil, nil, err
			}
		} else {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO main.`+qTable+` ("ID","Name","Parent","Level") VALUES (?,?,?,?)`,
				newID, finalName, request.ParentID, lvl,
			); err != nil {
				return nil, nil, err
			}
		}
		return &HierarchyMutationResult{
			NodeID:       newID,
			NodeName:     finalName,
			AffectedRows: 1,
		}, request, nil
	})
}

func RenameHierarchyNode(ctx context.Context, contexts *vprocore.ContextService, contextID string, request HierarchyRenameNodeRequest) (*HierarchyMutationResult, error) {
	finalName, err := validateHierarchyNodeName(request.NewName, false)
	if err != nil {
		return nil, err
	}
	return withHierarchyWriter(ctx, contexts, contextID, "hierarchy_rename_node", func(_ *vprocore.SqliteContext, tx *sql.Tx, _, tableName string) (*HierarchyMutationResult, any, error) {
		qTable := vprocore.QuoteHeaderIdentifier(tableName)
		res, err := tx.ExecContext(ctx, `UPDATE main.`+qTable+` SET "Name" = ? WHERE "ID" = ?`, finalName, request.NodeID)
		if err != nil {
			return nil, nil, err
		}
		n, err := res.RowsAffected()
		if err != nil || n != 1 {
			return nil, nil, fmt.Errorf("hierarchy node %d does not exist", request.NodeID)
		}
		return &HierarchyMutationResult{
			NodeID:       request.NodeID,
			NodeName:     finalName,
			AffectedRows: 1,
		}, request, nil
	})
}

func ReparentHierarchyNode(ctx context.Context, contexts *vprocore.ContextService, contextID string, request HierarchyReparentNodeRequest) (*HierarchyMutationResult, error) {
	if request.NewParentID != nil && *request.NewParentID == request.NodeID {
		return nil, fmt.Errorf("hierarchy cycle detected: node %d cannot be its own parent", request.NodeID)
	}
	if request.NewLevel != nil && (*request.NewLevel < 1 || *request.NewLevel > 11) {
		return nil, fmt.Errorf("hierarchy Level must be between 1 and 11, got %d", *request.NewLevel)
	}

	return withHierarchyWriter(ctx, contexts, contextID, "hierarchy_reparent_node", func(_ *vprocore.SqliteContext, tx *sql.Tx, _, tableName string) (*HierarchyMutationResult, any, error) {
		qTable := vprocore.QuoteHeaderIdentifier(tableName)
		if request.NewParentID != nil {
			var pExists bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM main.`+qTable+` WHERE "ID" = ?)`, *request.NewParentID).Scan(&pExists); err != nil {
				return nil, nil, err
			}
			if !pExists {
				return nil, nil, fmt.Errorf("target parent node %d does not exist", *request.NewParentID)
			}
		}

		var res sql.Result
		var err error
		if request.NewLevel != nil {
			res, err = tx.ExecContext(ctx, `UPDATE main.`+qTable+` SET "Parent" = ?, "Level" = ? WHERE "ID" = ?`, request.NewParentID, *request.NewLevel, request.NodeID)
		} else {
			res, err = tx.ExecContext(ctx, `UPDATE main.`+qTable+` SET "Parent" = ? WHERE "ID" = ?`, request.NewParentID, request.NodeID)
		}
		if err != nil {
			return nil, nil, err
		}
		n, err := res.RowsAffected()
		if err != nil || n != 1 {
			return nil, nil, fmt.Errorf("hierarchy node %d does not exist", request.NodeID)
		}
		return &HierarchyMutationResult{
			NodeID:       request.NodeID,
			AffectedRows: 1,
		}, request, nil
	})
}

func ToggleHierarchyBreakpoint(ctx context.Context, contexts *vprocore.ContextService, contextID string, nodeID int64) (*HierarchyMutationResult, error) {
	return withHierarchyWriter(ctx, contexts, contextID, "hierarchy_toggle_breakpoint", func(_ *vprocore.SqliteContext, tx *sql.Tx, _, tableName string) (*HierarchyMutationResult, any, error) {
		qTable := vprocore.QuoteHeaderIdentifier(tableName)
		var currentName string
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(CAST("Name" AS TEXT), '') FROM main.`+qTable+` WHERE "ID" = ?`, nodeID).Scan(&currentName); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, nil, fmt.Errorf("hierarchy node %d does not exist", nodeID)
			}
			return nil, nil, err
		}
		clean, isBrk := SplitBreakpointPrefix(currentName)
		nextName, err := validateHierarchyNodeName(clean, !isBrk)
		if err != nil {
			return nil, nil, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE main.`+qTable+` SET "Name" = ? WHERE "ID" = ?`, nextName, nodeID); err != nil {
			return nil, nil, err
		}
		return &HierarchyMutationResult{
			NodeID:       nodeID,
			NodeName:     nextName,
			AffectedRows: 1,
		}, map[string]any{"nodeId": nodeID, "before": currentName, "after": nextName}, nil
	})
}

func DeleteHierarchyNode(ctx context.Context, contexts *vprocore.ContextService, contextID string, request HierarchyDeleteNodeRequest) (*HierarchyMutationResult, error) {
	return withHierarchyWriter(ctx, contexts, contextID, "hierarchy_delete_node", func(_ *vprocore.SqliteContext, tx *sql.Tx, _, tableName string) (*HierarchyMutationResult, any, error) {
		qTable := vprocore.QuoteHeaderIdentifier(tableName)
		var parent sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT "Parent" FROM main.`+qTable+` WHERE "ID" = ?`, request.NodeID).Scan(&parent); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, nil, fmt.Errorf("hierarchy node %d does not exist", request.NodeID)
			}
			return nil, nil, err
		}

		// Reserve all existing positive IDs in __VPRO_HierarchyIdentity before deleting so deleted IDs are never reused!
		if err := vprocore.SeedHierarchyNodeIDs(ctx, tx, hierarchyIdentityTable, tableName); err != nil {
			return nil, nil, err
		}

		affected := 0
		if request.CascadeChildren {
			// Collect full descendant subtree iteratively
			toDelete := []int64{request.NodeID}
			seen := map[int64]bool{request.NodeID: true}
			for idx := 0; idx < len(toDelete); idx++ {
				curr := toDelete[idx]
				rows, err := tx.QueryContext(ctx, `SELECT "ID" FROM main.`+qTable+` WHERE "Parent" = ?`, curr)
				if err != nil {
					return nil, nil, err
				}
				if scanErr := func() error {
					defer rows.Close()
					for rows.Next() {
						var cid int64
						if err := rows.Scan(&cid); err != nil {

							return err
						}
						if !seen[cid] {
							seen[cid] = true
							toDelete = append(toDelete, cid)
						}
					}
					return rows.Err()
				}(); scanErr != nil {
					return nil, nil, scanErr
				}
			}
			for i := len(toDelete) - 1; i >= 0; i-- {
				res, err := tx.ExecContext(ctx, `DELETE FROM main.`+qTable+` WHERE "ID" = ?`, toDelete[i])
				if err != nil {
					return nil, nil, err
				}
				n, _ := res.RowsAffected()
				affected += int(n)
			}
		} else {
			parentPtr, pErr := resolveSafePromoteParent(ctx, tx, tableName, request.NodeID, parent)
			if pErr != nil {
				return nil, nil, pErr
			}
			if _, err := tx.ExecContext(ctx, `UPDATE main.`+qTable+` SET "Parent" = ? WHERE "Parent" = ?`, parentPtr, request.NodeID); err != nil {
				return nil, nil, err
			}
			res, err := tx.ExecContext(ctx, `DELETE FROM main.`+qTable+` WHERE "ID" = ?`, request.NodeID)
			if err != nil {
				return nil, nil, err
			}
			n, _ := res.RowsAffected()
			affected = int(n)
		}

		return &HierarchyMutationResult{
			NodeID:       request.NodeID,
			AffectedRows: affected,
		}, request, nil
	})
}
