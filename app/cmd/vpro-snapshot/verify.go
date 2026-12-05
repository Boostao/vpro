package main

import (
	"bytes"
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

// VerifyBundle validates every SHA-256 checksum, immutable SQLite openability (no -wal/-shm),
// VP08 schema integrity, zero-row <Project>_Audit tables, and fail-closed Red/Blue coordinate redaction.
// It performs zero writes and works on 0555 read-only directories / 0444 read-only files.
func VerifyBundle(ctx context.Context, bundleDir string) (*VerifyResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(bundleDir) == "" {
		return nil, errors.New("--bundle is required")
	}

	absBundle, err := filepath.Abs(bundleDir)
	if err != nil {
		return nil, fmt.Errorf("resolve --bundle %q: %w", bundleDir, err)
	}
	info, err := os.Stat(absBundle)
	if err != nil {
		return nil, fmt.Errorf("stat --bundle %q: %w", absBundle, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("--bundle %q is not a directory", absBundle)
	}

	manifest, err := ReadManifest(filepath.Join(absBundle, ManifestFilename))
	if err != nil {
		return nil, err
	}

	// Verify no stray SQLite WAL/SHM/journal sidecar files exist anywhere in database-family/ or projects/.
	for _, sub := range []string{vprocore.DatabaseFamilySubdir, "projects"} {
		subDir := filepath.Join(absBundle, sub)
		entries, err := os.ReadDir(subDir)
		if err != nil {
			return nil, fmt.Errorf("read bundle subdirectory %q: %w", sub, err)
		}
		for _, entry := range entries {
			lower := strings.ToLower(entry.Name())
			if strings.HasSuffix(lower, "-wal") || strings.HasSuffix(lower, "-shm") || strings.HasSuffix(lower, "-journal") {
				return nil, fmt.Errorf("prohibited SQLite sidecar file present in immutable bundle: %s/%s", sub, entry.Name())
			}
		}
	}

	// Collect all unique bundle-relative files and expected SHA-256 hashes to verify.
	type fileExpectation struct {
		relPath   string
		sha256    string
		sizeBytes int64
	}
	expectedFiles := map[string]fileExpectation{}
	addExpected := func(rel, hash string, size int64) error {
		if prev, ok := expectedFiles[rel]; ok {
			if prev.sha256 != hash {
				return fmt.Errorf("conflicting expected SHA-256 for %q", rel)
			}
			return nil
		}
		expectedFiles[rel] = fileExpectation{relPath: rel, sha256: hash, sizeBytes: size}
		return nil
	}

	supportAbsPaths := make(map[string]string, len(manifest.SupportFiles))
	for role, spec := range manifest.SupportFiles {
		if err := addExpected(spec.File, spec.SHA256, spec.SizeBytes); err != nil {
			return nil, err
		}
		absPath, err := SafeBundleRelPath(absBundle, spec.File)
		if err != nil {
			return nil, fmt.Errorf("supportFiles[%s]: %w", role, err)
		}
		supportAbsPaths[role] = absPath
	}
	for key, spec := range manifest.AuxiliaryFiles {
		if err := addExpected(spec.File, spec.SHA256, spec.SizeBytes); err != nil {
			return nil, err
		}
		if _, err := SafeBundleRelPath(absBundle, spec.File); err != nil {
			return nil, fmt.Errorf("auxiliaryFiles[%s]: %w", key, err)
		}
	}
	for _, ds := range manifest.Datasets {
		if err := addExpected(ds.File, ds.SHA256, ds.SizeBytes); err != nil {
			return nil, err
		}
	}

	relPaths := make([]string, 0, len(expectedFiles))
	for rel := range expectedFiles {
		relPaths = append(relPaths, rel)
	}
	slices.Sort(relPaths)

	// Verify SHA-256, non-sidecar status, non-WAL SQLite header, and immutable read-only openability for every file.
	for _, rel := range relPaths {
		exp := expectedFiles[rel]
		absPath, err := SafeBundleRelPath(absBundle, rel)
		if err != nil {
			return nil, err
		}
		st, err := os.Stat(absPath)
		if err != nil {
			return nil, fmt.Errorf("stat %s: %w", rel, err)
		}
		if !st.Mode().IsRegular() {
			return nil, fmt.Errorf("%s is not a regular file", rel)
		}
		sum, size, err := ComputeFileSHA256(absPath)
		if err != nil {
			return nil, fmt.Errorf("hash %s: %w", rel, err)
		}
		if sum != exp.sha256 {
			return nil, fmt.Errorf("SHA-256 mismatch for %s: got %s, manifest expects %s", rel, sum, exp.sha256)
		}
		if exp.sizeBytes > 0 && size != exp.sizeBytes {
			return nil, fmt.Errorf("size mismatch for %s: got %d bytes, manifest expects %d", rel, size, exp.sizeBytes)
		}
		if err := verifySQLiteImmutableFile(ctx, absPath); err != nil {
			return nil, fmt.Errorf("immutable SQLite check failed for %s: %w", rel, err)
		}
	}

	// Validate required tables in all 5 support DBs using immutable read-only connections.
	for _, seed := range vprocore.DatabaseFamilySeeds {
		if err := verifySupportDatabaseSchema(ctx, seed.Name, supportAbsPaths[seed.Name], true); err != nil {
			return nil, err
		}
	}

	// If manifest claims redacted=true, load Red/Blue conservation status metadata fail-closed.
	var sensitiveSpecies map[string]struct{}
	if manifest.Redacted {
		sensitiveSpecies, err = RequireSensitiveSpecies(ctx, supportAbsPaths["VLists"], true)
		if err != nil {
			return nil, fmt.Errorf("verify redacted snapshot conservation metadata: %w", err)
		}
	}

	verifiedDatasets := make([]string, 0, len(manifest.Datasets))
	totalObservedRedacted := 0

	for _, ds := range manifest.Datasets {
		projectAbsPath, err := SafeBundleRelPath(absBundle, ds.File)
		if err != nil {
			return nil, fmt.Errorf("dataset %s: %w", ds.ID, err)
		}

		// Full VP08 schema integrity + read-only immutable attachment test.
		if err := verifyVP08ProjectSchemaImmutable(ctx, ds.Project, projectAbsPath, supportAbsPaths); err != nil {
			return nil, fmt.Errorf("dataset %s (%s): %w", ds.ID, ds.Project, err)
		}

		projDB, err := openSQLiteReadOnly(ctx, projectAbsPath, true)
		if err != nil {
			return nil, fmt.Errorf("dataset %s: open immutable project DB: %w", ds.ID, err)
		}

		// Verify plotCount matches <Project>_Env.
		var actualPlots int
		envTbl := vprocore.QuoteHeaderIdentifier(ds.Project + "_Env")
		if err := projDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+envTbl).Scan(&actualPlots); err != nil {
			_ = projDB.Close()
			return nil, fmt.Errorf("dataset %s: count %s_Env: %w", ds.ID, ds.Project, err)
		}
		if actualPlots != ds.PlotCount {
			_ = projDB.Close()
			return nil, fmt.Errorf("dataset %s: plotCount mismatch: DB has %d plots, manifest records %d", ds.ID, actualPlots, ds.PlotCount)
		}

		// Verify <Project>_Audit has exactly 0 rows.
		var auditRows int
		auditTbl := vprocore.QuoteHeaderIdentifier(ds.Project + "_Audit")
		if err := projDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+auditTbl).Scan(&auditRows); err != nil {
			_ = projDB.Close()
			return nil, fmt.Errorf("dataset %s: count %s_Audit: %w", ds.ID, ds.Project, err)
		}
		if auditRows != 0 {
			_ = projDB.Close()
			return nil, fmt.Errorf("dataset %s: %s_Audit contains %d rows (must be 0 for read-only web snapshot)", ds.ID, ds.Project, auditRows)
		}

		// Verify zero unredacted sensitive coordinates remain when redacted=true.
		if manifest.Redacted {
			observedRedacted, err := VerifyProjectRedaction(ctx, projDB, ds.Project, sensitiveSpecies)
			if err != nil {
				_ = projDB.Close()
				return nil, fmt.Errorf("dataset %s: %w", ds.ID, err)
			}
			if observedRedacted != ds.RedactedPlotCount {
				_ = projDB.Close()
				return nil, fmt.Errorf("dataset %s: redactedPlotCount mismatch: DB has %d sensitive plots, manifest records %d",
					ds.ID, observedRedacted, ds.RedactedPlotCount)
			}
			totalObservedRedacted += observedRedacted
		}
		_ = projDB.Close()

		// Verify all declared SUs are compatible in their referenced files.
		for _, su := range ds.SUs {
			suAbs, err := SafeBundleRelPath(absBundle, su.File)
			if err != nil {
				return nil, fmt.Errorf("dataset %s SU %s: %w", ds.ID, su.Name, err)
			}
			if err := verifyCompatibleSU(ctx, suAbs, su.Name, true); err != nil {
				return nil, fmt.Errorf("dataset %s SU %s: %w", ds.ID, su.Name, err)
			}
		}

		// Verify all declared Hierarchies are compatible in their referenced files.
		for _, h := range ds.Hierarchies {
			hAbs, err := SafeBundleRelPath(absBundle, h.File)
			if err != nil {
				return nil, fmt.Errorf("dataset %s hierarchy %s: %w", ds.ID, h.Name, err)
			}
			if err := verifyCompatibleHierarchy(ctx, hAbs, h.Name, true); err != nil {
				return nil, fmt.Errorf("dataset %s hierarchy %s: %w", ds.ID, h.Name, err)
			}
		}

		verifiedDatasets = append(verifiedDatasets, ds.ID)
	}

	if manifest.Redacted && totalObservedRedacted != manifest.RedactedPlotCount {
		return nil, fmt.Errorf("manifest redactedPlotCount (%d) does not match observed total (%d)",
			manifest.RedactedPlotCount, totalObservedRedacted)
	}

	return &VerifyResult{
		SnapshotID:        manifest.SnapshotID,
		DatasetCount:      len(manifest.Datasets),
		SupportFileCount:  len(manifest.SupportFiles),
		Redacted:          manifest.Redacted,
		RedactedPlotCount: manifest.RedactedPlotCount,
		VerifiedFiles:     relPaths,
		VerifiedDatasets:  verifiedDatasets,
	}, nil
}

func verifySupportDatabaseSchema(ctx context.Context, role, dbPath string, immutable bool) error {
	reqTables, ok := requiredSupportTables[role]
	if !ok {
		return fmt.Errorf("unknown VP08 support database role %q", role)
	}
	db, err := openSQLiteReadOnly(ctx, dbPath, immutable)
	if err != nil {
		return fmt.Errorf("open support database %s: %w", role, err)
	}
	defer db.Close()

	for _, tbl := range reqTables {
		var exists bool
		if err := db.QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name=?)`, tbl,
		).Scan(&exists); err != nil {
			return fmt.Errorf("check %s.%s: %w", role, tbl, err)
		}
		if !exists {
			return fmt.Errorf("support database %s is missing required VP08 table %s", role, tbl)
		}
	}
	if role == "VLists" {
		cols, err := tableColumns(ctx, db, "USysAllSpecs")
		if err != nil {
			return fmt.Errorf("inspect VLists.USysAllSpecs: %w", err)
		}
		for _, req := range []string{"EnglishName", "CombinedEnglishName"} {
			if !cols[req] {
				return fmt.Errorf("VLists.USysAllSpecs is missing required column %s", req)
			}
		}
	}
	return nil
}

func verifySQLiteImmutableFile(ctx context.Context, dbPath string) error {
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if _, err := os.Stat(dbPath + suffix); err == nil {
			return fmt.Errorf("sidecar file %s still exists next to %s", suffix, filepath.Base(dbPath))
		}
	}

	f, err := os.Open(dbPath)
	if err != nil {
		return err
	}
	var hdr [100]byte
	_, readErr := io.ReadFull(f, hdr[:])
	_ = f.Close()
	if readErr != nil {
		return fmt.Errorf("read SQLite header: %w", readErr)
	}
	if !bytes.Equal(hdr[:16], sqliteHeaderMagic) {
		return errors.New("file does not have a valid SQLite 3 header")
	}
	// Bytes 18 and 19 are file format write/read versions: 1/1 = legacy rollback journal, 2/2 = WAL.
	if hdr[18] != 1 || hdr[19] != 1 {
		return fmt.Errorf("SQLite header journal format version is (%d,%d); expected (1,1) DELETE rollback mode rather than WAL", hdr[18], hdr[19])
	}

	db, err := openSQLiteReadOnly(ctx, dbPath, true)
	if err != nil {
		return fmt.Errorf("open with mode=ro&immutable=1: %w", err)
	}
	defer db.Close()

	var masterCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master`).Scan(&masterCount); err != nil {
		return fmt.Errorf("query sqlite_master under immutable=1: %w", err)
	}
	var qc string
	if err := db.QueryRowContext(ctx, `PRAGMA quick_check`).Scan(&qc); err != nil {
		return fmt.Errorf("PRAGMA quick_check under immutable=1: %w", err)
	}
	if !strings.EqualFold(strings.TrimSpace(qc), "ok") {
		return fmt.Errorf("PRAGMA quick_check returned %q", qc)
	}
	return nil
}

func verifyVP08ProjectSchemaImmutable(ctx context.Context, project, projectPath string, supportPaths map[string]string) error {
	if !vprocore.ProjectNamePattern.MatchString(project) {
		return fmt.Errorf("invalid VP08 project name %q", project)
	}
	memDB, err := sqlutil.OpenMemorySQLite()
	if err != nil {
		return err
	}
	defer memDB.Close()

	conn, err := memDB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	attachImmutable := func(alias, path string) error {
		uri := sqlutil.SqliteFileURI(path, "ro") + "&immutable=1"
		_, err := conn.ExecContext(ctx, `ATTACH DATABASE ? AS `+vprocore.QuoteHeaderIdentifier(alias), uri)
		return err
	}

	for _, seed := range vprocore.DatabaseFamilySeeds {
		if err := attachImmutable(seed.Name, supportPaths[seed.Name]); err != nil {
			return fmt.Errorf("attach immutable %s: %w", seed.Name, err)
		}
	}
	if err := attachImmutable("project", projectPath); err != nil {
		return fmt.Errorf("attach immutable project: %w", err)
	}

	// Verify all 8 core VP08 tables exist as physical tables.
	for _, suffix := range vprocore.CoreTables {
		tbl := project + "_" + suffix
		var exists bool
		if err := conn.QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM "project".sqlite_master WHERE type='table' AND name=?)`, tbl,
		).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("project %s is missing required VP08 table %s", project, tbl)
		}
	}

	// Verify _table_metadata has one unambiguous 'VP08' description for <Project>_Env.
	var hasMeta bool
	if err := conn.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM "project".sqlite_master WHERE type='table' AND name='_table_metadata')`,
	).Scan(&hasMeta); err != nil {
		return err
	}
	if !hasMeta {
		return fmt.Errorf("project %s is missing _table_metadata table", project)
	}
	metaRows, err := conn.QueryContext(ctx,
		`SELECT description FROM "project"._table_metadata WHERE table_name = ?`, project+"_Env",
	)
	if err != nil {
		return err
	}
	var versions []string
	for metaRows.Next() {
		var desc sql.NullString
		if err := metaRows.Scan(&desc); err != nil {
			_ = metaRows.Close()
			return err
		}
		if desc.Valid {
			versions = append(versions, desc.String)
		} else {
			versions = append(versions, "")
		}
	}
	if err := errors.Join(metaRows.Err(), metaRows.Close()); err != nil {
		return err
	}
	if len(versions) != 1 || versions[0] != "VP08" {
		return fmt.Errorf("project %s requires one unambiguous VP08 Env description; found %v", project, versions)
	}

	// Verify all required VP08 columns matching vprocore.SqliteContext.validateProject + Veg views.
	required := map[string][]string{
		"Admin":    {"Plot"},
		"Audit":    {"Project", "User", "PlotNumber", "Table", "EditField", "EditWhen", "BeforeEdit", "AfterEdit", "Restore", "Flag", "ID"},
		"Humus":    {"ID", "PlotNumber"},
		"Mineral":  {"ID", "PlotNumber"},
		"Other":    {"ID", "PlotNumber"},
		"Metadata": {"ID", "ProjectID"},
		"Veg":      requiredVegColumns,
	}
	for _, field := range vprocore.HeaderFields {
		if field.Table != "" && field.Column != "" {
			required[field.Table] = append(required[field.Table], field.Column)
		}
	}

	for suffix, reqCols := range required {
		tbl := project + "_" + suffix
		rows, err := conn.QueryContext(ctx, `PRAGMA "project".table_info(`+vprocore.QuoteHeaderIdentifier(tbl)+`)`)
		if err != nil {
			return err
		}
		present := map[string]bool{}
		for rows.Next() {
			var cid, notNull, pk int
			var name, colType string
			var dflt sql.NullString
			if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
				_ = rows.Close()
				return err
			}
			present[name] = true
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return err
		}
		for _, col := range reqCols {
			if !present[col] {
				return fmt.Errorf("project.%s is missing required VP08 column %s", tbl, col)
			}
		}
	}
	return nil
}
