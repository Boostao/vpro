//go:build !vpro_headless

package interchange

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/boostao/vpro/app/internal/accessreader"
	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
)

type accessSourceSUEntry struct {
	prefix      string
	table       string
	description string
}

type accessCompanionSourceTable struct {
	kind        string // "Hierarchy" | "Lump" | "Profile"
	prefix      string
	sourceTable string
	description string
}

type accessSourceInventory struct {
	sourceProject       string
	version             string
	envActualName       string
	vegActualName       string
	otherActualName     string
	humusActualName     string
	mineralActualName   string
	auditActualName     string
	metaActualName      string
	adminActualName     string
	treePlotActualName  string
	treePlotDescription string
	treesActualName     string
	treesDescription    string
	suSourceTables      []accessSourceSUEntry
	companionTables     []accessCompanionSourceTable
}

type accessStagedMetrics struct {
	envM           streamTableMetrics
	vegM           streamTableMetrics
	otherM         streamTableMetrics
	humusM         streamTableMetrics
	mineralM       streamTableMetrics
	auditM         streamTableMetrics
	metaM          streamTableMetrics
	adminM         streamTableMetrics
	treePlotM      streamTableMetrics
	treesM         streamTableMetrics
	importedSUs    []string
	totalMalformed int
	totalOrphan    int
}

func (m *accessStagedMetrics) accumulate(t streamTableMetrics) {
	m.totalMalformed += t.malformedRows
	m.totalOrphan += t.orphanRows
}

type accessTableDDLStmt struct {
	targetTable string
	sql         string
}

type accessPlannedProjectDDL struct {
	tableStmts      []accessTableDDLStmt
	deferredIndexes []string
}

func ImportAccessProject(s *vprocore.ContextService, ctx context.Context, contextID string, request AccessProjectImportRequest) (_ AccessProjectImportResult, resultErr error) {
	targetProject, resolvedDest, parentInfo, resolvedSource, sourceDigestBefore, ddlPlan, err := prepareAccessImportEndpoints(s, ctx, contextID, request)
	if err != nil {
		return AccessProjectImportResult{}, err
	}

	db, inv, err := inspectAccessSourceInventory(resolvedSource, request.SourceProject)
	if err != nil {
		return AccessProjectImportResult{}, err
	}

	tmpFile, err := os.CreateTemp(filepath.Dir(resolvedDest), ".vpro-access-import-*.db")
	if err != nil {
		return AccessProjectImportResult{}, err
	}
	tmpPath := tmpFile.Name()
	published := false
	defer func() {
		if !published {
			_ = sqlutil.RemoveSQLiteWithSidecars(tmpPath)
		}
	}()
	if err := tmpFile.Chmod(0600); err != nil {
		tmpFile.Close()
		return AccessProjectImportResult{}, err
	}
	if err := tmpFile.Close(); err != nil {
		return AccessProjectImportResult{}, err
	}

	staged, err := stageAccessTablesIntoTempSQLite(ctx, db, tmpPath, targetProject, ddlPlan, inv)
	if err != nil {
		return AccessProjectImportResult{}, err
	}

	destDigestHex, err := verifyAndPublishStagedAccessDB(
		ctx, tmpPath, resolvedDest, parentInfo, resolvedSource, sourceDigestBefore, targetProject, &published,
	)
	if err != nil {
		return AccessProjectImportResult{}, err
	}

	return finalizeAccessImportResult(s, ctx, contextID, request, inv, staged, resolvedSource, targetProject, resolvedDest, destDigestHex)
}

func prepareAccessImportEndpoints(
	s *vprocore.ContextService,
	ctx context.Context,
	contextID string,
	request AccessProjectImportRequest,
) (string, string, os.FileInfo, string, string, accessPlannedProjectDDL, error) {
	targetProject := strings.TrimSpace(request.TargetProject)
	if !vprocore.ProjectNamePattern.MatchString(targetProject) || strings.EqualFold(targetProject, "None") ||
		strings.EqualFold(targetProject, "Sample") || strings.EqualFold(targetProject, "Master") {
		return "", "", nil, "", "", accessPlannedProjectDDL{}, errors.New("target project name must start with a letter, use only letters/digits/underscore (max 31 chars), and not be None, Sample, or Master")
	}
	destPath := strings.TrimSpace(request.DestinationPath)
	if destPath != "" && !strings.EqualFold(filepath.Ext(destPath), ".db") {
		destPath += ".db"
	}
	resolvedDest, parentInfo, err := vprocore.FreshSQLiteDestination(destPath, "Project")
	if err != nil {
		return "", "", nil, "", "", accessPlannedProjectDDL{}, err
	}
	resolvedSource, sourceDigestBefore, err := resolveAccessSourcePath(request.SourcePath)
	if err != nil {
		return "", "", nil, "", "", accessPlannedProjectDDL{}, err
	}
	review, err := s.ReadNewProjectTemplates(ctx, contextID)
	if err != nil {
		return "", "", nil, "", "", accessPlannedProjectDDL{}, err
	}
	rawPlan, err := vprocore.PlanNewProjectDDL(ctx, targetProject, review)
	if err != nil {
		return "", "", nil, "", "", accessPlannedProjectDDL{}, err
	}
	var ddlPlan accessPlannedProjectDDL
	for _, tblPlan := range rawPlan.Tables {
		for _, mapping := range tblPlan.Schema {
			if mapping.SQL == nil {
				continue
			}
			stmtText := strings.TrimSpace(*mapping.SQL)
			upper := strings.ToUpper(stmtText)
			if strings.HasPrefix(upper, "CREATE INDEX") || strings.HasPrefix(upper, "CREATE UNIQUE INDEX") {
				ddlPlan.deferredIndexes = append(ddlPlan.deferredIndexes, stmtText)
			} else {
				ddlPlan.tableStmts = append(ddlPlan.tableStmts, accessTableDDLStmt{targetTable: tblPlan.TargetTable, sql: stmtText})
			}
		}
	}
	return targetProject, resolvedDest, parentInfo, resolvedSource, sourceDigestBefore, ddlPlan, nil
}

func inspectAccessSourceInventory(resolvedSource, rawSourceProject string) (*accessreader.DB, accessSourceInventory, error) {
	var inv accessSourceInventory
	db, err := accessreader.Open(resolvedSource)
	if err != nil {
		return nil, inv, err
	}
	tables, err := db.Tables()
	if err != nil {
		return nil, inv, err
	}
	byLower := make(map[string]accessreader.Table, len(tables))
	for _, tbl := range tables {
		if !tbl.Linked {
			byLower[strings.ToLower(tbl.Name)] = tbl
		}
	}
	inv.sourceProject = strings.TrimSpace(rawSourceProject)
	envTbl, ok := byLower[strings.ToLower(inv.sourceProject+"_Env")]
	if !ok {
		return nil, inv, fmt.Errorf("source project %q (_Env table) was not found in %s", inv.sourceProject, filepath.Base(resolvedSource))
	}
	inv.version = strings.TrimSpace(envTbl.Description)
	if inv.version != "VP08" && inv.version != "VP07" && inv.version != "VP06" && inv.version != "VP05" {
		return nil, inv, fmt.Errorf("source project %s has unsupported version %q (supported: VP05, VP06, VP07, VP08)", inv.sourceProject, inv.version)
	}
	if err := resolveRequiredAccessTableNames(byLower, &inv); err != nil {
		return nil, inv, err
	}
	resolveOptionalAccessMensurationTables(db, byLower, &inv)
	inv.suSourceTables, inv.companionTables = discoverAccessCompanions(db, tables)
	return db, inv, nil
}

func resolveOptionalAccessMensurationTables(db *accessreader.DB, byLower map[string]accessreader.Table, inv *accessSourceInventory) {
	if tpTbl, ok := byLower[strings.ToLower(inv.sourceProject+"_"+vprocore.MensurationTreePlotSuffix)]; ok {
		if r, err := db.Scan(tpTbl.Name); err == nil {
			valid := hasAllAccessColumnsCI(r.Columns, "PlotNumber", "SubPlot", "MeasurementID")
			_ = r.Close()
			if valid {
				inv.treePlotActualName = tpTbl.Name
				inv.treePlotDescription = strings.TrimSpace(tpTbl.Description)
			}
		}
	}
	if tTbl, ok := byLower[strings.ToLower(inv.sourceProject+"_"+vprocore.MensurationTreesSuffix)]; ok {
		if r, err := db.Scan(tTbl.Name); err == nil {
			valid := hasAllAccessColumnsCI(r.Columns, "PlotNumber")
			_ = r.Close()
			if valid {
				inv.treesActualName = tTbl.Name
				inv.treesDescription = strings.TrimSpace(tTbl.Description)
			}
		}
	}
}

func resolveRequiredAccessTableNames(byLower map[string]accessreader.Table, inv *accessSourceInventory) error {
	requireTbl := func(suffix string) (string, error) {
		tbl, exists := byLower[strings.ToLower(inv.sourceProject+"_"+suffix)]
		if !exists {
			return "", fmt.Errorf("missing required table %s_%s", inv.sourceProject, suffix)
		}
		return tbl.Name, nil
	}
	var err error
	for _, pair := range []struct {
		suffix string
		dst    *string
	}{
		{"Env", &inv.envActualName},
		{"Veg", &inv.vegActualName},
		{"Other", &inv.otherActualName},
		{"Humus", &inv.humusActualName},
		{"Mineral", &inv.mineralActualName},
		{"Audit", &inv.auditActualName},
	} {
		if *pair.dst, err = requireTbl(pair.suffix); err != nil {
			return err
		}
	}
	if inv.version == "VP08" {
		if inv.metaActualName, err = requireTbl("Metadata"); err != nil {
			return err
		}
		if inv.adminActualName, err = requireTbl("Admin"); err != nil {
			return err
		}
	} else if inv.version == "VP07" {
		if _, exists := byLower[strings.ToLower(inv.sourceProject+"_Metadata")]; !exists {
			return fmt.Errorf("VP07 import requires table %s_Metadata", inv.sourceProject)
		}
	}
	return nil
}

func discoverAccessCompanions(db *accessreader.DB, tables []accessreader.Table) ([]accessSourceSUEntry, []accessCompanionSourceTable) {
	var suTables []accessSourceSUEntry
	var companions []accessCompanionSourceTable
	for _, tbl := range tables {
		if tbl.Linked || strings.HasPrefix(strings.ToUpper(tbl.Name), "USYS") {
			continue
		}
		upperName := strings.ToUpper(tbl.Name)
		switch {
		case len(tbl.Name) > 3 && strings.HasSuffix(upperName, "_SU"):
			if su, ok := inspectAccessSUTable(db, tbl); ok {
				suTables = append(suTables, su)
			}
		case len(tbl.Name) > len("_Hierarchy") && strings.HasSuffix(upperName, "_HIERARCHY"):
			if comp, ok := inspectAccessHierarchyTable(db, tbl); ok {
				companions = append(companions, comp)
			}
		case len(tbl.Name) > len("_Lump") && strings.HasSuffix(upperName, "_LUMP"):
			if comp, ok := inspectAccessColumnCompanion(db, tbl, "Lump", "_Lump", "VP05", "LumpCode", "SppCode"); ok {
				companions = append(companions, comp)
			}
		case len(tbl.Name) > len("_Profile") && strings.HasSuffix(upperName, "_PROFILE"):
			if comp, ok := inspectAccessColumnCompanion(db, tbl, "Profile", "_Profile", "VP05-2", vprocore.PlotProfileColumns...); ok {
				companions = append(companions, comp)
			}
		}
	}
	return suTables, companions
}

func hasAllAccessColumnsCI(cols []accessreader.Column, required ...string) bool {
	colMap := make(map[string]string, len(cols))
	for _, c := range cols {
		colMap[strings.ToLower(c.Name)] = c.Type
	}
	for _, req := range required {
		if _, ok := colMap[strings.ToLower(req)]; !ok {
			return false
		}
	}
	return true
}

func defaultDescription(raw, fallback string) string {
	if trimmed := strings.TrimSpace(raw); trimmed != "" {
		return trimmed
	}
	return fallback
}

func inspectAccessSUTable(db *accessreader.DB, tbl accessreader.Table) (accessSourceSUEntry, bool) {
	suPrefix := tbl.Name[:len(tbl.Name)-3]
	if !vprocore.ProjectNamePattern.MatchString(suPrefix) {
		return accessSourceSUEntry{}, false
	}
	r, err := db.Scan(tbl.Name)
	if err != nil {
		return accessSourceSUEntry{}, false
	}
	ok := hasAllAccessColumnsCI(r.Columns, "PlotNumber", "SiteUnit")
	_ = r.Close()
	if !ok {
		return accessSourceSUEntry{}, false
	}
	return accessSourceSUEntry{
		prefix:      suPrefix,
		table:       tbl.Name,
		description: defaultDescription(tbl.Description, "VP04"),
	}, true
}

func inspectAccessHierarchyTable(db *accessreader.DB, tbl accessreader.Table) (accessCompanionSourceTable, bool) {
	prefix := tbl.Name[:len(tbl.Name)-len("_Hierarchy")]
	if !vprocore.ProjectNamePattern.MatchString(prefix) {
		return accessCompanionSourceTable{}, false
	}
	r, err := db.Scan(tbl.Name)
	if err != nil {
		return accessCompanionSourceTable{}, false
	}
	colTypes := map[string]string{}
	for _, c := range r.Columns {
		colTypes[strings.ToLower(c.Name)] = c.Type
	}
	_ = r.Close()
	if colTypes["id"] != "integer" || colTypes["name"] != "text" || colTypes["parent"] != "integer" || colTypes["level"] != "integer" {
		return accessCompanionSourceTable{}, false
	}
	return accessCompanionSourceTable{
		kind:        "Hierarchy",
		prefix:      prefix,
		sourceTable: tbl.Name,
		description: defaultDescription(tbl.Description, "VP04"),
	}, true
}

func inspectAccessColumnCompanion(
	db *accessreader.DB,
	tbl accessreader.Table,
	kind, suffix, defaultDesc string,
	requiredCols ...string,
) (accessCompanionSourceTable, bool) {
	prefix := tbl.Name[:len(tbl.Name)-len(suffix)]
	if !vprocore.ProjectNamePattern.MatchString(prefix) {
		return accessCompanionSourceTable{}, false
	}
	r, err := db.Scan(tbl.Name)
	if err != nil {
		return accessCompanionSourceTable{}, false
	}
	ok := hasAllAccessColumnsCI(r.Columns, requiredCols...)
	_ = r.Close()
	if !ok {
		return accessCompanionSourceTable{}, false
	}
	return accessCompanionSourceTable{
		kind:        kind,
		prefix:      prefix,
		sourceTable: tbl.Name,
		description: defaultDescription(tbl.Description, defaultDesc),
	}, true
}
