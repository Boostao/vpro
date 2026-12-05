package vprocore

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/boostao/vpro/app/internal/sqlutil"
)

const (
	WorkspaceResourceProject   = "project"
	WorkspaceResourceSU        = "su"
	WorkspaceResourceHierarchy = "hierarchy"
)

type workspaceStoredResource struct {
	Kind string
	Name string
	Path string
}

// WorkspaceResourceEntry describes a project, SU, or hierarchy visible in the unified Work Space.
type WorkspaceResourceEntry struct {
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	File       string `json:"file"`
	Managed    bool   `json:"managed"`
	Attached   bool   `json:"attached"`
	Compatible bool   `json:"compatible"`
	Active     bool   `json:"active"`
	Available  bool   `json:"available"`
}

// WorkspaceSQLiteInspection describes all Projects, SUs, and Hierarchies discovered inside one SQLite file.
type WorkspaceSQLiteInspection struct {
	SelectedPath string          `json:"selectedPath"`
	Projects     []ProjectInfo   `json:"projects"`
	SUs          []SUInfo        `json:"sus"`
	Hierarchies  []HierarchyInfo `json:"hierarchies"`
}

type AttachWorkspaceResourceRequest struct {
	Kind     string `json:"kind"`
	Path     string `json:"path"`
	Name     string `json:"name,omitempty"`
	Activate bool   `json:"activate,omitempty"`
}

func (r *AttachWorkspaceResourceRequest) UnmarshalJSON(data []byte) error {
	type plain AttachWorkspaceResourceRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

type AttachWorkspaceResourceResult struct {
	Kind      string                   `json:"kind"`
	Attached  []WorkspaceResourceEntry `json:"attached"`
	Activated bool                     `json:"activated"`
	Converted bool                     `json:"converted,omitempty"`
	State     ProjectState             `json:"state"`
}

type UnattachWorkspaceResourceRequest struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	Path string `json:"path,omitempty"`
}

func (r *UnattachWorkspaceResourceRequest) UnmarshalJSON(data []byte) error {
	type plain UnattachWorkspaceResourceRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

type UnattachWorkspaceResourceResult struct {
	Kind         string       `json:"kind"`
	Name         string       `json:"name"`
	Path         string       `json:"path"`
	FileRetained bool         `json:"fileRetained"`
	State        ProjectState `json:"state"`
}

type CreateWorkspaceResourceRequest struct {
	Kind            string `json:"kind"`
	Name            string `json:"name"`
	DestinationMode string `json:"destinationMode,omitempty"` // "managed_new_file" | "custom_new_file" | "existing_db" | "active_project"
	FilePath        string `json:"filePath,omitempty"`
	ProjectTitle    string `json:"projectTitle,omitempty"`
	PopulatePlots   bool   `json:"populatePlots,omitempty"`
	SeedFromUserSU  bool   `json:"seedFromUserSu,omitempty"`
	Activate        bool   `json:"activate,omitempty"`
}

func (r *CreateWorkspaceResourceRequest) UnmarshalJSON(data []byte) error {
	type plain CreateWorkspaceResourceRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

type CreateWorkspaceResourceResult struct {
	Kind      string       `json:"kind"`
	Name      string       `json:"name"`
	TableName string       `json:"tableName"`
	Path      string       `json:"path"`
	RowCount  int          `json:"rowCount"`
	Activated bool         `json:"activated"`
	State     ProjectState `json:"state"`
}

// ChooseNativeAttachableDatabaseFile opens a native OS file picker accepting both VPro SQLite and Access databases.
func ChooseNativeAttachableDatabaseFile(ctx context.Context, title string) (string, error) {
	if strings.TrimSpace(title) == "" {
		title = "Attach VPro SQLite or Access Database"
	}
	return chooseNativeOpenFileWithFilters(ctx, title, []nativeFileFilter{
		{DisplayName: "VPro & Access Databases (*.db;*.sqlite;*.sqlite3;*.accdb;*.mdb)", Pattern: "*.db;*.sqlite;*.sqlite3;*.accdb;*.mdb"},
		{DisplayName: "VPro SQLite Databases (*.db;*.sqlite;*.sqlite3)", Pattern: "*.db;*.sqlite;*.sqlite3"},
		{DisplayName: "Microsoft Access Databases (*.accdb;*.mdb)", Pattern: "*.accdb;*.mdb"},
	})
}

func normalizeWorkspaceResourceKind(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case WorkspaceResourceProject:
		return WorkspaceResourceProject, nil
	case WorkspaceResourceSU, "siteunit", "site_unit", "plotlist":
		return WorkspaceResourceSU, nil
	case WorkspaceResourceHierarchy:
		return WorkspaceResourceHierarchy, nil
	default:
		return "", fmt.Errorf("workspace resource kind %q must be \"project\", \"su\", or \"hierarchy\"", raw)
	}
}

func decodeWorkspaceResourceList(raw any) []workspaceStoredResource {
	list, ok := raw.([]any)
	if !ok {
		return nil
	}
	out := make([]workspaceStoredResource, 0, len(list))
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		kindRaw, _ := m["kind"].(string)
		name, _ := m["name"].(string)
		path, _ := m["path"].(string)
		kind, err := normalizeWorkspaceResourceKind(kindRaw)
		if err != nil || strings.TrimSpace(name) == "" || strings.TrimSpace(path) == "" {
			continue
		}
		out = append(out, workspaceStoredResource{
			Kind: kind,
			Name: strings.TrimSpace(name),
			Path: filepath.Clean(strings.TrimSpace(path)),
		})
	}
	return out
}

func encodeWorkspaceResourceList(items []workspaceStoredResource) []any {
	out := make([]any, 0, len(items))
	for _, item := range items {
		out = append(out, map[string]any{
			"kind": item.Kind,
			"name": item.Name,
			"path": item.Path,
		})
	}
	return out
}

func readWorkspaceResourceLists(prefs *DesktopConfig) (attached, detached []workspaceStoredResource, err error) {
	if prefs == nil {
		return nil, nil, nil
	}
	values, err := prefs.Snapshot()
	if err != nil {
		return nil, nil, err
	}
	ws, ok := values["Workspace"].(map[string]any)
	if !ok {
		return nil, nil, nil
	}
	return decodeWorkspaceResourceList(ws["AttachedResources"]),
		decodeWorkspaceResourceList(ws["DetachedResources"]),
		nil
}

func saveWorkspaceResourceLists(prefs *DesktopConfig, attached, detached []workspaceStoredResource) error {
	if prefs == nil {
		return errors.New("desktop configuration is unavailable")
	}
	return prefs.Update("Workspace", map[string]any{
		"AttachedResources": encodeWorkspaceResourceList(attached),
		"DetachedResources": encodeWorkspaceResourceList(detached),
	})
}

func sameWorkspaceStoredResource(a, b workspaceStoredResource) bool {
	return a.Kind == b.Kind && a.Name == b.Name && SameDesktopPath(a.Path, b.Path)
}

func upsertWorkspaceResource(list []workspaceStoredResource, item workspaceStoredResource) []workspaceStoredResource {
	for i := range list {
		if sameWorkspaceStoredResource(list[i], item) {
			list[i] = item
			return list
		}
	}
	return append(list, item)
}

func removeWorkspaceResource(list []workspaceStoredResource, target workspaceStoredResource) []workspaceStoredResource {
	out := make([]workspaceStoredResource, 0, len(list))
	for _, item := range list {
		if sameWorkspaceStoredResource(item, target) {
			continue
		}
		out = append(out, item)
	}
	return out
}

func isManagedWorkspacePath(root, path string) bool {
	if root == "" || path == "" {
		return false
	}
	projectsDir := filepath.Join(root, "projects")
	return SameDesktopPath(filepath.Dir(path), projectsDir)
}

// InspectWorkspaceSQLiteFile inspects a single SQLite file for VP08 Projects, SUs, and Hierarchies.
func InspectWorkspaceSQLiteFile(ctx context.Context, path string) (WorkspaceSQLiteInspection, error) {
	if ctx == nil {
		return WorkspaceSQLiteInspection{}, errors.New("inspecting workspace SQLite file requires a context")
	}
	if err := ctx.Err(); err != nil {
		return WorkspaceSQLiteInspection{}, err
	}
	resolved, err := ExistingDatabasePath(path)
	if err != nil {
		return WorkspaceSQLiteInspection{}, err
	}
	projects, err := InspectFileContext(ctx, resolved)
	if err != nil {
		return WorkspaceSQLiteInspection{}, err
	}
	for i := range projects {
		projects[i].Path = resolved
	}
	sus, err := discoverSUsInFileContext(ctx, resolved)
	if err != nil {
		return WorkspaceSQLiteInspection{}, err
	}
	for i := range sus {
		sus[i].Path = resolved
	}
	hierarchies, err := inspectHierarchiesInFileContext(ctx, resolved)
	if err != nil {
		return WorkspaceSQLiteInspection{}, err
	}
	for i := range hierarchies {
		hierarchies[i].Path = resolved
	}
	return WorkspaceSQLiteInspection{
		SelectedPath: resolved,
		Projects:     projects,
		SUs:          sus,
		Hierarchies:  hierarchies,
	}, nil
}

func discoverSUsInFileContext(ctx context.Context, path string) ([]SUInfo, error) {
	tmpSvc := &ProjectService{}
	return tmpSvc.DiscoverSUsContext(ctx, ProjectInfo{Path: path})
}

func inspectHierarchiesInFileContext(ctx context.Context, path string) ([]HierarchyInfo, error) {
	db, err := sqlutil.OpenReadOnlyContext(ctx, path)
	if err != nil {
		return nil, err
	}
	found, inspectErr := inspectHierarchies(sqlutil.ContextPlotDB{DB: db, Ctx: ctx}, filepath.Base(path))
	closeErr := db.Close()
	if err := errors.Join(inspectErr, closeErr); err != nil {
		return nil, err
	}
	return found, nil
}

// mergeWorkspaceResourcesLocked merges persisted Workspace.AttachedResources into the
// live ProjectState lists and filters out any non-active Workspace.DetachedResources.
func (service *ProjectService) mergeWorkspaceResourcesLocked(
	ctx context.Context,
	selection DesktopSelection,
	projects *[]ProjectInfo,
	sus *[]SUInfo,
	hierarchies *[]HierarchyInfo,
) {
	if service == nil || service.Preferences == nil {
		return
	}
	attached, detached, err := readWorkspaceResourceLists(service.Preferences)
	if err != nil {
		return
	}
	isDetached := func(kind, name, path string) bool {
		if kind == WorkspaceResourceProject && name == selection.Project && SameDesktopPath(path, selection.ProjectPath) {
			return false
		}
		if kind == WorkspaceResourceSU && name == selection.SU && SameDesktopPath(path, selection.SUPath) {
			return false
		}
		if kind == WorkspaceResourceHierarchy && name == selection.Hierarchy && SameDesktopPath(path, selection.HierarchyPath) {
			return false
		}
		target := workspaceStoredResource{Kind: kind, Name: name, Path: path}
		for _, item := range detached {
			if sameWorkspaceStoredResource(item, target) {
				return true
			}
		}
		return false
	}

	if len(detached) > 0 {
		filteredProjects := make([]ProjectInfo, 0, len(*projects))
		for _, p := range *projects {
			if !isDetached(WorkspaceResourceProject, p.Name, p.Path) {
				filteredProjects = append(filteredProjects, p)
			}
		}
		*projects = filteredProjects

		filteredSUs := make([]SUInfo, 0, len(*sus))
		for _, su := range *sus {
			if !isDetached(WorkspaceResourceSU, su.Name, su.Path) {
				filteredSUs = append(filteredSUs, su)
			}
		}
		*sus = filteredSUs

		filteredHierarchies := make([]HierarchyInfo, 0, len(*hierarchies))
		for _, h := range *hierarchies {
			if !isDetached(WorkspaceResourceHierarchy, h.Name, h.Path) {
				filteredHierarchies = append(filteredHierarchies, h)
			}
		}
		*hierarchies = filteredHierarchies
	}

	// Merge attached external resources (gracefully skip missing files without breaking GetState).
	inspected := map[string]WorkspaceSQLiteInspection{}
	for _, entry := range attached {
		if ctx.Err() != nil {
			return
		}
		resolved, pathErr := ExistingDatabasePath(entry.Path)
		if pathErr != nil {
			continue
		}
		info, cached := inspected[resolved]
		if !cached {
			var inspectErr error
			info, inspectErr = InspectWorkspaceSQLiteFile(ctx, resolved)
			if inspectErr != nil {
				continue
			}
			inspected[resolved] = info
		}
		switch entry.Kind {
		case WorkspaceResourceProject:
			for _, p := range info.Projects {
				if p.Name != entry.Name || isDetached(WorkspaceResourceProject, p.Name, p.Path) {
					continue
				}
				if !slices.ContainsFunc(*projects, func(existing ProjectInfo) bool {
					return existing.Name == p.Name && SameDesktopPath(existing.Path, p.Path)
				}) {
					*projects = append(*projects, p)
				}
			}
		case WorkspaceResourceSU:
			for _, su := range info.SUs {
				if su.Name != entry.Name || isDetached(WorkspaceResourceSU, su.Name, su.Path) {
					continue
				}
				if !slices.ContainsFunc(*sus, func(existing SUInfo) bool {
					return existing.Name == su.Name && SameDesktopPath(existing.Path, su.Path)
				}) {
					*sus = append(*sus, su)
				}
			}
		case WorkspaceResourceHierarchy:
			for _, h := range info.Hierarchies {
				if h.Name != entry.Name || isDetached(WorkspaceResourceHierarchy, h.Name, h.Path) {
					continue
				}
				if !slices.ContainsFunc(*hierarchies, func(existing HierarchyInfo) bool {
					return existing.Name == h.Name && SameDesktopPath(existing.Path, h.Path)
				}) {
					*hierarchies = append(*hierarchies, h)
				}
			}
		}
	}

	slices.SortFunc(*projects, func(left, right ProjectInfo) int {
		if order := strings.Compare(left.Name, right.Name); order != 0 {
			return order
		}
		return strings.Compare(left.Path, right.Path)
	})
	slices.SortFunc(*sus, func(left, right SUInfo) int {
		if order := strings.Compare(left.Name, right.Name); order != 0 {
			return order
		}
		return strings.Compare(left.Path, right.Path)
	})
	slices.SortFunc(*hierarchies, func(left, right HierarchyInfo) int {
		if order := strings.Compare(left.Name, right.Name); order != 0 {
			return order
		}
		return strings.Compare(left.Path, right.Path)
	})
}
