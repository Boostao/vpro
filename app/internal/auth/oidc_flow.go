package auth

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// CompleteDevEvaluationSignIn creates a local evaluation session when running in dev mode
// without a configured OIDC client ID. Production builds and OIDC-configured environments reject it.
func (m *Manager) CompleteDevEvaluationSignIn(ctx context.Context, userID, displayName, role string) (SessionSummary, error) {
	if m == nil {
		return SessionSummary{}, errors.New("auth manager is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return SessionSummary{}, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.devFallbackAvailableLocked() {
		return SessionSummary{}, ErrDevFallbackDisabled
	}

	cleanUser := strings.TrimSpace(userID)
	if cleanUser == "" {
		return SessionSummary{}, errors.New("user ID is required for development evaluation sign-in")
	}
	if len(cleanUser) > 128 {
		return SessionSummary{}, errors.New("user ID exceeds maximum length")
	}
	cleanDisplay := strings.TrimSpace(displayName)
	if cleanDisplay == "" {
		cleanDisplay = cleanUser
	}
	if len(cleanDisplay) > 160 {
		return SessionSummary{}, errors.New("display name exceeds maximum length")
	}
	cleanRole := NormalizeRole(role)
	if cleanRole == "" {
		return SessionSummary{}, fmt.Errorf("invalid role %q (expected viewer, contributor, regional_ecologist, or custodian)", role)
	}

	existing, err := m.loadStoredSessionLocked()
	if err != nil {
		return SessionSummary{}, err
	}

	nowStr := m.now().Format(time.RFC3339)
	next := StoredSession{
		Version:          authSessionVersion,
		MachineID:        existing.MachineID,
		SignedIn:         true,
		Issuer:           "vpro://dev-evaluation",
		Subject:          "dev:" + cleanUser,
		UserID:           cleanUser,
		DisplayName:      cleanDisplay,
		Role:             cleanRole,
		RawRoles:         []string{cleanRole},
		IdentityProvider: "dev_evaluation",
		IsDevEvaluation:  true,
		SignedInAt:       nowStr,
		VerifiedAt:       nowStr,
	}
	if err := m.persistStoredSessionLocked(next); err != nil {
		return SessionSummary{}, err
	}
	m.sessionGen++
	m.offlineMode = false
	return m.buildSummaryLocked(next, false), nil
}

// SignOut clears persisted tokens and signed-in identity while keeping the machine ID.
// For VPro accounts, best-effort revokes the server refresh token without failing local sign-out if offline.
func (m *Manager) SignOut(ctx context.Context) (SessionSummary, error) {
	if m == nil {
		return SessionSummary{}, errors.New("auth manager is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return SessionSummary{}, err
	}

	m.mu.Lock()
	existing, err := m.loadStoredSessionLocked()
	if err != nil {
		m.mu.Unlock()
		return SessionSummary{}, err
	}
	idp := existing.IdentityProvider
	refreshToken := strings.TrimSpace(existing.RefreshToken)
	configuredURL := m.ResolveAuthServerURL()
	shouldServerLogout := idp == IdentityProviderVProAccount &&
		refreshToken != "" &&
		configuredURL != "" &&
		(strings.TrimSpace(existing.AuthServerURL) == "" || authServerURLMatches(existing.AuthServerURL, configuredURL))
	cleared := StoredSession{
		Version:   authSessionVersion,
		MachineID: existing.MachineID,
	}
	if err := m.persistStoredSessionLocked(cleared); err != nil {
		m.mu.Unlock()
		return SessionSummary{}, err
	}
	m.sessionGen++
	m.offlineMode = false
	m.lastOfflineErrAt = time.Time{}
	summary := m.buildSummaryLocked(cleared, false)
	m.mu.Unlock()

	if shouldServerLogout {
		m.bestEffortLogoutVProAccount(ctx, configuredURL, refreshToken)
	}
	return summary, nil
}

// BeginOIDCSignIn executes an RFC 7636 Authorization Code + PKCE sign-in flow against
// the configured BC Gov CSS (or override) OIDC issuer using a 127.0.0.1:0 loopback listener.
func (m *Manager) BeginOIDCSignIn(ctx context.Context, providerHint string) (SignInResult, error) {
	if m == nil {
		return SignInResult{}, errors.New("auth manager is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return SignInResult{}, err
	}

	cfg := m.ResolveOIDCConfig()
	if cfg.ClientID == "" {
		return SignInResult{}, ErrOIDCNotConfigured
	}
	if err := requireHTTPSOrLoopback(cfg.Issuer); err != nil {
		return SignInResult{}, err
	}

	hint := strings.TrimSpace(providerHint)
	if hint != "" && !idpHintPattern.MatchString(hint) {
		return SignInResult{}, errors.New("invalid identity provider hint")
	}

	// Ensure bounded wait even if caller passed a context without a deadline.
	flowCtx := ctx
	var cancel context.CancelFunc
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		flowCtx, cancel = context.WithTimeout(ctx, defaultOIDCSignInTimeout)
		defer cancel()
	}

	doc, err := m.fetchDiscovery(flowCtx, cfg.Issuer)
	if err != nil {
		return SignInResult{}, err
	}

	verifier, challenge, err := generatePKCEPair()
	if err != nil {
		return SignInResult{}, fmt.Errorf("generate PKCE challenge: %w", err)
	}
	state, err := randomURLToken(32)
	if err != nil {
		return SignInResult{}, fmt.Errorf("generate OIDC state: %w", err)
	}
	nonce, err := randomURLToken(32)
	if err != nil {
		return SignInResult{}, fmt.Errorf("generate OIDC nonce: %w", err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return SignInResult{}, fmt.Errorf("start loopback OIDC callback listener: %w", err)
	}
	defer ln.Close()

	redirectURI := fmt.Sprintf("http://%s/callback", ln.Addr().String())
	authURL, err := buildAuthorizationURL(doc.AuthorizationEndpoint, cfg, redirectURI, state, nonce, challenge, hint)
	if err != nil {
		return SignInResult{}, err
	}

	type callbackOutcome struct {
		code string
		err  error
	}
	outcomeCh := make(chan callbackOutcome, 1)
	var deliverOnce sync.Once
	deliver := func(res callbackOutcome) {
		deliverOnce.Do(func() {
			outcomeCh <- res
		})
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		q := r.URL.Query()
		gotState := q.Get("state")
		if subtle.ConstantTimeCompare([]byte(gotState), []byte(state)) != 1 {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(renderCallbackHTML(false, "Sign-in could not be verified (state mismatch). Please try again from VPro.")))
			deliver(callbackOutcome{err: errors.New("OIDC callback state mismatch")})
			return
		}
		if errCode := strings.TrimSpace(q.Get("error")); errCode != "" {
			errDesc := strings.TrimSpace(q.Get("error_description"))
			msg := "Sign-in was cancelled or denied by the identity provider."
			if errDesc != "" {
				msg = fmt.Sprintf("Sign-in failed (%s): %s", errCode, errDesc)
			}
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(renderCallbackHTML(false, msg)))
			deliver(callbackOutcome{err: wrapRedactedAuthError("OIDC provider error", fmt.Errorf("%s: %s", errCode, errDesc))})
			return
		}
		code := strings.TrimSpace(q.Get("code"))
		if code == "" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(renderCallbackHTML(false, "No authorization code was returned. Please try again from VPro.")))
			deliver(callbackOutcome{err: errors.New("OIDC callback missing authorization code")})
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(renderCallbackHTML(true, "Sign-in complete. You can close this browser tab and return to VPro.")))
		deliver(callbackOutcome{code: code})
	})

	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		_ = srv.Serve(ln)
	}()
	defer func() {
		shutCtx, shutCancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer shutCancel()
		_ = srv.Shutdown(shutCtx)
	}()

	result := SignInResult{AuthURL: authURL}
	if m.openBrowser != nil {
		if openErr := m.openBrowser(authURL); openErr != nil {
			result.BrowserOpened = false
			result.Warning = "Could not open browser automatically; open the sign-in URL manually."
		} else {
			result.BrowserOpened = true
		}
	}

	var code string
	select {
	case out := <-outcomeCh:
		if out.err != nil {
			return result, out.err
		}
		code = out.code
	case <-flowCtx.Done():
		return result, fmt.Errorf("OIDC sign-in did not complete: %w", flowCtx.Err())
	}

	tokResp, err := m.exchangeAuthorizationCode(flowCtx, doc.TokenEndpoint, cfg, redirectURI, code, verifier)
	if err != nil {
		return result, err
	}

	verified, err := m.verifyAndExtractIdentity(flowCtx, doc, cfg, tokResp, nonce)
	if err != nil {
		return result, err
	}

	m.mu.Lock()
	existing, loadErr := m.loadStoredSessionLocked()
	if loadErr != nil {
		m.mu.Unlock()
		return result, loadErr
	}
	nowTime := m.now()
	nowStr := nowTime.Format(time.RFC3339)
	verified.Version = authSessionVersion
	verified.MachineID = existing.MachineID
	verified.SignedIn = true
	verified.SignedInAt = nowStr
	verified.VerifiedAt = nowStr
	verified.LastRefreshAt = nowStr
	if tokResp.ExpiresIn > 0 {
		verified.TokenExpiresAt = nowTime.Add(time.Duration(tokResp.ExpiresIn) * time.Second).Format(time.RFC3339)
	}
	verified.AccessToken = tokResp.AccessToken
	verified.RefreshToken = tokResp.RefreshToken
	verified.IDToken = tokResp.IDToken

	if err := m.persistStoredSessionLocked(verified); err != nil {
		m.mu.Unlock()
		return result, err
	}
	m.sessionGen++
	m.offlineMode = false
	summary := m.buildSummaryLocked(verified, false)
	m.mu.Unlock()

	result.Completed = true
	result.Session = summary
	return result, nil
}

func (m *Manager) trySilentRefresh(ctx context.Context, cfg OIDCConfig) error {
	m.mu.Lock()
	sess := m.session
	m.mu.Unlock()

	if strings.TrimSpace(sess.RefreshToken) == "" {
		return errors.New("no refresh token available")
	}
	issuer := sess.Issuer
	if issuer == "" {
		issuer = cfg.Issuer
	}
	if err := requireHTTPSOrLoopback(issuer); err != nil {
		return err
	}
	doc, err := m.fetchDiscovery(ctx, issuer)
	if err != nil {
		return err
	}

	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("client_id", cfg.ClientID)
	form.Set("refresh_token", sess.RefreshToken)

	tokResp, oauthErrCode, err := m.postTokenForm(ctx, doc.TokenEndpoint, form, sess.RefreshToken)
	if err != nil {
		if strings.EqualFold(oauthErrCode, "invalid_grant") {
			return ErrTokenRevoked
		}
		return err
	}

	m.mu.Lock()
	updated := m.session
	m.mu.Unlock()

	nowTime := m.now()
	nowStr := nowTime.Format(time.RFC3339)

	if strings.TrimSpace(tokResp.IDToken) != "" {
		verified, vErr := m.verifyAndExtractIdentity(ctx, doc, cfg, tokResp, "")
		if vErr != nil {
			return vErr
		}
		// Ensure subject matches the original authenticated user on refresh.
		if updated.Subject != "" && verified.Subject != updated.Subject {
			return errors.New("refreshed ID token subject mismatch")
		}
		updated.UserID = verified.UserID
		updated.DisplayName = verified.DisplayName
		updated.Email = verified.Email
		updated.Role = verified.Role
		updated.RawRoles = verified.RawRoles
		updated.IdentityProvider = verified.IdentityProvider
		updated.VerifiedAt = nowStr
		updated.IDToken = tokResp.IDToken
	} else {
		updated.VerifiedAt = nowStr
	}

	if tokResp.AccessToken != "" {
		updated.AccessToken = tokResp.AccessToken
	}
	if tokResp.RefreshToken != "" {
		updated.RefreshToken = tokResp.RefreshToken
	}
	if tokResp.ExpiresIn > 0 {
		updated.TokenExpiresAt = nowTime.Add(time.Duration(tokResp.ExpiresIn) * time.Second).Format(time.RFC3339)
	}
	updated.LastRefreshAt = nowStr

	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.persistStoredSessionLocked(updated); err != nil {
		return err
	}
	m.sessionGen++
	m.offlineMode = false
	return nil
}

type oidcDiscoveryDoc struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	JWKSURI               string `json:"jwks_uri"`
	EndSessionEndpoint    string `json:"end_session_endpoint"`
}

func (m *Manager) fetchDiscovery(ctx context.Context, issuer string) (oidcDiscoveryDoc, error) {
	cleanIssuer := strings.TrimRight(strings.TrimSpace(issuer), "/")
	if err := requireHTTPSOrLoopback(cleanIssuer); err != nil {
		return oidcDiscoveryDoc{}, err
	}
	m.mu.Lock()
	if cached, ok := m.discoveryCache[cleanIssuer]; ok {
		m.mu.Unlock()
		return cached, nil
	}
	m.mu.Unlock()

	wellKnown := cleanIssuer + "/.well-known/openid-configuration"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, wellKnown, nil)
	if err != nil {
		return oidcDiscoveryDoc{}, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := m.httpClient.Do(req)
	if err != nil {
		return oidcDiscoveryDoc{}, wrapRedactedAuthError("fetch OIDC discovery metadata", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return oidcDiscoveryDoc{}, fmt.Errorf("OIDC discovery returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxOIDCResponseBytes))
	if err != nil {
		return oidcDiscoveryDoc{}, fmt.Errorf("read OIDC discovery metadata: %w", err)
	}
	var doc oidcDiscoveryDoc
	if err := json.Unmarshal(body, &doc); err != nil {
		return oidcDiscoveryDoc{}, fmt.Errorf("parse OIDC discovery metadata: %w", err)
	}
	if strings.TrimRight(doc.Issuer, "/") != cleanIssuer {
		return oidcDiscoveryDoc{}, fmt.Errorf("OIDC discovery issuer mismatch: got %q, want %q", doc.Issuer, cleanIssuer)
	}
	for _, ep := range []struct {
		name string
		val  string
	}{
		{"authorization_endpoint", doc.AuthorizationEndpoint},
		{"token_endpoint", doc.TokenEndpoint},
		{"jwks_uri", doc.JWKSURI},
	} {
		if strings.TrimSpace(ep.val) == "" {
			return oidcDiscoveryDoc{}, fmt.Errorf("OIDC discovery missing %s", ep.name)
		}
		if err := requireHTTPSOrLoopback(ep.val); err != nil {
			return oidcDiscoveryDoc{}, fmt.Errorf("OIDC discovery %s: %w", ep.name, err)
		}
	}

	m.mu.Lock()
	m.discoveryCache[cleanIssuer] = doc
	m.mu.Unlock()
	return doc, nil
}

type oidcTokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	Error        string `json:"error"`
	ErrorDesc    string `json:"error_description"`
}

func (m *Manager) exchangeAuthorizationCode(ctx context.Context, tokenEndpoint string, cfg OIDCConfig, redirectURI, code, verifier string) (oidcTokenResponse, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("client_id", cfg.ClientID)
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
	form.Set("code_verifier", verifier)
	resp, _, err := m.postTokenForm(ctx, tokenEndpoint, form, code, verifier)
	return resp, err
}

func (m *Manager) postTokenForm(ctx context.Context, tokenEndpoint string, form url.Values, extraSecrets ...string) (oidcTokenResponse, string, error) {
	if err := requireHTTPSOrLoopback(tokenEndpoint); err != nil {
		return oidcTokenResponse{}, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return oidcTokenResponse{}, "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := m.httpClient.Do(req)
	if err != nil {
		return oidcTokenResponse{}, "", wrapRedactedAuthError("OIDC token request failed", err, extraSecrets...)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxOIDCResponseBytes))
	if err != nil {
		return oidcTokenResponse{}, "", fmt.Errorf("read OIDC token response: %w", err)
	}
	var tok oidcTokenResponse
	_ = json.Unmarshal(body, &tok)
	allSecrets := append([]string(nil), extraSecrets...)
	if tok.AccessToken != "" {
		allSecrets = append(allSecrets, tok.AccessToken)
	}
	if tok.RefreshToken != "" {
		allSecrets = append(allSecrets, tok.RefreshToken)
	}
	if tok.IDToken != "" {
		allSecrets = append(allSecrets, tok.IDToken)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		code := strings.TrimSpace(tok.Error)
		desc := RedactAuthSecrets(strings.TrimSpace(tok.ErrorDesc), allSecrets...)
		if code != "" {
			return oidcTokenResponse{}, code, fmt.Errorf("OIDC token endpoint rejected request (%s): %s", code, desc)
		}
		return oidcTokenResponse{}, "", fmt.Errorf("OIDC token endpoint returned HTTP %d", resp.StatusCode)
	}
	if strings.TrimSpace(tok.IDToken) == "" && strings.TrimSpace(tok.AccessToken) == "" {
		return oidcTokenResponse{}, "", errors.New("OIDC token response did not contain tokens")
	}
	return tok, "", nil
}
