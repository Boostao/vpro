package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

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
