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
