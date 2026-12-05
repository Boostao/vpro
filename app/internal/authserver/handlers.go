package authserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxAuthRequestBodyBytes = 64 * 1024 // 64 KiB
	maxDisplayNameRunes     = 120
	maxDeviceFieldRunes     = 128

	// Exact error codes required by the /api/auth/* HTTP contract.
	ErrCodeInvalidCredentials = "invalid_credentials"
	ErrCodeEmailExists        = "email_exists"
	ErrCodeAccountDisabled    = "account_disabled"
	ErrCodeInvalidCode        = "invalid_code"
	ErrCodeRateLimited        = "rate_limited"
	ErrCodeForbidden          = "forbidden"
	ErrCodeUnauthorized       = "unauthorized"
	ErrCodeBadRequest         = "bad_request"

	forgotPasswordGenericMessage = "If an account exists for that email, a reset code has been sent."
)

// Config configures an authserver.Server instance.
type Config struct {
	Env                string
	Store              Store
	Signer             *TokenSigner
	SignerConfig       SignerConfig
	Mailer             Mailer
	MailerConfig       MailerConfig
	BootstrapAdminsCSV string
	RateLimit          RateLimitConfig
	Hasher             *PasswordHasher
	Now                func() time.Time
	CleanupInterval    time.Duration // 0 uses DefaultCleanupInterval; <0 disables periodic cleanup.
	SecretsToRedact    []string
}

// AuthResponse is the JSON payload returned by register, login, refresh, and reset-password.
type AuthResponse struct {
	AccessToken      string   `json:"accessToken"`
	RefreshToken     string   `json:"refreshToken"`
	ExpiresAt        string   `json:"expiresAt"`
	OfflineExpiresAt string   `json:"offlineExpiresAt"`
	PublicKey        string   `json:"publicKey"`
	Kid              string   `json:"kid"`
	User             AuthUser `json:"user"`
}

// ErrorResponse is the structured JSON error body returned by all /api/auth/* endpoints.
type ErrorResponse struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

// Server serves the /api/auth/* HTTP endpoints.
type Server struct {
	store           Store
	signer          *TokenSigner
	mailer          Mailer
	hasher          *PasswordHasher
	limiter         *RateLimiter
	rateLimitCfg    RateLimitConfig
	bootstrapAdmins map[string]struct{}
	nowFunc         func() time.Time
	dummyHash       string
	secrets         []string

	closeOnce     sync.Once
	cleanupCancel context.CancelFunc
	cleanupWG     sync.WaitGroup

	mailCtx    context.Context
	mailCancel context.CancelFunc
	mailSem    chan struct{}
	mailWG     sync.WaitGroup
}

// NewServer initializes the central auth server, signing key, mailer, rate limiter,
// and timing-equalization dummy hash.
func NewServer(cfg Config) (*Server, error) {
	if cfg.Store == nil {
		return nil, errors.New("authserver requires a non-nil Store")
	}

	env := strings.ToLower(strings.TrimSpace(cfg.Env))
	if env == "" {
		env = "dev"
	}

	signer := cfg.Signer
	if signer == nil {
		sc := cfg.SignerConfig
		if strings.TrimSpace(sc.Env) == "" {
			sc.Env = env
		}
		var err error
		signer, err = LoadOrCreateTokenSigner(sc)
		if err != nil {
			return nil, RedactError("initialize auth token signer", err, cfg.SecretsToRedact...)
		}
		if signer.Ephemeral() {
			log.Printf("vpro-auth warning: using ephemeral dev Ed25519 signing key (set VPRO_AUTH_SIGNING_KEY or VPRO_AUTH_SIGNING_KEY_FILE to persist across restarts)")
		}
	}

	mailer := cfg.Mailer
	if mailer == nil {
		mc := cfg.MailerConfig
		if strings.TrimSpace(mc.Env) == "" {
			mc.Env = env
		}
		var err error
		mailer, err = NewMailerFromConfig(mc)
		if err != nil {
			return nil, RedactError("initialize auth mailer", err, cfg.SecretsToRedact...)
		}
	}

	hasher := cfg.Hasher
	if hasher == nil {
		hasher = NewPasswordHasher(DefaultArgon2Params(), MaxArgon2Concurrent)
	}

	nowFunc := cfg.Now
	if nowFunc == nil {
		nowFunc = time.Now
	}

	rlCfg := cfg.RateLimit
	if rlCfg == (RateLimitConfig{}) {
		rlCfg = DefaultRateLimitConfig()
	}
	limiter := NewRateLimiter(rlCfg.MaxKeys, rlCfg.PruneInterval, nowFunc)

	dummyHash, err := hasher.Hash(context.Background(), "vpro-timing-equalization-dummy-secret")
	if err != nil {
		return nil, fmt.Errorf("initialize dummy password hash: %w", err)
	}

	secrets := append([]string(nil), cfg.SecretsToRedact...)
	if cfg.SignerConfig.SigningKeyB64 != "" {
		secrets = append(secrets, cfg.SignerConfig.SigningKeyB64)
	}
	if cfg.MailerConfig.ResendAPIKey != "" {
		secrets = append(secrets, cfg.MailerConfig.ResendAPIKey)
	}
	if cfg.MailerConfig.SMTPPass != "" {
		secrets = append(secrets, cfg.MailerConfig.SMTPPass)
	}

	mailCtx, mailCancel := context.WithCancel(context.Background())
	srv := &Server{
		store:           cfg.Store,
		signer:          signer,
		mailer:          mailer,
		hasher:          hasher,
		limiter:         limiter,
		rateLimitCfg:    rlCfg,
		bootstrapAdmins: ParseBootstrapAdmins(cfg.BootstrapAdminsCSV),
		nowFunc:         nowFunc,
		dummyHash:       dummyHash,
		secrets:         secrets,
		mailCtx:         mailCtx,
		mailCancel:      mailCancel,
		mailSem:         make(chan struct{}, 8),
	}

	cleanupInterval := cfg.CleanupInterval
	if cleanupInterval == 0 {
		cleanupInterval = DefaultCleanupInterval
	}
	if cleanupInterval > 0 {
		cleanupCtx, cancel := context.WithCancel(context.Background())
		srv.cleanupCancel = cancel
		srv.cleanupWG.Add(1)
		go srv.runCleanupLoop(cleanupCtx, cleanupInterval)
	}

	return srv, nil
}

func (s *Server) runCleanupLoop(ctx context.Context, interval time.Duration) {
	defer s.cleanupWG.Done()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			pruneCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
			if _, err := s.store.PruneExpired(pruneCtx, s.nowFunc().UTC()); err != nil && !errors.Is(err, context.Canceled) {
				s.logRedacted("prune expired auth rows failed", err)
			}
			cancel()
		}
	}
}

// Close stops background cleanup and releases underlying store resources.
func (s *Server) Close() error {
	if s == nil {
		return nil
	}
	var closeErr error
	s.closeOnce.Do(func() {
		if s.cleanupCancel != nil {
			s.cleanupCancel()
			s.cleanupWG.Wait()
		}
		if s.mailCancel != nil {
			s.mailCancel()
			s.mailWG.Wait()
		}
		if s.store != nil {
			closeErr = s.store.Close()
		}
	})
	return closeErr
}

func (s *Server) dispatchResetEmail(toEmail, displayName, code string) {
	if s == nil || s.mailer == nil {
		return
	}
	select {
	case s.mailSem <- struct{}{}:
	default:
		s.logRedacted("password reset email queue saturated; dropping outbound send", errors.New("mail concurrency limit reached"), code)
		return
	}
	s.mailWG.Add(1)
	go func() {
		defer s.mailWG.Done()
		defer func() { <-s.mailSem }()
		baseCtx := s.mailCtx
		if baseCtx == nil {
			baseCtx = context.Background()
		}
		sendCtx, cancel := context.WithTimeout(baseCtx, 15*time.Second)
		defer cancel()
		if mailErr := s.mailer.SendPasswordReset(sendCtx, toEmail, displayName, code, PasswordResetTTL); mailErr != nil {
			s.logRedacted("send password reset email failed", mailErr, code)
		}
	}()
}

// Signer returns the active TokenSigner (useful for tests/verification).
func (s *Server) Signer() *TokenSigner { return s.signer }

// ServeHTTP dispatches all /api/auth/* routes cleanly.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	subpath := strings.TrimPrefix(r.URL.Path, "/api/auth")
	if subpath == r.URL.Path {
		writeAuthError(w, http.StatusNotFound, ErrCodeBadRequest, "Endpoint not found.")
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")

	switch subpath {
	case "/public-key":
		s.handlePublicKey(w, r)
	case "/register":
		s.handleRegister(w, r)
	case "/login":
		s.handleLogin(w, r)
	case "/refresh":
		s.handleRefresh(w, r)
	case "/logout":
		s.handleLogout(w, r)
	case "/me":
		s.handleMe(w, r)
	case "/forgot-password":
		s.handleForgotPassword(w, r)
	case "/reset-password":
		s.handleResetPassword(w, r)
	case "/admin/users":
		s.handleAdminListUsers(w, r)
	default:
		if strings.HasPrefix(subpath, "/admin/users/") {
			s.handleAdminUserMutation(w, r, strings.TrimPrefix(subpath, "/admin/users/"))
			return
		}
		writeAuthError(w, http.StatusNotFound, ErrCodeBadRequest, "Endpoint not found.")
	}
}

func (s *Server) handlePublicKey(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		writeAuthError(w, http.StatusMethodNotAllowed, ErrCodeBadRequest, "Method not allowed.")
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	writeAuthJSON(w, http.StatusOK, map[string]string{
		"kid":       s.signer.Kid(),
		"alg":       JWTAlgorithm,
		"publicKey": s.signer.PublicKeyBase64(),
	})
}

func (s *Server) authenticateLiveUser(w http.ResponseWriter, r *http.Request) (User, bool) {
	rawBearer := extractBearerToken(r.Header.Get("Authorization"))
	if rawBearer == "" {
		writeAuthError(w, http.StatusUnauthorized, ErrCodeUnauthorized, "Authentication required.")
		return User{}, false
	}
	claims, err := s.signer.VerifyAccessToken(rawBearer, s.nowFunc().UTC())
	if err != nil {
		writeAuthError(w, http.StatusUnauthorized, ErrCodeUnauthorized, "Invalid or expired access token.")
		return User{}, false
	}
	user, err := s.store.GetUserByID(r.Context(), claims.Sub)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			writeAuthError(w, http.StatusUnauthorized, ErrCodeUnauthorized, "Account no longer exists.")
			return User{}, false
		}
		s.logRedacted("authenticate live user lookup failed", err)
		writeAuthError(w, http.StatusInternalServerError, ErrCodeBadRequest, "Unable to verify session right now.")
		return User{}, false
	}
	if user.Disabled {
		writeAuthError(w, http.StatusForbidden, ErrCodeAccountDisabled, "This account has been disabled. Contact an administrator for help.")
		return User{}, false
	}
	return user, true
}

func (s *Server) authenticateLiveCustodian(w http.ResponseWriter, r *http.Request) (User, bool) {
	user, ok := s.authenticateLiveUser(w, r)
	if !ok {
		return User{}, false
	}
	if user.Role != RoleCustodian {
		writeAuthError(w, http.StatusForbidden, ErrCodeForbidden, "Custodian access is required for this action.")
		return User{}, false
	}
	return user, true
}

func (s *Server) issueSession(ctx context.Context, user User, machineID, deviceLabel string, now time.Time) (AuthResponse, error) {
	rawRefresh, err := GenerateRefreshToken()
	if err != nil {
		return AuthResponse{}, err
	}
	tok := RefreshToken{
		TokenHash:   HashToken(rawRefresh),
		UserID:      user.ID,
		MachineID:   machineID,
		DeviceLabel: deviceLabel,
		CreatedAt:   now,
		LastUsedAt:  now,
		ExpiresAt:   now.Add(RefreshTokenTTL),
	}
	if err := s.store.CreateRefreshToken(ctx, tok); err != nil {
		return AuthResponse{}, err
	}
	accessToken, expiresAt, offlineExpiresAt, err := s.signer.SignAccessToken(user, machineID, now)
	if err != nil {
		return AuthResponse{}, err
	}
	return AuthResponse{
		AccessToken:      accessToken,
		RefreshToken:     rawRefresh,
		ExpiresAt:        expiresAt.UTC().Format(time.RFC3339),
		OfflineExpiresAt: offlineExpiresAt.UTC().Format(time.RFC3339),
		PublicKey:        s.signer.PublicKeyBase64(),
		Kid:              s.signer.Kid(),
		User:             user.ToAuthUser(),
	}, nil
}

func (s *Server) checkRateLimit(w http.ResponseWriter, r *http.Request, action, email string, ipRule, emailRule RateLimitRule) bool {
	ip := ExtractClientIP(r)
	if ok, retry := s.limiter.Allow(action+":ip:"+ip, ipRule); !ok {
		writeRateLimitError(w, retry)
		return false
	}
	if email != "" {
		if ok, retry := s.limiter.Allow(action+":email:"+email, emailRule); !ok {
			writeRateLimitError(w, retry)
			return false
		}
	}
	return true
}

func (s *Server) recordAuditBestEffort(ctx context.Context, evt AuditEvent) {
	if err := s.store.RecordAudit(ctx, evt); err != nil {
		s.logRedacted("record auth audit event failed", err)
	}
}

func (s *Server) logRedacted(msg string, err error, extraSecrets ...string) {
	allSecrets := make([]string, 0, len(s.secrets)+len(extraSecrets))
	allSecrets = append(allSecrets, s.secrets...)
	allSecrets = append(allSecrets, extraSecrets...)
	log.Printf("vpro-auth: %s: %s", msg, RedactSecrets(err.Error(), allSecrets...))
}

func extractBearerToken(authHeader string) string {
	fields := strings.Fields(strings.TrimSpace(authHeader))
	if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
		return ""
	}
	return strings.TrimSpace(fields[1])
}

func requireMethod(w http.ResponseWriter, r *http.Request, allowed string) bool {
	if r.Method != allowed {
		w.Header().Set("Allow", allowed)
		writeAuthError(w, http.StatusMethodNotAllowed, ErrCodeBadRequest, "Method not allowed.")
		return false
	}
	return true
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	limited := http.MaxBytesReader(w, r.Body, maxAuthRequestBodyBytes)
	dec := json.NewDecoder(limited)
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeAuthError(w, http.StatusRequestEntityTooLarge, ErrCodeBadRequest, "Request body is too large.")
			return false
		}
		writeAuthError(w, http.StatusBadRequest, ErrCodeBadRequest, "Invalid JSON request body.")
		return false
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeAuthError(w, http.StatusBadRequest, ErrCodeBadRequest, "Request body must contain a single JSON object.")
		return false
	}
	return true
}

func writeRateLimitError(w http.ResponseWriter, retryAfter time.Duration) {
	secs := int(math.Ceil(retryAfter.Seconds()))
	if secs < 1 {
		secs = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	writeAuthError(w, http.StatusTooManyRequests, ErrCodeRateLimited, "Too many attempts. Please wait a few minutes and try again.")
}

func writeOverloadedError(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "5")
	writeAuthError(w, http.StatusServiceUnavailable, ErrCodeRateLimited, "Authentication service is temporarily busy. Please try again in a few seconds.")
}

func writeAuthJSON(w http.ResponseWriter, status int, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"Failed to encode JSON response.","code":"bad_request"}`))
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

func writeAuthError(w http.ResponseWriter, status int, code, message string) {
	writeAuthJSON(w, status, ErrorResponse{
		Error: message,
		Code:  code,
	})
}

func truncateRunes(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes])
}
