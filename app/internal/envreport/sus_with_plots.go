package envreport

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/boostao/vpro/app/internal/reports/reportcore"
	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
)

const defaultSUsWithPlotsTitle = "Table of Site Units with Plots"

var defaultSUsWithPlotsExclusionPatterns = []string{".support", ".poor", ".nudum"}

// SUsWithPlotsRequest configures the Table of Site Units with Plots report.
type SUsWithPlotsRequest struct {
	Title             string   `json:"title,omitempty"`
	ScopeMode         string   `json:"scopeMode,omitempty"` // "auto" (default) | "su" | "zone-subzone" | "all-plots"
	ExcludeModifiers  bool     `json:"excludeModifiers,omitempty"`
	ExclusionPatterns []string `json:"exclusionPatterns,omitempty"`
	IncludeUnassigned bool     `json:"includeUnassigned,omitempty"`
	OnlyProjectPlots  *bool    `json:"onlyProjectPlots,omitempty"`
}

func (r *SUsWithPlotsRequest) UnmarshalJSON(data []byte) error {
	type plain SUsWithPlotsRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

// SUsWithPlotsExportRequest configures one-step Excel (.xlsx) export for the Table of Site Units with Plots.
type SUsWithPlotsExportRequest struct {
	Title             string   `json:"title,omitempty"`
	ScopeMode         string   `json:"scopeMode,omitempty"` // "auto" (default) | "su" | "zone-subzone" | "all-plots"
	ExcludeModifiers  bool     `json:"excludeModifiers,omitempty"`
	ExclusionPatterns []string `json:"exclusionPatterns,omitempty"`
	IncludeUnassigned bool     `json:"includeUnassigned,omitempty"`
	OnlyProjectPlots  *bool    `json:"onlyProjectPlots,omitempty"`
	DestinationPath   string   `json:"destinationPath,omitempty"`
	OpenInSpreadsheet bool     `json:"openInSpreadsheet,omitempty"`
}

func (r *SUsWithPlotsExportRequest) UnmarshalJSON(data []byte) error {
	type plain SUsWithPlotsExportRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

func (r SUsWithPlotsExportRequest) reportRequest() SUsWithPlotsRequest {
	return SUsWithPlotsRequest{
		Title:             r.Title,
		ScopeMode:         r.ScopeMode,
		ExcludeModifiers:  r.ExcludeModifiers,
		ExclusionPatterns: r.ExclusionPatterns,
		IncludeUnassigned: r.IncludeUnassigned,
		OnlyProjectPlots:  r.OnlyProjectPlots,
	}
}

// SUsWithPlotsRow represents one Site Unit row in the Table of Site Units with Plots report.
type SUsWithPlotsRow struct {
	SiteUnit    string   `json:"siteUnit"`
	UnitName    string   `json:"unitName"`
	NameSource  string   `json:"nameSource,omitempty"` // "master" | "user" | ""
	PlotCount   int      `json:"plotCount"`
	PlotNumbers []string `json:"plotNumbers"`
	PlotList    string   `json:"plotList"`
}

// SUsWithPlotsReport holds the complete structured data for the Table of Site Units with Plots.
type SUsWithPlotsReport struct {
	ContextID          string            `json:"contextId"`
	Title              string            `json:"title"`
	Project            string            `json:"project"`
	SU                 string            `json:"su"`
	ScopeLabel         string            `json:"scopeLabel"`
	FallbackNotice     string            `json:"fallbackNotice,omitempty"`
	TotalUnits         int               `json:"totalUnits"`
	TotalAssignedPlots int               `json:"totalAssignedPlots"`
	TotalProjectPlots  int               `json:"totalProjectPlots"`
	UnassignedCount    int               `json:"unassignedCount"`
	UnassignedPlots    []string          `json:"unassignedPlots"`
	ExcludedUnitCount  int               `json:"excludedUnitCount"`
	ExcludedPlotCount  int               `json:"excludedPlotCount"`
	AppliedExclusions  []string          `json:"appliedExclusions,omitempty"`
	Rows               []SUsWithPlotsRow `json:"rows"`
}

// BuildSUsWithPlotsReport resolves the active Site Unit table (or fallback scope),
// applies any requested BEC modifier exclusions, resolves full Site Unit names from
// VLists.db (BECdb v13) and VUser.db, and returns deterministically sorted unit rows.
func BuildSUsWithPlotsReport(
	contexts *vprocore.ContextService,
	ctx context.Context,
	contextID string,
	req SUsWithPlotsRequest,
) (*SUsWithPlotsReport, error) {
	if ctx == nil {
		return nil, errors.New("Table of Site Units with Plots requires a request context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if contexts == nil || contexts.Projects == nil || contexts.Projects.Sqlite == nil || contexts.Plots == nil {
		return nil, errors.New("Table of Site Units with Plots requires an active workspace context")
	}
	report, _, err := buildSUsWithPlotsReportWithRoot(contexts, ctx, contextID, req)
	if err != nil {
		return nil, err
	}
	return report, nil
}

func buildSUsWithPlotsReportWithRoot(
	contexts *vprocore.ContextService,
	ctx context.Context,
	contextID string,
	req SUsWithPlotsRequest,
) (*SUsWithPlotsReport, string, error) {
	title, err := normalizeSUsWithPlotsTitle(req.Title)
	if err != nil {
		return nil, "", err
	}
	mode, err := normalizeSUsWithPlotsScopeMode(req.ScopeMode)
	if err != nil {
		return nil, "", err
	}
	exclusionPatterns, err := normalizeSUsWithPlotsExclusions(req.ExcludeModifiers, req.ExclusionPatterns)
	if err != nil {
		return nil, "", err
	}
	onlyProjectPlots := req.OnlyProjectPlots == nil || *req.OnlyProjectPlots

	var (
		report *SUsWithPlotsReport
		root   string
	)
	_, err = vprocore.WithContextPlotRequest(ctx, contexts, contextID, func(plots *vprocore.PlotService) (struct{}, error) {
		root = plots.Projects.Root
		return vprocore.WithOwnedPreferenceSnapshot(ctx, plots, vprocore.PublicationReadSnapshotHooks{}, func(owner *vprocore.SqliteContext, tx *sql.Tx) (struct{}, error) {
			env, rErr := vprocore.ReadPhysicalLocationTable(ctx, tx, "project", owner.Selection.Project+"_Env")
			if rErr != nil {
				return struct{}{}, rErr
			}
			master, rErr := vprocore.ReadPhysicalLocationTable(ctx, tx, "VLists", "MasterSiteUnitList")
			if rErr != nil {
				return struct{}{}, rErr
			}
			var userUnits vprocore.ProjectMetadataTable
			if hasAttachedPhysicalTable(ctx, tx, "VUser", "UserSiteUnitList") {
				if uTable, uErr := vprocore.ReadPhysicalLocationTable(ctx, tx, "VUser", "UserSiteUnitList"); uErr == nil {
					userUnits = uTable
				}
			}

			var (
				suTable        vprocore.ProjectMetadataTable
				effectiveSU    string
				scopeLabel     string
				fallbackNotice string
			)
			hasActiveSU := owner.Selection.SU != "" && owner.Selection.SU != "None"
			switch mode {
			case "su":
				if !hasActiveSU {
					return struct{}{}, errors.New("select a Site Unit table first, or switch scope to Field-Derived (Zone / SubZone / SiteSeries)")
				}
				suTable, rErr = vprocore.ReadPhysicalLocationTable(ctx, tx, "su", owner.Selection.SU+"_SU")
				if rErr != nil {
					return struct{}{}, rErr
				}
				effectiveSU = owner.Selection.SU
				scopeLabel = "Site Unit: " + owner.Selection.SU
			case "zone-subzone", "all-plots":
				suTable, effectiveSU, scopeLabel, fallbackNotice, rErr = buildSUsWithPlotsEnvFallback(ctx, env, mode)
				if rErr != nil {
					return struct{}{}, rErr
				}
			default: // "auto"
				if hasActiveSU {
					suTable, rErr = vprocore.ReadPhysicalLocationTable(ctx, tx, "su", owner.Selection.SU+"_SU")
					if rErr != nil {
						return struct{}{}, rErr
					}
					effectiveSU = owner.Selection.SU
					scopeLabel = "Site Unit: " + owner.Selection.SU
				} else {
					suTable, effectiveSU, scopeLabel, fallbackNotice, rErr = buildSUsWithPlotsEnvFallback(ctx, env, "auto")
					if rErr != nil {
						return struct{}{}, rErr
					}
				}
			}

			planned, pErr := planSUsWithPlotsReport(
				ctx,
				contextID,
				title,
				owner.Selection.Project,
				effectiveSU,
				scopeLabel,
				fallbackNotice,
				env,
				suTable,
				master,
				userUnits,
				exclusionPatterns,
				onlyProjectPlots,
				req.IncludeUnassigned,
			)
			if pErr != nil {
				return struct{}{}, pErr
			}
			report = planned
			return struct{}{}, nil
		})
	})
	if err != nil {
		return nil, "", err
	}
	return report, root, nil
}

func hasAttachedPhysicalTable(ctx context.Context, tx *sql.Tx, alias, table string) bool {
	var count int
	err := tx.QueryRowContext(
		ctx,
		`SELECT COUNT(*) FROM `+vprocore.QuoteHeaderIdentifier(alias)+`.sqlite_master WHERE type='table' AND name COLLATE BINARY=?`,
		table,
	).Scan(&count)
	return err == nil && count == 1
}

func normalizeSUsWithPlotsTitle(raw string) (string, error) {
	if !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) {
		return "", errors.New("report title must be valid Unicode text without NUL characters")
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return defaultSUsWithPlotsTitle, nil
	}
	if err := reportcore.EnvironmentWorkbookText(trimmed); err != nil {
		return "", fmt.Errorf("report title: %w", err)
	}
	return trimmed, nil
}

func normalizeSUsWithPlotsScopeMode(raw string) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(raw))
	switch mode {
	case "", "auto":
		return "auto", nil
	case "su", "zone-subzone", "all-plots":
		return mode, nil
	default:
		return "", fmt.Errorf("unsupported scope mode %q; expected auto, su, zone-subzone, or all-plots", raw)
	}
}

func normalizeSUsWithPlotsExclusions(excludeModifiers bool, custom []string) ([]string, error) {
	seen := map[string]bool{}
	out := make([]string, 0, len(custom)+len(defaultSUsWithPlotsExclusionPatterns))
	add := func(raw string) error {
		if !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) {
			return fmt.Errorf("Site Unit exclusion pattern %q must be valid UTF-8 without NUL", raw)
		}
		p := strings.TrimSpace(raw)
		if p == "" {
			return nil
		}
		key := strings.ToLower(p)
		if seen[key] {
			return nil
		}
		seen[key] = true
		out = append(out, p)
		return nil
	}
	if excludeModifiers {
		for _, p := range defaultSUsWithPlotsExclusionPatterns {
			if err := add(p); err != nil {
				return nil, err
			}
		}
	}
	for _, p := range custom {
		if err := add(p); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func buildSUsWithPlotsEnvFallback(ctx context.Context, env vprocore.ProjectMetadataTable, mode string) (
	suTable vprocore.ProjectMetadataTable, effectiveSU, scopeLabel, fallbackNotice string, err error,
) {
	ec, err := vprocore.SiteUnitTransferColumns(env, "PlotNumber")
	if err != nil {
		return vprocore.ProjectMetadataTable{}, "", "", "", fmt.Errorf("Env schema for Site Units with Plots fallback: %w", err)
	}
	hasPlots := false
	for _, row := range env.Rows {
		plotStr, idErr := reportcore.EnvironmentReportIdentity(row.Cells[ec["PlotNumber"]])
		if idErr != nil {
			return vprocore.ProjectMetadataTable{}, "", "", "", idErr
		}
		if plotStr != nil && strings.TrimSpace(*plotStr) != "" {
			hasPlots = true
			break
		}
	}
	if !hasPlots {
		empty := vprocore.ProjectMetadataTable{
			Columns: []vprocore.ProjectMetadataColumn{
				{Name: "PlotNumber", DeclaredType: "TEXT"},
				{Name: "SiteUnit", DeclaredType: "TEXT"},
			},
			Rows: []vprocore.ProjectMetadataRow{},
		}
		return empty, "None", "All Project Plots", "No plots were found in the active project.", nil
	}
	return buildQuickEnvFallbackSU(ctx, env, mode)
}

func planSUsWithPlotsReport(
	ctx context.Context,
	contextID, title, project, suName, scopeLabel, fallbackNotice string,
	env, su, master, userUnits vprocore.ProjectMetadataTable,
	exclusionPatterns []string,
	onlyProjectPlots, includeUnassigned bool,
) (*SUsWithPlotsReport, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	envCols, err := vprocore.SiteUnitTransferColumns(env, "PlotNumber")
	if err != nil {
		return nil, fmt.Errorf("Table of Site Units with Plots Env schema: %w", err)
	}
	suCols, err := vprocore.SiteUnitTransferColumns(su, "PlotNumber", "SiteUnit")
	if err != nil {
		return nil, fmt.Errorf("Table of Site Units with Plots SU schema: %w", err)
	}

	// Collect all literal TEXT PlotNumbers from active <Project>_Env (preserving leading zeroes verbatim).
	projectPlotSet := make(map[string]bool, len(env.Rows))
	projectPlots := make([]string, 0, len(env.Rows))
	for _, row := range env.Rows {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		plotStr, idErr := reportcore.EnvironmentReportIdentity(row.Cells[envCols["PlotNumber"]])
		if idErr != nil {
			return nil, fmt.Errorf("Env row %s plot identity: %w", row.RowID, idErr)
		}
		if plotStr == nil || strings.TrimSpace(*plotStr) == "" {
			continue
		}
		if !projectPlotSet[*plotStr] {
			projectPlotSet[*plotStr] = true
			projectPlots = append(projectPlots, *plotStr)
		}
	}

	nameLookup, err := buildSiteUnitNameLookup(ctx, master, userUnits)
	if err != nil {
		return nil, err
	}

	unitPlots := map[string]map[string]bool{}
	assignedProjectPlots := map[string]bool{}
	excludedUnits := map[string]bool{}
	excludedProjectPlots := map[string]bool{}
	excludedPlotCount := 0

	for _, row := range su.Rows {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		plotStr, pErr := vprocore.VegetationReportIdentity(row.Cells[suCols["PlotNumber"]])
		if pErr != nil {
			return nil, fmt.Errorf("SU row %s plot identity: %w", row.RowID, pErr)
		}
		unitStr, uErr := vprocore.VegetationReportIdentity(row.Cells[suCols["SiteUnit"]])
		if uErr != nil {
			return nil, fmt.Errorf("SU row %s unit identity: %w", row.RowID, uErr)
		}
		if plotStr == nil || strings.TrimSpace(*plotStr) == "" {
			continue
		}
		plot := *plotStr
		if onlyProjectPlots && !projectPlotSet[plot] {
			continue
		}
		if unitStr == nil || strings.TrimSpace(*unitStr) == "" {
			continue
		}
		unit := strings.TrimSpace(*unitStr)
		if matchSUsWithPlotsExclusion(unit, exclusionPatterns) {
			excludedUnits[unit] = true
			if !excludedProjectPlots[plot] {
				excludedProjectPlots[plot] = true
				excludedPlotCount++
			}
			continue
		}
		if unitPlots[unit] == nil {
			unitPlots[unit] = map[string]bool{}
		}
		unitPlots[unit][plot] = true
		assignedProjectPlots[plot] = true
	}

	unassigned := make([]string, 0)
	for _, plot := range projectPlots {
		if !assignedProjectPlots[plot] && !excludedProjectPlots[plot] {
			unassigned = append(unassigned, plot)
		}
	}
	sortNaturalStrings(unassigned)

	unitCodes := make([]string, 0, len(unitPlots))
	for code := range unitPlots {
		unitCodes = append(unitCodes, code)
	}
	sortNaturalStrings(unitCodes)

	rows := make([]SUsWithPlotsRow, 0, len(unitCodes)+1)
	totalAssigned := 0
	for _, code := range unitCodes {
		plotsInUnit := make([]string, 0, len(unitPlots[code]))
		for p := range unitPlots[code] {
			plotsInUnit = append(plotsInUnit, p)
		}
		sortNaturalStrings(plotsInUnit)
		unitName, nameSource := nameLookup.resolve(code)
		rows = append(rows, SUsWithPlotsRow{
			SiteUnit:    code,
			UnitName:    unitName,
			NameSource:  nameSource,
			PlotCount:   len(plotsInUnit),
			PlotNumbers: plotsInUnit,
			PlotList:    strings.Join(plotsInUnit, ", "),
		})
		totalAssigned += len(plotsInUnit)
	}

	if includeUnassigned && len(unassigned) > 0 {
		rows = append(rows, SUsWithPlotsRow{
			SiteUnit:    "(Unassigned)",
			UnitName:    "Plots not assigned to a Site Unit",
			PlotCount:   len(unassigned),
			PlotNumbers: append([]string{}, unassigned...),
			PlotList:    strings.Join(unassigned, ", "),
		})
	}

	if len(rows) == 0 && fallbackNotice == "" && suName != "" && suName != "None" {
		if len(su.Rows) == 0 {
			fallbackNotice = fmt.Sprintf(
				"Site Unit table %q has no assigned plots. All %d project plots are currently unassigned.",
				suName, len(unassigned),
			)
		} else if len(excludedUnits) > 0 {
			fallbackNotice = fmt.Sprintf(
				"All %d Site Unit rows in %q were filtered out by active exclusion rules.",
				excludedPlotCount, suName,
			)
		}
	}

	applied := []string(nil)
	if len(exclusionPatterns) > 0 {
		applied = append([]string{}, exclusionPatterns...)
	}

	return &SUsWithPlotsReport{
		ContextID:          contextID,
		Title:              title,
		Project:            project,
		SU:                 suName,
		ScopeLabel:         scopeLabel,
		FallbackNotice:     fallbackNotice,
		TotalUnits:         len(unitCodes),
		TotalAssignedPlots: totalAssigned,
		TotalProjectPlots:  len(projectPlots),
		UnassignedCount:    len(unassigned),
		UnassignedPlots:    unassigned,
		ExcludedUnitCount:  len(excludedUnits),
		ExcludedPlotCount:  excludedPlotCount,
		AppliedExclusions:  applied,
		Rows:               rows,
	}, nil
}

type siteUnitNameIndex struct {
	exact   map[string]map[string]bool
	folded  map[string]map[string]bool
	compact map[string]map[string]bool
}

type siteUnitNameLookup struct {
	master siteUnitNameIndex
	user   siteUnitNameIndex
}

func newSiteUnitNameIndex() siteUnitNameIndex {
	return siteUnitNameIndex{
		exact:   map[string]map[string]bool{},
		folded:  map[string]map[string]bool{},
		compact: map[string]map[string]bool{},
	}
}

func compactSiteUnitKey(code string) string {
	var b strings.Builder
	b.Grow(len(code))
	for _, r := range code {
		if !unicode.IsSpace(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

func (idx *siteUnitNameIndex) add(code, name string) {
	trimmedCode := strings.TrimSpace(code)
	trimmedName := strings.TrimSpace(name)
	if trimmedCode == "" || trimmedName == "" {
		return
	}
	addBucket := func(m map[string]map[string]bool, key string) {
		if m[key] == nil {
			m[key] = map[string]bool{}
		}
		m[key][trimmedName] = true
	}
	addBucket(idx.exact, trimmedCode)
	addBucket(idx.folded, strings.ToLower(trimmedCode))
	if ck := compactSiteUnitKey(trimmedCode); ck != "" {
		addBucket(idx.compact, ck)
	}
}

func resolveNameBucket(bucket map[string]bool) (string, bool) {
	if len(bucket) == 0 {
		return "", false
	}
	names := make([]string, 0, len(bucket))
	for n := range bucket {
		names = append(names, n)
	}
	slices.Sort(names)
	return strings.Join(names, "; "), true
}

func (idx *siteUnitNameIndex) lookup(code string) (string, bool) {
	trimmed := strings.TrimSpace(code)
	if trimmed == "" {
		return "", false
	}
	if name, ok := resolveNameBucket(idx.exact[trimmed]); ok {
		return name, true
	}
	if name, ok := resolveNameBucket(idx.folded[strings.ToLower(trimmed)]); ok {
		return name, true
	}
	if ck := compactSiteUnitKey(trimmed); ck != "" {
		if name, ok := resolveNameBucket(idx.compact[ck]); ok {
			return name, true
		}
	}
	return "", false
}

func (l *siteUnitNameLookup) resolve(code string) (string, string) {
	if name, ok := l.master.lookup(code); ok {
		return name, "master"
	}
	if name, ok := l.user.lookup(code); ok {
		return name, "user"
	}
	return "", ""
}

func buildSiteUnitNameLookup(
	ctx context.Context,
	master, userUnits vprocore.ProjectMetadataTable,
) (*siteUnitNameLookup, error) {
	lookup := &siteUnitNameLookup{
		master: newSiteUnitNameIndex(),
		user:   newSiteUnitNameIndex(),
	}
	populate := func(target *siteUnitNameIndex, table vprocore.ProjectMetadataTable, required bool) error {
		if len(table.Columns) == 0 {
			return nil
		}
		cols, err := vprocore.SiteUnitTransferColumns(table, "SiteSeries", "SiteSeriesLongName")
		if err != nil {
			if required {
				return fmt.Errorf("MasterSiteUnitList schema: %w", err)
			}
			return nil
		}
		sciIdx := -1
		for i, c := range table.Columns {
			if strings.EqualFold(c.Name, "SiteSeriesScientificName") {
				sciIdx = i
				break
			}
		}
		for _, row := range table.Rows {
			if err := ctx.Err(); err != nil {
				return err
			}
			code, ok := metadataCellText(row.Cells[cols["SiteSeries"]])
			if !ok {
				continue
			}
			name, ok := metadataCellText(row.Cells[cols["SiteSeriesLongName"]])
			if !ok && sciIdx >= 0 && sciIdx < len(row.Cells) {
				name, ok = metadataCellText(row.Cells[sciIdx])
			}
			if ok {
				target.add(code, name)
			}
		}
		return nil
	}
	if err := populate(&lookup.master, master, true); err != nil {
		return nil, err
	}
	if err := populate(&lookup.user, userUnits, false); err != nil {
		return nil, err
	}
	return lookup, nil
}

// matchSUsWithPlotsExclusion mirrors the BEC SiteUnit exclusion semantics (.support/.poor/.nudum
// dot-qualifiers, wildcards '*'/'?', or substring matching) without introducing a Layer-2 import.
func matchSUsWithPlotsExclusion(siteUnit string, patterns []string) bool {
	trimmed := strings.TrimSpace(siteUnit)
	if trimmed == "" || len(patterns) == 0 {
		return false
	}
	lowerUnit := strings.ToLower(trimmed)
	for _, pat := range patterns {
		lowerPat := strings.ToLower(strings.TrimSpace(pat))
		if lowerPat == "" {
			continue
		}
		if strings.ContainsAny(lowerPat, "*?") {
			if matchWildcardFold(lowerPat, lowerUnit) {
				return true
			}
			continue
		}
		if strings.HasPrefix(lowerPat, ".") {
			if strings.HasSuffix(lowerUnit, lowerPat) ||
				strings.Contains(lowerUnit, lowerPat+".") ||
				strings.Contains(lowerUnit, lowerPat+"-") ||
				strings.Contains(lowerUnit, lowerPat+"_") ||
				strings.Contains(lowerUnit, lowerPat+" ") {
				return true
			}
			continue
		}
		if strings.Contains(lowerUnit, lowerPat) {
			return true
		}
	}
	return false
}

func matchWildcardFold(pattern, target string) bool {
	p := []rune(pattern)
	s := []rune(target)
	pi, si := 0, 0
	starIdx, matchIdx := -1, 0
	for si < len(s) {
		if pi < len(p) && (p[pi] == '?' || p[pi] == s[si]) {
			pi++
			si++
		} else if pi < len(p) && p[pi] == '*' {
			starIdx = pi
			matchIdx = si
			pi++
		} else if starIdx != -1 {
			pi = starIdx + 1
			matchIdx++
			si = matchIdx
		} else {
			return false
		}
	}
	for pi < len(p) && p[pi] == '*' {
		pi++
	}
	return pi == len(p)
}

type naturalToken struct {
	isNum bool
	text  string // canonical stripped digits (if isNum) or lowercased text
}

func tokenizeNatural(s string) []naturalToken {
	tokens := make([]naturalToken, 0, 4)
	i := 0
	for i < len(s) {
		if s[i] >= '0' && s[i] <= '9' {
			start := i
			for i < len(s) && s[i] >= '0' && s[i] <= '9' {
				i++
			}
			digits := strings.TrimLeft(s[start:i], "0")
			if digits == "" {
				digits = "0"
			}
			tokens = append(tokens, naturalToken{isNum: true, text: digits})
		} else {
			start := i
			for i < len(s) && !(s[i] >= '0' && s[i] <= '9') {
				i++
			}
			tokens = append(tokens, naturalToken{isNum: false, text: strings.ToLower(s[start:i])})
		}
	}
	return tokens
}

func compareNaturalStrings(a, b string) int {
	if a == b {
		return 0
	}
	ta := tokenizeNatural(a)
	tb := tokenizeNatural(b)
	n := min(len(ta), len(tb))
	for i := 0; i < n; i++ {
		if ta[i].isNum && tb[i].isNum {
			if len(ta[i].text) != len(tb[i].text) {
				if len(ta[i].text) < len(tb[i].text) {
					return -1
				}
				return 1
			}
			if ta[i].text != tb[i].text {
				return strings.Compare(ta[i].text, tb[i].text)
			}
			continue
		}
		if ta[i].isNum != tb[i].isNum {
			if ta[i].isNum {
				return -1
			}
			return 1
		}
		if ta[i].text != tb[i].text {
			return strings.Compare(ta[i].text, tb[i].text)
		}
	}
	if len(ta) != len(tb) {
		if len(ta) < len(tb) {
			return -1
		}
		return 1
	}
	// Deterministic raw tie-breaker (e.g., "007" < "07" < "7" and case order).
	return strings.Compare(a, b)
}

func sortNaturalStrings(items []string) {
	sort.Slice(items, func(i, j int) bool {
		return compareNaturalStrings(items[i], items[j]) < 0
	})
}

// RenderSUsWithPlotsHTML builds the Table of Site Units with Plots and renders a
// self-contained, offline, print-ready HTML report using BC Government Navy/Gold styling.
func RenderSUsWithPlotsHTML(
	contexts *vprocore.ContextService,
	ctx context.Context,
	contextID string,
	req SUsWithPlotsRequest,
) (*reportcore.HTMLReportResult, error) {
	report, err := BuildSUsWithPlotsReport(contexts, ctx, contextID, req)
	if err != nil {
		return nil, err
	}
	return RenderSUsWithPlotsHTMLFromReport(report)
}

// RenderSUsWithPlotsHTMLFromReport renders a pre-computed SUsWithPlotsReport into
// print-ready, zero-external-asset BC Government styled HTML.
func RenderSUsWithPlotsHTMLFromReport(report *SUsWithPlotsReport) (*reportcore.HTMLReportResult, error) {
	if report == nil {
		return nil, errors.New("Table of Site Units with Plots HTML rendering requires a report")
	}

	rows := make([]reportcore.HTMLReportRow, 0, len(report.Rows)+1)
	for _, r := range report.Rows {
		rows = append(rows, reportcore.HTMLReportRow{
			Cells: []string{
				r.SiteUnit,
				r.UnitName,
				strconv.Itoa(r.PlotCount),
				r.PlotList,
			},
		})
	}

	unitWord := "site units"
	if report.TotalUnits == 1 {
		unitWord = "site unit"
	}
	rows = append(rows, reportcore.HTMLReportRow{
		Cells: []string{
			"Total",
			fmt.Sprintf("%d %s", report.TotalUnits, unitWord),
			strconv.Itoa(report.TotalAssignedPlots),
			fmt.Sprintf("Unassigned plots: %d of %d total project plots", report.UnassignedCount, report.TotalProjectPlots),
		},
		IsSummary: true,
	})

	tables := []reportcore.HTMLReportTable{
		{
			Title:       "Site Units with Assigned Plots",
			PlotCount:   report.TotalAssignedPlots,
			Headers:     []string{"Site Unit", "Site Unit Name", "Plot Count", "Plot Numbers"},
			NumericCols: []bool{false, false, true, false},
			Rows:        rows,
		},
	}

	hasUnassignedRow := false
	for _, r := range report.Rows {
		if r.SiteUnit == "(Unassigned)" {
			hasUnassignedRow = true
			break
		}
	}
	if report.UnassignedCount > 0 && !hasUnassignedRow {
		tables = append(tables, reportcore.HTMLReportTable{
			Title:       "Unassigned Project Plots",
			Subtitle:    "Plots in the active project that are not assigned to any Site Unit.",
			PlotCount:   report.UnassignedCount,
			Headers:     []string{"Status", "Plot Count", "Plot Numbers"},
			NumericCols: []bool{false, true, false},
			Rows: []reportcore.HTMLReportRow{
				{
					Cells: []string{
						"Unassigned",
						strconv.Itoa(report.UnassignedCount),
						strings.Join(report.UnassignedPlots, ", "),
					},
				},
			},
		})
	}

	badges := []reportcore.HTMLReportBadge{
		{Label: "Site Units", Value: strconv.Itoa(report.TotalUnits)},
		{Label: "Assigned Plots", Value: strconv.Itoa(report.TotalAssignedPlots)},
		{Label: "Unassigned Plots", Value: strconv.Itoa(report.UnassignedCount)},
		{Label: "Project Plots", Value: strconv.Itoa(report.TotalProjectPlots)},
	}
	if report.ExcludedPlotCount > 0 {
		badges = append(badges, reportcore.HTMLReportBadge{
			Label: "Excluded Plots",
			Value: fmt.Sprintf("%d (%d units)", report.ExcludedPlotCount, report.ExcludedUnitCount),
		})
	}

	footnotes := []string{
		"Plot numbers are displayed verbatim as text so leading zeroes (for example, 00337) are preserved.",
	}
	if len(report.AppliedExclusions) > 0 {
		footnotes = append(footnotes,
			fmt.Sprintf("Active Site Unit exclusion filters: %s.", strings.Join(report.AppliedExclusions, ", ")),
		)
	}

	rendered, err := reportcore.RenderQuartoHTMLReport(reportcore.HTMLReportDocument{
		Title:      report.Title,
		Subtitle:   "Summary of BEC Site Units, full unit names, plot counts, and assigned plot numbers.",
		ReportKind: "Table of Site Units with Plots",
		Project:    report.Project,
		SU:         report.SU,
		ScopeLabel: report.ScopeLabel,
		UnitCount:  report.TotalUnits,
		PlotCount:  report.TotalAssignedPlots,
		Badges:     badges,
		Notice:     report.FallbackNotice,
		Tables:     tables,
		Footnotes:  footnotes,
	})
	if err != nil {
		return nil, err
	}
	return &rendered, nil
}
