package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
	"go.yaml.in/yaml/v3"
)

// UserSettings reports user-configurable workstation paths persisted in config.yml
// alongside OS defaults, auto-detected binaries, and effective runtime values.
type UserSettings struct {
	DataDir               string `json:"dataDir"`
	DefaultDataDir        string `json:"defaultDataDir"`
	EffectiveDataDir      string `json:"effectiveDataDir"`
	DataDirOverrideActive bool   `json:"dataDirOverrideActive"`
	RscriptPath           string `json:"rscriptPath"`
	DetectedRscriptPath   string `json:"detectedRscriptPath"`
	EffectiveRscriptPath  string `json:"effectiveRscriptPath"`
	RestartRequired       bool   `json:"restartRequired"`
}

// UserSettingsUpdate carries user-requested updates for config.yml System settings.
// Nil fields are left unchanged; an empty string resets the setting to its OS/auto default.
type UserSettingsUpdate struct {
	DataDir     *string `json:"dataDir,omitempty"`
	RscriptPath *string `json:"rscriptPath,omitempty"`
}

// UserSettingsContext provides runtime dependencies for LoadUserSettings and SaveUserSettings
// without coupling internal/lifecycle to sibling Layer-2 packages (such as internal/rsidecar).
type UserSettingsContext struct {
	Preferences         *vprocore.DesktopConfig
	ConfigDir           string
	ActiveDataDir       string
	DetectedRscriptPath string
	LookupEnv           func(string) (string, bool)
}

func validateUserSettingPathText(label, raw string) error {
	if !utf8.ValidString(raw) {
		return fmt.Errorf("%s contains invalid Unicode text", label)
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("%s must not contain control characters", label)
		}
	}
	return nil
}

func sameNormalizedPath(a, b string) bool {
	ca := filepath.Clean(strings.TrimSpace(a))
	cb := filepath.Clean(strings.TrimSpace(b))
	if absA, err := filepath.Abs(ca); err == nil {
		ca = absA
	}
	if absB, err := filepath.Abs(cb); err == nil {
		cb = absB
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}

func extractSystemString(values vprocore.ConfigValues, key string) string {
	if values == nil {
		return ""
	}
	section, ok := values["System"].(map[string]any)
	if !ok || section == nil {
		return ""
	}
	val, ok := section[key].(string)
	if !ok {
		return ""
	}
	trimmed := strings.TrimSpace(val)
	if !utf8.ValidString(trimmed) || strings.ContainsRune(trimmed, 0) {
		return ""
	}
	return trimmed
}

func readConfigValuesForSettings(settingsCtx UserSettingsContext) (vprocore.ConfigValues, error) {
	if settingsCtx.Preferences != nil {
		return settingsCtx.Preferences.Snapshot()
	}
	configDir := strings.TrimSpace(settingsCtx.ConfigDir)
	if configDir == "" {
		resolved, err := sqlutil.UserConfigDir()
		if err != nil {
			return nil, err
		}
		configDir = resolved
	}
	configPath := filepath.Join(configDir, "config.yml")
	raw, err := os.ReadFile(configPath)
	if errors.Is(err, os.ErrNotExist) {
		return vprocore.ConfigValues{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read config.yml: %w", err)
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return vprocore.ConfigValues{}, nil
	}
	return vprocore.DecodeConfig(raw)
}

// ReadConfiguredRscriptPath reads System.RExeLocation from an open DesktopConfig.
// Returns "" if preferences are unavailable or System.RExeLocation is unset.
func ReadConfiguredRscriptPath(prefs *vprocore.DesktopConfig) string {
	if prefs == nil {
		return ""
	}
	values, err := prefs.Snapshot()
	if err != nil {
		return ""
	}
	return extractSystemString(values, "RExeLocation")
}

// LoadUserSettings inspects config.yml (System.DataDir and System.RExeLocation), environment
// overrides (VPRO_DATA_DIR, VPRO_RSCRIPT_PATH), OS defaults, and the active runtime DataDir.
func LoadUserSettings(ctx context.Context, settingsCtx UserSettingsContext) (UserSettings, error) {
	if ctx == nil {
		return UserSettings{}, errors.New("load user settings requires a context")
	}
	if err := ctx.Err(); err != nil {
		return UserSettings{}, err
	}

	lookupEnv := settingsCtx.LookupEnv
	if lookupEnv == nil {
		lookupEnv = os.LookupEnv
	}

	values, err := readConfigValuesForSettings(settingsCtx)
	if err != nil {
		return UserSettings{}, err
	}

	configuredDataDir := extractSystemString(values, "DataDir")
	configuredRscript := extractSystemString(values, "RExeLocation")
	detectedRscript := strings.TrimSpace(settingsCtx.DetectedRscriptPath)

	defaultDataDir, err := sqlutil.DefaultUserDataDir()
	if err != nil {
		defaultDataDir = ""
	}

	envDataDir := ""
	if rawEnv, ok := lookupEnv("VPRO_DATA_DIR"); ok && rawEnv != "" {
		envDataDir = rawEnv
	}

	overrideActive := envDataDir != ""
	effectiveDataDir := defaultDataDir
	if overrideActive {
		if resolved, rErr := sqlutil.ResolveOverridePath(envDataDir); rErr == nil {
			effectiveDataDir = resolved
		} else {
			effectiveDataDir = envDataDir
		}
	} else if configuredDataDir != "" {
		if resolved, rErr := sqlutil.ResolveOverridePath(configuredDataDir); rErr == nil {
			effectiveDataDir = resolved
		} else {
			effectiveDataDir = configuredDataDir
		}
	}

	restartRequired := false
	activeDir := strings.TrimSpace(settingsCtx.ActiveDataDir)
	if activeDir != "" && effectiveDataDir != "" && !sameNormalizedPath(activeDir, effectiveDataDir) {
		restartRequired = true
	}

	effectiveRscript := configuredRscript
	if effectiveRscript == "" {
		if envR, ok := lookupEnv("VPRO_RSCRIPT_PATH"); ok && strings.TrimSpace(envR) != "" {
			effectiveRscript = strings.TrimSpace(envR)
		}
	}
	if effectiveRscript == "" {
		effectiveRscript = detectedRscript
	}

	return UserSettings{
		DataDir:               configuredDataDir,
		DefaultDataDir:        defaultDataDir,
		EffectiveDataDir:      effectiveDataDir,
		DataDirOverrideActive: overrideActive,
		RscriptPath:           configuredRscript,
		DetectedRscriptPath:   detectedRscript,
		EffectiveRscriptPath:  effectiveRscript,
		RestartRequired:       restartRequired,
	}, nil
}

// SaveUserSettings validates and atomically persists System.DataDir and/or System.RExeLocation
// to config.yml while preserving every other section and key in the configuration file.
func SaveUserSettings(ctx context.Context, settingsCtx UserSettingsContext, update UserSettingsUpdate) (UserSettings, error) {
	if ctx == nil {
		return UserSettings{}, errors.New("save user settings requires a context")
	}
	if err := ctx.Err(); err != nil {
		return UserSettings{}, err
	}

	changes := map[string]any{}

	if update.DataDir != nil {
		if err := validateUserSettingPathText("VPro data directory", *update.DataDir); err != nil {
			return UserSettings{}, err
		}
		trimmed := strings.TrimSpace(*update.DataDir)
		if trimmed == "" {
			changes["DataDir"] = ""
		} else {
			resolved, err := sqlutil.ResolveOverridePath(trimmed)
			if err != nil {
				return UserSettings{}, fmt.Errorf("resolve VPro data directory: %w", err)
			}
			info, statErr := os.Stat(resolved)
			if statErr == nil {
				if !info.IsDir() {
					return UserSettings{}, fmt.Errorf("VPro data directory %q is a file, not a folder", resolved)
				}
			} else if errors.Is(statErr, os.ErrNotExist) {
				if mkErr := os.MkdirAll(resolved, 0o755); mkErr != nil {
					return UserSettings{}, fmt.Errorf("create VPro data directory %q: %w", resolved, mkErr)
				}
			} else {
				return UserSettings{}, fmt.Errorf("inspect VPro data directory %q: %w", resolved, statErr)
			}
			changes["DataDir"] = resolved
		}
	}

	if update.RscriptPath != nil {
		if err := validateUserSettingPathText("R executable path", *update.RscriptPath); err != nil {
			return UserSettings{}, err
		}
		trimmed := strings.TrimSpace(*update.RscriptPath)
		switch {
		case trimmed == "":
			changes["RExeLocation"] = ""
		case strings.EqualFold(trimmed, "none") || strings.EqualFold(trimmed, "disabled"):
			changes["RExeLocation"] = strings.ToLower(trimmed)
		default:
			resolved, err := sqlutil.ResolveOverridePath(trimmed)
			if err != nil {
				return UserSettings{}, fmt.Errorf("resolve R executable path: %w", err)
			}
			if _, statErr := os.Stat(resolved); statErr != nil {
				return UserSettings{}, fmt.Errorf("configured R path %q does not exist", resolved)
			}
			changes["RExeLocation"] = resolved
		}
	}

	if len(changes) > 0 {
		if err := ctx.Err(); err != nil {
			return UserSettings{}, err
		}
		if settingsCtx.Preferences != nil {
			if err := settingsCtx.Preferences.Update("System", changes); err != nil {
				return UserSettings{}, fmt.Errorf("save user settings: %w", err)
			}
		} else {
			if err := saveUserSettingsStandaloneConfig(settingsCtx.ConfigDir, changes); err != nil {
				return UserSettings{}, err
			}
		}
	}

	return LoadUserSettings(ctx, settingsCtx)
}

func saveUserSettingsStandaloneConfig(configDir string, systemChanges map[string]any) error {
	dir := strings.TrimSpace(configDir)
	if dir == "" {
		resolved, err := sqlutil.UserConfigDir()
		if err != nil {
			return fmt.Errorf("resolve configuration directory: %w", err)
		}
		dir = resolved
	}
	configPath := filepath.Join(dir, "config.yml")

	var values vprocore.ConfigValues
	raw, err := os.ReadFile(configPath)
	if errors.Is(err, os.ErrNotExist) || (err == nil && len(strings.TrimSpace(string(raw))) == 0) {
		defaults, dErr := vprocore.DecodeConfig(vprocore.DesktopDefaults)
		if dErr != nil {
			return fmt.Errorf("decode default configuration: %w", dErr)
		}
		values = defaults
		if _, present := values["Desktop"]; !present {
			values["Desktop"] = map[string]any{"SchemaVersion": 1}
		}
	} else if err != nil {
		return fmt.Errorf("read config.yml: %w", err)
	} else {
		decoded, dErr := vprocore.DecodeConfig(raw)
		if dErr != nil {
			return fmt.Errorf("decode config.yml: %w", dErr)
		}
		values = decoded
	}

	systemMap, ok := values["System"].(map[string]any)
	if !ok || systemMap == nil {
		systemMap = map[string]any{}
		values["System"] = systemMap
	}
	for k, v := range systemChanges {
		systemMap[k] = v
	}

	encoded, err := yaml.Marshal(values)
	if err != nil {
		return fmt.Errorf("encode config.yml: %w", err)
	}
	if err := vprocore.WriteDesktopConfigAtomically(configPath, encoded); err != nil {
		return fmt.Errorf("write config.yml: %w", err)
	}
	return nil
}
