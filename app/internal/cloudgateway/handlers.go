package cloudgateway

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/boostao/vpro/app/internal/authserver"
	"github.com/boostao/vpro/app/internal/cloudsync"
)

var sqliteFileMagic = []byte("SQLite format 3\x00")

var errUploadTooLarge = errors.New("uploaded payload exceeds size limit")

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	if s.backend == nil {
		s.writeJSON(w, http.StatusOK, map[string]any{
			"ok":         true,
			"configured": false,
			"mode":       "idle",
		})
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"configured": true,
	})
}

func (s *Server) handleReadyz(w http.ResponseWriter, r *http.Request) {
	if s.backend == nil {
		s.writeJSON(w, http.StatusOK, map[string]any{
			"ok":         true,
			"configured": false,
			"mode":       "idle",
		})
		return
	}
	if s.auth != nil {
		if err := s.auth.Ping(r.Context()); err != nil {
			s.writeJSON(w, http.StatusServiceUnavailable, map[string]any{
				"ok":         false,
				"configured": true,
				"error":      authserver.RedactSecrets("auth database unavailable: "+err.Error(), s.redactSecrets...),
				"code":       ErrCodeServiceUnavailable,
			})
			return
		}
	}
	if err := s.backend.Ping(r.Context()); err != nil {
		s.writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"ok":         false,
			"configured": true,
			"error":      authserver.RedactSecrets("becmaster database unavailable: "+err.Error(), s.redactSecrets...),
			"code":       ErrCodeServiceUnavailable,
		})
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"configured": true,
	})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request, actor cloudsync.ServerActor) {
	report, err := s.backend.Status(r.Context(), actor)
	if err != nil {
		s.writeBackendError(w, "status", err)
		return
	}
	s.writeJSON(w, http.StatusOK, report)
}

func (s *Server) handleStandardsCurrent(w http.ResponseWriter, r *http.Request, _ cloudsync.ServerActor) {
	info, err := s.backend.GetCurrentStandards(r.Context())
	if err != nil {
		s.writeBackendError(w, "standards/current", err)
		return
	}
	setStandardsHeaders(w, info)
	if ifNoneMatchMatches(r.Header.Get("If-None-Match"), info.VListsSHA256) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	s.writeJSON(w, http.StatusOK, info)
}

func (s *Server) handleStandardsVListsGzip(w http.ResponseWriter, r *http.Request, _ cloudsync.ServerActor) {
	if inm := strings.TrimSpace(r.Header.Get("If-None-Match")); inm != "" {
		info, err := s.backend.GetCurrentStandards(r.Context())
		if err != nil {
			s.writeBackendError(w, "standards/current/vlists.db.gz metadata", err)
			return
		}
		if ifNoneMatchMatches(inm, info.VListsSHA256) {
			setStandardsHeaders(w, info)
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}

	payload, err := s.backend.DownloadCurrentStandardsVListsGzip(r.Context())
	if err != nil {
		s.writeBackendError(w, "standards/current/vlists.db.gz", err)
		return
	}
	setStandardsHeaders(w, payload.Info)
	if ifNoneMatchMatches(r.Header.Get("If-None-Match"), payload.Info.VListsSHA256) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Length", strconv.Itoa(len(payload.GzipBytes)))
	w.Header().Set("Content-Disposition", `attachment; filename="VLists.db.gz"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload.GzipBytes)
}

func (s *Server) handleStandardsTable(w http.ResponseWriter, r *http.Request, _ cloudsync.ServerActor) {
	table := strings.TrimSpace(r.PathValue("table"))
	res, err := s.backend.QueryStandardsTable(r.Context(), table)
	if err != nil {
		s.writeBackendError(w, "standards/tables/"+table, err)
		return
	}
	s.writeJSON(w, http.StatusOK, res)
}

func (s *Server) handlePublishStandards(w http.ResponseWriter, r *http.Request, actor cloudsync.ServerActor) {
	form, cleanup, ok := s.parseMultipartRequest(w, r, maxMultipartUploadBytes)
	if !ok {
		return
	}
	defer cleanup()

	var req cloudsync.PublishStandardsRequest
	if rawMeta := strings.TrimSpace(firstFormValue(form, "meta")); rawMeta != "" {
		if err := json.Unmarshal([]byte(rawMeta), &req); err != nil {
			s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Invalid standards release metadata JSON.")
			return
		}
	}
	// Never trust client-supplied local paths on the server.
	req.VListsPath = ""
	req.BECDBPath = ""
	req.VMetaDataPath = ""

	var tmpFiles []string
	defer func() {
		for _, p := range tmpFiles {
			removeSQLiteTempFile(p)
		}
	}()

	if fp := firstFormFile(form, "vlists"); fp != "" {
		p, ok := s.materializeUploadedSQLite(w, fp, "vpro-vlists-", maxUncompressedUploadBytes)
		if !ok {
			return
		}
		tmpFiles = append(tmpFiles, p)
		req.VListsPath = p
	}
	if fp := firstFormFile(form, "becdb"); fp != "" {
		p, ok := s.materializeUploadedSQLite(w, fp, "vpro-becdb-", maxUncompressedUploadBytes)
		if !ok {
			return
		}
		tmpFiles = append(tmpFiles, p)
		req.BECDBPath = p
	}
	if fp := firstFormFile(form, "vmetadata"); fp != "" {
		p, ok := s.materializeUploadedSQLite(w, fp, "vpro-vmetadata-", maxUncompressedUploadBytes)
		if !ok {
			return
		}
		tmpFiles = append(tmpFiles, p)
		req.VMetaDataPath = p
	}

	res, err := s.backend.PublishStandards(r.Context(), actor, req)
	if err != nil {
		s.writeBackendError(w, "standards/releases", err)
		return
	}
	s.writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleSubsetPreview(w http.ResponseWriter, r *http.Request, actor cloudsync.ServerActor) {
	var filter cloudsync.SubsetFilter
	if !s.decodeJSONBody(w, r, &filter, true) {
		return
	}
	res, err := s.backend.PreviewSubset(r.Context(), actor, filter)
	if err != nil {
		s.writeBackendError(w, "subset/preview", err)
		return
	}
	s.writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleSubsetPull(w http.ResponseWriter, r *http.Request, actor cloudsync.ServerActor) {
	var req cloudsync.PullSubsetGatewayRequest
	if !s.decodeJSONBody(w, r, &req, false) {
		return
	}
	// Defense-in-depth: unconditionally force rare-plant redaction AND download audit logging ON
	// for non-custodians at the HTTP layer.
	if !actor.IsCustodian() {
		req.MaskSensitiveCoordinates = true
		forceLog := true
		req.LogDownload = &forceLog
	}

	tmpPath, err := s.newTempSQLitePath("vpro-subset-")
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, ErrCodeInternalError, "Unable to allocate temporary staging space.")
		return
	}
	defer removeSQLiteTempFile(tmpPath)

	meta, err := s.backend.PullSubsetToFile(r.Context(), actor, req, tmpPath)
	if err != nil {
		s.writeBackendError(w, "subset/pull", err)
		return
	}

	f, err := os.Open(tmpPath)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, ErrCodeInternalError, "Unable to open generated subset database.")
		return
	}
	defer f.Close()

	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.db.gz"`, sanitizeFilenameToken(meta.TargetProject)))
	w.Header().Set("X-VPro-Target-Project", meta.TargetProject)
	w.Header().Set("X-VPro-SHA256", meta.SHA256)
	w.Header().Set("X-VPro-Plot-Count", strconv.Itoa(meta.PlotCount))
	w.Header().Set("X-VPro-Veg-Count", strconv.Itoa(meta.VegCount))
	w.Header().Set("X-VPro-Humus-Count", strconv.Itoa(meta.HumusCount))
	w.Header().Set("X-VPro-Mineral-Count", strconv.Itoa(meta.MineralCount))
	w.Header().Set("X-VPro-Other-Count", strconv.Itoa(meta.OtherCount))
	w.Header().Set("X-VPro-Metadata-Count", strconv.Itoa(meta.MetadataCount))
	w.Header().Set("X-VPro-Masked-Sensitive-Plots", strconv.Itoa(meta.MaskedSensitivePlots))
	w.Header().Set("X-VPro-Download-Log-Id", strconv.FormatInt(meta.DownloadLogID, 10))
	w.WriteHeader(http.StatusOK)

	gz, err := gzip.NewWriterLevel(w, gzip.BestSpeed)
	if err != nil {
		return
	}
	_, _ = io.Copy(gz, f)
	_ = gz.Close()
}

func (s *Server) handleQueryEnv(w http.ResponseWriter, r *http.Request, actor cloudsync.ServerActor) {
	var req cloudsync.QueryEnvRequest
	if !s.decodeJSONBody(w, r, &req, true) {
		return
	}
	// Defense-in-depth: unconditionally force rare-plant redaction ON for non-custodians at the HTTP layer.
	if !actor.IsCustodian() {
		req.MaskSensitiveCoordinates = true
	}
	res, err := s.backend.QueryEnv(r.Context(), actor, req)
	if err != nil {
		s.writeBackendError(w, "query/env", err)
		return
	}
	s.writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleQueryVeg(w http.ResponseWriter, r *http.Request, actor cloudsync.ServerActor) {
	var req cloudsync.QueryVegRequest
	if !s.decodeJSONBody(w, r, &req, true) {
		return
	}
	res, err := s.backend.QueryVeg(r.Context(), actor, req)
	if err != nil {
		s.writeBackendError(w, "query/veg", err)
		return
	}
	s.writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleQuerySoil(w http.ResponseWriter, r *http.Request, actor cloudsync.ServerActor) {
	var req cloudsync.QuerySoilRequest
	if !s.decodeJSONBody(w, r, &req, true) {
		return
	}
	res, err := s.backend.QuerySoil(r.Context(), actor, req)
	if err != nil {
		s.writeBackendError(w, "query/soil", err)
		return
	}
	s.writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleQueryAudit(w http.ResponseWriter, r *http.Request, actor cloudsync.ServerActor) {
	var req cloudsync.QueryAuditRequest
	if !s.decodeJSONBody(w, r, &req, true) {
		return
	}
	res, err := s.backend.QueryAudit(r.Context(), actor, req)
	if err != nil {
		s.writeBackendError(w, "query/audit", err)
		return
	}
	s.writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleSubmitStaging(w http.ResponseWriter, r *http.Request, actor cloudsync.ServerActor) {
	form, cleanup, ok := s.parseMultipartRequest(w, r, maxMultipartUploadBytes)
	if !ok {
		return
	}
	defer cleanup()

	rawMeta := strings.TrimSpace(firstFormValue(form, "meta"))
	if rawMeta == "" {
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Multipart field 'meta' is required.")
		return
	}
	var meta cloudsync.StagingIngestMeta
	if err := json.Unmarshal([]byte(rawMeta), &meta); err != nil {
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Invalid staging submission metadata JSON.")
		return
	}

	// Honor custodianOverride ONLY when the live-verified actor is a custodian.
	if !actor.IsCustodian() {
		meta.CustodianOverride = false
	}

	// Enforce compliance gate at the HTTP boundary as well as server-side in ServerExecutor.
	if !meta.Compliance.Passed && !meta.CustodianOverride {
		s.writeError(
			w,
			http.StatusUnprocessableEntity,
			ErrCodeComplianceFailed,
			fmt.Sprintf("Staging upload blocked by pre-flight compliance gate (%d blocking violation(s)).", meta.Compliance.BlockingCount),
		)
		return
	}

	dbFile := firstFormFile(form, "database")
	if dbFile == "" {
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Multipart file 'database' (.db or .db.gz) is required.")
		return
	}
	tmpPath, ok := s.materializeUploadedSQLite(w, dbFile, "vpro-staging-", maxUncompressedUploadBytes)
	if !ok {
		return
	}
	defer removeSQLiteTempFile(tmpPath)

	res, err := s.backend.IngestStagingSubmission(r.Context(), actor, meta, tmpPath)
	if err != nil {
		s.writeBackendError(w, "staging/submissions", err)
		return
	}
	s.writeJSON(w, http.StatusCreated, res)
}

func (s *Server) handleListStagingSubmissions(w http.ResponseWriter, r *http.Request, actor cloudsync.ServerActor) {
	q := r.URL.Query()
	limit, ok := parseOptionalLimit(w, q.Get("limit"), 0, 500)
	if !ok {
		return
	}
	filter := cloudsync.ListSubmissionsFilter{
		Status:      strings.TrimSpace(q.Get("status")),
		SubmittedBy: strings.TrimSpace(q.Get("submittedBy")),
		Limit:       limit,
	}
	items, err := s.backend.ListStagingSubmissions(r.Context(), actor, filter)
	if err != nil {
		s.writeBackendError(w, "staging/submissions list", err)
		return
	}
	if items == nil {
		items = []cloudsync.StagingSubmissionSummary{}
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"submissions": items,
	})
}

func (s *Server) handleGetStagingSubmission(w http.ResponseWriter, r *http.Request, actor cloudsync.ServerActor) {
	subID := strings.TrimSpace(r.PathValue("id"))
	detail, err := s.backend.GetStagingSubmissionDetail(r.Context(), actor, subID)
	if err != nil {
		s.writeBackendError(w, "staging/submissions/"+subID, err)
		return
	}
	s.writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleMergePreview(w http.ResponseWriter, r *http.Request, actor cloudsync.ServerActor) {
	subID := strings.TrimSpace(r.PathValue("id"))
	var req cloudsync.StagingMergePreviewRequest
	var baseTmpPath string
	defer func() {
		if baseTmpPath != "" {
			removeSQLiteTempFile(baseTmpPath)
		}
	}()

	if isMultipartRequest(r) {
		form, cleanup, ok := s.parseMultipartRequest(w, r, maxMultipartUploadBytes)
		if !ok {
			return
		}
		defer cleanup()
		if rawMeta := strings.TrimSpace(firstFormValue(form, "meta")); rawMeta != "" {
			if err := json.Unmarshal([]byte(rawMeta), &req); err != nil {
				s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Invalid merge preview metadata JSON.")
				return
			}
		}
		req.BaseDBPath = ""
		if fp := firstFormFile(form, "baseDatabase"); fp != "" {
			p, ok := s.materializeUploadedSQLite(w, fp, "vpro-merge-base-", maxUncompressedUploadBytes)
			if !ok {
				return
			}
			baseTmpPath = p
			req.BaseDBPath = p
		}
	} else {
		if !s.decodeJSONBody(w, r, &req, true) {
			return
		}
		req.BaseDBPath = ""
	}
	req.SubmissionID = subID

	preview, err := s.backend.PreviewStagingMerge(r.Context(), actor, req)
	if err != nil {
		s.writeBackendError(w, "staging/merge-preview", err)
		return
	}
	s.writeJSON(w, http.StatusOK, preview)
}

func (s *Server) handleMergeExecute(w http.ResponseWriter, r *http.Request, actor cloudsync.ServerActor) {
	subID := strings.TrimSpace(r.PathValue("id"))
	var req cloudsync.StagingMergeExecuteRequest
	var baseTmpPath string
	defer func() {
		if baseTmpPath != "" {
			removeSQLiteTempFile(baseTmpPath)
		}
	}()

	if isMultipartRequest(r) {
		form, cleanup, ok := s.parseMultipartRequest(w, r, maxMultipartUploadBytes)
		if !ok {
			return
		}
		defer cleanup()
		rawMeta := strings.TrimSpace(firstFormValue(form, "meta"))
		if rawMeta == "" {
			s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Multipart field 'meta' is required for merge execution.")
			return
		}
		if err := json.Unmarshal([]byte(rawMeta), &req); err != nil {
			s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Invalid merge execution metadata JSON.")
			return
		}
		req.BaseDBPath = ""
		if fp := firstFormFile(form, "baseDatabase"); fp != "" {
			p, ok := s.materializeUploadedSQLite(w, fp, "vpro-merge-base-", maxUncompressedUploadBytes)
			if !ok {
				return
			}
			baseTmpPath = p
			req.BaseDBPath = p
		}
	} else {
		if !s.decodeJSONBody(w, r, &req, false) {
			return
		}
		req.BaseDBPath = ""
	}
	req.SubmissionID = subID

	res, err := s.backend.ExecuteStagingMerge(r.Context(), actor, req)
	if err != nil {
		s.writeBackendError(w, "staging/merge", err)
		return
	}
	s.writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleRejectStaging(w http.ResponseWriter, r *http.Request, actor cloudsync.ServerActor) {
	subID := strings.TrimSpace(r.PathValue("id"))
	var req cloudsync.RejectSubmissionRequest
	if !s.decodeJSONBody(w, r, &req, false) {
		return
	}
	req.SubmissionID = subID
	summary, err := s.backend.RejectStagingSubmission(r.Context(), actor, req)
	if err != nil {
		s.writeBackendError(w, "staging/reject", err)
		return
	}
	s.writeJSON(w, http.StatusOK, summary)
}

func (s *Server) handleListSnapshots(w http.ResponseWriter, r *http.Request, _ cloudsync.ServerActor) {
	limit, ok := parseOptionalLimit(w, r.URL.Query().Get("limit"), 100, 500)
	if !ok {
		return
	}
	items, err := s.backend.ListSnapshots(r.Context(), limit)
	if err != nil {
		s.writeBackendError(w, "snapshots list", err)
		return
	}
	if items == nil {
		items = []cloudsync.SnapshotRecord{}
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"snapshots": items,
	})
}

func (s *Server) handleCreateSnapshot(w http.ResponseWriter, r *http.Request, actor cloudsync.ServerActor) {
	var req cloudsync.CreateSnapshotRequest
	if !s.decodeJSONBody(w, r, &req, false) {
		return
	}
	// Server only records becmaster.snapshots; never write local files on server disk.
	req.ExportFormat = ""
	req.DestinationPath = ""

	rec, err := s.backend.CreateSnapshot(r.Context(), actor, req)
	if err != nil {
		s.writeBackendError(w, "snapshots create", err)
		return
	}
	s.writeJSON(w, http.StatusCreated, rec)
}

func (s *Server) handleDownloadLog(w http.ResponseWriter, r *http.Request, actor cloudsync.ServerActor) {
	limit, ok := parseOptionalLimit(w, r.URL.Query().Get("limit"), 50, 500)
	if !ok {
		return
	}
	entries, err := s.backend.ListDownloadLog(r.Context(), actor, limit)
	if err != nil {
		s.writeBackendError(w, "admin/download-log", err)
		return
	}
	if entries == nil {
		entries = []cloudsync.DownloadLogEntry{}
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"entries": entries,
	})
}

func (s *Server) handleVerifyAudit(w http.ResponseWriter, r *http.Request, actor cloudsync.ServerActor) {
	var body struct {
		Limit int `json:"limit,omitempty"`
	}
	if !s.decodeJSONBody(w, r, &body, true) {
		return
	}
	if body.Limit < 0 {
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "limit must be >= 0.")
		return
	}
	res, err := s.backend.VerifyAuditChain(r.Context(), actor, body.Limit)
	if err != nil {
		s.writeBackendError(w, "audit/verify", err)
		return
	}
	s.writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request, actor cloudsync.ServerActor) {
	var empty map[string]any
	if !s.decodeJSONBody(w, r, &empty, true) {
		return
	}
	res, err := s.backend.BootstrapSchemas(r.Context(), actor)
	if err != nil {
		s.writeBackendError(w, "admin/bootstrap", err)
		return
	}
	s.writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleSeedBaseline(w http.ResponseWriter, r *http.Request, actor cloudsync.ServerActor) {
	form, cleanup, ok := s.parseMultipartRequest(w, r, maxSeedBaselineUploadBytes)
	if !ok {
		return
	}
	defer cleanup()

	var req cloudsync.SeedBaselineRequest
	if rawMeta := strings.TrimSpace(firstFormValue(form, "meta")); rawMeta != "" {
		if err := json.Unmarshal([]byte(rawMeta), &req); err != nil {
			s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Invalid seed baseline metadata JSON.")
			return
		}
	}
	req.SourceDBPath = ""

	dbFile := firstFormFile(form, "database")
	if dbFile == "" {
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Multipart file 'database' (.db or .db.gz) is required.")
		return
	}
	tmpPath, ok := s.materializeUploadedSQLite(w, dbFile, "vpro-seed-", maxUncompressedSeedUploadBytes)
	if !ok {
		return
	}
	defer removeSQLiteTempFile(tmpPath)
	req.SourceDBPath = tmpPath

	res, err := s.backend.SeedBaseline(r.Context(), actor, req)
	if err != nil {
		s.writeBackendError(w, "admin/seed-baseline", err)
		return
	}
	s.writeJSON(w, http.StatusOK, res)
}

func (s *Server) decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any, allowEmpty bool) bool {
	if r.Body == nil {
		if allowEmpty {
			return true
		}
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Request body is required.")
		return false
	}
	limited := http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	raw, err := io.ReadAll(limited)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			s.writeError(w, http.StatusRequestEntityTooLarge, ErrCodePayloadTooLarge, "Request body exceeds size limit.")
			return false
		}
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Unable to read request body.")
		return false
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		if allowEmpty {
			return true
		}
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Request JSON body is required.")
		return false
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Invalid JSON request body.")
		return false
	}
	return true
}

type streamedMultipartForm struct {
	values map[string][]string
	files  map[string][]string // field name -> spilled temp file path inside s.tempDir
}

func (f *streamedMultipartForm) removeAll() {
	if f == nil {
		return
	}
	for _, paths := range f.files {
		for _, p := range paths {
			_ = os.Remove(p)
		}
	}
}

func (s *Server) parseMultipartRequest(w http.ResponseWriter, r *http.Request, maxBytes int64) (*streamedMultipartForm, func(), bool) {
	if !isMultipartRequest(r) {
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Expected multipart/form-data request.")
		return nil, nil, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	mr, err := r.MultipartReader()
	if err != nil {
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Invalid multipart/form-data body.")
		return nil, nil, false
	}

	form := &streamedMultipartForm{
		values: map[string][]string{},
		files:  map[string][]string{},
	}
	cleanup := func() {
		form.removeAll()
	}
	handleReadErr := func(err error) {
		cleanup()
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) || strings.Contains(strings.ToLower(err.Error()), "request body too large") {
			s.writeError(w, http.StatusRequestEntityTooLarge, ErrCodePayloadTooLarge, "Multipart upload exceeds size limit.")
			return
		}
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Unable to parse multipart upload.")
	}

	var valueBytesUsed int64
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			handleReadErr(err)
			return nil, nil, false
		}
		name := part.FormName()
		if name == "" {
			_ = part.Close()
			continue
		}
		if part.FileName() == "" {
			remaining := multipartMemLimitBytes - valueBytesUsed
			if remaining < 0 {
				remaining = 0
			}
			raw, readErr := io.ReadAll(io.LimitReader(part, remaining+1))
			_ = part.Close()
			if readErr != nil {
				handleReadErr(readErr)
				return nil, nil, false
			}
			if int64(len(raw)) > remaining {
				cleanup()
				s.writeError(w, http.StatusRequestEntityTooLarge, ErrCodePayloadTooLarge, "Multipart metadata field exceeds size limit.")
				return nil, nil, false
			}
			valueBytesUsed += int64(len(raw))
			form.values[name] = append(form.values[name], string(raw))
			continue
		}

		// Spill uploaded file parts directly into s.tempDir instead of os.TempDir().
		tmpFile, tmpErr := os.CreateTemp(s.tempDir, "vpro-mp-*.part")
		if tmpErr != nil {
			_ = part.Close()
			cleanup()
			s.writeError(w, http.StatusInternalServerError, ErrCodeInternalError, "Unable to allocate temporary upload storage.")
			return nil, nil, false
		}
		tmpPath := tmpFile.Name()
		_ = tmpFile.Chmod(0o600)
		form.files[name] = append(form.files[name], tmpPath)

		_, copyErr := io.Copy(tmpFile, part)
		closeErr := tmpFile.Close()
		_ = part.Close()
		if copyErr != nil {
			handleReadErr(copyErr)
			return nil, nil, false
		}
		if closeErr != nil {
			cleanup()
			s.writeError(w, http.StatusInternalServerError, ErrCodeInternalError, "Unable to finalize temporary upload part.")
			return nil, nil, false
		}
	}

	return form, cleanup, true
}

func (s *Server) materializeUploadedSQLite(w http.ResponseWriter, srcPath string, prefix string, maxUncompressed int64) (string, bool) {
	src, err := os.Open(srcPath)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Unable to read uploaded database file.")
		return "", false
	}
	defer src.Close()

	br := bufio.NewReaderSize(src, 64<<10)
	peek, err := br.Peek(2)
	if err != nil && !errors.Is(err, io.EOF) {
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Uploaded database file is empty or unreadable.")
		return "", false
	}
	if len(peek) < 2 {
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Uploaded database file is empty.")
		return "", false
	}

	var reader io.Reader = br
	var gz *gzip.Reader
	if peek[0] == 0x1f && peek[1] == 0x8b {
		gz, err = gzip.NewReader(br)
		if err != nil {
			s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Uploaded file has invalid gzip framing.")
			return "", false
		}
		defer gz.Close()
		reader = gz
	}

	tmpPath, err := s.newTempSQLitePath(prefix)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, ErrCodeInternalError, "Unable to allocate temporary storage for upload.")
		return "", false
	}
	outFile, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_TRUNC|os.O_RDWR, 0o600)
	if err != nil {
		removeSQLiteTempFile(tmpPath)
		s.writeError(w, http.StatusInternalServerError, ErrCodeInternalError, "Unable to create temporary upload file.")
		return "", false
	}

	header := make([]byte, len(sqliteFileMagic))
	if _, err := io.ReadFull(reader, header); err != nil {
		_ = outFile.Close()
		removeSQLiteTempFile(tmpPath)
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Uploaded database is not a valid SQLite 3 file.")
		return "", false
	}
	if !bytes.Equal(header, sqliteFileMagic) {
		_ = outFile.Close()
		removeSQLiteTempFile(tmpPath)
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Uploaded database is not a valid SQLite 3 file.")
		return "", false
	}
	if _, err := outFile.Write(header); err != nil {
		_ = outFile.Close()
		removeSQLiteTempFile(tmpPath)
		s.writeError(w, http.StatusInternalServerError, ErrCodeInternalError, "Unable to write temporary upload file.")
		return "", false
	}

	remainingCap := maxUncompressed - int64(len(header))
	written, err := io.Copy(outFile, io.LimitReader(reader, remainingCap+1))
	if err != nil {
		_ = outFile.Close()
		removeSQLiteTempFile(tmpPath)
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Uploaded database stream ended unexpectedly or failed decompression.")
		return "", false
	}
	if written > remainingCap {
		_ = outFile.Close()
		removeSQLiteTempFile(tmpPath)
		s.writeError(w, http.StatusRequestEntityTooLarge, ErrCodePayloadTooLarge, errUploadTooLarge.Error())
		return "", false
	}
	if err := outFile.Close(); err != nil {
		removeSQLiteTempFile(tmpPath)
		s.writeError(w, http.StatusInternalServerError, ErrCodeInternalError, "Unable to finalize temporary upload file.")
		return "", false
	}
	return tmpPath, true
}

func (s *Server) newTempSQLitePath(prefix string) (string, error) {
	f, err := os.CreateTemp(s.tempDir, prefix+"*.db")
	if err != nil {
		return "", err
	}
	p := f.Name()
	_ = f.Chmod(0o600)
	if err := f.Close(); err != nil {
		_ = os.Remove(p)
		return "", err
	}
	return p, nil
}

func removeSQLiteTempFile(path string) {
	if path == "" {
		return
	}
	_ = os.Remove(path)
	_ = os.Remove(path + "-wal")
	_ = os.Remove(path + "-shm")
}

func setStandardsHeaders(w http.ResponseWriter, info cloudsync.StandardsCurrentInfo) {
	if info.VListsSHA256 != "" {
		w.Header().Set("ETag", fmt.Sprintf("%q", info.VListsSHA256))
		w.Header().Set("X-VPro-SHA256", info.VListsSHA256)
	}
	if info.ReleaseID != "" {
		w.Header().Set("X-VPro-Release-Id", info.ReleaseID)
	}
	if info.BECVersion != "" {
		w.Header().Set("X-VPro-BEC-Version", info.BECVersion)
	}
	if info.TaxonomyVersion != "" {
		w.Header().Set("X-VPro-Taxonomy-Version", info.TaxonomyVersion)
	}
}

func ifNoneMatchMatches(headerVal, sha256Hex string) bool {
	sha := strings.TrimSpace(sha256Hex)
	raw := strings.TrimSpace(headerVal)
	if sha == "" || raw == "" {
		return false
	}
	for _, token := range strings.Split(raw, ",") {
		t := strings.TrimSpace(token)
		if t == "*" {
			return true
		}
		t = strings.TrimPrefix(t, "W/")
		t = strings.Trim(t, `"`)
		if strings.EqualFold(t, sha) {
			return true
		}
	}
	return false
}

func isMultipartRequest(r *http.Request) bool {
	ct := strings.TrimSpace(r.Header.Get("Content-Type"))
	if ct == "" {
		return false
	}
	mediaType, _, err := mime.ParseMediaType(ct)
	if err != nil {
		return false
	}
	return strings.EqualFold(mediaType, "multipart/form-data")
}

func firstFormValue(form *streamedMultipartForm, key string) string {
	if form == nil {
		return ""
	}
	vals := form.values[key]
	if len(vals) == 0 {
		return ""
	}
	return vals[0]
}

func firstFormFile(form *streamedMultipartForm, key string) string {
	if form == nil {
		return ""
	}
	files := form.files[key]
	if len(files) == 0 {
		return ""
	}
	return files[0]
}

func parseOptionalLimit(w http.ResponseWriter, raw string, defaultVal, maxVal int) (int, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return defaultVal, true
	}
	n, err := strconv.Atoi(trimmed)
	if err != nil || n < 0 {
		// Delegate formatting to standard error shape without leaking internals.
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(errorEnvelope{
			Error: "Query parameter 'limit' must be a non-negative integer.",
			Code:  ErrCodeBadRequest,
		})
		return 0, false
	}
	if maxVal > 0 && n > maxVal {
		n = maxVal
	}
	return n, true
}

func sanitizeFilenameToken(name string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(name) {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "subset"
	}
	return b.String()
}
