package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mapLookup(env map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := env[k]
		return v, ok
	}
}

func TestLoadSyncConfigDefaultsAndIdleMode(t *testing.T) {
	cfg, err := LoadSyncConfig(mapLookup(map[string]string{}))
	if err != nil {
		t.Fatalf("LoadSyncConfig empty failed: %v", err)
	}
	if cfg.Configured() {
		t.Fatal("expected idle mode when VPRO_CLOUD_PG_CONTRIB_DSN is unset")
	}
	if cfg.ListenAddr != ":8081" || cfg.Env != "dev" {
		t.Fatalf("unexpected defaults: listen=%q env=%q", cfg.ListenAddr, cfg.Env)
	}
	if cfg.AuthPublicKeyURL != defaultAuthPublicKeyURL {
		t.Fatalf("expected default pubkey URL %q, got %q", defaultAuthPublicKeyURL, cfg.AuthPublicKeyURL)
	}
	if cfg.ContribMaxConns != 4 || cfg.CustodianMaxConns != 2 {
		t.Fatalf("unexpected pool defaults: contrib=%d cust=%d", cfg.ContribMaxConns, cfg.CustodianMaxConns)
	}
}

func TestLoadSyncConfigRejectsInsecureTLSInProd(t *testing.T) {
	_, err := LoadSyncConfig(mapLookup(map[string]string{
		"VPRO_WEB_ENV":                     "prod",
		"VPRO_CLOUD_ALLOW_INSECURE_PG_TLS": "1",
	}))
	if err == nil {
		t.Fatal("expected VPRO_CLOUD_ALLOW_INSECURE_PG_TLS=1 on prod to fail")
	}

	_, err = LoadSyncConfig(mapLookup(map[string]string{
		"VPRO_SYNC_ENV":                   "prod",
		"VPRO_AUTH_ALLOW_INSECURE_PG_TLS": "true",
	}))
	if err == nil {
		t.Fatal("expected VPRO_AUTH_ALLOW_INSECURE_PG_TLS=true on prod to fail")
	}
}

func TestLoadSyncConfigAuthFallbackPoolClampingAndZeroSigningKey(t *testing.T) {
	lookedUp := map[string]bool{}
	raw := map[string]string{
		"VPRO_CLOUD_PG_CONTRIB_DSN":         "postgres://c:pw1@127.0.0.1:5432/bec?sslmode=disable",
		"VPRO_CLOUD_PG_CUSTODIAN_DSN":       "postgres://k:pw2@127.0.0.1:5432/bec?sslmode=disable",
		"VPRO_CLOUD_PG_CONTRIB_MAX_CONNS":   "50",
		"VPRO_CLOUD_PG_CUSTODIAN_MAX_CONNS": "10",
		"VPRO_AUTH_PG_DSN":                  "postgres://a:pw3@127.0.0.1:5432/auth?sslmode=disable",
		"VPRO_AUTH_SIGNING_KEY":             "MUST_NEVER_BE_READ",
	}
	cfg, err := LoadSyncConfig(func(k string) (string, bool) {
		lookedUp[k] = true
		v, ok := raw[k]
		return v, ok
	})
	if err != nil {
		t.Fatalf("LoadSyncConfig failed: %v", err)
	}
	if lookedUp["VPRO_AUTH_SIGNING_KEY"] || lookedUp["VPRO_AUTH_SIGNING_KEY_FILE"] {
		t.Fatal("vpro-sync must NEVER read VPRO_AUTH_SIGNING_KEY or VPRO_AUTH_SIGNING_KEY_FILE")
	}
	if cfg.AuthROPGDSN != raw["VPRO_AUTH_PG_DSN"] {
		t.Fatalf("expected VPRO_AUTH_RO_PG_DSN fallback to VPRO_AUTH_PG_DSN, got %q", cfg.AuthROPGDSN)
	}
	if cfg.ContribMaxConns != 4 || cfg.CustodianMaxConns != 2 {
		t.Fatalf("expected pool caps clamped to 4/2, got %d/%d", cfg.ContribMaxConns, cfg.CustodianMaxConns)
	}
	secrets := strings.Join(cfg.RedactSecrets(), ",")
	for _, want := range []string{"pw1", "pw2", "pw3"} {
		if !strings.Contains(secrets, want) {
			t.Fatalf("expected password %q in RedactSecrets", want)
		}
	}

	// Missing auth DSN when contrib DSN is set must error cleanly.
	_, err = LoadSyncConfig(mapLookup(map[string]string{
		"VPRO_CLOUD_PG_CONTRIB_DSN": "postgres://c:pw1@127.0.0.1:5432/bec?sslmode=disable",
	}))
	if err == nil {
		t.Fatal("expected error when VPRO_CLOUD_PG_CONTRIB_DSN is set without VPRO_AUTH_RO_PG_DSN / VPRO_AUTH_PG_DSN")
	}
}

func TestBuildSyncServerIdleModeHealthyAnd503(t *testing.T) {
	cfg, err := LoadSyncConfig(mapLookup(map[string]string{}))
	if err != nil {
		t.Fatalf("LoadSyncConfig: %v", err)
	}
	rt, err := BuildSyncServer(context.Background(), cfg)
	if err != nil {
		t.Fatalf("BuildSyncServer idle: %v", err)
	}
	defer rt.Close()

	rec := httptest.NewRecorder()
	rt.Server.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"mode":"idle"`) {
		t.Fatalf("idle /healthz expected 200 idle, got %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	rt.Server.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/cloud/v1/status", nil))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), `"service_unavailable"`) {
		t.Fatalf("idle /api/cloud/v1/status expected 503, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestBuildSyncServerConfiguredLocalhost(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadSyncConfig(mapLookup(map[string]string{
		"VPRO_CLOUD_PG_CONTRIB_DSN":   "postgres://c:pw1@127.0.0.1:5432/bec?sslmode=disable",
		"VPRO_CLOUD_PG_CUSTODIAN_DSN": "postgres://k:pw2@127.0.0.1:5432/bec?sslmode=disable",
		"VPRO_AUTH_RO_PG_DSN":         "postgres://a:pw3@127.0.0.1:5432/auth?sslmode=disable",
		"VPRO_AUTH_PUBLIC_KEY":        base64.StdEncoding.EncodeToString(pub),
		"VPRO_SYNC_TMP_DIR":           t.TempDir(),
	}))
	if err != nil {
		t.Fatalf("LoadSyncConfig: %v", err)
	}
	rt, err := BuildSyncServer(context.Background(), cfg)
	if err != nil {
		t.Fatalf("BuildSyncServer configured: %v", err)
	}
	defer rt.Close()

	rec := httptest.NewRecorder()
	rt.Server.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"configured":true`) {
		t.Fatalf("configured /healthz expected 200 configured=true, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestSweepStaleTempFiles(t *testing.T) {
	dir := t.TempDir()
	stale1 := filepath.Join(dir, "vpro-subset-123.db")
	stale2 := filepath.Join(dir, "vpro-staging-456.db-wal")
	keep := filepath.Join(dir, "other-keep.txt")
	for _, p := range []string{stale1, stale2, keep} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if removed := sweepStaleTempFiles(dir); removed != 2 {
		t.Fatalf("expected 2 stale temp files removed, got %d", removed)
	}
	for _, p := range []string{stale1, stale2} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("expected %s to be removed", p)
		}
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("expected unrelated file %s to be preserved: %v", keep, err)
	}
}
