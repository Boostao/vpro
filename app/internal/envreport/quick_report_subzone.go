package envreport

import (
	"context"
	"errors"

	"github.com/boostao/vpro/app/internal/reports/reportcore"
	"github.com/boostao/vpro/app/internal/vprocore"
)

// QuickExportSubzoneMatrixWorkbook exports the active Hierarchy Subzone Matrix in one step.
func QuickExportSubzoneMatrixWorkbook(
	contexts *vprocore.ContextService,
	ctx context.Context,
	contextID string,
	req QuickSubzoneMatrixRequest,
) (*QuickEnvReportExportResult, error) {
	if contexts == nil || ctx == nil {
		return nil, errors.New("Subzone Matrix quick export requires active context")
	}
	source, err := ReadSubzoneMatrix(contexts, ctx, contextID)
	if err != nil {
		return nil, err
	}
	wb, err := prepareSubzoneMatrixWorkbook(ctx, source)
	if err != nil {
		return nil, err
	}
	var root, project string
	if _, err := vprocore.WithContextPlotRequest(ctx, contexts, contextID, func(plots *vprocore.PlotService) (struct{}, error) {
		root = plots.Projects.Root
		project = plots.Projects.Sqlite.Selection.Project
		return struct{}{}, nil
	}); err != nil {
		return nil, err
	}
	outPath, shaHex, err := reportcore.WriteQuickWorkbookAtomic(ctx, req.DestinationPath, root, project, "SubzoneMatrix", wb.Bytes)
	if err != nil {
		return nil, err
	}
	opened, spreadNotice := reportcore.MaybeOpenInSpreadsheetApp(ctx, contexts.Projects.Preferences, outPath, req.OpenInSpreadsheet)
	return &QuickEnvReportExportResult{
		ReportKind:          "subzone_matrix",
		Title:               "Subzone Matrix — " + source.Hierarchy,
		Project:             project,
		SU:                  source.Hierarchy,
		ScopeLabel:          "Hierarchy: " + source.Hierarchy,
		UnitCount:           len(source.Matrix.Rows),
		PlotCount:           len(source.Matrix.Columns),
		Path:                outPath,
		SHA256:              shaHex,
		Bytes:               len(wb.Bytes),
		PreferencesSaved:    false,
		OpenedInSpreadsheet: opened,
		SpreadsheetNotice:   spreadNotice,
	}, nil
}

// RenderSubzoneMatrixHTMLReport renders the active Hierarchy Subzone Matrix as a self-contained Quarto HTML table.
func RenderSubzoneMatrixHTMLReport(
	contexts *vprocore.ContextService,
	ctx context.Context,
	contextID string,
) (*reportcore.HTMLReportResult, error) {
	if contexts == nil || ctx == nil {
		return nil, errors.New("Subzone Matrix HTML report requires active context")
	}
	source, err := ReadSubzoneMatrix(contexts, ctx, contextID)
	if err != nil {
		return nil, err
	}
	var project string
	_, _ = vprocore.WithContextPlotRequest(ctx, contexts, contextID, func(plots *vprocore.PlotService) (struct{}, error) {
		project = plots.Projects.Sqlite.Selection.Project
		return struct{}{}, nil
	})
	headers := make([]string, 0, len(source.Matrix.Columns)+1)
	numCols := make([]bool, 0, len(source.Matrix.Columns)+1)
	headers = append(headers, "Hierarchy Unit")
	numCols = append(numCols, false)
	for _, col := range source.Matrix.Columns {
		headers = append(headers, col)
		numCols = append(numCols, false)
	}
	rows := make([]reportcore.HTMLReportRow, 0, len(source.Matrix.Rows))
	for _, row := range source.Matrix.Rows {
		cells := make([]string, 0, len(source.Matrix.Columns)+1)
		name := ""
		if row.Name != nil {
			name = *row.Name
		}
		cells = append(cells, name)
		for _, v := range row.Values {
			if v != nil {
				cells = append(cells, *v)
			} else {
				cells = append(cells, "")
			}
		}
		rows = append(rows, reportcore.HTMLReportRow{Cells: cells})
	}
	rendered, err := reportcore.RenderQuartoHTMLReport(reportcore.HTMLReportDocument{
		Title:      "Subzone Matrix — " + source.Hierarchy,
		ReportKind: "Subzone Matrix",
		Project:    project,
		SU:         source.Hierarchy,
		ScopeLabel: "Hierarchy: " + source.Hierarchy,
		UnitCount:  len(source.Matrix.Rows),
		PlotCount:  len(source.Matrix.Columns),
		Tables: []reportcore.HTMLReportTable{
			{
				Title:       "Biogeoclimatic Subzone Matrix",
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
