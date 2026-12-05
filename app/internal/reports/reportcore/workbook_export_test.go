package reportcore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteQuickWorkbookAtomic_DefaultAndExplicitPaths(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	payload := []byte("PK\x03\x04synthetic-xlsx-payload")
	wantSum := sha256.Sum256(payload)
	wantHex := hex.EncodeToString(wantSum[:])

	// 1. Explicit path without .xlsx extension appends .xlsx and writes atomically.
	explicitTarget := filepath.Join(dir, "nested", "custom-report")
	gotPath, gotHex, err := WriteQuickWorkbookAtomic(context.Background(), explicitTarget, dir, "Sample", "SummaryEnv", payload)
	if err != nil {
		t.Fatalf("WriteQuickWorkbookAtomic explicit failed: %v", err)
	}
	if !strings.HasSuffix(gotPath, "custom-report.xlsx") {
		t.Fatalf("expected .xlsx suffix on %q", gotPath)
	}
	if gotHex != wantHex {
		t.Fatalf("sha256=%q want %q", gotHex, wantHex)
	}
	written, err := os.ReadFile(gotPath)
	if err != nil {
		t.Fatalf("read written file: %v", err)
	}
	if !bytes.Equal(written, payload) {
		t.Fatal("written payload mismatch")
	}

	// 2. Empty requestedPath generates timestamped default under <root>/exports.
	defPath, defHex, err := WriteQuickWorkbookAtomic(context.Background(), "", dir, "", "LongVegetation", payload)
	if err != nil {
		t.Fatalf("WriteQuickWorkbookAtomic default failed: %v", err)
	}
	if defHex != wantHex || !strings.Contains(defPath, filepath.Join(dir, "exports", "VPro_LongVegetation_")) {
		t.Fatalf("unexpected default path=%q sha=%q", defPath, defHex)
	}

	// 3. Canceled context aborts before creating files.
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := WriteQuickWorkbookAtomic(canceledCtx, filepath.Join(dir, "never.xlsx"), dir, "Sample", "Test", payload); err == nil {
		t.Fatal("expected canceled context to fail")
	}
	if _, err := os.Stat(filepath.Join(dir, "never.xlsx")); !os.IsNotExist(err) {
		t.Fatalf("expected canceled write not to create target file, err=%v", err)
	}
}
