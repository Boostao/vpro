package accesstest

import (
	"crypto/rc4"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unicode/utf16"
)

// Format selects the physical Microsoft Access file layout to generate.
type Format uint8

const (
	// FormatJet4 writes an ACE/Jet4 4096-byte-page .accdb file with UCS-2LE text and MR2 LvProp.
	FormatJet4 Format = iota
	// FormatJet3 writes a Jet3 2048-byte-page .mdb file with single-byte CP1252 text and KKD LvProp.
	FormatJet3
)

const (
	jet4PageSize = 4096
	jet3PageSize = 2048

	jet4RowCountOffset = 0x0c
	jet3RowCountOffset = 0x08

	pageTypeDB    = 0x00
	pageTypeData  = 0x01
	pageTypeTable = 0x02

	// Access native column type codes matching libmdb (MDB_*).
	ColBool     byte = 0x01
	ColByte     byte = 0x02
	ColInt      byte = 0x03
	ColLongInt  byte = 0x04
	ColMoney    byte = 0x05
	ColFloat    byte = 0x06
	ColDouble   byte = 0x07
	ColDateTime byte = 0x08
	ColBinary   byte = 0x09
	ColText     byte = 0x0a
	ColOLE      byte = 0x0b
	ColMemo     byte = 0x0c
	ColNumeric  byte = 0x10
)

// ColumnDef describes one Access table column in physical TableDef order.
type ColumnDef struct {
	Name    string
	Type    byte
	IsFixed bool
	Size    uint16
	Scale   byte
	Prec    byte
}

// Convenience column constructors matching Access native fixed/variable layouts.
func BoolCol(name string) ColumnDef { return ColumnDef{Name: name, Type: ColBool, IsFixed: true} }
func ByteCol(name string) ColumnDef {
	return ColumnDef{Name: name, Type: ColByte, IsFixed: true, Size: 1}
}
func IntCol(name string) ColumnDef {
	return ColumnDef{Name: name, Type: ColInt, IsFixed: true, Size: 2}
}
func LongIntCol(name string) ColumnDef {
	return ColumnDef{Name: name, Type: ColLongInt, IsFixed: true, Size: 4}
}
func MoneyCol(name string) ColumnDef {
	return ColumnDef{Name: name, Type: ColMoney, IsFixed: true, Size: 8}
}
func FloatCol(name string) ColumnDef {
	return ColumnDef{Name: name, Type: ColFloat, IsFixed: true, Size: 4}
}
func DoubleCol(name string) ColumnDef {
	return ColumnDef{Name: name, Type: ColDouble, IsFixed: true, Size: 8}
}
func DateTimeCol(name string) ColumnDef {
	return ColumnDef{Name: name, Type: ColDateTime, IsFixed: true, Size: 8}
}
func NumericCol(name string, scale, prec byte) ColumnDef {
	return ColumnDef{Name: name, Type: ColNumeric, IsFixed: true, Size: 17, Scale: scale, Prec: prec}
}
func TextCol(name string, maxChars uint16) ColumnDef {
	if maxChars == 0 {
		maxChars = 255
	}
	return ColumnDef{Name: name, Type: ColText, IsFixed: false, Size: maxChars}
}
func MemoCol(name string) ColumnDef { return ColumnDef{Name: name, Type: ColMemo, IsFixed: false} }
func BinaryCol(name string, size uint16) ColumnDef {
	return ColumnDef{Name: name, Type: ColBinary, IsFixed: false, Size: size}
}
func OLECol(name string) ColumnDef { return ColumnDef{Name: name, Type: ColOLE, IsFixed: false} }

type cellKind uint8

const (
	cellKindNull cellKind = iota
	cellKindBool
	cellKindRaw
	cellKindText
	cellKindMemo
	cellKindOLE
)

// Cell holds a format-neutral value for one column in a synthetic Access row.
// Text and Memo cells encode automatically as UCS-2LE (Jet4) or CP1252 (Jet3).
type Cell struct {
	kind  cellKind
	boolV bool
	strV  string
	rawV  []byte
}

func NullCell() Cell       { return Cell{kind: cellKindNull} }
func BoolCell(v bool) Cell { return Cell{kind: cellKindBool, boolV: v} }
func ByteCell(v byte) Cell { return Cell{kind: cellKindRaw, rawV: []byte{v}} }
func Int16Cell(v int16) Cell {
	b := make([]byte, 2)
	binary.LittleEndian.PutUint16(b, uint16(v))
	return Cell{kind: cellKindRaw, rawV: b}
}
func Int32Cell(v int32) Cell {
	b := make([]byte, 4)
	binary.LittleEndian.PutUint32(b, uint32(v))
	return Cell{kind: cellKindRaw, rawV: b}
}
func Float32Cell(v float32) Cell {
	b := make([]byte, 4)
	binary.LittleEndian.PutUint32(b, math.Float32bits(v))
	return Cell{kind: cellKindRaw, rawV: b}
}
func Float64Cell(v float64) Cell {
	b := make([]byte, 8)
	binary.LittleEndian.PutUint64(b, math.Float64bits(v))
	return Cell{kind: cellKindRaw, rawV: b}
}
func MoneyCell(scaledBy10000 int64) Cell {
	b := make([]byte, 8)
	binary.LittleEndian.PutUint64(b, uint64(scaledBy10000))
	return Cell{kind: cellKindRaw, rawV: b}
}

// NumericCell encodes a 17-byte Access MDB_NUMERIC value (byte 0 = 0x80 when negative,
// followed by 4 little-endian uint32 limbs in most-significant-word-first order).
func NumericCell(negative bool, lowWord uint64) Cell {
	raw := make([]byte, 17)
	if negative {
		raw[0] = 0x80
	}
	binary.LittleEndian.PutUint32(raw[9:13], uint32(lowWord>>32))
	binary.LittleEndian.PutUint32(raw[13:17], uint32(lowWord))
	return Cell{kind: cellKindRaw, rawV: raw}
}

// DateTimeCell encodes a UTC timestamp as an Access serial date (days since 1899-12-30).
func DateTimeCell(t time.Time) Cell {
	u := t.UTC()
	days := accessSerialDays(u.Year(), int(u.Month()), u.Day())
	secs := u.Hour()*3600 + u.Minute()*60 + u.Second()
	frac := float64(secs) / 86400.0
	var serial float64
	if days >= 0 {
		serial = float64(days) + frac
	} else {
		serial = float64(days) - frac
	}
	return Float64Cell(serial)
}

// RawDateTimeCell encodes a raw IEEE-754 Access serial date double (useful for
// synthesizing out-of-range or legacy malformed timestamps that trigger quarantine).
func RawDateTimeCell(serial float64) Cell {
	return Float64Cell(serial)
}

func TextCell(s string) Cell   { return Cell{kind: cellKindText, strV: s} }
func MemoCell(s string) Cell   { return Cell{kind: cellKindMemo, strV: s} }
func BinaryCell(b []byte) Cell { return Cell{kind: cellKindRaw, rawV: append([]byte(nil), b...)} }
func OLECell(payload []byte) Cell {
	return Cell{kind: cellKindOLE, rawV: append([]byte(nil), payload...)}
}

// MapRow constructs a full row slice matching cols, defaulting omitted columns to NULL.
// It panics if values contains a column name not declared in cols.
func MapRow(cols []ColumnDef, values map[string]Cell) []Cell {
	idx := make(map[string]int, len(cols))
	for i, c := range cols {
		idx[c.Name] = i
	}
	row := make([]Cell, len(cols))
	for name, cell := range values {
		pos, ok := idx[name]
		if !ok {
			panic(fmt.Sprintf("accesstest.MapRow: unknown column %q", name))
		}
		row[pos] = cell
	}
	return row
}

// TableSpec defines one user table (MSysObjects Type=1) to emit in a synthetic Access DB.
type TableSpec struct {
	Name        string
	Description string // Optional MSysObjects.LvProp "Description" property (e.g. "VP08")
	Columns     []ColumnDef
	Rows        [][]Cell
}

// DatabaseSpec defines a complete multi-table Jet3 or Jet4 Access database.
type DatabaseSpec struct {
	Format Format
	Tables []TableSpec
}

// WriteDatabase builds spec and writes the resulting Access file into t.TempDir().
func WriteDatabase(t testing.TB, filename string, spec DatabaseSpec) string {
	t.Helper()
	raw, err := BuildDatabaseBytes(spec)
	if err != nil {
		t.Fatalf("accesstest.WriteDatabase(%q): %v", filename, err)
	}
	dest := filepath.Join(t.TempDir(), filename)
	if err := os.WriteFile(dest, raw, 0o600); err != nil {
		t.Fatalf("accesstest.WriteDatabase(%q): write file: %v", filename, err)
	}
	return dest
}

// BuildDatabaseBytes serializes a multi-table Jet3 (.mdb) or Jet4/ACE (.accdb) database.
func BuildDatabaseBytes(spec DatabaseSpec) ([]byte, error) {
	if spec.Format != FormatJet4 && spec.Format != FormatJet3 {
		return nil, fmt.Errorf("unsupported Access format %d", spec.Format)
	}
	pageSize := formatPageSize(spec.Format)
	rco := formatRowCountOffset(spec.Format)

	// Page 0: DB header, Page 1: initial usage map page, Page 2: MSysObjects TableDef.
	pages := make([][]byte, 3)
	pages[0] = buildDBPage(spec.Format)

	umap := newUsageMapAllocator(spec.Format, &pages)
	// Shared empty free-space map row (all read-only synthetic tables have zero free pages).
	emptyFreeMapPgRow, err := umap.alloc(nil)
	if err != nil {
		return nil, err
	}

	msysCols := []ColumnDef{
		LongIntCol("Id"),
		IntCol("Type"),
		LongIntCol("Flags"),
		TextCol("Name", 255),
		OLECol("LvProp"),
	}
	msysRows := make([][]byte, 0, len(spec.Tables))

	for _, tbl := range spec.Tables {
		if tbl.Name == "" {
			return nil, errors.New("table name must be non-empty")
		}
		if len(tbl.Columns) == 0 || len(tbl.Columns) > 255 {
			return nil, fmt.Errorf("table %q column count %d out of supported 1..255 range", tbl.Name, len(tbl.Columns))
		}

		// Pre-serialize TableDef stream to determine how many chained TableDef pages it needs.
		streamLen, err := tableDefStreamLength(spec.Format, tbl.Columns)
		if err != nil {
			return nil, fmt.Errorf("table %q definition: %w", tbl.Name, err)
		}
		payloadPerPage := pageSize - 8
		numTDefPages := ((streamLen - 8) / payloadPerPage) + 1
		tableStartPg := len(pages)
		for i := 0; i < numTDefPages; i++ {
			pages = append(pages, nil)
		}

		// Pack and paginate user rows onto contiguous data pages pointing to tableStartPg.
		packedRows := make([][]byte, len(tbl.Rows))
		for rIdx, row := range tbl.Rows {
			rawRow, err := packRow(spec.Format, tbl.Columns, row)
			if err != nil {
				return nil, fmt.Errorf("table %q row %d: %w", tbl.Name, rIdx, err)
			}
			packedRows[rIdx] = rawRow
		}
		dataPageBytes, err := paginateDataPages(spec.Format, uint32(tableStartPg), packedRows)
		if err != nil {
			return nil, fmt.Errorf("table %q data pages: %w", tbl.Name, err)
		}
		userDataPgNums := make([]int, len(dataPageBytes))
		for i, dp := range dataPageBytes {
			userDataPgNums[i] = len(pages)
			pages = append(pages, dp)
		}

		usageMapPgRow, err := umap.alloc(userDataPgNums)
		if err != nil {
			return nil, fmt.Errorf("table %q usage map: %w", tbl.Name, err)
		}

		tdefPages, err := buildTableDefPages(
			spec.Format,
			uint32(tableStartPg),
			uint32(len(tbl.Rows)),
			usageMapPgRow,
			emptyFreeMapPgRow,
			tbl.Columns,
		)
		if err != nil {
			return nil, fmt.Errorf("table %q tabledef pages: %w", tbl.Name, err)
		}
		if len(tdefPages) != numTDefPages {
			return nil, fmt.Errorf("table %q tabledef page count mismatch (%d vs %d)", tbl.Name, len(tdefPages), numTDefPages)
		}
		for i, tp := range tdefPages {
			pages[tableStartPg+i] = tp
		}

		lvPropCell := NullCell()
		if tbl.Description != "" {
			lvPropCell = OLECell(encodeKKDTableDescription(spec.Format, tbl.Description))
		}
		msysRow, err := packRow(spec.Format, msysCols, []Cell{
			Int32Cell(int32(tableStartPg)),
			Int16Cell(1), // MDB_TABLE
			Int32Cell(0), // user table (not system)
			TextCell(tbl.Name),
			lvPropCell,
		})
		if err != nil {
			return nil, fmt.Errorf("MSysObjects row for %q: %w", tbl.Name, err)
		}
		msysRows = append(msysRows, msysRow)
	}

	// Emit MSysObjects data pages and install its TableDef on page 2.
	msysDataPages, err := paginateDataPages(spec.Format, 2, msysRows)
	if err != nil {
		return nil, fmt.Errorf("MSysObjects data pages: %w", err)
	}
	msysDataPgNums := make([]int, len(msysDataPages))
	for i, dp := range msysDataPages {
		msysDataPgNums[i] = len(pages)
		pages = append(pages, dp)
	}
	msysUsagePgRow, err := umap.alloc(msysDataPgNums)
	if err != nil {
		return nil, fmt.Errorf("MSysObjects usage map: %w", err)
	}
	msysTDefPages, err := buildTableDefPages(
		spec.Format,
		2,
		uint32(len(spec.Tables)),
		msysUsagePgRow,
		emptyFreeMapPgRow,
		msysCols,
	)
	if err != nil {
		return nil, fmt.Errorf("MSysObjects tabledef: %w", err)
	}
	if len(msysTDefPages) != 1 {
		return nil, fmt.Errorf("MSysObjects tabledef unexpectedly spanned %d pages", len(msysTDefPages))
	}
	pages[2] = msysTDefPages[0]

	// Materialize all usage map pages into their reserved page slots.
	if err := umap.flush(rco); err != nil {
		return nil, err
	}

	out := make([]byte, 0, len(pages)*pageSize)
	for i, pg := range pages {
		if len(pg) != pageSize {
			return nil, fmt.Errorf("internal error: page %d has size %d (want %d)", i, len(pg), pageSize)
		}
		out = append(out, pg...)
	}
	return out, nil
}

func formatPageSize(f Format) int {
	if f == FormatJet3 {
		return jet3PageSize
	}
	return jet4PageSize
}

func formatRowCountOffset(f Format) int {
	if f == FormatJet3 {
		return jet3RowCountOffset
	}
	return jet4RowCountOffset
}

func accessSerialDays(year, month, day int) int64 {
	// Proleptic Gregorian civil-to-days relative to Access epoch 1899-12-30
	// (avoids time.Duration's +/-292-year overflow for historical dates).
	return daysFromCivil(year, month, day) - daysFromCivil(1899, 12, 30)
}

func daysFromCivil(y, m, d int) int64 {
	if m <= 2 {
		y--
	}
	era := y / 400
	if y < 0 && y%400 != 0 {
		era--
	}
	yoe := y - era*400
	var mp int
	if m > 2 {
		mp = m - 3
	} else {
		mp = m + 9
	}
	doy := (153*mp+2)/5 + d - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return int64(era)*146097 + int64(doe) - 719468
}

func encodeUCS2LE(s string) []byte {
	u16 := utf16.Encode([]rune(s))
	out := make([]byte, len(u16)*2)
	for i, v := range u16 {
		binary.LittleEndian.PutUint16(out[i*2:], v)
	}
	return out
}

func encodeCP1252(s string) ([]byte, error) {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		if r < 0x80 || (r >= 0xA0 && r <= 0xFF) {
			out = append(out, byte(r))
			continue
		}
		return nil, fmt.Errorf("character U+%04X cannot be encoded in Jet3 CP1252", r)
	}
	return out, nil
}

func encodeFormatString(f Format, s string) ([]byte, error) {
	if f == FormatJet3 {
		return encodeCP1252(s)
	}
	return encodeUCS2LE(s), nil
}

// encodeKKDTableDescription encodes an Access MSysObjects.LvProp KKD/MR2 binary
// property stream containing one unnamed table-level block with Description=<desc>.
func encodeKKDTableDescription(f Format, desc string) []byte {
	nameBytes, err := encodeFormatString(f, "Description")
	if err != nil {
		panic(err)
	}
	valBytes, err := encodeFormatString(f, desc)
	if err != nil {
		panic(err)
	}

	// Chunk 1 (0x0080): Property name list containing ["Description"].
	nameChunkPayloadLen := 2 + len(nameBytes)
	nameChunkLen := 6 + nameChunkPayloadLen

	// Chunk 2 (0x0000): Unnamed table property block (name_len=0, header_len=6)
	// with one MDB_TEXT entry at name index 0 ("Description").
	entryLen := 8 + len(valBytes)
	propBlockPayloadLen := 6 + entryLen
	propChunkLen := 6 + propBlockPayloadLen

	buf := make([]byte, 4+nameChunkLen+propChunkLen)
	if f == FormatJet3 {
		copy(buf[0:4], "KKD\x00")
	} else {
		copy(buf[0:4], "MR2\x00")
	}

	pos := 4
	// Chunk 1 header + payload.
	binary.LittleEndian.PutUint32(buf[pos:pos+4], uint32(nameChunkLen))
	binary.LittleEndian.PutUint16(buf[pos+4:pos+6], 0x0080)
	pos += 6
	binary.LittleEndian.PutUint16(buf[pos:pos+2], uint16(len(nameBytes)))
	pos += 2
	copy(buf[pos:pos+len(nameBytes)], nameBytes)
	pos += len(nameBytes)

	// Chunk 2 header + unnamed block header + single Description entry.
	binary.LittleEndian.PutUint32(buf[pos:pos+4], uint32(propChunkLen))
	binary.LittleEndian.PutUint16(buf[pos+4:pos+6], 0x0000)
	pos += 6
	binary.LittleEndian.PutUint32(buf[pos:pos+4], 6) // record_len = 6 + name_len (0)
	binary.LittleEndian.PutUint16(buf[pos+4:pos+6], 0)
	pos += 6
	binary.LittleEndian.PutUint16(buf[pos:pos+2], uint16(entryLen))
	buf[pos+2] = 0x00                                  // flags
	buf[pos+3] = ColText                               // MDB_TEXT
	binary.LittleEndian.PutUint16(buf[pos+4:pos+6], 0) // elem index 0 ("Description")
	binary.LittleEndian.PutUint16(buf[pos+6:pos+8], uint16(len(valBytes)))
	copy(buf[pos+8:pos+8+len(valBytes)], valBytes)
	return buf
}

func encodeCellBytes(f Format, c Cell) ([]byte, error) {
	switch c.kind {
	case cellKindNull, cellKindBool:
		return nil, nil
	case cellKindRaw:
		return c.rawV, nil
	case cellKindText:
		return encodeFormatString(f, c.strV)
	case cellKindMemo:
		payload, err := encodeFormatString(f, c.strV)
		if err != nil {
			return nil, err
		}
		raw := make([]byte, 12+len(payload))
		binary.LittleEndian.PutUint32(raw[0:4], 0x80000000|uint32(len(payload)))
		copy(raw[12:], payload)
		return raw, nil
	case cellKindOLE:
		raw := make([]byte, 12+len(c.rawV))
		binary.LittleEndian.PutUint32(raw[0:4], 0x80000000|uint32(len(c.rawV)))
		copy(raw[12:], c.rawV)
		return raw, nil
	default:
		return nil, fmt.Errorf("unknown cell kind %d", c.kind)
	}
}

func packRow(f Format, cols []ColumnDef, cells []Cell) ([]byte, error) {
	if len(cells) > len(cols) {
		return nil, fmt.Errorf("row has %d cells for %d columns", len(cells), len(cols))
	}
	if f == FormatJet3 {
		return packJet3Row(cols, cells)
	}
	return packJet4Row(cols, cells)
}

func packJet4Row(cols []ColumnDef, cells []Cell) ([]byte, error) {
	rowCols := len(cols)
	numVarCols := 0
	for _, c := range cols {
		if !c.IsFixed {
			numVarCols++
		}
	}

	buf := make([]byte, 2)
	binary.LittleEndian.PutUint16(buf[0:2], uint16(rowCols))

	for i := 0; i < rowCols; i++ {
		if !cols[i].IsFixed || cols[i].Type == ColBool || cols[i].Size == 0 {
			continue
		}
		fixedBytes := make([]byte, cols[i].Size)
		if i < len(cells) && cells[i].kind != cellKindNull {
			raw, err := encodeCellBytes(FormatJet4, cells[i])
			if err != nil {
				return nil, fmt.Errorf("column %q: %w", cols[i].Name, err)
			}
			copy(fixedBytes, raw)
		}
		buf = append(buf, fixedBytes...)
	}

	if numVarCols > 0 {
		varOffsets := make([]uint16, 0, numVarCols)
		for i := 0; i < rowCols; i++ {
			if cols[i].IsFixed {
				continue
			}
			varOffsets = append(varOffsets, uint16(len(buf)))
			if i < len(cells) && cells[i].kind != cellKindNull {
				raw, err := encodeCellBytes(FormatJet4, cells[i])
				if err != nil {
					return nil, fmt.Errorf("column %q: %w", cols[i].Name, err)
				}
				buf = append(buf, raw...)
			}
		}
		eod := uint16(len(buf))
		var trailer [2]byte
		binary.LittleEndian.PutUint16(trailer[:], eod)
		buf = append(buf, trailer[:]...)
		for i := len(varOffsets) - 1; i >= 0; i-- {
			binary.LittleEndian.PutUint16(trailer[:], varOffsets[i])
			buf = append(buf, trailer[:]...)
		}
		binary.LittleEndian.PutUint16(trailer[:], uint16(len(varOffsets)))
		buf = append(buf, trailer[:]...)
	}

	bitmaskSz := (rowCols + 7) / 8
	nullmask := make([]byte, bitmaskSz)
	for i := 0; i < rowCols; i++ {
		var notNull bool
		if cols[i].Type == ColBool {
			notNull = i < len(cells) && cells[i].kind == cellKindBool && cells[i].boolV
		} else {
			notNull = i < len(cells) && cells[i].kind != cellKindNull
		}
		if notNull {
			nullmask[i/8] |= 1 << (uint(i) % 8)
		}
	}
	buf = append(buf, nullmask...)
	if len(buf) > jet4PageSize-jet4RowCountOffset-4 {
		return nil, fmt.Errorf("Jet4 row length %d exceeds single data page capacity", len(buf))
	}
	return buf, nil
}

// packJet3Row encodes a Jet3 row matching mdb_crack_row / mdb_crack_row3,
// including multi-256-byte jump tables when rows are >= 256 bytes.
func packJet3Row(cols []ColumnDef, cells []Cell) ([]byte, error) {
	rowCols := len(cols)
	if rowCols > 255 {
		return nil, fmt.Errorf("Jet3 supports at most 255 columns, got %d", rowCols)
	}
	numVarCols := 0
	for _, c := range cols {
		if !c.IsFixed {
			numVarCols++
		}
	}

	buf := []byte{byte(rowCols)}
	for i := 0; i < rowCols; i++ {
		if !cols[i].IsFixed || cols[i].Type == ColBool || cols[i].Size == 0 {
			continue
		}
		fixedBytes := make([]byte, cols[i].Size)
		if i < len(cells) && cells[i].kind != cellKindNull {
			raw, err := encodeCellBytes(FormatJet3, cells[i])
			if err != nil {
				return nil, fmt.Errorf("column %q: %w", cols[i].Name, err)
			}
			copy(fixedBytes, raw)
		}
		buf = append(buf, fixedBytes...)
	}

	bitmaskSz := (rowCols + 7) / 8

	if numVarCols > 0 {
		// offsets[0..numVarCols] holds offsets for each var col plus EOD at offsets[numVarCols].
		offsets := make([]int, 0, numVarCols+1)
		for i := 0; i < rowCols; i++ {
			if cols[i].IsFixed {
				continue
			}
			offsets = append(offsets, len(buf))
			if i < len(cells) && cells[i].kind != cellKindNull {
				raw, err := encodeCellBytes(FormatJet3, cells[i])
				if err != nil {
					return nil, fmt.Errorf("column %q: %w", cols[i].Name, err)
				}
				buf = append(buf, raw...)
			}
		}
		eod := len(buf)
		offsets = append(offsets, eod)

		// Solve J_total == (rowLen - 1) / 256 where rowLen = eod + (numVarCols+1) + J_total + 1 + bitmaskSz.
		baseNoJumps := eod + (numVarCols + 1) + 1 + bitmaskSz
		jTotal := (baseNoJumps - 1) / 256
		for {
			rowLen := baseNoJumps + jTotal
			nextJ := (rowLen - 1) / 256
			if nextJ == jTotal {
				break
			}
			jTotal = nextJ
		}

		realJumps := eod / 256
		if jTotal-realJumps > 1 {
			return nil, fmt.Errorf("Jet3 row trailer jump mismatch (jTotal=%d, realJumps=%d)", jTotal, realJumps)
		}

		// Compute jump indices in ascending crossing order: jumps[k] is the first i where offsets[i] >= (k+1)*256.
		jumps := make([]byte, jTotal)
		for k := 0; k < realJumps; k++ {
			threshold := (k + 1) * 256
			found := byte(numVarCols)
			for i, off := range offsets {
				if off >= threshold {
					found = byte(i)
					break
				}
			}
			jumps[k] = found
		}
		if jTotal > realJumps {
			// Trailing dummy jump byte ignored by mdb_crack_row3's `(col_ptr-row_start-row_var_cols)/256 < num_jumps` check.
			jumps[jTotal-1] = 0xff
		}

		// Emit offset table in reverse order: offsets[numVarCols]%256 .. offsets[0]%256.
		for i := numVarCols; i >= 0; i-- {
			buf = append(buf, byte(offsets[i]&0xff))
		}
		// Emit jump table in reverse order so jumps[0] sits immediately before row_var_cols.
		for k := jTotal - 1; k >= 0; k-- {
			buf = append(buf, jumps[k])
		}
		buf = append(buf, byte(numVarCols))
	}

	nullmask := make([]byte, bitmaskSz)
	for i := 0; i < rowCols; i++ {
		var notNull bool
		if cols[i].Type == ColBool {
			notNull = i < len(cells) && cells[i].kind == cellKindBool && cells[i].boolV
		} else {
			notNull = i < len(cells) && cells[i].kind != cellKindNull
		}
		if notNull {
			nullmask[i/8] |= 1 << (uint(i) % 8)
		}
	}
	buf = append(buf, nullmask...)
	if len(buf) > jet3PageSize-jet3RowCountOffset-4 {
		return nil, fmt.Errorf("Jet3 row length %d exceeds single data page capacity", len(buf))
	}
	return buf, nil
}

func buildDBPage(f Format) []byte {
	if f == FormatJet3 {
		pg := make([]byte, jet3PageSize)
		pg[0] = pageTypeDB
		pg[0x14] = 0x00 // MDB_VER_JET3
		binary.LittleEndian.PutUint16(pg[0x3a:], 0x0409)
		binary.LittleEndian.PutUint16(pg[0x3c:], 1252)
		binary.LittleEndian.PutUint32(pg[0x3e:], 0) // db_key = 0 (unencrypted)
		cipher, err := rc4.NewCipher([]byte{0xC7, 0xDA, 0x39, 0x6B})
		if err != nil {
			panic(err)
		}
		cipher.XORKeyStream(pg[0x18:0x18+126], pg[0x18:0x18+126])
		return pg
	}

	pg := make([]byte, jet4PageSize)
	pg[0] = pageTypeDB
	pg[0x14] = 0x02 // MDB_VER_ACCDB_2007
	binary.LittleEndian.PutUint16(pg[0x3c:], 1252)
	binary.LittleEndian.PutUint32(pg[0x3e:], 0) // db_key = 0 (unencrypted)
	binary.LittleEndian.PutUint16(pg[0x6e:], 0x0409)
	cipher, err := rc4.NewCipher([]byte{0xC7, 0xDA, 0x39, 0x6B})
	if err != nil {
		panic(err)
	}
	cipher.XORKeyStream(pg[0x18:0x18+128], pg[0x18:0x18+128])
	return pg
}

func buildDataPage(f Format, tablePg uint32, rows [][]byte) ([]byte, error) {
	pageSize := formatPageSize(f)
	rco := formatRowCountOffset(f)
	pg := make([]byte, pageSize)
	pg[0] = pageTypeData
	binary.LittleEndian.PutUint32(pg[4:8], tablePg)
	binary.LittleEndian.PutUint16(pg[rco:rco+2], uint16(len(rows)))

	cursor := pageSize
	headerEnd := rco + 2 + len(rows)*2
	for i, r := range rows {
		cursor -= len(r)
		if cursor < headerEnd {
			return nil, fmt.Errorf("data page overflow at row %d", i)
		}
		copy(pg[cursor:cursor+len(r)], r)
		binary.LittleEndian.PutUint16(pg[rco+2+i*2:], uint16(cursor))
	}
	return pg, nil
}

func paginateDataPages(f Format, tablePg uint32, rows [][]byte) ([][]byte, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	pageSize := formatPageSize(f)
	rco := formatRowCountOffset(f)
	// Stay well below libmdb's 1000-row per-page cap.
	const maxRowsPerPage = 500

	var pages [][]byte
	var current [][]byte
	usedData := 0

	flush := func() error {
		if len(current) == 0 {
			return nil
		}
		pg, err := buildDataPage(f, tablePg, current)
		if err != nil {
			return err
		}
		pages = append(pages, pg)
		current = nil
		usedData = 0
		return nil
	}

	for _, r := range rows {
		nextHeaderEnd := rco + 2 + (len(current)+1)*2
		if len(current) > 0 && (len(current) >= maxRowsPerPage || pageSize-usedData-len(r) < nextHeaderEnd) {
			if err := flush(); err != nil {
				return nil, err
			}
		}
		if pageSize-len(r) < rco+4 {
			return nil, fmt.Errorf("single row of %d bytes does not fit on a %d-byte page", len(r), pageSize)
		}
		current = append(current, r)
		usedData += len(r)
	}
	if err := flush(); err != nil {
		return nil, err
	}
	return pages, nil
}

func tableDefStreamLength(f Format, cols []ColumnDef) (int, error) {
	var pos int
	if f == FormatJet3 {
		pos = 43 + len(cols)*18
		for _, c := range cols {
			nb, err := encodeCP1252(c.Name)
			if err != nil {
				return 0, fmt.Errorf("column name %q: %w", c.Name, err)
			}
			if len(nb) == 0 || len(nb) > 255 {
				return 0, fmt.Errorf("Jet3 column name %q length %d out of range", c.Name, len(nb))
			}
			pos += 1 + len(nb)
		}
		return pos, nil
	}
	pos = 63 + len(cols)*25
	for _, c := range cols {
		nb := encodeUCS2LE(c.Name)
		if len(nb) == 0 || len(nb) > 65535 {
			return 0, fmt.Errorf("Jet4 column name %q length %d out of range", c.Name, len(nb))
		}
		pos += 2 + len(nb)
	}
	return pos, nil
}

func buildTableDefPages(
	f Format,
	startPg uint32,
	numRows uint32,
	usageMapPgRow, freeMapPgRow uint32,
	cols []ColumnDef,
) ([][]byte, error) {
	streamLen, err := tableDefStreamLength(f, cols)
	if err != nil {
		return nil, err
	}
	stream := make([]byte, streamLen)

	var numVarCols uint16
	for _, c := range cols {
		if !c.IsFixed {
			numVarCols++
		}
	}

	if f == FormatJet3 {
		binary.LittleEndian.PutUint32(stream[12:16], numRows)
		binary.LittleEndian.PutUint16(stream[23:25], numVarCols)
		binary.LittleEndian.PutUint16(stream[25:27], uint16(len(cols)))
		binary.LittleEndian.PutUint32(stream[27:31], 0)
		binary.LittleEndian.PutUint32(stream[31:35], 0)
		binary.LittleEndian.PutUint32(stream[35:39], usageMapPgRow)
		binary.LittleEndian.PutUint32(stream[39:43], freeMapPgRow)

		pos := 43
		var fixedOffset, varIdx uint16
		for i, c := range cols {
			entry := stream[pos : pos+18]
			entry[0] = c.Type
			entry[1] = byte(i)
			if !c.IsFixed {
				binary.LittleEndian.PutUint16(entry[3:5], varIdx)
				varIdx++
			}
			binary.LittleEndian.PutUint16(entry[5:7], uint16(i))
			entry[9] = c.Scale
			entry[10] = c.Prec
			if c.IsFixed {
				entry[13] = 0x01
				binary.LittleEndian.PutUint16(entry[14:16], fixedOffset)
				if c.Type != ColBool {
					binary.LittleEndian.PutUint16(entry[16:18], c.Size)
					fixedOffset += c.Size
				}
			} else {
				entry[13] = 0x00
				binary.LittleEndian.PutUint16(entry[16:18], c.Size)
			}
			pos += 18
		}
		for _, c := range cols {
			nb, err := encodeCP1252(c.Name)
			if err != nil {
				return nil, err
			}
			stream[pos] = byte(len(nb))
			pos++
			copy(stream[pos:pos+len(nb)], nb)
			pos += len(nb)
		}
	} else {
		binary.LittleEndian.PutUint32(stream[16:20], numRows)
		binary.LittleEndian.PutUint16(stream[43:45], numVarCols)
		binary.LittleEndian.PutUint16(stream[45:47], uint16(len(cols)))
		binary.LittleEndian.PutUint32(stream[47:51], 0)
		binary.LittleEndian.PutUint32(stream[51:55], 0)
		binary.LittleEndian.PutUint32(stream[55:59], usageMapPgRow)
		binary.LittleEndian.PutUint32(stream[59:63], freeMapPgRow)

		pos := 63
		var fixedOffset, varIdx uint16
		for i, c := range cols {
			entry := stream[pos : pos+25]
			entry[0] = c.Type
			entry[5] = byte(i)
			if !c.IsFixed {
				binary.LittleEndian.PutUint16(entry[7:9], varIdx)
				varIdx++
			}
			binary.LittleEndian.PutUint16(entry[9:11], uint16(i))
			entry[11] = c.Scale
			entry[12] = c.Prec
			if c.IsFixed {
				entry[15] = 0x01
				binary.LittleEndian.PutUint16(entry[21:23], fixedOffset)
				if c.Type != ColBool {
					binary.LittleEndian.PutUint16(entry[23:25], c.Size)
					fixedOffset += c.Size
				}
			} else {
				entry[15] = 0x00
				binary.LittleEndian.PutUint16(entry[23:25], c.Size)
			}
			pos += 25
		}
		for _, c := range cols {
			nb := encodeUCS2LE(c.Name)
			binary.LittleEndian.PutUint16(stream[pos:pos+2], uint16(len(nb)))
			pos += 2
			copy(stream[pos:pos+len(nb)], nb)
			pos += len(nb)
		}
	}

	// Slice stream[8:] into chained 0x02 TableDef pages. Allocate a trailing page when
	// payload hits an exact multiple of (pageSize-8) because libmdb's read_pg_if_n advances
	// to next_pg whenever *cur_pos + len >= pg_size.
	pageSize := formatPageSize(f)
	payloadPerPage := pageSize - 8
	payload := stream[8:]
	numPages := (len(payload) / payloadPerPage) + 1

	result := make([][]byte, numPages)
	for i := 0; i < numPages; i++ {
		pg := make([]byte, pageSize)
		pg[0] = pageTypeTable
		if i+1 < numPages {
			binary.LittleEndian.PutUint32(pg[4:8], startPg+uint32(i+1))
		}
		start := i * payloadPerPage
		if start < len(payload) {
			end := start + payloadPerPage
			if end > len(payload) {
				end = len(payload)
			}
			copy(pg[8:], payload[start:end])
		}
		result[i] = pg
	}
	return result, nil
}

type usageMapBucket struct {
	pageIdx  int
	rows     [][]byte
	usedData int
}

type usageMapAllocator struct {
	format  Format
	pages   *[][]byte
	buckets []*usageMapBucket
}

func newUsageMapAllocator(f Format, pages *[][]byte) *usageMapAllocator {
	return &usageMapAllocator{
		format:  f,
		pages:   pages,
		buckets: []*usageMapBucket{{pageIdx: 1}},
	}
}

func buildUsageMapRow(dataPages []int) []byte {
	if len(dataPages) == 0 {
		return []byte{0, 0, 0, 0, 0, 0}
	}
	minPg, maxPg := dataPages[0], dataPages[0]
	for _, pg := range dataPages[1:] {
		if pg < minPg {
			minPg = pg
		}
		if pg > maxPg {
			maxPg = pg
		}
	}
	span := maxPg - minPg + 1
	bitmapLen := (span + 7) / 8
	if bitmapLen < 1 {
		bitmapLen = 1
	}
	m := make([]byte, 5+bitmapLen)
	m[0] = 0 // Type 0 inline bitmap
	binary.LittleEndian.PutUint32(m[1:5], uint32(minPg))
	for _, pg := range dataPages {
		bit := pg - minPg
		m[5+bit/8] |= 1 << (uint(bit) % 8)
	}
	return m
}

func (a *usageMapAllocator) alloc(dataPages []int) (uint32, error) {
	row := buildUsageMapRow(dataPages)
	pageSize := formatPageSize(a.format)
	rco := formatRowCountOffset(a.format)
	if len(row) > pageSize-rco-4 {
		return 0, fmt.Errorf("inline usage map (%d bytes) exceeds %d-byte page capacity", len(row), pageSize)
	}

	cur := a.buckets[len(a.buckets)-1]
	nextHeaderEnd := rco + 2 + (len(cur.rows)+1)*2
	// pg_row encodes row index in the low 8 bits (0..255); cap at 250 per usage map page.
	if len(cur.rows) >= 250 || pageSize-cur.usedData-len(row) < nextHeaderEnd {
		newPgIdx := len(*a.pages)
		*a.pages = append(*a.pages, nil)
		cur = &usageMapBucket{pageIdx: newPgIdx}
		a.buckets = append(a.buckets, cur)
	}
	rowIdx := len(cur.rows)
	cur.rows = append(cur.rows, row)
	cur.usedData += len(row)
	return (uint32(cur.pageIdx) << 8) | uint32(rowIdx), nil
}

func (a *usageMapAllocator) flush(_ int) error {
	for _, b := range a.buckets {
		pg, err := buildDataPage(a.format, 0, b.rows)
		if err != nil {
			return fmt.Errorf("flush usage map page %d: %w", b.pageIdx, err)
		}
		(*a.pages)[b.pageIdx] = pg
	}
	return nil
}
