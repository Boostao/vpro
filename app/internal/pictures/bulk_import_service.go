package pictures

import (
	"context"
	"errors"
	"strings"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
)

// BulkPhotoScanRequest configures a read-only bulk photo folder preview via PictureService.
type BulkPhotoScanRequest struct {
	FolderPath string `json:"folderPath"`
	Recursive  bool   `json:"recursive,omitempty"`
}

func (r *BulkPhotoScanRequest) UnmarshalJSON(data []byte) error {
	type plain BulkPhotoScanRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

// BulkPhotoImportRequest configures a confirmed bulk photo import commit via PictureService.
type BulkPhotoImportRequest struct {
	FolderPath string               `json:"folderPath,omitempty"`
	Confirmed  []BulkPhotoCandidate `json:"confirmed"`
}

func (r *BulkPhotoImportRequest) UnmarshalJSON(data []byte) error {
	type plain BulkPhotoImportRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

// ScanBulkPhotoFolderForService runs the opt-in bulk photo folder preview against the active
// project and owned VPics.db library without modifying any file or database.
func ScanBulkPhotoFolderForService(
	svc *PictureService,
	ctx context.Context,
	contextID string,
	req BulkPhotoScanRequest,
) (*BulkPhotoScanResult, error) {
	if err := svc.require(ctx); err != nil {
		return nil, err
	}
	source := svc.currentSource()
	if err := source.checkFile(); err != nil {
		return nil, err
	}
	return vprocore.WithContextPlotRequest(ctx, svc.Contexts, contextID, func(plots *vprocore.PlotService) (*BulkPhotoScanResult, error) {
		owner := plots.Projects.Sqlite
		if owner == nil || owner.Selection.Project == "" || owner.Selection.ProjectPath == "" {
			return nil, errors.New("bulk photo scan requires an active project")
		}
		unlock, err := owner.AcquireMutex(ctx)
		if err != nil {
			return nil, err
		}
		projectPrefix := owner.Selection.Project
		projectPath := owner.Selection.ProjectPath
		unlock()

		projDB, err := sqlutil.OpenQueryOnlySQLite(projectPath)
		if err != nil {
			return nil, err
		}
		defer func() { _ = projDB.Close() }()

		picsDB, err := sqlutil.OpenQueryOnlySQLite(source.path)
		if err != nil {
			return nil, err
		}
		defer func() { _ = picsDB.Close() }()

		return ScanBulkPhotoFolderForProject(ctx, projDB, picsDB, projectPrefix, req.FolderPath, req.Recursive)
	})
}

// ImportBulkPhotosForService commits confirmed bulk photo candidates into the owned VPics.db
// library and copies validated image files into the workspace managed images directory when
// configured, recording canonical <Project>_Audit entries and a durable batch undo group.
func ImportBulkPhotosForService(
	svc *PictureService,
	ctx context.Context,
	contextID string,
	req BulkPhotoImportRequest,
) (*BulkPhotoImportResult, error) {
	if err := svc.require(ctx); err != nil {
		return nil, err
	}
	source := svc.currentSource()
	if err := source.checkFile(); err != nil {
		return nil, err
	}
	if err := svc.checkLibraryNotAliased(source); err != nil {
		return nil, err
	}
	dirs := svc.currentDirectories()
	targetImagesDir := ""
	if dirs.manager != nil {
		if err := dirs.manager.checkFile(); err != nil {
			return nil, err
		}
		targetImagesDir = dirs.manager.path
	} else if dirs.child != nil {
		if err := dirs.child.checkFile(); err != nil {
			return nil, err
		}
		targetImagesDir = dirs.child.path
	}

	return vprocore.WithContextPlotRequest(ctx, svc.Contexts, contextID, func(plots *vprocore.PlotService) (*BulkPhotoImportResult, error) {
		if err := plots.CheckEditLock(); err != nil {
			return nil, err
		}
		owner := plots.Projects.Sqlite
		if owner == nil || owner.Selection.Project == "" || owner.Selection.ProjectPath == "" {
			return nil, errors.New("bulk photo import requires an active project")
		}
		unlock, err := owner.AcquireMutex(ctx)
		if err != nil {
			return nil, err
		}
		projectPrefix := owner.Selection.Project
		projectPath := owner.Selection.ProjectPath
		unlock()

		plots.Mu.RLock()
		actor := strings.TrimSpace(plots.CurrentUser)
		strength := plots.AuditStrength
		plots.Mu.RUnlock()
		if actor == "" {
			actor = "User"
		}

		projDB, err := sqlutil.OpenImmediateWriteSQLite(projectPath)
		if err != nil {
			return nil, err
		}
		defer func() { _ = projDB.Close() }()

		picsDB, err := sqlutil.OpenImmediateWriteSQLite(source.path)
		if err != nil {
			return nil, err
		}
		defer func() { _ = picsDB.Close() }()

		return ImportBulkPhotos(ctx, projDB, picsDB, projectPrefix, req.Confirmed, BulkPhotoImportOptions{
			Actor:           actor,
			AuditStrength:   &strength,
			TargetImagesDir: targetImagesDir,
			AllowedRootDir:  strings.TrimSpace(req.FolderPath),
		})
	})
}

// UndoBulkPhotoImportForService atomically reverts a previously committed bulk photo import batch
// through the owned PictureService and records delete audit entries when configured.
func UndoBulkPhotoImportForService(
	svc *PictureService,
	ctx context.Context,
	contextID, batchID string,
) (*BulkPhotoUndoResult, error) {
	if err := svc.require(ctx); err != nil {
		return nil, err
	}
	source := svc.currentSource()
	if err := source.checkFile(); err != nil {
		return nil, err
	}
	if err := svc.checkLibraryNotAliased(source); err != nil {
		return nil, err
	}
	return vprocore.WithContextPlotRequest(ctx, svc.Contexts, contextID, func(plots *vprocore.PlotService) (*BulkPhotoUndoResult, error) {
		if err := plots.CheckEditLock(); err != nil {
			return nil, err
		}
		owner := plots.Projects.Sqlite
		if owner == nil || owner.Selection.Project == "" || owner.Selection.ProjectPath == "" {
			return nil, errors.New("bulk photo undo requires an active project")
		}
		unlock, err := owner.AcquireMutex(ctx)
		if err != nil {
			return nil, err
		}
		projectPrefix := owner.Selection.Project
		projectPath := owner.Selection.ProjectPath
		unlock()

		plots.Mu.RLock()
		actor := strings.TrimSpace(plots.CurrentUser)
		strength := plots.AuditStrength
		plots.Mu.RUnlock()
		if actor == "" {
			actor = "User"
		}

		projDB, err := sqlutil.OpenImmediateWriteSQLite(projectPath)
		if err != nil {
			return nil, err
		}
		defer func() { _ = projDB.Close() }()

		picsDB, err := sqlutil.OpenImmediateWriteSQLite(source.path)
		if err != nil {
			return nil, err
		}
		defer func() { _ = picsDB.Close() }()

		return UndoBulkPhotoImport(ctx, projDB, picsDB, projectPrefix, batchID, BulkPhotoImportOptions{
			Actor:         actor,
			AuditStrength: &strength,
		})
	})
}
