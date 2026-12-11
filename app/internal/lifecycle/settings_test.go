package lifecycle

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
)

func strPtr(s string) *string { return &s }

func TestUserSettingsLoadSavePreservesConfigAndTracksRestart(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	activeDataDir := filepath.Join(tmp, "initial-data")
	configDir := filepath.Join(tmp, "config")
	customDataDir := filepath.Join(tmp, "custom-vpro-data")
	fakeRscript := filepath.Join(tmp, "Rscript")
	if err := os.WriteFile(fakeRscript, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	prefs, err := vprocore.OpenDesktopConfig(activeDataDir, configDir)
	if err != nil {
		t.Fatal(err)
	}
	// Seed a custom user value and report option to confirm atomic save preserves unrelated keys.
	if err := prefs.SetUserName("FieldEcologist"); err != nil {
		t.Fatal(err)
	}

	t.Setenv("VPRO_DATA_DIR", "")
	t.Setenv("VPRO_CONFIG_DIR", configDir)
	t.Setenv("VPRO_RSCRIPT_PATH", "")

	noEnv := func(string) (string, bool) { return "", false }
	defaultDir, err := sqlutil.DefaultUserDataDir()
	if err != nil {
		t.Fatal(err)
	}

	// 1. Initial load reflects defaults and auto-detected Rscript.
	s0, err := LoadUserSettings(ctx, UserSettingsContext{
		Preferences:         prefs,
		ActiveDataDir:       defaultDir,
		DetectedRscriptPath: "/usr/bin/Rscript",
		LookupEnv:           noEnv,
	})
	if err != nil {
		t.Fatalf("LoadUserSettings initial: %v", err)
	}
	if s0.DataDir != "" || s0.DefaultDataDir != defaultDir || s0.EffectiveDataDir != defaultDir || s0.DataDirOverrideActive || s0.RestartRequired {
		t.Fatalf("unexpected initial DataDir settings: %+v", s0)
	}
	if s0.RscriptPath != "" || s0.DetectedRscriptPath != "/usr/bin/Rscript" || s0.EffectiveRscriptPath != "/usr/bin/Rscript" {
		t.Fatalf("unexpected initial Rscript settings: %+v", s0)
	}

	// 2. Save custom DataDir + RscriptPath -> creates DataDir, persists atomically, flags RestartRequired.
	s1, err := SaveUserSettings(ctx, UserSettingsContext{
		Preferences:         prefs,
		ActiveDataDir:       defaultDir,
		DetectedRscriptPath: "/usr/bin/Rscript",
		LookupEnv:           noEnv,
	}, UserSettingsUpdate{
		DataDir:     strPtr(customDataDir),
		RscriptPath: strPtr(fakeRscript),
	})
	if err != nil {
		t.Fatalf("SaveUserSettings: %v", err)
	}
	if s1.DataDir != customDataDir || s1.EffectiveDataDir != customDataDir || !s1.RestartRequired {
		t.Fatalf("expected custom DataDir with RestartRequired=true, got %+v", s1)
	}
	if s1.RscriptPath != fakeRscript || s1.EffectiveRscriptPath != fakeRscript {
		t.Fatalf("expected custom RscriptPath, got %+v", s1)
	}
	if info, err := os.Stat(customDataDir); err != nil || !info.IsDir() {
		t.Fatalf("expected customDataDir to be created on disk: err=%v", err)
	}

	// Verify unrelated config.yml keys survived untouched.
	if user, err := prefs.UserName(); err != nil || user != "FieldEcologist" {
		t.Fatalf("Current.User was not preserved across SaveUserSettings: user=%q err=%v", user, err)
	}
	if gotR := ReadConfiguredRscriptPath(prefs); gotR != fakeRscript {
		t.Fatalf("ReadConfiguredRscriptPath = %q, want %q", gotR, fakeRscript)
	}
	// Verify sqlutil.UserDataDir() now resolves the newly saved System.DataDir!
	if gotDataDir, err := sqlutil.UserDataDir(); err != nil || gotDataDir != customDataDir {
		t.Fatalf("sqlutil.UserDataDir() after SaveUserSettings = (%q, %v), want %q", gotDataDir, err, customDataDir)
	}

	// 3. When VPRO_DATA_DIR env var is active, DataDirOverrideActive=true and env var wins.
	envDataDir := filepath.Join(tmp, "env-override")
	sEnv, err := LoadUserSettings(ctx, UserSettingsContext{
		Preferences:         prefs,
		ActiveDataDir:       envDataDir,
		DetectedRscriptPath: "/usr/bin/Rscript",
		LookupEnv: func(key string) (string, bool) {
			if key == "VPRO_DATA_DIR" {
				return envDataDir, true
			}
			return "", false
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !sEnv.DataDirOverrideActive || sEnv.EffectiveDataDir != envDataDir || sEnv.RestartRequired {
		t.Fatalf("expected VPRO_DATA_DIR override active without restart mismatch, got %+v", sEnv)
	}

	// 4. Clearing DataDir resets System.DataDir to "" while preserving RscriptPath.
	sReset, err := SaveUserSettings(ctx, UserSettingsContext{
		Preferences:         prefs,
		ActiveDataDir:       defaultDir,
		DetectedRscriptPath: "/usr/bin/Rscript",
		LookupEnv:           noEnv,
	}, UserSettingsUpdate{
		DataDir: strPtr(""),
	})
	if err != nil {
		t.Fatal(err)
	}
	if sReset.DataDir != "" || sReset.EffectiveDataDir != defaultDir || sReset.RestartRequired {
		t.Fatalf("expected reset DataDir to restore default without restart, got %+v", sReset)
	}
	if sReset.RscriptPath != fakeRscript {
		t.Fatalf("nil RscriptPath update should leave RscriptPath unchanged, got %+v", sReset)
	}

	// 5. Validation guards: file path for DataDir, missing RscriptPath, control chars.
	if _, err := SaveUserSettings(ctx, UserSettingsContext{Preferences: prefs}, UserSettingsUpdate{
		DataDir: strPtr(fakeRscript),
	}); err == nil || !strings.Contains(err.Error(), "file") {
		t.Fatalf("expected error saving file path as DataDir, got %v", err)
	}
	if _, err := SaveUserSettings(ctx, UserSettingsContext{Preferences: prefs}, UserSettingsUpdate{
		RscriptPath: strPtr(filepath.Join(tmp, "missing-rscript")),
	}); err == nil {
		t.Fatal("expected error saving nonexistent RscriptPath")
	}
	if _, err := SaveUserSettings(ctx, UserSettingsContext{Preferences: prefs}, UserSettingsUpdate{
		DataDir: strPtr("/tmp/bad\npath"),
	}); err == nil {
		t.Fatal("expected error saving control character in DataDir")
	}
}

func TestUserSettingsStandaloneConfigDirFallback(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	cfgDir := filepath.Join(tmp, "standalone-cfg")
	customData := filepath.Join(tmp, "standalone-data")

	// Save when Preferences == nil and config.yml does not exist yet.
	saved, err := SaveUserSettings(ctx, UserSettingsContext{
		ConfigDir:           cfgDir,
		ActiveDataDir:       customData,
		DetectedRscriptPath: "/usr/bin/Rscript",
		LookupEnv:           func(string) (string, bool) { return "", false },
	}, UserSettingsUpdate{
		DataDir:     strPtr(customData),
		RscriptPath: strPtr("disabled"),
	})
	if err != nil {
		t.Fatalf("standalone SaveUserSettings: %v", err)
	}
	if saved.DataDir != customData || saved.RscriptPath != "disabled" || saved.RestartRequired {
		t.Fatalf("unexpected standalone saved settings: %+v", saved)
	}
	raw, err := os.ReadFile(filepath.Join(cfgDir, "config.yml"))
	if err != nil {
		t.Fatalf("expected config.yml written: %v", err)
	}
	if !strings.Contains(string(raw), "DataDir:") || !strings.Contains(string(raw), "RExeLocation: disabled") || !strings.Contains(string(raw), "AuditStrength:") {
		t.Fatalf("standalone config.yml missing expected sections/keys:\n%s", string(raw))
	}
}
