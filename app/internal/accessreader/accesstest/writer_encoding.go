package accesstest

import (
	"encoding/binary"
	"fmt"
	"unicode/utf16"
)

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
