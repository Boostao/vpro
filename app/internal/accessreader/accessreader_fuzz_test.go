//go:build linux || windows || darwin

package accessreader_test

import (
	"os"
	"testing"
	"time"

	"github.com/boostao/vpro/app/internal/accessreader"
	"github.com/boostao/vpro/app/internal/accessreader/accesstest"
)

func FuzzAccessReaderBinary(f *testing.F) {
	cols := []accesstest.ColumnDef{
		accesstest.LongIntCol("ID"),
		accesstest.TextCol("PlotNumber", 7),
		accesstest.BoolCol("Flag"),
		accesstest.FloatCol("Cover1"),
		accesstest.DoubleCol("Latitude"),
		accesstest.DateTimeCol("SurveyDate"),
		accesstest.MemoCol("Notes"),
		accesstest.BinaryCol("RawTag", 8),
	}
	rows := [][]accesstest.Cell{
		{
			accesstest.Int32Cell(1),
			accesstest.TextCell("00337"),
			accesstest.BoolCell(true),
			accesstest.Float32Cell(42.5),
			accesstest.Float64Cell(49.2827),
			accesstest.DateTimeCell(time.Date(2024, 7, 15, 0, 0, 0, 0, time.UTC)),
			accesstest.MemoCell("Western hemlock stand"),
			accesstest.BinaryCell([]byte{0x01, 0x02, 0x03, 0x04}),
		},
		{
			accesstest.Int32Cell(2),
			accesstest.TextCell("108050"),
			accesstest.BoolCell(false),
			accesstest.NullCell(),
			accesstest.NullCell(),
			accesstest.NullCell(),
			accesstest.NullCell(),
			accesstest.NullCell(),
		},
	}

	for _, format := range []accesstest.Format{accesstest.FormatJet4, accesstest.FormatJet3} {
		seed, err := accesstest.BuildDatabaseBytes(accesstest.DatabaseSpec{
			Format: format,
			Tables: []accesstest.TableSpec{
				{
					Name:        "Sample_Env",
					Description: "VP08",
					Columns:     cols,
					Rows:        rows,
				},
			},
		})
		if err != nil {
			f.Fatalf("build seed format=%d: %v", format, err)
		}
		f.Add(seed)
	}
	f.Add([]byte{})
	f.Add(make([]byte, 4096))

	baseDir := f.TempDir()

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) == 0 || len(data) > 256*1024 {
			return
		}
		tmpFile, err := os.CreateTemp(baseDir, "fuzz-*.accdb")
		if err != nil {
			return
		}
		path := tmpFile.Name()
		defer os.Remove(path)
		if _, err := tmpFile.Write(data); err != nil {
			_ = tmpFile.Close()
			return
		}
		if err := tmpFile.Close(); err != nil {
			return
		}

		db, err := accessreader.Open(path)
		if err != nil {
			return
		}
		_, _ = db.TableDescriptions()
		tables, err := db.Tables()
		if err != nil {
			return
		}
		limit := len(tables)
		if limit > 8 {
			limit = 8
		}
		for _, tbl := range tables[:limit] {
			if tbl.Linked {
				continue
			}
			_, _ = db.NativeColumns(tbl.Name)
			if rdr, err := db.Scan(tbl.Name); err == nil {
				for n := 0; n < 64 && rdr.Next(); n++ {
					_ = rdr.Row()
				}
				_ = rdr.Err()
				_ = rdr.Close()
			}
			if rdr, err := db.Scan(tbl.Name); err == nil {
				rdr.EnableRowQuarantine()
				for n := 0; n < 32 && rdr.Next(); n++ {
					_ = rdr.Row()
				}
				_ = rdr.Err()
				_ = rdr.Close()
			}
		}
	})
}
