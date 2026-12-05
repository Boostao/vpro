package lumping

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func TestInspectDatabaseLumpTables_PropagatesErrorsAndCountsAccessBooleans(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "lump_regression.db")

	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		t.Fatalf("open temp db: %v", err)
	}
	if _, err := db.Exec(`
		CREATE TABLE "_table_metadata" ("table_name" TEXT PRIMARY KEY, "description" TEXT);
		INSERT INTO "_table_metadata" VALUES ('Mixed_Lump', 'VP05');
		CREATE TABLE "Mixed_Lump" ("LumpCode" TEXT, "SppCode" TEXT, "Use" ANY);
		INSERT INTO "Mixed_Lump" VALUES
			('SALIX', 'SALIBEB', -1),
			('SALIX', 'SALISCO', 'true'),
			('PINUS', 'PINUCON', '-1'),
			('ABIES', 'ABIEAMA', 'false'),
			('ABIES', 'ABIELAS', 0),
			('ABIES', 'ABIEGRA', NULL);
	`); err != nil {
		_ = db.Close()
		t.Fatalf("seed temp db: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close temp db: %v", err)
	}

	ctx := context.Background()
	summaries, err := inspectDatabaseLumpTables(ctx, dbPath, dbPath)
	if err != nil {
		t.Fatalf("inspectDatabaseLumpTables failed: %v", err)
	}
	if len(summaries) != 1 {
		t.Fatalf("expected 1 lump summary, got %d", len(summaries))
	}
	got := summaries[0]
	if got.RowCount != 6 || got.ActiveCount != 3 || got.DistinctLumpCodes != 3 || got.MetadataVersion != "VP05" {
		t.Fatalf("unexpected summary counts: %+v", got)
	}

	// Canceled context must return error instead of returning partial/empty counts.
	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := inspectDatabaseLumpTables(canceledCtx, dbPath, dbPath); err == nil {
		t.Fatal("expected inspectDatabaseLumpTables to fail on canceled context")
	}

	// Mid-scan mRows.Err() on _table_metadata row 2 via a VIRTUAL generated column must propagate error.
	badMetaPath := filepath.Join(dir, "bad_meta.db")
	badDB, err := sql.Open("sqlite3", badMetaPath)
	if err != nil {
		t.Fatalf("open bad meta db: %v", err)
	}
	if _, err := badDB.Exec(`
		CREATE TABLE "_table_metadata" ("table_name" TEXT PRIMARY KEY, "RawJSON" TEXT);
		INSERT INTO "_table_metadata" ("table_name", "RawJSON") VALUES
			('Valid_Lump', '{"desc":"VP05"}'),
			('Broken_Lump', '{malformed-json');
		ALTER TABLE "_table_metadata"
			ADD COLUMN "description" TEXT GENERATED ALWAYS AS (json_extract("RawJSON", '$.desc')) VIRTUAL;
		CREATE TABLE "Valid_Lump" ("LumpCode" TEXT, "SppCode" TEXT, "Use" INTEGER);
	`); err != nil {
		_ = badDB.Close()
		t.Fatalf("seed bad meta db: %v", err)
	}
	_ = badDB.Close()

	if _, err := inspectDatabaseLumpTables(ctx, badMetaPath, badMetaPath); err == nil {
		t.Fatal("expected inspectDatabaseLumpTables to fail on mid-scan _table_metadata mRows.Err()")
	}

	// Mid-scan rows.Err() on a multi-page *_Lump table with a corrupted trailing data page must fail
	// instead of returning partial counts as success.
	midErrPath := filepath.Join(dir, "mid_scan_err.db")
	midDB, err := sql.Open("sqlite3", midErrPath)
	if err != nil {
		t.Fatalf("open mid-scan db: %v", err)
	}
	if _, err := midDB.Exec(`
		PRAGMA page_size = 4096;
		CREATE TABLE "Broken_Lump" ("LumpCode" TEXT, "SppCode" TEXT, "Use" INTEGER);
	`); err != nil {
		_ = midDB.Close()
		t.Fatalf("create mid-scan db: %v", err)
	}
	payload := strings.Repeat("X", 200)
	tx, err := midDB.Begin()
	if err != nil {
		_ = midDB.Close()
		t.Fatalf("begin mid-scan db: %v", err)
	}
	for i := 0; i < 60; i++ {
		if _, err := tx.Exec(`INSERT INTO "Broken_Lump" VALUES (?, ?, -1)`, payload, payload); err != nil {
			_ = tx.Rollback()
			_ = midDB.Close()
			t.Fatalf("insert mid-scan row %d: %v", i, err)
		}
	}
	if err := tx.Commit(); err != nil {
		_ = midDB.Close()
		t.Fatalf("commit mid-scan db: %v", err)
	}
	if err := midDB.Close(); err != nil {
		t.Fatalf("close mid-scan db: %v", err)
	}
	raw, err := os.ReadFile(midErrPath)
	if err != nil {
		t.Fatalf("read mid-scan db: %v", err)
	}
	if len(raw) < 4096*3 {
		t.Fatalf("expected multi-page sqlite db, got %d bytes", len(raw))
	}
	// Corrupt the final B-tree leaf page so row 1 scans cleanly and later rows trigger rows.Err() (SQLITE_CORRUPT).
	for i := len(raw) - 4096; i < len(raw); i++ {
		raw[i] = 0xFF
	}
	if err := os.WriteFile(midErrPath, raw, 0o600); err != nil {
		t.Fatalf("corrupt trailing page: %v", err)
	}

	if _, err := inspectDatabaseLumpTables(ctx, midErrPath, midErrPath); err == nil {
		t.Fatal("expected inspectDatabaseLumpTables to fail on mid-scan rows.Err()")
	}
}
