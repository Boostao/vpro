package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
)

// BuildOptions configures snapshot bundle creation via BuildSnapshot.
type BuildOptions struct {
	Source            string
	Out               string
	VLists            string
	SupportDir        string
	SnapshotID        string
	Label             string
	Redact            bool
	ConfirmUnredacted bool
	Force             bool
}

// VerifyResult summarizes a successful VerifyBundle run.
type VerifyResult struct {
	SnapshotID        string   `json:"snapshotId"`
	DatasetCount      int      `json:"datasetCount"`
	SupportFileCount  int      `json:"supportFileCount"`
	Redacted          bool     `json:"redacted"`
	RedactedPlotCount int      `json:"redactedPlotCount"`
	VerifiedFiles     []string `json:"verifiedFiles"`
	VerifiedDatasets  []string `json:"verifiedDatasets"`
}

var requiredSupportTables = map[string][]string{
	"VPro64": {"USysEnvTable", "USysVegTable", "USysSuTable", "USysHierarchyTable"},
	"VLists": {
		"USysAllSpecs", "USysTableOfLists", "MasterSiteUnitList", "USysMetadataTemplates",
		"USysZoneList", "USysMasterAudit", "USysSiteSeriesNames", "USysSppAttributes",
		"USysSppAttributeFieldList", "USysSppAttributeDescription",
	},
	"VUser":         {"USysUserSpp", "UserSiteUnitList", "USysSiteUnitAll", "USysPrefs"},
	"VMetaData":     {"ProjectMetadata", "ProjectMetaDataCodes"},
	"VMessageBoard": {"tblMessageBoard", "tblMessageList"},
}

var canonicalSupportFileNames = map[string]bool{
	"vpro64.db":        true,
	"vlists.db":        true,
	"vuser.db":         true,
	"vmetadata.db":     true,
	"vmessageboard.db": true,
	"vpics.db":         true,
}

var sqliteHeaderMagic = []byte("SQLite format 3\x00")

var requiredVegColumns = []string{
	"ID", "PlotNumber", "Species",
	"Cover1", "Cover2", "Cover3", "TotalA", "HeightA",
	"Cover4", "Cover5", "Cover5a", "Cover5b", "Cover5c", "TotalB", "HeightB",
	"Cover6", "Height6", "Cover7", "Cover8", "Cover9", "Collected",
}

// BuildSnapshot builds an immutable read-only BECMaster/VPro snapshot bundle without mutating source files.
func BuildSnapshot(ctx context.Context, opts BuildOptions) (*Manifest, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(opts.Source) == "" {
		return nil, errors.New("--source is required")
	}
	if strings.TrimSpace(opts.Out) == "" {
		return nil, errors.New("--out is required")
	}
	if !opts.Redact && !opts.ConfirmUnredacted {
		return nil, errors.New("refusing to build unredacted snapshot: pass BOTH --redact=false and --confirm-unredacted to explicitly confirm unredacted publication")
	}

	sourceAbs, err := filepath.Abs(opts.Source)
	if err != nil {
		return nil, fmt.Errorf("resolve --source %q: %w", opts.Source, err)
	}
	sourceInfo, err := os.Stat(sourceAbs)
	if err != nil {
		return nil, fmt.Errorf("stat --source %q: %w", sourceAbs, err)
	}

	outAbs, err := filepath.Abs(opts.Out)
	if err != nil {
		return nil, fmt.Errorf("resolve --out %q: %w", opts.Out, err)
	}
	if sameOrNestedPath(sourceAbs, outAbs) {
		return nil, fmt.Errorf("--out %q must not overlap --source %q", outAbs, sourceAbs)
	}
	if err := checkOutputDirBeforeStage(outAbs, opts.Force); err != nil {
		return nil, err
	}

	snapshotID := strings.TrimSpace(opts.SnapshotID)
	nowUTC := time.Now().UTC()
	if snapshotID == "" {
		snapshotID = "snapshot-" + nowUTC.Format("20060102T150405Z")
	}
	if !snapshotIDPattern.MatchString(snapshotID) {
		return nil, fmt.Errorf("invalid --snapshot-id %q (must match %s)", snapshotID, snapshotIDPattern.String())
	}

	// Stage inside a temporary sibling directory of --out (ensuring atomic/clean publish and zero partial output on error).
	if err := os.MkdirAll(filepath.Dir(outAbs), 0o755); err != nil {
		return nil, fmt.Errorf("create parent directory for --out: %w", err)
	}
	stageDir, err := os.MkdirTemp(filepath.Dir(outAbs), ".vpro-snapshot-stage-*")
	if err != nil {
		return nil, fmt.Errorf("create staging directory: %w", err)
	}
	cleanupStage := true
	defer func() {
		if cleanupStage {
			_ = os.RemoveAll(stageDir)
		}
	}()

	stageFamilyDir := filepath.Join(stageDir, vprocore.DatabaseFamilySubdir)
	stageProjectsDir := filepath.Join(stageDir, "projects")
	if err := os.MkdirAll(stageFamilyDir, 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(stageProjectsDir, 0o755); err != nil {
		return nil, err
	}

	// 1. Stage all 5 VP08 support databases without mutating any source files.
	supportDir := ""
	if strings.TrimSpace(opts.SupportDir) != "" {
		supportDir, err = filepath.Abs(opts.SupportDir)
		if err != nil {
			return nil, fmt.Errorf("resolve --support-dir: %w", err)
		}
	} else if sourceInfo.IsDir() {
		supportDir = sourceAbs
	}

	stagedSupport, err := stageSupportFamily(ctx, stageFamilyDir, opts.VLists, supportDir)
	if err != nil {
		return nil, err
	}

	// 2. Fail-closed Red/Blue-listed species metadata check BEFORE processing project DBs.
	var sensitiveSpecies map[string]struct{}
	redBlueSpeciesCount := 0
	if opts.Redact {
		sensitiveSpecies, err = RequireSensitiveSpecies(ctx, stagedSupport["VLists"], false)
		if err != nil {
			return nil, err
		}
		redBlueSpeciesCount = len(sensitiveSpecies)
	} else {
		if meta, loadErr := LoadSensitiveSpecies(ctx, stagedSupport["VLists"], false); loadErr == nil {
			redBlueSpeciesCount = len(meta.Codes)
		}
	}

	// 3. Stage source project (and optional sibling hierarchy) .db files without mutating sources.
	sourceDBs, err := collectSourceDBFiles(sourceAbs, sourceInfo)
	if err != nil {
		return nil, err
	}
	if len(sourceDBs) == 0 {
		return nil, fmt.Errorf("no .db files found in --source %q", sourceAbs)
	}

	type stagedProjectFile struct {
		fileName        string
		absPath         string
		relPath         string
		projects        []string
		redactedPerProj map[string]int
	}

	stagedProjectFiles := make([]stagedProjectFile, 0, len(sourceDBs))
	auxiliaryFiles := map[string]string{} // relPath -> absPath

	for _, srcDB := range sourceDBs {
		baseName := filepath.Base(srcDB)
		dstPath := filepath.Join(stageProjectsDir, baseName)
		if err := copySQLiteWithSidecars(srcDB, dstPath); err != nil {
			return nil, fmt.Errorf("stage source database %q: %w", srcDB, err)
		}

		// If the copied DB had WAL sidecars, replay/checkpoint them first in staging so reads see all frames.
		if err := checkpointStagedDB(ctx, dstPath); err != nil {
			return nil, fmt.Errorf("checkpoint staged database %q: %w", baseName, err)
		}

		infos, err := vprocore.InspectFileContext(ctx, dstPath)
		if err != nil {
			return nil, fmt.Errorf("inspect staged database %q: %w", baseName, err)
		}
		var compatProjects []string
		for _, info := range infos {
			if info.Compatible {
				compatProjects = append(compatProjects, info.Name)
			}
		}

		if len(compatProjects) == 0 {
			// Check if this is a standalone compatible hierarchy-only .db (valid in --source dir).
			hiers, hErr := discoverHierarchiesInDB(ctx, dstPath, "projects/"+baseName, false)
			if hErr == nil && len(hiers) > 0 {
				auxiliaryFiles["projects/"+baseName] = dstPath
				continue
			}
			if !sourceInfo.IsDir() {
				return nil, fmt.Errorf("source database %q contains no compatible VP08 projects", srcDB)
			}
			// Ignore unrelated .db files inside a directory source.
			_ = sqlutil.RemoveSQLiteWithSidecars(dstPath)
			continue
		}

		redactedCounts := map[string]int{}
		if opts.Redact {
			redactedCounts, err = RedactProjectDatabase(ctx, dstPath, compatProjects, sensitiveSpecies)
			if err != nil {
				return nil, fmt.Errorf("redact %q: %w", baseName, err)
			}
		}
		if _, err := StripProjectAudit(ctx, dstPath, compatProjects); err != nil {
			return nil, fmt.Errorf("strip audit rows in %q: %w", baseName, err)
		}

		stagedProjectFiles = append(stagedProjectFiles, stagedProjectFile{
			fileName:        baseName,
			absPath:         dstPath,
			relPath:         "projects/" + baseName,
			projects:        compatProjects,
			redactedPerProj: redactedCounts,
		})
	}

	if len(stagedProjectFiles) == 0 {
		return nil, fmt.Errorf("no compatible VP08 projects found in --source %q", sourceAbs)
	}

	// 4. Finalize EVERY published .db (all 5 support DBs + all project & auxiliary DBs) for immutable read-only mounts.
	for _, seed := range vprocore.DatabaseFamilySeeds {
		if err := finalizeImmutableSQLite(ctx, stagedSupport[seed.Name]); err != nil {
			return nil, fmt.Errorf("finalize support database %s: %w", seed.Name, err)
		}
	}
	for _, pf := range stagedProjectFiles {
		if err := finalizeImmutableSQLite(ctx, pf.absPath); err != nil {
			return nil, fmt.Errorf("finalize project database %s: %w", pf.fileName, err)
		}
	}
	for rel, abs := range auxiliaryFiles {
		if err := finalizeImmutableSQLite(ctx, abs); err != nil {
			return nil, fmt.Errorf("finalize auxiliary database %s: %w", rel, err)
		}
	}

	// 5. Discover compatible *_Hierarchy tables across all finalized DBs in projects/.
	allHierarchies, err := discoverAllHierarchiesInDir(ctx, stageProjectsDir, true)
	if err != nil {
		return nil, fmt.Errorf("discover hierarchies: %w", err)
	}

	// 6. Hash support files and compute StandardsStamp.
	supportSpecs := make(map[string]SupportFileSpec, len(vprocore.DatabaseFamilySeeds))
	for _, seed := range vprocore.DatabaseFamilySeeds {
		absPath := stagedSupport[seed.Name]
		sum, size, err := ComputeFileSHA256(absPath)
		if err != nil {
			return nil, fmt.Errorf("hash support database %s: %w", seed.Name, err)
		}
		supportSpecs[seed.Name] = SupportFileSpec{
			File:      vprocore.DatabaseFamilySubdir + "/" + seed.Name + ".db",
			SHA256:    sum,
			SizeBytes: size,
		}
	}

	auxSpecs := map[string]SupportFileSpec{}
	for rel, absPath := range auxiliaryFiles {
		sum, size, err := ComputeFileSHA256(absPath)
		if err != nil {
			return nil, fmt.Errorf("hash auxiliary database %s: %w", rel, err)
		}
		auxSpecs[filepath.Base(absPath)] = SupportFileSpec{
			File:      rel,
			SHA256:    sum,
			SizeBytes: size,
		}
	}

	becVersion, taxonomyVersion, lmh25SHA := LoadEmbeddedStandardsBase()
	vlistsCounts, err := readVListsTableCounts(ctx, stagedSupport["VLists"], true)
	if err != nil {
		return nil, fmt.Errorf("read VLists.db table counts: %w", err)
	}
	standards := StandardsStamp{
		BECVersion:          becVersion,
		TaxonomyVersion:     taxonomyVersion,
		LMH25PDF2023SHA256:  lmh25SHA,
		VListsSHA256:        supportSpecs["VLists"].SHA256,
		RedBlueSpeciesCount: redBlueSpeciesCount,
		TableCounts:         vlistsCounts,
	}

	// 7. Build DatasetSpec slice with plot counts, compatible SUs, hierarchies, and SHA-256.
	totalProjectCount := 0
	for _, pf := range stagedProjectFiles {
		totalProjectCount += len(pf.projects)
	}

	datasets := make([]DatasetSpec, 0, totalProjectCount)
	usedIDs := map[string]bool{}
	totalRedactedPlots := 0

	for _, pf := range stagedProjectFiles {
		sum, size, err := ComputeFileSHA256(pf.absPath)
		if err != nil {
			return nil, fmt.Errorf("hash project database %s: %w", pf.fileName, err)
		}
		sus, err := discoverSUsInDB(ctx, pf.absPath, pf.relPath, true)
		if err != nil {
			return nil, fmt.Errorf("discover SUs in %s: %w", pf.fileName, err)
		}

		for _, project := range pf.projects {
			plotCount, err := countProjectPlots(ctx, pf.absPath, project, true)
			if err != nil {
				return nil, fmt.Errorf("count plots for %s in %s: %w", project, pf.fileName, err)
			}
			dsID := uniqueDatasetID(project, pf.fileName, usedIDs)
			label := project
			if trimmedLabel := strings.TrimSpace(opts.Label); trimmedLabel != "" {
				if totalProjectCount == 1 {
					label = trimmedLabel
				} else {
					label = fmt.Sprintf("%s (%s)", trimmedLabel, project)
				}
			}
			redactedCount := pf.redactedPerProj[project]
			totalRedactedPlots += redactedCount

			datasets = append(datasets, DatasetSpec{
				ID:                dsID,
				Label:             label,
				Project:           project,
				File:              pf.relPath,
				SHA256:            sum,
				SizeBytes:         size,
				PlotCount:         plotCount,
				RedactedPlotCount: redactedCount,
				SUs:               slices.Clone(sus),
				Hierarchies:       slices.Clone(allHierarchies),
			})
		}
	}

	manifest := &Manifest{
		SchemaVersion:     ManifestSchemaVersion,
		SnapshotID:        snapshotID,
		PublishedAt:       nowUTC.Format(time.RFC3339),
		Redacted:          opts.Redact,
		RedactedPlotCount: totalRedactedPlots,
		Standards:         standards,
		SupportFiles:      supportSpecs,
		Datasets:          datasets,
	}
	if len(auxSpecs) > 0 {
		manifest.AuxiliaryFiles = auxSpecs
	}

	manifestPath := filepath.Join(stageDir, ManifestFilename)
	if err := WriteManifest(manifestPath, manifest); err != nil {
		return nil, fmt.Errorf("write %s: %w", ManifestFilename, err)
	}

	// 8. Self-verify the staged bundle before publishing into --out.
	if _, err := VerifyBundle(ctx, stageDir); err != nil {
		return nil, fmt.Errorf("self-verify staged bundle failed: %w", err)
	}

	// Normalize permissions so read-only mounts with non-root container UIDs can read cleanly.
	if err := chmodBundleReadable(stageDir); err != nil {
		return nil, fmt.Errorf("set bundle permissions: %w", err)
	}

	// 9. Publish staged directory to --out.
	if err := publishStageToOut(stageDir, outAbs, opts.Force); err != nil {
		return nil, fmt.Errorf("publish bundle to %q: %w", outAbs, err)
	}
	cleanupStage = false
	return manifest, nil
}
