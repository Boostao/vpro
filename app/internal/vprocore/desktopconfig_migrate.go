package vprocore

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	"github.com/boostao/vpro/app/internal/sqlutil"
)

func mergeConfigDefaults(values ConfigValues) error {
	defaults, err := DecodeConfig(DesktopDefaults)
	if err != nil {
		return err
	}
	for section, raw := range defaults {
		if _, present := values[section]; !present {
			values[section] = raw
			continue
		}
		defaultMap, isMap := raw.(map[string]any)
		if !isMap {
			continue
		}
		fields, err := ConfigSection(values, section)
		if err != nil {
			return err
		}
		for key, value := range defaultMap {
			if _, present := fields[key]; !present {
				fields[key] = value
			}
		}
	}
	return nil
}

func parseStrictIntLiteral(raw string) (int, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	digits := s
	if strings.HasPrefix(digits, "-") {
		digits = digits[1:]
		if digits == "" || digits == "0" {
			return 0, false
		}
	}
	if len(digits) > 1 && digits[0] == '0' {
		return 0, false
	}
	for i := 0; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			return 0, false
		}
	}
	parsed, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	return parsed, true
}

func parseLegacyBoolString(raw string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "true", "yes", "1", "-1":
		return true, true
	case "false", "no", "0":
		return false, true
	default:
		return false, false
	}
}

func normalizeCoordMethodScalar(raw any) (int, bool) {
	switch v := raw.(type) {
	case int:
		if v == 0 {
			return 1, true
		}
		return v, true
	case string:
		if n, ok := parseStrictIntLiteral(v); ok {
			if n == 0 {
				return 1, true
			}
			return n, true
		}
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "dd", "decimal", "decimal degrees", "utm":
			return 1, true
		case "dm", "ddm", "degrees minutes", "decimal minutes":
			return 2, true
		case "dms", "degrees minutes seconds":
			return 3, true
		}
	}
	return 0, false
}

func normalizeAssignedSUSourceScalar(raw any) (int, bool) {
	switch v := raw.(type) {
	case int:
		if v == 0 {
			return 1, true
		}
		return v, true
	case string:
		if n, ok := parseStrictIntLiteral(v); ok {
			if n == 0 {
				return 1, true
			}
			return n, true
		}
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "env":
			return 1, true
		case "master":
			return 2, true
		case "su":
			return 3, true
		}
	}
	return 0, false
}

func normalizeProjectIDSourceScalar(raw any) (int, bool) {
	switch v := raw.(type) {
	case int:
		if v == 0 {
			return 2, true
		}
		return v, true
	case string:
		if n, ok := parseStrictIntLiteral(v); ok {
			if n == 0 {
				return 2, true
			}
			return n, true
		}
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "env":
			return 1, true
		case "master":
			return 2, true
		}
	}
	return 0, false
}

// NormalizeLegacyConfigScalars coerces legacy VPro64 / R YAML 1.1 string-encoded numeric and
// boolean scalars (such as CoordMethod: '1', ProjectIdSource: '2', ShowWhatsNew: yes,
// DataQualityFilterEnforceLV: no) into canonical VPro 2.0 YAML types in-place while leaving
// genuinely malformed values untouched so ValidateDesktopConfig still rejects them.
func NormalizeLegacyConfigScalars(values ConfigValues) {
	if values == nil {
		return
	}
	if desktop, ok := values["Desktop"].(map[string]any); ok {
		if rawVer, present := desktop["SchemaVersion"]; present {
			if s, isStr := rawVer.(string); isStr {
				if n, ok := parseStrictIntLiteral(s); ok {
					desktop["SchemaVersion"] = n
				}
			}
		}
	}
	if current, ok := values["Current"].(map[string]any); ok {
		if raw, present := current["CoordMethod"]; present {
			if n, ok := normalizeCoordMethodScalar(raw); ok {
				current["CoordMethod"] = n
			}
		}
		if raw, present := current["AssignedSuSource"]; present {
			if n, ok := normalizeAssignedSUSourceScalar(raw); ok {
				current["AssignedSuSource"] = n
			}
		}
		if raw, present := current["ProjectIdSource"]; present {
			if n, ok := normalizeProjectIDSourceScalar(raw); ok {
				current["ProjectIdSource"] = n
			}
		}
		if raw, present := current["DataFormNumber"]; present {
			if n, isInt := raw.(int); isInt {
				current["DataFormNumber"] = strconv.Itoa(n)
			}
		}
	}
	if audit, ok := values["Audit"].(map[string]any); ok {
		if raw, present := audit["AuditStrength"]; present {
			if s, isStr := raw.(string); isStr {
				if n, ok := parseStrictIntLiteral(s); ok {
					audit["AuditStrength"] = n
				}
			}
		}
	}

	defaults, err := DecodeConfig(DesktopDefaults)
	if err != nil {
		return
	}
	if repDef, ok := defaults["ReportOptions"].(map[string]any); ok {
		for _, rLegacyIntKey := range []string{
			"PcOrdGroup", "PcOrdLayerAsSpp", "PcOrdSppCodesOnly", "PcOrdSppGreater", "PcOrdStrataAsSpp",
		} {
			if _, exists := repDef[rLegacyIntKey]; !exists {
				repDef[rLegacyIntKey] = 0
			}
		}
	}
	legacyTitleBoolKeys := map[string]bool{
		"DataQualityFilterBECUseLV":   true,
		"DataQualityFilterSoilNull":   true,
		"DataQualityFilterSoilNullLV": true,
		"DataQualityFilterVegNull":    true,
		"DataQualityFilterVegNullLV":  true,
	}
	for secName, rawSec := range defaults {
		defMap, isMap := rawSec.(map[string]any)
		if !isMap {
			continue
		}
		secMap, ok := values[secName].(map[string]any)
		if !ok {
			continue
		}
		for key, defVal := range defMap {
			if secName == "Current" && (key == "CoordMethod" || key == "AssignedSuSource" || key == "ProjectIdSource" || key == "DataFormNumber") {
				continue
			}
			if secName == "Audit" && key == "AuditStrength" {
				continue
			}
			curVal, present := secMap[key]
			if !present || curVal == nil {
				continue
			}
			switch defVal.(type) {
			case int:
				if s, isStr := curVal.(string); isStr {
					if n, ok := parseStrictIntLiteral(s); ok {
						secMap[key] = n
					}
				}
			case bool:
				if s, isStr := curVal.(string); isStr {
					if b, ok := parseLegacyBoolString(s); ok {
						secMap[key] = b
					}
				}
			case string:
				if secName == "ReportOptions" && legacyTitleBoolKeys[key] {
					switch v := curVal.(type) {
					case bool:
						if v {
							secMap[key] = "True"
						} else {
							secMap[key] = "False"
						}
					case string:
						if b, ok := parseLegacyBoolString(v); ok {
							if b {
								secMap[key] = "True"
							} else {
								secMap[key] = "False"
							}
						}
					}
				}
			}
		}
	}
}

func setConfigValue(values ConfigValues, section, key string, value any, conflict bool) error {
	if _, present := values[section]; !present {
		values[section] = map[string]any{}
	}
	fields, err := ConfigSection(values, section)
	if err != nil {
		return err
	}
	if previous, present := fields[key]; conflict && present && !reflect.DeepEqual(previous, value) {
		return fmt.Errorf("legacy JSON conflicts with explicit YAML %s.%s; both files were retained", section, key)
	}
	fields[key] = value
	return nil
}

func migrateDesktopJSON(values ConfigValues, dataDir, configDir string) error {
	desktop, err := ConfigSection(values, "Desktop")
	if err != nil {
		return err
	}
	imports := map[string]any{}
	if raw, present := desktop["LegacyImports"]; present {
		var ok bool
		imports, ok = raw.(map[string]any)
		if !ok {
			return errors.New("Desktop.LegacyImports must be a mapping")
		}
	}
	legacyFound := false
	for _, name := range []string{"desktop-selection.json", "coordinate-settings.json", "working-unit-settings.json"} {
		path := filepath.Join(configDir, name)
		data, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) && name == "desktop-selection.json" && configDir != dataDir {
			path = filepath.Join(dataDir, name)
			data, err = os.ReadFile(path)
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("read legacy %s: %w", path, err)
		}
		hash := "absent"
		if err == nil {
			legacyFound = true
			hash = fmt.Sprintf("%x", sha256.Sum256(data))
		}
		if previous, present := imports[name]; present {
			if previous != hash {
				return fmt.Errorf("legacy %s changed after migration; YAML and JSON were retained for explicit resolution", path)
			}
			continue
		}
		if err == nil {
			var changes map[string]any
			switch name {
			case "coordinate-settings.json":
				mode, err := decodeCoordinateSettings(data)
				if err != nil {
					return fmt.Errorf("migrate %s: %w", path, err)
				}
				changes = map[string]any{"CoordMethod": coordinatePreferenceNumber(mode)}
			case "working-unit-settings.json":
				mode, err := decodeWorkingUnitPreference(data)
				if err != nil {
					return fmt.Errorf("migrate %s: %w", path, err)
				}
				changes = map[string]any{"AssignedSuSource": workingUnitPreferenceNumber(mode)}
			default:
				changes, err = decodeLegacySelection(data, dataDir)
				if err != nil {
					return fmt.Errorf("migrate %s: %w", path, err)
				}
			}
			for key, value := range changes {
				if err := setConfigValue(values, "Current", key, value, true); err != nil {
					return err
				}
			}
		}
		imports[name] = hash
	}
	legacyCatalogue := filepath.Join(dataDir, "working-unit.db")
	info, statErr := os.Stat(legacyCatalogue)
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return fmt.Errorf("inspect legacy desktop installation: %w", statErr)
	}
	if info != nil && !info.Mode().IsRegular() {
		return fmt.Errorf("legacy desktop catalogue %s is not a regular file", legacyCatalogue)
	}
	if legacyFound || info != nil {
		if _, present := values["Current"]; !present {
			values["Current"] = map[string]any{}
		}
		current, err := ConfigSection(values, "Current")
		if err != nil {
			return err
		}
		if _, present := current["User"]; !present {
			current["User"] = "User"
		}
	}
	desktop["LegacyImports"] = imports
	return nil
}

func decodeLegacySelection(data []byte, dataDir string) (map[string]any, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return nil, errors.New("selection must be a JSON object")
	}
	fields := map[string]string{}
	allowed := map[string]bool{"activeProject": true, "activeSU": true, "activeHierarchy": true, "hierarchyFile": true}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		key, ok := token.(string)
		if !ok || !allowed[key] {
			return nil, fmt.Errorf("unknown selection property %q", token)
		}
		if _, found := fields[key]; found {
			return nil, fmt.Errorf("duplicate selection property %s", key)
		}
		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil {
			return nil, err
		}
		if err := sqlutil.ValidateQualityJSONToken(raw); err != nil {
			return nil, fmt.Errorf("legacy selection %s: %w", key, err)
		}
		var value any
		if err := json.Unmarshal(raw, &value); err != nil {
			return nil, err
		}
		text, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("selection %s must be a string", key)
		}
		fields[key] = text
	}
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("selection contains trailing data")
	}
	changes := map[string]any{}
	for jsonKey, yamlKey := range map[string]string{
		"activeProject": "CurrProject", "activeSU": "CurrPlotlist", "activeHierarchy": "CurrHierarchy",
	} {
		rawValue, present := fields[jsonKey]
		if !present {
			continue
		}
		value := rawValue
		if value == "" {
			value = "None"
			if jsonKey == "activeProject" {
				value = "Sample"
			}
		}
		if !ProjectNamePattern.MatchString(value) {
			return nil, fmt.Errorf("invalid legacy %s", jsonKey)
		}
		changes[yamlKey] = value
	}
	if file, hasFile := fields["hierarchyFile"]; hasFile {
		if file != "" && (filepath.Base(file) != file || strings.ContainsAny(file, `/\`) || file == "." || file == ".." || filepath.Ext(file) != ".db") {
			return nil, errors.New("legacy hierarchyFile must be a local database filename")
		}
		path := ""
		if file != "" {
			path = filepath.Join(dataDir, "projects", file)
		}
		changes["HierarchyPath"] = path
	}
	return changes, nil
}
