package vegreport

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/boostao/vpro/app/internal/reports/reportcore"
	"github.com/boostao/vpro/app/internal/vprocore"
)

// resolveQuickSummaryOptions merges saved preferences, request overrides, and ActiveSU=="None" fallback.
func resolveQuickSummaryOptions(
	ctx context.Context,
	prefs *vprocore.DesktopConfig,
	sel vprocore.DesktopSelection,
	req QuickSummaryVegetationRequest,
) (opts SummaryVegetationWorkbookOptions, valueLimit float64, scopeLabel, fallbackNotice string, prefsToSave map[string]any, err error) {
	saved, err := readSummarySavedPresentationState(ctx, prefs, sel.SU)
	if err != nil {
		saved = SummaryVegetationAppliedPreferences{
			Title:     "Summary Vegetation Report",
			Average:   1,
			Display:   6,
			GroupBy:   1,
			UnitScope: "su",
		}
	}
	if strings.TrimSpace(saved.Title) == "" {
		saved.Title = "Summary Vegetation Report"
	}
	if saved.Average != 1 && saved.Average != 2 {
		saved.Average = 1
	}
	if saved.Display < 1 || saved.Display > 6 {
		saved.Display = 6
	}
	if saved.GroupBy < 1 || saved.GroupBy > 4 {
		saved.GroupBy = 1
	}

	changes := map[string]any{}
	if req.Title != nil {
		saved.Title = strings.TrimSpace(*req.Title)
		if saved.Title == "" {
			saved.Title = "Summary Vegetation Report"
		}
		changes["SVReportTitle"] = saved.Title
	}
	if req.Average != nil && (*req.Average == 1 || *req.Average == 2) {
		saved.Average = *req.Average
		changes["SVAvgType"] = saved.Average
	}
	if req.Display != nil && *req.Display >= 1 && *req.Display <= 6 {
		saved.Display = *req.Display
		changes["SVValue"] = saved.Display
	}
	if req.ShowClass != nil {
		saved.ShowClass = *req.ShowClass
		changes["SVShowClass"] = saved.ShowClass
	}
	if req.GroupBy != nil && *req.GroupBy >= 1 && *req.GroupBy <= 4 {
		saved.GroupBy = *req.GroupBy
		changes["SVGroupBy"] = saved.GroupBy
	}
	if req.ShowCommon != nil {
		saved.ShowCommon = *req.ShowCommon
		changes["SVShowEnglishName"] = boolToAccessInt(*req.ShowCommon)
	}
	if req.ShowGuide != nil {
		saved.ShowGuide = *req.ShowGuide
		changes["SVShowGuideName"] = boolToAccessInt(*req.ShowGuide)
	}
	if req.IncludeEnv != nil {
		saved.IncludeEnv = *req.IncludeEnv
		changes["SVIncludeEnvFields"] = boolToAccessInt(*req.IncludeEnv)
	}
	if req.CreateSummary != nil {
		saved.CreateSummary = *req.CreateSummary
		changes["SVReportSummary"] = boolToAccessInt(*req.CreateSummary)
	}
	if req.CombineVariants != nil {
		saved.CombineVariants = *req.CombineVariants
		changes["SVSubSppAsSpp"] = boolToAccessInt(*req.CombineVariants)
	}
	if req.Constancy != nil {
		saved.Constancy = *req.Constancy
		changes["SVConstancyFormat"] = boolToAccessInt(*req.Constancy)
	}
	if req.HierarchyHeader != nil {
		saved.HierarchyHeader = *req.HierarchyHeader
		changes["SVShowHierarchyHeader"] = boolToAccessInt(*req.HierarchyHeader)
	}
	if req.LumpTable != nil {
		trimmed := strings.TrimSpace(*req.LumpTable)
		if strings.EqualFold(trimmed, "None") || strings.EqualFold(trimmed, "None_Lump") {
			saved.LumpTable = ""
		} else {
			saved.LumpTable = trimmed
		}
	}
	if req.ValueLimit != nil && *req.ValueLimit >= 0 {
		saved.ValueLimit = *req.ValueLimit
		changes["SVShowValOpt"] = int(*req.ValueLimit)
	}

	reqScope := strings.ToLower(strings.TrimSpace(req.UnitScope))
	if reqScope != "" && reqScope != "auto" {
		saved.UnitScope = reqScope
	}
	if strings.TrimSpace(req.UnitField) != "" {
		saved.UnitField = strings.TrimSpace(req.UnitField)
	}

	// Graceful fallback when ActiveSU == "None" or ActiveHierarchy == "None".
	if saved.UnitScope == "" || saved.UnitScope == "auto" {
		if sel.SU != "" && sel.SU != "None" {
			saved.UnitScope = "su"
		} else if saved.UnitField != "" {
			saved.UnitScope = "field"
		} else {
			saved.UnitScope = "none"
		}
	}
	if saved.UnitScope == "su" && (sel.SU == "" || sel.SU == "None") {
		if saved.UnitField != "" {
			saved.UnitScope = "field"
			fallbackNotice = fmt.Sprintf("No Site Unit table is selected; automatically grouped project plots by %s.", saved.UnitField)
		} else {
			saved.UnitScope = "none"
			fallbackNotice = "No Site Unit table is selected; automatically summarized all project plots."
		}
	} else if (sel.SU == "" || sel.SU == "None") && (reqScope == "" || reqScope == "auto" || reqScope == "su") {
		if saved.UnitScope == "field" && saved.UnitField != "" {
			fallbackNotice = fmt.Sprintf("No Site Unit table is selected; automatically grouped project plots by %s.", saved.UnitField)
		} else {
			fallbackNotice = "No Site Unit table is selected; automatically summarized all project plots."
		}
	}
	if saved.UnitScope == "hierarchy" && (sel.Hierarchy == "" || sel.Hierarchy == "None") {
		if sel.SU != "" && sel.SU != "None" {
			saved.UnitScope = "su"
			fallbackNotice = "No Hierarchy is selected; automatically fell back to the active Site Unit table."
		} else {
			saved.UnitScope = "none"
			fallbackNotice = "No Hierarchy or Site Unit table is selected; automatically summarized all project plots."
		}
	}
	if saved.UnitScope == "field" && saved.UnitField == "" {
		saved.UnitField = "Zone"
	}

	switch saved.UnitScope {
	case "su":
		scopeLabel = "Site Unit: " + sel.SU
	case "hierarchy":
		scopeLabel = "Hierarchy: " + sel.Hierarchy
	case "field":
		scopeLabel = "Field-Derived: " + saved.UnitField
	default:
		scopeLabel = "All Project Plots"
	}

	group := summaryGroupByToGroupAndOrder(saved.GroupBy)
	showClass := saved.ShowClass
	if (saved.Display == 4 || saved.Display == 5) && showClass == 0 {
		showClass = 1
	}
	if saved.Display != 4 && saved.Display != 5 {
		showClass = 0
	}

	opts = SummaryVegetationWorkbookOptions{
		Title:      saved.Title,
		Average:    saved.Average,
		Display:    saved.Display,
		ShowClass:  showClass,
		IncludeEnv: saved.IncludeEnv,
		UnitScope:  saved.UnitScope,
		UnitField:  saved.UnitField,
	}
	if saved.CreateSummary {
		opts.Ancillary = &SummaryVegetationWorkbookAncillaryOptions{CreateSummary: true}
	}
	if group != 11 {
		opts.GroupAndOrder = &group
	}
	if saved.Constancy {
		g := 13
		opts.GroupAndOrder = &g
		opts.Display = 1
		opts.ShowClass = 0
		opts.Constancy = true
		opts.References = &SummaryVegetationReferenceOptions{}
	} else if saved.ShowCommon || saved.ShowGuide {
		if group == 11 || group == 12 {
			opts.References = &SummaryVegetationReferenceOptions{
				ShowCommon:    saved.ShowCommon || saved.ShowGuide,
				UseGuideNames: saved.ShowGuide,
			}
		} else if saved.Display == 6 {
			opts.UnanimousCommon = true
			opts.References = &SummaryVegetationReferenceOptions{
				ShowCommon:    saved.ShowCommon || saved.ShowGuide,
				UseGuideNames: saved.ShowGuide,
			}
		}
	}
	if saved.HierarchyHeader && sel.Hierarchy != "" && sel.Hierarchy != "None" {
		hh := true
		opts.HierarchyHeader = &hh
	}
	if saved.CombineVariants {
		cv := true
		opts.CombineVariants = &cv
	}
	if saved.LumpTable != "" {
		opts.LumpTable = saved.LumpTable
	}
	return opts, saved.ValueLimit, scopeLabel, fallbackNotice, changes, nil
}

// QuickExportWorkbook runs Summary Vegetation in a single step:
// loads saved preferences, applies overrides, persists updated preferences, handles ActiveSU=="None",
// writes the .xlsx file atomically, and optionally launches the user's spreadsheet application.
func (s *SummaryVegetationWorkbookService) QuickExportWorkbook(
	ctx context.Context,
	contextID string,
	req QuickSummaryVegetationRequest,
) (*QuickVegReportExportResult, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	contexts := s.source.environment.report.contexts
	return vprocore.WithContextPlotRequest(ctx, contexts, contextID, func(plots *vprocore.PlotService) (*QuickVegReportExportResult, error) {
		owner := plots.Projects.Sqlite
		opts, _, scopeLabel, fallbackNotice, prefChanges, err := resolveQuickSummaryOptions(ctx, plots.Projects.Preferences, owner.Selection, req)
		if err != nil {
			return nil, err
		}
		prefsSaved := false
		if shouldSaveQuickPreferences(req.SavePreferences) && len(prefChanges) > 0 && plots.Projects.Preferences != nil {
			if err := plots.Projects.Preferences.Update("ReportOptions", prefChanges); err == nil {
				prefsSaved = true
			}
		}

		var (
			workbook summaryVegetationWorkbook
			preview  SummaryVegetationPreview
		)
		err = func() error {
			_, snapErr := vprocore.WithOwnedPreferenceSnapshot(ctx, plots, vprocore.PublicationReadSnapshotHooks{}, func(owner *vprocore.SqliteContext, tx *sql.Tx) (struct{}, error) {
				if opts.UnitScope == "su" && owner.Selection.SU != "" && owner.Selection.SU != "None" {
					suRows, countErr := activeSUTableRowCount(ctx, tx, owner.Selection.SU)
					if countErr == nil && suRows == 0 {
						if strings.EqualFold(strings.TrimSpace(req.UnitScope), "su") {
							return struct{}{}, fmt.Errorf("Site Unit table %q has no assigned plots. Assign plots to this Site Unit table or switch Unit Scope to Auto, Field-Derived, or All Project Plots.", owner.Selection.SU)
						}
						if opts.UnitField != "" {
							opts.UnitScope = "field"
							scopeLabel = "Field-Derived: " + opts.UnitField
							fallbackNotice = fmt.Sprintf("Site Unit table %q has no assigned plots; automatically grouped project plots by %s.", owner.Selection.SU, opts.UnitField)
						} else {
							opts.UnitScope = "none"
							scopeLabel = "All Project Plots"
							fallbackNotice = fmt.Sprintf("Site Unit table %q has no assigned plots; automatically summarized all project plots.", owner.Selection.SU)
						}
					}
				}
				createdAt := ""
				if opts.Ancillary != nil {
					createdAt = time.Now().UTC().Format(time.RFC3339)
				}
				src, rErr := s.readSourceAt(ctx, plots, owner, tx, contextID, opts, createdAt)
				if rErr != nil {
					return struct{}{}, rErr
				}
				wb, wErr := prepareSummaryWorkbookSource(withSummaryOrderColumnPolish(ctx), src, opts)
				if wErr != nil {
					return struct{}{}, wErr
				}
				workbook = wb
				preview = src.Input.Vegetation
				return struct{}{}, nil
			})
			return snapErr
		}()
		if err != nil {
			return nil, err
		}

		outPath, shaHex, err := reportcore.WriteQuickWorkbookAtomic(ctx, req.DestinationPath, plots.Projects.Root, owner.Selection.Project, "SummaryVegetation", workbook.Bytes)
		if err != nil {
			return nil, err
		}
		opened, spreadNotice := reportcore.MaybeOpenInSpreadsheetApp(ctx, plots.Projects.Preferences, outPath, req.OpenInSpreadsheet)

		totalPlots := 0
		for _, u := range preview.Units {
			totalPlots += u.NumPlots
		}
		return &QuickVegReportExportResult{
			ReportKind:          "summary_vegetation",
			Title:               opts.Title,
			Project:             preview.Project,
			SU:                  preview.SU,
			ScopeLabel:          scopeLabel,
			FallbackNotice:      fallbackNotice,
			UnitCount:           len(preview.Units),
			PlotCount:           totalPlots,
			RowCount:            len(preview.Rows),
			Path:                outPath,
			SHA256:              shaHex,
			Bytes:               len(workbook.Bytes),
			PreferencesSaved:    prefsSaved,
			OpenedInSpreadsheet: opened,
			SpreadsheetNotice:   spreadNotice,
		}, nil
	})
}

// RenderHTMLReport renders a self-contained Quarto-style HTML Summary Vegetation report.
func (s *SummaryVegetationService) RenderHTMLReport(
	ctx context.Context,
	contextID string,
	req QuickSummaryVegetationRequest,
) (*reportcore.HTMLReportResult, error) {
	if s == nil || s.contexts == nil || ctx == nil {
		return nil, errors.New("Summary Vegetation HTML report requires active context")
	}
	return vprocore.WithContextPlotRequest(ctx, s.contexts, contextID, func(plots *vprocore.PlotService) (*reportcore.HTMLReportResult, error) {
		owner := plots.Projects.Sqlite
		opts, valueLimit, scopeLabel, fallbackNotice, prefChanges, err := resolveQuickSummaryOptions(ctx, plots.Projects.Preferences, owner.Selection, req)
		if err != nil {
			return nil, err
		}
		if shouldSaveQuickPreferences(req.SavePreferences) && len(prefChanges) > 0 && plots.Projects.Preferences != nil {
			_ = plots.Projects.Preferences.Update("ReportOptions", prefChanges)
		}

		groupAndOrder := 11
		if opts.GroupAndOrder != nil {
			groupAndOrder = *opts.GroupAndOrder
		}
		mode := summaryVegetationGroupedOrdinary
		if opts.Constancy {
			mode = summaryVegetationGroupedConstancy
		} else if opts.UnanimousCommon {
			mode = summaryVegetationGroupedUnanimousCommon
		}
		cfgReq := SummaryVegetationConfiguredRequest{
			UnitScope:       opts.UnitScope,
			UnitField:       opts.UnitField,
			HierarchyHeader: opts.HierarchyHeader,
			CombineVariants: opts.CombineVariants,
		}
		if opts.LumpTable != "" {
			lt := opts.LumpTable
			cfgReq.LumpTable = &lt
		}

		preview, err := vprocore.WithOwnedPreferenceSnapshot(ctx, plots, s.snapshot, func(owner *vprocore.SqliteContext, tx *sql.Tx) (SummaryVegetationPreview, error) {
			if cfgReq.UnitScope == "su" && owner.Selection.SU != "" && owner.Selection.SU != "None" {
				suRows, countErr := activeSUTableRowCount(ctx, tx, owner.Selection.SU)
				if countErr == nil && suRows == 0 {
					if strings.EqualFold(strings.TrimSpace(req.UnitScope), "su") {
						return SummaryVegetationPreview{}, fmt.Errorf("Site Unit table %q has no assigned plots. Assign plots to this Site Unit table or switch Unit Scope to Auto, Field-Derived, or All Project Plots.", owner.Selection.SU)
					}
					if cfgReq.UnitField != "" {
						cfgReq.UnitScope = "field"
						scopeLabel = "Field-Derived: " + cfgReq.UnitField
						fallbackNotice = fmt.Sprintf("Site Unit table %q has no assigned plots; automatically grouped project plots by %s.", owner.Selection.SU, cfgReq.UnitField)
					} else {
						cfgReq.UnitScope = "none"
						scopeLabel = "All Project Plots"
						fallbackNotice = fmt.Sprintf("Site Unit table %q has no assigned plots; automatically summarized all project plots.", owner.Selection.SU)
					}
				}
			}
			snap, rErr := s.readSnapshotConfigured(ctx, contextID, plots, owner, tx,
				opts.Average, opts.Display, opts.ShowClass, groupAndOrder, opts.References, mode, cfgReq, nil, valueLimit)
			if rErr != nil {
				return SummaryVegetationPreview{}, rErr
			}
			return snap.Preview, nil
		})
		if err != nil {
			return nil, err
		}

		headers := []string{"Layer", "Species"}
		numericCols := []bool{false, false}
		hasCommon := false
		for _, r := range preview.Rows {
			if r.CommonName != nil && strings.TrimSpace(reportcore.FormatMetadataCellText(*r.CommonName)) != "" {
				hasCommon = true
				break
			}
		}
		if hasCommon {
			headers = append(headers, "Common Name")
			numericCols = append(numericCols, false)
		}
		totalPlots := 0
		for _, u := range preview.Units {
			totalPlots += u.NumPlots
			headers = append(headers, fmt.Sprintf("%s (n=%d)", u.Code, u.NumPlots))
			numericCols = append(numericCols, true)
		}
		rows := make([]reportcore.HTMLReportRow, 0, len(preview.Rows))
		for _, r := range preview.Rows {
			cells := []string{
				reportcore.FormatMetadataCellText(r.Layer),
				reportcore.FormatMetadataCellText(r.Species),
			}
			if hasCommon {
				cn := ""
				if r.CommonName != nil {
					cn = reportcore.FormatMetadataCellText(*r.CommonName)
				}
				cells = append(cells, cn)
			}
			for _, cov := range r.Covers {
				cells = append(cells, reportcore.FormatMetadataCellText(cov))
			}
			rows = append(rows, reportcore.HTMLReportRow{Cells: cells})
		}

		rendered, err := reportcore.RenderQuartoHTMLReport(reportcore.HTMLReportDocument{
			Title:      opts.Title,
			ReportKind: "Summary Vegetation",
			Project:    preview.Project,
			SU:         preview.SU,
			ScopeLabel: scopeLabel,
			UnitCount:  len(preview.Units),
			PlotCount:  totalPlots,
			Notice:     fallbackNotice,
			Badges: []reportcore.HTMLReportBadge{
				{Label: "Species Rows", Value: strconv.Itoa(len(preview.Rows))},
			},
			Tables: []reportcore.HTMLReportTable{
				{
					Title:       "Vegetation Summary Table",
					PlotCount:   totalPlots,
					Headers:     headers,
					NumericCols: numericCols,
					Rows:        rows,
				},
			},
		})
		if err != nil {
			return nil, err
		}
		return &rendered, nil
	})
}
