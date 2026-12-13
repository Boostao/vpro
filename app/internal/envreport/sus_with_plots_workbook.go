package envreport

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/boostao/vpro/app/internal/reports/reportcore"
	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/xuri/excelize/v2"
)

const susWithPlotsSheetName = "Site Units with Plots"

// ExportSUsWithPlotsWorkbook builds the Table of Site Units with Plots, generates a styled
// Excel (.xlsx) workbook with numeric Plot Count and explicit TEXT-formatted Plot Numbers,
// atomically writes it to disk, and optionally opens it in the configured spreadsheet app.
func ExportSUsWithPlotsWorkbook(
	contexts *vprocore.ContextService,
	ctx context.Context,
	contextID string,
	req SUsWithPlotsExportRequest,
) (*QuickEnvReportExportResult, error) {
	if ctx == nil {
		return nil, errors.New("Table of Site Units with Plots workbook export requires a request context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if contexts == nil || contexts.Projects == nil || contexts.Projects.Sqlite == nil || contexts.Plots == nil {
		return nil, errors.New("Table of Site Units with Plots workbook export requires an active workspace context")
	}
	report, root, err := buildSUsWithPlotsReportWithRoot(contexts, ctx, contextID, req.reportRequest())
	if err != nil {
		return nil, err
	}
	wbBytes, err := PrepareSUsWithPlotsWorkbook(ctx, report)
	if err != nil {
		return nil, err
	}
	outPath, shaHex, err := reportcore.WriteQuickWorkbookAtomic(
		ctx,
		req.DestinationPath,
		root,
		report.Project,
		"SUsWithPlots",
		wbBytes,
	)
	if err != nil {
		return nil, err
	}
	opened, spreadNotice := reportcore.MaybeOpenInSpreadsheetApp(
		ctx,
		contexts.Projects.Preferences,
		outPath,
		req.OpenInSpreadsheet,
	)
	return &QuickEnvReportExportResult{
		ReportKind:          "sus_with_plots",
		Title:               report.Title,
		Project:             report.Project,
		SU:                  report.SU,
		ScopeLabel:          report.ScopeLabel,
		FallbackNotice:      report.FallbackNotice,
		UnitCount:           report.TotalUnits,
		PlotCount:           report.TotalAssignedPlots,
		Path:                outPath,
		SHA256:              shaHex,
		Bytes:               len(wbBytes),
		PreferencesSaved:    false,
		OpenedInSpreadsheet: opened,
		SpreadsheetNotice:   spreadNotice,
	}, nil
}

// PrepareSUsWithPlotsWorkbook renders a styled Excel (.xlsx) workbook in memory from a
// SUsWithPlotsReport. Plot Count is written as an Excel integer while Site Unit and
// Plot Numbers use explicit TEXT (@) formatting so leading zeroes are never stripped.
func PrepareSUsWithPlotsWorkbook(ctx context.Context, report *SUsWithPlotsReport) (wbBytes []byte, resultErr error) {
	if ctx == nil {
		return nil, errors.New("Table of Site Units with Plots workbook requires a request context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if report == nil {
		return nil, errors.New("Table of Site Units with Plots workbook requires a report")
	}
	title := strings.TrimSpace(report.Title)
	if title == "" {
		title = defaultSUsWithPlotsTitle
	}
	for _, value := range []string{title, report.Project, report.SU, report.ScopeLabel, report.FallbackNotice} {
		if err := reportcore.EnvironmentWorkbookText(value); err != nil {
			return nil, fmt.Errorf("Table of Site Units with Plots workbook metadata: %w", err)
		}
	}

	book := excelize.NewFile()
	defer func() {
		resultErr = errors.Join(resultErr, book.Close())
		if resultErr != nil {
			wbBytes = nil
		}
	}()

	if err := book.SetDocProps(&excelize.DocProperties{
		Title:    title,
		Creator:  "VPro",
		Created:  "2000-01-01T00:00:00Z",
		Modified: "2000-01-01T00:00:00Z",
	}); err != nil {
		return nil, err
	}
	if err := book.SetSheetName("Sheet1", susWithPlotsSheetName); err != nil {
		return nil, err
	}

	// Styles (BC Gov Navy #003366 / Gold #FCBA19)
	titleStyle, err := book.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 14, Color: "003366"},
		Alignment: &excelize.Alignment{Vertical: "center"},
	})
	if err != nil {
		return nil, err
	}
	subtitleStyle, err := book.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 10, Color: "52606D"},
		Alignment: &excelize.Alignment{Vertical: "center"},
	})
	if err != nil {
		return nil, err
	}
	noticeStyle, err := book.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Italic: true, Size: 10, Color: "4A3500"},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"FFF8E6"}},
		Alignment: &excelize.Alignment{Vertical: "center", WrapText: true},
	})
	if err != nil {
		return nil, err
	}
	headerStyle, err := book.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Size: 11, Color: "FFFFFF"},
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"003366"}},
		Border: []excelize.Border{
			{Type: "bottom", Color: "FCBA19", Style: 2},
		},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center"},
	})
	if err != nil {
		return nil, err
	}
	headerNumStyle, err := book.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Size: 11, Color: "FFFFFF"},
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"003366"}},
		Border: []excelize.Border{
			{Type: "bottom", Color: "FCBA19", Style: 2},
		},
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})
	if err != nil {
		return nil, err
	}

	thinRowBorder := []excelize.Border{
		{Type: "bottom", Color: "D9E2EC", Style: 1},
	}
	textStyleEven, err := book.NewStyle(&excelize.Style{
		NumFmt:    49, // Excel literal Text "@"
		Border:    thinRowBorder,
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "top"},
	})
	if err != nil {
		return nil, err
	}
	textStyleOdd, err := book.NewStyle(&excelize.Style{
		NumFmt:    49,
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"F7F9FC"}},
		Border:    thinRowBorder,
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "top"},
	})
	if err != nil {
		return nil, err
	}
	plotListStyleEven, err := book.NewStyle(&excelize.Style{
		NumFmt:    49, // Excel literal Text "@" so leading zeroes (e.g. "00337") are never stripped
		Border:    thinRowBorder,
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "top", WrapText: true},
	})
	if err != nil {
		return nil, err
	}
	plotListStyleOdd, err := book.NewStyle(&excelize.Style{
		NumFmt:    49,
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"F7F9FC"}},
		Border:    thinRowBorder,
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "top", WrapText: true},
	})
	if err != nil {
		return nil, err
	}
	countStyleEven, err := book.NewStyle(&excelize.Style{
		NumFmt:    3, // "#,##0"
		Border:    thinRowBorder,
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "top"},
	})
	if err != nil {
		return nil, err
	}
	countStyleOdd, err := book.NewStyle(&excelize.Style{
		NumFmt:    3,
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"F7F9FC"}},
		Border:    thinRowBorder,
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "top"},
	})
	if err != nil {
		return nil, err
	}

	totalBorder := []excelize.Border{
		{Type: "top", Color: "003366", Style: 2},
		{Type: "bottom", Color: "003366", Style: 1},
	}
	totalTextStyle, err := book.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "003366"},
		NumFmt:    49,
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"F0F4F8"}},
		Border:    totalBorder,
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center", WrapText: true},
	})
	if err != nil {
		return nil, err
	}
	totalCountStyle, err := book.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "003366"},
		NumFmt:    3,
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"F0F4F8"}},
		Border:    totalBorder,
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})
	if err != nil {
		return nil, err
	}
	unassignedTextStyle, err := book.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Italic: true, Color: "52606D"},
		NumFmt:    49,
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"FFF8E6"}},
		Border:    thinRowBorder,
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "top", WrapText: true},
	})
	if err != nil {
		return nil, err
	}
	unassignedCountStyle, err := book.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Italic: true, Bold: true, Color: "52606D"},
		NumFmt:    3,
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"FFF8E6"}},
		Border:    thinRowBorder,
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "top"},
	})
	if err != nil {
		return nil, err
	}

	setText := func(cell, value string) error {
		if err := reportcore.EnvironmentWorkbookText(value); err != nil {
			return err
		}
		return book.SetCellStr(susWithPlotsSheetName, cell, value)
	}

	// Banner rows (1-3)
	if err := setText("A1", title); err != nil {
		return nil, err
	}
	if err := book.SetCellStyle(susWithPlotsSheetName, "A1", "D1", titleStyle); err != nil {
		return nil, err
	}
	if err := book.SetRowHeight(susWithPlotsSheetName, 1, 24); err != nil {
		return nil, err
	}

	summaryLine := fmt.Sprintf(
		"Project: %s | Scope: %s | Site Units: %d | Assigned Plots: %d | Unassigned Plots: %d",
		report.Project, report.ScopeLabel, report.TotalUnits, report.TotalAssignedPlots, report.UnassignedCount,
	)
	if report.ExcludedPlotCount > 0 {
		summaryLine += fmt.Sprintf(" | Excluded Plots: %d", report.ExcludedPlotCount)
	}
	if err := setText("A2", summaryLine); err != nil {
		return nil, err
	}
	if err := book.SetCellStyle(susWithPlotsSheetName, "A2", "D2", subtitleStyle); err != nil {
		return nil, err
	}

	if strings.TrimSpace(report.FallbackNotice) != "" {
		if err := setText("A3", report.FallbackNotice); err != nil {
			return nil, err
		}
		if err := book.MergeCell(susWithPlotsSheetName, "A3", "D3"); err != nil {
			return nil, err
		}
		if err := book.SetCellStyle(susWithPlotsSheetName, "A3", "D3", noticeStyle); err != nil {
			return nil, err
		}
		if err := book.SetRowHeight(susWithPlotsSheetName, 3, 22); err != nil {
			return nil, err
		}
	}

	// Row 4: Frozen table header
	const headerRow = 4
	headers := []struct {
		col   string
		label string
		style int
	}{
		{"A", "Site Unit", headerStyle},
		{"B", "Site Unit Name", headerStyle},
		{"C", "Plot Count", headerNumStyle},
		{"D", "Plot Numbers", headerStyle},
	}
	for _, h := range headers {
		cell := fmt.Sprintf("%s%d", h.col, headerRow)
		if err := setText(cell, h.label); err != nil {
			return nil, err
		}
		if err := book.SetCellStyle(susWithPlotsSheetName, cell, cell, h.style); err != nil {
			return nil, err
		}
	}
	if err := book.SetRowHeight(susWithPlotsSheetName, headerRow, 22); err != nil {
		return nil, err
	}

	// Track content widths for auto-fitting columns A..D cleanly.
	colWidths := [4]float64{14, 22, 12, 28}
	trackWidth := func(col int, s string) {
		n := float64(len([]rune(s))) + 3
		if n > colWidths[col] {
			colWidths[col] = n
		}
	}

	// Data rows (starting at Row 5)
	rowIdx := headerRow + 1
	for i, row := range report.Rows {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		tStyle := textStyleEven
		cStyle := countStyleEven
		pStyle := plotListStyleEven
		if i%2 == 1 {
			tStyle = textStyleOdd
			cStyle = countStyleOdd
			pStyle = plotListStyleOdd
		}

		cellA := fmt.Sprintf("A%d", rowIdx)
		cellB := fmt.Sprintf("B%d", rowIdx)
		cellC := fmt.Sprintf("C%d", rowIdx)
		cellD := fmt.Sprintf("D%d", rowIdx)

		if err := setText(cellA, row.SiteUnit); err != nil {
			return nil, err
		}
		if err := setText(cellB, row.UnitName); err != nil {
			return nil, err
		}
		if err := book.SetCellInt(susWithPlotsSheetName, cellC, int64(row.PlotCount)); err != nil {
			return nil, err
		}
		if err := setText(cellD, row.PlotList); err != nil {
			return nil, err
		}

		if err := book.SetCellStyle(susWithPlotsSheetName, cellA, cellB, tStyle); err != nil {
			return nil, err
		}
		if err := book.SetCellStyle(susWithPlotsSheetName, cellC, cellC, cStyle); err != nil {
			return nil, err
		}
		if err := book.SetCellStyle(susWithPlotsSheetName, cellD, cellD, pStyle); err != nil {
			return nil, err
		}

		trackWidth(0, row.SiteUnit)
		trackWidth(1, row.UnitName)
		trackWidth(3, row.PlotList)
		rowIdx++
	}

	// Summary Total row
	unitWord := "site units"
	if report.TotalUnits == 1 {
		unitWord = "site unit"
	}
	totalRow := rowIdx
	totalSummary := fmt.Sprintf("Unassigned plots: %d (of %d project plots)", report.UnassignedCount, report.TotalProjectPlots)
	if err := setText(fmt.Sprintf("A%d", totalRow), "Total"); err != nil {
		return nil, err
	}
	if err := setText(fmt.Sprintf("B%d", totalRow), fmt.Sprintf("%d %s", report.TotalUnits, unitWord)); err != nil {
		return nil, err
	}
	if err := book.SetCellInt(susWithPlotsSheetName, fmt.Sprintf("C%d", totalRow), int64(report.TotalAssignedPlots)); err != nil {
		return nil, err
	}
	if err := setText(fmt.Sprintf("D%d", totalRow), totalSummary); err != nil {
		return nil, err
	}
	if err := book.SetCellStyle(susWithPlotsSheetName, fmt.Sprintf("A%d", totalRow), fmt.Sprintf("B%d", totalRow), totalTextStyle); err != nil {
		return nil, err
	}
	if err := book.SetCellStyle(susWithPlotsSheetName, fmt.Sprintf("C%d", totalRow), fmt.Sprintf("C%d", totalRow), totalCountStyle); err != nil {
		return nil, err
	}
	if err := book.SetCellStyle(susWithPlotsSheetName, fmt.Sprintf("D%d", totalRow), fmt.Sprintf("D%d", totalRow), totalTextStyle); err != nil {
		return nil, err
	}
	if err := book.SetRowHeight(susWithPlotsSheetName, totalRow, 21); err != nil {
		return nil, err
	}
	rowIdx++

	// Optional Unassigned Plots detail row when any project plots are unassigned and not already in Rows
	hasUnassignedRow := false
	for _, r := range report.Rows {
		if r.SiteUnit == "(Unassigned)" {
			hasUnassignedRow = true
			break
		}
	}
	if report.UnassignedCount > 0 && !hasUnassignedRow {
		rowIdx++ // blank spacer row
		unassignedList := strings.Join(report.UnassignedPlots, ", ")
		uA := fmt.Sprintf("A%d", rowIdx)
		uB := fmt.Sprintf("B%d", rowIdx)
		uC := fmt.Sprintf("C%d", rowIdx)
		uD := fmt.Sprintf("D%d", rowIdx)
		if err := setText(uA, "(Unassigned)"); err != nil {
			return nil, err
		}
		if err := setText(uB, "Project plots not assigned to a Site Unit"); err != nil {
			return nil, err
		}
		if err := book.SetCellInt(susWithPlotsSheetName, uC, int64(report.UnassignedCount)); err != nil {
			return nil, err
		}
		if err := setText(uD, unassignedList); err != nil {
			return nil, err
		}
		if err := book.SetCellStyle(susWithPlotsSheetName, uA, uB, unassignedTextStyle); err != nil {
			return nil, err
		}
		if err := book.SetCellStyle(susWithPlotsSheetName, uC, uC, unassignedCountStyle); err != nil {
			return nil, err
		}
		if err := book.SetCellStyle(susWithPlotsSheetName, uD, uD, unassignedTextStyle); err != nil {
			return nil, err
		}
		trackWidth(1, "Project plots not assigned to a Site Unit")
		trackWidth(3, unassignedList)
	}

	// Auto-fit column widths within readable bounds (Plot Numbers wraps cleanly at max 84 chars).
	maxWidths := [4]float64{34, 54, 16, 84}
	colLetters := [4]string{"A", "B", "C", "D"}
	for i := 0; i < 4; i++ {
		w := math.Min(colWidths[i], maxWidths[i])
		if err := book.SetColWidth(susWithPlotsSheetName, colLetters[i], colLetters[i], w); err != nil {
			return nil, err
		}
	}

	// Freeze header rows 1..4 so scrolling keeps banner and column titles visible.
	if err := book.SetPanes(susWithPlotsSheetName, &excelize.Panes{
		Freeze:      true,
		XSplit:      0,
		YSplit:      headerRow,
		TopLeftCell: "A5",
		ActivePane:  "bottomLeft",
	}); err != nil {
		return nil, err
	}

	// Print-ready page setup (landscape, fit 1 page wide).
	orientation, fitWidth, fitHeight, fit := "landscape", 1, 0, true
	if err := book.SetPageLayout(susWithPlotsSheetName, &excelize.PageLayoutOptions{
		Orientation: &orientation,
		FitToWidth:  &fitWidth,
		FitToHeight: &fitHeight,
	}); err != nil {
		return nil, err
	}
	if err := book.SetSheetProps(susWithPlotsSheetName, &excelize.SheetPropsOptions{
		FitToPage: &fit,
	}); err != nil {
		return nil, err
	}
	side, topBottom := 0.5, 0.55
	if err := book.SetPageMargins(susWithPlotsSheetName, &excelize.PageLayoutMarginsOptions{
		Left: &side, Right: &side, Top: &topBottom, Bottom: &topBottom, Header: &side, Footer: &side,
	}); err != nil {
		return nil, err
	}
	escapedHeaderTitle := strings.ReplaceAll(title, "&", "&&")
	if err := book.SetHeaderFooter(susWithPlotsSheetName, &excelize.HeaderFooterOptions{
		OddHeader: "&L" + escapedHeaderTitle + "&RPage &P of &N",
		OddFooter: "&LVPro — BEC Program&R&D",
	}); err != nil {
		return nil, err
	}

	book.SetActiveSheet(0)
	buf, err := book.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return bytes.Clone(buf.Bytes()), nil
}
