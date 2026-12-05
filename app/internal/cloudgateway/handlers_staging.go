package cloudgateway

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/boostao/vpro/app/internal/cloudsync"
)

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
