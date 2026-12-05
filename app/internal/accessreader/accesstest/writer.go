package accesstest

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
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

// BoolCol returns an Access boolean column definition matching Access native fixed/variable layouts.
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

func NullCell() Cell { return Cell{kind: cellKindNull} }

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

func TextCell(s string) Cell { return Cell{kind: cellKindText, strV: s} }

func MemoCell(s string) Cell { return Cell{kind: cellKindMemo, strV: s} }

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
