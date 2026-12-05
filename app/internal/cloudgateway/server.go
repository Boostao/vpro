package cloudgateway

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/boostao/vpro/app/internal/authserver"
	"github.com/boostao/vpro/app/internal/cloudsync"
)

// Structured API error codes matching the frozen /api/cloud/v1/* contract.
const (
	ErrCodeUnauthorized             = "unauthorized"
	ErrCodeAccountDisabled          = "account_disabled"
	ErrCodeForbidden                = "forbidden"
	ErrCodeBadRequest               = "bad_request"
	ErrCodeNotFound                 = "not_found"
	ErrCodeConflict                 = "conflict"
	ErrCodeComplianceFailed         = "compliance_failed"
	ErrCodePayloadTooLarge          = "payload_too_large"
	ErrCodeRateLimited              = "rate_limited"
	ErrCodeRedactionMetadataMissing = "redaction_metadata_missing"
	ErrCodeServiceUnavailable       = "service_unavailable"
	ErrCodeInternalError            = "internal_error"
)

const (
	maxJSONBodyBytes               int64 = 2 << 20   // 2 MiB
	maxMultipartUploadBytes        int64 = 128 << 20 // 128 MiB
	maxSeedBaselineUploadBytes     int64 = 512 << 20 // 512 MiB
	maxUncompressedUploadBytes     int64 = 512 << 20 // 512 MiB gzip bomb ceiling for 128 MiB uploads
	maxUncompressedSeedUploadBytes int64 = 1 << 30   // 1 GiB gzip bomb ceiling for 512 MiB baseline seed
	multipartMemLimitBytes         int64 = 4 << 20   // spill larger uploads to temp disk promptly
)

// Config wires the Cloud BECMaster Sync HTTP Gateway Server.
// When Backend is nil, Server runs in healthy idle mode: /healthz and /readyz return 200
// while all /api/cloud/v1/* routes return 503 service_unavailable.
type Config struct {
	Backend       Backend
	Auth          *Authenticator
	TempDir       string
	RedactSecrets []string
	Now           func() time.Time
}

// Server serves /healthz, /readyz, and /api/cloud/v1/*.
type Server struct {
	backend       Backend
	auth          *Authenticator
	tempDir       string
	redactSecrets []string
	now           func() time.Time
	mux           *http.ServeMux
}

// NewServer constructs a Cloud BECMaster Sync HTTP gateway.
func NewServer(cfg Config) (*Server, error) {
	if cfg.Backend != nil && cfg.Auth == nil {
		return nil, errors.New("authenticator is required when backend is configured")
	}
	tempDir := strings.TrimSpace(cfg.TempDir)
	if tempDir != "" {
		if err := os.MkdirAll(tempDir, 0o700); err != nil {
			return nil, err
		}
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}

	s := &Server{
		backend:       cfg.Backend,
		auth:          cfg.Auth,
		tempDir:       tempDir,
		redactSecrets: cfg.RedactSecrets,
		now:           nowFn,
		mux:           http.NewServeMux(),
	}
	s.registerRoutes()
	return s, nil
}

// ServeHTTP sets no-store cache headers and dispatches to the registered routes.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /healthz", s.handleHealthz)
	s.mux.HandleFunc("GET /readyz", s.handleReadyz)

	// Viewer+ endpoints
	s.mux.HandleFunc("GET /api/cloud/v1/status", s.withRole(cloudsync.RoleModeViewer, s.handleStatus))
	s.mux.HandleFunc("GET /api/cloud/v1/standards/current", s.withRole(cloudsync.RoleModeViewer, s.handleStandardsCurrent))
	s.mux.HandleFunc("GET /api/cloud/v1/standards/current/vlists.db.gz", s.withRole(cloudsync.RoleModeViewer, s.handleStandardsVListsGzip))
	s.mux.HandleFunc("GET /api/cloud/v1/standards/tables/{table}", s.withRole(cloudsync.RoleModeViewer, s.handleStandardsTable))
	s.mux.HandleFunc("POST /api/cloud/v1/subset/preview", s.withRole(cloudsync.RoleModeViewer, s.handleSubsetPreview))
	s.mux.HandleFunc("POST /api/cloud/v1/subset/pull", s.withRole(cloudsync.RoleModeViewer, s.handleSubsetPull))
	s.mux.HandleFunc("POST /api/cloud/v1/query/env", s.withRole(cloudsync.RoleModeViewer, s.handleQueryEnv))
	s.mux.HandleFunc("POST /api/cloud/v1/query/veg", s.withRole(cloudsync.RoleModeViewer, s.handleQueryVeg))
	s.mux.HandleFunc("POST /api/cloud/v1/query/soil", s.withRole(cloudsync.RoleModeViewer, s.handleQuerySoil))
	s.mux.HandleFunc("POST /api/cloud/v1/query/audit", s.withRole(cloudsync.RoleModeViewer, s.handleQueryAudit))
	s.mux.HandleFunc("GET /api/cloud/v1/snapshots", s.withRole(cloudsync.RoleModeViewer, s.handleListSnapshots))

	// Contributor+ endpoints
	s.mux.HandleFunc("POST /api/cloud/v1/staging/submissions", s.withRole(cloudsync.RoleModeContributor, s.handleSubmitStaging))
	s.mux.HandleFunc("GET /api/cloud/v1/staging/submissions", s.withRole(cloudsync.RoleModeContributor, s.handleListStagingSubmissions))
	s.mux.HandleFunc("GET /api/cloud/v1/staging/submissions/{id}", s.withRole(cloudsync.RoleModeContributor, s.handleGetStagingSubmission))
	s.mux.HandleFunc("POST /api/cloud/v1/staging/submissions/{id}/reject", s.withRole(cloudsync.RoleModeContributor, s.handleRejectStaging))

	// Custodian-only endpoints
	s.mux.HandleFunc("POST /api/cloud/v1/standards/releases", s.withRole(cloudsync.RoleModeCustodian, s.handlePublishStandards))
	s.mux.HandleFunc("POST /api/cloud/v1/staging/submissions/{id}/merge-preview", s.withRole(cloudsync.RoleModeCustodian, s.handleMergePreview))
	s.mux.HandleFunc("POST /api/cloud/v1/staging/submissions/{id}/merge", s.withRole(cloudsync.RoleModeCustodian, s.handleMergeExecute))
	s.mux.HandleFunc("POST /api/cloud/v1/snapshots", s.withRole(cloudsync.RoleModeCustodian, s.handleCreateSnapshot))
	s.mux.HandleFunc("GET /api/cloud/v1/admin/download-log", s.withRole(cloudsync.RoleModeCustodian, s.handleDownloadLog))
	s.mux.HandleFunc("POST /api/cloud/v1/audit/verify", s.withRole(cloudsync.RoleModeCustodian, s.handleVerifyAudit))
	s.mux.HandleFunc("POST /api/cloud/v1/admin/bootstrap", s.withRole(cloudsync.RoleModeCustodian, s.handleBootstrap))
	s.mux.HandleFunc("POST /api/cloud/v1/admin/seed-baseline", s.withRole(cloudsync.RoleModeCustodian, s.handleSeedBaseline))

	// Structured JSON fallback for unknown /api/cloud/* paths or idle mode.
	s.mux.HandleFunc("/api/cloud/", s.handleCloudFallback)
}

type authedHandler func(w http.ResponseWriter, r *http.Request, actor cloudsync.ServerActor)

func (s *Server) withRole(minRole string, next authedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.backend == nil {
			s.writeError(w, http.StatusServiceUnavailable, ErrCodeServiceUnavailable, "Cloud BECMaster sync is not configured on this server.")
			return
		}
		actor, status, code, msg := s.auth.Authenticate(r.Context(), r)
		if status != 0 {
			s.writeError(w, status, code, msg)
			return
		}
		if !roleSatisfies(actor.NormalizedRole(), minRole) {
			s.writeError(w, http.StatusForbidden, ErrCodeForbidden, "Your VPro account role does not allow this action.")
			return
		}
		next(w, r, actor)
	}
}

func (s *Server) handleCloudFallback(w http.ResponseWriter, r *http.Request) {
	if s.backend == nil {
		s.writeError(w, http.StatusServiceUnavailable, ErrCodeServiceUnavailable, "Cloud BECMaster sync is not configured on this server.")
		return
	}
	s.writeError(w, http.StatusNotFound, ErrCodeNotFound, "Cloud sync endpoint not found.")
}

func roleSatisfies(actualRole, minRole string) bool {
	return roleRank(actualRole) >= roleRank(minRole)
}

func roleRank(role string) int {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case cloudsync.RoleModeCustodian:
		return 3
	case cloudsync.RoleModeContributor, "regional_ecologist":
		return 2
	case cloudsync.RoleModeViewer:
		return 1
	default:
		return 0
	}
}

type errorEnvelope struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

func (s *Server) writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(payload)
}

func (s *Server) writeError(w http.ResponseWriter, status int, code, msg string) {
	clean := authserver.RedactSecrets(strings.TrimSpace(msg), s.redactSecrets...)
	if clean == "" {
		clean = http.StatusText(status)
	}
	s.writeJSON(w, status, errorEnvelope{
		Error: clean,
		Code:  code,
	})
}

func (s *Server) writeBackendError(w http.ResponseWriter, op string, err error) {
	if err == nil {
		return
	}
	clean := authserver.RedactSecrets(err.Error(), s.redactSecrets...)
	switch {
	case errors.Is(err, cloudsync.ErrRedactionMetadataMissing):
		s.writeError(w, http.StatusServiceUnavailable, ErrCodeRedactionMetadataMissing, clean)
	case errors.Is(err, cloudsync.ErrCustodianNotConfigured):
		s.writeError(w, http.StatusServiceUnavailable, ErrCodeServiceUnavailable, clean)
	case errors.Is(err, cloudsync.ErrForbidden):
		s.writeError(w, http.StatusForbidden, ErrCodeForbidden, clean)
	case errors.Is(err, cloudsync.ErrNotFound):
		s.writeError(w, http.StatusNotFound, ErrCodeNotFound, clean)
	case errors.Is(err, cloudsync.ErrConflict):
		s.writeError(w, http.StatusConflict, ErrCodeConflict, clean)
	case errors.Is(err, cloudsync.ErrComplianceFailed):
		s.writeError(w, http.StatusUnprocessableEntity, ErrCodeComplianceFailed, clean)
	case errors.Is(err, cloudsync.ErrBadRequest):
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, clean)
	default:
		log.Printf("vpro-sync: %s failed: %s", op, clean)
		s.writeError(w, http.StatusInternalServerError, ErrCodeInternalError, "Cloud BECMaster request failed.")
	}
}
