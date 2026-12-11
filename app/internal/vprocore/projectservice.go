package vprocore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/resources"

	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"

	_ "github.com/mattn/go-sqlite3"
)

var SampleFiles = resources.SampleFiles

var ProjectNamePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,30}$`)
var CoreTables = []string{"Admin", "Audit", "Env", "Humus", "Metadata", "Mineral", "Other", "Veg"}

type ProjectInfo struct {
	Name       string `json:"name"`
	File       string `json:"file"`
	Version    string `json:"version"`
	Compatible bool   `json:"compatible"`
	Path       string `json:"path,omitempty"`
}

type ProjectState struct {
	ActiveProject   string                `json:"activeProject"`
	ActiveSU        string                `json:"activeSU"`
	ActiveHierarchy string                `json:"activeHierarchy"`
	HierarchyFile   string                `json:"hierarchyFile"`
	Projects        []ProjectInfo         `json:"projects"`
	SUs             []SUInfo              `json:"sus"`
	Hierarchies     []HierarchyInfo       `json:"hierarchies"`
	Diagnostics     []ProjectDiagnostic   `json:"diagnostics"`
	ContextID       string                `json:"contextId,omitempty"`
	ProjectPath     string                `json:"projectPath,omitempty"`
	SUPath          string                `json:"suPath,omitempty"`
	HierarchyPath   string                `json:"hierarchyPath,omitempty"`
	PlotProfile     PlotProfileSourceInfo `json:"plotProfile"`
}

type SUInfo struct {
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Compatible bool   `json:"compatible"`
	Path       string `json:"path,omitempty"`
}

type ProjectDiagnostic struct {
	File    string `json:"file"`
	Message string `json:"message"`
}

type PlotSummary struct {
	PlotNumber       string  `json:"plotNumber"`
	FieldNumber      *string `json:"fieldNumber"`
	PlotRepresenting *string `json:"plotRepresenting"`
	Zone             *string `json:"zone"`
	SubZone          *string `json:"subZone"`
	SiteSeries       *string `json:"siteSeries"`
}

type PlotPage struct {
	Total int           `json:"total"`
	Plots []PlotSummary `json:"plots"`
}

type ProjectService struct {
	OperationMu     sync.RWMutex `json:"-" yaml:"-"`
	Mu              sync.RWMutex `json:"-" yaml:"-"`
	Root            string       `json:"-" yaml:"-"`
	Config          string       `json:"-" yaml:"-"`
	Active          string       `json:"-" yaml:"-"`
	ActiveSU        string       `json:"-" yaml:"-"`
	activeHierarchy string
	hierarchyFile   string
	Preferences     *DesktopConfig    `json:"-" yaml:"-"`
	Sqlite          *SqliteContext    `json:"-" yaml:"-"`
	SupportPaths    map[string]string `json:"-" yaml:"-"`
	ContextID       string            `json:"-" yaml:"-"`
}

func NewProjectService(root string) (*ProjectService, error) {
	return NewProjectServiceWithConfig(root, root)
}

func NewProjectServiceWithConfig(root, config string) (*ProjectService, error) {
	return NewProjectServiceWithPreferences(root, config, nil)
}

func NewProjectServiceWithPreferences(root, config string, preferences *DesktopConfig) (*ProjectService, error) {
	if err := os.MkdirAll(filepath.Join(root, "projects"), 0700); err != nil {
		return nil, err
	}
	if err := installSample(filepath.Join(root, "projects", "Sample.db")); err != nil {
		return nil, err
	}
	service := &ProjectService{Root: root, Config: config, Active: "Sample", ActiveSU: "None", activeHierarchy: "None"}
	service.Preferences = preferences
	var configured DesktopSelection
	var settings []byte
	var err error
	if preferences != nil {
		configured, err = preferences.Selection()
		if err != nil {
			return nil, err
		}
		service.Active, service.ActiveSU, service.activeHierarchy = configured.Project, configured.SU, configured.Hierarchy
		if configured.HierarchyPath != "" {
			path, err := filepath.Abs(configured.HierarchyPath)
			if err != nil {
				return nil, err
			}
			directory, err := filepath.Abs(filepath.Join(root, "projects"))
			if err != nil {
				return nil, err
			}
			if !SameDesktopPath(filepath.Dir(path), directory) {
				return nil, errors.New("configured external hierarchy path requires foundation F2; YAML was retained")
			}
			service.hierarchyFile = filepath.Base(path)
		}
	} else {
		settings, err = os.ReadFile(filepath.Join(config, "desktop-selection.json"))
	}
	if errors.Is(err, os.ErrNotExist) && config != root {
		settings, err = os.ReadFile(filepath.Join(root, "desktop-selection.json"))
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if len(settings) > 0 {
		var stored struct {
			ActiveProject   string `json:"activeProject"`
			ActiveSU        string `json:"activeSU"`
			ActiveHierarchy string `json:"activeHierarchy"`
			HierarchyFile   string `json:"hierarchyFile"`
		}
		if err := json.Unmarshal(settings, &stored); err != nil {
			return nil, fmt.Errorf("invalid desktop selection: %w", err)
		}
		if stored.ActiveProject != "" {
			service.Active = stored.ActiveProject
		}
		if stored.ActiveSU != "" {
			service.ActiveSU = stored.ActiveSU
		}
		if stored.ActiveHierarchy != "" {
			service.activeHierarchy = stored.ActiveHierarchy
			service.hierarchyFile = stored.HierarchyFile
		}
	}
	projects, _, err := service.discover()
	if err != nil {
		return nil, err
	}
	if !hasCompatible(projects, service.Active) {
		if preferences != nil {
			return nil, fmt.Errorf("configured project %q is unavailable; YAML selection was retained", service.Active)
		}
		service.Active = "Sample"
		service.ActiveSU = "None"
		if len(settings) > 0 {
			if err := service.saveSelection("Sample", "None"); err != nil {
				return nil, err
			}
		}
	} else if service.ActiveSU != "None" {
		selected := CompatibleProject(projects, service.Active)
		sus, err := service.discoverSUs(selected)
		if err != nil {
			return nil, err
		}
		if !hasCompatibleSU(sus, service.ActiveSU) {
			if preferences != nil {
				return nil, fmt.Errorf("configured SU %q is unavailable; YAML selection was retained", service.ActiveSU)
			}
			service.ActiveSU = "None"
			if err := service.saveSelection(service.Active, "None"); err != nil {
				return nil, err
			}
		}
	}
	if preferences != nil {
		selected := CompatibleProject(projects, service.Active)
		expected, err := filepath.Abs(filepath.Join(root, "projects", selected.File))
		if err != nil {
			return nil, err
		}
		for _, path := range []string{configured.ProjectPath, configured.SUPath} {
			if path == "" {
				continue
			}
			actual, err := filepath.Abs(path)
			if err != nil {
				return nil, err
			}
			if !SameDesktopPath(actual, expected) {
				return nil, errors.New("configured external project/SU path requires foundation F2; YAML was retained")
			}
		}
	}
	if service.activeHierarchy != "None" {
		hierarchies, err := discoverHierarchies(filepath.Join(root, "projects"))
		if err != nil {
			return nil, err
		}
		if preferences != nil && service.hierarchyFile == "" {
			for _, candidate := range hierarchies {
				if candidate.Name == service.activeHierarchy && candidate.Compatible {
					if service.hierarchyFile != "" {
						return nil, errors.New("configured hierarchy name is ambiguous; YAML was retained")
					}
					service.hierarchyFile = candidate.File
				}
			}
		}
		if !hasCompatibleHierarchy(hierarchies, service.activeHierarchy, service.hierarchyFile) {
			if preferences != nil {
				return nil, fmt.Errorf("configured hierarchy %q is unavailable; YAML selection was retained", service.activeHierarchy)
			}
			service.activeHierarchy = "None"
			service.hierarchyFile = ""
			if err := service.saveSelection(service.Active, service.ActiveSU); err != nil {
				return nil, err
			}
		}
	}
	if preferences != nil && (configured.ProjectPath == "" ||
		(service.activeHierarchy != "None" && configured.HierarchyPath == "")) {
		path, err := filepath.Abs(filepath.Join(root, "projects", CompatibleProject(projects, service.Active).File))
		if err != nil {
			return nil, err
		}
		paths := map[string]any{"ProjectPath": path}
		if service.activeHierarchy != "None" && configured.HierarchyPath == "" {
			hierarchyPath, err := filepath.Abs(filepath.Join(root, "projects", service.hierarchyFile))
			if err != nil {
				return nil, err
			}
			paths["HierarchyPath"] = hierarchyPath
		}
		if err := preferences.Update("Current", paths); err != nil {
			return nil, err
		}
	}
	return service, nil
}

func SameDesktopPath(left, right string) bool {
	if left == "" || right == "" {
		return left == right
	}
	if infoLeft, errLeft := os.Stat(left); errLeft == nil {
		if infoRight, errRight := os.Stat(right); errRight == nil {
			return os.SameFile(infoLeft, infoRight)
		}
	}
	cleanLeft := filepath.Clean(left)
	cleanRight := filepath.Clean(right)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(cleanLeft, cleanRight)
	}
	return cleanLeft == cleanRight
}

func InitializeSQLiteWAL(ctx context.Context, path string) error {
	db, err := sqlutil.OpenSQLiteMode(path, "rw")
	if err != nil {
		return err
	}
	var journalMode string
	if err := db.QueryRowContext(ctx, "PRAGMA journal_mode = WAL;").Scan(&journalMode); err != nil {
		return errors.Join(err, db.Close())
	}
	if !strings.EqualFold(journalMode, "wal") {
		return errors.Join(fmt.Errorf("expected SQLite WAL journal mode on %s, got %q", filepath.Base(path), journalMode), db.Close())
	}
	_, _ = db.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE);")
	return db.Close()
}

var sampleDBSeedOnce = sync.OnceValues(func() ([]byte, error) {
	return SampleFiles.ReadFile("resources/Sample.db")
})

func installSample(destination string) error {
	if _, err := os.Stat(destination); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	data, err := sampleDBSeedOnce()
	if err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(destination), ".sample-*.db")
	if err != nil {
		return err
	}
	defer os.Remove(temporary.Name())
	if err := temporary.Chmod(0600); err != nil {
		temporary.Close()
		return err
	}
	if _, err := temporary.Write(data); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := sqlutil.LinkOrCreateExclusive(temporary.Name(), destination); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	return nil
}

func hasCompatible(projects []ProjectInfo, name string) bool {
	for _, project := range projects {
		if project.Name == name && project.Compatible {
			return true
		}
	}
	return false
}

func CompatibleProject(projects []ProjectInfo, name string) ProjectInfo {
	for _, project := range projects {
		if project.Name == name && project.Compatible {
			return project
		}
	}
	return ProjectInfo{}
}

func hasCompatibleSU(sus []SUInfo, name string) bool {
	for _, su := range sus {
		if su.Name == name && su.Compatible {
			return true
		}
	}
	return false
}

func hasCompatibleHierarchy(hierarchies []HierarchyInfo, name, file string) bool {
	for _, hierarchy := range hierarchies {
		if hierarchy.Name == name && hierarchy.File == file && hierarchy.Compatible {
			return true
		}
	}
	return false
}

func (service *ProjectService) discoverSUs(project ProjectInfo) ([]SUInfo, error) {
	return service.DiscoverSUsContext(context.Background(), project)
}

// CutTableSuffixFold strips suffix from table case-insensitively (for legacy SQLite
// tables whose "_SU" or "_Hierarchy" suffix varies in case, e.g. "_su", "_Su", "_hierarchy").
func CutTableSuffixFold(table, suffix string) (string, bool) {
	if len(table) <= len(suffix) {
		return "", false
	}
	if !strings.EqualFold(table[len(table)-len(suffix):], suffix) {
		return "", false
	}
	return table[:len(table)-len(suffix)], true
}

func (service *ProjectService) DiscoverSUsContext(ctx context.Context, project ProjectInfo) ([]SUInfo, error) {
	database, err := sqlutil.OpenReadOnlyContext(ctx, service.ProjectFile(project))
	if err != nil {
		return nil, err
	}
	defer database.Close()
	reader := sqlutil.ContextPlotDB{DB: database, Ctx: ctx}
	rows, err := reader.Query(`SELECT name FROM sqlite_master WHERE type = 'table' AND name LIKE '%\_SU' ESCAPE '\'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type discoveredSU struct {
		name  string
		table string
	}
	entries := []discoveredSU{}
	for rows.Next() {
		var table string
		if err := rows.Scan(&table); err != nil {
			return nil, err
		}
		if name, ok := CutTableSuffixFold(table, "_SU"); ok && ProjectNamePattern.MatchString(name) {
			entries = append(entries, discoveredSU{name: name, table: table})
		}
	}
	err = rows.Err()
	if err != nil {
		return nil, err
	}
	slices.SortFunc(entries, func(a, b discoveredSU) int {
		return strings.Compare(a.name, b.name)
	})
	var hasPolicy bool
	if err := reader.QueryRow("SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = '_vpro_su_policy')").Scan(&hasPolicy); err != nil {
		return nil, err
	}
	sus := make([]SUInfo, 0, len(entries))
	for _, entry := range entries {
		su := SUInfo{Name: entry.name, Kind: "ordinary"}
		if hasPolicy {
			err := reader.QueryRow("SELECT kind FROM _vpro_su_policy WHERE table_name = ? COLLATE NOCASE", entry.table).Scan(&su.Kind)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, err
			}
			if errors.Is(err, sql.ErrNoRows) {
				su.Kind = "ordinary"
			}
		}
		fields, err := reader.Query(`PRAGMA table_info(` + QuoteHeaderIdentifier(entry.table) + `)`)
		if err != nil {
			return nil, err
		}
		valid := map[string]bool{}
		if scanErr := func() error {
			defer fields.Close()
			for fields.Next() {
				var index, notNull, primaryKey int
				var field, fieldType string
				var defaultValue sql.NullString
				if err := fields.Scan(&index, &field, &fieldType, &notNull, &defaultValue, &primaryKey); err != nil {

					return err
				}
				upper := strings.ToUpper(fieldType)
				valid[field] = strings.Contains(upper, "CHAR") || strings.Contains(upper, "CLOB") || strings.Contains(upper, "TEXT")
			}
			return fields.Err()
		}(); scanErr != nil {
			return nil, scanErr
		}
		su.Compatible = valid["PlotNumber"] && valid["SiteUnit"] && (su.Kind == "ordinary" || su.Kind == "working")
		sus = append(sus, su)
	}
	return sus, nil
}

func InspectFileContext(ctx context.Context, path string) ([]ProjectInfo, error) {
	database, err := sqlutil.OpenReadOnlyContext(ctx, path)
	if err != nil {
		return nil, err
	}
	defer database.Close()
	reader := sqlutil.ContextPlotDB{DB: database, Ctx: ctx}
	rows, err := reader.Query("SELECT name FROM sqlite_master WHERE type IN ('table', 'view') AND name NOT LIKE 'sqlite_%'")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tables := make(map[string]bool)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		tables[name] = true
	}
	err = rows.Err()
	if err != nil {
		return nil, err
	}
	projects := []ProjectInfo{}
	for table := range tables {
		name, ok := strings.CutSuffix(table, "_Env")
		if !ok || table == "Filtered_Env" || table == "USysEnv" || !ProjectNamePattern.MatchString(name) {
			continue
		}
		project := ProjectInfo{Name: name, File: filepath.Base(path), Version: "Unknown"}
		complete := true
		for _, suffix := range CoreTables {
			complete = complete && tables[name+"_"+suffix]
		}
		if tables["_table_metadata"] {
			var version sql.NullString
			err := reader.QueryRow("SELECT description FROM _table_metadata WHERE table_name = ?", table).Scan(&version)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, err
			}
			if version.Valid && version.String != "" {
				project.Version = version.String
			}
		}
		project.Compatible = complete && project.Version == "VP08"
		projects = append(projects, project)
	}
	slices.SortFunc(projects, func(left, right ProjectInfo) int { return strings.Compare(left.Name, right.Name) })
	return projects, nil
}
