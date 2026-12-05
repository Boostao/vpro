package envreport

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/boostao/vpro/app/internal/reports/reportcore"
	"github.com/boostao/vpro/app/internal/vprocore"
)

func activeEnvSUTableRowCount(ctx context.Context, tx *sql.Tx, suName string) (int, error) {
	if suName == "" || suName == "None" || suName == "USysSuTableDynamic" {
		return 0, nil
	}
	var count int
	err := tx.QueryRowContext(
		ctx,
		`SELECT COUNT(*) FROM su.`+vprocore.QuoteHeaderIdentifier(suName+"_SU"),
	).Scan(&count)
	return count, err
}

func formatEnvEmptySUFallbackNotice(suName, baseNotice string) string {
	prefix := fmt.Sprintf("Site Unit table %q has no assigned plots;", suName)
	if strings.HasPrefix(baseNotice, "No Site Unit table is selected;") {
		return prefix + strings.TrimPrefix(baseNotice, "No Site Unit table is selected;")
	}
	if strings.TrimSpace(baseNotice) != "" {
		return prefix + " " + baseNotice
	}
	return prefix + " automatically included all project plots."
}

func resolveQuickSummaryEnvPrefs(
	ctx context.Context,
	prefs *vprocore.DesktopConfig,
	sel vprocore.DesktopSelection,
	req QuickSummaryEnvironmentRequest,
) (vals SiteUnitSummaryFullPreferenceValues, effectiveUnitType int, scopeLabel, fallbackNotice string, changes map[string]any) {
	vals = SiteUnitSummaryFullPreferenceValues{
		Method:           1,
		SiteUnitType:     1,
		OrderBy:          1,
		IncludeSpecies:   0,
		CoverCalculation: 1,
		AndOr:            1,
	}
	if prefs != nil {
		if loaded, err := readSiteUnitSummaryFullPreferenceValues(ctx, prefs); err == nil {
			vals = loaded
		}
	}
	changes = map[string]any{}
	if req.Method != nil && (*req.Method == 1 || *req.Method == 2) {
		vals.Method = *req.Method
		changes["SEOptValueMethod"] = vals.Method
	}
	if req.SiteUnitType != nil && (*req.SiteUnitType >= 1 && *req.SiteUnitType <= 3) {
		vals.SiteUnitType = *req.SiteUnitType
		changes["SESuType"] = vals.SiteUnitType
	}
	if req.OrderBy != nil && (*req.OrderBy == 1 || *req.OrderBy == 2) {
		vals.OrderBy = *req.OrderBy
		changes["SEOrderBy"] = vals.OrderBy
	}
	if req.IncludeSpecies != nil && (*req.IncludeSpecies == 0 || *req.IncludeSpecies == 1) {
		vals.IncludeSpecies = *req.IncludeSpecies
		changes["SEIncludeSppSummary"] = vals.IncludeSpecies
	}
	if req.CoverCalculation != nil && (*req.CoverCalculation >= 1 && *req.CoverCalculation <= 2) {
		vals.CoverCalculation = *req.CoverCalculation
		changes["SECoverCalc"] = vals.CoverCalculation
	}
	if req.AndOr != nil && (*req.AndOr >= 1 && *req.AndOr <= 2) {
		vals.AndOr = *req.AndOr
		changes["SEOptAndOr"] = vals.AndOr
	}
	if req.PresenceGreaterThan != nil && *req.PresenceGreaterThan >= 0 && *req.PresenceGreaterThan <= 100 {
		vals.PresenceGreaterThan = *req.PresenceGreaterThan
		changes["SESelectSppPresent"] = vals.PresenceGreaterThan
	}
	if req.CoverGreaterThan != nil && *req.CoverGreaterThan >= 0 && *req.CoverGreaterThan <= 100 {
		vals.CoverGreaterThan = *req.CoverGreaterThan
		changes["SESelectSppCover"] = vals.CoverGreaterThan
	}

	effectiveUnitType = vals.SiteUnitType
	if effectiveUnitType == 1 && (sel.SU == "" || sel.SU == "None") {
		effectiveUnitType = 3
		fallbackNotice = "No Site Unit table is selected; automatically grouped project plots by Zone, SubZone, and SiteSeries."
	}
	if effectiveUnitType == 2 && (sel.Hierarchy == "" || sel.Hierarchy == "None") {
		if sel.SU != "" && sel.SU != "None" {
			effectiveUnitType = 1
			fallbackNotice = "No Hierarchy is selected; automatically fell back to the active Site Unit table."
		} else {
			effectiveUnitType = 3
			fallbackNotice = "No Hierarchy or Site Unit table is selected; automatically grouped project plots by Zone, SubZone, and SiteSeries."
		}
	}

	switch effectiveUnitType {
	case 1:
		scopeLabel = "Site Unit: " + sel.SU
	case 2:
		scopeLabel = "Hierarchy Breakpoints: " + sel.Hierarchy
	default:
		scopeLabel = "Field-Derived (Zone / SubZone / SiteSeries)"
	}
	return vals, effectiveUnitType, scopeLabel, fallbackNotice, changes
}

// QuickExportSummaryEnvironmentWorkbook runs Summary Environment in one step:
// handles ActiveSU=="None" via field-derived fallback, automatically chooses standard vs extended
// workbook (eliminating the "requires extended summary workbook" error!), writes .xlsx, and optionally opens it.
func QuickExportSummaryEnvironmentWorkbook(
	contexts *vprocore.ContextService,
	ctx context.Context,
	contextID string,
	req QuickSummaryEnvironmentRequest,
) (*QuickEnvReportExportResult, error) {
	if contexts == nil || ctx == nil {
		return nil, errors.New("Summary Environment quick export requires active context")
	}
	return vprocore.WithContextPlotRequest(ctx, contexts, contextID, func(plots *vprocore.PlotService) (*QuickEnvReportExportResult, error) {
		owner := plots.Projects.Sqlite
		vals, effectiveUnitType, scopeLabel, fallbackNotice, changes := resolveQuickSummaryEnvPrefs(ctx, plots.Projects.Preferences, owner.Selection, req)
		prefsSaved := false
		if shouldSaveQuickEnvPreferences(req.SavePreferences) && len(changes) > 0 && plots.Projects.Preferences != nil {
			if plots.Projects.Preferences.Update("ReportOptions", changes) == nil {
				prefsSaved = true
			}
		}

		var (
			wb      siteUnitSummaryWorkbook
			preview SiteUnitSummaryPreview
		)
		_, err := vprocore.WithOwnedPreferenceSnapshot(ctx, plots, vprocore.PublicationReadSnapshotHooks{}, func(owner *vprocore.SqliteContext, tx *sql.Tx) (struct{}, error) {
			if effectiveUnitType == 1 && owner.Selection.SU != "" && owner.Selection.SU != "None" && owner.Selection.SU != "USysSuTableDynamic" {
				suRows, countErr := activeEnvSUTableRowCount(ctx, tx, owner.Selection.SU)
				if countErr == nil && suRows == 0 {
					if req.SiteUnitType != nil && *req.SiteUnitType == 1 {
						return struct{}{}, fmt.Errorf("Site Unit table %q has no assigned plots. Assign plots to this Site Unit table or switch Site Unit Type to Field-Derived (Zone / SubZone / SiteSeries).", owner.Selection.SU)
					}
					effectiveUnitType = 3
					scopeLabel = "Field-Derived (Zone / SubZone / SiteSeries)"
					fallbackNotice = fmt.Sprintf("Site Unit table %q has no assigned plots; automatically grouped project plots by Zone, SubZone, and SiteSeries.", owner.Selection.SU)
				}
			}
			extended := vals.OrderBy == 2 || vals.IncludeSpecies == 1
			if extended {
				input, rErr := readSiteUnitQuickVegetationSourceWithScope(ctx, owner, tx, contextID, vals.Method, effectiveUnitType)
				if rErr != nil {
					return struct{}{}, rErr
				}
				extOpts := SiteUnitSummaryExtendedWorkbookOptions{
					Method:              vals.Method,
					OrderBy:             vals.OrderBy,
					IncludeSpecies:      vals.IncludeSpecies,
					CoverCalculation:    vals.CoverCalculation,
					AndOr:               vals.AndOr,
					PresenceGreaterThan: vals.PresenceGreaterThan,
					CoverGreaterThan:    vals.CoverGreaterThan,
				}
				if extOpts.IncludeSpecies == 0 {
					extOpts.OrderBy = 2
					extOpts.CoverCalculation = 1
					extOpts.AndOr = 1
					extOpts.PresenceGreaterThan = 0
					extOpts.CoverGreaterThan = 0
				}
				src := siteUnitSummaryExtendedSource{
					Input:   input,
					Options: extOpts,
				}
				w, envPrev, _, pErr := prepareSiteUnitSummaryExtendedSource(ctx, src)
				if pErr != nil {
					return struct{}{}, pErr
				}
				wb = w
				preview = envPrev
				return struct{}{}, nil
			}

			input, rErr := readSiteUnitSummaryWorkbookSourceWithScope(ctx, owner, tx, contextID, vals.Method, effectiveUnitType)
			if rErr != nil {
				return struct{}{}, rErr
			}
			w, wErr := prepareSiteUnitSummaryWorkbook(ctx, input.Preview)
			if wErr != nil {
				return struct{}{}, wErr
			}
			wb = w
			preview = input.Preview
			return struct{}{}, nil
		})
		if err != nil {
			return nil, err
		}

		outPath, shaHex, err := reportcore.WriteQuickWorkbookAtomic(ctx, req.DestinationPath, plots.Projects.Root, owner.Selection.Project, "SummaryEnvironment", wb.Bytes)
		if err != nil {
			return nil, err
		}
		opened, spreadNotice := reportcore.MaybeOpenInSpreadsheetApp(ctx, plots.Projects.Preferences, outPath, req.OpenInSpreadsheet)

		totalPlots := 0
		for _, u := range preview.Report.Units {
			totalPlots += len(u.Plots)
		}
		methodLabel := "Mean"
		if vals.Method == 2 {
			methodLabel = "Interquartile"
		}
		return &QuickEnvReportExportResult{
			ReportKind:          "summary_environment",
			Title:               "Summary Environment (" + methodLabel + ")",
			Project:             preview.Report.Project,
			SU:                  preview.Report.SU,
			ScopeLabel:          scopeLabel,
			FallbackNotice:      fallbackNotice,
			UnitCount:           len(preview.Report.Units),
			PlotCount:           totalPlots,
			Path:                outPath,
			SHA256:              shaHex,
			Bytes:               len(wb.Bytes),
			PreferencesSaved:    prefsSaved,
			OpenedInSpreadsheet: opened,
			SpreadsheetNotice:   spreadNotice,
		}, nil
	})
}

// RenderSummaryEnvironmentHTMLReport renders a self-contained Quarto-style HTML Summary Environment report.
func RenderSummaryEnvironmentHTMLReport(
	contexts *vprocore.ContextService,
	ctx context.Context,
	contextID string,
	req QuickSummaryEnvironmentRequest,
) (*reportcore.HTMLReportResult, error) {
	if contexts == nil || ctx == nil {
		return nil, errors.New("Summary Environment HTML report requires active context")
	}
	return vprocore.WithContextPlotRequest(ctx, contexts, contextID, func(plots *vprocore.PlotService) (*reportcore.HTMLReportResult, error) {
		owner := plots.Projects.Sqlite
		vals, effectiveUnitType, scopeLabel, fallbackNotice, changes := resolveQuickSummaryEnvPrefs(ctx, plots.Projects.Preferences, owner.Selection, req)
		if shouldSaveQuickEnvPreferences(req.SavePreferences) && len(changes) > 0 && plots.Projects.Preferences != nil {
			_ = plots.Projects.Preferences.Update("ReportOptions", changes)
		}

		var speciesPreview *SiteUnitSpeciesListPreview
		preview, err := vprocore.WithOwnedPreferenceSnapshot(ctx, plots, vprocore.PublicationReadSnapshotHooks{}, func(owner *vprocore.SqliteContext, tx *sql.Tx) (SiteUnitSummaryPreview, error) {
			if effectiveUnitType == 1 && owner.Selection.SU != "" && owner.Selection.SU != "None" && owner.Selection.SU != "USysSuTableDynamic" {
				suRows, countErr := activeEnvSUTableRowCount(ctx, tx, owner.Selection.SU)
				if countErr == nil && suRows == 0 {
					if req.SiteUnitType != nil && *req.SiteUnitType == 1 {
						return SiteUnitSummaryPreview{}, fmt.Errorf("Site Unit table %q has no assigned plots. Assign plots to this Site Unit table or switch Site Unit Type to Field-Derived (Zone / SubZone / SiteSeries).", owner.Selection.SU)
					}
					effectiveUnitType = 3
					scopeLabel = "Field-Derived (Zone / SubZone / SiteSeries)"
					fallbackNotice = fmt.Sprintf("Site Unit table %q has no assigned plots; automatically grouped project plots by Zone, SubZone, and SiteSeries.", owner.Selection.SU)
				}
			}
			if vals.IncludeSpecies == 1 {
				input, rErr := readSiteUnitQuickVegetationSourceWithScope(ctx, owner, tx, contextID, vals.Method, effectiveUnitType)
				if rErr != nil {
					return SiteUnitSummaryPreview{}, rErr
				}
				spPrev, sErr := siteUnitSummarySpeciesPreview(ctx, input, SiteUnitSpeciesListRequest{
					Method:              vals.Method,
					OrderBy:             vals.OrderBy,
					CoverCalculation:    vals.CoverCalculation,
					AndOr:               vals.AndOr,
					PresenceGreaterThan: vals.PresenceGreaterThan,
					CoverGreaterThan:    vals.CoverGreaterThan,
				})
				if sErr != nil {
					return SiteUnitSummaryPreview{}, sErr
				}
				speciesPreview = &spPrev
				return spPrev.Environment, nil
			}
			input, rErr := readSiteUnitSummaryWorkbookSourceWithScope(ctx, owner, tx, contextID, vals.Method, effectiveUnitType)
			if rErr != nil {
				return SiteUnitSummaryPreview{}, rErr
			}
			return input.Preview, nil
		})
		if err != nil {
			return nil, err
		}

		rep := preview.Report
		headers := make([]string, 0, len(rep.Units)+1)
		numCols := make([]bool, 0, len(rep.Units)+1)
		headers = append(headers, "Environmental Attribute")
		numCols = append(numCols, false)
		totalPlots := 0
		for _, u := range rep.Units {
			totalPlots += len(u.Plots)
			headers = append(headers, fmt.Sprintf("%s (n=%d)", u.Code, len(u.Plots)))
			numCols = append(numCols, false)
		}

		rows := make([]reportcore.HTMLReportRow, 0, len(rep.Fields)+4)
		lastSection := ""
		for fIdx, field := range rep.Fields {
			if field.Section != "" && field.Section != lastSection {
				rows = append(rows, reportcore.HTMLReportRow{
					Cells:     []string{field.Section},
					IsHeading: true,
				})
				lastSection = field.Section
			}
			cells := make([]string, 0, len(rep.Units)+1)
			cells = append(cells, field.Label)
			for _, u := range rep.Units {
				val := ""
				if fIdx < len(u.Values) {
					val = u.Values[fIdx]
				}
				cells = append(cells, val)
			}
			rows = append(rows, reportcore.HTMLReportRow{Cells: cells})
		}

		tables := []reportcore.HTMLReportTable{
			{
				Title:       "Site Unit Environmental Summary",
				PlotCount:   totalPlots,
				Headers:     headers,
				NumericCols: numCols,
				Rows:        rows,
			},
		}
		if speciesPreview != nil {
			for _, spUnit := range speciesPreview.Units {
				spRows := make([]reportcore.HTMLReportRow, 0)
				for _, grp := range spUnit.Groups {
					includedRows := make([]SiteUnitSpeciesListRow, 0, len(grp.Rows))
					for _, r := range grp.Rows {
						if r.Included {
							includedRows = append(includedRows, r)
						}
					}
					if len(includedRows) == 0 {
						continue
					}
					if strings.TrimSpace(grp.Caption) != "" {
						spRows = append(spRows, reportcore.HTMLReportRow{
							Cells:     []string{grp.Caption},
							IsHeading: true,
						})
					}
					for _, r := range includedRows {
						spRows = append(spRows, reportcore.HTMLReportRow{
							Cells: []string{
								r.Species,
								reportcore.FormatMetadataCellText(r.ScientificName),
								reportcore.FormatMetadataCellText(r.EnglishName),
								r.Presence,
								r.Cover,
							},
						})
					}
				}
				tables = append(tables, reportcore.HTMLReportTable{
					Title:       "Species Summary — " + spUnit.Code,
					PlotCount:   spUnit.NPlots,
					Headers:     []string{"Species", "Scientific Name", "English Name", "Presence (%)", "Cover (%)"},
					NumericCols: []bool{false, false, false, true, true},
					Rows:        spRows,
				})
			}
		}

		methodLabel := "Mean"
		if vals.Method == 2 {
			methodLabel = "Interquartile"
		}
		rendered, err := reportcore.RenderQuartoHTMLReport(reportcore.HTMLReportDocument{
			Title:      "Summary Environment Report",
			Subtitle:   "Summary method: " + methodLabel,
			ReportKind: "Summary Environment",
			Project:    rep.Project,
			SU:         rep.SU,
			ScopeLabel: scopeLabel,
			UnitCount:  len(rep.Units),
			PlotCount:  totalPlots,
			Notice:     fallbackNotice,
			Tables:     tables,
		})
		if err != nil {
			return nil, err
		}
		return &rendered, nil
	})
}
