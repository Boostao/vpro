package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
)

func stageSupportFamily(ctx context.Context, stageFamilyDir, explicitVLists, supportDir string) (map[string]string, error) {
	staged := make(map[string]string, len(vprocore.DatabaseFamilySeeds))
	var seedTempDir string
	var embeddedSeeds map[string]string
	defer func() {
		if seedTempDir != "" {
			_ = os.RemoveAll(seedTempDir)
		}
	}()

	ensureEmbeddedSeeds := func() (map[string]string, error) {
		if embeddedSeeds != nil {
			return embeddedSeeds, nil
		}
		tmpDir, err := os.MkdirTemp("", "vpro-snapshot-seeds-*")
		if err != nil {
			return nil, err
		}
		seedTempDir = tmpDir
		paths, err := vprocore.InstallDatabaseFamily(tmpDir)
		if err != nil {
			return nil, fmt.Errorf("extract embedded VP08 support database seeds: %w", err)
		}
		embeddedSeeds = paths
		return embeddedSeeds, nil
	}

	for _, seed := range vprocore.DatabaseFamilySeeds {
		var srcPath string
		if seed.Name == "VLists" && strings.TrimSpace(explicitVLists) != "" {
			absVLists, err := filepath.Abs(explicitVLists)
			if err != nil {
				return nil, fmt.Errorf("resolve --vlists %q: %w", explicitVLists, err)
			}
			st, err := os.Stat(absVLists)
			if err != nil || !st.Mode().IsRegular() {
				return nil, fmt.Errorf("--vlists %q does not exist or is not a regular file", absVLists)
			}
			srcPath = absVLists
		} else if supportDir != "" {
			if resolved, err := vprocore.ResolveWorkspaceSupportDatabase(supportDir, seed.Name); err == nil {
				srcPath = resolved
			}
		}

		if srcPath == "" {
			seeds, err := ensureEmbeddedSeeds()
			if err != nil {
				return nil, err
			}
			srcPath = seeds[seed.Name]
		}

		dstPath := filepath.Join(stageFamilyDir, seed.Name+".db")
		if err := copySQLiteWithSidecars(srcPath, dstPath); err != nil {
			return nil, fmt.Errorf("stage support database %s from %q: %w", seed.Name, srcPath, err)
		}
		if err := checkpointStagedDB(ctx, dstPath); err != nil {
			return nil, fmt.Errorf("checkpoint staged support database %s: %w", seed.Name, err)
		}
		if err := verifySupportDatabaseSchema(ctx, seed.Name, dstPath, false); err != nil {
			return nil, fmt.Errorf("invalid support database %s (%q): %w", seed.Name, srcPath, err)
		}
		staged[seed.Name] = dstPath
	}

	return staged, nil
}

func collectSourceDBFiles(sourceAbs string, sourceInfo os.FileInfo) ([]string, error) {
	if !sourceInfo.IsDir() {
		if !sourceInfo.Mode().IsRegular() {
			return nil, fmt.Errorf("--source %q is not a regular file or directory", sourceAbs)
		}
		if !strings.EqualFold(filepath.Ext(sourceAbs), ".db") {
			return nil, fmt.Errorf("--source file %q must have a .db extension", sourceAbs)
		}
		return []string{sourceAbs}, nil
	}

	seenBase := map[string]string{}
	var collected []string
	addDir := func(dir string, skipSupportNames bool) error {
		entries, err := os.ReadDir(dir)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".db") {
				continue
			}
			lower := strings.ToLower(entry.Name())
			if skipSupportNames && canonicalSupportFileNames[lower] {
				continue
			}
			full := filepath.Join(dir, entry.Name())
			st, err := os.Stat(full)
			if err != nil || !st.Mode().IsRegular() {
				continue
			}
			if prev, dup := seenBase[lower]; dup {
				return fmt.Errorf("duplicate source database filename %q (%q and %q)", entry.Name(), prev, full)
			}
			seenBase[lower] = full
			collected = append(collected, full)
		}
		return nil
	}

	// Prefer <source>/projects/*.db plus top-level <source>/*.db (excluding support DB filenames).
	if err := addDir(filepath.Join(sourceAbs, "projects"), false); err != nil {
		return nil, err
	}
	if err := addDir(sourceAbs, true); err != nil {
		return nil, err
	}
	slices.Sort(collected)
	return collected, nil
}

// copySQLiteWithSidecars copies a SQLite .db file and any accompanying -wal/-shm sidecars
// into dstPath without ever opening source files for writing.
func copySQLiteWithSidecars(srcPath, dstPath string) error {
	if err := copyFileReadOnly(srcPath, dstPath, 0o644); err != nil {
		return err
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		if _, err := os.Stat(srcPath + suffix); err == nil {
			if err := copyFileReadOnly(srcPath+suffix, dstPath+suffix, 0o644); err != nil {
				return fmt.Errorf("copy %s sidecar: %w", suffix, err)
			}
		}
	}
	return nil
}

func copyFileReadOnly(srcPath, dstPath string, perm os.FileMode) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer src.Close()

	dst, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		return err
	}
	if err := dst.Sync(); err != nil {
		_ = dst.Close()
		return err
	}
	return dst.Close()
}

func checkpointStagedDB(ctx context.Context, dbPath string) error {
	db, err := sql.Open("sqlite3", sqlutil.SqliteFileURI(dbPath, "rw")+"&_busy_timeout=5000")
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(1)
	defer db.Close()

	var busy, logFrames, checkpointed int
	if err := db.QueryRowContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE);`).Scan(&busy, &logFrames, &checkpointed); err != nil {
		return fmt.Errorf("PRAGMA wal_checkpoint(TRUNCATE): %w", err)
	}
	if busy != 0 {
		return fmt.Errorf("PRAGMA wal_checkpoint(TRUNCATE) blocked (busy=%d)", busy)
	}
	return nil
}

// finalizeImmutableSQLite checkpoints WAL, switches journal_mode to DELETE, runs ANALYZE & VACUUM,
// removes any -wal/-shm/-journal sidecars, and verifies mode=ro&immutable=1 openability.
func finalizeImmutableSQLite(ctx context.Context, dbPath string) error {
	db, err := sql.Open("sqlite3", sqlutil.SqliteFileURI(dbPath, "rw")+"&_busy_timeout=5000")
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(1)

	var busy, logFrames, checkpointed int
	if err := db.QueryRowContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE);`).Scan(&busy, &logFrames, &checkpointed); err != nil {
		_ = db.Close()
		return fmt.Errorf("PRAGMA wal_checkpoint(TRUNCATE): %w", err)
	}
	if busy != 0 {
		_ = db.Close()
		return fmt.Errorf("PRAGMA wal_checkpoint(TRUNCATE) left busy=%d", busy)
	}

	var mode string
	if err := db.QueryRowContext(ctx, `PRAGMA journal_mode = DELETE;`).Scan(&mode); err != nil {
		_ = db.Close()
		return fmt.Errorf("PRAGMA journal_mode = DELETE: %w", err)
	}
	if !strings.EqualFold(strings.TrimSpace(mode), "delete") {
		_ = db.Close()
		return fmt.Errorf("expected journal_mode=delete, got %q", mode)
	}

	if _, err := db.ExecContext(ctx, `ANALYZE;`); err != nil {
		_ = db.Close()
		return fmt.Errorf("ANALYZE: %w", err)
	}
	if _, err := db.ExecContext(ctx, `VACUUM;`); err != nil {
		_ = db.Close()
		return fmt.Errorf("VACUUM: %w", err)
	}
	if err := db.Close(); err != nil {
		return fmt.Errorf("close finalized SQLite DB: %w", err)
	}

	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if err := os.Remove(dbPath + suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove sidecar %s: %w", suffix, err)
		}
	}

	return verifySQLiteImmutableFile(ctx, dbPath)
}

func slugifyID(raw string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	out := strings.TrimRight(b.String(), "-")
	if out == "" {
		return "dataset"
	}
	return out
}

func uniqueDatasetID(project, fileName string, used map[string]bool) string {
	base := slugifyID(project)
	if !used[base] {
		used[base] = true
		return base
	}
	stem := strings.TrimSuffix(fileName, filepath.Ext(fileName))
	candidate := slugifyID(stem + "-" + project)
	if !used[candidate] {
		used[candidate] = true
		return candidate
	}
	for i := 2; ; i++ {
		numbered := fmt.Sprintf("%s-%d", candidate, i)
		if !used[numbered] {
			used[numbered] = true
			return numbered
		}
	}
}

func isNestedWithin(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func sameOrNestedPath(sourceAbs, outAbs string) bool {
	if sourceAbs == outAbs {
		return true
	}
	return isNestedWithin(sourceAbs, outAbs) || isNestedWithin(outAbs, sourceAbs)
}

func checkOutputDirBeforeStage(outAbs string, force bool) error {
	st, err := os.Stat(outAbs)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("stat --out %q: %w", outAbs, err)
	}
	if !st.IsDir() {
		return fmt.Errorf("--out %q exists and is not a directory", outAbs)
	}
	entries, err := os.ReadDir(outAbs)
	if err != nil {
		return fmt.Errorf("read --out %q: %w", outAbs, err)
	}
	if len(entries) > 0 && !force {
		return fmt.Errorf("--out directory %q is not empty (pass --force to replace an existing bundle)", outAbs)
	}
	return nil
}

func chmodBundleReadable(root string) error {
	return filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.Chmod(p, 0o755)
		}
		return os.Chmod(p, 0o644)
	})
}

func publishStageToOut(stageDir, outAbs string, force bool) error {
	st, err := os.Stat(outAbs)
	if errors.Is(err, os.ErrNotExist) {
		return os.Rename(stageDir, outAbs)
	}
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return fmt.Errorf("--out %q is not a directory", outAbs)
	}
	existing, err := os.ReadDir(outAbs)
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		if !force {
			return fmt.Errorf("--out directory %q is not empty", outAbs)
		}
		for _, entry := range existing {
			if err := os.RemoveAll(filepath.Join(outAbs, entry.Name())); err != nil {
				return err
			}
		}
	}
	stagedEntries, err := os.ReadDir(stageDir)
	if err != nil {
		return err
	}
	for _, entry := range stagedEntries {
		if err := os.Rename(filepath.Join(stageDir, entry.Name()), filepath.Join(outAbs, entry.Name())); err != nil {
			return err
		}
	}
	return os.RemoveAll(stageDir)
}
