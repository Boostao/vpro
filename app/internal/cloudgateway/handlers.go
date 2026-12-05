package cloudgateway

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/boostao/vpro/app/internal/authserver"
	"github.com/boostao/vpro/app/internal/cloudsync"
)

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
