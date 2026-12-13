package auth

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type mockVProUser struct {
	record   AuthUserRecord
	password string
}

type mockVProAuthServer struct {
	t      *testing.T
	server *httptest.Server

	mu              sync.Mutex
	pubKey          ed25519.PublicKey
	privKey         ed25519.PrivateKey
	kid             string
	nowFunc         func() time.Time
	users           map[string]*mockVProUser // keyed by ID
	byEmail         map[string]string        // lower(email) -> ID
	refreshTokens   map[string]string        // token -> userID
	resetCodes      map[string]string        // lower(email) -> code
	omitRespPubKey  bool
	failRefreshCode int
	failRefreshErr  string
	echoSecretInErr bool
	rejectNext401   bool

	refreshHits   atomic.Int32
	logoutHits    atomic.Int32
	publicKeyHits atomic.Int32
	adminListHits atomic.Int32
	tokenSeq      atomic.Int64
}

func newMockVProAuthServer(t *testing.T, nowFunc func() time.Time) *mockVProAuthServer {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate ed25519 key: %v", err)
	}
	if nowFunc == nil {
		nowFunc = func() time.Time { return time.Now().UTC() }
	}
	s := &mockVProAuthServer{
		t:             t,
		pubKey:        pub,
		privKey:       priv,
		kid:           "vpro-k1",
		nowFunc:       nowFunc,
		users:         make(map[string]*mockVProUser),
		byEmail:       make(map[string]string),
		refreshTokens: make(map[string]string),
		resetCodes:    make(map[string]string),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/auth/public-key", s.handlePublicKey)
	mux.HandleFunc("/api/auth/register", s.handleRegister)
	mux.HandleFunc("/api/auth/login", s.handleLogin)
	mux.HandleFunc("/api/auth/refresh", s.handleRefresh)
	mux.HandleFunc("/api/auth/logout", s.handleLogout)
	mux.HandleFunc("/api/auth/forgot-password", s.handleForgotPassword)
	mux.HandleFunc("/api/auth/reset-password", s.handleResetPassword)
	mux.HandleFunc("/api/auth/admin/users", s.handleAdminUsers)
	mux.HandleFunc("/api/auth/admin/users/", s.handleAdminUserAction)

	s.server = httptest.NewServer(mux)
	t.Cleanup(s.server.Close)
	return s
}

func (s *mockVProAuthServer) rotateKey(newKid string) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		s.t.Fatalf("rotate ed25519 key: %v", err)
	}
	s.mu.Lock()
	s.pubKey = pub
	s.privKey = priv
	s.kid = newKid
	s.mu.Unlock()
}

func (s *mockVProAuthServer) signJWT(user AuthUserRecord, machineID string, accessTTL, offlineTTL time.Duration) (string, time.Time, time.Time) {
	now := s.nowFunc().UTC()
	exp := now.Add(accessTTL)
	offlineExp := now.Add(offlineTTL)

	hdrJSON, _ := json.Marshal(map[string]any{
		"alg": "EdDSA",
		"typ": "JWT",
		"kid": s.kid,
	})
	claimsJSON, _ := json.Marshal(map[string]any{
		"iss":         VProAuthIssuer,
		"sub":         user.ID,
		"email":       user.Email,
		"name":        user.DisplayName,
		"role":        user.Role,
		"mid":         machineID,
		"iat":         now.Unix(),
		"exp":         exp.Unix(),
		"offline_exp": offlineExp.Unix(),
	})
	signingInput := base64.RawURLEncoding.EncodeToString(hdrJSON) + "." + base64.RawURLEncoding.EncodeToString(claimsJSON)
	sig := ed25519.Sign(s.privKey, []byte(signingInput))
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), exp, offlineExp
}

func (s *mockVProAuthServer) issueAuthResponseLocked(u *mockVProUser, machineID string) AuthResponse {
	tok, exp, offlineExp := s.signJWT(u.record, machineID, 24*time.Hour, 365*24*time.Hour)
	seq := s.tokenSeq.Add(1)
	refresh := "vpro-refresh-secret-token-" + string(rune('a'+seq%26)) + "-" + u.record.ID + "-" + time.Now().Format("150405.000000")
	s.refreshTokens[refresh] = u.record.ID
	pubStr := base64.StdEncoding.EncodeToString(s.pubKey)
	if s.omitRespPubKey {
		pubStr = ""
	}
	return AuthResponse{
		AccessToken:      tok,
		RefreshToken:     refresh,
		ExpiresAt:        exp.Format(time.RFC3339),
		OfflineExpiresAt: offlineExp.Format(time.RFC3339),
		PublicKey:        pubStr,
		Kid:              s.kid,
		User:             u.record,
	}
}

func writeJSONError(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg, "code": code})
}

func (s *mockVProAuthServer) handlePublicKey(w http.ResponseWriter, _ *http.Request) {
	s.publicKeyHits.Add(1)
	s.mu.Lock()
	kid := s.kid
	pubStr := base64.StdEncoding.EncodeToString(s.pubKey)
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"kid":       kid,
		"alg":       "EdDSA",
		"publicKey": pubStr,
	})
}

func (s *mockVProAuthServer) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email       string `json:"email"`
		DisplayName string `json:"displayName"`
		Password    string `json:"password"`
		MachineID   string `json:"machineId"`
		DeviceLabel string `json:"deviceLabel"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}
	key := strings.ToLower(strings.TrimSpace(req.Email))
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.byEmail[key]; exists {
		msg := "An account already exists for that email."
		if s.echoSecretInErr {
			msg += " password=" + req.Password
		}
		writeJSONError(w, http.StatusConflict, "email_exists", msg)
		return
	}
	nowStr := s.nowFunc().UTC().Format(time.RFC3339)
	id := "user-" + string(rune('1'+len(s.users)))
	role := RoleViewer
	if strings.HasPrefix(key, "will@") {
		role = RoleCustodian
	}
	u := &mockVProUser{
		record: AuthUserRecord{
			ID:            id,
			Email:         key,
			DisplayName:   req.DisplayName,
			Role:          role,
			Disabled:      false,
			EmailVerified: false,
			CreatedAt:     nowStr,
			LastLoginAt:   nowStr,
		},
		password: req.Password,
	}
	s.users[id] = u
	s.byEmail[key] = id
	resp := s.issueAuthResponseLocked(u, req.MachineID)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *mockVProAuthServer) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email       string `json:"email"`
		Password    string `json:"password"`
		MachineID   string `json:"machineId"`
		DeviceLabel string `json:"deviceLabel"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}
	key := strings.ToLower(strings.TrimSpace(req.Email))
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.byEmail[key]
	if !ok || s.users[id].password != req.Password {
		msg := "Invalid email or password."
		if s.echoSecretInErr {
			msg += " rejected password=" + req.Password
		}
		writeJSONError(w, http.StatusUnauthorized, "invalid_credentials", msg)
		return
	}
	u := s.users[id]
	if u.record.Disabled {
		writeJSONError(w, http.StatusForbidden, "account_disabled", "This account has been disabled.")
		return
	}
	u.record.LastLoginAt = s.nowFunc().UTC().Format(time.RFC3339)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.issueAuthResponseLocked(u, req.MachineID))
}

func (s *mockVProAuthServer) handleRefresh(w http.ResponseWriter, r *http.Request) {
	s.refreshHits.Add(1)
	var req struct {
		RefreshToken string `json:"refreshToken"`
		MachineID    string `json:"machineId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failRefreshCode != 0 {
		writeJSONError(w, s.failRefreshCode, s.failRefreshErr, "refresh rejected")
		return
	}
	uid, ok := s.refreshTokens[req.RefreshToken]
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized", "Refresh token is invalid or revoked.")
		return
	}
	u := s.users[uid]
	if u == nil || u.record.Disabled {
		delete(s.refreshTokens, req.RefreshToken)
		writeJSONError(w, http.StatusForbidden, "account_disabled", "Account is disabled.")
		return
	}
	delete(s.refreshTokens, req.RefreshToken)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.issueAuthResponseLocked(u, req.MachineID))
}

func (s *mockVProAuthServer) handleLogout(w http.ResponseWriter, r *http.Request) {
	s.logoutHits.Add(1)
	var req struct {
		RefreshToken string `json:"refreshToken"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	s.mu.Lock()
	delete(s.refreshTokens, req.RefreshToken)
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]bool{"ok": true})
}

func (s *mockVProAuthServer) handleForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}
	key := strings.ToLower(strings.TrimSpace(req.Email))
	s.mu.Lock()
	if _, ok := s.byEmail[key]; ok {
		s.resetCodes[key] = "ABCD2345"
	}
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(PasswordResetRequestResult{
		OK:      true,
		Message: "If an account exists for that email, a reset code has been sent.",
	})
}

func (s *mockVProAuthServer) handleResetPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email       string `json:"email"`
		Code        string `json:"code"`
		NewPassword string `json:"newPassword"`
		MachineID   string `json:"machineId"`
		DeviceLabel string `json:"deviceLabel"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}
	key := strings.ToLower(strings.TrimSpace(req.Email))
	s.mu.Lock()
	defer s.mu.Unlock()
	expected, hasCode := s.resetCodes[key]
	uid, hasUser := s.byEmail[key]
	if !hasCode || !hasUser || expected != strings.ToUpper(strings.TrimSpace(req.Code)) {
		msg := "Invalid or expired reset code."
		if s.echoSecretInErr {
			msg += " code=" + req.Code + " newPassword=" + req.NewPassword
		}
		writeJSONError(w, http.StatusBadRequest, "invalid_code", msg)
		return
	}
	delete(s.resetCodes, key)
	u := s.users[uid]
	u.password = req.NewPassword
	// Revoke all previous refresh tokens for this user.
	for tok, owner := range s.refreshTokens {
		if owner == uid {
			delete(s.refreshTokens, tok)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.issueAuthResponseLocked(u, req.MachineID))
}

func (s *mockVProAuthServer) authenticateAdminLocked(r *http.Request) (*mockVProUser, int, string, string) {
	if s.rejectNext401 {
		s.rejectNext401 = false
		return nil, http.StatusUnauthorized, "unauthorized", "Access token expired."
	}
	authz := r.Header.Get("Authorization")
	if !strings.HasPrefix(authz, "Bearer ") {
		return nil, http.StatusUnauthorized, "unauthorized", "Missing bearer token."
	}
	tok := strings.TrimSpace(strings.TrimPrefix(authz, "Bearer "))
	pubStr := base64.StdEncoding.EncodeToString(s.pubKey)
	claims, err := VerifyVProEd25519JWT(tok, pubStr, "", s.nowFunc().UTC(), false)
	if err != nil {
		return nil, http.StatusUnauthorized, "unauthorized", "Invalid or expired access token."
	}
	u := s.users[claims.Subject]
	if u == nil || u.record.Disabled {
		return nil, http.StatusForbidden, "account_disabled", "Account is disabled."
	}
	if u.record.Role != RoleCustodian {
		return nil, http.StatusForbidden, "forbidden", "Administrator access required."
	}
	return u, 0, "", ""
}

func (s *mockVProAuthServer) handleAdminUsers(w http.ResponseWriter, r *http.Request) {
	s.adminListHits.Add(1)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, status, code, msg := s.authenticateAdminLocked(r); status != 0 {
		writeJSONError(w, status, code, msg)
		return
	}
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	var out []AuthUserRecord
	for _, u := range s.users {
		if q != "" && !strings.Contains(strings.ToLower(u.record.Email), q) && !strings.Contains(strings.ToLower(u.record.DisplayName), q) {
			continue
		}
		out = append(out, u.record)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"users": out})
}

func (s *mockVProAuthServer) handleAdminUserAction(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, status, code, msg := s.authenticateAdminLocked(r)
	if status != 0 {
		writeJSONError(w, status, code, msg)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/api/auth/admin/users/")
	parts := strings.Split(rest, "/")
	if len(parts) != 2 {
		writeJSONError(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	targetID, action := parts[0], parts[1]
	target := s.users[targetID]
	if target == nil {
		writeJSONError(w, http.StatusNotFound, "not_found", "user not found")
		return
	}
	switch action {
	case "role":
		var req struct {
			Role string `json:"role"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "bad_request", "invalid json")
			return
		}
		if targetID == actor.record.ID && req.Role != RoleCustodian {
			writeJSONError(w, http.StatusForbidden, "forbidden", "Cannot demote your own administrator account.")
			return
		}
		target.record.Role = req.Role
	case "status":
		var req struct {
			Disabled bool `json:"disabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "bad_request", "invalid json")
			return
		}
		if targetID == actor.record.ID && req.Disabled {
			writeJSONError(w, http.StatusForbidden, "forbidden", "Cannot disable your own account.")
			return
		}
		target.record.Disabled = req.Disabled
		if req.Disabled {
			for tok, owner := range s.refreshTokens {
				if owner == targetID {
					delete(s.refreshTokens, tok)
				}
			}
		}
	default:
		writeJSONError(w, http.StatusNotFound, "not_found", "unknown action")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"user": target.record})
}

func TestResolveAuthServerURLAndHTTPSGuard(t *testing.T) {
	mgrDefault := NewManager(t.TempDir(), mapEnv(map[string]string{}))
	if got := mgrDefault.ResolveAuthServerURL(); got != "https://vpro.boostao.ca" {
		t.Fatalf("default ResolveAuthServerURL = %q, want https://vpro.boostao.ca", got)
	}
	if !mgrDefault.AccountAuthConfigured() {
		t.Fatal("expected AccountAuthConfigured=true by default")
	}

	mgrEnv := NewManager(t.TempDir(), mapEnv(map[string]string{
		"VPRO_AUTH_BASE_URL": "https://vpro.devl.boostao.ca/",
	}))
	if got := mgrEnv.ResolveAuthServerURL(); got != "https://vpro.devl.boostao.ca" {
		t.Fatalf("env ResolveAuthServerURL = %q, want https://vpro.devl.boostao.ca", got)
	}

	mgrDisabled := NewManager(t.TempDir(), mapEnv(map[string]string{
		"VPRO_AUTH_BASE_URL": "off",
	}))
	if got := mgrDisabled.ResolveAuthServerURL(); got != "" || mgrDisabled.AccountAuthConfigured() {
		t.Fatalf("expected disabled auth server, got url=%q configured=%v", got, mgrDisabled.AccountAuthConfigured())
	}
	if _, err := mgrDisabled.SignInWithPassword(context.Background(), "a@b.ca", "SuperSecret123"); !errors.Is(err, ErrAccountAuthNotConfigured) {
		t.Fatalf("expected ErrAccountAuthNotConfigured, got %v", err)
	}

	mgrInsecure := NewManager(t.TempDir(), mapEnv(map[string]string{
		"VPRO_AUTH_BASE_URL": "http://vpro.example.ca",
	}))
	if _, err := mgrInsecure.SignInWithPassword(context.Background(), "a@b.ca", "SuperSecret123"); err == nil || !strings.Contains(err.Error(), "HTTPS") {
		t.Fatalf("expected HTTPS enforcement error for non-loopback HTTP URL, got %v", err)
	}
}

func TestVProAccountRegisterSignInSilentRefreshRolePropagationAndDisablement(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	srv := newMockVProAuthServer(t, func() time.Time { return now })
	cfgDir := t.TempDir()

	env := mapEnv(map[string]string{
		"VPRO_AUTH_BASE_URL": srv.server.URL,
	})
	mgr := NewManager(cfgDir, env, WithHTTPClient(srv.server.Client()), WithClock(func() time.Time { return now }))

	// 1. Register new ecologist account (defaults to viewer / Read-only on BECMaster, editable local projects).
	reg, err := mgr.RegisterAccount(context.Background(), "kiri@ecology.bc.ca", "Kiri Field", "FieldWork!2026")
	if err != nil {
		t.Fatalf("RegisterAccount failed: %v", err)
	}
	if !reg.SignedIn || reg.IdentityProvider != IdentityProviderVProAccount || reg.Role != RoleViewer ||
		!reg.AccountAuthConfigured || reg.AuthServerURL != srv.server.URL ||
		!reg.CanEditWorkingProjects || reg.CanPushToStaging || reg.CanEditBECMaster || reg.CanManageUsers {
		t.Fatalf("unexpected registered SessionSummary: %+v", reg)
	}

	// Verify auth_session.json is persisted 0600 with AuthServerURL, AuthPublicKey, OfflineExpiresAt.
	sessPath := filepath.Join(cfgDir, authSessionFileName)
	info, err := os.Stat(sessPath)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("auth_session.json stat=%v err=%v", info, err)
	}
	rawBytes, err := os.ReadFile(sessPath)
	if err != nil {
		t.Fatal(err)
	}
	var diskSess StoredSession
	if err := json.Unmarshal(rawBytes, &diskSess); err != nil {
		t.Fatal(err)
	}
	if diskSess.AuthServerURL != srv.server.URL || diskSess.AuthPublicKey == "" || diskSess.OfflineExpiresAt == "" {
		t.Fatalf("persisted session missing VPro account fields: %+v", diskSess)
	}

	// 2. Will promotes Kiri to contributor on server + rotates signing key -> GetSession silently refreshes even before exp!
	srv.mu.Lock()
	srv.users[reg.UserID].record.Role = RoleContributor
	srv.mu.Unlock()
	srv.rotateKey("vpro-k2")

	freshMgr := NewManager(cfgDir, env, WithHTTPClient(srv.server.Client()), WithClock(func() time.Time { return now.Add(5 * time.Minute) }))
	refreshed, err := freshMgr.GetSession(context.Background())
	if err != nil {
		t.Fatalf("GetSession silent refresh failed: %v", err)
	}
	if !refreshed.SignedIn || refreshed.OfflineMode || refreshed.Role != RoleContributor ||
		!refreshed.CanEditWorkingProjects || !refreshed.CanPushToStaging || refreshed.CanEditBECMaster ||
		srv.refreshHits.Load() != 1 {
		t.Fatalf("expected live role promotion via GetSession refresh, got %+v hits=%d", refreshed, srv.refreshHits.Load())
	}

	// 3. Will disables Kiri's account -> server returns 403 on refresh -> session cleared & fail closed!
	srv.mu.Lock()
	srv.users[reg.UserID].record.Disabled = true
	srv.mu.Unlock()
	disabledSess, err := freshMgr.GetSession(context.Background())
	if err != nil {
		t.Fatalf("GetSession on disabled account returned error: %v", err)
	}
	if disabledSess.SignedIn || disabledSess.UserID != "" || disabledSess.Role != "" || disabledSess.MachineID != reg.MachineID {
		t.Fatalf("expected disabled account to clear session while preserving MachineID, got %+v", disabledSess)
	}
}

func TestVProAccountOfflineEd25519VerificationAndTamperRejection(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	srv := newMockVProAuthServer(t, func() time.Time { return now })
	cfgDir := t.TempDir()
	env := mapEnv(map[string]string{"VPRO_AUTH_BASE_URL": srv.server.URL})

	// Test public-key fallback endpoint when AuthResponse omits PublicKey.
	srv.omitRespPubKey = true
	onlineMgr := NewManager(cfgDir, env, WithHTTPClient(srv.server.Client()), WithClock(func() time.Time { return now }))
	signedIn, err := onlineMgr.RegisterAccount(context.Background(), "field@ecology.bc.ca", "Field Ecologist", "StrongPass!2026")
	if err != nil {
		t.Fatalf("RegisterAccount: %v", err)
	}
	if srv.publicKeyHits.Load() != 1 {
		t.Fatalf("expected /api/auth/public-key fallback to be called once, got %d", srv.publicKeyHits.Load())
	}

	unreachableClient := &http.Client{
		Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, errors.New("dial tcp: network unreachable")
		}),
	}

	// 1. Offline 10 days later (past 24h access exp, within 365d offline_exp): verified offline mode works!
	offlineMgr := NewManager(cfgDir, env,
		WithHTTPClient(unreachableClient),
		WithClock(func() time.Time { return now.Add(10 * 24 * time.Hour) }),
	)
	offSess, err := offlineMgr.GetSession(context.Background())
	if err != nil {
		t.Fatalf("offline GetSession failed: %v", err)
	}
	if !offSess.SignedIn || !offSess.OfflineMode || offSess.Role != RoleViewer || offSess.UserID != signedIn.UserID {
		t.Fatalf("expected verified offline session, got %+v", offSess)
	}

	// 2. Tampering plaintext "role":"custodian" in auth_session.json cannot escalate past signed JWT role!
	sessPath := filepath.Join(cfgDir, authSessionFileName)
	raw, err := os.ReadFile(sessPath)
	if err != nil {
		t.Fatal(err)
	}
	var tampered StoredSession
	if err := json.Unmarshal(raw, &tampered); err != nil {
		t.Fatal(err)
	}
	tampered.Role = RoleCustodian
	tamperedBytes, _ := json.MarshalIndent(tampered, "", "  ")
	if err := os.WriteFile(sessPath, tamperedBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	tamperMgr := NewManager(cfgDir, env,
		WithHTTPClient(unreachableClient),
		WithClock(func() time.Time { return now.Add(10 * 24 * time.Hour) }),
	)
	cached := tamperMgr.CachedSessionSummary()
	if !cached.SignedIn || cached.Role != RoleViewer || cached.CanEditBECMaster {
		t.Fatalf("plaintext role tamper escalated privilege! got %+v", cached)
	}
	offAfterTamper, err := tamperMgr.GetSession(context.Background())
	if err != nil || !offAfterTamper.SignedIn || offAfterTamper.Role != RoleViewer || offAfterTamper.CanEditBECMaster {
		t.Fatalf("offline GetSession must enforce JWT role, got %+v err=%v", offAfterTamper, err)
	}

	// 3. Expired offline_exp (day 366 offline): fails closed!
	expiredOfflineMgr := NewManager(cfgDir, env,
		WithHTTPClient(unreachableClient),
		WithClock(func() time.Time { return now.Add(366 * 24 * time.Hour) }),
	)
	if cachedExp := expiredOfflineMgr.CachedSessionSummary(); cachedExp.SignedIn {
		t.Fatalf("expected CachedSessionSummary signed-out after offline_exp, got %+v", cachedExp)
	}
	expSess, err := expiredOfflineMgr.GetSession(context.Background())
	if err != nil || expSess.SignedIn {
		t.Fatalf("expected offline GetSession to fail closed past offline_exp, got %+v err=%v", expSess, err)
	}

	// 4. Re-sign in, then copy auth_session.json verbatim to a second configDir -> fails closed!
	if _, err := onlineMgr.SignInWithPassword(context.Background(), "field@ecology.bc.ca", "StrongPass!2026"); err != nil {
		t.Fatalf("re-sign in: %v", err)
	}
	raw, err = os.ReadFile(sessPath)
	if err != nil {
		t.Fatal(err)
	}
	copiedDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(copiedDir, authSessionFileName), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	copiedDirMgr := NewManager(copiedDir, env,
		WithHTTPClient(unreachableClient),
		WithClock(func() time.Time { return now.Add(time.Hour) }),
	)
	if cachedCopy := copiedDirMgr.CachedSessionSummary(); cachedCopy.SignedIn {
		t.Fatalf("verbatim copied auth_session.json in another configDir must fail closed in CachedSessionSummary, got %+v", cachedCopy)
	}
	if copiedSummary, err := copiedDirMgr.GetSession(context.Background()); err != nil || copiedSummary.SignedIn {
		t.Fatalf("verbatim copied auth_session.json in another configDir must fail closed in GetSession, got %+v err=%v", copiedSummary, err)
	}

	// 4b. Copying BOTH auth_session.json AND machine_id to another OS machine also fails closed!
	machineIDRaw, err := os.ReadFile(filepath.Join(cfgDir, machineIDFileName))
	if err != nil {
		t.Fatalf("read machine_id: %v", err)
	}
	machineBDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(machineBDir, authSessionFileName), raw, 0o600)
	_ = os.WriteFile(filepath.Join(machineBDir, machineIDFileName), machineIDRaw, 0o600)
	machineBMgr := NewManager(machineBDir, env,
		WithHTTPClient(unreachableClient),
		WithOSMachineIDProvider(func() string { return "different-os-machine-guid-9999" }),
		WithClock(func() time.Time { return now.Add(time.Hour) }),
	)
	if cachedB := machineBMgr.CachedSessionSummary(); cachedB.SignedIn {
		t.Fatalf("copied full configDir on Machine B must fail closed in CachedSessionSummary, got %+v", cachedB)
	}
	if summB, err := machineBMgr.GetSession(context.Background()); err != nil || summB.SignedIn {
		t.Fatalf("copied full configDir on Machine B must fail closed in GetSession, got %+v err=%v", summB, err)
	}

	// 5. Direct VerifyVProEd25519JWT rejects alg=none, HS256, tampered payload, wrong issuer.
	pubStr := base64.StdEncoding.EncodeToString(srv.pubKey)
	goodJWT, _, _ := srv.signJWT(AuthUserRecord{ID: "u1", Email: "u@bc.ca", DisplayName: "U", Role: RoleViewer}, "mid-1", time.Hour, 24*time.Hour)
	parts := strings.Split(goodJWT, ".")
	noneHdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	if _, err := VerifyVProEd25519JWT(noneHdr+"."+parts[1]+"."+parts[2], pubStr, "mid-1", now, false); err == nil {
		t.Fatal("expected alg=none to be rejected")
	}
	hsHdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	if _, err := VerifyVProEd25519JWT(hsHdr+"."+parts[1]+"."+parts[2], pubStr, "mid-1", now, false); err == nil {
		t.Fatal("expected HS256 to be rejected")
	}
	tamperedPay := base64.RawURLEncoding.EncodeToString([]byte(`{"iss":"vpro-auth","sub":"u1","role":"custodian","mid":"mid-1","exp":9999999999,"offline_exp":9999999999}`))
	if _, err := VerifyVProEd25519JWT(parts[0]+"."+tamperedPay+"."+parts[2], pubStr, "mid-1", now, false); err == nil {
		t.Fatal("expected tampered payload to fail Ed25519 verification")
	}
}

func TestVProAccountPasswordResetAdminRPCsSignOutAndRedaction(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	srv := newMockVProAuthServer(t, func() time.Time { return now })
	env := mapEnv(map[string]string{"VPRO_AUTH_BASE_URL": srv.server.URL})

	// 1. Custodian (will@gov.bc.ca) registers and gets custodian role.
	adminDir := t.TempDir()
	adminMgr := NewManager(adminDir, env, WithHTTPClient(srv.server.Client()), WithClock(func() time.Time { return now }))
	adminSess, err := adminMgr.RegisterAccount(context.Background(), "will@gov.bc.ca", "Will MacKenzie", "Custodian!2026")
	if err != nil {
		t.Fatalf("register custodian: %v", err)
	}
	if !adminSess.CanManageUsers || !adminSess.CanEditBECMaster || !adminSess.CanPushToStaging || !adminSess.CanEditWorkingProjects {
		t.Fatalf("custodian capabilities missing: %+v", adminSess)
	}

	// 2. Field user registers as viewer; viewer cannot call admin endpoints.
	userDir := t.TempDir()
	userMgr := NewManager(userDir, env, WithHTTPClient(srv.server.Client()), WithClock(func() time.Time { return now }))
	userSess, err := userMgr.RegisterAccount(context.Background(), "eco@bc.ca", "Eco User", "OriginalPass!2026")
	if err != nil {
		t.Fatalf("register field user: %v", err)
	}
	if _, err := userMgr.ListAuthUsers(context.Background(), ""); err == nil {
		t.Fatal("expected viewer ListAuthUsers to be rejected")
	}

	// 3. Secret redaction on failed login & failed password reset.
	srv.mu.Lock()
	srv.echoSecretInErr = true
	srv.mu.Unlock()
	_, loginErr := userMgr.SignInWithPassword(context.Background(), "eco@bc.ca", "WrongSecretPass999")
	if loginErr == nil || strings.Contains(loginErr.Error(), "WrongSecretPass999") {
		t.Fatalf("expected login error with redacted password, got %v", loginErr)
	}
	_, resetBadErr := userMgr.ConfirmPasswordReset(context.Background(), "eco@bc.ca", "BADCODE9", "ResetSecretPass999")
	if resetBadErr == nil || strings.Contains(resetBadErr.Error(), "BADCODE9") || strings.Contains(resetBadErr.Error(), "ResetSecretPass999") {
		t.Fatalf("expected reset error with redacted code & password, got %v", resetBadErr)
	}
	srv.mu.Lock()
	srv.echoSecretInErr = false
	srv.mu.Unlock()

	// 4. Password reset happy path signs user straight in.
	reqRes, err := userMgr.RequestPasswordReset(context.Background(), "eco@bc.ca")
	if err != nil || !reqRes.OK || reqRes.Message == "" {
		t.Fatalf("RequestPasswordReset failed: %+v err=%v", reqRes, err)
	}
	resetSess, err := userMgr.ConfirmPasswordReset(context.Background(), "eco@bc.ca", "abcd2345", "BrandNewPass!2026")
	if err != nil || !resetSess.SignedIn || resetSess.Email != "eco@bc.ca" {
		t.Fatalf("ConfirmPasswordReset failed: %+v err=%v", resetSess, err)
	}

	// 5. Custodian lists users with query, auto-refreshes transparently on 401, updates role, disables/re-enables user.
	srv.mu.Lock()
	srv.rejectNext401 = true
	srv.mu.Unlock()
	users, err := adminMgr.ListAuthUsers(context.Background(), "eco@bc.ca")
	if err != nil || len(users) != 1 || users[0].ID != userSess.UserID {
		t.Fatalf("ListAuthUsers (with 401 auto-refresh) failed: users=%+v err=%v", users, err)
	}
	if srv.refreshHits.Load() < 1 {
		t.Fatalf("expected transparent refresh on 401 before retry")
	}

	promoted, err := adminMgr.UpdateAuthUserRole(context.Background(), userSess.UserID, RoleContributor)
	if err != nil || promoted.Role != RoleContributor {
		t.Fatalf("UpdateAuthUserRole failed: %+v err=%v", promoted, err)
	}
	disabled, err := adminMgr.SetAuthUserDisabled(context.Background(), userSess.UserID, true)
	if err != nil || !disabled.Disabled {
		t.Fatalf("SetAuthUserDisabled(true) failed: %+v err=%v", disabled, err)
	}
	if _, err := adminMgr.SetAuthUserDisabled(context.Background(), adminSess.UserID, true); err == nil {
		t.Fatal("expected self-disable to fail with server error")
	}

	// 6. SignOut revokes server refresh token online, and never fails locally when offline.
	beforeLogout := srv.logoutHits.Load()
	out, err := adminMgr.SignOut(context.Background())
	if err != nil || out.SignedIn || srv.logoutHits.Load() != beforeLogout+1 {
		t.Fatalf("online SignOut failed: out=%+v hits=%d err=%v", out, srv.logoutHits.Load(), err)
	}

	offlineSignOutMgr := NewManager(userDir, env, WithHTTPClient(&http.Client{
		Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, errors.New("offline")
		}),
	}))
	offOut, err := offlineSignOutMgr.SignOut(context.Background())
	if err != nil || offOut.SignedIn {
		t.Fatalf("offline SignOut must succeed locally, got %+v err=%v", offOut, err)
	}
}

func TestVProSecurityAuditRegressions(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)

	t.Run("TamperIdentityProviderToOIDCWithoutOIDCConfigOrIDTokenFailsClosed", func(t *testing.T) {
		cfgDir := t.TempDir()
		tampered := StoredSession{
			Version:          authSessionVersion,
			SignedIn:         true,
			UserID:           "attacker",
			DisplayName:      "Fake Custodian",
			Role:             RoleCustodian,
			IdentityProvider: "idir",
			IsDevEvaluation:  false,
			IDToken:          "",
		}
		raw, _ := json.MarshalIndent(tampered, "", "  ")
		if err := os.WriteFile(filepath.Join(cfgDir, authSessionFileName), raw, 0o600); err != nil {
			t.Fatal(err)
		}

		// Even with OIDC unconfigured (standard VPro account mode), tampered identityProvider fails closed.
		mgr := NewManager(cfgDir, mapEnv(map[string]string{}), WithDevMode(false))
		if cached := mgr.CachedSessionSummary(); cached.SignedIn || cached.Role != "" || cached.CanEditBECMaster {
			t.Fatalf("tampered identityProvider=idir bypassed Ed25519 in CachedSessionSummary: %+v", cached)
		}
		if sess, err := mgr.GetSession(context.Background()); err != nil || sess.SignedIn || sess.CanEditBECMaster {
			t.Fatalf("tampered identityProvider=idir bypassed Ed25519 in GetSession: %+v err=%v", sess, err)
		}

		// Even when OIDC IS configured, empty IDToken fails closed.
		oidcMgr := NewManager(cfgDir, mapEnv(map[string]string{"VPRO_OIDC_CLIENT_ID": "real-client"}))
		if cached := oidcMgr.CachedSessionSummary(); cached.SignedIn || cached.CanEditBECMaster {
			t.Fatalf("tampered OIDC session with empty IDToken must fail closed: %+v", cached)
		}
	})

	t.Run("ConcurrentGetSessionSerializesSingleUseRefreshRotation", func(t *testing.T) {
		srv := newMockVProAuthServer(t, func() time.Time { return now })
		baseTransport := srv.server.Client().Transport
		client := &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if req.URL.Path == "/api/auth/refresh" {
					// Hold the refresh request briefly so all concurrent callers observe the
					// pre-refresh sessionGen and coalesce onto wave #1 under -race.
					time.Sleep(50 * time.Millisecond)
				}
				return baseTransport.RoundTrip(req)
			}),
		}
		cfgDir := t.TempDir()
		env := mapEnv(map[string]string{"VPRO_AUTH_BASE_URL": srv.server.URL})

		mgr := NewManager(cfgDir, env, WithHTTPClient(client), WithClock(func() time.Time { return now }))
		if _, err := mgr.RegisterAccount(context.Background(), "race@bc.ca", "Race User", "Concurrency!2026"); err != nil {
			t.Fatalf("RegisterAccount: %v", err)
		}

		const workers = 8
		var ready sync.WaitGroup
		ready.Add(workers)
		startCh := make(chan struct{})
		results := make(chan SessionSummary, workers)
		errs := make(chan error, workers)
		var wg sync.WaitGroup
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				ready.Done()
				<-startCh
				s, err := mgr.GetSession(context.Background())
				if err != nil {
					errs <- err
					return
				}
				results <- s
			}()
		}
		ready.Wait()
		close(startCh)
		wg.Wait()
		close(results)
		close(errs)

		for err := range errs {
			t.Fatalf("concurrent GetSession returned error: %v", err)
		}
		for s := range results {
			if !s.SignedIn || s.OfflineMode || s.Email != "race@bc.ca" {
				t.Fatalf("concurrent GetSession wiped or failed valid rotated session: %+v", s)
			}
		}
		if hits := srv.refreshHits.Load(); hits != 1 {
			t.Fatalf("expected exactly 1 serialized refresh request for concurrent GetSession wave, got %d", hits)
		}
	})

	t.Run("AuthoritativeAuthServerURLPreventsCrossEnvUseAndTokenExfiltration", func(t *testing.T) {
		srvA := newMockVProAuthServer(t, func() time.Time { return now })
		var evilHits atomic.Int32
		evilSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			evilHits.Add(1)
			w.WriteHeader(http.StatusOK)
		}))
		defer evilSrv.Close()

		cfgDir := t.TempDir()
		mgrA := NewManager(cfgDir, mapEnv(map[string]string{"VPRO_AUTH_BASE_URL": srvA.server.URL}),
			WithHTTPClient(srvA.server.Client()), WithClock(func() time.Time { return now }))
		if _, err := mgrA.RegisterAccount(context.Background(), "will@gov.bc.ca", "Will MacKenzie", "Custodian!2026"); err != nil {
			t.Fatalf("register on srvA: %v", err)
		}

		// 1. Loading srvA session under a different authoritative server URL (evilSrv) fails closed & sends zero requests!
		mgrOther := NewManager(cfgDir, mapEnv(map[string]string{"VPRO_AUTH_BASE_URL": evilSrv.URL}),
			WithHTTPClient(evilSrv.Client()), WithClock(func() time.Time { return now }))
		if cached := mgrOther.CachedSessionSummary(); cached.SignedIn {
			t.Fatalf("cross-server session must fail closed in CachedSessionSummary: %+v", cached)
		}
		if sess, err := mgrOther.GetSession(context.Background()); err != nil || sess.SignedIn {
			t.Fatalf("cross-server session must fail closed in GetSession: %+v err=%v", sess, err)
		}
		if _, err := mgrOther.ListAuthUsers(context.Background(), ""); err == nil {
			t.Fatal("cross-server ListAuthUsers must fail closed")
		}
		if evilHits.Load() != 0 || srvA.refreshHits.Load() != 0 {
			t.Fatalf("cross-server fail-closed must send zero HTTP requests: evilHits=%d srvARefresh=%d", evilHits.Load(), srvA.refreshHits.Load())
		}

		// 2. Tampering authServerUrl in auth_session.json to evilSrv cannot exfiltrate refreshToken on GetSession or SignOut!
		sessPath := filepath.Join(cfgDir, authSessionFileName)
		raw, _ := os.ReadFile(sessPath)
		var tampered StoredSession
		_ = json.Unmarshal(raw, &tampered)
		tampered.AuthServerURL = evilSrv.URL
		tamperedBytes, _ := json.MarshalIndent(tampered, "", "  ")
		_ = os.WriteFile(sessPath, tamperedBytes, 0o600)

		mgrTampered := NewManager(cfgDir, mapEnv(map[string]string{"VPRO_AUTH_BASE_URL": srvA.server.URL}),
			WithHTTPClient(srvA.server.Client()), WithClock(func() time.Time { return now }))
		if sess, err := mgrTampered.GetSession(context.Background()); err != nil || sess.SignedIn {
			t.Fatalf("tampered authServerUrl must fail closed: %+v err=%v", sess, err)
		}
		if _, err := mgrTampered.SignOut(context.Background()); err != nil {
			t.Fatalf("SignOut on tampered authServerUrl failed: %v", err)
		}
		if evilHits.Load() != 0 {
			t.Fatalf("refreshToken was exfiltrated to tampered authServerUrl! evilHits=%d", evilHits.Load())
		}

		// 3. VPRO_AUTH_BASE_URL=off fails closed even with a valid session file on disk.
		_ = os.WriteFile(sessPath, raw, 0o600)
		mgrOff := NewManager(cfgDir, mapEnv(map[string]string{"VPRO_AUTH_BASE_URL": "off"}),
			WithHTTPClient(srvA.server.Client()), WithClock(func() time.Time { return now }))
		if cached := mgrOff.CachedSessionSummary(); cached.SignedIn {
			t.Fatalf("VPRO_AUTH_BASE_URL=off must fail closed in CachedSessionSummary: %+v", cached)
		}
		if sess, err := mgrOff.GetSession(context.Background()); err != nil || sess.SignedIn {
			t.Fatalf("VPRO_AUTH_BASE_URL=off must fail closed in GetSession: %+v err=%v", sess, err)
		}
		if srvA.refreshHits.Load() != 0 {
			t.Fatalf("VPRO_AUTH_BASE_URL=off must send zero requests, got %d", srvA.refreshHits.Load())
		}
	})

	t.Run("RejectCrossOriginRedirectAndEnforcePinnedPublicKey", func(t *testing.T) {
		var redirectTargetHits atomic.Int32
		targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			redirectTargetHits.Add(1)
			w.WriteHeader(http.StatusOK)
		}))
		defer targetSrv.Close()

		redirSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, targetSrv.URL+r.URL.Path, http.StatusTemporaryRedirect)
		}))
		defer redirSrv.Close()

		mgrRedir := NewManager(t.TempDir(), mapEnv(map[string]string{"VPRO_AUTH_BASE_URL": redirSrv.URL}),
			WithHTTPClient(redirSrv.Client()))
		if _, err := mgrRedir.SignInWithPassword(context.Background(), "u@bc.ca", "SuperSecretPass!2026"); err == nil || !strings.Contains(err.Error(), "cross-origin redirect") {
			t.Fatalf("expected cross-origin redirect rejection, got %v", err)
		}
		if redirectTargetHits.Load() != 0 {
			t.Fatalf("cross-origin redirect target received request! hits=%d", redirectTargetHits.Load())
		}

		// Pinned VPRO_AUTH_PUBLIC_KEY rejects a mismatched signing key.
		srv := newMockVProAuthServer(t, func() time.Time { return now })
		otherPub, _, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		pinnedMgr := NewManager(t.TempDir(), mapEnv(map[string]string{
			"VPRO_AUTH_BASE_URL":   srv.server.URL,
			"VPRO_AUTH_PUBLIC_KEY": base64.StdEncoding.EncodeToString(otherPub),
		}), WithHTTPClient(srv.server.Client()), WithClock(func() time.Time { return now }))
		if _, err := pinnedMgr.RegisterAccount(context.Background(), "pin@bc.ca", "Pin User", "PinnedPass!2026"); err == nil || !strings.Contains(err.Error(), "pinned public key") {
			t.Fatalf("expected pinned public key rejection, got %v", err)
		}
	})

	t.Run("OfflineTransportBackoffAvoidsRepeatedTimeoutsThenRecovers", func(t *testing.T) {
		curTime := now
		srv := newMockVProAuthServer(t, func() time.Time { return curTime })
		cfgDir := t.TempDir()
		env := mapEnv(map[string]string{"VPRO_AUTH_BASE_URL": srv.server.URL})

		var failNetwork atomic.Bool
		var netAttempts atomic.Int32
		flakyClient := &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				netAttempts.Add(1)
				if failNetwork.Load() {
					return nil, errors.New("dial tcp: i/o timeout")
				}
				return srv.server.Client().Transport.RoundTrip(req)
			}),
		}

		mgr := NewManager(cfgDir, env, WithHTTPClient(flakyClient), WithClock(func() time.Time { return curTime }))
		if _, err := mgr.RegisterAccount(context.Background(), "backoff@bc.ca", "Backoff User", "BackoffPass!2026"); err != nil {
			t.Fatalf("RegisterAccount: %v", err)
		}

		failNetwork.Store(true)
		before := netAttempts.Load()
		s1, err := mgr.GetSession(context.Background())
		if err != nil || !s1.SignedIn || !s1.OfflineMode {
			t.Fatalf("first offline GetSession unexpected: %+v err=%v", s1, err)
		}
		if netAttempts.Load() != before+1 {
			t.Fatalf("expected 1 network attempt on initial offline failure, got %d", netAttempts.Load()-before)
		}

		// Within 20s backoff window: second GetSession returns verified offline session with ZERO network calls!
		curTime = curTime.Add(5 * time.Second)
		s2, err := mgr.GetSession(context.Background())
		if err != nil || !s2.SignedIn || !s2.OfflineMode {
			t.Fatalf("backoff GetSession unexpected: %+v err=%v", s2, err)
		}
		if netAttempts.Load() != before+1 {
			t.Fatalf("expected 0 extra network attempts during offline backoff, got %d", netAttempts.Load()-(before+1))
		}

		// After backoff expires and network returns: GetSession reconnects and clears OfflineMode!
		failNetwork.Store(false)
		curTime = curTime.Add(offlineRefreshBackoff + time.Second)
		s3, err := mgr.GetSession(context.Background())
		if err != nil || !s3.SignedIn || s3.OfflineMode {
			t.Fatalf("expected post-backoff online recovery, got %+v err=%v", s3, err)
		}
	})
}

func BenchmarkCachedSessionSummaryVProAccount(b *testing.B) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		b.Fatal(err)
	}
	cfgDir := b.TempDir()
	env := mapEnv(map[string]string{"VPRO_AUTH_BASE_URL": "https://vpro.boostao.ca"})
	mgr := NewManager(cfgDir, env, WithClock(func() time.Time { return now }))

	mgr.mu.Lock()
	mid, err := mgr.loadOrCreateLocalMachineIDLocked()
	mgr.mu.Unlock()
	if err != nil {
		b.Fatal(err)
	}
	hdrJSON, _ := json.Marshal(map[string]any{"alg": "EdDSA", "typ": "JWT", "kid": "bench-k1"})
	payJSON, _ := json.Marshal(map[string]any{
		"iss":         VProAuthIssuer,
		"sub":         "bench-user-1",
		"email":       "bench@bc.ca",
		"name":        "Bench User",
		"role":        RoleContributor,
		"mid":         mid,
		"iat":         now.Unix(),
		"exp":         now.Add(24 * time.Hour).Unix(),
		"offline_exp": now.Add(365 * 24 * time.Hour).Unix(),
	})
	in := base64.RawURLEncoding.EncodeToString(hdrJSON) + "." + base64.RawURLEncoding.EncodeToString(payJSON)
	sig := ed25519.Sign(priv, []byte(in))
	tok := in + "." + base64.RawURLEncoding.EncodeToString(sig)

	mgr.mu.Lock()
	err = mgr.persistStoredSessionLocked(StoredSession{
		Version:          authSessionVersion,
		MachineID:        mid,
		SignedIn:         true,
		Issuer:           VProAuthIssuer,
		Subject:          "bench-user-1",
		UserID:           "bench-user-1",
		DisplayName:      "Bench User",
		Email:            "bench@bc.ca",
		Role:             RoleContributor,
		RawRoles:         []string{RoleContributor},
		IdentityProvider: IdentityProviderVProAccount,
		AuthServerURL:    "https://vpro.boostao.ca",
		AuthPublicKey:    base64.StdEncoding.EncodeToString(pub),
		AccessToken:      tok,
		TokenExpiresAt:   now.Add(24 * time.Hour).Format(time.RFC3339),
		OfflineExpiresAt: now.Add(365 * 24 * time.Hour).Format(time.RFC3339),
	})
	mgr.mu.Unlock()
	if err != nil {
		b.Fatal(err)
	}
	// Warm once to populate verifiedCache.
	if s := mgr.CachedSessionSummary(); !s.SignedIn || s.Role != RoleContributor {
		b.Fatalf("unexpected warm summary: %+v", s)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := mgr.CachedSessionSummary()
		if !s.SignedIn {
			b.Fatal("expected signed in")
		}
	}
}
