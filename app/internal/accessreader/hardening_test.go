//go:build linux || windows || darwin

package accessreader

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScanRejectsInvalidUTF8AndNULTableNames(t *testing.T) {
	cols := []synthColumnDef{{Name: "ID", Type: synthColLongInt, IsFixed: true, Size: 4}}
	row := packSynthJet4Row(cols, []synthCell{synthInt32Cell(1)}, len(cols))
	dataPage := buildSynthJet4DataPage(4, []synthPageRow{{Raw: row}})
	dbPath := writeSynthJet4Database(t, "Plots", cols, [][]byte{dataPage}, nil)

	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	for _, bad := range []string{"Plots\x00extra", string([]byte{0xff, 0xfe, 'A'})} {
		if _, err := db.Scan(bad); err == nil || !strings.Contains(err.Error(), "UTF-8 without NUL") {
			t.Fatalf("Scan(%q) = %v, want UTF-8 without NUL error", bad, err)
		}
		if _, err := db.NativeColumns(bad); err == nil || !strings.Contains(err.Error(), "UTF-8 without NUL") {
			t.Fatalf("NativeColumns(%q) = %v, want UTF-8 without NUL error", bad, err)
		}
	}
}

func TestZeroColumnTableAndTruncatedColumnSchemaFailSafely(t *testing.T) {
	// Zero-column synthetic Jet4 table exercises count == 0 guard before calloc in bridge.c.
	zeroColDBPath := writeSynthJet4Database(t, "EmptyCols", nil, nil, nil)
	db, err := Open(zeroColDBPath)
	if err != nil {
		t.Fatalf("Open zero-col db: %v", err)
	}
	if cols, err := db.NativeColumns("EmptyCols"); err == nil && len(cols) != 0 {
		t.Fatalf("expected 0 columns for zero-col table, got %d", len(cols))
	}
	if rdr, err := db.Scan("EmptyCols"); err == nil {
		defer rdr.Close()
		for rdr.Next() {
		}
	}

	// Corrupted tabledef with num_cols overflowing page 4 into an unreadable continuation page must fail safely.
	cols := []synthColumnDef{{Name: "ID", Type: synthColLongInt, IsFixed: true, Size: 4}}
	raw := buildSynthJet4DatabaseBytes("BrokenCols", cols, nil, nil)
	// Page 4 is the user table definition page (offset 4*4096); Jet4 next_pg is uint32 at +0x04, num_cols is uint16 at +0x2d.
	tdefOff := 4 * synthPageSize
	binary.LittleEndian.PutUint32(raw[tdefOff+0x04:tdefOff+0x08], 99999)
	binary.LittleEndian.PutUint16(raw[tdefOff+0x2d:tdefOff+0x2f], 200)
	corruptPath := filepath.Join(t.TempDir(), "corrupt_cols.accdb")
	if err := os.WriteFile(corruptPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	corruptDB, err := Open(corruptPath)
	if err != nil {
		t.Fatalf("Open corrupt_cols db: %v", err)
	}
	if _, err := corruptDB.NativeColumns("BrokenCols"); err == nil {
		t.Fatal("expected NativeColumns to reject truncated column schema")
	}
	if rdr, err := corruptDB.Scan("BrokenCols"); err == nil {
		_ = rdr.Close()
		t.Fatal("expected Scan to reject truncated column schema")
	}
}
