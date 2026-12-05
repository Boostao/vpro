package diagnostics

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/boostao/vpro/app/internal/reports/reportcore"
	"github.com/boostao/vpro/app/internal/vprocore"
)

type diagnosticWorkbookStyles struct {
	title         int
	subtitle      int
	header        int
	headerLeft    int
	sectionBanner int
	unitBanner    int
	centerCell    int
	italicSci     int
	diagFills     map[string]int
	warnRow       int
	highSim       int
	medSim        int
	edatopicCore  int
	edatopicSub   int
}

// ResolveDiagnosticWorkbookSheets validates Excel worksheet names (31 UTF-16 units, XML safety)
// and enforces case-insensitive uniqueness via strings.EqualFold matching excelize/v2 (§4.3).
func ResolveDiagnosticWorkbookSheets(rawNames []string) ([]string, error) {
	if len(rawNames) == 0 {
		return nil, errors.New("workbook requires at least one worksheet")
	}
	resolved := make([]string, 0, len(rawNames))
	for i, raw := range rawNames {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return nil, fmt.Errorf("worksheet #%d name must not be empty", i+1)
		}
		clean, err := reportcore.EnvironmentWorkbookSheetName(trimmed, i+1)
		if err != nil {
			return nil, fmt.Errorf("worksheet %q: %w", raw, err)
		}
		for _, prev := range resolved {
			if strings.EqualFold(prev, clean) {
				return nil, fmt.Errorf("worksheet name collision between %q and %q (case-insensitive Excel match)", prev, clean)
			}
		}
		resolved = append(resolved, clean)
	}
	return resolved, nil
}

func primaryDiagFillKey(codes []string) string {
	if slices.Contains(codes, "d") && (slices.Contains(codes, "cd") || slices.Contains(codes, "dd")) {
		return "d_dom"
	}
	if slices.Contains(codes, "dd") {
		return "dd"
	}
	if slices.Contains(codes, "d") {
		return "d"
	}
	if slices.Contains(codes, "cd") {
		return "cd"
	}
	if slices.Contains(codes, "c") {
		return "c"
	}
	if slices.Contains(codes, "ic") {
		return "ic"
	}
	return ""
}

func setCellChecked(f *excelize.File, sheet string, col, row int, val any) error {
	coord, err := excelize.CoordinatesToCellName(col, row)
	if err != nil {
		return err
	}
	if str, ok := val.(string); ok {
		if err := reportcore.EnvironmentWorkbookText(str); err != nil {
			return err
		}
	}
	return f.SetCellValue(sheet, coord, val)
}

func styleRangeChecked(f *excelize.File, sheet string, c1, r1, c2, r2, styleID int) error {
	start, err := excelize.CoordinatesToCellName(c1, r1)
	if err != nil {
		return err
	}
	end, err := excelize.CoordinatesToCellName(c2, r2)
	if err != nil {
		return err
	}
	return f.SetCellStyle(sheet, start, end, styleID)
}

func encodeDiagnosticWorkbookBytes(
	ctx context.Context,
	snap *SynthesisSnapshot,
	req ExportDiagnosticWorkbookRequest,
	sheetNames []string,
) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	if err := f.SetSheetName("Sheet1", sheetNames[0]); err != nil {
		return nil, err
	}
	for _, name := range sheetNames[1:] {
		if _, err := f.NewSheet(name); err != nil {
			return nil, err
		}
	}

	styles, err := initDiagnosticWorkbookStyles(f)
	if err != nil {
		return nil, err
	}
	if err := writeDiagnosticSummarySheet(ctx, f, sheetNames[0], snap, req, styles); err != nil {
		return nil, err
	}
	if err := writePairwiseSimilaritySheet(f, sheetNames[1], snap, styles); err != nil {
		return nil, err
	}
	if err := writeOutlierQueueSheet(f, sheetNames[2], snap, styles); err != nil {
		return nil, err
	}
	if err := writeEdatopicGridsSheet(f, sheetNames, snap, req.IncludeUnitEdatopicTabs, styles); err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	if _, err := f.WriteTo(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func initDiagnosticWorkbookStyles(f *excelize.File) (diagnosticWorkbookStyles, error) {
	var st diagnosticWorkbookStyles
	var err error
	if st.title, err = f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Size: 13, Color: "#003366", Family: "Calibri"},
	}); err != nil {
		return st, err
	}
	if st.subtitle, err = f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Italic: true, Size: 10, Color: "#334155", Family: "Calibri"},
	}); err != nil {
		return st, err
	}
	if st.header, err = newNavyHeaderStyle(f, "center", true); err != nil {
		return st, err
	}
	if st.headerLeft, err = newNavyHeaderStyle(f, "left", false); err != nil {
		return st, err
	}
	if st.sectionBanner, err = newBannerStyle(f, "#003366", "#EBF1F8", "#9EC3E6"); err != nil {
		return st, err
	}
	if st.unitBanner, err = newBannerStyle(f, "#1E5128", "#E9F1EB", "#B7CFC0"); err != nil {
		return st, err
	}
	if st.centerCell, err = f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 10, Family: "Calibri"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	}); err != nil {
		return st, err
	}
	if st.italicSci, err = f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Italic: true, Size: 10, Family: "Calibri"},
	}); err != nil {
		return st, err
	}
	return populateDiagnosticFillStyles(f, st)
}

func newNavyHeaderStyle(f *excelize.File, horizontal string, wrap bool) (int, error) {
	return f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "#FFFFFF", Family: "Calibri"},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"#003366"}},
		Alignment: &excelize.Alignment{Horizontal: horizontal, Vertical: "center", WrapText: wrap},
		Border:    []excelize.Border{{Type: "bottom", Color: "#FCBA19", Style: 2}},
	})
}

func newBannerStyle(f *excelize.File, textHex, fillHex, borderHex string) (int, error) {
	return f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Size: 10, Color: textHex, Family: "Calibri"},
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{fillHex}},
		Border: []excelize.Border{
			{Type: "top", Color: borderHex, Style: 1},
			{Type: "bottom", Color: borderHex, Style: 1},
		},
	})
}

func newDiagFillStyle(f *excelize.File, hexColor string, bold bool) (int, error) {
	return f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: bold, Size: 10, Color: "#313132", Family: "Calibri"},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{hexColor}},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border: []excelize.Border{
			{Type: "left", Color: "#D1D5DB", Style: 1},
			{Type: "right", Color: "#D1D5DB", Style: 1},
			{Type: "top", Color: "#D1D5DB", Style: 1},
			{Type: "bottom", Color: "#D1D5DB", Style: 1},
		},
	})
}

func populateDiagnosticFillStyles(f *excelize.File, st diagnosticWorkbookStyles) (diagnosticWorkbookStyles, error) {
	st.diagFills = map[string]int{}
	for k, spec := range map[string]struct {
		hex  string
		bold bool
	}{
		"d_dom": {"#FCBA19", true},  // Differential + Dominant / Constant Dominant (BC Gold)
		"dd":    {"#FEF6E0", true},  // Dominant Differential (BC Advisory Gold tint)
		"d":     {"#E9F1EB", true},  // Differential (BEC Forest tint)
		"cd":    {"#D6E6F5", true},  // Constant Dominant (BC Navy tint)
		"c":     {"#EBF1F8", false}, // Constant (Subtle BC Navy tint)
		"ic":    {"#F4F6F8", false}, // Important Companion (Neutral canvas)
	} {
		stID, err := newDiagFillStyle(f, spec.hex, spec.bold)
		if err != nil {
			return st, err
		}
		st.diagFills[k] = stID
	}
	var err error
	if st.warnRow, err = newDiagFillStyle(f, "#FEF6E0", true); err != nil {
		return st, err
	}
	if st.highSim, err = newDiagFillStyle(f, "#D6E6F5", true); err != nil {
		return st, err
	}
	if st.medSim, err = newDiagFillStyle(f, "#EBF1F8", false); err != nil {
		return st, err
	}
	if st.edatopicCore, err = newDiagFillStyle(f, "#FCBA19", true); err != nil {
		return st, err
	}
	if st.edatopicSub, err = newDiagFillStyle(f, "#E9F1EB", false); err != nil {
		return st, err
	}
	return st, nil
}

func validateEncodedDiagnosticWorkbook(ctx context.Context, data []byte, expectedSheets []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	opened, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("open staged diagnostic workbook: %w", err)
	}
	defer func() { _ = opened.Close() }()

	actualSheets := opened.GetSheetList()
	if len(actualSheets) != len(expectedSheets) {
		return fmt.Errorf("expected %d sheets in diagnostic workbook, got %d", len(expectedSheets), len(actualSheets))
	}
	for i := range expectedSheets {
		if actualSheets[i] != expectedSheets[i] {
			return fmt.Errorf("sheet #%d mismatch: expected %q, got %q", i+1, expectedSheets[i], actualSheets[i])
		}
		for j := range i {
			if strings.EqualFold(actualSheets[j], actualSheets[i]) {
				return fmt.Errorf("case-folded worksheet collision detected in staged workbook: %q vs %q", actualSheets[j], actualSheets[i])
			}
		}
	}
	return nil
}

// ExportDiagnosticWorkbook atomically publishes a Diagnostic10.xla-compatible 4-sheet .xlsx workbook
// using vprocore.PublishArtifactChecked (staged temp file + os.Link no-overwrite) and strings.EqualFold
// worksheet collision guards.
func ExportDiagnosticWorkbook(
	ctx context.Context,
	contexts *vprocore.ContextService,
	contextID string,
	req ExportDiagnosticWorkbookRequest,
) (*ExportDiagnosticWorkbookResult, error) {
	started := time.Now()
	outPath, baseSheets, err := validateExportDiagnosticWorkbookRequest(ctx, contexts, req)
	if err != nil {
		return nil, err
	}

	return vprocore.WithContextPlotRequest(ctx, contexts, contextID, func(plots *vprocore.PlotService) (*ExportDiagnosticWorkbookResult, error) {
		owner := plots.Projects.Sqlite
		snap, err := computeSnapshotForPlots(ctx, owner, contextID, req.Options)
		if err != nil {
			return nil, err
		}

		rawSheets := append([]string(nil), baseSheets...)
		if req.IncludeUnitEdatopicTabs {
			for _, u := range snap.Units {
				rawSheets = append(rawSheets, "Eda_"+u.SiteUnit)
			}
		}
		sheetNames, err := ResolveDiagnosticWorkbookSheets(rawSheets)
		if err != nil {
			return nil, err
		}

		pub, err := vprocore.PublishArtifactChecked(
			ctx,
			outPath,
			vprocore.ArtifactPublicationFormat{
				Label:        "diagnostic synthesis workbook",
				Artifact:     "workbook",
				CommitLabel:  "diagnostic synthesis workbook",
				StagePattern: ".vpro-diagnostic-*.xlsx.tmp",
				Encode: func(encodeCtx context.Context) ([]byte, error) {
					return encodeDiagnosticWorkbookBytes(encodeCtx, snap, req, sheetNames)
				},
				Validate: func(valCtx context.Context, data []byte) error {
					return validateEncodedDiagnosticWorkbook(valCtx, data, sheetNames)
				},
			},
			func() error {
				return vprocore.ProfileOwnedFiles(owner)
			},
			vprocore.ArtifactPublicationHooks{},
		)
		if err != nil {
			return nil, err
		}

		latencyMs := float64(time.Since(started).Microseconds()) / 1000.0
		return &ExportDiagnosticWorkbookResult{
			Path:        pub.Path,
			SHA256:      pub.SHA256,
			SheetNames:  sheetNames,
			UnitCount:   len(snap.Units),
			SpeciesRows: len(snap.Species),
			OutlierRows: len(snap.OutlierQueue),
			LatencyMs:   RoundACE15(latencyMs, 2),
		}, nil
	})
}

func validateExportDiagnosticWorkbookRequest(
	ctx context.Context,
	contexts *vprocore.ContextService,
	req ExportDiagnosticWorkbookRequest,
) (string, []string, error) {
	if ctx == nil {
		return "", nil, errors.New("diagnostic workbook export requires a request context")
	}
	if err := ctx.Err(); err != nil {
		return "", nil, err
	}
	if contexts == nil {
		return "", nil, errors.New("classification context service is unavailable")
	}
	outPath := strings.TrimSpace(req.OutputPath)
	if outPath == "" {
		return "", nil, errors.New("outputPath is required for diagnostic workbook export")
	}
	if !strings.EqualFold(filepathExt(outPath), ".xlsx") {
		return "", nil, errors.New("diagnostic workbook outputPath must end with .xlsx")
	}
	return outPath, []string{
		defaultSheetName(req.DiagnosticSheetName, "Diagnostic Summary"),
		defaultSheetName(req.SimilaritySheetName, "Pairwise Similarity"),
		defaultSheetName(req.OutlierSheetName, "Outlier Queue"),
		defaultSheetName(req.EdatopicSheetName, "Edatopic Grid"),
	}, nil
}

func defaultSheetName(raw, fallback string) string {
	if trimmed := strings.TrimSpace(raw); trimmed != "" {
		return trimmed
	}
	return fallback
}

func filepathExt(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' || p[i] == '\\' {
			break
		}
		if p[i] == '.' {
			return p[i:]
		}
	}
	return ""
}
