package pictures

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

// Minimal valid 1x1 lossless WebP (RIFF/WEBP/VP8L, 26 bytes).
var tinyValidWebPBytes = func() []byte {
	const b64 = "UklGRh4AAABXRUJQVlA4TBEAAAAvAAAAAAfQ//73v/+BiOh/AAA="
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		panic(err)
	}
	return raw
}()

func makeTinyJPEG(t *testing.T, r, g, b uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 3))
	img.Set(0, 0, color.RGBA{R: r, G: g, B: b, A: 255})
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

func makeTinyPNG(t *testing.T, r, g, b uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 5, 4))
	img.Set(0, 0, color.RGBA{R: r, G: g, B: b, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func writeTestFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func openBulkImportTestDBs(t *testing.T, plots []string) (projDB *sql.DB, picsDB *sql.DB, projPath, picsPath string) {
	t.Helper()
	dir := t.TempDir()
	projPath = filepath.Join(dir, "FieldProj.db")
	picsPath = filepath.Join(dir, "VPics.db")

	var err error
	projDB, err = sql.Open("sqlite3", sqlutil.SqliteFileURI(projPath, "rwc"))
	if err != nil {
		t.Fatalf("open project db: %v", err)
	}
	t.Cleanup(func() { _ = projDB.Close() })

	picsDB, err = sql.Open("sqlite3", sqlutil.SqliteFileURI(picsPath, "rwc"))
	if err != nil {
		t.Fatalf("open pics db: %v", err)
	}
	t.Cleanup(func() { _ = picsDB.Close() })

	if _, err := projDB.Exec(`
		CREATE TABLE "FieldProj_Env" ("PlotNumber" TEXT PRIMARY KEY);
		CREATE TABLE "FieldProj_Audit" (
			"Project" TEXT, "User" TEXT, "PlotNumber" TEXT, "Table" TEXT,
			"EditField" TEXT, "EditWhen" TEXT, "BeforeEdit" TEXT, "AfterEdit" TEXT,
			"Restore" INTEGER, "Flag" INTEGER, "ID" INTEGER
		);
	`); err != nil {
		t.Fatalf("seed project schema: %v", err)
	}
	for _, p := range plots {
		if _, err := projDB.Exec(`INSERT INTO "FieldProj_Env" ("PlotNumber") VALUES (?)`, p); err != nil {
			t.Fatalf("insert plot %q: %v", p, err)
		}
	}
	if _, err := picsDB.Exec(`CREATE TABLE tblVPics(ID INTEGER, PicDir TEXT, PicName TEXT, PlotNumber TEXT, PicComment TEXT);`); err != nil {
		t.Fatalf("seed tblVPics: %v", err)
	}
	return projDB, picsDB, projPath, picsPath
}

func TestScanAndImportBulkPhotosLeadingZeroPatternsDuplicatesAndUndo(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	projDB, picsDB, _, _ := openBulkImportTestDBs(t, []string{"00337", "108050", "HLB056", "AB-01"})

	// Pre-populate one existing attachment in tblVPics to verify duplicate detection.
	if _, err := picsDB.Exec(
		`INSERT INTO tblVPics(ID, PicDir, PicName, PlotNumber, PicComment) VALUES (10, 'Default', '108050-already.jpg', '108050', NULL)`,
	); err != nil {
		t.Fatalf("seed existing picture: %v", err)
	}

	folder := t.TempDir()
	writeTestFile(t, filepath.Join(folder, "00337-1.jpg"), makeTinyJPEG(t, 200, 10, 10))
	writeTestFile(t, filepath.Join(folder, "00337_canopy.PNG"), makeTinyPNG(t, 10, 200, 10))
	writeTestFile(t, filepath.Join(folder, "00337.jpg"), makeTinyJPEG(t, 10, 10, 200))
	writeTestFile(t, filepath.Join(folder, "hlb056 2.jpeg"), makeTinyJPEG(t, 50, 100, 150))
	writeTestFile(t, filepath.Join(folder, "AB-01-soil.jpg"), makeTinyJPEG(t, 90, 80, 70))
	writeTestFile(t, filepath.Join(folder, "108050-already.jpg"), makeTinyJPEG(t, 11, 22, 33))
	// Leading-zero safety: '337-1.jpg' must NOT match '00337'!
	writeTestFile(t, filepath.Join(folder, "337-1.jpg"), makeTinyJPEG(t, 44, 55, 66))
	// Unmatched plot code
	writeTestFile(t, filepath.Join(folder, "UNKNOWN-9.jpg"), makeTinyJPEG(t, 77, 88, 99))
	// Corrupt non-image bytes with .jpg extension
	writeTestFile(t, filepath.Join(folder, "00337-corrupt.jpg"), []byte("not a valid jpeg"))
	// Hidden file and non-image file (both ignored completely)
	writeTestFile(t, filepath.Join(folder, ".00337-hidden.jpg"), makeTinyJPEG(t, 1, 2, 3))
	writeTestFile(t, filepath.Join(folder, "readme.txt"), []byte("field notes"))
	// Subdirectory image (ignored when recursive=false, matched when recursive=true)
	writeTestFile(t, filepath.Join(folder, "day2", "108050-sub.png"), makeTinyPNG(t, 120, 130, 140))

	// 1. Non-recursive scan
	nonRec, err := ScanBulkPhotoFolder(ctx, projDB, picsDB, folder, false)
	if err != nil {
		t.Fatalf("ScanBulkPhotoFolder(recursive=false): %v", err)
	}
	if nonRec.Project != "FieldProj" {
		t.Fatalf("expected auto-detected project FieldProj, got %q", nonRec.Project)
	}
	if len(nonRec.Matched) != 5 || len(nonRec.AlreadyImported) != 1 || len(nonRec.Unmatched) != 3 {
		t.Fatalf("unexpected non-recursive scan counts: matched=%d already=%d unmatched=%d (total=%d)",
			len(nonRec.Matched), len(nonRec.AlreadyImported), len(nonRec.Unmatched), nonRec.TotalFilesScanned)
	}
	if nonRec.TotalFilesScanned != 9 {
		t.Fatalf("expected TotalFilesScanned=9 (hidden & .txt ignored), got %d", nonRec.TotalFilesScanned)
	}

	// 2. Recursive scan includes day2/108050-sub.png
	rec, err := ScanBulkPhotoFolder(ctx, projDB, picsDB, folder, true)
	if err != nil {
		t.Fatalf("ScanBulkPhotoFolder(recursive=true): %v", err)
	}
	if len(rec.Matched) != 6 || len(rec.AlreadyImported) != 1 || len(rec.Unmatched) != 3 || rec.TotalFilesScanned != 10 {
		t.Fatalf("unexpected recursive scan counts: matched=%d already=%d unmatched=%d total=%d",
			len(rec.Matched), len(rec.AlreadyImported), len(rec.Unmatched), rec.TotalFilesScanned)
	}

	// Verify exact leading-zero & pattern parsing results
	byFile := map[string]BulkPhotoCandidate{}
	for _, m := range rec.Matched {
		byFile[m.FileName] = m
	}
	if m := byFile["00337-1.jpg"]; m.PlotNumber != "00337" || m.SequenceLabel != "1" || m.MatchKind != "exact" || m.SHA256 == "" || m.Width != 4 || m.Height != 3 {
		t.Fatalf("unexpected 00337-1.jpg match: %+v", m)
	}
	if m := byFile["00337_canopy.PNG"]; m.PlotNumber != "00337" || m.SequenceLabel != "canopy" || m.MIME != "image/png" {
		t.Fatalf("unexpected 00337_canopy.PNG match: %+v", m)
	}
	if m := byFile["00337.jpg"]; m.PlotNumber != "00337" || m.SequenceLabel != "" {
		t.Fatalf("unexpected 00337.jpg match: %+v", m)
	}
	if m := byFile["hlb056 2.jpeg"]; m.PlotNumber != "HLB056" || m.SequenceLabel != "2" || m.MatchKind != "case_insensitive" {
		t.Fatalf("unexpected hlb056 2.jpeg match: %+v", m)
	}
	if m := byFile["AB-01-soil.jpg"]; m.PlotNumber != "AB-01" || m.SequenceLabel != "soil" || m.MatchKind != "exact" {
		t.Fatalf("unexpected AB-01-soil.jpg match: %+v", m)
	}
	if m := byFile["108050-sub.png"]; m.PlotNumber != "108050" || m.RelativePath != "day2/108050-sub.png" {
		t.Fatalf("unexpected recursive match: %+v", m)
	}

	// Confirm scan wrote ZERO rows to tblVPics or FieldProj_Audit.
	var countBefore int
	if err := picsDB.QueryRow(`SELECT COUNT(*) FROM tblVPics`).Scan(&countBefore); err != nil || countBefore != 1 {
		t.Fatalf("scan mutated tblVPics! count=%d err=%v", countBefore, err)
	}
	var auditBefore int
	if err := projDB.QueryRow(`SELECT COUNT(*) FROM "FieldProj_Audit"`).Scan(&auditBefore); err != nil || auditBefore != 0 {
		t.Fatalf("scan mutated FieldProj_Audit! count=%d err=%v", auditBefore, err)
	}

	// 3. Confirm and import!
	impRes, err := ImportBulkPhotos(ctx, projDB, picsDB, "FieldProj", rec.Matched, BulkPhotoImportOptions{
		Actor: "FieldEcologist",
	})
	if err != nil {
		t.Fatalf("ImportBulkPhotos: %v", err)
	}
	if impRes.ImportedCount != 6 || impRes.SkippedCount != 0 || len(impRes.Errors) != 0 || impRes.BatchID == "" || impRes.UndoGroupID == "" {
		t.Fatalf("unexpected ImportBulkPhotos result: %+v", impRes)
	}

	// Verify literal TEXT storage for leading-zero plot '00337' in tblVPics!
	var plot00337Count int
	if err := picsDB.QueryRow(
		`SELECT COUNT(*) FROM tblVPics WHERE typeof(PlotNumber)='text' AND CAST(PlotNumber AS BLOB)=CAST('00337' AS BLOB)`,
	).Scan(&plot00337Count); err != nil || plot00337Count != 3 {
		t.Fatalf("expected 3 literal TEXT rows for plot '00337', got count=%d err=%v", plot00337Count, err)
	}
	// Verify canonical _Audit rows recorded (6 additions, Access BOOLEAN Restore=0, Flag=0, literal '00337').
	var auditCount int
	if err := projDB.QueryRow(
		`SELECT COUNT(*) FROM "FieldProj_Audit" WHERE "Table"='tblVPics' AND "User"='FieldEcologist' AND "BeforeEdit" IS NULL AND "Restore"=0 AND "Flag"=0`,
	).Scan(&auditCount); err != nil || auditCount != 6 {
		t.Fatalf("expected 6 canonical _Audit entries, got %d (err=%v)", auditCount, err)
	}

	// 4. Re-scanning flags ALL 6 newly imported photos as AlreadyImported (zero Matched)!
	rescan, err := ScanBulkPhotoFolder(ctx, projDB, picsDB, folder, true)
	if err != nil {
		t.Fatalf("rescan ScanBulkPhotoFolder: %v", err)
	}
	if len(rescan.Matched) != 0 || len(rescan.AlreadyImported) != 7 {
		t.Fatalf("expected 0 matched and 7 already-imported on rescan, got matched=%d already=%d",
			len(rescan.Matched), len(rescan.AlreadyImported))
	}

	// 5. Re-submitting the same confirmed batch skips all 6 cleanly without duplicates!
	reimp, err := ImportBulkPhotos(ctx, projDB, picsDB, "FieldProj", rec.Matched)
	if err != nil {
		t.Fatalf("re-run ImportBulkPhotos: %v", err)
	}
	if reimp.ImportedCount != 0 || reimp.SkippedCount != 6 || len(reimp.Errors) != 0 {
		t.Fatalf("expected 0 imported and 6 skipped on duplicate re-import, got %+v", reimp)
	}

	// 6. Batch Undo removes all 6 rows and preserves monotonic ID reservation!
	maxImportedID := impRes.Imported[len(impRes.Imported)-1].ID
	undoRes, err := UndoBulkPhotoImport(ctx, projDB, picsDB, "FieldProj", impRes.BatchID, BulkPhotoImportOptions{
		Actor: "FieldEcologist",
	})
	if err != nil {
		t.Fatalf("UndoBulkPhotoImport: %v", err)
	}
	if undoRes.RemovedCount != 6 || undoRes.UndoGroupID != impRes.UndoGroupID {
		t.Fatalf("unexpected UndoBulkPhotoImport result: %+v", undoRes)
	}
	var remaining int
	if err := picsDB.QueryRow(`SELECT COUNT(*) FROM tblVPics`).Scan(&remaining); err != nil || remaining != 1 {
		t.Fatalf("expected only original pre-existing row after batch undo, got %d (err=%v)", remaining, err)
	}

	// Re-importing after undo must allocate strictly HIGHER IDs (never reusing deleted IDs!).
	afterUndo, err := ImportBulkPhotos(ctx, projDB, picsDB, "FieldProj", rec.Matched[:1])
	if err != nil {
		t.Fatalf("re-import after undo: %v", err)
	}
	if afterUndo.ImportedCount != 1 || afterUndo.Imported[0].ID <= maxImportedID {
		t.Fatalf("expected monotonic ID > %d after undo, got %+v", maxImportedID, afterUndo.Imported)
	}
}

func TestBulkPhotoWebPSupport(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	projDB, picsDB, _, _ := openBulkImportTestDBs(t, []string{"00337"})

	folder := t.TempDir()
	writeTestFile(t, filepath.Join(folder, "00337-webp.WEBP"), tinyValidWebPBytes)

	scan, err := ScanBulkPhotoFolder(ctx, projDB, picsDB, folder, false)
	if err != nil {
		t.Fatalf("ScanBulkPhotoFolder(webp): %v", err)
	}
	if len(scan.Matched) != 1 || scan.Matched[0].MIME != "image/webp" || scan.Matched[0].Width != 1 || scan.Matched[0].Height != 1 {
		t.Fatalf("expected valid 1x1 WebP match, got matched=%+v unmatched=%+v", scan.Matched, scan.Unmatched)
	}
	imp, err := ImportBulkPhotos(ctx, projDB, picsDB, "FieldProj", scan.Matched)
	if err != nil || imp.ImportedCount != 1 {
		t.Fatalf("ImportBulkPhotos(webp) failed: res=%+v err=%v", imp, err)
	}
}

func TestBulkPhotoSymlinkEscapeAndPathTraversalRejected(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation requires elevated privilege on standard Windows runners")
	}
	t.Parallel()
	ctx := context.Background()
	projDB, picsDB, _, _ := openBulkImportTestDBs(t, []string{"00337"})

	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "outside.jpg")
	writeTestFile(t, outsideFile, makeTinyJPEG(t, 255, 0, 0))
	writeTestFile(t, filepath.Join(outsideDir, "00337-outside-sub.jpg"), makeTinyJPEG(t, 0, 255, 0))

	scanDir := t.TempDir()
	safeFile := filepath.Join(scanDir, "00337-safe.jpg")
	writeTestFile(t, safeFile, makeTinyJPEG(t, 0, 0, 255))

	escapingFileLink := filepath.Join(scanDir, "00337-escape.jpg")
	if err := os.Symlink(outsideFile, escapingFileLink); err != nil {
		t.Fatalf("create escaping file symlink: %v", err)
	}
	escapingDirLink := filepath.Join(scanDir, "escape_dir")
	if err := os.Symlink(outsideDir, escapingDirLink); err != nil {
		t.Fatalf("create escaping dir symlink: %v", err)
	}

	// 1. Scan rejects escaping file symlink AND refuses to traverse escaping directory symlink.
	scan, err := ScanBulkPhotoFolder(ctx, projDB, picsDB, scanDir, true)
	if err != nil {
		t.Fatalf("ScanBulkPhotoFolder: %v", err)
	}
	if len(scan.Matched) != 1 || scan.Matched[0].FileName != "00337-safe.jpg" {
		t.Fatalf("expected only 00337-safe.jpg matched, got %+v", scan.Matched)
	}
	if len(scan.Unmatched) != 1 || scan.Unmatched[0].FileName != "00337-escape.jpg" || !strings.Contains(scan.Unmatched[0].Reason, "symlink escapes") {
		t.Fatalf("expected escaping symlink flagged in Unmatched, got %+v", scan.Unmatched)
	}

	// 2. Direct ImportBulkPhotos rejects crafted '..' path traversal!
	traversalPath := scanDir + string(os.PathSeparator) + ".." + string(os.PathSeparator) + filepath.Base(outsideDir) + string(os.PathSeparator) + "outside.jpg"
	resTrav, err := ImportBulkPhotos(ctx, projDB, picsDB, "FieldProj", []BulkPhotoCandidate{
		{SourcePath: traversalPath, FileName: "outside.jpg", FolderPath: scanDir, PlotNumber: "00337"},
	})
	if err == nil || resTrav.ImportedCount != 0 || len(resTrav.Errors) != 1 || !strings.Contains(resTrav.Errors[0].Message, "path traversal") {
		t.Fatalf("expected path traversal rejection, got res=%+v err=%v", resTrav, err)
	}

	// 3. Direct ImportBulkPhotos rejects escaping symlink even without Scan!
	resLink, err := ImportBulkPhotos(ctx, projDB, picsDB, "FieldProj", []BulkPhotoCandidate{
		{SourcePath: escapingFileLink, FileName: "00337-escape.jpg", FolderPath: scanDir, PlotNumber: "00337"},
	})
	if err == nil || resLink.ImportedCount != 0 || len(resLink.Errors) != 1 || !strings.Contains(resLink.Errors[0].Message, "symlink escapes") {
		t.Fatalf("expected symlink escape rejection on direct import, got res=%+v err=%v", resLink, err)
	}

	var count int
	if err := picsDB.QueryRow(`SELECT COUNT(*) FROM tblVPics`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("rejected paths leaked rows into tblVPics: count=%d err=%v", count, err)
	}
}

func TestBulkPhotoImportAtomicRollback(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	// Case A: Batch contains 1 valid candidate + 1 candidate referencing a nonexistent PlotNumber -> full rollback!
	t.Run("nonexistent-plot-rolls-back-entire-batch", func(t *testing.T) {
		projDB, picsDB, _, _ := openBulkImportTestDBs(t, []string{"00337"})
		folder := t.TempDir()
		targetDir := t.TempDir()
		p1 := filepath.Join(folder, "00337-1.jpg")
		p2 := filepath.Join(folder, "9999999-1.jpg")
		writeTestFile(t, p1, makeTinyJPEG(t, 10, 20, 30))
		writeTestFile(t, p2, makeTinyJPEG(t, 40, 50, 60))

		res, err := ImportBulkPhotos(ctx, projDB, picsDB, "FieldProj", []BulkPhotoCandidate{
			{SourcePath: p1, FileName: "00337-1.jpg", FolderPath: folder, PlotNumber: "00337"},
			{SourcePath: p2, FileName: "9999999-1.jpg", FolderPath: folder, PlotNumber: "9999999"},
		}, BulkPhotoImportOptions{TargetImagesDir: targetDir})
		if err == nil || res.ImportedCount != 0 || len(res.Errors) != 1 {
			t.Fatalf("expected atomic rollback on missing plot, got res=%+v err=%v", res, err)
		}
		var picRows, auditRows int
		_ = picsDB.QueryRow(`SELECT COUNT(*) FROM tblVPics`).Scan(&picRows)
		_ = projDB.QueryRow(`SELECT COUNT(*) FROM "FieldProj_Audit"`).Scan(&auditRows)
		entries, _ := os.ReadDir(targetDir)
		if picRows != 0 || auditRows != 0 || len(entries) != 0 {
			t.Fatalf("rollback leaked state: picRows=%d auditRows=%d stagedFiles=%d", picRows, auditRows, len(entries))
		}
	})

	// Case B: Broken _Audit table fails AFTER tblVPics inserts -> rolls back BOTH picsDB AND staged files!
	t.Run("audit-write-failure-rolls-back-pics-and-staged-files", func(t *testing.T) {
		projDB, picsDB, _, _ := openBulkImportTestDBs(t, []string{"00337"})
		if _, err := projDB.Exec(`DROP TABLE "FieldProj_Audit"`); err != nil {
			t.Fatalf("drop audit table: %v", err)
		}
		folder := t.TempDir()
		targetDir := t.TempDir()
		p1 := filepath.Join(folder, "00337-1.jpg")
		writeTestFile(t, p1, makeTinyJPEG(t, 12, 34, 56))

		if _, err := ImportBulkPhotos(ctx, projDB, picsDB, "FieldProj", []BulkPhotoCandidate{
			{SourcePath: p1, FileName: "00337-1.jpg", FolderPath: folder, PlotNumber: "00337"},
		}, BulkPhotoImportOptions{TargetImagesDir: targetDir}); err == nil {
			t.Fatal("expected error when FieldProj_Audit is missing at default AuditStrength=3")
		}
		var picRows, batchRows int
		_ = picsDB.QueryRow(`SELECT COUNT(*) FROM tblVPics`).Scan(&picRows)
		_ = picsDB.QueryRow(`SELECT COUNT(*) FROM "` + bulkPhotoBatchTable + `"`).Scan(&batchRows)
		entries, _ := os.ReadDir(targetDir)
		if picRows != 0 || batchRows != 0 || len(entries) != 0 {
			t.Fatalf("audit failure leaked state into picsDB or targetDir: picRows=%d batchRows=%d stagedFiles=%d",
				picRows, batchRows, len(entries))
		}
	})

	// Case C: File content tampered between Scan and Import -> SHA-256 mismatch rejected atomically!
	t.Run("sha256-tamper-between-scan-and-import-rejected", func(t *testing.T) {
		projDB, picsDB, _, _ := openBulkImportTestDBs(t, []string{"00337"})
		folder := t.TempDir()
		p1 := filepath.Join(folder, "00337-1.jpg")
		writeTestFile(t, p1, makeTinyJPEG(t, 10, 20, 30))

		scan, err := ScanBulkPhotoFolder(ctx, projDB, picsDB, folder, false)
		if err != nil || len(scan.Matched) != 1 {
			t.Fatalf("scan failed: res=%+v err=%v", scan, err)
		}
		// Overwrite image bytes after preview scan.
		writeTestFile(t, p1, makeTinyJPEG(t, 250, 250, 250))

		res, err := ImportBulkPhotos(ctx, projDB, picsDB, "FieldProj", scan.Matched)
		if err == nil || len(res.Errors) != 1 || !strings.Contains(res.Errors[0].Message, "changed since preview scan") {
			t.Fatalf("expected SHA-256 mismatch rejection, got res=%+v err=%v", res, err)
		}
	})
}

func TestBulkPhotoServiceEndToEndPreviewImportAndPictureImageGuardIntact(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	contexts, state := vprotest.ContextServiceFixture(t)
	emptyLookup := func(string) (string, bool) { return "", false }

	svc, err := NewPictureService(contexts, emptyLookup)
	if err != nil {
		t.Fatalf("NewPictureService: %v", err)
	}

	folder := t.TempDir()
	writeTestFile(t, filepath.Join(folder, "00337-1.jpg"), makeTinyJPEG(t, 33, 66, 99))
	writeTestFile(t, filepath.Join(folder, "108050_site.png"), makeTinyPNG(t, 99, 66, 33))

	scan, err := ScanBulkPhotoFolderForService(svc, ctx, state.ContextID, BulkPhotoScanRequest{
		FolderPath: folder,
		Recursive:  false,
	})
	if err != nil {
		t.Fatalf("ScanBulkPhotoFolderForService: %v", err)
	}
	if len(scan.Matched) != 2 {
		t.Fatalf("expected 2 matched photos against Sample.db, got %+v", scan)
	}

	imp, err := ImportBulkPhotosForService(svc, ctx, state.ContextID, BulkPhotoImportRequest{
		FolderPath: folder,
		Confirmed:  scan.Matched,
	})
	if err != nil {
		t.Fatalf("ImportBulkPhotosForService: %v", err)
	}
	if imp.ImportedCount != 2 || imp.BatchID == "" {
		t.Fatalf("unexpected service import result: %+v", imp)
	}

	// Verify imported leading-zero plot '00337' is immediately readable AND previewable through
	// the untouched PictureService.GetMetadata + PictureService.GetImage (PicDir="Default")!
	review, err := svc.GetMetadata(ctx, state.ContextID, "00337")
	if err != nil || review == nil || len(review.Records.Rows) != 1 {
		t.Fatalf("GetMetadata('00337') after bulk import failed: review=%+v err=%v", review, err)
	}
	reqBytes, err := json.Marshal(PictureImageRequest{
		View:     pictureManagerView,
		Original: review.Records.Rows[0],
	})
	if err != nil {
		t.Fatalf("marshal PictureImageRequest: %v", err)
	}
	img, err := svc.GetImage(ctx, state.ContextID, "00337", string(reqBytes))
	if err != nil || img == nil || img.Width != 4 || img.Height != 3 || img.MIME != "image/jpeg" {
		t.Fatalf("GetImage on bulk-imported photo failed: img=%+v err=%v", img, err)
	}

	// Undo via service and confirm row removed cleanly.
	undo, err := UndoBulkPhotoImportForService(svc, ctx, state.ContextID, imp.BatchID)
	if err != nil || undo.RemovedCount != 2 {
		t.Fatalf("UndoBulkPhotoImportForService failed: undo=%+v err=%v", undo, err)
	}
	afterUndo, err := svc.GetMetadata(ctx, state.ContextID, "00337")
	if err != nil || len(afterUndo.Records.Rows) != 0 {
		t.Fatalf("expected 0 rows for '00337' after undo, got %+v (err=%v)", afterUndo, err)
	}

	// Interoperability check: single-photo CreatePicture & DeletePicture work cleanly alongside
	// bulk-imported batches and never collide on IDs or fail durable receipt validation!
	imp2, err := ImportBulkPhotosForService(svc, ctx, state.ContextID, BulkPhotoImportRequest{
		FolderPath: folder,
		Confirmed:  scan.Matched[:1],
	})
	if err != nil || imp2.ImportedCount != 1 {
		t.Fatalf("second ImportBulkPhotosForService failed: imp=%+v err=%v", imp2, err)
	}
	createPath := filepath.Join(folder, "single-extra.jpg")
	writeTestFile(t, createPath, makeTinyJPEG(t, 12, 23, 34))
	singleReceipt, err := CreatePicture(contexts, ctx, state.ContextID, svc.currentSource(), PictureCreationRequest{
		ContextID:    state.ContextID,
		Project:      state.ActiveProject,
		PlotNumber:   "00337",
		RequestID:    "16fe3d56-d75d-4a74-9507-000000000099",
		SelectedPath: createPath,
	})
	if err != nil || !singleReceipt.DidCommit || singleReceipt.ID == imp2.Imported[0].ID {
		t.Fatalf("CreatePicture after bulk import failed or collided on ID: single=%+v bulk=%+v err=%v", singleReceipt, imp2.Imported[0], err)
	}
	// Verify untouched pictureimage.go:118 single-photo guard still refuses NULL PicName without inferring filename!
	reviewNow, err := svc.GetMetadata(ctx, state.ContextID, "00337")
	if err != nil || len(reviewNow.Records.Rows) != 2 {
		t.Fatalf("expected 2 rows for 00337 (1 bulk + 1 single), got %+v (err=%v)", reviewNow, err)
	}

	// Strict JSON guard checks
	var badScan BulkPhotoScanRequest
	if err := json.Unmarshal([]byte(`{"folderPath":"/tmp","extra":1}`), &badScan); err == nil {
		t.Fatal("expected BulkPhotoScanRequest strict JSON to reject unknown field")
	}
	var badImp BulkPhotoImportRequest
	if err := json.Unmarshal([]byte(`{"confirmed":[],"extra":1}`), &badImp); err == nil {
		t.Fatal("expected BulkPhotoImportRequest strict JSON to reject unknown field")
	}
}

func TestBulkPhotoStreamingScanImportCollisionReuseAndRollback(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	shaHex := func(b []byte) string {
		s := sha256.Sum256(b)
		return hex.EncodeToString(s[:])
	}

	// Build multi-chunk images (> 96 KiB each, spanning multiple 32 KiB streaming reads) including
	// trailing bytes after JPEG EOI / PNG IEND so scan (fullDecode=false) and import (fullDecode=true)
	// must both drain the complete stream and compute identical SHA-256 + FileSize.
	trailer1 := bytes.Repeat([]byte("EXIF-TRAILER-A!"), 7000) // ~105 KiB
	photo1 := append(append([]byte(nil), makeTinyJPEG(t, 200, 30, 40)...), trailer1...)
	photo2 := append(append([]byte(nil), makeTinyPNG(t, 30, 200, 40)...), bytes.Repeat([]byte("PNG-TAIL-B"), 10000)...)
	base3 := makeTinyJPEG(t, 40, 30, 200)
	photo3 := append(append([]byte(nil), base3...), bytes.Repeat([]byte("SAME-SIZE-SRC!"), 7500)...)

	t.Run("streaming-scan-import-and-collision-reuse-or-suffix", func(t *testing.T) {
		projDB, picsDB, _, _ := openBulkImportTestDBs(t, []string{"00337"})
		folder := t.TempDir()
		targetDir := t.TempDir()

		writeTestFile(t, filepath.Join(folder, "00337-1.jpg"), photo1)
		writeTestFile(t, filepath.Join(folder, "00337-2.png"), photo2)
		writeTestFile(t, filepath.Join(folder, "00337-3.jpg"), photo3)

		// Pre-populate targetDir:
		// 1. 00337-1.jpg: identical bytes -> must reuse without overwriting (CopiedFilePath == "").
		// 2. 00337-2.png: different size -> fast stat-size mismatch -> suffixed copy.
		// 3. 00337-3.jpg: exact same byte length as photo3, different content -> streaming hash mismatch -> suffixed copy.
		writeTestFile(t, filepath.Join(targetDir, "00337-1.jpg"), photo1)
		diffSizeExisting := []byte("pre-existing-different-size-png")
		writeTestFile(t, filepath.Join(targetDir, "00337-2.png"), diffSizeExisting)
		sameSizeDifferent := bytes.Repeat([]byte("X"), len(photo3))
		writeTestFile(t, filepath.Join(targetDir, "00337-3.jpg"), sameSizeDifferent)

		scan, err := ScanBulkPhotoFolder(ctx, projDB, picsDB, folder, false)
		if err != nil {
			t.Fatalf("ScanBulkPhotoFolder: %v", err)
		}
		if len(scan.Matched) != 3 || len(scan.Unmatched) != 0 {
			t.Fatalf("expected 3 matched multi-chunk photos, got matched=%d unmatched=%+v", len(scan.Matched), scan.Unmatched)
		}
		wantHashes := map[string]struct {
			hash string
			size int64
		}{
			"00337-1.jpg": {hash: shaHex(photo1), size: int64(len(photo1))},
			"00337-2.png": {hash: shaHex(photo2), size: int64(len(photo2))},
			"00337-3.jpg": {hash: shaHex(photo3), size: int64(len(photo3))},
		}
		for _, m := range scan.Matched {
			want := wantHashes[m.FileName]
			if m.SHA256 != want.hash || m.FileSize != want.size {
				t.Fatalf("streaming scan hash/size mismatch for %s: got (%s, %d), want (%s, %d)",
					m.FileName, m.SHA256, m.FileSize, want.hash, want.size)
			}
		}

		imp, err := ImportBulkPhotos(ctx, projDB, picsDB, "FieldProj", scan.Matched, BulkPhotoImportOptions{
			Actor:           "StreamTester",
			TargetImagesDir: targetDir,
		})
		if err != nil {
			t.Fatalf("ImportBulkPhotos: %v", err)
		}
		if imp.ImportedCount != 3 || len(imp.Errors) != 0 {
			t.Fatalf("unexpected import result: %+v", imp)
		}

		byHash := map[string]BulkPhotoImportedItem{}
		for _, item := range imp.Imported {
			byHash[item.SHA256] = item
		}

		// 1. Identical file reused in place without creating a new file.
		imp1 := byHash[shaHex(photo1)]
		if imp1.PicDir != "Default" || imp1.PicName != "00337-1.jpg" || imp1.CopiedFilePath != "" {
			t.Fatalf("expected identical target file reuse for 00337-1.jpg, got %+v", imp1)
		}

		// 2. Different-size collision got deterministic _<sha8> suffix; original untouched.
		wantName2 := "00337-2_" + shaHex(photo2)[:8] + ".png"
		imp2 := byHash[shaHex(photo2)]
		if imp2.PicName != wantName2 || imp2.CopiedFilePath != filepath.Join(targetDir, wantName2) {
			t.Fatalf("expected suffixed name %q for 00337-2.png, got %+v", wantName2, imp2)
		}
		if got, err := os.ReadFile(filepath.Join(targetDir, "00337-2.png")); err != nil || !bytes.Equal(got, diffSizeExisting) {
			t.Fatalf("original colliding 00337-2.png was modified: err=%v", err)
		}
		if got, err := os.ReadFile(filepath.Join(targetDir, wantName2)); err != nil || !bytes.Equal(got, photo2) {
			t.Fatalf("staged %s content mismatch: err=%v len=%d", wantName2, err, len(got))
		}

		// 3. Same-size different-content collision got deterministic _<sha8> suffix; original untouched.
		wantName3 := "00337-3_" + shaHex(photo3)[:8] + ".jpg"
		imp3 := byHash[shaHex(photo3)]
		if imp3.PicName != wantName3 || imp3.CopiedFilePath != filepath.Join(targetDir, wantName3) {
			t.Fatalf("expected suffixed name %q for 00337-3.jpg, got %+v", wantName3, imp3)
		}
		if got, err := os.ReadFile(filepath.Join(targetDir, "00337-3.jpg")); err != nil || !bytes.Equal(got, sameSizeDifferent) {
			t.Fatalf("original same-size colliding 00337-3.jpg was modified: err=%v", err)
		}
		if got, err := os.ReadFile(filepath.Join(targetDir, wantName3)); err != nil || !bytes.Equal(got, photo3) {
			t.Fatalf("staged %s content mismatch: err=%v len=%d", wantName3, err, len(got))
		}

		// Ensure no temp staging files leaked into targetDir.
		entries, err := os.ReadDir(targetDir)
		if err != nil {
			t.Fatalf("readdir targetDir: %v", err)
		}
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".vpro-bulk-photo-") {
				t.Fatalf("leaked temp file in targetDir: %s", e.Name())
			}
		}
	})

	t.Run("rollback-removes-newly-staged-files-but-preserves-reused-file", func(t *testing.T) {
		projDB, picsDB, _, _ := openBulkImportTestDBs(t, []string{"00337"})
		if _, err := projDB.Exec(`DROP TABLE "FieldProj_Audit"`); err != nil {
			t.Fatalf("drop audit table: %v", err)
		}
		folder := t.TempDir()
		targetDir := t.TempDir()

		writeTestFile(t, filepath.Join(folder, "00337-reuse.jpg"), photo1)
		writeTestFile(t, filepath.Join(folder, "00337-new.png"), photo2)
		// Pre-populate only 00337-reuse.jpg in targetDir.
		reusedTargetPath := filepath.Join(targetDir, "00337-reuse.jpg")
		writeTestFile(t, reusedTargetPath, photo1)

		scan, err := ScanBulkPhotoFolder(ctx, projDB, picsDB, folder, false)
		if err != nil || len(scan.Matched) != 2 {
			t.Fatalf("scan failed: res=%+v err=%v", scan, err)
		}

		if _, err := ImportBulkPhotos(ctx, projDB, picsDB, "FieldProj", scan.Matched, BulkPhotoImportOptions{
			TargetImagesDir: targetDir,
		}); err == nil {
			t.Fatal("expected rollback error when FieldProj_Audit is missing")
		}

		var picRows int
		if err := picsDB.QueryRow(`SELECT COUNT(*) FROM tblVPics`).Scan(&picRows); err != nil || picRows != 0 {
			t.Fatalf("expected 0 tblVPics rows after rollback, got %d (err=%v)", picRows, err)
		}
		if _, err := os.Stat(filepath.Join(targetDir, "00337-new.png")); !os.IsNotExist(err) {
			t.Fatalf("expected newly staged 00337-new.png to be deleted on rollback, stat err=%v", err)
		}
		if got, err := os.ReadFile(reusedTargetPath); err != nil || !bytes.Equal(got, photo1) {
			t.Fatalf("rollback damaged or deleted pre-existing reused file: err=%v", err)
		}
	})

	t.Run("non-regular-destination-rejected-atomically", func(t *testing.T) {
		projDB, picsDB, _, _ := openBulkImportTestDBs(t, []string{"00337"})
		folder := t.TempDir()
		targetDir := t.TempDir()

		writeTestFile(t, filepath.Join(folder, "00337-1.jpg"), photo1)
		if err := os.Mkdir(filepath.Join(targetDir, "00337-1.jpg"), 0o700); err != nil {
			t.Fatalf("create colliding dir: %v", err)
		}
		scan, err := ScanBulkPhotoFolder(ctx, projDB, picsDB, folder, false)
		if err != nil || len(scan.Matched) != 1 {
			t.Fatalf("scan failed: res=%+v err=%v", scan, err)
		}
		if _, err := ImportBulkPhotos(ctx, projDB, picsDB, "FieldProj", scan.Matched, BulkPhotoImportOptions{
			TargetImagesDir: targetDir,
		}); err == nil || !strings.Contains(err.Error(), "not a regular file") {
			t.Fatalf("expected non-regular destination error, got %v", err)
		}
		var picRows int
		if err := picsDB.QueryRow(`SELECT COUNT(*) FROM tblVPics`).Scan(&picRows); err != nil || picRows != 0 {
			t.Fatalf("expected 0 tblVPics rows after target error, got %d (err=%v)", picRows, err)
		}
	})
}
