package vprocore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/mattn/go-sqlite3"
)

func cloneBoolMap(src map[string]bool) map[string]bool {
	if src == nil {
		return nil
	}
	dst := make(map[string]bool, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

// InvalidateSchemaCache clears cached header and child table capability maps on this context.
func (c *SqliteContext) InvalidateSchemaCache() {
	if c == nil {
		return
	}
	c.capsMu.Lock()
	c.headerCaps = nil
	c.childCaps = nil
	c.capsMu.Unlock()
}

// OnClose registers a callback invoked once when this SqliteContext closes (or immediately if already closed).
func (c *SqliteContext) OnClose(fn func()) {
	if c == nil || fn == nil {
		return
	}
	c.capsMu.Lock()
	if c.capsClosed {
		c.capsMu.Unlock()
		fn()
		return
	}
	c.closeHooks = append(c.closeHooks, fn)
	c.capsMu.Unlock()
}

// CachedHeaderCapabilities returns a defensive clone of the cached header capabilities for the
// active project on this context, falling back to PRAGMA table_info when uncached or on mismatch.
func (c *SqliteContext) CachedHeaderCapabilities(db sqlutil.HeaderDB, project string) (map[string]bool, error) {
	if c == nil || project != c.Selection.Project {
		return HeaderCapabilities(db, project)
	}
	c.capsMu.RLock()
	if !c.capsClosed && c.headerCaps != nil {
		cloned := cloneBoolMap(c.headerCaps)
		c.capsMu.RUnlock()
		return cloned, nil
	}
	c.capsMu.RUnlock()

	caps, err := HeaderCapabilities(db, project)
	if err != nil {
		return nil, err
	}
	c.capsMu.Lock()
	if !c.capsClosed && c.headerCaps == nil {
		c.headerCaps = cloneBoolMap(caps)
	}
	c.capsMu.Unlock()
	return cloneBoolMap(caps), nil
}

// CachedChildCapabilities returns a defensive clone of the cached child column capabilities for
// the active project and kind, falling back to PRAGMA table_info when uncached or on mismatch.
func (c *SqliteContext) CachedChildCapabilities(db sqlutil.HeaderDB, project, kind string) (map[string]bool, error) {
	if c == nil || project != c.Selection.Project {
		return ChildCapabilities(db, project, kind)
	}
	c.capsMu.RLock()
	if !c.capsClosed && c.childCaps != nil {
		if existing, ok := c.childCaps[kind]; ok {
			cloned := cloneBoolMap(existing)
			c.capsMu.RUnlock()
			return cloned, nil
		}
	}
	c.capsMu.RUnlock()

	caps, err := ChildCapabilities(db, project, kind)
	if err != nil {
		return nil, err
	}
	c.capsMu.Lock()
	if !c.capsClosed {
		if c.childCaps == nil {
			c.childCaps = make(map[string]map[string]bool, 4)
		}
		if _, exists := c.childCaps[kind]; !exists {
			c.childCaps[kind] = cloneBoolMap(caps)
		}
	}
	c.capsMu.Unlock()
	return cloneBoolMap(caps), nil
}

func (c *SqliteContext) createView(ctx context.Context, name, query string) (resultErr error) {
	if _, err := c.conn.ExecContext(ctx, "CREATE TEMP VIEW "+QuoteHeaderIdentifier(name)+" AS "+query); err != nil {
		return fmt.Errorf("create temporary %s: %w", name, err)
	}
	rows, err := c.conn.QueryContext(ctx, "SELECT * FROM "+QuoteHeaderIdentifier(name)+" LIMIT 0")
	if err != nil {
		return fmt.Errorf("validate temporary %s: %w", name, err)
	}
	defer func() { resultErr = errors.Join(resultErr, rows.Close()) }()
	return rows.Err()
}

// ExactTextPlotPredicate returns an index-friendly SQLite predicate enforcing
// exact UTF-8 byte equality and 'text' storage class for PlotNumber / Plot keys.
// Callers must bind the plot string twice (once for `col = ?` and once for `CAST(? AS BLOB)`).
func ExactTextPlotPredicate(col string) string {
	return "(" + col + " = ? AND typeof(" + col + ") = 'text' AND CAST(" + col + " AS BLOB) = CAST(? AS BLOB))"
}

// ExactTextPlotJoin returns an index-friendly SQLite join predicate enforcing
// exact UTF-8 byte equality and 'text' storage class across left and right keys.
func ExactTextPlotJoin(left, right string) string {
	return "(" + left + " = " + right + " AND typeof(" + left + ") = 'text' AND typeof(" + right + ") = 'text' AND CAST(" + left + " AS BLOB) = CAST(" + right + " AS BLOB))"
}

func (c *SqliteContext) createViews(ctx context.Context) error {
	relation := func(alias, table string) string {
		return QuoteHeaderIdentifier(alias) + "." + QuoteHeaderIdentifier(table)
	}
	project := func(suffix string) string { return relation("project", c.Selection.Project+"_"+suffix) }
	env := "SELECT DISTINCT env.*, admin.* FROM " + project("Env") + " AS env INNER JOIN " + project("Admin") + " AS admin ON " + ExactTextPlotJoin("env.PlotNumber", "admin.Plot")
	if err := c.createView(ctx, "Filtered_Env", env); err != nil {
		return err
	}
	if c.Selection.SU != "None" {
		env += " WHERE EXISTS(SELECT 1 FROM " + relation("su", c.Selection.SU+"_SU") + " AS su WHERE " + ExactTextPlotJoin("su.PlotNumber", "env.PlotNumber") + ")"
	}
	if err := c.createView(ctx, "USysEnv", env); err != nil {
		return err
	}
	for _, entry := range []struct{ view, suffix string }{
		{"USysVeg", "Veg"}, {"USysHumus", "Humus"}, {"USysMineral", "Mineral"},
		{"USysAuditTrail", "Audit"}, {"USysOther", "Other"}, {"USysMetadata", "Metadata"},
	} {
		if err := c.createView(ctx, entry.view, "SELECT DISTINCT * FROM "+project(entry.suffix)); err != nil {
			return err
		}
	}
	if err := c.ensureOptionalMensurationViewsLocked(ctx); err != nil {
		return err
	}
	for _, entry := range []struct {
		view            string
		fields, filters []string
	}{
		{"USysVegA", []string{"Cover1", "Cover2", "Cover3", "TotalA", "HeightA", "Cover4", "Cover5", "Cover5a", "Cover5b", "Cover5c", "TotalB", "HeightB", "Collected"},
			[]string{"Cover1", "Cover2", "Cover3", "TotalA", "Cover4", "Cover5", "TotalB", "Cover5a", "Cover5b", "Cover5c"}},
		{"USysVegB", []string{"Cover4", "Cover5", "Cover5a", "Cover5b", "Cover5c", "TotalB", "Collected"},
			[]string{"Cover4", "Cover5", "TotalB", "Cover5a", "Cover5b", "Cover5c"}},
		{"USysVegC", []string{"Cover6", "Height6", "Collected"}, []string{"Cover6"}},
		{"USysVegD", []string{"Cover7", "Cover8", "Cover9", "Collected"}, []string{"Cover7", "Cover8", "Cover9"}},
	} {
		fields := append([]string{"ID", "PlotNumber", "Species"}, entry.fields...)
		if err := c.RequireColumns(ctx, "project", c.Selection.Project+"_Veg", append(fields, entry.filters...)); err != nil {
			return err
		}
		for i, field := range fields {
			fields[i] = QuoteHeaderIdentifier(field)
		}
		filters := make([]string, len(entry.filters))
		for i, field := range entry.filters {
			filters[i] = QuoteHeaderIdentifier(field) + " IS NOT NULL"
		}
		if err := c.createView(ctx, entry.view, "SELECT DISTINCT "+strings.Join(fields, ",")+" FROM "+project("Veg")+" WHERE "+strings.Join(filters, " OR ")); err != nil {
			return err
		}
	}
	for _, seed := range DatabaseFamilySeeds {
		if seed.Name == "VPro64" {
			continue
		}
		for _, table := range seed.tables {
			view := table
			if table == "MasterSiteUnitList" {
				view = "USysMasterSiteUnitList"
			} else if table == "UserSiteUnitList" {
				view = "USysUserSiteUnitList"
			}
			if err := c.createView(ctx, view, "SELECT * FROM "+relation(seed.Name, table)); err != nil {
				return err
			}
		}
	}
	if err := c.RequireColumns(ctx, "VLists", "USysAllSpecs", []string{"EnglishName", "CombinedEnglishName"}); err != nil {
		return err
	}
	for _, name := range []string{"MasterSiteUnitList", "MasterUnitList_Hierarchy"} {
		if err := c.createView(ctx, name, "SELECT * FROM USysMasterSiteUnitList UNION SELECT * FROM USysUserSiteUnitList"); err != nil {
			return err
		}
	}
	if c.Selection.SU != "None" {
		if err := c.createView(ctx, "USysSU", "SELECT * FROM "+relation("su", c.Selection.SU+"_SU")); err != nil {
			return err
		}
	}
	if c.Selection.Hierarchy != "None" {
		if err := c.createView(ctx, "USysHierarchy", "SELECT * FROM "+relation("hierarchy", c.Selection.Hierarchy+"_Hierarchy")); err != nil {
			return err
		}
	}
	return nil
}

func isReadOnlyUserLogErr(err error) bool {
	if err == nil {
		return false
	}
	var sqliteErr sqlite3.Error
	if errors.As(err, &sqliteErr) {
		switch sqliteErr.Code {
		case sqlite3.ErrReadonly, sqlite3.ErrPerm, sqlite3.ErrCantOpen:
			return true
		}
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "readonly") || strings.Contains(lower, "permission denied")
}

func openWritableVPro64LogDB(ctx context.Context, path string) (*sql.DB, error) {
	if path == "" {
		return nil, nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, nil
	}
	if info.Mode().Perm()&0222 == 0 {
		return nil, nil
	}
	db, err := sqlutil.OpenImmediateLockSQLite(path)
	if err != nil {
		if isReadOnlyUserLogErr(err) {
			return nil, nil
		}
		return nil, err
	}
	var tableExists bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='USysUserLog' COLLATE BINARY)`).Scan(&tableExists); err != nil || !tableExists {
		_ = db.Close()
		return nil, nil
	}
	cols := map[string]bool{}
	rows, err := db.QueryContext(ctx, `PRAGMA table_info("USysUserLog")`)
	if err != nil {
		_ = db.Close()
		return nil, nil
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notNull, pk int
		var name, colType string
		var dflt sql.NullString
		if scanErr := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); scanErr == nil {
			cols[name] = true
		}
	}
	if err := rows.Err(); err != nil {
		_ = db.Close()
		return nil, err
	}
	for _, req := range []string{"User", "InTime", "OutTime", "LocalMachine"} {
		if !cols[req] {
			_ = db.Close()
			return nil, nil
		}
	}
	return db, nil
}

// StartUserLogSession appends an InTime entry to VPro64.USysUserLog for the active session,
// cleanly skipping writes when VPro64.db is read-only or lacks the USysUserLog table.
func (c *SqliteContext) StartUserLogSession(ctx context.Context, user string) error {
	if c == nil || c.ReadOnly {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.startUserLogSessionLocked(ctx, user)
}

func (c *SqliteContext) startUserLogSessionLocked(ctx context.Context, user string) error {
	if c.ReadOnly || c.userLogRowID > 0 {
		return nil
	}
	vpro64Path := c.Attachments["VPro64"]
	db, err := openWritableVPro64LogDB(ctx, vpro64Path)
	if err != nil || db == nil {
		return err
	}
	defer db.Close()

	actor := strings.TrimSpace(user)
	if actor == "" {
		actor = "Admin"
	}
	actor = sqlutil.TruncateUTF16(actor, 50)
	host, _ := os.Hostname()
	host = sqlutil.TruncateUTF16(strings.TrimSpace(host), 50)
	now := time.Now().Format("2006-01-02 15:04:05")

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		if isReadOnlyUserLogErr(err) {
			return nil
		}
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`INSERT INTO "USysUserLog" ("User","InTime","OutTime","LocalMachine") VALUES (?,?,NULL,?)`,
		actor, now, host)
	if err != nil {
		if isReadOnlyUserLogErr(err) {
			return nil
		}
		return err
	}
	rowID, err := res.LastInsertId()
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		if isReadOnlyUserLogErr(err) {
			return nil
		}
		return err
	}
	c.userLogPath = vpro64Path
	c.userLogRowID = rowID
	c.userLogUser = actor
	return nil
}

// EndUserLogSession closes the tracked USysUserLog row by recording OutTime on close.
func (c *SqliteContext) EndUserLogSession() error {
	if c == nil || c.ReadOnly {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.endUserLogSessionLocked()
}

func (c *SqliteContext) endUserLogSessionLocked() error {
	if c.ReadOnly || c.userLogRowID == 0 || c.userLogPath == "" {
		return nil
	}
	rowID := c.userLogRowID
	vpro64Path := c.userLogPath
	c.userLogRowID = 0
	c.userLogPath = ""
	c.userLogUser = ""

	ctx := context.Background()
	db, err := openWritableVPro64LogDB(ctx, vpro64Path)
	if err != nil || db == nil {
		return err
	}
	defer db.Close()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		if isReadOnlyUserLogErr(err) {
			return nil
		}
		return err
	}
	defer tx.Rollback()
	now := time.Now().Format("2006-01-02 15:04:05")
	if _, err := tx.ExecContext(ctx,
		`UPDATE "USysUserLog" SET "OutTime" = ? WHERE rowid = ? AND "OutTime" IS NULL`,
		now, rowID); err != nil {
		if isReadOnlyUserLogErr(err) {
			return nil
		}
		return err
	}
	if err := tx.Commit(); err != nil {
		if isReadOnlyUserLogErr(err) {
			return nil
		}
		return err
	}
	return nil
}

// RotateUserLogSession closes any active session row only if user actually changed and opens a new one.
func (c *SqliteContext) RotateUserLogSession(ctx context.Context, user string) {
	if c == nil || c.ReadOnly {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ReadOnly || c.userLogRowID == 0 {
		return
	}
	trimmed := sqlutil.TruncateUTF16(strings.TrimSpace(user), 50)
	if trimmed == "" || trimmed == c.userLogUser {
		return
	}
	_ = c.endUserLogSessionLocked()
	_ = c.startUserLogSessionLocked(ctx, user)
}

// TransferUserLogSession moves active USysUserLog session tracking from old context to target on context switch.
func (c *SqliteContext) TransferUserLogSession(target *SqliteContext) {
	if c == nil || target == nil || c == target || c.ReadOnly || target.ReadOnly {
		return
	}
	c.mu.Lock()
	rowID, path, user := c.userLogRowID, c.userLogPath, c.userLogUser
	c.userLogRowID, c.userLogPath, c.userLogUser = 0, "", ""
	c.mu.Unlock()

	target.mu.Lock()
	target.userLogRowID, target.userLogPath, target.userLogUser = rowID, path, user
	target.mu.Unlock()
}
