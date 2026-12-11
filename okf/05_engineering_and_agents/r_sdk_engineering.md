---
title: "Headless R Companion SDK Engineering Playbook (r/)"
status: active
type: playbook
verified_at: "2026-12-11"
---

# Headless R Companion SDK Engineering Playbook (`r/` — `vpro` Package)

> **Navigation:** [Master Index](../index.md) | **Engineering & Agents:** [Desktop App Engineering](./desktop_app_engineering.md) · `R SDK Engineering` | **Related:** [System Architecture](../02_present_state/system_architecture.md) · [Empirical Oracles](../02_present_state/oracles/DIAGNOSTIC_CLASSIFICATION.md) · [Analytics & Governance](../03_future_architecture/analytics_and_governance.md)

---

## 1. Product Identity & Hard Zero-Shiny Headless Boundary

This playbook preserves every architectural, SQLite WAL concurrency, Access/BEC calibration, PostgreSQL `BECMaster` cloud-governance, and CRAN/`R CMD check` quality-gate rule for the **Headless `vpro` R Companion SDK & Scientific Analytics Package** (`r/`, `R >= 4.4.0`). For concise day-to-day agent rules when working inside `r/`, start at [`r/AGENTS.md`](../../r/AGENTS.md) and root [`AGENTS.md`](../../AGENTS.md).

- **Official Role:** `r/` (`Boostao/vpro` subdirectory `r`, installed via `pak::pak("Boostao/vpro/r")` or `remotes::install_github("Boostao/vpro", subdir = "r")`) is **exclusively the headless `vpro` R Companion SDK** for the **`VPro` 2.0 Desktop Workstation** (`app/` — *VENUS — Vegetation and Environment NexUS — Professional*, **B.C. Ministry of Forests, Research Branch — Biogeoclimatic Ecosystem Classification (BEC) Program**).
- **Target Audience:** BEC research ecologists, quantitative vegetation scientists, spatial/climate modellers, reproducible Quarto / `_targets` pipeline authors operating on local `VP08` SQLite workspaces or Cloud `BECMaster` PostgreSQL, and out-of-process `Rscript --vanilla` invocations from `app/internal/rsidecar`.
- **Desktop GUI Lives Exclusively in `app/`:** `app/` (Wails v3.1.0 + Go `1.27+` + Svelte 5 + SQLite WAL + MapLibre GL JS v6 + WebGPU) owns all interactive FS882 / Two-Page / FS1333 (SIVI) forms, universal datasheet grids, `SU`/`Hierarchy` trees, CRUD dialogs, and 3D WebGPU GIS.
- **Strict Zero Shiny / Widget UI Rule:**
  - `shiny`, `bslib`, `DT`, `rhandsontable`, `shinyTree`, `shinyjs`, `sass`, `leaflet`, and `rappdirs` are **strictly forbidden** in `r/DESCRIPTION` (`Depends` and `Imports`).
  - Never create Shiny modules (`mod_*`), app shells (`ui.R`, `server.R`, `global.R`), HTML widgets, interactive modal prompts, or Access-form GUI clones inside `r/`.
  - `.onLoad()` (`r/R/zzz.R`) must remain fast, 100% offline, non-interactive, and side-effect-free (zero network calls, server launches, global option/state mutations, or automatic DuckDB extension installs).
  - **Retired Historical Baggage:** The 4,130-item Access GUI parity ledger and Access-form-to-Shiny translators remain permanently retired and must never be reintroduced or imitated.

### Core R SDK Scope (`65` `r/R/*.R` Modules, `95` Exports, `46` S3 Methods, `6` Vignettes & `4` Quarto Templates)

All `14` formerly `>800`-line R source files (`9` Wave-1 `>900L` monoliths plus the final `5` `>800L` files: `lmh25_audit.R`, `read_plots.R`, `cloud_master_pull.R`, `cloud_snapshot_publish.R`, and `cloud_master_query.R`) are decomposed into cohesive modules so **`0` R files exceed `800L`** (max remaining file in `r/R/` is `797L` `r/R/cloud_rds_bundle.R`; zero dead unexported helpers after removing unused vpro_clean_posix_path; `r/DESCRIPTION` `Collate:` listing all `65` `r/R/*.R` files 1-to-1; exact `95` exports / `46` S3 methods preserved in `r/NAMESPACE`; strict partial-match & `codetools` clean; and `0E/0W/0N` tarball `R CMD check`):

1. **Workspace & `VP08` SQLite Layer (`workspace_paths.R`, `workspace_discover.R`, `workspace.R`, `import_access_schema.R`, `import_access.R`):** Cross-OS `vpro_data_dir()` / `vpro_config_dir()` discovery honoring shared Desktop/R `config.yml` `System.DataDir` overrides (including Windows links/junctions), WAL-safe `RSQLite` connections (with `tryCatch(..., finally = ...)` / `on.exit()` teardown guards), `VP08` family inspection (`vpro_project_inspect()`, preserving `isTRUE(insp$compatible)` expected by `app/internal/rsidecar`), Access `.mdb`/`.accdb` ingestion helpers, and optional explicit in-memory DuckDB (`sqlite_scanner`) cross-project queries.
2. **Tidy Ecological Extraction, Mensuration & Taxonomy (`read_plots.R`, `read_veg.R`, `read_mensuration.R`, `plot_soil_hierarchy.R`, `standards.R`, `taxonomy_lump.R`):** Tibble/data-frame readers for `Env`, `Admin`, `Veg`, `Humus`, `Mineral`, `Other`, `Audit`, `Metadata`, `*_SU`, `*_Hierarchy` (`~` breakpoint rollups), `*_Lump`, optional FS882 Card 4 Mensuration (`vpro_read_mensuration()`, `vpro_tree_plot()`, `vpro_trees()` + `print`/`as_tibble` S3 methods for `vpro_mensuration` enforcing the exact 26-column `_TreePlot` & 43-column `_Trees` schemas, standalone tree-only DB support, literal leading-zero `PlotNumber`, Access `-1/0/NA -> logical` plot flags, plot/SU scoping, and typed empty tibbles when absent), and harmonized 2026 `VLists.db` (`USysAllSpecs` `BCPlantTaxonomy v19`, `BECdb v13`) + `VUser.db` (`USysUserSpp`) species catalogues.
3. **Standards, Integrity & `LMH25 (2023)` QC Validation (`lmh25_keys.R`, `lmh25_audit.R`, `lmh25_audit_checks.R`, `lmh25_bounds.R`, `lmh25_validate.R`, `utils_domain.R`):** Checks calibrated to `V7mdlReportsValidateVegCodes`, `V7mdlReportsValidateEnvData`, `V7mdlReportValidation`, `V7mdlReportsQualityControl` (`DataQuality` ranks `Poor=1..Excellent=4` + lexical `BEC_Use`), `LMH25 (2023)` pedon/substrate/edatopic rules, and read-only duplicate-species diagnostics (`V7mdlOptimizeVeg.Check4DuplicatedSpecies`).
4. **Community Matrices, Plot Profiling & Multivariate Phytosociology (`community_matrix.R`, `clustering.R`, `profiling.R`):** `plot x species` matrices (layer/strata collapsing, `*_Lump` folding with `99%` cap, `sqrt` / `log1p` / `chord` / `hellinger` / `raw` transforms) directly feeding `vegan`, `vegclust` (`NC`, `FCM`, `KM`, `HCLUST`), `indicspecies` (`multipatt` IndVal), and `labdsv`, plus Plot Profiling set algebra (`Add` $\cup$, `Common` $\cap$, `Subtract` $\setminus$).
5. **Spatial, Climate & Edatopic (`CMD -> aSMR`) Workflows (`spatial_sf.R`, `climate_cache.R`, `climate_normals.R`, `asmr_edatopic.R`, `edatopic.R`):** `sf` (`EPSG:4326` $\leftrightarrow$ `EPSG:3005` BC Albers, GeoPackage `.gpkg`, `PMTiles`/GeoJSON overlays), `terra`, `bcgov/climr` normals (with offline `r/inst/extdata/bgc_climate_normals.csv` BGC lapse fallback + `__VPRO_PlotClimate` cache), and Ministry `CMD -> aSMR` rules (`aSMR_Rules_HalfStep.csv`, `CMD_adjustments.csv`) for paired Relative (`rSMR x rSNR`) and Actual (`aSMR x rSNR`) edatopic grids.
6. **BEC Diagnostic Synthesis & Summary Reports (`diagnostics_prep.R`, `diagnostics_classify.R`, `diagnostics.R`, `pairwise_outliers.R`, `summary_reports.R`):** Presence (`I–V`), Domin-Krajina Significance (`+`, `1–9`), Prominence, Goldstream, BEC Differential/Diagnostic species fidelity (`d`, `dd`, `cd`, `c`, `ic` matching `V7mdlDiagnostic` & `app/internal/diagnostics`), pairwise unit similarity, and LOO misplaced-plot detection.
7. **Guarded Non-Destructive Write-Back & Sidecar CLI (`writeback_helpers.R`, `writeback.R`, `sidecar_cli.R`):** Opt-in transactional write-back (`*_ClusterCandidate_SU`, working `*_SU`, `*_Lump`, `__VPRO_PlotClimate`, `__VPRO_RSidecarHistory`) with `<Project>_Audit` + `__VPRO_*` provenance, plus CLI entrypoints invoked by `app/internal/rsidecar`.
8. **Quarto BEC Reporting (`quarto_guides.R`, `r/inst/quarto/{unit_guide,bgc_synopsis,veg_summary_book,qc_audit}.qmd`):** Reproducible BEC Unit, BGC Subzone, Vegetation Summary, and QC Audit HTML/PDF guides (with standalone `rmarkdown`/`knitr` fallback when Quarto CLI is absent) and `_targets`-ready pure functions.
9. **Cloud `BECMaster` Unified Account Auth, HTTPS Gateway & PostgreSQL Governance (`cloud_auth_session.R`, `cloud_auth.R`, `cloud_http_client.R`, `cloud_pg_{url,credentials,connect,bootstrap,canon,ddl,specs}.R`, `cloud_master_{helpers,pull,pull_helpers,query,query_veg,workspace,standards_sync}.R`, `cloud_sync_helpers.R`, `cloud_staging_{submit,queue,inspect}.R`, `cloud_custodian_{diff,preview,merge_apply,merge}.R`, `cloud_snap_helpers.R`, `cloud_rds_bundle.R`, `cloud_snapshot_{bundle,publish}.R`, `r/vignettes/cloud-becmaster-governance-and-sync.Rmd`):** VPro Account CLI authentication (`vpro_login()`, `vpro_logout()`, `vpro_auth_status()`, storing independent `0600` `<config_dir>/r_auth_session.json` + `r_machine_id`), HTTPS `/api/cloud/v1/*` gateway transport (optional `curl` + `askpass` in `Suggests`, zero `RPostgres` required for end-user cloud workflows, [`D-18`](../04_evidence_and_sources/decisions_and_gaps.md#d-18-unified-vpro-account-auth--isolated-https-cloud-sync-gateway-vpro-sync-apicloudv1-across-desktop-web--r-2026-12-04)), direct PostgreSQL/PostGIS fallback for Custodian/admin seeding, regional WAL `.db` checkout, pre-flight validated staging queue submission, Custodian `SERIALIZABLE` 3-way merge, SHA-256 hash-chained audit verification, and dated `.rds`/SQLite snapshot publishing.

---

## 2. Cross-OS Desktop Workspace & SQLite WAL Interoperability Contract

### 2.1 Exact Directory Resolution (`vpro_data_dir()` & `vpro_config_dir()`)

`r/R/workspace_paths.R` must resolve paths **byte-for-byte identically** to `app/internal/sqlutil/sqlutil_foundation.go` (`UserDataDir()` and `UserConfigDir()`). **Never use `rappdirs`** (on Windows `rappdirs` emits doubled `.../AppData/Local/vpro/vpro`, and on macOS/Linux diverges from Go `os.UserConfigDir()`):

- **`vpro_data_dir()`:**
  1. `getOption("vpro.data_dir")` or `Sys.getenv("VPRO_DATA_DIR")` when non-empty (`normalizePath(..., winslash = "/", mustWork = FALSE)`).
  2. `System.DataDir` configured in `file.path(vpro_config_dir(), "config.yml")` (parsed via hardened `yaml::read_yaml(..., eval.expr = FALSE, handlers = list(expr = function(x) NULL))` with seamless fallback on missing, empty, or malformed YAML — matching Go `sqlutil.UserDataDir()`).
  3. Otherwise by OS (treating empty `""` environment variables as unset):
     - **Windows:** `file.path(Sys.getenv("LOCALAPPDATA"), "vpro")` (fallback: `file.path(Sys.getenv("USERPROFILE"), "AppData", "Local", "vpro")` when `LOCALAPPDATA` is empty).
     - **macOS (`Darwin`):** `file.path(Sys.getenv("HOME"), "Library", "Application Support", "vpro")`.
     - **Linux / Unix:** `file.path(Sys.getenv("XDG_DATA_HOME", unset = file.path(Sys.getenv("HOME"), ".local", "share")), "vpro")`.

- **`vpro_config_dir()` (`config.yml` at `file.path(vpro_config_dir(), "config.yml")`):**
  1. `getOption("vpro.config_dir")` or `Sys.getenv("VPRO_CONFIG_DIR")` when non-empty (`normalizePath(..., winslash = "/", mustWork = FALSE)`).
  2. Otherwise by OS (matching Go `os.UserConfigDir()` + `"vpro"`, treating empty `""` environment variables as unset):
     - **Windows:** `file.path(Sys.getenv("APPDATA"), "vpro")`.
     - **macOS (`Darwin`):** `file.path(Sys.getenv("HOME"), "Library", "Application Support", "vpro")`.
     - **Linux / Unix:** `file.path(Sys.getenv("XDG_CONFIG_HOME", unset = file.path(Sys.getenv("HOME"), ".config")), "vpro")`.

### 2.2 Concurrent SQLite WAL Safety Alongside `app/`

- **Read Connections (Mandatory Default):**
  - Open with `DBI::dbConnect(RSQLite::SQLite(), path, flags = RSQLite::SQLITE_RO)` and register `on.exit(DBI::dbDisconnect(con), add = TRUE)`, or configure managed read handles with `PRAGMA busy_timeout = 5000; PRAGMA synchronous = NORMAL; PRAGMA query_only = ON;`.
  - Percent-encode `#`, `?`, and `%` whenever constructing SQLite `file:` URIs (`?mode=ro`).
  - Never hold idle write transactions, acquire `EXCLUSIVE` locks, or run in-place `VACUUM` against live workspace `.db` files open in the desktop app (`app/`).
- **Guarded Opt-In Write-Back (`BEGIN IMMEDIATE`):**
  - **Permitted write targets only:** `<Name>_ClusterCandidate_SU`, user-confirmed working `<Name>_SU`, `<Name>_Lump`, `__VPRO_PlotClimate`, and `__VPRO_RSidecarHistory`.
  - Set `PRAGMA busy_timeout = 5000; PRAGMA synchronous = NORMAL; PRAGMA foreign_keys = ON;` and wrap every mutation in an explicit `BEGIN IMMEDIATE ... COMMIT` transaction with clean `ROLLBACK` on error.
  - **Hard Refusal Guards:** Unconditionally reject writes targeting `Master*` tables (or prefixes matching `"master"` case-insensitively), `USys*` tables/views, bundled `VLists.db` (`r/inst/extdata/*.db.gz`), or custodian-locked `BECSiteUnit` without explicit authorization. Require `overwrite = TRUE` before replacing existing `*_SU` (`vpro_write_su()`) or `*_Lump` (`vpro_write_lump()`) tables.
  - **Atomic Provenance:** Append `<Project>_Audit` rows and `__VPRO_*` provenance/identity reservations inside the **same** `BEGIN IMMEDIATE` transaction; never reuse deleted child IDs.

---

## 3. Preserved `VP08`, Access Calibration & Empirical Oracle Rules

All ecological calculations and validators in `r/` are anchored to the 9 empirical Access/BEC oracle contracts in [`okf/02_present_state/oracles/`](../02_present_state/oracles/) (where [`VEGETATION_OPTIMIZATION_POLICY.md`](../02_present_state/oracles/VEGETATION_OPTIMIZATION_POLICY.md) holds the duplicate-species diagnosis oracle) and reproducible DAO fixtures in `r/data-raw/oracle/`:

| Empirical Oracle Document | Calibrated Legacy Source & R SDK Contract |
|---|---|
| [`COORDINATE_CONVERSIONS.md`](../02_present_state/oracles/COORDINATE_CONVERSIONS.md) | `V7mdlCoordTools` (`vpro_coordinate_decimal()`, `vpro_coordinate_dms()`, `vpro_coordinate_dm()`) in R `double` precision without VBA `Single` intermediate drift. |
| [`DIAGNOSTIC_CLASSIFICATION.md`](../02_present_state/oracles/DIAGNOSTIC_CLASSIFICATION.md) | `V7mdlDiagnostic.Diagnostic` & `MakeDiagnosticData` (`vpro_classify_diagnostic_codes()`, `vpro_diagnostics()`: `d`, `dd`, `cd`, `c`, `ic`, first-field tie-break, `+ -> 0`, unreachable `ic` under `1..5` presence). |
| [`ENVIRONMENT_CODE_VALIDATION.md`](../02_present_state/oracles/ENVIRONMENT_CODE_VALIDATION.md) | `V7mdlReportsValidateEnvData` (`vpro_validate()`: `USysTableOfLists` `ValidateLoops` expansion e.g. `SiteDisturbance1..3`, `scope = c("su", "project")`, deterministic `$env_codes` + `$skipped_definitions`). |
| [`REPORT_QUALITY_FILTER.md`](../02_present_state/oracles/REPORT_QUALITY_FILTER.md) | `V7mdlReportsQualityControl` (`vpro_filter_plots()`: `QC` vs `QCLV`, `DataQuality` `Poor=1..Excellent=4`, independent missing flags, lexical `BEC_Use >= bec_min`). |
| [`SHORT_VEG_LAYER_MAPPING_DESIGN.md`](../02_present_state/oracles/SHORT_VEG_LAYER_MAPPING_DESIGN.md) | `VPro64.db` `LayerCode` mapping (`Layer1234567` join key vs legacy padded `LayerCode` lifeform bug in `vpro_veg()` & `vpro_summary_veg()`). |
| [`SHORT_VEG_LAYER_STRATA_ORACLE.md`](../02_present_state/oracles/SHORT_VEG_LAYER_STRATA_ORACLE.md) | `ConvertProVeg2V2` & `BuildStrataTable` (`TotalA`/`TotalB` authoritative override vs `99%`-capped sub-layer sum; `cover_precedence` in `vpro_veg()`, `vpro_master_veg()`, `vpro_summary_veg()`, `vpro_matrix()`). |
| [`VALUE_CONVERSIONS.md`](../02_present_state/oracles/VALUE_CONVERSIONS.md) | `V7mdlValueConversions` (`vpro_presence_class()` `roman`/`numeric`, `vpro_significance_class()`, `vpro_prominence_class()`, `vpro_goldstream_class()`, `vpro_cap_percent()`, `vpro_round_ace()` 15-sig-digit rounding). |
| [`VEGETATION_CODE_VALIDATION.md`](../02_present_state/oracles/VEGETATION_CODE_VALIDATION.md) | `V7mdlReportsValidateVegCodes.CheckVegData` (`vpro_validate()$veg_codes`: `USysAllSpecs` + `USysUserSpp`, `OldCode -> Code` synonyms, active-SU vs full-project scope). |
| [`VEGETATION_OPTIMIZATION_POLICY.md`](../02_present_state/oracles/VEGETATION_OPTIMIZATION_POLICY.md) | Read-only duplicate diagnosis (`vpro_validate(ws, scope = "project")$duplicates` & `Check4DuplicatedSpecies`), `First()` order sensitivity, `_Audit` breakage probe, and approved 5-rule deterministic optimization policy. |

### Eight Non-Negotiable Domain Invariants

1. **7-DB SQLite Family & `_table_metadata` (`'VP08'`):**
   - `<Project>.db` (8 core tables per prefix `<P>`: `_Env`, `_Admin`, `_Veg`, `_Humus`, `_Mineral`, `_Other`, `_Audit`, `_Metadata`, plus optional Card 4 mensuration `_TreePlot` [26 cols] and `_Trees` [43 cols] read via `vpro_read_mensuration()` / `vpro_tree_plot()` / `vpro_trees()`), `VPro64.db`, `VLists.db`, `VUser.db`, `VMetaData.db`, `VMessageBoard.db`, `VPics.db` (all 6 support DBs + `Sample.db` uniformly bundled as `*.db.gz` in `r/inst/extdata/` and decompressed on demand into a session temp cache in `r/R/zzz.R`).
   - Never invent `_Env.StartDate` or an `Env -> Metadata` FK (confirmed dead VBA in `V7mdlRelationships`).
   - Preserve shared `<Project>.db` tables: `__VPRO_PlotClimate` (`PlotNumber TEXT PRIMARY KEY`, `CoordElevHash`, `RefPeriod`, `Source`, `MAT`, `MWMT`, `MCMT`, `MAP`, `MSP`, `PAS`, `CMD`, `PPT_05`..`PPT_09`, `PPT_at`, `PPT_wt`, `DD5`, `NFFD`, `ComputedAt`), `<Name>_ClusterCandidate_SU`, `<Name>_SU` (`PlotNumber`, `SiteUnit`), `<Name>_Lump` (`SppCode`, `LumpCode`, `Use`), `<Name>_Hierarchy` (`~Name` breakpoint semantics), and `__VPRO_RSidecarHistory`.
2. **Literal `character` `PlotNumber` (`Text 7`):**
   - Always R `character` and SQLite `TEXT` (`typeof("PlotNumber") = 'text'`, `CAST("PlotNumber" AS BLOB) = CAST(? AS BLOB)` when guarding affinity). Never strip leading zeroes (`'00337'`) across SQL, CSV readers, community matrix row names, `sf` features, or JSON.
3. **Access `BOOLEAN` Storage (`-1` vs `0`):**
   - On-disk SQLite and `<Project>_Audit` rows store **`-1L` = `TRUE`**, **`0L` = `FALSE`**, `NULL` = `NA`. Normalize non-zero integers to `TRUE` on read into R `logical`; serialize `TRUE -> -1L`, `FALSE -> 0L`, `NA -> NULL` on write.
4. **IEEE-754 `float32` Cover Narrowing & `99%` Lumped Cap:**
   - Narrow `double` inputs to IEEE-754 `float32` *before* checking `< 100` (`99.999996 -> 99.99999237 < 100` passes; `99.999999 -> 100.0` rejects).
   - Taxonomic lumping (`<Name>_Lump` where `Use != 0`, `UPPER(TRIM(SppCode)) -> UPPER(TRIM(LumpCode))`) and fallback `TotalA`/`TotalB` sums cap per-layer summed cover at **`99%`** (`pmin(sum_cover, 99)`), never mutating raw `<Project>_Veg`. State explicitly when Pielou probabilistic stratum overlap $100 \times (1 - \prod_i (1 - c_i / 100))$ is used instead of additive sums.
5. **ACE 15-Significant-Digit Rounding & BEC Thresholds:**
   - Format `double` to 15 significant decimal digits before half-away rounding (`1.005 -> 1.01` at 2 decimals) for calibrated Access/Plot Profiling/report outputs.
   - Thresholds: Presence `I–V` (`<= 0.2, 0.4, 0.6, 0.8, > 0.8`), Domin-Krajina Significance `+` (`<= 0.3`, weight `0`) & `1–9` (`<= 1.0, 2.2, 5.0, 10.0, 20.0, 33.0, 50.0, 75.0, > 75.0`), Prominence (`mean_cover * 10 * sqrt(presence)` at `15, 50, 100, 200`), Goldstream (`presence * 100 * sqrt(mean_cover)` at `5, 25, 75, 150, 300, 500`).
6. **Species Catalogue Asymmetry & Layer Mapping:**
   - `VLists.USysAllSpecs.Lifeform` is `INT32` (`LONG`) vs. `VUser.USysUserSpp.LifeForm` `INT16` (`INTEGER`). Exclude synonyms (`LOWER(Codetype) = 's'`) in 5-field `USysAllSpecies` unions and surface conflicting used-code tuples rather than silently picking `First()`. Join short-veg layer keys on `LayerCode.Layer1234567` (never padded `LayerCode.LayerCode`).
7. **`LMH25 (2023)` Soil Horizon Ordering:**
   - **Upland organic (`L`, `F`, `H`):** upward from `0 cm` (`UpperDepth > LowerDepth`, ordered **`UpperDepth DESC`**).
   - **Wetland organic (`Of`, `Om`, `Oh`) & Mineral (`A`, `B`, `C`, `R`, `W`):** downward from `0 cm` (`UpperDepth < LowerDepth`, ordered **`UpperDepth ASC`**).
8. **UTF-16 Code-Unit Limits:**
   - Enforce Access UTF-16 code-unit bounds (`PlotNumber <= 7`, `Species <= 8`, `Horizon <= 8`, `Texture <= 4`, `Colour <= 14`, quality labels `<= 15`) and reject malformed UTF-8 or unpaired surrogates.

---

## 4. Cloud `BECMaster` Unified Auth, HTTPS Gateway & PostgreSQL Governance (`r/R/cloud_*.R`)

`cloud_auth_session.R` / `cloud_auth.R`, `cloud_http_client.R`, `cloud_pg_*.R`, `cloud_master_*.R`, `cloud_sync_helpers.R` / `cloud_staging_*.R` / `cloud_custodian_*.R`, and `cloud_snap_*.R` / `cloud_rds_bundle.R` / `cloud_snapshot_{bundle,publish}.R` interoperate directly with Go `app/internal/cloudsync` and `app/internal/cloudgateway` (`vpro-sync`, `/api/cloud/v1/*`, [`D-18`](../04_evidence_and_sources/decisions_and_gaps.md#d-18-unified-vpro-account-auth--isolated-https-cloud-sync-gateway-vpro-sync-apicloudv1-across-desktop-web--r-2026-12-04)) over the shared 3-schema `BECMaster` contract (`becmaster`, `staging`, `standards`). Both `curl` (HTTPS cloud transport) and `RPostgres` (direct PG fallback) remain optional in `Suggests` so offline users require neither and cloud end users never need `RPostgres` or PostgreSQL credentials:

1. **VPro Account Auth, Independent R Session Store & Dual-Transport Connection (`cloud_auth_session.R`, `cloud_auth.R`, `cloud_http_client.R`, `cloud_pg_{url,credentials,connect}.R`):**
   - `vpro_login()`, `vpro_logout()`, and `vpro_auth_status()` authenticate against `/api/auth/*` (using `askpass` in interactive sessions or explicit password/env in CI, strictly rejecting plain HTTP for non-loopback hosts) and persist an independent `0600` session file at `file.path(vpro_config_dir(), "r_auth_session.json")` bound to `<config_dir>/r_machine_id` so Desktop and R single-use refresh tokens never invalidate each other.
   - `vpro_master_connect(mode = c("auto", "cloud", "pg"), server = NULL, ...)` selects the HTTPS `/api/cloud/v1/*` gateway (`mode = "cloud"`) when a VPro Account session is active (or no PG credentials exist), automatically refreshing expired JWTs on `401` and surfacing server-authoritative roles (`viewer`, `contributor`, `custodian`), while falling back cleanly to direct `RPostgres` (`mode = "pg"`) when explicit `VPRO_PG_*` / `BECMASTER_*` / `.env` / `becmaster.env` credentials are provided (`vpro_has_pg_credentials()`, `vpro_master_disconnect()`, `vpro_master_status()`, `vpro_master_bootstrap()`). `.env*` files must remain excluded in `.gitignore` and `r/.Rbuildignore`.
   - Never print, log, or serialize raw passwords, bearer JWTs, refresh tokens, or unredacted DSNs in `vpro_pg_conn` / `vpro_auth_status` S3 print methods or error conditions.
   - Enforce HTTPS for non-loopback gateway URLs and TLS (`sslmode = "require"` or `"verify-full"`) for all non-loopback PostgreSQL hosts, binding accredited session role/actor context for PostgreSQL Row-Level Security (RLS) policies across the 31 tables in `becmaster`, `staging`, and `standards`.
2. **Accredited Read Queries, Rare-Plant Redaction & Regional WAL Checkout (`cloud_master_*.R`):**
   - `vpro_master_env()`, `vpro_master_veg(..., cover_precedence = c("strata_totals", "sublayer_sum"))`, `vpro_master_soil()`, `vpro_master_audit()`, `vpro_master_standards()`, and `vpro_master_workspace()` return tidy `VP08`-typed tibbles preserving literal `character` `PlotNumber` and `-1/0 -> logical` `BOOLEAN` conversion.
   - Non-custodian roles and published snapshots truncate sensitive Red/Blue-listed rare-plant coordinates (`USysSppAttributes.RedBlueList`) to a `0.1°` (~10 km) geographic / `10,000 m` UTM grid, failing closed if conservation metadata is missing or empty.
   - `vpro_master_pull()` materializes filtered regional or BGC subsets into canonical WAL-mode `VP08` SQLite `.db` files ready for immediate offline use in `app/` or `r/`, atomically recording every checkout in `becmaster.download_log`.
3. **Pre-Flight Compliance Gate, Staging Queue & Custodian `SERIALIZABLE` 3-Way Merge (`cloud_staging_{submit,queue,inspect}.R`, `cloud_custodian_{diff,preview,merge_apply,merge}.R`):**
   - `vpro_staging_submit()` runs mandatory pre-upload compliance validation (`USysTableOfLists`, `USysAllSpecs` taxonomy + `UserSpeciesManifest` capture, 1:N FK integrity, UTF-16/numeric/`LMH25` bounds) before writing an immutable submission bundle into `staging.submissions` (enforced server-side by RLS + `BEFORE INSERT` compliance/role triggers).
   - `vpro_staging_list()`, `vpro_staging_inspect()`, and `vpro_staging_diff()` compute deterministic plot- and field-level 3-way merge previews (`added`, `identical`, `fast_forward`, `conflict`) against baseline watermarks.
   - `vpro_staging_merge()` requires `custodian` role authorization and executes inside a **`SERIALIZABLE` PostgreSQL transaction**: applies explicit conflict resolutions (`accept_source` vs. `keep_target`), allocates monotonic `becmaster` `child_identity` IDs (never reusing deleted child IDs), advances watermarks, records `becmaster.merge_ledger`, and appends SHA-256 hash-chained `becmaster.audit` entries (`prev_hash` $\rightarrow$ `row_hash`).
   - `vpro_master_audit(..., verify_chain = TRUE)` cryptographically verifies the unbroken `prev_hash` $\rightarrow$ `row_hash` SHA-256 chain across `becmaster.audit`. `vpro_staging_reject()` records structured rejection provenance, and `vpro_master_standards_sync()` publishes or pulls versioned `BCPlantTaxonomy v19` & `BECdb v13` releases with atomic local `VLists.db` swap.
4. **Approved Dataset Snapshots (`cloud_snap_*.R`, `cloud_rds_bundle.R`, `cloud_snapshot_bundle.R`, `cloud_snapshot_publish.R`):**
   - `vpro_master_publish_snapshot()`, `vpro_master_list_snapshots()`, `vpro_export_rds()`, and `vpro_import_rds()` cut, register, and round-trip SHA-256-verified `.rds` and read-only SQLite snapshots carrying pinned `AllSpecs` / `TableOfLists` / `BECdb` version stamps (`Schedule A 1.iii, 2.i`).

---

## 5. Self-Contained Fixtures, Opt-In Oracle Tests, R Toolchain & Mandatory Quality Gates

- **Hermetic Default Runs & Declarative External Fixtures (`CI == local`):** Default `testthat::test_local()` and tarball `R CMD check` runs are 100% self-contained using bundled `r/inst/extdata/*.db.gz` seeds and in-tree synthetic fixtures (zero external sibling repository requirements). Opt-in real-archive oracle tests (`test-becmaster-scale.R`, `test-w2-r-writeback-id.R`, `test-wave1_workspace_readers.R`) and `r/data-raw/*/init.R` resolve manifest keys (`vpro64_accdb`, `vlists_accda`, `vuser_accda`, `vmetadata_accda`, `vmessageboard_accda`, `vpics_accdb`, `becmaster_fixing_accdb`, `haida_gwaii_2019_accdb`, `manning_tem_vpro19_accdb`) from `fixtures.manifest.yml` + optional gitignored `fixtures.local.yml` (provisioned via `python3 scripts/setup-fixtures.py fetch` / `link` / `status`; cache dir override via `VPRO_FIXTURE_DIR`, local override file via `VPRO_FIXTURES_FILE`). Set `VPRO_RUN_ORACLE_TESTS=1` (and `VPRO_RUN_PRIVATE_ORACLE_TESTS=1` to require linked `tier: private` fixtures) so `r/tests/testthat/helper-fixtures.R` runs manifest-backed oracle tests with fail-loud missing-fixture checks; default runs skip before looking up `fixtures.manifest.yml` so built tarball `R CMD check` passes cleanly (`0E/0W/0N`). Store local machine/toolchain notes in gitignored `.agents.local.md` (template: [`.agents.local.md.example`](../../.agents.local.md.example)).
- **Local R Toolchain & Formatting:**
  - R 4.6 (`Rscript` on `PATH`; package `Depends: R (>= 4.4.0)`), `quarto` CLI, and optional Posit `air` formatter (`bash scripts/format-r.sh` using `r/air.toml`, skipping cleanly when `air` is not installed).
  - Keep `TMPDIR` / `TEMP` / `TMP` free of whitespace (`Rscript` aborts at C startup if `R_TempDir` contains spaces).
- **Strict Partial-Match & Static-Analysis Hygiene (`codetools` + `warnPartialMatch*`):**
  - The entire package and test suite run cleanly with `options(warnPartialMatchArgs = TRUE, warnPartialMatchDollar = TRUE, warnPartialMatchAttr = TRUE)` (`0` warnings across all hermetic and real-archive oracle tests): keep `ws["su"] <- list(NULL)` in `r/R/cloud_master_workspace.R` (preserving the `"su"` slot when `su_count == 0L` instead of deleting the key and causing `ws$su` to partially match `ws$su_path`), pass `exact = TRUE` on all internal `attr()` reads, and keep `vpro_export_rds()` formal signatures stable.
  - `codetools::checkUsagePackage("vpro", all = TRUE)` is clean (0 undefined functions, 0 unused locals/params, 0 bare `T`/`F`, 0 `1:length`/`1:nrow`, 0 `class(x) == ...`): prefer `data.table::set(...)` over `:=` (`r/R/diagnostics.R`), use `do.call(hook, list(req))` for callback hooks (`r/R/cloud_http_client.R`), guard SQLite/gzip connection teardown in `tryCatch(..., finally = ...)` / `on.exit()` (`workspace_discover.R`, `cloud_http_client.R`, `utils_domain.R`), and use `seq.int()` for dynamic sequences (`quarto_guides.R`, `climate_cache.R`, `pairwise_outliers.R`).
- **Mandatory Quality Gates (`0 errors | 0 warnings | 0 notes`):**
  ```bash
  bash scripts/format-r.sh
  (cd r && Rscript -e "roxygen2::roxygenise()")
  (cd r && Rscript -e "options(warnPartialMatchArgs = TRUE, warnPartialMatchDollar = TRUE, warnPartialMatchAttr = TRUE); testthat::test_local(stop_on_failure = TRUE)")
  (cd r && R CMD build . && R CMD check --no-manual vpro_*.tar.gz && rm -rf vpro_*.tar.gz vpro.Rcheck)
  ```
  *(Always run `R CMD check --no-manual` on the built `vpro_*.tar.gz` tarball rather than `R CMD check .`, which under R 4.6 spuriously flags derived `Author`/`Maintainer` fields. Keep `^AGENTS\.md$` in `r/.Rbuildignore` so `r/AGENTS.md` never triggers a top-level file `NOTE`.)*
- **Multi-Agent Worktree Isolation & `roxygen2` Merge Gate:**
  - Isolate parallel mutating subagents in `../vpro.worktrees/waveN-<track>` with strictly disjoint `r/R/<domain>_*.R` and `r/tests/testthat/test-<domain>_*.R` file ownership.
  - Subagents must **not** edit `r/DESCRIPTION` concurrently or commit generated `r/NAMESPACE` / `r/man/*.Rd` files in parallel feature branches; regenerate `r/NAMESPACE` and `r/man/` via `roxygen2::roxygenise()` at wave merge gates, verify `test_local` + tarball `R CMD check`, and prune merged worktrees.
  - Specialized repo agents in `.github/agents/`: `vba-analyzer` (read-only Access VBA/SQL domain math oracle — never UI/forms) and `vproguy` (field-first `roxygen2`, vignettes, Quarto BEC guides, and ecological/SQLite WAL safety disclosures).
