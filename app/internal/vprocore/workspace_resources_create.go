package vprocore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/boostao/vpro/app/internal/sqlutil"
)

func validateNewWorkspaceResourceName(kind, raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if !utf8.ValidString(name) || !ProjectNamePattern.MatchString(name) {
		return "", fmt.Errorf("%s name %q must start with a letter and use only letters, digits, or underscores (max 31 characters)", kind, raw)
	}
	if strings.EqualFold(name, "None") || strings.EqualFold(name, "Sample") || strings.EqualFold(name, "USysSuTableDynamic") {
		return "", fmt.Errorf("%s name %q is reserved and cannot be created", kind, name)
	}
	if kind == WorkspaceResourceProject && strings.Contains(strings.ToLower(name), "master") {
		return "", fmt.Errorf("project name %q cannot contain the reserved word \"master\"", name)
	}
	return name, nil
}

func resolveCreateDestinationMode(kind, mode, filePath string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(mode))
	hasPath := strings.TrimSpace(filePath) != ""
	if m == "" {
		if !hasPath {
			return "managed_new_file", nil
		}
		if info, err := os.Stat(filePath); err == nil && info.Mode().IsRegular() {
			return "existing_db", nil
		}
		return "custom_new_file", nil
	}
	switch m {
	case "managed_new_file", "new_file":
		if hasPath {
			return "custom_new_file", nil
		}
		return "managed_new_file", nil
	case "custom_new_file":
		if !hasPath {
			return "", errors.New("custom_new_file destination mode requires a filePath")
		}
		return "custom_new_file", nil
	case "existing_db":
		if !hasPath {
			return "", errors.New("existing_db destination mode requires a filePath")
		}
		return "existing_db", nil
	case "active_project", "project":
		if kind == WorkspaceResourceProject {
			return "", errors.New("active_project destination mode applies to SUs and hierarchies; use managed_new_file, custom_new_file, or existing_db for projects")
		}
		return "active_project", nil
	default:
		return "", fmt.Errorf("unsupported destinationMode %q", mode)
	}
}

// CreateWorkspaceResource creates a new standalone Project / SU / Hierarchy .db file,
// adds a new table inside an existing multi-SU/multi-hierarchy SQLite database, or creates
// an SU/Hierarchy table inside the currently active project database.
func (s *ContextService) CreateWorkspaceResource(ctx context.Context, contextID string, req CreateWorkspaceResourceRequest) (CreateWorkspaceResourceResult, error) {
	kind, err := normalizeWorkspaceResourceKind(req.Kind)
	if err != nil {
		return CreateWorkspaceResourceResult{}, err
	}
	name, err := validateNewWorkspaceResourceName(kind, req.Name)
	if err != nil {
		return CreateWorkspaceResourceResult{}, err
	}
	mode, err := resolveCreateDestinationMode(kind, req.DestinationMode, req.FilePath)
	if err != nil {
		return CreateWorkspaceResourceResult{}, err
	}
	if err := sqlutil.ValidateUTF16Bound("ProjectTitle", req.ProjectTitle, 255); err != nil {
		return CreateWorkspaceResourceResult{}, err
	}

	var (
		root   string
		prefs  *DesktopConfig
		curSel DesktopSelection
	)
	if _, err := WithContextPlotRequest(ctx, s, contextID, func(plots *PlotService) (struct{}, error) {
		if plots.Projects.Sqlite.ReadOnly {
			return struct{}{}, ErrReadOnlyContext
		}
		if err := plots.CheckEditLock(); err != nil {
			return struct{}{}, err
		}
		if kind == WorkspaceResourceProject {
			if err := plots.CheckEditLockForProject(name); err != nil {
				return struct{}{}, err
			}
		}
		root = plots.Projects.Root
		prefs = plots.Projects.Preferences
		curSel = plots.Projects.Sqlite.Selection
		return struct{}{}, nil
	}); err != nil {
		return CreateWorkspaceResourceResult{}, err
	}

	var (
		destPath  string
		tableName string
		rowCount  int
	)

	switch kind {
	case WorkspaceResourceProject:
		tableName = name + "_Env"
		review, err := s.ReadNewProjectTemplates(ctx, contextID)
		if err != nil {
			return CreateWorkspaceResourceResult{}, err
		}
		ddlPlan, err := PlanNewProjectDDL(ctx, name, review)
		if err != nil {
			return CreateWorkspaceResourceResult{}, err
		}
		destPath, err = createProjectResource(ctx, root, mode, req.FilePath, name, req.ProjectTitle, ddlPlan)
		if err != nil {
			return CreateWorkspaceResourceResult{}, err
		}

	case WorkspaceResourceSU:
		tableName = name + "_SU"
		var seedRows [][2]string
		if req.PopulatePlots {
			seedRows, err = readActiveProjectSUSeedRows(ctx, s, contextID, req.SeedFromUserSU)
			if err != nil {
				return CreateWorkspaceResourceResult{}, err
			}
		}
		destPath, rowCount, err = createSUResource(ctx, root, curSel.ProjectPath, mode, req.FilePath, name, seedRows)
		if err != nil {
			return CreateWorkspaceResourceResult{}, err
		}

	case WorkspaceResourceHierarchy:
		tableName = name + "_Hierarchy"
		destPath, err = createHierarchyResource(ctx, root, curSel.ProjectPath, mode, req.FilePath, name)
		if err != nil {
			return CreateWorkspaceResourceResult{}, err
		}
	}

	// Register in config.yml if external or standalone SU so it stays visible across projects.
	storedAttached, storedDetached, err := readWorkspaceResourceLists(prefs)
	if err != nil {
		return CreateWorkspaceResourceResult{}, err
	}
	item := workspaceStoredResource{Kind: kind, Name: name, Path: destPath}
	storedDetached = removeWorkspaceResource(storedDetached, item)
	if !isManagedWorkspacePath(root, destPath) || (kind == WorkspaceResourceSU && !SameDesktopPath(destPath, curSel.ProjectPath)) {
		storedAttached = upsertWorkspaceResource(storedAttached, item)
	}
	if err := saveWorkspaceResourceLists(prefs, storedAttached, storedDetached); err != nil {
		return CreateWorkspaceResourceResult{}, err
	}

	activated := false
	var state ProjectState
	if req.Activate {
		next := ContextSelection{
			Project:       curSel.Project,
			ProjectPath:   curSel.ProjectPath,
			SU:            curSel.SU,
			SUPath:        curSel.SUPath,
			Hierarchy:     curSel.Hierarchy,
			HierarchyPath: curSel.HierarchyPath,
		}
		switch kind {
		case WorkspaceResourceProject:
			next.Project = name
			next.ProjectPath = destPath
			next.SU = "None"
			next.SUPath = ""
		case WorkspaceResourceSU:
			next.SU = name
			next.SUPath = destPath
		case WorkspaceResourceHierarchy:
			next.Hierarchy = name
			next.HierarchyPath = destPath
		}
		state, err = s.SwitchContext(contextID, next)
		if err != nil {
			return CreateWorkspaceResourceResult{}, err
		}
		activated = true
	} else {
		state, err = s.Projects.GetState(ctx)
		if err != nil {
			return CreateWorkspaceResourceResult{}, err
		}
	}

	return CreateWorkspaceResourceResult{
		Kind:      kind,
		Name:      name,
		TableName: tableName,
		Path:      destPath,
		RowCount:  rowCount,
		Activated: activated,
		State:     state,
	}, nil
}

func ensureDBExtension(path string) string {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return ""
	}
	if !strings.EqualFold(filepath.Ext(trimmed), ".db") {
		return trimmed + ".db"
	}
	return trimmed
}

func writeNewSQLiteFileAtomically(ctx context.Context, destPath, label string, populate func(tx *sql.Tx) error) (string, error) {
	resolvedDest, _, err := FreshSQLiteDestination(destPath, label)
	if err != nil {
		return "", err
	}
	tmpFile, err := os.CreateTemp(filepath.Dir(resolvedDest), ".vpro-create-*.db")
	if err != nil {
		return "", err
	}
	tmpPath := tmpFile.Name()
	published := false
	defer func() {
		if !published {
			_ = sqlutil.RemoveSQLiteWithSidecars(tmpPath)
		}
	}()
	if err := tmpFile.Chmod(0o600); err != nil {
		_ = tmpFile.Close()
		return "", err
	}
	if err := tmpFile.Close(); err != nil {
		return "", err
	}
	db, err := sqlutil.OpenStagedSQLite(tmpPath, sqlutil.StagedSQLiteOptions{ImmediateTxLock: true})
	if err != nil {
		return "", err
	}
	tx, err := sqlutil.BeginStagedTx(ctx, db)
	if err != nil {
		_ = db.Close()
		return "", err
	}
	if err := populate(tx); err != nil {
		_ = tx.Rollback()
		_ = db.Close()
		return "", err
	}
	if err := tx.Commit(); err != nil {
		_ = db.Close()
		return "", err
	}
	if err := db.Close(); err != nil {
		return "", err
	}
	if err := sqlutil.LinkOrCreateExclusive(tmpPath, resolvedDest); err != nil {
		return "", fmt.Errorf("publish %s database %q: %w", label, resolvedDest, err)
	}
	published = true
	_ = sqlutil.RemoveSQLiteWithSidecars(tmpPath)
	if err := InitializeSQLiteWAL(ctx, resolvedDest); err != nil {
		return "", err
	}
	return resolvedDest, nil
}

func execInExistingSQLiteTx(ctx context.Context, path string, mutate func(tx *sql.Tx) error) (string, error) {
	resolved, err := ExistingDatabasePath(path)
	if err != nil {
		return "", err
	}
	db, err := sqlutil.OpenImmediateWriteSQLite(resolved)
	if err != nil {
		return "", err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	if err := mutate(tx); err != nil {
		_ = tx.Rollback()
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return resolved, nil
}

func createProjectResource(ctx context.Context, root, mode, filePath, projectName, projectTitle string, ddlPlan *newProjectDDLPlan) (string, error) {
	populate := func(tx *sql.Tx) error {
		for _, tblPlan := range ddlPlan.Tables {
			var collision int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE name = ? COLLATE NOCASE`, tblPlan.TargetTable).Scan(&collision); err != nil {
				return err
			}
			if collision != 0 {
				return fmt.Errorf("table %s already exists in target database", tblPlan.TargetTable)
			}
			for _, mapping := range tblPlan.Schema {
				if mapping.SQL != nil {
					if _, err := tx.ExecContext(ctx, *mapping.SQL); err != nil {
						return fmt.Errorf("create %s: %w", tblPlan.TargetTable, err)
					}
				}
			}
		}
		if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS "_table_metadata" ("table_name" TEXT PRIMARY KEY, "description" TEXT)`); err != nil {
			return err
		}
		for _, suffix := range CoreTables {
			if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO "_table_metadata" ("table_name", "description") VALUES (?, 'VP08')`, projectName+"_"+suffix); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS "__VPRO_ChildIdentity" ("TableName" TEXT PRIMARY KEY, "LastID" INTEGER NOT NULL)`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO "__VPRO_ChildIdentity" ("TableName", "LastID") VALUES (?, 1) ON CONFLICT("TableName") DO UPDATE SET "LastID" = MAX("LastID", 1)`, projectName+"_Metadata"); err != nil {
			return err
		}
		projectID := sqlutil.TruncateUTF16(projectName, 20)
		now := time.Now().Format("2006-01-02 15:04:05")
		metaTable := QuoteHeaderIdentifier(projectName + "_Metadata")
		if strings.TrimSpace(projectTitle) != "" {
			if _, err := tx.ExecContext(ctx, `INSERT INTO `+metaTable+` ("ID", "ProjectID", "ProjectTitle", "DateLastEdited") VALUES (1, ?, ?, ?)`, projectID, strings.TrimSpace(projectTitle), now); err != nil {
				return err
			}
		} else {
			if _, err := tx.ExecContext(ctx, `INSERT INTO `+metaTable+` ("ID", "ProjectID", "DateLastEdited") VALUES (1, ?, ?)`, projectID, now); err != nil {
				return err
			}
		}
		return nil
	}

	switch mode {
	case "managed_new_file":
		return writeNewSQLiteFileAtomically(ctx, filepath.Join(root, "projects", projectName+".db"), "Project", populate)
	case "custom_new_file":
		return writeNewSQLiteFileAtomically(ctx, ensureDBExtension(filePath), "Project", populate)
	case "existing_db":
		return execInExistingSQLiteTx(ctx, filePath, populate)
	default:
		return "", fmt.Errorf("unsupported project creation mode %q", mode)
	}
}

func readActiveProjectSUSeedRows(ctx context.Context, s *ContextService, contextID string, seedFromUserSU bool) ([][2]string, error) {
	return WithContextPlotRequest(ctx, s, contextID, func(plots *PlotService) ([][2]string, error) {
		owner := plots.Projects.Sqlite
		unlock, err := owner.AcquireMutex(ctx)
		if err != nil {
			return nil, err
		}
		defer unlock()
		tx, err := owner.BeginReadSnapshot(ctx)
		if err != nil {
			return nil, err
		}
		defer tx.Rollback()

		envTable := QuoteHeaderIdentifier(owner.Selection.Project + "_Env")
		adminTable := QuoteHeaderIdentifier(owner.Selection.Project + "_Admin")
		var query string
		if seedFromUserSU {
			query = `SELECT e.PlotNumber, COALESCE(NULLIF(TRIM(a.UserSiteUnit), ''), NULLIF(TRIM(e.SiteSeries), ''), '') ` +
				`FROM "project".` + envTable + ` e ` +
				`LEFT JOIN "project".` + adminTable + ` a ON typeof(a.Plot)='text' AND typeof(e.PlotNumber)='text' AND CAST(a.Plot AS BLOB)=CAST(e.PlotNumber AS BLOB) ` +
				`WHERE typeof(e.PlotNumber)='text' AND TRIM(e.PlotNumber) <> '' ORDER BY e.PlotNumber`
		} else {
			query = `SELECT PlotNumber, '' FROM "project".` + envTable + ` WHERE typeof(PlotNumber)='text' AND TRIM(PlotNumber) <> '' ORDER BY PlotNumber`
		}
		rows, err := tx.QueryContext(ctx, query)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := make([][2]string, 0)
		seen := map[string]bool{}
		for rows.Next() {
			var plot, unit string
			if err := rows.Scan(&plot, &unit); err != nil {
				return nil, err
			}
			if seen[plot] {
				continue
			}
			seen[plot] = true
			out = append(out, [2]string{plot, unit})
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return out, tx.Commit()
	})
}

func createSUResource(ctx context.Context, root, activeProjectPath, mode, filePath, suName string, seedRows [][2]string) (string, int, error) {
	tableName := suName + "_SU"
	inserted := 0
	populate := func(tx *sql.Tx) error {
		var collision int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE name = ? COLLATE NOCASE`, tableName).Scan(&collision); err != nil {
			return err
		}
		if collision != 0 {
			return fmt.Errorf("SU table %s already exists in target database", tableName)
		}
		qTable := QuoteHeaderIdentifier(tableName)
		qUniq := QuoteHeaderIdentifier("uidx_" + tableName + "_PlotNumber")
		qIdx := QuoteHeaderIdentifier("idx_" + tableName + "_SiteUnit")
		if _, err := tx.ExecContext(ctx, `CREATE TABLE `+qTable+` ("PlotNumber" VARCHAR, "SiteUnit" VARCHAR)`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `CREATE UNIQUE INDEX `+qUniq+` ON `+qTable+` ("PlotNumber")`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `CREATE INDEX `+qIdx+` ON `+qTable+` ("SiteUnit")`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS "_table_metadata" ("table_name" TEXT PRIMARY KEY, "description" TEXT)`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO "_table_metadata" ("table_name", "description") VALUES (?, 'VP04')`, tableName); err != nil {
			return err
		}
		for _, pair := range seedRows {
			var suVal any
			if strings.TrimSpace(pair[1]) != "" {
				suVal = pair[1]
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO `+qTable+` ("PlotNumber", "SiteUnit") VALUES (?, ?)`, pair[0], suVal); err != nil {
				return err
			}
			inserted++
		}
		return nil
	}

	var dest string
	var err error
	switch mode {
	case "managed_new_file":
		dest, err = writeNewSQLiteFileAtomically(ctx, filepath.Join(root, "projects", suName+"_SU.db"), "Site Unit", populate)
	case "custom_new_file":
		dest, err = writeNewSQLiteFileAtomically(ctx, ensureDBExtension(filePath), "Site Unit", populate)
	case "existing_db":
		dest, err = execInExistingSQLiteTx(ctx, filePath, populate)
	case "active_project":
		dest, err = execInExistingSQLiteTx(ctx, activeProjectPath, populate)
	default:
		return "", 0, fmt.Errorf("unsupported SU creation mode %q", mode)
	}
	return dest, inserted, err
}

func createHierarchyResource(ctx context.Context, root, activeProjectPath, mode, filePath, hierName string) (string, error) {
	tableName := hierName + "_Hierarchy"
	populate := func(tx *sql.Tx) error {
		var collision int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE name = ? COLLATE NOCASE`, tableName).Scan(&collision); err != nil {
			return err
		}
		if collision != 0 {
			return fmt.Errorf("hierarchy table %s already exists in target database", tableName)
		}
		qTable := QuoteHeaderIdentifier(tableName)
		if _, err := tx.ExecContext(ctx, `CREATE TABLE `+qTable+` (
			"ID" INTEGER PRIMARY KEY,
			"Name" VARCHAR NOT NULL,
			"Parent" INTEGER,
			"Level" SMALLINT,
			"Tag" VARCHAR,
			"MyOrder" VARCHAR,
			"ChildID" SMALLINT,
			"StartChild" SMALLINT,
			"LastChild" SMALLINT,
			"Flag" BOOLEAN
		)`); err != nil {
			return err
		}
		for _, idx := range []struct {
			unique bool
			name   string
			col    string
		}{
			{true, "uidx_" + tableName + "_Name", "Name"},
			{false, "idx_" + tableName + "_Parent", "Parent"},
			{false, "idx_" + tableName + "_Level", "Level"},
			{false, "idx_" + tableName + "_ChildID", "ChildID"},
		} {
			kw := "CREATE INDEX "
			if idx.unique {
				kw = "CREATE UNIQUE INDEX "
			}
			if _, err := tx.ExecContext(ctx, kw+QuoteHeaderIdentifier(idx.name)+" ON "+qTable+" ("+QuoteHeaderIdentifier(idx.col)+")"); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS "_table_metadata" ("table_name" TEXT PRIMARY KEY, "description" TEXT)`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO "_table_metadata" ("table_name", "description") VALUES (?, 'VP04')`, tableName); err != nil {
			return err
		}
		return nil
	}

	switch mode {
	case "managed_new_file":
		return writeNewSQLiteFileAtomically(ctx, filepath.Join(root, "projects", hierName+"_Hierarchy.db"), "Hierarchy", populate)
	case "custom_new_file":
		return writeNewSQLiteFileAtomically(ctx, ensureDBExtension(filePath), "Hierarchy", populate)
	case "existing_db":
		return execInExistingSQLiteTx(ctx, filePath, populate)
	case "active_project":
		return execInExistingSQLiteTx(ctx, activeProjectPath, populate)
	default:
		return "", fmt.Errorf("unsupported hierarchy creation mode %q", mode)
	}
}
