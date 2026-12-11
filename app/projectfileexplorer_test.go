package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestValidateOSDefaultOpenFilePathSecurityGuards(t *testing.T) {
	tmp := t.TempDir()
	spacedDir := filepath.Join(tmp, "Export (2026) Field Data")
	if err := os.MkdirAll(spacedDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// 1. Valid local KML / data files (including spaces and parentheses in directory names).
	validKML := filepath.Join(spacedDir, "bec_plots.kml")
	if err := os.WriteFile(validKML, []byte("<kml/>"), 0o600); err != nil {
		t.Fatal(err)
	}
	resolved, err := validateOSDefaultOpenFilePath(validKML)
	if err != nil {
		t.Fatalf("valid KML rejected: %v", err)
	}
	if filepath.Base(resolved) != "bec_plots.kml" {
		t.Fatalf("unexpected resolved path %q", resolved)
	}

	// 2. Reject directories, missing files, and symlinks to directories or scripts.
	if _, err := validateOSDefaultOpenFilePath(spacedDir); err == nil {
		t.Fatal("expected directory to be rejected")
	}
	if _, err := validateOSDefaultOpenFilePath(filepath.Join(spacedDir, "missing.kml")); err == nil {
		t.Fatal("expected nonexistent file to be rejected")
	}
	if runtime.GOOS != "windows" {
		linkToDir := filepath.Join(tmp, "dirlink.kml")
		if err := os.Symlink(spacedDir, linkToDir); err != nil {
			t.Fatal(err)
		}
		if _, err := validateOSDefaultOpenFilePath(linkToDir); err == nil {
			t.Fatal("expected symlink to directory to be rejected")
		}

		// Executable bit on non-Windows rejected even for .kml extension.
		execKML := filepath.Join(tmp, "exec.kml")
		if err := os.WriteFile(execKML, []byte("<kml/>"), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := validateOSDefaultOpenFilePath(execKML); err == nil {
			t.Fatal("expected executable-mode file to be rejected")
		}
	}

	// 3. Reject executable and script extensions even without +x mode bits.
	for _, name := range []string{"evil.exe", "evil.bat", "evil.cmd", "evil.ps1", "evil.sh", "evil.vbs", "evil.lnk", "evil.command"} {
		p := filepath.Join(tmp, name)
		if err := os.WriteFile(p, []byte("payload"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := validateOSDefaultOpenFilePath(p); err == nil {
			t.Fatalf("expected executable/script file %q to be rejected", name)
		}
	}

	// 4. Reject shell metacharacter injections, URI schemes, UNC paths, control chars, and option flags.
	badInputs := []string{
		"",
		"   ",
		validKML + "; rm -rf /",
		validKML + " && calc.exe",
		validKML + " | cat /etc/passwd",
		"$(whoami).kml",
		"`id`.kml",
		"file>out.kml",
		"file<in.kml",
		"file%TEMP%.kml",
		"file^evil.kml",
		"file!bang.kml",
		"\"quoted.kml\"",
		"'quoted.kml'",
		"wild*.kml",
		"wild?.kml",
		validKML + "\nnext",
		validKML + "\x00null",
		"https://example.com/plots.kml",
		"file:///etc/passwd",
		"javascript:alert(1)",
		"ms-msdt:/id",
		`\\fileserver\share\plots.kml`,
		"//fileserver/share/plots.kml",
		"-o",
	}
	for _, bad := range badInputs {
		if _, err := validateOSDefaultOpenFilePath(bad); err == nil {
			t.Fatalf("expected unsafe input %q to be rejected", bad)
		}
		if err := OpenFileWithOSDefault(bad); err == nil {
			t.Fatalf("expected OpenFileWithOSDefault(%q) to fail validation", bad)
		}
	}
}

func TestSanitizeNativeDirectoryInputsAndPlatformArgBuilders(t *testing.T) {
	tmp := t.TempDir()

	// Default title + existing initialDir preserved; nonexistent initialDir omitted safely.
	title, initDir, err := sanitizeNativeDirectoryInputs("   ", tmp)
	if err != nil || title != "Select Folder" || initDir != tmp {
		t.Fatalf("sanitizeNativeDirectoryInputs = (%q, %q, %v)", title, initDir, err)
	}
	_, missingInit, err := sanitizeNativeDirectoryInputs("Pick Data Folder", filepath.Join(tmp, "does-not-exist"))
	if err != nil || missingInit != "" {
		t.Fatalf("nonexistent initialDir should collapse to empty, got %q (%v)", missingInit, err)
	}
	if _, _, err := sanitizeNativeDirectoryInputs("Bad\nTitle", tmp); err == nil {
		t.Fatal("expected control character in title to be rejected")
	}

	// macOS AppleScript args pass title & initialDir strictly via positional argv after "--" (zero script interpolation).
	evilTitle := `Choose "VPro" $(whoami) \ folder`
	macArgs := buildMacOSChooseFolderArgs(evilTitle, tmp)
	if len(macArgs) != 5 || macArgs[0] != "-e" || macArgs[2] != "--" || macArgs[3] != evilTitle || macArgs[4] != tmp {
		t.Fatalf("unexpected macOS osascript args: %#v", macArgs)
	}
	if strings.Contains(macArgs[1], evilTitle) || strings.Contains(macArgs[1], tmp) {
		t.Fatalf("macOS AppleScript source must not interpolate user inputs")
	}
	if !isMacOSChooseFolderCanceled("execution error: User canceled. (-128)") {
		t.Fatal("expected macOS -128 cancel error to be recognized")
	}
	if isMacOSChooseFolderCanceled("execution error: permission denied (-5000)") {
		t.Fatal("unexpected non-cancel macOS error classified as cancel")
	}

	// Linux zenity & kdialog args
	zenArgs := buildZenityChooseFolderArgs("Select VPro Folder", tmp)
	wantPrefix := []string{"--file-selection", "--directory", "--title=Select VPro Folder"}
	for i, want := range wantPrefix {
		if i >= len(zenArgs) || zenArgs[i] != want {
			t.Fatalf("zenity args = %#v, want prefix %#v", zenArgs, wantPrefix)
		}
	}
	if len(zenArgs) != 4 || zenArgs[3] != "--filename="+strings.TrimRight(tmp, "/")+"/" {
		t.Fatalf("unexpected zenity filename arg: %#v", zenArgs)
	}

	kdArgs := buildKDialogChooseFolderArgs("Select VPro Folder", tmp)
	if len(kdArgs) != 4 || kdArgs[0] != "--title" || kdArgs[1] != "Select VPro Folder" || kdArgs[2] != "--getexistingdirectory" || kdArgs[3] != tmp {
		t.Fatalf("unexpected kdialog args: %#v", kdArgs)
	}
}

func TestChooseNativeDirectoryUnixZenityAndKDialog(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("zenity/kdialog PATH stub test runs on Linux")
	}

	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	chosenDir := filepath.Join(tmp, "picked-folder")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(chosenDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// 1. zenity returns selected path cleanly.
	zenityBin := filepath.Join(binDir, "zenity")
	zenityScript := "#!/bin/sh\necho '" + chosenDir + "'\n"
	if err := os.WriteFile(zenityBin, []byte(zenityScript), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir)

	got, err := ChooseNativeDirectory("Choose Data Dir", tmp)
	if err != nil || got != chosenDir {
		t.Fatalf("zenity ChooseNativeDirectory = (%q, %v), want %q", got, err, chosenDir)
	}

	// 2. zenity exit code 1 returns ("", nil) as clean user cancel.
	if err := os.WriteFile(zenityBin, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	canceled, err := ChooseNativeDirectory("Choose Data Dir", tmp)
	if err != nil || canceled != "" {
		t.Fatalf("zenity cancel = (%q, %v), want (\"\", nil)", canceled, err)
	}

	// 3. Fallback to kdialog when zenity is absent.
	if err := os.Remove(zenityBin); err != nil {
		t.Fatal(err)
	}
	kdialogBin := filepath.Join(binDir, "kdialog")
	if err := os.WriteFile(kdialogBin, []byte("#!/bin/sh\necho '"+chosenDir+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	gotKD, err := ChooseNativeDirectory("Choose Data Dir", tmp)
	if err != nil || gotKD != chosenDir {
		t.Fatalf("kdialog ChooseNativeDirectory = (%q, %v), want %q", gotKD, err, chosenDir)
	}

	// 4. Neither zenity nor kdialog present returns clean actionable error.
	if err := os.Remove(kdialogBin); err != nil {
		t.Fatal(err)
	}
	if _, err := ChooseNativeDirectory("Choose Data Dir", tmp); err == nil {
		t.Fatal("expected error when neither zenity nor kdialog is installed")
	}

	// 5. Cancelled context short-circuits immediately.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ChooseNativeDirectoryContext(ctx, "Choose Data Dir", tmp); err == nil {
		t.Fatal("expected canceled context error")
	}

	// 6. OpenFileWithOSDefault launches xdg-open with exact resolved path for a safe .kml file.
	kmlPath := filepath.Join(tmp, "exported plots.kml")
	if err := os.WriteFile(kmlPath, []byte("<kml/>"), 0o600); err != nil {
		t.Fatal(err)
	}
	recordedArg := filepath.Join(tmp, "xdg-open-arg.txt")
	xdgOpenBin := filepath.Join(binDir, "xdg-open")
	if err := os.WriteFile(xdgOpenBin, []byte("#!/bin/sh\nprintf '%s' \"$1\" > '"+recordedArg+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := OpenFileWithOSDefault(kmlPath); err != nil {
		t.Fatalf("OpenFileWithOSDefault(valid kml) failed: %v", err)
	}
	// Wait briefly for detached xdg-open stub to flush recorded argument.
	var gotArg string
	for i := 0; i < 50; i++ {
		if raw, rErr := os.ReadFile(recordedArg); rErr == nil && len(raw) > 0 {
			gotArg = string(raw)
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	wantResolved, _ := filepath.EvalSymlinks(kmlPath)
	if gotArg != wantResolved {
		t.Fatalf("xdg-open received %q, want %q", gotArg, wantResolved)
	}
}
