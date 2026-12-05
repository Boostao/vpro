package diagnostics

import (
	"context"
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"
)

func writeDiagnosticSummarySheet(
	ctx context.Context,
	f *excelize.File,
	diagSheet string,
	snap *SynthesisSnapshot,
	req ExportDiagnosticWorkbookRequest,
	styles diagnosticWorkbookStyles,
) error {
	if err := writeDiagnosticSummaryBanner(f, diagSheet, snap, req.ReportTitle, styles); err != nil {
		return err
	}
	baseCols, totalDiagCols, err := writeDiagnosticSummaryHeaders(f, diagSheet, snap.Units, req.IncludeCommonNames, styles)
	if err != nil {
		return err
	}

	diagByUnit := map[string][]SynthesisSpeciesRow{}
	var nonDiagSpecies []SynthesisSpeciesRow
	for _, sp := range snap.Species {
		if sp.DiagnosticUnit != "" {
			diagByUnit[sp.DiagnosticUnit] = append(diagByUnit[sp.DiagnosticUnit], sp)
		} else {
			nonDiagSpecies = append(nonDiagSpecies, sp)
		}
	}

	curRow := 6
	for _, u := range snap.Units {
		unitHeader := "~" + u.SiteUnit
		if u.LongName != "" {
			unitHeader = fmt.Sprintf("~%s — %s (n=%d)", u.SiteUnit, u.LongName, u.PlotCount)
		}
		if err := setCellChecked(f, diagSheet, 2, curRow, unitHeader); err != nil {
			return err
		}
		_ = styleRangeChecked(f, diagSheet, 1, curRow, totalDiagCols, curRow, styles.unitBanner)
		curRow++
		for _, sp := range diagByUnit[u.SiteUnit] {
			if err := writeDiagnosticSpeciesRow(ctx, f, diagSheet, curRow, baseCols, sp, snap.SignificanceBasis, req.IncludeCommonNames, styles); err != nil {
				return err
			}
			curRow++
		}
	}

	if err := setCellChecked(f, diagSheet, 2, curRow, "Non-Diagnostic Species"); err != nil {
		return err
	}
	_ = styleRangeChecked(f, diagSheet, 1, curRow, totalDiagCols, curRow, styles.sectionBanner)
	curRow++
	for _, sp := range nonDiagSpecies {
		if err := writeDiagnosticSpeciesRow(ctx, f, diagSheet, curRow, baseCols, sp, snap.SignificanceBasis, req.IncludeCommonNames, styles); err != nil {
			return err
		}
		curRow++
	}

	_ = f.AutoFitColWidth(diagSheet, "A:C")
	if topLeft, err := excelize.CoordinatesToCellName(baseCols+1, 6); err == nil {
		_ = f.SetPanes(diagSheet, &excelize.Panes{
			Freeze:      true,
			XSplit:      baseCols,
			YSplit:      5,
			TopLeftCell: topLeft,
			ActivePane:  "bottomRight",
		})
	}
	return nil
}

func writeDiagnosticSummaryBanner(
	f *excelize.File,
	diagSheet string,
	snap *SynthesisSnapshot,
	reportTitle string,
	styles diagnosticWorkbookStyles,
) error {
	title := strings.TrimSpace(reportTitle)
	if title == "" {
		suLabel := snap.SU
		if suLabel == "" || strings.EqualFold(suLabel, "None") {
			suLabel = "UserSiteUnit"
		}
		title = fmt.Sprintf("VPro BEC Diagnostic Summary Vegetation Report — %s (%s)", snap.Project, suLabel)
	}
	if err := setCellChecked(f, diagSheet, 1, 1, title); err != nil {
		return err
	}
	_ = styleRangeChecked(f, diagSheet, 1, 1, 1, 1, styles.title)

	subMeta := fmt.Sprintf("Vegetation Table | Classified Plots: %d across %d Site Units | Significance Basis: %s",
		snap.ClassifiedPlotCount, len(snap.Units), snap.SignificanceBasis)
	if err := setCellChecked(f, diagSheet, 1, 2, subMeta); err != nil {
		return err
	}
	_ = styleRangeChecked(f, diagSheet, 1, 2, 1, 2, styles.subtitle)

	lumpComment := ""
	if snap.LumpTableUsed != "" {
		lumpComment = fmt.Sprintf("Vegetation was lumped using %s table (99%% cover cap)", snap.LumpTableUsed)
	}
	if err := setCellChecked(f, diagSheet, 1, 3, lumpComment); err != nil {
		return err
	}
	_ = styleRangeChecked(f, diagSheet, 1, 3, 1, 3, styles.subtitle)
	return nil
}

func writeDiagnosticSummaryHeaders(
	f *excelize.File,
	diagSheet string,
	units []SynthesisUnitSummary,
	includeCommonNames bool,
	styles diagnosticWorkbookStyles,
) (int, int, error) {
	fixedHeaders := []string{"Lifeform", "Species", "ScientificName"}
	if includeCommonNames {
		fixedHeaders = append(fixedHeaders, "EnglishName")
	}
	fixedHeaders = append(fixedHeaders, "DiagnosticUnit", "Diagnostic")
	baseCols := len(fixedHeaders)

	if err := setCellChecked(f, diagSheet, 2, 4, "nPlots"); err != nil {
		return 0, 0, err
	}
	_ = styleRangeChecked(f, diagSheet, 1, 4, baseCols, 4, styles.subtitle)

	for cIdx, h := range fixedHeaders {
		if err := setCellChecked(f, diagSheet, cIdx+1, 5, h); err != nil {
			return 0, 0, err
		}
		st := styles.headerLeft
		if h == "Lifeform" || h == "Diagnostic" {
			st = styles.header
		}
		_ = styleRangeChecked(f, diagSheet, cIdx+1, 5, cIdx+1, 5, st)
	}

	for uIdx, u := range units {
		colStart := baseCols + uIdx*3 + 1
		if err := setCellChecked(f, diagSheet, colStart, 4, u.PlotCount); err != nil {
			return 0, 0, err
		}
		_ = styleRangeChecked(f, diagSheet, colStart, 4, colStart+2, 4, styles.centerCell)

		for offset, label := range []string{u.SiteUnit, u.SiteUnit + " Pres (I-V / %)", u.SiteUnit + " Cov (+..9 / %)"} {
			if err := setCellChecked(f, diagSheet, colStart+offset, 5, label); err != nil {
				return 0, 0, err
			}
		}
		_ = styleRangeChecked(f, diagSheet, colStart, 5, colStart+2, 5, styles.header)
	}
	return baseCols, max(baseCols+len(units)*3, baseCols), nil
}

func writeDiagnosticSpeciesRow(
	ctx context.Context,
	f *excelize.File,
	diagSheet string,
	excelRow, baseCols int,
	sp SynthesisSpeciesRow,
	significanceBasis string,
	includeCommonNames bool,
	styles diagnosticWorkbookStyles,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	lfVal := ""
	if sp.Lifeform != nil {
		lfVal = fmt.Sprintf("%d (%s)", *sp.Lifeform, sp.StratumGroup)
	}
	col := 1
	if err := setCellChecked(f, diagSheet, col, excelRow, lfVal); err != nil {
		return err
	}
	col++
	if err := setCellChecked(f, diagSheet, col, excelRow, sp.Species); err != nil {
		return err
	}
	col++
	if err := setCellChecked(f, diagSheet, col, excelRow, sp.ScientificName); err != nil {
		return err
	}
	_ = styleRangeChecked(f, diagSheet, col, excelRow, col, excelRow, styles.italicSci)
	col++
	if includeCommonNames {
		if err := setCellChecked(f, diagSheet, col, excelRow, sp.EnglishName); err != nil {
			return err
		}
		col++
	}
	if err := setCellChecked(f, diagSheet, col, excelRow, sp.DiagnosticUnit); err != nil {
		return err
	}
	_ = styleRangeChecked(f, diagSheet, col, excelRow, col, excelRow, styles.centerCell)
	col++
	if err := setCellChecked(f, diagSheet, col, excelRow, sp.Diagnosis); err != nil {
		return err
	}
	diagColStyle := styles.centerCell
	if fk := primaryDiagFillKey(sp.DiagnosticCodes); fk != "" {
		diagColStyle = styles.diagFills[fk]
	}
	_ = styleRangeChecked(f, diagSheet, col, excelRow, col, excelRow, diagColStyle)

	return writeDiagnosticSpeciesUnitCells(f, diagSheet, excelRow, baseCols, sp.Cells, significanceBasis, styles)
}

func writeDiagnosticSpeciesUnitCells(
	f *excelize.File,
	diagSheet string,
	excelRow, baseCols int,
	cells []SynthesisUnitSpeciesCell,
	significanceBasis string,
	styles diagnosticWorkbookStyles,
) error {
	for uIdx, cell := range cells {
		if cell.PresentPlots <= 0 {
			continue
		}
		cStart := baseCols + uIdx*3 + 1
		presDisplay := fmt.Sprintf("%s (%s%%)", cell.PresenceRoman, cell.PresencePctText)
		meanText := cell.MeanCoverAllText
		if significanceBasis == "present_plots" {
			meanText = cell.MeanCoverPresentText
		}
		covDisplay := fmt.Sprintf("%s (%s%%)", cell.SignifClass, meanText)
		for offset, val := range []any{cell.CrosstabCode, presDisplay, covDisplay} {
			if err := setCellChecked(f, diagSheet, cStart+offset, excelRow, val); err != nil {
				return err
			}
		}
		cellStyle := styles.centerCell
		if fk := primaryDiagFillKey(cell.CellDiagnosticCodes); fk != "" {
			cellStyle = styles.diagFills[fk]
		}
		_ = styleRangeChecked(f, diagSheet, cStart, excelRow, cStart+2, excelRow, cellStyle)
	}
	return nil
}

func writePairwiseSimilaritySheet(
	f *excelize.File,
	simSheet string,
	snap *SynthesisSnapshot,
	styles diagnosticWorkbookStyles,
) error {
	if err := setCellChecked(f, simSheet, 1, 1, "Pairwise Unit Similarity Matrix (Sorensen / Bray-Curtis & BEC Differential Similarity)"); err != nil {
		return err
	}
	_ = styleRangeChecked(f, simSheet, 1, 1, 1, 1, styles.title)
	if err := setCellChecked(f, simSheet, 1, 2, "Formula: 2 * sum(min(MeanCover_u1, MeanCover_u2)) / sum(MeanCover_u1 + MeanCover_u2)"); err != nil {
		return err
	}
	_ = styleRangeChecked(f, simSheet, 1, 2, 1, 2, styles.subtitle)

	if err := setCellChecked(f, simSheet, 1, 4, "SiteUnit"); err != nil {
		return err
	}
	_ = styleRangeChecked(f, simSheet, 1, 4, 1, 4, styles.headerLeft)
	for j, u := range snap.Units {
		if err := setCellChecked(f, simSheet, j+2, 4, u.SiteUnit); err != nil {
			return err
		}
		_ = styleRangeChecked(f, simSheet, j+2, 4, j+2, 4, styles.header)
	}

	for i, row := range snap.SimilarityMatrix {
		if err := writeSimilarityMatrixRow(f, simSheet, i, row, styles); err != nil {
			return err
		}
	}
	if err := writePairwiseDifferentialTable(f, simSheet, 7+len(snap.SimilarityMatrix), snap.PairwiseComparisons, styles); err != nil {
		return err
	}
	_ = f.AutoFitColWidth(simSheet, "A:L")
	return nil
}

func writeSimilarityMatrixRow(
	f *excelize.File,
	simSheet string,
	rowIndex int,
	row PairwiseMatrixRow,
	styles diagnosticWorkbookStyles,
) error {
	rIdx := 5 + rowIndex
	if err := setCellChecked(f, simSheet, 1, rIdx, row.Unit); err != nil {
		return err
	}
	_ = styleRangeChecked(f, simSheet, 1, rIdx, 1, rIdx, styles.sectionBanner)
	for j, cell := range row.Cells {
		if err := setCellChecked(f, simSheet, j+2, rIdx, cell.SimilarityPct); err != nil {
			return err
		}
		st := styles.centerCell
		if rowIndex != j {
			if cell.SimilarityPct >= 70.0 {
				st = styles.highSim
			} else if cell.SimilarityPct >= 50.0 {
				st = styles.medSim
			}
		}
		_ = styleRangeChecked(f, simSheet, j+2, rIdx, j+2, rIdx, st)
	}
	return nil
}

func writePairwiseDifferentialTable(
	f *excelize.File,
	simSheet string,
	pairStartRow int,
	comparisons []PairwiseUnitComparison,
	styles diagnosticWorkbookStyles,
) error {
	if err := setCellChecked(f, simSheet, 1, pairStartRow, "Pairwise BEC Differential Potential Summary (do_pairwise)"); err != nil {
		return err
	}
	_ = styleRangeChecked(f, simSheet, 1, pairStartRow, 1, pairStartRow, styles.title)

	pairHeaders := []string{
		"Unit1", "Unit2", "nPlots1", "nPlots2",
		"SorensenSim (%)", "BEC.sim.mean (%)", "BEC.sim.min (%)", "BEC.sim.max (%)",
		"SharedDiagPot", "DiffPts Unit1", "DiffPts Unit2", "Top Diff Taxa",
	}
	pairHeaderRow := pairStartRow + 1
	for cIdx, h := range pairHeaders {
		if err := setCellChecked(f, simSheet, cIdx+1, pairHeaderRow, h); err != nil {
			return err
		}
		_ = styleRangeChecked(f, simSheet, cIdx+1, pairHeaderRow, cIdx+1, pairHeaderRow, styles.header)
	}
	for idx, comp := range comparisons {
		r := pairHeaderRow + 1 + idx
		topNames := make([]string, 0, min(5, len(comp.DifferentialTaxa)))
		for k := 0; k < len(comp.DifferentialTaxa) && k < 5; k++ {
			dt := comp.DifferentialTaxa[k]
			topNames = append(topNames, fmt.Sprintf("%s (%s)", dt.Species, dt.FavoursUnit))
		}
		vals := []any{
			comp.Unit1, comp.Unit2, comp.PlotsUnit1, comp.PlotsUnit2,
			comp.SorensenPct, RoundACE15(comp.BECSimMean*100.0, 1),
			RoundACE15(comp.BECSimMin*100.0, 1), RoundACE15(comp.BECSimMax*100.0, 1),
			comp.SharedDiagPotential, comp.DiffTotalUnit1, comp.DiffTotalUnit2,
			strings.Join(topNames, "; "),
		}
		for cIdx, v := range vals {
			if err := setCellChecked(f, simSheet, cIdx+1, r, v); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeOutlierQueueSheet(
	f *excelize.File,
	outSheet string,
	snap *SynthesisSnapshot,
	styles diagnosticWorkbookStyles,
) error {
	if err := setCellChecked(f, outSheet, 1, 1, "Candidate Misplaced Plots Queue (Leave-One-Out Centroid Similarity)"); err != nil {
		return err
	}
	_ = styleRangeChecked(f, outSheet, 1, 1, 1, 1, styles.title)
	if err := setCellChecked(f, outSheet, 1, 2, "Sorted by RivalSimilarity - OwnLOOSimilarity descending; top 5% anomalous and misplaced plots highlighted"); err != nil {
		return err
	}
	_ = styleRangeChecked(f, outSheet, 1, 2, 1, 2, styles.subtitle)

	outHeaders := []string{
		"Rank", "PlotNumber", "AssignedUnit", "UnitPlots",
		"OwnLOOSim (%)", "NearestRivalUnit", "RivalSim (%)", "DeltaSim (%)",
		"Status", "rSMR", "rSNR", "Zone", "SubZone", "SiteSeries",
	}
	for cIdx, h := range outHeaders {
		if err := setCellChecked(f, outSheet, cIdx+1, 4, h); err != nil {
			return err
		}
		_ = styleRangeChecked(f, outSheet, cIdx+1, 4, cIdx+1, 4, styles.header)
	}

	for idx, cand := range snap.OutlierQueue {
		r := 5 + idx
		vals := []any{
			cand.Rank, cand.PlotNumber, cand.AssignedUnit, cand.AssignedUnitPlots,
			cand.OwnSimilarityPct, cand.NearestRivalUnit, cand.RivalSimilarityPct, cand.DeltaSimilarityPct,
			outlierCandidateStatusLabel(cand), cand.MoistureRegime, cand.NutrientRegime, cand.Zone, cand.SubZone, cand.SiteSeries,
		}
		for cIdx, v := range vals {
			if err := setCellChecked(f, outSheet, cIdx+1, r, v); err != nil {
				return err
			}
		}
		if cand.Misplaced || cand.Top5PercentAnomaly {
			_ = styleRangeChecked(f, outSheet, 1, r, len(outHeaders), r, styles.warnRow)
		}
	}
	_ = f.AutoFitColWidth(outSheet, "A:N")
	return nil
}

func outlierCandidateStatusLabel(cand OutlierPlotCandidate) string {
	switch {
	case cand.Misplaced && cand.Top5PercentAnomaly:
		return "Candidate Misplaced (Top 5%)"
	case cand.Misplaced:
		return "Candidate Misplaced"
	case cand.SingletonUnit:
		return "Singleton Unit"
	case cand.Top5PercentAnomaly:
		return "Top 5% Anomaly"
	default:
		return "Consistent"
	}
}

func writeEdatopicGridsSheet(
	f *excelize.File,
	sheetNames []string,
	snap *SynthesisSnapshot,
	includeUnitTabs bool,
	styles diagnosticWorkbookStyles,
) error {
	edaSheet := sheetNames[3]
	if err := setCellChecked(f, edaSheet, 1, 1, "Relative Edatopic Grids (rSMR 0..8 x rSNR A..F) — Plot Counts & % Prominence"); err != nil {
		return err
	}
	_ = styleRangeChecked(f, edaSheet, 1, 1, 1, 1, styles.title)

	nextEdaRow, err := writeEdatopicBlock(f, edaSheet, 3, snap.OverallEdatopicGrid, styles)
	if err != nil {
		return err
	}
	for uIdx, uGrid := range snap.UnitEdatopicGrids {
		nextEdaRow, err = writeEdatopicBlock(f, edaSheet, nextEdaRow, uGrid, styles)
		if err != nil {
			return err
		}
		if includeUnitTabs && 4+uIdx < len(sheetNames) {
			uTab := sheetNames[4+uIdx]
			if _, err := writeEdatopicBlock(f, uTab, 2, uGrid, styles); err != nil {
				return err
			}
			_ = f.AutoFitColWidth(uTab, "A:G")
		}
	}
	_ = f.AutoFitColWidth(edaSheet, "A:G")
	return nil
}

func writeEdatopicBlock(
	f *excelize.File,
	targetSheet string,
	startRow int,
	grid EdatopicUnitGrid,
	styles diagnosticWorkbookStyles,
) (int, error) {
	hdr := fmt.Sprintf("%s (Plotted: %d / %d, Missing Edatopic: %d)",
		grid.Label, grid.PlottedEdatopicCount, grid.TotalPlots, grid.MissingEdatopicCount)
	if err := setCellChecked(f, targetSheet, 1, startRow, hdr); err != nil {
		return startRow, err
	}
	_ = styleRangeChecked(f, targetSheet, 1, startRow, 7, startRow, styles.sectionBanner)

	colHdrRow := startRow + 1
	if err := setCellChecked(f, targetSheet, 1, colHdrRow, "rSMR \\ rSNR"); err != nil {
		return startRow, err
	}
	_ = styleRangeChecked(f, targetSheet, 1, colHdrRow, 1, colHdrRow, styles.header)
	for cIdx, snr := range SNRCols {
		if err := setCellChecked(f, targetSheet, cIdx+2, colHdrRow, snr); err != nil {
			return startRow, err
		}
		_ = styleRangeChecked(f, targetSheet, cIdx+2, colHdrRow, cIdx+2, colHdrRow, styles.header)
	}

	for rIdx, smr := range SMRRows {
		rowNum := colHdrRow + 1 + rIdx
		if err := setCellChecked(f, targetSheet, 1, rowNum, smr); err != nil {
			return startRow, err
		}
		_ = styleRangeChecked(f, targetSheet, 1, rowNum, 1, rowNum, styles.sectionBanner)

		for cIdx := range SNRCols {
			cell := grid.Cells[rIdx*len(SNRCols)+cIdx]
			display := ""
			if cell.PlotCount > 0 {
				display = fmt.Sprintf("%d (%.0f%%)", cell.PlotCount, cell.Prominence)
			}
			if err := setCellChecked(f, targetSheet, cIdx+2, rowNum, display); err != nil {
				return startRow, err
			}
			st := styles.centerCell
			if cell.Prominence >= 25.0 {
				st = styles.edatopicCore
			} else if cell.PlotCount > 0 {
				st = styles.edatopicSub
			}
			_ = styleRangeChecked(f, targetSheet, cIdx+2, rowNum, cIdx+2, rowNum, st)
		}
	}
	return colHdrRow + len(SMRRows) + 2, nil
}
