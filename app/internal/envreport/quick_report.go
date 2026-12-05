package envreport

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/boostao/vpro/app/internal/reports/reportcore"
	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
)

// QuickEnvReportExportResult summarizes a streamlined one-step environment workbook export.
type QuickEnvReportExportResult struct {
	ReportKind          string `json:"reportKind"`
	Title               string `json:"title"`
	Project             string `json:"project"`
	SU                  string `json:"su"`
	ScopeLabel          string `json:"scopeLabel"`
	FallbackNotice      string `json:"fallbackNotice,omitempty"`
	UnitCount           int    `json:"unitCount"`
	PlotCount           int    `json:"plotCount"`
	Path                string `json:"path"`
	SHA256              string `json:"sha256"`
	Bytes               int    `json:"bytes"`
	PreferencesSaved    bool   `json:"preferencesSaved"`
	OpenedInSpreadsheet bool   `json:"openedInSpreadsheet"`
	SpreadsheetNotice   string `json:"spreadsheetNotice,omitempty"`
}

// QuickLongEnvironmentRequest configures one-step Long Environment HTML or XLSX generation.
type QuickLongEnvironmentRequest struct {
	Title             *string `json:"title,omitempty"`
	ScopeMode         string  `json:"scopeMode,omitempty"` // "auto" | "su" | "zone-subzone" | "all-plots"
	SavePreferences   *bool   `json:"savePreferences,omitempty"`
	DestinationPath   string  `json:"destinationPath,omitempty"`
	OpenInSpreadsheet bool    `json:"openInSpreadsheet,omitempty"`
}

func (r *QuickLongEnvironmentRequest) UnmarshalJSON(data []byte) error {
	type plain QuickLongEnvironmentRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

// QuickSummaryEnvironmentRequest configures one-step Summary Environment (Site Unit Summary) generation.
type QuickSummaryEnvironmentRequest struct {
	Method              *int   `json:"method,omitempty"`       // 1 = Mean, 2 = Interquartile
	SiteUnitType        *int   `json:"siteUnitType,omitempty"` // 1 = Normal SU, 2 = Hierarchy Breakpoints, 3 = Field-Derived
	OrderBy             *int   `json:"orderBy,omitempty"`      // 1 = Layer, 2 = Lifeform
	IncludeSpecies      *int   `json:"includeSpecies,omitempty"`
	CoverCalculation    *int   `json:"coverCalculation,omitempty"`
	AndOr               *int   `json:"andOr,omitempty"`
	PresenceGreaterThan *int   `json:"presenceGreaterThan,omitempty"`
	CoverGreaterThan    *int   `json:"coverGreaterThan,omitempty"`
	SavePreferences     *bool  `json:"savePreferences,omitempty"`
	DestinationPath     string `json:"destinationPath,omitempty"`
	OpenInSpreadsheet   bool   `json:"openInSpreadsheet,omitempty"`
}

func (r *QuickSummaryEnvironmentRequest) UnmarshalJSON(data []byte) error {
	type plain QuickSummaryEnvironmentRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

// QuickSubzoneMatrixRequest configures one-step Subzone Matrix XLSX generation.
type QuickSubzoneMatrixRequest struct {
	DestinationPath   string `json:"destinationPath,omitempty"`
	OpenInSpreadsheet bool   `json:"openInSpreadsheet,omitempty"`
}

func (r *QuickSubzoneMatrixRequest) UnmarshalJSON(data []byte) error {
	type plain QuickSubzoneMatrixRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

func shouldSaveQuickEnvPreferences(flag *bool) bool {
	return flag == nil || *flag
}

func buildQuickEnvFallbackSU(ctx context.Context, env vprocore.ProjectMetadataTable, scopeMode string) (
	suTable vprocore.ProjectMetadataTable, syntheticSU, scopeLabel, notice string, err error,
) {
	ec, err := vprocore.SiteUnitTransferColumns(env, "PlotNumber")
	if err != nil {
		return vprocore.ProjectMetadataTable{}, "", "", "", fmt.Errorf("Env schema for fallback scope: %w", err)
	}
	colIdx := func(name string) int {
		for i, c := range env.Columns {
			if strings.EqualFold(c.Name, name) {
				return i
			}
		}
		return -1
	}
	zoneIdx := colIdx("Zone")
	subZoneIdx := colIdx("SubZone")
	seriesIdx := colIdx("SiteSeries")

	mode := strings.ToLower(strings.TrimSpace(scopeMode))
	if mode == "" || mode == "auto" || mode == "su" {
		hasBGC := false
		for _, row := range env.Rows {
			if zoneIdx >= 0 && strings.TrimSpace(reportcore.FormatMetadataCellText(row.Cells[zoneIdx])) != "" {
				hasBGC = true
				break
			}
			if subZoneIdx >= 0 && strings.TrimSpace(reportcore.FormatMetadataCellText(row.Cells[subZoneIdx])) != "" {
				hasBGC = true
				break
			}
		}
		if hasBGC {
			mode = "zone-subzone"
		} else {
			mode = "all-plots"
		}
	}

	out := vprocore.ProjectMetadataTable{
		Columns: []vprocore.ProjectMetadataColumn{
			{Name: "PlotNumber", DeclaredType: "TEXT"},
			{Name: "SiteUnit", DeclaredType: "TEXT"},
		},
		Rows: make([]vprocore.ProjectMetadataRow, 0, len(env.Rows)),
	}
	seen := map[string]bool{}
	for _, row := range env.Rows {
		if err := ctx.Err(); err != nil {
			return vprocore.ProjectMetadataTable{}, "", "", "", err
		}
		plotCell := row.Cells[ec["PlotNumber"]]
		plotStr, err := reportcore.EnvironmentReportIdentity(plotCell)
		if err != nil {
			return vprocore.ProjectMetadataTable{}, "", "", "", err
		}
		if plotStr == nil || strings.TrimSpace(*plotStr) == "" || seen[*plotStr] {
			continue
		}
		seen[*plotStr] = true

		unitCode := "All Plots"
		if mode == "zone-subzone" {
			z, sz, ss := "", "", ""
			if zoneIdx >= 0 {
				z = strings.TrimSpace(reportcore.FormatMetadataCellText(row.Cells[zoneIdx]))
			}
			if subZoneIdx >= 0 {
				sz = strings.TrimSpace(reportcore.FormatMetadataCellText(row.Cells[subZoneIdx]))
			}
			if seriesIdx >= 0 {
				ss = strings.TrimSpace(reportcore.FormatMetadataCellText(row.Cells[seriesIdx]))
			}
			bgc := strings.TrimSpace(z + sz)
			switch {
			case bgc != "" && ss != "":
				unitCode = bgc + "/" + ss
			case bgc != "":
				unitCode = bgc
			case ss != "":
				unitCode = ss
			default:
				unitCode = "Unassigned"
			}
		}
		uCopy := unitCode
		out.Rows = append(out.Rows, vprocore.ProjectMetadataRow{
			RowID: row.RowID,
			Cells: []vprocore.ProjectMetadataCell{
				vprocore.CloneSiteUnitCell(plotCell),
				{Storage: "text", Text: &uCopy},
			},
		})
	}
	if len(out.Rows) == 0 {
		return vprocore.ProjectMetadataTable{}, "", "", "", errors.New("no plots were found in the active project")
	}
	if mode == "zone-subzone" {
		return out, "Field_ZoneSubZone", "Field-Derived (Zone / SubZone / SiteSeries)",
			"No Site Unit table is selected; automatically grouped all project plots by Zone, SubZone, and SiteSeries.", nil
	}
	return out, "All_Plots", "All Project Plots",
		"No Site Unit table is selected; automatically included all project plots as one group.", nil
}

func buildQuickLongEnvironmentReport(
	contexts *vprocore.ContextService,
	ctx context.Context,
	contextID string,
	req QuickLongEnvironmentRequest,
) (report reportcore.EnvironmentReport, scopeLabel, fallbackNotice string, prefsSaved bool, root string, err error) {
	_, err = vprocore.WithContextPlotRequest(ctx, contexts, contextID, func(plots *vprocore.PlotService) (struct{}, error) {
		root = plots.Projects.Root
		title := "Long Environment Report"
		if plots.Projects.Preferences != nil {
			if savedTitle, tErr := ReadLongEnvironmentPreference(plots.Projects.Preferences, ctx); tErr == nil && strings.TrimSpace(savedTitle) != "" {
				title = savedTitle
			}
		}
		if req.Title != nil {
			title = strings.TrimSpace(*req.Title)
			if title == "" {
				title = "Long Environment Report"
			}
			if shouldSaveQuickEnvPreferences(req.SavePreferences) && plots.Projects.Preferences != nil {
				if plots.Projects.Preferences.Update("ReportOptions", map[string]any{"LEReportTitle": title}) == nil {
					prefsSaved = true
				}
			}
		}
		if err := validateLongEnvironmentTitle(title); err != nil {
			return struct{}{}, err
		}

		return vprocore.WithOwnedPreferenceSnapshot(ctx, plots, vprocore.PublicationReadSnapshotHooks{}, func(owner *vprocore.SqliteContext, tx *sql.Tx) (struct{}, error) {
			env, rErr := vprocore.ReadPhysicalLocationTable(ctx, tx, "project", owner.Selection.Project+"_Env")
			if rErr != nil {
				return struct{}{}, rErr
			}
			admin, rErr := vprocore.ReadPhysicalLocationTable(ctx, tx, "project", owner.Selection.Project+"_Admin")
			if rErr != nil {
				return struct{}{}, rErr
			}
			master, rErr := vprocore.ReadPhysicalLocationTable(ctx, tx, "VLists", "MasterSiteUnitList")
			if rErr != nil {
				return struct{}{}, rErr
			}

			mode := strings.ToLower(strings.TrimSpace(req.ScopeMode))
			useActiveSU := owner.Selection.SU != "" && owner.Selection.SU != "None" && owner.Selection.SU != "USysSuTableDynamic" &&
				(mode == "" || mode == "auto" || mode == "su")

			var (
				suTable     vprocore.ProjectMetadataTable
				effectiveSU string
			)
			if useActiveSU {
				suTable, rErr = vprocore.ReadPhysicalLocationTable(ctx, tx, "su", owner.Selection.SU+"_SU")
				if rErr != nil {
					return struct{}{}, rErr
				}
				if len(suTable.Rows) == 0 {
					if mode == "su" {
						return struct{}{}, fmt.Errorf("Site Unit table %q has no assigned plots. Assign plots to this Site Unit table or switch Scope to Auto, Zone/SubZone, or All Project Plots.", owner.Selection.SU)
					}
					var fErr error
					suTable, effectiveSU, scopeLabel, fallbackNotice, fErr = buildQuickEnvFallbackSU(ctx, env, mode)
					if fErr != nil {
						return struct{}{}, fErr
					}
					fallbackNotice = formatEnvEmptySUFallbackNotice(owner.Selection.SU, fallbackNotice)
				} else {
					effectiveSU = owner.Selection.SU
					scopeLabel = "Site Unit: " + owner.Selection.SU
				}
			} else {
				var fErr error
				suTable, effectiveSU, scopeLabel, fallbackNotice, fErr = buildQuickEnvFallbackSU(ctx, env, mode)
				if fErr != nil {
					return struct{}{}, fErr
				}
			}

			planned, pErr := reportcore.PlanLongEnvironment(ctx, owner.Selection.Project, effectiveSU, title, env, admin, suTable, master)
			if pErr != nil {
				return struct{}{}, pErr
			}
			report = planned
			return struct{}{}, nil
		})
	})
	return report, scopeLabel, fallbackNotice, prefsSaved, root, err
}

// QuickExportLongEnvironmentWorkbook runs Long Environment in one step with automatic ActiveSU=="None" fallback.
func QuickExportLongEnvironmentWorkbook(
	contexts *vprocore.ContextService,
	ctx context.Context,
	contextID string,
	req QuickLongEnvironmentRequest,
) (*QuickEnvReportExportResult, error) {
	if contexts == nil || ctx == nil {
		return nil, errors.New("Long Environment quick export requires active context")
	}
	report, scopeLabel, fallbackNotice, prefsSaved, root, err := buildQuickLongEnvironmentReport(contexts, ctx, contextID, req)
	if err != nil {
		return nil, err
	}
	wb, err := prepareLongEnvironmentWorkbook(ctx, report)
	if err != nil {
		return nil, err
	}
	outPath, shaHex, err := reportcore.WriteQuickWorkbookAtomic(ctx, req.DestinationPath, root, report.Project, "LongEnvironment", wb.Bytes)
	if err != nil {
		return nil, err
	}
	opened, spreadNotice := reportcore.MaybeOpenInSpreadsheetApp(ctx, contexts.Projects.Preferences, outPath, req.OpenInSpreadsheet)

	totalPlots := 0
	for _, u := range report.Units {
		totalPlots += len(u.Plots)
	}
	return &QuickEnvReportExportResult{
		ReportKind:          "long_environment",
		Title:               report.Title,
		Project:             report.Project,
		SU:                  report.SU,
		ScopeLabel:          scopeLabel,
		FallbackNotice:      fallbackNotice,
		UnitCount:           len(report.Units),
		PlotCount:           totalPlots,
		Path:                outPath,
		SHA256:              shaHex,
		Bytes:               len(wb.Bytes),
		PreferencesSaved:    prefsSaved,
		OpenedInSpreadsheet: opened,
		SpreadsheetNotice:   spreadNotice,
	}, nil
}

// RenderLongEnvironmentHTMLReport renders a self-contained Quarto-style HTML Long Environment report.
func RenderLongEnvironmentHTMLReport(
	contexts *vprocore.ContextService,
	ctx context.Context,
	contextID string,
	req QuickLongEnvironmentRequest,
) (*reportcore.HTMLReportResult, error) {
	if contexts == nil || ctx == nil {
		return nil, errors.New("Long Environment HTML report requires active context")
	}
	report, scopeLabel, fallbackNotice, _, _, err := buildQuickLongEnvironmentReport(contexts, ctx, contextID, req)
	if err != nil {
		return nil, err
	}
	tables := make([]reportcore.HTMLReportTable, 0, len(report.Units))
	totalPlots := 0
	for _, unit := range report.Units {
		totalPlots += len(unit.Plots)
		headers := make([]string, 0, len(unit.Plots)+1)
		numCols := make([]bool, 0, len(unit.Plots)+1)
		headers = append(headers, "Attribute")
		numCols = append(numCols, false)
		for _, p := range unit.Plots {
			headers = append(headers, p.PlotNumber)
			numCols = append(numCols, false)
		}
		rows := make([]reportcore.HTMLReportRow, 0, len(report.Fields))
		for fIdx, field := range report.Fields {
			if field.Heading {
				rows = append(rows, reportcore.HTMLReportRow{
					Cells:     []string{field.Label},
					IsHeading: true,
				})
				continue
			}
			cells := make([]string, 0, len(unit.Plots)+1)
			cells = append(cells, field.Label)
			for _, p := range unit.Plots {
				val := ""
				if fIdx < len(p.Values) {
					val = reportcore.FormatMetadataCellText(p.Values[fIdx])
				}
				cells = append(cells, val)
			}
			rows = append(rows, reportcore.HTMLReportRow{Cells: cells})
		}
		subtitle := ""
		if unit.LongName != nil {
			subtitle = strings.TrimSpace(*unit.LongName)
		}
		tables = append(tables, reportcore.HTMLReportTable{
			Title:       unit.Code,
			Subtitle:    subtitle,
			PlotCount:   len(unit.Plots),
			Headers:     headers,
			NumericCols: numCols,
			Rows:        rows,
		})
	}
	rendered, err := reportcore.RenderQuartoHTMLReport(reportcore.HTMLReportDocument{
		Title:      report.Title,
		ReportKind: "Long Environment",
		Project:    report.Project,
		SU:         report.SU,
		ScopeLabel: scopeLabel,
		UnitCount:  len(report.Units),
		PlotCount:  totalPlots,
		Notice:     fallbackNotice,
		Tables:     tables,
	})
	if err != nil {
		return nil, err
	}
	return &rendered, nil
}
