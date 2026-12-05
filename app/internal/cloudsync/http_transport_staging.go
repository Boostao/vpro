package cloudsync

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/boostao/vpro/app/internal/vprocore"
)

// SubmitProjectToStaging snapshots the active project SQLite database, validates compliance,
// and uploads it via multipart POST /api/cloud/v1/staging/submissions.
func (t *HTTPGatewayTransport) SubmitProjectToStaging(
	ctx context.Context,
	s *vprocore.ContextService,
	contextID string,
	req SubmitStagingRequest,
	validator ComplianceValidatorFunc,
) (SubmitStagingResult, error) {
	if s == nil {
		return SubmitStagingResult{}, errors.New("project context service is unavailable")
	}
	if validator == nil {
		validator = func(ctx context.Context, s *vprocore.ContextService, cid string, _ bool) (ComplianceGateResult, error) {
			return runLayer1ComplianceFallback(ctx, s, cid)
		}
	}
	comp, err := validator(ctx, s, contextID, req.UseActiveSU)
	if err != nil {
		return SubmitStagingResult{}, err
	}

	isCustodian := strings.EqualFold(strings.TrimSpace(t.provider.SessionRole()), RoleModeCustodian)
	if !comp.Passed {
		if !(req.CustodianOverride && isCustodian) {
			return SubmitStagingResult{}, fmt.Errorf(
				"staging upload blocked by pre-flight compliance gate (%d blocking violation(s)); fix errors in Compliance Validator before submitting",
				comp.BlockingCount,
			)
		}
	}

	projName, projPath, projID, actor, _, _, suScopePlots, _, _, userManifest, lumpRows, suRows, err := extractActiveProjectSubmissionArtifacts(ctx, s, contextID, req.UseActiveSU)
	if err != nil {
		return SubmitStagingResult{}, err
	}
	if strings.EqualFold(projName, "Sample") {
		return SubmitStagingResult{}, errors.New("built-in Sample project cannot be submitted to provincial BECMaster staging")
	}
	if subBy := strings.TrimSpace(req.SubmittedBy); subBy != "" {
		actor = subBy
	}

	snapPath, cleanSnap, err := createConsistentSQLiteSnapshot(ctx, projPath)
	if err != nil {
		return SubmitStagingResult{}, fmt.Errorf("snapshot project SQLite database for staging upload: %w", err)
	}
	defer cleanSnap()

	gzPath, cleanGZ, err := compressFileToTempGzip(snapPath)
	if err != nil {
		return SubmitStagingResult{}, fmt.Errorf("compress project SQLite snapshot for staging upload: %w", err)
	}
	defer cleanGZ()

	var scopedPlots []string
	if len(suScopePlots) > 0 {
		scopedPlots = make([]string, 0, len(suScopePlots))
		for p := range suScopePlots {
			scopedPlots = append(scopedPlots, p)
		}
	}

	meta := map[string]any{
		"projectName":         projName,
		"projectId":           projID,
		"submittedBy":         actor,
		"submitterNotes":      strings.TrimSpace(req.SubmitterNotes),
		"baseSnapshotTag":     strings.TrimSpace(req.BaseSnapshotTag),
		"custodianOverride":   req.CustodianOverride,
		"useActiveSu":         req.UseActiveSU,
		"scopedPlots":         scopedPlots,
		"compliance":          comp,
		"userSpeciesManifest": userManifest,
		"lumpRows":            lumpRows,
		"suRows":              suRows,
	}
	files := []multipartFilePart{
		{FieldName: "database", FileName: projName + ".db.gz", FilePath: gzPath},
	}

	var res SubmitStagingResult
	if err := t.doMultipartJSON(ctx, "/api/cloud/v1/staging/submissions", meta, files, &res); err != nil {
		return SubmitStagingResult{}, err
	}
	return res, nil
}

// ListStagingSubmissions calls GET /api/cloud/v1/staging/submissions.
func (t *HTTPGatewayTransport) ListStagingSubmissions(ctx context.Context, filter ListSubmissionsFilter) ([]StagingSubmissionSummary, error) {
	q := url.Values{}
	if s := strings.TrimSpace(filter.Status); s != "" {
		q.Set("status", s)
	}
	if by := strings.TrimSpace(filter.SubmittedBy); by != "" {
		q.Set("submittedBy", by)
	}
	if filter.Limit > 0 {
		q.Set("limit", strconv.Itoa(filter.Limit))
	}
	endpoint := "/api/cloud/v1/staging/submissions"
	if encoded := q.Encode(); encoded != "" {
		endpoint += "?" + encoded
	}
	var env struct {
		Submissions []StagingSubmissionSummary `json:"submissions"`
	}
	if err := t.doJSON(ctx, http.MethodGet, endpoint, nil, &env); err != nil {
		return nil, err
	}
	if env.Submissions == nil {
		return []StagingSubmissionSummary{}, nil
	}
	return env.Submissions, nil
}

// GetStagingSubmissionDetail calls GET /api/cloud/v1/staging/submissions/{id}.
func (t *HTTPGatewayTransport) GetStagingSubmissionDetail(ctx context.Context, submissionID string) (StagingSubmissionDetail, error) {
	id := strings.TrimSpace(submissionID)
	if id == "" {
		return StagingSubmissionDetail{}, errors.New("submissionId is required")
	}
	var detail StagingSubmissionDetail
	endpoint := "/api/cloud/v1/staging/submissions/" + url.PathEscape(id)
	if err := t.doJSON(ctx, http.MethodGet, endpoint, nil, &detail); err != nil {
		return StagingSubmissionDetail{}, err
	}
	return detail, nil
}

// PreviewStagingToMasterMerge calls POST /api/cloud/v1/staging/submissions/{id}/merge-preview.
func (t *HTTPGatewayTransport) PreviewStagingToMasterMerge(ctx context.Context, req StagingMergePreviewRequest) (StagingMergePreview, error) {
	id := strings.TrimSpace(req.SubmissionID)
	if id == "" {
		return StagingMergePreview{}, errors.New("submissionId is required")
	}
	endpoint := "/api/cloud/v1/staging/submissions/" + url.PathEscape(id) + "/merge-preview"
	meta := map[string]any{
		"submissionId": id,
		"baseProject":  strings.TrimSpace(req.BaseProject),
	}

	var preview StagingMergePreview
	if basePath := strings.TrimSpace(req.BaseDBPath); basePath != "" {
		snapPath, cleanSnap, err := createConsistentSQLiteSnapshot(ctx, basePath)
		if err != nil {
			return StagingMergePreview{}, fmt.Errorf("snapshot base SQLite database for merge preview: %w", err)
		}
		defer cleanSnap()
		gzPath, cleanGZ, err := compressFileToTempGzip(snapPath)
		if err != nil {
			return StagingMergePreview{}, fmt.Errorf("compress base SQLite database for merge preview: %w", err)
		}
		defer cleanGZ()
		if err := t.doMultipartJSON(ctx, endpoint, meta, []multipartFilePart{
			{FieldName: "baseDatabase", FileName: "base.db.gz", FilePath: gzPath},
		}, &preview); err != nil {
			return StagingMergePreview{}, err
		}
		return preview, nil
	}

	if err := t.doJSON(ctx, http.MethodPost, endpoint, meta, &preview); err != nil {
		return StagingMergePreview{}, err
	}
	return preview, nil
}

// ExecuteStagingToMasterMerge calls POST /api/cloud/v1/staging/submissions/{id}/merge.
func (t *HTTPGatewayTransport) ExecuteStagingToMasterMerge(ctx context.Context, req StagingMergeExecuteRequest) (StagingMergeResult, error) {
	id := strings.TrimSpace(req.SubmissionID)
	if id == "" {
		return StagingMergeResult{}, errors.New("submissionId is required")
	}
	endpoint := "/api/cloud/v1/staging/submissions/" + url.PathEscape(id) + "/merge"

	wireReq := req
	wireReq.SubmissionID = id
	wireReq.BaseDBPath = ""

	var res StagingMergeResult
	if basePath := strings.TrimSpace(req.BaseDBPath); basePath != "" {
		snapPath, cleanSnap, err := createConsistentSQLiteSnapshot(ctx, basePath)
		if err != nil {
			return StagingMergeResult{}, fmt.Errorf("snapshot base SQLite database for merge: %w", err)
		}
		defer cleanSnap()
		gzPath, cleanGZ, err := compressFileToTempGzip(snapPath)
		if err != nil {
			return StagingMergeResult{}, fmt.Errorf("compress base SQLite database for merge: %w", err)
		}
		defer cleanGZ()
		if err := t.doMultipartJSON(ctx, endpoint, wireReq, []multipartFilePart{
			{FieldName: "baseDatabase", FileName: "base.db.gz", FilePath: gzPath},
		}, &res); err != nil {
			return StagingMergeResult{}, err
		}
		return res, nil
	}

	if err := t.doJSON(ctx, http.MethodPost, endpoint, wireReq, &res); err != nil {
		return StagingMergeResult{}, err
	}
	return res, nil
}

// RejectStagingSubmission calls POST /api/cloud/v1/staging/submissions/{id}/reject.
func (t *HTTPGatewayTransport) RejectStagingSubmission(ctx context.Context, req RejectSubmissionRequest) (StagingSubmissionSummary, error) {
	id := strings.TrimSpace(req.SubmissionID)
	if id == "" {
		return StagingSubmissionSummary{}, errors.New("submissionId is required")
	}
	endpoint := "/api/cloud/v1/staging/submissions/" + url.PathEscape(id) + "/reject"
	body := map[string]any{
		"reviewerNotes": strings.TrimSpace(req.ReviewerNotes),
		"actor":         strings.TrimSpace(req.Actor),
	}
	var summary StagingSubmissionSummary
	if err := t.doJSON(ctx, http.MethodPost, endpoint, body, &summary); err != nil {
		return StagingSubmissionSummary{}, err
	}
	return summary, nil
}

// ListBECMasterSnapshots calls GET /api/cloud/v1/snapshots.
func (t *HTTPGatewayTransport) ListBECMasterSnapshots(ctx context.Context) ([]SnapshotRecord, error) {
	var env struct {
		Snapshots []SnapshotRecord `json:"snapshots"`
	}
	if err := t.doJSON(ctx, http.MethodGet, "/api/cloud/v1/snapshots", nil, &env); err != nil {
		return nil, err
	}
	if env.Snapshots == nil {
		return []SnapshotRecord{}, nil
	}
	return env.Snapshots, nil
}

// CreateBECMasterSnapshot records a snapshot via POST /api/cloud/v1/snapshots and optionally
// downloads a local .sqlite / .rds / .gpkg export bundle via POST /api/cloud/v1/subset/pull.
func (t *HTTPGatewayTransport) CreateBECMasterSnapshot(
	ctx context.Context,
	s *vprocore.ContextService,
	contextID string,
	req CreateSnapshotRequest,
	bundleExporter SnapshotBundleExporterFunc,
) (SnapshotRecord, error) {
	tag, err := validateSnapshotTag(req.SnapshotTag)
	if err != nil {
		return SnapshotRecord{}, err
	}
	format := strings.ToLower(strings.TrimSpace(req.ExportFormat))
	if format != "" && format != "sqlite" && format != "rds" && format != "gpkg" {
		return SnapshotRecord{}, fmt.Errorf("unsupported snapshot exportFormat %q (expected sqlite, rds, or gpkg)", format)
	}
	destPath := strings.TrimSpace(req.DestinationPath)
	var (
		resolvedStage string
		parentInfo    os.FileInfo
		cleanupTemp   func()
	)
	if format != "" {
		if s == nil || contextID == "" {
			return SnapshotRecord{}, errors.New("active context is required when exporting a local snapshot file")
		}
		if destPath == "" {
			return SnapshotRecord{}, errors.New("destinationPath is required when exportFormat is specified")
		}
		if format != "sqlite" && bundleExporter == nil {
			return SnapshotRecord{}, fmt.Errorf("snapshot exporter for format %q is not wired", format)
		}
		stageSQLitePath := destPath
		if format == "sqlite" && !strings.EqualFold(filepath.Ext(stageSQLitePath), ".db") {
			stageSQLitePath += ".db"
		}
		if format != "sqlite" {
			tmpDir, tErr := os.MkdirTemp("", "vpro-snap-bundle-*")
			if tErr != nil {
				return SnapshotRecord{}, tErr
			}
			cleanupTemp = func() { _ = os.RemoveAll(tmpDir) }
			stageSQLitePath = filepath.Join(tmpDir, "SnapStage.db")
		}
		resolvedStage, parentInfo, err = vprocore.FreshSQLiteDestination(stageSQLitePath, "Snapshot")
		if err != nil {
			if cleanupTemp != nil {
				cleanupTemp()
			}
			return SnapshotRecord{}, err
		}
	}
	if cleanupTemp != nil {
		defer cleanupTemp()
	}

	payload := map[string]any{
		"snapshotTag":                 tag,
		"notes":                       strings.TrimSpace(req.Notes),
		"zoneFilter":                  strings.TrimSpace(req.ZoneFilter),
		"includeSensitiveCoordinates": req.IncludeSensitiveCoordinates,
	}
	var rec SnapshotRecord
	if err := t.doJSON(ctx, http.MethodPost, "/api/cloud/v1/snapshots", payload, &rec); err != nil {
		return SnapshotRecord{}, err
	}

	if format == "" {
		return rec, nil
	}

	filter := SubsetFilter{AllowFullCheckout: true}
	if z := strings.TrimSpace(req.ZoneFilter); z != "" {
		filter = SubsetFilter{Zones: []string{z}}
	}

	subRes, err := t.pullSubsetToFile(ctx, filter, "SnapExport", resolvedStage, parentInfo, !req.IncludeSensitiveCoordinates, false)
	if err != nil {
		return SnapshotRecord{}, err
	}
	rec.MaskedSensitivePlots = subRes.MaskedSensitivePlots

	if format == "sqlite" {
		rec.ExportedPath = subRes.DestinationPath
		if rec.ManifestSHA256 == "" {
			rec.ManifestSHA256 = subRes.DestinationSHA
		}
		return rec, nil
	}
	expPath, expSHA, err := bundleExporter(ctx, subRes.DestinationPath, "SnapExport", format, destPath)
	if err != nil {
		return SnapshotRecord{}, err
	}
	rec.ExportedPath = expPath
	if rec.ManifestSHA256 == "" {
		rec.ManifestSHA256 = expSHA
	}
	return rec, nil
}

// ListBECMasterDownloadLog calls GET /api/cloud/v1/admin/download-log?limit=N.
func (t *HTTPGatewayTransport) ListBECMasterDownloadLog(ctx context.Context, limit int) ([]DownloadLogEntry, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	var env struct {
		Entries []DownloadLogEntry `json:"entries"`
	}
	endpoint := fmt.Sprintf("/api/cloud/v1/admin/download-log?limit=%d", limit)
	if err := t.doJSON(ctx, http.MethodGet, endpoint, nil, &env); err != nil {
		return nil, err
	}
	if env.Entries == nil {
		return []DownloadLogEntry{}, nil
	}
	return env.Entries, nil
}

// VerifyBECMasterAuditChain calls POST /api/cloud/v1/audit/verify.
func (t *HTTPGatewayTransport) VerifyBECMasterAuditChain(ctx context.Context, limit int) (AuditChainVerification, error) {
	if limit < 0 {
		limit = 0
	}
	var res AuditChainVerification
	if err := t.doJSON(ctx, http.MethodPost, "/api/cloud/v1/audit/verify", map[string]int{"limit": limit}, &res); err != nil {
		return AuditChainVerification{}, err
	}
	return res, nil
}

// BootstrapSchemas calls POST /api/cloud/v1/admin/bootstrap.
func (t *HTTPGatewayTransport) BootstrapSchemas(ctx context.Context) (SchemaBootstrapResult, error) {
	var res SchemaBootstrapResult
	if err := t.doJSON(ctx, http.MethodPost, "/api/cloud/v1/admin/bootstrap", map[string]any{}, &res); err != nil {
		return SchemaBootstrapResult{}, err
	}
	return res, nil
}

// SeedBECMasterBaseline snapshots and uploads a local VP08 project to POST /api/cloud/v1/admin/seed-baseline.
func (t *HTTPGatewayTransport) SeedBECMasterBaseline(ctx context.Context, req SeedBaselineRequest) (SeedBaselineResult, error) {
	resolvedPath, project, err := resolveProjectInSQLiteFile(ctx, req.SourceDBPath, req.SourceProject)
	if err != nil {
		return SeedBaselineResult{}, err
	}
	snapPath, cleanSnap, err := createConsistentSQLiteSnapshot(ctx, resolvedPath)
	if err != nil {
		return SeedBaselineResult{}, fmt.Errorf("snapshot source SQLite database for baseline seed: %w", err)
	}
	defer cleanSnap()

	gzPath, cleanGZ, err := compressFileToTempGzip(snapPath)
	if err != nil {
		return SeedBaselineResult{}, fmt.Errorf("compress source SQLite database for baseline seed: %w", err)
	}
	defer cleanGZ()

	meta := map[string]any{
		"sourceProject":   project,
		"snapshotTag":     strings.TrimSpace(req.SnapshotTag),
		"replaceExisting": req.ReplaceExisting,
		"skipAudit":       req.SkipAudit,
		"notes":           strings.TrimSpace(req.Notes),
	}
	files := []multipartFilePart{
		{FieldName: "database", FileName: project + ".db.gz", FilePath: gzPath},
	}

	var res SeedBaselineResult
	if err := t.doMultipartJSON(ctx, "/api/cloud/v1/admin/seed-baseline", meta, files, &res); err != nil {
		return SeedBaselineResult{}, err
	}
	return res, nil
}
