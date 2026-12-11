package vprocore

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/boostao/vpro/app/internal/sqlutil"
)

func (service *ProjectService) ProjectFile(project ProjectInfo) string {
	if project.Path != "" {
		return project.Path
	}
	return filepath.Join(service.Root, "projects", project.File)
}

func reanchorPortableManagedPath(rawPath, currentRoot string, subdirs ...string) (string, bool) {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return "", false
	}
	if filepath.IsAbs(trimmed) {
		if info, err := os.Stat(trimmed); err == nil && info.Mode().IsRegular() {
			return trimmed, false
		}
	}
	slashed := strings.ReplaceAll(trimmed, `\`, `/`)
	for _, subdir := range subdirs {
		marker := "/" + subdir + "/"
		idx := strings.LastIndex(slashed, marker)
		if idx < 0 {
			continue
		}
		tail := slashed[idx+len(marker):]
		if tail == "" || strings.Contains(tail, "/") || tail == "." || tail == ".." || !strings.EqualFold(filepath.Ext(tail), ".db") {
			continue
		}
		candidate := filepath.Join(currentRoot, subdir, tail)
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			return candidate, true
		}
	}
	return rawPath, false
}

func NewSQLiteProjectService(root, config string, preferences *DesktopConfig) (_ *ProjectService, resultErr error) {
	if preferences == nil {
		return nil, errors.New("SQLite application context requires shared YAML preferences")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(root, "projects"), 0700); err != nil {
		return nil, err
	}
	if err := installSample(filepath.Join(root, "projects", "Sample.db")); err != nil {
		return nil, err
	}
	support, err := InstallDatabaseFamily(root)
	if err != nil {
		return nil, err
	}
	values, err := preferences.Snapshot()
	if err != nil {
		return nil, err
	}
	reanchoredSupport := false
	reanchoredSupportMap := map[string]any{}
	if raw, present := values["Desktop"].(map[string]any)["DatabasePaths"]; present {
		paths, ok := raw.(map[string]any)
		if !ok {
			return nil, errors.New("Desktop.DatabasePaths must be a mapping of support role to explicit absolute file path")
		}
		for role, value := range paths {
			path, valid := value.(string)
			if _, known := support[role]; !known || !valid {
				return nil, fmt.Errorf("Desktop.DatabasePaths.%s must name a known support role and absolute file path", role)
			}
			if anchored, ok := reanchorPortableManagedPath(path, root, "database-family"); ok {
				path = anchored
				reanchoredSupport = true
			} else if !filepath.IsAbs(path) {
				return nil, fmt.Errorf("Desktop.DatabasePaths.%s must name a known support role and absolute file path", role)
			}
			support[role] = path
			reanchoredSupportMap[role] = path
		}
	}
	service := &ProjectService{Root: root, Config: config, Preferences: preferences, SupportPaths: support}
	selection, err := preferences.Selection()
	if err != nil {
		return nil, err
	}
	if anchored, ok := reanchorPortableManagedPath(selection.ProjectPath, root, "projects"); ok {
		selection.ProjectPath = anchored
	}
	if selection.SU != "None" {
		if anchored, ok := reanchorPortableManagedPath(selection.SUPath, root, "projects"); ok {
			selection.SUPath = anchored
		}
	}
	if selection.Hierarchy != "None" {
		if anchored, ok := reanchorPortableManagedPath(selection.HierarchyPath, root, "projects"); ok {
			selection.HierarchyPath = anchored
		}
	}
	if selection.ProjectPath == "" {
		projects, _, err := service.discover()
		if err != nil {
			return nil, err
		}
		selected := CompatibleProject(projects, selection.Project)
		if selected.Name == "" {
			return nil, fmt.Errorf("configured project %q is unavailable; YAML selection was retained", selection.Project)
		}
		selection.ProjectPath = service.ProjectFile(selected)
	}
	if selection.SU != "None" && selection.SUPath == "" {
		selection.SUPath = selection.ProjectPath
	}
	if selection.Hierarchy != "None" && selection.HierarchyPath == "" {
		hierarchies, err := discoverHierarchies(filepath.Join(root, "projects"))
		if err != nil {
			return nil, err
		}
		for _, hierarchy := range hierarchies {
			if hierarchy.Name == selection.Hierarchy && hierarchy.Compatible {
				if selection.HierarchyPath != "" {
					return nil, errors.New("configured hierarchy name is ambiguous; YAML was retained")
				}
				selection.HierarchyPath = filepath.Join(root, "projects", hierarchy.File)
			}
		}
	}
	profile, err := preferences.PlotProfileSelection()
	if err != nil {
		return nil, err
	}
	if profile != nil && profile.Name != "None" {
		if anchored, ok := reanchorPortableManagedPath(profile.Path, root, "projects", "database-family"); ok {
			profile.Path = anchored
		}
	}
	candidate, err := NewSQLiteContext(context.Background(), selection, support, profile)
	if err != nil {
		return nil, fmt.Errorf("configured context could not be opened; YAML was retained: %w", err)
	}
	defer func() {
		if resultErr != nil {
			resultErr = errors.Join(resultErr, candidate.Close())
		}
	}()
	service.Sqlite = candidate
	if _, err := service.sqliteStateLocked(); err != nil {
		return nil, err
	}
	id, err := NewContextIdentity()
	if err != nil {
		return nil, err
	}
	if reanchoredSupport {
		if err := preferences.Update("Desktop", map[string]any{"DatabasePaths": reanchoredSupportMap}); err != nil {
			return nil, err
		}
	}
	if err := service.persistSQLiteContext(candidate); err != nil {
		return nil, err
	}
	service.PublishSQLiteSelection(candidate, id)
	if userName, err := preferences.UserName(); err == nil {
		_ = candidate.StartUserLogSession(context.Background(), userName)
	}
	return service, nil
}

func NewContextIdentity() (string, error) {
	var entropy [16]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		return "", fmt.Errorf("initialize project context identity: %w", err)
	}
	return hex.EncodeToString(entropy[:]), nil
}

func (service *ProjectService) PublishSQLiteSelection(candidate *SqliteContext, id string) {
	old := service.Sqlite
	service.Sqlite, service.ContextID = candidate, id
	service.Active, service.ActiveSU = candidate.Selection.Project, candidate.Selection.SU
	service.activeHierarchy, service.hierarchyFile = candidate.Selection.Hierarchy, ""
	if candidate.Selection.Hierarchy != "None" {
		service.hierarchyFile = filepath.Base(candidate.Selection.HierarchyPath)
	}
	propagateEditLockBinding(service.Preferences, old, candidate)
}

// EnsureActiveProjectWAL initializes the active project database pool in SQLite WAL journal mode
// so newly materialized Sample.db and newly activated project databases operate in WAL immediately.
func (service *ProjectService) EnsureActiveProjectWAL(ctx context.Context) error {
	if service == nil {
		return errors.New("project service is unavailable")
	}
	if err := sqlutil.AcquireReadLease(ctx, &service.Mu); err != nil {
		return err
	}
	defer service.Mu.RUnlock()
	if service.Sqlite == nil {
		return errors.New("project context is closed")
	}
	_, err := service.Sqlite.ProjectDatabase(ctx)
	return err
}

func (service *ProjectService) switchSQLiteLocked(selection DesktopSelection) (ProjectState, error) {
	if service.Sqlite == nil {
		return ProjectState{}, errors.New("project context is closed")
	}
	return service.switchSQLiteProfileLocked(selection, service.Sqlite.Profile)
}

func (service *ProjectService) switchSQLiteProfileLocked(selection DesktopSelection, profile *PlotProfileSource) (ProjectState, error) {
	if service.Sqlite == nil || service.Sqlite.conn == nil {
		return ProjectState{}, errors.New("project context is closed")
	}
	candidate, err := NewSQLiteContext(context.Background(), selection, service.SupportPaths, profile)
	if err != nil {
		return ProjectState{}, err
	}
	id, err := NewContextIdentity()
	if err != nil {
		return ProjectState{}, errors.Join(err, candidate.Close())
	}
	old, oldID := service.Sqlite, service.ContextID
	service.Sqlite, service.ContextID = candidate, id
	state, err := service.sqliteStateLocked()
	service.Sqlite, service.ContextID = old, oldID
	if err != nil {
		return ProjectState{}, errors.Join(err, candidate.Close())
	}
	if err := service.persistSQLiteContext(candidate); err != nil {
		return ProjectState{}, errors.Join(err, candidate.Close())
	}
	old.TransferUserLogSession(candidate)
	service.PublishSQLiteSelection(candidate, id)
	if err := old.Close(); err != nil {
		log.Printf("Warning: new context committed, but previous owned SQLite context could not close: %v", err)
	}
	return state, nil
}

func (service *ProjectService) sqliteStateLocked() (ProjectState, error) {
	return service.SqliteStateContextLocked(context.Background())
}

func (service *ProjectService) SqliteStateContextLocked(ctx context.Context) (ProjectState, error) {
	if service.Sqlite.conn == nil {
		return ProjectState{}, errors.New("project context is closed")
	}
	selection := service.Sqlite.Selection
	projects, diagnostics, err := service.DiscoverContext(ctx)
	if err != nil {
		return ProjectState{}, err
	}
	for i := range projects {
		if err := ctx.Err(); err != nil {
			return ProjectState{}, err
		}
		projects[i].Path, err = ExistingDatabasePath(service.ProjectFile(projects[i]))
		if err != nil {
			return ProjectState{}, err
		}
	}
	found, err := InspectFileContext(ctx, selection.ProjectPath)
	if err != nil {
		return ProjectState{}, err
	}
	for _, project := range found {
		project.Path = selection.ProjectPath
		if !slices.ContainsFunc(projects, func(existing ProjectInfo) bool {
			return existing.Name == project.Name && SameDesktopPath(existing.Path, project.Path)
		}) {
			projects = append(projects, project)
		}
	}
	slices.SortFunc(projects, func(left, right ProjectInfo) int {
		if order := strings.Compare(left.Name, right.Name); order != 0 {
			return order
		}
		return strings.Compare(left.Path, right.Path)
	})
	sus, err := service.DiscoverSUsContext(ctx, ProjectInfo{Path: selection.ProjectPath})
	if err != nil {
		return ProjectState{}, err
	}
	for i := range sus {
		sus[i].Path = selection.ProjectPath
	}
	if selection.SU != "None" && !SameDesktopPath(selection.SUPath, selection.ProjectPath) {
		external, err := service.DiscoverSUsContext(ctx, ProjectInfo{Path: selection.SUPath})
		if err != nil {
			return ProjectState{}, err
		}
		for _, su := range external {
			su.Path = selection.SUPath
			if !slices.ContainsFunc(sus, func(existing SUInfo) bool {
				return existing.Name == su.Name && SameDesktopPath(existing.Path, su.Path)
			}) {
				sus = append(sus, su)
			}
		}
	}
	hierarchies, err := DiscoverHierarchiesContext(ctx, filepath.Join(service.Root, "projects"))
	if err != nil {
		return ProjectState{}, err
	}
	for i := range hierarchies {
		hierarchies[i].Path, err = ExistingDatabasePath(filepath.Join(service.Root, "projects", hierarchies[i].File))
		if err != nil {
			return ProjectState{}, err
		}
	}
	if selection.Hierarchy != "None" {
		db, err := sqlutil.OpenReadOnlyContext(ctx, selection.HierarchyPath)
		if err != nil {
			return ProjectState{}, err
		}
		external, inspectErr := inspectHierarchies(sqlutil.ContextPlotDB{DB: db, Ctx: ctx}, filepath.Base(selection.HierarchyPath))
		inspectErr = errors.Join(inspectErr, db.Close())
		if inspectErr != nil {
			return ProjectState{}, inspectErr
		}
		for _, hierarchy := range external {
			hierarchy.Path = selection.HierarchyPath
			if !slices.ContainsFunc(hierarchies, func(existing HierarchyInfo) bool {
				return existing.Name == hierarchy.Name && SameDesktopPath(existing.Path, hierarchy.Path)
			}) {
				hierarchies = append(hierarchies, hierarchy)
			}
		}
	}
	service.mergeWorkspaceResourcesLocked(ctx, selection, &projects, &sus, &hierarchies)
	hierarchyFile := ""
	if selection.Hierarchy != "None" {
		hierarchyFile = filepath.Base(selection.HierarchyPath)
	}
	if err := ctx.Err(); err != nil {
		return ProjectState{}, err
	}
	profile, err := service.Sqlite.ProfileInfo(ctx)
	if err != nil {
		return ProjectState{}, err
	}
	return ProjectState{ActiveProject: selection.Project, ActiveSU: selection.SU, ActiveHierarchy: selection.Hierarchy,
		HierarchyFile: hierarchyFile, Projects: projects, SUs: sus, Hierarchies: hierarchies,
		Diagnostics: diagnostics, ContextID: service.ContextID, ProjectPath: selection.ProjectPath,
		SUPath: selection.SUPath, HierarchyPath: selection.HierarchyPath, PlotProfile: profile}, nil
}

func sqliteScopedPlotFromClause(coordinator *SqliteContext) string {
	envRel := QuoteHeaderIdentifier("project") + "." + QuoteHeaderIdentifier(coordinator.Selection.Project+"_Env")
	adminRel := QuoteHeaderIdentifier("project") + "." + QuoteHeaderIdentifier(coordinator.Selection.Project+"_Admin")
	from := ` FROM ` + envRel + ` AS env WHERE typeof(env."PlotNumber") = 'text'` +
		` AND EXISTS(SELECT 1 FROM ` + adminRel + ` AS admin WHERE ` + ExactTextPlotJoin(`admin."Plot"`, `env."PlotNumber"`) + `)`
	if coordinator.Selection.SU != "None" {
		suRel := QuoteHeaderIdentifier("su") + "." + QuoteHeaderIdentifier(coordinator.Selection.SU+"_SU")
		from += ` AND EXISTS(SELECT 1 FROM ` + suRel + ` AS su WHERE ` + ExactTextPlotJoin(`su."PlotNumber"`, `env."PlotNumber"`) + `)`
	}
	return from
}

func (service *ProjectService) sqlitePlotsLocked(ctx context.Context, offset, limit int) (PlotPage, error) {
	coordinator := service.Sqlite
	if err := sqlutil.AcquireMutexLease(ctx, &coordinator.mu); err != nil {
		return PlotPage{}, err
	}
	defer coordinator.mu.Unlock()
	if coordinator.conn == nil {
		return PlotPage{}, errors.New("project context is closed")
	}
	from := sqliteScopedPlotFromClause(coordinator)
	page := PlotPage{Plots: []PlotSummary{}}
	if err := coordinator.conn.QueryRowContext(ctx, "SELECT COUNT(*)"+from).Scan(&page.Total); err != nil {
		return PlotPage{}, err
	}
	rows, err := coordinator.conn.QueryContext(ctx,
		"SELECT env.PlotNumber,env.FieldNumber,env.PlotRepresenting,env.Zone,env.SubZone,env.SiteSeries"+from+" ORDER BY env.PlotNumber LIMIT ? OFFSET ?",
		limit, offset)
	if err != nil {
		return PlotPage{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var plot PlotSummary
		if err := rows.Scan(&plot.PlotNumber, &plot.FieldNumber, &plot.PlotRepresenting, &plot.Zone, &plot.SubZone, &plot.SiteSeries); err != nil {
			return PlotPage{}, err
		}
		page.Plots = append(page.Plots, plot)
	}
	return page, rows.Err()
}

// ListPlotCatalog returns up to limit plot summaries for the active project/SU scope
// using a single lean index-friendly query (avoiding multi-RPC USysEnv DISTINCT scans).
// When total plots <= limit, it also avoids a second COUNT(*) scan completely.
func (service *ProjectService) ListPlotCatalog(ctx context.Context, limit int) (PlotPage, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return PlotPage{}, err
	}
	if limit <= 0 {
		limit = 2000
	}
	if limit > 100000 {
		return PlotPage{}, errors.New("plot catalog limit must not exceed 100000")
	}
	if err := sqlutil.AcquireReadLease(ctx, &service.Mu); err != nil {
		return PlotPage{}, err
	}
	if service.Sqlite != nil {
		defer service.Mu.RUnlock()
		return service.sqlitePlotCatalogLocked(ctx, limit)
	}
	active := service.Active
	activeSU := service.ActiveSU
	service.Mu.RUnlock()

	projects, _, err := service.discover()
	if err != nil {
		return PlotPage{}, err
	}
	selected := CompatibleProject(projects, active)
	if selected.Name == "" {
		return PlotPage{}, errors.New("no compatible project is active")
	}
	database, err := sqlutil.OpenReadOnlyContext(ctx, filepath.Join(service.Root, "projects", selected.File))
	if err != nil {
		return PlotPage{}, err
	}
	defer database.Close()
	from := ` FROM ` + QuoteHeaderIdentifier(active+"_Env") + ` AS env WHERE typeof(env."PlotNumber") = 'text'` +
		` AND EXISTS (SELECT 1 FROM ` + QuoteHeaderIdentifier(active+"_Admin") + ` AS admin WHERE ` + ExactTextPlotJoin(`admin."Plot"`, `env."PlotNumber"`) + `)`
	if activeSU != "None" {
		sus, err := service.DiscoverSUsContext(ctx, selected)
		if err != nil {
			return PlotPage{}, err
		}
		if !hasCompatibleSU(sus, activeSU) {
			return PlotPage{}, errors.New("active SU is no longer available")
		}
		from += ` AND EXISTS (SELECT 1 FROM ` + QuoteHeaderIdentifier(activeSU+"_SU") + ` AS su WHERE ` + ExactTextPlotJoin(`su."PlotNumber"`, `env."PlotNumber"`) + `)`
	}
	return queryLeanPlotCatalog(ctx, database, from, limit)
}

func (service *ProjectService) sqlitePlotCatalogLocked(ctx context.Context, limit int) (PlotPage, error) {
	coordinator := service.Sqlite
	if err := sqlutil.AcquireMutexLease(ctx, &coordinator.mu); err != nil {
		return PlotPage{}, err
	}
	defer coordinator.mu.Unlock()
	if coordinator.conn == nil {
		return PlotPage{}, errors.New("project context is closed")
	}
	from := sqliteScopedPlotFromClause(coordinator)
	return queryLeanPlotCatalog(ctx, coordinator.conn, from, limit)
}

type catalogQueryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func queryLeanPlotCatalog(ctx context.Context, q catalogQueryer, from string, limit int) (PlotPage, error) {
	page := PlotPage{Plots: make([]PlotSummary, 0, min(limit, 256))}
	rows, err := q.QueryContext(ctx,
		"SELECT env.PlotNumber,env.FieldNumber,env.PlotRepresenting,env.Zone,env.SubZone,env.SiteSeries"+from+" ORDER BY env.PlotNumber LIMIT ?",
		limit+1)
	if err != nil {
		return PlotPage{}, err
	}
	defer rows.Close()
	truncated := false
	for rows.Next() {
		if len(page.Plots) == limit {
			truncated = true
			break
		}
		var plot PlotSummary
		if err := rows.Scan(&plot.PlotNumber, &plot.FieldNumber, &plot.PlotRepresenting, &plot.Zone, &plot.SubZone, &plot.SiteSeries); err != nil {
			return PlotPage{}, err
		}
		page.Plots = append(page.Plots, plot)
	}
	if err := rows.Err(); err != nil {
		return PlotPage{}, err
	}
	if err := rows.Close(); err != nil {
		return PlotPage{}, err
	}
	if !truncated {
		page.Total = len(page.Plots)
		return page, nil
	}
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*)"+from).Scan(&page.Total); err != nil {
		return PlotPage{}, err
	}
	return page, nil
}

// ListAllPlotNumbers returns every TEXT PlotNumber in the active project's <Project>_Env
// table ordered lexicographically, without materializing ~100 Env columns.
func (service *ProjectService) ListAllPlotNumbers(ctx context.Context) ([]string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := sqlutil.AcquireReadLease(ctx, &service.Mu); err != nil {
		return nil, err
	}
	if service.Sqlite != nil {
		coordinator := service.Sqlite
		defer service.Mu.RUnlock()
		readDB, err := coordinator.projectReadDatabase(ctx)
		if err != nil {
			return nil, err
		}
		return queryAllEnvPlotNumbers(ctx, readDB, coordinator.Selection.Project)
	}
	active := service.Active
	service.Mu.RUnlock()

	projects, _, err := service.discover()
	if err != nil {
		return nil, err
	}
	selected := CompatibleProject(projects, active)
	if selected.Name == "" {
		return nil, errors.New("no compatible project is active")
	}
	database, err := sqlutil.OpenReadOnlyContext(ctx, filepath.Join(service.Root, "projects", selected.File))
	if err != nil {
		return nil, err
	}
	defer database.Close()
	return queryAllEnvPlotNumbers(ctx, database, active)
}

func queryAllEnvPlotNumbers(ctx context.Context, db *sql.DB, project string) ([]string, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT "PlotNumber" FROM `+QuoteHeaderIdentifier(project+"_Env")+` WHERE typeof("PlotNumber") = 'text' ORDER BY "PlotNumber"`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	plots := []string{}
	for rows.Next() {
		var pn string
		if err := rows.Scan(&pn); err != nil {
			return nil, err
		}
		plots = append(plots, pn)
	}
	return plots, rows.Err()
}

func (service *ProjectService) sqliteHierarchyLocked(ctx context.Context) ([]HierarchyNode, error) {
	coordinator := service.Sqlite
	if err := sqlutil.AcquireMutexLease(ctx, &coordinator.mu); err != nil {
		return nil, err
	}
	defer coordinator.mu.Unlock()
	if coordinator.conn == nil {
		return nil, errors.New("project context is closed")
	}
	nodes := []HierarchyNode{}
	if coordinator.Selection.Hierarchy == "None" {
		return nodes, nil
	}
	rows, err := coordinator.conn.QueryContext(ctx, "SELECT ID,Name,Parent,Level FROM USysHierarchy ORDER BY Level,ID")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var node HierarchyNode
		if err := rows.Scan(&node.ID, &node.Name, &node.Parent, &node.Level); err != nil {
			return nil, err
		}
		nodes = append(nodes, node)
	}
	return nodes, rows.Err()
}

func (service *ProjectService) CloseSQLiteContext() error {
	service.OperationMu.Lock()
	defer service.OperationMu.Unlock()
	service.Mu.Lock()
	defer service.Mu.Unlock()
	if service.Sqlite == nil {
		return nil
	}
	return service.Sqlite.Close()
}
