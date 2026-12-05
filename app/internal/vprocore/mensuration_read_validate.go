package vprocore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/boostao/vpro/app/internal/sqlutil"
)

func validateMensurationPlotNumber(plot string) error {
	if plot == "" || strings.TrimSpace(plot) == "" {
		return errors.New("PlotNumber is required")
	}
	if plot != strings.TrimSpace(plot) {
		return errors.New("PlotNumber must not have leading or trailing whitespace")
	}
	if !utf8.ValidString(plot) || strings.ContainsRune(plot, 0) {
		return errors.New("PlotNumber requires valid UTF-8 text without NUL")
	}
	if sqlutil.UTF16Len(plot) > 7 {
		return sqlutil.FormatMaxLengthError("PlotNumber", plot, 7)
	}
	return nil
}

func validateMensurationTextPtr(field string, val *string, maxUTF16 int) error {
	if val == nil {
		return nil
	}
	s := *val
	if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
		return fmt.Errorf("%s requires valid UTF-8 text without NUL", field)
	}
	if maxUTF16 > 0 && sqlutil.UTF16Len(s) > maxUTF16 {
		return sqlutil.FormatMaxLengthError(field, s, maxUTF16)
	}
	return nil
}

func validateMensurationSinglePtr(field string, val *float64) error {
	if val == nil {
		return nil
	}
	v := *val
	if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > math.MaxFloat32 {
		return fmt.Errorf("%s must be a finite single-precision number", field)
	}
	if v == 0 {
		*val = 0
	}
	return nil
}

func validateMensurationDoublePtr(field string, val *float64) error {
	if val == nil {
		return nil
	}
	v := *val
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fmt.Errorf("%s must be a finite number", field)
	}
	if v == 0 {
		*val = 0
	}
	return nil
}

func validateMensurationInt32Ptr(field string, val *int) error {
	if val == nil {
		return nil
	}
	if *val < math.MinInt32 || *val > math.MaxInt32 {
		return fmt.Errorf("%s is outside signed 32-bit integer range", field)
	}
	return nil
}

func validateMensurationBytePtr(field string, val *int) error {
	if val == nil {
		return nil
	}
	if *val < 0 || *val > 255 {
		return fmt.Errorf("%s must be between 0 and 255 (got %d)", field, *val)
	}
	return nil
}

// ValidateTreePlotRecord validates all UTF-16 bounds, required keys, and numeric ranges on TreePlotRecord.
func ValidateTreePlotRecord(rec *TreePlotRecord) error {
	if rec == nil {
		return errors.New("TreePlot record is required")
	}
	if err := validateMensurationPlotNumber(rec.PlotNumber); err != nil {
		return err
	}
	if strings.TrimSpace(rec.SubPlot) == "" {
		return errors.New("TreePlot.SubPlot is required")
	}
	if !utf8.ValidString(rec.SubPlot) || strings.ContainsRune(rec.SubPlot, 0) {
		return errors.New("TreePlot.SubPlot requires valid UTF-8 text without NUL")
	}
	if sqlutil.UTF16Len(rec.SubPlot) > TreePlotTextMaximum["SubPlot"] {
		return sqlutil.FormatMaxLengthError("TreePlot.SubPlot", rec.SubPlot, TreePlotTextMaximum["SubPlot"])
	}
	if rec.MeasurementID < math.MinInt32 || rec.MeasurementID > math.MaxInt32 {
		return errors.New("TreePlot.MeasurementID is outside signed 32-bit integer range")
	}
	textChecks := []struct {
		name string
		val  *string
	}{
		{"MensurationID", rec.MensurationID},
		{"Zone", rec.Zone},
		{"SubZone", rec.SubZone},
		{"FIZ", rec.FIZ},
		{"TreeSurveyor", rec.TreeSurveyor},
		{"Date", rec.Date},
		{"SeralStage", rec.SeralStage},
		{"FSRegionDistrict", rec.FSRegionDistrict},
		{"Location", rec.Location},
		{"BECSiteUnit", rec.BECSiteUnit},
		{"SiteSeries", rec.SiteSeries},
		{"Comment", rec.Comment},
		{"DataSource", rec.DataSource},
	}
	for _, tc := range textChecks {
		if err := validateMensurationTextPtr("TreePlot."+tc.name, tc.val, TreePlotTextMaximum[tc.name]); err != nil {
			return err
		}
	}
	for _, fc := range []struct {
		name string
		val  *float64
	}{
		{"BAF", rec.BAF},
		{"DBHLimit", rec.DBHLimit},
		{"PlotSize", rec.PlotSize},
	} {
		if err := validateMensurationSinglePtr("TreePlot."+fc.name, fc.val); err != nil {
			return err
		}
	}
	for _, ic := range []struct {
		name string
		val  *int
	}{
		{"StandAge", rec.StandAge},
		{"StandAgeVPro", rec.StandAgeVPro},
	} {
		if err := validateMensurationInt32Ptr("TreePlot."+ic.name, ic.val); err != nil {
			return err
		}
	}
	return nil
}

// ValidateTreeRowRecord validates all UTF-16 bounds, required keys, and numeric ranges on TreeRowRecord.
func ValidateTreeRowRecord(rec *TreeRowRecord) error {
	if rec == nil {
		return errors.New("Trees record is required")
	}
	if err := validateMensurationPlotNumber(rec.PlotNumber); err != nil {
		return err
	}
	textChecks := []struct {
		name string
		val  *string
	}{
		{"SubPlot", rec.SubPlot},
		{"TreeSpp", rec.TreeSpp},
		{"AgeNote", rec.AgeNote},
		{"TreeOrigin", rec.TreeOrigin},
		{"DamageType", rec.DamageType},
		{"DamageSeverity", rec.DamageSeverity},
		{"CrownClass", rec.CrownClass},
		{"WildLifeUse", rec.WildLifeUse},
		{"TreeNotes", rec.TreeNotes},
		{"LiveDead", rec.LiveDead},
	}
	for _, tc := range textChecks {
		if err := validateMensurationTextPtr("Trees."+tc.name, tc.val, TreesTextMaximum[tc.name]); err != nil {
			return err
		}
	}
	for _, ic := range []struct {
		name string
		val  *int
	}{
		{"MeasurementID", rec.MeasurementID},
		{"TreeNum", rec.TreeNum},
		{"CountAge", rec.CountAge},
		{"TotalAge", rec.TotalAge},
	} {
		if err := validateMensurationInt32Ptr("Trees."+ic.name, ic.val); err != nil {
			return err
		}
	}
	if rec.SiteIndexID != nil && (*rec.SiteIndexID < math.MinInt32 || *rec.SiteIndexID > math.MaxInt32) {
		return errors.New("Trees.SiteIndexID is outside signed 32-bit integer range")
	}
	for _, bc := range []struct {
		name string
		val  *int
	}{
		{"TreeHealth", rec.TreeHealth},
		{"Conks", rec.Conks},
		{"BlindConks", rec.BlindConks},
		{"Scars", rec.Scars},
		{"ForkOrCrook", rec.ForkOrCrook},
		{"FrostCrack", rec.FrostCrack},
		{"Mistletoe", rec.Mistletoe},
		{"RottenBranch", rec.RottenBranch},
		{"DeadOrBrokenTop", rec.DeadOrBrokenTop},
		{"Appearance", rec.Appearance},
		{"CrownCondition", rec.CrownCondition},
		{"BarkRetention", rec.BarkRetention},
		{"WoodCondition", rec.WoodCondition},
		{"LichenLoading", rec.LichenLoading},
		{"MossLoading", rec.MossLoading},
	} {
		if err := validateMensurationBytePtr("Trees."+bc.name, bc.val); err != nil {
			return err
		}
	}
	for _, sc := range []struct {
		name string
		val  *float64
	}{
		{"DBH", rec.DBH},
		{"DBHClass", rec.DBHClass},
		{"TotalHtCalc", rec.TotalHtCalc},
		{"HeightClass", rec.HeightClass},
		{"CountHT", rec.CountHT},
		{"Ht2LiveCrown", rec.Ht2LiveCrown},
		{"SiteIndex", rec.SiteIndex},
	} {
		if err := validateMensurationSinglePtr("Trees."+sc.name, sc.val); err != nil {
			return err
		}
	}
	for _, dc := range []struct {
		name string
		val  *float64
	}{
		{"CuVolume", rec.CuVolume},
		{"SPH", rec.SPH},
		{"BasalArea", rec.BasalArea},
		{"SiteIndex24", rec.SiteIndex24},
		{"SI50", rec.SI50},
	} {
		if err := validateMensurationDoublePtr("Trees."+dc.name, dc.val); err != nil {
			return err
		}
	}
	return nil
}

func accessBoolToInt64(b bool) int64 {
	if b {
		return -1
	}
	return 0
}

func scanNullableStringPtr(ns sql.NullString) *string {
	if !ns.Valid {
		return nil
	}
	s := ns.String
	return &s
}

func scanNullableIntPtr(ni sql.NullInt64) *int {
	if !ni.Valid {
		return nil
	}
	v := int(ni.Int64)
	return &v
}

func scanNullableInt64Ptr(ni sql.NullInt64) *int64 {
	if !ni.Valid {
		return nil
	}
	v := ni.Int64
	return &v
}

func scanNullableFloat64Ptr(nf sql.NullFloat64) *float64 {
	if !nf.Valid {
		return nil
	}
	v := nf.Float64
	return &v
}

func buildMensurationSelectList(ctx context.Context, tx *sql.Tx, schema, tableName string, expected []string) ([]string, error) {
	cols, err := ReadSQLiteStorageColumns(ctx, tx, schema, tableName)
	if err != nil {
		return nil, err
	}
	actualByLower := make(map[string]string, len(cols))
	for _, c := range cols {
		actualByLower[strings.ToLower(c.Name)] = c.Name
	}
	exprs := make([]string, len(expected))
	for i, col := range expected {
		if actual, ok := actualByLower[strings.ToLower(col)]; ok {
			exprs[i] = QuoteHeaderIdentifier(actual)
		} else {
			exprs[i] = "NULL"
		}
	}
	return exprs, nil
}

func scanTreePlotRow(scanner interface{ Scan(dest ...any) error }) (TreePlotRecord, error) {
	var (
		rec              TreePlotRecord
		mensID           sql.NullString
		zone             sql.NullString
		subZone          sql.NullString
		fiz              sql.NullString
		surveyor         sql.NullString
		date             sql.NullString
		cruisePlot       sql.NullInt64
		cwdPlot          sql.NullInt64
		wildlifePlot     sql.NullInt64
		informalPlot     sql.NullInt64
		siteIndexPlot    sql.NullInt64
		baf              sql.NullFloat64
		dbhLimit         sql.NullFloat64
		standAge         sql.NullInt64
		plotSize         sql.NullFloat64
		seralStage       sql.NullString
		fsRegionDistrict sql.NullString
		location         sql.NullString
		becSiteUnit      sql.NullString
		standAgeVPro     sql.NullInt64
		siteSeries       sql.NullString
		comment          sql.NullString
		dataSource       sql.NullString
	)
	if err := scanner.Scan(
		&rec.PlotNumber, &rec.SubPlot, &rec.MeasurementID, &mensID,
		&zone, &subZone, &fiz, &surveyor, &date,
		&cruisePlot, &cwdPlot, &wildlifePlot, &informalPlot, &siteIndexPlot,
		&baf, &dbhLimit, &standAge, &plotSize,
		&seralStage, &fsRegionDistrict, &location, &becSiteUnit,
		&standAgeVPro, &siteSeries, &comment, &dataSource,
	); err != nil {
		return TreePlotRecord{}, err
	}
	rec.MensurationID = scanNullableStringPtr(mensID)
	rec.Zone = scanNullableStringPtr(zone)
	rec.SubZone = scanNullableStringPtr(subZone)
	rec.FIZ = scanNullableStringPtr(fiz)
	rec.TreeSurveyor = scanNullableStringPtr(surveyor)
	rec.Date = scanNullableStringPtr(date)
	rec.CruisePlot = cruisePlot.Valid && cruisePlot.Int64 != 0
	rec.CWDPlot = cwdPlot.Valid && cwdPlot.Int64 != 0
	rec.WildlifePlot = wildlifePlot.Valid && wildlifePlot.Int64 != 0
	rec.InformalPlot = informalPlot.Valid && informalPlot.Int64 != 0
	rec.SiteIndexPlot = siteIndexPlot.Valid && siteIndexPlot.Int64 != 0
	rec.BAF = scanNullableFloat64Ptr(baf)
	rec.DBHLimit = scanNullableFloat64Ptr(dbhLimit)
	rec.StandAge = scanNullableIntPtr(standAge)
	rec.PlotSize = scanNullableFloat64Ptr(plotSize)
	rec.SeralStage = scanNullableStringPtr(seralStage)
	rec.FSRegionDistrict = scanNullableStringPtr(fsRegionDistrict)
	rec.Location = scanNullableStringPtr(location)
	rec.BECSiteUnit = scanNullableStringPtr(becSiteUnit)
	rec.StandAgeVPro = scanNullableIntPtr(standAgeVPro)
	rec.SiteSeries = scanNullableStringPtr(siteSeries)
	rec.Comment = scanNullableStringPtr(comment)
	rec.DataSource = scanNullableStringPtr(dataSource)
	return rec, nil
}

func scanTreeRow(scanner interface{ Scan(dest ...any) error }) (TreeRowRecord, error) {
	var (
		rec             TreeRowRecord
		subPlot         sql.NullString
		measurementID   sql.NullInt64
		treeNum         sql.NullInt64
		treeSpp         sql.NullString
		dbh             sql.NullFloat64
		dbhClass        sql.NullFloat64
		totalHtCalc     sql.NullFloat64
		heightClass     sql.NullFloat64
		countAge        sql.NullInt64
		countHT         sql.NullFloat64
		totalAge        sql.NullInt64
		ageNote         sql.NullString
		treeHealth      sql.NullInt64
		treeOrigin      sql.NullString
		conks           sql.NullInt64
		blindConks      sql.NullInt64
		scars           sql.NullInt64
		forkOrCrook     sql.NullInt64
		frostCrack      sql.NullInt64
		mistletoe       sql.NullInt64
		rottenBranch    sql.NullInt64
		deadOrBrokenTop sql.NullInt64
		damageType      sql.NullString
		damageSeverity  sql.NullString
		crownClass      sql.NullString
		ht2LiveCrown    sql.NullFloat64
		appearance      sql.NullInt64
		crownCondition  sql.NullInt64
		barkRetention   sql.NullInt64
		woodCondition   sql.NullInt64
		lichenLoading   sql.NullInt64
		mossLoading     sql.NullInt64
		wildLifeUse     sql.NullString
		treeNotes       sql.NullString
		liveDead        sql.NullString
		cuVolume        sql.NullFloat64
		sph             sql.NullFloat64
		basalArea       sql.NullFloat64
		siteIndexID     sql.NullInt64
		siteIndex       sql.NullFloat64
		siteIndex24     sql.NullFloat64
		si50            sql.NullFloat64
	)
	if err := scanner.Scan(
		&rec.RowID,
		&rec.PlotNumber, &subPlot, &measurementID, &treeNum, &treeSpp,
		&dbh, &dbhClass, &totalHtCalc, &heightClass,
		&countAge, &countHT, &totalAge, &ageNote,
		&treeHealth, &treeOrigin,
		&conks, &blindConks, &scars, &forkOrCrook, &frostCrack,
		&mistletoe, &rottenBranch, &deadOrBrokenTop,
		&damageType, &damageSeverity, &crownClass, &ht2LiveCrown,
		&appearance, &crownCondition, &barkRetention, &woodCondition,
		&lichenLoading, &mossLoading, &wildLifeUse, &treeNotes, &liveDead,
		&cuVolume, &sph, &basalArea,
		&siteIndexID, &siteIndex, &siteIndex24, &si50,
	); err != nil {
		return TreeRowRecord{}, err
	}
	rec.SubPlot = scanNullableStringPtr(subPlot)
	rec.MeasurementID = scanNullableIntPtr(measurementID)
	rec.TreeNum = scanNullableIntPtr(treeNum)
	rec.TreeSpp = scanNullableStringPtr(treeSpp)
	rec.DBH = scanNullableFloat64Ptr(dbh)
	rec.DBHClass = scanNullableFloat64Ptr(dbhClass)
	rec.TotalHtCalc = scanNullableFloat64Ptr(totalHtCalc)
	rec.HeightClass = scanNullableFloat64Ptr(heightClass)
	rec.CountAge = scanNullableIntPtr(countAge)
	rec.CountHT = scanNullableFloat64Ptr(countHT)
	rec.TotalAge = scanNullableIntPtr(totalAge)
	rec.AgeNote = scanNullableStringPtr(ageNote)
	rec.TreeHealth = scanNullableIntPtr(treeHealth)
	rec.TreeOrigin = scanNullableStringPtr(treeOrigin)
	rec.Conks = scanNullableIntPtr(conks)
	rec.BlindConks = scanNullableIntPtr(blindConks)
	rec.Scars = scanNullableIntPtr(scars)
	rec.ForkOrCrook = scanNullableIntPtr(forkOrCrook)
	rec.FrostCrack = scanNullableIntPtr(frostCrack)
	rec.Mistletoe = scanNullableIntPtr(mistletoe)
	rec.RottenBranch = scanNullableIntPtr(rottenBranch)
	rec.DeadOrBrokenTop = scanNullableIntPtr(deadOrBrokenTop)
	rec.DamageType = scanNullableStringPtr(damageType)
	rec.DamageSeverity = scanNullableStringPtr(damageSeverity)
	rec.CrownClass = scanNullableStringPtr(crownClass)
	rec.Ht2LiveCrown = scanNullableFloat64Ptr(ht2LiveCrown)
	rec.Appearance = scanNullableIntPtr(appearance)
	rec.CrownCondition = scanNullableIntPtr(crownCondition)
	rec.BarkRetention = scanNullableIntPtr(barkRetention)
	rec.WoodCondition = scanNullableIntPtr(woodCondition)
	rec.LichenLoading = scanNullableIntPtr(lichenLoading)
	rec.MossLoading = scanNullableIntPtr(mossLoading)
	rec.WildLifeUse = scanNullableStringPtr(wildLifeUse)
	rec.TreeNotes = scanNullableStringPtr(treeNotes)
	rec.LiveDead = scanNullableStringPtr(liveDead)
	rec.CuVolume = scanNullableFloat64Ptr(cuVolume)
	rec.SPH = scanNullableFloat64Ptr(sph)
	rec.BasalArea = scanNullableFloat64Ptr(basalArea)
	rec.SiteIndexID = scanNullableInt64Ptr(siteIndexID)
	rec.SiteIndex = scanNullableFloat64Ptr(siteIndex)
	rec.SiteIndex24 = scanNullableFloat64Ptr(siteIndex24)
	rec.SI50 = scanNullableFloat64Ptr(si50)
	return rec, nil
}

// ReadPlotMensurationTx loads all <project>_TreePlot and <project>_Trees rows for plotNumber
// inside an active read snapshot or transaction. Missing optional tables return HasTables=false
// with empty non-nil slices and nil error.
func ReadPlotMensurationTx(ctx context.Context, tx *sql.Tx, schema, project, plotNumber string, readOnly bool) (*PlotMensurationData, error) {
	if err := validateMensurationPlotNumber(plotNumber); err != nil {
		return nil, err
	}
	hasTP, hasT, err := HasMensurationTables(ctx, tx, schema, project)
	if err != nil {
		return nil, err
	}
	out := &PlotMensurationData{
		PlotNumber:  plotNumber,
		HasTables:   hasTP || hasT,
		HasTreePlot: hasTP,
		HasTrees:    hasT,
		TreePlots:   []TreePlotRecord{},
		Trees:       []TreeRowRecord{},
		ReadOnly:    readOnly,
	}
	qual := func(tbl string) string {
		if strings.TrimSpace(schema) == "" {
			return QuoteHeaderIdentifier(tbl)
		}
		return QuoteHeaderIdentifier(schema) + "." + QuoteHeaderIdentifier(tbl)
	}
	if hasTP {
		tblName := project + "_" + MensurationTreePlotSuffix
		exprs, err := buildMensurationSelectList(ctx, tx, schema, tblName, TreePlotColumns)
		if err != nil {
			return nil, err
		}
		query := `SELECT ` + strings.Join(exprs, ", ") + ` FROM ` + qual(tblName) +
			` WHERE ` + ExactTextPlotPredicate(`"PlotNumber"`) +
			` ORDER BY "SubPlot" COLLATE NOCASE ASC, "SubPlot" COLLATE BINARY ASC, "MeasurementID" ASC`
		rows, err := tx.QueryContext(ctx, query, plotNumber, plotNumber)
		if err != nil {
			return nil, err
		}
		if scanErr := func() (closeErr error) {
			defer func() { closeErr = errors.Join(closeErr, rows.Close()) }()
			for rows.Next() {
				rec, err := scanTreePlotRow(rows)
				if err != nil {
					return err
				}
				out.TreePlots = append(out.TreePlots, rec)
			}
			return rows.Err()
		}(); scanErr != nil {
			return nil, scanErr
		}
	}
	if hasT {
		tblName := project + "_" + MensurationTreesSuffix
		exprs, err := buildMensurationSelectList(ctx, tx, schema, tblName, TreesColumns)
		if err != nil {
			return nil, err
		}
		query := `SELECT rowid, ` + strings.Join(exprs, ", ") + ` FROM ` + qual(tblName) +
			` WHERE ` + ExactTextPlotPredicate(`"PlotNumber"`) +
			` ORDER BY CASE WHEN "SubPlot" IS NULL THEN 1 ELSE 0 END ASC, "SubPlot" COLLATE NOCASE ASC, ` +
			`CASE WHEN "MeasurementID" IS NULL THEN 1 ELSE 0 END ASC, "MeasurementID" ASC, ` +
			`CASE WHEN "TreeNum" IS NULL THEN 1 ELSE 0 END ASC, "TreeNum" ASC, rowid ASC`
		rows, err := tx.QueryContext(ctx, query, plotNumber, plotNumber)
		if err != nil {
			return nil, err
		}
		if scanErr := func() (closeErr error) {
			defer func() { closeErr = errors.Join(closeErr, rows.Close()) }()
			for rows.Next() {
				rec, err := scanTreeRow(rows)
				if err != nil {
					return err
				}
				out.Trees = append(out.Trees, rec)
			}
			return rows.Err()
		}(); scanErr != nil {
			return nil, scanErr
		}
	}
	return out, nil
}
