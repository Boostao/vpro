package auth

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestVProCloudTokenProviderLifecycleAndSingleFlightRefresh(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	var nowMu sync.Mutex
	nowFn := func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return now
	}
	advance := func(d time.Duration) {
		nowMu.Lock()
		now = now.Add(d)
		nowMu.Unlock()
	}

	srv := newMockVProAuthServer(t, nowFn)
	var refreshDelayMu sync.Mutex
	var refreshDelay time.Duration
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.Path == "/api/auth/refresh" {
				refreshDelayMu.Lock()
				d := refreshDelay
				refreshDelayMu.Unlock()
				if d > 0 {
					time.Sleep(d)
				}
			}
			return srv.server.Client().Transport.RoundTrip(req)
		}),
	}
	cfgDir := t.TempDir()
	mgr := NewManager(
		cfgDir,
		func(string) (string, bool) { return "", false },
		WithClock(nowFn),
		WithAuthServerURL(srv.server.URL),
		WithHTTPClient(client),
		WithDevMode(true),
	)
	provider := mgr.CloudTokenProvider()

	if provider.BaseURL() != srv.server.URL {
		t.Fatalf("BaseURL() = %q, want %q", provider.BaseURL(), srv.server.URL)
	}
	if provider.SignedIn() {
		t.Fatalf("expected SignedIn() == false before login")
	}
	if provider.SessionRole() != "" {
		t.Fatalf("expected SessionRole() == empty before login, got %q", provider.SessionRole())
	}
	if _, err := provider.AccessToken(context.Background(), false); err == nil {
		t.Fatalf("expected AccessToken to fail before login")
	}

	// Dev evaluation local session must NOT activate VPro Account HTTP cloud mode.
	if _, err := mgr.CompleteDevEvaluationSignIn(context.Background(), "dev-user", "Dev User", RoleCustodian); err != nil {
		t.Fatalf("dev sign-in: %v", err)
	}
	if provider.SignedIn() {
		t.Fatalf("dev fallback session must not report SignedIn() on VProCloudTokenProvider")
	}
	if _, err := mgr.SignOut(context.Background()); err != nil {
		t.Fatalf("sign out dev: %v", err)
	}

	// Register a real VPro Account (default viewer role -> works for cloud sync reads).
	summary, err := mgr.RegisterAccount(context.Background(), "kiri@example.ca", "Kiri Daust", "StrongPass!2026")
	if err != nil {
		t.Fatalf("RegisterAccount: %v", err)
	}
	if !provider.SignedIn() {
		t.Fatalf("expected SignedIn() == true after VPro Account login")
	}
	if provider.SessionRole() != RoleViewer {
		t.Fatalf("SessionRole() = %q, want %q", provider.SessionRole(), RoleViewer)
	}

	// Cached token should be returned without hitting /api/auth/refresh.
	tok1, err := provider.AccessToken(context.Background(), false)
	if err != nil || strings.TrimSpace(tok1) == "" {
		t.Fatalf("AccessToken(false) failed: token=%q err=%v", tok1, err)
	}
	if hits := srv.refreshHits.Load(); hits != 0 {
		t.Fatalf("expected 0 refresh hits for fresh cached token, got %d", hits)
	}

	// Simulate role promotion server-side + concurrent forced refreshes (8 goroutines -> strictly 1 /api/auth/refresh).
	srv.mu.Lock()
	if u := srv.users[summary.UserID]; u != nil {
		u.record.Role = RoleCustodian
	}
	srv.mu.Unlock()
	advance(10 * time.Minute)

	const workers = 8
	refreshDelayMu.Lock()
	refreshDelay = 50 * time.Millisecond
	refreshDelayMu.Unlock()
	var ready sync.WaitGroup
	ready.Add(workers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	tokens := make([]string, workers)
	errs := make([]error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			ready.Done()
			<-start
			tokens[idx], errs[idx] = provider.AccessToken(context.Background(), true)
		}(i)
	}
	ready.Wait()
	close(start)
	wg.Wait()
	refreshDelayMu.Lock()
	refreshDelay = 0
	refreshDelayMu.Unlock()

	for i := 0; i < workers; i++ {
		if errs[i] != nil {
			t.Fatalf("worker %d AccessToken(true) failed: %v", i, errs[i])
		}
		if tokens[i] == "" || tokens[i] == tok1 {
			t.Fatalf("worker %d expected refreshed token != tok1", i)
		}
		if tokens[i] != tokens[0] {
			t.Fatalf("worker %d received inconsistent refreshed token", i)
		}
	}
	if hits := srv.refreshHits.Load(); hits != 1 {
		t.Fatalf("expected strictly 1 single-flight refresh hit across %d concurrent callers, got %d", workers, hits)
	}
	if provider.SessionRole() != RoleCustodian {
		t.Fatalf("expected updated SessionRole() == custodian after refresh, got %q", provider.SessionRole())
	}

	// Advance past access token expiry -> AccessToken(ctx, false) refreshes automatically.
	advance(25 * time.Hour)
	tok3, err := provider.AccessToken(context.Background(), false)
	if err != nil || tok3 == "" || tok3 == tokens[0] {
		t.Fatalf("expected automatic refresh after expiry, got tok=%q err=%v", tok3, err)
	}
	if hits := srv.refreshHits.Load(); hits != 2 {
		t.Fatalf("expected 2 total refresh hits, got %d", hits)
	}

	// Revoked refresh token clears local session cleanly and scrubs secrets.
	srv.mu.Lock()
	srv.failRefreshCode = 403
	srv.failRefreshErr = "account_disabled"
	srv.mu.Unlock()
	if _, err := provider.AccessToken(context.Background(), true); err == nil {
		t.Fatalf("expected error on disabled account refresh")
	} else if !strings.Contains(strings.ToLower(err.Error()), "disabled") {
		t.Fatalf("expected disabled message, got: %v", err)
	}
	if provider.SignedIn() {
		t.Fatalf("expected local session to be cleared after disabled refresh")
	}
}

type blockingRefreshRoundTripper struct {
	base           http.RoundTripper
	refreshStarted chan struct{}
	releaseRefresh chan struct{}
	once           sync.Once
}

func (b *blockingRefreshRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Path == "/api/auth/refresh" {
		b.once.Do(func() {
			close(b.refreshStarted)
			<-b.releaseRefresh
		})
	}
	return b.base.RoundTrip(req)
}

func TestVProCloudTokenProviderRefreshDoesNotReturnTokenAfterConcurrentSignOut(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	nowFn := func() time.Time { return now }

	srv := newMockVProAuthServer(t, nowFn)
	gate := &blockingRefreshRoundTripper{
		base:           srv.server.Client().Transport,
		refreshStarted: make(chan struct{}),
		releaseRefresh: make(chan struct{}),
	}
	client := &http.Client{Transport: gate}

	mgr := NewManager(
		t.TempDir(),
		func(string) (string, bool) { return "", false },
		WithClock(nowFn),
		WithAuthServerURL(srv.server.URL),
		WithHTTPClient(client),
	)
	provider := mgr.CloudTokenProvider()

	if _, err := mgr.RegisterAccount(context.Background(), "race@example.ca", "Race Test", "LongPassword#2026"); err != nil {
		t.Fatalf("RegisterAccount: %v", err)
	}
	if !provider.SignedIn() {
		t.Fatalf("expected SignedIn() == true after register")
	}

	type refreshResult struct {
		token string
		err   error
	}
	done := make(chan refreshResult, 1)
	go func() {
		tok, err := provider.AccessToken(context.Background(), true)
		done <- refreshResult{token: tok, err: err}
	}()

	select {
	case <-gate.refreshStarted:
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for /api/auth/refresh to start")
	}

	if _, err := mgr.SignOut(context.Background()); err != nil {
		t.Fatalf("SignOut: %v", err)
	}
	close(gate.releaseRefresh)

	select {
	case res := <-done:
		if res.err == nil {
			t.Fatalf("expected error when SignOut occurred mid-refresh, got token=%q", res.token)
		}
		if res.token != "" {
			t.Fatalf("expected empty token after concurrent SignOut, got %q", res.token)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for AccessToken goroutine to finish")
	}
	if provider.SignedIn() {
		t.Fatalf("expected SignedIn() == false after concurrent SignOut")
	}
}
