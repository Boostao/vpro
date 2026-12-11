package vprocore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

// ListPlotCatalog returns up to limit plot summaries for the context-verified active
// project/SU scope using a single lean index-friendly query.
func (s *ContextService) ListPlotCatalog(ctx context.Context, contextID string, limit int) (PlotPage, error) {
	return WithContextPlotRequest(ctx, s, contextID, func(plots *PlotService) (PlotPage, error) {
		return plots.Projects.ListPlotCatalog(ctx, limit)
	})
}

// ListAllPlotNumbers returns every TEXT PlotNumber in the context-verified active
// project's <Project>_Env table ordered lexicographically.
func (s *ContextService) ListAllPlotNumbers(ctx context.Context, contextID string) ([]string, error) {
	return WithContextPlotRequest(ctx, s, contextID, func(plots *PlotService) ([]string, error) {
		return plots.Projects.ListAllPlotNumbers(ctx)
	})
}

// CopyPlot atomically duplicates sourcePlot to targetPlot (Env, Admin, Veg, Humus,
// Mineral, Other, plus optional TreePlot and Trees mensuration tables if present)
// inside a single BEGIN IMMEDIATE transaction under contextID.
func (s *ContextService) CopyPlot(ctx context.Context, contextID, sourcePlot, targetPlot string) (*FS882Header, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	var copied *FS882Header
	err := s.Edit(contextID, func(plots *PlotService) error {
		var cErr error
		copied, cErr = plots.CopyPlot(ctx, sourcePlot, targetPlot)
		return cErr
	})
	if err != nil {
		return nil, err
	}
	return copied, nil
}

// CopyPlot atomically copies sourcePlot to targetPlot inside a single BEGIN IMMEDIATE
// SQLite transaction, preserving exact SQLite storage types, allocating fresh monotonic
// child IDs via __VPRO_ChildIdentity, resetting Flag=0 (unlocked) on the new plot,
// copying optional mensuration rows (_TreePlot/_Trees) when present, and recording
// canonical <Project>_Audit entries.
func (s *PlotService) CopyPlot(ctx context.Context, sourcePlot, targetPlot string) (*FS882Header, error) {
	if ctx == nil {
		ctx = s.OperationContext()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	scoped, err := s.WithRequestContext(ctx)
	if err != nil {
		return nil, err
	}
	if err := scoped.RequireContextEdit(); err != nil {
		return nil, err
	}
	if !utf8.ValidString(sourcePlot) || strings.ContainsRune(sourcePlot, 0) || strings.TrimSpace(sourcePlot) == "" {
		return nil, errors.New("source PlotNumber is required and must be valid UTF-8 without NUL bytes")
	}
	if !utf8.ValidString(targetPlot) || strings.ContainsRune(targetPlot, 0) || strings.TrimSpace(targetPlot) == "" {
		return nil, errors.New("target PlotNumber is required and must be valid UTF-8 without NUL bytes")
	}
	if targetPlot != strings.TrimSpace(targetPlot) {
		return nil, errors.New("target PlotNumber must not have leading or trailing whitespace")
	}
	if len(utf16.Encode([]rune(targetPlot))) > 7 {
		return nil, errors.New("target PlotNumber cannot exceed 7 characters")
	}
	if sourcePlot == targetPlot {
		return nil, errors.New("target PlotNumber must differ from source PlotNumber")
	}

	user, strength := scoped.CurrentUser, scoped.AuditStrength
	if strings.TrimSpace(user) == "" {
		user = "User"
	}

	tx, project, cleanup, err := scoped.BeginImmediateActiveTx()
	if err != nil {
		return nil, err
	}
	defer cleanup()

	// 1. Verify sourcePlot exists uniquely and targetPlot does not exist.
	var srcEnvCount, srcAdminCount, tgtEnvCount, tgtAdminCount int
	if err := tx.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM `+QuoteHeaderIdentifier(project+"_Env")+` WHERE `+ExactTextPlotPredicate(`"PlotNumber"`)+`),
		(SELECT COUNT(*) FROM `+QuoteHeaderIdentifier(project+"_Admin")+` WHERE `+ExactTextPlotPredicate(`"Plot"`)+`),
		(SELECT COUNT(*) FROM `+QuoteHeaderIdentifier(project+"_Env")+` WHERE `+ExactTextPlotPredicate(`"PlotNumber"`)+`),
		(SELECT COUNT(*) FROM `+QuoteHeaderIdentifier(project+"_Admin")+` WHERE `+ExactTextPlotPredicate(`"Plot"`)+`)`,
		sourcePlot, sourcePlot, sourcePlot, sourcePlot,
		targetPlot, targetPlot, targetPlot, targetPlot,
	).Scan(&srcEnvCount, &srcAdminCount, &tgtEnvCount, &tgtAdminCount); err != nil {
		return nil, err
	}
	if srcEnvCount == 0 || srcAdminCount == 0 {
		return nil, fmt.Errorf("source plot %q not found", sourcePlot)
	}
	if srcEnvCount != 1 || srcAdminCount != 1 {
		return nil, fmt.Errorf("source plot %q has ambiguous Env/Admin identity rows", sourcePlot)
	}
	if tgtEnvCount != 0 || tgtAdminCount != 0 {
		return nil, fmt.Errorf("plot %q already exists; choose another plot number", targetPlot)
	}

	if err := EnsureChildIdentityTable(ctx, tx); err != nil {
		return nil, err
	}
	childIDStmt, err := PrepareChildIdentityInsertStmt(ctx, tx)
	if err != nil {
		return nil, err
	}
	defer childIDStmt.Close()

	var auditStmt *sql.Stmt
	now := time.Now().Format("2006-01-02 15:04:05")
	if strength >= 2 {
		auditStmt, err = tx.PrepareContext(ctx,
			`INSERT INTO `+QuoteHeaderIdentifier(project+"_Audit")+
				` ("Project","User","PlotNumber","Table","EditField","EditWhen","BeforeEdit","AfterEdit","Restore","Flag","ID") VALUES (?,?,?,?,?,?,?,?,0,0,?)`)
		if err != nil {
			return nil, err
		}
		defer auditStmt.Close()
	}

	// 2. Copy Env and Admin rows (clearing Flag=0 on the copied Env row so it starts unlocked).
	if err := copySinglePlotHeaderRowTx(ctx, tx, auditStmt, project, "Env", "PlotNumber", sourcePlot, targetPlot, true, user, now); err != nil {
		return nil, err
	}
	if err := copySinglePlotHeaderRowTx(ctx, tx, auditStmt, project, "Admin", "Plot", sourcePlot, targetPlot, false, user, now); err != nil {
		return nil, err
	}

	// 3. Copy Veg, Humus, Mineral, Other child rows with fresh monotonic non-reused IDs.
	for _, kind := range []string{"Veg", "Humus", "Mineral", "Other"} {
		if err := copyPlotChildTableTx(ctx, tx, childIDStmt, auditStmt, project, kind, sourcePlot, targetPlot, user, now); err != nil {
			return nil, err
		}
	}

	// 4. Copy optional mensuration rows (_TreePlot and _Trees) if present.
	hasTP, hasT, err := HasMensurationTables(ctx, tx, "main", project)
	if err != nil {
		return nil, err
	}
	if hasTP {
		if err := copyPlotMensurationTableTx(ctx, tx, auditStmt, project, MensurationTreePlotSuffix, sourcePlot, targetPlot, user, now); err != nil {
			return nil, err
		}
	}
	if hasT {
		if err := copyPlotMensurationTableTx(ctx, tx, auditStmt, project, MensurationTreesSuffix, sourcePlot, targetPlot, user, now); err != nil {
			return nil, err
		}
	}

	caps, err := HeaderCapabilities(tx, project)
	if err != nil {
		return nil, err
	}
	copied, err := ReadHeader(tx, project, targetPlot, caps)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return copied, nil
}

type copiedSQLiteCell struct {
	storage string
	intVal  int64
	realVal float64
	bytes   []byte
}

func (c copiedSQLiteCell) param() any {
	switch c.storage {
	case "null":
		return nil
	case "integer":
		return c.intVal
	case "real":
		return c.realVal
	case "text":
		return string(c.bytes)
	case "blob":
		return append([]byte(nil), c.bytes...)
	default:
		return nil
	}
}

func (c copiedSQLiteCell) auditAfter() any {
	switch c.storage {
	case "null":
		return nil
	case "integer":
		return fmt.Sprintf("%d", c.intVal)
	case "real":
		return SourceDoubleDecimalString(c.realVal)
	case "text":
		return string(c.bytes)
	case "blob":
		return fmt.Sprintf("0x%x", c.bytes)
	default:
		return nil
	}
}

func readTableColumnNamesTx(ctx context.Context, tx *sql.Tx, tableName string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `PRAGMA table_info(`+QuoteHeaderIdentifier(tableName)+`)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []string
	for rows.Next() {
		var cid, notNull, pk int
		var name, colType string
		var def sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &def, &pk); err != nil {
			return nil, err
		}
		cols = append(cols, name)
	}
	return cols, rows.Err()
}

func readExactPlotRowsTx(ctx context.Context, tx *sql.Tx, tableName, keyCol, plot string) ([]string, [][]copiedSQLiteCell, error) {
	cols, err := readTableColumnNamesTx(ctx, tx, tableName)
	if err != nil {
		return nil, nil, err
	}
	if len(cols) == 0 {
		return nil, nil, fmt.Errorf("table %s has no columns", tableName)
	}
	selectExprs := make([]string, 0, len(cols)*2)
	for _, col := range cols {
		q := QuoteHeaderIdentifier(col)
		selectExprs = append(selectExprs,
			"typeof("+q+")",
			"CASE typeof("+q+") WHEN 'integer' THEN CAST("+q+" AS INTEGER) WHEN 'real' THEN CAST("+q+" AS REAL) ELSE CAST("+q+" AS BLOB) END",
		)
	}
	query := `SELECT ` + strings.Join(selectExprs, ", ") +
		` FROM ` + QuoteHeaderIdentifier(tableName) +
		` WHERE ` + ExactTextPlotPredicate(QuoteHeaderIdentifier(keyCol)) +
		` ORDER BY rowid`
	rows, err := tx.QueryContext(ctx, query, plot, plot)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var out [][]copiedSQLiteCell
	for rows.Next() {
		storages := make([]string, len(cols))
		vals := make([]any, len(cols))
		dest := make([]any, 0, len(cols)*2)
		for i := range cols {
			dest = append(dest, &storages[i], &vals[i])
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, nil, err
		}
		row := make([]copiedSQLiteCell, len(cols))
		for i := range cols {
			cell := copiedSQLiteCell{storage: storages[i]}
			switch storages[i] {
			case "integer":
				if v, ok := vals[i].(int64); ok {
					cell.intVal = v
				}
			case "real":
				if v, ok := vals[i].(float64); ok {
					cell.realVal = v
				}
			case "text", "blob":
				switch b := vals[i].(type) {
				case []byte:
					cell.bytes = append([]byte(nil), b...)
				case string:
					cell.bytes = []byte(b)
				}
			}
			row[i] = cell
		}
		out = append(out, row)
	}
	return cols, out, rows.Err()
}

func buildInsertSQL(tableName string, cols []string) string {
	quoted := make([]string, len(cols))
	marks := make([]string, len(cols))
	for i, c := range cols {
		quoted[i] = QuoteHeaderIdentifier(c)
		marks[i] = "?"
	}
	return fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		QuoteHeaderIdentifier(tableName),
		strings.Join(quoted, ", "),
		strings.Join(marks, ", "),
	)
}

func copySinglePlotHeaderRowTx(
	ctx context.Context,
	tx *sql.Tx,
	auditStmt *sql.Stmt,
	project, suffix, keyCol, sourcePlot, targetPlot string,
	clearFlag bool,
	user, now string,
) error {
	tableName := project + "_" + suffix
	cols, rows, err := readExactPlotRowsTx(ctx, tx, tableName, keyCol, sourcePlot)
	if err != nil {
		return err
	}
	if len(rows) != 1 {
		return fmt.Errorf("expected 1 %s row for %q, found %d", suffix, sourcePlot, len(rows))
	}
	src := rows[0]
	args := make([]any, len(cols))
	for i, col := range cols {
		switch {
		case col == keyCol:
			args[i] = targetPlot
		case clearFlag && col == "Flag":
			args[i] = int64(0)
		default:
			args[i] = src[i].param()
		}
	}
	if _, err := tx.ExecContext(ctx, buildInsertSQL(tableName, cols), args...); err != nil {
		return fmt.Errorf("copy %s: %w", suffix, err)
	}
	if auditStmt != nil {
		if _, err := auditStmt.ExecContext(ctx, project, user, targetPlot, "_"+suffix, keyCol, now, nil, targetPlot, nil); err != nil {
			return err
		}
		for i, col := range cols {
			if col == keyCol || (clearFlag && col == "Flag") || src[i].storage == "null" {
				continue
			}
			if _, err := auditStmt.ExecContext(ctx, project, user, targetPlot, "_"+suffix, col, now, nil, src[i].auditAfter(), nil); err != nil {
				return err
			}
		}
	}
	return nil
}

func copyPlotChildTableTx(
	ctx context.Context,
	tx *sql.Tx,
	childIDStmt, auditStmt *sql.Stmt,
	project, kind, sourcePlot, targetPlot, user, now string,
) error {
	tableName := project + "_" + kind
	cols, rows, err := readExactPlotRowsTx(ctx, tx, tableName, "PlotNumber", sourcePlot)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	quotedKey, _ := CanonicalChildIdentityTableKey(tableName)
	nextID, err := AllocateChildID(tx, quotedKey)
	if err != nil {
		return err
	}
	if nextID+int64(len(rows))-1 > math.MaxInt32 {
		return fmt.Errorf("%s child ID range exhausted", kind)
	}
	insStmt, err := tx.PrepareContext(ctx, buildInsertSQL(tableName, cols))
	if err != nil {
		return err
	}
	defer insStmt.Close()

	args := make([]any, len(cols))
	for rIdx, row := range rows {
		newID := nextID + int64(rIdx)
		if _, err := childIDStmt.ExecContext(ctx, quotedKey, newID); err != nil {
			return err
		}
		for i, col := range cols {
			switch col {
			case "PlotNumber":
				args[i] = targetPlot
			case "ID":
				args[i] = newID
			case "Flag":
				if row[i].storage == "null" {
					args[i] = int64(0)
				} else {
					args[i] = row[i].param()
				}
			default:
				args[i] = row[i].param()
			}
		}
		if _, err := insStmt.ExecContext(ctx, args...); err != nil {
			return fmt.Errorf("copy %s row %d: %w", kind, rIdx+1, err)
		}
		if auditStmt != nil {
			for i, col := range cols {
				if col == "PlotNumber" || col == "ID" || row[i].storage == "null" || (col == "Flag" && row[i].storage == "integer" && row[i].intVal == 0) {
					continue
				}
				if _, err := auditStmt.ExecContext(ctx, project, user, targetPlot, "_"+kind, col, now, nil, row[i].auditAfter(), newID); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func copyPlotMensurationTableTx(
	ctx context.Context,
	tx *sql.Tx,
	auditStmt *sql.Stmt,
	project, suffix, sourcePlot, targetPlot, user, now string,
) error {
	tableName := project + "_" + suffix
	cols, rows, err := readExactPlotRowsTx(ctx, tx, tableName, "PlotNumber", sourcePlot)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	insStmt, err := tx.PrepareContext(ctx, buildInsertSQL(tableName, cols))
	if err != nil {
		return err
	}
	defer insStmt.Close()

	midIdx := -1
	for i, c := range cols {
		if c == "MeasurementID" {
			midIdx = i
			break
		}
	}
	args := make([]any, len(cols))
	for rIdx, row := range rows {
		for i, col := range cols {
			if col == "PlotNumber" {
				args[i] = targetPlot
			} else {
				args[i] = row[i].param()
			}
		}
		if _, err := insStmt.ExecContext(ctx, args...); err != nil {
			return fmt.Errorf("copy %s row %d: %w", suffix, rIdx+1, err)
		}
		if auditStmt != nil {
			var refID any
			if midIdx >= 0 && row[midIdx].storage == "integer" {
				refID = row[midIdx].intVal
			}
			for i, col := range cols {
				if col == "PlotNumber" || row[i].storage == "null" {
					continue
				}
				if _, err := auditStmt.ExecContext(ctx, project, user, targetPlot, "_"+suffix, col, now, nil, row[i].auditAfter(), refID); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
