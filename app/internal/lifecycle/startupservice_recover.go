package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/boostao/vpro/app/internal/vprocore"
	"go.yaml.in/yaml/v3"
)

// RecoverWithPaths validates the relocated SQLite project path, backs up config.yml
// to config.backup-<timestamp>.yml, updates missing paths cleanly, and activates the runtime.
func (s *StartupService) RecoverWithPaths(ctx context.Context, req StartupRecoveryRequest) (StartupState, error) {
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

	rawProjPath := strings.TrimSpace(req.ProjectPath)
	if rawProjPath == "" {
		return StartupState{}, errors.New("select or enter an existing SQLite project database (.db) path")
	}
	absProjPath, err := filepath.Abs(rawProjPath)
	if err != nil {
		return StartupState{}, fmt.Errorf("resolve project database path: %w", err)
	}
	resolvedProjPath, err := vprocore.ExistingDatabasePath(absProjPath)
	if err != nil {
		return StartupState{}, fmt.Errorf("project database unavailable: %w", err)
	}
	inspected, err := vprocore.InspectFileContext(ctx, resolvedProjPath)
	if err != nil {
		return StartupState{}, fmt.Errorf("inspect project database: %w", err)
	}
	var compatible []vprocore.ProjectInfo
	for _, p := range inspected {
		if p.Compatible {
			compatible = append(compatible, p)
		}
	}
	if len(compatible) == 0 {
		return StartupState{}, fmt.Errorf("no compatible VPro project tables were found in %s", resolvedProjPath)
	}

	priorBytes, priorReadErr := os.ReadFile(configPath)
	hadPrior := priorReadErr == nil

	var values vprocore.ConfigValues
	if hadPrior {
		if decoded, decErr := vprocore.DecodeConfig(priorBytes); decErr == nil {
			values = decoded
		}
	}
	if values == nil {
		defaults, defErr := vprocore.DecodeConfig(vprocore.DesktopDefaults)
		if defErr != nil {
			return StartupState{}, defErr
		}
		values = defaults
	}
	vprocore.NormalizeLegacyConfigScalars(values)

	stampedImports := vprocore.StampLegacyImportHashes(s.DataDir, filepath.Dir(configPath))
	if _, ok := values["Desktop"].(map[string]any); !ok {
		values["Desktop"] = map[string]any{
			"SchemaVersion": 1,
			"LegacyImports": stampedImports,
		}
	} else {
		desktop := values["Desktop"].(map[string]any)
		desktop["SchemaVersion"] = 1
		desktop["LegacyImports"] = stampedImports
		// Drop invalid, unreachable, or corrupt custom DatabasePaths so standard family databases can open cleanly
		if rawDBPaths, hasDBPaths := desktop["DatabasePaths"].(map[string]any); hasDBPaths {
			for role, v := range rawDBPaths {
				pStr, ok := v.(string)
				spec, knownRole := findSupportDatabaseSpec(role)
				if !ok || !filepath.IsAbs(pStr) || !knownRole {
					delete(rawDBPaths, role)
					continue
				}
				if info, stErr := os.Stat(pStr); stErr != nil || !info.Mode().IsRegular() {
					delete(rawDBPaths, role)
					continue
				}
				if absent, inspErr := inspectSupportDatabaseFile(ctx, spec, pStr); absent || inspErr != nil {
					delete(rawDBPaths, role)
				}
			}
			if len(rawDBPaths) == 0 {
				delete(desktop, "DatabasePaths")
			}
		}
	}

	defaults, err := vprocore.DecodeConfig(vprocore.DesktopDefaults)
	if err != nil {
		return StartupState{}, err
	}
	for sec, defVal := range defaults {
		if _, exists := values[sec]; !exists {
			values[sec] = defVal
			continue
		}
		if defMap, isMap := defVal.(map[string]any); isMap {
			if curMap, ok := values[sec].(map[string]any); ok {
				for k, v := range defMap {
					if _, exists := curMap[k]; !exists {
						curMap[k] = v
					}
				}
			} else {
				values[sec] = defMap
			}
		}
	}

	current := values["Current"].(map[string]any)
	previousProject, _ := current["CurrProject"].(string)
	requestedName := strings.TrimSpace(req.ProjectName)
	chosenProject := ""
	if requestedName != "" {
		for _, p := range compatible {
			if p.Name == requestedName {
				chosenProject = p.Name
				break
			}
		}
		if chosenProject == "" {
			return StartupState{}, fmt.Errorf("project %q was not found as a compatible VPro project in %s", requestedName, resolvedProjPath)
		}
	} else {
		for _, p := range compatible {
			if p.Name == previousProject {
				chosenProject = p.Name
				break
			}
		}
		if chosenProject == "" {
			if len(compatible) == 1 {
				chosenProject = compatible[0].Name
			} else {
				names := make([]string, 0, len(compatible))
				for _, p := range compatible {
					names = append(names, p.Name)
				}
				return StartupState{}, fmt.Errorf("database contains multiple VPro projects (%s); enter the target project name", strings.Join(names, ", "))
			}
		}
	}

	current["CurrProject"] = chosenProject
	current["ProjectPath"] = resolvedProjPath

	currSU, okSU := current["CurrPlotlist"].(string)
	if !okSU || strings.TrimSpace(currSU) == "" || !vprocore.ProjectNamePattern.MatchString(currSU) {
		currSU = "None"
		current["CurrPlotlist"] = "None"
	}
	if req.ClearSU || currSU == "None" {
		current["CurrPlotlist"] = "None"
		current["SUPath"] = ""
	} else if suTrimmed := strings.TrimSpace(req.SUPath); suTrimmed != "" {
		absSU, absErr := filepath.Abs(suTrimmed)
		if absErr != nil {
			return StartupState{}, fmt.Errorf("resolve Site Unit database path: %w", absErr)
		}
		resolvedSU, exErr := vprocore.ExistingDatabasePath(absSU)
		if exErr != nil {
			return StartupState{}, fmt.Errorf("Site Unit database unavailable at %s: %w", absSU, exErr)
		}
		current["SUPath"] = resolvedSU
	} else {
		current["SUPath"] = ""
	}

	currHier, okHier := current["CurrHierarchy"].(string)
	if !okHier || strings.TrimSpace(currHier) == "" || !vprocore.ProjectNamePattern.MatchString(currHier) {
		currHier = "None"
		current["CurrHierarchy"] = "None"
	}
	if req.ClearHierarchy || currHier == "None" {
		current["CurrHierarchy"] = "None"
		current["HierarchyPath"] = ""
	} else if hierTrimmed := strings.TrimSpace(req.HierarchyPath); hierTrimmed != "" {
		absHier, absErr := filepath.Abs(hierTrimmed)
		if absErr != nil {
			return StartupState{}, fmt.Errorf("resolve Hierarchy database path: %w", absErr)
		}
		resolvedHier, exErr := vprocore.ExistingDatabasePath(absHier)
		if exErr != nil {
			return StartupState{}, fmt.Errorf("Hierarchy database unavailable at %s: %w", absHier, exErr)
		}
		current["HierarchyPath"] = resolvedHier
	} else {
		current["HierarchyPath"] = ""
	}

	// Clear unreachable explicit ProfilePath so a missing external profile does not block recovery
	if rawProfPath, hasProfPath := current["ProfilePath"]; hasProfPath {
		if profPath, ok := rawProfPath.(string); !ok {
			delete(current, "ProfilePath")
		} else if strings.TrimSpace(profPath) != "" {
			if info, stErr := os.Stat(profPath); stErr != nil || !info.Mode().IsRegular() {
				delete(current, "ProfilePath")
				current["CurrVegProfile"] = chosenProject
			}
		}
	}
	if currProf, ok := current["CurrVegProfile"].(string); !ok || strings.TrimSpace(currProf) == "" || !utf8.ValidString(currProf) {
		current["CurrVegProfile"] = chosenProject
	} else if previousProject != "" && currProf == previousProject && chosenProject != previousProject {
		if profPath, _ := current["ProfilePath"].(string); strings.TrimSpace(profPath) == "" {
			current["CurrVegProfile"] = chosenProject
		}
	}

	// Repair any remaining out-of-range/corrupt required scalars after backing up priorBytes
	if _, err := vprocore.ConfigInt(values, "Current", "CoordMethod", 1, 3); err != nil {
		current["CoordMethod"] = 1
	}
	if _, err := vprocore.ConfigInt(values, "Current", "AssignedSuSource", 1, 3); err != nil {
		current["AssignedSuSource"] = 1
	}
	if auditMap, ok := values["Audit"].(map[string]any); !ok {
		values["Audit"] = map[string]any{"AuditStrength": 3}
	} else if _, err := vprocore.ConfigInt(values, "Audit", "AuditStrength", 0, 3); err != nil {
		auditMap["AuditStrength"] = 3
	}

	if user, ok := current["User"].(string); !ok || strings.TrimSpace(user) == "" || !utf8.ValidString(user) {
		current["User"] = "Admin"
	}
	if ch, hasCh := values["release_channel"]; hasCh {
		if chStr, ok := ch.(string); !ok || (chStr != vprocore.ReleaseChannelStable && chStr != vprocore.ReleaseChannelExperimental) {
			values["release_channel"] = vprocore.ReleaseChannelStable
		}
	}

	if err := vprocore.ValidateDesktopConfig(values); err != nil {
		return StartupState{}, errors.New(HumanizeStartupMessage(err.Error()))
	}
	encoded, err := yaml.Marshal(values)
	if err != nil {
		return StartupState{}, err
	}

	opTime := s.now()
	backupPath, err := vprocore.BackupDesktopConfigFile(configPath, opTime)
	if err != nil {
		return StartupState{}, err
	}
	if err := vprocore.WriteDesktopConfigAtomically(configPath, encoded); err != nil {
		return StartupState{}, fmt.Errorf("write recovered config.yml: %w", err)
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
			return StartupState{}, errors.New(HumanizeStartupMessage(actErr.Error()))
		}
		activated.BackupPath = backupPath
		if supportMsg != "" {
			activated.Message = supportMsg
		}
		s.State = WithBuildMetadata(activated)
		return s.State, nil
	}

	next := StartupState{
		Ready:          true,
		Message:        supportMsg,
		ConfigPath:     configPath,
		ReleaseChannel: vprocore.ReleaseChannelStable,
		BackupPath:     backupPath,
	}
	PopulateRecoveryHints(&next)
	s.State = WithBuildMetadata(next)
	return s.State, nil
}
