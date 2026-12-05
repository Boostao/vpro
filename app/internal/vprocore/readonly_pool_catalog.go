package vprocore

import (
	"container/list"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

type catalogGeneration struct {
	catalog      SnapshotCatalog
	generation   string
	coreSupport  map[string]string
	datasetsByID map[string]SnapshotDataset
	lru          *list.List
	entries      map[SelectionKey]*list.Element
}

func buildCatalogGeneration(catalog SnapshotCatalog) (*catalogGeneration, error) {
	generation := strings.TrimSpace(catalog.Generation)
	if generation == "" {
		generation = strings.TrimSpace(catalog.SnapshotID)
	}
	if generation == "" {
		return nil, errors.New("snapshot catalog requires a non-empty generation or snapshotId")
	}
	if !utf8.ValidString(generation) || strings.ContainsRune(generation, 0) {
		return nil, errors.New("snapshot catalog generation contains invalid text")
	}
	if len(catalog.Datasets) == 0 {
		return nil, errors.New("snapshot catalog requires at least one dataset")
	}

	// Validate and canonicalize support database paths.
	coreSupport := make(map[string]string, len(DatabaseFamilySeeds))
	resolvedSupport := make(map[string]string, len(catalog.SupportPaths))
	allowedRoles := make(map[string]bool, len(DatabaseFamilySeeds)+1)
	for _, seed := range DatabaseFamilySeeds {
		allowedRoles[seed.Name] = true
	}
	allowedRoles["VPics"] = true

	for role, rawPath := range catalog.SupportPaths {
		if !allowedRoles[role] {
			return nil, fmt.Errorf("unknown support database role %q in snapshot catalog", role)
		}
		if role == "VPics" && strings.TrimSpace(rawPath) == "" {
			continue
		}
		resolved, err := ExistingDatabasePath(rawPath)
		if err != nil {
			return nil, fmt.Errorf("snapshot support %s: %w", role, err)
		}
		resolvedSupport[role] = resolved
	}
	for _, seed := range DatabaseFamilySeeds {
		path, ok := resolvedSupport[seed.Name]
		if !ok {
			return nil, fmt.Errorf("snapshot catalog missing required support role %s", seed.Name)
		}
		coreSupport[seed.Name] = path
	}

	datasetsByID := make(map[string]SnapshotDataset, len(catalog.Datasets))
	normalizedDatasets := make([]SnapshotDataset, 0, len(catalog.Datasets))
	for _, rawDS := range catalog.Datasets {
		ds := cloneSnapshotDataset(rawDS)
		ds.ID = strings.TrimSpace(ds.ID)
		ds.Project = strings.TrimSpace(ds.Project)
		if ds.ID == "" {
			return nil, errors.New("snapshot dataset requires a non-empty id")
		}
		if !utf8.ValidString(ds.ID) || strings.ContainsRune(ds.ID, 0) {
			return nil, fmt.Errorf("snapshot dataset id %q contains invalid text", ds.ID)
		}
		if _, dup := datasetsByID[ds.ID]; dup {
			return nil, fmt.Errorf("duplicate snapshot dataset id %q", ds.ID)
		}
		if !ProjectNamePattern.MatchString(ds.Project) {
			return nil, fmt.Errorf("snapshot dataset %q has invalid project name %q", ds.ID, ds.Project)
		}
		resolvedProject, err := ExistingDatabasePath(ds.ProjectPath)
		if err != nil {
			return nil, fmt.Errorf("snapshot dataset %q project path: %w", ds.ID, err)
		}
		ds.ProjectPath = resolvedProject
		if ds.Label == "" {
			ds.Label = ds.Project
		}
		if strings.TrimSpace(ds.DefaultSU) == "" {
			ds.DefaultSU = "None"
		}
		if strings.TrimSpace(ds.DefaultHierarchy) == "" {
			ds.DefaultHierarchy = "None"
		}
		for name, p := range ds.SUPaths {
			resolved, err := ExistingDatabasePath(p)
			if err != nil {
				return nil, fmt.Errorf("snapshot dataset %q SU %q path: %w", ds.ID, name, err)
			}
			ds.SUPaths[name] = resolved
		}
		for name, p := range ds.HierarchyPaths {
			resolved, err := ExistingDatabasePath(p)
			if err != nil {
				return nil, fmt.Errorf("snapshot dataset %q hierarchy %q path: %w", ds.ID, name, err)
			}
			ds.HierarchyPaths[name] = resolved
		}
		datasetsByID[ds.ID] = ds
		normalizedDatasets = append(normalizedDatasets, ds)
	}

	normalizedCatalog := SnapshotCatalog{
		Generation:   generation,
		SnapshotID:   catalog.SnapshotID,
		PublishedAt:  catalog.PublishedAt,
		Redacted:     catalog.Redacted,
		RootDir:      catalog.RootDir,
		SupportPaths: resolvedSupport,
		Datasets:     normalizedDatasets,
		Immutable:    catalog.Immutable,
	}
	if normalizedCatalog.SnapshotID == "" {
		normalizedCatalog.SnapshotID = generation
	}
	if normalizedCatalog.RootDir == "" && len(normalizedDatasets) > 0 {
		normalizedCatalog.RootDir = filepath.Dir(normalizedDatasets[0].ProjectPath)
	}

	return &catalogGeneration{
		catalog:      normalizedCatalog,
		generation:   generation,
		coreSupport:  coreSupport,
		datasetsByID: datasetsByID,
		lru:          list.New(),
		entries:      make(map[SelectionKey]*list.Element),
	}, nil
}

// DiscoverDatasetSelections discovers all compatible SUs and Hierarchies for datasetID in the active catalog
// strictly in read-only mode (honoring the catalog's Immutable flag).
func (p *ReadOnlyContextPool) DiscoverDatasetSelections(ctx context.Context, datasetID string) ([]SUInfo, []HierarchyInfo, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	p.mu.Lock()
	if p.closed || p.active == nil {
		p.mu.Unlock()
		return nil, nil, ErrPoolClosed
	}
	ds, ok := p.active.datasetsByID[strings.TrimSpace(datasetID)]
	immutable := p.active.catalog.Immutable
	p.mu.Unlock()
	if !ok {
		return nil, nil, fmt.Errorf("%w: %q", ErrUnknownDataset, datasetID)
	}
	return DiscoverDatasetSelectionsReadOnly(ctx, ds, immutable)
}

// DiscoverDatasetSUsReadOnly lists compatible *_SU tables in a dataset's project database
// and any configured external SUPaths strictly in read-only mode.
func DiscoverDatasetSUsReadOnly(ctx context.Context, dataset SnapshotDataset, immutable bool) ([]SUInfo, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	paths := collectUniqueDatasetPaths(dataset.ProjectPath, dataset.SUPaths)
	var out []SUInfo
	for _, path := range paths {
		found, err := DiscoverSUsReadOnly(ctx, path, immutable)
		if err != nil {
			return nil, err
		}
		for _, su := range found {
			if !su.Compatible {
				continue
			}
			if !slices.ContainsFunc(out, func(existing SUInfo) bool {
				return existing.Name == su.Name && SameDesktopPath(existing.Path, su.Path)
			}) {
				out = append(out, su)
			}
		}
	}
	slices.SortFunc(out, func(left, right SUInfo) int {
		if cmp := strings.Compare(left.Name, right.Name); cmp != 0 {
			return cmp
		}
		return strings.Compare(left.Path, right.Path)
	})
	return out, nil
}

// DiscoverDatasetHierarchiesReadOnly lists compatible *_Hierarchy tables in a dataset's project database
// and any configured external HierarchyPaths strictly in read-only mode.
func DiscoverDatasetHierarchiesReadOnly(ctx context.Context, dataset SnapshotDataset, immutable bool) ([]HierarchyInfo, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	paths := collectUniqueDatasetPaths(dataset.ProjectPath, dataset.HierarchyPaths)
	var out []HierarchyInfo
	for _, path := range paths {
		found, err := DiscoverHierarchiesReadOnly(ctx, path, immutable)
		if err != nil {
			return nil, err
		}
		for _, h := range found {
			if !h.Compatible {
				continue
			}
			if !slices.ContainsFunc(out, func(existing HierarchyInfo) bool {
				return existing.Name == h.Name && SameDesktopPath(existing.Path, h.Path)
			}) {
				out = append(out, h)
			}
		}
	}
	slices.SortFunc(out, func(left, right HierarchyInfo) int {
		if cmp := strings.Compare(left.Name, right.Name); cmp != 0 {
			return cmp
		}
		return strings.Compare(left.Path, right.Path)
	})
	return out, nil
}

// DiscoverDatasetSelectionsReadOnly discovers compatible SUs and Hierarchies for a dataset in read-only mode.
func DiscoverDatasetSelectionsReadOnly(ctx context.Context, dataset SnapshotDataset, immutable bool) ([]SUInfo, []HierarchyInfo, error) {
	sus, err := DiscoverDatasetSUsReadOnly(ctx, dataset, immutable)
	if err != nil {
		return nil, nil, err
	}
	hierarchies, err := DiscoverDatasetHierarchiesReadOnly(ctx, dataset, immutable)
	if err != nil {
		return nil, nil, err
	}
	return sus, hierarchies, nil
}

func collectUniqueDatasetPaths(primary string, extra map[string]string) []string {
	var paths []string
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		if !slices.ContainsFunc(paths, func(existing string) bool { return SameDesktopPath(existing, p) }) {
			paths = append(paths, p)
		}
	}
	add(primary)
	keys := make([]string, 0, len(extra))
	for k := range extra {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		add(extra[k])
	}
	return paths
}

func resolveDatasetDesktopSelection(ds SnapshotDataset, key SelectionKey) DesktopSelection {
	sel := DesktopSelection{
		Project:     ds.Project,
		ProjectPath: ds.ProjectPath,
		SU:          key.SU,
		Hierarchy:   key.Hierarchy,
	}
	if key.SU != "None" {
		if p := strings.TrimSpace(ds.SUPaths[key.SU]); p != "" {
			sel.SUPath = p
		} else {
			for _, su := range ds.SUs {
				if su.Name == key.SU && strings.TrimSpace(su.Path) != "" {
					sel.SUPath = su.Path
					break
				}
			}
			if sel.SUPath == "" {
				sel.SUPath = ds.ProjectPath
			}
		}
	}
	if key.Hierarchy != "None" {
		if p := strings.TrimSpace(ds.HierarchyPaths[key.Hierarchy]); p != "" {
			sel.HierarchyPath = p
		} else {
			for _, h := range ds.Hierarchies {
				if h.Name == key.Hierarchy && strings.TrimSpace(h.Path) != "" {
					sel.HierarchyPath = h.Path
					break
				}
			}
			if sel.HierarchyPath == "" {
				sel.HierarchyPath = ds.ProjectPath
			}
		}
	}
	return sel
}

func cloneStringMap(src map[string]string) map[string]string {
	if src == nil {
		return nil
	}
	dst := make(map[string]string, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func cloneSnapshotDataset(src SnapshotDataset) SnapshotDataset {
	dst := src
	dst.SUPaths = cloneStringMap(src.SUPaths)
	dst.HierarchyPaths = cloneStringMap(src.HierarchyPaths)
	if src.SUs != nil {
		dst.SUs = append([]SUInfo(nil), src.SUs...)
	}
	if src.Hierarchies != nil {
		dst.Hierarchies = append([]HierarchyInfo(nil), src.Hierarchies...)
	}
	return dst
}

func cloneSnapshotCatalog(src SnapshotCatalog) SnapshotCatalog {
	dst := src
	dst.SupportPaths = cloneStringMap(src.SupportPaths)
	if src.Datasets != nil {
		dst.Datasets = make([]SnapshotDataset, len(src.Datasets))
		for i, ds := range src.Datasets {
			dst.Datasets[i] = cloneSnapshotDataset(ds)
		}
	}
	return dst
}
