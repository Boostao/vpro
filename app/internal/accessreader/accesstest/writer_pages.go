package accesstest

import (
	"crypto/rc4"
	"encoding/binary"
	"fmt"
)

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
