package authserver

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type captureMail struct {
	To          string
	DisplayName string
	Code        string
	ExpiresIn   time.Duration
}

type mockMailer struct {
	mu     sync.Mutex
	sent   []captureMail
	err    error
	notify chan struct{}
}

func (m *mockMailer) SendPasswordReset(_ context.Context, toEmail, displayName, code string, expiresIn time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	m.sent = append(m.sent, captureMail{
		To:          toEmail,
		DisplayName: displayName,
		Code:        code,
		ExpiresIn:   expiresIn,
	})
	if m.notify != nil {
		select {
		case m.notify <- struct{}{}:
		default:
		}
	}
	return nil
}

func (m *mockMailer) WaitLast(t *testing.T, wantCount int) captureMail {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		n := len(m.sent)
		if n >= wantCount {
			last := m.sent[n-1]
			m.mu.Unlock()
			return last
		}
		m.mu.Unlock()
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %d password reset email(s); got %d", wantCount, m.Count())
	return captureMail{}
}

func (m *mockMailer) Last() (captureMail, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.sent) == 0 {
		return captureMail{}, false
	}
	return m.sent[len(m.sent)-1], true
}

func (m *mockMailer) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sent)
}

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeClock(t time.Time) *fakeClock {
	return &fakeClock{now: t.UTC()}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func newFastTestHasher() *PasswordHasher {
	// Lighter Argon2id memory/time cost in unit tests to keep -race suite fast while still exercising Argon2id PHC format.
	return NewPasswordHasher(Argon2Params{
		MemoryKiB: 4096,
		Time:      1,
		Threads:   1,
		SaltLen:   Argon2SaltLen,
		KeyLen:    Argon2KeyLen,
	}, MaxArgon2Concurrent)
}

func newTestAuthServer(t *testing.T, mutate func(*Config)) (*Server, *MemoryStore, *mockMailer, *fakeClock) {
	t.Helper()
	store := NewMemoryStore()
	mailer := &mockMailer{}
	clock := newFakeClock(time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC))

	cfg := Config{
		Env:                "dev",
		Store:              store,
		Mailer:             mailer,
		BootstrapAdminsCSV: "Will.Admin@gov.bc.ca, Kiri@Example.org",
		Hasher:             newFastTestHasher(),
		Now:                clock.Now,
		RateLimit:          DefaultRateLimitConfig(),
	}
	if mutate != nil {
		mutate(&cfg)
	}
	srv, err := NewServer(cfg)
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	return srv, store, mailer, clock
}

func doJSONReq(t *testing.T, h http.Handler, method, path, bearer string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var rdr *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		rdr = bytes.NewReader(raw)
	} else {
		rdr = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, rdr)
	req.RemoteAddr = "198.51.100.10:54321"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeJSON[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal response (status=%d body=%s): %v", rec.Code, rec.Body.String(), err)
	}
	return out
}

func TestSchemaDDLContract(t *testing.T) {
	ddl := SchemaDDL()
	requiredSubstrings := []string{
		"CREATE SCHEMA IF NOT EXISTS auth",
		"CREATE TABLE IF NOT EXISTS auth.users",
		"CREATE TABLE IF NOT EXISTS auth.refresh_tokens",
		"CREATE TABLE IF NOT EXISTS auth.password_resets",
		"CREATE TABLE IF NOT EXISTS auth.audit_log",
		"idx_auth_refresh_tokens_user_active",
		"WHERE revoked_at IS NULL",
		"idx_auth_password_resets_expires_at",
		"CHECK (role IN ('viewer', 'contributor', 'regional_ecologist', 'custodian'))",
		"REFERENCES auth.users(id) ON DELETE CASCADE",
		"BIGSERIAL PRIMARY KEY",
		"JSONB",
	}
	for _, want := range requiredSubstrings {
		if !strings.Contains(ddl, want) {
			t.Errorf("SchemaDDL missing expected clause %q", want)
		}
	}
	if err := ApplySchema(context.Background(), nil); err == nil {
		t.Fatal("expected ApplySchema(nil) to return error")
	}
}

func TestArgon2idProductionParamsAndBoundedSemaphore(t *testing.T) {
	hasher := NewPasswordHasher(DefaultArgon2Params(), MaxArgon2Concurrent)
	ctx := context.Background()

	encoded, err := hasher.Hash(ctx, "CorrectHorseBatteryStaple!")
	if err != nil {
		t.Fatalf("Hash failed: %v", err)
	}
	if !strings.HasPrefix(encoded, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Fatalf("unexpected PHC header: %q", encoded)
	}

	ok, err := hasher.Verify(ctx, "CorrectHorseBatteryStaple!", encoded)
	if err != nil || !ok {
		t.Fatalf("expected Verify to succeed, ok=%v err=%v", ok, err)
	}
	ok, err = hasher.Verify(ctx, "WrongPassword1234", encoded)
	if err != nil || ok {
		t.Fatalf("expected Verify to fail for wrong password, ok=%v err=%v", ok, err)
	}
	if _, err := hasher.Verify(ctx, "x", "$bcrypt$invalid"); err == nil {
		t.Fatal("expected error for malformed argon2id hash")
	}

	// Verify bounded semaphore blocks when full and respects context cancellation.
	semHasher := NewPasswordHasher(Argon2Params{MemoryKiB: 4096, Time: 1, Threads: 1, SaltLen: 16, KeyLen: 32}, 2)
	semHasher.sem <- struct{}{}
	semHasher.sem <- struct{}{}
	cancelCtx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	if _, err := semHasher.Hash(cancelCtx, "blocked-password"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded when semaphore is full, got %v", err)
	}
	<-semHasher.sem
	<-semHasher.sem

	// Concurrent verification under semaphore cap.
	var wg sync.WaitGroup
	var active atomic.Int32
	var maxActive atomic.Int32
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := semHasher.acquire(context.Background()); err != nil {
				t.Errorf("acquire: %v", err)
				return
			}
			cur := active.Add(1)
			for {
				prev := maxActive.Load()
				if cur <= prev || maxActive.CompareAndSwap(prev, cur) {
					break
				}
			}
			time.Sleep(10 * time.Millisecond)
			active.Add(-1)
			semHasher.release()
		}()
	}
	wg.Wait()
	if maxActive.Load() > 2 {
		t.Fatalf("semaphore concurrency exceeded cap 2: max=%d", maxActive.Load())
	}
}

func TestTokenSignerKeyLoadingAndJWTVerification(t *testing.T) {
	// 1. Env seed (32 bytes) & full privkey (64 bytes) produce identical kid & pubkey.
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sSeed, err := LoadOrCreateTokenSigner(SignerConfig{
		Env:           "prod",
		SigningKeyB64: base64.StdEncoding.EncodeToString(priv.Seed()),
	})
	if err != nil {
		t.Fatalf("load from 32-byte seed: %v", err)
	}
	sFull, err := LoadOrCreateTokenSigner(SignerConfig{
		Env:           "prod",
		SigningKeyB64: base64.StdEncoding.EncodeToString(priv),
	})
	if err != nil {
		t.Fatalf("load from 64-byte privkey: %v", err)
	}
	if sSeed.Kid() != sFull.Kid() || sSeed.PublicKeyBase64() != base64.StdEncoding.EncodeToString(pub) {
		t.Fatalf("seed vs full key mismatch: seed=(%s,%s) full=(%s,%s)",
			sSeed.Kid(), sSeed.PublicKeyBase64(), sFull.Kid(), sFull.PublicKeyBase64())
	}

	// 2. Corrupt 64-byte key rejected.
	corrupt := append([]byte(nil), priv...)
	corrupt[len(corrupt)-1] ^= 0xff
	if _, err := LoadOrCreateTokenSigner(SignerConfig{
		Env:           "prod",
		SigningKeyB64: base64.StdEncoding.EncodeToString(corrupt),
	}); err == nil {
		t.Fatal("expected error for corrupt 64-byte Ed25519 key")
	}

	// 3. Key file auto-generation with 0600 permissions & persistence across reloads.
	keyFile := filepath.Join(t.TempDir(), "nested", "signing.key")
	sFile1, err := LoadOrCreateTokenSigner(SignerConfig{Env: "prod", SigningKeyFile: keyFile})
	if err != nil {
		t.Fatalf("auto-generate key file: %v", err)
	}
	info, err := os.Stat(keyFile)
	if err != nil {
		t.Fatalf("stat key file: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("expected 0600 key file permissions, got %o", perm)
	}
	sFile2, err := LoadOrCreateTokenSigner(SignerConfig{Env: "prod", SigningKeyFile: keyFile})
	if err != nil {
		t.Fatalf("reload key file: %v", err)
	}
	if sFile1.Kid() != sFile2.Kid() || sFile1.PublicKeyBase64() != sFile2.PublicKeyBase64() {
		t.Fatal("reloaded key file produced different key")
	}

	// 4. Prod rejects missing signing key; dev allows ephemeral.
	if _, err := LoadOrCreateTokenSigner(SignerConfig{Env: "prod"}); err == nil {
		t.Fatal("expected prod to refuse ephemeral signing key")
	}
	sDev, err := LoadOrCreateTokenSigner(SignerConfig{Env: "dev"})
	if err != nil || !sDev.Ephemeral() {
		t.Fatalf("expected dev ephemeral signer, err=%v", err)
	}

	// 5. JWT signing, claims, expiry, and tampering checks.
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	u := User{
		ID:          "11111111-1111-1111-1111-111111111111",
		Email:       "ecologist@gov.bc.ca",
		DisplayName: "Ecologist One",
		Role:        RoleContributor,
	}
	tok, exp, offExp, err := sSeed.SignAccessToken(u, "machine-xyz", now)
	if err != nil {
		t.Fatalf("SignAccessToken: %v", err)
	}
	if exp.Sub(now) != AccessTokenTTL || offExp.Sub(now) != OfflineTokenTTL {
		t.Fatalf("unexpected TTLs: exp=%v offExp=%v", exp.Sub(now), offExp.Sub(now))
	}
	claims, err := sSeed.VerifyAccessToken(tok, now.Add(time.Hour))
	if err != nil {
		t.Fatalf("VerifyAccessToken: %v", err)
	}
	if claims.Iss != JWTIssuer || claims.Sub != u.ID || claims.Email != u.Email ||
		claims.Name != u.DisplayName || claims.Role != u.Role || claims.Mid != "machine-xyz" ||
		claims.OfflineExp != offExp.Unix() {
		t.Fatalf("unexpected JWT claims: %+v", claims)
	}
	if _, err := sSeed.VerifyAccessToken(tok, now.Add(AccessTokenTTL+time.Second)); err == nil {
		t.Fatal("expected expired JWT to be rejected")
	}
	if _, err := sDev.VerifyAccessToken(tok, now); err == nil {
		t.Fatal("expected JWT signed by different key to be rejected")
	}
	// Tamper payload segment.
	parts := strings.Split(tok, ".")
	tampered := parts[0] + "." + parts[1] + "A." + parts[2]
	if _, err := sSeed.VerifyAccessToken(tampered, now); err == nil {
		t.Fatal("expected tampered JWT to fail verification")
	}
}

func TestResetCodeAlphabetAndSecretRedaction(t *testing.T) {
	forbidden := "0O1I"
	for i := 0; i < 500; i++ {
		code, err := GenerateResetCode()
		if err != nil {
			t.Fatalf("GenerateResetCode: %v", err)
		}
		if len(code) != ResetCodeLength {
			t.Fatalf("expected length %d, got %q", ResetCodeLength, code)
		}
		if strings.ContainsAny(code, forbidden) {
			t.Fatalf("reset code %q contains ambiguous char from %q", code, forbidden)
		}
	}

	raw := "failed connecting postgres://vpro_user:SuperSecret99@db.example.com:5432/vpro?sslmode=require password=AnotherSecret Bearer tok12345 eyJhbGciOiJFZERTQSJ9.eyJzdWIiOiIxMjM0NTYifQ.abcdef1234567890"
	redacted := RedactSecrets(raw, "SuperSecret99", "AnotherSecret")
	for _, leak := range []string{"SuperSecret99", "AnotherSecret", "tok12345", "eyJhbGciOiJFZERTQSJ9"} {
		if strings.Contains(redacted, leak) {
			t.Fatalf("secret %q leaked in redacted string: %q", leak, redacted)
		}
	}
}

func TestMailersResendSMTPAndLogPolicy(t *testing.T) {
	// 1. LogMailer refused in prod unless explicitly enabled.
	if _, err := NewMailerFromConfig(MailerConfig{Env: "prod", Mode: "log"}); err == nil {
		t.Fatal("expected LogMailer in prod without AllowLogInProd to fail")
	}
	if _, err := NewMailerFromConfig(MailerConfig{Env: "prod", Mode: "auto"}); err == nil {
		t.Fatal("expected auto->LogMailer in prod without Resend/SMTP to fail")
	}
	if _, err := NewMailerFromConfig(MailerConfig{Env: "prod", Mode: "log", AllowLogInProd: true}); err != nil {
		t.Fatalf("expected explicit AllowLogInProd to succeed: %v", err)
	}
	if _, err := NewMailerFromConfig(MailerConfig{Env: "dev", Mode: "auto"}); err != nil {
		t.Fatalf("expected dev auto LogMailer to succeed: %v", err)
	}

	// 2. ResendMailer success & redacted error.
	var gotAuth string
	var gotPayload map[string]any
	resendStatus := http.StatusOK
	resendSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&gotPayload)
		w.WriteHeader(resendStatus)
		if resendStatus >= 400 {
			_, _ = w.Write([]byte(`{"message":"bad key re_secret_api_key_999"}`))
		} else {
			_, _ = w.Write([]byte(`{"id":"email_123"}`))
		}
	}))
	defer resendSrv.Close()

	rm := NewResendMailer("re_secret_api_key_999", "VPro <noreply@boostao.ca>", resendSrv.URL, resendSrv.Client())
	if err := rm.SendPasswordReset(context.Background(), "user@example.com", "Ada", "ABCD2345", 30*time.Minute); err != nil {
		t.Fatalf("ResendMailer send failed: %v", err)
	}
	if gotAuth != "Bearer re_secret_api_key_999" {
		t.Fatalf("unexpected Authorization header: %q", gotAuth)
	}
	if !strings.Contains(gotPayload["text"].(string), "ABCD2345") {
		t.Fatalf("expected reset code in email text body: %v", gotPayload["text"])
	}

	resendStatus = http.StatusUnauthorized
	err := rm.SendPasswordReset(context.Background(), "user@example.com", "Ada", "ABCD2345", 30*time.Minute)
	if err == nil {
		t.Fatal("expected error on 401 from Resend")
	}
	if strings.Contains(err.Error(), "re_secret_api_key_999") || strings.Contains(err.Error(), "ABCD2345") {
		t.Fatalf("ResendMailer leaked secret in error: %v", err)
	}

	// 3. SMTPMailer STARTTLS delivery test against in-process mock SMTP server.
	cert := generateSelfSignedLoopbackCert(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	var receivedSMTPBody strings.Builder
	var smtpDone sync.WaitGroup
	smtpDone.Add(1)
	go func() {
		defer smtpDone.Done()
		rawConn, acceptErr := ln.Accept()
		if acceptErr != nil {
			return
		}
		defer rawConn.Close()
		serveMockSTARTTLSSMTP(rawConn, cert, &receivedSMTPBody)
	}()

	_, portStr, _ := net.SplitHostPort(ln.Addr().String())
	var port int
	for _, ch := range portStr {
		port = port*10 + int(ch-'0')
	}
	sm := NewSMTPMailer("127.0.0.1", port, "smtpuser", "smtppass123", "VPro <noreply@boostao.ca>", true)
	sm.tlsConfig = &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12}
	if err := sm.SendPasswordReset(context.Background(), "user@example.com", "Ada", "WXYZ6789", 30*time.Minute); err != nil {
		t.Fatalf("SMTPMailer STARTTLS failed: %v", err)
	}
	smtpDone.Wait()
	if !strings.Contains(receivedSMTPBody.String(), "WXYZ6789") {
		t.Fatalf("expected reset code in SMTP message, got:\n%s", receivedSMTPBody.String())
	}
}

func generateSelfSignedLoopbackCert(t *testing.T) tls.Certificate {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{
		Certificate: [][]byte{der},
		PrivateKey:  priv,
	}
}

func serveMockSTARTTLSSMTP(conn net.Conn, cert tls.Certificate, bodyOut *strings.Builder) {
	writeLine := func(c net.Conn, line string) {
		_, _ = c.Write([]byte(line + "\r\n"))
	}
	writeLine(conn, "220 localhost ESMTP test")
	rdr := bufio.NewReader(conn)
	inData := false
	for {
		line, err := rdr.ReadString('\n')
		if err != nil {
			return
		}
		trimmed := strings.TrimRight(line, "\r\n")
		if inData {
			if trimmed == "." {
				inData = false
				writeLine(conn, "250 OK")
				continue
			}
			bodyOut.WriteString(line)
			continue
		}
		upper := strings.ToUpper(trimmed)
		switch {
		case strings.HasPrefix(upper, "EHLO"):
			writeLine(conn, "250-localhost")
			writeLine(conn, "250-STARTTLS")
			writeLine(conn, "250 AUTH PLAIN")
		case upper == "STARTTLS":
			writeLine(conn, "220 Ready to start TLS")
			tlsConn := tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{cert}})
			if err := tlsConn.Handshake(); err != nil {
				return
			}
			conn = tlsConn
			rdr = bufio.NewReader(conn)
		case strings.HasPrefix(upper, "AUTH "):
			writeLine(conn, "235 Authentication successful")
		case strings.HasPrefix(upper, "MAIL FROM:"):
			writeLine(conn, "250 OK")
		case strings.HasPrefix(upper, "RCPT TO:"):
			writeLine(conn, "250 OK")
		case upper == "DATA":
			writeLine(conn, "354 End data with <CR><LF>.<CR><LF>")
			inData = true
		case upper == "QUIT":
			writeLine(conn, "221 Bye")
			return
		default:
			writeLine(conn, "250 OK")
		}
	}
}

func TestRateLimiterSlidingWindowAndBoundedPruning(t *testing.T) {
	clock := newFakeClock(time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC))
	rl := NewRateLimiter(5, 10*time.Second, clock.Now)
	rule := RateLimitRule{MaxRequests: 2, Window: time.Minute}

	if ok, _ := rl.Allow("login:ip:1.2.3.4", rule); !ok {
		t.Fatal("1st attempt should pass")
	}
	if ok, _ := rl.Allow("login:ip:1.2.3.4", rule); !ok {
		t.Fatal("2nd attempt should pass")
	}
	if ok, wait := rl.Allow("login:ip:1.2.3.4", rule); ok || wait <= 0 {
		t.Fatalf("3rd attempt should be rate-limited, ok=%v wait=%v", ok, wait)
	}

	// Advance past sliding window -> allowed again.
	clock.Advance(61 * time.Second)
	if ok, _ := rl.Allow("login:ip:1.2.3.4", rule); !ok {
		t.Fatal("attempt after sliding window should pass")
	}

	// Bounded key eviction under IP flood.
	for i := 0; i < 20; i++ {
		_, _ = rl.Allow("flood:ip:"+string(rune('a'+i)), rule)
	}
	if count := rl.BucketCount(); count > 5 {
		t.Fatalf("expected bucket count <= maxKeys(5), got %d", count)
	}

	// Stale pruning clears expired entries.
	clock.Advance(2 * time.Minute)
	_, _ = rl.Allow("fresh:ip:9.9.9.9", rule)
	if count := rl.BucketCount(); count != 1 {
		t.Fatalf("expected stale keys pruned leaving only 1 fresh key, got %d", count)
	}

	// ExtractClientIP trusts proxy headers only from loopback/private peer.
	reqProxy := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	reqProxy.RemoteAddr = "172.18.0.2:44321"
	reqProxy.Header.Set("X-Real-IP", "203.0.113.55")
	if got := ExtractClientIP(reqProxy); got != "203.0.113.55" {
		t.Fatalf("expected trusted proxy X-Real-IP 203.0.113.55, got %q", got)
	}

	reqDirect := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	reqDirect.RemoteAddr = "198.51.100.77:12345"
	reqDirect.Header.Set("X-Real-IP", "203.0.113.99")
	if got := ExtractClientIP(reqDirect); got != "198.51.100.77" {
		t.Fatalf("expected spoofed X-Real-IP ignored for public peer, got %q", got)
	}
}

func TestAuthLifecycleEndpointsAndLiveDBChecks(t *testing.T) {
	srv, store, mailer, clock := newTestAuthServer(t, nil)

	// 1. GET /api/auth/public-key
	pkRec := doJSONReq(t, srv, http.MethodGet, "/api/auth/public-key", "", nil)
	if pkRec.Code != http.StatusOK {
		t.Fatalf("public-key expected 200, got %d: %s", pkRec.Code, pkRec.Body.String())
	}
	pkResp := decodeJSON[struct {
		Kid       string `json:"kid"`
		Alg       string `json:"alg"`
		PublicKey string `json:"publicKey"`
	}](t, pkRec)
	if pkResp.Alg != "EdDSA" || pkResp.Kid == "" {
		t.Fatalf("unexpected public-key payload: %+v", pkResp)
	}
	rawPub, err := base64.StdEncoding.DecodeString(pkResp.PublicKey)
	if err != nil || len(rawPub) != ed25519.PublicKeySize {
		t.Fatalf("expected 32-byte base64 publicKey, err=%v len=%d", err, len(rawPub))
	}

	// 2. Register short password -> 400 bad_request
	badPwRec := doJSONReq(t, srv, http.MethodPost, "/api/auth/register", "", map[string]any{
		"email":       "short@example.com",
		"displayName": "Short Pw",
		"password":    "short123",
	})
	if badPwRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for short password, got %d", badPwRec.Code)
	}
	if errResp := decodeJSON[ErrorResponse](t, badPwRec); errResp.Code != ErrCodeBadRequest {
		t.Fatalf("expected code bad_request, got %+v", errResp)
	}

	// 3. Register bootstrap admin (case-insensitive) -> 201 custodian
	adminRec := doJSONReq(t, srv, http.MethodPost, "/api/auth/register", "", map[string]any{
		"email":       "  WILL.ADMIN@GOV.BC.CA ",
		"displayName": "Will MacKenzie",
		"password":    "SuperSecurePassword123!",
		"machineId":   "mac-will-01",
		"deviceLabel": "Will Workstation",
	})
	if adminRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 for admin register, got %d: %s", adminRec.Code, adminRec.Body.String())
	}
	adminAuth := decodeJSON[AuthResponse](t, adminRec)
	if adminAuth.User.Email != "will.admin@gov.bc.ca" || adminAuth.User.Role != RoleCustodian {
		t.Fatalf("expected bootstrap admin custodian, got %+v", adminAuth.User)
	}
	if adminAuth.PublicKey != pkResp.PublicKey || adminAuth.Kid != pkResp.Kid {
		t.Fatalf("AuthResponse key mismatch with /public-key")
	}
	// Independently verify JWT using raw public key from /api/auth/public-key.
	claims, err := VerifyAccessTokenWithKey(adminAuth.AccessToken, ed25519.PublicKey(rawPub), pkResp.Kid, clock.Now())
	if err != nil || claims.Role != RoleCustodian || claims.Mid != "mac-will-01" {
		t.Fatalf("independent JWT verify failed: claims=%+v err=%v", claims, err)
	}

	// 4. Duplicate email -> 409 email_exists
	dupRec := doJSONReq(t, srv, http.MethodPost, "/api/auth/register", "", map[string]any{
		"email":       "will.admin@gov.bc.ca",
		"displayName": "Dup",
		"password":    "AnotherValidPass123!",
	})
	if dupRec.Code != http.StatusConflict || decodeJSON[ErrorResponse](t, dupRec).Code != ErrCodeEmailExists {
		t.Fatalf("expected 409 email_exists, got %d %s", dupRec.Code, dupRec.Body.String())
	}

	// 5. Register normal ecologist -> 201 viewer
	userRec := doJSONReq(t, srv, http.MethodPost, "/api/auth/register", "", map[string]any{
		"email":       "field.ecologist@example.com",
		"displayName": "Field Ecologist",
		"password":    "FieldPassword1234!",
		"machineId":   "laptop-field-7",
		"deviceLabel": "Field Toughbook",
	})
	if userRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 for viewer register, got %d: %s", userRec.Code, userRec.Body.String())
	}
	userAuth := decodeJSON[AuthResponse](t, userRec)
	if userAuth.User.Role != RoleViewer {
		t.Fatalf("expected default role viewer, got %q", userAuth.User.Role)
	}

	// 6. GET /api/auth/me
	meRec := doJSONReq(t, srv, http.MethodGet, "/api/auth/me", userAuth.AccessToken, nil)
	if meRec.Code != http.StatusOK {
		t.Fatalf("GET /me expected 200, got %d: %s", meRec.Code, meRec.Body.String())
	}
	meBody := decodeJSON[struct {
		User AuthUser `json:"user"`
	}](t, meRec)
	if meBody.User.ID != userAuth.User.ID {
		t.Fatalf("unexpected /me user: %+v", meBody.User)
	}

	// 7. Viewer cannot access admin endpoints -> 403 forbidden
	forbRec := doJSONReq(t, srv, http.MethodGet, "/api/auth/admin/users", userAuth.AccessToken, nil)
	if forbRec.Code != http.StatusForbidden || decodeJSON[ErrorResponse](t, forbRec).Code != ErrCodeForbidden {
		t.Fatalf("expected 403 forbidden for viewer on /admin/users, got %d %s", forbRec.Code, forbRec.Body.String())
	}

	// 8. Admin lists users with query filter
	listRec := doJSONReq(t, srv, http.MethodGet, "/api/auth/admin/users?q=Field", adminAuth.AccessToken, nil)
	if listRec.Code != http.StatusOK {
		t.Fatalf("admin list users failed: %d %s", listRec.Code, listRec.Body.String())
	}
	listResp := decodeJSON[struct {
		Users []AuthUser `json:"users"`
	}](t, listRec)
	if len(listResp.Users) != 1 || listResp.Users[0].Email != "field.ecologist@example.com" {
		t.Fatalf("unexpected filtered users: %+v", listResp.Users)
	}

	// 9. Admin cannot demote self or disable self
	selfDemote := doJSONReq(t, srv, http.MethodPatch, "/api/auth/admin/users/"+adminAuth.User.ID+"/role", adminAuth.AccessToken, map[string]any{"role": "viewer"})
	if selfDemote.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on self-demotion, got %d %s", selfDemote.Code, selfDemote.Body.String())
	}
	selfDisable := doJSONReq(t, srv, http.MethodPatch, "/api/auth/admin/users/"+adminAuth.User.ID+"/status", adminAuth.AccessToken, map[string]any{"disabled": true})
	if selfDisable.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on self-disable, got %d %s", selfDisable.Code, selfDisable.Body.String())
	}

	// 10. Admin promotes viewer -> contributor; refresh picks up LIVE role & rotates token!
	promRec := doJSONReq(t, srv, http.MethodPatch, "/api/auth/admin/users/"+userAuth.User.ID+"/role", adminAuth.AccessToken, map[string]any{"role": "contributor"})
	if promRec.Code != http.StatusOK {
		t.Fatalf("promote to contributor failed: %d %s", promRec.Code, promRec.Body.String())
	}

	// Machine ID mismatch on refresh rejected.
	wrongMachRec := doJSONReq(t, srv, http.MethodPost, "/api/auth/refresh", "", map[string]any{
		"refreshToken": userAuth.RefreshToken,
		"machineId":    "wrong-machine",
	})
	if wrongMachRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on machineId mismatch, got %d", wrongMachRec.Code)
	}

	// Concurrent double-refresh race test: strictly ONE succeeds, ONE gets 401.
	var refreshSuccess atomic.Int32
	var refreshUnauth atomic.Int32
	var refreshedResp AuthResponse
	var respMu sync.Mutex
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := doJSONReq(t, srv, http.MethodPost, "/api/auth/refresh", "", map[string]any{
				"refreshToken": userAuth.RefreshToken,
				"machineId":    "laptop-field-7",
			})
			switch rec.Code {
			case http.StatusOK:
				refreshSuccess.Add(1)
				respMu.Lock()
				refreshedResp = decodeJSON[AuthResponse](t, rec)
				respMu.Unlock()
			case http.StatusUnauthorized:
				refreshUnauth.Add(1)
			default:
				t.Errorf("unexpected refresh status %d: %s", rec.Code, rec.Body.String())
			}
		}()
	}
	wg.Wait()
	if refreshSuccess.Load() != 1 || refreshUnauth.Load() != 1 {
		t.Fatalf("expected 1 success + 1 401 on concurrent refresh rotation, got ok=%d unauth=%d",
			refreshSuccess.Load(), refreshUnauth.Load())
	}
	if refreshedResp.User.Role != RoleContributor || refreshedResp.RefreshToken == userAuth.RefreshToken {
		t.Fatalf("expected rotated refresh token + live role contributor, got %+v", refreshedResp)
	}
	refClaims, err := srv.Signer().VerifyAccessToken(refreshedResp.AccessToken, clock.Now())
	if err != nil || refClaims.Role != RoleContributor || refClaims.Mid != "laptop-field-7" {
		t.Fatalf("refreshed JWT did not carry live contributor role: claims=%+v err=%v", refClaims, err)
	}

	// 11. Admin promotes user to second custodian, then demotes them back (testing live custodian check & last-custodian guard).
	toCust := doJSONReq(t, srv, http.MethodPatch, "/api/auth/admin/users/"+userAuth.User.ID+"/role", adminAuth.AccessToken, map[string]any{"role": "custodian"})
	if toCust.Code != http.StatusOK {
		t.Fatalf("promote to custodian failed: %d", toCust.Code)
	}
	// Refresh so user gets a custodian JWT.
	custRefRec := doJSONReq(t, srv, http.MethodPost, "/api/auth/refresh", "", map[string]any{
		"refreshToken": refreshedResp.RefreshToken,
		"machineId":    "laptop-field-7",
	})
	custAuth := decodeJSON[AuthResponse](t, custRefRec)
	// First admin demotes second custodian back to viewer.
	demoteRec := doJSONReq(t, srv, http.MethodPatch, "/api/auth/admin/users/"+userAuth.User.ID+"/role", adminAuth.AccessToken, map[string]any{"role": "viewer"})
	if demoteRec.Code != http.StatusOK {
		t.Fatalf("demote second custodian failed: %d %s", demoteRec.Code, demoteRec.Body.String())
	}
	// Second user's unexpired custodian JWT MUST STILL FAIL live DB custodian check!
	staleAdminRec := doJSONReq(t, srv, http.MethodGet, "/api/auth/admin/users", custAuth.AccessToken, nil)
	if staleAdminRec.Code != http.StatusForbidden {
		t.Fatalf("expected live DB custodian check to reject demoted user with 403, got %d", staleAdminRec.Code)
	}

	// 12. Admin disables user -> revokes all active refresh tokens, blocks refresh, blocks /me, blocks login!
	disableRec := doJSONReq(t, srv, http.MethodPatch, "/api/auth/admin/users/"+userAuth.User.ID+"/status", adminAuth.AccessToken, map[string]any{"disabled": true})
	if disableRec.Code != http.StatusOK {
		t.Fatalf("disable user failed: %d %s", disableRec.Code, disableRec.Body.String())
	}
	if active := store.ActiveRefreshTokenCount(userAuth.User.ID); active != 0 {
		t.Fatalf("expected 0 active refresh tokens after disable, got %d", active)
	}
	disRefresh := doJSONReq(t, srv, http.MethodPost, "/api/auth/refresh", "", map[string]any{
		"refreshToken": custAuth.RefreshToken,
		"machineId":    "laptop-field-7",
	})
	if disRefresh.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for revoked token of disabled user, got %d", disRefresh.Code)
	}
	disMe := doJSONReq(t, srv, http.MethodGet, "/api/auth/me", custAuth.AccessToken, nil)
	if disMe.Code != http.StatusForbidden || decodeJSON[ErrorResponse](t, disMe).Code != ErrCodeAccountDisabled {
		t.Fatalf("expected 403 account_disabled on /me, got %d %s", disMe.Code, disMe.Body.String())
	}
	disLogin := doJSONReq(t, srv, http.MethodPost, "/api/auth/login", "", map[string]any{
		"email":    "field.ecologist@example.com",
		"password": "FieldPassword1234!",
	})
	if disLogin.Code != http.StatusForbidden || decodeJSON[ErrorResponse](t, disLogin).Code != ErrCodeAccountDisabled {
		t.Fatalf("expected 403 account_disabled on /login, got %d %s", disLogin.Code, disLogin.Body.String())
	}

	// Re-enable user and test login + logout + forgot/reset password flow.
	enableRec := doJSONReq(t, srv, http.MethodPatch, "/api/auth/admin/users/"+userAuth.User.ID+"/status", adminAuth.AccessToken, map[string]any{"disabled": false})
	if enableRec.Code != http.StatusOK {
		t.Fatalf("re-enable user failed: %d", enableRec.Code)
	}
	loginRec := doJSONReq(t, srv, http.MethodPost, "/api/auth/login", "", map[string]any{
		"email":       "field.ecologist@example.com",
		"password":    "FieldPassword1234!",
		"machineId":   "laptop-field-7",
		"deviceLabel": "Field Toughbook",
	})
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login after re-enable failed: %d %s", loginRec.Code, loginRec.Body.String())
	}
	sess1 := decodeJSON[AuthResponse](t, loginRec)

	// Logout revokes token.
	logoutRec := doJSONReq(t, srv, http.MethodPost, "/api/auth/logout", "", map[string]any{"refreshToken": sess1.RefreshToken})
	if logoutRec.Code != http.StatusOK {
		t.Fatalf("logout expected 200, got %d", logoutRec.Code)
	}
	postLogoutRef := doJSONReq(t, srv, http.MethodPost, "/api/auth/refresh", "", map[string]any{
		"refreshToken": sess1.RefreshToken,
		"machineId":    "laptop-field-7",
	})
	if postLogoutRef.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout, got %d", postLogoutRef.Code)
	}

	// Login again on two devices, then run forgot-password + reset-password.
	devA := decodeJSON[AuthResponse](t, doJSONReq(t, srv, http.MethodPost, "/api/auth/login", "", map[string]any{
		"email": "field.ecologist@example.com", "password": "FieldPassword1234!", "machineId": "dev-A",
	}))
	devB := decodeJSON[AuthResponse](t, doJSONReq(t, srv, http.MethodPost, "/api/auth/login", "", map[string]any{
		"email": "field.ecologist@example.com", "password": "FieldPassword1234!", "machineId": "dev-B",
	}))

	// Non-existent email returns identical generic 200 with zero emails sent.
	noEnumRec := doJSONReq(t, srv, http.MethodPost, "/api/auth/forgot-password", "", map[string]any{"email": "nobody@example.com"})
	if noEnumRec.Code != http.StatusOK || !strings.Contains(noEnumRec.Body.String(), forgotPasswordGenericMessage) {
		t.Fatalf("unexpected non-existent forgot-password response: %d %s", noEnumRec.Code, noEnumRec.Body.String())
	}
	if mailer.Count() != 0 {
		t.Fatalf("expected 0 emails for non-existent user, got %d", mailer.Count())
	}

	// Real user forgot-password sends 8-char unambiguous code.
	fpRec := doJSONReq(t, srv, http.MethodPost, "/api/auth/forgot-password", "", map[string]any{"email": "field.ecologist@example.com"})
	if fpRec.Code != http.StatusOK || !strings.Contains(fpRec.Body.String(), forgotPasswordGenericMessage) {
		t.Fatalf("unexpected forgot-password response: %d %s", fpRec.Code, fpRec.Body.String())
	}
	sent := mailer.WaitLast(t, 1)
	if len(sent.Code) != ResetCodeLength {
		t.Fatalf("expected 8-char reset code email, got %+v", sent)
	}

	// Reset password with formatted code (lowercase + hyphen) succeeds, revokes devA & devB, issues fresh session.
	hyphenCode := strings.ToLower(sent.Code[:4] + "-" + sent.Code[4:])
	resetRec := doJSONReq(t, srv, http.MethodPost, "/api/auth/reset-password", "", map[string]any{
		"email":       "field.ecologist@example.com",
		"code":        hyphenCode,
		"newPassword": "BrandNewPassword2026!",
		"machineId":   "dev-C",
		"deviceLabel": "New Laptop",
	})
	if resetRec.Code != http.StatusOK {
		t.Fatalf("reset-password expected 200, got %d: %s", resetRec.Code, resetRec.Body.String())
	}
	resetAuth := decodeJSON[AuthResponse](t, resetRec)
	if !resetAuth.User.EmailVerified {
		t.Fatal("expected emailVerified=true after password reset")
	}
	// Prior tokens devA and devB MUST be revoked.
	for _, oldTok := range []struct{ tok, mid string }{{devA.RefreshToken, "dev-A"}, {devB.RefreshToken, "dev-B"}} {
		rRec := doJSONReq(t, srv, http.MethodPost, "/api/auth/refresh", "", map[string]any{
			"refreshToken": oldTok.tok,
			"machineId":    oldTok.mid,
		})
		if rRec.Code != http.StatusUnauthorized {
			t.Fatalf("expected prior token %s revoked after reset, got %d", oldTok.mid, rRec.Code)
		}
	}
	// Replaying the same reset code fails.
	replayRec := doJSONReq(t, srv, http.MethodPost, "/api/auth/reset-password", "", map[string]any{
		"email":       "field.ecologist@example.com",
		"code":        sent.Code,
		"newPassword": "YetAnotherPassword99!",
	})
	if replayRec.Code != http.StatusBadRequest || decodeJSON[ErrorResponse](t, replayRec).Code != ErrCodeInvalidCode {
		t.Fatalf("expected 400 invalid_code on reset code replay, got %d %s", replayRec.Code, replayRec.Body.String())
	}

	// Old password fails; new password succeeds.
	if rec := doJSONReq(t, srv, http.MethodPost, "/api/auth/login", "", map[string]any{
		"email": "field.ecologist@example.com", "password": "FieldPassword1234!",
	}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected old password rejected with 401, got %d", rec.Code)
	}
	if rec := doJSONReq(t, srv, http.MethodPost, "/api/auth/login", "", map[string]any{
		"email": "field.ecologist@example.com", "password": "BrandNewPassword2026!",
	}); rec.Code != http.StatusOK {
		t.Fatalf("expected new password login 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// Verify audit trail recorded key actions.
	audits := store.AuditEvents()
	seenActions := map[string]bool{}
	for _, a := range audits {
		seenActions[a.Action] = true
	}
	for _, want := range []string{
		"user.register", "user.login", "user.logout",
		"user.forgot_password", "user.reset_password",
		"admin.update_role", "admin.update_status",
	} {
		if !seenActions[want] {
			t.Errorf("expected audit action %q in %+v", want, seenActions)
		}
	}
}

func TestPasswordResetMaxAttemptsAndExpiryAndRateLimitHTTP(t *testing.T) {
	srv, _, mailer, clock := newTestAuthServer(t, func(cfg *Config) {
		cfg.RateLimit = RateLimitConfig{
			RegisterIP:          RateLimitRule{MaxRequests: 20, Window: time.Minute},
			RegisterEmail:       RateLimitRule{MaxRequests: 20, Window: time.Minute},
			LoginIP:             RateLimitRule{MaxRequests: 2, Window: time.Minute},
			LoginEmail:          RateLimitRule{MaxRequests: 2, Window: time.Minute},
			ForgotPasswordIP:    RateLimitRule{MaxRequests: 20, Window: time.Minute},
			ForgotPasswordEmail: RateLimitRule{MaxRequests: 20, Window: time.Minute},
			ResetPasswordIP:     RateLimitRule{MaxRequests: 20, Window: time.Minute},
			ResetPasswordEmail:  RateLimitRule{MaxRequests: 20, Window: time.Minute},
		}
	})

	// Register test user.
	regRec := doJSONReq(t, srv, http.MethodPost, "/api/auth/register", "", map[string]any{
		"email":       "reset.tester@example.com",
		"displayName": "Reset Tester",
		"password":    "InitialPassword123!",
	})
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register failed: %d", regRec.Code)
	}

	// Request reset code, exhaust 5 wrong attempts, then verify real code is locked out.
	_ = doJSONReq(t, srv, http.MethodPost, "/api/auth/forgot-password", "", map[string]any{"email": "reset.tester@example.com"})
	sent1 := mailer.WaitLast(t, 1)
	for attempt := 1; attempt <= MaxResetAttempts; attempt++ {
		rec := doJSONReq(t, srv, http.MethodPost, "/api/auth/reset-password", "", map[string]any{
			"email":       "reset.tester@example.com",
			"code":        "22222222",
			"newPassword": "UpdatedPassword123!",
		})
		if rec.Code != http.StatusBadRequest || decodeJSON[ErrorResponse](t, rec).Code != ErrCodeInvalidCode {
			t.Fatalf("attempt %d: expected 400 invalid_code, got %d %s", attempt, rec.Code, rec.Body.String())
		}
	}
	// 6th attempt with the real code must fail because max 5 attempts exhausted it!
	exhaustedRec := doJSONReq(t, srv, http.MethodPost, "/api/auth/reset-password", "", map[string]any{
		"email":       "reset.tester@example.com",
		"code":        sent1.Code,
		"newPassword": "UpdatedPassword123!",
	})
	if exhaustedRec.Code != http.StatusBadRequest || decodeJSON[ErrorResponse](t, exhaustedRec).Code != ErrCodeInvalidCode {
		t.Fatalf("expected 400 invalid_code after 5 attempts, got %d %s", exhaustedRec.Code, exhaustedRec.Body.String())
	}

	// Request new reset code, advance 31m past 30m TTL -> must fail.
	_ = doJSONReq(t, srv, http.MethodPost, "/api/auth/forgot-password", "", map[string]any{"email": "reset.tester@example.com"})
	sent2 := mailer.WaitLast(t, 2)
	clock.Advance(31 * time.Minute)
	expiredRec := doJSONReq(t, srv, http.MethodPost, "/api/auth/reset-password", "", map[string]any{
		"email":       "reset.tester@example.com",
		"code":        sent2.Code,
		"newPassword": "UpdatedPassword123!",
	})
	if expiredRec.Code != http.StatusBadRequest || decodeJSON[ErrorResponse](t, expiredRec).Code != ErrCodeInvalidCode {
		t.Fatalf("expected 400 invalid_code after 30m TTL, got %d %s", expiredRec.Code, expiredRec.Body.String())
	}

	// Login rate limiting returns 429 rate_limited + Retry-After header.
	for i := 0; i < 2; i++ {
		_ = doJSONReq(t, srv, http.MethodPost, "/api/auth/login", "", map[string]any{
			"email": "reset.tester@example.com", "password": "wrongpassword123",
		})
	}
	rlRec := doJSONReq(t, srv, http.MethodPost, "/api/auth/login", "", map[string]any{
		"email": "reset.tester@example.com", "password": "wrongpassword123",
	})
	if rlRec.Code != http.StatusTooManyRequests ||
		decodeJSON[ErrorResponse](t, rlRec).Code != ErrCodeRateLimited ||
		rlRec.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 429 rate_limited with Retry-After, got %d hdr=%q body=%s",
			rlRec.Code, rlRec.Header().Get("Retry-After"), rlRec.Body.String())
	}
}

func TestRefreshToken180DayExpiryAndLastCustodianGuard(t *testing.T) {
	srv, store, _, clock := newTestAuthServer(t, nil)

	// Register sole bootstrap custodian.
	adminResp := decodeJSON[AuthResponse](t, doJSONReq(t, srv, http.MethodPost, "/api/auth/register", "", map[string]any{
		"email":       "will.admin@gov.bc.ca",
		"displayName": "Will",
		"password":    "SoleCustodianPass123!",
		"machineId":   "m1",
	}))
	// Store-level last-custodian guard prevents demoting/disabling the sole active custodian directly.
	if _, err := store.UpdateUserRole(context.Background(), adminResp.User.ID, RoleViewer, clock.Now()); !errors.Is(err, ErrLastCustodian) {
		t.Fatalf("expected ErrLastCustodian on role demotion, got %v", err)
	}
	if _, err := store.UpdateUserStatus(context.Background(), adminResp.User.ID, true, clock.Now()); !errors.Is(err, ErrLastCustodian) {
		t.Fatalf("expected ErrLastCustodian on disabling sole custodian, got %v", err)
	}

	// Refresh at day 179 succeeds and slides window by another 180 days!
	clock.Advance(179 * 24 * time.Hour)
	ref1Rec := doJSONReq(t, srv, http.MethodPost, "/api/auth/refresh", "", map[string]any{
		"refreshToken": adminResp.RefreshToken,
		"machineId":    "m1",
	})
	if ref1Rec.Code != http.StatusOK {
		t.Fatalf("expected refresh at day 179 to succeed, got %d: %s", ref1Rec.Code, ref1Rec.Body.String())
	}
	ref1 := decodeJSON[AuthResponse](t, ref1Rec)

	// Advance 181 days with no refresh -> refresh token expired!
	clock.Advance(181 * 24 * time.Hour)
	ref2Rec := doJSONReq(t, srv, http.MethodPost, "/api/auth/refresh", "", map[string]any{
		"refreshToken": ref1.RefreshToken,
		"machineId":    "m1",
	})
	if ref2Rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after 181 days without refresh, got %d", ref2Rec.Code)
	}
}

type countingResetStore struct {
	*MemoryStore
	claimed atomic.Int32
}

func (c *countingResetStore) ClaimPasswordResetAttempt(ctx context.Context, userID string, now time.Time) (PasswordReset, error) {
	r, err := c.MemoryStore.ClaimPasswordResetAttempt(ctx, userID, now)
	if err == nil {
		c.claimed.Add(1)
	}
	return r, err
}

func TestConcurrentPasswordResetMaxAttemptsRace(t *testing.T) {
	baseStore := NewMemoryStore()
	cStore := &countingResetStore{MemoryStore: baseStore}
	mailer := &mockMailer{}
	clock := newFakeClock(time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC))

	srv, err := NewServer(Config{
		Env:             "dev",
		Store:           cStore,
		Mailer:          mailer,
		Hasher:          newFastTestHasher(),
		Now:             clock.Now,
		CleanupInterval: -1,
		RateLimit: RateLimitConfig{
			RegisterIP:          RateLimitRule{MaxRequests: 100, Window: time.Minute},
			RegisterEmail:       RateLimitRule{MaxRequests: 100, Window: time.Minute},
			ForgotPasswordIP:    RateLimitRule{MaxRequests: 100, Window: time.Minute},
			ForgotPasswordEmail: RateLimitRule{MaxRequests: 100, Window: time.Minute},
			ResetPasswordIP:     RateLimitRule{MaxRequests: 100, Window: time.Minute},
			ResetPasswordEmail:  RateLimitRule{MaxRequests: 100, Window: time.Minute},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	regRec := doJSONReq(t, srv, http.MethodPost, "/api/auth/register", "", map[string]any{
		"email": "race.reset@example.com", "displayName": "Race Reset", "password": "InitialPassword123!",
	})
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register failed: %d", regRec.Code)
	}

	// 1. Fire 12 concurrent WRONG reset guesses: strictly at most MaxResetAttempts (5) may claim a slot.
	_ = doJSONReq(t, srv, http.MethodPost, "/api/auth/forgot-password", "", map[string]any{"email": "race.reset@example.com"})
	sent1 := mailer.WaitLast(t, 1)

	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := doJSONReq(t, srv, http.MethodPost, "/api/auth/reset-password", "", map[string]any{
				"email":       "race.reset@example.com",
				"code":        "22222222",
				"newPassword": "UpdatedPassword123!",
			})
			if rec.Code != http.StatusBadRequest {
				t.Errorf("expected 400 invalid_code, got %d", rec.Code)
			}
		}()
	}
	wg.Wait()
	if got := cStore.claimed.Load(); got != MaxResetAttempts {
		t.Fatalf("expected strictly %d claimed reset attempts under 12 concurrent guesses, got %d", MaxResetAttempts, got)
	}
	// Real code MUST now fail because all 5 attempts were consumed.
	afterRec := doJSONReq(t, srv, http.MethodPost, "/api/auth/reset-password", "", map[string]any{
		"email":       "race.reset@example.com",
		"code":        sent1.Code,
		"newPassword": "UpdatedPassword123!",
	})
	if afterRec.Code != http.StatusBadRequest || decodeJSON[ErrorResponse](t, afterRec).Code != ErrCodeInvalidCode {
		t.Fatalf("expected 400 invalid_code after 5 concurrent failed attempts, got %d %s", afterRec.Code, afterRec.Body.String())
	}

	// 2. Fresh reset code: 8 concurrent requests all submitting the VALID code -> strictly ONE succeeds!
	_ = doJSONReq(t, srv, http.MethodPost, "/api/auth/forgot-password", "", map[string]any{"email": "race.reset@example.com"})
	sent2 := mailer.WaitLast(t, 2)
	var okCount atomic.Int32
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := doJSONReq(t, srv, http.MethodPost, "/api/auth/reset-password", "", map[string]any{
				"email":       "race.reset@example.com",
				"code":        sent2.Code,
				"newPassword": "ConcurrentWinner123!",
			})
			if rec.Code == http.StatusOK {
				okCount.Add(1)
			} else if rec.Code != http.StatusBadRequest {
				t.Errorf("unexpected status %d: %s", rec.Code, rec.Body.String())
			}
		}()
	}
	wg.Wait()
	if okCount.Load() != 1 {
		t.Fatalf("expected strictly 1 success on 8 concurrent valid reset requests, got %d", okCount.Load())
	}
}

func TestAdminSelfGuardsRejectNonCanonicalUUIDsAndNoDisabledEnumeration(t *testing.T) {
	srv, _, _, _ := newTestAuthServer(t, nil)

	adminAuth := decodeJSON[AuthResponse](t, doJSONReq(t, srv, http.MethodPost, "/api/auth/register", "", map[string]any{
		"email": "will.admin@gov.bc.ca", "displayName": "Will", "password": "AdminPassword1234!",
	}))
	userAuth := decodeJSON[AuthResponse](t, doJSONReq(t, srv, http.MethodPost, "/api/auth/register", "", map[string]any{
		"email": "disabled.user@example.com", "displayName": "Disabled User", "password": "UserPassword1234!",
	}))

	// Uppercase & hyphenless UUID variants must still trigger self-demotion and self-disable guards.
	variants := []string{
		strings.ToUpper(adminAuth.User.ID),
		strings.ReplaceAll(adminAuth.User.ID, "-", ""),
		strings.ToUpper(strings.ReplaceAll(adminAuth.User.ID, "-", "")),
	}
	for _, variant := range variants {
		roleRec := doJSONReq(t, srv, http.MethodPatch, "/api/auth/admin/users/"+variant+"/role", adminAuth.AccessToken, map[string]any{"role": "viewer"})
		if roleRec.Code != http.StatusBadRequest {
			t.Fatalf("self-demotion with UUID variant %q expected 400, got %d: %s", variant, roleRec.Code, roleRec.Body.String())
		}
		statusRec := doJSONReq(t, srv, http.MethodPatch, "/api/auth/admin/users/"+variant+"/status", adminAuth.AccessToken, map[string]any{"disabled": true})
		if statusRec.Code != http.StatusBadRequest {
			t.Fatalf("self-disable with UUID variant %q expected 400, got %d: %s", variant, statusRec.Code, statusRec.Body.String())
		}
	}

	// Disable user and verify /api/auth/reset-password does NOT leak account_disabled prior to code verification.
	disRec := doJSONReq(t, srv, http.MethodPatch, "/api/auth/admin/users/"+userAuth.User.ID+"/status", adminAuth.AccessToken, map[string]any{"disabled": true})
	if disRec.Code != http.StatusOK {
		t.Fatalf("disable user failed: %d", disRec.Code)
	}
	resetRec := doJSONReq(t, srv, http.MethodPost, "/api/auth/reset-password", "", map[string]any{
		"email":       "disabled.user@example.com",
		"code":        "23456789",
		"newPassword": "ValidNewPassword123!",
	})
	if resetRec.Code != http.StatusBadRequest || decodeJSON[ErrorResponse](t, resetRec).Code != ErrCodeInvalidCode {
		t.Fatalf("expected 400 invalid_code (no disabled enumeration) on reset-password, got %d %s", resetRec.Code, resetRec.Body.String())
	}

	// Oversized password (>1024 bytes) gives accurate max-length message rather than "< 10 chars".
	hugePwRec := doJSONReq(t, srv, http.MethodPost, "/api/auth/register", "", map[string]any{
		"email":       "hugepw@example.com",
		"displayName": "Huge PW",
		"password":    strings.Repeat("a", MaxPasswordBytes+1),
	})
	if hugePwRec.Code != http.StatusBadRequest || !strings.Contains(hugePwRec.Body.String(), "maximum 1024 bytes") {
		t.Fatalf("expected distinct max-password-length error, got %d %s", hugePwRec.Code, hugePwRec.Body.String())
	}
}

func TestXForwardedForSpoofingLRUAndOversizedLoginEmailGuard(t *testing.T) {
	// 1. Rightmost non-private X-Forwarded-For prevents leftmost IP spoofing.
	cases := []struct {
		xff  string
		want string
	}{
		{"198.51.100.1, 203.0.113.9", "203.0.113.9"},
		{"198.51.100.1, 203.0.113.9, 10.0.0.5", "203.0.113.9"},
		{"10.0.0.1, 10.0.0.2", "10.0.0.2"},
		{"garbage, 203.0.113.42", "203.0.113.42"},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
		req.RemoteAddr = "172.18.0.2:44321"
		req.Header.Set("X-Forwarded-For", tc.xff)
		if got := ExtractClientIP(req); got != tc.want {
			t.Errorf("X-Forwarded-For %q: got %q, want %q", tc.xff, got, tc.want)
		}
	}

	// 2. O(1) LRU eviction evicts least-recently-used key when full, and oversized keys are bounded.
	clock := newFakeClock(time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC))
	rl := NewRateLimiter(3, time.Hour, clock.Now)
	rule := RateLimitRule{MaxRequests: 1, Window: time.Minute}
	_, _ = rl.Allow("k1", rule)
	_, _ = rl.Allow("k2", rule)
	_, _ = rl.Allow("k3", rule)
	// Touch k1 so k2 becomes the LRU tail.
	_, _ = rl.Allow("k1", rule)
	// Adding k4 must evict k2 (not k1!).
	_, _ = rl.Allow("k4", rule)
	if rl.BucketCount() != 3 {
		t.Fatalf("expected 3 buckets, got %d", rl.BucketCount())
	}
	if ok, _ := rl.Allow("k1", rule); ok {
		t.Fatal("expected recently touched k1 to remain rate-limited")
	}
	if ok, _ := rl.Allow("k2", rule); !ok {
		t.Fatal("expected LRU tail k2 to have been evicted")
	}
	longKey := "login:email:" + strings.Repeat("x", 50000)
	if norm := normalizeRateLimitKey(longKey); len(norm) > maxRateLimitKeyBytes {
		t.Fatalf("expected normalized key <= %d bytes, got %d", maxRateLimitKeyBytes, len(norm))
	}

	// 3. Oversized email in handleLogin is rejected 400 BEFORE touching RateLimiter.
	srv, _, _, _ := newTestAuthServer(t, nil)
	bigEmailRec := doJSONReq(t, srv, http.MethodPost, "/api/auth/login", "", map[string]any{
		"email":    strings.Repeat("a", 10000) + "@example.com",
		"password": "SomePassword123!",
	})
	if bigEmailRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for >254-byte login email, got %d", bigEmailRec.Code)
	}
	if count := srv.limiter.BucketCount(); count != 0 {
		t.Fatalf("expected oversized login email rejected before RateLimiter, got %d buckets", count)
	}
}

func TestRemotePGTLSPolicyHasherOverload503AndPeriodicPrune(t *testing.T) {
	// 1. Remote PostgreSQL TLS guard fails closed on sslmode=disable and redacts secrets.
	_, err := NewPGStore(context.Background(), "postgres://auth_u:UltraSecretPG99@db.example.com:5432/vpro?sslmode=disable")
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "tls") {
		t.Fatalf("expected TLS rejection for remote sslmode=disable, got %v", err)
	}
	if strings.Contains(err.Error(), "UltraSecretPG99") {
		t.Fatalf("secret leaked in PGStore TLS error: %v", err)
	}
	// Multi-host fallback with remote plaintext host also rejected.
	_, err = NewPGStore(context.Background(), "postgres://auth_u:UltraSecretPG99@127.0.0.1:5432,db.example.com:5432/vpro?sslmode=disable")
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "tls") {
		t.Fatalf("expected TLS rejection for remote fallback host, got %v", err)
	}
	// AllowInsecureDevTLS is strictly ignored in prod (still rejects remote plaintext TLS).
	_, err = NewPGStoreWithOptions(context.Background(), "postgres://auth_u:UltraSecretPG99@db.example.com:5432/vpro?sslmode=disable", PGStoreOptions{
		Env:                 "prod",
		AllowInsecureDevTLS: true,
	})
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "tls") {
		t.Fatalf("expected prod to unconditionally enforce remote TLS even with AllowInsecureDevTLS=true, got %v", err)
	}
	// AllowInsecureDevTLS=true in dev bypasses TLS check (fails later on unreachable port instead of TLS error).
	shortCtx, shortCancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer shortCancel()
	_, err = NewPGStoreWithOptions(shortCtx, "postgres://auth_u:UltraSecretPG99@192.0.2.1:1/vpro?sslmode=disable", PGStoreOptions{
		Env:                 "dev",
		AllowInsecureDevTLS: true,
	})
	if err == nil || strings.Contains(strings.ToLower(err.Error()), "tls policy") {
		t.Fatalf("expected dev AllowInsecureDevTLS=true to bypass TLS policy check, got %v", err)
	}
	if strings.Contains(err.Error(), "UltraSecretPG99") {
		t.Fatalf("secret leaked in dev PG connect error: %v", err)
	}
	// Remote sslmode=require and loopback sslmode=disable pass TLS validation.
	for _, dsn := range []string{
		"postgres://auth_u:pass@db.example.com:5432/vpro?sslmode=require",
		"postgres://auth_u:pass@127.0.0.1:5432/vpro?sslmode=disable",
		"postgres://auth_u:pass@localhost:5432/vpro?sslmode=disable",
	} {
		cfg, parseErr := pgxpool.ParseConfig(dsn)
		if parseErr != nil {
			t.Fatalf("parse %s: %v", dsn, parseErr)
		}
		if tlsErr := requirePGTLSForRemoteHost(cfg.ConnConfig); tlsErr != nil {
			t.Fatalf("expected TLS policy to allow %s, got %v", dsn, tlsErr)
		}
	}

	// 2. Default Argon2 concurrency is 2, pre-cancelled ctx fails fast, and overload returns 503 + Retry-After.
	if MaxArgon2Concurrent != 2 {
		t.Fatalf("expected default MaxArgon2Concurrent == 2, got %d", MaxArgon2Concurrent)
	}
	overloadedHasher := newFastTestHasher().WithAcquireTimeout(20 * time.Millisecond)
	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := overloadedHasher.Hash(cancelledCtx, "already-cancelled"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected immediate context.Canceled, got %v", err)
	}

	srv, store, _, clock := newTestAuthServer(t, func(cfg *Config) {
		cfg.Hasher = overloadedHasher
		cfg.CleanupInterval = 20 * time.Millisecond
	})
	// Saturate both semaphore slots.
	for i := 0; i < cap(overloadedHasher.sem); i++ {
		overloadedHasher.sem <- struct{}{}
	}
	busyRec := doJSONReq(t, srv, http.MethodPost, "/api/auth/register", "", map[string]any{
		"email": "busy@example.com", "displayName": "Busy", "password": "ValidPassword123!",
	})
	for i := 0; i < cap(overloadedHasher.sem); i++ {
		<-overloadedHasher.sem
	}
	if busyRec.Code != http.StatusServiceUnavailable || busyRec.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 503 with Retry-After when Argon2id semaphore saturated, got %d hdr=%q body=%s",
			busyRec.Code, busyRec.Header().Get("Retry-After"), busyRec.Body.String())
	}

	// 3. Periodic cleanup prunes expired refresh tokens & password resets without touching active ones.
	now := clock.Now()
	oldRevoked := now.Add(-10 * 24 * time.Hour)
	_ = store.CreateRefreshToken(context.Background(), RefreshToken{
		TokenHash: "expired-tok", UserID: "u1", CreatedAt: now.Add(-200 * 24 * time.Hour), ExpiresAt: now.Add(-time.Hour),
	})
	_ = store.CreateRefreshToken(context.Background(), RefreshToken{
		TokenHash: "old-revoked-tok", UserID: "u1", CreatedAt: now.Add(-12 * 24 * time.Hour), ExpiresAt: now.Add(100 * 24 * time.Hour), RevokedAt: &oldRevoked,
	})
	_ = store.CreateRefreshToken(context.Background(), RefreshToken{
		TokenHash: "active-tok", UserID: "u1", CreatedAt: now, ExpiresAt: now.Add(100 * 24 * time.Hour),
	})
	_ = store.CreatePasswordReset(context.Background(), PasswordReset{
		ID: "expired-reset", UserID: "u1", CodeHash: "h", CreatedAt: now.Add(-time.Hour), ExpiresAt: now.Add(-time.Minute),
	})

	// Wait briefly for the 20ms cleanup loop to prune stale rows.
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		store.mu.Lock()
		tokCount := len(store.tokens)
		resetCount := len(store.resets)
		store.mu.Unlock()
		if tokCount == 1 && resetCount == 0 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.tokens) != 1 || store.tokens["active-tok"].TokenHash != "active-tok" {
		t.Fatalf("expected only active-tok retained after prune, got %+v", store.tokens)
	}
	if len(store.resets) != 0 {
		t.Fatalf("expected expired password reset pruned, got %d", len(store.resets))
	}
}

func TestRequirePGTLSForRemoteHostChecksHostAddrAndFallbacks(t *testing.T) {
	badDSNs := []string{
		"postgres://auth:pw@auth.example.com:5432/vpro?sslmode=disable",
		"postgres://auth:pw@auth.example.com:5432/vpro?sslmode=prefer",
		"postgres://auth:pw@auth.example.com:5432/vpro?sslmode=allow",
		"postgres://auth:pw@127.0.0.1:5432,auth.example.com:5432/vpro?sslmode=disable",
		"host=localhost hostaddr=203.0.113.10 port=5432 dbname=vpro user=auth password=pw sslmode=disable",
		"host=localhost hostaddr=127.0.0.1,203.0.113.10 port=5432 dbname=vpro user=auth password=pw sslmode=disable",
		"postgres://auth:pw@[::ffff:10.0.0.5]:5432/vpro?sslmode=disable",
	}
	for _, dsn := range badDSNs {
		cfg, err := pgxpool.ParseConfig(dsn)
		if err != nil {
			t.Fatalf("ParseConfig(%q): %v", dsn, err)
		}
		if err := requirePGTLSForRemoteHost(cfg.ConnConfig); err == nil {
			t.Fatalf("expected requirePGTLSForRemoteHost to reject %q", dsn)
		}
	}

	goodDSNs := []string{
		"postgres://auth:pw@127.0.0.1:5432/vpro?sslmode=disable",
		"postgres://auth:pw@localhost:5432/vpro?sslmode=disable",
		"postgres://auth:pw@[::1]:5432/vpro?sslmode=disable",
		"host=localhost hostaddr=127.0.0.1 port=5432 dbname=vpro user=auth password=pw sslmode=disable",
		"postgres://auth:pw@auth.example.com:5432/vpro?sslmode=require",
	}
	for _, dsn := range goodDSNs {
		cfg, err := pgxpool.ParseConfig(dsn)
		if err != nil {
			t.Fatalf("ParseConfig(%q): %v", dsn, err)
		}
		if err := requirePGTLSForRemoteHost(cfg.ConnConfig); err != nil {
			t.Fatalf("expected requirePGTLSForRemoteHost to accept %q, got: %v", dsn, err)
		}
	}
}

type blockingResetMailer struct {
	started   chan struct{}
	release   chan struct{}
	delivered chan string
}

func (m *blockingResetMailer) SendPasswordReset(ctx context.Context, _, _, code string, _ time.Duration) error {
	select {
	case m.started <- struct{}{}:
	default:
	}
	select {
	case <-m.release:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case m.delivered <- code:
	default:
	}
	return nil
}

func TestForgotPasswordTimingEqualizationAndAsyncMail(t *testing.T) {
	// 1. Outbound mail timing is decoupled from HTTP response: even a blocked mailer returns 200 immediately.
	slowMailer := &blockingResetMailer{
		started:   make(chan struct{}, 1),
		release:   make(chan struct{}),
		delivered: make(chan string, 1),
	}
	overloadedHasher := NewPasswordHasher(Argon2Params{MemoryKiB: 1024, Time: 1, Threads: 1, SaltLen: 16, KeyLen: 32}, 1).WithAcquireTimeout(25 * time.Millisecond)
	srv, store, _, _ := newTestAuthServer(t, func(cfg *Config) {
		cfg.Mailer = slowMailer
		cfg.Hasher = overloadedHasher
	})

	regRec := doJSONReq(t, srv, http.MethodPost, "/api/auth/register", "", map[string]any{
		"email": "timing.user@example.com", "displayName": "Timing User", "password": "ValidPassword123!",
	})
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register failed: %d %s", regRec.Code, regRec.Body.String())
	}

	t0 := time.Now()
	fpRec := doJSONReq(t, srv, http.MethodPost, "/api/auth/forgot-password", "", map[string]any{
		"email": "timing.user@example.com",
	})
	elapsed := time.Since(t0)
	if fpRec.Code != http.StatusOK {
		t.Fatalf("forgot-password expected 200, got %d %s", fpRec.Code, fpRec.Body.String())
	}
	if elapsed > 200*time.Millisecond {
		t.Fatalf("forgot-password waited on slow outbound mailer (%v)", elapsed)
	}

	select {
	case <-slowMailer.started:
	case <-time.After(time.Second):
		t.Fatal("expected async reset mailer goroutine to start")
	}
	close(slowMailer.release)
	select {
	case code := <-slowMailer.delivered:
		if len(code) != ResetCodeLength {
			t.Fatalf("expected %d-char reset code, got %q", ResetCodeLength, code)
		}
	case <-time.After(time.Second):
		t.Fatal("expected async reset mailer to complete delivery")
	}

	// 2. Unknown email AND disabled user MUST still invoke Argon2id work (proven via semaphore saturation -> 503).
	u, err := store.GetUserByEmail(context.Background(), "timing.user@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpdateUserStatus(context.Background(), u.ID, true, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}

	overloadedHasher.sem <- struct{}{}
	missRec := doJSONReq(t, srv, http.MethodPost, "/api/auth/forgot-password", "", map[string]any{
		"email": "nonexistent.person@example.com",
	})
	disabledRec := doJSONReq(t, srv, http.MethodPost, "/api/auth/forgot-password", "", map[string]any{
		"email": "timing.user@example.com",
	})
	<-overloadedHasher.sem

	if missRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("unknown email must run dummy Argon2id (expected 503 when saturated), got %d", missRec.Code)
	}
	if disabledRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("disabled email must run dummy Argon2id (expected 503 when saturated), got %d", disabledRec.Code)
	}
}

func TestLoadOrGenerateKeyFileConcurrentAtomicLink(t *testing.T) {
	keyPath := filepath.Join(t.TempDir(), "nested", "signing.key")
	const workers = 16
	start := make(chan struct{})
	keys := make([]ed25519.PrivateKey, workers)
	errs := make([]error, workers)

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			keys[idx], errs[idx] = loadOrGenerateKeyFile(keyPath)
		}(i)
	}
	close(start)
	wg.Wait()

	var winner ed25519.PrivateKey
	for i := 0; i < workers; i++ {
		if errs[i] != nil {
			t.Fatalf("worker %d failed atomic key init: %v", i, errs[i])
		}
		if len(keys[i]) != ed25519.PrivateKeySize {
			t.Fatalf("worker %d returned invalid key length %d", i, len(keys[i]))
		}
		if i == 0 {
			winner = keys[i]
		} else if !bytes.Equal(keys[i], winner) {
			t.Fatalf("worker %d observed divergent signing key", i)
		}
	}
}
