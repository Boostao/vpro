package accesstest

import (
	"strings"
	"testing"
	"time"
)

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
