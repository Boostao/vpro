package accesstest

import (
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
