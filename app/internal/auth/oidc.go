package auth

import (
	"context"
	"errors"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultBCGovOIDCIssuer is the BC Government Common Hosted Single Sign-on (CSS) standard realm.
	DefaultBCGovOIDCIssuer = "https://loginproxy.gov.bc.ca/auth/realms/standard"
	DefaultOIDCScopes      = "openid profile email"

	RoleViewer            = "viewer"
	RoleContributor       = "contributor"
	RoleRegionalEcologist = "regional_ecologist"
	RoleCustodian         = "custodian"

	defaultOIDCSignInTimeout = 3 * time.Minute
	defaultHTTPTimeout       = 15 * time.Second
	silentRefreshTimeout     = 5 * time.Second
	refreshSkewWindow        = 5 * time.Minute
	jwtClockSkew             = 60 * time.Second
	maxOIDCResponseBytes     = 1 << 20 // 1 MiB
)

var (
	// ErrOIDCNotConfigured is returned when real OIDC sign-in is requested without VPRO_OIDC_CLIENT_ID.
	ErrOIDCNotConfigured = errors.New("BC Government OIDC sign-in is not configured (set VPRO_OIDC_CLIENT_ID)")
	// ErrDevFallbackDisabled is returned when dev evaluation sign-in is attempted in production builds or when OIDC is configured.
	ErrDevFallbackDisabled = errors.New("development evaluation sign-in is disabled in this build")
	// ErrTokenRevoked is returned when the OIDC provider explicitly rejects a refresh token with invalid_grant.
	ErrTokenRevoked = errors.New("saved sign-in session was revoked by the identity provider")

	idpHintPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,32}$`)
	roleReplacer   = strings.NewReplacer("-", "_", " ", "_")
)

// EnvLookup resolves an environment variable.
type EnvLookup func(key string) (string, bool)

// BrowserOpener opens an authorization URL in the user's system browser.
type BrowserOpener func(rawURL string) error

// OIDCConfig holds resolved runtime OIDC configuration.
type OIDCConfig struct {
	Issuer       string
	ClientID     string
	Scopes       string
	RoleClaimKey string
}

// SignInResult is returned by BeginOIDCSignIn with both the auth URL and resulting session state.
type SignInResult struct {
	AuthURL       string         `json:"authUrl"`
	Completed     bool           `json:"completed"`
	BrowserOpened bool           `json:"browserOpened"`
	Warning       string         `json:"warning,omitempty"`
	Session       SessionSummary `json:"session"`
}

// Manager coordinates VPro Account & OIDC sign-in, offline-capable session caching, silent refresh, and activity telemetry.
type Manager struct {
	mu                    sync.Mutex
	refreshMu             sync.Mutex // serializes VPro refresh calls; NEVER acquire m.mu -> m.refreshMu
	configDir             string
	envLookup             EnvLookup
	httpClient            *http.Client
	openBrowser           BrowserOpener
	nowFunc               func() time.Time
	appVersion            string
	devModeOverride       *bool
	authServerURLOverride *string
	osMachineIDFunc       func() string

	loaded           bool
	offlineMode      bool
	sessionGen       uint64
	localMachineID   string
	lastOfflineErrAt time.Time
	session          StoredSession
	verifiedCache    vproVerifiedCache

	discoveryCache map[string]oidcDiscoveryDoc
	jwksCache      map[string]jwkSet

	telemetryMu        sync.Mutex
	enrolledVersion    string
	enrolledAt         string
	cachedPendingCount int
	pendingKnown       bool
	flushMu            sync.Mutex
	flushWakeMu        sync.Mutex
	flushRunning       bool
	flushDirty         bool
	pgSink             PGActivitySink
}

// Option customizes a Manager instance (primarily for tests and desktop host wiring).
type Option func(*Manager)

func WithHTTPClient(client *http.Client) Option {
	return func(m *Manager) {
		if client != nil {
			m.httpClient = client
		}
	}
}

func WithBrowserOpener(opener BrowserOpener) Option {
	return func(m *Manager) {
		m.openBrowser = opener
	}
}

func WithClock(now func() time.Time) Option {
	return func(m *Manager) {
		if now != nil {
			m.nowFunc = now
		}
	}
}

func WithAppVersion(version string) Option {
	return func(m *Manager) {
		m.appVersion = strings.TrimSpace(version)
	}
}

func WithDevMode(enabled bool) Option {
	return func(m *Manager) {
		v := enabled
		m.devModeOverride = &v
	}
}

func WithPGActivitySink(sink PGActivitySink) Option {
	return func(m *Manager) {
		m.pgSink = sink
	}
}

// WithAuthServerURL overrides the VPro account authentication server base URL for this Manager.
func WithAuthServerURL(baseURL string) Option {
	return func(m *Manager) {
		v := strings.TrimRight(strings.TrimSpace(baseURL), "/")
		m.authServerURLOverride = &v
	}
}

// WithOSMachineIDProvider overrides the OS machine ID lookup (primarily for cross-machine tests).
func WithOSMachineIDProvider(fn func() string) Option {
	return func(m *Manager) {
		m.osMachineIDFunc = fn
	}
}

// NewManager creates an auth Manager storing state under configDir.
func NewManager(configDir string, envLookup EnvLookup, opts ...Option) *Manager {
	if envLookup == nil {
		envLookup = os.LookupEnv
	}
	m := &Manager{
		configDir: configDir,
		envLookup: envLookup,
		httpClient: &http.Client{
			Timeout: defaultHTTPTimeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 {
					return errors.New("too many redirects")
				}
				return requireHTTPSOrLoopback(req.URL.String())
			},
		},
		openBrowser:    defaultOpenBrowser,
		nowFunc:        time.Now,
		appVersion:     "2.0.0-dev",
		discoveryCache: make(map[string]oidcDiscoveryDoc),
		jwksCache:      make(map[string]jwkSet),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(m)
		}
	}
	return m
}

func (m *Manager) now() time.Time {
	if m != nil && m.nowFunc != nil {
		return m.nowFunc().UTC()
	}
	return time.Now().UTC()
}

func (m *Manager) env(key string) string {
	if m == nil || m.envLookup == nil {
		return ""
	}
	val, ok := m.envLookup(key)
	if !ok {
		return ""
	}
	return strings.TrimSpace(val)
}

// ResolveOIDCConfig resolves OIDC settings from environment variables with BC Gov CSS defaults.
func (m *Manager) ResolveOIDCConfig() OIDCConfig {
	issuer := strings.TrimRight(m.env("VPRO_OIDC_ISSUER"), "/")
	if issuer == "" {
		issuer = DefaultBCGovOIDCIssuer
	}
	scopes := m.env("VPRO_OIDC_SCOPES")
	if scopes == "" {
		scopes = DefaultOIDCScopes
	}
	return OIDCConfig{
		Issuer:       issuer,
		ClientID:     m.env("VPRO_OIDC_CLIENT_ID"),
		Scopes:       scopes,
		RoleClaimKey: m.env("VPRO_OIDC_ROLE_CLAIM"),
	}
}

func (m *Manager) oidcConfiguredLocked() bool {
	return m.env("VPRO_OIDC_CLIENT_ID") != ""
}

// OIDCConfigured reports whether an OIDC client ID has been configured.
func (m *Manager) OIDCConfigured() bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.oidcConfiguredLocked()
}

func (m *Manager) devFallbackAvailableLocked() bool {
	// Production-tagged binaries NEVER permit dev evaluation fallback.
	if compiledProductionBuild {
		return false
	}
	// Whenever real OIDC is configured, disable dev fallback so real auth cannot be bypassed.
	if m.oidcConfiguredLocked() {
		return false
	}
	if m.devModeOverride != nil {
		return *m.devModeOverride
	}
	switch strings.ToLower(m.env("VPRO_BUILD_MODE")) {
	case "release", "prod", "production", "alpha", "preview", "rc", "beta":
		return false
	}
	return true
}

// DevFallbackAvailable reports whether dev-only evaluation sign-in is permitted.
func (m *Manager) DevFallbackAvailable() bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.devFallbackAvailableLocked()
}

// NormalizeRole canonicalizes a VPro role string or returns "" if unrecognized.
func NormalizeRole(raw string) string {
	switch raw {
	case RoleViewer, RoleContributor, RoleRegionalEcologist, RoleCustodian:
		return raw
	}
	s := strings.ToLower(strings.TrimSpace(raw))
	s = roleReplacer.Replace(s)
	switch s {
	case "viewer", "vpro_viewer", "readonly", "read_only", "public":
		return RoleViewer
	case "contributor", "vpro_contributor", "bec_contributor", "field_contributor", "editor", "vpro_editor":
		return RoleContributor
	case "regional_ecologist", "vpro_regional_ecologist", "bec_regional_ecologist", "regional_bec_ecologist", "ecologist":
		return RoleRegionalEcologist
	case "custodian", "vpro_custodian", "becmaster_custodian", "bec_custodian", "admin", "vpro_admin":
		return RoleCustodian
	default:
		return ""
	}
}

// IsValidRole returns true for the 4 canonical VPro role identifiers.
func IsValidRole(role string) bool {
	switch role {
	case RoleViewer, RoleContributor, RoleRegionalEcologist, RoleCustodian:
		return true
	default:
		return false
	}
}

// RoleRank returns privilege ordering (higher means broader edit permissions).
func RoleRank(role string) int {
	switch role {
	case RoleViewer:
		return 1
	case RoleContributor:
		return 2
	case RoleRegionalEcologist:
		return 3
	case RoleCustodian:
		return 4
	default:
		return 0
	}
}

// RoleCanEditWorkingProject reports whether role can edit local/working projects.
// All signed-in VPro roles (including viewer/Read-only) can edit local working projects.
func RoleCanEditWorkingProject(role string) bool {
	return RoleRank(NormalizeRole(role)) >= RoleRank(RoleViewer)
}

// RoleCanPushToStaging reports whether role can submit local projects to BECMaster staging.
func RoleCanPushToStaging(role string) bool {
	return RoleRank(NormalizeRole(role)) >= RoleRank(RoleContributor)
}

// RoleCanEditBECMaster reports whether role can directly edit BECMaster or protected master fields.
func RoleCanEditBECMaster(role string) bool {
	return NormalizeRole(role) == RoleCustodian
}

// RoleCanManageUsers reports whether role can view and administer VPro user accounts and roles.
func RoleCanManageUsers(role string) bool {
	return NormalizeRole(role) == RoleCustodian
}

// MapBCGovRoles maps raw BC Gov CSS / Keycloak role strings to the highest matching VPro role.
// Unknown or empty role lists fail safe to RoleViewer.
func MapBCGovRoles(rawRoles []string) string {
	best := RoleViewer
	bestRank := RoleRank(best)
	for _, r := range rawRoles {
		mapped := NormalizeRole(r)
		if rank := RoleRank(mapped); rank > bestRank {
			best = mapped
			bestRank = rank
		}
	}
	return best
}

// CachedSessionSummary returns the current cached session without performing any network calls.
// Safe for synchronous edit-lock checks. For VPro account sessions, verifies the locally cached
// Ed25519 JWT signature, authoritative server URL, offline expiry, and local MachineID binding.
func (m *Manager) CachedSessionSummary() SessionSummary {
	if m == nil {
		return SessionSummary{RawRoles: []string{}}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	sess, err := m.loadStoredSessionLocked()
	if err != nil {
		return SessionSummary{
			RawRoles:              []string{},
			AuthServerURL:         m.ResolveAuthServerURL(),
			OIDCConfigured:        m.oidcConfiguredLocked(),
			AccountAuthConfigured: m.accountAuthConfiguredLocked(),
			DevFallbackAvailable:  m.devFallbackAvailableLocked(),
		}
	}
	return m.verifiedSummaryLocked(sess, m.offlineMode)
}

func (m *Manager) verifiedSummaryLocked(sess StoredSession, offlineMode bool) SessionSummary {
	if sess.SignedIn {
		if sess.IsDevEvaluation {
			if !m.devFallbackAvailableLocked() {
				return m.buildSummaryLocked(StoredSession{
					Version:   authSessionVersion,
					MachineID: sess.MachineID,
				}, false)
			}
		} else if sess.IdentityProvider == IdentityProviderVProAccount {
			verified, ok := m.verifyCachedVProSessionLocked(sess)
			if !ok {
				return m.buildSummaryLocked(StoredSession{
					Version:   authSessionVersion,
					MachineID: sess.MachineID,
				}, false)
			}
			return m.buildSummaryLocked(verified, offlineMode)
		} else {
			if !m.oidcConfiguredLocked() || strings.TrimSpace(sess.IDToken) == "" {
				return m.buildSummaryLocked(StoredSession{
					Version:   authSessionVersion,
					MachineID: sess.MachineID,
				}, false)
			}
		}
	}
	return m.buildSummaryLocked(sess, offlineMode)
}

// GetSession returns the current session, restoring persisted machine identity from disk
// and attempting a non-fatal silent token refresh when online (always for VPro accounts so
// role updates and account disablement propagate immediately; near/past expiry for OIDC).
func (m *Manager) GetSession(ctx context.Context) (SessionSummary, error) {
	if m == nil {
		return SessionSummary{RawRoles: []string{}}, errors.New("auth manager is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return SessionSummary{}, err
	}

	m.mu.Lock()
	sess, err := m.loadStoredSessionLocked()
	if err != nil {
		m.mu.Unlock()
		return SessionSummary{}, err
	}
	startGen := m.sessionGen
	if sess.SignedIn && !sess.IsDevEvaluation && sess.IdentityProvider == IdentityProviderVProAccount {
		m.mu.Unlock()
		return m.getVProAccountSession(ctx, startGen)
	}
	needsRefresh := m.shouldSilentRefreshLocked(sess)
	cfg := m.ResolveOIDCConfig()
	m.mu.Unlock()

	if needsRefresh {
		refCtx, cancel := context.WithTimeout(ctx, silentRefreshTimeout)
		defer cancel()
		if refErr := m.trySilentRefresh(refCtx, cfg); refErr != nil {
			if errors.Is(refErr, ErrTokenRevoked) {
				// Explicit revocation by the IdP clears cached credentials immediately.
				m.mu.Lock()
				if m.sessionGen != startGen {
					summary := m.verifiedSummaryLocked(m.session, m.offlineMode)
					m.mu.Unlock()
					return summary, nil
				}
				cleared := StoredSession{
					Version:   authSessionVersion,
					MachineID: sess.MachineID,
				}
				_ = m.persistStoredSessionLocked(cleared)
				m.sessionGen++
				m.offlineMode = false
				summary := m.buildSummaryLocked(cleared, false)
				m.mu.Unlock()
				return summary, nil
			}
			// Network/offline error: keep cached verified identity and report offline mode.
			m.mu.Lock()
			if m.sessionGen == startGen {
				m.offlineMode = true
			}
			summary := m.verifiedSummaryLocked(m.session, m.offlineMode)
			m.mu.Unlock()
			return summary, nil
		}
	}

	m.mu.Lock()
	summary := m.verifiedSummaryLocked(m.session, m.offlineMode)
	m.mu.Unlock()
	return summary, nil
}

func (m *Manager) shouldSilentRefreshLocked(sess StoredSession) bool {
	if !sess.SignedIn || sess.IsDevEvaluation || strings.TrimSpace(sess.RefreshToken) == "" {
		return false
	}
	if !m.oidcConfiguredLocked() {
		return false
	}
	if strings.TrimSpace(sess.TokenExpiresAt) == "" {
		return true
	}
	exp, err := time.Parse(time.RFC3339, sess.TokenExpiresAt)
	if err != nil {
		return true
	}
	return !m.now().Add(refreshSkewWindow).Before(exp)
}
