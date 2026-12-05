package testfixtures

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type tbAbort struct{}

type recordingTB struct {
	testing.TB
	skipped bool
	failed  bool
	message string
}

func (r *recordingTB) Helper() {}

func (r *recordingTB) Skipf(format string, args ...any) {
	r.skipped = true
	r.message = fmt.Sprintf(format, args...)
	panic(tbAbort{})
}

func (r *recordingTB) Fatalf(format string, args ...any) {
	r.failed = true
	r.message = fmt.Sprintf(format, args...)
	panic(tbAbort{})
}

func runWithTB(t *testing.T, fn func(tb testing.TB) string) (got string, skipped, failed bool, msg string) {
	t.Helper()
	rec := &recordingTB{TB: t}
	func() {
		defer func() {
			if r := recover(); r != nil {
				if _, ok := r.(tbAbort); !ok {
					panic(r)
				}
			}
		}()
		got = fn(rec)
	}()
	return got, rec.skipped, rec.failed, rec.message
}

func writeSyntheticManifest(t *testing.T) (dir, manifestPath, cacheDir, localFile string) {
	t.Helper()
	dir = t.TempDir()
	cacheDir = filepath.Join(dir, "cache")
	manifestPath = filepath.Join(dir, "fixtures.manifest.yml")
	localFile = filepath.Join(dir, "fixtures.local.yml")

	content := `schema_version: 1
default_cache_subdir: vpro-fixtures
fixtures:
  sample_public_file:
    tier: public
    kind: file
    rel_path: vuser/VPro64/Sample.accdb
    source_type: zip_member
    url: http://example.invalid/VPro64.zip
    zip_member: VPro64/Sample.accdb
    sha256: 01481b94569c7172f32a812e65365f78cea5e440dd63220d91a37dade5778423
  sample_exports_dir:
    tier: access_exports
    kind: dir
    rel_path: vpro_access/VPro64_forAI
    source_type: git_sparse
  sample_private_file:
    tier: private
    kind: file
    rel_path: private/ClientMaster.accdb
    source_type: local
`
	if err := os.WriteFile(manifestPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvFixturesManifest, manifestPath)
	t.Setenv(EnvFixtureDir, cacheDir)
	t.Setenv(EnvFixturesFile, localFile)
	t.Setenv(EnvRunOracleTests, "")
	t.Setenv(EnvRunPrivateOracleTests, "")
	return dir, manifestPath, cacheDir, localFile
}

func TestRepoManifestLoadsCanonically(t *testing.T) {
	t.Setenv(EnvFixturesManifest, "")
	t.Setenv(EnvFixtureDir, t.TempDir())
	t.Setenv(EnvFixturesFile, filepath.Join(t.TempDir(), "nonexistent.local.yml"))

	manifestPath, err := ManifestPath()
	if err != nil {
		t.Fatalf("ManifestPath() failed: %v", err)
	}
	if filepath.Base(manifestPath) != "fixtures.manifest.yml" {
		t.Fatalf("unexpected manifest path: %s", manifestPath)
	}

	res, err := Resolve("vpro64_accdb")
	if err != nil {
		t.Fatalf("Resolve(vpro64_accdb) failed: %v", err)
	}
	if res.Tier != "public" || res.Kind != "file" || res.Entry.SourceType != "zip_member" {
		t.Fatalf("unexpected vpro64_accdb metadata: %+v", res)
	}
	if res.Entry.SHA256 != "01481b94569c7172f32a812e65365f78cea5e440dd63220d91a37dade5778423" {
		t.Fatalf("unexpected vpro64_accdb sha256: %q", res.Entry.SHA256)
	}

	priv, err := Resolve("becmaster_fixing_accdb")
	if err != nil {
		t.Fatalf("Resolve(becmaster_fixing_accdb) failed: %v", err)
	}
	if priv.Tier != "private" || priv.Kind != "file" || priv.Source != "missing" || priv.Exists {
		t.Fatalf("unexpected private fixture resolution: %+v", priv)
	}

	exports, err := Resolve("vpro64_for_ai")
	if err != nil {
		t.Fatalf("Resolve(vpro64_for_ai) failed: %v", err)
	}
	if exports.Tier != "access_exports" || exports.Kind != "dir" {
		t.Fatalf("unexpected vpro64_for_ai metadata: %+v", exports)
	}
}

func TestCacheDirCrossOSResolution(t *testing.T) {
	getenv := func(vals map[string]string) func(string) string {
		return func(k string) string { return vals[k] }
	}

	gotLinuxXDG := resolveCacheDir("linux", getenv(map[string]string{
		"HOME":           "/home/ecologist",
		"XDG_CACHE_HOME": "/var/cache/ecologist",
	}), "vpro-fixtures")
	if gotLinuxXDG != filepath.Clean("/var/cache/ecologist/vpro-fixtures") {
		t.Fatalf("linux XDG mismatch: %q", gotLinuxXDG)
	}

	gotLinuxDefault := resolveCacheDir("linux", getenv(map[string]string{
		"HOME":           "/home/ecologist",
		"XDG_CACHE_HOME": "relative/ignored",
	}), "vpro-fixtures")
	if gotLinuxDefault != filepath.Clean("/home/ecologist/.cache/vpro-fixtures") {
		t.Fatalf("linux default mismatch: %q", gotLinuxDefault)
	}

	gotDarwin := resolveCacheDir("darwin", getenv(map[string]string{
		"HOME": "/Users/ecologist",
	}), "vpro-fixtures")
	if gotDarwin != filepath.Clean("/Users/ecologist/Library/Caches/vpro-fixtures") {
		t.Fatalf("darwin mismatch: %q", gotDarwin)
	}

	gotOverride := resolveCacheDir("linux", getenv(map[string]string{
		"HOME":        "/home/ecologist",
		EnvFixtureDir: "~/custom-fixtures",
	}), "vpro-fixtures")
	if gotOverride != filepath.Clean("/home/ecologist/custom-fixtures") {
		t.Fatalf("VPRO_FIXTURE_DIR override mismatch: %q", gotOverride)
	}

	t.Setenv(EnvFixtureDir, "/tmp/vpro-test-fixture-cache")
	if got := CacheDir(); got != filepath.Clean("/tmp/vpro-test-fixture-cache") {
		t.Fatalf("CacheDir() env override mismatch: %q", got)
	}
}

func TestResolveCacheAndLocalOverridesAndKindCheck(t *testing.T) {
	dir, _, cacheDir, localFile := writeSyntheticManifest(t)

	// Missing initially
	res, err := Resolve("sample_public_file")
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	if res.Exists || res.Overridden || res.Source != "missing" {
		t.Fatalf("expected missing cache entry, got %+v", res)
	}

	// Create in cache -> resolves as source="cache"
	cachedPath := filepath.Join(cacheDir, "vuser", "VPro64", "Sample.accdb")
	if err := os.MkdirAll(filepath.Dir(cachedPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cachedPath, []byte("cached"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err = Resolve("sample_public_file")
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	if !res.Exists || res.Overridden || res.Source != "cache" || res.Path != cachedPath {
		t.Fatalf("expected cached resolution, got %+v", res)
	}

	// Override via fixtures.local.yml -> takes precedence over cache
	overrideFile := filepath.Join(dir, "override-sample.accdb")
	if err := os.WriteFile(overrideFile, []byte("override"), 0o644); err != nil {
		t.Fatal(err)
	}
	overrideDir := filepath.Join(dir, "exports-dir")
	if err := os.MkdirAll(overrideDir, 0o755); err != nil {
		t.Fatal(err)
	}
	localYAML := fmt.Sprintf("sample_public_file: %q\nsample_exports_dir: %q\n", overrideFile, overrideDir)
	if err := os.WriteFile(localFile, []byte(localYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err = Resolve("sample_public_file")
	if err != nil {
		t.Fatalf("Resolve override failed: %v", err)
	}
	if !res.Exists || !res.Overridden || res.Source != "override" || res.Path != overrideFile {
		t.Fatalf("expected override resolution, got %+v", res)
	}

	dirRes, err := Resolve("sample_exports_dir")
	if err != nil {
		t.Fatalf("Resolve dir override failed: %v", err)
	}
	if !dirRes.Exists || !dirRes.Overridden || dirRes.Source != "override" || dirRes.Path != overrideDir {
		t.Fatalf("expected dir override resolution, got %+v", dirRes)
	}

	// Wrong kind (file where dir expected) reports Exists=false
	wrongKindYAML := fmt.Sprintf("sample_exports_dir: %q\n", overrideFile)
	if err := os.WriteFile(localFile, []byte(wrongKindYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	dirRes, err = Resolve("sample_exports_dir")
	if err != nil {
		t.Fatalf("Resolve wrong kind failed: %v", err)
	}
	if dirRes.Exists || !dirRes.Overridden || dirRes.Source != "missing" {
		t.Fatalf("expected wrong kind to resolve as Exists=false, got %+v", dirRes)
	}

	// Unknown key returns error
	if _, err := Resolve("does_not_exist"); err == nil {
		t.Fatal("expected error for unknown fixture key")
	}
}

func TestRequireOracleGatingAndFailLoudSemantics(t *testing.T) {
	dir, _, cacheDir, localFile := writeSyntheticManifest(t)

	// 1. Default (VPRO_RUN_ORACLE_TESTS unset): skips cleanly without reading fixtures
	got, skipped, failed, msg := runWithTB(t, func(tb testing.TB) string {
		return RequireOracle(tb, "sample_public_file")
	})
	if !skipped || failed || got != "" || !strings.Contains(msg, EnvRunOracleTests) {
		t.Fatalf("expected default skip, got path=%q skipped=%v failed=%v msg=%q", got, skipped, failed, msg)
	}

	// 2. VPRO_RUN_ORACLE_TESTS=1 with missing public fixture -> FAILS LOUD
	t.Setenv(EnvRunOracleTests, "1")
	got, skipped, failed, msg = runWithTB(t, func(tb testing.TB) string {
		return RequireOracle(tb, "sample_public_file")
	})
	if skipped || !failed || got != "" || !strings.Contains(msg, "setup-fixtures.py status") {
		t.Fatalf("expected fail-loud on missing public fixture, got path=%q skipped=%v failed=%v msg=%q", got, skipped, failed, msg)
	}

	// 3. Unknown key when enabled -> FAILS LOUD
	got, skipped, failed, msg = runWithTB(t, func(tb testing.TB) string {
		return RequireOracle(tb, "totally_unknown_key")
	})
	if skipped || !failed || got != "" || !strings.Contains(msg, "unknown fixture key") {
		t.Fatalf("expected fail-loud on unknown key, got path=%q skipped=%v failed=%v msg=%q", got, skipped, failed, msg)
	}

	// 4. Present public fixture -> returns path cleanly
	cachedPath := filepath.Join(cacheDir, "vuser", "VPro64", "Sample.accdb")
	if err := os.MkdirAll(filepath.Dir(cachedPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cachedPath, []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvRunOracleTests, "true") // case-insensitive true also enables
	got, skipped, failed, msg = runWithTB(t, func(tb testing.TB) string {
		return RequireOracle(tb, "sample_public_file")
	})
	if skipped || failed || got != cachedPath {
		t.Fatalf("expected resolved public path %q, got %q skipped=%v failed=%v msg=%q", cachedPath, got, skipped, failed, msg)
	}

	// 5. Private fixture unlinked & VPRO_RUN_PRIVATE_ORACLE_TESTS unset -> SKIPS cleanly
	got, skipped, failed, msg = runWithTB(t, func(tb testing.TB) string {
		return RequireOracle(tb, "sample_private_file")
	})
	if !skipped || failed || got != "" || !strings.Contains(msg, EnvRunPrivateOracleTests) {
		t.Fatalf("expected skip on unlinked private fixture, got path=%q skipped=%v failed=%v msg=%q", got, skipped, failed, msg)
	}

	// 6. Private fixture unlinked & VPRO_RUN_PRIVATE_ORACLE_TESTS=1 -> FAILS LOUD
	t.Setenv(EnvRunPrivateOracleTests, "1")
	got, skipped, failed, msg = runWithTB(t, func(tb testing.TB) string {
		return RequireOracle(tb, "sample_private_file")
	})
	if skipped || !failed || got != "" || !strings.Contains(msg, "missing at") {
		t.Fatalf("expected fail-loud when private oracle required, got path=%q skipped=%v failed=%v msg=%q", got, skipped, failed, msg)
	}

	// 7. Private fixture explicitly overridden to a broken path -> FAILS LOUD even without VPRO_RUN_PRIVATE_ORACLE_TESTS
	t.Setenv(EnvRunPrivateOracleTests, "")
	brokenPath := filepath.Join(dir, "deleted-private.accdb")
	if err := os.WriteFile(localFile, []byte(fmt.Sprintf("sample_private_file: %q\n", brokenPath)), 0o644); err != nil {
		t.Fatal(err)
	}
	got, skipped, failed, msg = runWithTB(t, func(tb testing.TB) string {
		return RequireOracle(tb, "sample_private_file")
	})
	if skipped || !failed || got != "" || !strings.Contains(msg, brokenPath) {
		t.Fatalf("expected fail-loud on broken private override, got path=%q skipped=%v failed=%v msg=%q", got, skipped, failed, msg)
	}

	// 8. Private fixture overridden to an existing file -> succeeds
	realPrivate := filepath.Join(dir, "real-private.accdb")
	if err := os.WriteFile(realPrivate, []byte("private"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(localFile, []byte(fmt.Sprintf("sample_private_file: %q\n", realPrivate)), 0o644); err != nil {
		t.Fatal(err)
	}
	got, skipped, failed, msg = runWithTB(t, func(tb testing.TB) string {
		return RequireOracle(tb, "sample_private_file")
	})
	if skipped || failed || got != realPrivate {
		t.Fatalf("expected linked private path %q, got %q skipped=%v failed=%v msg=%q", realPrivate, got, skipped, failed, msg)
	}
}

func TestRequireOracleWithEnvFallback(t *testing.T) {
	dir, _, _, _ := writeSyntheticManifest(t)
	const legacyEnv = "VPRO_TEST_LEGACY_EXPORT_DIR"

	// When legacyEnv is unset and VPRO_RUN_ORACLE_TESTS is unset -> delegates to RequireOracle (skips)
	t.Setenv(legacyEnv, "")
	got, skipped, failed, _ := runWithTB(t, func(tb testing.TB) string {
		return RequireOracleWithEnvFallback(tb, "sample_exports_dir", legacyEnv)
	})
	if !skipped || failed || got != "" {
		t.Fatalf("expected skip when legacy env unset, got path=%q skipped=%v failed=%v", got, skipped, failed)
	}

	// When legacyEnv is explicitly set to a valid dir -> returns it even when VPRO_RUN_ORACLE_TESTS is unset
	exportDir := filepath.Join(dir, "manual-exports")
	if err := os.MkdirAll(exportDir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv(legacyEnv, exportDir)
	got, skipped, failed, msg := runWithTB(t, func(tb testing.TB) string {
		return RequireOracleWithEnvFallback(tb, "sample_exports_dir", legacyEnv)
	})
	if skipped || failed || got != exportDir {
		t.Fatalf("expected legacy env path %q, got %q skipped=%v failed=%v msg=%q", exportDir, got, skipped, failed, msg)
	}

	// When legacyEnv is explicitly set to a missing path -> FAILS LOUD
	t.Setenv(legacyEnv, filepath.Join(dir, "does-not-exist"))
	got, skipped, failed, msg = runWithTB(t, func(tb testing.TB) string {
		return RequireOracleWithEnvFallback(tb, "sample_exports_dir", legacyEnv)
	})
	if skipped || !failed || got != "" || !strings.Contains(msg, legacyEnv) {
		t.Fatalf("expected fail-loud on broken legacy env path, got path=%q skipped=%v failed=%v msg=%q", got, skipped, failed, msg)
	}
}
