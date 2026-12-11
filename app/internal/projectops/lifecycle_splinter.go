package projectops

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
)

type ExportSplinterRequest struct {
	SplinterProject   string   `json:"splinterProject"`
	DestinationPath   string   `json:"destinationPath,omitempty"`
	UseActiveSU       bool     `json:"useActiveSu"`
	SiteUnits         []string `json:"siteUnits,omitempty"`
	PlotNumbers       []string `json:"plotNumbers,omitempty"`
	ActivateOnSuccess bool     `json:"activateOnSuccess"`
}

func (r *ExportSplinterRequest) UnmarshalJSON(data []byte) error {
	type plain ExportSplinterRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

type ExportSplinterResult struct {
	SourceProject     string                 `json:"sourceProject"`
	SplinterProject   string                 `json:"splinterProject"`
	DestinationPath   string                 `json:"destinationPath"`
	DestinationSHA    string                 `json:"destinationSha256"`
	SourcePlotCount   int                    `json:"sourcePlotCount"`
	ExportedPlotCount int                    `json:"exportedPlotCount"`
	CreatedSUTable    bool                   `json:"createdSuTable"`
	Activated         bool                   `json:"activated"`
	State             *vprocore.ProjectState `json:"state,omitempty"`
}

type splinterTableData struct {
	cols        []string
	rows        [][]rawSQLiteCell
	description string
}

type splinterIdentityReservation struct {
	suffix string
	id     int64
}

type splinterPlotSelection struct {
	totalSourcePlots     int
	selectedPlots        map[string]bool
	orderedSelectedPlots []string
	selectedProjectIDs   map[string]bool
	fallbackSUMap        map[string]*string
}

func validateSplinterRequest(req ExportSplinterRequest) (string, error) {
	splinterName, err := ValidateProjectName(req.SplinterProject)
	if err != nil {
		return "", err
	}
	for _, p := range req.PlotNumbers {
		if p == "" || !utf8.ValidString(p) || strings.ContainsRune(p, 0) {
			return "", errors.New("explicit plot numbers must be non-empty valid UTF-8")
		}
	}
	for _, u := range req.SiteUnits {
		if !utf8.ValidString(u) || strings.ContainsRune(u, 0) {
			return "", errors.New("site unit filters must be valid UTF-8")
		}
	}
	return splinterName, nil
}

func loadSplinterSourceSUMap(ctx context.Context, srcDB *sql.DB, snap contextSnapshotInfo) (map[string]*string, bool, error) {
	suMap := map[string]*string{}
	hasSUSource := snap.SU != "None" && snap.SUPath != ""
	if !hasSUSource {
		return suMap, false, nil
	}
	suDB := srcDB
	if !vprocore.SameDesktopPath(snap.SUPath, snap.ProjectPath) {
		extDB, oErr := sqlutil.OpenReadOnlyContext(ctx, snap.SUPath)
		if oErr != nil {
			return nil, false, oErr
		}
		defer extDB.Close()
		suDB = extDB
	}
	suTbl := vprocore.QuoteHeaderIdentifier(snap.SU + "_SU")
	sRows, sErr := suDB.QueryContext(ctx, `SELECT CAST("PlotNumber" AS BLOB), typeof("PlotNumber"), CAST("SiteUnit" AS BLOB), typeof("SiteUnit") FROM `+suTbl)
	if sErr != nil {
		return nil, false, sErr
	}
	if err := func() (scanErr error) {
		defer func() { scanErr = errors.Join(scanErr, sRows.Close()) }()
		for sRows.Next() {
			var pBytes, uBytes []byte
			var pType, uType string
			if err := sRows.Scan(&pBytes, &pType, &uBytes, &uType); err != nil {

				return err
			}
			if pType != "text" {
				continue
			}
			pKey := string(pBytes)
			if uType == "text" {
				uStr := string(uBytes)
				suMap[pKey] = &uStr
			} else {
				suMap[pKey] = nil
			}
		}
		return sRows.Err()
	}(); err != nil {
		return nil, false, err
	}
	return suMap, true, nil
}

func matchSplinterPlotFilter(
	plot, userSU, siteSeries string,
	useSU, hasSUSource bool,
	suMap map[string]*string,
	plotFilter, unitFilter map[string]bool,
	fallbackSUMap map[string]*string,
) bool {
	if useSU {
		if _, inSU := suMap[plot]; !inSU {
			return false
		}
	}
	if len(plotFilter) > 0 && !plotFilter[plot] {
		return false
	}
	if len(unitFilter) == 0 {
		return true
	}
	if hasSUSource {
		uPtr, inSU := suMap[plot]
		uVal := ""
		if uPtr != nil {
			uVal = *uPtr
		}
		return inSU && unitFilter[uVal]
	}
	candidateUnit := strings.TrimSpace(userSU)
	if candidateUnit == "" {
		candidateUnit = strings.TrimSpace(siteSeries)
	}
	if !unitFilter[candidateUnit] {
		return false
	}
	uCopy := candidateUnit
	fallbackSUMap[plot] = &uCopy
	return true
}

func selectSplinterPlots(
	ctx context.Context,
	srcTx *sql.Tx,
	project string,
	req ExportSplinterRequest,
	useSU, hasSUSource bool,
	suMap map[string]*string,
) (splinterPlotSelection, error) {
	envTbl := vprocore.QuoteHeaderIdentifier(project + "_Env")
	adminTbl := vprocore.QuoteHeaderIdentifier(project + "_Admin")

	plotFilter := make(map[string]bool, len(req.PlotNumbers))
	for _, p := range req.PlotNumbers {
		plotFilter[p] = true
	}
	unitFilter := make(map[string]bool, len(req.SiteUnits))
	for _, u := range req.SiteUnits {
		unitFilter[u] = true
	}

	pRows, err := srcTx.QueryContext(ctx, `SELECT CAST(e."PlotNumber" AS BLOB), typeof(e."PlotNumber"),
		COALESCE(CAST(e."ProjectID" AS TEXT), ''),
		COALESCE(CAST(a."UserSiteUnit" AS TEXT), ''),
		COALESCE(CAST(e."SiteSeries" AS TEXT), '')
		FROM `+envTbl+` e
		LEFT JOIN `+adminTbl+` a ON typeof(a."Plot")='text' AND CAST(a."Plot" AS BLOB)=CAST(e."PlotNumber" AS BLOB)
		ORDER BY e."PlotNumber"`)
	if err != nil {
		return splinterPlotSelection{}, err
	}

	sel := splinterPlotSelection{
		selectedPlots:      map[string]bool{},
		selectedProjectIDs: map[string]bool{},
		fallbackSUMap:      map[string]*string{},
	}
	if err := func() (scanErr error) {
		defer func() { scanErr = errors.Join(scanErr, pRows.Close()) }()
		for pRows.Next() {
			var pBytes []byte
			var pType, pid, userSU, siteSeries string
			if err := pRows.Scan(&pBytes, &pType, &pid, &userSU, &siteSeries); err != nil {

				return err
			}
			if pType != "text" {
				continue
			}
			sel.totalSourcePlots++
			plot := string(pBytes)
			if !matchSplinterPlotFilter(plot, userSU, siteSeries, useSU, hasSUSource, suMap, plotFilter, unitFilter, sel.fallbackSUMap) {
				continue
			}
			if !sel.selectedPlots[plot] {
				sel.selectedPlots[plot] = true
				sel.orderedSelectedPlots = append(sel.orderedSelectedPlots, plot)
				if pid != "" {
					sel.selectedProjectIDs[strings.ToLower(pid)] = true
				}
			}
		}
		return pRows.Err()
	}(); err != nil {
		return splinterPlotSelection{}, err
	}
	return sel, nil
}

func filterSplinterRowsByColumn(cols []string, allRows [][]rawSQLiteCell, colName string, allowed map[string]bool, caseInsensitive bool) [][]rawSQLiteCell {
	colIdx := -1
	for i, c := range cols {
		if strings.EqualFold(c, colName) {
			colIdx = i
			break
		}
	}
	if colIdx < 0 {
		return nil
	}
	var filtered [][]rawSQLiteCell
	for _, r := range allRows {
		cell := r[colIdx]
		if cell.storage != "text" {
			continue
		}
		key := string(cell.bytes)
		if caseInsensitive {
			key = strings.ToLower(key)
		}
		if allowed[key] {
			filtered = append(filtered, r)
		}
	}
	return filtered
}

func extractSplinterSourceData(
	ctx context.Context,
	srcTx *sql.Tx,
	srcProject, splinterName string,
	sel splinterPlotSelection,
) (map[string]splinterTableData, []splinterIdentityReservation, error) {
	extracted := map[string]splinterTableData{}
	for _, spec := range []struct {
		suffix string
		keyCol string
	}{
		{"Env", "PlotNumber"},
		{"Admin", "Plot"},
		{"Veg", "PlotNumber"},
		{"Humus", "PlotNumber"},
		{"Mineral", "PlotNumber"},
		{"Other", "PlotNumber"},
		{"Audit", "PlotNumber"},
	} {
		cols, allRows, rErr := readExactTableRows(ctx, srcTx, vprocore.QuoteHeaderIdentifier(srcProject+"_"+spec.suffix), "")
		if rErr != nil {
			return nil, nil, rErr
		}
		filteredRows := filterSplinterRowsByColumn(cols, allRows, spec.keyCol, sel.selectedPlots, false)
		if spec.suffix == "Audit" {
			rewriteAuditProjectCells(cols, filteredRows, splinterName)
		}
		extracted[spec.suffix] = splinterTableData{cols: cols, rows: filteredRows}
	}

	metaCols, metaAllRows, err := readExactTableRows(ctx, srcTx, vprocore.QuoteHeaderIdentifier(srcProject+"_Metadata"), "")
	if err != nil {
		return nil, nil, err
	}
	extracted["Metadata"] = splinterTableData{
		cols: metaCols,
		rows: filterSplinterRowsByColumn(metaCols, metaAllRows, "ProjectID", sel.selectedProjectIDs, true),
	}

	hasTP, hasT, err := vprocore.HasMensurationTables(ctx, srcTx, "main", srcProject)
	if err != nil {
		return nil, nil, err
	}
	readMetaDesc := func(tblName string) string {
		var hasMeta bool
		if err := srcTx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='_table_metadata')`).Scan(&hasMeta); err != nil || !hasMeta {
			return "VP08"
		}
		var desc sql.NullString
		if err := srcTx.QueryRowContext(ctx, `SELECT description FROM "_table_metadata" WHERE table_name = ?`, tblName).Scan(&desc); err != nil || !desc.Valid || strings.TrimSpace(desc.String) == "" {
			return "VP08"
		}
		return strings.TrimSpace(desc.String)
	}
	for _, opt := range []struct {
		present bool
		suffix  string
	}{
		{hasTP, vprocore.MensurationTreePlotSuffix},
		{hasT, vprocore.MensurationTreesSuffix},
	} {
		if !opt.present {
			continue
		}
		srcTbl := srcProject + "_" + opt.suffix
		cols, allRows, rErr := readExactTableRows(ctx, srcTx, vprocore.QuoteHeaderIdentifier(srcTbl), "")
		if rErr != nil {
			return nil, nil, rErr
		}
		extracted[opt.suffix] = splinterTableData{
			cols:        cols,
			rows:        filterSplinterRowsByColumn(cols, allRows, "PlotNumber", sel.selectedPlots, false),
			description: readMetaDesc(srcTbl),
		}
	}

	reservations, err := readSourceIdentityReservations(ctx, srcTx, srcProject)
	if err != nil {
		return nil, nil, err
	}
	return extracted, reservations, nil
}

func readSourceIdentityReservations(ctx context.Context, srcTx *sql.Tx, srcProject string) ([]splinterIdentityReservation, error) {
	var hasSourceIdentity bool
	if err := srcTx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name=?)`, vprocore.ChildIdentityTable).Scan(&hasSourceIdentity); err != nil {
		return nil, err
	}
	if !hasSourceIdentity {
		return nil, nil
	}
	idRows, qErr := srcTx.QueryContext(ctx, `SELECT ChildTable, ID FROM "__VPRO_ChildIdentity"`)
	if qErr != nil {
		return nil, qErr
	}
	srcPrefix := strings.Trim(vprocore.QuoteHeaderIdentifier(srcProject+"_"), `"`)
	var reservations []splinterIdentityReservation
	if err := func() (scanErr error) {
		defer func() { scanErr = errors.Join(scanErr, idRows.Close()) }()
		for idRows.Next() {
			var childTbl string
			var reservedID int64
			if sErr := idRows.Scan(&childTbl, &reservedID); sErr != nil {

				return sErr
			}
			unquoted := strings.Trim(childTbl, `"`)
			if strings.HasPrefix(unquoted, srcPrefix) {
				reservations = append(reservations, splinterIdentityReservation{
					suffix: strings.TrimPrefix(unquoted, srcPrefix),
					id:     reservedID,
				})
			}
		}
		return idRows.Err()
	}(); err != nil {
		return nil, err
	}
	return reservations, nil
}

func reserveCopiedSplinterRowIDs(ctx context.Context, dstTx *sql.Tx, suffix, targetTbl string, td splinterTableData) error {
	switch suffix {
	case "Veg", "Humus", "Mineral", "Other", "Metadata":
	default:
		return nil
	}
	idIdx := -1
	for i, c := range td.cols {
		if c == "ID" {
			idIdx = i
			break
		}
	}
	if idIdx < 0 {
		return nil
	}
	for _, r := range td.rows {
		if r[idIdx].storage == "integer" && r[idIdx].intVal > 0 {
			if err := reserveChildID(ctx, dstTx, targetTbl, r[idIdx].intVal); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeSplinterSUTable(
	ctx context.Context,
	dstTx *sql.Tx,
	splinterName string,
	orderedPlots []string,
	hasSUSource bool,
	suMap, fallbackSUMap map[string]*string,
) error {
	suTableName := splinterName + "_SU"
	quotedSU := vprocore.QuoteHeaderIdentifier(suTableName)
	if _, err := dstTx.ExecContext(ctx, `CREATE TABLE `+quotedSU+` ("PlotNumber" VARCHAR, "SiteUnit" VARCHAR);
		CREATE UNIQUE INDEX `+vprocore.QuoteHeaderIdentifier("uidx_"+suTableName+"_PlotNumber")+` ON `+quotedSU+` ("PlotNumber");
		CREATE INDEX `+vprocore.QuoteHeaderIdentifier("idx_"+suTableName+"_SiteUnit")+` ON `+quotedSU+` ("SiteUnit");`); err != nil {
		return err
	}
	stmt, err := dstTx.PrepareContext(ctx, `INSERT INTO `+quotedSU+` ("PlotNumber", "SiteUnit") VALUES (?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, plot := range orderedPlots {
		var unitVal any
		if hasSUSource {
			if uPtr := suMap[plot]; uPtr != nil {
				unitVal = *uPtr
			}
		} else if uPtr := fallbackSUMap[plot]; uPtr != nil {
			unitVal = *uPtr
		}
		if _, err := stmt.ExecContext(ctx, plot, unitVal); err != nil {
			return err
		}
	}
	_, err = dstTx.ExecContext(ctx, `INSERT INTO "_table_metadata" ("table_name", "description") VALUES (?, 'VP04')`, suTableName)
	return err
}

func writeStagedSplinterDatabase(
	ctx context.Context,
	tmpPath, splinterName string,
	ddlStatements []string,
	extracted map[string]splinterTableData,
	reservations []splinterIdentityReservation,
	createdSU, hasSUSource bool,
	orderedPlots []string,
	suMap, fallbackSUMap map[string]*string,
) error {
	dstDB, err := sqlutil.OpenStagedSQLite(tmpPath, sqlutil.StagedSQLiteOptions{ImmediateTxLock: true})
	if err != nil {
		return err
	}
	dstTx, err := sqlutil.BeginStagedTx(ctx, dstDB)
	if err != nil {
		_ = dstDB.Close()
		return err
	}

	if writeErr := populateSplinterStagedTx(
		ctx, dstTx, splinterName, ddlStatements, extracted, reservations,
		createdSU, hasSUSource, orderedPlots, suMap, fallbackSUMap,
	); writeErr != nil {
		_ = dstTx.Rollback()
		_ = dstDB.Close()
		return writeErr
	}
	if err := sqlutil.CommitStagedTx(ctx, dstTx); err != nil {
		_ = dstDB.Close()
		return err
	}
	return dstDB.Close()
}

func populateSplinterStagedTx(
	ctx context.Context,
	dstTx *sql.Tx,
	splinterName string,
	ddlStatements []string,
	extracted map[string]splinterTableData,
	reservations []splinterIdentityReservation,
	createdSU, hasSUSource bool,
	orderedPlots []string,
	suMap, fallbackSUMap map[string]*string,
) error {
	for _, sqlStmt := range ddlStatements {
		if _, err := dstTx.ExecContext(ctx, sqlStmt); err != nil {
			return err
		}
	}
	if _, err := dstTx.ExecContext(ctx, `CREATE TABLE "_table_metadata" ("table_name" TEXT PRIMARY KEY, "description" TEXT)`); err != nil {
		return err
	}
	for _, suffix := range vprocore.CoreTables {
		if _, err := dstTx.ExecContext(ctx, `INSERT INTO "_table_metadata" ("table_name", "description") VALUES (?, 'VP08')`, splinterName+"_"+suffix); err != nil {
			return err
		}
	}
	if err := ensureChildIdentityTable(ctx, dstTx); err != nil {
		return err
	}
	for _, res := range reservations {
		if err := reserveChildID(ctx, dstTx, splinterName+"_"+res.suffix, res.id); err != nil {
			return err
		}
	}
	for _, suffix := range []string{"Env", "Admin", "Veg", "Humus", "Mineral", "Other", "Audit", "Metadata"} {
		td := extracted[suffix]
		targetTbl := splinterName + "_" + suffix
		if err := insertExactTableRows(ctx, dstTx, targetTbl, td.cols, td.rows); err != nil {
			return fmt.Errorf("insert splinter %s: %w", targetTbl, err)
		}
		if err := reserveCopiedSplinterRowIDs(ctx, dstTx, suffix, targetTbl, td); err != nil {
			return err
		}
	}
	for _, opt := range []struct {
		suffix  string
		ddl     string
		indexes []string
	}{
		{vprocore.MensurationTreePlotSuffix, vprocore.CreateTreePlotTableDDL(splinterName), vprocore.CreateTreePlotIndexesDDL(splinterName)},
		{vprocore.MensurationTreesSuffix, vprocore.CreateTreesTableDDL(splinterName), vprocore.CreateTreesIndexesDDL(splinterName)},
	} {
		td, present := extracted[opt.suffix]
		if !present {
			continue
		}
		targetTbl := splinterName + "_" + opt.suffix
		if _, err := dstTx.ExecContext(ctx, opt.ddl); err != nil {
			return fmt.Errorf("create splinter %s: %w", targetTbl, err)
		}
		if err := insertExactTableRows(ctx, dstTx, targetTbl, td.cols, td.rows); err != nil {
			return fmt.Errorf("insert splinter %s: %w", targetTbl, err)
		}
		for _, idxSQL := range opt.indexes {
			if _, err := dstTx.ExecContext(ctx, idxSQL); err != nil {
				return fmt.Errorf("create index on splinter %s: %w", targetTbl, err)
			}
		}
		desc := strings.TrimSpace(td.description)
		if desc == "" {
			desc = "VP08"
		}
		if _, err := dstTx.ExecContext(ctx, `INSERT OR REPLACE INTO "_table_metadata" ("table_name", "description") VALUES (?, ?)`, targetTbl, desc); err != nil {
			return err
		}
	}
	if createdSU {
		if err := writeSplinterSUTable(ctx, dstTx, splinterName, orderedPlots, hasSUSource, suMap, fallbackSUMap); err != nil {
			return err
		}
	}
	return ctx.Err()
}

// ExportSplinterProject extracts plots matching the active *_SU, explicit SiteUnits filter,
// and/or explicit PlotNumbers subset into a standalone VP08 <Splinter>.db carrying all matching
// _Env, _Admin, _Veg, _Humus, _Mineral, _Other, _Audit, matching _Metadata rows, and filtered <Splinter>_SU.
func ExportSplinterProject(s *vprocore.ContextService, ctx context.Context, contextID string, req ExportSplinterRequest) (_ ExportSplinterResult, resultErr error) {
	splinterName, err := validateSplinterRequest(req)
	if err != nil {
		return ExportSplinterResult{}, err
	}

	snap, err := inspectContextSnapshot(ctx, s, contextID)
	if err != nil {
		return ExportSplinterResult{}, err
	}
	useSU := req.UseActiveSU || (len(req.PlotNumbers) == 0 && len(req.SiteUnits) == 0 && snap.SU != "None")
	if (useSU && snap.SU == "None") || (!useSU && len(req.PlotNumbers) == 0 && len(req.SiteUnits) == 0) {
		return ExportSplinterResult{}, errors.New("splinter export requires an active SU table, site unit filter, or explicit plot subset")
	}

	resolvedDest, parentInfo, err := resolveNewProjectDestination(filepath.Join(snap.Root, "projects"), splinterName, req.DestinationPath, "Splinter project")
	if err != nil {
		return ExportSplinterResult{}, err
	}
	review, err := s.ReadNewProjectTemplates(ctx, contextID)
	if err != nil {
		return ExportSplinterResult{}, err
	}
	ddlPlan, err := vprocore.PlanNewProjectDDL(ctx, splinterName, review)
	if err != nil {
		return ExportSplinterResult{}, err
	}
	var ddlStatements []string
	for _, tblPlan := range ddlPlan.Tables {
		for _, mapping := range tblPlan.Schema {
			if mapping.SQL != nil {
				ddlStatements = append(ddlStatements, *mapping.SQL)
			}
		}
	}

	srcDB, err := sqlutil.OpenReadOnlyContext(ctx, snap.ProjectPath)
	if err != nil {
		return ExportSplinterResult{}, err
	}
	defer srcDB.Close()

	suMap, hasSUSource, err := loadSplinterSourceSUMap(ctx, srcDB, snap)
	if err != nil {
		return ExportSplinterResult{}, err
	}

	srcTx, err := srcDB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return ExportSplinterResult{}, err
	}
	defer func() { _ = srcTx.Rollback() }()

	sel, err := selectSplinterPlots(ctx, srcTx, snap.Project, req, useSU, hasSUSource, suMap)
	if err != nil {
		return ExportSplinterResult{}, err
	}
	extracted, reservations, err := extractSplinterSourceData(ctx, srcTx, snap.Project, splinterName, sel)
	if err != nil {
		return ExportSplinterResult{}, err
	}

	tmpFile, err := os.CreateTemp(filepath.Dir(resolvedDest), ".vpro-splinter-*.db")
	if err != nil {
		return ExportSplinterResult{}, err
	}
	tmpPath := tmpFile.Name()
	published := false
	defer func() {
		if !published {
			_ = sqlutil.RemoveSQLiteWithSidecars(tmpPath)
		}
	}()
	if err := errors.Join(tmpFile.Chmod(0600), tmpFile.Close()); err != nil {
		return ExportSplinterResult{}, err
	}

	createdSU := hasSUSource || len(sel.fallbackSUMap) > 0
	if err := writeStagedSplinterDatabase(ctx, tmpPath, splinterName, ddlStatements, extracted, reservations, createdSU, hasSUSource, sel.orderedSelectedPlots, suMap, sel.fallbackSUMap); err != nil {
		return ExportSplinterResult{}, err
	}
	if err := verifyStagedVP08Project(ctx, tmpPath, splinterName); err != nil {
		return ExportSplinterResult{}, err
	}
	if err := publishStagedDatabase(tmpPath, resolvedDest, parentInfo); err != nil {
		return ExportSplinterResult{}, err
	}
	published = true
	_ = sqlutil.RemoveSQLiteWithSidecars(tmpPath)

	shaHex, err := computeFileSHA256(resolvedDest)
	if err != nil {
		return ExportSplinterResult{}, err
	}
	res := ExportSplinterResult{
		SourceProject:     snap.Project,
		SplinterProject:   splinterName,
		DestinationPath:   resolvedDest,
		DestinationSHA:    shaHex,
		SourcePlotCount:   sel.totalSourcePlots,
		ExportedPlotCount: len(sel.orderedSelectedPlots),
		CreatedSUTable:    createdSU,
	}
	if req.ActivateOnSuccess {
		nextSU, nextSUPath := "None", ""
		if createdSU {
			nextSU, nextSUPath = splinterName, resolvedDest
		}
		state, swErr := s.SwitchContext(contextID, vprocore.ContextSelection{
			Project:     splinterName,
			ProjectPath: resolvedDest,
			SU:          nextSU,
			SUPath:      nextSUPath,
			Hierarchy:   "None",
		})
		if swErr != nil {
			return res, fmt.Errorf("splinter project exported to %s, but context switch failed: %w", resolvedDest, swErr)
		}
		res.Activated = true
		res.State = &state
	}
	return res, nil
}
