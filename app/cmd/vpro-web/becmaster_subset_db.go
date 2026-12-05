package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/boostao/vpro/app/internal/interchange"
	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
)

// buildFilteredVP08SubsetDB produces a clean, self-contained, un-WAL'd VP08 SQLite .db
// (journal_mode=DELETE + VACUUM, zero -wal/-shm sidecars) containing only plotNumbers.
func buildFilteredVP08SubsetDB(
	ctx context.Context,
	lease *vprocore.ReadOnlyLease,
	srcImmutable bool,
	plotNumbers []string,
	destPath string,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(plotNumbers) == 0 {
		return errors.New("filtered VP08 subset requires at least one plot")
	}

	// Ensure empty regular file exists for sqlutil.OpenStagedSQLite (mode=rw).
	if err := os.WriteFile(destPath, nil, 0o600); err != nil {
		return fmt.Errorf("initialize subset database file: %w", err)
	}
	cleanupOnErr := true
	defer func() {
		if cleanupOnErr {
			_ = sqlutil.RemoveSQLiteWithSidecars(destPath)
		}
	}()

	db, err := sqlutil.OpenStagedSQLite(destPath, sqlutil.StagedSQLiteOptions{
		ForeignKeys:   false,
		BusyTimeoutMs: 5000,
	})
	if err != nil {
		return fmt.Errorf("open subset database: %w", err)
	}
	closed := false
	defer func() {
		if !closed {
			_ = db.Close()
		}
	}()

	srcURI := vprocore.SqliteReadOnlyFileURI(lease.Dataset.ProjectPath, srcImmutable)
	if _, err := db.ExecContext(ctx, `ATTACH DATABASE ? AS src`, srcURI); err != nil {
		return fmt.Errorf("attach source snapshot DB: %w", err)
	}
	attached := true
	defer func() {
		if attached && !closed {
			_, _ = db.ExecContext(context.Background(), `DETACH DATABASE src`)
		}
	}()

	if _, err := db.ExecContext(ctx, `CREATE TEMP TABLE _selected_plots (PlotNumber TEXT PRIMARY KEY)`); err != nil {
		return fmt.Errorf("create temp plot filter table: %w", err)
	}
	{
		insTx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		stmt, err := insTx.PrepareContext(ctx, `INSERT OR IGNORE INTO temp._selected_plots (PlotNumber) VALUES (?)`)
		if err != nil {
			_ = insTx.Rollback()
			return err
		}
		for i, p := range plotNumbers {
			if i&511 == 0 {
				if err := ctx.Err(); err != nil {
					_ = stmt.Close()
					_ = insTx.Rollback()
					return err
				}
			}
			if _, err := stmt.ExecContext(ctx, p); err != nil {
				_ = stmt.Close()
				_ = insTx.Rollback()
				return err
			}
		}
		if err := stmt.Close(); err != nil {
			_ = insTx.Rollback()
			return err
		}
		if err := insTx.Commit(); err != nil {
			return err
		}
	}

	project := lease.Dataset.Project
	type tableCopySpec struct {
		suffix   string
		mode     string // "plot" | "admin" | "metadata" | "schema_only"
		optional bool
	}
	specs := []tableCopySpec{
		{suffix: "Env", mode: "plot"},
		{suffix: "Admin", mode: "admin"},
		{suffix: "Veg", mode: "plot"},
		{suffix: "Humus", mode: "plot"},
		{suffix: "Mineral", mode: "plot"},
		{suffix: "Other", mode: "plot"},
		{suffix: "Metadata", mode: "metadata"},
		{suffix: "Audit", mode: "schema_only"},
		{suffix: "TreePlot", mode: "plot", optional: true},
		{suffix: "Trees", mode: "plot", optional: true},
	}

	// Discover table DDL and indexes in src.sqlite_master.
	tableDDL := make(map[string]string)
	tableIndexes := make(map[string][]string)
	{
		rows, err := db.QueryContext(ctx, `SELECT type, name, tbl_name, COALESCE(sql, '') FROM src.sqlite_master WHERE type IN ('table', 'index')`)
		if err != nil {
			return fmt.Errorf("read source sqlite_master: %w", err)
		}
		for rows.Next() {
			var objType, name, tblName, ddl string
			if err := rows.Scan(&objType, &name, &tblName, &ddl); err != nil {
				_ = rows.Close()
				return err
			}
			if ddl == "" {
				continue
			}
			if objType == "table" {
				tableDDL[name] = ddl
			} else if objType == "index" {
				tableIndexes[tblName] = append(tableIndexes[tblName], ddl)
			}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return fmt.Errorf("iterate source sqlite_master: %w", err)
		}
		if err := rows.Close(); err != nil {
			return err
		}
	}

	tx, err := sqlutil.BeginStagedTx(ctx, db)
	if err != nil {
		return err
	}

	copiedTables := make([]string, 0, len(specs))
	qEnv := vprocore.QuoteHeaderIdentifier(project + "_Env")

	for _, sp := range specs {
		if err := ctx.Err(); err != nil {
			_ = tx.Rollback()
			return err
		}
		tblName := project + "_" + sp.suffix
		ddl, exists := tableDDL[tblName]
		if !exists {
			if sp.optional {
				continue
			}
			_ = tx.Rollback()
			return fmt.Errorf("source project missing required VP08 table %s", tblName)
		}
		if _, err := tx.ExecContext(ctx, ddl); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("create subset table %s: %w", tblName, err)
		}

		qTbl := vprocore.QuoteHeaderIdentifier(tblName)
		switch sp.mode {
		case "plot":
			copySQL := fmt.Sprintf(
				`INSERT INTO main.%s SELECT t.* FROM src.%s AS t INNER JOIN temp._selected_plots AS sp ON t."PlotNumber" = sp.PlotNumber AND typeof(t."PlotNumber")='text' AND CAST(t."PlotNumber" AS BLOB)=CAST(sp.PlotNumber AS BLOB)`,
				qTbl, qTbl,
			)
			if _, err := tx.ExecContext(ctx, copySQL); err != nil {
				_ = tx.Rollback()
				return fmt.Errorf("copy subset rows for %s: %w", tblName, err)
			}
		case "admin":
			copySQL := fmt.Sprintf(
				`INSERT INTO main.%s SELECT t.* FROM src.%s AS t INNER JOIN temp._selected_plots AS sp ON t."Plot" = sp.PlotNumber AND typeof(t."Plot")='text' AND CAST(t."Plot" AS BLOB)=CAST(sp.PlotNumber AS BLOB)`,
				qTbl, qTbl,
			)
			if _, err := tx.ExecContext(ctx, copySQL); err != nil {
				_ = tx.Rollback()
				return fmt.Errorf("copy subset rows for %s: %w", tblName, err)
			}
		case "metadata":
			copySQL := fmt.Sprintf(
				`INSERT INTO main.%s SELECT t.* FROM src.%s AS t WHERE TRIM(COALESCE(CAST(t."ProjectID" AS TEXT), '')) IN (SELECT DISTINCT TRIM(CAST("ProjectID" AS TEXT)) FROM main.%s WHERE "ProjectID" IS NOT NULL AND TRIM(CAST("ProjectID" AS TEXT)) <> '')`,
				qTbl, qTbl, qEnv,
			)
			if _, err := tx.ExecContext(ctx, copySQL); err != nil {
				_ = tx.Rollback()
				return fmt.Errorf("copy subset metadata for %s: %w", tblName, err)
			}
		case "schema_only":
			// Intentionally leave _Audit empty in public read-only exports.
		}

		for _, idxDDL := range tableIndexes[tblName] {
			if _, err := tx.ExecContext(ctx, idxDDL); err != nil {
				_ = tx.Rollback()
				return fmt.Errorf("create index on subset table %s: %w", tblName, err)
			}
		}
		copiedTables = append(copiedTables, tblName)
	}

	// Preserve _table_metadata ('VP08' stamp) for all copied tables.
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS main._table_metadata (table_name TEXT PRIMARY KEY, description TEXT)`); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("create _table_metadata: %w", err)
	}
	if _, hasSrcMeta := tableDDL["_table_metadata"]; hasSrcMeta {
		for _, tblName := range copiedTables {
			var desc string
			err := tx.QueryRowContext(ctx, `SELECT COALESCE(description, 'VP08') FROM src._table_metadata WHERE table_name = ?`, tblName).Scan(&desc)
			if err != nil || strings.TrimSpace(desc) == "" {
				desc = "VP08"
			}
			if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO main._table_metadata (table_name, description) VALUES (?, ?)`, tblName, desc); err != nil {
				_ = tx.Rollback()
				return err
			}
		}
	} else {
		for _, tblName := range copiedTables {
			if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO main._table_metadata (table_name, description) VALUES (?, 'VP08')`, tblName); err != nil {
				_ = tx.Rollback()
				return err
			}
		}
	}

	if err := sqlutil.CommitStagedTx(ctx, tx); err != nil {
		return err
	}

	if _, err := db.ExecContext(ctx, `DROP TABLE IF EXISTS temp._selected_plots`); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, `DETACH DATABASE src`); err != nil {
		return fmt.Errorf("detach source DB: %w", err)
	}
	attached = false

	// Enforce clean single-file journal_mode=DELETE + VACUUM for VPro64 ODBC compatibility.
	if _, err := db.ExecContext(ctx, `PRAGMA journal_mode = DELETE`); err != nil {
		return fmt.Errorf("set journal_mode=DELETE: %w", err)
	}
	if _, err := db.ExecContext(ctx, `VACUUM`); err != nil {
		return fmt.Errorf("vacuum subset database: %w", err)
	}
	if err := db.Close(); err != nil {
		return err
	}
	closed = true

	// Ensure no residual sidecars exist.
	_ = os.Remove(destPath + "-wal")
	_ = os.Remove(destPath + "-shm")
	cleanupOnErr = false
	return nil
}

func (s *WebServer) exportSubsetViaInterchange(
	ctx context.Context,
	lease *vprocore.ReadOnlyLease,
	snap *LoadedSnapshot,
	plotNumbers []string,
	format string,
	req becmasterDownloadHTTPRequest,
	dirPath string,
	destPath string,
) (string, error) {
	// Stage temporary filtered VP08 .db in a dedicated scratch directory inside dirPath,
	// open a single-slot ReadOnlyContextPool over it + the active snapshot's support DBs,
	// and delegate directly to the canonical interchange exporter.
	scratchDir, err := os.MkdirTemp(dirPath, "subset-db-*")
	if err != nil {
		return "", fmt.Errorf("create subset scratch dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(scratchDir) }()

	subsetDBPath := filepath.Join(scratchDir, lease.Dataset.Project+".db")
	if err := buildFilteredVP08SubsetDB(ctx, lease, snap.Catalog.Immutable, plotNumbers, subsetDBPath); err != nil {
		return "", err
	}

	subsetCatalog := vprocore.SnapshotCatalog{
		Generation:   "subset-" + strconv.FormatInt(time.Now().UnixNano(), 36),
		SnapshotID:   snap.Manifest.SnapshotID,
		PublishedAt:  snap.Manifest.PublishedAt,
		Redacted:     snap.Catalog.Redacted,
		RootDir:      scratchDir,
		SupportPaths: snap.Catalog.SupportPaths,
		Immutable:    false,
		Datasets: []vprocore.SnapshotDataset{
			{
				ID:               lease.Dataset.ID,
				Label:            lease.Dataset.Label,
				Project:          lease.Dataset.Project,
				ProjectPath:      subsetDBPath,
				DefaultSU:        "None",
				DefaultHierarchy: "None",
				PlotCount:        len(plotNumbers),
			},
		},
	}

	subPool, err := vprocore.NewReadOnlyContextPool(subsetCatalog, vprocore.ReadOnlyPoolOptions{
		SlotsPerKey: 1,
		MaxPools:    1,
		SiteCodes:   s.refs.siteCodes,
		ParentCodes: s.refs.parentCodes,
	})
	if err != nil {
		return "", fmt.Errorf("init subset context pool: %w", err)
	}
	defer func() { _ = subPool.Close() }()

	subPrefs, err := vprocore.NewInMemoryDesktopConfig(nil)
	if err != nil {
		return "", err
	}
	subLease, err := subPool.Acquire(ctx, vprocore.SelectionKey{
		DatasetID: lease.Dataset.ID,
		SU:        "None",
		Hierarchy: "None",
	}, subPrefs)
	if err != nil {
		return "", fmt.Errorf("acquire subset context: %w", err)
	}
	defer subLease.Release()

	switch format {
	case "gpkg":
		crs := strings.TrimSpace(req.CRS)
		if crs == "" {
			crs = interchange.CRSEPSG3005
		}
		incAttr := true
		if req.IncludeAttributeTables != nil {
			incAttr = *req.IncludeAttributeTables
		}
		outcome, err := interchange.ExportGeoPackage(subLease.Context, ctx, subLease.ContextID, interchange.GeoPackageExportRequest{
			DestinationPath:        destPath,
			CRS:                    crs,
			IncludeAttributeTables: incAttr,
			IncludeUnlocatedPlots:  true,
		})
		if err != nil {
			return "", err
		}
		return outcome.Path, nil

	case "rds":
		outcome, err := interchange.ExportProjectRDS(subLease.Context, ctx, subLease.ContextID, interchange.RDSExportRequest{
			DestinationPath: destPath,
		})
		if err != nil {
			return "", err
		}
		return outcome.Path, nil

	case "turboveg":
		tvFmt := strings.ToLower(strings.TrimSpace(req.TurboVegFormat))
		if tvFmt == "" {
			tvFmt = interchange.TurboVegFormatXML
		}
		outcome, err := interchange.ExportTurboVeg(subLease.Context, ctx, subLease.ContextID, interchange.TurboVegExportRequest{
			Format:          tvFmt,
			DestinationPath: destPath,
		})
		if err != nil {
			return "", err
		}
		return outcome.Path, nil

	default:
		return "", fmt.Errorf("unsupported interchange subset format %q", format)
	}
}
