package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
	"go.yaml.in/yaml/v3"
)

type StartupState struct {
	Ready               bool   `json:"ready"`
	Message             string `json:"message"`
	ConfigPath          string `json:"configPath"`
	ReleaseChannel      string `json:"releaseChannel"`
	AppVersion          string `json:"appVersion"`
	BuildMode           string `json:"buildMode"`
	GitCommit           string `json:"gitCommit"`
	BuildDate           string `json:"buildDate"`
	IsPrerelease        bool   `json:"isPrerelease"`
	UnsignedNotice      bool   `json:"unsignedNotice"`
	BackupPath          string `json:"backupPath"`
	ConfiguredProject   string `json:"configuredProject"`
	ProjectPath         string `json:"projectPath"`
	ConfiguredSU        string `json:"configuredSu"`
	SUPath              string `json:"suPath"`
	ConfiguredHierarchy string `json:"configuredHierarchy"`
	HierarchyPath       string `json:"hierarchyPath"`
}

func WithBuildMetadata(state StartupState) StartupState {
	build := CurrentBuildInfo()
	state.AppVersion = build.AppVersion
	state.BuildMode = build.BuildMode
	state.GitCommit = build.GitCommit
	state.BuildDate = build.BuildDate
	state.IsPrerelease = build.IsPrerelease
	state.UnsignedNotice = build.UnsignedNotice
	if strings.TrimSpace(state.ReleaseChannel) == "" {
		state.ReleaseChannel = vprocore.ReleaseChannelStable
	}
	return state
}

type StartupRecoveryRequest struct {
	ProjectPath    string `json:"projectPath"`
	ProjectName    string `json:"projectName"`
	SUPath         string `json:"suPath"`
	ClearSU        bool   `json:"clearSu"`
	HierarchyPath  string `json:"hierarchyPath"`
	ClearHierarchy bool   `json:"clearHierarchy"`
}

func (r *StartupRecoveryRequest) UnmarshalJSON(data []byte) error {
	type plain StartupRecoveryRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

type StartupService struct {
	mu       sync.RWMutex
	State    StartupState                          `json:"-" yaml:"-"`
	DataDir  string                                `json:"-" yaml:"-"`
	Now      func() time.Time                      `json:"-" yaml:"-"`
	Chooser  func(context.Context) (string, error) `json:"-" yaml:"-"`
	Activate func() (StartupState, error)          `json:"-" yaml:"-"`
}

func (s *StartupService) now() time.Time {
	if s != nil && s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *StartupService) GetState() StartupState {
	if s == nil {
		return WithBuildMetadata(StartupState{ReleaseChannel: vprocore.ReleaseChannelStable})
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return WithBuildMetadata(s.State)
}

func (s *StartupService) SetState(next StartupState) {
	if s == nil {
		return
	}
	s.mu.Lock()
	enrichRecoveryDiagnostics(&next, s.DataDir)
	s.State = WithBuildMetadata(next)
	s.mu.Unlock()
}

var friendlyConfigFieldLabels = map[string]string{
	"Current.CoordMethod":      "Coordinate display format",
	"Current.AssignedSuSource": "Working Unit source",
	"Current.ProjectIdSource":  "Project ID source",
	"Current.CurrProject":      "Active Project",
	"Current.CurrPlotlist":     "Active Site Unit list",
	"Current.CurrHierarchy":    "Active Hierarchy",
	"Current.ProjectPath":      "Project file path",
	"Current.SUPath":           "Site Unit file path",
	"Current.HierarchyPath":    "Hierarchy file path",
	"Current.User":             "User name",
	"Audit.AuditStrength":      "Audit tracking level",
	"Desktop.SchemaVersion":    "Settings version",
}

// HumanizeStartupMessage translates internal YAML/JSON preference key errors into plain language
// while preserving file paths and concrete database diagnostics.
func HumanizeStartupMessage(raw string) string {
	msg := strings.TrimSpace(raw)
	if msg == "" {
		return ""
	}
	for _, prefix := range []string{"RuntimeError: ", "Error: ", "validate recovered configuration: "} {
		for strings.HasPrefix(msg, prefix) {
			msg = strings.TrimSpace(strings.TrimPrefix(msg, prefix))
		}
	}
	if strings.HasPrefix(msg, "legacy JSON conflicts with explicit YAML ") && strings.HasSuffix(msg, "; both files were retained") {
		field := strings.TrimSuffix(strings.TrimPrefix(msg, "legacy JSON conflicts with explicit YAML "), "; both files were retained")
		label := friendlyConfigFieldLabels[field]
		if label == "" {
			label = field
		}
		return fmt.Sprintf("An older VPro selection file conflicts with your saved %s setting. Both files were kept unchanged.", label)
	}
	if strings.HasPrefix(msg, "legacy ") && strings.HasSuffix(msg, " changed after migration; YAML and JSON were retained for explicit resolution") {
		path := strings.TrimSuffix(strings.TrimPrefix(msg, "legacy "), " changed after migration; YAML and JSON were retained for explicit resolution")
		return fmt.Sprintf("An older VPro settings file (%s) changed after your preferences were upgraded. Both files were kept unchanged so you can confirm which project to open.", path)
	}
	switch msg {
	case "Current.CoordMethod must be an integer from 1 to 3":
		return "Saved Coordinate display format setting could not be read (expected Decimal Degrees, Degrees-Minutes, or Degrees-Minutes-Seconds)."
	case "Current.AssignedSuSource must be an integer from 1 to 3":
		return "Saved Working Unit source setting could not be read."
	case "Audit.AuditStrength must be an integer from 0 to 3":
		return "Saved Audit tracking level setting could not be read."
	case "Desktop.SchemaVersion must be an integer from 1 to 1":
		return "Saved settings version is not supported by this release of VPro."
	case "Current.User must not be empty":
		return "Saved User name must not be empty."
	}
	for rawKey, friendly := range friendlyConfigFieldLabels {
		if strings.Contains(msg, rawKey) {
			msg = strings.ReplaceAll(msg, rawKey, friendly)
		}
	}
	msg = strings.ReplaceAll(msg, "configured context could not be opened; YAML was retained: ", "Your saved project or support databases could not be opened (your settings file was kept unchanged): ")
	msg = strings.ReplaceAll(msg, "; YAML selection was retained", " (your saved settings were kept unchanged)")
	msg = strings.ReplaceAll(msg, "; YAML was retained", " (your saved settings were kept unchanged)")
	return msg
}

func appendDiagnosticSentence(base, sentence string) string {
	sentence = strings.TrimSpace(sentence)
	if sentence == "" || strings.Contains(base, sentence) {
		return base
	}
	base = strings.TrimSpace(base)
	if base == "" {
		return sentence
	}
	if !strings.HasSuffix(base, ".") && !strings.HasSuffix(base, "!") && !strings.HasSuffix(base, "?") {
		base += "."
	}
	return base + " " + sentence
}

// PopulateRecoveryHints extracts best-effort selection hints from an existing config.yml
// without mutating any files on disk.
func PopulateRecoveryHints(state *StartupState) {
	if state == nil || strings.TrimSpace(state.ConfigPath) == "" {
		return
	}
	raw, err := os.ReadFile(state.ConfigPath)
	if err != nil {
		enrichRecoveryDiagnostics(state, "")
		return
	}
	values, err := vprocore.DecodeConfig(raw)
	if err != nil {
		enrichRecoveryDiagnostics(state, "")
		return
	}
	if ch, ok := values["release_channel"].(string); ok && (ch == vprocore.ReleaseChannelStable || ch == vprocore.ReleaseChannelExperimental) {
		state.ReleaseChannel = ch
	}
	current, err := vprocore.ConfigSection(values, "Current")
	if err != nil {
		enrichRecoveryDiagnostics(state, "")
		return
	}
	str := func(k string) string {
		v, _ := current[k].(string)
		return v
	}
	state.ConfiguredProject = str("CurrProject")
	state.ProjectPath = str("ProjectPath")
	state.ConfiguredSU = str("CurrPlotlist")
	state.SUPath = str("SUPath")
	state.ConfiguredHierarchy = str("CurrHierarchy")
	state.HierarchyPath = str("HierarchyPath")
	enrichRecoveryDiagnostics(state, "")
}

// ChooseDatabaseFile opens a native file chooser for relocating a missing .db file.
func (s *StartupService) ChooseDatabaseFile(ctx context.Context) (string, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return "", err
		}
	}
	if s != nil && s.Chooser != nil {
		return s.Chooser(ctx)
	}
	path, err := vprocore.ChooseNativeSQLiteDatabaseFile(ctx, "Locate VPro SQLite Project Database")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(path), nil
}

// ResetToSample backs up the existing config.yml to config.backup-<timestamp>.yml,
// writes canonical Sample defaults, and activates the live application runtime.
func (s *StartupService) ResetToSample(ctx context.Context) (StartupState, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return StartupState{}, err
	}
	if s == nil {
		return StartupState{}, errors.New("startup service is unavailable")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.State.Ready {
		return s.State, nil
	}
	configPath := strings.TrimSpace(s.State.ConfigPath)
	if configPath == "" {
		return StartupState{}, errors.New("startup configuration path is unavailable")
	}
	priorBytes, priorReadErr := os.ReadFile(configPath)
	hadPrior := priorReadErr == nil
	opTime := s.now()

	backupPath, err := vprocore.BackupDesktopConfigFile(configPath, opTime)
	if err != nil {
		return StartupState{}, err
	}

	defaults, err := vprocore.DecodeConfig(vprocore.DesktopDefaults)
	if err != nil {
		return StartupState{}, err
	}
	defaults["Desktop"] = map[string]any{
		"SchemaVersion": 1,
		"LegacyImports": vprocore.StampLegacyImportHashes(s.DataDir, filepath.Dir(configPath)),
	}
	if err := vprocore.ValidateDesktopConfig(defaults); err != nil {
		return StartupState{}, err
	}
	encoded, err := yaml.Marshal(defaults)
	if err != nil {
		return StartupState{}, err
	}
	if err := vprocore.WriteDesktopConfigAtomically(configPath, encoded); err != nil {
		return StartupState{}, fmt.Errorf("write Sample recovery config.yml: %w", err)
	}

	supportBackups, repErr := repairWorkspaceSupportDatabases(ctx, s.DataDir, opTime)
	if repErr != nil {
		if hadPrior {
			_ = vprocore.WriteDesktopConfigAtomically(configPath, priorBytes)
		}
		return StartupState{}, errors.New(HumanizeStartupMessage(repErr.Error()))
	}
	supportMsg := formatSupportDatabaseBackupSummary(supportBackups)
	if backupPath == "" && len(supportBackups) > 0 {
		backupPath = supportBackups[0].BackupPath
	}

	if s.Activate != nil {
		activated, actErr := s.Activate()
		if actErr != nil {
			if hadPrior {
				_ = vprocore.WriteDesktopConfigAtomically(configPath, priorBytes)
			}
			return StartupState{}, fmt.Errorf("activate Sample project: %s", HumanizeStartupMessage(actErr.Error()))
		}
		activated.BackupPath = backupPath
		if supportMsg != "" {
			activated.Message = supportMsg
		}
		s.State = WithBuildMetadata(activated)
		return s.State, nil
	}

	s.State = WithBuildMetadata(StartupState{
		Ready:          true,
		Message:        supportMsg,
		ConfigPath:     configPath,
		ReleaseChannel: vprocore.ReleaseChannelStable,
		BackupPath:     backupPath,
	})
	return s.State, nil
}
