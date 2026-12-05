package cloudgateway

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/boostao/vpro/app/internal/authserver"
	"github.com/boostao/vpro/app/internal/cloudsync"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultPublicKeyRefreshCooldown = 5 * time.Second
	maxPublicKeyResponseBytes       = 16 << 10
	authROPoolMaxConns              = 2
)

// ParseEd25519PublicKey decodes a 32-byte Ed25519 public key encoded as standard base64,
// raw base64, URL-safe base64, or 64-character hex.
func ParseEd25519PublicKey(raw string) (ed25519.PublicKey, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, errors.New("public key is empty")
	}
	if len(trimmed) == ed25519.PublicKeySize*2 {
		if b, err := hex.DecodeString(trimmed); err == nil && len(b) == ed25519.PublicKeySize {
			return ed25519.PublicKey(b), nil
		}
	}
	for _, enc := range []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	} {
		if b, err := enc.DecodeString(trimmed); err == nil && len(b) == ed25519.PublicKeySize {
			return ed25519.PublicKey(b), nil
		}
	}
	return nil, errors.New("invalid Ed25519 public key (expected 32-byte base64 or 64-char hex)")
}

// PublicKeySource verifies Ed25519 JWT access tokens using a static public key and/or
// an HTTP public-key endpoint (e.g. http://vpro-web:8080/api/auth/public-key) cached in memory
// with automatic rate-limited refresh on kid mismatch or key rotation.
// It never loads or uses an Ed25519 private signing key.
type PublicKeySource struct {
	staticPub       ed25519.PublicKey
	publicKeyURL    string
	httpClient      *http.Client
	refreshCooldown time.Duration
	now             func() time.Time

	refreshMu   sync.Mutex // serializes outbound HTTP key refreshes; NEVER hold mu across network I/O
	mu          sync.RWMutex
	cachedPub   ed25519.PublicKey
	cachedKid   string
	lastRefresh time.Time
}

// PublicKeySourceConfig configures PublicKeySource. At least one of StaticPublicKey,
// StaticPublicKeyRaw, or PublicKeyURL must be provided.
type PublicKeySourceConfig struct {
	StaticPublicKey    ed25519.PublicKey
	StaticPublicKeyRaw string
	PublicKeyURL       string
	HTTPClient         *http.Client
	RefreshCooldown    time.Duration
	Now                func() time.Time
}

// NewPublicKeySource constructs a zero-private-key Ed25519 verifier source.
func NewPublicKeySource(cfg PublicKeySourceConfig) (*PublicKeySource, error) {
	var staticPub ed25519.PublicKey
	if len(cfg.StaticPublicKey) > 0 {
		if len(cfg.StaticPublicKey) != ed25519.PublicKeySize {
			return nil, errors.New("static Ed25519 public key must be 32 bytes")
		}
		staticPub = append(ed25519.PublicKey(nil), cfg.StaticPublicKey...)
	} else if strings.TrimSpace(cfg.StaticPublicKeyRaw) != "" {
		parsed, err := ParseEd25519PublicKey(cfg.StaticPublicKeyRaw)
		if err != nil {
			return nil, fmt.Errorf("parse VPRO_AUTH_PUBLIC_KEY: %w", err)
		}
		staticPub = parsed
	}

	urlStr := strings.TrimSpace(cfg.PublicKeyURL)
	if urlStr != "" {
		parsedURL, err := url.Parse(urlStr)
		if err != nil {
			return nil, fmt.Errorf("invalid VPRO_AUTH_PUBLIC_KEY_URL: %w", err)
		}
		scheme := strings.ToLower(strings.TrimSpace(parsedURL.Scheme))
		if scheme != "http" && scheme != "https" {
			return nil, fmt.Errorf("invalid VPRO_AUTH_PUBLIC_KEY_URL scheme %q (expected http or https)", parsedURL.Scheme)
		}
		if strings.TrimSpace(parsedURL.Host) == "" {
			return nil, errors.New("invalid VPRO_AUTH_PUBLIC_KEY_URL: host is required")
		}
	}
	if len(staticPub) == 0 && urlStr == "" {
		return nil, errors.New("either VPRO_AUTH_PUBLIC_KEY or VPRO_AUTH_PUBLIC_KEY_URL must be configured")
	}

	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{
			Timeout: 5 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	cooldown := cfg.RefreshCooldown
	if cooldown <= 0 {
		cooldown = defaultPublicKeyRefreshCooldown
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}

	src := &PublicKeySource{
		staticPub:       staticPub,
		publicKeyURL:    urlStr,
		httpClient:      client,
		refreshCooldown: cooldown,
		now:             nowFn,
	}
	if len(staticPub) > 0 {
		src.cachedPub = staticPub
	}
	return src, nil
}

// VerifyAccessToken validates an Ed25519 access token and refreshes the remote public key
// automatically when a rotated kid is encountered.
func (s *PublicKeySource) VerifyAccessToken(ctx context.Context, rawToken string, now time.Time) (authserver.AccessTokenClaims, error) {
	tokenKid, err := peekJWTKid(rawToken)
	if err != nil {
		return authserver.AccessTokenClaims{}, err
	}

	s.mu.RLock()
	pub := s.cachedPub
	cachedKid := s.cachedKid
	s.mu.RUnlock()

	// Fast path: cached key matches (or has no pinned kid yet).
	if len(pub) == ed25519.PublicKeySize && (cachedKid == "" || tokenKid == "" || cachedKid == tokenKid) {
		expectedKid := ""
		if cachedKid != "" {
			expectedKid = cachedKid
		}
		if claims, vErr := authserver.VerifyAccessTokenWithKey(rawToken, pub, expectedKid, now); vErr == nil {
			return claims, nil
		}
	}

	// Slow path: refresh from VPRO_AUTH_PUBLIC_KEY_URL on cold start, kid rotation, or signature mismatch.
	if s.publicKeyURL != "" {
		refPub, refKid, rErr := s.refreshRemoteKey(ctx)
		if rErr == nil && len(refPub) == ed25519.PublicKeySize {
			if claims, vErr := authserver.VerifyAccessTokenWithKey(rawToken, refPub, refKid, now); vErr == nil {
				return claims, nil
			}
		}
	}

	// Fallback: verify against configured static key (when URL is unreachable or mismatched).
	if len(s.staticPub) == ed25519.PublicKeySize {
		if claims, vErr := authserver.VerifyAccessTokenWithKey(rawToken, s.staticPub, "", now); vErr == nil {
			return claims, nil
		}
	}

	return authserver.AccessTokenClaims{}, errors.New("invalid or expired access token")
}

func (s *PublicKeySource) refreshRemoteKey(ctx context.Context) (ed25519.PublicKey, string, error) {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()

	s.mu.RLock()
	cachedPub := s.cachedPub
	cachedKid := s.cachedKid
	lastRefresh := s.lastRefresh
	s.mu.RUnlock()

	now := s.now().UTC()
	if len(cachedPub) == ed25519.PublicKeySize && !lastRefresh.IsZero() && now.Sub(lastRefresh) < s.refreshCooldown {
		return cachedPub, cachedKid, nil
	}

	markRefreshAttempt := func() {
		s.mu.Lock()
		s.lastRefresh = s.now().UTC()
		s.mu.Unlock()
	}

	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, s.publicKeyURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Accept", "application/json")

	// Perform network I/O outside s.mu so concurrent VerifyAccessToken fast-path readers never stall.
	resp, err := s.httpClient.Do(req)
	if err != nil {
		markRefreshAttempt()
		return nil, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		markRefreshAttempt()
		return nil, "", fmt.Errorf("public key endpoint returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPublicKeyResponseBytes))
	if err != nil {
		markRefreshAttempt()
		return nil, "", err
	}

	var payload struct {
		Kid       string `json:"kid"`
		Alg       string `json:"alg"`
		PublicKey string `json:"publicKey"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		markRefreshAttempt()
		return nil, "", fmt.Errorf("decode public key response: %w", err)
	}
	if payload.Alg != "" && payload.Alg != authserver.JWTAlgorithm {
		markRefreshAttempt()
		return nil, "", fmt.Errorf("unexpected public key alg %q", payload.Alg)
	}
	pub, err := ParseEd25519PublicKey(payload.PublicKey)
	if err != nil {
		markRefreshAttempt()
		return nil, "", err
	}

	kid := strings.TrimSpace(payload.Kid)
	s.mu.Lock()
	s.cachedPub = pub
	s.cachedKid = kid
	s.lastRefresh = s.now().UTC()
	s.mu.Unlock()
	return pub, kid, nil
}

func peekJWTKid(rawToken string) (string, error) {
	parts := strings.Split(rawToken, ".")
	if len(parts) != 3 {
		return "", errors.New("malformed JWT")
	}
	hdrBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", errors.New("invalid JWT header encoding")
	}
	var hdr struct {
		Kid string `json:"kid"`
	}
	if err := json.Unmarshal(hdrBytes, &hdr); err != nil {
		return "", errors.New("invalid JWT header JSON")
	}
	return strings.TrimSpace(hdr.Kid), nil
}

// LiveUser is the live authorization record read from auth.users (never trusting stale JWT roles).
type LiveUser struct {
	ID          string
	Email       string
	DisplayName string
	Role        string
	Disabled    bool
}

// LiveUserLookup fetches live account status and role from auth.users without running DDL.
type LiveUserLookup interface {
	LookupUser(ctx context.Context, userID string) (LiveUser, bool, error)
	Ping(ctx context.Context) error
	Close()
}

// PGLiveUserStore runs strictly read-only SELECTs against auth.users using a bounded pool
// (MaxConns = 2) and executes ZERO schema DDL on startup.
type PGLiveUserStore struct {
	pool    *pgxpool.Pool
	secrets []string
}

// NewPGLiveUserStore opens a dedicated read-only pgxpool for live auth.users lookups.
// Remote hosts require TLS unless allowInsecureDevTLS is explicitly true.
func NewPGLiveUserStore(ctx context.Context, dsn string, allowInsecureDevTLS bool) (*PGLiveUserStore, error) {
	trimmed := strings.TrimSpace(dsn)
	if trimmed == "" {
		return nil, errors.New("auth read-only PostgreSQL DSN is required")
	}
	poolCfg, err := pgxpool.ParseConfig(trimmed)
	if err != nil {
		return nil, fmt.Errorf("parse auth read-only PostgreSQL DSN: %s", authserver.RedactSecrets(err.Error(), trimmed))
	}
	secrets := []string{trimmed}
	if poolCfg.ConnConfig != nil && poolCfg.ConnConfig.Password != "" {
		secrets = append(secrets, poolCfg.ConnConfig.Password)
	}
	if err := enforceRemoteTLS(poolCfg.ConnConfig, allowInsecureDevTLS); err != nil {
		return nil, fmt.Errorf("auth read-only PostgreSQL TLS policy: %w", err)
	}
	poolCfg.MaxConns = authROPoolMaxConns
	poolCfg.MinConns = 0
	poolCfg.MaxConnIdleTime = 5 * time.Minute
	poolCfg.MaxConnLifetime = 30 * time.Minute
	poolCfg.HealthCheckPeriod = 30 * time.Second
	if poolCfg.ConnConfig.RuntimeParams == nil {
		poolCfg.ConnConfig.RuntimeParams = map[string]string{}
	}
	poolCfg.ConnConfig.RuntimeParams["application_name"] = "vpro-sync-auth-ro"
	poolCfg.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("open auth read-only PostgreSQL pool: %s", authserver.RedactSecrets(err.Error(), secrets...))
	}
	return &PGLiveUserStore{
		pool:    pool,
		secrets: secrets,
	}, nil
}

func enforceRemoteTLS(cfg *pgx.ConnConfig, allowInsecureDevTLS bool) error {
	if allowInsecureDevTLS || cfg == nil {
		return nil
	}
	hasRemoteHostAddr := false
	if hostAddr := strings.TrimSpace(cfg.RuntimeParams["hostaddr"]); hostAddr != "" && !isLoopbackPGHost(hostAddr) {
		hasRemoteHostAddr = true
	}
	if (hasRemoteHostAddr || !isLoopbackPGHost(cfg.Host)) && cfg.TLSConfig == nil {
		return fmt.Errorf("refusing unencrypted PostgreSQL connection to remote host %q (set sslmode=require or enable dev-only insecure TLS)", cfg.Host)
	}
	for _, fb := range cfg.Fallbacks {
		if fb == nil {
			continue
		}
		if (hasRemoteHostAddr || !isLoopbackPGHost(fb.Host)) && fb.TLSConfig == nil {
			return fmt.Errorf("refusing unencrypted PostgreSQL fallback connection to remote host %q (set sslmode=require or enable dev-only insecure TLS)", fb.Host)
		}
	}
	return nil
}

func isLoopbackPGHost(host string) bool {
	h := strings.TrimSpace(host)
	if h == "" {
		return true
	}
	if strings.ContainsRune(h, ',') {
		for _, part := range strings.Split(h, ",") {
			trimmed := strings.TrimSpace(part)
			if trimmed == "" || !isSingleLoopbackPGHost(trimmed) {
				return false
			}
		}
		return true
	}
	return isSingleLoopbackPGHost(h)
}

func isSingleLoopbackPGHost(host string) bool {
	h := strings.TrimSpace(host)
	if h == "" {
		return true
	}
	if strings.ContainsRune(h, ',') {
		return false
	}
	if strings.HasPrefix(h, "/") || strings.HasPrefix(h, "@") {
		return true
	}
	if strings.EqualFold(h, "localhost") {
		return true
	}
	unbracketed := h
	if strings.HasPrefix(unbracketed, "[") && strings.HasSuffix(unbracketed, "]") {
		unbracketed = unbracketed[1 : len(unbracketed)-1]
	}
	if strings.ContainsAny(unbracketed, "[]") {
		return false
	}
	addr, err := netip.ParseAddr(unbracketed)
	return err == nil && addr.Unmap().IsLoopback()
}

// LookupUser executes strictly SELECT id, email, display_name, role, disabled FROM auth.users WHERE id = $1::uuid.
func (s *PGLiveUserStore) LookupUser(ctx context.Context, userID string) (LiveUser, bool, error) {
	trimmed := strings.TrimSpace(userID)
	if _, err := uuid.Parse(trimmed); err != nil {
		return LiveUser{}, false, nil
	}
	var u LiveUser
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, email, display_name, role, disabled
		FROM auth.users
		WHERE id = $1::uuid
	`, trimmed).Scan(&u.ID, &u.Email, &u.DisplayName, &u.Role, &u.Disabled)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return LiveUser{}, false, nil
		}
		return LiveUser{}, false, errors.New(authserver.RedactSecrets(err.Error(), s.secrets...))
	}
	return u, true, nil
}

// Ping checks read-only connectivity to the auth PostgreSQL database.
func (s *PGLiveUserStore) Ping(ctx context.Context) error {
	if s == nil || s.pool == nil {
		return errors.New("auth read-only store is nil")
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var ok int
	if err := s.pool.QueryRow(pingCtx, `SELECT 1`).Scan(&ok); err != nil {
		return errors.New(authserver.RedactSecrets(err.Error(), s.secrets...))
	}
	return nil
}

// Close releases the read-only auth pool.
func (s *PGLiveUserStore) Close() {
	if s != nil && s.pool != nil {
		s.pool.Close()
	}
}

// Authenticator enforces Ed25519 JWT signature/expiry checks followed by live auth.users role & disabled verification.
type Authenticator struct {
	keys    *PublicKeySource
	users   LiveUserLookup
	now     func() time.Time
	secrets []string
}

// NewAuthenticator wires a PublicKeySource and LiveUserLookup into a request authenticator.
func NewAuthenticator(keys *PublicKeySource, users LiveUserLookup, now func() time.Time, redactSecrets ...string) (*Authenticator, error) {
	if keys == nil {
		return nil, errors.New("public key source is required")
	}
	if users == nil {
		return nil, errors.New("live user lookup store is required")
	}
	if now == nil {
		now = time.Now
	}
	return &Authenticator{
		keys:    keys,
		users:   users,
		now:     now,
		secrets: redactSecrets,
	}, nil
}

// Ping verifies live read-only auth.users database connectivity.
func (a *Authenticator) Ping(ctx context.Context) error {
	if a == nil || a.users == nil {
		return errors.New("authenticator not configured")
	}
	return a.users.Ping(ctx)
}

// Authenticate validates the Bearer JWT and looks up the live user record from auth.users.
// On failure it returns the HTTP status code, structured error code, and plain message.
func (a *Authenticator) Authenticate(ctx context.Context, r *http.Request) (cloudsync.ServerActor, int, string, string) {
	if a == nil || a.keys == nil || a.users == nil {
		return cloudsync.ServerActor{}, http.StatusServiceUnavailable, ErrCodeServiceUnavailable, "Authentication service is not configured."
	}
	rawToken := extractBearerToken(r.Header.Get("Authorization"))
	if rawToken == "" {
		return cloudsync.ServerActor{}, http.StatusUnauthorized, ErrCodeUnauthorized, "Missing or invalid Bearer token."
	}

	claims, err := a.keys.VerifyAccessToken(ctx, rawToken, a.now().UTC())
	if err != nil {
		return cloudsync.ServerActor{}, http.StatusUnauthorized, ErrCodeUnauthorized, "Invalid or expired access token."
	}

	user, found, err := a.users.LookupUser(ctx, claims.Sub)
	if err != nil {
		log.Printf("vpro-sync: live auth.users lookup failed: %s", authserver.RedactSecrets(err.Error(), a.secrets...))
		return cloudsync.ServerActor{}, http.StatusServiceUnavailable, ErrCodeServiceUnavailable, "Unable to verify account status right now."
	}
	if !found {
		return cloudsync.ServerActor{}, http.StatusUnauthorized, ErrCodeUnauthorized, "Account not found."
	}
	if user.Disabled {
		return cloudsync.ServerActor{}, http.StatusForbidden, ErrCodeAccountDisabled, "This VPro account has been disabled."
	}

	// Effective role ALWAYS comes from live auth.users.role (never stale JWT role).
	actor := cloudsync.ServerActor{
		UserID:      user.ID,
		Email:       user.Email,
		DisplayName: user.DisplayName,
		Role:        normalizeLiveRole(user.Role),
	}
	return actor, 0, "", ""
}

func normalizeLiveRole(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case cloudsync.RoleModeCustodian:
		return cloudsync.RoleModeCustodian
	case cloudsync.RoleModeContributor, "regional_ecologist":
		return cloudsync.RoleModeContributor
	default:
		return cloudsync.RoleModeViewer
	}
}

func extractBearerToken(authHeader string) string {
	fields := strings.Fields(strings.TrimSpace(authHeader))
	if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
		return ""
	}
	return strings.TrimSpace(fields[1])
}
