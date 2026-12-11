//go:build !vpro_headless

package interchange

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/boostao/vpro/app/internal/accessreader/accesstest"
	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

func synthTreePlotColumns() []accesstest.ColumnDef {
	return []accesstest.ColumnDef{
		accesstest.TextCol("PlotNumber", 7),
		accesstest.TextCol("SubPlot", 30),
		accesstest.LongIntCol("MeasurementID"),
		accesstest.TextCol("MensurationID", 50),
		accesstest.TextCol("Zone", 10),
		accesstest.TextCol("SubZone", 15),
		accesstest.TextCol("FIZ", 2),
		accesstest.TextCol("TreeSurveyor", 30),
		accesstest.DateTimeCol("Date"),
		accesstest.BoolCol("CruisePlot"),
		accesstest.BoolCol("CWDPlot"),
		accesstest.BoolCol("WildlifePlot"),
		accesstest.BoolCol("InformalPlot"),
		accesstest.BoolCol("SiteIndexPlot"),
		accesstest.FloatCol("BAF"),
		accesstest.FloatCol("DBHLimit"),
		accesstest.IntCol("StandAge"),
		accesstest.FloatCol("PlotSize"),
		accesstest.TextCol("SeralStage", 20),
		accesstest.TextCol("FSRegionDistrict", 7),
		accesstest.TextCol("Location", 100),
		accesstest.TextCol("BECSiteUnit", 100),
		accesstest.IntCol("StandAgeVPro"),
		accesstest.TextCol("SiteSeries", 5),
		accesstest.MemoCol("Comment"),
		accesstest.TextCol("DataSource", 50),
	}
}

func synthTreesColumns() []accesstest.ColumnDef {
	return []accesstest.ColumnDef{
		accesstest.TextCol("PlotNumber", 7),
		accesstest.TextCol("SubPlot", 30),
		accesstest.LongIntCol("MeasurementID"),
		accesstest.IntCol("TreeNum"),
		accesstest.TextCol("TreeSpp", 10),
		accesstest.FloatCol("DBH"),
		accesstest.FloatCol("DBHClass"),
		accesstest.FloatCol("TotalHtCalc"),
		accesstest.FloatCol("HeightClass"),
		accesstest.IntCol("CountAge"),
		accesstest.FloatCol("CountHT"),
		accesstest.IntCol("TotalAge"),
		accesstest.TextCol("AgeNote", 50),
		accesstest.ByteCol("TreeHealth"),
		accesstest.TextCol("TreeOrigin", 1),
		accesstest.ByteCol("Conks"),
		accesstest.ByteCol("BlindConks"),
		accesstest.ByteCol("Scars"),
		accesstest.ByteCol("ForkOrCrook"),
		accesstest.ByteCol("FrostCrack"),
		accesstest.ByteCol("Mistletoe"),
		accesstest.ByteCol("RottenBranch"),
		accesstest.ByteCol("DeadOrBrokenTop"),
		accesstest.TextCol("DamageType", 3),
		accesstest.TextCol("DamageSeverity", 1),
		accesstest.TextCol("CrownClass", 1),
		accesstest.FloatCol("Ht2LiveCrown"),
		accesstest.ByteCol("Appearance"),
		accesstest.ByteCol("CrownCondition"),
		accesstest.ByteCol("BarkRetention"),
		accesstest.ByteCol("WoodCondition"),
		accesstest.ByteCol("LichenLoading"),
		accesstest.ByteCol("MossLoading"),
		accesstest.TextCol("WildLifeUse", 17),
		accesstest.MemoCol("TreeNotes"),
		accesstest.TextCol("LiveDead", 20),
		accesstest.DoubleCol("CuVolume"),
		accesstest.DoubleCol("SPH"),
		accesstest.DoubleCol("BasalArea"),
		accesstest.LongIntCol("SiteIndexID"),
		accesstest.FloatCol("SiteIndex"),
		accesstest.DoubleCol("SiteIndex24"),
		accesstest.DoubleCol("SI50"),
	}
}

func writeSynthVP08WithMensurationACCDB(t *testing.T, projectName string) string {
	t.Helper()
	envCols := []accesstest.ColumnDef{
		accesstest.TextCol("PlotNumber", 7),
		accesstest.TextCol("FieldNumber", 20),
		accesstest.TextCol("ProjectID", 30),
		accesstest.TextCol("Zone", 10),
		accesstest.TextCol("SubZone", 15),
		accesstest.TextCol("SiteSeries", 5),
	}
	adminCols := []accesstest.ColumnDef{
		accesstest.TextCol("Plot", 7),
		accesstest.TextCol("UserSiteUnit", 50),
	}
	vegCols := []accesstest.ColumnDef{
		accesstest.LongIntCol("ID"),
		accesstest.TextCol("PlotNumber", 7),
		accesstest.TextCol("Species", 8),
		accesstest.FloatCol("Cover1"),
	}
	humusCols := []accesstest.ColumnDef{
		accesstest.LongIntCol("ID"),
		accesstest.TextCol("PlotNumber", 7),
		accesstest.TextCol("Horizon", 8),
		accesstest.FloatCol("UpperDepth"),
		accesstest.FloatCol("LowerDepth"),
	}
	mineralCols := []accesstest.ColumnDef{
		accesstest.LongIntCol("ID"),
		accesstest.TextCol("PlotNumber", 7),
		accesstest.TextCol("Horizon", 8),
		accesstest.FloatCol("UpperDepth"),
		accesstest.FloatCol("LowerDepth"),
	}
	otherCols := []accesstest.ColumnDef{
		accesstest.LongIntCol("ID"),
		accesstest.TextCol("PlotNumber", 7),
		accesstest.TextCol("DataName", 30),
		accesstest.TextCol("DataItem", 30),
	}
	auditCols := []accesstest.ColumnDef{
		accesstest.TextCol("Project", 30),
		accesstest.TextCol("User", 30),
		accesstest.TextCol("PlotNumber", 7),
		accesstest.TextCol("Table", 30),
		accesstest.TextCol("EditField", 30),
		accesstest.DateTimeCol("EditWhen"),
		accesstest.TextCol("BeforeEdit", 50),
		accesstest.TextCol("AfterEdit", 50),
		accesstest.BoolCol("Restore"),
		accesstest.BoolCol("Flag"),
		accesstest.LongIntCol("ID"),
	}
	metaCols := []accesstest.ColumnDef{
		accesstest.LongIntCol("ID"),
		accesstest.TextCol("ProjectID", 20),
		accesstest.TextCol("ProjectTitle", 100),
	}
	tpCols := synthTreePlotColumns()
	treesCols := synthTreesColumns()

	return accesstest.WriteDatabase(t, projectName+"_with_mensuration.accdb", accesstest.DatabaseSpec{
		Format: accesstest.FormatJet4,
		Tables: []accesstest.TableSpec{
			{
				Name:        projectName + "_Env",
				Description: "VP08",
				Columns:     envCols,
				Rows: [][]accesstest.Cell{
					accesstest.MapRow(envCols, map[string]accesstest.Cell{
						"PlotNumber": accesstest.TextCell("0002801"),
						"ProjectID":  accesstest.TextCell(projectName),
						"Zone":       accesstest.TextCell("CWH"),
						"SubZone":    accesstest.TextCell("vm1"),
						"SiteSeries": accesstest.TextCell("01"),
					}),
					accesstest.MapRow(envCols, map[string]accesstest.Cell{
						"PlotNumber": accesstest.TextCell("108050"),
						"ProjectID":  accesstest.TextCell(projectName),
						"Zone":       accesstest.TextCell("ICH"),
						"SubZone":    accesstest.TextCell("mw2"),
						"SiteSeries": accesstest.TextCell("04"),
					}),
				},
			},
			{
				Name:        projectName + "_Admin",
				Description: "VP08",
				Columns:     adminCols,
				Rows: [][]accesstest.Cell{
					accesstest.MapRow(adminCols, map[string]accesstest.Cell{"Plot": accesstest.TextCell("0002801"), "UserSiteUnit": accesstest.TextCell("CWHvm1/01")}),
					accesstest.MapRow(adminCols, map[string]accesstest.Cell{"Plot": accesstest.TextCell("108050"), "UserSiteUnit": accesstest.TextCell("ICHmw2/04")}),
				},
			},
			{
				Name:        projectName + "_Veg",
				Description: "VP08",
				Columns:     vegCols,
				Rows: [][]accesstest.Cell{
					accesstest.MapRow(vegCols, map[string]accesstest.Cell{"ID": accesstest.Int32Cell(1), "PlotNumber": accesstest.TextCell("0002801"), "Species": accesstest.TextCell("TSUGHET"), "Cover1": accesstest.Float32Cell(35)}),
				},
			},
			{Name: projectName + "_Humus", Description: "VP08", Columns: humusCols},
			{Name: projectName + "_Mineral", Description: "VP08", Columns: mineralCols},
			{Name: projectName + "_Other", Description: "VP08", Columns: otherCols},
			{Name: projectName + "_Audit", Description: "VP08", Columns: auditCols},
			{
				Name:        projectName + "_Metadata",
				Description: "VP08",
				Columns:     metaCols,
				Rows: [][]accesstest.Cell{
					accesstest.MapRow(metaCols, map[string]accesstest.Cell{"ID": accesstest.Int32Cell(1), "ProjectID": accesstest.TextCell(projectName), "ProjectTitle": accesstest.TextCell("Mensuration Test")}),
				},
			},
			{
				Name:        projectName + "_TreePlot",
				Description: "Ver03",
				Columns:     tpCols,
				Rows: [][]accesstest.Cell{
					// Leading-zero PlotNumber with 2 subplots (verifies NO plot-key deduplication!) and NULL booleans -> 0.
					accesstest.MapRow(tpCols, map[string]accesstest.Cell{
						"PlotNumber":    accesstest.TextCell("0002801"),
						"SubPlot":       accesstest.TextCell("1"),
						"MeasurementID": accesstest.Int32Cell(1),
						"Zone":          accesstest.TextCell("CWH"),
						"Date":          accesstest.DateTimeCell(time.Date(2000, 9, 19, 0, 0, 0, 0, time.UTC)),
						"CruisePlot":    accesstest.BoolCell(true),
						"SiteIndexPlot": accesstest.BoolCell(true),
						// CWDPlot, WildlifePlot, InformalPlot intentionally omitted (NULL) -> must coerce to 0!
						"BAF":        accesstest.Float32Cell(8.0),
						"DataSource": accesstest.TextCell("SIBEC"),
					}),
					accesstest.MapRow(tpCols, map[string]accesstest.Cell{
						"PlotNumber":    accesstest.TextCell("0002801"),
						"SubPlot":       accesstest.TextCell("2"),
						"MeasurementID": accesstest.Int32Cell(1),
						"Zone":          accesstest.TextCell("CWH"),
						"CruisePlot":    accesstest.BoolCell(false),
						"CWDPlot":       accesstest.BoolCell(true),
						"BAF":           accesstest.Float32Cell(6.0),
					}),
					// Orphan row (plot not in _Env) -> must be quarantined!
					accesstest.MapRow(tpCols, map[string]accesstest.Cell{
						"PlotNumber":    accesstest.TextCell("9999999"),
						"SubPlot":       accesstest.TextCell("1"),
						"MeasurementID": accesstest.Int32Cell(1),
						"Zone":          accesstest.TextCell("SBS"),
					}),
					// UTF-16 limit violation (FIZ max is 2) -> must be quarantined!
					accesstest.MapRow(tpCols, map[string]accesstest.Cell{
						"PlotNumber":    accesstest.TextCell("108050"),
						"SubPlot":       accesstest.TextCell("1"),
						"MeasurementID": accesstest.Int32Cell(1),
						"FIZ":           accesstest.TextCell("TOOLONG"),
					}),
				},
			},
			{
				Name:        projectName + "_Trees",
				Description: "Ver03",
				Columns:     treesCols,
				Rows: [][]accesstest.Cell{
					// Multi-tree rows on leading-zero plot "0002801"
					accesstest.MapRow(treesCols, map[string]accesstest.Cell{
						"PlotNumber":    accesstest.TextCell("0002801"),
						"SubPlot":       accesstest.TextCell("1"),
						"MeasurementID": accesstest.Int32Cell(1),
						"TreeNum":       accesstest.Int16Cell(1),
						"TreeSpp":       accesstest.TextCell("Hw"),
						"DBH":           accesstest.Float32Cell(32.5),
						"SI50":          accesstest.Float64Cell(24.8),
					}),
					accesstest.MapRow(treesCols, map[string]accesstest.Cell{
						"PlotNumber":    accesstest.TextCell("0002801"),
						"SubPlot":       accesstest.TextCell("1"),
						"MeasurementID": accesstest.Int32Cell(1),
						"TreeNum":       accesstest.Int16Cell(2),
						"TreeSpp":       accesstest.TextCell("Ba"),
						"DBH":           accesstest.Float32Cell(28.0),
						"SI50":          accesstest.Float64Cell(22.1),
					}),
					// Orphan tree row -> must be quarantined!
					accesstest.MapRow(treesCols, map[string]accesstest.Cell{
						"PlotNumber": accesstest.TextCell("9999999"),
						"TreeNum":    accesstest.Int16Cell(1),
						"TreeSpp":    accesstest.TextCell("Pl"),
						"DBH":        accesstest.Float32Cell(18.0),
					}),
					// UTF-16 limit violation (TreeSpp max is 3) -> must be quarantined!
					accesstest.MapRow(treesCols, map[string]accesstest.Cell{
						"PlotNumber": accesstest.TextCell("108050"),
						"TreeNum":    accesstest.Int16Cell(1),
						"TreeSpp":    accesstest.TextCell("OVER3"),
						"DBH":        accesstest.Float32Cell(14.0),
					}),
				},
			},
		},
	})
}

func TestAccessProjectImportWithMensurationEndToEnd(t *testing.T) {
	service, state := vprotest.ContextServiceFixture(t)
	ctx := context.Background()
	accdbPath := writeSynthVP08WithMensurationACCDB(t, "MensDemo")

	insp, err := InspectAccessDatabase(service, ctx, state.ContextID, accdbPath)
	if err != nil {
		t.Fatalf("InspectAccessDatabase: %v", err)
	}
	if len(insp.Projects) != 1 || !insp.Projects[0].Compatible {
		t.Fatalf("expected 1 compatible project, got %+v", insp.Projects)
	}
	if len(insp.Mensuration) != 1 || !insp.Mensuration[0].HasTreePlot || !insp.Mensuration[0].HasTrees || insp.Mensuration[0].StandaloneTreeOnly {
		t.Fatalf("expected Mensuration discovery on project DB, got %+v", insp.Mensuration)
	}
	tableBySuffix := map[string]AccessImportTableSummary{}
	for _, ts := range insp.Projects[0].Tables {
		tableBySuffix[ts.Suffix] = ts
	}
	if tp, ok := tableBySuffix["TreePlot"]; !ok || !tp.Present || tp.RowCount != 4 || tp.Description != "Ver03" {
		t.Fatalf("expected TreePlot summary in inspection, got %+v", tableBySuffix["TreePlot"])
	}
	if tr, ok := tableBySuffix["Trees"]; !ok || !tr.Present || tr.RowCount != 4 || tr.Description != "Ver03" {
		t.Fatalf("expected Trees summary in inspection, got %+v", tableBySuffix["Trees"])
	}

	destFile := filepath.Join(t.TempDir(), "MensOut.db")
	res, err := ImportAccessProject(service, ctx, state.ContextID, AccessProjectImportRequest{
		SourcePath:        accdbPath,
		SourceProject:     "MensDemo",
		TargetProject:     "MensOut",
		DestinationPath:   destFile,
		ActivateOnSuccess: true,
	})
	if err != nil {
		t.Fatalf("ImportAccessProject: %v", err)
	}
	if res.PlotCount != 2 {
		t.Fatalf("expected 2 plots, got %d", res.PlotCount)
	}
	// 1 orphan TreePlot + 1 orphan Trees = 2 orphans; 1 FIZ UTF-16 violation + 1 TreeSpp UTF-16 violation = 2 malformed.
	if res.QuarantinedOrphanRows != 2 || res.QuarantinedMalformedRow != 2 {
		t.Fatalf("expected 2 orphan & 2 malformed rows, got orphan=%d malformed=%d", res.QuarantinedOrphanRows, res.QuarantinedMalformedRow)
	}

	// Verify table summaries include TreePlot (2 imported) and Trees (2 imported) with Ver03 description.
	resBySuffix := map[string]AccessImportTableSummary{}
	for _, ts := range res.Tables {
		resBySuffix[ts.Suffix] = ts
	}
	if tp := resBySuffix["TreePlot"]; tp.RowCount != 2 || tp.Description != "Ver03" || tp.ColumnCount != 26 {
		t.Fatalf("unexpected imported TreePlot summary: %+v", tp)
	}
	if tr := resBySuffix["Trees"]; tr.RowCount != 2 || tr.Description != "Ver03" || tr.ColumnCount != 43 {
		t.Fatalf("unexpected imported Trees summary: %+v", tr)
	}

	// Verify SQLite storage, _table_metadata, leading-zero TEXT PlotNumber, boolean coercion, and quarantine rows.
	db, err := sqlutil.OpenReadOnlyContext(ctx, destFile)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var tpDesc, trDesc string
	if err := db.QueryRowContext(ctx, `SELECT description FROM "_table_metadata" WHERE table_name='MensOut_TreePlot'`).Scan(&tpDesc); err != nil || tpDesc != "Ver03" {
		t.Fatalf("expected MensOut_TreePlot description Ver03, got %q (%v)", tpDesc, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT description FROM "_table_metadata" WHERE table_name='MensOut_Trees'`).Scan(&trDesc); err != nil || trDesc != "Ver03" {
		t.Fatalf("expected MensOut_Trees description Ver03, got %q (%v)", trDesc, err)
	}

	var plotType string
	var cruise, cwd, wildlife, informal, siPlot int64
	if err := db.QueryRowContext(ctx,
		`SELECT typeof(PlotNumber), CruisePlot, CWDPlot, WildlifePlot, InformalPlot, SiteIndexPlot FROM "MensOut_TreePlot" WHERE PlotNumber='0002801' AND SubPlot='1'`,
	).Scan(&plotType, &cruise, &cwd, &wildlife, &informal, &siPlot); err != nil {
		t.Fatalf("query imported TreePlot row: %v", err)
	}
	if plotType != "text" || cruise != -1 || cwd != 0 || wildlife != 0 || informal != 0 || siPlot != -1 {
		t.Fatalf("unexpected TreePlot row values: type=%s bools=(%d,%d,%d,%d,%d)", plotType, cruise, cwd, wildlife, informal, siPlot)
	}

	var qCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM "__VPRO_ImportQuarantine"`).Scan(&qCount); err != nil || qCount != 4 {
		t.Fatalf("expected 4 rows in __VPRO_ImportQuarantine, got %d (%v)", qCount, err)
	}

	// Verify activated context exposes USysTreePlot & USysTrees views and vprocore.ReadPlotMensurationTx reads them!
	owner := service.Projects.Sqlite
	var viewTPCount, viewTreesCount int
	if _, err := vprocore.WithReadSnapshotValue(ctx, owner, func(tx *sql.Tx) (struct{}, error) {
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM USysTreePlot`).Scan(&viewTPCount); err != nil {
			return struct{}{}, err
		}
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM USysTrees`).Scan(&viewTreesCount); err != nil {
			return struct{}{}, err
		}
		mens, err := vprocore.ReadPlotMensurationTx(ctx, tx, "project", "MensOut", "0002801", false)
		if err != nil {
			return struct{}{}, err
		}
		if !mens.HasTables || len(mens.TreePlots) != 2 || len(mens.Trees) != 2 {
			t.Fatalf("expected ReadPlotMensurationTx 2 treePlots & 2 trees, got %+v", mens)
		}
		return struct{}{}, nil
	}); err != nil {
		t.Fatalf("USysTreePlot/USysTrees view verification failed: %v", err)
	}
	if viewTPCount != 2 || viewTreesCount != 2 {
		t.Fatalf("expected USysTreePlot=2 USysTrees=2, got %d/%d", viewTPCount, viewTreesCount)
	}
}

func TestImportAccessStandaloneMensurationIntoActiveProject(t *testing.T) {
	service, state := vprotest.ContextServiceFixture(t)
	ctx := context.Background()

	// Sample.db has plot "108050" (and others) but no mensuration tables yet.
	// Create a standalone tree-only .accdb (ZERO _Env tables!) containing plot "108050" + an orphan "9999999".
	tpCols := synthTreePlotColumns()
	treesCols := synthTreesColumns()
	standalonePath := accesstest.WriteDatabase(t, "tree_only.accdb", accesstest.DatabaseSpec{
		Format: accesstest.FormatJet4,
		Tables: []accesstest.TableSpec{
			{
				Name:        "FieldTrees_TreePlot",
				Description: "Ver03",
				Columns:     tpCols,
				Rows: [][]accesstest.Cell{
					accesstest.MapRow(tpCols, map[string]accesstest.Cell{
						"PlotNumber":    accesstest.TextCell("108050"),
						"SubPlot":       accesstest.TextCell("A"),
						"MeasurementID": accesstest.Int32Cell(1),
						"CruisePlot":    accesstest.BoolCell(true),
					}),
					accesstest.MapRow(tpCols, map[string]accesstest.Cell{
						"PlotNumber":    accesstest.TextCell("9999999"),
						"SubPlot":       accesstest.TextCell("A"),
						"MeasurementID": accesstest.Int32Cell(1),
					}),
				},
			},
			{
				Name:        "FieldTrees_Trees",
				Description: "Ver03",
				Columns:     treesCols,
				Rows: [][]accesstest.Cell{
					accesstest.MapRow(treesCols, map[string]accesstest.Cell{
						"PlotNumber":    accesstest.TextCell("108050"),
						"SubPlot":       accesstest.TextCell("A"),
						"MeasurementID": accesstest.Int32Cell(1),
						"TreeNum":       accesstest.Int16Cell(1),
						"TreeSpp":       accesstest.TextCell("Fd"),
						"DBH":           accesstest.Float32Cell(41.2),
					}),
				},
			},
		},
	})

	insp, err := InspectAccessDatabase(service, ctx, state.ContextID, standalonePath)
	if err != nil {
		t.Fatalf("InspectAccessDatabase tree-only: %v", err)
	}
	if len(insp.Projects) != 0 || len(insp.Mensuration) != 1 || !insp.Mensuration[0].StandaloneTreeOnly {
		t.Fatalf("expected 0 projects and 1 standalone mensuration candidate, got projects=%d mens=%+v", len(insp.Projects), insp.Mensuration)
	}

	res, err := ImportAccessStandaloneMensuration(service, ctx, state.ContextID, AccessStandaloneMensurationImportRequest{
		SourcePath: standalonePath,
	})
	if err != nil {
		t.Fatalf("ImportAccessStandaloneMensuration: %v", err)
	}
	if !res.StandaloneTreeOnly || res.TreePlotRowsImported != 1 || res.TreesRowsImported != 1 || res.QuarantinedOrphanRows != 1 {
		t.Fatalf("unexpected standalone mensuration import result: %+v", res)
	}

	// Verify live context immediately exposes USysTreePlot and USysTrees views!
	var tpCount, tCount int
	if _, err := vprocore.WithReadSnapshotValue(ctx, service.Projects.Sqlite, func(tx *sql.Tx) (struct{}, error) {
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM USysTreePlot`).Scan(&tpCount); err != nil {
			return struct{}{}, err
		}
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM USysTrees`).Scan(&tCount); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, nil
	}); err != nil {
		t.Fatalf("query live USysTreePlot/USysTrees: %v", err)
	}
	if tpCount != 1 || tCount != 1 {
		t.Fatalf("expected USysTreePlot=1 USysTrees=1, got %d/%d", tpCount, tCount)
	}
}

func TestInspectAndImportAccessStandaloneSUAndHierarchy(t *testing.T) {
	service, state := vprotest.ContextServiceFixture(t)
	ctx := context.Background()

	suCols := []accesstest.ColumnDef{
		accesstest.TextCol("PlotNumber", 7),
		accesstest.TextCol("SiteUnit", 50),
	}
	hierCols := []accesstest.ColumnDef{
		accesstest.LongIntCol("ID"),
		accesstest.TextCol("Name", 50),
		accesstest.LongIntCol("Parent"),
		accesstest.IntCol("Level"),
		accesstest.TextCol("Tag", 20),
	}

	// Standalone Access DB with ZERO _Env tables — ONLY *_SU and *_Hierarchy!
	standalonePath := accesstest.WriteDatabase(t, "standalone_su_hier.accdb", accesstest.DatabaseSpec{
		Format: accesstest.FormatJet4,
		Tables: []accesstest.TableSpec{
			{
				Name:        "CoastClass_SU",
				Description: "VP04",
				Columns:     suCols,
				Rows: [][]accesstest.Cell{
					accesstest.MapRow(suCols, map[string]accesstest.Cell{"PlotNumber": accesstest.TextCell("00337"), "SiteUnit": accesstest.TextCell("CWHvm1/01")}),
					accesstest.MapRow(suCols, map[string]accesstest.Cell{"PlotNumber": accesstest.TextCell("108050"), "SiteUnit": accesstest.TextCell("CWHvm1/05")}),
				},
			},
			{
				Name:        "CoastTree_Hierarchy",
				Description: "VP04",
				Columns:     hierCols,
				Rows: [][]accesstest.Cell{
					accesstest.MapRow(hierCols, map[string]accesstest.Cell{"ID": accesstest.Int32Cell(1), "Name": accesstest.TextCell("CWH"), "Parent": accesstest.Int32Cell(0), "Level": accesstest.Int16Cell(1)}),
					accesstest.MapRow(hierCols, map[string]accesstest.Cell{"ID": accesstest.Int32Cell(2), "Name": accesstest.TextCell("CWHvm1/01"), "Parent": accesstest.Int32Cell(1), "Level": accesstest.Int16Cell(2)}),
				},
			},
		},
	})

	insp, err := InspectAccessDatabase(service, ctx, state.ContextID, standalonePath)
	if err != nil {
		t.Fatalf("InspectAccessDatabase standalone SU/Hierarchy: %v", err)
	}
	if len(insp.Projects) != 0 {
		t.Fatalf("expected 0 projects, got %+v", insp.Projects)
	}
	if len(insp.StandaloneSUs) != 1 || insp.StandaloneSUs[0].Name != "CoastClass" || insp.StandaloneSUs[0].RowCount != 2 {
		t.Fatalf("expected 1 standalone SU with 2 rows, got %+v", insp.StandaloneSUs)
	}
	if len(insp.StandaloneHierarchies) != 1 || insp.StandaloneHierarchies[0].Name != "CoastTree" || insp.StandaloneHierarchies[0].RowCount != 2 {
		t.Fatalf("expected 1 standalone Hierarchy with 2 rows, got %+v", insp.StandaloneHierarchies)
	}

	suDest := filepath.Join(t.TempDir(), "CoastClass_SU.db")
	suRes, err := ImportAccessStandaloneSU(service, ctx, state.ContextID, AccessStandaloneSUImportRequest{
		SourcePath:      standalonePath,
		DestinationPath: suDest,
	})
	if err != nil {
		t.Fatalf("ImportAccessStandaloneSU: %v", err)
	}
	if suRes.TargetSUName != "CoastClass" || suRes.RowCount != 2 || suRes.Description != "VP04" {
		t.Fatalf("unexpected standalone SU import result: %+v", suRes)
	}
	assertSQLiteWAL(t, suDest)
	suSQLInsp, err := vprocore.InspectWorkspaceSQLiteFile(ctx, suDest)
	if err != nil || len(suSQLInsp.SUs) != 1 || !suSQLInsp.SUs[0].Compatible || suSQLInsp.SUs[0].Name != "CoastClass" {
		t.Fatalf("converted standalone SU failed SQLite inspection: %+v (%v)", suSQLInsp, err)
	}
	// Verify leading-zero PlotNumber preserved as TEXT.
	suDB, err := sqlutil.OpenReadOnlyContext(ctx, suDest)
	if err != nil {
		t.Fatal(err)
	}
	defer suDB.Close()
	var pType, suUnit string
	if err := suDB.QueryRowContext(ctx, `SELECT typeof(PlotNumber), SiteUnit FROM "CoastClass_SU" WHERE PlotNumber='00337'`).Scan(&pType, &suUnit); err != nil || pType != "text" || suUnit != "CWHvm1/01" {
		t.Fatalf("expected leading-zero TEXT '00337' -> CWHvm1/01, got type=%q unit=%q (%v)", pType, suUnit, err)
	}

	hierDest := filepath.Join(t.TempDir(), "CoastTree_Hierarchy.db")
	hierRes, err := ImportAccessStandaloneHierarchy(service, ctx, state.ContextID, AccessStandaloneHierarchyImportRequest{
		SourcePath:      standalonePath,
		DestinationPath: hierDest,
	})
	if err != nil {
		t.Fatalf("ImportAccessStandaloneHierarchy: %v", err)
	}
	if hierRes.TargetHierarchyName != "CoastTree" || hierRes.RowCount != 2 || hierRes.Description != "VP04" {
		t.Fatalf("unexpected standalone Hierarchy import result: %+v", hierRes)
	}
	assertSQLiteWAL(t, hierDest)
	hierSQLInsp, err := vprocore.InspectWorkspaceSQLiteFile(ctx, hierDest)
	if err != nil || len(hierSQLInsp.Hierarchies) != 1 || !hierSQLInsp.Hierarchies[0].Compatible || hierSQLInsp.Hierarchies[0].Name != "CoastTree" {
		t.Fatalf("converted standalone Hierarchy failed SQLite inspection: %+v (%v)", hierSQLInsp, err)
	}
}

// TestSIBECRealArchiveMensurationImportOptIn verifies real-world SIBEC mensuration import
// when VPRO_SIBEC_TEST_ACCDB is explicitly provided by the caller (skipped in hermetic CI).
func TestSIBECRealArchiveMensurationImportOptIn(t *testing.T) {
	accdbPath := strings.TrimSpace(os.Getenv("VPRO_SIBEC_TEST_ACCDB"))
	if accdbPath == "" {
		t.Skip("set VPRO_SIBEC_TEST_ACCDB to run opt-in SIBEC mensuration import verification")
	}
	service, state := vprotest.ContextServiceFixture(t)
	ctx := context.Background()

	insp, err := InspectAccessDatabase(service, ctx, state.ContextID, accdbPath)
	if err != nil {
		t.Fatalf("InspectAccessDatabase(SIBEC): %v", err)
	}
	if len(insp.Projects) == 0 {
		t.Fatalf("expected SIBEC project candidate")
	}
	cand := insp.Projects[0]
	suffixes := make([]string, 0, len(cand.Tables))
	for _, ts := range cand.Tables {
		suffixes = append(suffixes, ts.Suffix)
	}
	if !slices.Contains(suffixes, "TreePlot") || !slices.Contains(suffixes, "Trees") {
		t.Fatalf("expected TreePlot and Trees in SIBEC inspection, got %v", suffixes)
	}

	destFile := filepath.Join(t.TempDir(), "SIBECVerify.db")
	res, err := ImportAccessProject(service, ctx, state.ContextID, AccessProjectImportRequest{
		SourcePath:        accdbPath,
		SourceProject:     cand.SourceProject,
		TargetProject:     "SIBECVerify",
		DestinationPath:   destFile,
		ActivateOnSuccess: true,
	})
	if err != nil {
		t.Fatalf("ImportAccessProject(SIBEC): %v", err)
	}

	resBySuffix := map[string]AccessImportTableSummary{}
	for _, ts := range res.Tables {
		resBySuffix[ts.Suffix] = ts
	}
	if resBySuffix["TreePlot"].RowCount != 40 {
		t.Fatalf("expected 40 matched TreePlot rows, got %d", resBySuffix["TreePlot"].RowCount)
	}
	if resBySuffix["Trees"].RowCount != 65 {
		t.Fatalf("expected 65 matched Trees rows, got %d", resBySuffix["Trees"].RowCount)
	}

	var viewTP, viewTrees int
	if _, err := vprocore.WithReadSnapshotValue(ctx, service.Projects.Sqlite, func(tx *sql.Tx) (struct{}, error) {
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM USysTreePlot`).Scan(&viewTP); err != nil {
			return struct{}{}, err
		}
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM USysTrees`).Scan(&viewTrees); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, nil
	}); err != nil {
		t.Fatalf("USysTreePlot/USysTrees view verification failed: %v", err)
	}
	if viewTP != 40 || viewTrees != 65 {
		t.Fatalf("expected USysTreePlot=40 USysTrees=65, got %d/%d", viewTP, viewTrees)
	}
}
