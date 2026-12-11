package vegreport

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"

	"github.com/boostao/vpro/app/internal/reports/reportcore"
	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/xuri/excelize/v2"
)

type summaryEnvironmentalWorkbookInput struct {
	FirstRow  int                                        `json:"firstRow"`
	English   bool                                       `json:"english"`
	FieldList vprocore.ProjectMetadataTable              `json:"fieldList"`
	Units     []summaryVegetationUnit                    `json:"units"`
	Rows      []SummaryVegetationEnvironmentalNumericRow `json:"rows"`
}

type summaryEnvironmentalWorkbook struct {
	Bytes  []byte
	Header summaryEnvironmentalHeaderPlan
}

type summaryWorkbookLayout struct {
	Sheet, Title                                    string
	LastRow, LastColumn                             int
	SeparatorRow, ItalicFromRow                     int
	RealOrderFromRow, RealOrderColumn               int
	NumericTextOrderFromRow, NumericTextOrderColumn int
	OrderColWidth                                   float64
	HeaderRows                                      []int
	Cells                                           []summaryEnvironmentalHeaderCell
}

// parseSummaryOrderNumeric parses a canonical numeric Order text cell into an exact Excel
// integer or float without stripping intentional leading zeroes (e.g. "007") or altering
// non-numeric strings (e.g. "1 - 2 - 3", "I - 1").
func parseSummaryOrderNumeric(raw string) (isInt bool, intVal int64, isFloat bool, floatVal float64, decimals int) {
	if raw == "" || strings.TrimSpace(raw) != raw {
		return false, 0, false, 0, 0
	}
	dotIdx := strings.IndexByte(raw, '.')
	if dotIdx < 0 {
		// Reject leading zeros on multi-digit integers ("00", "01", "-01").
		digits := raw
		if strings.HasPrefix(digits, "-") {
			digits = digits[1:]
		}
		if len(digits) == 0 || (len(digits) > 1 && digits[0] == '0') {
			return false, 0, false, 0, 0
		}
		for i := 0; i < len(digits); i++ {
			if digits[i] < '0' || digits[i] > '9' {
				return false, 0, false, 0, 0
			}
		}
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v < -999999999999999 || v > 999999999999999 {
			return false, 0, false, 0, 0
		}
		return true, v, false, 0, 0
	}
	// Require canonical decimal notation with digits on both sides (e.g. "0.14", "1.00").
	if strings.LastIndexByte(raw, '.') != dotIdx {
		return false, 0, false, 0, 0
	}
	intPart := raw[:dotIdx]
	fracPart := raw[dotIdx+1:]
	if len(fracPart) == 0 {
		return false, 0, false, 0, 0
	}
	if strings.HasPrefix(intPart, "-") {
		intPart = intPart[1:]
	}
	if len(intPart) == 0 || (len(intPart) > 1 && intPart[0] == '0') {
		return false, 0, false, 0, 0
	}
	for i := 0; i < len(intPart); i++ {
		if intPart[i] < '0' || intPart[i] > '9' {
			return false, 0, false, 0, 0
		}
	}
	for i := 0; i < len(fracPart); i++ {
		if fracPart[i] < '0' || fracPart[i] > '9' {
			return false, 0, false, 0, 0
		}
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return false, 0, false, 0, 0
	}
	return false, 0, true, f, len(fracPart)
}

func renderSummaryWorkbookWithSheets(ctx context.Context, input any, layout summaryWorkbookLayout,
	writeSheets func(*excelize.File) error) (result []byte, resultErr error) {
	if ctx == nil {
		return nil, errors.New("Summary workbook rendering requires a context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if layout.LastRow < 1 || layout.LastRow > 32767 || layout.LastColumn < 1 || layout.LastColumn > 254 {
		return nil, errors.New("Summary workbook layout exceeds the qualified source frame")
	}
	if layout.RealOrderFromRow < 0 || layout.RealOrderFromRow > layout.LastRow ||
		(layout.RealOrderFromRow == 0) != (layout.RealOrderColumn == 0) ||
		layout.RealOrderFromRow > 0 && (layout.RealOrderColumn < 3 || layout.RealOrderColumn > 4 ||
			layout.RealOrderColumn > layout.LastColumn) {
		return nil, errors.New("Summary workbook real Order range is outside the qualified frame")
	}
	if err := reportcore.ReportWorkbookSourceValue(reflect.ValueOf(input), func(cell vprocore.ProjectMetadataCell) error {
		_, err := vprocore.MetadataCellValue(cell)
		return err
	}, "Summary environmental"); err != nil {
		return nil, fmt.Errorf("Summary workbook provenance: %w", err)
	}
	seen := map[[2]int]bool{}
	for _, placed := range layout.Cells {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		key := [2]int{placed.Row, placed.Column}
		if placed.Row < 1 || placed.Row > layout.LastRow || placed.Column < 1 || placed.Column > layout.LastColumn || seen[key] {
			return nil, errors.New("Summary workbook contains overlapping or out-of-frame cells")
		}
		seen[key] = true
		switch placed.Value.Kind {
		case "empty":
			if placed.Value.Cell != nil {
				return nil, errors.New("Summary workbook Empty must not contain a typed cell")
			}
		case "cell":
			if placed.Value.Cell == nil {
				return nil, errors.New("Summary workbook ordinary value requires a typed cell")
			}
			if _, err := vprocore.MetadataCellValue(*placed.Value.Cell); err != nil {
				return nil, err
			}
		default:
			return nil, errors.New("Summary workbook requires an exact Empty or ordinary value tag")
		}
	}
	book := excelize.NewFile()
	defer func() {
		resultErr = errors.Join(resultErr, book.Close(), ctx.Err())
		if resultErr != nil {
			result = nil
		}
	}()
	sheet := layout.Sheet
	if err := book.SetSheetName("Sheet1", sheet); err != nil {
		return result, err
	}
	if err := book.SetDocProps(&excelize.DocProperties{Title: layout.Title, Creator: "VPRO",
		Created: "2000-01-01T00:00:00Z", Modified: "2000-01-01T00:00:00Z"}); err != nil {
		return result, err
	}
	style, err := book.NewStyle(&excelize.Style{Font: &excelize.Font{Family: "Arial", Size: 8},
		Alignment: &excelize.Alignment{WrapText: true, Vertical: "top"}})
	if err != nil {
		return result, err
	}
	heading, err := book.NewStyle(&excelize.Style{Font: &excelize.Font{Family: "Arial", Size: 8, Bold: true},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"E5E7EB"}},
		Alignment: &excelize.Alignment{WrapText: true, Horizontal: "center"}})
	if err != nil {
		return result, err
	}
	italic, err := book.NewStyle(&excelize.Style{Font: &excelize.Font{Family: "Arial", Size: 8, Italic: true},
		Alignment: &excelize.Alignment{WrapText: true, Vertical: "top"}})
	if err != nil {
		return result, err
	}
	var orderDecimalStyle, orderIntStyle int
	if layout.NumericTextOrderFromRow > 0 {
		orderDecimalStyle, err = book.NewStyle(&excelize.Style{Font: &excelize.Font{Family: "Arial", Size: 8},
			NumFmt:    2, // "0.00"
			Alignment: &excelize.Alignment{WrapText: true, Vertical: "top", Horizontal: "right"}})
		if err != nil {
			return result, err
		}
		orderIntStyle, err = book.NewStyle(&excelize.Style{Font: &excelize.Font{Family: "Arial", Size: 8},
			NumFmt:    1, // "0"
			Alignment: &excelize.Alignment{WrapText: true, Vertical: "top", Horizontal: "right"}})
		if err != nil {
			return result, err
		}
	}
	last, err := excelize.CoordinatesToCellName(layout.LastColumn, layout.LastRow)
	if err != nil {
		return result, err
	}
	if err := book.SetCellStyle(sheet, "A1", last, style); err != nil {
		return result, err
	}
	lastColumn, err := excelize.ColumnNumberToName(layout.LastColumn)
	if err != nil {
		return result, err
	}
	colCWidth := 12.0
	if layout.OrderColWidth > 0 {
		colCWidth = layout.OrderColWidth
	}
	for _, width := range []struct {
		first, last string
		value       float64
	}{{"A", "A", 18}, {"B", "B", 32}, {"C", lastColumn, colCWidth}} {
		if err := book.SetColWidth(sheet, width.first, width.last, width.value); err != nil {
			return result, err
		}
	}
	if layout.SeparatorRow != 0 {
		if layout.SeparatorRow < 1 || layout.SeparatorRow > layout.LastRow {
			return result, errors.New("Summary workbook separator is outside the frame")
		}
		if err := book.SetCellStyle(sheet, fmt.Sprintf("A%d", layout.SeparatorRow), fmt.Sprintf("%s%d", lastColumn, layout.SeparatorRow), heading); err != nil {
			return result, err
		}
	}
	type colStyleSpan struct {
		startRow int
		endRow   int
		styleID  int
	}
	var orderStyleSpans []colStyleSpan
	appendOrderStyleRow := func(row, styleID int) {
		if n := len(orderStyleSpans); n > 0 && orderStyleSpans[n-1].styleID == styleID && orderStyleSpans[n-1].endRow+1 == row {
			orderStyleSpans[n-1].endRow = row
			return
		}
		orderStyleSpans = append(orderStyleSpans, colStyleSpan{startRow: row, endRow: row, styleID: styleID})
	}
	for _, placed := range layout.Cells {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		address, err := excelize.CoordinatesToCellName(placed.Column, placed.Row)
		if err != nil {
			return result, err
		}
		if placed.Value.Kind == "cell" {
			cell := placed.Value.Cell
			switch cell.Storage {
			case "null":
			case "text":
				wroteNumericOrder := false
				if layout.NumericTextOrderFromRow > 0 && placed.Row >= layout.NumericTextOrderFromRow && placed.Column == layout.NumericTextOrderColumn {
					if isInt, intVal, isFloat, floatVal, decimals := parseSummaryOrderNumeric(*cell.Text); isInt {
						if err := book.SetCellInt(sheet, address, intVal); err != nil {
							return result, err
						}
						appendOrderStyleRow(placed.Row, orderIntStyle)
						wroteNumericOrder = true
					} else if isFloat {
						if err := book.SetCellFloat(sheet, address, floatVal, -1, 64); err != nil {
							return result, err
						}
						if decimals == 2 {
							appendOrderStyleRow(placed.Row, orderDecimalStyle)
						}
						wroteNumericOrder = true
					}
				}
				if !wroteNumericOrder {
					if err := reportcore.SetReportWorkbookText(book, sheet, address, *cell.Text); err != nil {
						return result, fmt.Errorf("Summary environmental workbook %s: %w", address, err)
					}
				}
			case "integer":
				value, err := strconv.ParseInt(*cell.Integer, 10, 64)
				if err != nil {
					return result, err
				}
				if value < -999999999999999 || value > 999999999999999 {
					return result, fmt.Errorf("Summary environmental workbook %s integer exceeds Excel's fifteen-digit precision; no rounding", address)
				}
				if err := book.SetCellInt(sheet, address, value); err != nil {
					return result, err
				}
			case "real":
				if layout.RealOrderFromRow == 0 || placed.Row < layout.RealOrderFromRow || placed.Column != layout.RealOrderColumn {
					return result, fmt.Errorf("Summary workbook %s real values require the explicit grouped Order range", address)
				}
				if err := book.SetCellFloat(sheet, address, *cell.Real, -1, 64); err != nil {
					return result, err
				}
			default:
				return result, fmt.Errorf("Summary workbook %s has unsupported visible storage %q", address, cell.Storage)
			}
		}
		if layout.ItalicFromRow > 0 && placed.Row >= layout.ItalicFromRow && placed.Column == 2 {
			if err := book.SetCellStyle(sheet, address, address, italic); err != nil {
				return result, err
			}
		}
		for _, row := range layout.HeaderRows {
			if placed.Row == row {
				if err := book.SetCellStyle(sheet, address, address, heading); err != nil {
					return result, err
				}
			}
		}
	}
	if len(orderStyleSpans) > 0 {
		orderColName, err := excelize.ColumnNumberToName(layout.NumericTextOrderColumn)
		if err != nil {
			return result, err
		}
		for _, span := range orderStyleSpans {
			startAddr := fmt.Sprintf("%s%d", orderColName, span.startRow)
			endAddr := fmt.Sprintf("%s%d", orderColName, span.endRow)
			if err := book.SetCellStyle(sheet, startAddr, endAddr, span.styleID); err != nil {
				return result, err
			}
		}
	}
	if writeSheets != nil {
		if err := writeSheets(book); err != nil {
			return result, err
		}
		if err := ctx.Err(); err != nil {
			return result, err
		}
	}
	if _, err := book.NewSheet("_VPRO_Source"); err != nil {
		return result, err
	}
	source, err := json.Marshal(input)
	if err != nil {
		return result, err
	}
	encoded := hex.EncodeToString(source)
	for offset, row := 0, 1; offset < len(encoded); offset, row = offset+30000, row+1 {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if row > 1048576 {
			return result, errors.New("Summary environmental workbook provenance exceeds Excel's row limit")
		}
		if err := book.SetCellStr("_VPRO_Source", "A"+strconv.Itoa(row), encoded[offset:min(offset+30000, len(encoded))]); err != nil {
			return result, err
		}
	}
	book.SetActiveSheet(0)
	if err := book.SetSheetVisible("_VPRO_Source", false, true); err != nil {
		return result, err
	}
	buffer, err := book.WriteToBuffer()
	if err != nil {
		return result, err
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	return bytes.Clone(buffer.Bytes()), nil
}
