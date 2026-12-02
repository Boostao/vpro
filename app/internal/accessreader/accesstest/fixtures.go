package accesstest

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// VP08Options configures optional tables and extra rows emitted by WriteSynthVP08Project.
type VP08Options struct {
	// IncludeCompanions adds <P>_Hierarchy (VP04), <P>_Lump (VP05),
	// <P>_Profile (VP05), and <P>_SU (VP04) companion tables.
	IncludeCompanions bool
	// IncludeOrphanVeg adds a <P>_Veg row whose PlotNumber ("99999") is absent from <P>_Env.
	IncludeOrphanVeg bool
	// ExtraVegRows appends N extra valid <P>_Veg rows (useful for streaming progress and cancellation tests).
	ExtraVegRows int
}

// WriteSynthVP08Project writes a self-contained Jet4/ACE .accdb project containing all 8
// VP08 tables (_Env, _Admin, _Veg, _Humus, _Mineral, _Other, _Audit, _Metadata) with
// Description="VP08", leading-zero plot "00337" and plot "108050", and optional companions,
// orphan veg rows, or extra veg rows.
func WriteSynthVP08Project(t testing.TB, projectName string, opts VP08Options) string {
	t.Helper()
	if strings.TrimSpace(projectName) == "" {
		projectName = "Sample"
	}

	envCols := vp08EnvColumns()
	envRows := [][]Cell{
		MapRow(envCols, map[string]Cell{
			"PlotNumber":             TextCell("00337"),
			"FieldNumber":            TextCell("F00337"),
			"ProjectID":              TextCell(projectName),
			"FSRegionDistrict":       TextCell("RWC.DSI"),
			"Date":                   DateTimeCell(time.Date(2019, 7, 15, 0, 0, 0, 0, time.UTC)),
			"SiteSurveyor":           TextCell("FieldCrew"),
			"PlotRepresenting":       TextCell("Mature coastal western hemlock stand"),
			"Location":               TextCell("Vancouver Island"),
			"Ecosection":             TextCell("NAL"),
			"NtsMapSheet":            TextCell("092B/06"),
			"Longitude":              Float64Cell(-123.3656),
			"Latitude":               Float64Cell(48.4284),
			"UTMZone":                TextCell("10"),
			"UTMEasting":             Float32Cell(472950),
			"UTMNorthing":            Float32Cell(5363900),
			"Zone":                   TextCell("CWH"),
			"SubZone":                TextCell("vm1"),
			"SiteSeries":             TextCell("01"),
			"MoistureRegime":         TextCell("4"),
			"NutrientRegime":         TextCell("C"),
			"SuccessionalStatus":     TextCell("CM"),
			"StructuralStage":        TextCell("6"),
			"StandAge":               Int16Cell(140),
			"Elevation":              Int16Cell(320),
			"SlopeGradient":          Float32Cell(15.0),
			"Aspect":                 Int16Cell(180),
			"MesoSlopePosition":      TextCell("MD"),
			"SurfaceShape":           TextCell("ST"),
			"SubstrateDecWood":       Float32Cell(12.0),
			"SubstrateBedRock":       Float32Cell(0.0),
			"SubstrateRocks":         Float32Cell(3.0),
			"SubstrateMineralSoil":   Float32Cell(5.0),
			"SubstrateOrganicMatter": Float32Cell(80.0),
			"SubstrateWater":         Float32Cell(0.0),
			"SiteNotes":              MemoCell("Synthetic VP08 coastal plot 00337"),
			"SoilSurveyor":           TextCell("FieldCrew"),
			"SoilClassSubGroup":      TextCell("O.HFP"),
			"SoilClassGroup":         TextCell("P"),
			"HumusForm":              TextCell("HR"),
			"SoilNotes":              MemoCell("Well-drained podzol"),
			"VegSurveyor":            TextCell("FieldCrew"),
			"StrataCoverTree":        Float32Cell(65.0),
			"StrataCoverShrub":       Float32Cell(30.0),
			"StrataCoverHerb":        Float32Cell(20.0),
			"StrataCoverMoss":        Float32Cell(45.0),
			"VegNotes":               MemoCell("Complete species list"),
			"SpeciesListComplete":    BoolCell(true),
			"Flag":                   BoolCell(false),
			"SV_PolygonNumber":       TextCell("POLY-001"),
			"SV_FloodPlain":          BoolCell(false),
		}),
		MapRow(envCols, map[string]Cell{
			"PlotNumber":             TextCell("108050"),
			"FieldNumber":            TextCell("F108050"),
			"ProjectID":              TextCell(projectName),
			"FSRegionDistrict":       TextCell("ROM.DPG"),
			"Date":                   DateTimeCell(time.Date(2019, 8, 22, 0, 0, 0, 0, time.UTC)),
			"SiteSurveyor":           TextCell("FieldCrew"),
			"PlotRepresenting":       TextCell("Sub-boreal spruce upland stand"),
			"Location":               TextCell("Central Interior"),
			"Ecosection":             TextCell("NUL"),
			"NtsMapSheet":            TextCell("093G/15"),
			"Longitude":              Float64Cell(-122.7497),
			"Latitude":               Float64Cell(53.9171),
			"UTMZone":                TextCell("10"),
			"UTMEasting":             Float32Cell(516420),
			"UTMNorthing":            Float32Cell(5974120),
			"Zone":                   TextCell("SBS"),
			"SubZone":                TextCell("mk1"),
			"SiteSeries":             TextCell("01"),
			"MoistureRegime":         TextCell("4"),
			"NutrientRegime":         TextCell("C"),
			"SuccessionalStatus":     TextCell("MC"),
			"StructuralStage":        TextCell("5"),
			"StandAge":               Int16Cell(95),
			"Elevation":              Int16Cell(780),
			"SlopeGradient":          Float32Cell(8.0),
			"Aspect":                 Int16Cell(90),
			"MesoSlopePosition":      TextCell("UP"),
			"SurfaceShape":           TextCell("CV"),
			"SubstrateDecWood":       Float32Cell(8.0),
			"SubstrateBedRock":       Float32Cell(0.0),
			"SubstrateRocks":         Float32Cell(2.0),
			"SubstrateMineralSoil":   Float32Cell(5.0),
			"SubstrateOrganicMatter": Float32Cell(85.0),
			"SubstrateWater":         Float32Cell(0.0),
			"SiteNotes":              MemoCell("Synthetic VP08 interior plot 108050"),
			"SoilSurveyor":           TextCell("FieldCrew"),
			"SoilClassSubGroup":      TextCell("BR.GL"),
			"SoilClassGroup":         TextCell("L"),
			"HumusForm":              TextCell("MR"),
			"SoilNotes":              MemoCell("Moderately well-drained luvisol"),
			"VegSurveyor":            TextCell("FieldCrew"),
			"StrataCoverTree":        Float32Cell(55.0),
			"StrataCoverShrub":       Float32Cell(25.0),
			"StrataCoverHerb":        Float32Cell(35.0),
			"StrataCoverMoss":        Float32Cell(60.0),
			"VegNotes":               MemoCell("Representative interior moss carpet"),
			"SpeciesListComplete":    BoolCell(false),
			"Flag":                   BoolCell(true),
			"SV_PolygonNumber":       TextCell("POLY-002"),
			"SV_FloodPlain":          BoolCell(true),
			"ActiveLayerDepth":       Float32Cell(45.5),
		}),
	}

	adminCols := vp08AdminColumns()
	adminRows := [][]Cell{
		MapRow(adminCols, map[string]Cell{
			"Plot":                   TextCell("00337"),
			"StartDate":              Int16Cell(2019),
			"PlotType":               TextCell("4"),
			"PlotSize":               Float32Cell(400.0),
			"ProvinceStateTerritory": TextCell("BC"),
			"SitePlotQuality":        TextCell("G"),
			"VegPlotQuality":         TextCell("G"),
			"SoilPlotQuality":        TextCell("G"),
			"UpdatedFromCards":       BoolCell(true),
			"EnteredBy":              TextCell("FieldCrew"),
			"UserSiteUnit":           TextCell("CWHvm1/01"),
			"BECSiteUnit":            TextCell("CWHvm1/01"),
			"SiteUnitShortName":      TextCell("HwBa - Blueberry"),
			"SiteUnitLongName":       TextCell("Tsuga heterophylla - Abies amabilis - Vaccinium"),
			"OfficeNotes":            MemoCell("Verified QA pass"),
			"HumusThickness":         Float32Cell(8.0),
			"GIS_BGC":                TextCell("CWHvm1"),
			"GIS_BGC_VER":            Int16Cell(13),
			"BEC_Use":                TextCell("Y"),
			"StrataCoverTotal":       Float32Cell(90.0),
		}),
		MapRow(adminCols, map[string]Cell{
			"Plot":                   TextCell("108050"),
			"StartDate":              Int16Cell(2019),
			"PlotType":               TextCell("4"),
			"PlotSize":               Float32Cell(400.0),
			"ProvinceStateTerritory": TextCell("BC"),
			"SitePlotQuality":        TextCell("M"),
			"VegPlotQuality":         TextCell("G"),
			"SoilPlotQuality":        TextCell("M"),
			"UpdatedFromCards":       BoolCell(false),
			"EnteredBy":              TextCell("FieldCrew"),
			"UserSiteUnit":           TextCell("SBSmk1/01"),
			"BECSiteUnit":            TextCell("SBSmk1/01"),
			"SiteUnitShortName":      TextCell("Sxw - Huckleberry - Highbush-cranberry"),
			"SiteUnitLongName":       TextCell("Picea engelmannii x glauca - Vaccinium membranaceum"),
			"OfficeNotes":            MemoCell("Standard plot"),
			"HumusThickness":         Float32Cell(6.0),
			"GIS_BGC":                TextCell("SBSmk1"),
			"GIS_BGC_VER":            Int16Cell(13),
			"BEC_Use":                TextCell("Y"),
			"StrataCoverTotal":       Float32Cell(85.0),
		}),
	}

	vegCols := vp08VegColumns()
	vegRows := [][]Cell{
		MapRow(vegCols, map[string]Cell{
			"PlotNumber": TextCell("00337"),
			"Species":    TextCell("TSUGHET"),
			"Cover1":     Float32Cell(45.0),
			"Height1":    Float32Cell(38.0),
			"TotalA":     Float32Cell(45.0),
			"Flag":       BoolCell(false),
			"ID":         Int32Cell(1),
		}),
		MapRow(vegCols, map[string]Cell{
			"PlotNumber": TextCell("00337"),
			"Species":    TextCell("THUJPLI"),
			"Cover2":     Float32Cell(20.0),
			"Height2":    Float32Cell(32.0),
			"TotalA":     Float32Cell(20.0),
			"Flag":       BoolCell(true),
			"ID":         Int32Cell(2),
		}),
		MapRow(vegCols, map[string]Cell{
			"PlotNumber": TextCell("00337"),
			"Species":    TextCell("GAULSHA"),
			"Cover5":     Float32Cell(30.0),
			"Height5":    Float32Cell(1.2),
			"TotalB":     Float32Cell(30.0),
			"Flag":       BoolCell(false),
			"ID":         Int32Cell(3),
		}),
		MapRow(vegCols, map[string]Cell{
			"PlotNumber": TextCell("108050"),
			"Species":    TextCell("PICEENG"),
			"Cover1":     Float32Cell(40.0),
			"Height1":    Float32Cell(28.0),
			"Cover6":     Float32Cell(5.0),
			"Cover7":     Float32Cell(35.0),
			"Flag":       BoolCell(false),
			"ID":         Int32Cell(4),
		}),
	}
	nextVegID := int32(5)
	if opts.IncludeOrphanVeg {
		vegRows = append(vegRows, MapRow(vegCols, map[string]Cell{
			"PlotNumber": TextCell("99999"),
			"Species":    TextCell("PSEUMEN"),
			"Cover1":     Float32Cell(15.0),
			"Flag":       BoolCell(false),
			"ID":         Int32Cell(nextVegID),
		}))
		nextVegID++
	}
	if opts.ExtraVegRows > 0 {
		speciesPool := []string{"PSEUMEN", "ABIEAMA", "VACCMEM", "CORNCAN", "HYLOSPL", "PLEUSCH", "LINNBOR", "POLYMUN"}
		plots := []string{"00337", "108050"}
		for i := 0; i < opts.ExtraVegRows; i++ {
			vegRows = append(vegRows, MapRow(vegCols, map[string]Cell{
				"PlotNumber": TextCell(plots[i%len(plots)]),
				"Species":    TextCell(speciesPool[i%len(speciesPool)]),
				"Cover6":     Float32Cell(float32(1 + (i % 40))),
				"Flag":       BoolCell(false),
				"ID":         Int32Cell(nextVegID),
			}))
			nextVegID++
		}
	}

	humusCols := legacyHumusColumns()
	humusRows := defaultHumusRows(humusCols)

	mineralCols := legacyMineralColumns()
	mineralRows := defaultMineralRows(mineralCols)

	otherCols := legacyOtherColumns()
	otherRows := defaultOtherRows(otherCols)

	auditCols := vp08AuditColumns()
	auditRows := defaultAuditRowsWithProject(auditCols, projectName)

	metaCols := vp08MetadataColumns()
	metaRows := [][]Cell{
		MapRow(metaCols, map[string]Cell{
			"ProjectID":          TextCell(projectName),
			"StartDate":          Int16Cell(2019),
			"EndDate":            Int16Cell(2019),
			"ProjectTitle":       TextCell(projectName + " Synthetic VP08"),
			"CoordinatingAgency": TextCell("BC Ministry of Forests"),
			"NumberOfFS882Plots": Int32Cell(2),
			"ProjectType":        TextCell("BEC"),
			"VegCoverMethod":     TextCell("1"),
			"Datum":              TextCell("2"),
			"DateLastEdited":     DateTimeCell(time.Date(2019, 9, 1, 12, 0, 0, 0, time.UTC)),
			"Notes":              MemoCell("Synthetic VP08 project metadata"),
			"ID":                 Int32Cell(1),
		}),
	}

	tables := []TableSpec{
		{Name: projectName + "_Env", Description: "VP08", Columns: envCols, Rows: envRows},
		{Name: projectName + "_Admin", Description: "VP08", Columns: adminCols, Rows: adminRows},
		{Name: projectName + "_Veg", Description: "VP08", Columns: vegCols, Rows: vegRows},
		{Name: projectName + "_Humus", Description: "VP08", Columns: humusCols, Rows: humusRows},
		{Name: projectName + "_Mineral", Description: "VP08", Columns: mineralCols, Rows: mineralRows},
		{Name: projectName + "_Other", Description: "VP08", Columns: otherCols, Rows: otherRows},
		{Name: projectName + "_Audit", Description: "VP08", Columns: auditCols, Rows: auditRows},
		{Name: projectName + "_Metadata", Description: "VP08", Columns: metaCols, Rows: metaRows},
	}

	if opts.IncludeCompanions {
		hierCols := []ColumnDef{
			LongIntCol("ID"),
			TextCol("Name", 100),
			LongIntCol("Parent"),
			IntCol("Level"),
			TextCol("Tag", 20),
			TextCol("MyOrder", 20),
			IntCol("ChildID"),
			IntCol("StartChild"),
			IntCol("LastChild"),
			BoolCol("Flag"),
		}
		hierRows := [][]Cell{
			MapRow(hierCols, map[string]Cell{"ID": Int32Cell(1), "Name": TextCell("CWHvm1"), "Level": Int16Cell(1), "Flag": BoolCell(false)}),
			MapRow(hierCols, map[string]Cell{"ID": Int32Cell(2), "Name": TextCell("~CWHvm1/01"), "Parent": Int32Cell(1), "Level": Int16Cell(2), "Flag": BoolCell(false)}),
			MapRow(hierCols, map[string]Cell{"ID": Int32Cell(3), "Name": TextCell("SBSmk1"), "Level": Int16Cell(1), "Flag": BoolCell(false)}),
			MapRow(hierCols, map[string]Cell{"ID": Int32Cell(4), "Name": TextCell("SBSmk1/01"), "Parent": Int32Cell(3), "Level": Int16Cell(2), "Flag": BoolCell(false)}),
		}

		lumpCols := []ColumnDef{
			TextCol("LumpCode", 16),
			TextCol("SppCode", 8),
			BoolCol("Use"),
		}
		lumpRows := [][]Cell{
			MapRow(lumpCols, map[string]Cell{"LumpCode": TextCell("TSUG_GRP"), "SppCode": TextCell("TSUGHET"), "Use": BoolCell(true)}),
			MapRow(lumpCols, map[string]Cell{"LumpCode": TextCell("TSUG_GRP"), "SppCode": TextCell("TSUGMER"), "Use": BoolCell(true)}),
		}

		profileCols := []ColumnDef{
			IntCol("Order"),
			TextCol("Table", 30),
			TextCol("Field", 50),
			TextCol("Operator", 10),
			TextCol("Layer", 10),
			TextCol("Species", 8),
			TextCol("Criteria", 100),
			TextCol("Operation", 10),
			LongIntCol("PlotCount"),
		}
		profileRows := [][]Cell{
			MapRow(profileCols, map[string]Cell{
				"Order":     Int16Cell(1),
				"Table":     TextCell("Env"),
				"Field":     TextCell("Zone"),
				"Operator":  TextCell("="),
				"Criteria":  TextCell("CWH"),
				"Operation": TextCell("AND"),
				"PlotCount": Int32Cell(1),
			}),
		}

		suCols := []ColumnDef{
			TextCol("PlotNumber", 7),
			TextCol("SiteUnit", 50),
		}
		suRows := [][]Cell{
			MapRow(suCols, map[string]Cell{"PlotNumber": TextCell("00337"), "SiteUnit": TextCell("CWHvm1/01")}),
			MapRow(suCols, map[string]Cell{"PlotNumber": TextCell("108050"), "SiteUnit": TextCell("SBSmk1/01")}),
		}

		tables = append(tables,
			TableSpec{Name: projectName + "_Hierarchy", Description: "VP04", Columns: hierCols, Rows: hierRows},
			TableSpec{Name: projectName + "_Lump", Description: "VP05", Columns: lumpCols, Rows: lumpRows},
			TableSpec{Name: projectName + "_Profile", Description: "VP05", Columns: profileCols, Rows: profileRows},
			TableSpec{Name: projectName + "_SU", Description: "VP04", Columns: suCols, Rows: suRows},
		)
	}

	return WriteDatabase(t, projectName+"_VP08.accdb", DatabaseSpec{
		Format: FormatJet4,
		Tables: tables,
	})
}

// WriteSynthVP07Project writes a self-contained Jet4/ACE .accdb containing 7 VP07 (VPro 15)
// tables (Description="VP07"), VPro15 Env columns (PolygonNumber -> SV_PolygonNumber,
// ActiveLayerDepth, Admin split columns), and 3 _Audit rows.
func WriteSynthVP07Project(t testing.TB, projectName string) string {
	t.Helper()
	if strings.TrimSpace(projectName) == "" {
		projectName = "VPro15"
	}

	envCols := vp07EnvColumns()
	envRows := [][]Cell{
		MapRow(envCols, map[string]Cell{
			"PlotNumber":             TextCell("00337"),
			"FieldNumber":            TextCell("F00337"),
			"ProjectID":              TextCell(projectName),
			"FSRegionDistrict":       TextCell("RWC.DSI"),
			"Date":                   DateTimeCell(time.Date(2015, 7, 10, 0, 0, 0, 0, time.UTC)),
			"SiteSurveyor":           TextCell("FieldCrew"),
			"Location":               TextCell("Vancouver Island"),
			"Ecosection":             TextCell("NAL"),
			"Longitude":              Float64Cell(-123.3656),
			"Latitude":               Float64Cell(48.4284),
			"Zone":                   TextCell("CWH"),
			"SubZone":                TextCell("vm1"),
			"SiteSeries":             TextCell("01"),
			"Elevation":              Int16Cell(320),
			"SlopeGradient":          Float32Cell(15.0),
			"Aspect":                 Int16Cell(180),
			"StrataCoverTree":        Float32Cell(65.0),
			"StrataCoverShrub":       Float32Cell(30.0),
			"StrataCoverHerb":        Float32Cell(20.0),
			"StrataCoverMoss":        Float32Cell(45.0),
			"SpeciesListComplete":    BoolCell(true),
			"Flag":                   BoolCell(false),
			"PolygonNumber":          TextCell("POLY-1501"),
			"FloodPlain":             BoolCell(false),
			"StandAgeEstMeas":        TextCell("M"),
			"StandHeight":            Float32Cell(38.0),
			"StandHeightEstMeas":     TextCell("M"),
			"CanopyComposition":      TextCell("Hw7Cw3"),
			"SoilDepth":              Float32Cell(65.0),
			"RootZoneTexture":        TextCell("SL"),
			"PercentCoarseFrags":     Float32Cell(20.0),
			"ActiveLayerDepth":       Float32Cell(55.0),
			"StartDate":              Int16Cell(2015),
			"PlotType":               TextCell("4"),
			"PlotSize":               Float32Cell(400.0),
			"ProvinceStateTerritory": TextCell("BC"),
			"SitePlotQuality":        TextCell("G"),
			"VegPlotQuality":         TextCell("G"),
			"SoilPlotQuality":        TextCell("G"),
			"UpdatedFromCards":       BoolCell(true),
			"EnteredBy":              TextCell("FieldCrew"),
			"UserSiteUnit":           TextCell("CWHvm1/01"),
			"BECSiteUnit":            TextCell("CWHvm1/01"),
			"HumusThickness":         Float32Cell(8.0),
			"GIS_BGC":                TextCell("CWHvm1"),
			"GIS_BGC_ver":            Int16Cell(10),
			"StrataCoverTotal":       Float32Cell(90.0),
		}),
		MapRow(envCols, map[string]Cell{
			"PlotNumber":             TextCell("108050"),
			"FieldNumber":            TextCell("F108050"),
			"ProjectID":              TextCell(projectName),
			"FSRegionDistrict":       TextCell("ROM.DPG"),
			"Date":                   DateTimeCell(time.Date(2015, 8, 14, 0, 0, 0, 0, time.UTC)),
			"SiteSurveyor":           TextCell("FieldCrew"),
			"Location":               TextCell("Central Interior"),
			"Ecosection":             TextCell("NUL"),
			"Longitude":              Float64Cell(-122.7497),
			"Latitude":               Float64Cell(53.9171),
			"Zone":                   TextCell("SBS"),
			"SubZone":                TextCell("mk1"),
			"SiteSeries":             TextCell("01"),
			"Elevation":              Int16Cell(780),
			"SlopeGradient":          Float32Cell(8.0),
			"Aspect":                 Int16Cell(90),
			"StrataCoverTree":        Float32Cell(55.0),
			"StrataCoverShrub":       Float32Cell(25.0),
			"StrataCoverHerb":        Float32Cell(35.0),
			"StrataCoverMoss":        Float32Cell(60.0),
			"SpeciesListComplete":    BoolCell(false),
			"Flag":                   BoolCell(true),
			"PolygonNumber":          TextCell("POLY-1502"),
			"FloodPlain":             BoolCell(true),
			"StandHeight":            Float32Cell(27.5),
			"ActiveLayerDepth":       Float32Cell(42.5),
			"StartDate":              Int16Cell(2015),
			"PlotType":               TextCell("4"),
			"PlotSize":               Float32Cell(400.0),
			"ProvinceStateTerritory": TextCell("BC"),
			"SitePlotQuality":        TextCell("M"),
			"VegPlotQuality":         TextCell("G"),
			"SoilPlotQuality":        TextCell("M"),
			"UpdatedFromCards":       BoolCell(false),
			"EnteredBy":              TextCell("FieldCrew"),
			"UserSiteUnit":           TextCell("SBSmk1/01"),
			"BECSiteUnit":            TextCell("SBSmk1/01"),
			"HumusThickness":         Float32Cell(6.0),
			"GIS_BGC":                TextCell("SBSmk1"),
			"GIS_BGC_ver":            Int16Cell(10),
			"StrataCoverTotal":       Float32Cell(85.0),
		}),
	}

	vegCols := legacyVegColumns()
	humusCols := legacyHumusColumns()
	mineralCols := legacyMineralColumns()
	otherCols := legacyOtherColumns()
	auditCols := vp08AuditColumns()
	metaCols := []ColumnDef{
		TextCol("ProjectID", 30),
		TextCol("ProjectTitle", 100),
		LongIntCol("ID"),
	}

	return WriteDatabase(t, projectName+"_VP07.accdb", DatabaseSpec{
		Format: FormatJet4,
		Tables: []TableSpec{
			{Name: projectName + "_Env", Description: "VP07", Columns: envCols, Rows: envRows},
			{Name: projectName + "_Veg", Description: "VP07", Columns: vegCols, Rows: defaultLegacyVegRows(vegCols)},
			{Name: projectName + "_Other", Description: "VP07", Columns: otherCols, Rows: defaultOtherRows(otherCols)},
			{Name: projectName + "_Humus", Description: "VP07", Columns: humusCols, Rows: defaultHumusRows(humusCols)},
			{Name: projectName + "_Mineral", Description: "VP07", Columns: mineralCols, Rows: defaultMineralRows(mineralCols)},
			{Name: projectName + "_Audit", Description: "VP07", Columns: auditCols, Rows: defaultAuditRowsWithProject(auditCols, projectName)},
			{Name: projectName + "_Metadata", Description: "VP07", Columns: metaCols, Rows: [][]Cell{
				MapRow(metaCols, map[string]Cell{
					"ProjectID":    TextCell(projectName),
					"ProjectTitle": TextCell(projectName + " Synthetic VP07"),
					"ID":           Int32Cell(1),
				}),
			}},
		},
	})
}

// WriteSynthVP06Project writes a self-contained Jet4/ACE .accdb containing 6 VP06 (VPro 07/13)
// tables (Description="VP06"), Env with Date mapping to VP08 Admin.StartDate, and a legacy
// _Audit table without a Project column.
func WriteSynthVP06Project(t testing.TB, projectName string) string {
	t.Helper()
	if strings.TrimSpace(projectName) == "" {
		projectName = "VPro13"
	}

	envCols := vp06EnvColumns()
	envRows := [][]Cell{
		MapRow(envCols, map[string]Cell{
			"PlotNumber":          TextCell("00337"),
			"FieldNumber":         TextCell("F00337"),
			"ProjectID":           TextCell(projectName),
			"FSRegionDistrict":    TextCell("RWC.DSI"),
			"Date":                DateTimeCell(time.Date(2013, 7, 4, 0, 0, 0, 0, time.UTC)),
			"SiteSurveyor":        TextCell("FieldCrew"),
			"Location":            TextCell("Vancouver Island"),
			"Ecosection":          TextCell("NAL"),
			"Longitude":           Float64Cell(-123.3656),
			"Latitude":            Float64Cell(48.4284),
			"Zone":                TextCell("CWH"),
			"SubZone":             TextCell("vm1"),
			"SiteSeries":          TextCell("01"),
			"Elevation":           Int16Cell(320),
			"SlopeGradient":       Float32Cell(15.0),
			"Aspect":              Int16Cell(180),
			"StrataCoverTree":     Float32Cell(65.0),
			"StrataCoverShrub":    Float32Cell(30.0),
			"StrataCoverHerb":     Float32Cell(20.0),
			"StrataCoverMoss":     Float32Cell(45.0),
			"SpeciesListComplete": BoolCell(true),
			"Flag":                BoolCell(false),
			"SitePlotQuality":     TextCell("G"),
			"VegPlotQuality":      TextCell("G"),
			"SoilPlotQuality":     TextCell("G"),
			"UpdatedFromCards":    BoolCell(true),
			"EnteredBy":           TextCell("FieldCrew"),
			"UserSiteUnit":        TextCell("CWHvm1/01"),
			"BECSiteUnit":         TextCell("CWHvm1/01"),
			"OfficeNotes":         MemoCell("VP06 plot 00337"),
			"HumusThickness":      Float32Cell(8.0),
		}),
		MapRow(envCols, map[string]Cell{
			"PlotNumber":          TextCell("108050"),
			"FieldNumber":         TextCell("F108050"),
			"ProjectID":           TextCell(projectName),
			"FSRegionDistrict":    TextCell("ROM.DPG"),
			"Date":                DateTimeCell(time.Date(2013, 8, 10, 0, 0, 0, 0, time.UTC)),
			"SiteSurveyor":        TextCell("FieldCrew"),
			"Location":            TextCell("Central Interior"),
			"Ecosection":          TextCell("NUL"),
			"Longitude":           Float64Cell(-122.7497),
			"Latitude":            Float64Cell(53.9171),
			"Zone":                TextCell("SBS"),
			"SubZone":             TextCell("mk1"),
			"SiteSeries":          TextCell("01"),
			"Elevation":           Int16Cell(780),
			"SlopeGradient":       Float32Cell(8.0),
			"Aspect":              Int16Cell(90),
			"StrataCoverTree":     Float32Cell(55.0),
			"StrataCoverShrub":    Float32Cell(25.0),
			"StrataCoverHerb":     Float32Cell(35.0),
			"StrataCoverMoss":     Float32Cell(60.0),
			"SpeciesListComplete": BoolCell(false),
			"Flag":                BoolCell(true),
			"SitePlotQuality":     TextCell("M"),
			"VegPlotQuality":      TextCell("G"),
			"SoilPlotQuality":     TextCell("M"),
			"UpdatedFromCards":    BoolCell(false),
			"EnteredBy":           TextCell("FieldCrew"),
			"UserSiteUnit":        TextCell("SBSmk1/01"),
			"BECSiteUnit":         TextCell("SBSmk1/01"),
			"OfficeNotes":         MemoCell("VP06 plot 108050"),
			"HumusThickness":      Float32Cell(6.0),
		}),
	}

	vegCols := legacyVegColumns()
	humusCols := legacyHumusColumns()
	mineralCols := legacyMineralColumns()
	otherCols := legacyOtherColumns()
	auditCols := legacyAuditColumnsWithoutProject()

	return WriteDatabase(t, projectName+"_VP06.accdb", DatabaseSpec{
		Format: FormatJet4,
		Tables: []TableSpec{
			{Name: projectName + "_Env", Description: "VP06", Columns: envCols, Rows: envRows},
			{Name: projectName + "_Veg", Description: "VP06", Columns: vegCols, Rows: defaultLegacyVegRows(vegCols)},
			{Name: projectName + "_Other", Description: "VP06", Columns: otherCols, Rows: defaultOtherRows(otherCols)},
			{Name: projectName + "_Humus", Description: "VP06", Columns: humusCols, Rows: defaultHumusRows(humusCols)},
			{Name: projectName + "_Mineral", Description: "VP06", Columns: mineralCols, Rows: defaultMineralRows(mineralCols)},
			{Name: projectName + "_Audit", Description: "VP06", Columns: auditCols, Rows: defaultLegacyAuditRowsWithoutProject(auditCols)},
		},
	})
}

// WriteSynthVP05Project writes a self-contained Jet3 .mdb containing 6 VP05 (VPro XP/03)
// tables (Description="VP05"), DMS coordinate columns (LatitudeDegrees/Minutes/Seconds and
// LongitudeDegrees/Minutes/Seconds), and legacy Env column names (SiteNumber, ProjectName, Region).
func WriteSynthVP05Project(t testing.TB, projectName string) string {
	t.Helper()
	if strings.TrimSpace(projectName) == "" {
		projectName = "VPro03"
	}

	envCols := vp05EnvColumns()
	envRows := [][]Cell{
		MapRow(envCols, map[string]Cell{
			"PlotNumber":        TextCell("00337"),
			"SiteNumber":        TextCell("S00337"),
			"ProjectName":       TextCell(projectName),
			"Region":            TextCell("RWC.DSI"),
			"Date":              DateTimeCell(time.Date(2003, 7, 10, 0, 0, 0, 0, time.UTC)),
			"SiteSurveyor":      TextCell("FieldCrew"),
			"Location":          TextCell("Vancouver Island"),
			"Ecosection":        TextCell("NAL"),
			"Zone":              TextCell("CWH"),
			"SubZone":           TextCell("vm1"),
			"SiteSeries":        TextCell("01"),
			"Elevation":         Int16Cell(320),
			"SlopeGradient":     Float32Cell(15.0),
			"Aspect":            Int16Cell(180),
			"SurfaceTopography": TextCell("ST"),
			"BedrockGeology":    TextCell("GR"),
			"CoarseFragLith":    TextCell("GR"),
			"PhotoRollNum":      TextCell("R01-12"),
			"StrataCoverTree":   Float32Cell(65.0),
			"StrataCoverShrub":  Float32Cell(30.0),
			"StrataCoverHerb":   Float32Cell(20.0),
			"StrataCoverMoss":   Float32Cell(45.0),
			"Flag":              BoolCell(false),
			"PlotQuality":       TextCell("G"),
			"AssignedSiteUnit":  TextCell("CWHvm1/01"),
			"HumusThickness":    Float32Cell(7.5),
			"LatitudeDegrees":   Float64Cell(49),
			"LatitudeMinutes":   Float64Cell(30),
			"LatitudeSeconds":   Float64Cell(0),
			"LongitudeDegrees":  Float64Cell(123),
			"LongitudeMinutes":  Float64Cell(15),
			"LongitudeSeconds":  Float64Cell(36),
		}),
		MapRow(envCols, map[string]Cell{
			"PlotNumber":        TextCell("108050"),
			"SiteNumber":        TextCell("S108050"),
			"ProjectName":       TextCell(projectName),
			"Region":            TextCell("ROM.DPG"),
			"Date":              DateTimeCell(time.Date(2003, 8, 18, 0, 0, 0, 0, time.UTC)),
			"SiteSurveyor":      TextCell("FieldCrew"),
			"Location":          TextCell("Central Interior"),
			"Ecosection":        TextCell("NUL"),
			"Zone":              TextCell("SBS"),
			"SubZone":           TextCell("mk1"),
			"SiteSeries":        TextCell("01"),
			"Elevation":         Int16Cell(780),
			"SlopeGradient":     Float32Cell(8.0),
			"Aspect":            Int16Cell(90),
			"SurfaceTopography": TextCell("CV"),
			"BedrockGeology":    TextCell("BS"),
			"CoarseFragLith":    TextCell("BS"),
			"PhotoRollNum":      TextCell("R02-04"),
			"StrataCoverTree":   Float32Cell(55.0),
			"StrataCoverShrub":  Float32Cell(25.0),
			"StrataCoverHerb":   Float32Cell(35.0),
			"StrataCoverMoss":   Float32Cell(60.0),
			"Flag":              BoolCell(true),
			"PlotQuality":       TextCell("M"),
			"AssignedSiteUnit":  TextCell("SBSmk1/01"),
			"HumusThickness":    Float32Cell(5.0),
			"LatitudeDegrees":   Float64Cell(53),
			"LatitudeMinutes":   Float64Cell(45),
			"LatitudeSeconds":   Float64Cell(0),
			"LongitudeDegrees":  Float64Cell(122),
			"LongitudeMinutes":  Float64Cell(30),
			"LongitudeSeconds":  Float64Cell(0),
		}),
	}

	vegCols := legacyVegColumns()
	humusCols := legacyHumusColumns()
	mineralCols := legacyMineralColumns()
	otherCols := legacyOtherColumns()
	auditCols := legacyAuditColumnsWithoutProject()

	return WriteDatabase(t, projectName+"_VP05.mdb", DatabaseSpec{
		Format: FormatJet3,
		Tables: []TableSpec{
			{Name: projectName + "_Env", Description: "VP05", Columns: envCols, Rows: envRows},
			{Name: projectName + "_Veg", Description: "VP05", Columns: vegCols, Rows: defaultLegacyVegRows(vegCols)},
			{Name: projectName + "_Other", Description: "VP05", Columns: otherCols, Rows: defaultOtherRows(otherCols)},
			{Name: projectName + "_Humus", Description: "VP05", Columns: humusCols, Rows: defaultHumusRows(humusCols)},
			{Name: projectName + "_Mineral", Description: "VP05", Columns: mineralCols, Rows: defaultMineralRows(mineralCols)},
			{Name: projectName + "_Audit", Description: "VP05", Columns: auditCols, Rows: defaultLegacyAuditRowsWithoutProject(auditCols)},
		},
	})
}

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

func vp08EnvColumns() []ColumnDef {
	return []ColumnDef{
		TextCol("PlotNumber", 7),
		TextCol("FieldNumber", 50),
		TextCol("ProjectID", 30),
		TextCol("FSRegionDistrict", 15),
		DateTimeCol("Date"),
		TextCol("SiteSurveyor", 30),
		TextCol("PlotRepresenting", 255),
		TextCol("Location", 255),
		TextCol("Ecosection", 3),
		TextCol("NtsMapSheet", 8),
		DoubleCol("Longitude"),
		DoubleCol("Latitude"),
		TextCol("UTMZone", 2),
		FloatCol("UTMEasting"),
		FloatCol("UTMNorthing"),
		TextCol("Zone", 4),
		TextCol("SubZone", 8),
		TextCol("SiteSeries", 5),
		TextCol("MoistureRegime", 3),
		TextCol("NutrientRegime", 2),
		TextCol("SuccessionalStatus", 3),
		TextCol("StructuralStage", 6),
		IntCol("StandAge"),
		IntCol("Elevation"),
		FloatCol("SlopeGradient"),
		IntCol("Aspect"),
		TextCol("MesoSlopePosition", 3),
		TextCol("SurfaceShape", 3),
		FloatCol("SubstrateDecWood"),
		FloatCol("SubstrateBedRock"),
		FloatCol("SubstrateRocks"),
		FloatCol("SubstrateMineralSoil"),
		FloatCol("SubstrateOrganicMatter"),
		FloatCol("SubstrateWater"),
		MemoCol("SiteNotes"),
		TextCol("SoilSurveyor", 30),
		TextCol("SoilClassSubGroup", 4),
		TextCol("SoilClassGroup", 4),
		TextCol("HumusForm", 4),
		MemoCol("SoilNotes"),
		TextCol("VegSurveyor", 30),
		FloatCol("StrataCoverTree"),
		FloatCol("StrataCoverShrub"),
		FloatCol("StrataCoverHerb"),
		FloatCol("StrataCoverMoss"),
		MemoCol("VegNotes"),
		BoolCol("SpeciesListComplete"),
		BoolCol("Flag"),
		TextCol("SV_PolygonNumber", 25),
		BoolCol("SV_FloodPlain"),
		FloatCol("ActiveLayerDepth"),
	}
}

func vp08AdminColumns() []ColumnDef {
	return []ColumnDef{
		TextCol("Plot", 7),
		IntCol("StartDate"),
		TextCol("PlotType", 10),
		FloatCol("PlotSize"),
		TextCol("ProvinceStateTerritory", 10),
		TextCol("SitePlotQuality", 15),
		TextCol("VegPlotQuality", 15),
		TextCol("SoilPlotQuality", 15),
		BoolCol("UpdatedFromCards"),
		TextCol("EnteredBy", 30),
		TextCol("UserSiteUnit", 100),
		TextCol("BECSiteUnit", 100),
		TextCol("SiteUnitShortName", 50),
		TextCol("SiteUnitLongName", 100),
		MemoCol("OfficeNotes"),
		FloatCol("HumusThickness"),
		TextCol("GIS_BGC", 20),
		IntCol("GIS_BGC_VER"),
		TextCol("BEC_Use", 10),
		FloatCol("StrataCoverTotal"),
	}
}

func vp08VegColumns() []ColumnDef {
	return []ColumnDef{
		TextCol("PlotNumber", 7),
		TextCol("Species", 8),
		TextCol("Layer", 4),
		FloatCol("Cover1"),
		FloatCol("Height1"),
		FloatCol("Cover2"),
		FloatCol("Height2"),
		FloatCol("Cover3"),
		FloatCol("Height3"),
		FloatCol("TotalA"),
		FloatCol("HeightA"),
		FloatCol("Cover4"),
		FloatCol("Height4"),
		FloatCol("Cover5"),
		FloatCol("Height5"),
		FloatCol("Cover5a"),
		FloatCol("Height5a"),
		FloatCol("Cover5b"),
		FloatCol("Height5b"),
		FloatCol("Cover5c"),
		FloatCol("Height5c"),
		FloatCol("TotalB"),
		TextCol("HeightB", 10),
		FloatCol("Cover6"),
		FloatCol("Height6"),
		FloatCol("Cover7"),
		FloatCol("Cover8"),
		FloatCol("Cover9"),
		FloatCol("Cover10"),
		TextCol("Collected", 1),
		BoolCol("Flag"),
		LongIntCol("ID"),
	}
}

func vp08AuditColumns() []ColumnDef {
	return []ColumnDef{
		TextCol("Project", 31),
		TextCol("User", 30),
		TextCol("PlotNumber", 7),
		TextCol("Table", 30),
		TextCol("EditField", 50),
		DateTimeCol("EditWhen"),
		MemoCol("BeforeEdit"),
		MemoCol("AfterEdit"),
		BoolCol("Restore"),
		BoolCol("Flag"),
		LongIntCol("ID"),
	}
}

func legacyAuditColumnsWithoutProject() []ColumnDef {
	return []ColumnDef{
		TextCol("User", 30),
		TextCol("PlotNumber", 7),
		TextCol("Table", 30),
		TextCol("EditField", 50),
		DateTimeCol("EditWhen"),
		MemoCol("BeforeEdit"),
		MemoCol("AfterEdit"),
		BoolCol("Restore"),
		BoolCol("Flag"),
		LongIntCol("ID"),
	}
}

func vp08MetadataColumns() []ColumnDef {
	return []ColumnDef{
		TextCol("ProjectID", 30),
		IntCol("StartDate"),
		IntCol("EndDate"),
		TextCol("ProjectTitle", 100),
		TextCol("CoordinatingAgency", 100),
		LongIntCol("NumberOfFS882Plots"),
		TextCol("ProjectType", 30),
		TextCol("VegCoverMethod", 10),
		TextCol("Datum", 10),
		DateTimeCol("DateLastEdited"),
		MemoCol("Notes"),
		LongIntCol("ID"),
	}
}

func legacyVegColumns() []ColumnDef {
	return []ColumnDef{
		TextCol("PlotNumber", 7),
		TextCol("Species", 8),
		FloatCol("Cover1"),
		FloatCol("Height1"),
		FloatCol("Cover2"),
		FloatCol("Height2"),
		FloatCol("Cover3"),
		FloatCol("Height3"),
		FloatCol("Cover4"),
		FloatCol("Height4"),
		FloatCol("Cover5"),
		FloatCol("Height5"),
		FloatCol("Cover6"),
		FloatCol("Height6"),
		FloatCol("Cover7"),
		FloatCol("Cover8"),
		FloatCol("Cover9"),
		FloatCol("Cover10"),
		FloatCol("TotalA"),
		FloatCol("TotalB"),
		TextCol("Collected", 1),
		BoolCol("Flag"),
		LongIntCol("ID"),
	}
}

func legacyHumusColumns() []ColumnDef {
	return []ColumnDef{
		TextCol("PlotNumber", 7),
		TextCol("Horizon", 8),
		FloatCol("UpperDepth"),
		FloatCol("LowerDepth"),
		TextCol("HumusStructureDegree", 4),
		TextCol("HumusStructureKind", 6),
		TextCol("MycelAbundance", 4),
		TextCol("FecalAbundance", 4),
		TextCol("RootsAbundance", 6),
		TextCol("RootsSize", 6),
		IntCol("vonPost"),
		FloatCol("HumusFormpH"),
		TextCol("Consistence", 6),
		TextCol("Character", 6),
		TextCol("Fauna", 6),
		MemoCol("Comment"),
		BoolCol("Flag"),
		LongIntCol("ID"),
	}
}

func legacyMineralColumns() []ColumnDef {
	return []ColumnDef{
		TextCol("PlotNumber", 7),
		TextCol("Horizon", 8),
		FloatCol("UpperDepth"),
		FloatCol("LowerDepth"),
		TextCol("PitDepthLimit", 2),
		TextCol("Colour", 14),
		IntCol("ASP"),
		TextCol("Texture", 4),
		IntCol("PercentCoarseFragsGravel"),
		IntCol("PercentCoarseFragsCobbles"),
		IntCol("PercentCoarseFragsStones"),
		IntCol("PercentCoarseFragsTotal"),
		TextCol("PercentCoarseFragsShape", 4),
		TextCol("RootsAbundance", 6),
		TextCol("RootsSize", 6),
		TextCol("MineralStructureClass", 4),
		TextCol("MineralStructureKind", 8),
		FloatCol("MineralFormpH"),
		TextCol("MottlesAbundance", 4),
		TextCol("MottlesSize", 4),
		TextCol("MottlesContrast", 4),
		TextCol("ClayFilmsFreq", 4),
		TextCol("ClayFilmThickness", 4),
		TextCol("Effervescence", 4),
		TextCol("Porosity", 4),
		MemoCol("Comments"),
		BoolCol("Flag"),
		LongIntCol("ID"),
	}
}

func legacyOtherColumns() []ColumnDef {
	return []ColumnDef{
		TextCol("PlotNumber", 7),
		TextCol("DataName", 50),
		TextCol("DataItem", 100),
		TextCol("UserItem1", 50),
		TextCol("UserItem2", 50),
		TextCol("UserItem3", 50),
		BoolCol("UserFlag1"),
		BoolCol("UserFlag2"),
		BoolCol("UserFlag3"),
		BoolCol("Flag"),
		LongIntCol("ID"),
	}
}

// vp07EnvColumns contains every source column required by vp07EnvMapping and vp07AdminFromEnvMapping.
func vp07EnvColumns() []ColumnDef {
	return []ColumnDef{
		TextCol("PlotNumber", 7),
		TextCol("FieldNumber", 50),
		TextCol("ProjectID", 30),
		TextCol("FSRegionDistrict", 15),
		DateTimeCol("Date"),
		TextCol("SiteSurveyor", 30),
		TextCol("PlotRepresenting", 255),
		TextCol("Location", 255),
		TextCol("Ecosection", 3),
		TextCol("NtsMapSheet", 8),
		DoubleCol("Longitude"),
		DoubleCol("Latitude"),
		TextCol("UTMZone", 2),
		FloatCol("UTMEasting"),
		FloatCol("UTMNorthing"),
		IntCol("LocationAccuracy"),
		TextCol("AirPhotoNum", 20),
		FloatCol("XCoord"),
		FloatCol("YCoord"),
		TextCol("Zone", 4),
		TextCol("SubZone", 8),
		TextCol("SiteSeries", 5),
		TextCol("SiteModifier1", 4),
		TextCol("SiteModifier2", 4),
		TextCol("TransDistrib", 3),
		TextCol("RealmClass", 5),
		TextCol("MapUnit", 30),
		TextCol("SnowCoverregime", 4),
		TextCol("MoistureRegime", 3),
		TextCol("NutrientRegime", 2),
		TextCol("SuccessionalStatus", 3),
		TextCol("StructuralStage", 6),
		TextCol("StructuralStageMod", 4),
		IntCol("StandAge"),
		IntCol("Elevation"),
		FloatCol("SlopeGradient"),
		IntCol("Aspect"),
		TextCol("MesoSlopePosition", 3),
		TextCol("SurfaceShape", 3),
		TextCol("SurfaceTopographyType", 3),
		TextCol("SurfaceTopographySize", 2),
		TextCol("WaterSource", 5),
		TextCol("Photo", 50),
		TextCol("Exposure1", 4),
		TextCol("Exposure2", 4),
		TextCol("SiteDisturbance1", 8),
		TextCol("SiteDisturbance2", 8),
		TextCol("SiteDisturbance3", 8),
		FloatCol("SubstrateDecWood"),
		FloatCol("SubstrateBedRock"),
		FloatCol("SubstrateRocks"),
		FloatCol("SubstrateMineralSoil"),
		FloatCol("SubstrateOrganicMatter"),
		FloatCol("SubstrateWater"),
		MemoCol("SiteNotes"),
		TextCol("SoilSurveyor", 30),
		TextCol("BedrockGeology1", 4),
		TextCol("BedrockGeology2", 4),
		TextCol("BedrockGeology3", 4),
		TextCol("CoarseFragLith1", 12),
		TextCol("CoarseFragLith2", 12),
		TextCol("CoarseFragLith3", 12),
		TextCol("TerrainTextureSurf", 3),
		TextCol("SurficialMaterialSurf", 6),
		TextCol("SurfaceExpSurf", 3),
		TextCol("GeoMorProSurf", 3),
		TextCol("TerrainTextureSubSurf", 3),
		TextCol("SurficialMaterialSubSurf", 6),
		TextCol("SurfaceExpSubSurf", 3),
		TextCol("GeoMorProSubSurf", 3),
		TextCol("FloodingRegimeFreq", 7),
		TextCol("MoistureRegimeSub", 3),
		TextCol("FloodingRegimeDur", 4),
		TextCol("SoilDrainage", 5),
		IntCol("SeepageDepth"),
		TextCol("RootRestrictingType", 2),
		IntCol("RootRestrictingDepth"),
		TextCol("RootZoneParticleSize", 6),
		IntCol("RootingDepth"),
		TextCol("SoilClassSubGroup", 6),
		TextCol("SoilClassGroup", 4),
		TextCol("HumusForm", 4),
		TextCol("HumusFormPhase", 4),
		TextCol("pHMethodCodeMineral", 3),
		TextCol("pHMethodCodeOrganic", 3),
		MemoCol("SoilNotes"),
		TextCol("VegSurveyor", 30),
		FloatCol("StrataCoverTree"),
		FloatCol("StrataCoverShrub"),
		FloatCol("StrataCoverHerb"),
		FloatCol("StrataCoverMoss"),
		MemoCol("VegNotes"),
		TextCol("HydroGeoSystem", 3),
		TextCol("HydroGeoSubSystem", 3),
		BoolCol("SpeciesListComplete"),
		TextCol("Temporary", 20),
		BoolCol("Flag"),
		// VPro15 SIVI + CHARS columns renamed to SV_* on VP08 import:
		TextCol("PolygonNumber", 25),
		BoolCol("FloodPlain"),
		TextCol("StandAgeEstMeas", 4),
		FloatCol("StandHeight"),
		TextCol("StandHeightEstMeas", 4),
		TextCol("CanopyComposition", 30),
		FloatCol("SoilDepth"),
		TextCol("RootZoneTexture", 6),
		FloatCol("PercentCoarseFrags"),
		FloatCol("GleyingMottlingCM"),
		FloatCol("WaterTableCM"),
		TextCol("FullCruiseCard", 10),
		TextCol("AhorizonType", 8),
		FloatCol("AhorizonDepth"),
		FloatCol("ActiveLayerDepth"),
		// Additional VP07 Env columns split into VP08 _Admin:
		IntCol("StartDate"),
		TextCol("PlotType", 10),
		FloatCol("PlotSize"),
		TextCol("ProvinceStateTerritory", 10),
		TextCol("SitePlotQuality", 15),
		TextCol("VegPlotQuality", 15),
		TextCol("SoilPlotQuality", 15),
		BoolCol("UpdatedFromCards"),
		TextCol("EnteredBy", 30),
		TextCol("UserSiteUnit", 100),
		TextCol("BECSiteUnit", 100),
		TextCol("SiteUnitShortName", 50),
		TextCol("SiteUnitLongName", 100),
		MemoCol("OfficeNotes"),
		FloatCol("HumusThickness"),
		TextCol("GIS_BGC", 20),
		IntCol("GIS_BGC_ver"),
		FloatCol("StrataCoverTotal"),
	}
}

// vp06EnvColumns contains every source column required by vp06EnvMapping and vp06AdminFromEnvMapping.
func vp06EnvColumns() []ColumnDef {
	return []ColumnDef{
		TextCol("PlotNumber", 7),
		TextCol("FieldNumber", 50),
		TextCol("ProjectID", 30),
		TextCol("FSRegionDistrict", 15),
		DateTimeCol("Date"),
		TextCol("SiteSurveyor", 30),
		TextCol("PlotRepresenting", 255),
		TextCol("Location", 255),
		TextCol("Ecosection", 3),
		TextCol("NtsMapSheet", 8),
		DoubleCol("Longitude"),
		DoubleCol("Latitude"),
		TextCol("UTMZone", 2),
		FloatCol("UTMEasting"),
		FloatCol("UTMNorthing"),
		IntCol("LocationAccuracy"),
		TextCol("AirPhotoNum", 20),
		FloatCol("XCoord"),
		FloatCol("YCoord"),
		TextCol("Zone", 4),
		TextCol("SubZone", 8),
		TextCol("SiteSeries", 5),
		TextCol("TransDistrib", 3),
		TextCol("RealmClass", 5),
		TextCol("MapUnit", 30),
		TextCol("MoistureRegime", 3),
		TextCol("NutrientRegime", 2),
		TextCol("SuccessionalStatus", 3),
		TextCol("StructuralStage", 6),
		TextCol("StructuralStageMod", 4),
		IntCol("StandAge"),
		IntCol("Elevation"),
		FloatCol("SlopeGradient"),
		IntCol("Aspect"),
		TextCol("MesoSlopePosition", 3),
		TextCol("SurfaceShape", 3),
		TextCol("SurfaceTopographyType", 3),
		TextCol("SurfaceTopographySize", 2),
		TextCol("WaterSource", 5),
		TextCol("Photo", 50),
		TextCol("Exposure1", 4),
		TextCol("Exposure2", 4),
		TextCol("SiteDisturbance1", 8),
		TextCol("SiteDisturbance2", 8),
		TextCol("SiteDisturbance3", 8),
		FloatCol("SubstrateDecWood"),
		FloatCol("SubstrateBedRock"),
		FloatCol("SubstrateRocks"),
		FloatCol("SubstrateMineralSoil"),
		FloatCol("SubstrateOrganicMatter"),
		FloatCol("SubstrateWater"),
		MemoCol("SiteNotes"),
		TextCol("SoilSurveyor", 30),
		TextCol("BedrockGeology1", 4),
		TextCol("BedrockGeology2", 4),
		TextCol("BedrockGeology3", 4),
		TextCol("CoarseFragLith1", 12),
		TextCol("CoarseFragLith2", 12),
		TextCol("CoarseFragLith3", 12),
		TextCol("TerrainTextureSurf", 3),
		TextCol("SurficialMaterialSurf", 6),
		TextCol("SurfaceExpSurf", 3),
		TextCol("GeoMorProSurf", 3),
		TextCol("TerrainTextureSubSurf", 3),
		TextCol("SurficialMaterialSubSurf", 6),
		TextCol("SurfaceExpSubSurf", 3),
		TextCol("GeoMorProSubSurf", 3),
		TextCol("FloodingRegimeFreq", 7),
		TextCol("MoistureRegimeSub", 3),
		TextCol("FloodingRegimeDur", 4),
		TextCol("SoilDrainage", 5),
		IntCol("SeepageDepth"),
		TextCol("RootRestrictingType", 2),
		IntCol("RootRestrictingDepth"),
		TextCol("RootZoneParticleSize", 6),
		IntCol("RootingDepth"),
		TextCol("SoilClassSubGroup", 6),
		TextCol("SoilClassGroup", 4),
		TextCol("HumusForm", 4),
		TextCol("HumusFormPhase", 4),
		TextCol("pHMethodCodeMineral", 3),
		TextCol("pHMethodCodeOrganic", 3),
		MemoCol("SoilNotes"),
		TextCol("VegSurveyor", 30),
		FloatCol("StrataCoverTree"),
		FloatCol("StrataCoverShrub"),
		FloatCol("StrataCoverHerb"),
		FloatCol("StrataCoverMoss"),
		MemoCol("VegNotes"),
		TextCol("HydroGeoSystem", 3),
		TextCol("HydroGeoSubSystem", 3),
		BoolCol("SpeciesListComplete"),
		TextCol("Temporary", 20),
		BoolCol("Flag"),
		// Additional VP06 Env columns split into VP08 _Admin (Date also maps to StartDate):
		TextCol("SitePlotQuality", 15),
		TextCol("VegPlotQuality", 15),
		TextCol("SoilPlotQuality", 15),
		BoolCol("UpdatedFromCards"),
		TextCol("EnteredBy", 30),
		TextCol("UserSiteUnit", 100),
		TextCol("BECSiteUnit", 100),
		TextCol("SiteUnitShortName", 50),
		TextCol("SiteUnitLongName", 100),
		MemoCol("OfficeNotes"),
		FloatCol("HumusThickness"),
	}
}

// vp05EnvColumns contains every source column required by vp05EnvMapping,
// vp05AdminFromEnvMapping, and buildVP05CoordinateComputedMap (DMS lat/lon).
func vp05EnvColumns() []ColumnDef {
	return []ColumnDef{
		TextCol("PlotNumber", 7),
		TextCol("SiteNumber", 50),
		TextCol("ProjectName", 30),
		TextCol("Region", 15),
		DateTimeCol("Date"),
		TextCol("SiteSurveyor", 30),
		TextCol("PlotRepresenting", 255),
		TextCol("Location", 255),
		TextCol("Ecosection", 3),
		TextCol("NtsMapSheet", 8),
		TextCol("UTMZone", 2),
		FloatCol("UTMEasting"),
		FloatCol("UTMNorthing"),
		IntCol("LocationAccuracy"),
		TextCol("AirPhotoNum", 20),
		FloatCol("XCoord"),
		FloatCol("YCoord"),
		TextCol("Zone", 4),
		TextCol("SubZone", 8),
		TextCol("SiteSeries", 5),
		TextCol("TransDistrib", 3),
		TextCol("RealmClass", 5),
		TextCol("MapUnit", 30),
		TextCol("MoistureRegime", 3),
		TextCol("NutrientRegime", 2),
		TextCol("SuccessionalStatus", 3),
		TextCol("StructuralStage", 6),
		TextCol("StructuralStageMod", 4),
		IntCol("StandAge"),
		IntCol("Elevation"),
		FloatCol("SlopeGradient"),
		IntCol("Aspect"),
		TextCol("MesoSlopePosition", 3),
		TextCol("SurfaceTopography", 3),
		TextCol("WaterSource", 5),
		TextCol("Exposure1", 4),
		TextCol("Exposure2", 4),
		TextCol("SiteDisturbance1", 8),
		TextCol("SiteDisturbance2", 8),
		FloatCol("SubstrateDecWood"),
		FloatCol("SubstrateBedRock"),
		FloatCol("SubstrateRocks"),
		FloatCol("SubstrateMineralSoil"),
		FloatCol("SubstrateOrganicMatter"),
		FloatCol("SubstrateWater"),
		TextCol("SurfaceTopographyType", 3),
		MemoCol("SiteNotes"),
		TextCol("SoilSurveyor", 30),
		TextCol("BedrockGeology", 4),
		TextCol("CoarseFragLith", 12),
		TextCol("TerrainTextureSurf", 3),
		TextCol("SurficialMaterialSurf", 6),
		TextCol("SurfaceExpSurf", 3),
		TextCol("GeoMorProSurf", 3),
		TextCol("TerrainTextureSubSurf", 3),
		TextCol("SurficialMaterialSubSurf", 6),
		TextCol("SurfaceExpSubSurf", 3),
		TextCol("GeoMorProSubSurf", 3),
		TextCol("FloodingRegimeFreq", 7),
		TextCol("MoistureRegimeSub", 3),
		TextCol("FloodingRegimeDur", 4),
		TextCol("SurfaceTopographySize", 2),
		TextCol("SoilDrainage", 5),
		IntCol("SeepageDepth"),
		TextCol("RootRestrictingType", 2),
		IntCol("RootRestrictingDepth"),
		TextCol("RootZoneParticleSize", 6),
		IntCol("RootingDepth"),
		TextCol("SoilClassSubGroup", 6),
		TextCol("SoilClassGroup", 4),
		TextCol("HumusForm", 4),
		TextCol("HumusFormPhase", 4),
		TextCol("pHMethodCodeMineral", 3),
		TextCol("pHMethodCodeOrganic", 3),
		MemoCol("SoilNotes"),
		TextCol("VegSurveyor", 30),
		FloatCol("StrataCoverTree"),
		FloatCol("StrataCoverShrub"),
		FloatCol("StrataCoverHerb"),
		FloatCol("StrataCoverMoss"),
		MemoCol("VegNotes"),
		TextCol("PhotoRollNum", 50),
		TextCol("HydroGeoSystem", 3),
		TextCol("HydroGeoSubSystem", 3),
		BoolCol("Flag"),
		// Additional VP05 Env columns mapped into VP08 _Admin:
		TextCol("PlotQuality", 15),
		TextCol("AssignedSiteUnit", 100),
		TextCol("SiteUnitShortName", 50),
		TextCol("SiteUnitLongName", 100),
		FloatCol("HumusThickness"),
		// DMS coordinate columns converted to decimal degrees on VP08 import:
		DoubleCol("LatitudeDegrees"),
		DoubleCol("LatitudeMinutes"),
		DoubleCol("LatitudeSeconds"),
		DoubleCol("LongitudeDegrees"),
		DoubleCol("LongitudeMinutes"),
		DoubleCol("LongitudeSeconds"),
	}
}

func defaultLegacyVegRows(cols []ColumnDef) [][]Cell {
	return [][]Cell{
		MapRow(cols, map[string]Cell{
			"PlotNumber": TextCell("00337"),
			"Species":    TextCell("TSUGHET"),
			"Cover1":     Float32Cell(45.0),
			"Height1":    Float32Cell(38.0),
			"TotalA":     Float32Cell(45.0),
			"Flag":       BoolCell(false),
			"ID":         Int32Cell(1),
		}),
		MapRow(cols, map[string]Cell{
			"PlotNumber": TextCell("108050"),
			"Species":    TextCell("PICEENG"),
			"Cover1":     Float32Cell(40.0),
			"Height1":    Float32Cell(28.0),
			"Cover7":     Float32Cell(35.0),
			"TotalA":     Float32Cell(40.0),
			"Flag":       BoolCell(false),
			"ID":         Int32Cell(2),
		}),
	}
}

func defaultHumusRows(cols []ColumnDef) [][]Cell {
	// LMH25 upland organic horizons measure upward from 0 cm (UpperDepth > LowerDepth).
	return [][]Cell{
		MapRow(cols, map[string]Cell{
			"PlotNumber":  TextCell("00337"),
			"Horizon":     TextCell("L"),
			"UpperDepth":  Float32Cell(8.0),
			"LowerDepth":  Float32Cell(6.0),
			"HumusFormpH": Float32Cell(4.4),
			"Flag":        BoolCell(false),
			"ID":          Int32Cell(1),
		}),
		MapRow(cols, map[string]Cell{
			"PlotNumber":  TextCell("00337"),
			"Horizon":     TextCell("Fm"),
			"UpperDepth":  Float32Cell(6.0),
			"LowerDepth":  Float32Cell(0.0),
			"HumusFormpH": Float32Cell(4.1),
			"Flag":        BoolCell(false),
			"ID":          Int32Cell(2),
		}),
		MapRow(cols, map[string]Cell{
			"PlotNumber":  TextCell("108050"),
			"Horizon":     TextCell("Fh"),
			"UpperDepth":  Float32Cell(6.0),
			"LowerDepth":  Float32Cell(0.0),
			"HumusFormpH": Float32Cell(4.6),
			"Flag":        BoolCell(false),
			"ID":          Int32Cell(3),
		}),
	}
}

func defaultMineralRows(cols []ColumnDef) [][]Cell {
	// LMH25 mineral horizons measure downward from 0 cm (UpperDepth < LowerDepth).
	return [][]Cell{
		MapRow(cols, map[string]Cell{
			"PlotNumber":              TextCell("00337"),
			"Horizon":                 TextCell("Bf1"),
			"UpperDepth":              Float32Cell(0.0),
			"LowerDepth":              Float32Cell(25.0),
			"Colour":                  TextCell("7.5YR 4/4"),
			"Texture":                 TextCell("SL"),
			"PercentCoarseFragsTotal": Int16Cell(20),
			"MineralFormpH":           Float32Cell(5.1),
			"Flag":                    BoolCell(false),
			"ID":                      Int32Cell(1),
		}),
		MapRow(cols, map[string]Cell{
			"PlotNumber":              TextCell("108050"),
			"Horizon":                 TextCell("Bm"),
			"UpperDepth":              Float32Cell(0.0),
			"LowerDepth":              Float32Cell(40.0),
			"Colour":                  TextCell("10YR 5/4"),
			"Texture":                 TextCell("SiL"),
			"PercentCoarseFragsTotal": Int16Cell(15),
			"MineralFormpH":           Float32Cell(5.6),
			"Flag":                    BoolCell(false),
			"ID":                      Int32Cell(2),
		}),
	}
}

func defaultOtherRows(cols []ColumnDef) [][]Cell {
	return [][]Cell{
		MapRow(cols, map[string]Cell{
			"PlotNumber": TextCell("00337"),
			"DataName":   TextCell("CWD"),
			"DataItem":   TextCell("Moderate decay"),
			"UserFlag1":  BoolCell(true),
			"UserFlag2":  BoolCell(false),
			"UserFlag3":  BoolCell(false),
			"Flag":       BoolCell(false),
			"ID":         Int32Cell(1),
		}),
	}
}

func defaultAuditRowsWithProject(cols []ColumnDef, projectName string) [][]Cell {
	return [][]Cell{
		MapRow(cols, map[string]Cell{
			"Project":    TextCell(projectName),
			"User":       TextCell("FieldCrew"),
			"PlotNumber": TextCell("00337"),
			"Table":      TextCell("_Env"),
			"EditField":  TextCell("Zone"),
			"EditWhen":   DateTimeCell(time.Date(2019, 7, 16, 10, 30, 0, 0, time.UTC)),
			"BeforeEdit": MemoCell("IDF"),
			"AfterEdit":  MemoCell("CWH"),
			"Restore":    BoolCell(false),
			"Flag":       BoolCell(false),
			"ID":         Int32Cell(1),
		}),
		MapRow(cols, map[string]Cell{
			"Project":    TextCell(projectName),
			"User":       TextCell("FieldCrew"),
			"PlotNumber": TextCell("00337"),
			"Table":      TextCell("_Veg"),
			"EditField":  TextCell("Cover1"),
			"EditWhen":   DateTimeCell(time.Date(2019, 7, 16, 10, 35, 0, 0, time.UTC)),
			"BeforeEdit": MemoCell("40"),
			"AfterEdit":  MemoCell("45"),
			"Restore":    BoolCell(false),
			"Flag":       BoolCell(false),
			"ID":         Int32Cell(2),
		}),
		MapRow(cols, map[string]Cell{
			"Project":    TextCell(projectName),
			"User":       TextCell("FieldCrew"),
			"PlotNumber": TextCell("108050"),
			"Table":      TextCell("_Env"),
			"EditField":  TextCell("SubZone"),
			"EditWhen":   DateTimeCell(time.Date(2019, 8, 23, 14, 0, 0, 0, time.UTC)),
			"BeforeEdit": MemoCell("dk"),
			"AfterEdit":  MemoCell("mk1"),
			"Restore":    BoolCell(false),
			"Flag":       BoolCell(false),
			"ID":         Int32Cell(3),
		}),
	}
}

func defaultLegacyAuditRowsWithoutProject(cols []ColumnDef) [][]Cell {
	return [][]Cell{
		MapRow(cols, map[string]Cell{
			"User":       TextCell("FieldCrew"),
			"PlotNumber": TextCell("00337"),
			"Table":      TextCell("_Env"),
			"EditField":  TextCell("Zone"),
			"EditWhen":   DateTimeCell(time.Date(2013, 7, 5, 9, 15, 0, 0, time.UTC)),
			"BeforeEdit": MemoCell("IDF"),
			"AfterEdit":  MemoCell("CWH"),
			"Restore":    BoolCell(false),
			"Flag":       BoolCell(false),
			"ID":         Int32Cell(1),
		}),
		MapRow(cols, map[string]Cell{
			"User":       TextCell("FieldCrew"),
			"PlotNumber": TextCell("108050"),
			"Table":      TextCell("_Env"),
			"EditField":  TextCell("SubZone"),
			"EditWhen":   DateTimeCell(time.Date(2013, 8, 11, 11, 0, 0, 0, time.UTC)),
			"BeforeEdit": MemoCell("dk"),
			"AfterEdit":  MemoCell("mk1"),
			"Restore":    BoolCell(false),
			"Flag":       BoolCell(false),
			"ID":         Int32Cell(2),
		}),
	}
}
