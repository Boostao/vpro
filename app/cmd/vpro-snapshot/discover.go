package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/boostao/vpro/app/internal/vprocore"
)

func discoverSUsInDB(ctx context.Context, dbPath, relFile string, immutable bool) ([]SUEntry, error) {
	db, err := openSQLiteReadOnly(ctx, dbPath, immutable)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	rows, err := db.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table' AND name LIKE '%_SU'`)
	if err != nil {
		return nil, err
	}
	var names []string
	for rows.Next() {
		var tbl string
		if err := rows.Scan(&tbl); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if name, ok := strings.CutSuffix(tbl, "_SU"); ok && vprocore.ProjectNamePattern.MatchString(name) {
			names = append(names, name)
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	slices.Sort(names)

	var hasPolicy bool
	if err := db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = '_vpro_su_policy')`,
	).Scan(&hasPolicy); err != nil {
		return nil, err
	}

	sus := make([]SUEntry, 0, len(names))
	for _, name := range names {
		entry, ok, err := inspectSUEntry(ctx, db, name, relFile, hasPolicy)
		if err != nil {
			return nil, err
		}
		if ok {
			sus = append(sus, entry)
		}
	}
	return sus, nil
}

func inspectSUEntry(ctx context.Context, db *sql.DB, name, relFile string, hasPolicy bool) (SUEntry, bool, error) {
	kind := "ordinary"
	if hasPolicy {
		err := db.QueryRowContext(ctx, `SELECT kind FROM _vpro_su_policy WHERE table_name = ?`, name+"_SU").Scan(&kind)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return SUEntry{}, false, err
		}
		if errors.Is(err, sql.ErrNoRows) {
			kind = "ordinary"
		}
	}
	if kind != "ordinary" && kind != "working" {
		return SUEntry{}, false, nil
	}

	rows, err := db.QueryContext(ctx, `PRAGMA table_info(`+vprocore.QuoteHeaderIdentifier(name+"_SU")+`)`)
	if err != nil {
		return SUEntry{}, false, err
	}
	validText := map[string]bool{}
	for rows.Next() {
		var cid, notNull, pk int
		var colName, colType string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &colName, &colType, &notNull, &dflt, &pk); err != nil {
			_ = rows.Close()
			return SUEntry{}, false, err
		}
		upper := strings.ToUpper(colType)
		validText[colName] = strings.Contains(upper, "CHAR") || strings.Contains(upper, "CLOB") || strings.Contains(upper, "TEXT")
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return SUEntry{}, false, err
	}
	if !validText["PlotNumber"] || !validText["SiteUnit"] {
		return SUEntry{}, false, nil
	}
	return SUEntry{
		Name:       name,
		Kind:       kind,
		File:       relFile,
		Compatible: true,
	}, true, nil
}

func verifyCompatibleSU(ctx context.Context, dbPath, name string, immutable bool) error {
	db, err := openSQLiteReadOnly(ctx, dbPath, immutable)
	if err != nil {
		return err
	}
	defer db.Close()

	var exists bool
	if err := db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name=?)`, name+"_SU",
	).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("SU table %s_SU does not exist", name)
	}
	var hasPolicy bool
	if err := db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = '_vpro_su_policy')`,
	).Scan(&hasPolicy); err != nil {
		return err
	}
	_, ok, err := inspectSUEntry(ctx, db, name, "", hasPolicy)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("SU table %s_SU is not compatible or not authorized", name)
	}
	return nil
}

func discoverAllHierarchiesInDir(ctx context.Context, projectsDir string, immutable bool) ([]HierarchyEntry, error) {
	entries, err := os.ReadDir(projectsDir)
	if err != nil {
		return nil, err
	}
	var all []HierarchyEntry
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".db") {
			continue
		}
		found, err := discoverHierarchiesInDB(ctx, filepath.Join(projectsDir, entry.Name()), "projects/"+entry.Name(), immutable)
		if err != nil {
			return nil, err
		}
		all = append(all, found...)
	}
	slices.SortFunc(all, func(a, b HierarchyEntry) int {
		if c := strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return strings.Compare(a.File, b.File)
	})
	return all, nil
}

func discoverHierarchiesInDB(ctx context.Context, dbPath, relFile string, immutable bool) ([]HierarchyEntry, error) {
	db, err := openSQLiteReadOnly(ctx, dbPath, immutable)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	rows, err := db.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table' AND name LIKE '%_Hierarchy'`)
	if err != nil {
		return nil, err
	}
	var tables []string
	for rows.Next() {
		var tbl string
		if err := rows.Scan(&tbl); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if name, ok := strings.CutSuffix(tbl, "_Hierarchy"); ok && vprocore.ProjectNamePattern.MatchString(name) {
			tables = append(tables, tbl)
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}

	var hasMeta bool
	if err := db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = '_table_metadata')`,
	).Scan(&hasMeta); err != nil {
		return nil, err
	}

	out := make([]HierarchyEntry, 0, len(tables))
	for _, tbl := range tables {
		name, _ := strings.CutSuffix(tbl, "_Hierarchy")
		compat, err := isHierarchyTableCompatible(ctx, db, tbl)
		if err != nil {
			return nil, err
		}
		if !compat {
			continue
		}
		ver := "Unknown"
		if hasMeta {
			var desc sql.NullString
			err := db.QueryRowContext(ctx, `SELECT description FROM _table_metadata WHERE table_name = ?`, tbl).Scan(&desc)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, err
			}
			if desc.Valid && desc.String != "" {
				ver = desc.String
			}
		}
		out = append(out, HierarchyEntry{
			Name:       name,
			File:       relFile,
			Version:    ver,
			Compatible: true,
		})
	}
	return out, nil
}

func isHierarchyTableCompatible(ctx context.Context, db *sql.DB, table string) (bool, error) {
	rows, err := db.QueryContext(ctx, `PRAGMA table_info(`+vprocore.QuoteHeaderIdentifier(table)+`)`)
	if err != nil {
		return false, err
	}
	fields := map[string]string{}
	for rows.Next() {
		var cid, notNull, pk int
		var colName, colType string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &colName, &colType, &notNull, &dflt, &pk); err != nil {
			_ = rows.Close()
			return false, err
		}
		fields[colName] = strings.ToUpper(colType)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return false, err
	}
	return strings.Contains(fields["ID"], "INT") &&
		(strings.Contains(fields["Name"], "CHAR") || strings.Contains(fields["Name"], "CLOB") || strings.Contains(fields["Name"], "TEXT")) &&
		strings.Contains(fields["Parent"], "INT") &&
		strings.Contains(fields["Level"], "INT"), nil
}

func verifyCompatibleHierarchy(ctx context.Context, dbPath, name string, immutable bool) error {
	db, err := openSQLiteReadOnly(ctx, dbPath, immutable)
	if err != nil {
		return err
	}
	defer db.Close()

	tbl := name + "_Hierarchy"
	var exists bool
	if err := db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name=?)`, tbl,
	).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("hierarchy table %s does not exist", tbl)
	}
	compat, err := isHierarchyTableCompatible(ctx, db, tbl)
	if err != nil {
		return err
	}
	if !compat {
		return fmt.Errorf("hierarchy table %s requires integer ID/Parent/Level and text Name", tbl)
	}
	return nil
}

func countProjectPlots(ctx context.Context, dbPath, project string, immutable bool) (int, error) {
	db, err := openSQLiteReadOnly(ctx, dbPath, immutable)
	if err != nil {
		return 0, err
	}
	defer db.Close()

	var n int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+vprocore.QuoteHeaderIdentifier(project+"_Env")).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

func readVListsTableCounts(ctx context.Context, vlistsPath string, immutable bool) (map[string]int, error) {
	db, err := openSQLiteReadOnly(ctx, vlistsPath, immutable)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	targets := []string{"USysAllSpecs", "MasterSiteUnitList", "USysSiteSeriesNames", "USysZoneList", "USysTableOfLists", "USysSppAttributes"}
	counts := make(map[string]int, len(targets))
	for _, tbl := range targets {
		var exists bool
		if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name=?)`, tbl).Scan(&exists); err != nil {
			return nil, err
		}
		if !exists {
			continue
		}
		var n int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+vprocore.QuoteHeaderIdentifier(tbl)).Scan(&n); err != nil {
			return nil, err
		}
		counts[tbl] = n
	}
	return counts, nil
}
