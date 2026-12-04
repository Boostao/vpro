package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
)

// VProCloudTokenProvider exposes the active VPro Account server URL, live session
// role, and single-flight refreshed Bearer access tokens for the Cloud BECMaster
// Sync HTTP gateway without coupling internal/cloudsync to internal/auth.
type VProCloudTokenProvider struct {
	manager *Manager
}

// CloudTokenProvider returns a token provider backed by this auth Manager.
func (m *Manager) CloudTokenProvider() *VProCloudTokenProvider {
	return &VProCloudTokenProvider{manager: m}
}

// BaseURL returns the configured VPro Account server URL (or "" when disabled).
func (p *VProCloudTokenProvider) BaseURL() string {
	if p == nil || p.manager == nil {
		return ""
	}
	return p.manager.ResolveAuthServerURL()
}

// SignedIn reports whether a verified VPro Account session is active and bound
// to the configured VPro server URL.
func (p *VProCloudTokenProvider) SignedIn() bool {
	if p == nil || p.manager == nil {
		return false
	}
	baseURL := p.manager.ResolveAuthServerURL()
	if baseURL == "" {
		return false
	}
	summary := p.manager.CachedSessionSummary()
	if !summary.SignedIn || summary.IdentityProvider != IdentityProviderVProAccount {
		return false
	}
	if strings.TrimSpace(summary.AuthServerURL) != "" && !authServerURLMatches(summary.AuthServerURL, baseURL) {
		return false
	}
	return true
}

// SessionRole returns the signed-in VPro Account role ("viewer" | "contributor" | "custodian"),
// or "" when no VPro Account session is active.
func (p *VProCloudTokenProvider) SessionRole() string {
	if !p.SignedIn() {
		return ""
	}
	summary := p.manager.CachedSessionSummary()
	return strings.ToLower(strings.TrimSpace(summary.Role))
}

// AccessToken returns a valid Bearer access token for the active VPro Account.
// When forceRefresh is true or the cached access token is expiring/expired, it
// performs a single-flight /api/auth/refresh rotation serialized by refreshMu.
func (p *VProCloudTokenProvider) AccessToken(ctx context.Context, forceRefresh bool) (string, error) {
	if p == nil || p.manager == nil {
		return "", errors.New("auth manager is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return p.manager.AccessTokenForCloudSync(ctx, forceRefresh)
}

// AccessTokenForCloudSync returns a valid VPro Account Bearer JWT, performing a
// single-flight refresh when forceRefresh is requested or the token is near expiry.
func (m *Manager) AccessTokenForCloudSync(ctx context.Context, forceRefresh bool) (string, error) {
	if m == nil {
		return "", errors.New("auth manager is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	baseURL, err := m.resolveRequiredAuthServerURL("")
	if err != nil {
		return "", err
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
		return "", err
	}
	if !sess.SignedIn {
		return "", errors.New("sign in with a VPro account to use Cloud BECMaster Sync")
	}
	if sess.IdentityProvider != IdentityProviderVProAccount || strings.TrimSpace(sess.AccessToken) == "" {
		return "", errors.New("Cloud BECMaster Sync requires signing in with a VPro account")
	}
	if strings.TrimSpace(sess.AuthServerURL) != "" && !authServerURLMatches(sess.AuthServerURL, baseURL) {
		return "", errors.New("your saved sign-in session belongs to a different VPro server; please sign in again")
	}
	if !forceRefresh && verifiedCached && !m.vproAccessTokenNeedsRefresh(sess) {
		return sess.AccessToken, nil
	}
	if strings.TrimSpace(sess.RefreshToken) == "" {
		if !forceRefresh && verifiedCached {
			return sess.AccessToken, nil
		}
		return "", errors.New("your sign-in session has expired; please sign in again")
	}

	token, err := m.refreshVProAccessTokenSingleFlight(ctx, baseURL, startGen)
	if err != nil {
		return "", err
	}
	return token, nil
}

func (m *Manager) refreshVProAccessTokenSingleFlight(ctx context.Context, baseURL string, startGen uint64) (string, error) {
	m.refreshMu.Lock()
	defer m.refreshMu.Unlock()

	m.mu.Lock()
	sess, err := m.loadStoredSessionLocked()
	if err != nil {
		m.mu.Unlock()
		return "", err
	}
	if m.sessionGen != startGen {
		// Another goroutine already refreshed (or signed out) while we waited on refreshMu.
		if !sess.SignedIn || sess.IdentityProvider != IdentityProviderVProAccount || strings.TrimSpace(sess.AccessToken) == "" {
			m.mu.Unlock()
			return "", errors.New("your sign-in session expired or was revoked; please sign in again")
		}
		verified, ok := m.verifyCachedVProSessionLocked(sess)
		m.mu.Unlock()
		if !ok {
			return "", errors.New("your sign-in session could not be verified; please sign in again")
		}
		return verified.AccessToken, nil
	}

	localMID := sess.MachineID
	refreshToken := strings.TrimSpace(sess.RefreshToken)
	accessToken := sess.AccessToken
	signedInAt := sess.SignedInAt
	m.mu.Unlock()

	if refreshToken == "" {
		return "", errors.New("your sign-in session has expired; please sign in again")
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
			m.mu.Unlock()
			if strings.EqualFold(apiErr.Code, "account_disabled") {
				return "", errors.New("your account has been disabled; please contact an administrator")
			}
			return "", errors.New("your sign-in session expired or was revoked; please sign in again")
		}
		return "", err
	}

	verified, err := m.buildVerifiedVProSession(ctx, baseURL, localMID, signedInAt, refreshToken, authResp, refreshToken, accessToken)
	if err != nil {
		if errors.Is(err, ErrTokenRevoked) {
			m.mu.Lock()
			if m.sessionGen == startGen {
				m.clearSessionLocked(localMID)
			}
			m.mu.Unlock()
			return "", errors.New("your account has been disabled; please contact an administrator")
		}
		return "", err
	}

	m.mu.Lock()
	if m.sessionGen == startGen {
		_ = m.persistStoredSessionLocked(verified)
		m.sessionGen++
		m.offlineMode = false
		m.lastOfflineErrAt = time.Time{}
		m.mu.Unlock()
		return verified.AccessToken, nil
	}
	// Session changed concurrently (e.g. SignOut or a new SignIn occurred while refresh was in flight).
	currentSess, loadErr := m.loadStoredSessionLocked()
	if loadErr != nil {
		m.mu.Unlock()
		return "", loadErr
	}
	if !currentSess.SignedIn || currentSess.IdentityProvider != IdentityProviderVProAccount || strings.TrimSpace(currentSess.AccessToken) == "" {
		m.mu.Unlock()
		return "", errors.New("your sign-in session expired or was revoked; please sign in again")
	}
	currentVerified, ok := m.verifyCachedVProSessionLocked(currentSess)
	m.mu.Unlock()
	if !ok {
		return "", errors.New("your sign-in session could not be verified; please sign in again")
	}
	return currentVerified.AccessToken, nil
}
