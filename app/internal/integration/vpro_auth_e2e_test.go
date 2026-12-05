package integration

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/boostao/vpro/app/internal/auth"
	"github.com/boostao/vpro/app/internal/authserver"
	"github.com/boostao/vpro/app/internal/vprocore"
)

type testStepClock struct {
	mu  sync.Mutex
	now time.Time
}

func newTestStepClock(start time.Time) *testStepClock {
	return &testStepClock{now: start.UTC()}
}

func (c *testStepClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testStepClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type capturedResetEmail struct {
	Email string
	Code  string
	Line  string
}

type testLogResetCapture struct {
	mu      sync.Mutex
	notify  chan struct{}
	entries []capturedResetEmail
}

func (c *testLogResetCapture) logf(format string, args ...any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry := capturedResetEmail{
		Line: fmt.Sprintf(format, args...),
	}
	if len(args) >= 2 {
		if email, ok := args[0].(string); ok {
			entry.Email = email
		}
		if code, ok := args[1].(string); ok {
			entry.Code = code
		}
	}
	c.entries = append(c.entries, entry)
	if c.notify != nil {
		close(c.notify)
		c.notify = nil
	}
}

func (c *testLogResetCapture) lastForLocked(email string) (capturedResetEmail, bool) {
	for i := len(c.entries) - 1; i >= 0; i-- {
		if strings.EqualFold(strings.TrimSpace(c.entries[i].Email), strings.TrimSpace(email)) {
			return c.entries[i], true
		}
	}
	return capturedResetEmail{}, false
}

func (c *testLogResetCapture) waitFor(t *testing.T, email string, timeout time.Duration) capturedResetEmail {
	t.Helper()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		c.mu.Lock()
		if entry, ok := c.lastForLocked(email); ok {
			c.mu.Unlock()
			return entry
		}
		if c.notify == nil {
			c.notify = make(chan struct{})
		}
		ch := c.notify
		c.mu.Unlock()

		select {
		case <-ch:
		case <-timer.C:
			t.Fatalf("timed out after %s waiting for LogMailer to capture password reset code for %s", timeout, email)
		}
	}
}

func editLockSnapFromAuthSummary(s auth.SessionSummary) vprocore.EditLockSnapshot {
	return vprocore.EditLockSnapshot{
		SignedIn:             s.SignedIn,
		UserID:               s.UserID,
		DisplayName:          s.DisplayName,
		Role:                 s.Role,
		IdentityProvider:     s.IdentityProvider,
		OIDCConfigured:       s.OIDCConfigured,
		DevFallbackAvailable: s.DevFallbackAvailable,
	}
}

func startHTTPServerOnAddr(t *testing.T, addr string, handler http.Handler) (*httptest.Server, string) {
	t.Helper()
	var (
		ln  net.Listener
		err error
	)
	for attempt := 0; attempt < 20; attempt++ {
		ln, err = net.Listen("tcp", addr)
		if err == nil {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("net.Listen(%q) failed: %v", addr, err)
	}
	srv := httptest.NewUnstartedServer(handler)
	srv.Listener = ln
	srv.Start()
	return srv, ln.Addr().String()
}

func TestVProAuthServerAndDesktopClientEndToEnd(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	clock := newTestStepClock(time.Now().UTC().Truncate(time.Second))
	capture := &testLogResetCapture{}

	store := authserver.NewMemoryStore()
	authSrv, err := authserver.NewServer(authserver.Config{
		Env:                "dev",
		Store:              store,
		Mailer:             authserver.NewLogMailer(capture.logf),
		BootstrapAdminsCSV: "will@example.com",
		Now:                clock.Now,
		CleanupInterval:    -1,
	})
	if err != nil {
		t.Fatalf("authserver.NewServer: %v", err)
	}
	t.Cleanup(func() { _ = authSrv.Close() })

	mux := http.NewServeMux()
	mux.Handle("/api/auth/", authSrv)

	httpSrv, boundAddr := startHTTPServerOnAddr(t, "127.0.0.1:0", mux)
	var httpSrvActive = httpSrv
	t.Cleanup(func() {
		if httpSrvActive != nil {
			httpSrvActive.Close()
		}
	})

	baseURL := "http://" + boundAddr
	emptyEnv := func(string) (string, bool) { return "", false }

	willConfigDir := t.TempDir()
	janeConfigDir := t.TempDir()

	newClientHTTP := func() *http.Client {
		return &http.Client{
			Timeout: 10 * time.Second,
			Transport: &http.Transport{
				DisableKeepAlives: true,
			},
		}
	}

	willMgr := auth.NewManager(
		willConfigDir,
		emptyEnv,
		auth.WithAuthServerURL(baseURL),
		auth.WithClock(clock.Now),
		auth.WithDevMode(false),
		auth.WithHTTPClient(newClientHTTP()),
		auth.WithOSMachineIDProvider(func() string { return "workstation-will" }),
	)
	janeMgr := auth.NewManager(
		janeConfigDir,
		emptyEnv,
		auth.WithAuthServerURL(baseURL),
		auth.WithClock(clock.Now),
		auth.WithDevMode(false),
		auth.WithHTTPClient(newClientHTTP()),
		auth.WithOSMachineIDProvider(func() string { return "workstation-jane" }),
	)

	// 1. Unsigned sessions are locked on both local projects and BECMaster.
	unsignedJane, err := janeMgr.GetSession(ctx)
	if err != nil {
		t.Fatalf("unsigned GetSession: %v", err)
	}
	if unsignedJane.SignedIn || !unsignedJane.AccountAuthConfigured || unsignedJane.DevFallbackAvailable {
		t.Fatalf("unexpected unsigned session summary: %+v", unsignedJane)
	}
	if lock := vprocore.EvaluateEditLock("Sample", editLockSnapFromAuthSummary(unsignedJane)); !lock.Locked || lock.CanEditCurrentProject {
		t.Fatalf("expected unsigned user locked on local Sample project: %+v", lock)
	}
	if lock := vprocore.EvaluateEditLock("BECMaster", editLockSnapFromAuthSummary(unsignedJane)); !lock.Locked || lock.CanEditCurrentProject || !lock.IsBECMasterProject {
		t.Fatalf("expected unsigned user locked on BECMaster: %+v", lock)
	}

	// 2. Register Will (bootstrap custodian) and Jane (default viewer), verifying edit-lock states.
	willSess, err := willMgr.RegisterAccount(ctx, "will@example.com", "Will MacKenzie", "WillCustodianPass!2026")
	if err != nil {
		t.Fatalf("register Will: %v", err)
	}
	if !willSess.SignedIn || willSess.Role != auth.RoleCustodian || !willSess.CanEditWorkingProjects || !willSess.CanPushToStaging || !willSess.CanEditBECMaster || !willSess.CanManageUsers || willSess.OfflineMode {
		t.Fatalf("expected Will registered as online custodian, got %+v", willSess)
	}

	janeSess, err := janeMgr.RegisterAccount(ctx, "jane@example.com", "Jane Ecologist", "JaneViewerInitial!2026")
	if err != nil {
		t.Fatalf("register Jane: %v", err)
	}
	if !janeSess.SignedIn || janeSess.Role != auth.RoleViewer || !janeSess.CanEditWorkingProjects || janeSess.CanPushToStaging || janeSess.CanEditBECMaster || janeSess.CanManageUsers || janeSess.OfflineMode {
		t.Fatalf("expected Jane registered as online viewer, got %+v", janeSess)
	}

	// Verify edit-lock policy: Jane unlocked on local project & locked on BECMaster; Will unlocked on BECMaster.
	if lock := vprocore.EvaluateEditLock("Sample", editLockSnapFromAuthSummary(janeSess)); lock.Locked || !lock.CanEditCurrentProject || lock.IsBECMasterProject {
		t.Fatalf("expected viewer Jane unlocked on local project, got %+v", lock)
	}
	if lock := vprocore.EvaluateEditLock("BECMaster", editLockSnapFromAuthSummary(janeSess)); !lock.Locked || lock.CanEditCurrentProject || !lock.IsBECMasterProject {
		t.Fatalf("expected viewer Jane locked on BECMaster, got %+v", lock)
	}
	if lock := vprocore.EvaluateEditLock("BECMaster", editLockSnapFromAuthSummary(willSess)); lock.Locked || !lock.CanEditCurrentProject || !lock.IsBECMasterProject {
		t.Fatalf("expected custodian Will unlocked on BECMaster, got %+v", lock)
	}

	// Viewer Jane cannot list users.
	if _, err := janeMgr.ListAuthUsers(ctx, ""); err == nil {
		t.Fatal("expected viewer Jane ListAuthUsers to be rejected")
	}

	// 3. Will lists users and promotes Jane viewer -> contributor.
	users, err := willMgr.ListAuthUsers(ctx, "")
	if err != nil {
		t.Fatalf("Will ListAuthUsers: %v", err)
	}
	if len(users) != 2 {
		t.Fatalf("expected 2 users in directory, got %d (%+v)", len(users), users)
	}
	var janeID string
	for _, u := range users {
		if strings.EqualFold(u.Email, "jane@example.com") {
			janeID = u.ID
		}
	}
	if janeID == "" {
		t.Fatalf("failed to find jane@example.com in directory: %+v", users)
	}

	promoted, err := willMgr.UpdateAuthUserRole(ctx, janeID, auth.RoleContributor)
	if err != nil {
		t.Fatalf("Will UpdateAuthUserRole(Jane -> contributor): %v", err)
	}
	if promoted.Role != auth.RoleContributor {
		t.Fatalf("expected promoted role contributor, got %+v", promoted)
	}

	// 4. Jane's GetSession silently refreshes and observes contributor (CanPushToStaging=true).
	janeRefreshed, err := janeMgr.GetSession(ctx)
	if err != nil {
		t.Fatalf("Jane GetSession after promotion: %v", err)
	}
	if !janeRefreshed.SignedIn || janeRefreshed.OfflineMode || janeRefreshed.Role != auth.RoleContributor || !janeRefreshed.CanPushToStaging || !janeRefreshed.CanEditWorkingProjects || janeRefreshed.CanEditBECMaster || janeRefreshed.CanManageUsers {
		t.Fatalf("expected Jane silently refreshed to contributor with CanPushToStaging=true, got %+v", janeRefreshed)
	}
	if lock := vprocore.EvaluateEditLock("BECMaster", editLockSnapFromAuthSummary(janeRefreshed)); !lock.Locked || lock.CanEditCurrentProject {
		t.Fatalf("expected contributor Jane still locked on direct BECMaster edit, got %+v", lock)
	}

	// 5. Shut down the httptest.Server and verify Jane stays signed in offline via Ed25519 signature verification.
	httpSrvActive.Close()
	httpSrvActive = nil
	clock.Advance(2 * time.Minute)

	janeOffline, err := janeMgr.GetSession(ctx)
	if err != nil {
		t.Fatalf("Jane GetSession while offline: %v", err)
	}
	if !janeOffline.SignedIn || !janeOffline.OfflineMode || janeOffline.Role != auth.RoleContributor || !janeOffline.CanPushToStaging || !janeOffline.CanEditWorkingProjects {
		t.Fatalf("expected Jane signed in offline via Ed25519 JWT verification, got %+v", janeOffline)
	}

	// Also verify a cold-booted Manager reading Jane's persisted auth_session.json stays signed in offline.
	janeColdMgr := auth.NewManager(
		janeConfigDir,
		emptyEnv,
		auth.WithAuthServerURL(baseURL),
		auth.WithClock(clock.Now),
		auth.WithDevMode(false),
		auth.WithHTTPClient(newClientHTTP()),
		auth.WithOSMachineIDProvider(func() string { return "workstation-jane" }),
	)
	janeColdOffline, err := janeColdMgr.GetSession(ctx)
	if err != nil {
		t.Fatalf("Jane cold-boot GetSession while offline: %v", err)
	}
	if !janeColdOffline.SignedIn || !janeColdOffline.OfflineMode || janeColdOffline.Role != auth.RoleContributor || !janeColdOffline.CanPushToStaging {
		t.Fatalf("expected cold-boot Jane signed in offline via persisted Ed25519 token, got %+v", janeColdOffline)
	}

	// 6. Restart server on same address; Will disables Jane -> Jane's next GetSession fails closed (SignedIn=false).
	httpSrvActive, _ = startHTTPServerOnAddr(t, boundAddr, mux)
	clock.Advance(30 * time.Second) // advance past offlineRefreshBackoff

	disabledRec, err := willMgr.SetAuthUserDisabled(ctx, janeID, true)
	if err != nil {
		t.Fatalf("Will SetAuthUserDisabled(true): %v", err)
	}
	if !disabledRec.Disabled {
		t.Fatalf("expected disabled=true record, got %+v", disabledRec)
	}

	janeAfterDisable, err := janeMgr.GetSession(ctx)
	if err != nil {
		t.Fatalf("Jane GetSession after disable: %v", err)
	}
	if janeAfterDisable.SignedIn || janeAfterDisable.Role != "" || janeAfterDisable.CanEditWorkingProjects || janeAfterDisable.CanPushToStaging {
		t.Fatalf("expected disabled Jane to fail closed (SignedIn=false), got %+v", janeAfterDisable)
	}
	if cached := janeMgr.CachedSessionSummary(); cached.SignedIn {
		t.Fatalf("expected Jane cached session cleared after revocation, got %+v", cached)
	}
	if lock := vprocore.EvaluateEditLock("Sample", editLockSnapFromAuthSummary(janeAfterDisable)); !lock.Locked {
		t.Fatalf("expected disabled Jane locked on local Sample project, got %+v", lock)
	}

	// 7. Re-enable Jane and exercise full RequestPasswordReset -> LogMailer 8-char code -> ConfirmPasswordReset -> login.
	reenabledRec, err := willMgr.SetAuthUserDisabled(ctx, janeID, false)
	if err != nil {
		t.Fatalf("Will SetAuthUserDisabled(false): %v", err)
	}
	if reenabledRec.Disabled {
		t.Fatalf("expected disabled=false record, got %+v", reenabledRec)
	}

	resetReq, err := janeMgr.RequestPasswordReset(ctx, "jane@example.com")
	if err != nil {
		t.Fatalf("Jane RequestPasswordReset: %v", err)
	}
	if !resetReq.OK || strings.TrimSpace(resetReq.Message) == "" {
		t.Fatalf("unexpected password reset request result: %+v", resetReq)
	}

	mailed := capture.waitFor(t, "jane@example.com", 5*time.Second)
	if len(mailed.Code) != authserver.ResetCodeLength {
		t.Fatalf("expected %d-char reset code from LogMailer, got %q (line=%q)", authserver.ResetCodeLength, mailed.Code, mailed.Line)
	}

	const newPassword = "JaneResetPassword!2026"
	resetSess, err := janeMgr.ConfirmPasswordReset(ctx, "jane@example.com", mailed.Code, newPassword)
	if err != nil {
		t.Fatalf("Jane ConfirmPasswordReset: %v", err)
	}
	if !resetSess.SignedIn || resetSess.Role != auth.RoleContributor || !resetSess.CanPushToStaging || resetSess.OfflineMode {
		t.Fatalf("expected signed-in contributor session after ConfirmPasswordReset, got %+v", resetSess)
	}

	// Sign out, verify old password is rejected, and verify login with new password succeeds.
	signedOut, err := janeMgr.SignOut(ctx)
	if err != nil {
		t.Fatalf("Jane SignOut: %v", err)
	}
	if signedOut.SignedIn {
		t.Fatalf("expected SignedIn=false after SignOut, got %+v", signedOut)
	}
	if _, err := janeMgr.SignInWithPassword(ctx, "jane@example.com", "JaneViewerInitial!2026"); err == nil {
		t.Fatal("expected old password to fail after password reset")
	}
	relogged, err := janeMgr.SignInWithPassword(ctx, "jane@example.com", newPassword)
	if err != nil {
		t.Fatalf("Jane SignInWithPassword with new password: %v", err)
	}
	if !relogged.SignedIn || relogged.Role != auth.RoleContributor || !relogged.CanPushToStaging || relogged.OfflineMode {
		t.Fatalf("expected signed-in contributor after re-login with new password, got %+v", relogged)
	}
}
