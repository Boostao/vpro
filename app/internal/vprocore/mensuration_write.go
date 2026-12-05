package vprocore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

func requireMensurationPlotUnlocked(ctx context.Context, tx *sql.Tx, project, plotNumber string) error {
	var lockedCount int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM `+QuoteHeaderIdentifier(project+"_Env")+
			` WHERE `+ExactTextPlotPredicate(`"PlotNumber"`)+
			` AND "Flag" IS NOT NULL AND CAST("Flag" AS INTEGER) <> 0`,
		plotNumber, plotNumber,
	).Scan(&lockedCount); err != nil {
		return err
	}
	if lockedCount > 0 {
		return fmt.Errorf("plot %q is locked (Flag = -1); unlock the plot before editing mensuration data", plotNumber)
	}
	return nil
}

func nullableStringParam(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

func nullableIntParam(n *int) any {
	if n == nil {
		return nil
	}
	return *n
}

func nullableInt64Param(n *int64) any {
	if n == nil {
		return nil
	}
	return *n
}

func nullableFloatParam(f *float64) any {
	if f == nil {
		return nil
	}
	return *f
}

func mensurationAuditValue(v any) any {
	if v == nil {
		return nil
	}
	switch x := v.(type) {
	case float64:
		return SourceDoubleDecimalString(x)
	case bool:
		return HeaderAuditValue(x)
	default:
		return HeaderAuditValue(v)
	}
}

func treePlotFieldValues(r TreePlotRecord) []any {
	return []any{
		r.PlotNumber, r.SubPlot, r.MeasurementID, nullableStringParam(r.MensurationID),
		nullableStringParam(r.Zone), nullableStringParam(r.SubZone), nullableStringParam(r.FIZ),
		nullableStringParam(r.TreeSurveyor), nullableStringParam(r.Date),
		r.CruisePlot, r.CWDPlot, r.WildlifePlot, r.InformalPlot, r.SiteIndexPlot,
		nullableFloatParam(r.BAF), nullableFloatParam(r.DBHLimit), nullableIntParam(r.StandAge),
		nullableFloatParam(r.PlotSize), nullableStringParam(r.SeralStage), nullableStringParam(r.FSRegionDistrict),
		nullableStringParam(r.Location), nullableStringParam(r.BECSiteUnit), nullableIntParam(r.StandAgeVPro),
		nullableStringParam(r.SiteSeries), nullableStringParam(r.Comment), nullableStringParam(r.DataSource),
	}
}

func treePlotSQLArgs(r TreePlotRecord) []any {
	return []any{
		r.PlotNumber, r.SubPlot, r.MeasurementID, nullableStringParam(r.MensurationID),
		nullableStringParam(r.Zone), nullableStringParam(r.SubZone), nullableStringParam(r.FIZ),
		nullableStringParam(r.TreeSurveyor), nullableStringParam(r.Date),
		accessBoolToInt64(r.CruisePlot), accessBoolToInt64(r.CWDPlot),
		accessBoolToInt64(r.WildlifePlot), accessBoolToInt64(r.InformalPlot),
		accessBoolToInt64(r.SiteIndexPlot),
		nullableFloatParam(r.BAF), nullableFloatParam(r.DBHLimit), nullableIntParam(r.StandAge),
		nullableFloatParam(r.PlotSize), nullableStringParam(r.SeralStage), nullableStringParam(r.FSRegionDistrict),
		nullableStringParam(r.Location), nullableStringParam(r.BECSiteUnit), nullableIntParam(r.StandAgeVPro),
		nullableStringParam(r.SiteSeries), nullableStringParam(r.Comment), nullableStringParam(r.DataSource),
	}
}

func treeRowFieldValues(r TreeRowRecord) []any {
	return []any{
		r.PlotNumber, nullableStringParam(r.SubPlot), nullableIntParam(r.MeasurementID),
		nullableIntParam(r.TreeNum), nullableStringParam(r.TreeSpp),
		nullableFloatParam(r.DBH), nullableFloatParam(r.DBHClass),
		nullableFloatParam(r.TotalHtCalc), nullableFloatParam(r.HeightClass),
		nullableIntParam(r.CountAge), nullableFloatParam(r.CountHT),
		nullableIntParam(r.TotalAge), nullableStringParam(r.AgeNote),
		nullableIntParam(r.TreeHealth), nullableStringParam(r.TreeOrigin),
		nullableIntParam(r.Conks), nullableIntParam(r.BlindConks), nullableIntParam(r.Scars),
		nullableIntParam(r.ForkOrCrook), nullableIntParam(r.FrostCrack), nullableIntParam(r.Mistletoe),
		nullableIntParam(r.RottenBranch), nullableIntParam(r.DeadOrBrokenTop),
		nullableStringParam(r.DamageType), nullableStringParam(r.DamageSeverity),
		nullableStringParam(r.CrownClass), nullableFloatParam(r.Ht2LiveCrown),
		nullableIntParam(r.Appearance), nullableIntParam(r.CrownCondition),
		nullableIntParam(r.BarkRetention), nullableIntParam(r.WoodCondition),
		nullableIntParam(r.LichenLoading), nullableIntParam(r.MossLoading),
		nullableStringParam(r.WildLifeUse), nullableStringParam(r.TreeNotes), nullableStringParam(r.LiveDead),
		nullableFloatParam(r.CuVolume), nullableFloatParam(r.SPH), nullableFloatParam(r.BasalArea),
		nullableInt64Param(r.SiteIndexID), nullableFloatParam(r.SiteIndex),
		nullableFloatParam(r.SiteIndex24), nullableFloatParam(r.SI50),
	}
}

func auditMensurationDiff(
	ctx context.Context,
	wtx *WriteTx,
	tableSuffix, plotNumber string,
	rowRefID *int64,
	columns []string,
	before, after []any,
	user string,
	auditStrength int,
	when string,
) error {
	if auditStrength <= 0 {
		return nil
	}
	if strings.TrimSpace(user) == "" {
		user = "User"
	}
	for i, col := range columns {
		var bVal, aVal any
		if before != nil {
			bVal = before[i]
		}
		if after != nil {
			aVal = after[i]
		}
		if !AuditHeaderChange(bVal, aVal, auditStrength) {
			continue
		}
		colCopy := col
		plotCopy := plotNumber
		if _, err := wtx.RecordAudit(ctx, AuditWriteEntry{
			Project:    wtx.Project,
			User:       user,
			PlotNumber: &plotCopy,
			Table:      tableSuffix,
			EditField:  &colCopy,
			EditWhen:   when,
			BeforeEdit: mensurationAuditValue(bVal),
			AfterEdit:  mensurationAuditValue(aVal),
			ID:         rowRefID,
		}); err != nil {
			return err
		}
	}
	return nil
}

// SaveTreePlotInTx atomically inserts or updates one <project>_TreePlot row inside an active
// BEGIN IMMEDIATE WriteTx and writes canonical <project>_Audit entries.
func SaveTreePlotInTx(ctx context.Context, wtx *WriteTx, user string, auditStrength int, rec TreePlotRecord) (*TreePlotRecord, error) {
	if err := ValidateTreePlotRecord(&rec); err != nil {
		return nil, err
	}
	hasTP, _, err := HasMensurationTables(ctx, wtx, "main", wtx.Project)
	if err != nil {
		return nil, err
	}
	if !hasTP {
		return nil, ErrMensurationTablesNotFound
	}
	if err := ChildParent(wtx.Tx, wtx.Project, rec.PlotNumber); err != nil {
		return nil, err
	}
	if err := requireMensurationPlotUnlocked(ctx, wtx.Tx, wtx.Project, rec.PlotNumber); err != nil {
		return nil, err
	}

	tblName := wtx.Project + "_" + MensurationTreePlotSuffix
	qTbl := QuoteHeaderIdentifier(tblName)
	exprs, err := buildMensurationSelectList(ctx, wtx.Tx, "main", tblName, TreePlotColumns)
	if err != nil {
		return nil, err
	}

	whereKey := ExactTextPlotPredicate(`"PlotNumber"`) + ` AND ` + ExactTextPlotPredicate(`"SubPlot"`) + ` AND "MeasurementID" = ?`
	existingRow := wtx.QueryRowContext(ctx,
		`SELECT `+strings.Join(exprs, ", ")+` FROM `+qTbl+` WHERE `+whereKey,
		rec.PlotNumber, rec.PlotNumber, rec.SubPlot, rec.SubPlot, rec.MeasurementID,
	)
	var beforeVals []any
	existing, scanErr := scanTreePlotRow(existingRow)
	creating := false
	if errors.Is(scanErr, sql.ErrNoRows) {
		creating = true
	} else if scanErr != nil {
		return nil, scanErr
	} else {
		beforeVals = treePlotFieldValues(existing)
	}

	args := treePlotSQLArgs(rec)
	if creating {
		quotedCols := make([]string, len(TreePlotColumns))
		marks := make([]string, len(TreePlotColumns))
		for i, c := range TreePlotColumns {
			quotedCols[i] = QuoteHeaderIdentifier(c)
			marks[i] = "?"
		}
		if _, err := wtx.ExecContext(ctx,
			`INSERT INTO `+qTbl+` (`+strings.Join(quotedCols, ", ")+`) VALUES (`+strings.Join(marks, ", ")+`)`,
			args...,
		); err != nil {
			return nil, fmt.Errorf("insert %s: %w", tblName, err)
		}
	} else {
		setClauses := make([]string, 0, len(TreePlotColumns)-3)
		updateArgs := make([]any, 0, len(TreePlotColumns)+2)
		for i := 3; i < len(TreePlotColumns); i++ {
			setClauses = append(setClauses, QuoteHeaderIdentifier(TreePlotColumns[i])+` = ?`)
			updateArgs = append(updateArgs, args[i])
		}
		updateArgs = append(updateArgs, rec.PlotNumber, rec.PlotNumber, rec.SubPlot, rec.SubPlot, rec.MeasurementID)
		res, err := wtx.ExecContext(ctx,
			`UPDATE `+qTbl+` SET `+strings.Join(setClauses, ", ")+` WHERE `+whereKey,
			updateArgs...,
		)
		if err != nil {
			return nil, fmt.Errorf("update %s: %w", tblName, err)
		}
		if n, aErr := res.RowsAffected(); aErr != nil || n != 1 {
			return nil, errors.Join(aErr, fmt.Errorf("update %s affected %d rows (expected 1)", tblName, n))
		}
	}

	mid64 := int64(rec.MeasurementID)
	now := time.Now().Format("2006-01-02 15:04:05")
	if err := auditMensurationDiff(ctx, wtx, "_"+MensurationTreePlotSuffix, rec.PlotNumber, &mid64,
		TreePlotColumns, beforeVals, treePlotFieldValues(rec), user, auditStrength, now); err != nil {
		return nil, err
	}
	saved := rec
	return &saved, nil
}

// DeleteTreePlotInTx atomically deletes one <project>_TreePlot row by composite key and audits it.
func DeleteTreePlotInTx(ctx context.Context, wtx *WriteTx, user string, auditStrength int, plotNumber, subPlot string, measurementID int) error {
	if err := validateMensurationPlotNumber(plotNumber); err != nil {
		return err
	}
	if strings.TrimSpace(subPlot) == "" {
		return errors.New("TreePlot.SubPlot is required")
	}
	hasTP, _, err := HasMensurationTables(ctx, wtx, "main", wtx.Project)
	if err != nil {
		return err
	}
	if !hasTP {
		return ErrMensurationTablesNotFound
	}
	if err := requireMensurationPlotUnlocked(ctx, wtx.Tx, wtx.Project, plotNumber); err != nil {
		return err
	}

	tblName := wtx.Project + "_" + MensurationTreePlotSuffix
	qTbl := QuoteHeaderIdentifier(tblName)
	exprs, err := buildMensurationSelectList(ctx, wtx.Tx, "main", tblName, TreePlotColumns)
	if err != nil {
		return err
	}
	whereKey := ExactTextPlotPredicate(`"PlotNumber"`) + ` AND ` + ExactTextPlotPredicate(`"SubPlot"`) + ` AND "MeasurementID" = ?`
	existing, err := scanTreePlotRow(wtx.QueryRowContext(ctx,
		`SELECT `+strings.Join(exprs, ", ")+` FROM `+qTbl+` WHERE `+whereKey,
		plotNumber, plotNumber, subPlot, subPlot, measurementID,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("TreePlot record (%s, %s, %d) was not found", plotNumber, subPlot, measurementID)
	}
	if err != nil {
		return err
	}

	res, err := wtx.ExecContext(ctx, `DELETE FROM `+qTbl+` WHERE `+whereKey,
		plotNumber, plotNumber, subPlot, subPlot, measurementID)
	if err != nil {
		return err
	}
	if n, aErr := res.RowsAffected(); aErr != nil || n != 1 {
		return errors.Join(aErr, fmt.Errorf("delete %s affected %d rows (expected 1)", tblName, n))
	}

	mid64 := int64(measurementID)
	now := time.Now().Format("2006-01-02 15:04:05")
	return auditMensurationDiff(ctx, wtx, "_"+MensurationTreePlotSuffix, plotNumber, &mid64,
		TreePlotColumns, treePlotFieldValues(existing), nil, user, auditStrength, now)
}

// SaveTreeRowInTx atomically inserts or updates one <project>_Trees row inside an active
// BEGIN IMMEDIATE WriteTx and writes canonical <project>_Audit entries.
func SaveTreeRowInTx(ctx context.Context, wtx *WriteTx, user string, auditStrength int, rec TreeRowRecord) (*TreeRowRecord, error) {
	if err := ValidateTreeRowRecord(&rec); err != nil {
		return nil, err
	}
	_, hasT, err := HasMensurationTables(ctx, wtx, "main", wtx.Project)
	if err != nil {
		return nil, err
	}
	if !hasT {
		return nil, ErrMensurationTablesNotFound
	}
	if err := ChildParent(wtx.Tx, wtx.Project, rec.PlotNumber); err != nil {
		return nil, err
	}
	if err := requireMensurationPlotUnlocked(ctx, wtx.Tx, wtx.Project, rec.PlotNumber); err != nil {
		return nil, err
	}

	tblName := wtx.Project + "_" + MensurationTreesSuffix
	qTbl := QuoteHeaderIdentifier(tblName)
	exprs, err := buildMensurationSelectList(ctx, wtx.Tx, "main", tblName, TreesColumns)
	if err != nil {
		return nil, err
	}

	var (
		creating   bool
		targetRID  int64
		beforeVals []any
	)
	if rec.RowID > 0 {
		existing, scanErr := scanTreeRow(wtx.QueryRowContext(ctx,
			`SELECT rowid, `+strings.Join(exprs, ", ")+` FROM `+qTbl+` WHERE rowid = ? AND `+ExactTextPlotPredicate(`"PlotNumber"`),
			rec.RowID, rec.PlotNumber, rec.PlotNumber,
		))
		if errors.Is(scanErr, sql.ErrNoRows) {
			return nil, fmt.Errorf("Trees row %d for plot %s no longer exists; reload before saving", rec.RowID, rec.PlotNumber)
		}
		if scanErr != nil {
			return nil, scanErr
		}
		targetRID = existing.RowID
		beforeVals = treeRowFieldValues(existing)
	} else if rec.SubPlot != nil && rec.MeasurementID != nil && rec.TreeNum != nil {
		rows, err := wtx.QueryContext(ctx,
			`SELECT rowid, `+strings.Join(exprs, ", ")+` FROM `+qTbl+
				` WHERE `+ExactTextPlotPredicate(`"PlotNumber"`)+` AND `+ExactTextPlotPredicate(`"SubPlot"`)+
				` AND "MeasurementID" = ? AND "TreeNum" = ?`,
			rec.PlotNumber, rec.PlotNumber, *rec.SubPlot, *rec.SubPlot, *rec.MeasurementID, *rec.TreeNum,
		)
		if err != nil {
			return nil, err
		}
		var matches []TreeRowRecord
		if scanErr := func() (closeErr error) {
			defer func() { closeErr = errors.Join(closeErr, rows.Close()) }()
			for rows.Next() {
				m, err := scanTreeRow(rows)
				if err != nil {
					return err
				}
				matches = append(matches, m)
			}
			return rows.Err()
		}(); scanErr != nil {
			return nil, scanErr
		}
		switch len(matches) {
		case 0:
			creating = true
		case 1:
			targetRID = matches[0].RowID
			beforeVals = treeRowFieldValues(matches[0])
		default:
			return nil, fmt.Errorf("multiple Trees rows match (%s, %s, %d, %d); supply rowId to update a specific row",
				rec.PlotNumber, *rec.SubPlot, *rec.MeasurementID, *rec.TreeNum)
		}
	} else {
		creating = true
	}

	args := treeRowFieldValues(rec)
	if creating {
		quotedCols := make([]string, len(TreesColumns))
		marks := make([]string, len(TreesColumns))
		for i, c := range TreesColumns {
			quotedCols[i] = QuoteHeaderIdentifier(c)
			marks[i] = "?"
		}
		res, err := wtx.ExecContext(ctx,
			`INSERT INTO `+qTbl+` (`+strings.Join(quotedCols, ", ")+`) VALUES (`+strings.Join(marks, ", ")+`)`,
			args...,
		)
		if err != nil {
			return nil, fmt.Errorf("insert %s: %w", tblName, err)
		}
		rid, err := res.LastInsertId()
		if err != nil {
			return nil, err
		}
		targetRID = rid
	} else {
		setClauses := make([]string, 0, len(TreesColumns)-1)
		updateArgs := make([]any, 0, len(TreesColumns)+2)
		for i := 1; i < len(TreesColumns); i++ {
			setClauses = append(setClauses, QuoteHeaderIdentifier(TreesColumns[i])+` = ?`)
			updateArgs = append(updateArgs, args[i])
		}
		updateArgs = append(updateArgs, targetRID, rec.PlotNumber, rec.PlotNumber)
		res, err := wtx.ExecContext(ctx,
			`UPDATE `+qTbl+` SET `+strings.Join(setClauses, ", ")+` WHERE rowid = ? AND `+ExactTextPlotPredicate(`"PlotNumber"`),
			updateArgs...,
		)
		if err != nil {
			return nil, fmt.Errorf("update %s: %w", tblName, err)
		}
		if n, aErr := res.RowsAffected(); aErr != nil || n != 1 {
			return nil, errors.Join(aErr, fmt.Errorf("update %s row %d affected %d rows (expected 1)", tblName, targetRID, n))
		}
	}

	var refID *int64
	if rec.TreeNum != nil {
		tn := int64(*rec.TreeNum)
		refID = &tn
	} else {
		rid := targetRID
		refID = &rid
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	if err := auditMensurationDiff(ctx, wtx, "_"+MensurationTreesSuffix, rec.PlotNumber, refID,
		TreesColumns, beforeVals, args, user, auditStrength, now); err != nil {
		return nil, err
	}
	saved := rec
	saved.RowID = targetRID
	return &saved, nil
}

// DeleteTreeRowInTx atomically deletes matching <project>_Trees row(s) by
// (plotNumber, subPlot, measurementID, treeNum) and audits each deleted row.
func DeleteTreeRowInTx(ctx context.Context, wtx *WriteTx, user string, auditStrength int, plotNumber, subPlot string, measurementID, treeNum int) error {
	if err := validateMensurationPlotNumber(plotNumber); err != nil {
		return err
	}
	_, hasT, err := HasMensurationTables(ctx, wtx, "main", wtx.Project)
	if err != nil {
		return err
	}
	if !hasT {
		return ErrMensurationTablesNotFound
	}
	if err := requireMensurationPlotUnlocked(ctx, wtx.Tx, wtx.Project, plotNumber); err != nil {
		return err
	}

	tblName := wtx.Project + "_" + MensurationTreesSuffix
	qTbl := QuoteHeaderIdentifier(tblName)
	exprs, err := buildMensurationSelectList(ctx, wtx.Tx, "main", tblName, TreesColumns)
	if err != nil {
		return err
	}

	var (
		whereSQL  string
		whereArgs []any
	)
	if subPlot == "" {
		whereSQL = ExactTextPlotPredicate(`"PlotNumber"`) + ` AND ("SubPlot" IS NULL OR "SubPlot" = '') AND "MeasurementID" = ? AND "TreeNum" = ?`
		whereArgs = []any{plotNumber, plotNumber, measurementID, treeNum}
	} else {
		whereSQL = ExactTextPlotPredicate(`"PlotNumber"`) + ` AND ` + ExactTextPlotPredicate(`"SubPlot"`) + ` AND "MeasurementID" = ? AND "TreeNum" = ?`
		whereArgs = []any{plotNumber, plotNumber, subPlot, subPlot, measurementID, treeNum}
	}

	rows, err := wtx.QueryContext(ctx, `SELECT rowid, `+strings.Join(exprs, ", ")+` FROM `+qTbl+` WHERE `+whereSQL, whereArgs...)
	if err != nil {
		return err
	}
	var targets []TreeRowRecord
	if scanErr := func() (closeErr error) {
		defer func() { closeErr = errors.Join(closeErr, rows.Close()) }()
		for rows.Next() {
			rec, err := scanTreeRow(rows)
			if err != nil {
				return err
			}
			targets = append(targets, rec)
		}
		return rows.Err()
	}(); scanErr != nil {
		return scanErr
	}
	if len(targets) == 0 {
		return fmt.Errorf("Trees record (%s, %s, %d, %d) was not found", plotNumber, subPlot, measurementID, treeNum)
	}

	now := time.Now().Format("2006-01-02 15:04:05")
	tn64 := int64(treeNum)
	for _, target := range targets {
		res, err := wtx.ExecContext(ctx, `DELETE FROM `+qTbl+` WHERE rowid = ?`, target.RowID)
		if err != nil {
			return err
		}
		if n, aErr := res.RowsAffected(); aErr != nil || n != 1 {
			return errors.Join(aErr, fmt.Errorf("delete %s row %d affected %d rows (expected 1)", tblName, target.RowID, n))
		}
		if err := auditMensurationDiff(ctx, wtx, "_"+MensurationTreesSuffix, plotNumber, &tn64,
			TreesColumns, treeRowFieldValues(target), nil, user, auditStrength, now); err != nil {
			return err
		}
	}
	return nil
}
