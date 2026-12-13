package classification

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
)

type SetHierarchyBreaksOnChildrenRequest struct {
	TableName    string `json:"tableName,omitempty"`
	ParentNodeID int64  `json:"parentNodeId"`
	SetBreak     bool   `json:"setBreak"`
	Recursive    bool   `json:"recursive,omitempty"`
}

func (r *SetHierarchyBreaksOnChildrenRequest) UnmarshalJSON(data []byte) error {
	type plain SetHierarchyBreaksOnChildrenRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

type HierarchyBulkBreakResult struct {
	ContextID     string  `json:"contextId"`
	Hierarchy     string  `json:"hierarchy"`
	TableName     string  `json:"tableName"`
	ParentNodeID  int64   `json:"parentNodeId"`
	SetBreak      bool    `json:"setBreak"`
	Recursive     bool    `json:"recursive"`
	AffectedRows  int     `json:"affectedRows"`
	UnchangedRows int     `json:"unchangedRows"`
	UpdatedIDs    []int64 `json:"updatedIds"`
	HistoryID     int64   `json:"historyId,omitempty"`
	AuditRowID    int64   `json:"auditRowId,omitempty"`
}

type SaveHierarchyUnderNodeRequest struct {
	SourceHierarchy string `json:"sourceHierarchy,omitempty"`
	RootNodeID      int64  `json:"rootNodeId"`
	NewName         string `json:"newName"`
	Destination     string `json:"destination,omitempty"` // "project" (default) | "new_file"
	FilePath        string `json:"filePath,omitempty"`
	Activate        bool   `json:"activate,omitempty"`
}

func (r *SaveHierarchyUnderNodeRequest) UnmarshalJSON(data []byte) error {
	type plain SaveHierarchyUnderNodeRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

type SaveHierarchyUnderNodeResult struct {
	ContextID   string                 `json:"contextId"`
	Name        string                 `json:"name"`
	TableName   string                 `json:"tableName"`
	FilePath    string                 `json:"filePath"`
	SourceTable string                 `json:"sourceTable"`
	RootNodeID  int64                  `json:"rootNodeId"`
	NewRootID   int64                  `json:"newRootId"`
	NodeCount   int                    `json:"nodeCount"`
	Activated   bool                   `json:"activated"`
	NewState    *vprocore.ProjectState `json:"newState,omitempty"`
	HistoryID   int64                  `json:"historyId,omitempty"`
	AuditRowID  int64                  `json:"auditRowId,omitempty"`
}

type MergeHierarchyTablesRequest struct {
	TargetHierarchy string `json:"targetHierarchy,omitempty"`
	SourceHierarchy string `json:"sourceHierarchy"`
	SourceDBPath    string `json:"sourceDbPath,omitempty"`
	Mode            string `json:"mode"` // "skip_existing" | "overwrite_existing"
}

func (r *MergeHierarchyTablesRequest) UnmarshalJSON(data []byte) error {
	type plain MergeHierarchyTablesRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

type HierarchyMergeConflict struct {
	SourceID   int64  `json:"sourceId"`
	SourceName string `json:"sourceName"`
	TargetID   int64  `json:"targetId"`
	TargetName string `json:"targetName"`
	Resolution string `json:"resolution"` // "skipped" | "overwritten"
	Reason     string `json:"reason"`
}

type MergeHierarchyTablesResult struct {
	ContextID        string                   `json:"contextId"`
	TargetHierarchy  string                   `json:"targetHierarchy"`
	TargetTable      string                   `json:"targetTable"`
	SourceTable      string                   `json:"sourceTable"`
	Mode             string                   `json:"mode"`
	AddedCount       int                      `json:"addedCount"`
	OverwrittenCount int                      `json:"overwrittenCount"`
	SkippedCount     int                      `json:"skippedCount"`
	Conflicts        []HierarchyMergeConflict `json:"conflicts"`
	HistoryID        int64                    `json:"historyId,omitempty"`
	AuditRowID       int64                    `json:"auditRowId,omitempty"`
}

type fullHierarchyRow struct {
	id         int64
	name       string
	parent     *int64
	level      sql.NullInt64
	tag        sql.NullString
	myOrder    any
	childID    any
	startChild any
	lastChild  any
	flag       any
}

func stripHierarchySuffix(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) > len("_Hierarchy") && strings.EqualFold(trimmed[len(trimmed)-len("_Hierarchy"):], "_Hierarchy") {
		return trimmed[:len(trimmed)-len("_Hierarchy")]
	}
	return trimmed
}

func resolveHierarchyTargetRoleAndTable(owner *vprocore.SqliteContext, rawName string) (role, baseName, tableName string, err error) {
	base := stripHierarchySuffix(rawName)
	if base == "" {
		base = strings.TrimSpace(owner.Selection.Hierarchy)
	}
	if base == "" || strings.EqualFold(base, "None") {
		return "", "", "", errors.New("an active or explicit Hierarchy table is required")
	}
	if strings.ContainsAny(base, "\x00.`\"") {
		return "", "", "", fmt.Errorf("invalid hierarchy table name %q", rawName)
	}
	role = "project"
	if owner.Selection.Hierarchy != "" && !strings.EqualFold(owner.Selection.Hierarchy, "None") && strings.EqualFold(base, owner.Selection.Hierarchy) {
		role = "hierarchy"
		base = owner.Selection.Hierarchy
	}
	return role, base, base + "_Hierarchy", nil
}

func runHierarchyRoleImmediateTx(
	ctx context.Context,
	owner *vprocore.SqliteContext,
	role string,
	fn func(tx *sql.Tx) error,
) error {
	if role == "hierarchy" {
		validateFiles := func() error {
			if err := owner.ValidateMetadataWriterFiles(); err != nil {
				return err
			}
			hInfo := owner.AttachmentInfo["hierarchy"]
			if hInfo == nil {
				return errors.New("active Hierarchy file is not attached")
			}
			for r, info := range owner.AttachmentInfo {
				if strings.HasPrefix(r, "V") && os.SameFile(hInfo, info) {
					return fmt.Errorf("hierarchy database shares a file with support role %s; writes are prohibited", r)
				}
			}
			return nil
		}
		return owner.WithSelectedFileWriter(ctx, "hierarchy", validateFiles, func(conn *sql.Conn) (txErr error) {
			tx, bErr := conn.BeginTx(ctx, nil)
			if bErr != nil {
				return bErr
			}
			defer func() {
				if rb := tx.Rollback(); rb != nil && !errors.Is(rb, sql.ErrTxDone) {
					txErr = errors.Join(txErr, rb)
				}
			}()
			if err := fn(tx); err != nil {
				return err
			}
			if err := validateFiles(); err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			return tx.Commit()
		})
	}
	return owner.WithMetadataWriter(ctx, func(conn *sql.Conn) (txErr error) {
		tx, bErr := conn.BeginTx(ctx, nil)
		if bErr != nil {
			return bErr
		}
		defer func() {
			if rb := tx.Rollback(); rb != nil && !errors.Is(rb, sql.ErrTxDone) {
				txErr = errors.Join(txErr, rb)
			}
		}()
		if err := fn(tx); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		return tx.Commit()
	})
}

func appendHierarchyHistoryAndAudit(
	ctx context.Context,
	tx *sql.Tx,
	projectName string,
	tableName string,
	user string,
	opName string,
	proposal any,
	beforeSummary string,
	afterSummary string,
) (historyID int64, auditID int64, err error) {
	rawProp, jErr := json.Marshal(struct {
		Op       string `json:"op"`
		Table    string `json:"table"`
		Proposal any    `json:"proposal"`
	}{opName, tableName, proposal})
	if jErr != nil {
		return 0, 0, jErr
	}
	if err := vprocore.AppendTechnicalProvenance(ctx, tx, hierarchyHistoryTable, hierarchyHistorySQL, string(rawProp), opName); err != nil {
		return 0, 0, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(ID), 0) FROM main.`+vprocore.QuoteHeaderIdentifier(hierarchyHistoryTable)).Scan(&historyID); err != nil {
		return 0, 0, err
	}

	if strings.TrimSpace(projectName) != "" {
		auditTable := projectName + "_Audit"
		var hasAudit bool
		if err := tx.QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM main.sqlite_master WHERE type='table' AND name COLLATE BINARY=?)`,
			auditTable,
		).Scan(&hasAudit); err != nil {
			return 0, 0, err
		}
		if hasAudit {
			actor := strings.TrimSpace(user)
			if actor == "" {
				actor = "VPro"
			}
			editField := opName
			auditID, err = vprocore.RecordAudit(ctx, tx, vprocore.AuditWriteEntry{
				Schema:     "main",
				Project:    projectName,
				User:       actor,
				PlotNumber: nil,
				Table:      tableName,
				EditField:  &editField,
				BeforeEdit: beforeSummary,
				AfterEdit:  afterSummary,
				Restore:    0,
				Flag:       0,
			})
			if err != nil {
				return 0, 0, fmt.Errorf("record hierarchy audit: %w", err)
			}
		}
	}
	return historyID, auditID, nil
}

func readFullHierarchyRows(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, schema, tableName string) ([]fullHierarchyRow, error) {
	master := `sqlite_master`
	pragma := `PRAGMA table_info(` + vprocore.QuoteHeaderIdentifier(tableName) + `)`
	tableRef := vprocore.QuoteHeaderIdentifier(tableName)
	if strings.TrimSpace(schema) != "" {
		qSchema := vprocore.QuoteHeaderIdentifier(schema)
		master = qSchema + `.sqlite_master`
		pragma = `PRAGMA ` + qSchema + `.table_info(` + vprocore.QuoteHeaderIdentifier(tableName) + `)`
		tableRef = qSchema + `.` + tableRef
	}
	var physical int
	if err := q.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM `+master+` WHERE type='table' AND name COLLATE BINARY=?`,
		tableName,
	).Scan(&physical); err != nil {
		return nil, err
	}
	if physical != 1 {
		return nil, fmt.Errorf("hierarchy table %s does not exist", tableName)
	}
	colSet := map[string]bool{}
	colRows, err := q.QueryContext(ctx, pragma)
	if err != nil {
		return nil, err
	}
	if cErr := func() (scanErr error) {
		defer func() { scanErr = errors.Join(scanErr, colRows.Close()) }()
		for colRows.Next() {
			var cid, notNull, pk int
			var name, decl string
			var dflt any
			if sErr := colRows.Scan(&cid, &name, &decl, &notNull, &dflt, &pk); sErr != nil {
				return sErr
			}
			colSet[name] = true
		}
		return colRows.Err()
	}(); cErr != nil {
		return nil, cErr
	}
	optExpr := func(col string) string {
		if colSet[col] {
			return vprocore.QuoteHeaderIdentifier(col)
		}
		return "NULL"
	}
	query := fmt.Sprintf(
		`SELECT "ID", COALESCE(CAST("Name" AS TEXT), ''), "Parent", "Level", %s, %s, %s, %s, %s, %s FROM %s ORDER BY "ID" ASC`,
		optExpr("Tag"), optExpr("MyOrder"), optExpr("ChildID"), optExpr("StartChild"), optExpr("LastChild"), optExpr("Flag"),
		tableRef,
	)
	rows, err := q.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	var out []fullHierarchyRow
	if scanErr := func() (closeErr error) {
		defer func() { closeErr = errors.Join(closeErr, rows.Close()) }()
		for rows.Next() {
			var r fullHierarchyRow
			var parent sql.NullInt64
			if err := rows.Scan(&r.id, &r.name, &parent, &r.level, &r.tag, &r.myOrder, &r.childID, &r.startChild, &r.lastChild, &r.flag); err != nil {
				return err
			}
			if parent.Valid {
				p := parent.Int64
				r.parent = &p
			}
			out = append(out, r)
		}
		return rows.Err()
	}(); scanErr != nil {
		return nil, scanErr
	}
	return out, nil
}

// SetHierarchyBreaksOnChildren atomically sets or clears the '~' report breakpoint prefix across
// all direct children (or all descendants when request.Recursive is true) of request.ParentNodeID,
// normalizing any duplicate '~~' prefixes cleanly and recording undo history + <Project>_Audit.
func SetHierarchyBreaksOnChildren(
	ctx context.Context,
	contexts *vprocore.ContextService,
	contextID string,
	request SetHierarchyBreaksOnChildrenRequest,
) (*HierarchyBulkBreakResult, error) {
	if ctx == nil {
		return nil, errors.New("bulk hierarchy breakpoints require a request context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if contexts == nil {
		return nil, errors.New("classification context service is unavailable")
	}

	return vprocore.WithContextPlotRequest(ctx, contexts, contextID, func(plots *vprocore.PlotService) (*HierarchyBulkBreakResult, error) {
		owner := plots.Projects.Sqlite
		role, hierName, tableName, err := resolveHierarchyTargetRoleAndTable(owner, request.TableName)
		if err != nil {
			return nil, err
		}

		var out *HierarchyBulkBreakResult
		err = runHierarchyRoleImmediateTx(ctx, owner, role, func(tx *sql.Tx) error {
			beforeState, sErr := inspectHierarchyTableState(ctx, tx, tableName)
			if sErr != nil {
				return sErr
			}

			// Build parent -> sorted child IDs adjacency map from live snapshot.
			childrenByParent := map[int64][]rawHierarchyRecord{}
			var rootNodes []rawHierarchyRecord
			for _, rec := range beforeState.records {
				if rec.parent == nil {
					rootNodes = append(rootNodes, rec)
				} else {
					childrenByParent[*rec.parent] = append(childrenByParent[*rec.parent], rec)
				}
			}

			var targets []rawHierarchyRecord
			seen := map[int64]bool{}
			enqueue := func(rec rawHierarchyRecord) {
				if !seen[rec.id] {
					seen[rec.id] = true
					targets = append(targets, rec)
				}
			}

			if request.ParentNodeID == 0 {
				for _, r := range rootNodes {
					enqueue(r)
				}
			} else {
				if _, exists := beforeState.byID[request.ParentNodeID]; !exists {
					return fmt.Errorf("parent hierarchy node %d does not exist in %s", request.ParentNodeID, tableName)
				}
				seen[request.ParentNodeID] = true // never mutate parentNodeID itself even if a legacy cycle points back to it
				for _, child := range childrenByParent[request.ParentNodeID] {
					enqueue(child)
				}
			}

			if request.Recursive {
				for i := 0; i < len(targets); i++ {
					curr := targets[i]
					for _, child := range childrenByParent[curr.id] {
						enqueue(child)
					}
				}
			}

			type breakDelta struct {
				NodeID int64  `json:"nodeId"`
				Before string `json:"before"`
				After  string `json:"after"`
			}
			deltas := make([]breakDelta, 0, len(targets))
			updatedIDs := []int64{}
			unchanged := 0
			qTable := vprocore.QuoteHeaderIdentifier(tableName)

			for _, rec := range targets {
				clean, _ := SplitBreakpointPrefix(rec.name)
				nextName, vErr := validateHierarchyNodeName(clean, request.SetBreak)
				if vErr != nil {
					return fmt.Errorf("hierarchy node %d: %w", rec.id, vErr)
				}
				if nextName == rec.name {
					unchanged++
					continue
				}
				if _, uErr := tx.ExecContext(ctx,
					`UPDATE main.`+qTable+` SET "Name" = ? WHERE "ID" = ?`,
					nextName, rec.id,
				); uErr != nil {
					return uErr
				}
				deltas = append(deltas, breakDelta{NodeID: rec.id, Before: rec.name, After: nextName})
				updatedIDs = append(updatedIDs, rec.id)
			}

			afterState, aErr := inspectHierarchyTableState(ctx, tx, tableName)
			if aErr != nil {
				return aErr
			}
			if err := validateHierarchyMutationTransition("hierarchy_bulk_breaks", nil, beforeState, afterState); err != nil {
				return err
			}

			var historyID, auditID int64
			if len(deltas) > 0 {
				action := "clear_breaks"
				if request.SetBreak {
					action = "set_breaks"
				}
				beforeSum := fmt.Sprintf("parent=%d recursive=%t targets=%d", request.ParentNodeID, request.Recursive, len(targets))
				afterSum := fmt.Sprintf("%s updated=%d unchanged=%d", action, len(deltas), unchanged)
				historyID, auditID, err = appendHierarchyHistoryAndAudit(
					ctx, tx, owner.Selection.Project, tableName, plots.CurrentUser,
					"SetHierarchyBreaksOnChildren",
					map[string]any{
						"parentNodeId": request.ParentNodeID,
						"setBreak":     request.SetBreak,
						"recursive":    request.Recursive,
						"deltas":       deltas,
					},
					beforeSum,
					afterSum,
				)
				if err != nil {
					return err
				}
			}

			out = &HierarchyBulkBreakResult{
				ContextID:     contextID,
				Hierarchy:     hierName,
				TableName:     tableName,
				ParentNodeID:  request.ParentNodeID,
				SetBreak:      request.SetBreak,
				Recursive:     request.Recursive,
				AffectedRows:  len(deltas),
				UnchangedRows: unchanged,
				UpdatedIDs:    updatedIDs,
				HistoryID:     historyID,
				AuditRowID:    auditID,
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		return out, nil
	})
}

// SaveHierarchyUnderNode extracts the acyclic subtree rooted at request.RootNodeID into a brand-new
// VP08 *_Hierarchy table (_table_metadata stamped 'VP08'), re-rooting RootNodeID cleanly while
// preserving relative BEC levels, '~' breakpoints, child links, and audit provenance.
func SaveHierarchyUnderNode(
	ctx context.Context,
	contexts *vprocore.ContextService,
	contextID string,
	request SaveHierarchyUnderNodeRequest,
) (*SaveHierarchyUnderNodeResult, error) {
	if ctx == nil {
		return nil, errors.New("saving hierarchy subtree requires a request context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if contexts == nil {
		return nil, errors.New("classification context service is unavailable")
	}
	if request.RootNodeID == 0 {
		return nil, errors.New("valid non-zero rootNodeId is required")
	}
	newName, err := validateClassificationObjectName(stripHierarchySuffix(request.NewName), "Hierarchy")
	if err != nil {
		return nil, err
	}
	dest := strings.ToLower(strings.TrimSpace(request.Destination))
	if dest == "" {
		if strings.TrimSpace(request.FilePath) != "" {
			dest = "new_file"
		} else {
			dest = "project"
		}
	}
	if dest != "project" && dest != "new_file" {
		return nil, fmt.Errorf("unsupported hierarchy destination %q", request.Destination)
	}

	var out *SaveHierarchyUnderNodeResult
	var targetPath string
	var currentSelection vprocore.DesktopSelection

	_, err = vprocore.WithContextPlotRequest(ctx, contexts, contextID, func(plots *vprocore.PlotService) (struct{}, error) {
		owner := plots.Projects.Sqlite
		if owner.ReadOnly {
			return struct{}{}, vprocore.ErrReadOnlyContext
		}
		if err := plots.CheckEditLock(); err != nil {
			return struct{}{}, err
		}
		currentSelection = owner.Selection
		srcRole, _, srcTable, rErr := resolveHierarchyTargetRoleAndTable(owner, request.SourceHierarchy)
		if rErr != nil {
			return struct{}{}, rErr
		}
		destTable := newName + "_Hierarchy"

		var allRows []fullHierarchyRow
		if snapErr := owner.WithReadSnapshot(ctx, func(tx *sql.Tx) error {
			var err error
			allRows, err = readFullHierarchyRows(ctx, tx, srcRole, srcTable)
			return err
		}); snapErr != nil {
			return struct{}{}, snapErr
		}

		byID := make(map[int64]fullHierarchyRow, len(allRows))
		childrenByParent := map[int64][]fullHierarchyRow{}
		rawRecords := make([]rawHierarchyRecord, 0, len(allRows))
		for _, r := range allRows {
			byID[r.id] = r
			if r.parent != nil {
				childrenByParent[*r.parent] = append(childrenByParent[*r.parent], r)
			}
			lvl := int64(11)
			if r.level.Valid {
				lvl = r.level.Int64
			}
			rawRecords = append(rawRecords, rawHierarchyRecord{
				id: r.id, name: r.name, parent: r.parent, level: lvl, tag: r.tag.String,
			})
		}

		rootRow, exists := byID[request.RootNodeID]
		if !exists {
			return struct{}{}, fmt.Errorf("root hierarchy node %d does not exist in %s", request.RootNodeID, srcTable)
		}

		// Refuse extracting a subtree if any node in the subtree participates in a parent cycle.
		cycles, _, _ := DetectHierarchyCyclesAndOrphans(rawRecords)
		cycleSet := map[int64]bool{}
		for _, cid := range cycles {
			cycleSet[cid] = true
		}

		// Deterministic BFS traversal from rootRow (parents strictly before children).
		subtree := []fullHierarchyRow{rootRow}
		visited := map[int64]bool{rootRow.id: true}
		for i := 0; i < len(subtree); i++ {
			curr := subtree[i]
			if cycleSet[curr.id] {
				return struct{}{}, fmt.Errorf("cannot extract hierarchy subtree under node %d: subtree contains a parent cycle involving node %d", request.RootNodeID, curr.id)
			}
			kids := slices.Clone(childrenByParent[curr.id])
			slices.SortFunc(kids, func(a, b fullHierarchyRow) int {
				if a.id < b.id {
					return -1
				}
				if a.id > b.id {
					return 1
				}
				return 0
			})
			for _, kid := range kids {
				if visited[kid.id] {
					return struct{}{}, fmt.Errorf("cannot extract hierarchy subtree under node %d: cycle detected at node %d", request.RootNodeID, kid.id)
				}
				visited[kid.id] = true
				subtree = append(subtree, kid)
			}
		}

		// Remap to fresh monotonic IDs 1..N while re-rooting RootNodeID (Parent=NULL)
		// and preserving exact relative BEC levels, '~' breakpoints, and legacy columns.
		type remappedRow struct {
			newID  int64
			parent *int64
			name   string
			row    fullHierarchyRow
		}
		idMap := make(map[int64]int64, len(subtree))
		remapped := make([]remappedRow, 0, len(subtree))
		for idx, item := range subtree {
			clean, isBreak := SplitBreakpointPrefix(item.name)
			normName, vErr := validateHierarchyNodeName(clean, isBreak)
			if vErr != nil {
				return struct{}{}, fmt.Errorf("subtree node %d: %w", item.id, vErr)
			}
			newID := int64(idx + 1)
			idMap[item.id] = newID
			var newParent *int64
			if idx > 0 && item.parent != nil {
				mappedParent := idMap[*item.parent]
				newParent = &mappedParent
			}
			remapped = append(remapped, remappedRow{
				newID:  newID,
				parent: newParent,
				name:   normName,
				row:    item,
			})
		}

		var historyID, auditID int64
		writeSubtree := func(tx *sql.Tx, projectName string) error {
			if err := createHierarchyTableObjectsInTxWithVersion(ctx, tx, newName, "VP08"); err != nil {
				return err
			}
			qDest := vprocore.QuoteHeaderIdentifier(destTable)
			for _, item := range remapped {
				var lvlArg any
				if item.row.level.Valid {
					lvlArg = item.row.level.Int64
				}
				var tagArg any
				if item.row.tag.Valid && strings.TrimSpace(item.row.tag.String) != "" {
					tagArg = item.row.tag.String
				}
				if _, err := tx.ExecContext(ctx,
					`INSERT INTO main.`+qDest+` ("ID","Name","Parent","Level","Tag","MyOrder","ChildID","StartChild","LastChild","Flag") VALUES (?,?,?,?,?,?,?,?,?,?)`,
					item.newID, item.name, item.parent, lvlArg, tagArg,
					item.row.myOrder, item.row.childID, item.row.startChild, item.row.lastChild, item.row.flag,
				); err != nil {
					return err
				}
			}
			if err := vprocore.SeedHierarchyNodeIDs(ctx, tx, hierarchyIdentityTable, destTable); err != nil {
				return err
			}
			beforeSum := fmt.Sprintf("source=%s rootId=%d", srcTable, request.RootNodeID)
			afterSum := fmt.Sprintf("created=%s nodes=%d metadata=VP08", destTable, len(remapped))
			historyID, auditID, err = appendHierarchyHistoryAndAudit(
				ctx, tx, projectName, destTable, plots.CurrentUser,
				"SaveHierarchyUnderNode",
				map[string]any{
					"sourceTable": srcTable,
					"rootNodeId":  request.RootNodeID,
					"newTable":    destTable,
					"nodeCount":   len(remapped),
				},
				beforeSum,
				afterSum,
			)
			return err
		}

		if dest == "project" {
			targetPath = owner.Selection.ProjectPath
			if err := runHierarchyRoleImmediateTx(ctx, owner, "project", func(tx *sql.Tx) error {
				return writeSubtree(tx, owner.Selection.Project)
			}); err != nil {
				return struct{}{}, err
			}
		} else {
			freshPath, _, fErr := vprocore.FreshSQLiteDestination(request.FilePath, "Hierarchy")
			if fErr != nil {
				return struct{}{}, fErr
			}
			targetPath = freshPath
			committed := false
			db, oErr := sqlutil.OpenWALCreateSQLite(freshPath)
			if oErr != nil {
				return struct{}{}, oErr
			}
			defer func() {
				_ = db.Close()
				if !committed {
					_ = os.Remove(freshPath)
				}
			}()
			tx, bErr := db.BeginTx(ctx, nil)
			if bErr != nil {
				return struct{}{}, bErr
			}
			if err := writeSubtree(tx, ""); err != nil {
				_ = tx.Rollback()
				return struct{}{}, err
			}
			if err := tx.Commit(); err != nil {
				return struct{}{}, err
			}
			committed = true
		}

		out = &SaveHierarchyUnderNodeResult{
			ContextID:   contextID,
			Name:        newName,
			TableName:   destTable,
			FilePath:    targetPath,
			SourceTable: srcTable,
			RootNodeID:  request.RootNodeID,
			NewRootID:   1,
			NodeCount:   len(remapped),
			HistoryID:   historyID,
			AuditRowID:  auditID,
		}
		return struct{}{}, nil
	})
	if err != nil {
		return nil, err
	}

	if request.Activate {
		nextState, swErr := contexts.SwitchContext(contextID, vprocore.ContextSelection{
			Project:       currentSelection.Project,
			ProjectPath:   currentSelection.ProjectPath,
			SU:            currentSelection.SU,
			SUPath:        currentSelection.SUPath,
			Hierarchy:     newName,
			HierarchyPath: filepath.Clean(targetPath),
		})
		if swErr != nil {
			return nil, swErr
		}
		out.Activated = true
		out.ContextID = nextState.ContextID
		out.NewState = &nextState
	}
	return out, nil
}

// MergeHierarchyTables atomically merges sourceTable into targetTable using either "skip_existing"
// or "overwrite_existing" conflict mode, enforcing cycle/orphan/duplicate protection, unique
// monotonic ID allocation, undo history provenance, and canonical <Project>_Audit logging.
func MergeHierarchyTables(
	ctx context.Context,
	contexts *vprocore.ContextService,
	contextID string,
	request MergeHierarchyTablesRequest,
) (*MergeHierarchyTablesResult, error) {
	if ctx == nil {
		return nil, errors.New("hierarchy merge requires a request context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if contexts == nil {
		return nil, errors.New("classification context service is unavailable")
	}
	mode := strings.ToLower(strings.TrimSpace(request.Mode))
	if mode != "skip_existing" && mode != "overwrite_existing" {
		return nil, fmt.Errorf("unsupported hierarchy merge mode %q (expected skip_existing or overwrite_existing)", request.Mode)
	}
	srcBase := stripHierarchySuffix(request.SourceHierarchy)
	if srcBase == "" || strings.EqualFold(srcBase, "None") || strings.ContainsAny(srcBase, "\x00.`\"") {
		return nil, fmt.Errorf("a valid source hierarchy table is required, got %q", request.SourceHierarchy)
	}
	srcTable := srcBase + "_Hierarchy"

	return vprocore.WithContextPlotRequest(ctx, contexts, contextID, func(plots *vprocore.PlotService) (*MergeHierarchyTablesResult, error) {
		owner := plots.Projects.Sqlite
		targetRole, targetBase, targetTable, err := resolveHierarchyTargetRoleAndTable(owner, request.TargetHierarchy)
		if err != nil {
			return nil, err
		}

		targetPath := owner.Selection.ProjectPath
		if targetRole == "hierarchy" && owner.Selection.HierarchyPath != "" {
			targetPath = owner.Selection.HierarchyPath
		}

		// Read source records either from external SourceDBPath or from the active owner snapshot.
		var sourceRows []fullHierarchyRow
		extPath := strings.TrimSpace(request.SourceDBPath)
		if extPath != "" {
			resolvedSrc, pErr := vprocore.ExistingDatabasePath(extPath)
			if pErr != nil {
				return nil, pErr
			}
			if sameDBPath(resolvedSrc, targetPath) && strings.EqualFold(srcTable, targetTable) {
				return nil, fmt.Errorf("cannot merge hierarchy table %s into itself", targetTable)
			}
			srcDB, oErr := sqlutil.OpenReadOnlyContext(ctx, resolvedSrc)
			if oErr != nil {
				return nil, oErr
			}
			defer srcDB.Close()
			sourceRows, err = readFullHierarchyRows(ctx, srcDB, "", srcTable)
			if err != nil {
				return nil, fmt.Errorf("read source hierarchy %s: %w", srcTable, err)
			}
		} else {
			srcRole := "project"
			srcPath := owner.Selection.ProjectPath
			if owner.Selection.Hierarchy != "" && !strings.EqualFold(owner.Selection.Hierarchy, "None") && strings.EqualFold(srcBase, owner.Selection.Hierarchy) {
				srcRole = "hierarchy"
				if owner.Selection.HierarchyPath != "" {
					srcPath = owner.Selection.HierarchyPath
				}
			}
			if sameDBPath(srcPath, targetPath) && strings.EqualFold(srcTable, targetTable) {
				return nil, fmt.Errorf("cannot merge hierarchy table %s into itself", targetTable)
			}
			if snapErr := owner.WithReadSnapshot(ctx, func(tx *sql.Tx) error {
				var rErr error
				sourceRows, rErr = readFullHierarchyRows(ctx, tx, srcRole, srcTable)
				return rErr
			}); snapErr != nil {
				return nil, fmt.Errorf("read source hierarchy %s: %w", srcTable, snapErr)
			}
		}

		// Validate source hierarchy acyclicity, orphan-freedom, non-blank names, and unique clean names.
		srcRaw := make([]rawHierarchyRecord, 0, len(sourceRows))
		srcCleanNames := map[string]int64{}
		srcChildren := map[int64][]fullHierarchyRow{}
		var srcRoots []fullHierarchyRow
		for _, r := range sourceRows {
			clean, isBrk := SplitBreakpointPrefix(r.name)
			if _, vErr := validateHierarchyNodeName(clean, isBrk); vErr != nil {
				return nil, fmt.Errorf("source hierarchy %s node %d: %w", srcTable, r.id, vErr)
			}
			key := strings.ToLower(clean)
			if prevID, dup := srcCleanNames[key]; dup {
				return nil, fmt.Errorf("source hierarchy %s contains duplicate node name %q (nodes %d and %d)", srcTable, clean, prevID, r.id)
			}
			srcCleanNames[key] = r.id
			lvl := int64(11)
			if r.level.Valid {
				lvl = r.level.Int64
			}
			srcRaw = append(srcRaw, rawHierarchyRecord{id: r.id, name: r.name, parent: r.parent, level: lvl, tag: r.tag.String})
			if r.parent == nil {
				srcRoots = append(srcRoots, r)
			} else {
				srcChildren[*r.parent] = append(srcChildren[*r.parent], r)
			}
		}
		srcCycles, srcOrphans, srcBlanks := DetectHierarchyCyclesAndOrphans(srcRaw)
		if len(srcCycles) > 0 {
			return nil, fmt.Errorf("cannot merge source hierarchy %s: cycle detected involving node(s) %v", srcTable, srcCycles)
		}
		if len(srcOrphans) > 0 {
			return nil, fmt.Errorf("cannot merge source hierarchy %s: orphan parent reference on node(s) %v", srcTable, srcOrphans)
		}
		if srcBlanks > 0 {
			return nil, fmt.Errorf("cannot merge source hierarchy %s: contains blank node names", srcTable)
		}

		// Build deterministic parent-first topological order of source rows.
		orderedSource := make([]fullHierarchyRow, 0, len(sourceRows))
		slices.SortFunc(srcRoots, func(a, b fullHierarchyRow) int {
			if a.id < b.id {
				return -1
			}
			if a.id > b.id {
				return 1
			}
			return 0
		})
		for _, root := range srcRoots {
			orderedSource = append(orderedSource, root)
		}
		for i := 0; i < len(orderedSource); i++ {
			kids := slices.Clone(srcChildren[orderedSource[i].id])
			slices.SortFunc(kids, func(a, b fullHierarchyRow) int {
				if a.id < b.id {
					return -1
				}
				if a.id > b.id {
					return 1
				}
				return 0
			})
			orderedSource = append(orderedSource, kids...)
		}

		var out *MergeHierarchyTablesResult
		err = runHierarchyRoleImmediateTx(ctx, owner, targetRole, func(tx *sql.Tx) error {
			beforeState, sErr := inspectHierarchyTableState(ctx, tx, targetTable)
			if sErr != nil {
				return sErr
			}
			if len(beforeState.cycleIDs) > 0 {
				return fmt.Errorf("cannot merge into hierarchy %s while it contains existing cycle(s) %v; repair cycles first", targetTable, beforeState.cycleIDs)
			}
			if len(beforeState.orphanIDs) > 0 {
				return fmt.Errorf("cannot merge into hierarchy %s while it contains orphan node(s) %v; repair orphans first", targetTable, beforeState.orphanIDs)
			}
			if err := vprocore.SeedHierarchyNodeIDs(ctx, tx, hierarchyIdentityTable, targetTable); err != nil {
				return err
			}

			hasTag := hierarchyTableHasTagColumn(ctx, tx, targetTable)
			qTarget := vprocore.QuoteHeaderIdentifier(targetTable)

			// Live target maps updated during merge for exact conflict lookup and cycle guard.
			targetByID := make(map[int64]rawHierarchyRecord, len(beforeState.records)+len(orderedSource))
			targetByClean := make(map[string]rawHierarchyRecord, len(beforeState.records)+len(orderedSource))
			for _, rec := range beforeState.records {
				targetByID[rec.id] = rec
				clean, _ := SplitBreakpointPrefix(rec.name)
				targetByClean[strings.ToLower(clean)] = rec
			}

			wouldCreateCycle := func(nodeID int64, proposedParent *int64) bool {
				curr := proposedParent
				seen := map[int64]bool{nodeID: true}
				for curr != nil {
					if seen[*curr] {
						return true
					}
					seen[*curr] = true
					parentRec, ok := targetByID[*curr]
					if !ok {
						break
					}
					curr = parentRec.parent
				}
				return false
			}

			type mergeUndoDelta struct {
				Action       string `json:"action"` // "insert" | "update"
				NodeID       int64  `json:"nodeId"`
				BeforeName   string `json:"beforeName,omitempty"`
				BeforeParent *int64 `json:"beforeParent,omitempty"`
				BeforeLevel  int64  `json:"beforeLevel,omitempty"`
				AfterName    string `json:"afterName"`
				AfterParent  *int64 `json:"afterParent,omitempty"`
				AfterLevel   int64  `json:"afterLevel"`
			}
			deltas := make([]mergeUndoDelta, 0, len(orderedSource))
			conflicts := []HierarchyMergeConflict{}
			idMap := make(map[int64]int64, len(orderedSource))
			added, overwritten, skipped := 0, 0, 0

			for _, src := range orderedSource {
				clean, isBrk := SplitBreakpointPrefix(src.name)
				normName, vErr := validateHierarchyNodeName(clean, isBrk)
				if vErr != nil {
					return vErr
				}
				key := strings.ToLower(clean)
				srcLevel := int64(11)
				if src.level.Valid && src.level.Int64 >= 1 && src.level.Int64 <= 11 {
					srcLevel = src.level.Int64
				}

				var mappedParent *int64
				if src.parent != nil {
					p := idMap[*src.parent]
					mappedParent = &p
				}

				if existing, exists := targetByClean[key]; exists {
					if mode == "skip_existing" {
						idMap[src.id] = existing.id
						skipped++
						conflicts = append(conflicts, HierarchyMergeConflict{
							SourceID:   src.id,
							SourceName: normName,
							TargetID:   existing.id,
							TargetName: existing.name,
							Resolution: "skipped",
							Reason:     "matching node already exists in target hierarchy",
						})
						continue
					}

					// overwrite_existing: preserve existing parent when merging a subtree root (src.parent == nil),
					// otherwise apply mappedParent after strict cycle verification.
					nextParent := copyInt64Ptr(existing.parent)
					if mappedParent != nil {
						nextParent = copyInt64Ptr(mappedParent)
					}
					if wouldCreateCycle(existing.id, nextParent) {
						return fmt.Errorf("hierarchy merge rejected: overwriting node %q (target ID %d) under parent %d would create a cycle", clean, existing.id, *nextParent)
					}
					if hasTag {
						if _, uErr := tx.ExecContext(ctx,
							`UPDATE main.`+qTarget+` SET "Name" = ?, "Parent" = ?, "Level" = ?, "Tag" = ? WHERE "ID" = ?`,
							normName, nextParent, srcLevel, nullStringIfEmpty(src.tag.String), existing.id,
						); uErr != nil {
							return uErr
						}
					} else {
						if _, uErr := tx.ExecContext(ctx,
							`UPDATE main.`+qTarget+` SET "Name" = ?, "Parent" = ?, "Level" = ? WHERE "ID" = ?`,
							normName, nextParent, srcLevel, existing.id,
						); uErr != nil {
							return uErr
						}
					}
					updatedRec := rawHierarchyRecord{
						id:     existing.id,
						name:   normName,
						parent: copyInt64Ptr(nextParent),
						level:  srcLevel,
						tag:    src.tag.String,
					}
					targetByID[existing.id] = updatedRec
					targetByClean[key] = updatedRec
					idMap[src.id] = existing.id
					overwritten++
					conflicts = append(conflicts, HierarchyMergeConflict{
						SourceID:   src.id,
						SourceName: normName,
						TargetID:   existing.id,
						TargetName: existing.name,
						Resolution: "overwritten",
						Reason:     "overwrote existing target node from source hierarchy",
					})
					deltas = append(deltas, mergeUndoDelta{
						Action:       "update",
						NodeID:       existing.id,
						BeforeName:   existing.name,
						BeforeParent: copyInt64Ptr(existing.parent),
						BeforeLevel:  existing.level,
						AfterName:    normName,
						AfterParent:  copyInt64Ptr(nextParent),
						AfterLevel:   srcLevel,
					})
					continue
				}

				// New node: allocate unique monotonic ID and insert.
				newID, allocErr := allocateHierarchyNodeID(ctx, tx, targetTable)
				if allocErr != nil {
					return allocErr
				}
				if hasTag {
					if _, iErr := tx.ExecContext(ctx,
						`INSERT INTO main.`+qTarget+` ("ID","Name","Parent","Level","Tag") VALUES (?,?,?,?,?)`,
						newID, normName, mappedParent, srcLevel, nullStringIfEmpty(src.tag.String),
					); iErr != nil {
						return iErr
					}
				} else {
					if _, iErr := tx.ExecContext(ctx,
						`INSERT INTO main.`+qTarget+` ("ID","Name","Parent","Level") VALUES (?,?,?,?)`,
						newID, normName, mappedParent, srcLevel,
					); iErr != nil {
						return iErr
					}
				}
				insertedRec := rawHierarchyRecord{
					id:     newID,
					name:   normName,
					parent: copyInt64Ptr(mappedParent),
					level:  srcLevel,
					tag:    src.tag.String,
				}
				targetByID[newID] = insertedRec
				targetByClean[key] = insertedRec
				idMap[src.id] = newID
				added++
				deltas = append(deltas, mergeUndoDelta{
					Action:      "insert",
					NodeID:      newID,
					AfterName:   normName,
					AfterParent: copyInt64Ptr(mappedParent),
					AfterLevel:  srcLevel,
				})
			}

			// Full post-merge invariant check before commit.
			afterState, aErr := inspectHierarchyTableState(ctx, tx, targetTable)
			if aErr != nil {
				return aErr
			}
			if len(afterState.cycleIDs) > 0 {
				return fmt.Errorf("hierarchy merge rejected: post-merge cycle detected involving node(s) %v", afterState.cycleIDs)
			}
			if len(afterState.orphanIDs) > 0 {
				return fmt.Errorf("hierarchy merge rejected: post-merge orphan reference on node(s) %v", afterState.orphanIDs)
			}
			if len(afterState.blankIDs) > 0 {
				return errors.New("hierarchy merge rejected: post-merge blank node name detected")
			}
			if len(afterState.dups) > 0 {
				d := afterState.dups[0]
				return fmt.Errorf("hierarchy merge rejected: duplicate node name %q (nodes %d and %d)", d.rawName, d.firstID, d.secondID)
			}

			var historyID, auditID int64
			if added > 0 || overwritten > 0 {
				beforeSum := fmt.Sprintf("target=%s nodes=%d", targetTable, len(beforeState.records))
				afterSum := fmt.Sprintf("source=%s mode=%s added=%d overwritten=%d skipped=%d", srcTable, mode, added, overwritten, skipped)
				historyID, auditID, err = appendHierarchyHistoryAndAudit(
					ctx, tx, owner.Selection.Project, targetTable, plots.CurrentUser,
					"MergeHierarchyTables",
					map[string]any{
						"sourceTable": srcTable,
						"mode":        mode,
						"added":       added,
						"overwritten": overwritten,
						"skipped":     skipped,
						"deltas":      deltas,
					},
					beforeSum,
					afterSum,
				)
				if err != nil {
					return err
				}
			}

			out = &MergeHierarchyTablesResult{
				ContextID:        contextID,
				TargetHierarchy:  targetBase,
				TargetTable:      targetTable,
				SourceTable:      srcTable,
				Mode:             mode,
				AddedCount:       added,
				OverwrittenCount: overwritten,
				SkippedCount:     skipped,
				Conflicts:        conflicts,
				HistoryID:        historyID,
				AuditRowID:       auditID,
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		return out, nil
	})
}

func sameDBPath(a, b string) bool {
	if a == b {
		return true
	}
	ia, errA := os.Stat(a)
	ib, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(ia, ib)
}
