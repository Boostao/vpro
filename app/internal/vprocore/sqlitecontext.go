package vprocore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/boostao/vpro/app/internal/sqlutil"
)

// ErrReadOnlyContext is returned when a mutation or read-write database open is attempted on a read-only SqliteContext.
var ErrReadOnlyContext = errors.New("database context is read-only; mutations are disabled")

type SqliteContext struct {
	mu             sync.Mutex `json:"-" yaml:"-"`
	db             *sql.DB
	conn           *sql.Conn                   `json:"-" yaml:"-"`
	ProjectReadDB  *sql.DB                     `json:"-" yaml:"-"`
	ProjectDB      *sql.DB                     `json:"-" yaml:"-"`
	Selection      DesktopSelection            `json:"-" yaml:"-"`
	ReadOnly       bool                        `json:"-" yaml:"-"`
	Immutable      bool                        `json:"-" yaml:"-"`
	Attachments    map[string]string           `json:"-" yaml:"-"`
	AttachmentInfo map[string]os.FileInfo      `json:"-" yaml:"-"`
	Descriptions   map[string][]map[string]any `json:"-" yaml:"-"`
	Profile        *PlotProfileSource          `json:"-" yaml:"-"`
	profileRole    string
	ProfileWrite   bool `json:"-" yaml:"-"`
	userLogPath    string
	userLogRowID   int64
	userLogUser    string

	capsMu     sync.RWMutex               `json:"-" yaml:"-"`
	capsClosed bool                       `json:"-" yaml:"-"`
	headerCaps map[string]bool            `json:"-" yaml:"-"`
	childCaps  map[string]map[string]bool `json:"-" yaml:"-"`
	closeHooks []func()                   `json:"-" yaml:"-"`
}

// BeginConnReadSnapshot starts a caller-owned read-only snapshot transaction on a pinned
// SQLite connection without binding transaction lifetime to ctx's asynchronous awaitDone watcher.
func BeginConnReadSnapshot(ctx context.Context, conn *sql.Conn) (*sql.Tx, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if conn == nil {
		return nil, errors.New("project context is closed")
	}
	tx, err := conn.BeginTx(context.WithoutCancel(ctx), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, errors.Join(err, tx.Rollback())
	}
	return tx, nil
}

// BeginReadSnapshot — database/sql discards a pinned SQLite connection when a transaction's context
// is cancelled. Keep cleanup caller-owned; every query still uses the request
// context, and callers must check it before committing the read snapshot.
func (c *SqliteContext) BeginReadSnapshot(ctx context.Context) (*sql.Tx, error) {
	if c == nil {
		return nil, errors.New("project context is closed")
	}
	return BeginConnReadSnapshot(ctx, c.conn)
}

// ProjectReadDatabase returns the pooled read-only project database handle (or the active WAL write pool).
func (c *SqliteContext) ProjectReadDatabase(ctx context.Context) (*sql.DB, error) {
	if c == nil {
		return nil, errors.New("project context is closed")
	}
	return c.projectReadDatabase(ctx)
}

func (c *SqliteContext) projectReadDatabase(ctx context.Context) (*sql.DB, error) {
	if err := sqlutil.AcquireMutexLease(ctx, &c.mu); err != nil {
		return nil, err
	}
	defer c.mu.Unlock()
	return c.projectReadDatabaseLocked(ctx)
}

func (c *SqliteContext) projectReadDatabaseLocked(ctx context.Context) (*sql.DB, error) {
	if c.conn == nil {
		return nil, errors.New("project context is closed")
	}
	if c.ProjectDB != nil {
		return c.ProjectDB, nil
	}
	if c.ProjectReadDB != nil {
		return c.ProjectReadDB, nil
	}
	var (
		db  *sql.DB
		err error
	)
	if c.ReadOnly || c.Immutable {
		dsn := SqliteReadOnlyFileURI(c.Selection.ProjectPath, c.Immutable) + "&_foreign_keys=on&_busy_timeout=5000&_query_only=on&_cache_size=-32768"
		db, err = sql.Open("sqlite3", dsn)
	} else {
		db, err = sqlutil.OpenReadOnlyBusySQLite(c.Selection.ProjectPath)
	}
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(4)
	if err := db.PingContext(ctx); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	sqlutil.ApplySQLitePerfPragmas(ctx, db)
	c.ProjectReadDB = db
	return db, nil
}

func (c *SqliteContext) ProjectDatabase(ctx context.Context) (*sql.DB, error) {
	if c == nil {
		return nil, errors.New("project context is closed")
	}
	if c.ReadOnly {
		return nil, ErrReadOnlyContext
	}
	if err := sqlutil.AcquireMutexLease(ctx, &c.mu); err != nil {
		return nil, err
	}
	defer c.mu.Unlock()
	return c.projectDatabaseLocked(ctx)
}

func (c *SqliteContext) projectDatabaseLocked(ctx context.Context) (*sql.DB, error) {
	if c.ReadOnly {
		return nil, ErrReadOnlyContext
	}
	if c.conn == nil {
		return nil, errors.New("project context is closed")
	}
	if err := c.checkEditLockLocked(); err != nil {
		return nil, err
	}
	if c.ProjectDB != nil {
		return c.ProjectDB, nil
	}
	db, err := sqlutil.OpenWALWriteSQLite(c.Selection.ProjectPath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(2)
	var journalMode string
	if err := db.QueryRowContext(ctx, "PRAGMA journal_mode = WAL;").Scan(&journalMode); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	if !strings.EqualFold(journalMode, "wal") {
		return nil, errors.Join(fmt.Errorf("expected SQLite WAL journal mode, got %q", journalMode), db.Close())
	}
	sqlutil.ApplySQLitePerfPragmas(ctx, db)
	_, _ = db.ExecContext(ctx, "PRAGMA synchronous = NORMAL;")
	c.ProjectDB = db
	return db, nil
}

func ExistingDatabasePath(path string) (string, error) {
	if path == "" || !filepath.IsAbs(path) {
		return "", fmt.Errorf("database path must be an explicit absolute path: %q", path)
	}
	absolute, err := filepath.EvalSymlinks(filepath.Clean(path))
	if err != nil {
		return "", fmt.Errorf("resolve database %q: %w", path, err)
	}
	info, err := os.Stat(absolute)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("database path is not a regular file: %s", path)
	}
	return absolute, nil
}

func NewSQLiteContext(ctx context.Context, selection DesktopSelection, support map[string]string, profile ...*PlotProfileSource) (*SqliteContext, error) {
	return newSQLiteContext(ctx, selection, support, profile, false, false)
}

func newSQLiteContext(ctx context.Context, selection DesktopSelection, support map[string]string, profile []*PlotProfileSource, readOnly, immutable bool) (_ *SqliteContext, resultErr error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if len(profile) > 1 {
		return nil, errors.New("one explicit plot-profile source may be selected")
	}
	for _, name := range []string{selection.Project, selection.SU, selection.Hierarchy} {
		if !ProjectNamePattern.MatchString(name) {
			return nil, fmt.Errorf("invalid context family name %q", name)
		}
	}
	db, err := sqlutil.OpenMemorySQLite()
	if err != nil {
		return nil, err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		db.Close()
		return nil, err
	}
	sqlutil.ApplySQLitePerfPragmas(ctx, conn)
	candidate := &SqliteContext{db: db, conn: conn, Selection: selection, ReadOnly: readOnly, Immutable: immutable,
		Attachments: map[string]string{}, AttachmentInfo: map[string]os.FileInfo{}, Descriptions: map[string][]map[string]any{}}
	defer func() {
		if resultErr != nil {
			resultErr = errors.Join(resultErr, candidate.Close())
		}
	}()
	for _, seed := range DatabaseFamilySeeds {
		path, present := support[seed.Name]
		if !present {
			return nil, fmt.Errorf("required support role %s is not configured", seed.Name)
		}
		if _, err := candidate.Attach(ctx, seed.Name, path); err != nil {
			return nil, err
		}
		for _, table := range seed.tables {
			if err := candidate.requireTable(ctx, seed.Name, table); err != nil {
				return nil, err
			}
		}
	}
	if len(support) != len(DatabaseFamilySeeds) {
		return nil, errors.New("unknown support database role")
	}
	projectPath, err := candidate.Attach(ctx, "project", selection.ProjectPath)
	if err != nil {
		return nil, err
	}
	candidate.Selection.ProjectPath = projectPath
	if err := candidate.validateProject(ctx); err != nil {
		return nil, err
	}
	openValidationRO := func(path string) (*sql.DB, error) {
		if readOnly || immutable {
			return OpenReadOnlySQLite(ctx, path, immutable)
		}
		return sqlutil.OpenReadOnly(path)
	}
	if selection.SU != "None" {
		path, err := candidate.Attach(ctx, "su", selection.SUPath)
		if err != nil {
			return nil, err
		}
		candidate.Selection.SUPath = path
		if err := candidate.requireTable(ctx, "su", selection.SU+"_SU"); err != nil {
			return nil, err
		}
		if err := candidate.RequireColumns(ctx, "su", selection.SU+"_SU", []string{"PlotNumber", "SiteUnit"}); err != nil {
			return nil, err
		}
		database, err := openValidationRO(path)
		if err != nil {
			return nil, err
		}
		err = errors.Join(workingUnitSUAuthorized(database, selection.SU), database.Close())
		if err != nil {
			return nil, err
		}
	} else if selection.SUPath != "" {
		return nil, errors.New("SUPath must be empty when no SU is selected")
	}
	if selection.Hierarchy != "None" {
		path, err := candidate.Attach(ctx, "hierarchy", selection.HierarchyPath)
		if err != nil {
			return nil, err
		}
		candidate.Selection.HierarchyPath = path
		if err := candidate.requireTable(ctx, "hierarchy", selection.Hierarchy+"_Hierarchy"); err != nil {
			return nil, err
		}
		if err := candidate.RequireColumns(ctx, "hierarchy", selection.Hierarchy+"_Hierarchy", []string{"ID", "Name", "Parent", "Level"}); err != nil {
			return nil, err
		}
		database, err := openValidationRO(path)
		if err != nil {
			return nil, err
		}
		valid, checkErr := hierarchyCompatible(database, selection.Hierarchy+"_Hierarchy")
		checkErr = errors.Join(checkErr, database.Close())
		if checkErr != nil {
			return nil, checkErr
		}
		if !valid {
			return nil, errors.New("hierarchy requires integer ID/Parent/Level and text Name")
		}
	} else if selection.HierarchyPath != "" {
		return nil, errors.New("HierarchyPath must be empty when no hierarchy is selected")
	}
	if err := candidate.createViews(ctx); err != nil {
		return nil, err
	}
	if len(profile) == 1 && profile[0] != nil {
		if err := candidate.attachProfile(ctx, profile[0]); err != nil {
			return nil, err
		}
	}
	return candidate, nil
}

func (c *SqliteContext) Attach(ctx context.Context, alias, path string) (string, error) {
	path, err := ExistingDatabasePath(path)
	if err != nil {
		return "", fmt.Errorf("attach %s: %w", alias, err)
	}
	if _, exists := c.Attachments[alias]; exists {
		return "", fmt.Errorf("attachment alias %q is already owned", alias)
	}
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("identify attachment %s: %w", alias, err)
	}
	info, statErr := file.Stat()
	if err := errors.Join(statErr, file.Close()); err != nil {
		return "", fmt.Errorf("capture attachment %s identity: %w", alias, err)
	}
	if _, err := c.conn.ExecContext(ctx, "ATTACH DATABASE ? AS "+QuoteHeaderIdentifier(alias), SqliteReadOnlyFileURI(path, c.Immutable)); err != nil {
		return "", fmt.Errorf("attach %s: %w", alias, err)
	}
	current, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("verify attached %s identity: %w", alias, err)
	}
	if !os.SameFile(info, current) {
		return "", fmt.Errorf("attachment %s identity changed during attach", alias)
	}
	c.Attachments[alias] = path
	c.AttachmentInfo[alias] = info
	rows, err := c.tableDescriptions(ctx, alias)
	if err != nil {
		return "", fmt.Errorf("read %s table descriptions: %w", alias, err)
	}
	c.Descriptions[alias] = rows
	return path, nil
}

func (c *SqliteContext) requireTable(ctx context.Context, alias, table string) error {
	var exists bool
	if err := c.conn.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM "+QuoteHeaderIdentifier(alias)+".sqlite_master WHERE type='table' AND name=?)", table).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("%s.%s is missing a required physical table", alias, table)
	}
	return nil
}

func (c *SqliteContext) columns(ctx context.Context, alias, table string) ([]string, error) {
	rows, err := c.conn.QueryContext(ctx, "PRAGMA "+QuoteHeaderIdentifier(alias)+".table_info("+QuoteHeaderIdentifier(table)+")")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var index, notNull, primaryKey int
		var name, kind string
		var defaultValue any
		if err := rows.Scan(&index, &name, &kind, &notNull, &defaultValue, &primaryKey); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

func (c *SqliteContext) RequireColumns(ctx context.Context, alias, table string, required []string) error {
	names, err := c.columns(ctx, alias, table)
	if err != nil {
		return err
	}
	for _, name := range required {
		if !slices.Contains(names, name) {
			return fmt.Errorf("%s.%s is missing required column %s", alias, table, name)
		}
	}
	return nil
}

func (c *SqliteContext) tableDescriptions(ctx context.Context, alias string) ([]map[string]any, error) {
	var exists bool
	if err := c.conn.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM "+QuoteHeaderIdentifier(alias)+".sqlite_master WHERE type='table' AND name='_table_metadata')").Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, nil
	}
	rows, err := c.conn.QueryContext(ctx, "SELECT * FROM "+QuoteHeaderIdentifier(alias)+"._table_metadata")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Contains(names, "table_name") || !slices.Contains(names, "description") {
		return nil, errors.New("_table_metadata must contain table_name and description")
	}
	var result []map[string]any
	for rows.Next() {
		values, pointers := make([]any, len(names)), make([]any, len(names))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return nil, err
		}
		row := map[string]any{}
		for i, name := range names {
			row[name] = values[i]
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

func (c *SqliteContext) validateProject(ctx context.Context) error {
	for _, suffix := range CoreTables {
		if err := c.requireTable(ctx, "project", c.Selection.Project+"_"+suffix); err != nil {
			return err
		}
	}
	var versions []any
	for _, row := range c.Descriptions["project"] {
		if row["table_name"] == c.Selection.Project+"_Env" {
			versions = append(versions, row["description"])
		}
	}
	if len(versions) != 1 || versions[0] != "VP08" {
		return fmt.Errorf("project %s requires one unambiguous VP08 Env description; found %v (VP05-07 conversion is unavailable)", c.Selection.Project, versions)
	}
	required := map[string][]string{
		"Admin": {"Plot"},
		"Audit": {"Project", "User", "PlotNumber", "Table", "EditField", "EditWhen", "BeforeEdit", "AfterEdit", "Restore", "Flag", "ID"},
		"Humus": {"ID", "PlotNumber"}, "Mineral": {"ID", "PlotNumber"},
		"Other": {"ID", "PlotNumber"}, "Metadata": {"ID", "ProjectID"},
	}
	for _, field := range HeaderFields {
		if field.Table != "" && field.Column != "" {
			required[field.Table] = append(required[field.Table], field.Column)
		}
	}
	for table, fields := range required {
		if err := c.RequireColumns(ctx, "project", c.Selection.Project+"_"+table, fields); err != nil {
			return err
		}
	}
	return nil
}

func (c *SqliteContext) Close() error {
	c.mu.Lock()
	_ = c.endUserLogSessionLocked()
	c.capsMu.Lock()
	c.capsClosed = true
	c.headerCaps = nil
	c.childCaps = nil
	hooks := c.closeHooks
	c.closeHooks = nil
	c.capsMu.Unlock()
	var err error
	if c.conn != nil {
		connErr := errors.Join(c.conn.Close(), c.db.Close())
		var readErr error
		if c.ProjectReadDB != nil {
			readErr = c.ProjectReadDB.Close()
		}
		var projectErr error
		if c.ProjectDB != nil {
			projectErr = c.ProjectDB.Close()
		}
		err = errors.Join(connErr, readErr, projectErr)
		c.conn, c.db = nil, nil
		c.ProjectReadDB = nil
		c.ProjectDB = nil
	}
	c.mu.Unlock()
	for _, fn := range hooks {
		fn()
	}
	return err
}
