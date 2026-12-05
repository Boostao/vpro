package auth

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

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
