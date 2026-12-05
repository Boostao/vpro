package accesstest

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// WriteSynthVenus5MDB writes a self-contained Jet3 .mdb containing VENUS 5.0 relational tables
// (USysVersion, tblProjectManager, tblPlotData, tblSoil, tblVegMain, tblVegLayer,
// tblVegSpecies, tblOrganicHorizons, tblMineralHorizons) with sample plots and vegetation rows.
func WriteSynthVenus5MDB(t testing.TB) string {
	t.Helper()

	verCols := []ColumnDef{TextCol("Version", 16), TextCol("Beta", 16)}
	projCols := []ColumnDef{TextCol("ProjectID", 20), TextCol("ProjectName", 100), TextCol("PlotQuality", 15)}
	plotCols := []ColumnDef{
		LongIntCol("PlotID"),
		TextCol("ProjectID", 20),
		TextCol("PlotNumber", 7),
		DateTimeCol("Date"),
		TextCol("SiteSurveyor", 30),
		TextCol("Location", 100),
		TextCol("Zone", 4),
		TextCol("SubZone", 8),
		TextCol("SiteSeries", 5),
		DoubleCol("Latitude"),
		DoubleCol("Longitude"),
		IntCol("Elevation"),
		FloatCol("SlopeGradient"),
		IntCol("Aspect"),
		TextCol("MoistureRegime", 3),
		TextCol("NutrientRegime", 2),
		BoolCol("Graviti"),
	}
	soilCols := []ColumnDef{
		LongIntCol("PlotID"),
		TextCol("HumusForm", 4),
		TextCol("SoilClassGroup", 4),
		TextCol("SoilDrainage", 5),
		FloatCol("HumusThickness"),
	}
	vegMainCols := []ColumnDef{
		LongIntCol("PlotID"),
		TextCol("VegSurveyor", 30),
		FloatCol("StrataCoverTree"),
		FloatCol("StrataCoverShrub"),
		FloatCol("StrataCoverHerb"),
		FloatCol("StrataCoverMoss"),
	}
	vegLayerCols := []ColumnDef{
		LongIntCol("VegLayerID"),
		LongIntCol("PlotID"),
		TextCol("Layer", 4),
		FloatCol("Height"),
	}
	vegSppCols := []ColumnDef{
		LongIntCol("VegLayerID"),
		TextCol("Species", 8),
		FloatCol("Cover"),
		FloatCol("Height"),
		TextCol("Collected", 1),
	}
	humusCols := []ColumnDef{
		LongIntCol("PlotID"),
		TextCol("Horizon", 8),
		FloatCol("DepthUpper"),
		FloatCol("DepthLower"),
		FloatCol("pHOrganic"),
	}
	mineralCols := []ColumnDef{
		LongIntCol("PlotID"),
		TextCol("Horizon", 8),
		FloatCol("DepthUpper"),
		FloatCol("DepthLower"),
		TextCol("Texture", 4),
		TextCol("Colour", 14),
		FloatCol("pHMineral"),
	}

	return WriteDatabase(t, "TemplateVENUS5.mdb", DatabaseSpec{
		Format: FormatJet3,
		Tables: []TableSpec{
			{
				Name:    "USysVersion",
				Columns: verCols,
				Rows: [][]Cell{
					MapRow(verCols, map[string]Cell{"Version": TextCell("5.0"), "Beta": TextCell("0")}),
				},
			},
			{
				Name:    "tblProjectManager",
				Columns: projCols,
				Rows: [][]Cell{
					MapRow(projCols, map[string]Cell{
						"ProjectID":   TextCell("V5DEMO"),
						"ProjectName": TextCell("VenusDemo"),
						"PlotQuality": TextCell("G"),
					}),
				},
			},
			{
				Name:    "tblPlotData",
				Columns: plotCols,
				Rows: [][]Cell{
					MapRow(plotCols, map[string]Cell{
						"PlotID":         Int32Cell(1),
						"ProjectID":      TextCell("V5DEMO"),
						"PlotNumber":     TextCell("00337"),
						"Date":           DateTimeCell(time.Date(2008, 7, 12, 0, 0, 0, 0, time.UTC)),
						"SiteSurveyor":   TextCell("FieldCrew"),
						"Location":       TextCell("Coastal Benchmark"),
						"Zone":           TextCell("CWH"),
						"SubZone":        TextCell("vm1"),
						"SiteSeries":     TextCell("01"),
						"Latitude":       Float64Cell(48.4284),
						"Longitude":      Float64Cell(-123.3656),
						"Elevation":      Int16Cell(310),
						"SlopeGradient":  Float32Cell(12.0),
						"Aspect":         Int16Cell(180),
						"MoistureRegime": TextCell("4"),
						"NutrientRegime": TextCell("C"),
						"Graviti":        BoolCell(false),
					}),
					MapRow(plotCols, map[string]Cell{
						"PlotID":         Int32Cell(2),
						"ProjectID":      TextCell("V5DEMO"),
						"PlotNumber":     TextCell("108050"),
						"Date":           DateTimeCell(time.Date(2008, 8, 5, 0, 0, 0, 0, time.UTC)),
						"SiteSurveyor":   TextCell("FieldCrew"),
						"Location":       TextCell("Interior Benchmark"),
						"Zone":           TextCell("SBS"),
						"SubZone":        TextCell("mk1"),
						"SiteSeries":     TextCell("01"),
						"Latitude":       Float64Cell(53.9171),
						"Longitude":      Float64Cell(-122.7497),
						"Elevation":      Int16Cell(760),
						"SlopeGradient":  Float32Cell(6.0),
						"Aspect":         Int16Cell(90),
						"MoistureRegime": TextCell("4"),
						"NutrientRegime": TextCell("C"),
						"Graviti":        BoolCell(false),
					}),
				},
			},
			{
				Name:    "tblSoil",
				Columns: soilCols,
				Rows: [][]Cell{
					MapRow(soilCols, map[string]Cell{
						"PlotID": Int32Cell(1), "HumusForm": TextCell("HR"), "SoilClassGroup": TextCell("P"),
						"SoilDrainage": TextCell("W"), "HumusThickness": Float32Cell(8.0),
					}),
					MapRow(soilCols, map[string]Cell{
						"PlotID": Int32Cell(2), "HumusForm": TextCell("MR"), "SoilClassGroup": TextCell("L"),
						"SoilDrainage": TextCell("M"), "HumusThickness": Float32Cell(5.0),
					}),
				},
			},
			{
				Name:    "tblVegMain",
				Columns: vegMainCols,
				Rows: [][]Cell{
					MapRow(vegMainCols, map[string]Cell{
						"PlotID": Int32Cell(1), "VegSurveyor": TextCell("FieldCrew"),
						"StrataCoverTree": Float32Cell(60.0), "StrataCoverShrub": Float32Cell(25.0),
						"StrataCoverHerb": Float32Cell(15.0), "StrataCoverMoss": Float32Cell(40.0),
					}),
					MapRow(vegMainCols, map[string]Cell{
						"PlotID": Int32Cell(2), "VegSurveyor": TextCell("FieldCrew"),
						"StrataCoverTree": Float32Cell(50.0), "StrataCoverShrub": Float32Cell(20.0),
						"StrataCoverHerb": Float32Cell(30.0), "StrataCoverMoss": Float32Cell(55.0),
					}),
				},
			},
			{
				Name:    "tblVegLayer",
				Columns: vegLayerCols,
				Rows: [][]Cell{
					MapRow(vegLayerCols, map[string]Cell{"VegLayerID": Int32Cell(10), "PlotID": Int32Cell(1), "Layer": TextCell("1"), "Height": Float32Cell(36.0)}),
					MapRow(vegLayerCols, map[string]Cell{"VegLayerID": Int32Cell(11), "PlotID": Int32Cell(1), "Layer": TextCell("5"), "Height": Float32Cell(1.5)}),
					MapRow(vegLayerCols, map[string]Cell{"VegLayerID": Int32Cell(12), "PlotID": Int32Cell(2), "Layer": TextCell("1"), "Height": Float32Cell(26.0)}),
				},
			},
			{
				Name:    "tblVegSpecies",
				Columns: vegSppCols,
				Rows: [][]Cell{
					MapRow(vegSppCols, map[string]Cell{"VegLayerID": Int32Cell(10), "Species": TextCell("TSUGHET"), "Cover": Float32Cell(45.0), "Height": Float32Cell(36.0)}),
					MapRow(vegSppCols, map[string]Cell{"VegLayerID": Int32Cell(11), "Species": TextCell("GAULSHA"), "Cover": Float32Cell(25.0), "Height": Float32Cell(1.5)}),
					MapRow(vegSppCols, map[string]Cell{"VegLayerID": Int32Cell(12), "Species": TextCell("PICEENG"), "Cover": Float32Cell(40.0), "Height": Float32Cell(26.0), "Collected": TextCell("Y")}),
				},
			},
			{
				Name:    "tblOrganicHorizons",
				Columns: humusCols,
				Rows: [][]Cell{
					MapRow(humusCols, map[string]Cell{"PlotID": Int32Cell(1), "Horizon": TextCell("Fm"), "DepthUpper": Float32Cell(6.0), "DepthLower": Float32Cell(0.0), "pHOrganic": Float32Cell(4.2)}),
					MapRow(humusCols, map[string]Cell{"PlotID": Int32Cell(2), "Horizon": TextCell("Fh"), "DepthUpper": Float32Cell(5.0), "DepthLower": Float32Cell(0.0), "pHOrganic": Float32Cell(4.5)}),
				},
			},
			{
				Name:    "tblMineralHorizons",
				Columns: mineralCols,
				Rows: [][]Cell{
					MapRow(mineralCols, map[string]Cell{"PlotID": Int32Cell(1), "Horizon": TextCell("Bf"), "DepthUpper": Float32Cell(0.0), "DepthLower": Float32Cell(30.0), "Texture": TextCell("SL"), "Colour": TextCell("7.5YR 4/4"), "pHMineral": Float32Cell(5.2)}),
					MapRow(mineralCols, map[string]Cell{"PlotID": Int32Cell(2), "Horizon": TextCell("Bm"), "DepthUpper": Float32Cell(0.0), "DepthLower": Float32Cell(35.0), "Texture": TextCell("SiL"), "Colour": TextCell("10YR 5/4"), "pHMineral": Float32Cell(5.5)}),
				},
			},
		},
	})
}

// WriteSynthMensurationACCDB writes a standalone tree-only Jet4/ACE .accdb containing ONLY
// <projectName>_TreePlot and <projectName>_Trees (no _Env table), with leading-zero plot
// "0002801" (Zone="CWH", CruisePlot=true), a malformed legacy date row that deterministically
// triggers row quarantine across Linux/macOS/Windows, and a second valid row ("0002803").
func WriteSynthMensurationACCDB(t testing.TB, projectName string) string {
	t.Helper()
	if strings.TrimSpace(projectName) == "" {
		projectName = "SIBEC_Synth"
	}

	treePlotCols := []ColumnDef{
		TextCol("PlotNumber", 7),
		TextCol("SubPlot", 30),
		LongIntCol("MeasurementID"),
		TextCol("MensurationID", 50),
		TextCol("Zone", 10),
		TextCol("SubZone", 15),
		TextCol("FIZ", 2),
		TextCol("TreeSurveyor", 30),
		DateTimeCol("Date"),
		BoolCol("CruisePlot"),
		BoolCol("CWDPlot"),
		BoolCol("WildlifePlot"),
		BoolCol("InformalPlot"),
		BoolCol("SiteIndexPlot"),
		FloatCol("BAF"),
		FloatCol("DBHLimit"),
		IntCol("StandAge"),
		FloatCol("PlotSize"),
		TextCol("SeralStage", 20),
		TextCol("FSRegionDistrict", 7),
		TextCol("Location", 100),
		TextCol("BECSiteUnit", 100),
		IntCol("StandAgeVPro"),
		TextCol("SiteSeries", 5),
		MemoCol("Comment"),
		TextCol("DataSource", 50),
	}

	// Row 2 encodes an out-of-range pre-year-100 Access serial date (-657500 < -657434),
	// triggering libmdb's GO_MDB_ERROR_ROW quarantine deterministically on Linux, macOS, and Windows.
	treePlotRows := [][]Cell{
		MapRow(treePlotCols, map[string]Cell{
			"PlotNumber":       TextCell("0002801"),
			"SubPlot":          TextCell("1"),
			"MeasurementID":    Int32Cell(1),
			"MensurationID":    TextCell("M-0002801-1"),
			"Zone":             TextCell("CWH"),
			"SubZone":          TextCell("vm1"),
			"FIZ":              TextCell("B"),
			"TreeSurveyor":     TextCell("FieldCrew"),
			"Date":             DateTimeCell(time.Date(2000, 9, 19, 0, 0, 0, 0, time.UTC)),
			"CruisePlot":       BoolCell(true),
			"CWDPlot":          BoolCell(false),
			"WildlifePlot":     BoolCell(false),
			"InformalPlot":     BoolCell(false),
			"SiteIndexPlot":    BoolCell(true),
			"BAF":              Float32Cell(8.0),
			"DBHLimit":         Float32Cell(7.5),
			"StandAge":         Int16Cell(120),
			"PlotSize":         Float32Cell(400.0),
			"FSRegionDistrict": TextCell("RWC.DSI"),
			"Location":         TextCell("Coastal Mensuration Plot"),
			"BECSiteUnit":      TextCell("CWHvm1/01"),
			"StandAgeVPro":     Int16Cell(120),
			"SiteSeries":       TextCell("01"),
			"Comment":          MemoCell("Valid leading-zero mensuration plot"),
			"DataSource":       TextCell("SIBEC"),
		}),
		MapRow(treePlotCols, map[string]Cell{
			"PlotNumber":    TextCell("0002802"),
			"SubPlot":       TextCell("1"),
			"MeasurementID": Int32Cell(1),
			"MensurationID": TextCell("M-0002802-1"),
			"Zone":          TextCell("ICH"),
			"SubZone":       TextCell("mw2"),
			"Date":          RawDateTimeCell(-657500.0),
			"CruisePlot":    BoolCell(false),
			"SiteIndexPlot": BoolCell(true),
			"Comment":       MemoCell("Malformed legacy date row for quarantine coverage"),
		}),
		MapRow(treePlotCols, map[string]Cell{
			"PlotNumber":       TextCell("0002803"),
			"SubPlot":          TextCell("1"),
			"MeasurementID":    Int32Cell(1),
			"MensurationID":    TextCell("M-0002803-1"),
			"Zone":             TextCell("SBS"),
			"SubZone":          TextCell("mk1"),
			"FIZ":              TextCell("I"),
			"TreeSurveyor":     TextCell("FieldCrew"),
			"Date":             DateTimeCell(time.Date(2001, 8, 15, 0, 0, 0, 0, time.UTC)),
			"CruisePlot":       BoolCell(false),
			"CWDPlot":          BoolCell(true),
			"WildlifePlot":     BoolCell(false),
			"InformalPlot":     BoolCell(false),
			"SiteIndexPlot":    BoolCell(true),
			"BAF":              Float32Cell(6.0),
			"DBHLimit":         Float32Cell(7.5),
			"StandAge":         Int16Cell(95),
			"PlotSize":         Float32Cell(400.0),
			"FSRegionDistrict": TextCell("ROM.DPG"),
			"Location":         TextCell("Interior Mensuration Plot"),
			"BECSiteUnit":      TextCell("SBSmk1/01"),
			"StandAgeVPro":     Int16Cell(95),
			"SiteSeries":       TextCell("01"),
			"Comment":          MemoCell("Second valid mensuration plot after quarantined row"),
			"DataSource":       TextCell("SIBEC"),
		}),
	}

	treesCols := []ColumnDef{
		TextCol("PlotNumber", 7),
		TextCol("SubPlot", 30),
		LongIntCol("MeasurementID"),
		IntCol("TreeNum"),
		TextCol("TreeSpp", 3),
		FloatCol("DBH"),
		FloatCol("DBHClass"),
		FloatCol("TotalHtCalc"),
		FloatCol("HeightClass"),
		IntCol("CountAge"),
		FloatCol("CountHT"),
		IntCol("TotalAge"),
		TextCol("AgeNote", 50),
		IntCol("TreeHealth"),
		TextCol("TreeOrigin", 1),
		TextCol("CrownClass", 1),
		FloatCol("Ht2LiveCrown"),
		TextCol("LiveDead", 10),
		FloatCol("CuVolume"),
		FloatCol("SPH"),
		FloatCol("BasalArea"),
		LongIntCol("SiteIndexID"),
		FloatCol("SiteIndex"),
		FloatCol("SiteIndex24"),
		FloatCol("SI50"),
		MemoCol("TreeNotes"),
	}

	treesRows := [][]Cell{
		MapRow(treesCols, map[string]Cell{
			"PlotNumber":    TextCell("0002801"),
			"SubPlot":       TextCell("1"),
			"MeasurementID": Int32Cell(1),
			"TreeNum":       Int16Cell(1),
			"TreeSpp":       TextCell("Hw"),
			"DBH":           Float32Cell(42.5),
			"TotalHtCalc":   Float32Cell(34.2),
			"CountAge":      Int16Cell(110),
			"TotalAge":      Int16Cell(118),
			"CrownClass":    TextCell("D"),
			"LiveDead":      TextCell("L"),
			"BasalArea":     Float32Cell(0.1419),
			"SI50":          Float32Cell(26.4),
		}),
		MapRow(treesCols, map[string]Cell{
			"PlotNumber":    TextCell("0002801"),
			"SubPlot":       TextCell("1"),
			"MeasurementID": Int32Cell(1),
			"TreeNum":       Int16Cell(2),
			"TreeSpp":       TextCell("Cw"),
			"DBH":           Float32Cell(51.0),
			"TotalHtCalc":   Float32Cell(36.8),
			"CountAge":      Int16Cell(115),
			"TotalAge":      Int16Cell(124),
			"CrownClass":    TextCell("C"),
			"LiveDead":      TextCell("L"),
			"BasalArea":     Float32Cell(0.2043),
			"SI50":          Float32Cell(24.8),
		}),
		MapRow(treesCols, map[string]Cell{
			"PlotNumber":    TextCell("0002803"),
			"SubPlot":       TextCell("1"),
			"MeasurementID": Int32Cell(1),
			"TreeNum":       Int16Cell(1),
			"TreeSpp":       TextCell("Pl"),
			"DBH":           Float32Cell(24.6),
			"TotalHtCalc":   Float32Cell(21.5),
			"CountAge":      Int16Cell(88),
			"TotalAge":      Int16Cell(95),
			"CrownClass":    TextCell("D"),
			"LiveDead":      TextCell("L"),
			"BasalArea":     Float32Cell(0.0475),
			"SI50":          Float32Cell(21.2),
		}),
	}

	return WriteDatabase(t, fmt.Sprintf("%s_Mensuration.accdb", projectName), DatabaseSpec{
		Format: FormatJet4,
		Tables: []TableSpec{
			{Name: projectName + "_TreePlot", Description: "VP08", Columns: treePlotCols, Rows: treePlotRows},
			{Name: projectName + "_Trees", Description: "VP08", Columns: treesCols, Rows: treesRows},
		},
	})
}
