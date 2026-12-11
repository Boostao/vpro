package rsidecar

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestWindowsLocalAppDataRDiscoveryAndVersionOrdering(t *testing.T) {
	tmp := t.TempDir()
	localAppData := filepath.Join(tmp, "LocalAppData")
	olderBin := filepath.Join(localAppData, "Programs", "R", "R-4.4.2", "bin", "Rscript.exe")
	newerBin := filepath.Join(localAppData, "Programs", "R", "R-4.10.0", "bin", "Rscript.exe")
	newerX64 := filepath.Join(localAppData, "Programs", "R", "R-4.10.0", "bin", "x64", "Rscript.exe")
	for _, p := range []string{olderBin, newerBin, newerX64} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("stub"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	lookup := func(key string) (string, bool) {
		switch key {
		case "LOCALAPPDATA":
			return localAppData, true
		case "PATH":
			return "", true
		default:
			return "", false
		}
	}

	got, explicit, err := resolveRscriptBinaryForOS("windows", RuntimeOptions{LookupEnv: lookup}, true)
	if err != nil {
		t.Fatalf("resolveRscriptBinaryForOS(windows) failed: %v", err)
	}
	if explicit {
		t.Fatalf("expected explicit=false for auto-detected Windows Rscript")
	}
	if got != newerX64 {
		t.Fatalf("got %q, want newest x64 Rscript %q", got, newerX64)
	}

	// Remove x64 binary; must fall back cleanly to %LOCALAPPDATA%\Programs\R\R-4.10.0\bin\Rscript.exe
	if err := os.Remove(newerX64); err != nil {
		t.Fatal(err)
	}
	gotGeneric, _, err := resolveRscriptBinaryForOS("windows", RuntimeOptions{LookupEnv: lookup}, true)
	if err != nil {
		t.Fatalf("resolveRscriptBinaryForOS(windows generic bin) failed: %v", err)
	}
	if gotGeneric != newerBin {
		t.Fatalf("got %q, want %q", gotGeneric, newerBin)
	}

	// USERPROFILE fallback when LOCALAPPDATA is unset
	userProfile := filepath.Join(tmp, "UserProfile")
	profileBin := filepath.Join(userProfile, "AppData", "Local", "Programs", "R", "R-4.5.1", "bin", "Rscript.exe")
	if err := os.MkdirAll(filepath.Dir(profileBin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(profileBin, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	profileLookup := func(key string) (string, bool) {
		switch key {
		case "USERPROFILE":
			return userProfile, true
		case "PATH":
			return "", true
		default:
			return "", false
		}
	}
	gotProfile, _, err := resolveRscriptBinaryForOS("windows", RuntimeOptions{LookupEnv: profileLookup}, true)
	if err != nil || gotProfile != profileBin {
		t.Fatalf("USERPROFILE fallback = (%q, %v), want %q", gotProfile, err, profileBin)
	}
}

func TestNormalizeExplicitRscriptPathDirectoryAndSiblingRExe(t *testing.T) {
	root := t.TempDir()
	binDir := filepath.Join(root, "R-4.5.0", "bin", "x64")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	rscriptExe := filepath.Join(binDir, "Rscript.exe")
	rExe := filepath.Join(binDir, "R.exe")
	for _, p := range []string{rscriptExe, rExe} {
		if err := os.WriteFile(p, []byte("stub"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	if got := normalizeExplicitRscriptPath(filepath.Join(root, "R-4.5.0")); got != rscriptExe {
		t.Fatalf("R root dir normalized to %q, want %q", got, rscriptExe)
	}
	if got := normalizeExplicitRscriptPath(filepath.Join(root, "R-4.5.0", "bin")); got != rscriptExe {
		t.Fatalf("R bin dir normalized to %q, want %q", got, rscriptExe)
	}
	if got := normalizeExplicitRscriptPath(rExe); got != rscriptExe {
		t.Fatalf("R.exe normalized to %q, want %q", got, rscriptExe)
	}
}

func TestDetectRscriptPathAndTestRscriptPath(t *testing.T) {
	detected := DetectRscriptPath()
	if detected == "" {
		t.Fatalf("expected DetectRscriptPath() to find local Rscript")
	}

	// Real Rscript test passes and reports version.
	res := TestRscriptPath(detected)
	if !res.OK || res.ResolvedPath == "" || res.Version == "" {
		t.Fatalf("TestRscriptPath(%q) = %+v, want OK=true with version", detected, res)
	}

	// Empty path auto-detects and succeeds.
	autoRes := TestRscriptPath("")
	if !autoRes.OK || autoRes.ResolvedPath == "" || autoRes.Version == "" {
		t.Fatalf("TestRscriptPath(\"\") = %+v, want OK=true", autoRes)
	}

	// Missing path fails cleanly without crashing.
	missingRes := TestRscriptPath("/nonexistent/vpro/Rscript")
	if missingRes.OK || missingRes.Message == "" {
		t.Fatalf("expected failure for missing Rscript path, got %+v", missingRes)
	}

	// NUL byte rejected cleanly.
	nulRes := TestRscriptPath("/usr/bin/Rscript\x00evil")
	if nulRes.OK || !strings.Contains(nulRes.Message, "invalid") {
		t.Fatalf("expected invalid characters rejection, got %+v", nulRes)
	}

	// Cancelled context returns OK=false cleanly.
	cancelCtx, cancel := context.WithCancel(context.Background())
	cancel()
	cancelRes := TestRscriptPathContext(cancelCtx, detected)
	if cancelRes.OK {
		t.Fatalf("expected cancelled TestRscriptPathContext to report OK=false, got %+v", cancelRes)
	}

	// Non-R executable is rejected by version check (Unix shell stub).
	if runtime.GOOS != "windows" {
		stubDir := t.TempDir()
		notR := filepath.Join(stubDir, "not-r")
		if err := os.WriteFile(notR, []byte("#!/bin/sh\necho 'hello world'\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		badRes := TestRscriptPath(notR)
		if badRes.OK {
			t.Fatalf("expected non-R binary to fail TestRscriptPath, got %+v", badRes)
		}

		// Valid Rscript stub passes.
		goodStub := filepath.Join(stubDir, "Rscript")
		if err := os.WriteFile(goodStub, []byte("#!/bin/sh\necho 'Rscript (R) version 4.5.0 (2025-04-11)' >&2\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		goodRes := TestRscriptPath(goodStub)
		if !goodRes.OK || !strings.Contains(goodRes.Version, "4.5.0") {
			t.Fatalf("expected valid stub to pass TestRscriptPath, got %+v", goodRes)
		}
	}
}
