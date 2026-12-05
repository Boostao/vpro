package vprocore

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// ListWorkspaceResources returns all projects, SUs, and hierarchies currently visible in the unified Work Space.
func (s *ContextService) ListWorkspaceResources(ctx context.Context, contextID string) ([]WorkspaceResourceEntry, error) {
	return WithContextPlotRequest(ctx, s, contextID, func(plots *PlotService) ([]WorkspaceResourceEntry, error) {
		state, err := plots.Projects.GetState(ctx)
		if err != nil {
			return nil, err
		}
		attached, _, err := readWorkspaceResourceLists(plots.Projects.Preferences)
		if err != nil {
			return nil, err
		}
		isAttached := func(kind, name, path string) bool {
			target := workspaceStoredResource{Kind: kind, Name: name, Path: path}
			for _, item := range attached {
				if sameWorkspaceStoredResource(item, target) {
					return true
				}
			}
			return false
		}
		entries := make([]WorkspaceResourceEntry, 0, len(state.Projects)+len(state.SUs)+len(state.Hierarchies))
		for _, p := range state.Projects {
			entries = append(entries, WorkspaceResourceEntry{
				Kind:       WorkspaceResourceProject,
				Name:       p.Name,
				Path:       p.Path,
				File:       p.File,
				Managed:    isManagedWorkspacePath(plots.Projects.Root, p.Path),
				Attached:   isAttached(WorkspaceResourceProject, p.Name, p.Path),
				Compatible: p.Compatible,
				Active:     p.Name == state.ActiveProject && SameDesktopPath(p.Path, state.ProjectPath),
				Available:  true,
			})
		}
		for _, su := range state.SUs {
			entries = append(entries, WorkspaceResourceEntry{
				Kind:       WorkspaceResourceSU,
				Name:       su.Name,
				Path:       su.Path,
				File:       filepath.Base(su.Path),
				Managed:    isManagedWorkspacePath(plots.Projects.Root, su.Path),
				Attached:   isAttached(WorkspaceResourceSU, su.Name, su.Path),
				Compatible: su.Compatible,
				Active:     su.Name == state.ActiveSU && SameDesktopPath(su.Path, state.SUPath),
				Available:  true,
			})
		}
		for _, h := range state.Hierarchies {
			entries = append(entries, WorkspaceResourceEntry{
				Kind:       WorkspaceResourceHierarchy,
				Name:       h.Name,
				Path:       h.Path,
				File:       h.File,
				Managed:    isManagedWorkspacePath(plots.Projects.Root, h.Path),
				Attached:   isAttached(WorkspaceResourceHierarchy, h.Name, h.Path),
				Compatible: h.Compatible,
				Active:     h.Name == state.ActiveHierarchy && SameDesktopPath(h.Path, state.HierarchyPath),
				Available:  true,
			})
		}
		// Include any attached external entries whose disk file is currently unreachable so the user can unattach them.
		for _, item := range attached {
			found := slices.ContainsFunc(entries, func(e WorkspaceResourceEntry) bool {
				return e.Kind == item.Kind && e.Name == item.Name && SameDesktopPath(e.Path, item.Path)
			})
			if !found {
				entries = append(entries, WorkspaceResourceEntry{
					Kind:       item.Kind,
					Name:       item.Name,
					Path:       item.Path,
					File:       filepath.Base(item.Path),
					Managed:    isManagedWorkspacePath(plots.Projects.Root, item.Path),
					Attached:   true,
					Compatible: false,
					Active:     false,
					Available:  false,
				})
			}
		}
		return entries, nil
	})
}

// AttachWorkspaceResource attaches one or more compatible Projects, SUs, or Hierarchies from a SQLite file
// into config.yml without moving or copying the disk file, and optionally switches the active context.
func (s *ContextService) AttachWorkspaceResource(ctx context.Context, contextID string, req AttachWorkspaceResourceRequest) (AttachWorkspaceResourceResult, error) {
	kind, err := normalizeWorkspaceResourceKind(req.Kind)
	if err != nil {
		return AttachWorkspaceResourceResult{}, err
	}
	if strings.TrimSpace(req.Path) == "" {
		return AttachWorkspaceResourceResult{}, errors.New("attaching a workspace resource requires a database file path")
	}

	var (
		root      string
		prefs     *DesktopConfig
		curSel    DesktopSelection
		attached  []WorkspaceResourceEntry
		firstName string
		resolved  string
	)
	if _, err := WithContextPlotRequest(ctx, s, contextID, func(plots *PlotService) (struct{}, error) {
		if plots.Projects.Sqlite.ReadOnly {
			return struct{}{}, ErrReadOnlyContext
		}
		root = plots.Projects.Root
		prefs = plots.Projects.Preferences
		curSel = plots.Projects.Sqlite.Selection
		return struct{}{}, nil
	}); err != nil {
		return AttachWorkspaceResourceResult{}, err
	}

	inspect, err := InspectWorkspaceSQLiteFile(ctx, req.Path)
	if err != nil {
		return AttachWorkspaceResourceResult{}, err
	}
	resolved = inspect.SelectedPath
	requestedName := strings.TrimSpace(req.Name)

	switch kind {
	case WorkspaceResourceProject:
		for _, p := range inspect.Projects {
			if !p.Compatible {
				continue
			}
			if requestedName != "" && p.Name != requestedName {
				continue
			}
			attached = append(attached, WorkspaceResourceEntry{
				Kind:       kind,
				Name:       p.Name,
				Path:       resolved,
				File:       filepath.Base(resolved),
				Managed:    isManagedWorkspacePath(root, resolved),
				Attached:   true,
				Compatible: true,
				Available:  true,
			})
		}
	case WorkspaceResourceSU:
		for _, su := range inspect.SUs {
			if !su.Compatible {
				continue
			}
			if requestedName != "" && su.Name != requestedName {
				continue
			}
			attached = append(attached, WorkspaceResourceEntry{
				Kind:       kind,
				Name:       su.Name,
				Path:       resolved,
				File:       filepath.Base(resolved),
				Managed:    isManagedWorkspacePath(root, resolved),
				Attached:   true,
				Compatible: true,
				Available:  true,
			})
		}
	case WorkspaceResourceHierarchy:
		for _, h := range inspect.Hierarchies {
			if !h.Compatible {
				continue
			}
			if requestedName != "" && h.Name != requestedName {
				continue
			}
			attached = append(attached, WorkspaceResourceEntry{
				Kind:       kind,
				Name:       h.Name,
				Path:       resolved,
				File:       filepath.Base(resolved),
				Managed:    isManagedWorkspacePath(root, resolved),
				Attached:   true,
				Compatible: true,
				Available:  true,
			})
		}
	}

	if len(attached) == 0 {
		if requestedName != "" {
			return AttachWorkspaceResourceResult{}, fmt.Errorf("compatible %s %q was not found in %s", kind, requestedName, filepath.Base(resolved))
		}
		return AttachWorkspaceResourceResult{}, fmt.Errorf("no compatible %s tables were found in %s", kind, filepath.Base(resolved))
	}
	firstName = attached[0].Name

	storedAttached, storedDetached, err := readWorkspaceResourceLists(prefs)
	if err != nil {
		return AttachWorkspaceResourceResult{}, err
	}
	managed := isManagedWorkspacePath(root, resolved)
	for _, entry := range attached {
		item := workspaceStoredResource{Kind: entry.Kind, Name: entry.Name, Path: entry.Path}
		storedDetached = removeWorkspaceResource(storedDetached, item)
		if !managed || entry.Kind == WorkspaceResourceSU {
			// Record external files and standalone SU DBs so they remain visible across projects.
			storedAttached = upsertWorkspaceResource(storedAttached, item)
		}
	}
	if err := saveWorkspaceResourceLists(prefs, storedAttached, storedDetached); err != nil {
		return AttachWorkspaceResourceResult{}, err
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
			next.Project = firstName
			next.ProjectPath = resolved
			next.SU = "None"
			next.SUPath = ""
		case WorkspaceResourceSU:
			next.SU = firstName
			next.SUPath = resolved
		case WorkspaceResourceHierarchy:
			next.Hierarchy = firstName
			next.HierarchyPath = resolved
		}
		state, err = s.SwitchContext(contextID, next)
		if err != nil {
			return AttachWorkspaceResourceResult{}, err
		}
		activated = true
		for i := range attached {
			if attached[i].Name == firstName {
				attached[i].Active = true
			}
		}
	} else {
		state, err = s.Projects.GetState(ctx)
		if err != nil {
			return AttachWorkspaceResourceResult{}, err
		}
	}

	return AttachWorkspaceResourceResult{
		Kind:      kind,
		Attached:  attached,
		Activated: activated,
		State:     state,
	}, nil
}

// UnattachWorkspaceResource removes a Project, SU, or Hierarchy from the workspace list
// WITHOUT deleting or modifying any database file on disk.
func (s *ContextService) UnattachWorkspaceResource(ctx context.Context, contextID string, req UnattachWorkspaceResourceRequest) (UnattachWorkspaceResourceResult, error) {
	kind, err := normalizeWorkspaceResourceKind(req.Kind)
	if err != nil {
		return UnattachWorkspaceResourceResult{}, err
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || strings.EqualFold(name, "None") {
		return UnattachWorkspaceResourceResult{}, errors.New("unattaching a workspace resource requires a valid resource name")
	}

	var (
		root   string
		prefs  *DesktopConfig
		curSel DesktopSelection
		state  ProjectState
	)
	if _, err := WithContextPlotRequest(ctx, s, contextID, func(plots *PlotService) (struct{}, error) {
		if plots.Projects.Sqlite.ReadOnly {
			return struct{}{}, ErrReadOnlyContext
		}
		root = plots.Projects.Root
		prefs = plots.Projects.Preferences
		curSel = plots.Projects.Sqlite.Selection
		var stateErr error
		state, stateErr = plots.Projects.GetState(ctx)
		return struct{}{}, stateErr
	}); err != nil {
		return UnattachWorkspaceResourceResult{}, err
	}

	targetPath := strings.TrimSpace(req.Path)
	if targetPath == "" {
		switch kind {
		case WorkspaceResourceProject:
			for _, p := range state.Projects {
				if p.Name == name {
					targetPath = p.Path
					break
				}
			}
		case WorkspaceResourceSU:
			for _, su := range state.SUs {
				if su.Name == name {
					targetPath = su.Path
					break
				}
			}
		case WorkspaceResourceHierarchy:
			for _, h := range state.Hierarchies {
				if h.Name == name {
					targetPath = h.Path
					break
				}
			}
		}
	}
	if targetPath == "" {
		storedAttached, _, err := readWorkspaceResourceLists(prefs)
		if err == nil {
			for _, item := range storedAttached {
				if item.Kind == kind && item.Name == name {
					targetPath = item.Path
					break
				}
			}
		}
	}
	if targetPath == "" {
		return UnattachWorkspaceResourceResult{}, fmt.Errorf("%s %q is not currently attached in the workspace", kind, name)
	}
	if abs, absErr := filepath.Abs(targetPath); absErr == nil {
		targetPath = abs
	}

	// If the unattached resource is currently active, switch cleanly away first.
	nextContextID := contextID
	needSwitch := false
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
		if curSel.Project == name && SameDesktopPath(curSel.ProjectPath, targetPath) {
			var fallback ProjectInfo
			for _, p := range state.Projects {
				if !p.Compatible || (p.Name == name && SameDesktopPath(p.Path, targetPath)) {
					continue
				}
				if p.Name == "Sample" {
					fallback = p
					break
				}
				if fallback.Name == "" {
					fallback = p
				}
			}
			if fallback.Name == "" {
				return UnattachWorkspaceResourceResult{}, errors.New("cannot unattach the only remaining active project; attach or create another project first")
			}
			next.Project = fallback.Name
			next.ProjectPath = fallback.Path
			next.SU = "None"
			next.SUPath = ""
			needSwitch = true
		}
	case WorkspaceResourceSU:
		if curSel.SU == name && SameDesktopPath(curSel.SUPath, targetPath) {
			next.SU = "None"
			next.SUPath = ""
			needSwitch = true
		}
	case WorkspaceResourceHierarchy:
		if curSel.Hierarchy == name && SameDesktopPath(curSel.HierarchyPath, targetPath) {
			next.Hierarchy = "None"
			next.HierarchyPath = ""
			needSwitch = true
		}
	}

	storedAttached, storedDetached, err := readWorkspaceResourceLists(prefs)
	if err != nil {
		return UnattachWorkspaceResourceResult{}, err
	}
	item := workspaceStoredResource{Kind: kind, Name: name, Path: targetPath}
	storedAttached = removeWorkspaceResource(storedAttached, item)

	// If this resource is auto-discovered (in <root>/projects or active project DB), mark it detached
	// in config.yml so it is hidden from the workspace list while preserving the file on disk.
	autoDiscovered := isManagedWorkspacePath(root, targetPath) ||
		(kind == WorkspaceResourceSU && SameDesktopPath(targetPath, next.ProjectPath))
	if autoDiscovered {
		storedDetached = upsertWorkspaceResource(storedDetached, item)
	}
	if err := saveWorkspaceResourceLists(prefs, storedAttached, storedDetached); err != nil {
		return UnattachWorkspaceResourceResult{}, err
	}

	if needSwitch {
		state, err = s.SwitchContext(nextContextID, next)
		if err != nil {
			return UnattachWorkspaceResourceResult{}, err
		}
	} else {
		state, err = s.Projects.GetState(ctx)
		if err != nil {
			return UnattachWorkspaceResourceResult{}, err
		}
	}

	return UnattachWorkspaceResourceResult{
		Kind:         kind,
		Name:         name,
		Path:         targetPath,
		FileRetained: true,
		State:        state,
	}, nil
}
