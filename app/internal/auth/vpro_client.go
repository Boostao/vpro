package auth

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// IdentityProviderVProAccount identifies sessions backed by the central VPro account server.
	IdentityProviderVProAccount = "vpro_account"
	// VProAuthIssuer is the expected JWT "iss" claim issued by the central VPro auth server.
	VProAuthIssuer = "vpro-auth"

	minAccountPasswordLen    = 10
	maxVProAuthResponseBytes = 1 << 20 // 1 MiB
	bestEffortLogoutTimeout  = 3 * time.Second
	offlineRefreshBackoff    = 20 * time.Second
)

// DefaultAuthServerURL is the default central VPro account server base URL.
// Override at build time via -ldflags "-X github.com/boostao/vpro/app/internal/auth.DefaultAuthServerURL=https://vpro.devl.boostao.ca"
// or at runtime via the VPRO_AUTH_BASE_URL environment variable.
var DefaultAuthServerURL = "https://vpro.boostao.ca"

// DefaultAuthPublicKey optionally pins the central VPro auth server's base64 Ed25519 public key
// at build time (overridable via VPRO_AUTH_PUBLIC_KEY). When non-empty, local JWT verification
// rejects any token signed by a different key even if auth_session.json is modified on disk.
var DefaultAuthPublicKey = ""

type vproVerifiedCache struct {
	valid             bool
	accessToken       string
	storedPubKey      string
	pinnedPubKey      string
	machineID         string
	sessAuthServerURL string
	configuredURL     string
	issuedAt          time.Time
	offlineExp        time.Time
	session           StoredSession
}

var (
	// ErrAccountAuthNotConfigured is returned when VPro account auth is explicitly disabled/unconfigured.
	ErrAccountAuthNotConfigured = errors.New("VPro account sign-in is not configured (set VPRO_AUTH_BASE_URL)")
)

// AuthUserRecord represents a VPro user account returned by /api/auth/* endpoints.
type AuthUserRecord struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	DisplayName   string `json:"displayName"`
	Role          string `json:"role"`
	Disabled      bool   `json:"disabled"`
	EmailVerified bool   `json:"emailVerified"`
	CreatedAt     string `json:"createdAt"`
	LastLoginAt   string `json:"lastLoginAt"`
}

// AuthResponse is the JSON response returned by /api/auth/register, /login, /refresh, and /reset-password.
type AuthResponse struct {
	AccessToken      string         `json:"accessToken"`
	RefreshToken     string         `json:"refreshToken"`
	ExpiresAt        string         `json:"expiresAt"`
	OfflineExpiresAt string         `json:"offlineExpiresAt"`
	PublicKey        string         `json:"publicKey"`
	Kid              string         `json:"kid"`
	User             AuthUserRecord `json:"user"`
}

// PasswordResetRequestResult is returned by RequestPasswordReset (/api/auth/forgot-password).
type PasswordResetRequestResult struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

// VProJWTClaims holds cryptographically verified claims parsed from an Ed25519 VPro JWT.
type VProJWTClaims struct {
	Issuer           string
	Subject          string
	Email            string
	Name             string
	Role             string
	MachineID        string
	IssuedAt         time.Time
	ExpiresAt        time.Time
	OfflineExpiresAt time.Time
	Kid              string
}

type vproAPIError struct {
	StatusCode int
	Code       string
	Message    string
}

func (e *vproAPIError) Error() string {
	if e == nil {
		return ""
	}
	if strings.TrimSpace(e.Message) != "" {
		return e.Message
	}
	return fmt.Sprintf("VPro account server returned HTTP %d", e.StatusCode)
}

func (e *vproAPIError) isRevokedOrUnauthorized() bool {
	if e == nil {
		return false
	}
	if e.StatusCode == http.StatusUnauthorized || e.StatusCode == http.StatusForbidden {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(e.Code)) {
	case "unauthorized", "forbidden", "account_disabled":
		return true
	}
	return false
}

type vproPublicKeyResponse struct {
	Kid       string `json:"kid"`
	Alg       string `json:"alg"`
	PublicKey string `json:"publicKey"`
}

// ResolveAuthServerURL resolves the VPro account server base URL from WithAuthServerURL,
// VPRO_AUTH_BASE_URL, or the build-time DefaultAuthServerURL fallback.
func (m *Manager) ResolveAuthServerURL() string {
	if m != nil && m.authServerURLOverride != nil {
		return strings.TrimRight(strings.TrimSpace(*m.authServerURLOverride), "/")
	}
	if m != nil {
		raw := m.env("VPRO_AUTH_BASE_URL")
		if raw != "" {
			switch strings.ToLower(raw) {
			case "off", "none", "disabled":
				return ""
			}
			return strings.TrimRight(raw, "/")
		}
	}
	return strings.TrimRight(strings.TrimSpace(DefaultAuthServerURL), "/")
}

func (m *Manager) accountAuthConfiguredLocked() bool {
	return m.ResolveAuthServerURL() != ""
}

// AccountAuthConfigured reports whether a VPro account server URL is configured.
func (m *Manager) AccountAuthConfigured() bool {
	if m == nil {
		return strings.TrimRight(strings.TrimSpace(DefaultAuthServerURL), "/") != ""
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.accountAuthConfiguredLocked()
}

// ResolveAuthPublicKey returns the optionally pinned Ed25519 public key from VPRO_AUTH_PUBLIC_KEY
// or the build-time DefaultAuthPublicKey variable. Empty means accept the configured server's key.
func (m *Manager) ResolveAuthPublicKey() string {
	if m != nil {
		if raw := m.env("VPRO_AUTH_PUBLIC_KEY"); raw != "" {
			return raw
		}
	}
	return strings.TrimSpace(DefaultAuthPublicKey)
}

func normalizeAuthServerURL(raw string) (string, bool) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return "", false
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", false
	}
	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host) + strings.TrimRight(u.Path, "/"), true
}

func authServerURLMatches(sessURL, configuredURL string) bool {
	a, okA := normalizeAuthServerURL(sessURL)
	b, okB := normalizeAuthServerURL(configuredURL)
	return okA && okB && a == b
}

// DecodeEd25519PublicKey decodes a base64-encoded 32-byte Ed25519 public key.
func DecodeEd25519PublicKey(encoded string) (ed25519.PublicKey, error) {
	trimmed := strings.TrimSpace(encoded)
	if trimmed == "" {
		return nil, errors.New("missing Ed25519 public key")
	}
	var raw []byte
	var err error
	for _, enc := range []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.RawURLEncoding,
		base64.URLEncoding,
	} {
		raw, err = enc.DecodeString(trimmed)
		if err == nil {
			break
		}
	}
	if err != nil {
		return nil, errors.New("invalid Ed25519 public key encoding")
	}
	if len(raw) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("invalid Ed25519 public key length %d (expected %d)", len(raw), ed25519.PublicKeySize)
	}
	return ed25519.PublicKey(raw), nil
}

// VerifyVProEd25519JWT verifies an EdDSA (Ed25519) compact JWT locally using encodedPubKey,
// enforcing iss=="vpro-auth", sub, valid role, MachineID ("mid") binding, and exp/offline_exp.
func VerifyVProEd25519JWT(
	rawJWT, encodedPubKey, expectedMachineID string,
	now time.Time,
	allowAccessExpired bool,
) (VProJWTClaims, error) {
	pubKey, err := DecodeEd25519PublicKey(encodedPubKey)
	if err != nil {
		return VProJWTClaims{}, err
	}
	parts := strings.Split(strings.TrimSpace(rawJWT), ".")
	if len(parts) != 3 {
		return VProJWTClaims{}, errors.New("invalid JWT compact serialization")
	}
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return VProJWTClaims{}, errors.New("invalid JWT header encoding")
	}
	var hdr jwtHeader
	if err := json.Unmarshal(headerBytes, &hdr); err != nil {
		return VProJWTClaims{}, errors.New("invalid JWT header JSON")
	}
	if hdr.Alg != "EdDSA" {
		return VProJWTClaims{}, fmt.Errorf("unsupported JWT signature algorithm %q (expected EdDSA)", hdr.Alg)
	}
	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return VProJWTClaims{}, errors.New("invalid JWT signature encoding")
	}
	if len(sigBytes) != ed25519.SignatureSize {
		return VProJWTClaims{}, errors.New("invalid Ed25519 JWT signature length")
	}
	signingInput := []byte(parts[0] + "." + parts[1])
	if !ed25519.Verify(pubKey, signingInput, sigBytes) {
		return VProJWTClaims{}, errors.New("VPro token signature verification failed")
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return VProJWTClaims{}, errors.New("invalid JWT payload encoding")
	}
	var rawClaims map[string]any
	if err := json.Unmarshal(payloadBytes, &rawClaims); err != nil {
		return VProJWTClaims{}, errors.New("invalid JWT claims JSON")
	}

	iss := claimString(rawClaims, "iss")
	if iss != VProAuthIssuer {
		return VProJWTClaims{}, fmt.Errorf("VPro token issuer mismatch: got %q", iss)
	}
	sub := claimString(rawClaims, "sub")
	if sub == "" {
		return VProJWTClaims{}, errors.New("VPro token missing required sub claim")
	}
	role := NormalizeRole(claimString(rawClaims, "role"))
	if !IsValidRole(role) {
		return VProJWTClaims{}, errors.New("VPro token missing valid role claim")
	}
	mid := claimString(rawClaims, "mid")
	if strings.TrimSpace(expectedMachineID) != "" {
		if mid == "" || subtle.ConstantTimeCompare([]byte(mid), []byte(expectedMachineID)) != 1 {
			return VProJWTClaims{}, errors.New("VPro token machine ID mismatch")
		}
	}

	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}
	iat, hasIat := claimUnixTime(rawClaims, "iat")
	if hasIat && iat.After(now.Add(5*time.Minute)) {
		return VProJWTClaims{}, errors.New("VPro token iat claim is in the future")
	}
	exp, hasExp := claimUnixTime(rawClaims, "exp")
	if !hasExp {
		return VProJWTClaims{}, errors.New("VPro token missing required exp claim")
	}
	if !allowAccessExpired && !now.Before(exp.Add(jwtClockSkew)) {
		return VProJWTClaims{}, errors.New("VPro access token is expired")
	}
	offlineExp, hasOfflineExp := claimUnixTime(rawClaims, "offline_exp")
	if !hasOfflineExp {
		return VProJWTClaims{}, errors.New("VPro token missing required offline_exp claim")
	}
	if !now.Before(offlineExp.Add(jwtClockSkew)) {
		return VProJWTClaims{}, errors.New("VPro offline session has expired; sign in online to renew")
	}

	return VProJWTClaims{
		Issuer:           iss,
		Subject:          sub,
		Email:            claimString(rawClaims, "email"),
		Name:             claimString(rawClaims, "name"),
		Role:             role,
		MachineID:        mid,
		IssuedAt:         iat,
		ExpiresAt:        exp,
		OfflineExpiresAt: offlineExp,
		Kid:              strings.TrimSpace(hdr.Kid),
	}, nil
}

func desktopDeviceLabel() string {
	host, err := os.Hostname()
	host = strings.TrimSpace(host)
	var label string
	if err == nil && host != "" {
		label = fmt.Sprintf("VPro Desktop (%s - %s/%s)", host, runtime.GOOS, runtime.GOARCH)
	} else {
		label = fmt.Sprintf("VPro Desktop (%s/%s)", runtime.GOOS, runtime.GOARCH)
	}
	if len(label) > 120 {
		label = label[:120]
	}
	return label
}

func validateAccountEmail(raw string) (string, error) {
	email := strings.TrimSpace(raw)
	if email == "" {
		return "", errors.New("email address is required")
	}
	if len(email) > 254 || !strings.Contains(email, "@") || strings.ContainsAny(email, " \t\r\n") {
		return "", errors.New("enter a valid email address")
	}
	return email, nil
}

func validateAccountPassword(password string) error {
	if strings.TrimSpace(password) == "" {
		return errors.New("password is required")
	}
	if utf8.RuneCountInString(password) < minAccountPasswordLen {
		return fmt.Errorf("password must be at least %d characters long", minAccountPasswordLen)
	}
	return nil
}

func (m *Manager) resolveRequiredAuthServerURL(explicit string) (string, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(explicit), "/")
	if baseURL == "" {
		baseURL = m.ResolveAuthServerURL()
	}
	if baseURL == "" {
		return "", ErrAccountAuthNotConfigured
	}
	if err := requireHTTPSOrLoopback(baseURL); err != nil {
		return "", err
	}
	return baseURL, nil
}

func (m *Manager) ensureMachineIDLocked() (string, error) {
	sess, err := m.loadStoredSessionLocked()
	if err != nil {
		return "", err
	}
	return sess.MachineID, nil
}

func (m *Manager) doVProAuthJSON(
	ctx context.Context,
	method, baseURL, path string,
	bearerToken string,
	reqBody any,
	respOut any,
	extraSecrets ...string,
) error {
	if err := requireHTTPSOrLoopback(baseURL); err != nil {
		return err
	}
	secrets := append([]string(nil), extraSecrets...)
	if bearerToken != "" {
		secrets = append(secrets, bearerToken)
	}

	var bodyReader io.Reader
	if reqBody != nil {
		encoded, err := json.Marshal(reqBody)
		if err != nil {
			return wrapRedactedAuthError("encode VPro account request", err, secrets...)
		}
		bodyReader = bytes.NewReader(encoded)
	}

	endpoint := strings.TrimRight(baseURL, "/") + path
	baseParsed, err := url.Parse(strings.TrimRight(baseURL, "/"))
	if err != nil || baseParsed.Scheme == "" || baseParsed.Host == "" {
		return errors.New("invalid VPro account server URL")
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bodyReader)
	if err != nil {
		return wrapRedactedAuthError("build VPro account request", err, secrets...)
	}
	req.Header.Set("Accept", "application/json")
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+bearerToken)
	}

	// Shallow copy m.httpClient to enforce same-origin redirect rejection so a 307/308
	// can never forward passwords, reset codes, refresh tokens, or bearer JWTs off-origin.
	var client http.Client
	if m.httpClient != nil {
		client = *m.httpClient
	} else {
		client = http.Client{Timeout: defaultHTTPTimeout}
	}
	client.CheckRedirect = func(nextReq *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		if err := requireHTTPSOrLoopback(nextReq.URL.String()); err != nil {
			return err
		}
		if !strings.EqualFold(nextReq.URL.Scheme, baseParsed.Scheme) || !strings.EqualFold(nextReq.URL.Host, baseParsed.Host) {
			return errors.New("refusing cross-origin redirect from VPro account server")
		}
		return nil
	}

	resp, err := client.Do(req)
	if err != nil {
		return wrapRedactedAuthError("contact VPro account server", err, secrets...)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxVProAuthResponseBytes))
	if err != nil {
		return wrapRedactedAuthError("read VPro account response", err, secrets...)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var apiErr struct {
			Error string `json:"error"`
			Code  string `json:"code"`
		}
		_ = json.Unmarshal(body, &apiErr)
		msg := RedactAuthSecrets(strings.TrimSpace(apiErr.Error), secrets...)
		return &vproAPIError{
			StatusCode: resp.StatusCode,
			Code:       strings.TrimSpace(apiErr.Code),
			Message:    msg,
		}
	}

	if respOut != nil && len(bytes.TrimSpace(body)) > 0 {
		if err := json.Unmarshal(body, respOut); err != nil {
			return wrapRedactedAuthError("parse VPro account response", err, secrets...)
		}
	}
	return nil
}

func (m *Manager) fetchVProPublicKey(ctx context.Context, baseURL string) (string, string, error) {
	var pkResp vproPublicKeyResponse
	if err := m.doVProAuthJSON(ctx, http.MethodGet, baseURL, "/api/auth/public-key", "", nil, &pkResp); err != nil {
		return "", "", err
	}
	if strings.TrimSpace(pkResp.PublicKey) == "" {
		return "", "", errors.New("VPro account server returned an empty public key")
	}
	return strings.TrimSpace(pkResp.PublicKey), strings.TrimSpace(pkResp.Kid), nil
}

func (m *Manager) buildVerifiedVProSession(
	ctx context.Context,
	baseURL, machineID, prevSignedInAt, prevRefreshToken string,
	authResp AuthResponse,
	extraSecrets ...string,
) (StoredSession, error) {
	secrets := append([]string(nil), extraSecrets...)
	if authResp.AccessToken != "" {
		secrets = append(secrets, authResp.AccessToken)
	}
	if authResp.RefreshToken != "" {
		secrets = append(secrets, authResp.RefreshToken)
	}

	if authResp.User.Disabled {
		return StoredSession{}, ErrTokenRevoked
	}
	if strings.TrimSpace(authResp.AccessToken) == "" {
		return StoredSession{}, errors.New("VPro account server did not return an access token")
	}

	pubKeyEncoded := strings.TrimSpace(authResp.PublicKey)
	expectedKid := strings.TrimSpace(authResp.Kid)
	if pubKeyEncoded == "" {
		fetchedKey, fetchedKid, err := m.fetchVProPublicKey(ctx, baseURL)
		if err != nil {
			return StoredSession{}, wrapRedactedAuthError("fetch VPro account signing key", err, secrets...)
		}
		pubKeyEncoded = fetchedKey
		if expectedKid == "" {
			expectedKid = fetchedKid
		}
	}

	pubKey, err := DecodeEd25519PublicKey(pubKeyEncoded)
	if err != nil {
		return StoredSession{}, wrapRedactedAuthError("invalid VPro account signing key", err, secrets...)
	}
	canonicalPubKey := base64.StdEncoding.EncodeToString(pubKey)
	if pinnedRaw := m.ResolveAuthPublicKey(); pinnedRaw != "" {
		pinnedKey, pErr := DecodeEd25519PublicKey(pinnedRaw)
		if pErr != nil {
			return StoredSession{}, errors.New("configured VPRO_AUTH_PUBLIC_KEY is invalid")
		}
		canonicalPinned := base64.StdEncoding.EncodeToString(pinnedKey)
		if subtle.ConstantTimeCompare([]byte(canonicalPubKey), []byte(canonicalPinned)) != 1 {
			return StoredSession{}, errors.New("VPro account server signing key does not match pinned public key")
		}
		canonicalPubKey = canonicalPinned
	}

	nowTime := m.now()
	claims, err := VerifyVProEd25519JWT(authResp.AccessToken, canonicalPubKey, machineID, nowTime, false)
	if err != nil {
		return StoredSession{}, wrapRedactedAuthError("verify VPro account token", err, secrets...)
	}
	if expectedKid != "" && claims.Kid != "" && claims.Kid != expectedKid {
		return StoredSession{}, errors.New("VPro account token key ID mismatch")
	}
	if strings.TrimSpace(authResp.User.ID) != "" && claims.Subject != strings.TrimSpace(authResp.User.ID) {
		return StoredSession{}, errors.New("VPro account token subject mismatch")
	}

	nowStr := nowTime.Format(time.RFC3339)
	signedInAt := strings.TrimSpace(prevSignedInAt)
	if signedInAt == "" {
		signedInAt = nowStr
	}

	email := firstNonEmpty(claims.Email, authResp.User.Email)
	displayName := firstNonEmpty(claims.Name, authResp.User.DisplayName, email, claims.Subject)
	tokenExp := firstNonEmpty(authResp.ExpiresAt, claims.ExpiresAt.Format(time.RFC3339))
	offlineExp := firstNonEmpty(authResp.OfflineExpiresAt, claims.OfflineExpiresAt.Format(time.RFC3339))
	refreshToken := firstNonEmpty(authResp.RefreshToken, prevRefreshToken)

	return StoredSession{
		Version:          authSessionVersion,
		MachineID:        machineID,
		SignedIn:         true,
		Issuer:           claims.Issuer,
		Subject:          claims.Subject,
		UserID:           claims.Subject,
		DisplayName:      displayName,
		Email:            email,
		Role:             claims.Role,
		RawRoles:         []string{claims.Role},
		IdentityProvider: IdentityProviderVProAccount,
		IsDevEvaluation:  false,
		SignedInAt:       signedInAt,
		VerifiedAt:       nowStr,
		TokenExpiresAt:   tokenExp,
		OfflineExpiresAt: offlineExp,
		LastRefreshAt:    nowStr,
		AuthServerURL:    strings.TrimRight(baseURL, "/"),
		AuthPublicKey:    canonicalPubKey,
		AccessToken:      authResp.AccessToken,
		RefreshToken:     refreshToken,
	}, nil
}

// verifyCachedVProSessionLocked validates a locally persisted VPro account session offline
// using its Ed25519 signature, authoritative configured AuthServerURL, local MachineID binding,
// optional pinned public key, and offline_exp claim, returning a session populated from the
// cryptographically verified JWT claims.
func (m *Manager) verifyCachedVProSessionLocked(sess StoredSession) (StoredSession, bool) {
	if !sess.SignedIn || sess.IdentityProvider != IdentityProviderVProAccount {
		return StoredSession{}, false
	}
	configuredURL := m.ResolveAuthServerURL()
	if configuredURL == "" {
		return StoredSession{}, false
	}
	localMID := strings.TrimSpace(m.localMachineID)
	if localMID == "" {
		localMID = strings.TrimSpace(sess.MachineID)
	}
	if strings.TrimSpace(sess.AccessToken) == "" || localMID == "" {
		return StoredSession{}, false
	}
	pinnedRaw := m.ResolveAuthPublicKey()
	now := m.now()

	// Fast memoized hit (~100 ns, 0 allocs): all security invariants (Ed25519 signature,
	// authoritative AuthServerURL match, pinned public key, and local MachineID) were verified
	// for these exact inputs; re-check only live clock bounds.
	if m.verifiedCache.valid &&
		m.verifiedCache.accessToken == sess.AccessToken &&
		m.verifiedCache.storedPubKey == sess.AuthPublicKey &&
		m.verifiedCache.pinnedPubKey == pinnedRaw &&
		m.verifiedCache.machineID == localMID &&
		m.verifiedCache.sessAuthServerURL == sess.AuthServerURL &&
		m.verifiedCache.configuredURL == configuredURL {
		if !m.verifiedCache.issuedAt.IsZero() && m.verifiedCache.issuedAt.After(now.Add(5*time.Minute)) {
			return StoredSession{}, false
		}
		if !now.Before(m.verifiedCache.offlineExp.Add(jwtClockSkew)) {
			return StoredSession{}, false
		}
		return m.verifiedCache.session, true
	}

	if strings.TrimSpace(sess.AuthServerURL) != "" && !authServerURLMatches(sess.AuthServerURL, configuredURL) {
		return StoredSession{}, false
	}
	pubKeyToUse := strings.TrimSpace(sess.AuthPublicKey)
	if pinnedRaw != "" {
		pinnedKey, err := DecodeEd25519PublicKey(pinnedRaw)
		if err != nil {
			return StoredSession{}, false
		}
		canonicalPinned := base64.StdEncoding.EncodeToString(pinnedKey)
		if pubKeyToUse != "" {
			if storedKey, sErr := DecodeEd25519PublicKey(pubKeyToUse); sErr != nil ||
				subtle.ConstantTimeCompare([]byte(base64.StdEncoding.EncodeToString(storedKey)), []byte(canonicalPinned)) != 1 {
				return StoredSession{}, false
			}
		}
		pubKeyToUse = canonicalPinned
	}
	if pubKeyToUse == "" {
		return StoredSession{}, false
	}

	claims, err := VerifyVProEd25519JWT(sess.AccessToken, pubKeyToUse, localMID, now, true)
	if err != nil {
		return StoredSession{}, false
	}
	verified := sess
	verified.MachineID = localMID
	verified.Issuer = claims.Issuer
	verified.Subject = claims.Subject
	verified.UserID = claims.Subject
	verified.Role = claims.Role
	verified.RawRoles = []string{claims.Role}
	if claims.Email != "" {
		verified.Email = claims.Email
	}
	if claims.Name != "" {
		verified.DisplayName = claims.Name
	} else if verified.DisplayName == "" {
		verified.DisplayName = firstNonEmpty(verified.Email, claims.Subject)
	}
	verified.TokenExpiresAt = claims.ExpiresAt.Format(time.RFC3339)
	verified.OfflineExpiresAt = claims.OfflineExpiresAt.Format(time.RFC3339)
	m.verifiedCache = vproVerifiedCache{
		valid:             true,
		accessToken:       sess.AccessToken,
		storedPubKey:      sess.AuthPublicKey,
		pinnedPubKey:      pinnedRaw,
		machineID:         localMID,
		sessAuthServerURL: sess.AuthServerURL,
		configuredURL:     configuredURL,
		issuedAt:          claims.IssuedAt,
		offlineExp:        claims.OfflineExpiresAt,
		session:           verified,
	}
	return verified, true
}

func (m *Manager) clearSessionLocked(machineID string) SessionSummary {
	cleared := StoredSession{
		Version:   authSessionVersion,
		MachineID: machineID,
	}
	_ = m.persistStoredSessionLocked(cleared)
	m.sessionGen++
	m.offlineMode = false
	m.lastOfflineErrAt = time.Time{}
	return m.buildSummaryLocked(cleared, false)
}

func (m *Manager) getVProAccountSession(ctx context.Context, startGen uint64) (SessionSummary, error) {
	// Serialize concurrent VPro refresh calls so single-use rotated refresh tokens are never replayed.
	// m.mu is NEVER held across network I/O or while waiting on m.refreshMu.
	m.refreshMu.Lock()
	defer m.refreshMu.Unlock()

	m.mu.Lock()
	sess, err := m.loadStoredSessionLocked()
	if err != nil {
		m.mu.Unlock()
		return SessionSummary{}, err
	}
	if m.sessionGen != startGen || !sess.SignedIn || sess.IsDevEvaluation || sess.IdentityProvider != IdentityProviderVProAccount {
		summary := m.verifiedSummaryLocked(sess, m.offlineMode)
		m.mu.Unlock()
		return summary, nil
	}
	localMID := sess.MachineID
	configuredURL := m.ResolveAuthServerURL()
	if configuredURL == "" || (strings.TrimSpace(sess.AuthServerURL) != "" && !authServerURLMatches(sess.AuthServerURL, configuredURL)) {
		// Authoritative server URL is disabled or does not match the persisted session's origin:
		// fail closed without sending tokens to any server.
		m.offlineMode = false
		summary := m.buildSummaryLocked(StoredSession{
			Version:   authSessionVersion,
			MachineID: localMID,
		}, false)
		m.mu.Unlock()
		return summary, nil
	}
	// Short-circuit repeated offline/captive-portal 5s hangs right after a transport/timeout failure.
	// Only active after a network error (cleared on online success), so online role/status updates stay immediate.
	if !m.lastOfflineErrAt.IsZero() {
		elapsed := m.now().Sub(m.lastOfflineErrAt)
		if elapsed >= 0 && elapsed < offlineRefreshBackoff {
			verified, ok := m.verifyCachedVProSessionLocked(sess)
			if !ok {
				summary := m.clearSessionLocked(localMID)
				m.mu.Unlock()
				return summary, nil
			}
			m.session = verified
			m.offlineMode = true
			summary := m.buildSummaryLocked(verified, true)
			m.mu.Unlock()
			return summary, nil
		}
	}
	refreshToken := strings.TrimSpace(sess.RefreshToken)
	accessToken := sess.AccessToken
	signedInAt := sess.SignedInAt
	m.mu.Unlock()

	if refreshToken != "" {
		refCtx, cancel := context.WithTimeout(ctx, silentRefreshTimeout)
		defer cancel()

		var authResp AuthResponse
		refErr := m.doVProAuthJSON(
			refCtx,
			http.MethodPost,
			configuredURL,
			"/api/auth/refresh",
			"",
			map[string]string{
				"refreshToken": refreshToken,
				"machineId":    localMID,
			},
			&authResp,
			refreshToken,
			accessToken,
		)
		if refErr == nil {
			verified, buildErr := m.buildVerifiedVProSession(
				refCtx,
				configuredURL,
				localMID,
				signedInAt,
				refreshToken,
				authResp,
				refreshToken,
				accessToken,
			)
			if buildErr == nil {
				m.mu.Lock()
				if m.sessionGen != startGen {
					summary := m.verifiedSummaryLocked(m.session, m.offlineMode)
					m.mu.Unlock()
					return summary, nil
				}
				if pErr := m.persistStoredSessionLocked(verified); pErr != nil {
					m.mu.Unlock()
					return SessionSummary{}, pErr
				}
				m.sessionGen++
				m.offlineMode = false
				m.lastOfflineErrAt = time.Time{}
				summary := m.buildSummaryLocked(verified, false)
				m.mu.Unlock()
				return summary, nil
			}
			refErr = buildErr
		}

		var apiErr *vproAPIError
		if errors.Is(refErr, ErrTokenRevoked) || (errors.As(refErr, &apiErr) && apiErr.isRevokedOrUnauthorized()) {
			m.mu.Lock()
			if m.sessionGen != startGen {
				summary := m.verifiedSummaryLocked(m.session, m.offlineMode)
				m.mu.Unlock()
				return summary, nil
			}
			summary := m.clearSessionLocked(localMID)
			m.mu.Unlock()
			return summary, nil
		}
	}

	// Offline / network-unreachable fallback: verify local Ed25519 JWT signature + offline_exp + local MachineID.
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.sessionGen != startGen {
		return m.verifiedSummaryLocked(m.session, m.offlineMode), nil
	}
	m.lastOfflineErrAt = m.now()
	verified, ok := m.verifyCachedVProSessionLocked(m.session)
	if !ok {
		return m.clearSessionLocked(localMID), nil
	}
	m.session = verified
	m.offlineMode = true
	return m.buildSummaryLocked(verified, true), nil
}

func (m *Manager) bestEffortLogoutVProAccount(ctx context.Context, baseURL, refreshToken string) {
	if strings.TrimSpace(baseURL) == "" || strings.TrimSpace(refreshToken) == "" {
		return
	}
	if err := requireHTTPSOrLoopback(baseURL); err != nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	logoutCtx, cancel := context.WithTimeout(ctx, bestEffortLogoutTimeout)
	defer cancel()
	_ = m.doVProAuthJSON(
		logoutCtx,
		http.MethodPost,
		baseURL,
		"/api/auth/logout",
		"",
		map[string]string{"refreshToken": refreshToken},
		nil,
		refreshToken,
	)
}

// RegisterAccount creates a new VPro account via POST /api/auth/register, verifies the returned
// Ed25519 JWT, persists the 0600 session, and returns the secret-free SessionSummary.
func (m *Manager) RegisterAccount(ctx context.Context, email, displayName, password string) (SessionSummary, error) {
	if m == nil {
		return SessionSummary{}, errors.New("auth manager is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return SessionSummary{}, err
	}
	cleanEmail, err := validateAccountEmail(email)
	if err != nil {
		return SessionSummary{}, err
	}
	cleanDisplay := strings.TrimSpace(displayName)
	if cleanDisplay == "" {
		return SessionSummary{}, errors.New("display name is required")
	}
	if utf8.RuneCountInString(cleanDisplay) > 160 {
		return SessionSummary{}, errors.New("display name exceeds maximum length")
	}
	if err := validateAccountPassword(password); err != nil {
		return SessionSummary{}, err
	}

	m.mu.Lock()
	baseURL, err := m.resolveRequiredAuthServerURL("")
	if err != nil {
		m.mu.Unlock()
		return SessionSummary{}, err
	}
	machineID, err := m.ensureMachineIDLocked()
	m.mu.Unlock()
	if err != nil {
		return SessionSummary{}, err
	}

	var authResp AuthResponse
	if err := m.doVProAuthJSON(
		ctx,
		http.MethodPost,
		baseURL,
		"/api/auth/register",
		"",
		map[string]string{
			"email":       cleanEmail,
			"displayName": cleanDisplay,
			"password":    password,
			"machineId":   machineID,
			"deviceLabel": desktopDeviceLabel(),
		},
		&authResp,
		password,
	); err != nil {
		return SessionSummary{}, wrapRedactedAuthError("", err, password)
	}

	verified, err := m.buildVerifiedVProSession(ctx, baseURL, machineID, "", "", authResp, password)
	if err != nil {
		return SessionSummary{}, wrapRedactedAuthError("", err, password)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.persistStoredSessionLocked(verified); err != nil {
		return SessionSummary{}, err
	}
	m.sessionGen++
	m.offlineMode = false
	m.lastOfflineErrAt = time.Time{}
	return m.buildSummaryLocked(verified, false), nil
}

// SignInWithPassword authenticates with an existing VPro account via POST /api/auth/login,
// verifies the returned Ed25519 JWT, persists the 0600 session, and returns SessionSummary.
func (m *Manager) SignInWithPassword(ctx context.Context, email, password string) (SessionSummary, error) {
	if m == nil {
		return SessionSummary{}, errors.New("auth manager is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return SessionSummary{}, err
	}
	cleanEmail, err := validateAccountEmail(email)
	if err != nil {
		return SessionSummary{}, err
	}
	if strings.TrimSpace(password) == "" {
		return SessionSummary{}, errors.New("password is required")
	}

	m.mu.Lock()
	baseURL, err := m.resolveRequiredAuthServerURL("")
	if err != nil {
		m.mu.Unlock()
		return SessionSummary{}, err
	}
	machineID, err := m.ensureMachineIDLocked()
	m.mu.Unlock()
	if err != nil {
		return SessionSummary{}, err
	}

	var authResp AuthResponse
	if err := m.doVProAuthJSON(
		ctx,
		http.MethodPost,
		baseURL,
		"/api/auth/login",
		"",
		map[string]string{
			"email":       cleanEmail,
			"password":    password,
			"machineId":   machineID,
			"deviceLabel": desktopDeviceLabel(),
		},
		&authResp,
		password,
	); err != nil {
		return SessionSummary{}, wrapRedactedAuthError("", err, password)
	}

	verified, err := m.buildVerifiedVProSession(ctx, baseURL, machineID, "", "", authResp, password)
	if err != nil {
		return SessionSummary{}, wrapRedactedAuthError("", err, password)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.persistStoredSessionLocked(verified); err != nil {
		return SessionSummary{}, err
	}
	m.sessionGen++
	m.offlineMode = false
	m.lastOfflineErrAt = time.Time{}
	return m.buildSummaryLocked(verified, false), nil
}

// RequestPasswordReset requests an 8-character password reset code via POST /api/auth/forgot-password.
func (m *Manager) RequestPasswordReset(ctx context.Context, email string) (PasswordResetRequestResult, error) {
	if m == nil {
		return PasswordResetRequestResult{}, errors.New("auth manager is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return PasswordResetRequestResult{}, err
	}
	cleanEmail, err := validateAccountEmail(email)
	if err != nil {
		return PasswordResetRequestResult{}, err
	}

	baseURL, err := m.resolveRequiredAuthServerURL("")
	if err != nil {
		return PasswordResetRequestResult{}, err
	}

	var out PasswordResetRequestResult
	if err := m.doVProAuthJSON(
		ctx,
		http.MethodPost,
		baseURL,
		"/api/auth/forgot-password",
		"",
		map[string]string{"email": cleanEmail},
		&out,
	); err != nil {
		return PasswordResetRequestResult{}, err
	}
	if strings.TrimSpace(out.Message) == "" {
		out.Message = "If an account exists for that email, a reset code has been sent."
	}
	return out, nil
}

// ConfirmPasswordReset completes a password reset via POST /api/auth/reset-password,
// signing the user straight in and persisting the verified Ed25519 session.
func (m *Manager) ConfirmPasswordReset(ctx context.Context, email, code, newPassword string) (SessionSummary, error) {
	if m == nil {
		return SessionSummary{}, errors.New("auth manager is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return SessionSummary{}, err
	}
	cleanEmail, err := validateAccountEmail(email)
	if err != nil {
		return SessionSummary{}, err
	}
	cleanCode := strings.ToUpper(strings.TrimSpace(code))
	if cleanCode == "" {
		return SessionSummary{}, errors.New("reset code is required")
	}
	if err := validateAccountPassword(newPassword); err != nil {
		return SessionSummary{}, err
	}

	m.mu.Lock()
	baseURL, err := m.resolveRequiredAuthServerURL("")
	if err != nil {
		m.mu.Unlock()
		return SessionSummary{}, err
	}
	machineID, err := m.ensureMachineIDLocked()
	m.mu.Unlock()
	if err != nil {
		return SessionSummary{}, err
	}

	var authResp AuthResponse
	if err := m.doVProAuthJSON(
		ctx,
		http.MethodPost,
		baseURL,
		"/api/auth/reset-password",
		"",
		map[string]string{
			"email":       cleanEmail,
			"code":        cleanCode,
			"newPassword": newPassword,
			"machineId":   machineID,
			"deviceLabel": desktopDeviceLabel(),
		},
		&authResp,
		cleanCode,
		code,
		newPassword,
	); err != nil {
		return SessionSummary{}, wrapRedactedAuthError("", err, cleanCode, code, newPassword)
	}

	verified, err := m.buildVerifiedVProSession(ctx, baseURL, machineID, "", "", authResp, cleanCode, code, newPassword)
	if err != nil {
		return SessionSummary{}, wrapRedactedAuthError("", err, cleanCode, code, newPassword)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.persistStoredSessionLocked(verified); err != nil {
		return SessionSummary{}, err
	}
	m.sessionGen++
	m.offlineMode = false
	m.lastOfflineErrAt = time.Time{}
	return m.buildSummaryLocked(verified, false), nil
}

func (m *Manager) vproAccessTokenNeedsRefresh(sess StoredSession) bool {
	if strings.TrimSpace(sess.TokenExpiresAt) == "" {
		return true
	}
	exp, err := time.Parse(time.RFC3339, sess.TokenExpiresAt)
	if err != nil {
		return true
	}
	return !m.now().Add(refreshSkewWindow).Before(exp)
}

func (m *Manager) refreshVProTokenForAdmin(ctx context.Context, baseURL string, startGen uint64) (string, uint64, error) {
	m.refreshMu.Lock()
	defer m.refreshMu.Unlock()

	m.mu.Lock()
	sess, err := m.loadStoredSessionLocked()
	if err != nil {
		m.mu.Unlock()
		return "", 0, err
	}
	if m.sessionGen != startGen {
		// Another goroutine already refreshed (or signed out) while we waited on refreshMu.
		gen := m.sessionGen
		if !sess.SignedIn || sess.IdentityProvider != IdentityProviderVProAccount || strings.TrimSpace(sess.AccessToken) == "" {
			m.mu.Unlock()
			return "", gen, errors.New("your sign-in session expired or was revoked; please sign in again")
		}
		verified, ok := m.verifyCachedVProSessionLocked(sess)
		m.mu.Unlock()
		if !ok {
			return "", gen, errors.New("your sign-in session could not be verified; please sign in again")
		}
		if !RoleCanManageUsers(verified.Role) {
			return "", gen, errors.New("direct edit and administrator access is required to manage users")
		}
		return verified.AccessToken, gen, nil
	}
	localMID := sess.MachineID
	refreshToken := strings.TrimSpace(sess.RefreshToken)
	accessToken := sess.AccessToken
	signedInAt := sess.SignedInAt
	m.mu.Unlock()

	if refreshToken == "" {
		return "", startGen, errors.New("your sign-in session has expired; please sign in again")
	}
	var authResp AuthResponse
	err = m.doVProAuthJSON(
		ctx,
		http.MethodPost,
		baseURL,
		"/api/auth/refresh",
		"",
		map[string]string{
			"refreshToken": refreshToken,
			"machineId":    localMID,
		},
		&authResp,
		refreshToken,
		accessToken,
	)
	if err != nil {
		var apiErr *vproAPIError
		if errors.As(err, &apiErr) && apiErr.isRevokedOrUnauthorized() {
			m.mu.Lock()
			if m.sessionGen == startGen {
				m.clearSessionLocked(localMID)
			}
			gen := m.sessionGen
			m.mu.Unlock()
			return "", gen, errors.New("your sign-in session expired or was revoked; please sign in again")
		}
		return "", startGen, err
	}
	verified, err := m.buildVerifiedVProSession(ctx, baseURL, localMID, signedInAt, refreshToken, authResp, refreshToken, accessToken)
	if err != nil {
		if errors.Is(err, ErrTokenRevoked) {
			m.mu.Lock()
			if m.sessionGen == startGen {
				m.clearSessionLocked(localMID)
			}
			gen := m.sessionGen
			m.mu.Unlock()
			return "", gen, errors.New("your account has been disabled; please contact an administrator")
		}
		return "", startGen, err
	}
	if !RoleCanManageUsers(verified.Role) {
		m.mu.Lock()
		if m.sessionGen == startGen {
			_ = m.persistStoredSessionLocked(verified)
			m.sessionGen++
			m.offlineMode = false
		}
		gen := m.sessionGen
		m.mu.Unlock()
		return "", gen, errors.New("direct edit and administrator access is required to manage users")
	}
	m.mu.Lock()
	if m.sessionGen == startGen {
		_ = m.persistStoredSessionLocked(verified)
		m.sessionGen++
		m.offlineMode = false
		m.lastOfflineErrAt = time.Time{}
	}
	gen := m.sessionGen
	m.mu.Unlock()
	return verified.AccessToken, gen, nil
}

func (m *Manager) doVProAdminJSON(ctx context.Context, method, path string, reqBody, respOut any) error {
	baseURL, err := m.resolveRequiredAuthServerURL("")
	if err != nil {
		return err
	}

	m.mu.Lock()
	sess, err := m.loadStoredSessionLocked()
	startGen := m.sessionGen
	var verifiedCached bool
	if err == nil && sess.SignedIn && sess.IdentityProvider == IdentityProviderVProAccount {
		if verified, ok := m.verifyCachedVProSessionLocked(sess); ok {
			sess = verified
			verifiedCached = true
		}
	}
	m.mu.Unlock()
	if err != nil {
		return err
	}
	if !sess.SignedIn {
		return errors.New("sign in with a VPro account to manage users")
	}
	if sess.IdentityProvider != IdentityProviderVProAccount || strings.TrimSpace(sess.AccessToken) == "" {
		return errors.New("user management requires signing in with a VPro account")
	}
	if strings.TrimSpace(sess.AuthServerURL) != "" && !authServerURLMatches(sess.AuthServerURL, baseURL) {
		return errors.New("your saved sign-in session belongs to a different VPro server; please sign in again")
	}
	if !verifiedCached && strings.TrimSpace(sess.RefreshToken) == "" {
		return errors.New("your sign-in session could not be verified; please sign in again")
	}
	if verifiedCached && !RoleCanManageUsers(sess.Role) {
		return errors.New("direct edit and administrator access is required to manage users")
	}

	accessToken := sess.AccessToken
	refreshed := false
	currentGen := startGen
	if m.vproAccessTokenNeedsRefresh(sess) && strings.TrimSpace(sess.RefreshToken) != "" {
		if freshToken, nextGen, rErr := m.refreshVProTokenForAdmin(ctx, baseURL, currentGen); rErr == nil {
			accessToken = freshToken
			currentGen = nextGen
			refreshed = true
		} else {
			return rErr
		}
	}

	err = m.doVProAuthJSON(ctx, method, baseURL, path, accessToken, reqBody, respOut, accessToken, sess.RefreshToken)
	if err == nil {
		return nil
	}

	var apiErr *vproAPIError
	if errors.As(err, &apiErr) {
		if strings.EqualFold(apiErr.Code, "account_disabled") {
			m.mu.Lock()
			if m.sessionGen == currentGen {
				m.clearSessionLocked(sess.MachineID)
			}
			m.mu.Unlock()
			return err
		}
		if apiErr.StatusCode == http.StatusUnauthorized && !refreshed && strings.TrimSpace(sess.RefreshToken) != "" {
			freshToken, _, rErr := m.refreshVProTokenForAdmin(ctx, baseURL, currentGen)
			if rErr != nil {
				return rErr
			}
			return m.doVProAuthJSON(ctx, method, baseURL, path, freshToken, reqBody, respOut, freshToken, sess.RefreshToken)
		}
	}
	return err
}

// ListAuthUsers fetches VPro user accounts from GET /api/auth/admin/users?q=... (Custodian only).
func (m *Manager) ListAuthUsers(ctx context.Context, query string) ([]AuthUserRecord, error) {
	if m == nil {
		return nil, errors.New("auth manager is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	path := "/api/auth/admin/users"
	if q := strings.TrimSpace(query); q != "" {
		path += "?q=" + url.QueryEscape(q)
	}
	var out struct {
		Users []AuthUserRecord `json:"users"`
	}
	if err := m.doVProAdminJSON(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	if out.Users == nil {
		return []AuthUserRecord{}, nil
	}
	return out.Users, nil
}

// UpdateAuthUserRole changes a user's role via PATCH /api/auth/admin/users/{id}/role (Custodian only).
func (m *Manager) UpdateAuthUserRole(ctx context.Context, userID, role string) (AuthUserRecord, error) {
	if m == nil {
		return AuthUserRecord{}, errors.New("auth manager is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return AuthUserRecord{}, err
	}
	cleanID := strings.TrimSpace(userID)
	if cleanID == "" {
		return AuthUserRecord{}, errors.New("user ID is required")
	}
	cleanRole := NormalizeRole(role)
	if !IsValidRole(cleanRole) {
		return AuthUserRecord{}, fmt.Errorf("invalid role %q", role)
	}

	path := "/api/auth/admin/users/" + url.PathEscape(cleanID) + "/role"
	var out struct {
		User AuthUserRecord `json:"user"`
	}
	if err := m.doVProAdminJSON(ctx, http.MethodPatch, path, map[string]string{"role": cleanRole}, &out); err != nil {
		return AuthUserRecord{}, err
	}
	return out.User, nil
}

// SetAuthUserDisabled enables or disables a user account via PATCH /api/auth/admin/users/{id}/status (Custodian only).
func (m *Manager) SetAuthUserDisabled(ctx context.Context, userID string, disabled bool) (AuthUserRecord, error) {
	if m == nil {
		return AuthUserRecord{}, errors.New("auth manager is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return AuthUserRecord{}, err
	}
	cleanID := strings.TrimSpace(userID)
	if cleanID == "" {
		return AuthUserRecord{}, errors.New("user ID is required")
	}

	path := "/api/auth/admin/users/" + url.PathEscape(cleanID) + "/status"
	var out struct {
		User AuthUserRecord `json:"user"`
	}
	if err := m.doVProAdminJSON(ctx, http.MethodPatch, path, map[string]bool{"disabled": disabled}, &out); err != nil {
		return AuthUserRecord{}, err
	}
	return out.User, nil
}
