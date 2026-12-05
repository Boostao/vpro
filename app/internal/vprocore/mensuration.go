package vprocore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/boostao/vpro/app/internal/sqlutil"
)

const (
	// MensurationTreePlotSuffix is the VP08 table suffix for plot-level mensuration headers.
	MensurationTreePlotSuffix = "TreePlot"
	// MensurationTreesSuffix is the VP08 table suffix for tree-level mensuration measurements.
	MensurationTreesSuffix = "Trees"
)

// ErrMensurationTablesNotFound is returned when a mensuration mutation is attempted on a project
// that has not yet initialized its optional <Project>_TreePlot / <Project>_Trees tables.
var ErrMensurationTablesNotFound = errors.New("mensuration tables (_TreePlot/_Trees) do not exist in this project; initialize them first")

// TreePlotColumns lists the 26 canonical columns of <Project>_TreePlot in Access schema order.
var TreePlotColumns = []string{
	"PlotNumber", "SubPlot", "MeasurementID", "MensurationID",
	"Zone", "SubZone", "FIZ", "TreeSurveyor", "Date",
	"CruisePlot", "CWDPlot", "WildlifePlot", "InformalPlot", "SiteIndexPlot",
	"BAF", "DBHLimit", "StandAge", "PlotSize",
	"SeralStage", "FSRegionDistrict", "Location", "BECSiteUnit",
	"StandAgeVPro", "SiteSeries", "Comment", "DataSource",
}

// TreesColumns lists the 43 canonical columns of <Project>_Trees in Access schema order.
var TreesColumns = []string{
	"PlotNumber", "SubPlot", "MeasurementID", "TreeNum", "TreeSpp",
	"DBH", "DBHClass", "TotalHtCalc", "HeightClass",
	"CountAge", "CountHT", "TotalAge", "AgeNote",
	"TreeHealth", "TreeOrigin",
	"Conks", "BlindConks", "Scars", "ForkOrCrook", "FrostCrack",
	"Mistletoe", "RottenBranch", "DeadOrBrokenTop",
	"DamageType", "DamageSeverity", "CrownClass", "Ht2LiveCrown",
	"Appearance", "CrownCondition", "BarkRetention", "WoodCondition",
	"LichenLoading", "MossLoading", "WildLifeUse", "TreeNotes", "LiveDead",
	"CuVolume", "SPH", "BasalArea",
	"SiteIndexID", "SiteIndex", "SiteIndex24", "SI50",
}

// TreePlotTextMaximum holds Access UTF-16 character width limits for <Project>_TreePlot text columns.
// Zero indicates an unbounded Memo/TEXT column.
var TreePlotTextMaximum = map[string]int{
	"PlotNumber":       7,
	"SubPlot":          30,
	"MensurationID":    255,
	"Zone":             10,
	"SubZone":          15,
	"FIZ":              2,
	"TreeSurveyor":     30,
	"Date":             0,
	"SeralStage":       255,
	"FSRegionDistrict": 7,
	"Location":         255,
	"BECSiteUnit":      100,
	"SiteSeries":       5,
	"Comment":          0,
	"DataSource":       255,
}

// TreesTextMaximum holds Access UTF-16 character width limits for <Project>_Trees text columns.
// Zero indicates an unbounded Memo/TEXT column.
var TreesTextMaximum = map[string]int{
	"PlotNumber":     7,
	"SubPlot":        30,
	"TreeSpp":        3,
	"AgeNote":        255,
	"TreeOrigin":     1,
	"DamageType":     3,
	"DamageSeverity": 1,
	"CrownClass":     1,
	"WildLifeUse":    17,
	"TreeNotes":      0,
	"LiveDead":       255,
}

// TreePlotBooleanColumns identifies the 5 Access BOOLEAN (-1/0) columns on <Project>_TreePlot.
var TreePlotBooleanColumns = map[string]bool{
	"CruisePlot":    true,
	"CWDPlot":       true,
	"WildlifePlot":  true,
	"InformalPlot":  true,
	"SiteIndexPlot": true,
}

// TreesByteColumns identifies the 15 Access Byte (0..255) columns on <Project>_Trees.
var TreesByteColumns = map[string]bool{
	"TreeHealth":      true,
	"Conks":           true,
	"BlindConks":      true,
	"Scars":           true,
	"ForkOrCrook":     true,
	"FrostCrack":      true,
	"Mistletoe":       true,
	"RottenBranch":    true,
	"DeadOrBrokenTop": true,
	"Appearance":      true,
	"CrownCondition":  true,
	"BarkRetention":   true,
	"WoodCondition":   true,
	"LichenLoading":   true,
	"MossLoading":     true,
}

// TreesDoubleColumns identifies the 5 Double-precision columns on <Project>_Trees.
var TreesDoubleColumns = map[string]bool{
	"CuVolume":    true,
	"SPH":         true,
	"BasalArea":   true,
	"SiteIndex24": true,
	"SI50":        true,
}

// TreePlotRecord represents one row in <Project>_TreePlot (26 columns).
type TreePlotRecord struct {
	PlotNumber       string   `json:"plotNumber"`
	SubPlot          string   `json:"subPlot"`
	MeasurementID    int      `json:"measurementId"`
	MensurationID    *string  `json:"mensurationId"`
	Zone             *string  `json:"zone"`
	SubZone          *string  `json:"subZone"`
	FIZ              *string  `json:"fiz"`
	TreeSurveyor     *string  `json:"treeSurveyor"`
	Date             *string  `json:"date"`
	CruisePlot       bool     `json:"cruisePlot"`
	CWDPlot          bool     `json:"cwdPlot"`
	WildlifePlot     bool     `json:"wildlifePlot"`
	InformalPlot     bool     `json:"informalPlot"`
	SiteIndexPlot    bool     `json:"siteIndexPlot"`
	BAF              *float64 `json:"baf"`
	DBHLimit         *float64 `json:"dbhLimit"`
	StandAge         *int     `json:"standAge"`
	PlotSize         *float64 `json:"plotSize"`
	SeralStage       *string  `json:"seralStage"`
	FSRegionDistrict *string  `json:"fsRegionDistrict"`
	Location         *string  `json:"location"`
	BECSiteUnit      *string  `json:"becSiteUnit"`
	StandAgeVPro     *int     `json:"standAgeVPro"`
	SiteSeries       *string  `json:"siteSeries"`
	Comment          *string  `json:"comment"`
	DataSource       *string  `json:"dataSource"`
}

func (r *TreePlotRecord) UnmarshalJSON(data []byte) error {
	type plain TreePlotRecord
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

// TreeRowRecord represents one row in <Project>_Trees (43 columns plus SQLite rowid).
type TreeRowRecord struct {
	RowID           int64    `json:"rowId,omitempty"`
	PlotNumber      string   `json:"plotNumber"`
	SubPlot         *string  `json:"subPlot"`
	MeasurementID   *int     `json:"measurementId"`
	TreeNum         *int     `json:"treeNum"`
	TreeSpp         *string  `json:"treeSpp"`
	DBH             *float64 `json:"dbh"`
	DBHClass        *float64 `json:"dbhClass"`
	TotalHtCalc     *float64 `json:"totalHtCalc"`
	HeightClass     *float64 `json:"heightClass"`
	CountAge        *int     `json:"countAge"`
	CountHT         *float64 `json:"countHt"`
	TotalAge        *int     `json:"totalAge"`
	AgeNote         *string  `json:"ageNote"`
	TreeHealth      *int     `json:"treeHealth"`
	TreeOrigin      *string  `json:"treeOrigin"`
	Conks           *int     `json:"conks"`
	BlindConks      *int     `json:"blindConks"`
	Scars           *int     `json:"scars"`
	ForkOrCrook     *int     `json:"forkOrCrook"`
	FrostCrack      *int     `json:"frostCrack"`
	Mistletoe       *int     `json:"mistletoe"`
	RottenBranch    *int     `json:"rottenBranch"`
	DeadOrBrokenTop *int     `json:"deadOrBrokenTop"`
	DamageType      *string  `json:"damageType"`
	DamageSeverity  *string  `json:"damageSeverity"`
	CrownClass      *string  `json:"crownClass"`
	Ht2LiveCrown    *float64 `json:"ht2LiveCrown"`
	Appearance      *int     `json:"appearance"`
	CrownCondition  *int     `json:"crownCondition"`
	BarkRetention   *int     `json:"barkRetention"`
	WoodCondition   *int     `json:"woodCondition"`
	LichenLoading   *int     `json:"lichenLoading"`
	MossLoading     *int     `json:"mossLoading"`
	WildLifeUse     *string  `json:"wildLifeUse"`
	TreeNotes       *string  `json:"treeNotes"`
	LiveDead        *string  `json:"liveDead"`
	CuVolume        *float64 `json:"cuVolume"`
	SPH             *float64 `json:"sph"`
	BasalArea       *float64 `json:"basalArea"`
	SiteIndexID     *int64   `json:"siteIndexId"`
	SiteIndex       *float64 `json:"siteIndex"`
	SiteIndex24     *float64 `json:"siteIndex24"`
	SI50            *float64 `json:"si50"`
}

func (r *TreeRowRecord) UnmarshalJSON(data []byte) error {
	type plain TreeRowRecord
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

// PlotMensurationData is the complete FS882 4th-card mensuration payload for one plot.
type PlotMensurationData struct {
	PlotNumber  string           `json:"plotNumber"`
	HasTables   bool             `json:"hasTables"`
	HasTreePlot bool             `json:"hasTreePlot"`
	HasTrees    bool             `json:"hasTrees"`
	TreePlots   []TreePlotRecord `json:"treePlots"`
	Trees       []TreeRowRecord  `json:"trees"`
	ReadOnly    bool             `json:"readOnly"`
}

// EnsureMensurationTablesResult reports the outcome of initializing optional mensuration tables.
type EnsureMensurationTablesResult struct {
	Project         string `json:"project"`
	TreePlotTable   string `json:"treePlotTable"`
	TreesTable      string `json:"treesTable"`
	CreatedTreePlot bool   `json:"createdTreePlot"`
	CreatedTrees    bool   `json:"createdTrees"`
	HasTables       bool   `json:"hasTables"`
}

// CreateTreePlotTableDDL returns the canonical CREATE TABLE IF NOT EXISTS DDL for <project>_TreePlot.
func CreateTreePlotTableDDL(project string) string {
	tbl := QuoteHeaderIdentifier(project + "_" + MensurationTreePlotSuffix)
	return `CREATE TABLE IF NOT EXISTS ` + tbl + ` (
	"PlotNumber" TEXT NOT NULL,
	"SubPlot" TEXT NOT NULL,
	"MeasurementID" INTEGER NOT NULL,
	"MensurationID" TEXT,
	"Zone" TEXT,
	"SubZone" TEXT,
	"FIZ" TEXT,
	"TreeSurveyor" TEXT,
	"Date" TEXT,
	"CruisePlot" INTEGER NOT NULL DEFAULT 0,
	"CWDPlot" INTEGER NOT NULL DEFAULT 0,
	"WildlifePlot" INTEGER NOT NULL DEFAULT 0,
	"InformalPlot" INTEGER NOT NULL DEFAULT 0,
	"SiteIndexPlot" INTEGER NOT NULL DEFAULT 0,
	"BAF" REAL,
	"DBHLimit" REAL,
	"StandAge" INTEGER,
	"PlotSize" REAL,
	"SeralStage" TEXT,
	"FSRegionDistrict" TEXT,
	"Location" TEXT,
	"BECSiteUnit" TEXT,
	"StandAgeVPro" INTEGER,
	"SiteSeries" TEXT,
	"Comment" TEXT,
	"DataSource" TEXT,
	PRIMARY KEY ("PlotNumber", "SubPlot", "MeasurementID")
)`
}

// CreateTreePlotIndexesDDL returns the canonical index DDL statements for <project>_TreePlot.
func CreateTreePlotIndexesDDL(project string) []string {
	tblName := project + "_" + MensurationTreePlotSuffix
	tbl := QuoteHeaderIdentifier(tblName)
	return []string{
		`CREATE INDEX IF NOT EXISTS ` + QuoteHeaderIdentifier(tblName+"_ID_idx") + ` ON ` + tbl + ` ("MensurationID")`,
		`CREATE INDEX IF NOT EXISTS ` + QuoteHeaderIdentifier(tblName+"_MeasurementID_idx") + ` ON ` + tbl + ` ("MeasurementID")`,
		`CREATE INDEX IF NOT EXISTS ` + QuoteHeaderIdentifier(tblName+"_PlotNumber_idx") + ` ON ` + tbl + ` ("PlotNumber")`,
	}
}

// CreateTreesTableDDL returns the canonical CREATE TABLE IF NOT EXISTS DDL for <project>_Trees.
// Matches Access SIBEC schema without a UNIQUE key on (PlotNumber, SubPlot, MeasurementID, TreeNum)
// so legacy records with nullable SubPlot/MeasurementID or duplicate TreeNum import losslessly.
func CreateTreesTableDDL(project string) string {
	tbl := QuoteHeaderIdentifier(project + "_" + MensurationTreesSuffix)
	return `CREATE TABLE IF NOT EXISTS ` + tbl + ` (
	"PlotNumber" TEXT NOT NULL,
	"SubPlot" TEXT,
	"MeasurementID" INTEGER,
	"TreeNum" INTEGER,
	"TreeSpp" TEXT,
	"DBH" REAL,
	"DBHClass" REAL,
	"TotalHtCalc" REAL,
	"HeightClass" REAL,
	"CountAge" INTEGER,
	"CountHT" REAL,
	"TotalAge" INTEGER,
	"AgeNote" TEXT,
	"TreeHealth" INTEGER,
	"TreeOrigin" TEXT,
	"Conks" INTEGER,
	"BlindConks" INTEGER,
	"Scars" INTEGER,
	"ForkOrCrook" INTEGER,
	"FrostCrack" INTEGER,
	"Mistletoe" INTEGER,
	"RottenBranch" INTEGER,
	"DeadOrBrokenTop" INTEGER,
	"DamageType" TEXT,
	"DamageSeverity" TEXT,
	"CrownClass" TEXT,
	"Ht2LiveCrown" REAL,
	"Appearance" INTEGER,
	"CrownCondition" INTEGER,
	"BarkRetention" INTEGER,
	"WoodCondition" INTEGER,
	"LichenLoading" INTEGER,
	"MossLoading" INTEGER,
	"WildLifeUse" TEXT,
	"TreeNotes" TEXT,
	"LiveDead" TEXT,
	"CuVolume" REAL,
	"SPH" REAL,
	"BasalArea" REAL,
	"SiteIndexID" INTEGER,
	"SiteIndex" REAL,
	"SiteIndex24" REAL,
	"SI50" REAL
)`
}

// CreateTreesIndexesDDL returns the canonical index DDL statements for <project>_Trees.
func CreateTreesIndexesDDL(project string) []string {
	tblName := project + "_" + MensurationTreesSuffix
	tbl := QuoteHeaderIdentifier(tblName)
	return []string{
		`CREATE INDEX IF NOT EXISTS ` + QuoteHeaderIdentifier(tblName+"_MeasurementID_idx") + ` ON ` + tbl + ` ("MeasurementID")`,
		`CREATE INDEX IF NOT EXISTS ` + QuoteHeaderIdentifier(tblName+"_PlotNumber_idx") + ` ON ` + tbl + ` ("PlotNumber")`,
		`CREATE INDEX IF NOT EXISTS ` + QuoteHeaderIdentifier(tblName+"_TreeNum_idx") + ` ON ` + tbl + ` ("TreeNum")`,
	}
}

// HasMensurationTables checks whether <project>_TreePlot and <project>_Trees exist in schema.
func HasMensurationTables(ctx context.Context, q AuditSQLRowQueryer, schema, project string) (hasTreePlot, hasTrees bool, err error) {
	if strings.TrimSpace(project) == "" {
		return false, false, errors.New("project name is required")
	}
	master := "sqlite_master"
	if strings.TrimSpace(schema) != "" {
		master = QuoteHeaderIdentifier(schema) + ".sqlite_master"
	}
	if err := q.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM `+master+` WHERE type='table' AND name COLLATE BINARY=?)`,
		project+"_"+MensurationTreePlotSuffix,
	).Scan(&hasTreePlot); err != nil {
		return false, false, err
	}
	if err := q.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM `+master+` WHERE type='table' AND name COLLATE BINARY=?)`,
		project+"_"+MensurationTreesSuffix,
	).Scan(&hasTrees); err != nil {
		return false, false, err
	}
	return hasTreePlot, hasTrees, nil
}

// EnsureMensurationTablesTx idempotently creates <project>_TreePlot and <project>_Trees
// (with their canonical indexes and _table_metadata entries) inside tx.
func EnsureMensurationTablesTx(ctx context.Context, tx *sql.Tx, project string) (createdTreePlot, createdTrees bool, err error) {
	if !ProjectNamePattern.MatchString(project) {
		return false, false, fmt.Errorf("invalid project name %q", project)
	}
	hasTP, hasT, err := HasMensurationTables(ctx, tx, "main", project)
	if err != nil {
		return false, false, err
	}
	if !hasTP {
		if _, err := tx.ExecContext(ctx, CreateTreePlotTableDDL(project)); err != nil {
			return false, false, fmt.Errorf("create %s_TreePlot: %w", project, err)
		}
		for _, idxSQL := range CreateTreePlotIndexesDDL(project) {
			if _, err := tx.ExecContext(ctx, idxSQL); err != nil {
				return false, false, fmt.Errorf("create index on %s_TreePlot: %w", project, err)
			}
		}
		createdTreePlot = true
	}
	if !hasT {
		if _, err := tx.ExecContext(ctx, CreateTreesTableDDL(project)); err != nil {
			return false, false, fmt.Errorf("create %s_Trees: %w", project, err)
		}
		for _, idxSQL := range CreateTreesIndexesDDL(project) {
			if _, err := tx.ExecContext(ctx, idxSQL); err != nil {
				return false, false, fmt.Errorf("create index on %s_Trees: %w", project, err)
			}
		}
		createdTrees = true
	}
	if createdTreePlot || createdTrees {
		var hasMeta bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM main.sqlite_master WHERE type='table' AND name='_table_metadata')`).Scan(&hasMeta); err != nil {
			return createdTreePlot, createdTrees, err
		}
		if hasMeta {
			for _, tbl := range []struct {
				created bool
				name    string
			}{
				{createdTreePlot, project + "_" + MensurationTreePlotSuffix},
				{createdTrees, project + "_" + MensurationTreesSuffix},
			} {
				if !tbl.created {
					continue
				}
				var exists bool
				if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM main."_table_metadata" WHERE table_name=?)`, tbl.name).Scan(&exists); err != nil {
					return createdTreePlot, createdTrees, err
				}
				if !exists {
					if _, err := tx.ExecContext(ctx, `INSERT INTO main."_table_metadata" ("table_name","description") VALUES (?, 'VP08')`, tbl.name); err != nil {
						return createdTreePlot, createdTrees, err
					}
				}
			}
		}
	}
	return createdTreePlot, createdTrees, nil
}

// ensureOptionalMensurationViewsLocked creates optional USysTreePlot and USysTrees temp views
// on the coordinator connection whenever the corresponding physical tables exist in "project".
// Must be called during NewSQLiteContext setup or while c.mu is held.
func (c *SqliteContext) ensureOptionalMensurationViewsLocked(ctx context.Context) error {
	if c == nil || c.conn == nil {
		return nil
	}
	hasTP, hasT, err := HasMensurationTables(ctx, c.conn, "project", c.Selection.Project)
	if err != nil {
		return err
	}
	projectRel := func(suffix string) string {
		return QuoteHeaderIdentifier("project") + "." + QuoteHeaderIdentifier(c.Selection.Project+"_"+suffix)
	}
	ensureView := func(viewName, suffix string) error {
		var viewExists bool
		if err := c.conn.QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM sqlite_temp_master WHERE type='view' AND name=?)`,
			viewName,
		).Scan(&viewExists); err != nil {
			return err
		}
		if viewExists {
			return nil
		}
		return c.createView(ctx, viewName, "SELECT DISTINCT * FROM "+projectRel(suffix))
	}
	if hasTP {
		if err := ensureView("USysTreePlot", MensurationTreePlotSuffix); err != nil {
			return err
		}
	}
	if hasT {
		if err := ensureView("USysTrees", MensurationTreesSuffix); err != nil {
			return err
		}
	}
	return nil
}

// EnsureMensurationViews refreshes optional USysTreePlot and USysTrees temp views on the coordinator
// after mensuration tables are dynamically created on an open context.
func (c *SqliteContext) EnsureMensurationViews(ctx context.Context) error {
	return c.WithLease(ctx, func() error {
		return c.ensureOptionalMensurationViewsLocked(ctx)
	})
}
