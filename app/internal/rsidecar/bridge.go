package rsidecar

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/boostao/vpro/app/internal/sqlutil"
)

const (
	rsidecarWorkSubdir  = ".vpro_rsidecar_work"
	rsidecarHistoryName = "__VPRO_RSidecarHistory"
	rsidecarHistoryDDL  = `CREATE TABLE IF NOT EXISTS main."__VPRO_RSidecarHistory" (
		"ID" INTEGER PRIMARY KEY AUTOINCREMENT,
		"CreatedAt" TEXT NOT NULL,
		"Action" TEXT NOT NULL,
		"DetailsJSON" TEXT NOT NULL
	)`
)

// RuntimeOptions configures optional path discovery overrides for out-of-process R and Quarto execution.
type RuntimeOptions struct {
	RscriptPath string
	QuartoPath  string
	WorkRootDir string
	DataDir     string
	LookupEnv   func(string) (string, bool)
}

// RPackageStatus reports installation and version status for a single R package.
type RPackageStatus struct {
	Name      string `json:"name"`
	Installed bool   `json:"installed"`
	Version   string `json:"version"`
	Required  bool   `json:"required"`
}

// RRuntimeStatus reports local Rscript, Quarto CLI, and BEC_R/climr package readiness.
type RRuntimeStatus struct {
	Available          bool             `json:"available"`
	RscriptPath        string           `json:"rscriptPath"`
	RVersion           string           `json:"rVersion"`
	RVersionFull       string           `json:"rVersionFull"`
	Platform           string           `json:"platform"`
	QuartoAvailable    bool             `json:"quartoAvailable"`
	QuartoPath         string           `json:"quartoPath"`
	QuartoVersion      string           `json:"quartoVersion"`
	ClimrCachePath     string           `json:"climrCachePath"`
	ClimrRastersCached bool             `json:"climrRastersCached"`
	ReadyForClimate    bool             `json:"readyForClimate"`
	ReadyForClustering bool             `json:"readyForClustering"`
	ReadyForQuarto     bool             `json:"readyForQuarto"`
	MissingRequired    []string         `json:"missingRequired"`
	Packages           []RPackageStatus `json:"packages"`
	SetupInstructions  []string         `json:"setupInstructions"`
	DiagnosticMessage  string           `json:"diagnosticMessage,omitempty"`
}

// RscriptTestResult reports the outcome of validating a candidate or auto-detected Rscript executable.
type RscriptTestResult struct {
	OK           bool   `json:"ok"`
	ResolvedPath string `json:"resolvedPath"`
	Version      string `json:"version"`
	Message      string `json:"message"`
}

func effectiveOptions(opts ...RuntimeOptions) RuntimeOptions {
	var out RuntimeOptions
	if len(opts) > 0 {
		out = opts[0]
	}
	if out.LookupEnv == nil {
		out.LookupEnv = os.LookupEnv
	}
	return out
}

func isExecutableRegularFile(p string) bool {
	if strings.TrimSpace(p) == "" {
		return false
	}
	info, err := os.Stat(p)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	return true
}

// normalizeExplicitRscriptPath resolves user-supplied R installation directories or sibling R
// executables (e.g. R.exe, Rgui.exe, Rterm.exe, R) to the matching Rscript binary when present.
func normalizeExplicitRscriptPath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	info, err := os.Stat(trimmed)
	if err != nil {
		return trimmed
	}
	if info.IsDir() {
		dirCandidates := []string{
			filepath.Join(trimmed, "bin", "x64", "Rscript.exe"),
			filepath.Join(trimmed, "bin", "Rscript.exe"),
			filepath.Join(trimmed, "x64", "Rscript.exe"),
			filepath.Join(trimmed, "Rscript.exe"),
			filepath.Join(trimmed, "bin", "Rscript"),
			filepath.Join(trimmed, "Rscript"),
		}
		for _, c := range dirCandidates {
			if isExecutableRegularFile(c) {
				return c
			}
		}
		return trimmed
	}
	baseLower := strings.ToLower(filepath.Base(trimmed))
	switch baseLower {
	case "r.exe", "rgui.exe", "rterm.exe", "r":
		dir := filepath.Dir(trimmed)
		for _, name := range []string{"Rscript.exe", "Rscript"} {
			candidate := filepath.Join(dir, name)
			if isExecutableRegularFile(candidate) {
				return candidate
			}
		}
	}
	return trimmed
}

func windowsRInstallRoots(lookupEnv func(string) (string, bool)) []string {
	var rawRoots []string
	rawRoots = append(rawRoots, `C:\Program Files\R`)
	if lookupEnv != nil {
		if localAppData, ok := lookupEnv("LOCALAPPDATA"); ok && strings.TrimSpace(localAppData) != "" {
			rawRoots = append(rawRoots, filepath.Join(strings.TrimSpace(localAppData), "Programs", "R"))
		}
		if userProfile, ok := lookupEnv("USERPROFILE"); ok && strings.TrimSpace(userProfile) != "" {
			rawRoots = append(rawRoots, filepath.Join(strings.TrimSpace(userProfile), "AppData", "Local", "Programs", "R"))
		}
	} else if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		rawRoots = append(rawRoots, filepath.Join(strings.TrimSpace(home), "AppData", "Local", "Programs", "R"))
	}
	rawRoots = append(rawRoots, `C:\Users\Public\R`)

	seen := make(map[string]struct{}, len(rawRoots))
	out := make([]string, 0, len(rawRoots))
	for _, root := range rawRoots {
		cleaned := strings.TrimSpace(root)
		if cleaned == "" {
			continue
		}
		key := strings.ToLower(filepath.Clean(cleaned))
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, cleaned)
	}
	return out
}

func parseRVersionTuple(candidate string) []int {
	parts := strings.Split(filepath.ToSlash(candidate), "/")
	for _, seg := range parts {
		if strings.HasPrefix(seg, "R-") && len(seg) > 2 {
			verStr := seg[2:]
			chunks := strings.Split(verStr, ".")
			nums := make([]int, 0, len(chunks))
			for _, ch := range chunks {
				n, err := strconv.Atoi(ch)
				if err != nil {
					break
				}
				nums = append(nums, n)
			}
			if len(nums) > 0 {
				return nums
			}
		}
	}
	return nil
}

func sortRVersionMatchesDescending(matches []string) {
	sort.Slice(matches, func(i, j int) bool {
		vi := parseRVersionTuple(matches[i])
		vj := parseRVersionTuple(matches[j])
		if len(vi) > 0 && len(vj) > 0 {
			maxLen := len(vi)
			if len(vj) > maxLen {
				maxLen = len(vj)
			}
			for k := 0; k < maxLen; k++ {
				var a, b int
				if k < len(vi) {
					a = vi[k]
				}
				if k < len(vj) {
					b = vj[k]
				}
				if a != b {
					return a > b
				}
			}
		}
		return matches[i] > matches[j]
	})
}

func discoverRscriptCandidates(goOS string, lookupEnv func(string) (string, bool)) []string {
	var candidates []string
	if goOS == "windows" {
		for _, root := range windowsRInstallRoots(lookupEnv) {
			matchesX64, _ := filepath.Glob(filepath.Join(root, "R-*", "bin", "x64", "Rscript.exe"))
			sortRVersionMatchesDescending(matchesX64)
			candidates = append(candidates, matchesX64...)
			matchesGeneric, _ := filepath.Glob(filepath.Join(root, "R-*", "bin", "Rscript.exe"))
			sortRVersionMatchesDescending(matchesGeneric)
			candidates = append(candidates, matchesGeneric...)
		}
		return candidates
	}
	candidates = append(candidates,
		"/usr/bin/Rscript",
		"/usr/local/bin/Rscript",
		"/opt/homebrew/bin/Rscript",
	)
	optMatches, _ := filepath.Glob("/opt/R/*/bin/Rscript")
	sortRVersionMatchesDescending(optMatches)
	candidates = append(candidates, optMatches...)
	return candidates
}

func lookPathRscript(goOS string, opts RuntimeOptions, customLookup bool) string {
	if customLookup && opts.LookupEnv != nil {
		if pathVal, ok := opts.LookupEnv("PATH"); ok {
			names := []string{"Rscript"}
			if goOS == "windows" {
				names = []string{"Rscript.exe", "Rscript"}
			}
			for _, dir := range filepath.SplitList(pathVal) {
				if strings.TrimSpace(dir) == "" {
					continue
				}
				for _, name := range names {
					candidate := filepath.Join(dir, name)
					info, err := os.Stat(candidate)
					if err != nil || !info.Mode().IsRegular() {
						continue
					}
					if goOS != "windows" && info.Mode()&0o111 == 0 {
						continue
					}
					return candidate
				}
			}
			return ""
		}
	}
	if lp, err := exec.LookPath("Rscript"); err == nil && isExecutableRegularFile(lp) {
		return lp
	}
	return ""
}

func resolveRscriptBinary(opts RuntimeOptions) (string, bool, error) {
	return resolveRscriptBinaryForOS(runtime.GOOS, opts, opts.LookupEnv != nil)
}

func resolveRscriptBinaryForOS(goOS string, opts RuntimeOptions, hasExplicitLookup bool) (string, bool, error) {
	lookupEnv := opts.LookupEnv
	if lookupEnv == nil {
		lookupEnv = os.LookupEnv
	}
	if explicit := strings.TrimSpace(opts.RscriptPath); explicit != "" {
		if strings.EqualFold(explicit, "none") || strings.EqualFold(explicit, "disabled") {
			return "", true, fmt.Errorf("Rscript disabled via explicit configuration (%q)", explicit)
		}
		normalized := normalizeExplicitRscriptPath(explicit)
		if !isExecutableRegularFile(normalized) {
			return "", true, fmt.Errorf("configured Rscript binary was not found at %q", explicit)
		}
		abs, err := filepath.Abs(normalized)
		if err != nil {
			return normalized, true, nil
		}
		return abs, true, nil
	}

	if envVal, ok := lookupEnv("VPRO_RSCRIPT_PATH"); ok && strings.TrimSpace(envVal) != "" {
		trimmed := strings.TrimSpace(envVal)
		if strings.EqualFold(trimmed, "none") || strings.EqualFold(trimmed, "disabled") {
			return "", true, fmt.Errorf("Rscript disabled via VPRO_RSCRIPT_PATH=%q", trimmed)
		}
		normalized := normalizeExplicitRscriptPath(trimmed)
		if !isExecutableRegularFile(normalized) {
			return "", true, fmt.Errorf("VPRO_RSCRIPT_PATH binary was not found at %q", trimmed)
		}
		abs, err := filepath.Abs(normalized)
		if err != nil {
			return normalized, true, nil
		}
		return abs, true, nil
	}

	if lp := lookPathRscript(goOS, RuntimeOptions{LookupEnv: lookupEnv}, hasExplicitLookup); lp != "" {
		return lp, false, nil
	}

	candidates := discoverRscriptCandidates(goOS, lookupEnv)
	for _, c := range candidates {
		if isExecutableRegularFile(c) {
			return c, false, nil
		}
	}
	return "", false, errors.New("Rscript was not found on PATH or in standard R installation directories")
}

// DetectRscriptPath auto-detects an installed Rscript binary from opts.RscriptPath,
// VPRO_RSCRIPT_PATH, PATH, or standard OS installation directories (including Windows
// %LOCALAPPDATA%\Programs\R\R-*\bin\[x64\]Rscript.exe). Returns "" if none is found.
func DetectRscriptPath(opts ...RuntimeOptions) string {
	var raw RuntimeOptions
	if len(opts) > 0 {
		raw = opts[0]
	}
	hasExplicitLookup := raw.LookupEnv != nil
	p, _, err := resolveRscriptBinaryForOS(runtime.GOOS, raw, hasExplicitLookup)
	if err != nil {
		return ""
	}
	return p
}

// TestRscriptPath validates a candidate Rscript path (or auto-detects when path is empty)
// by executing `Rscript --version` with a bounded timeout.
func TestRscriptPath(path string, opts ...RuntimeOptions) RscriptTestResult {
	return TestRscriptPathContext(context.Background(), path, opts...)
}

// TestRscriptPathContext validates a candidate Rscript path (or auto-detects when path is empty)
// by executing `Rscript --version` under ctx with a bounded 10-second timeout.
func TestRscriptPathContext(ctx context.Context, path string, opts ...RuntimeOptions) RscriptTestResult {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return RscriptTestResult{OK: false, Message: err.Error()}
	}
	if !utf8.ValidString(path) || strings.ContainsRune(path, 0) {
		return RscriptTestResult{OK: false, Message: "Rscript path contains invalid characters"}
	}

	var raw RuntimeOptions
	if len(opts) > 0 {
		raw = opts[0]
	}
	hasExplicitLookup := raw.LookupEnv != nil
	if trimmed := strings.TrimSpace(path); trimmed != "" {
		raw.RscriptPath = trimmed
	}

	resolved, _, err := resolveRscriptBinaryForOS(runtime.GOOS, raw, hasExplicitLookup)
	if err != nil {
		return RscriptTestResult{OK: false, Message: err.Error()}
	}

	runCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	cmd := exec.CommandContext(runCtx, resolved, "--version")
	cmd.WaitDelay = 2 * time.Second
	var combined bytes.Buffer
	cmd.Stdout = &combined
	cmd.Stderr = &combined
	runErr := cmd.Run()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return RscriptTestResult{OK: false, ResolvedPath: resolved, Message: ctxErr.Error()}
	}

	firstLine := ""
	for _, line := range strings.Split(combined.String(), "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			firstLine = trimmed
			break
		}
	}
	if runErr != nil {
		msg := firstLine
		if msg == "" {
			msg = runErr.Error()
		}
		return RscriptTestResult{
			OK:           false,
			ResolvedPath: resolved,
			Message:      fmt.Sprintf("failed running Rscript --version: %s", msg),
		}
	}

	lower := strings.ToLower(firstLine)
	if firstLine == "" || (!strings.Contains(lower, "rscript") && !strings.Contains(lower, "r scripting") && !strings.Contains(lower, "r version")) {
		return RscriptTestResult{
			OK:           false,
			ResolvedPath: resolved,
			Message:      "executable did not report a recognized R / Rscript version",
		}
	}

	return RscriptTestResult{
		OK:           true,
		ResolvedPath: resolved,
		Version:      firstLine,
		Message:      firstLine,
	}
}

func preferWindowsQuartoExe(p string) string {
	if runtime.GOOS == "windows" {
		ext := strings.ToLower(filepath.Ext(p))
		if ext == ".cmd" || ext == ".bat" {
			exe := strings.TrimSuffix(p, filepath.Ext(p)) + ".exe"
			if isExecutableRegularFile(exe) {
				return exe
			}
		}
	}
	return p
}

func resolveSystemQuartoBinary(lookupEnv func(string) (string, bool)) string {
	if lookupEnv != nil {
		if envVal, ok := lookupEnv("VPRO_QUARTO_PATH"); ok && strings.TrimSpace(envVal) != "" {
			trimmed := strings.TrimSpace(envVal)
			if !strings.EqualFold(trimmed, "none") && !strings.EqualFold(trimmed, "disabled") && isExecutableRegularFile(trimmed) {
				if abs, err := filepath.Abs(trimmed); err == nil {
					return preferWindowsQuartoExe(abs)
				}
				return preferWindowsQuartoExe(trimmed)
			}
		}
	}
	if lp, err := exec.LookPath("quarto"); err == nil && isExecutableRegularFile(lp) {
		return preferWindowsQuartoExe(lp)
	}
	var candidates []string
	if runtime.GOOS == "windows" {
		candidates = append(candidates, `C:\Program Files\Quarto\bin\quarto.exe`)
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			candidates = append(candidates,
				filepath.Join(home, "AppData", "Local", "Programs", "Quarto", "bin", "quarto.exe"),
				filepath.Join(home, "tools", "quarto", "bin", "quarto.exe"),
			)
		}
	} else {
		candidates = append(candidates,
			"/usr/local/bin/quarto",
			"/usr/bin/quarto",
			"/opt/quarto/bin/quarto",
		)
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			candidates = append(candidates, filepath.Join(home, ".local", "bin", "quarto"))
		}
	}
	for _, c := range candidates {
		if isExecutableRegularFile(c) {
			return preferWindowsQuartoExe(c)
		}
	}
	return ""
}

func resolveQuartoBinary(opts RuntimeOptions) string {
	if explicit := strings.TrimSpace(opts.QuartoPath); explicit != "" {
		if strings.EqualFold(explicit, "none") || strings.EqualFold(explicit, "disabled") {
			return ""
		}
		if isExecutableRegularFile(explicit) {
			if abs, err := filepath.Abs(explicit); err == nil {
				return preferWindowsQuartoExe(abs)
			}
			return preferWindowsQuartoExe(explicit)
		}
		return ""
	}
	if opts.LookupEnv != nil {
		if envVal, ok := opts.LookupEnv("VPRO_QUARTO_PATH"); ok && strings.TrimSpace(envVal) != "" {
			trimmed := strings.TrimSpace(envVal)
			if strings.EqualFold(trimmed, "none") || strings.EqualFold(trimmed, "disabled") {
				return ""
			}
			if isExecutableRegularFile(trimmed) {
				if abs, err := filepath.Abs(trimmed); err == nil {
					return preferWindowsQuartoExe(abs)
				}
				return preferWindowsQuartoExe(trimmed)
			}
			return ""
		}
	}
	return resolveSystemQuartoBinary(opts.LookupEnv)
}

func hasPandocBinaryInDir(dir string) bool {
	if strings.TrimSpace(dir) == "" {
		return false
	}
	for _, name := range []string{"pandoc.exe", "pandoc"} {
		if isExecutableRegularFile(filepath.Join(dir, name)) {
			return true
		}
	}
	return false
}

func pandocOnPath(opts RuntimeOptions) bool {
	if opts.LookupEnv != nil {
		if pathVal, ok := opts.LookupEnv("PATH"); ok {
			for _, dir := range filepath.SplitList(pathVal) {
				if hasPandocBinaryInDir(dir) {
					return true
				}
			}
			return false
		}
	}
	lp, err := exec.LookPath("pandoc")
	return err == nil && isExecutableRegularFile(lp)
}

// ResolveBundledPandocDir locates Quarto's bundled pandoc directory (<quarto_bin>/tools or <quarto_root>/bin/tools)
// when RSTUDIO_PANDOC is unset and pandoc is not already on PATH, so rmarkdown::render() succeeds on Windows.
func ResolveBundledPandocDir(opts RuntimeOptions) string {
	cfg := effectiveOptions(opts)
	if val, ok := cfg.LookupEnv("RSTUDIO_PANDOC"); ok && strings.TrimSpace(val) != "" {
		return ""
	}
	if pandocOnPath(cfg) {
		return ""
	}

	var quartoCandidates []string
	if q := resolveQuartoBinary(cfg); q != "" {
		quartoCandidates = append(quartoCandidates, q)
	}
	if sysQ := resolveSystemQuartoBinary(cfg.LookupEnv); sysQ != "" && (len(quartoCandidates) == 0 || quartoCandidates[0] != sysQ) {
		quartoCandidates = append(quartoCandidates, sysQ)
	}

	var toolDirs []string
	for _, qBin := range quartoCandidates {
		resolved := qBin
		if sym, err := filepath.EvalSymlinks(qBin); err == nil && sym != "" {
			resolved = sym
		}
		binDir := filepath.Dir(resolved)
		toolDirs = append(toolDirs,
			filepath.Join(binDir, "tools"),
			filepath.Join(filepath.Dir(binDir), "bin", "tools"),
			filepath.Join(binDir, "tools", "x86_64"),
			filepath.Join(binDir, "tools", "amd64"),
			filepath.Join(binDir, "tools", "aarch64"),
			filepath.Join(binDir, "tools", "arm64"),
		)
	}
	if runtime.GOOS == "windows" {
		toolDirs = append(toolDirs,
			`C:\Program Files\Pandoc`,
			`C:\Program Files\RStudio\resources\app\bin\quarto\bin\tools`,
		)
	}
	for _, d := range toolDirs {
		if hasPandocBinaryInDir(d) {
			return d
		}
	}
	return ""
}

func defaultSetupInstructions(missingR bool, missingQuarto bool, missingPkgs []string) []string {
	var steps []string
	if missingR {
		steps = append(steps,
			"Install R (4.3 or newer) from https://cloud.r-project.org/ so Rscript is available on PATH, under C:\\Program Files\\R\\, or under %LOCALAPPDATA%\\Programs\\R\\.",
			"Alternatively configure System.RExeLocation in Settings or set VPRO_RSCRIPT_PATH to the full path of Rscript / Rscript.exe.",
		)
	}
	if len(missingPkgs) > 0 {
		quoted := make([]string, 0, len(missingPkgs))
		for _, p := range missingPkgs {
			quoted = append(quoted, fmt.Sprintf("%q", p))
		}
		steps = append(steps, fmt.Sprintf(
			"Install required R packages in R: install.packages(c(%s), repos = 'https://cloud.r-project.org')",
			strings.Join(quoted, ", "),
		))
	}
	if missingQuarto {
		steps = append(steps,
			"Optional for Quarto CLI rendering: install Quarto from https://quarto.org/docs/get-started/ (VPro falls back to R rmarkdown/knitr standalone HTML when Quarto CLI is absent).",
		)
	}
	return steps
}

func defaultRWorkRootDir(dataDir string) (string, error) {
	if cacheRoot, err := os.UserCacheDir(); err == nil && strings.TrimSpace(cacheRoot) != "" {
		candidate := filepath.Join(cacheRoot, "vpro")
		if mkErr := os.MkdirAll(candidate, 0o700); mkErr == nil {
			return candidate, nil
		}
	}
	if trimmed := strings.TrimSpace(dataDir); trimmed != "" {
		if mkErr := os.MkdirAll(trimmed, 0o700); mkErr == nil {
			return trimmed, nil
		}
	}
	if resolvedDataDir, err := sqlutil.UserDataDir(); err == nil && strings.TrimSpace(resolvedDataDir) != "" {
		if mkErr := os.MkdirAll(resolvedDataDir, 0o700); mkErr == nil {
			return resolvedDataDir, nil
		}
	}
	fallback := filepath.Join(os.TempDir(), "vpro-rsidecar")
	if err := os.MkdirAll(fallback, 0o700); err != nil {
		return "", fmt.Errorf("resolve writable R sidecar work root: %w", err)
	}
	return fallback, nil
}

func resolveSpaceFreeRTmpDir(existingTmp string) (resolvedTmp string, cleanupDir string) {
	if !strings.ContainsAny(existingTmp, " \t") {
		return existingTmp, ""
	}
	if short := tryPlatformSpaceFreePath(existingTmp); short != "" && !strings.ContainsAny(short, " \t") {
		return short, ""
	}

	candidates := []string{""}
	if runtime.GOOS == "windows" {
		if sysDrive := strings.TrimSpace(os.Getenv("SystemDrive")); sysDrive != "" {
			candidates = append(candidates, filepath.Join(sysDrive+`\`, "Temp"))
		}
		if winDir := strings.TrimSpace(os.Getenv("SystemRoot")); winDir != "" {
			candidates = append(candidates, filepath.Join(winDir, "Temp"))
		}
	} else {
		candidates = append(candidates, "/tmp", "/var/tmp")
	}
	if cacheRoot, err := os.UserCacheDir(); err == nil && strings.TrimSpace(cacheRoot) != "" {
		candidates = append(candidates, cacheRoot)
	}

	for _, root := range candidates {
		if root != "" {
			if info, err := os.Stat(root); err != nil || !info.IsDir() {
				continue
			}
		}
		created, err := os.MkdirTemp(root, "vpro-r-*")
		if err != nil {
			continue
		}
		if !strings.ContainsAny(created, " \t") {
			return created, created
		}
		if short := tryPlatformSpaceFreePath(created); short != "" && !strings.ContainsAny(short, " \t") {
			return short, created
		}
		_ = os.RemoveAll(created)
	}
	return existingTmp, ""
}

// prepareIsolatedRunDir creates a clean per-invocation work directory under baseDir/.vpro_rsidecar_work
// (defaulting to <UserCacheDir>/vpro when baseDir is empty) and returns runDir, spaceFreeTmpDir, plus cleanup closure.
func prepareIsolatedRunDir(baseDir string) (string, string, func(), error) {
	root := strings.TrimSpace(baseDir)
	if root == "" {
		resolved, err := defaultRWorkRootDir("")
		if err != nil {
			return "", "", nil, err
		}
		root = resolved
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", "", nil, fmt.Errorf("resolve absolute work root %q: %w", root, err)
	}
	parent := filepath.Join(absRoot, rsidecarWorkSubdir)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return "", "", nil, fmt.Errorf("create R sidecar work parent %q: %w", parent, err)
	}
	var token [8]byte
	if _, err := rand.Read(token[:]); err != nil {
		return "", "", nil, fmt.Errorf("generate R sidecar run token: %w", err)
	}
	runToken := "run-" + hex.EncodeToString(token[:])
	runDir := filepath.Join(parent, runToken)
	tmpDir := filepath.Join(runDir, "tmp")
	if err := os.MkdirAll(tmpDir, 0700); err != nil {
		return "", "", nil, fmt.Errorf("create R sidecar run directory: %w", err)
	}

	// GNU R aborts at C startup ("Fatal error: 'R_TempDir' contains space") if TMPDIR contains whitespace.
	// Keep script/JSON/data files in runDir (even with spaces!) while ensuring R's session TMPDIR is space-free.
	resolvedTmp, altTmpCleanup := resolveSpaceFreeRTmpDir(tmpDir)
	tmpDir = resolvedTmp

	cleanup := func() {
		_ = os.RemoveAll(runDir)
		_ = os.Remove(parent)
		if altTmpCleanup != "" {
			_ = os.RemoveAll(altTmpCleanup)
		}
	}
	return runDir, tmpDir, cleanup, nil
}

func buildIsolatedChildEnv(tmpDir string) []string {
	base := os.Environ()
	filtered := make([]string, 0, len(base)+4)
	stripTmp := !strings.ContainsAny(tmpDir, " \t")
	for _, kv := range base {
		upper := strings.ToUpper(kv)
		if strings.HasPrefix(upper, "QUARTO_PRINT_STACK=") {
			continue
		}
		if stripTmp && (strings.HasPrefix(upper, "TMPDIR=") ||
			strings.HasPrefix(upper, "TEMP=") ||
			strings.HasPrefix(upper, "TMP=")) {
			continue
		}
		filtered = append(filtered, kv)
	}
	if stripTmp && tmpDir != "" {
		filtered = append(filtered,
			"TMPDIR="+tmpDir,
			"TEMP="+tmpDir,
			"TMP="+tmpDir,
		)
	}
	filtered = append(filtered, "QUARTO_PRINT_STACK=true")
	return filtered
}

func dirForOS(goOS, p string) string {
	if goOS == "windows" {
		idx := strings.LastIndexAny(p, `\/`)
		if idx <= 0 {
			return "."
		}
		if idx == 2 && p[1] == ':' {
			return p[:3]
		}
		return p[:idx]
	}
	return filepath.Dir(p)
}

// ConfigureChildREnv prepends filepath.Dir(rscriptBin) case-insensitively to PATH/Path,
// configures QUARTO_R safely per OS (omitting QUARTO_R on Windows where Quarto CLI's rBinaryPath
// drops .exe when QUARTO_R is set, relying instead on prepended Path + PATHEXT), and populates
// RSTUDIO_PANDOC when pandocDir is provided and RSTUDIO_PANDOC is unset.
func ConfigureChildREnv(baseEnv []string, goOS, rscriptBin, pandocDir string) []string {
	rBinDir := ""
	if strings.TrimSpace(rscriptBin) != "" {
		rBinDir = dirForOS(goOS, rscriptBin)
	}
	out := make([]string, 0, len(baseEnv)+4)
	pathUpdated := false
	hasRStudioPandoc := false
	hasPathExt := false
	sep := string(os.PathListSeparator)
	if goOS == "windows" {
		sep = ";"
	}

	for _, kv := range baseEnv {
		eq := strings.IndexByte(kv, '=')
		if eq <= 0 {
			out = append(out, kv)
			continue
		}
		keyUpper := strings.ToUpper(kv[:eq])
		val := kv[eq+1:]
		switch keyUpper {
		case "QUARTO_R":
			// Strip inherited QUARTO_R; non-Windows re-adds exact rscriptBin below,
			// while Windows uses prepended Path so Quarto's `where Rscript` resolves Rscript.exe.
			continue
		case "PATH":
			if rBinDir != "" && !pathUpdated {
				out = append(out, kv[:eq+1]+rBinDir+sep+val)
				pathUpdated = true
			} else {
				out = append(out, kv)
			}
		case "RSTUDIO_PANDOC":
			if strings.TrimSpace(val) != "" {
				hasRStudioPandoc = true
				out = append(out, kv)
			}
		case "PATHEXT":
			hasPathExt = true
			out = append(out, kv)
		default:
			out = append(out, kv)
		}
	}

	if rBinDir != "" && !pathUpdated {
		out = append(out, "PATH="+rBinDir)
	}
	if goOS == "windows" && !hasPathExt {
		out = append(out, "PATHEXT=.COM;.EXE;.BAT;.CMD")
	}
	if goOS != "windows" && strings.TrimSpace(rscriptBin) != "" {
		out = append(out, "QUARTO_R="+rscriptBin)
	}
	if !hasRStudioPandoc && strings.TrimSpace(pandocDir) != "" {
		out = append(out, "RSTUDIO_PANDOC="+pandocDir)
	}
	return out
}

func stageEmbeddedAsset(runDir, assetName string) (string, error) {
	raw, err := embeddedAssets.ReadFile("assets/" + assetName)
	if err != nil {
		return "", fmt.Errorf("read embedded R sidecar asset %q: %w", assetName, err)
	}
	dest := filepath.Join(runDir, assetName)
	if err := os.WriteFile(dest, raw, 0600); err != nil {
		return "", fmt.Errorf("stage R sidecar asset %q: %w", assetName, err)
	}
	return dest, nil
}

// CheckpointProjectWAL flushes pending SQLite WAL frames passively so out-of-process R/Quarto readers
// observe all committed transactions on <Project>.db.
func CheckpointProjectWAL(ctx context.Context, db *sql.DB) error {
	if ctx == nil {
		return errors.New("WAL checkpoint requires a context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if db == nil {
		return errors.New("project database handle is nil")
	}
	rows, err := db.QueryContext(ctx, "PRAGMA wal_checkpoint(PASSIVE);")
	if err != nil {
		return fmt.Errorf("checkpoint project SQLite WAL: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var busy, logFrames, checkpointed int
		if scanErr := rows.Scan(&busy, &logFrames, &checkpointed); scanErr != nil {
			break
		}
	}
	return rows.Err()
}

// executeRScriptJSON stages an embedded .R script + optional asset files, passes strict argv
// (rscriptBin, "--vanilla", scriptPath, reqPath, respPath) with zero shell interpolation,
// enforces context cancellation, and strictly validates the UTF-8 JSON response.
func executeRScriptJSON(
	ctx context.Context,
	opts RuntimeOptions,
	workBaseDir string,
	scriptAsset string,
	extraAssets []string,
	requestPayload any,
	outResponse any,
) error {
	if ctx == nil {
		return errors.New("R sidecar execution requires a non-nil context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	rscriptBin, _, err := resolveRscriptBinary(opts)
	if err != nil {
		return fmt.Errorf("R runtime unavailable: %w", err)
	}

	baseDir := strings.TrimSpace(opts.WorkRootDir)
	if baseDir == "" {
		baseDir = strings.TrimSpace(workBaseDir)
	}
	if baseDir == "" && strings.TrimSpace(opts.DataDir) != "" {
		if resolved, rErr := defaultRWorkRootDir(opts.DataDir); rErr == nil {
			baseDir = resolved
		}
	}
	runDir, tmpDir, cleanup, err := prepareIsolatedRunDir(baseDir)
	if err != nil {
		return err
	}
	defer cleanup()

	scriptPath, err := stageEmbeddedAsset(runDir, scriptAsset)
	if err != nil {
		return err
	}
	for _, extra := range extraAssets {
		if _, err := stageEmbeddedAsset(runDir, extra); err != nil {
			return err
		}
	}

	reqBytes, err := json.Marshal(requestPayload)
	if err != nil {
		return fmt.Errorf("marshal R sidecar request JSON: %w", err)
	}
	reqPath := filepath.Join(runDir, "request.json")
	respPath := filepath.Join(runDir, "response.json")
	if err := os.WriteFile(reqPath, reqBytes, 0600); err != nil {
		return fmt.Errorf("write R sidecar request file: %w", err)
	}

	cmd := exec.CommandContext(ctx, rscriptBin, "--vanilla", scriptPath, reqPath, respPath)
	cmd.Dir = runDir
	cmd.Env = ConfigureChildREnv(buildIsolatedChildEnv(tmpDir), runtime.GOOS, rscriptBin, ResolveBundledPandocDir(opts))
	cmd.WaitDelay = 2 * time.Second

	var stdoutBuf, stderrBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf

	runErr := cmd.Run()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if runErr != nil {
		stderrMsg := strings.TrimSpace(stderrBuf.String())
		if stderrMsg == "" {
			stderrMsg = strings.TrimSpace(stdoutBuf.String())
		}
		if len(stderrMsg) > 600 {
			stderrMsg = stderrMsg[:600] + "..."
		}
		return fmt.Errorf("Rscript %s failed (%v): %s", scriptAsset, runErr, stderrMsg)
	}

	respBytes, err := os.ReadFile(respPath)
	if err != nil {
		return fmt.Errorf("Rscript %s did not produce a response JSON file: %w", scriptAsset, err)
	}
	if len(bytes.TrimSpace(respBytes)) == 0 {
		return fmt.Errorf("Rscript %s produced an empty response JSON file", scriptAsset)
	}
	if !utf8.Valid(respBytes) {
		return fmt.Errorf("Rscript %s produced invalid UTF-8 response bytes", scriptAsset)
	}

	var envelope struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(respBytes, &envelope); err != nil {
		return fmt.Errorf("Rscript %s returned malformed JSON: %w", scriptAsset, err)
	}
	if !envelope.OK {
		msg := strings.TrimSpace(envelope.Error)
		if msg == "" {
			msg = "R sidecar reported ok=false"
		}
		return fmt.Errorf("Rscript %s error: %s", scriptAsset, msg)
	}

	if outResponse != nil {
		if err := json.Unmarshal(respBytes, outResponse); err != nil {
			return fmt.Errorf("decode Rscript %s response payload: %w", scriptAsset, err)
		}
	}
	return nil
}

type probeRuntimeResponse struct {
	OK                 bool             `json:"ok"`
	RVersion           string           `json:"rVersion"`
	RVersionFull       string           `json:"rVersionFull"`
	Platform           string           `json:"platform"`
	JsonliteMissing    bool             `json:"jsonliteMissing"`
	ClimrCachePath     string           `json:"climrCachePath"`
	ClimrRastersCached bool             `json:"climrRastersCached"`
	Packages           []RPackageStatus `json:"packages"`
}

// DetectRRuntime probes Rscript, Quarto CLI, and required BEC_R/climr packages without ever crashing
// when R or Quarto is absent on a user workstation.
func DetectRRuntime(ctx context.Context, opts ...RuntimeOptions) (*RRuntimeStatus, error) {
	if ctx == nil {
		return nil, errors.New("DetectRRuntime requires a non-nil context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	cfg := effectiveOptions(opts...)
	status := &RRuntimeStatus{
		MissingRequired:   []string{},
		Packages:          []RPackageStatus{},
		SetupInstructions: []string{},
	}

	// Probe Quarto CLI first (independent of Rscript)
	if quartoBin := resolveQuartoBinary(cfg); quartoBin != "" {
		qCmd := exec.CommandContext(ctx, quartoBin, "--version")
		qCmd.WaitDelay = 2 * time.Second
		var qOut bytes.Buffer
		qCmd.Stdout = &qOut
		qCmd.Stderr = &qOut
		if qErr := qCmd.Run(); qErr == nil {
			status.QuartoAvailable = true
			status.QuartoPath = quartoBin
			status.QuartoVersion = strings.TrimSpace(strings.Split(strings.TrimSpace(qOut.String()), "\n")[0])
		} else if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
	}

	rscriptBin, _, rErr := resolveRscriptBinary(cfg)
	if rErr != nil {
		status.Available = false
		status.DiagnosticMessage = rErr.Error()
		status.MissingRequired = []string{"Rscript", "vegan", "vegclust", "DBI", "RSQLite", "data.table", "jsonlite", "knitr", "rmarkdown"}
		status.SetupInstructions = defaultSetupInstructions(true, !status.QuartoAvailable, []string{
			"vegan", "vegclust", "climr", "DBI", "RSQLite", "data.table", "jsonlite", "knitr", "rmarkdown",
		})
		return status, nil
	}

	status.RscriptPath = rscriptBin
	var probe probeRuntimeResponse
	err := executeRScriptJSON(ctx, cfg, "", "probe_runtime.R", nil, map[string]any{"probe": true}, &probe)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, err
		}
		status.Available = false
		status.DiagnosticMessage = err.Error()
		status.SetupInstructions = defaultSetupInstructions(true, !status.QuartoAvailable, nil)
		return status, nil
	}

	status.Available = true
	status.RVersion = probe.RVersion
	status.RVersionFull = probe.RVersionFull
	status.Platform = probe.Platform
	status.ClimrCachePath = probe.ClimrCachePath
	status.ClimrRastersCached = probe.ClimrRastersCached
	if probe.Packages != nil {
		status.Packages = probe.Packages
	}

	installedMap := make(map[string]bool, len(status.Packages))
	for _, p := range status.Packages {
		installedMap[p.Name] = p.Installed
		if p.Required && !p.Installed {
			status.MissingRequired = append(status.MissingRequired, p.Name)
		}
	}
	if probe.JsonliteMissing {
		status.MissingRequired = append(status.MissingRequired, "jsonlite")
	}

	status.ReadyForClimate = installedMap["jsonlite"] && installedMap["data.table"] && installedMap["DBI"] && installedMap["RSQLite"]
	status.ReadyForClustering = status.ReadyForClimate && installedMap["vegan"] && installedMap["vegclust"]
	status.ReadyForQuarto = status.ReadyForClimate && (status.QuartoAvailable || (installedMap["knitr"] && installedMap["rmarkdown"]))
	if !status.QuartoAvailable || len(status.MissingRequired) > 0 {
		status.SetupInstructions = defaultSetupInstructions(false, !status.QuartoAvailable, status.MissingRequired)
	}
	return status, nil
}
