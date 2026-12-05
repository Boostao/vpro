package vegreport

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/boostao/vpro/app/internal/reports/reportcore"
	"github.com/boostao/vpro/app/internal/vprocore"
)

func resolveQuickLongVegOptions(
	ctx context.Context,
	contexts *vprocore.ContextService,
	plots *vprocore.PlotService,
	tx *sql.Tx,
	req QuickLongVegetationRequest,
) (options longVegetationOptions, layout vegetationWorkbookLayout, prefChanges map[string]any, err error) {
	values, err := plots.Projects.Preferences.Snapshot()
	if err != nil {
		return longVegetationOptions{}, vegetationWorkbookLayout{}, nil, err
	}
	options, err = DecodeOwnedLongVegetationOptions(contexts, ctx, plots, tx, values)
	if err != nil {
		// Fall back to clean defaults if legacy/partial preferences fail strict decode.
		options = longVegetationOptions{
			Title:           "Long Vegetation Report",
			Average:         "all-plots",
			Order:           "presence",
			ShowEnglishName: true,
		}
	}
	layout, err = decodeVegetationWorkbookLayout(values)
	if err != nil {
		layout = vegetationWorkbookLayout{QuickReport: true, ReportSummary: true}
	}
	if strings.TrimSpace(options.Title) == "" {
		options.Title = "Long Vegetation Report"
	}

	prefChanges = map[string]any{}
	if req.Title != nil {
		options.Title = strings.TrimSpace(*req.Title)
		if options.Title == "" {
			options.Title = "Long Vegetation Report"
		}
		prefChanges["LVReportTitle"] = options.Title
	}
	if g := strings.ToLower(strings.TrimSpace(req.Grouping)); g != "" {
		options.NoneGrouping, options.LifeformGrouping, options.StrataGrouping = false, false, false
		switch g {
		case "layer":
			prefChanges["LVGroupBy"] = 1
		case "strata":
			options.StrataGrouping = true
			prefChanges["LVGroupBy"] = 2
		case "lifeform":
			options.LifeformGrouping = true
			prefChanges["LVGroupBy"] = 3
		case "none":
			options.NoneGrouping = true
			prefChanges["LVGroupBy"] = 4
		}
	}
	if avg := strings.ToLower(strings.TrimSpace(req.Average)); avg != "" {
		switch avg {
		case "all-plots", "all":
			options.Average = "all-plots"
			prefChanges["LVAvgType"] = 10
		case "non-zero", "nonzero":
			options.Average = "non-zero"
			prefChanges["LVAvgType"] = 20
		}
	}
	if ord := strings.ToLower(strings.TrimSpace(req.Order)); ord != "" {
		switch ord {
		case "presence":
			options.Order = "presence"
			prefChanges["LVOrderBy"] = 10
		case "mean-cover", "cover":
			options.Order = "mean-cover"
			prefChanges["LVOrderBy"] = 20
		case "species":
			options.Order = "species"
			prefChanges["LVOrderBy"] = 30
		}
	}
	if req.ShowEnglishName != nil {
		options.ShowEnglishName = *req.ShowEnglishName
		prefChanges["LVShowEnglishName"] = boolToAccessInt(*req.ShowEnglishName)
	}
	if req.ShowSpeciesCode != nil {
		options.ShowSpeciesCode = *req.ShowSpeciesCode
		prefChanges["LVUseSppCodesOnly"] = boolToAccessInt(*req.ShowSpeciesCode)
	}
	if req.ConstantSpeciesList != nil {
		options.ConstantSpeciesList = *req.ConstantSpeciesList
		prefChanges["LVConstantSppList"] = boolToAccessInt(*req.ConstantSpeciesList)
	}
	if req.PresenceGreaterThan != nil && *req.PresenceGreaterThan >= 0 {
		options.PresenceGreaterThan = *req.PresenceGreaterThan
		prefChanges["LVPresenceGreaterThan"] = int(*req.PresenceGreaterThan)
	}
	if req.MeanCoverGreaterThan != nil && *req.MeanCoverGreaterThan >= 0 {
		options.MeanCoverGreaterThan = *req.MeanCoverGreaterThan
		prefChanges["LVCoverGreaterThan"] = int(*req.MeanCoverGreaterThan)
	}
	if req.CombineVariants != nil {
		options.CombineVariants = *req.CombineVariants
	}
	if req.LumpTable != nil {
		options.LumpTable = strings.TrimSpace(*req.LumpTable)
	}
	return options, layout, prefChanges, nil
}

func buildQuickLongVegetationPreview(
	contexts *vprocore.ContextService,
	ctx context.Context,
	contextID string,
	req QuickLongVegetationRequest,
) (
	preview LongVegetationPreview,
	layout vegetationWorkbookLayout,
	scopeLabel string,
	fallbackNotice string,
	prefsSaved bool,
	root string,
	err error,
) {
	err = func() error {
		_, callErr := vprocore.WithContextPlotRequest(ctx, contexts, contextID, func(plots *vprocore.PlotService) (struct{}, error) {
			root = plots.Projects.Root
			var prefChanges map[string]any
			_, snapErr := vprocore.WithOwnedPreferenceSnapshot(ctx, plots, vprocore.PublicationReadSnapshotHooks{}, func(owner *vprocore.SqliteContext, tx *sql.Tx) (struct{}, error) {
				options, lay, changes, optErr := resolveQuickLongVegOptions(ctx, contexts, plots, tx, req)
				if optErr != nil {
					return struct{}{}, optErr
				}
				layout = lay
				prefChanges = changes

				scopeMode := strings.ToLower(strings.TrimSpace(req.ScopeMode))
				useActiveSU := owner.Selection.SU != "" && owner.Selection.SU != "None" &&
					(scopeMode == "" || scopeMode == "auto" || scopeMode == "su")
				emptyActiveSUName := ""
				if useActiveSU {
					suRows, countErr := activeSUTableRowCount(ctx, tx, owner.Selection.SU)
					if countErr == nil && suRows == 0 {
						if scopeMode == "su" {
							return struct{}{}, fmt.Errorf("Site Unit table %q has no assigned plots. Assign plots to this Site Unit table or switch Scope to Auto, Zone/SubZone, or All Project Plots.", owner.Selection.SU)
						}
						emptyActiveSUName = owner.Selection.SU
						useActiveSU = false
					}
				}

				if useActiveSU {
					source, rErr := readLongVegetationReportSource(ctx, owner, tx, options)
					if rErr != nil {
						return struct{}{}, rErr
					}
					options.resolvedLumpTable = source.LumpTable
					transport, tErr := longVegetationTransport(ctx, source.Report)
					if tErr != nil {
						return struct{}{}, tErr
					}
					preview = LongVegetationPreview{
						ContextID:   contextID,
						ProjectPath: owner.Selection.ProjectPath,
						SUPath:      owner.Selection.SUPath,
						Settings:    vegetationSettings(options),
						Report:      transport,
					}
					scopeLabel = "Site Unit: " + owner.Selection.SU
					return struct{}{}, nil
				}

				// ActiveSU == "None" (or explicit fallback scope): synthesize SU table from Env!
				veg, rErr := summaryReadRequiredTable(ctx, tx, "project", owner.Selection.Project+"_Veg")
				if rErr != nil {
					return struct{}{}, rErr
				}
				env, rErr := summaryReadRequiredTable(ctx, tx, "project", owner.Selection.Project+"_Env")
				if rErr != nil {
					return struct{}{}, rErr
				}
				species, rErr := summaryReadRequiredTable(ctx, tx, "VLists", "USysAllSpecs")
				if rErr != nil {
					return struct{}{}, rErr
				}
				layers, rErr := summaryReadRequiredTable(ctx, tx, "VPro64", "LayerCode")
				if rErr != nil {
					return struct{}{}, rErr
				}
				master, rErr := summaryReadRequiredTable(ctx, tx, "VLists", "MasterSiteUnitList")
				if rErr != nil {
					return struct{}{}, rErr
				}
				var personal vprocore.ProjectMetadataTable
				if options.LifeformGrouping {
					personal, rErr = summaryReadRequiredTable(ctx, tx, "VUser", "USysUserSpp")
					if rErr != nil {
						return struct{}{}, rErr
					}
				}
				suTable, syntheticSU, sLabel, notice, fErr := buildQuickEnvFallbackSUTable(ctx, env, scopeMode)
				if fErr != nil {
					return struct{}{}, fErr
				}
				scopeLabel = sLabel
				if emptyActiveSUName != "" {
					fallbackNotice = formatEmptySUFallbackNotice(emptyActiveSUName, notice)
				} else {
					fallbackNotice = notice
				}

				prepared, pErr := prepareLongVegetation(ctx, owner.Selection.Project, syntheticSU, veg, suTable, layers)
				if pErr != nil {
					return struct{}{}, pErr
				}
				lumpPlan, lErr := loadLongVegetationLumpPlan(ctx, tx, species, options.LumpTable, options.CombineVariants)
				if lErr != nil {
					return struct{}{}, lErr
				}
				options.resolvedLumpTable = lumpPlan.TableLabel
				options.lumpMap = lumpPlan.ActiveMap
				options.lumpRows = lumpPlan.Rows

				report, planErr := planLongVegetationPreparedSource(ctx, prepared, species, personal, layers, options)
				if planErr != nil {
					return struct{}{}, planErr
				}
				if err := addLongVegetationUnitNames(ctx, &report, master); err != nil {
					return struct{}{}, err
				}
				transport, tErr := longVegetationTransport(ctx, report)
				if tErr != nil {
					return struct{}{}, tErr
				}
				preview = LongVegetationPreview{
					ContextID:   contextID,
					ProjectPath: owner.Selection.ProjectPath,
					SUPath:      owner.Selection.ProjectPath,
					Settings:    vegetationSettings(options),
					Report:      transport,
				}
				return struct{}{}, nil
			})
			if snapErr != nil {
				return struct{}{}, snapErr
			}
			if shouldSaveQuickPreferences(req.SavePreferences) && len(prefChanges) > 0 && plots.Projects.Preferences != nil {
				if plots.Projects.Preferences.Update("ReportOptions", prefChanges) == nil {
					prefsSaved = true
				}
			}
			return struct{}{}, nil
		})
		return callErr
	}()
	return preview, layout, scopeLabel, fallbackNotice, prefsSaved, root, err
}

// QuickExportLongVegetationWorkbook runs Long Vegetation in one step with automatic ActiveSU=="None" fallback.
func QuickExportLongVegetationWorkbook(
	contexts *vprocore.ContextService,
	ctx context.Context,
	contextID string,
	req QuickLongVegetationRequest,
) (*QuickVegReportExportResult, error) {
	if contexts == nil || ctx == nil {
		return nil, errors.New("Long Vegetation quick export requires active context")
	}
	preview, layout, scopeLabel, fallbackNotice, prefsSaved, root, err := buildQuickLongVegetationPreview(contexts, ctx, contextID, req)
	if err != nil {
		return nil, err
	}
	layout.ReportSummary = false
	layout.Summary = nil
	wb, err := prepareLongVegetationWorkbook(ctx, preview, layout)
	if err != nil {
		return nil, err
	}
	outPath, shaHex, err := reportcore.WriteQuickWorkbookAtomic(ctx, req.DestinationPath, root, preview.Report.Project, "LongVegetation", wb.Bytes)
	if err != nil {
		return nil, err
	}
	opened, spreadNotice := reportcore.MaybeOpenInSpreadsheetApp(ctx, contexts.Projects.Preferences, outPath, req.OpenInSpreadsheet)

	totalPlots, totalRows := 0, 0
	for _, u := range preview.Report.Units {
		totalPlots += u.NumPlots
		totalRows += len(u.Rows)
	}
	return &QuickVegReportExportResult{
		ReportKind:          "long_vegetation",
		Title:               preview.Report.Title,
		Project:             preview.Report.Project,
		SU:                  preview.Report.SU,
		ScopeLabel:          scopeLabel,
		FallbackNotice:      fallbackNotice,
		UnitCount:           len(preview.Report.Units),
		PlotCount:           totalPlots,
		RowCount:            totalRows,
		Path:                outPath,
		SHA256:              shaHex,
		Bytes:               len(wb.Bytes),
		PreferencesSaved:    prefsSaved,
		OpenedInSpreadsheet: opened,
		SpreadsheetNotice:   spreadNotice,
	}, nil
}

// RenderLongVegetationHTMLReport renders a self-contained Quarto-style HTML Long Vegetation report.
func RenderLongVegetationHTMLReport(
	contexts *vprocore.ContextService,
	ctx context.Context,
	contextID string,
	req QuickLongVegetationRequest,
) (*reportcore.HTMLReportResult, error) {
	if contexts == nil || ctx == nil {
		return nil, errors.New("Long Vegetation HTML report requires active context")
	}
	preview, _, scopeLabel, fallbackNotice, _, _, err := buildQuickLongVegetationPreview(contexts, ctx, contextID, req)
	if err != nil {
		return nil, err
	}
	tables := make([]reportcore.HTMLReportTable, 0, len(preview.Report.Units))
	totalPlots := 0
	for _, unit := range preview.Report.Units {
		totalPlots += unit.NumPlots
		unitCode := reportcore.FormatMetadataCellText(unit.Code)
		if unitCode == "" {
			unitCode = "Unnamed Unit"
		}
		subtitle := ""
		if unit.LongName != nil && strings.TrimSpace(*unit.LongName) != "" {
			subtitle = *unit.LongName
		}
		plotOrder := []string{}
		if len(unit.Rows) > 0 {
			for _, p := range unit.Rows[0].Plots {
				plotOrder = append(plotOrder, p.PlotNumber)
			}
		}
		headers := []string{"Layer", "Species"}
		numCols := []bool{false, false}
		if preview.Settings.ShowEnglishName {
			headers = append(headers, "English Name")
			numCols = append(numCols, false)
		}
		headers = append(headers, "Pres (%)", "Mean (%)")
		numCols = append(numCols, true, true)
		for _, pNum := range plotOrder {
			headers = append(headers, pNum)
			numCols = append(numCols, true)
		}

		rows := make([]reportcore.HTMLReportRow, 0, len(unit.Rows))
		for _, r := range unit.Rows {
			cells := []string{
				reportcore.FormatMetadataCellText(r.Layer),
				reportcore.FormatMetadataCellText(r.Species),
			}
			if preview.Settings.ShowEnglishName {
				cells = append(cells, reportcore.FormatMetadataCellText(r.EnglishName))
			}
			presStr := ""
			if r.Presence != nil {
				presStr = fmt.Sprintf("%.1f", *r.Presence)
			}
			meanStr := ""
			if r.MeanCover != nil {
				meanStr = fmt.Sprintf("%.2f", *r.MeanCover)
			}
			cells = append(cells, presStr, meanStr)
			for _, p := range r.Plots {
				if p.Cover != nil {
					cells = append(cells, strconv.FormatFloat(*p.Cover, 'f', -1, 64))
				} else {
					cells = append(cells, "")
				}
			}
			rows = append(rows, reportcore.HTMLReportRow{Cells: cells})
		}

		tables = append(tables, reportcore.HTMLReportTable{
			Title:       unitCode,
			Subtitle:    subtitle,
			PlotCount:   unit.NumPlots,
			Headers:     headers,
			NumericCols: numCols,
			Rows:        rows,
		})
	}

	rendered, err := reportcore.RenderQuartoHTMLReport(reportcore.HTMLReportDocument{
		Title:      preview.Report.Title,
		ReportKind: "Long Vegetation",
		Project:    preview.Report.Project,
		SU:         preview.Report.SU,
		ScopeLabel: scopeLabel,
		UnitCount:  len(preview.Report.Units),
		PlotCount:  totalPlots,
		Notice:     fallbackNotice,
		Tables:     tables,
	})
	if err != nil {
		return nil, err
	}
	return &rendered, nil
}

func buildQuickLifeformInput(
	contexts *vprocore.ContextService,
	ctx context.Context,
	contextID string,
	scopeMode string,
) (input lifeformWorkbookInput, scopeLabel, fallbackNotice, root string, err error) {
	_, err = vprocore.WithContextPlotRequest(ctx, contexts, contextID, func(plots *vprocore.PlotService) (struct{}, error) {
		root = plots.Projects.Root
		return vprocore.WithOwnedPreferenceSnapshot(ctx, plots, vprocore.PublicationReadSnapshotHooks{}, func(owner *vprocore.SqliteContext, tx *sql.Tx) (struct{}, error) {
			mode := strings.ToLower(strings.TrimSpace(scopeMode))
			useActiveSU := owner.Selection.SU != "" && owner.Selection.SU != "None" &&
				(mode == "" || mode == "auto" || mode == "su")
			emptyActiveSUName := ""
			if useActiveSU {
				suRows, countErr := activeSUTableRowCount(ctx, tx, owner.Selection.SU)
				if countErr == nil && suRows == 0 {
					if mode == "su" {
						return struct{}{}, fmt.Errorf("Site Unit table %q has no assigned plots. Assign plots to this Site Unit table or switch Scope to Auto, Zone/SubZone, or All Project Plots.", owner.Selection.SU)
					}
					emptyActiveSUName = owner.Selection.SU
					useActiveSU = false
				}
			}
			if useActiveSU {
				loaded, lErr := readLifeformWorkbookSource(ctx, owner, tx, contextID)
				if lErr != nil {
					return struct{}{}, lErr
				}
				input = loaded
				scopeLabel = "Site Unit: " + owner.Selection.SU
				return struct{}{}, nil
			}
			env, rErr := summaryReadRequiredTable(ctx, tx, "project", owner.Selection.Project+"_Env")
			if rErr != nil {
				return struct{}{}, rErr
			}
			suTable, syntheticSU, sLabel, notice, fErr := buildQuickEnvFallbackSUTable(ctx, env, mode)
			if fErr != nil {
				return struct{}{}, fErr
			}
			if emptyActiveSUName != "" {
				notice = formatEmptySUFallbackNotice(emptyActiveSUName, notice)
			}
			veg, rErr := summaryReadRequiredTable(ctx, tx, "project", owner.Selection.Project+"_Veg")
			if rErr != nil {
				return struct{}{}, rErr
			}
			allSpecs, rErr := summaryReadRequiredTable(ctx, tx, "VLists", "USysAllSpecs")
			if rErr != nil {
				return struct{}{}, rErr
			}
			lfCodes, rErr := summaryReadRequiredTable(ctx, tx, "VPro64", "LifeformCodes")
			if rErr != nil {
				return struct{}{}, rErr
			}
			sppAttrs, rErr := summaryReadRequiredTable(ctx, tx, "VLists", "USysSppAttributes")
			if rErr != nil {
				return struct{}{}, rErr
			}
			species, rErr := readLifeformSpeciesSource(ctx, tx, allSpecs)
			if rErr != nil {
				return struct{}{}, rErr
			}
			lf, lErr := planLifeformSummary(ctx, owner.Selection.Project, syntheticSU, veg, suTable, species, lfCodes)
			if lErr != nil {
				return struct{}{}, lErr
			}
			at, aErr := planSpeciesAttributeSummary(ctx, owner.Selection.Project, syntheticSU, veg, suTable, sppAttrs)
			if aErr != nil {
				return struct{}{}, aErr
			}
			input = lifeformWorkbookInput{
				Lifeform:   LifeformSummaryPreview{contextID, owner.Selection.ProjectPath, owner.Selection.ProjectPath, lf},
				Attributes: SpeciesAttributeSummaryPreview{contextID, owner.Selection.ProjectPath, owner.Selection.ProjectPath, at},
				Tables:     []vprocore.ProjectMetadataTable{veg, suTable, allSpecs, lfCodes, sppAttrs},
			}
			scopeLabel = sLabel
			fallbackNotice = notice
			return struct{}{}, nil
		})
	})
	return input, scopeLabel, fallbackNotice, root, err
}

// QuickExportLifeformWorkbook runs Lifeform & Species Attribute workbook export in one step.
func QuickExportLifeformWorkbook(
	contexts *vprocore.ContextService,
	ctx context.Context,
	contextID string,
	req QuickLifeformReportRequest,
) (*QuickVegReportExportResult, error) {
	if contexts == nil || ctx == nil {
		return nil, errors.New("Lifeform workbook quick export requires active context")
	}
	input, scopeLabel, fallbackNotice, root, err := buildQuickLifeformInput(contexts, ctx, contextID, req.ScopeMode)
	if err != nil {
		return nil, err
	}
	var details [6]bool
	for i := 0; i < len(details) && i < len(req.Details); i++ {
		details[i] = req.Details[i]
	}
	wb, err := prepareLifeformSummaryWorkbook(ctx, input.Lifeform, input.Attributes, lifeformWorkbookLayout{Details: details})
	if err != nil {
		return nil, err
	}
	outPath, shaHex, err := reportcore.WriteQuickWorkbookAtomic(ctx, req.DestinationPath, root, input.Lifeform.Report.Project, "LifeformSummary", wb.Bytes)
	if err != nil {
		return nil, err
	}
	opened, spreadNotice := reportcore.MaybeOpenInSpreadsheetApp(ctx, contexts.Projects.Preferences, outPath, req.OpenInSpreadsheet)

	totalPlots := 0
	for _, u := range input.Lifeform.Report.Units {
		totalPlots += u.NPlots
	}
	return &QuickVegReportExportResult{
		ReportKind:          "lifeform_summary",
		Title:               "Lifeform & Species Attribute Summary",
		Project:             input.Lifeform.Report.Project,
		SU:                  input.Lifeform.Report.SU,
		ScopeLabel:          scopeLabel,
		FallbackNotice:      fallbackNotice,
		UnitCount:           len(input.Lifeform.Report.Units),
		PlotCount:           totalPlots,
		RowCount:            len(input.Lifeform.Report.Catalogue),
		Path:                outPath,
		SHA256:              shaHex,
		Bytes:               len(wb.Bytes),
		PreferencesSaved:    false,
		OpenedInSpreadsheet: opened,
		SpreadsheetNotice:   spreadNotice,
	}, nil
}

// RenderLifeformHTMLReport renders a self-contained Quarto-style HTML Lifeform Summary report.
func RenderLifeformHTMLReport(
	contexts *vprocore.ContextService,
	ctx context.Context,
	contextID string,
	req QuickLifeformReportRequest,
) (*reportcore.HTMLReportResult, error) {
	if contexts == nil || ctx == nil {
		return nil, errors.New("Lifeform HTML report requires active context")
	}
	input, scopeLabel, fallbackNotice, _, err := buildQuickLifeformInput(contexts, ctx, contextID, req.ScopeMode)
	if err != nil {
		return nil, err
	}
	lf := input.Lifeform.Report
	headers := []string{"Lifeform"}
	numCols := []bool{false}
	totalPlots := 0
	for _, u := range lf.Units {
		totalPlots += u.NPlots
		code := reportcore.FormatMetadataCellText(u.Code)
		headers = append(headers, fmt.Sprintf("%s (n=%d)", code, u.NPlots))
		numCols = append(numCols, true)
	}
	rows := make([]reportcore.HTMLReportRow, 0, len(lf.Catalogue))
	for cIdx, cat := range lf.Catalogue {
		label := reportcore.FormatMetadataCellText(cat.Label)
		if label == "" {
			label = reportcore.FormatMetadataCellText(cat.ShortName)
		}
		if label == "" {
			label = fmt.Sprintf("Lifeform %d", cat.Lifeform)
		}
		cells := []string{label}
		for _, u := range lf.Units {
			val := ""
			if cIdx < len(u.Rows) {
				row := u.Rows[cIdx]
				if row.MeanCover != nil && row.Presence != nil {
					val = fmt.Sprintf("%.0f%% / %.2f", *row.Presence, *row.MeanCover)
				} else if row.MeanCover != nil {
					val = fmt.Sprintf("%.2f", *row.MeanCover)
				}
			}
			cells = append(cells, val)
		}
		rows = append(rows, reportcore.HTMLReportRow{Cells: cells})
	}
	rendered, err := reportcore.RenderQuartoHTMLReport(reportcore.HTMLReportDocument{
		Title:      "Lifeform & Species Attribute Summary",
		ReportKind: "Lifeform Summary",
		Project:    lf.Project,
		SU:         lf.SU,
		ScopeLabel: scopeLabel,
		UnitCount:  len(lf.Units),
		PlotCount:  totalPlots,
		Notice:     fallbackNotice,
		Tables: []reportcore.HTMLReportTable{
			{
				Title:       "Mean Cover by Lifeform (%)",
				PlotCount:   totalPlots,
				Headers:     headers,
				NumericCols: numCols,
				Rows:        rows,
			},
		},
	})
	if err != nil {
		return nil, err
	}
	return &rendered, nil
}
