---
title: "VPRO Data Dictionary & Canonical Schema Reference"
status: active
type: reference
verified_at: "2026-12-11"
---

# VPRO Data Dictionary & Canonical Schema Reference

> **Navigation:** [Master Index](../index.md) | **Present State:** [Domain Model](./domain_model.md) · [Core Workflows](./core_workflows.md) · [System Architecture](./system_architecture.md) · [Capability Matrix](./capability_matrix.md) · `Data Dictionary` | **Related:** [Legacy Architecture](../01_history_and_evolution/legacy_architecture.md) · [Citations Index](../04_evidence_and_sources/citations_index.md)

---

## 1. Database Family Topology

Both legacy **VPro 64** (`VPro64.accdb` + `.accda` add-ins) and the modernized **`Boostao/vpro`** implementations (`r/` R SDK and `app/` Go/Wails Desktop) organize persistent data into a **multi-database family** separating mutable plot projects from provincial reference libraries and personal user extensions (`VPro64/VPro64.accdb`, `r/R/workspace.R`, `app/internal/vprocore/databasefamily.go`, `app/internal/vprocore/sqlitecontext.go`):

| Logical Database | Legacy Access Artifact | Canonical SQLite Artifact (`r/` / `app/`) | Core Tables Contained | Ownership & Mutability |
|---|---|---|---|---|
| **Active Project** | `<File>.accdb` (`<P>_*` 8 tables + optional tables) | `<Project>.db` (e.g., `projects/Sample.db`, `503,808 B`) | `<P>_Env`, `<P>_Admin`, `<P>_Veg`, `<P>_Humus`, `<P>_Mineral`, `<P>_Other`, `<P>_Audit`, `<P>_Metadata` (+ optional `_TreePlot` [26 cols], `_Trees` [43 cols], `_SU`, `_Hierarchy`, `_Lump`, `_Profile`, `_Herbarium`, `_Theme`, `_table_metadata`, `__VPRO_*`) | **Read/Write** (`c.projectDB` in `app/` `sqlitecontext.go:56-75`, guarded by `edit_lock.go`) |
| **Program / System Templates** | `VPro64.accdb` (`29,396,992 B`, `BuildDate = 02/23/23`) | `database-family/VPro64.db` | `USys*Table` DDL templates, `LayerCode`, `LifeformCodes`, `UnitLevelCodes`, `USysShortVegSummaryFieldList`, `USysSubzoneMatrixLabels`, `USysBreakTable`, `USysUserLog`, `tblWhatsNew` | **Read-Only** seed (except `USysUserLog` / receipt tables) |
| **Provincial Standards Library** | `VLists.accda` (`8,818,688 B`, `01 Feb. 2023`) | `database-family/VLists.db` (`2026` refresh via `cmd/standards2026`; `VLists.db.gz` in `r/inst/extdata/`; embedded `resources/vlists.db` 2-table read-model extracted to `<dataDir>/readmodels/vlists-lookup.db`) | `USysAllSpecs` (`16,728` rows, `BCPlantTaxonomy v19`), `USysTableOfLists` (`1,566` rows, `LMH25 2023`), `MasterSiteUnitList` (`6,067` rows), `USysSiteSeriesNames` (`8,900` rows, `BECdb v13`), `USysZoneList` (`331` rows), `USysSppAttributes` (`8,262` rows) | **Read-Only** for standard users; governed via `BECMaster` / `BECdb` |
| **User Workspace Library** | `VUser.accda` (`696,320 B`) | `database-family/VUser.db` (`VUser.db.gz` in `r/inst/extdata/`) | `USysUserSpp` (personal provisional species), `UserSiteUnitList`, `USysSiteUnitAll`, `USysPrefs` | **Read/Write** per local user |
| **Master Project Metadata** | `VMetaData.accda` (`487,424 B`) | `database-family/VMetaData.db` (`VMetaData.db.gz` in `r/inst/extdata/`) | `ProjectMetadata` (42 cols), `ProjectMetaDataCodes` | **Read-Only / Cloud-Synced** (`VPro2.0_Functions` PDF p. 5) |
| **Plot Photographs Index** | `PlotPictures\VPics.accdb` (`364,544 B`) | `pics/VPics.db` (`database-family/VPics.db` seed; `VPics.db.gz` in `r/inst/extdata/`) | `tblVPics` (`ID`, `PlotNumber`, `PicDir`, `PicName`, `PicComment`) | **Read/Write** |
| **Legacy Message Board** | `VMessageBoard.accda` (`397,312 B`) | `database-family/VMessageBoard.db` (`VMessageBoard.db.gz` in `r/inst/extdata/`) | `tblMessageBoard`, `tblMessageList` | **Deprecated / Removed** (`VPro2.0_Functions` PDF p. 2) |

---

## 2. Entity-Relationship Model (`VP08` Canonical Project + Classification + Libraries)

```mermaid
erDiagram
    PROJECT_ENV ||--|| PROJECT_ADMIN : "PlotNumber = Plot (1:1 CASCADE)"
    PROJECT_ENV ||--o{ PROJECT_VEG : "PlotNumber (1:N CASCADE)"
    PROJECT_ENV ||--o{ PROJECT_HUMUS : "PlotNumber (1:N CASCADE)"
    PROJECT_ENV ||--o{ PROJECT_MINERAL : "PlotNumber (1:N CASCADE)"
    PROJECT_ENV ||--o{ PROJECT_OTHER : "PlotNumber (1:N CASCADE)"
    PROJECT_ENV ||--o{ PROJECT_AUDIT : "PlotNumber (1:N CASCADE)"
    PROJECT_ENV ||--o{ PROJECT_TREEPLOT : "PlotNumber (optional 1:N)"
    PROJECT_TREEPLOT ||--o{ PROJECT_TREES : "PlotNumber, SubPlot, MeasurementID (1:N)"
    PROJECT_METADATA ||--o{ PROJECT_ENV : "ProjectID (logical 1:N)"
    PROJECT_ENV ||--o| SITE_UNIT_SU : "PlotNumber (0..1 active filter)"
    HIERARCHY_NODE ||--o{ HIERARCHY_NODE : "ID = Parent (Adjacency Tree)"
    HIERARCHY_NODE ||--o{ SITE_UNIT_SU : "Name = SiteUnit (logical)"
    MASTER_SITE_UNIT_LIST ||--o{ SITE_UNIT_SU : "SiteSeries = SiteUnit"
    SPECIES_ALL_SPECS ||--o{ PROJECT_VEG : "Code = Species"
    LUMP_TABLE ||--o{ PROJECT_VEG : "SppCode = Species (query-time)"
    PROJECT_ENV ||--o{ VPICS : "PlotNumber"

    PROJECT_ENV {
        varchar_7 PlotNumber PK "Unique plot key"
        varchar_50 FieldNumber "Field card plot ID"
        varchar_30 ProjectID "Links to Metadata"
        datetime Date "Survey date"
        double Latitude "Decimal degrees (NAD83)"
        double Longitude "Decimal degrees"
        varchar_4 Zone "BEC Zone (e.g. SBS, CWH)"
        varchar_8 SubZone "Subzone/Variant/Phase"
        varchar_5 SiteSeries "Field site series"
        varchar_3 MoistureRegime "rSMR 0-8"
        varchar_2 NutrientRegime "rSNR A-F"
        int16 Elevation "Metres"
        single SlopeGradient "Percent"
        int16 Aspect "0-359 deg (999=level)"
        single StrataCoverTree "Strata A %"
        single StrataCoverShrub "Strata B %"
        single StrataCoverHerb "Strata C %"
        single StrataCoverMoss "Strata D %"
        boolean SpeciesListComplete "Complete vs Partial"
        varchar_25 SV_PolygonNumber "FS1333 SIVI (14 SV_* cols)"
        single ActiveLayerDepth "CHARS permafrost cm"
    }

    PROJECT_ADMIN {
        varchar_7 Plot PK,FK "1:1 to Env.PlotNumber"
        int16 StartDate "Year 1900-2500"
        varchar_10 PlotType "Ground/Visual/Note/FS882"
        varchar_15 SitePlotQuality "Poor/Fair/Good/Excellent"
        varchar_15 VegPlotQuality "Poor/Fair/Good/Excellent"
        varchar_15 SoilPlotQuality "Poor/Fair/Good/Excellent"
        varchar_100 UserSiteUnit "Working classification"
        varchar_100 BECSiteUnit "Custodian-locked BEC unit"
        single HumusThickness "Computed cm"
        varchar_255 GIS_BGC "Spatial BGC overlay"
        varchar_255 BEC_Use "QC suitability flag"
        single StrataCoverTotal "Computed total cover"
    }

    PROJECT_VEG {
        varchar_7 PlotNumber FK "Indexed (no composite PK)"
        varchar_8 Species "7/8-char plant code"
        int32 ID "Row identifier (non-unique in Access)"
        single Cover1_Cover3 "Tree layers A1, A2, A3 %"
        single TotalA "Strata A total override %"
        single Cover4_Cover5c "Shrub B1, B2 + CHARS 5a-5c %"
        single TotalB "Strata B total override %"
        varchar_255 HeightB "Legacy VARCHAR quirk!"
        single Cover6 "Herb layer C %"
        single Cover7_Cover10 "Dh, Dw, Dr, Ep %"
        varchar_1 Collected "Voucher C or V"
        int16 LL_to_Other2 "12 Veg Other forage/phenology cols"
    }

    PROJECT_HUMUS {
        int32 ID PK "Unique row ID"
        varchar_7 PlotNumber FK "Parent plot"
        varchar_8 Horizon "L, F, H, Of, Om, Oh"
        single UpperDepth "cm (> LowerDepth in upland!)"
        single LowerDepth "cm"
        int16 vonPost "1-10 decomposition"
        single HumusFormpH "Horizon pH"
    }

    PROJECT_MINERAL {
        int32 ID PK "Unique row ID"
        varchar_7 PlotNumber FK "Parent plot"
        varchar_8 Horizon "A, B, C, R, W"
        single UpperDepth "cm (< LowerDepth downward)"
        single LowerDepth "cm"
        varchar_1 PitDepthLimit "Plus (+) flag"
        varchar_14 Colour "Munsell Hue Val/Chroma"
        varchar_4 Texture "Fine-earth texture"
        int16 PercentCoarseFragsTotal "G+C+S %"
    }

    PROJECT_OTHER {
        int32 ID PK "Unique row ID"
        varchar_7 PlotNumber FK "Parent plot"
        varchar_50 DataName "Custom attribute key"
        varchar_255 DataItem "Custom value"
    }

    PROJECT_AUDIT {
        int32 ID "Target child row ID"
        varchar_7 PlotNumber FK "Edited plot"
        varchar_100 User "Editor identity"
        varchar_50 Table "Target table suffix"
        varchar_100 EditField "Column name"
        timestamp EditWhen "Mutation timestamp"
        text BeforeEdit "Prior value"
        text AfterEdit "New value"
        boolean Restore "Rollback selection flag"
    }

    PROJECT_METADATA {
        int32 ID PK "Unique row ID"
        varchar_20 ProjectID "Width 20 vs Env 30!"
        int16 StartDate "Year 1900-2500"
        varchar_255 ProjectTitle "Study title"
        varchar_255 EcosysCollectionStandard "DEIF/LMH25 standard"
        int32 BAPID "<= 99999"
    }

    SITE_UNIT_SU {
        varchar_7 PlotNumber UK "1 unit per plot in SU"
        varchar_255 SiteUnit "Assigned unit code"
    }

    HIERARCHY_NODE {
        int32 ID PK "Node ID"
        varchar_255 Name UK "Unit/branch (~ prefix = break)"
        int32 Parent FK "Parent node ID"
        int16 Level "1 (Superclass) to 11 (Site Series)"
    }

    LUMP_TABLE {
        varchar_50 LumpCode "Target combined taxon"
        varchar_8 SppCode UK "Source species code"
        boolean Use "Active flag (-1/0)"
    }

    MASTER_SITE_UNIT_LIST {
        int32 ID PK "Master unit ID"
        varchar_50 SiteSeries "ZZZZsssvp/## mask"
        varchar_120 SiteSeriesLongName "English name"
        int16 Level "Default 11"
    }

    SPECIES_ALL_SPECS {
        varchar_255 Code "Accepted 7/8-char code"
        varchar_255 OldCode "Synonym code"
        varchar_255 ScientificName "Latin binomial"
        int32 Lifeform "1-14 lifeform class"
        varchar_255 Codetype "u=accepted, s=synonym"
    }

    VPICS {
        int32 ID PK "Photo row ID"
        varchar_7 PlotNumber "Linked plot"
        varchar_255 PicDir "Directory path"
        varchar_255 PicName "Image filename"
    }

    PROJECT_TREEPLOT {
        varchar_7 PlotNumber PK,FK "Parent plot (composite PK)"
        varchar_30 SubPlot PK "Subplot identifier"
        int32 MeasurementID PK "Measurement cycle"
        boolean CruisePlot "Access -1/0 (+ 4 plot flags)"
        double BAF "Basal area factor"
        double DBHLimit "Minimum DBH cm"
        int16 StandAge "Stand age years"
        varchar_100 BECSiteUnit "BEC site unit"
    }

    PROJECT_TREES {
        varchar_7 PlotNumber FK "Parent plot"
        varchar_30 SubPlot "Subplot identifier"
        int32 MeasurementID "Measurement cycle"
        int32 TreeNum "Tree number"
        varchar_3 TreeSpp "3-char tree species code"
        double DBH "Diameter at breast height cm"
        double TotalHtCalc "Total tree height m"
        double BasalArea "Basal area (m2/ha)"
        double SI50 "Site Index at age 50"
    }
```

---

## 3. Core Project Entities (`VP08` 8-Table Canonical Specification)

Every valid `VP08` project (in `VPro64.accdb`, `BECMaster_fixing.accdb`, `r/data-raw/projects/Sample_*.sql`, and `app/internal/vprocore/sqlitecontext.go:332-360`) consists of **eight required tables** sharing a `<Project>_` prefix, tagged via Access `TableDef.Properties("Description")` or SQLite `_table_metadata (table_name TEXT PRIMARY KEY, description TEXT)`.

### 3.1 `<Project>_Env` — Plot Site, Location, Soil Summary, SIVI & CHARS (`112 Columns`, Tag `VP08`)
Verified identically across `VPro64.accdb :: Sample_Env`, `BECMaster_fixing.accdb` (71,567 rows), `r/data-raw/projects/Sample_Env.sql:2-121`, and `app/` `projectcreationddl.go`:
* **Primary Key & Indexes:** `PlotNumber VARCHAR(7) NOT NULL` (`uidx_<P>_Env_PlotNumber`), `idx_<P>_Env_ProjectID` (`ProjectID`), `idx_<P>_Env_AirPhotoNum` (`AirPhotoNum`).
* **Column Groups (All 112 Columns):**
  1. **Identity & Survey Header (`Cols 0–9`):** `PlotNumber (Text 7, PK)`, `FieldNumber (Text 50)`, `ProjectID (Text 30)`, `FSRegionDistrict (Text 7)`, `Date (DateTime)`, `SiteSurveyor (Text 30)`, `PlotRepresenting (Text 255)`, `Location (Text 255)`, `Ecosection (Text 3)`, `NtsMapSheet (Text 8)`.
  2. **Georeferencing (`Cols 10–18`):** `Longitude (Double / Float64 — positive West in legacy BC plots, converted on KML/map output)`, `Latitude (Double / Float64)`, `UTMZone (Text 2 — Zones 8..11 in BC)`, `UTMEasting (Single)`, `UTMNorthing (Single)`, `LocationAccuracy (Int16, m)`, `AirPhotoNum (Text 20)`, `XCoord (Single)`, `YCoord (Single)`.
  3. **Field BEC & Edatopic Classification (`Cols 19–29`):** `Zone (Text 4)`, `SubZone (Text 8)`, `SiteSeries (Text 5)`, `SiteModifier1 (Text 5, GIF/SIVI)`, `SiteModifier2 (Text 5)`, `TransDistrib (Text 3, codes 1–8)`, `RealmClass (Text 5, 35 non-forested codes)`, `MapUnit (Text 15)`, `SnowCoverregime (Text 1, CHARS SCR)`, `MoistureRegime (Text 3, rSMR 0–8)`, `NutrientRegime (Text 2, rSNR A–F)`.
  4. **Stand Structure, Topography & Exposure (`Cols 30–47`):** `SuccessionalStatus (Text 3)`, `StructuralStage (Text 6, 1a–7b incl. 2023 3c/3d)`, `StructuralStageMod (Text 1)`, `StandAge (Int16, yr)`, `Elevation (Int16, m)`, `SlopeGradient (Single, %)`, `Aspect (Int16, 0–359 or 999 level)`, `MesoSlopePosition (Text 3)`, `SurfaceShape (Text 3)`, `SurfaceTopographyType (Text 3)`, `SurfaceTopographySize (Text 2)`, `WaterSource (Text 5)`, `Photo (Text 50)`, `Exposure1 (Text 2)`, `Exposure2 (Text 2)`, `SiteDisturbance1 (Text 8)`, `SiteDisturbance2 (Text 8)`, `SiteDisturbance3 (Text 8)`.
  5. **Surface Substrate & Site Notes (`Cols 48–54`):** `SubstrateDecWood`, `SubstrateBedRock`, `SubstrateRocks`, `SubstrateMineralSoil`, `SubstrateOrganicMatter`, `SubstrateWater` (all `Single`, domain sum = `100%`), `SiteNotes (Memo)`.
  6. **Geology & Two-Stratum Terrain (`Cols 55–69`):** `SoilSurveyor (Text 30)`, `BedrockGeology1..3 (Text 4 x3)`, `CoarseFragLith1..3 (Text 12 x3)`, `TerrainTextureSurf (Text 3)`, `SurficialMaterialSurf (Text 6)`, `SurfaceExpSurf (Text 3)`, `GeoMorProSurf (Text 3)`, `TerrainTextureSubSurf (Text 3)`, `SurficialMaterialSubSurf (Text 6)`, `SurfaceExpSubSurf (Text 3)`, `GeoMorProSubSurf (Text 3)`.
  7. **Pedon Hydrology, Soil & Humus Summary (`Cols 70–85, 92–93`):** `FloodingRegimeFreq (Text 7)`, `MoistureRegimeSub (Text 3)`, `FloodingRegimeDur (Text 2)`, `SoilDrainage (Text 5)`, `SeepageDepth (Int16, 999=absent)`, `RootRestrictingType (Text 1)`, `RootRestrictingDepth (Int16)`, `RootZoneParticleSize (Text 6)`, `RootingDepth (Int16)`, `SoilClassSubGroup (Text 4)`, `SoilClassGroup (Text 4)`, `HumusForm (Text 4)`, `HumusFormPhase (Text 50)`, `pHMethodCodeMineral (Text 3)`, `pHMethodCodeOrganic (Text 3)`, `SoilNotes (Memo)`, `HydroGeoSystem (Text 3)`, `HydroGeoSubSystem (Text 2)`.
  8. **Vegetation Summary & Session Flags (`Cols 86–91, 94–96`):** `VegSurveyor (Text 30)`, `StrataCoverTree`, `StrataCoverShrub`, `StrataCoverHerb`, `StrataCoverMoss` (`Single x4`), `VegNotes (Memo)`, `SpeciesListComplete (Boolean)`, `Temporary (Text 100)`, `Flag (Boolean)`.
  9. **FS1333 SIVI & CHARS Extensions (`Cols 97–111`):** `SV_PolygonNumber (Text 25)`, `SV_FloodPlain (Boolean, Default 0)`, `SV_StandAgeEstMeas (Text 2)`, `SV_StandHeight (Single)`, `SV_StandHeightEstMeas (Text 2)`, `SV_CanopyComposition (Text 50)`, `SV_SoilDepth (Single)`, `SV_RootZoneTexture (Text 100)`, `SV_PercentCoarseFrags (Single)`, `SV_GleyingMottlingCM (Single)`, `SV_WaterTableCM (Single)`, `SV_FullCruiseCard (Text 50)`, `SV_AhorizonType (Text 5)`, `SV_AhorizonDepth (Single)`, `ActiveLayerDepth (Single, CHARS)`.

### 3.2 `<Project>_Admin` — Administrative, QA & Classification Record (`20 Columns`, Tag `VP08`)
Split out of `<Project>_Env` in `VP08` (`VPro 19/64`) and rejoined 1:1 via `USysEnv` (`INNER JOIN [<P>_Admin] ON [<P>_Env].PlotNumber = [<P>_Admin].Plot`) (`VPro64_forAI/Modules/V7mdlSetCurrent.txt:23-135`; `r/data-raw/projects/Sample_Admin.sql:2-26`):

| Col # | Column Name | Type & Width | Constraints & Ecological / System Semantics |
|---:|---|---|---|
| `0` | `Plot` | `Text(7)` (`Text(255)` in `Sample_Admin` template drift!) | `NOT NULL`, `UNIQUE`, `FK -> <P>_Env(PlotNumber) ON UPDATE CASCADE ON DELETE CASCADE` |
| `1` | `StartDate` | `Int16` | Validation `Between 1900 And 2500`; intended composite metadata key year |
| `2` | `PlotType` | `Text(10)` | `Ground`, `Visual`, `Note`, `FS882`, `Other`, `Full` |
| `3` | `PlotSize` | `Single` | Plot area in $\text{m}^2$ (standard FS882 = `400`) |
| `4` | `ProvinceStateTerritory` | `Text(255)` | Jurisdiction code (e.g., `BC`, `YT`, `NT`, `NU`, `AB`) |
| `5–7` | `SitePlotQuality`, `VegPlotQuality`, `SoilPlotQuality` | `Text(15)` each | `Poor`, `Fair`, `Good`, `Excellent` (mapped `1..4` in report QC filters) |
| `8` | `UpdatedFromCards` | `Boolean` | Entry & card verification complete flag (formerly `Complete`) |
| `9` | `EnteredBy` | `Text(50)` | Data entry technician name/initials |
| `10` | `UserSiteUnit` | `Text(100)` | Analyst's working unit assignment (`SU Into Env` / `Env Into SU` target) |
| `11` | `BECSiteUnit` | `Text(100)` | **Custodian-restricted** corporate BEC correlation unit |
| `12–13` | `SiteUnitShortName`, `SiteUnitLongName` | `Text(50)`, `Text(100)` | Cached unit short/long names |
| `14` | `OfficeNotes` | `Memo` | Post-survey review & correlation notes |
| `15` | `HumusThickness` | `Single` | Calculated organic mantle thickness ($\text{cm}$, protected field) |
| `16–17` | `GIS_BGC`, `GIS_BGC_VER` | `Text(255)`, `Int16` | Intersected provincial BGC polygon label & map version (added Dec 8, 2017) |
| `18` | `BEC_Use` | `Text(255)` | BEC master suitability code (added Oct 16, 2019; filtered in Summary Veg QC) |
| `19` | `StrataCoverTotal` | `Single` | Calculated total vegetation cover (protected field) |

### 3.3 `<Project>_Veg` — Wide Multi-Strata Species Observations (`44 Columns`, Tag `VP08`)
Stores vertical canopy cover, height, voucher status, and cultural/forage attributes (`VPro64.accdb :: Sample_Veg`; `r/data-raw/projects/Sample_Veg.sql:2-53`; `app/` `plotchild.go:23-65`):
* **Critical Schema Quirks:**
  1. **No Composite Primary Key on `(PlotNumber, Species)` and Non-Unique `ID`:** Dropped after `VP06` because Access subforms (`SubVegA`, `SubVegC`, `SubVegD`) insert separate partial rows when the same species occurs in multiple strata (e.g., *Tsuga heterophylla* in `A2`, `B2`, and `D` seedlings) until consolidated by `OptimizeVeg` (`VPro64_forAI/Modules/V7mdlOptimizeVeg.txt:4-63`). SQLite preserves this exact contract (`r/data-raw/projects/Sample_Veg.sql:46-52`).
  2. **`HeightB` Type Anomaly:** Column `22` (`HeightB`) is `VARCHAR(255)` in Access `VP08` and SQLite, whereas `Height1..6` and `HeightA` are `Single` (`Float32`)!
* **Layer-to-Column Mapping (`LayerCode` & `LMH25_2023_web.pdf` PDF pp. 104–117):**

| Columns | Field Card Code | Ecological Layer Definition |
|---|---|---|
| `PlotNumber (Text 7)`, `Species (Text 8)`, `Layer (Text 2)`, `ID (Int32)`, `Flag (Bool)` | Plot + `GENUSPP#` | Foreign key to `_Env(PlotNumber) CASCADE`; 7/8-char code in `USysAllSpecs` / `USysUserSpp` |
| `Cover1`, `Height1` | **`A1`** (`Layer 1`) | Dominant / emergent / veteran trees ($>10\text{ m}$) |
| `Cover2`, `Height2` | **`A2`** (`Layer 2`) | Main tree canopy ($>10\text{ m}$) |
| `Cover3`, `Height3` | **`A3`** (`Layer 3`) | Sub-canopy / suppressed trees ($>10\text{ m}$) |
| `TotalA`, `HeightA` | **`A`** (`Strata A`) | Total tree stratum cover % & height m (overrides `Cover1+2+3` in strata rollups) |
| `Cover4`, `Height4` | **`B1`** (`Layer 4`) | Tall shrubs & tree regen ($2\text{–}10\text{ m}$) |
| `Cover5`, `Height5` | **`B2`** (`Layer 5`) | Low shrubs ($0.15\text{–}2\text{ m}$) |
| `Cover5a..5c`, `Height5a..5c` | **`B2a`, `B2b`, `B2c`** | **CHARS** extended Arctic/subarctic shrub height sub-layers (added Oct 14, 2014) |
| `TotalB`, `HeightB (Text 255)` | **`B`** (`Strata B`) | Total shrub stratum cover % & height (overrides `Cover4+5+5a..5c` in strata rollups) |
| `Cover6`, `Height6` | **`C`** (`Layer 6`) | Herb layer + 76 specified dwarf woody species ($<15\text{ cm}$, `LMH25` Table 3.1) |
| `Cover7` | **`D` / `Dh`** (`Layer 7`) | Bryophytes, terrestrial lichens, liverworts & $<2\text{ yr}$ seedlings on humus/soil |
| `Cover8` | **`Dw`** (`Layer 8`) | Epixyls — bryophytes/lichens on decaying wood |
| `Cover9` | **`Dr`** (`Layer 9`) | Epiliths — bryophytes/lichens on rock |
| `Cover10` | **`E` / `Ep`** (`Layer 10`) | Epiphytes — bryophytes/lichens on living trees/shrubs |
| `Collected (Text 1)` | **`?`** | Voucher specimen status (`NULL`, `'C'` collected, `'V'` verified in SIVI) |
| `LL (Int32)`, `AF`, `DC`, `UT`, `VI (Int16)`, `PV (Int32)`, `PG`, `FFA`, `Cultural1..2`, `Other1..2 (Int16)` | **`Veg Other`** (`LMH25` App. 3.1) | Lichen Loading (`0–5`), Available Forage ($\text{g/m}^2$), Distribution (`1–9`), Utilization (`0–5`), Vigour (`0–4`), Phenology Veg/Gen, Fruit/Flower (`0–6`), Cultural/NTQ & custom codes |

### 3.4 `<Project>_Humus` (`18 Columns`) & `<Project>_Mineral` (`28 Columns`) — Soil Pedon Tables
* **`<Project>_Humus` (`r/data-raw/projects/Sample_Humus.sql:2-24`):** `ID (PK)`, `PlotNumber (FK CASCADE)`, `Horizon (Text 8: L, F, H, Of, Om, Oh, S)`, `UpperDepth (Single)`, `LowerDepth (Single)`, `HumusStructureDegree (Text 1)`, `HumusStructureKind (Text 5)`, `MycelAbundance (Text 1)`, `FecalAbundance (Text 1)`, `RootsAbundance (Text 6)`, `RootsSize (Text 6)`, `vonPost (Int16, 1–10)`, `HumusFormpH (Single)`, `Consistence (Text 2)`, `Character (Text 2)`, `Fauna (Text 4)`, `Comment (Memo)`, `Flag (Boolean)`. Ordered in `r/` and `app/` by `UpperDepth DESC` for upland `L/F/H` horizons (upward from `0 cm`) and `UpperDepth ASC` for wetland `Of/Om/Oh` horizons (`r/R/plot_soil_hierarchy.R`).
* **`<Project>_Mineral` (`r/data-raw/projects/Sample_Mineral.sql:2-34`):** `ID (PK)`, `PlotNumber (FK CASCADE)`, `Horizon (Text 8: A, B, C, R, W + modifiers)`, `UpperDepth (Single)`, `LowerDepth (Single)`, `PitDepthLimit (Text 1: '+')`, `Colour (Text 14: Munsell)`, `ASP (Int16: 1–8)`, `Texture (Text 4)`, `PercentCoarseFragsGravel`, `PercentCoarseFragsCobbles`, `PercentCoarseFragsStones`, `PercentCoarseFragsTotal` (`Int16 x4`), `PercentCoarseFragsShape (Text 1: R/S/A/T)`, `RootsAbundance (Text 6)`, `RootsSize (Text 6)`, `MineralStructureClass (Text 3)`, `MineralStructureKind (Text 7)`, `MineralFormpH (Single)`, `MottlesAbundance (Text 1)`, `MottlesSize (Text 1)`, `MottlesContrast (Text 1)`, `ClayFilmsFreq (Text 2)`, `ClayFilmThickness (Text 3)`, `Effervescence (Text 2)`, `Porosity (Text 1)`, `Comments (Memo)`, `Flag (Boolean)`. Ordered by `UpperDepth ASC, Horizon ASC, ID`.

### 3.5 `<Project>_Other` (`11 Columns`), `<Project>_Audit` (`11 Columns`) & `<Project>_Metadata` (`75 Columns`)
* **`<Project>_Other` (`Sample_Other.sql:2-17`):** `ID (PK)`, `PlotNumber (FK CASCADE)`, `DataName (Text 50)`, `DataItem (Text 255)`, `UserItem1..3 (Text 255 x3)`, `UserFlag1..3 (Boolean x3)`, `Flag (Boolean)`.
* **`<Project>_Audit` (`Sample_Audit.sql:2-19`):** `Project (Text 100)`, `User (Text 100)`, `PlotNumber (Text 7, FK CASCADE)`, `Table (Text 50)`, `EditField (Text 100)`, `EditWhen (Timestamp, indexed)`, `BeforeEdit (Text)`, `AfterEdit (Text)`, `Restore (Boolean)`, `Flag (Boolean)`, `ID (Int32, target child row ID — `NULL` for header/table-level events; NOT an AutoNumber PK!)`. Default session `AuditStrength` in `app/` is `3` (`Edit, Add & Delete`).
* **`<Project>_Metadata` (`Sample_Metadata.sql:2-85`, Tag `VP07` / `VP08`):** `ID (PK)`, `ProjectID (Text 20 — note width mismatch vs Env.ProjectID Text 30!)`, `StartDate (Int16, 1900–2500)`, `EndDate (Int16)`, agency/leader/study-area text fields, methodology codes (`ProjectType`, `EcosysCollectionStandard`, `VegCoverMethod`, `PlotMethod`, `MensurationMethod`, `GeoRefMethod`, `Datum`, `CoordinateSystem`), 9 `Collected* (Int16: 1=complete, 2=partial, 3=none)` + `DataQuality*` pairs (`Site, Veg, Soil, Terrain, Mens, CWD, WildTree, SoilChem, WildlifeHabitatAssessment`), library stamps (`AllSpecs`, `TableOfLists`), 15 `Cover*Description` fields (`A1..Cover10`), `BAPID (Int32 <= 99999)`, `DateLastEdited`, `Notes`.

### 3.6 Optional Mensuration Tables: `<Project>_TreePlot` (`26 Columns`) & `<Project>_Trees` (`43 Columns`)
Powering **FS882 Card 4 (Mensuration)** (`app/internal/vprocore/mensuration.go`, `app/internal/plotentry/mensuration_service.go`, `app/internal/datasheet/datasheet_schema.go`, `app/internal/accessimport/mensuration.go`, `app/internal/interchange/accessprojectimport*.go`, `app/internal/projectops/`, `r/R/read_mensuration.R`, `app/frontend/src/entry/FS882CardMensuration.svelte`), these two optional project tables are created lazily on demand (`EnsureMensurationTables`) or auto-imported from legacy `VP05` / `VTrees` / `SIBEC` Access databases (both during full-project `ImportAccessProject` and standalone `ImportAccessStandaloneMensuration`), preserved across `SaveProjectAs`, `ExportSplinterProject`, `CompareProjects`, and 3-way `Merge`, and readable in R via `vpro_read_mensuration()`, `vpro_tree_plot()`, and `vpro_trees()` while keeping the 8 core `VP08` tables backward-compatible:

* **`<Project>_TreePlot` (`26 Columns`, Composite PK `(PlotNumber, SubPlot, MeasurementID)`):**
  * **Identity & Classification (`Cols 0–8`):** `PlotNumber (Text 7, literal text)`, `SubPlot (Text 30)`, `MeasurementID (Int32)`, `MensurationID (Text 255)`, `Zone (Text 10)`, `SubZone (Text 15)`, `FIZ (Text 2)`, `TreeSurveyor (Text 30)`, `Date (Text/DateTime)`.
  * **Plot Type Flags (`Cols 9–13`, Access BOOLEAN `-1`/`0`):** `CruisePlot`, `CWDPlot`, `WildlifePlot`, `InformalPlot`, `SiteIndexPlot`.
  * **Mensuration Design & Context (`Cols 14–25`):** `BAF`, `DBHLimit`, `StandAge`, `PlotSize`, `SeralStage (Text 255)`, `FSRegionDistrict (Text 7)`, `Location (Text 255)`, `BECSiteUnit (Text 100)`, `StandAgeVPro`, `SiteSeries (Text 5)`, `Comment (Memo)`, `DataSource (Text 255)`.
* **`<Project>_Trees` (`43 Columns` + SQLite `rowid`):**
  * **Tree Identification & Dimensions (`Cols 0–12`):** `PlotNumber (Text 7)`, `SubPlot (Text 30)`, `MeasurementID (Int32)`, `TreeNum (Int32)`, `TreeSpp (Text 3)`, `DBH`, `DBHClass`, `TotalHtCalc`, `HeightClass`, `CountAge`, `CountHT`, `TotalAge`, `AgeNote (Text 255)`.
  * **Health, Pathology & Damage (`Cols 13–24`, Byte `0..255` indicators on `TreeHealth` & 8 pathology cols):** `TreeHealth`, `TreeOrigin (Text 1)`, `Conks`, `BlindConks`, `Scars`, `ForkOrCrook`, `FrostCrack`, `Mistletoe`, `RottenBranch`, `DeadOrBrokenTop`, `DamageType (Text 3)`, `DamageSeverity (Text 1)`.
  * **Crown, Wildlife & Condition (`Cols 25–35`, Byte `0..255` on 6 wildlife/condition cols):** `CrownClass (Text 1)`, `Ht2LiveCrown`, `Appearance`, `CrownCondition`, `BarkRetention`, `WoodCondition`, `LichenLoading`, `MossLoading`, `WildLifeUse (Text 17)`, `TreeNotes (Memo)`, `LiveDead (Text 255)`.
  * **Stand & Site Index Metrics (`Cols 36–42`, Double on `CuVolume`, `SPH`, `BasalArea`, `SiteIndex24`, `SI50`):** `CuVolume`, `SPH`, `BasalArea`, `SiteIndexID (Int64)`, `SiteIndex`, `SiteIndex24`, `SI50`.
* **Invariants:** Literal text `PlotNumber` (`typeof='text'`), UTF-16 code-unit limits enforced on all text columns (`vprocore.TreePlotTextMaximum` / `TreesTextMaximum`), Access `-1`/`0` booleans preserved in SQLite (`nil -> 0` on import for the 5 `NOT NULL` plot flags) and `<Project>_Audit` (`Table = '_TreePlot'` / `'_Trees'`), `'Ver03'`/`'VP08'` `_table_metadata` tags preserved, orphan mensuration rows quarantined into `__VPRO_ImportQuarantine`, atomic `BEGIN IMMEDIATE` mutations gated by `CheckEditLock()`, and full inclusion in `UniversalDatasheetGrid`, `projectops` (`SaveProjectAs`, `ExportSplinterProject`, `CompareProjects`, 3-way `Merge`), `ExportProjectToVPro64`, `vpro-web` filtered `vpro64` subset downloads, and R `vpro_read_mensuration()` / `vpro_tree_plot()` / `vpro_trees()`.

---

## 4. Classification, Profiling, Lumping & Reference Entities

| Entity / Table Pattern | Cols | Tag | Key Schema & Domain Role |
|---|---:|---|---|
| **`<Name>_SU`** | `2` | `VP04` | `PlotNumber VARCHAR(7) UNIQUE`, `SiteUnit VARCHAR(255)` (indexed). Simultaneous **plot subset filter** (via `Filtered_Env` / `USysEnv`) and **working site-series mapping** (`Sample_SU.sql:2-9`). Standalone Access `*_SU` databases convert and attach directly without requiring `*_Env` (`ImportAccessStandaloneSU`, case-insensitive `CutTableSuffixFold`); editable via Dual-Pane tree or virtualized 2-column `Flat SU Table` (w/ Excel `.xlsx`/`.csv`/`.tsv` import & TSV clipboard). Guarded write-back in `r/R/writeback.R` (`vpro_write_su()`) and `app/internal/classification/` refuses `Master*` / `USys*` targets and requires `overwrite = TRUE` before replacing existing `*_SU` tables. |
| **`<Name>_Hierarchy`** | `10` | `VP04` | `ID INTEGER PK`, `Name VARCHAR(255) UNIQUE`, `Parent INTEGER`, `Level SMALLINT (1..11)`, `Tag`, `MyOrder`, `ChildID`, `StartChild`, `LastChild`, `Flag`. Adjacency-list tree; `'~'` prefix on `Name` marks report/export **breakpoints** (`Sample_Hierarchy.sql:2-19`); standalone Access `*_Hierarchy` databases attach directly without requiring `*_Env` (`ImportAccessStandaloneHierarchy`); future flat-table/source redesign deferred per `D-08` & `D-20`. |
| **`<Name>_Lump`** | `3` | `VP05` | `LumpCode VARCHAR(50)`, `SppCode VARCHAR(8) UNIQUE`, `Use BOOLEAN`. Non-destructive query-time species synonym/complex folding (`Sample_Lump.sql:2-9`). |
| **`<Name>_Profile`** | `9` | `VP05-2` | `Order SMALLINT`, `Table`, `Field`, `Operator`, `Layer`, `Species`, `Criteria`, `Operation`, `PlotCount INTEGER`. Sequential set-algebra query steps (`Sample_Profile.sql:2-12`). |
| **`<Name>_Herbarium`** | `33` | `VP06` | `RecID PK`, `AccessionNumber`, `PlotNumber`, `Species`, `Collectors`, `Photo (BLOB)`, DMS coords, `Print` flag (`VPro64.accdb :: Sample_Herbarium`). |
| **`<Name>_Theme`** | `7` | `VP05` | `LumpCode`, `SppCode UNIQUE`, `ScientificName UNIQUE`, `ColourCode`, `PatternCode`, `FontColour`, `Use` (`VPro64.accdb :: Sample_Theme`). |
| **`VLists.USysAllSpecs`** | `26` | `2026-02-09 (v19)` | `16,728` rows (`16,250` in 2023 `VLists.accda`): `Code`, `OldCode`, `ScientificName`, `EnglishName`, `ShortenedGuideName`, `Lifeform (Int32)`, `Codetype ('u'/'x'/'XX' accepted, 's' synonym)`, `TaxonLevel`, `Report`. Indexed in SQLite read-models. |
| **`VLists.USysTableOfLists`** | `10` | `LMH25 (2023)` | `1,566` rows (`1,558` in 2023 + `LMH25 2023` additions): `ListName`, `ListFilter`, `ItemOrder`, `Item`, `ItemDescription`, `FieldUsedIn`, `ValidateLoops`, `Validate (Bool)`. Master picklist & environment validation dictionary. |
| **`VLists.MasterSiteUnitList`** | `5` | `BECdb v13 (2026)` | `6,067` rows (`3,504` in 2023; paired with `8,900` rows in `USysSiteSeriesNames` & `331` in `USysZoneList`): `ID PK`, `SiteSeries` (`ZZZZsssvp/##` 12-char mask), `SiteSeriesLongName`, `SiteSeriesScientificName`, `Level (11)`. Unioned with `VUser.UserSiteUnitList`. |
| **`VLists.USysSppAttributes`** | `29` | `BEC 04April2012` | `8,262` rows: `Code`, `Climate`, `Est_ASMR`, `Est_SNR`, `Wetland_Ind`, `WeedStatus`, `RedBlueList` (drives fail-closed `0.1°` ~10 km lat/lon & `10,000 m` UTM rare-plant coordinate truncation), `SRank`, `GBear*`, `Cow_Forage`, `Poison_*`. |

---

## 5. Modern SQLite Compatibility Views (`app/`) & Durable `__VPRO_*` Tables (`app/` & `r/`)

To preserve 100% query compatibility with Access's rewritten `QueryDefs` without mutating shared database files on context switches, **`app/` (`VPro Desktop`)** synthesizes **temporary `:memory:` session views** on its pinned read coordinator (`app/internal/vprocore/sqlitecontext.go:363-444`), whereas **`r/` (`vpro` SDK)** executes direct parameterized `RSQLite::SQLITE_RO` queries (`typeof(PlotNumber) = 'text'` + `CAST(PlotNumber AS BLOB) = CAST(? AS BLOB)`) without creating `TEMP` `USys*` views:
* `Filtered_Env`, `USysEnv` (`<P>_Env INNER JOIN <P>_Admin`, restricted by `EXISTS (SELECT 1 FROM <SU>_SU ...)` when an SU is active), `USysVeg`, `USysVegA`, `USysVegB`, `USysVegC`, `USysVegD`, `USysHumus`, `USysMineral`, `USysOther`, `USysAuditTrail`, `USysMetadata`, `MasterSiteUnitList`, `MasterUnitList_Hierarchy`, `USysSU`, and `USysHierarchy`.

Additionally, `app/` and `r/` persist **strict-schema `__VPRO_*` technical tables** inside target `.db` files to prevent Access `GenUniqueID()` deleted-ID collisions, cache downscaled climate normals, quarantine orphan Access import rows, and guarantee idempotent recovery if a UI or sidecar operation disconnects mid-write:

| `__VPRO_*` Table Family | Host `.db` | Architectural Purpose |
|---|---|---|
| `__VPRO_ChildIdentity`, `__VPRO_IdentitySeq`, `__VPRO_HierarchyIdentity`, `__VPRO_ProfileIdentity`, `__VPRO_UserSiteUnitIdentity`, `__VPRO_PictureCreationIdentity`, `__VPRO_PictureDeletionIdentity` | `<Project>.db` / `VUser.db` / `VPics.db` | Monotonic, collision-free 32-bit `ID` reservation across child, hierarchy, profile, user site-unit, and picture deletions/rollbacks (`plotchild.go`, `writeback.R`, `import_access.R`). |
| `__VPRO_PlotClimate`, `__VPRO_RSidecarHistory` | `<Project>.db` | Shared `app/` $\leftrightarrow$ `r/` cache of downscaled `climr` plot climate normals (`PlotNumber PK`, `CoordElevHash`, `RefPeriod`, `MAT..NFFD`) and R sidecar / candidate `*_SU` execution provenance (`climate_cache.R`, `writeback.R`). |
| `__VPRO_ImportQuarantine`, `__VPRO_Quarantine_Veg`, `__VPRO_Quarantine_Humus`, `__VPRO_Quarantine_Mineral` | `<Project>.db` | Non-destructive quarantine of orphan child rows (`PlotNumber` absent from `_Env`, e.g., `BECMaster_fixing.accdb`) captured during streaming Access `.mdb`/`.accdb` import (`accessimport/`). |
| `__VPRO_DatasheetEditHistory`, `__VPRO_HierarchyEditHistory`, `__VPRO_UserSiteUnitHistory`, `__VPRO_MetadataEditHistory`, `__VPRO_SummaryFieldListReceipt` | `<Project>.db` / `<Hierarchy>.db` / `VUser.db` / `VPro64.db` | Structured cell/node/metadata edit history and report-field selection receipts (`datasheet/`, `classification/`). |
| `__VPRO_SUCreationHistory`, `__VPRO_SUFromEnvHistory`, `__VPRO_SUEnvironmentHistory`, `__VPRO_EnvironmentSUHistory`, `__VPRO_ProfileCreationHistory`, `__VPRO_ProfileHistory`, `__VPRO_ProfileSUHistory`, `__VPRO_SpatialAOISUHistory`, `__VPRO_SynthesisSUHistory` | `<Project>.db` / `<SU>.db` | Reversible provenance for `*_SU` creation, `Env <-> SU` transfers, Plot Profiling rules, 3D Map AOI selection, and Diagnostic Synthesis reassignments (`classification/`, `spatial/`, `diagnostics/`). |
| `__VPRO_TwoPageParent`, `__VPRO_TwoPageCHARSParent`, `__VPRO_TwoPage*History` (`ParentEntry`, `CHARSParentEntry`, `Soil`, `Vegetation`, `VegetationLifecycle`) | `<Project>.db` | Idempotent `RequestID` commit receipts and field-level recovery history for Two-Page FS882 & CHARS editors (`twopage/`). |
| `__VPRO_SIVI*History` (15 SIVI parent/veg/creation/deletion/undo receipt tables) & `__VPRO_PictureCreation` / `__VPRO_Picture*History` | `<Project>.db` / `VPics.db` | Atomic Undo/Restore receipts for SIVI/FS1333 & plot photograph lifecycles (`sivi/`, `sourceform/`, `pictures/`). |

---

## 6. Cloud `BECMaster` PostgreSQL 3-Schema Specification (`31` Tables)

`app/internal/cloudsync/schema.go` and `r/R/cloud_pg_ddl.R` maintain byte-identical idempotent DDL across **three isolated PostgreSQL schemas** (`31` tables total, revoking `PUBLIC` privileges and enforcing contributor vs. custodian role grants + Row-Level Security):

| Schema (`Count`) | Canonical Tables | Key Columns, Constraints & Governance Role |
|---|---|---|
| **`becmaster` (`14` tables)** | `schema_migrations`, `env` (`112` `VP08` cols + optional stored PostGIS `geom Point,4326`), `admin` (`20` cols, `FK -> env`), `veg` (`44` cols), `humus` (`18` cols), `mineral` (`28` cols), `other` (`11` cols), `metadata` (`75` cols), `child_identity` (`child_table, id`), `child_identity_watermark` (`child_table, max_id`), `audit`, `merge_ledger`, `snapshots`, `download_log` | Production provincial master repository. `becmaster.audit` stores `audit_seq BIGSERIAL PK`, the 11 `VP08` audit columns, `merge_tx_id UUID`, `prev_hash TEXT NOT NULL`, and **`row_hash TEXT NOT NULL`** (SHA-256 hash chain verified from genesis by `VerifyBECMasterAuditChain` and `vpro_master_audit(..., verify_chain = TRUE)`). `download_log` enforces actor/timestamp attribution via `BEFORE INSERT` trigger. |
| **`staging` (`9` tables)** | `submissions`, `env`, `admin`, `veg`, `humus`, `mineral`, `other`, `metadata`, `audit` | Immutable contributor upload queue keyed by `submission_id UUID`. `staging.submissions` enforces PostgreSQL RLS + `trg_staging_submission_insert` (`status = 'pending'`, `compliance_passed = TRUE`, `db_role = current_user`), while child tables enforce ownership via `trg_staging_*_insert` so `COPY FROM STDIN` (`pgx.CopyFrom`) streams cleanly. |
| **`standards` (`8` tables)** | `library_releases`, `usys_all_specs`, `usys_table_of_lists`, `bec_site_series`, `master_site_unit_list`, `usys_zone_list`, `usys_spp_attributes`, `project_metadata` | Versioned provincial reference catalogues (`release_id PK`, `bec_version`, `taxonomy_version`, `vlists_sha256`, `is_current`, `vlists_gzip BYTEA`) powering atomic `VLists.db` synchronization and server-side `RedBlueList` conservation checks. |

---

## 7. Legacy Schema Version Lineage (`VP02`–`VP08` & Companion Schemas)

| Schema Tag | Application Era | Structural Delta & Import Support in `app/` (`accessprojectimport.go:73-294, 770-833`) |
|---|---|---|
| **`VP02`–`VP04`** | VPro 97 / 2000 / 2002 | Pre-XP tables (`USysV2Veg` normalized 4-col veg; `*_SU` & `*_Hierarchy` introduced at `VP04`). **Unsupported** for direct import in `app/` (`accessprojectimport.go:416-421`). |
| **`VP05`** | VPro XP / 03 (`TemplateVPro03.mdb`) | `Env` (105 cols, split DMS `LatitudeDegrees/Minutes/Seconds`), `Veg` (62 cols incl. `Dist1..10`, `Vig1..10`, `Extra1..10`), plus integrated `_TreePlot`, `_Trees`, `_CWD`, `_CWDPiling`. **Auto-converted to `VP08`** in `app/` (`ImportVPro05` parity). |
| **`VP06`** | VPro 07 / 13 (`TemplateVPro13.accdb`) | ACE `.accdb`; `Env` (105 cols, decimal degrees `Single`), `Veg` (36 cols, composite PK `PlotNumber+Species`); Mensuration moved to `VTrees.accdb`. **Auto-converted to `VP08`** in `app/` (`ImportVPro06` parity). |
| **`VP07`** | VPro 15 (`TemplateVPro15.accdb`) | `Env` expanded to 131 cols (SIVI + CHARS fields); `Veg` expanded to 44 cols (CHARS `Cover5a..5c` + `Veg Other`, PK dropped); added 75-col `Metadata`. **Auto-converted to `VP08`** in `app/` (`ImportVPro07` parity). |
| **`VP08`** | VPro 19 / 64 (`VPro64.accdb`) | **Canonical 8-table schema:** Split 20 admin/QA/BEC columns into `<P>_Admin`; widened `Latitude`/`Longitude` to `Double`; renamed 14 SIVI columns to `SV_*`. **Direct lossless import** in both `r/` and `app/`. |
| **`VTrees Ver03`** | `VTrees.accdb` (legacy companion Access mensuration archive) | Companion Mensuration DB: `<P>_TreePlot` (`26` cols, composite PK `PlotNumber, SubPlot, MeasurementID`) and `<P>_Trees` (`43` cols incl. `SiteIndex24`/`SI50`) **supported natively across `app/` and `r/`** (FS882 Card 4 Mensuration, Datasheet, bundled & standalone Access import, `projectops` lifecycle/merge preservation, VPro64 export, and R `vpro_read_mensuration()`/`vpro_tree_plot()`/`vpro_trees()`); Kozak taper tables (`tblTaperCoefficients` 74 rows, `tblTaperGVAF` 189 rows) remain Phase 2 (`D-09`). |
