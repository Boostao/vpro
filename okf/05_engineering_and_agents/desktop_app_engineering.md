---
title: "Desktop Workstation Engineering Playbook (app/)"
status: active
type: playbook
verified_at: "2026-12-05"
---

# Desktop Workstation Engineering Playbook (`app/` — Go, Wails v3 & Svelte 5)

> **Navigation:** [Master Index](../index.md) | **Engineering & Agents:** `Desktop App Engineering` · [R SDK Engineering](./r_sdk_engineering.md) | **Related:** [System Architecture](../02_present_state/system_architecture.md) · [Empirical Oracles](../02_present_state/oracles/DIAGNOSTIC_CLASSIFICATION.md) · [Analytics & Governance](../03_future_architecture/analytics_and_governance.md)

---

## 1. Scope, Product Identity & Anti-Drift Governance

This playbook preserves the complete engineering invariants, 4-layer Go architecture, Wails v3 IPC/COM guards, Access calibration contracts, and PostgreSQL `BECMaster` sync rules for the **VPro 2.0 Desktop Workstation** (`app/`, Go module `github.com/boostao/vpro/app`). For day-to-day agent routing inside `app/`, start at [`app/AGENTS.md`](../../app/AGENTS.md) and root [`AGENTS.md`](../../AGENTS.md).

- **Authoritative In-Tree Specifications (`okf/`):**
  - [`okf/index.md`](../index.md), [`okf/02_present_state/capability_matrix.md`](../02_present_state/capability_matrix.md), and [`okf/02_present_state/data_dictionary.md`](../02_present_state/data_dictionary.md)
  - Empirical Access/BEC oracle contracts in [`okf/02_present_state/oracles/`](../02_present_state/oracles/)
  - [`okf/03_future_architecture/transition_and_adoption.md`](../03_future_architecture/transition_and_adoption.md), [`target_stack_recommendation.md`](../03_future_architecture/target_stack_recommendation.md), [`analytics_and_governance.md`](../03_future_architecture/analytics_and_governance.md), [`intelligent_automation_and_abstractions.md`](../03_future_architecture/intelligent_automation_and_abstractions.md) (`Auto-1`..`Auto-7`), and [`documentation_help_and_release_portal.md`](../03_future_architecture/documentation_help_and_release_portal.md)
  - [`okf/04_evidence_and_sources/decisions_and_gaps.md`](../04_evidence_and_sources/decisions_and_gaps.md)
- **Historical Archive Only (`archive/oct2026-parity-ledgers/`):** Superseded October 2026 slice-by-slice parity ledgers (`MIGRATION_PLAN.md`, `WINDOWS_HANDOFF.md`, `CLIENT_SCOPE.md`, `FEATURE_CAPABILITIES.md`, `*_CONTRACT.md`) are retained strictly for historical provenance. **They do NOT govern scope, feature gating, or work organization.**
- **Feature Graduation & Build-Tier Rules:**
  - Validated workflows run **unconditionally default-ON** in standard SQLite `WAL` builds (`PRAGMA journal_mode = WAL`).
  - Do **not** introduce `VITE_*` or per-slice `VPRO_*` feature-flag sprawl. Use `config.yml` `release_channel: stable | experimental` for user-facing Phase 2 preview controls, and `app/internal/lifecycle/buildinfo.go` (`buildMode: "dev" | "alpha" | "release"`, `-ldflags "-X github.com/boostao/vpro/app/internal/lifecycle.buildMode=..."`) for compile-time build-tier gating (`VPRO_WEBVIEW_DEBUG_PORT` is restricted strictly to `dev` builds).
  - Follow Will MacKenzie's verified `VPro2.0_Functions` triage (`Red = Remove`, `Orange = Deferred`, `Green/Unmarked = Priority Retain/Modify`): keep Red-marked over-builds (`PC-ORD Break Report` and standalone `CHARS` forms/menus) pruned, and expose CHARS Arctic extensions (`Cover5a..5c`, `Height5a..5c`, `SnowCoverregime`, `ActiveLayerDepth`) exclusively via the inline `"Show extended shrub layers"` toggle on standard FS882, Two-Page, and SIVI forms.
- **Product Identity & Packaging Boundaries:**
  - Official product identity is **`VPro`** (*VENUS — Vegetation and Environment NexUS — Professional*, **B.C. Ministry of Forests, Research Branch — Biogeoclimatic Ecosystem Classification (BEC) Program**; macOS bundle `VPro.app`) — never `"My Company"`, `"My Product"`, `"Wails Edition"`, or `vpro-wails.app`.
  - Release packages are **unsigned for Phase 1** (`"unsignedNotice": true`), relying on static `site/release-manifest.json` + `SHA256SUMS.txt` verification (zero runtime `api.github.com` browser rate-limiting).
  - Core FS882 Card 4 Mensuration (`<Project>_TreePlot` [26 cols] & `<Project>_Trees` [43 cols]) is shipped (`D-15`); standalone `VTrees` Kozak taper/SiteTools, CWD (`FS882-7`), and WHA (`FS882-5/6`) remain **out of scope** for Phase 1 (`D-09`).

---

## 2. Self-Contained Workspace, Synthetic CI Fixtures & Optional External Manifest

`Boostao/vpro` is **100% self-contained** — default builds, frontend checks, and Go unit/integration tests run hermetically (`CI == local`) with zero external sibling repository requirements. Store local machine/toolchain notes in gitignored `.agents.local.md` (template: [`.agents.local.md.example`](../../.agents.local.md.example)), never commit personal paths, and **never mutate `.accdb`/`.mdb`/`.zip` source archives**:

1. **In-Tree Monorepo Companions (`Boostao/vpro`):**
   - `okf/` — Authoritative Operational Knowledge Framework, 9 empirical oracles (`okf/02_present_state/oracles/`), and engineering playbooks (`okf/05_engineering_and_agents/`).
   - `r/` — Official headless `vpro` R Companion SDK (`r/R/*.R`, `r/inst/extdata/*.db.gz`, `r/inst/quarto/*.qmd`, `r/data-raw/oracle/`).
   - `docs-src/`, `site/`, `scripts/` — Authored single-source offline `F1` `LMH25 (2023)` help JSON (`docs-src/*.json`, CBC plain-language copy & `whatsNew` condenser per [`CONTRIBUTING.md`](../../CONTRIBUTING.md#6-user-facing-voice--plain-language-lexicon-cbc-standard)) compiled by `scripts/build-docs-src.mjs` $\rightarrow$ `app/resources/help_bundle.json`, BC Gov Design System download portal (`site/build.mjs` $\rightarrow$ `site/dist`), declarative fixture provisioner (`scripts/setup-fixtures.py`), Blueprint parity/path-leak guard (`scripts/okf_checks.d/vpro_domain_parity.py`), and release/PE verification scripts (`scripts/release.py`).
2. **Hermetic Synthetic CI Micro-Fixtures (Unconditional Default Runs):**
   - `app/internal/accessreader/accesstest` — Layer-0 multi-table Jet3 (`.mdb`) & Jet4/ACE (`.accdb`) binary builders (`WriteSynthVP08Project`, `WriteSynthVP07Project`, `WriteSynthVP06Project`, `WriteSynthVP05Project`, `WriteSynthVenus5MDB`, `WriteSynthMensurationACCDB`) exercising vendored `libmdb` imports, companion tables, orphan quarantine, and malformed-date handling hermetically in CI.
   - `app/internal/spatial/testdata/` — Tiny (`< 25 KB`) committed deterministic `minZoom=3, maxZoom=10` PMTiles v3 test fixtures (`bc-bgc-v13.pmtiles`, `bc-admin-ecosections-districts.pmtiles`) so CI unconditionally verifies `extraDir` HTTP 206 byte-range serving and full-resolution `z10` Point-in-Polygon attribution alongside the embedded `z3..z6` overview.
3. **Declarative External Fixture Manifest (`fixtures.manifest.yml` + `scripts/setup-fixtures.py`):**
   - `tier: public` (`python3 scripts/setup-fixtures.py fetch`): downloads and SHA-256-verifies `VPro64.accdb`, legacy templates (`TemplateVPro15/13/03/XP`, `TemplateVENUS5`), support `.accda`/`.accdb` files from `vuser.ca`, and 2026 `BECWeb` master zips (`BECdb_v13_2026.zip`, `BCPlantTaxa2025_access.zip`) into `$VPRO_FIXTURE_DIR` (OS cache default: `${XDG_CACHE_HOME:-~/.cache}/vpro-fixtures`, `~/Library/Caches/vpro-fixtures`, or `%LOCALAPPDATA%/vpro-fixtures`).
   - `tier: spatial` (`python3 scripts/setup-fixtures.py fetch --with-spatial --install-maps`): fetches BC OpenMaps WFS layers (`WHSE_FOREST_VEGETATION.BEC_BIOGEOCLIMATIC_POLY`, ecosections, NR districts), compiles `z3..z10` PMTiles via `tippecanoe`, and installs into `<vpro_data_dir>/maps/`. Runtime `resolveSpatialExtraDirs` / `ResolveSpatialExtraDirs` strictly honors `VPRO_SPATIAL_ASSETS_DIR`, configured directories (`config.yml` `Spatial.AssetsDir`), and executable-adjacent `maps/` directories (zero sibling directory probing).
   - `tier: access_exports` (`python3 scripts/setup-fixtures.py fetch --with-access-exports`): sparse-clones decompiled `VPro64_forAI` (`vpro64_for_ai`) from `https://github.com/boostao/vpro_access.git`.
   - `tier: private` (`python3 scripts/setup-fixtures.py link KEY=/abs/path`): binds local-only provincial/client databases (`becmaster_fixing_accdb`, `haida_gwaii_2019_accdb`, `manning_tem_vpro19_accdb`, `sibec_all_2026_zip`) into gitignored `fixtures.local.yml` (override file path via `VPRO_FIXTURES_FILE`); verify anytime via `python3 scripts/setup-fixtures.py status` or `verify --verify-hash`.
4. **Opt-In Dev Oracle Verification (`app/internal/testfixtures`):**
   - Default `go test ./...` skips manifest-backed real-archive oracle tests cleanly unless `VPRO_RUN_ORACLE_TESTS=1` is set; when enabled, missing public or broken overridden fixtures fail loudly (`t.Fatalf`) rather than silently skipping. Set `VPRO_RUN_PRIVATE_ORACLE_TESTS=1` to require linked `tier: private` fixtures as well.
5. **Isolated Parallel Worktrees:** `../vpro.worktrees/waveN-<track>`.

---

## 3. 4-Layer Acyclic Go Architecture (`github.com/boostao/vpro/app`) & 12 Wails Services

The Go backend in `app/` (`module github.com/boostao/vpro/app`) enforces a strict **4-layer acyclic directed graph (DAG)** verified continuously by `app/internal/integration/architecture_dag_test.go`:

1. **Layer 0 — Embedded Assets & Foundations (zero domain imports):**
   - `app/resources` (`app/resources/embed.go` exporting embedded `embed.FS` and `[]byte` assets + `RepoRoot()` / `Path(...)`),
   - `app/internal/sqlutil` (`UserDataDir`, `UserConfigDir`, `ValidateRawJSONWire`, `DecodeStrictJSON`),
   - `app/internal/accessreader` (vendored `mdbtools` `1.0.1` C `libmdb` across `linux || windows || darwin`, compiled with `-fvisibility=hidden` on Linux CGO so vendored `fakeglib` never interposes on GTK4/WebKitGTK, and `-static` on Windows MinGW with zero non-inbox PE DLL imports; sticky `GO_MDB_ERROR_*` error guards; plus synthetic test builder `app/internal/accessreader/accesstest`),
   - `app/internal/testfixtures` (manifest-backed opt-in oracle resolver reading `fixtures.manifest.yml` + `fixtures.local.yml`), `app/internal/accessimport`, `app/internal/accessinventory`, `app/internal/accesslayout`, `app/internal/accesscompare`, `app/internal/fs882layout`, `app/internal/listcatalog`, `app/internal/reports/subzonematrix`.
2. **Layer 1 — Core Context, Reference Catalogues, Auth & Shared Engines:**
   - `app/internal/auth` (self-contained VPro Account client `vpro_client.go` talking to `/api/auth/*` via `VPRO_AUTH_BASE_URL` / ldflag `DefaultAuthServerURL` with optional `VPRO_AUTH_PUBLIC_KEY` pinning, `vpro_token.go` exposing `CloudTokenProvider()` with single-flight `refreshMu` rotation and reactive `401` retry for `cloudsync`, local `crypto/ed25519` JWT verification bound to external `<configDir>/machine_id` + OS UUID via `machine_id_{other,windows}.go`, memoized `CachedSessionSummary()` verification, 20s offline backoff, fail-closed `401`/`403` revocation, plus optional BC Gov CSS OIDC PKCE, `activity_queue.json` telemetry sink, and dev-only evaluation fallback compiled out of production builds via `buildmode_production.go`),
   - `app/internal/references` (`BECService`, `ReferenceService`, `Site/Soil/Parent/Geology/Region/Quality` code services),
   - `app/internal/vprocore` (`SQLiteContext`, `edit_lock.go` central edit-lock & `BECMaster` Custodian gate, `mensuration.go` optional `_TreePlot`/`_Trees` DDL/IO, `DesktopConfig`, `DatabaseFamily`, `ProjectService`, `ContextService`, `PlotService` + `app/internal/vprocore/vprotest`),
   - `app/internal/sourceform` (+ `app/internal/sourceform/sftest`),
   - `app/internal/reports/reportcore`.
   - *(Headless server packages `app/internal/authserver` [mounted in `app/cmd/vpro-web` for `/api/auth/*` against the PostgreSQL `auth` schema] and `app/internal/cloudgateway` [mounted in isolated `app/cmd/vpro-sync` for `/api/cloud/v1/*`] are isolated from Wails/desktop Layer-2 domain packages.)*
3. **Layer 2 — Independent Parallel Domain Packages (strictly zero sibling Layer-2 imports):**
   - `app/internal/lifecycle`, `app/internal/plotentry` (incl. `mensuration_service.go`), `app/internal/sivi`, `app/internal/twopage`, `app/internal/datasheet`, `app/internal/classification`, `app/internal/validation`, `app/internal/vegreport`, `app/internal/envreport`, `app/internal/spatial` (incl. `bgc_tile_cache.go` SQLite MBTiles cache & `/bgc-tiles/{z}/{x}/{y}.pbf` proxy, offline MVT PIP fallback, `bgc_sync.go` & BECMaster filter engine), `app/internal/pictures`, `app/internal/interchange` (incl. `vpro64_export.go`), `app/internal/cloudsync`, `app/internal/projectops`, `app/internal/diagnostics`, `app/internal/lumping`, `app/internal/lmh25rules`, `app/internal/rsidecar`
   - Cross-domain integration tests reside solely in `app/internal/integration/*_test.go` (incl. `vpro_auth_e2e_test.go` exercising live `authserver` $\leftrightarrow$ `auth.Manager` + `edit_lock.go`, and `cloud_gateway_e2e_test.go` exercising live `authserver` + `cloudgateway` $\leftrightarrow$ `auth.Manager.CloudTokenProvider()` + `cloudsync.Manager` over `/api/cloud/v1/*`); offline extraction & headless server CLIs reside in `app/cmd/*`.
4. **Layer 3 — Thin Wails Host (`package main` in `app/`):**
   - `app/main.go`, `app/native_options.go`, `app/aliases.go`, and `app/domainservices_*.go` register **strictly 12 cohesive Wails domain services**:
     1. `LifecycleService` — startup/recovery hints, cryptographic close nonce (`CloseService`), `USysUserLog` review.
     2. `ContextService` — active `Project`/`SU`/`Hierarchy` switching, 128-bit `contextID` fencing, unified Work Space `Attach`/`Remove`/`New` & `.accdb`/`.mdb` attach-convert (`domainservices_context_workspace.go`), `New/SaveAs/Splinter/Compare/Merge`, scoped plot lookup & single-snapshot `GetPlotBundle(ctx, contextID, plot, includeCapabilities)` (Header + Veg + Humus + Mineral + Other; Audit omitted for lazy loading), VPro Account auth & Custodian user management (`RegisterAccount`, `SignInWithPassword`, `RequestPasswordReset`, `ConfirmPasswordReset`, `ListAuthUsers`, `UpdateAuthUserRole`, `SetAuthUserDisabled`, plus `GetAuthSession`, `SignOut`, `BeginOIDCSignIn`, `GetEditLockStatus` in `domainservices_context_auth.go`), and 19 role-guarded `cloudsync` RPCs (`CanPushToStaging` on staging submit; `CanEditBECMaster` on Custodian schema/standards/seed/merge/reject/snapshot RPCs in `domainservices_context_cloud.go`, preserving the 12-service ceiling).
     3. `PlotEntryService` — Editable 4-Card Classic FS882 + Mensuration Card 4 (`_TreePlot` [26 cols] / `_Trees` [43 cols] CRUD & `EnsureMensurationTables`), Two-Page (`twopage`), FS1333 SIVI (`sivi`), inline CHARS shrub-layer toggle, live `LMH25 (2023)` rules (`lmh25rules`), `ProjectMetadata` presets & auto-derivation.
     4. `DatasheetService` — universal spreadsheet grid (`_Env`, `_Admin`, `_Veg`, `_Humus`, `_Mineral`, `_Other`, `_SU`, plus optional `_TreePlot` & `_Trees`), global search, TSV paste (`datasheet`).
     5. `ClassificationService` — dual-pane `SU`/`Hierarchy` tree explorer, `Env <-> SU` sync, Plot Profiling, `Combine Species` (`*_Lump` + `LumpSpec`), reactive BEC Diagnostics (`diagnostics`), R Sidecar (`rsidecar` incl. Quarto HTML/PDF & instant HTML fallback).
     6. `ValidationService` — batch `USysTableOfLists` picklist & numeric bounds compliance gate, 1:N FK integrity, `SpeciesCodeCheck`, transactional `OptimizeVeg`.
     7. `ImportExportService` — Access `VP05`–`VP08` (`545 MB` `BECMaster` streaming + orphan quarantine + `_TreePlot`/`_Trees` import), **VPro64 SQLite-for-ODBC export (`vpro64_export.go`, replacing user-facing VENUS 5)**, official `TurboVeg 3` 31-table SQLite & `Plot_package` XML, `.gpkg`, `.rds`, Long/Wide CSV & Store `.zip`, `User Species`, Label PDF, legacy `VENUS 5.0` backend importer.
     8. `VegetationReportService` — compact VPro64-style Summary & Long Vegetation + Lifeform & Species Attributes previews, `QuickRun*Workbook` (`.xlsx` + desktop spreadsheet launch / web download), `Render*HTMLReport`, SiteUnit suffix exclusions.
     9. `EnvironmentReportService` — compact VPro64-style Long Environment, Site Unit Summary (mean/quartiles + qualitative), and Subzone Matrix previews, `QuickRun*Workbook` (`.xlsx` + desktop spreadsheet launch / web download), `Render*HTMLReport`.
     10. `SpatialService` — MapLibre v6 + hybrid `BC_BGC_v13_26` live/SQLite MBTiles cache (`/bgc-tiles/{z}/{x}/{y}.pbf`, `GetBGCTileCacheStatus`, `PreCacheBGCOverview`, `PreCacheBGCArea`, `ClearBGCTileCache`, offline MVT PIP fallback) + `PMTiles` byte-range streaming, hybrid basemaps & BC Forest Regions, atomic SHA-256 `SyncLatestBGCMap` / `GetBGCMapSyncStatus`, `FilterBECMasterPlots` / `GetBECMasterFilterOptions`, NAD83 `UTM <-> DD` geodetic QA, FlatGeobuf BGC/Ecosection/District auto-stamp, AOI $\rightarrow$ `*_SU`, KML 2.1.
     11. `PictureService` — cold-boot `VPics.db` seeding, plot photo browser, metadata editing, native OS file dialogs, add/delete/restore.
     12. `HelpService` — offline `F1` `LMH25 (2023)` contextual help (`app/resources/help_bundle.json`), 4 spotlight tours, keyboard shortcuts, `What's New`, lock-safe `Reset Workspace to Sample`, `About & Standards Stamps`.

### Module Size Discipline & Decomposed Architecture (`2026-12-05` Maintenance Baseline)

- **Decomposed Go Modules (`664` production `.go` files, `0` non-test files `>1,000L`, max `996L`):** All `23` formerly `>1,000`-line Go monoliths are split into cohesive single-responsibility modules without changing any exported APIs or Wails bindings:
  - *Cloud, Auth & Headless Services (`12` monoliths $\rightarrow$ `35` files, max `996L` `app/internal/cloudgateway/handlers.go`):* `cloudsync/{server_ops,server_standards,server_subset,server_queries,server_staging,server_admin}.go`, `cloudsync/{http_transport,http_transport_standards,http_transport_staging}.go`, `cloudsync/{config,config_conn}.go`, `cloudsync/{contributor_staging,compliance_layer1}.go`, `cmd/vpro-web/{rpc_handlers_vegreport,rpc_handlers_vegreport_long,rpc_handlers_vegreport_lifeform}.go`, `cmd/vpro-web/{becmaster_http,becmaster_subset_db,becmaster_export_formats}.go`, `cmd/vpro-web/{rpc_handlers_context,rpc_handlers_context_analysis}.go`, `cmd/vpro-web/{rpc_handlers_envreport,rpc_handlers_envreport_quickrun}.go`, `cmd/vpro-snapshot/{publish,stage,verify,discover}.go`, `auth/{oidc,oidc_flow,oidc_jwt}.go`, `auth/{vpro_client,vpro_session,vpro_admin}.go`, and `authserver/{handlers,handlers_account,handlers_admin}.go`.
  - *Core, Access, Reports, Spatial & Classification (`11` monoliths $\rightarrow$ `32` files):* `accessreader/accesstest/{fixtures,fixtures_legacy,fixtures_legacy_columns,fixtures_venus_mensuration,writer,writer_encoding,writer_pages}.go`, `vprocore/{mensuration,mensuration_read_validate,mensuration_write}.go`, `vprocore/{workspace_resources,workspace_resources_attach,workspace_resources_create}.go`, `vprocore/{readonly_pool,readonly_pool_slots,readonly_pool_catalog}.go`, `vprocore/{desktopconfig,desktopconfig_migrate}.go`, `vegreport/{quick_report,quick_report_summary,quick_report_long_lifeform}.go`, `lifecycle/{startupservice,startupservice_support_db,startupservice_recover}.go`, `spatial/{bgc_tile_cache,bgc_tile_cache_fetch,bgc_tile_cache_precache}.go`, `spatial/{becmaster_filter,becmaster_filter_query,becmaster_filter_exec}.go`, and `classification/{hierarchyexplorer_mutations,hierarchyexplorer_flat}.go`.
- **Frontend Svelte 5 Domain Organization & Decomposition (`app/frontend/`):**
  - Preserve the 14-domain directory layout under `app/frontend/src/{shell,entry,datasheet,classification,reports,spatial,diagnostics,rsidecar,interchange,admin,pictures,help,shared,web}/` (`286` `.svelte` + `286` `.ts` source files; 8-menu desktop shell, Editable 4-Card Classic FS882 + 4 card layouts + sticky Access Record Selector, sandboxed `HTMLReportPreviewModal`, `InterchangeVPro64Tab`, and Map-First `web/WebBECMasterExplorer.svelte`).
  - **Zero Non-Generated Code Files `>1,000L` (max `978L` `app/frontend/src/reports/summaryVegetationReportOps.ts`):** All `14` formerly `>1,000`-line non-generated `.ts`/`.svelte` files are decomposed (`6` in `entry/`: `useSiviSessions`, `useFS882ChildWorkflows`, `fs882FormController`, `FS882CardSite`, `fieldCardPreview`, `FS882CardMensuration`; `8` across `spatial/`, `admin/`, `web/`, `shell/`: `geospatialWorkbench`, `cloudSyncWorkbench`, `WebBECMasterExplorer`, `AuthSignInModal`, `WorkspaceSidebar`, `webBECMasterFilter`, `WebFilterSidebar`, `shellUiController`).
  - **Dead-Code Pruning & Modular Test Helpers:** `17` unreachable legacy frontend files, dead exports, and `18` orphaned CSS selectors are removed. Test shims `app/frontend/tests/svelteTestHelpers.cjs` and `app/frontend/tests/fs882TestShim.cjs` are slim facades backed by `13` modular helper files in `app/frontend/tests/helpers/` (`srcResolver.cjs`, `moduleLoader.cjs`, `composites.cjs`, `reactiveHarnesses.cjs`, `componentFunctions.cjs`, `twoPageReadersVm.cjs`, `longVegVm.cjs`, `fs882VmDefaults.cjs`, `fs882VmRunner.cjs`, and `fs882Vm{LoadSave,Workbench,ChildDrafts,Sivi}.vm.js`), driving `232` single-pass suites (`2,323` subtests) via `app/frontend/scripts/run-tests.mjs` + shared wire round-trip `fixtures/`.

---

## 4. Preserved Backend, Domain & Calibration Invariants (Must Not Regress)

### 4.1 Canonical SQLite Family, Cross-OS Directories & `SQLiteContext` Isolation (`app/internal/vprocore/sqlitecontext.go`)

1. **7-Database SQLite Family, Optional Mensuration Tables & Central Edit Lock:**
   - Preserve `<Project>.db` (`VP08` 8 core tables: `_Env`, `_Admin`, `_Veg`, `_Humus`, `_Mineral`, `_Other`, `_Audit`, `_Metadata`, plus optional Card 4 mensuration tables `_TreePlot` [26 cols] and `_Trees` [43 cols] initialized on demand via `EnsureMensurationTables`), `VPro64.db`, `VLists.db`, `VUser.db`, `VMetaData.db`, `VMessageBoard.db`, `VPics.db`, `_table_metadata` (`'VP08'`), and `config.yml` (with lossless legacy JSON migration) + `<configDir>/auth_session.json` (`0600`).
   - Desktop mutations are gated centrally through `vprocore/edit_lock.go` (`CheckEditLock()` + `RequireContextEdit` across all Layer-2 mutating services): data editing is locked by default until VPro Account sign-in (or optional BC Gov OIDC sign-in; dev-only evaluation sign-in is strictly restricted to non-production builds when neither VPro Account auth nor OIDC is configured). All signed-in roles (`viewer`, `contributor`, legacy `regional_ecologist`, `custodian`) unlock editing on local working projects; `contributor` unlocks staging (`SubmitProjectToStaging`); and `BECMaster` writes plus Custodian admin/cloud RPCs require the `custodian` role (`TestDesktopEditLockEnforcedAcrossAllMutatingServicesAndBECMaster`).
   - Embedded reference `.db` files in `app/resources/` are read-models, **never** replacements for `VLists.db` / `VUser.db`; `ReferenceService` provisions its 2-table (`Lists`, `Species`) lookup read-model at `<dataDir>/readmodels/vlists-lookup.db` so it never collides with `<dataDir>/VLists.db` or `<dataDir>/database-family/VLists.db` on case-insensitive filesystems (Windows NTFS / macOS APFS).
   - `app/internal/sqlutil/sqlutil_foundation.go` (`UserDataDir()` and `UserConfigDir()`) defines the shared workspace contract consumed identically by `r/R/workspace_paths.R` (`VPRO_DATA_DIR` / `VPRO_CONFIG_DIR` overrides first; Windows `%LOCALAPPDATA%\vpro` & `%APPDATA%\vpro`; macOS `~/Library/Application Support/vpro`; Linux `${XDG_DATA_HOME:-~/.local/share}/vpro` & `${XDG_CONFIG_HOME:-~/.config}/vpro`).
2. **URI Escaping & TOCTOU Protection:**
   - Always build SQLite `file:` URIs from resolved absolute paths using proper `net/url` escaping (`#`, `?`, or `%` in raw file paths can truncate `mode=ro`!) and verify `os.SameFile` before and after `ATTACH DATABASE`.
3. **Pinned `:memory:` Read Coordinator & Snapshot Cleanup:**
   - On the pinned `:memory:` read coordinator (`MaxOpenConns(1)`), use caller-owned read snapshot cleanup (`beginReadSnapshot`) so cancelled queries never drop `ATTACH`ed databases or `TEMP` `USys*` views (`Filtered_Env`, `USysEnv`, `USysVeg`, `USysVegA..D`, `USysHumus`, `USysMineral`, `USysOther`, `USysAuditTrail`, `USysMetadata`, `MasterSiteUnitList`, `USysSU`, `USysHierarchy`).
4. **Deadlock-Free Read-Lease Reuse & 128-Bit `contextID` Epoch Fencing:**
   - Scoped operations already holding the context's operation read lease must reuse it when borrowing pools rather than recursively re-acquiring `RWMutex.RLock` (prevents reader-writer deadlock behind a queued context switch).
   - Every context switch mints a new 128-bit `contextID`; deterministically reject stale IPC requests carrying an older `contextID`.
5. **Batched `GetPlotBundle`, Schema/Reference Caching & `ProjectReadDB` Pool Reuse:**
   - `SqliteContext` (`app/internal/vprocore/sqlitecontext.go`) caches `headerCaps` and `childCaps` behind a leaf `capsMu sync.RWMutex` (`CachedHeaderCapabilities` / `CachedChildCapabilities` returning defensive map clones), provides `InvalidateSchemaCache()` for any DDL/migration path and `OnClose(fn func())` for teardown hooks, and exports `ProjectReadDatabase(ctx)` with a 4-connection pool (`SetMaxOpenConns(4)` / `SetMaxIdleConns(4)`) reused by `WorkingUnitService.GetWorkingUnitChoices("env")` (retaining `sqlutil.OpenReadOnly` for separate-file `"su"` mode).
   - `PlotService.GetPlotBundle(plotNumber, includeCapabilities)` (`app/internal/vprocore/plotbundle.go`, exposed as `ContextService.GetPlotBundle(ctx, contextID, plot, includeCapabilities)`) reads `Header`, `Veg`, `Humus`, `Mineral`, and `Other` inside one `ReadOnly: true` SQLite WAL snapshot transaction using cached capabilities, preserving exact plot-not-found errors and historical NULL-ID / duplicate / unsafe-int64 isolation (`Vegetation.Reason`, `HumusError`, `MineralError`) while omitting `Audit` (lazy-loaded on tab entry).
   - `ListVegetationSpecies`, `ListVegetationSpeciesAliases`, and `ListVegetationSpeciesUsers` (`app/internal/vprocore/vegetationspeciesreference.go`) serialize coordinator reads through `WithCoordinatorConn` (matching `soilchildreference.go`).
   - Two-Page static ComboBox reference fields (`app/internal/twopage/twopageparententryreferencecomposition.go`, excluding plot-filtered `SubZone`/`SiteSeries` and dynamic `project`/`working-unit`/`bec-series` readers) cache per `(owner, contextID, form, listsAlias, readers)` with `ProfileOwnedFiles`, `PRAGMA <alias>.data_version`, and file-stat validation, evict on `owner.OnClose`, and return deep defensive clones preserving exact `TwoPageEntryReferenceSnapshot` wire parity.

### 4.2 Data Types, Validation & Access Calibration (`okf/02_present_state/oracles/`)

- **Atomic Mutations & Monotonic Child Identity Reservations:**
  - Parent/child mutations, `<Project>_Audit` rows (`AuditStrength` `0..3`, default `3` = `Edit, Add & Delete`; header/table-level events write `ID = NULL`), and `__VPRO_*` identity/history reservations (`__VPRO_ChildIdentity`, `__VPRO_ProfileIdentity`, `__VPRO_PictureCreationIdentity`, etc.) share a single atomic SQLite transaction (`BEGIN IMMEDIATE` on `c.projectDB` with `_foreign_keys=on&_busy_timeout=5000`). **Never reuse deleted child IDs.**
- **Access `BOOLEAN` Encoding:**
  - Normalize reads explicitly and preserve `true = -1`, `false = 0` (`NULL` = `nil`) in SQLite storage and `<Project>_Audit` rows.
- **IEEE-754 `SINGLE` (`float32`) Cover Narrowing:**
  - Narrow `float64` cover inputs to `float32` *before* evaluating `<100 Or Is Null` (`99.999996` narrows to `99.99999237060547` and passes; `99.999999` narrows to `100` and rejects). Cap lumped (`*_Lump`) and fallback `TotalA`/`TotalB` strata sums at `99%` without mutating raw `<Project>_Veg`.
- **ACE Fixed-Decimal Rounding ([`VALUE_CONVERSIONS.md`](../02_present_state/oracles/VALUE_CONVERSIONS.md)):**
  - Format `DOUBLE` to 15 significant decimal digits before half-away rounding (`1.005 -> 1.01` at 2 decimals; reuse the calibrated decimal formatter in Plot Profiling and reports).
- **UTF-16 Code-Unit Bounds & Strict Wire JSON Decoding:**
  - Enforce Access field lengths in UTF-16 code units (`PlotNumber <= 7`, `Species <= 8`, `Horizon <= 8`, `Texture <= 4`, `Colour <= 14`, quality labels `<= 15`).
  - Reject malformed UTF-8 (`CAST(X'FF' AS TEXT)`) and duplicate/raw-surrogate JSON keys *prior* to Go JSON repair via `sqlutil.ValidateRawJSONWire` / `sqlutil.DecodeStrictJSON`.
- **Historical Field Tolerance:**
  - Omit unchanged historical out-of-rule columns on `UPDATE` so legacy plots (e.g., 1980s DEIF records) can be edited without failing validation on untouched fields.
- **Literal Scoped `PlotNumber` Lookup:**
  - Use `typeof(col)='text'` and `CAST(col AS BLOB)=CAST(? AS BLOB)` so SQLite numeric affinity never coerces leading-zero plot numbers (e.g., `'00337'`).
- **Species Catalogue Widths & Layer Mapping ([`SHORT_VEG_LAYER_MAPPING_DESIGN.md`](../02_present_state/oracles/SHORT_VEG_LAYER_MAPPING_DESIGN.md)):**
  - `VLists.USysAllSpecs.Lifeform` is `INT32` (`LONG`) while `VUser.USysUserSpp.LifeForm` is `INT16` (`INTEGER`); preserve explicit projection rules and `NotInList` synonym (`OldCode -> Code`) vs. personal species (`VUser.USysUserSpp`) decisions. Join short-vegetation report keys on `LayerCode.Layer1234567` (never padded `LayerCode.LayerCode`).
- **`LMH25 (2023)` Soil Horizon Ordering & Depth Sign:**
  - Upland `L/F/H` humus horizons measure upward from `0 cm` (`UpperDepth > LowerDepth`, ordered `UpperDepth DESC`); wetland `Of/Om/Oh` and mineral `A/B/C/R/W` horizons measure downward (`UpperDepth < LowerDepth`, ordered `UpperDepth ASC`).
- **545 MB `BECMaster` Quarantine & Out-of-Process R Sidecar (`app/internal/rsidecar`):**
  - Streaming Access import (`VP05`–`VP08`) quarantines orphan child rows (`Env -> Veg` dropped FK in `BECMaster_fixing.accdb`) with full receipt reporting before enabling `PRAGMA foreign_keys = ON`.
  - `internal/rsidecar` invokes `Rscript --vanilla` with quoted arguments and Windows 8.3 short-path normalization (`shortpath_windows.go`), never opens read-only climate/clustering queries in `rw` mode, and checks `isTRUE(insp$compatible)` from `vpro::vpro_project_inspect()`.

---

## 5. Frontend Svelte 5, Wails IPC, Native COM & Excelize Guards

1. **Svelte 5 Proxy Detachment:**
   - Detach Svelte 5 deep-reactive proxies with `$state.snapshot(...)` (or store immutable DTOs in `$state.raw`) before passing values to Wails v3 bindings or `structuredClone`.
2. **Draft Barriers & Cryptographic Close Handshake (`CloseService`):**
   - Draft validation errors must survive tab remounts and block Save, Lock, context-switch, and window-close (`CloseService` cryptographic 128-bit nonce handshake `"vpro:close-request"` $\rightarrow$ `ConfirmClose(nonce)` / `CancelClose(nonce)`). Wait for explicit `CancelClose` acknowledgement in lifecycle tests before mutating barriers.
3. **Excelize & YAML v3 Invariants:**
   - Use `strings.EqualFold` (matching `excelize/v2`) when checking worksheet name collisions, and validate case-folded joined grouping keys *before* threshold filtering in reports.
   - With `go.yaml.in/yaml/v3`, keep `type configValues = map[string]any` as a type alias (`=`) so nested map type assertions stay `map[string]any`.
4. **Generation-Fenced Async Client Validation & Yielding:**
   - After awaited client-side result validation, recheck the request generation before assigning UI state. Large XML validation must yield to the event loop so Cancel/remount/close guards can run; test a held validation yield in actual Wails, release it after remount, and prove the old result cannot populate the new panel.
5. **Wire-Faithful Shared Fixtures & Production Binding Checks:**
   - Frontend mocks must match the production wire contract, not merely their own validator. Share a strict-Go round-trip fixture (`app/frontend/tests/fixtures/`) for boundaries such as metadata columns (`declaredType`, not `type`). Because `go test` resolves test-only package helpers, also compile production builds and inspect `wails3 generate bindings -ts -i` warnings.
6. **Chunked UTF-8 Wails Request Reassembly:**
   - Large Wails IPC requests transmit as UTF-8 byte chunks; a native fetch guard that inspects only string bodies can miss a successful Save. Reassemble chunks by their upload ID and hold the final actual response. If capture was missed, inspect owned physical history/data first and **never replay a completed mutation**.
7. **Windows Native COM File Dialogs (`go-ole` `IFileDialog` / `IShellItem`):**
   - Native COM wrappers must keep `HWND`/Go state outside native COM interface memory and pass the COM interface receiver plus every syscall argument — a compiling public binding can still crash in Release builds (as `go-common-file-dialog v1.2.0` did).
   - Interpret `HRESULT` as signed 32-bit (`int32`), classify normal user Cancel strictly from `Show`'s `ERROR_CANCELLED`, and remember that `IUnknown.Release` returns a reference count (`uint32`), **not** an `HRESULT`.
   - Balance successful STA initialization (`CoInitializeEx` / `CoUninitialize`) *after* releasing all COM interface and `CoTaskMemFree` path resources; fake-dialog unit tests do not replace actual owned native Cancel and literal-selection acceptance tests.
8. **Multi-Tier Reference Caching (`entryReferenceCache.ts`), In-Place Plot Switching & Single-Fire Diagnostics:**
   - `app/frontend/src/entry/entryReferenceCache.ts` registers with `registerContextDisposer` (`contextSessionRegistry.ts`) so project switches/closures evict all context-scoped caches automatically, freezes cached arrays to avoid Svelte 5 deep proxying, deduplicates in-flight promises, and **never** caches rejected promises.
   - **Cache Tiers & Explicit Invalidation Matrix:**
     - *Global:* static lookup catalogues (invalidated only on explicit `force` Reload/Retry), 64-entry BEC `(zone, subZone)` LRU, and coordinate/working-unit preferences (plus exact Go-parity `dd` fast path for `null` or finite `|v| <= 180` in `coordinateConversion.ts`).
     - *Per `contextId`:* cached `HeaderCapabilities` / `ChildCapabilities` / `CanEditMasterBEC` (`invalidateMasterBECPolicy()` on `SetCurrentUser`/`SetUserName`), dynamic lookups (`workingUnit('env'|'su')` invalidated on `UserSiteUnit` change or SU-into-Env; `projectIdChoices` invalidated on `ProjectID` change or `SetSIVIProjectIDSource`), 3-canonical-group $\rightarrow$ 6-form deduplicated species lists (`SubVegAXL_BC`/`SubVegAXL`/`SubVegAhtXL`, `SubVegCXL`/`SubVegChtXL`, `SubVegDXL`) stored in `$state.raw` (`invalidateSpeciesLists(contextId)` on `CreatePersonalSpeciesDefinition` or explicit Reload), and a 6-plot `GetPlotBundle` prefetch LRU with in-flight promise deduplication (`invalidatePlotBundle(contextId, plot?)` on any header/child/audit/SIVI/Two-Page/SU/copy/remove mutation).
   - **In-Place Plot-Switching Boundary (`ShellEntryHost.svelte` & `FS882Form`):** Preserve `{#key $projectState?.contextId}` and `{#key editorEntryForm}` while replacing `{#key editorPlotNumber}` with an audited in-place `resetForPlot()` boundary across FS882, FS882 (2-Page) (keying only `<TwoPageEntryEditor>` in `FS882Modals.svelte` so `twoPageEntrySessions` survives), and SIVI. Preserve `activeTab` across plot switches (returning `'siviParent'` to `'site'` only in ordinary FS882 mode), keep `{#key headerRevision}` scoped strictly to leaf input grids (incremented only on `undo()`, diagnostic mutations, and restore — never on normal plot loads), lazy-load Audit Trail (`ListAuditReadEntries`) only when `activeTab === 'audit'`, cancel in-flight picture reads on `ownerKey` change in `PicturePanel.svelte`, and gate `LMH25DiagnosticsBar` with `waitForDraft` + `plotNumber`-tagged `DiagnosticsDraftContext` so diagnostics fire once per plot switch.

---

## 6. Cloud `BECMaster` Sync Gateway & PostgreSQL Rules (`app/internal/cloudsync` & `app/internal/cloudgateway`)

- **Unified VPro Account HTTPS Transport (`HTTPGatewayTransport`, `D-18`) & Direct PG Fallback:**
  - `app/internal/cloudsync` is a pure Layer-2 package with zero sibling Layer-2 imports, surfaced via 19 RPC methods on `ContextService` (`app/domainservices_context_cloud.go`) and `CloudSyncWorkbench.svelte` (5th tab of `ProjectAdminWorkbench.svelte`), preserving the strict 12-service Wails registration ceiling and `sqlutil.DecodeStrictJSON` wire validation.
  - **`CloudTransport` Resolution (`config.go`, `http_transport.go`, `CloudConfigStatus` fields `transportMode`, `serverUrl`, `vproAccountRole`):** For signed-in VPro Account users (the default end-user workflow), `cloudsync.Manager` routes operations through `HTTPGatewayTransport` over HTTPS `/api/cloud/v1/*` to `vpro-sync` using bearer JWTs supplied by `auth.Manager.CloudTokenProvider()` (with single-flight `refreshMu` refresh and automatic one-shot `401` retry, requiring **zero** PostgreSQL credentials on desktop workstations). Direct `pgx/v5` + `pgxpool` + `pgx.CopyFrom` + `pgx.Batch` (`direct_pg`) remains available for local/Custodian administrative bootstrap, schema init, and full 71,567-plot baseline seeding when explicit `becmaster.env` / `VPRO_PG_*` / `BECMASTER_*` credentials are provided.
  - **Isolated Gateway (`app/internal/cloudgateway` + `app/cmd/vpro-sync`):** Verifies Ed25519 bearer JWTs via public key only (never holds `VPRO_AUTH_SIGNING_KEY`), re-reads live `auth.users` `(role, disabled)` on every request (`403 account_disabled` on revoked accounts), enforces unbypassable server-side `0.1°` / `10,000 m` rare-plant coordinate redaction for non-custodians, streams gzipped `VP08` SQLite subsets & multipart staging uploads via disk-backed temp files, and maps viewer/contributor vs. custodian traffic to separate `VPRO_CLOUD_PG_CONTRIB_DSN` and `VPRO_CLOUD_PG_CUSTODIAN_DSN` pools.
- **3 Isolated PostgreSQL Schemas (`schema.go`, `31` tables):**
  1. `becmaster` (`14` tables) — `schema_migrations`, `env` (`112` cols + PostGIS `geom`), `admin` (`20` cols), `veg`/`humus`/`mineral`/`other` with monotonic `child_identity` + `child_identity_watermark`, `metadata` (`75` cols), SHA-256 hash-chained `audit` (`prev_hash` $\rightarrow$ `row_hash`) + `merge_ledger`, `snapshots`, and `download_log`.
  2. `staging` (`9` tables) — `submissions` enforced by PostgreSQL Row-Level Security (RLS) + `BEFORE INSERT` role/compliance trigger + 8 submission-keyed `VP08` staging tables (`env`, `admin`, `veg`, `humus`, `mineral`, `other`, `metadata`, `audit`).
  3. `standards` (`8` tables) — `library_releases` + 7 versioned 2026 `BCPlantTaxonomy v19` (`usys_all_specs`, `usys_spp_attributes`), `LMH25` (`usys_table_of_lists`), & `BECdb v13` (`bec_site_series`, `master_site_unit_list`, `usys_zone_list`, `project_metadata`) catalogues.
- **Security, Compliance Gate, `D-18` P0–P2 Hardening & `SERIALIZABLE` Custodian 3-Way Merge:**
  - Strictly redact passwords, JWTs, refresh tokens, and DSNs across all logs, errors, and frontend DTOs; enforce remote PostgreSQL TLS (`sslmode=require` / `verify-full`) checking `hostaddr`, multi-host lists, IPv6-mapped hosts, and all `cfg.Fallbacks` across `cloudsync`, `cloudgateway`, `authserver`, and `auth/telemetry.go`; require HTTPS for non-loopback gateway URLs; and enforce fail-closed `USysSppAttributes.RedBlueList` rare-plant coordinate truncation (`0.1°` ~10 km lat/lon, `10,000 m` UTM) for non-custodian reads and snapshots.
  - Enforce both local `RunComplianceValidation` + `UserSpeciesManifest` packaging (`contributor.go`) and **server-side VP08 Layer-1 compliance validation** directly against uploaded SQLite `tmpPath` inside `ServerExecutor.IngestStagingSubmission` (`compliance_layer1.go`, `server_staging.go`), stripping `CustodianOverride` for non-custodians (`cloudgateway/handlers.go`). Force `becmaster.download_log` recording unconditionally whenever `!actor.IsCustodian()` (`handleSubsetPull` + `PullSubsetToFile`), normalize `regional_ecologist -> contributor`, and stream multipart uploads directly into `s.tempDir`.
  - **Reliability & Availability Guards (`D-18` P1–P2):** Cache embedded template reviews behind a mutex + bounded internal context only on `err == nil` (no `sync.Once` poisoning on caller cancel); decouple remote public-key HTTP refresh from `s.mu` via separate `refreshMu` (`cloudgateway/auth.go`); enforce hard JSON row caps on `QueryEnv` (`10k`), `QueryVeg` (`100k`), and `QuerySoil` (`50k`) directing bulk checkouts to `/api/cloud/v1/subset/pull`; bound dedicated PG connections via semaphore (cap `2`); cap `UserSpeciesManifest.Species` (`5,000`) and batch provisional lookups via `ANY($1)`; bound gzip decompression in `cloudsync/seed.go` via `io.LimitReader`; run constant-time Argon2id + bounded async mailer on `/api/auth/forgot-password` (`authserver`); preserve single-use download tokens on `HEAD` in `cmd/vpro-web/downloads.go` (`ServeDownload`); clear `proxy.Sqlite = nil` before pool lease release (`cmd/vpro-web/server.go`); coalesce auth telemetry flushes + guard cross-origin redirects (`auth/telemetry.go`), reap browser subprocesses (`auth/oidc_flow.go`), write keys via temp + `os.Link` (`authserver/crypto.go`), and check `sql.Rows.Err()` across all query loops.
  - **Interchange & CGO `accessreader` Hardening (`D-18` P1–P2):** Guard nil species resolvers (`turboveg_transfer.go`), stream SHA-256 export hashes via `io.Copy` instead of `os.ReadFile` and check `fkRows.Err()` (`turboveg_sqlite_write.go`), reject `Inf`/`NaN` floats and enforce `512 MiB` / `25M`-element / `64`-depth / `ctx.Err()` caps on TurboVeg XML (`turboveg_xml_parse.go`, `turboveg_sqlite_read.go`); validate UTF-8/NUL in `DB.Scan`, guard `count == 0` before `calloc`, and enforce `num_cols <= 256` / `num_real_idxs <= 65535` / `columns->len` / `block.entries` bounds in `accessreader/{bridge.c,reader.go}`.
  - Standards publish/pull (`< 3 s`) performs an atomic local `VLists.db` swap after SHA-256 verification (with `ETag` / `304 Not Modified` over `/api/cloud/v1/standards/download`); baseline seeding (`seed.go`, `seed_baseline.go`) streams all `71,567` `BECMaster` plots (`1.65M` veg, `597K` audit) via `pgx.CopyFrom` without OOM; regional subset checkouts write canonical WAL `VP08` `.db` files and append `becmaster.download_log` entries.
  - Custodian 3-way merge (`custodian_merge.go`, `< 300 ms`) executes `pgx.Batch`-pipelined mutations inside a `SERIALIZABLE` PostgreSQL transaction with monotonic `child_identity` allocation and tamper-evident SHA-256 hash-chained `becmaster.audit` (`prev_hash` $\rightarrow$ `row_hash`, verified from genesis when `limit == 0`) + `becmaster.merge_ledger` provenance, remaining 100% interoperable with `r/R/cloud_*.R`.

---

## 7. Toolchain, Fuzz Targets, CI Hygiene Gates & Validation Reference

### Prerequisites & TypeScript 7 Trial Note
- **Node `24+` & npm** on `PATH` (aligned with `.github/workflows/*.yml` and `CONTRIBUTING.md`).
- **TypeScript 7 Trial Finding (`typescript ~6.0.3` Retained):** `app/frontend/package.json` intentionally retains `typescript ~6.0.3`. Upgrading standalone `typescript` to `7.0.2` triggers an `ERESOLVE` peer conflict with `svelte-check@4.7.8` (and `4.7.9`, both pinning `peer typescript@"^5.0.0 || ^6.0.0"`) and fails `npm run check` (`svelte-check` requires installing both `typescript@~6` and `@typescript/native@npm:typescript@7` with `--tsgo` / `--tsgo-experimental-api`). Revisit when `svelte-check` ships native single-package TypeScript 7 support.
- **Go `1.27+` (`toolchain go1.27.4`, `CGO_ENABLED=1`)** plus `~/go/bin` (`wails3` `v3.1.0`, `task`, `nfpm`) and `~/.local/bin` (`pmtiles`, `tippecanoe`). Whenever running Go commands with an isolated `XDG_CONFIG_HOME` on Linux distributions whose `/usr/bin/go` defaults to `GOTOOLCHAIN=local` (e.g., Fedora), explicitly export `GOTOOLCHAIN=go1.27.4+auto`.
- **CGO Compilers & WebView Dev Libraries:** Linux `gcc` + GTK4 & WebKitGTK 6.0 dev packages (GTK3 & WebKitGTK 4.1 for legacy `gtk3` build tag); Windows `x86_64-w64-mingw32-gcc` / LLVM-MinGW + `makensis`.
- **Optional Sidecar Runtime:** `Rscript` (`R >= 4.4.0` with `vpro` and `climr`), `quarto`, and `gh` CLI.

### Go Fuzz Targets (`7` Targets Across Binary, XML, Auth, Cloud & Web Boundaries)
1. `FuzzAccessReaderBinary` (`app/internal/accessreader/accessreader_fuzz_test.go`) — CGO `libmdb` Jet3/Jet4 binary parsing & row-quarantine bounds safety.
2. `FuzzTurboVegXMLAndParsers` (`app/internal/interchange/turboveg_fuzz_test.go`) — untrusted XML streaming, WKT point parsing, date normalization & finite-float invariants.
3. `FuzzAuthTokenVerification` ×3 (`app/internal/authserver/fuzz_test.go`, `app/internal/auth/fuzz_test.go`, `app/internal/cloudgateway/fuzz_test.go`) — unauthenticated Ed25519 JWT parsing & verification boundaries.
4. `FuzzCloudSyncCanonicalizeAndTLSGuard` (`app/internal/cloudsync/fuzz_test.go`) — PostgreSQL DSN TLS guard, VP08 type coercion, `LMH25` horizon depth validation & rare-plant truncation.
5. `FuzzWebRPCAndDownloadSanitizer` (`app/cmd/vpro-web/fuzz_test.go`) — public HTTP RPC dispatch, download filename sanitization & BECMaster filter parsing.

### Blocking CI Hygiene Gates & Advisory Security Scans (`.github/workflows/ci.yml`)
- **Deduplicated Composite Actions:** `.github/actions/{setup-wails3,install-linux-gtk,bootstrap-pg-roles,build-pages-site}/action.yml` eliminate duplicated workflow steps across `ci.yml`, `release.yml`, `dev-builds.yml`, `pages.yml`, and `upstream-canary.yml`, with `scripts/check-dep-lockstep.py` scanning both `.github/workflows/*.y*ml` and `.github/actions/*/action.y*ml` for Go/Wails/WebGPU pin drift.
- **Blocking Gates:** `gofmt -l` (all non-vendored `.go`), `go mod tidy -diff`, `go vet ./...`, Prettier `npm run format:check`, `svelte-check`, `shellcheck -x -P SCRIPTDIR` + `bash -n` across `deploy/vpro-web/**/*.sh` & `scripts/*.sh`, workflow/action YAML syntax validation, `app/cmd/vpro-sync/**` in `changes.web` + `-tags vpro_headless` zero-Wails/accessreader import check, expanded `go test -race` covering `./internal/{auth,authserver,cloudgateway,vprocore,cloudsync,spatial,rsidecar}/...` and `./cmd/{vpro-web,vpro-sync,vpro-snapshot}/...`, and Playwright real-browser Chromium smoke QA against hermetic `vpro-web`.
- **Advisory Vulnerability Scans (`continue-on-error: true`):** `govulncheck ./...` (Go) and `npm audit --omit=dev` (frontend production dependencies).

### Canonical Commands (Run from Monorepo Root or `app/`)
```bash
# Regenerate Wails TypeScript bindings (MUST include -ts -i so nullable arrays emit interfaces, not classes)
(cd app && GOTOOLCHAIN=go1.27.4+auto wails3 generate bindings -ts -i)

# Frontend formatting, unit tests (single-pass runner), svelte-check & Desktop/Web Vite bundles
(cd app/frontend && npm run format:check && npm test && npm run check && npm run build && npm run build:web)

# Backend formatting, module hygiene, vet, tests & 5s fuzz smoke
gofmt -l $(find app -name '*.go' -not -path '*/third_party/*')
(cd app && GOTOOLCHAIN=go1.27.4+auto go mod tidy -diff && GOTOOLCHAIN=go1.27.4+auto go vet ./... && GOTOOLCHAIN=go1.27.4+auto go test ./...)
(cd app && GOTOOLCHAIN=go1.27.4+auto go test -fuzz=FuzzWebRPCAndDownloadSanitizer -fuzztime=5s ./cmd/vpro-web)

# Native desktop packaging (.deb / .rpm / .tar.gz on Linux; NSIS .exe / .zip on Windows; Universal .dmg on macOS)
(cd app && GOTOOLCHAIN=go1.27.4+auto wails3 task linux:build)
(cd app && GOTOOLCHAIN=go1.27.4+auto wails3 task windows:build)

# Root single-source F1 help bundle, OKF/lockstep hygiene, BC Gov release portal & packaging unit tests
python3 scripts/check-okf.py && python3 scripts/check-dep-lockstep.py --strict-brand
python3 -m unittest discover -s scripts/tests -p 'test_*.py'
node scripts/build-docs-src.mjs && node site/build.mjs && node --test scripts/tests/downloadPortal.test.cjs
```

- **CGO Rebuild Note (`app/internal/accessreader`):** After editing C headers or C sources included by an amalgamating CGO file, pass **`-a`** (`(cd app && go test -a ./internal/accessreader/...)`), because `-count=1` alone can reuse cached C object files. For full-repo `-race` runs on Windows, pass `-timeout 45m` (or `-timeout 150m` across all packages).
- **Parallel Multi-Agent Worktree Rule:** Give each mutating parallel subagent an isolated worktree (`../vpro.worktrees/waveN-<track>`) with strictly disjoint file ownership, especially around generated `app/frontend/bindings/` and shared root documentation/scripts.
