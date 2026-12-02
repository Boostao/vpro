// Package testfixtures resolves opt-in external oracle fixtures from the
// repository's fixtures.manifest.yml registry and optional gitignored
// fixtures.local.yml overrides.
package testfixtures

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/boostao/vpro/app/resources"
	"go.yaml.in/yaml/v3"
)

const (
	EnvFixtureDir            = "VPRO_FIXTURE_DIR"
	EnvFixturesManifest      = "VPRO_FIXTURES_MANIFEST"
	EnvFixturesFile          = "VPRO_FIXTURES_FILE"
	EnvRunOracleTests        = "VPRO_RUN_ORACLE_TESTS"
	EnvRunPrivateOracleTests = "VPRO_RUN_PRIVATE_ORACLE_TESTS"

	defaultCacheSubdir = "vpro-fixtures"
	manifestFilename   = "fixtures.manifest.yml"
	localOverridesName = "fixtures.local.yml"
)

// FixtureEntry mirrors a single entry under `fixtures:` in fixtures.manifest.yml.
type FixtureEntry struct {
	Tier       string `yaml:"tier"`
	Kind       string `yaml:"kind"`
	RelPath    string `yaml:"rel_path"`
	SourceType string `yaml:"source_type"`
	URL        string `yaml:"url"`
	ZipMember  string `yaml:"zip_member"`
	SHA256     string `yaml:"sha256"`
	WFSLayer   string `yaml:"wfs_layer,omitempty"`
	WFSLayers  string `yaml:"wfs_layers,omitempty"`
	SparsePath string `yaml:"sparse_path,omitempty"`
}

// ResolvedFixture describes the concrete location and availability of a manifest fixture key.
type ResolvedFixture struct {
	Key        string
	Path       string
	Tier       string
	Kind       string
	Source     string // "override" | "cache" | "missing"
	Exists     bool
	Overridden bool
	Entry      FixtureEntry
}

type manifestDocument struct {
	SchemaVersion      int                     `yaml:"schema_version"`
	DefaultCacheSubdir string                  `yaml:"default_cache_subdir"`
	Fixtures           map[string]FixtureEntry `yaml:"fixtures"`
}

func isTruthyEnv(name string) bool {
	val := strings.TrimSpace(os.Getenv(name))
	return val == "1" || strings.EqualFold(val, "true")
}

// OracleEnabled reports whether manifest-backed external oracle tests are opted in.
func OracleEnabled() bool {
	return isTruthyEnv(EnvRunOracleTests)
}

// PrivateOracleEnabled reports whether private/client oracle fixtures must be present.
func PrivateOracleEnabled() bool {
	return isTruthyEnv(EnvRunPrivateOracleTests)
}

func resolveHomeDir(goos string, getenv func(string) string) string {
	if goos == "windows" {
		if up := strings.TrimSpace(getenv("USERPROFILE")); up != "" {
			return up
		}
	}
	if home := strings.TrimSpace(getenv("HOME")); home != "" {
		return home
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home
}

func expandHomePath(goos, raw string, getenv func(string) string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if trimmed == "~" {
		if home := resolveHomeDir(goos, getenv); home != "" {
			return filepath.Clean(home)
		}
		return trimmed
	}
	if strings.HasPrefix(trimmed, "~/") || (goos == "windows" && strings.HasPrefix(trimmed, `~\`)) {
		home := resolveHomeDir(goos, getenv)
		if home != "" {
			rest := trimmed[2:]
			if rest == "" {
				return filepath.Clean(home)
			}
			return filepath.Clean(filepath.Join(home, rest))
		}
	}
	return filepath.Clean(trimmed)
}

func resolveCacheDir(goos string, getenv func(string) string, subdir string) string {
	if override := strings.TrimSpace(getenv(EnvFixtureDir)); override != "" {
		expanded := expandHomePath(goos, override, getenv)
		if abs, err := filepath.Abs(expanded); err == nil {
			return abs
		}
		return expanded
	}

	sub := strings.TrimSpace(subdir)
	if sub == "" {
		sub = defaultCacheSubdir
	}

	switch goos {
	case "windows":
		if localAppData := strings.TrimSpace(getenv("LOCALAPPDATA")); localAppData != "" {
			return filepath.Clean(filepath.Join(localAppData, sub))
		}
		home := resolveHomeDir(goos, getenv)
		return filepath.Clean(filepath.Join(home, "AppData", "Local", sub))
	case "darwin":
		home := resolveHomeDir(goos, getenv)
		return filepath.Clean(filepath.Join(home, "Library", "Caches", sub))
	default:
		if xdg := strings.TrimSpace(getenv("XDG_CACHE_HOME")); xdg != "" && filepath.IsAbs(xdg) {
			return filepath.Clean(filepath.Join(xdg, sub))
		}
		home := resolveHomeDir(goos, getenv)
		return filepath.Clean(filepath.Join(home, ".cache", sub))
	}
}

// CacheDir resolves the external fixture cache directory identically to scripts/setup-fixtures.py.
func CacheDir() string {
	return resolveCacheDir(runtime.GOOS, os.Getenv, defaultCacheSubdir)
}

func walkUpForManifest(start string) string {
	if strings.TrimSpace(start) == "" {
		return ""
	}
	dir, err := filepath.Abs(start)
	if err != nil {
		return ""
	}
	if info, err := os.Stat(dir); err == nil && !info.IsDir() {
		dir = filepath.Dir(dir)
	}
	for {
		candidate := filepath.Join(dir, manifestFilename)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// ManifestPath locates fixtures.manifest.yml via VPRO_FIXTURES_MANIFEST or by walking up
// from resources.RepoRoot() and the current working directory.
func ManifestPath() (string, error) {
	if envPath := strings.TrimSpace(os.Getenv(EnvFixturesManifest)); envPath != "" {
		expanded := expandHomePath(runtime.GOOS, envPath, os.Getenv)
		abs, err := filepath.Abs(expanded)
		if err != nil {
			return "", fmt.Errorf("resolve %s: %w", EnvFixturesManifest, err)
		}
		info, err := os.Stat(abs)
		if err != nil {
			return "", fmt.Errorf("%s=%q not found: %w", EnvFixturesManifest, abs, err)
		}
		if info.IsDir() {
			return "", fmt.Errorf("%s=%q is a directory, expected manifest file", EnvFixturesManifest, abs)
		}
		return abs, nil
	}

	if found := walkUpForManifest(resources.RepoRoot()); found != "" {
		return found, nil
	}
	if cwd, err := os.Getwd(); err == nil {
		if found := walkUpForManifest(cwd); found != "" {
			return found, nil
		}
	}
	return "", fmt.Errorf("could not locate %s from RepoRoot or working directory (set %s to override)", manifestFilename, EnvFixturesManifest)
}

func loadManifest(path string) (manifestDocument, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return manifestDocument{}, fmt.Errorf("read fixture manifest %s: %w", path, err)
	}
	var doc manifestDocument
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return manifestDocument{}, fmt.Errorf("parse fixture manifest %s: %w", path, err)
	}
	if doc.SchemaVersion != 1 {
		return manifestDocument{}, fmt.Errorf("fixture manifest %s has unsupported schema_version %d (expected 1)", path, doc.SchemaVersion)
	}
	if doc.Fixtures == nil {
		doc.Fixtures = map[string]FixtureEntry{}
	}
	return doc, nil
}

func resolveLocalOverridesPath(manifestPath string) string {
	if envFile := strings.TrimSpace(os.Getenv(EnvFixturesFile)); envFile != "" {
		expanded := expandHomePath(runtime.GOOS, envFile, os.Getenv)
		if abs, err := filepath.Abs(expanded); err == nil {
			return abs
		}
		return expanded
	}
	return filepath.Join(filepath.Dir(manifestPath), localOverridesName)
}

func loadLocalOverrides(path string) (map[string]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]string{}, nil
		}
		return nil, fmt.Errorf("read local fixture overrides %s: %w", path, err)
	}
	var overrides map[string]string
	if err := yaml.Unmarshal(raw, &overrides); err != nil {
		return nil, fmt.Errorf("parse local fixture overrides %s: %w", path, err)
	}
	if overrides == nil {
		overrides = map[string]string{}
	}
	return overrides, nil
}

func validateRelPath(rel string) error {
	if rel == "" || strings.ContainsRune(rel, '\x00') {
		return fmt.Errorf("invalid empty rel_path")
	}
	if strings.HasPrefix(rel, "/") || strings.Contains(rel, `\`) {
		return fmt.Errorf("unsafe rel_path %q: must use relative POSIX segments", rel)
	}
	if len(rel) >= 2 && rel[1] == ':' && ((rel[0] >= 'A' && rel[0] <= 'Z') || (rel[0] >= 'a' && rel[0] <= 'z')) {
		return fmt.Errorf("unsafe rel_path %q: drive prefix not allowed", rel)
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("unsafe rel_path %q: forbidden path segment %q", rel, seg)
		}
	}
	return nil
}

func pathMatchesKind(path, kind string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	if kind == "dir" {
		return info.IsDir()
	}
	return !info.IsDir()
}

// Resolve looks up a fixture key in fixtures.manifest.yml plus optional fixtures.local.yml
// overrides and checks whether the resolved file or directory exists on disk.
func Resolve(key string) (ResolvedFixture, error) {
	manifestPath, err := ManifestPath()
	if err != nil {
		return ResolvedFixture{}, err
	}
	doc, err := loadManifest(manifestPath)
	if err != nil {
		return ResolvedFixture{}, err
	}
	entry, ok := doc.Fixtures[key]
	if !ok {
		return ResolvedFixture{}, fmt.Errorf("unknown fixture key %q in %s", key, manifestPath)
	}
	if err := validateRelPath(entry.RelPath); err != nil {
		return ResolvedFixture{}, fmt.Errorf("fixture %q: %w", key, err)
	}

	localPath := resolveLocalOverridesPath(manifestPath)
	overrides, err := loadLocalOverrides(localPath)
	if err != nil {
		return ResolvedFixture{}, err
	}

	kind := entry.Kind
	if kind == "" {
		kind = "file"
	}

	if overrideRaw := strings.TrimSpace(overrides[key]); overrideRaw != "" {
		expanded := expandHomePath(runtime.GOOS, overrideRaw, os.Getenv)
		resolvedPath := expanded
		if !filepath.IsAbs(resolvedPath) {
			resolvedPath = filepath.Join(filepath.Dir(localPath), resolvedPath)
		}
		if abs, absErr := filepath.Abs(resolvedPath); absErr == nil {
			resolvedPath = abs
		}
		exists := pathMatchesKind(resolvedPath, kind)
		source := "missing"
		if exists {
			source = "override"
		}
		return ResolvedFixture{
			Key:        key,
			Path:       resolvedPath,
			Tier:       entry.Tier,
			Kind:       kind,
			Source:     source,
			Exists:     exists,
			Overridden: true,
			Entry:      entry,
		}, nil
	}

	cacheDir := resolveCacheDir(runtime.GOOS, os.Getenv, doc.DefaultCacheSubdir)
	resolvedPath := filepath.Join(cacheDir, filepath.FromSlash(entry.RelPath))
	exists := pathMatchesKind(resolvedPath, kind)
	source := "missing"
	if exists {
		source = "cache"
	}
	return ResolvedFixture{
		Key:        key,
		Path:       resolvedPath,
		Tier:       entry.Tier,
		Kind:       kind,
		Source:     source,
		Exists:     exists,
		Overridden: false,
		Entry:      entry,
	}, nil
}

// RequireOracle enforces the opt-in / fail-loud oracle test contract for a manifest fixture key.
func RequireOracle(t testing.TB, key string) string {
	t.Helper()
	if !OracleEnabled() {
		t.Skipf("oracle test %q skipped (set %s=1 to run manifest-backed real-archive tests)", key, EnvRunOracleTests)
		return ""
	}
	res, err := Resolve(key)
	if err != nil {
		t.Fatalf("resolve oracle fixture %q: %v", key, err)
		return ""
	}
	if res.Exists {
		return res.Path
	}
	if res.Tier == "private" && !res.Overridden && !PrivateOracleEnabled() {
		t.Skipf("private oracle fixture %q not linked in fixtures.local.yml (set %s=1 to require private fixtures)", key, EnvRunPrivateOracleTests)
		return ""
	}
	t.Fatalf("required oracle fixture %q missing at %s (run: python3 scripts/setup-fixtures.py status)", key, res.Path)
	return ""
}

// RequireOracleWithEnvFallback honors an explicitly set legacy environment variable (e.g.,
// ACCESS_EXPORT_DIR) and otherwise delegates to RequireOracle.
func RequireOracleWithEnvFallback(t testing.TB, key, legacyEnv string) string {
	t.Helper()
	if legacyEnv != "" {
		if raw := strings.TrimSpace(os.Getenv(legacyEnv)); raw != "" {
			expanded := expandHomePath(runtime.GOOS, raw, os.Getenv)
			resolvedPath := expanded
			if abs, err := filepath.Abs(expanded); err == nil {
				resolvedPath = abs
			}
			info, err := os.Stat(resolvedPath)
			if err != nil {
				t.Fatalf("legacy oracle env %s=%q for fixture %q not accessible: %v", legacyEnv, resolvedPath, key, err)
				return ""
			}
			if res, resolveErr := Resolve(key); resolveErr == nil {
				if res.Kind == "dir" && !info.IsDir() {
					t.Fatalf("legacy oracle env %s=%q for fixture %q must be a directory", legacyEnv, resolvedPath, key)
					return ""
				}
				if res.Kind == "file" && info.IsDir() {
					t.Fatalf("legacy oracle env %s=%q for fixture %q must be a file", legacyEnv, resolvedPath, key)
					return ""
				}
			}
			return resolvedPath
		}
	}
	return RequireOracle(t, key)
}
