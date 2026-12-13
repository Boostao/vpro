package pictures

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/google/uuid"
	"golang.org/x/image/webp"
)

const (
	bulkPhotoBatchTable       = "__VPRO_BulkPhotoImportBatches"
	bulkPhotoIdentityTable    = "__VPRO_BulkPhotoImportIdentity"
	bulkPhotoBatchTableSQL    = `CREATE TABLE IF NOT EXISTS "__VPRO_BulkPhotoImportBatches"("BatchID" TEXT PRIMARY KEY,"UndoGroupID" TEXT NOT NULL,"Created" TEXT NOT NULL,"Project" TEXT NOT NULL,"Actor" TEXT NOT NULL,"FolderPath" TEXT NOT NULL,"ItemCount" INTEGER NOT NULL,"ItemsJSON" TEXT NOT NULL,"UndoneAt" TEXT)`
	bulkPhotoIdentityTableSQL = `CREATE TABLE IF NOT EXISTS "__VPRO_BulkPhotoImportIdentity"("ID" INTEGER PRIMARY KEY,"BatchID" TEXT NOT NULL)`
)

// BulkPhotoCandidate describes one scanned image matched to a project plot.
type BulkPhotoCandidate struct {
	SourcePath      string `json:"sourcePath"`
	RelativePath    string `json:"relativePath"`
	FileName        string `json:"fileName"`
	FolderPath      string `json:"folderPath,omitempty"`
	PlotNumber      string `json:"plotNumber"`
	SequenceLabel   string `json:"sequenceLabel,omitempty"`
	MatchKind       string `json:"matchKind"` // "exact" | "case_insensitive"
	Comment         string `json:"comment,omitempty"`
	MIME            string `json:"mime"`
	Width           int    `json:"width"`
	Height          int    `json:"height"`
	FileSize        int64  `json:"fileSize"`
	SHA256          string `json:"sha256"`
	DuplicateReason string `json:"duplicateReason,omitempty"`
}

// BulkPhotoUnmatched describes one scanned image (or rejected symlink) that could not be matched.
type BulkPhotoUnmatched struct {
	SourcePath     string `json:"sourcePath"`
	RelativePath   string `json:"relativePath"`
	FileName       string `json:"fileName"`
	ParsedPlotHint string `json:"parsedPlotHint,omitempty"`
	Reason         string `json:"reason"`
}

// BulkPhotoScanResult is the read-only preview returned by ScanBulkPhotoFolder before any write occurs.
type BulkPhotoScanResult struct {
	FolderPath        string               `json:"folderPath"`
	Project           string               `json:"project"`
	Recursive         bool                 `json:"recursive"`
	TotalFilesScanned int                  `json:"totalFilesScanned"`
	Matched           []BulkPhotoCandidate `json:"matched"`
	AlreadyImported   []BulkPhotoCandidate `json:"alreadyImported"`
	Unmatched         []BulkPhotoUnmatched `json:"unmatched"`
}

// BulkPhotoImportOptions configures optional metadata/storage policies for ImportBulkPhotos.
type BulkPhotoImportOptions struct {
	Actor           string
	AuditStrength   *int   // defaults to 3 (Edit, Add & Delete) when nil
	TargetImagesDir string // when non-empty, copies validated files into this dir and stores PicDir="Default"
	AllowedRootDir  string // optional explicit folder root boundary for symlink/path-traversal containment
}

// BulkPhotoImportError describes a validation or import error for a specific candidate.
type BulkPhotoImportError struct {
	SourcePath string `json:"sourcePath"`
	FileName   string `json:"fileName"`
	PlotNumber string `json:"plotNumber,omitempty"`
	Message    string `json:"message"`
}

// BulkPhotoImportedItem describes one photo committed to tblVPics during a bulk import.
type BulkPhotoImportedItem struct {
	ID             int64  `json:"id"`
	PlotNumber     string `json:"plotNumber"`
	PicDir         string `json:"picDir"`
	PicName        string `json:"picName"`
	Comment        string `json:"comment,omitempty"`
	SHA256         string `json:"sha256"`
	Width          int    `json:"width"`
	Height         int    `json:"height"`
	CopiedFilePath string `json:"-"`
}

// BulkPhotoImportResult summarizes the atomic commit outcome of ImportBulkPhotos.
type BulkPhotoImportResult struct {
	BatchID       string                  `json:"batchId,omitempty"`
	UndoGroupID   string                  `json:"undoGroupId,omitempty"`
	Project       string                  `json:"project"`
	ImportedCount int                     `json:"importedCount"`
	SkippedCount  int                     `json:"skippedCount"`
	Imported      []BulkPhotoImportedItem `json:"imported"`
	Errors        []BulkPhotoImportError  `json:"errors"`
}

// BulkPhotoUndoResult summarizes the rollback of a previously imported photo batch.
type BulkPhotoUndoResult struct {
	BatchID      string `json:"batchId"`
	UndoGroupID  string `json:"undoGroupId"`
	RemovedCount int    `json:"removedCount"`
}

// ScanBulkPhotoFolder safely scans folderPath for field photos matching the classic
// PlotNumber-1.jpg / PlotNumber_1.jpg / PlotNumber.jpg naming convention against the
// project's <Project>_Env table, flagging already-attached photos without modifying any database.
func ScanBulkPhotoFolder(
	ctx context.Context,
	projectDB, picsDB *sql.DB,
	folderPath string,
	recursive bool,
) (*BulkPhotoScanResult, error) {
	if ctx == nil {
		return nil, errors.New("bulk photo scan requires a request context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if projectDB == nil {
		return nil, errors.New("bulk photo scan requires an open project database")
	}
	projectPrefix, err := detectSingleProjectPrefix(ctx, projectDB)
	if err != nil {
		return nil, err
	}
	return ScanBulkPhotoFolderForProject(ctx, projectDB, picsDB, projectPrefix, folderPath, recursive)
}

// ScanBulkPhotoFolderForProject scans folderPath for field photos matching plots in
// <projectPrefix>_Env and checks duplicates against picsDB (tblVPics) without writing anything.
func ScanBulkPhotoFolderForProject(
	ctx context.Context,
	projectDB, picsDB *sql.DB,
	projectPrefix, folderPath string,
	recursive bool,
) (*BulkPhotoScanResult, error) {
	if ctx == nil {
		return nil, errors.New("bulk photo scan requires a request context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if projectDB == nil || picsDB == nil {
		return nil, errors.New("bulk photo scan requires open project and picture databases")
	}
	if !vprocore.ProjectNamePattern.MatchString(projectPrefix) {
		return nil, fmt.Errorf("invalid project prefix %q", projectPrefix)
	}
	canonicalRoot, err := resolveBulkPhotoRootDir(folderPath)
	if err != nil {
		return nil, err
	}

	envPlots, err := loadEnvPlotIndex(ctx, projectDB, projectPrefix)
	if err != nil {
		return nil, err
	}
	existingPics, err := loadExistingPictureIndex(ctx, picsDB)
	if err != nil {
		return nil, err
	}

	result := &BulkPhotoScanResult{
		FolderPath:      canonicalRoot,
		Project:         projectPrefix,
		Recursive:       recursive,
		Matched:         []BulkPhotoCandidate{},
		AlreadyImported: []BulkPhotoCandidate{},
		Unmatched:       []BulkPhotoUnmatched{},
	}

	// Track intra-scan duplicates so confirming a scan never imports duplicate filenames/hashes for one plot.
	seenPlotNames := map[string]map[string]bool{}
	seenPlotHashes := map[string]map[string]bool{}
	visitedDirs := map[string]bool{canonicalRoot: true}

	var walkDir func(currentDir string) error
	walkDir = func(currentDir string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries, readErr := os.ReadDir(currentDir)
		if readErr != nil {
			return fmt.Errorf("read photo folder %q: %w", currentDir, readErr)
		}
		// os.ReadDir already returns entries sorted by filename; keep deterministic order explicitly.
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })

		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			name := entry.Name()
			if strings.HasPrefix(name, ".") {
				// Ignore hidden files and hidden directories (.DS_Store, .git, .thumbnails, etc.).
				continue
			}
			fullPath := filepath.Join(currentDir, name)
			relPath, relErr := filepath.Rel(canonicalRoot, fullPath)
			if relErr != nil {
				relPath = name
			}
			relPath = filepath.ToSlash(relPath)

			linfo, lErr := os.Lstat(fullPath)
			if lErr != nil {
				if isSupportedBulkPhotoExt(name) {
					result.TotalFilesScanned++
					result.Unmatched = append(result.Unmatched, BulkPhotoUnmatched{
						SourcePath:   fullPath,
						RelativePath: relPath,
						FileName:     name,
						Reason:       "file could not be inspected",
					})
				}
				continue
			}

			isSymlink := linfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0
			resolvedPath := fullPath
			targetInfo := linfo
			if isSymlink {
				resolved, evalErr := filepath.EvalSymlinks(fullPath)
				if evalErr != nil || !isPathWithinRoot(canonicalRoot, resolved) {
					// Reject any symlink escaping the selected folder root!
					if isSupportedBulkPhotoExt(name) {
						result.TotalFilesScanned++
						result.Unmatched = append(result.Unmatched, BulkPhotoUnmatched{
							SourcePath:   fullPath,
							RelativePath: relPath,
							FileName:     name,
							Reason:       "symlink escapes selected folder",
						})
					}
					continue
				}
				sinfo, sErr := os.Stat(resolved)
				if sErr != nil {
					if isSupportedBulkPhotoExt(name) {
						result.TotalFilesScanned++
						result.Unmatched = append(result.Unmatched, BulkPhotoUnmatched{
							SourcePath:   fullPath,
							RelativePath: relPath,
							FileName:     name,
							Reason:       "symlink target is unavailable",
						})
					}
					continue
				}
				resolvedPath = resolved
				targetInfo = sinfo
			}

			if targetInfo.IsDir() {
				if recursive {
					if visitedDirs[resolvedPath] {
						continue
					}
					visitedDirs[resolvedPath] = true
					if err := walkDir(resolvedPath); err != nil {
						return err
					}
				}
				continue
			}

			if !targetInfo.Mode().IsRegular() {
				continue
			}
			if !isSupportedBulkPhotoExt(name) {
				// Ignore non-image files cleanly.
				continue
			}

			result.TotalFilesScanned++
			if err := validatePictureFilename(name); err != nil {
				result.Unmatched = append(result.Unmatched, BulkPhotoUnmatched{
					SourcePath:   resolvedPath,
					RelativePath: relPath,
					FileName:     name,
					Reason:       err.Error(),
				})
				continue
			}

			plotNum, seqLabel, matchKind, hint, matchReason := envPlots.matchFilename(name)
			if plotNum == "" {
				result.Unmatched = append(result.Unmatched, BulkPhotoUnmatched{
					SourcePath:     resolvedPath,
					RelativePath:   relPath,
					FileName:       name,
					ParsedPlotHint: hint,
					Reason:         matchReason,
				})
				continue
			}

			meta, imgErr := inspectBulkPhotoFile(ctx, resolvedPath, canonicalRoot, false)
			if imgErr != nil {
				result.Unmatched = append(result.Unmatched, BulkPhotoUnmatched{
					SourcePath:     resolvedPath,
					RelativePath:   relPath,
					FileName:       name,
					ParsedPlotHint: plotNum,
					Reason:         imgErr.Error(),
				})
				continue
			}

			cand := BulkPhotoCandidate{
				SourcePath:    resolvedPath,
				RelativePath:  relPath,
				FileName:      name,
				FolderPath:    canonicalRoot,
				PlotNumber:    plotNum,
				SequenceLabel: seqLabel,
				MatchKind:     matchKind,
				Comment:       seqLabel,
				MIME:          meta.mime,
				Width:         meta.width,
				Height:        meta.height,
				FileSize:      meta.fileSize,
				SHA256:        meta.sha256Hex,
			}

			if dupReason := existingPics.duplicateReason(plotNum, name, meta.sha256Hex); dupReason != "" {
				cand.DuplicateReason = dupReason
				result.AlreadyImported = append(result.AlreadyImported, cand)
				continue
			}

			lowerName := strings.ToLower(name)
			if seenPlotNames[plotNum][lowerName] {
				cand.DuplicateReason = fmt.Sprintf("duplicate filename %q for plot %s in selected folder", name, plotNum)
				result.AlreadyImported = append(result.AlreadyImported, cand)
				continue
			}
			if seenPlotHashes[plotNum][meta.sha256Hex] {
				cand.DuplicateReason = fmt.Sprintf("duplicate image content for plot %s in selected folder", plotNum)
				result.AlreadyImported = append(result.AlreadyImported, cand)
				continue
			}
			if seenPlotNames[plotNum] == nil {
				seenPlotNames[plotNum] = map[string]bool{}
			}
			if seenPlotHashes[plotNum] == nil {
				seenPlotHashes[plotNum] = map[string]bool{}
			}
			seenPlotNames[plotNum][lowerName] = true
			seenPlotHashes[plotNum][meta.sha256Hex] = true

			result.Matched = append(result.Matched, cand)
		}
		return nil
	}

	if err := walkDir(canonicalRoot); err != nil {
		return nil, err
	}
	return result, nil
}

// ImportBulkPhotos re-validates every confirmed photo candidate (path containment,
// symlink safety, image decoding/hashing, and literal TEXT PlotNumber existence),
// commits new tblVPics rows and a durable batch undo record inside BEGIN IMMEDIATE,
// and appends canonical <projectPrefix>_Audit entries atomically.
func ImportBulkPhotos(
	ctx context.Context,
	projectDB, picsDB *sql.DB,
	projectPrefix string,
	confirmed []BulkPhotoCandidate,
	opts ...BulkPhotoImportOptions,
) (*BulkPhotoImportResult, error) {
	if ctx == nil {
		return nil, errors.New("bulk photo import requires a request context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if projectDB == nil || picsDB == nil {
		return nil, errors.New("bulk photo import requires open project and picture databases")
	}
	if !vprocore.ProjectNamePattern.MatchString(projectPrefix) {
		return nil, fmt.Errorf("invalid project prefix %q", projectPrefix)
	}

	var opt BulkPhotoImportOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	actor := strings.TrimSpace(opt.Actor)
	if actor == "" {
		actor = "User"
	}
	if strings.ContainsRune(actor, 0) {
		return nil, errors.New("bulk photo import actor contains NUL")
	}
	if err := vprocore.ValidateChildPhysicalText("Bulk photo import actor", actor, 255); err != nil {
		return nil, err
	}
	auditStrength := 3
	if opt.AuditStrength != nil {
		auditStrength = *opt.AuditStrength
	}
	if auditStrength < 0 || auditStrength > 3 {
		return nil, fmt.Errorf("invalid audit strength %d; expected 0..3", auditStrength)
	}

	var canonicalAllowedRoot string
	if strings.TrimSpace(opt.AllowedRootDir) != "" {
		var err error
		canonicalAllowedRoot, err = resolveBulkPhotoRootDir(opt.AllowedRootDir)
		if err != nil {
			return nil, fmt.Errorf("allowed root directory: %w", err)
		}
	}
	var canonicalTargetImagesDir string
	if strings.TrimSpace(opt.TargetImagesDir) != "" {
		var err error
		canonicalTargetImagesDir, err = resolveBulkPhotoRootDir(opt.TargetImagesDir)
		if err != nil {
			return nil, fmt.Errorf("target images directory: %w", err)
		}
	}

	result := &BulkPhotoImportResult{
		Project:  projectPrefix,
		Imported: []BulkPhotoImportedItem{},
		Errors:   []BulkPhotoImportError{},
	}
	if len(confirmed) == 0 {
		return result, nil
	}

	// Phase 1: Validate every candidate's path, containment, PlotNumber format, and full image stream
	// BEFORE acquiring any database write lock (retaining only metadata, never raw image bytes).
	type preparedCandidate struct {
		candidate    BulkPhotoCandidate
		resolvedPath string
		boundaryRoot string
		fileName     string
		picDir       string
		comment      string
		meta         bulkPhotoImageMeta
	}
	prepared := make([]preparedCandidate, 0, len(confirmed))
	for _, cand := range confirmed {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		plot := cand.PlotNumber
		fileName := cand.FileName
		if fileName == "" && cand.SourcePath != "" {
			fileName = filepath.Base(cand.SourcePath)
		}
		recordErr := func(msg string) {
			result.Errors = append(result.Errors, BulkPhotoImportError{
				SourcePath: cand.SourcePath,
				FileName:   fileName,
				PlotNumber: plot,
				Message:    msg,
			})
		}

		if plot == "" || strings.ContainsRune(plot, 0) {
			recordErr("plot number is required")
			continue
		}
		if err := vprocore.ValidateChildPhysicalText("PlotNumber", plot, 7); err != nil {
			recordErr(err.Error())
			continue
		}
		resolvedPath, boundaryRoot, err := validateBulkImportSourcePath(cand.SourcePath, cand.FolderPath, canonicalAllowedRoot)
		if err != nil {
			recordErr(err.Error())
			continue
		}
		actualName := filepath.Base(resolvedPath)
		if !isSupportedBulkPhotoExt(actualName) {
			recordErr("unsupported image file extension; expected .jpg, .jpeg, .png, or .webp")
			continue
		}
		if err := validatePictureFilename(actualName); err != nil {
			recordErr(err.Error())
			continue
		}
		if err := vprocore.ValidateChildPhysicalText("Picture.PicName", actualName, 255); err != nil {
			recordErr(err.Error())
			continue
		}

		picDir := filepath.Dir(resolvedPath) + string(os.PathSeparator)
		if canonicalTargetImagesDir == "" {
			if err := vprocore.ValidateChildPhysicalText("Picture.PicDir", picDir, 255); err != nil {
				recordErr(err.Error())
				continue
			}
		}

		comment := strings.TrimSpace(cand.Comment)
		if comment != "" {
			if strings.ContainsRune(comment, 0) {
				recordErr("picture comment contains NUL")
				continue
			}
			if err := vprocore.ValidateChildPhysicalText("Picture.PicComment", comment, 255); err != nil {
				recordErr(err.Error())
				continue
			}
		}

		meta, err := inspectBulkPhotoFile(ctx, resolvedPath, boundaryRoot, true)
		if err != nil {
			recordErr(err.Error())
			continue
		}
		if cand.SHA256 != "" && !strings.EqualFold(cand.SHA256, meta.sha256Hex) {
			recordErr("image file changed since preview scan; rescan folder before importing")
			continue
		}

		prepared = append(prepared, preparedCandidate{
			candidate:    cand,
			resolvedPath: resolvedPath,
			boundaryRoot: boundaryRoot,
			fileName:     actualName,
			picDir:       picDir,
			comment:      comment,
			meta:         meta,
		})
	}
	if len(result.Errors) > 0 {
		return result, fmt.Errorf("bulk photo import rejected %d file(s): %s", len(result.Errors), result.Errors[0].Message)
	}

	// Phase 2: Acquire explicit BEGIN IMMEDIATE transactions on projectDB and picsDB.
	// Execute all DB writes before committing either transaction so any failure rolls back atomically.
	var stagedFiles []string
	cleanupStagedFiles := func() {
		for _, p := range stagedFiles {
			_ = os.Remove(p)
		}
	}

	txCtx := context.WithoutCancel(ctx)
	projConn, err := projectDB.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("acquire project database connection: %w", err)
	}
	defer func() { _ = projConn.Close() }()

	if _, err := projConn.ExecContext(txCtx, `BEGIN IMMEDIATE`); err != nil {
		return nil, fmt.Errorf("begin project immediate transaction: %w", err)
	}
	projCommitted := false
	defer func() {
		if !projCommitted {
			_, _ = projConn.ExecContext(context.Background(), `ROLLBACK`)
		}
	}()

	var picsConn *sql.Conn
	sameDB := projectDB == picsDB
	picsCommitted := false
	if sameDB {
		picsConn = projConn
	} else {
		picsConn, err = picsDB.Conn(ctx)
		if err != nil {
			return nil, fmt.Errorf("acquire picture library connection: %w", err)
		}
		defer func() { _ = picsConn.Close() }()
		if _, err := picsConn.ExecContext(txCtx, `BEGIN IMMEDIATE`); err != nil {
			return nil, fmt.Errorf("begin picture library immediate transaction: %w", err)
		}
		defer func() {
			if !picsCommitted {
				_, _ = picsConn.ExecContext(context.Background(), `ROLLBACK`)
			}
		}()
	}

	// Re-validate tblVPics schema inside BEGIN IMMEDIATE.
	if err := validateBulkPicsSchemaConn(ctx, picsConn); err != nil {
		return nil, err
	}

	// Re-read authoritative literal TEXT PlotNumbers inside projectDB BEGIN IMMEDIATE.
	envPlots, err := loadEnvPlotIndexConn(ctx, projConn, projectPrefix)
	if err != nil {
		return nil, err
	}
	for _, item := range prepared {
		if !envPlots.exact[item.candidate.PlotNumber] {
			result.Errors = append(result.Errors, BulkPhotoImportError{
				SourcePath: item.candidate.SourcePath,
				FileName:   item.fileName,
				PlotNumber: item.candidate.PlotNumber,
				Message:    fmt.Sprintf("plot %q does not exist in %s_Env", item.candidate.PlotNumber, projectPrefix),
			})
		}
	}
	if len(result.Errors) > 0 {
		return result, fmt.Errorf("bulk photo import rolled back: %s", result.Errors[0].Message)
	}

	// Ensure technical bulk batch/identity tables exist in picsDB.
	if _, err := picsConn.ExecContext(ctx, bulkPhotoBatchTableSQL); err != nil {
		return nil, fmt.Errorf("ensure bulk photo batch table: %w", err)
	}
	if _, err := picsConn.ExecContext(ctx, bulkPhotoIdentityTableSQL); err != nil {
		return nil, fmt.Errorf("ensure bulk photo identity table: %w", err)
	}

	// Re-check duplicates inside BEGIN IMMEDIATE so concurrent/re-run imports stay idempotent.
	existingPics, err := loadExistingPictureIndexConn(ctx, picsConn)
	if err != nil {
		return nil, err
	}

	toInsert := make([]preparedCandidate, 0, len(prepared))
	batchPlotNames := map[string]map[string]bool{}
	batchPlotHashes := map[string]map[string]bool{}
	for _, item := range prepared {
		plot := item.candidate.PlotNumber
		lowerName := strings.ToLower(item.fileName)
		if existingPics.duplicateReason(plot, item.fileName, item.meta.sha256Hex) != "" ||
			batchPlotNames[plot][lowerName] || batchPlotHashes[plot][item.meta.sha256Hex] {
			result.SkippedCount++
			continue
		}
		if batchPlotNames[plot] == nil {
			batchPlotNames[plot] = map[string]bool{}
		}
		if batchPlotHashes[plot] == nil {
			batchPlotHashes[plot] = map[string]bool{}
		}
		batchPlotNames[plot][lowerName] = true
		batchPlotHashes[plot][item.meta.sha256Hex] = true
		toInsert = append(toInsert, item)
	}

	if len(toInsert) == 0 {
		if !sameDB {
			if _, err := picsConn.ExecContext(txCtx, `COMMIT`); err != nil {
				return nil, err
			}
			picsCommitted = true
		}
		if _, err := projConn.ExecContext(txCtx, `COMMIT`); err != nil {
			return nil, err
		}
		projCommitted = true
		return result, nil
	}

	batchID := uuid.NewString()
	undoGroupID := uuid.NewString()
	nowRFC3339 := time.Now().UTC().Format(time.RFC3339Nano)
	nowAudit := time.Now().Format("2006-01-02 15:04:05")

	folderLabel := canonicalAllowedRoot
	if folderLabel == "" && len(toInsert) > 0 {
		if toInsert[0].candidate.FolderPath != "" {
			folderLabel = toInsert[0].candidate.FolderPath
		} else {
			folderLabel = filepath.Dir(toInsert[0].resolvedPath)
		}
	}

	nextID, err := nextMonotonicBulkPhotoID(ctx, picsConn)
	if err != nil {
		return nil, err
	}

	importedItems := make([]BulkPhotoImportedItem, 0, len(toInsert))
	for _, item := range toInsert {
		if err := ctx.Err(); err != nil {
			cleanupStagedFiles()
			return nil, err
		}
		if nextID > math.MaxInt32 {
			cleanupStagedFiles()
			return nil, errors.New("picture ID space exhausted")
		}
		id := nextID
		nextID++

		picDir := item.picDir
		picName := item.fileName
		var copiedPath string

		if canonicalTargetImagesDir != "" {
			destName, createdPath, copyErr := stageImageIntoTargetDir(
				ctx,
				canonicalTargetImagesDir,
				item.resolvedPath,
				item.boundaryRoot,
				item.fileName,
				item.meta.fileSize,
				item.meta.sha256Hex,
			)
			if copyErr != nil {
				cleanupStagedFiles()
				return nil, fmt.Errorf("store photo %q in images directory: %w", item.fileName, copyErr)
			}
			if createdPath != "" {
				stagedFiles = append(stagedFiles, createdPath)
				copiedPath = createdPath
			}
			picDir = "Default"
			picName = destName
		}

		if _, err := picsConn.ExecContext(ctx,
			`INSERT INTO "`+bulkPhotoIdentityTable+`" ("ID","BatchID") VALUES (?,?)`,
			id, batchID,
		); err != nil {
			cleanupStagedFiles()
			return nil, fmt.Errorf("reserve picture ID %d: %w", id, err)
		}

		var commentArg any
		if item.comment != "" {
			commentArg = item.comment
		}
		res, err := picsConn.ExecContext(ctx,
			`INSERT INTO tblVPics("ID","PicDir","PicName","PlotNumber","PicComment") VALUES (?,?,?,?,?)`,
			id, picDir, picName, item.candidate.PlotNumber, commentArg,
		)
		if err != nil {
			cleanupStagedFiles()
			return nil, fmt.Errorf("insert tblVPics row for %q: %w", picName, err)
		}
		if affected, aErr := res.RowsAffected(); aErr != nil || affected != 1 {
			cleanupStagedFiles()
			return nil, errors.Join(aErr, errors.New("bulk photo import expected exactly one inserted tblVPics row"))
		}

		importedItems = append(importedItems, BulkPhotoImportedItem{
			ID:             id,
			PlotNumber:     item.candidate.PlotNumber,
			PicDir:         picDir,
			PicName:        picName,
			Comment:        item.comment,
			SHA256:         item.meta.sha256Hex,
			Width:          item.meta.width,
			Height:         item.meta.height,
			CopiedFilePath: copiedPath,
		})
	}

	itemsJSON, err := json.Marshal(importedItems)
	if err != nil {
		cleanupStagedFiles()
		return nil, err
	}
	if _, err := picsConn.ExecContext(ctx,
		`INSERT INTO "`+bulkPhotoBatchTable+`" ("BatchID","UndoGroupID","Created","Project","Actor","FolderPath","ItemCount","ItemsJSON","UndoneAt")
		 VALUES (?,?,?,?,?,?,?,?,NULL)`,
		batchID, undoGroupID, nowRFC3339, projectPrefix, actor, folderLabel, len(importedItems), string(itemsJSON),
	); err != nil {
		cleanupStagedFiles()
		return nil, fmt.Errorf("record bulk photo undo batch: %w", err)
	}

	// Write canonical <projectPrefix>_Audit entries BEFORE committing picsDB so an audit failure
	// atomically rolls back BOTH databases and cleans up staged image files!
	if auditStrength >= 2 {
		auditStmt, err := vprocore.PrepareProjectAuditStmt(ctx, projConn, "", projectPrefix)
		if err != nil {
			cleanupStagedFiles()
			return nil, fmt.Errorf("prepare %s_Audit writer: %w", projectPrefix, err)
		}
		defer func() { _ = auditStmt.Close() }()

		for _, imp := range importedItems {
			plotCopy := imp.PlotNumber
			idCopy := imp.ID
			afterVal := fmt.Sprintf("%s [batch:%s]", imp.PicName, batchID)
			if _, err := vprocore.ExecPreparedAudit(ctx, auditStmt, vprocore.AuditWriteEntry{
				Project:    projectPrefix,
				User:       actor,
				PlotNumber: &plotCopy,
				Table:      "tblVPics",
				EditField:  vprocore.AuditString("PicName"),
				EditWhen:   nowAudit,
				BeforeEdit: nil,
				AfterEdit:  afterVal,
				Restore:    0,
				Flag:       0,
				ID:         &idCopy,
			}); err != nil {
				cleanupStagedFiles()
				return nil, fmt.Errorf("record %s_Audit entry for plot %q: %w", projectPrefix, imp.PlotNumber, err)
			}
		}
	}

	if err := ctx.Err(); err != nil {
		cleanupStagedFiles()
		return nil, err
	}

	if !sameDB {
		if _, err := picsConn.ExecContext(txCtx, `COMMIT`); err != nil {
			cleanupStagedFiles()
			return nil, fmt.Errorf("commit picture library transaction: %w", err)
		}
		picsCommitted = true
	}
	if _, err := projConn.ExecContext(txCtx, `COMMIT`); err != nil {
		if sameDB {
			cleanupStagedFiles()
		}
		return nil, fmt.Errorf("commit project audit transaction: %w", err)
	}
	projCommitted = true

	result.BatchID = batchID
	result.UndoGroupID = undoGroupID
	result.ImportedCount = len(importedItems)
	result.Imported = importedItems
	return result, nil
}

// UndoBulkPhotoImport reverts a previously committed bulk photo import batch atomically
// inside BEGIN IMMEDIATE while preserving monotonic ID reservations so deleted IDs are never reused.
func UndoBulkPhotoImport(
	ctx context.Context,
	projectDB, picsDB *sql.DB,
	projectPrefix, batchID string,
	opts ...BulkPhotoImportOptions,
) (*BulkPhotoUndoResult, error) {
	if ctx == nil {
		return nil, errors.New("bulk photo undo requires a request context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if projectDB == nil || picsDB == nil {
		return nil, errors.New("bulk photo undo requires open project and picture databases")
	}
	if !vprocore.ProjectNamePattern.MatchString(projectPrefix) {
		return nil, fmt.Errorf("invalid project prefix %q", projectPrefix)
	}
	if strings.TrimSpace(batchID) == "" || strings.ContainsRune(batchID, 0) {
		return nil, errors.New("bulk photo undo requires a valid batchId")
	}

	var opt BulkPhotoImportOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	actor := strings.TrimSpace(opt.Actor)
	if actor == "" {
		actor = "User"
	}
	auditStrength := 3
	if opt.AuditStrength != nil {
		auditStrength = *opt.AuditStrength
	}

	txCtx := context.WithoutCancel(ctx)
	projConn, err := projectDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = projConn.Close() }()
	if _, err := projConn.ExecContext(txCtx, `BEGIN IMMEDIATE`); err != nil {
		return nil, err
	}
	projCommitted := false
	defer func() {
		if !projCommitted {
			_, _ = projConn.ExecContext(context.Background(), `ROLLBACK`)
		}
	}()

	var picsConn *sql.Conn
	sameDB := projectDB == picsDB
	picsCommitted := false
	if sameDB {
		picsConn = projConn
	} else {
		picsConn, err = picsDB.Conn(ctx)
		if err != nil {
			return nil, err
		}
		defer func() { _ = picsConn.Close() }()
		if _, err := picsConn.ExecContext(txCtx, `BEGIN IMMEDIATE`); err != nil {
			return nil, err
		}
		defer func() {
			if !picsCommitted {
				_, _ = picsConn.ExecContext(context.Background(), `ROLLBACK`)
			}
		}()
	}

	if err := validateBulkPicsSchemaConn(ctx, picsConn); err != nil {
		return nil, err
	}
	var batchTableExists int
	if err := picsConn.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name COLLATE BINARY=?`,
		bulkPhotoBatchTable,
	).Scan(&batchTableExists); err != nil || batchTableExists != 1 {
		return nil, fmt.Errorf("bulk photo import batch %q was not found", batchID)
	}

	var (
		undoGroupID, storedProject, itemsJSON string
		undoneAt                              sql.NullString
	)
	if err := picsConn.QueryRowContext(ctx,
		`SELECT "UndoGroupID","Project","ItemsJSON","UndoneAt" FROM "`+bulkPhotoBatchTable+`" WHERE "BatchID" = ?`,
		batchID,
	).Scan(&undoGroupID, &storedProject, &itemsJSON, &undoneAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("bulk photo import batch %q was not found", batchID)
		}
		return nil, err
	}
	if storedProject != projectPrefix {
		return nil, fmt.Errorf("bulk photo import batch %q belongs to project %q, not %q", batchID, storedProject, projectPrefix)
	}
	if undoneAt.Valid && strings.TrimSpace(undoneAt.String) != "" {
		return nil, fmt.Errorf("bulk photo import batch %q was already undone", batchID)
	}

	var items []BulkPhotoImportedItem
	if err := json.Unmarshal([]byte(itemsJSON), &items); err != nil {
		return nil, fmt.Errorf("corrupt bulk photo batch metadata: %w", err)
	}

	removed := 0
	nowAudit := time.Now().Format("2006-01-02 15:04:05")
	var auditStmt *sql.Stmt
	if auditStrength >= 3 {
		auditStmt, err = vprocore.PrepareProjectAuditStmt(ctx, projConn, "", projectPrefix)
		if err != nil {
			return nil, fmt.Errorf("prepare %s_Audit undo writer: %w", projectPrefix, err)
		}
		defer func() { _ = auditStmt.Close() }()
	}

	for _, item := range items {
		res, err := picsConn.ExecContext(ctx,
			`DELETE FROM tblVPics WHERE typeof("ID")='integer' AND "ID"=? AND typeof("PlotNumber")='text' AND CAST("PlotNumber" AS BLOB)=CAST(? AS BLOB)`,
			item.ID, item.PlotNumber,
		)
		if err != nil {
			return nil, fmt.Errorf("undo tblVPics row %d: %w", item.ID, err)
		}
		affected, aErr := res.RowsAffected()
		if aErr != nil {
			return nil, aErr
		}
		if affected > 0 {
			removed += int(affected)
			if auditStmt != nil {
				plotCopy := item.PlotNumber
				idCopy := item.ID
				beforeVal := fmt.Sprintf("%s [batch:%s]", item.PicName, batchID)
				if _, err := vprocore.ExecPreparedAudit(ctx, auditStmt, vprocore.AuditWriteEntry{
					Project:    projectPrefix,
					User:       actor,
					PlotNumber: &plotCopy,
					Table:      "tblVPics",
					EditField:  vprocore.AuditString("PicName"),
					EditWhen:   nowAudit,
					BeforeEdit: beforeVal,
					AfterEdit:  nil,
					Restore:    0,
					Flag:       0,
					ID:         &idCopy,
				}); err != nil {
					return nil, fmt.Errorf("record %s_Audit undo entry: %w", projectPrefix, err)
				}
			}
		}
	}

	if _, err := picsConn.ExecContext(ctx,
		`UPDATE "`+bulkPhotoBatchTable+`" SET "UndoneAt"=? WHERE "BatchID"=?`,
		time.Now().UTC().Format(time.RFC3339Nano), batchID,
	); err != nil {
		return nil, err
	}

	if !sameDB {
		if _, err := picsConn.ExecContext(txCtx, `COMMIT`); err != nil {
			return nil, err
		}
		picsCommitted = true
	}
	if _, err := projConn.ExecContext(txCtx, `COMMIT`); err != nil {
		return nil, err
	}
	projCommitted = true

	return &BulkPhotoUndoResult{
		BatchID:      batchID,
		UndoGroupID:  undoGroupID,
		RemovedCount: removed,
	}, nil
}

// --- Internal helpers ---

func isSupportedBulkPhotoExt(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".webp":
		return true
	default:
		return false
	}
}

func resolveBulkPhotoRootDir(folderPath string) (string, error) {
	if !utf8.ValidString(folderPath) || strings.ContainsRune(folderPath, 0) {
		return "", errors.New("photo folder path contains malformed Unicode or NUL")
	}
	trimmed := strings.TrimSpace(folderPath)
	if trimmed == "" {
		return "", errors.New("photo folder path is required")
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return "", fmt.Errorf("resolve photo folder path: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("photo folder unavailable: %w", err)
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", fmt.Errorf("photo folder unavailable: %w", err)
	}
	if !info.IsDir() {
		return "", errors.New("selected photo path is not a folder")
	}
	return resolved, nil
}

func isPathWithinRoot(canonicalRoot, canonicalTarget string) bool {
	rel, err := filepath.Rel(canonicalRoot, canonicalTarget)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return false
	}
	return true
}

func hasTraversalSegment(rawPath string) bool {
	for _, seg := range strings.FieldsFunc(rawPath, func(r rune) bool { return r == '/' || r == '\\' }) {
		if seg == ".." {
			return true
		}
	}
	return false
}

func validateBulkImportSourcePath(rawSource, candidateFolder, allowedRoot string) (string, string, error) {
	if !utf8.ValidString(rawSource) || strings.ContainsRune(rawSource, 0) {
		return "", "", errors.New("source photo path contains malformed Unicode or NUL")
	}
	if strings.TrimSpace(rawSource) == "" {
		return "", "", errors.New("source photo path is required")
	}
	if !filepath.IsAbs(rawSource) {
		return "", "", errors.New("source photo path must be an absolute path")
	}
	if hasTraversalSegment(rawSource) {
		return "", "", errors.New("source photo path contains forbidden path traversal segment '..'")
	}

	boundaryRoot := allowedRoot
	if boundaryRoot == "" {
		if strings.TrimSpace(candidateFolder) != "" {
			if hasTraversalSegment(candidateFolder) {
				return "", "", errors.New("folder path contains forbidden path traversal segment '..'")
			}
			var err error
			boundaryRoot, err = resolveBulkPhotoRootDir(candidateFolder)
			if err != nil {
				return "", "", fmt.Errorf("candidate folder root: %w", err)
			}
		} else {
			var err error
			boundaryRoot, err = resolveBulkPhotoRootDir(filepath.Dir(rawSource))
			if err != nil {
				return "", "", fmt.Errorf("source parent folder: %w", err)
			}
		}
	}

	if _, err := os.Lstat(rawSource); err != nil {
		return "", "", fmt.Errorf("source photo unavailable: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(rawSource)
	if err != nil {
		return "", "", fmt.Errorf("source photo symlink resolution failed: %w", err)
	}
	if !isPathWithinRoot(boundaryRoot, resolved) {
		return "", "", errors.New("source photo symlink escapes selected folder root")
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", "", fmt.Errorf("source photo unavailable: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", "", errors.New("source photo must be a regular file")
	}
	if info.Size() > pictureImageMaxBytes {
		return "", "", errors.New("source photo exceeds the 32 MiB size limit")
	}
	return resolved, boundaryRoot, nil
}

type bulkPhotoImageMeta struct {
	mime      string
	width     int
	height    int
	fileSize  int64
	sha256Hex string
}

func openVerifiedBulkPhotoSource(resolvedPath, boundaryRoot string) (*os.File, os.FileInfo, error) {
	linfo, err := os.Lstat(resolvedPath)
	if err != nil {
		return nil, nil, fmt.Errorf("open photo file: %w", err)
	}
	if !linfo.Mode().IsRegular() {
		return nil, nil, errors.New("photo must be a regular file")
	}
	if boundaryRoot != "" {
		resolvedNow, err := filepath.EvalSymlinks(resolvedPath)
		if err != nil {
			return nil, nil, fmt.Errorf("source photo symlink resolution failed: %w", err)
		}
		if !isPathWithinRoot(boundaryRoot, resolvedNow) {
			return nil, nil, errors.New("source photo symlink escapes selected folder root")
		}
	}
	file, err := os.Open(resolvedPath)
	if err != nil {
		return nil, nil, fmt.Errorf("open photo file: %w", err)
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, nil, err
	}
	if !info.Mode().IsRegular() || !os.SameFile(linfo, info) {
		_ = file.Close()
		return nil, nil, errors.New("photo must be a regular file")
	}
	if info.Size() <= 0 {
		_ = file.Close()
		return nil, nil, errors.New("photo file is empty")
	}
	if info.Size() > pictureImageMaxBytes {
		_ = file.Close()
		return nil, nil, errors.New("photo exceeds the 32 MiB size limit")
	}
	return file, info, nil
}

func inspectBulkPhotoFile(ctx context.Context, resolvedPath, boundaryRoot string, fullDecode bool) (bulkPhotoImageMeta, error) {
	if err := ctx.Err(); err != nil {
		return bulkPhotoImageMeta{}, err
	}
	file, _, err := openVerifiedBulkPhotoSource(resolvedPath, boundaryRoot)
	if err != nil {
		return bulkPhotoImageMeta{}, err
	}
	defer func() { _ = file.Close() }()

	ext := strings.ToLower(filepath.Ext(resolvedPath))
	headerLimited := &io.LimitedReader{
		R: vprocore.ArtifactPublicationReader{Ctx: ctx, Source: file},
		N: pictureImageMaxBytes + 1,
	}
	hasher := sha256.New()
	var headerReader io.Reader
	if fullDecode {
		// Pass 1 reads only the header; Pass 2 rewinds and streams full decode + SHA-256 together.
		headerReader = headerLimited
	} else {
		// Scan path: single sequential streaming pass (header + tail -> SHA-256) in O(1) RAM.
		headerReader = io.TeeReader(headerLimited, hasher)
	}

	var (
		cfg    image.Config
		format string
	)
	if ext == ".webp" {
		cfg, err = webp.DecodeConfig(headerReader)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return bulkPhotoImageMeta{}, ctxErr
			}
			if headerLimited.N == 0 {
				return bulkPhotoImageMeta{}, errors.New("photo exceeds the 32 MiB size limit")
			}
			return bulkPhotoImageMeta{}, fmt.Errorf("invalid WebP image header: %w", err)
		}
		format = "webp"
	} else {
		cfg, format, err = image.DecodeConfig(headerReader)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return bulkPhotoImageMeta{}, ctxErr
			}
			if headerLimited.N == 0 {
				return bulkPhotoImageMeta{}, errors.New("photo exceeds the 32 MiB size limit")
			}
			// Also allow valid WebP content only when extension is .webp; otherwise reject.
			return bulkPhotoImageMeta{}, fmt.Errorf("invalid or unsupported image header: %w", err)
		}
		if format != "jpeg" && format != "png" {
			return bulkPhotoImageMeta{}, fmt.Errorf("unsupported image format %q; expected JPEG, PNG, or WebP", format)
		}
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > pictureImageMaxPixels/cfg.Height {
		return bulkPhotoImageMeta{}, errors.New("photo dimensions exceed the 16-megapixel limit")
	}

	activeLimited := headerLimited
	if fullDecode {
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			return bulkPhotoImageMeta{}, fmt.Errorf("rewind photo file: %w", err)
		}
		activeLimited = &io.LimitedReader{
			R: vprocore.ArtifactPublicationReader{Ctx: ctx, Source: file},
			N: pictureImageMaxBytes + 1,
		}
		decodeReader := io.TeeReader(activeLimited, hasher)
		if format == "webp" {
			decoded, dErr := webp.Decode(decodeReader)
			if dErr != nil {
				if ctxErr := ctx.Err(); ctxErr != nil {
					return bulkPhotoImageMeta{}, ctxErr
				}
				if activeLimited.N == 0 {
					return bulkPhotoImageMeta{}, errors.New("photo exceeds the 32 MiB size limit")
				}
				return bulkPhotoImageMeta{}, fmt.Errorf("invalid WebP image data: %w", dErr)
			}
			if decoded.Bounds().Dx() != cfg.Width || decoded.Bounds().Dy() != cfg.Height {
				return bulkPhotoImageMeta{}, errors.New("WebP header and decoded dimensions disagree")
			}
		} else {
			decoded, decodedFormat, dErr := image.Decode(decodeReader)
			if dErr != nil {
				if ctxErr := ctx.Err(); ctxErr != nil {
					return bulkPhotoImageMeta{}, ctxErr
				}
				if activeLimited.N == 0 {
					return bulkPhotoImageMeta{}, errors.New("photo exceeds the 32 MiB size limit")
				}
				return bulkPhotoImageMeta{}, fmt.Errorf("invalid image data: %w", dErr)
			}
			if decodedFormat != format || decoded.Bounds().Dx() != cfg.Width || decoded.Bounds().Dy() != cfg.Height {
				return bulkPhotoImageMeta{}, errors.New("image header and decoded dimensions disagree")
			}
		}
	}

	// Drain any remaining unread bytes so SHA-256 and fileSize cover the exact full file
	// (including trailing EXIF/metadata bytes after EOI/IEND markers).
	if _, err := io.Copy(hasher, activeLimited); err != nil {
		return bulkPhotoImageMeta{}, err
	}
	if err := ctx.Err(); err != nil {
		return bulkPhotoImageMeta{}, err
	}
	totalRead := (pictureImageMaxBytes + 1) - activeLimited.N
	if totalRead <= 0 {
		return bulkPhotoImageMeta{}, errors.New("photo file is empty")
	}
	if totalRead > pictureImageMaxBytes {
		return bulkPhotoImageMeta{}, errors.New("photo exceeds the 32 MiB size limit")
	}

	return bulkPhotoImageMeta{
		mime:      "image/" + format,
		width:     cfg.Width,
		height:    cfg.Height,
		fileSize:  totalRead,
		sha256Hex: hex.EncodeToString(hasher.Sum(nil)),
	}, nil
}

type envPlotIndex struct {
	exact map[string]bool
	fold  map[string][]string
}

func (idx *envPlotIndex) add(plot string) {
	if plot == "" || idx.exact[plot] {
		return
	}
	idx.exact[plot] = true
	lower := strings.ToLower(plot)
	idx.fold[lower] = append(idx.fold[lower], plot)
}

type plotSplitCandidate struct {
	prefix string
	label  string
}

func candidatePlotSplits(fileName string) []plotSplitCandidate {
	ext := filepath.Ext(fileName)
	stem := strings.TrimSuffix(fileName, ext)
	if stem == "" {
		return nil
	}
	out := make([]plotSplitCandidate, 0, 4)
	out = append(out, plotSplitCandidate{prefix: stem, label: ""})
	for i := len(stem) - 1; i >= 1; i-- {
		ch := stem[i]
		if ch == '-' || ch == '_' || ch == ' ' {
			prefix := stem[:i]
			label := strings.TrimLeft(stem[i+1:], "-_ ")
			out = append(out, plotSplitCandidate{prefix: prefix, label: label})
		}
	}
	return out
}

func (idx *envPlotIndex) matchFilename(fileName string) (plotNumber, sequenceLabel, matchKind, parsedHint, unmatchedReason string) {
	splits := candidatePlotSplits(fileName)
	if len(splits) == 0 {
		return "", "", "", "", "filename has no plot number prefix"
	}
	// Default hint is the shortest non-empty prefix (before first separator) or full stem.
	parsedHint = splits[len(splits)-1].prefix

	// Pass 1: exact literal match (longest prefix first, strictly preserving leading zeroes and case).
	for _, sp := range splits {
		if len(utf16.Encode([]rune(sp.prefix))) > 7 {
			continue
		}
		if idx.exact[sp.prefix] {
			return sp.prefix, sp.label, "exact", sp.prefix, ""
		}
	}
	// Pass 2: case-insensitive match (still strictly preserving leading zeroes, rejecting ambiguous folds).
	for _, sp := range splits {
		if len(utf16.Encode([]rune(sp.prefix))) > 7 {
			continue
		}
		matches := idx.fold[strings.ToLower(sp.prefix)]
		if len(matches) == 1 {
			return matches[0], sp.label, "case_insensitive", sp.prefix, ""
		}
		if len(matches) > 1 {
			return "", "", "", sp.prefix, fmt.Sprintf("filename prefix %q matches multiple plots differing only in letter case", sp.prefix)
		}
	}
	return "", "", "", parsedHint, "no matching plot found in active project"
}

func detectSingleProjectPrefix(ctx context.Context, projectDB *sql.DB) (string, error) {
	rows, err := projectDB.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type='table' AND name LIKE '%\_Env' ESCAPE '\' ORDER BY name`)
	if err != nil {
		return "", fmt.Errorf("inspect project database tables: %w", err)
	}
	defer func() { _ = rows.Close() }()

	prefixes := make([]string, 0, 2)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return "", err
		}
		if strings.HasSuffix(name, "_Env") {
			prefix := strings.TrimSuffix(name, "_Env")
			if vprocore.ProjectNamePattern.MatchString(prefix) {
				prefixes = append(prefixes, prefix)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if len(prefixes) == 0 {
		return "", errors.New("no <Project>_Env table was found in the project database")
	}
	if len(prefixes) > 1 {
		return "", fmt.Errorf("project database contains multiple project tables (%s); specify project prefix explicitly", strings.Join(prefixes, ", "))
	}
	return prefixes[0], nil
}

type sqlQueryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func loadEnvPlotIndex(ctx context.Context, q sqlQueryer, projectPrefix string) (*envPlotIndex, error) {
	return loadEnvPlotIndexConn(ctx, q, projectPrefix)
}

func loadEnvPlotIndexConn(ctx context.Context, q sqlQueryer, projectPrefix string) (*envPlotIndex, error) {
	tableName := projectPrefix + "_Env"
	var count int
	if err := q.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name COLLATE BINARY=?`,
		tableName,
	).Scan(&count); err != nil {
		return nil, fmt.Errorf("inspect %s: %w", tableName, err)
	}
	if count != 1 {
		return nil, fmt.Errorf("project table %q was not found", tableName)
	}
	rows, err := q.QueryContext(ctx,
		`SELECT PlotNumber FROM `+vprocore.QuoteHeaderIdentifier(tableName)+` WHERE typeof(PlotNumber)='text' AND length(PlotNumber)>0`,
	)
	if err != nil {
		return nil, fmt.Errorf("read plots from %s: %w", tableName, err)
	}
	defer func() { _ = rows.Close() }()

	idx := &envPlotIndex{
		exact: map[string]bool{},
		fold:  map[string][]string{},
	}
	for rows.Next() {
		var plot string
		if err := rows.Scan(&plot); err != nil {
			return nil, err
		}
		idx.add(plot)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for k := range idx.fold {
		slices.Sort(idx.fold[k])
	}
	return idx, nil
}

type existingPictureIndex struct {
	byPlotAndName map[string]map[string]string // plot -> lower(PicName) -> stored PicName
	byPlotAndHash map[string]map[string]string // plot -> sha256 -> stored PicName
}

func (idx *existingPictureIndex) duplicateReason(plot, fileName, sha256Hex string) string {
	if existingName, ok := idx.byPlotAndName[plot][strings.ToLower(fileName)]; ok {
		return fmt.Sprintf("already attached to plot %s as %s", plot, existingName)
	}
	if sha256Hex != "" {
		if existingName, ok := idx.byPlotAndHash[plot][sha256Hex]; ok {
			return fmt.Sprintf("identical image already attached to plot %s as %s", plot, existingName)
		}
	}
	return ""
}

func loadExistingPictureIndex(ctx context.Context, picsDB *sql.DB) (*existingPictureIndex, error) {
	return loadExistingPictureIndexConn(ctx, picsDB)
}

func loadExistingPictureIndexConn(ctx context.Context, q sqlQueryer) (*existingPictureIndex, error) {
	var tableCount int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name COLLATE BINARY='tblVPics'`).Scan(&tableCount); err != nil {
		return nil, fmt.Errorf("inspect VPics schema: %w", err)
	}
	if tableCount != 1 {
		return nil, errors.New("picture library requires physical table tblVPics")
	}
	idx := &existingPictureIndex{
		byPlotAndName: map[string]map[string]string{},
		byPlotAndHash: map[string]map[string]string{},
	}

	rows, err := q.QueryContext(ctx,
		`SELECT PlotNumber, PicName FROM tblVPics WHERE typeof(PlotNumber)='text' AND typeof(PicName)='text'`,
	)
	if err != nil {
		return nil, fmt.Errorf("read existing tblVPics entries: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var plot, name string
		if err := rows.Scan(&plot, &name); err != nil {
			return nil, err
		}
		if idx.byPlotAndName[plot] == nil {
			idx.byPlotAndName[plot] = map[string]string{}
		}
		idx.byPlotAndName[plot][strings.ToLower(name)] = name
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Also load content hashes from active (non-undone) bulk import batches when present.
	var batchCount int
	if err := q.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name COLLATE BINARY=?`,
		bulkPhotoBatchTable,
	).Scan(&batchCount); err == nil && batchCount == 1 {
		bRows, bErr := q.QueryContext(ctx,
			`SELECT "ItemsJSON" FROM "`+bulkPhotoBatchTable+`" WHERE "UndoneAt" IS NULL`,
		)
		if bErr == nil {
			defer func() { _ = bRows.Close() }()
			for bRows.Next() {
				var raw string
				if err := bRows.Scan(&raw); err != nil {
					continue
				}
				var items []BulkPhotoImportedItem
				if json.Unmarshal([]byte(raw), &items) != nil {
					continue
				}
				for _, item := range items {
					// Only treat hash as active duplicate if the row is still present in tblVPics (by name/plot).
					if item.SHA256 == "" || idx.byPlotAndName[item.PlotNumber][strings.ToLower(item.PicName)] == "" {
						continue
					}
					if idx.byPlotAndHash[item.PlotNumber] == nil {
						idx.byPlotAndHash[item.PlotNumber] = map[string]string{}
					}
					idx.byPlotAndHash[item.PlotNumber][item.SHA256] = item.PicName
				}
			}
		}
	}
	return idx, nil
}

func validateBulkPicsSchemaConn(ctx context.Context, conn *sql.Conn) error {
	var count int
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name COLLATE BINARY='tblVPics'`).Scan(&count); err != nil {
		return fmt.Errorf("picture library SQLite schema unavailable: %w", err)
	}
	if count != 1 {
		return errors.New("picture library requires physical table tblVPics")
	}
	var triggers int
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type='trigger' AND tbl_name COLLATE NOCASE='tblVPics'`).Scan(&triggers); err != nil {
		return err
	}
	if triggers != 0 {
		return errors.New("picture writer refuses unreviewed source triggers on tblVPics")
	}
	rows, err := conn.QueryContext(ctx, `PRAGMA table_info("tblVPics")`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	expected := []string{"ID", "PicDir", "PicName", "PlotNumber", "PicComment"}
	actual := make([]string, 0, len(expected))
	for rows.Next() {
		var cid, notNull, pk int
		var name, colType string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			return err
		}
		actual = append(actual, name)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if !slices.Equal(actual, expected) {
		return fmt.Errorf("tblVPics must have exact canonical columns %v, got %v", expected, actual)
	}
	return nil
}

func nextMonotonicBulkPhotoID(ctx context.Context, conn *sql.Conn) (int64, error) {
	queries := []string{
		`SELECT COALESCE(MAX(CAST(CAST(ID AS NUMERIC) AS INTEGER)), 0) FROM tblVPics WHERE ID IS NOT NULL`,
		`SELECT COALESCE(MAX(ID), 0) FROM "` + bulkPhotoIdentityTable + `"`,
	}
	for _, optional := range []string{pictureCreationIdentityTable, pictureDeletionIdentityTable} {
		var exists int
		if err := conn.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name COLLATE NOCASE=?`,
			optional,
		).Scan(&exists); err != nil {
			return 0, err
		}
		if exists > 0 {
			queries = append(queries, `SELECT COALESCE(MAX(ID), 0) FROM "`+optional+`"`)
		}
	}
	var maxID int64
	for _, q := range queries {
		var cur int64
		if err := conn.QueryRowContext(ctx, q).Scan(&cur); err != nil {
			return 0, err
		}
		if cur > maxID {
			maxID = cur
		}
	}
	if maxID < 0 {
		maxID = 0
	}
	if maxID >= math.MaxInt32 {
		return 0, errors.New("picture ID space exhausted")
	}
	return maxID + 1, nil
}

func existingTargetFileMatches(ctx context.Context, path string, expectedSize int64, expectedSHA256 string) (exists bool, matches bool, err error) {
	if err := ctx.Err(); err != nil {
		return false, false, err
	}
	linfo, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, false, nil
		}
		return false, false, err
	}
	if !linfo.Mode().IsRegular() {
		return true, false, fmt.Errorf("existing destination %q is not a regular file", filepath.Base(path))
	}
	if linfo.Size() != expectedSize {
		return true, false, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return false, false, err
	}
	defer func() { _ = f.Close() }()

	finfo, err := f.Stat()
	if err != nil {
		return false, false, err
	}
	if !finfo.Mode().IsRegular() || !os.SameFile(linfo, finfo) {
		return true, false, fmt.Errorf("existing destination %q changed during verification", filepath.Base(path))
	}
	if finfo.Size() != expectedSize {
		return true, false, nil
	}

	hasher := sha256.New()
	limited := &io.LimitedReader{
		R: vprocore.ArtifactPublicationReader{Ctx: ctx, Source: f},
		N: expectedSize + 1,
	}
	n, err := io.Copy(hasher, limited)
	if err != nil {
		return false, false, err
	}
	if n != expectedSize || limited.N == 0 {
		return true, false, nil
	}
	return true, hex.EncodeToString(hasher.Sum(nil)) == expectedSHA256, nil
}

func stageImageIntoTargetDir(
	ctx context.Context,
	targetDir, sourcePath, boundaryRoot, desiredName string,
	expectedSize int64,
	sha256Hex string,
) (destName, createdPath string, err error) {
	candidateName := desiredName
	candidatePath := filepath.Join(targetDir, candidateName)

	// Check if file already exists in targetDir via stat-size fast path + bounded streaming SHA-256.
	exists, matches, err := existingTargetFileMatches(ctx, candidatePath, expectedSize, sha256Hex)
	if err != nil {
		return "", "", err
	}
	if exists {
		if matches {
			// Identical file already present in managed images folder; reuse without overwriting.
			return candidateName, "", nil
		}
		// Name collision with different image bytes: append deterministic 8-char hash suffix.
		ext := filepath.Ext(desiredName)
		stem := strings.TrimSuffix(desiredName, ext)
		shortHash := sha256Hex
		if len(shortHash) > 8 {
			shortHash = shortHash[:8]
		}
		candidateName = stem + "_" + shortHash + ext
		if err := vprocore.ValidateChildPhysicalText("Picture.PicName", candidateName, 255); err != nil {
			return "", "", err
		}
		candidatePath = filepath.Join(targetDir, candidateName)
		exists2, matches2, err2 := existingTargetFileMatches(ctx, candidatePath, expectedSize, sha256Hex)
		if err2 != nil {
			return "", "", err2
		}
		if exists2 && matches2 {
			return candidateName, "", nil
		}
	}

	src, _, err := openVerifiedBulkPhotoSource(sourcePath, boundaryRoot)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = src.Close() }()

	tmp, err := os.CreateTemp(targetDir, ".vpro-bulk-photo-*")
	if err != nil {
		return "", "", err
	}
	tmpPath := tmp.Name()
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return "", "", err
	}

	limitedSrc := &io.LimitedReader{
		R: vprocore.ArtifactPublicationReader{Ctx: ctx, Source: src},
		N: pictureImageMaxBytes + 1,
	}
	copyHasher := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(tmp, copyHasher), limitedSrc)
	if copyErr != nil {
		_ = tmp.Close()
		return "", "", copyErr
	}
	if limitedSrc.N == 0 {
		_ = tmp.Close()
		return "", "", errors.New("photo exceeds the 32 MiB size limit")
	}
	if written != expectedSize || hex.EncodeToString(copyHasher.Sum(nil)) != sha256Hex {
		_ = tmp.Close()
		return "", "", errors.New("source photo changed during import; rescan folder before importing")
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return "", "", err
	}
	if err := tmp.Close(); err != nil {
		return "", "", err
	}
	if err := os.Rename(tmpPath, candidatePath); err != nil {
		return "", "", err
	}
	committed = true
	return candidateName, candidatePath, nil
}
