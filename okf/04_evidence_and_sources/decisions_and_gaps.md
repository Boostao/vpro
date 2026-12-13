---
title: "Decisions, Architecture Drift & Client Sign-Off Register"
status: active
type: decision-log
verified_at: "2026-12-12"
---

# Unresolved Domain Ambiguities, Architecture Drift & Client Decisions Needed

> **Navigation:** [Master Index](../index.md) | **Evidence & Sources:** [Citations Index](./citations_index.md) · `Decisions & Gaps` | **Related:** [Capability Matrix](../02_present_state/capability_matrix.md) · [Target Stack Recommendation](../03_future_architecture/target_stack_recommendation.md)

---

## 1. Purpose & Governance Rule

Per forensic engineering discipline, **no missing specification has been hallucinated** in this knowledge repository. Every conflict between the executed contract (`RE26OCF433`), Will MacKenzie's ink-coded triage (`VPro2.0_Functions to remove-retain-modify`), client correspondence (`VproMailExchange` `0001`–`0106`), `LMH25` field manuals (`2015` vs. `2023`), legacy `VPro64.accdb`, and the unified `Boostao/vpro` codebase (`app/` and `r/`) is cataloged below with concrete decision options for client sign-off.

```mermaid
flowchart LR
    subgraph Resolved["Resolved in Desktop v2.1.0-preview, vpro-web/sync & R SDK (95 Exports)"]
        D2["D-02: Clean v2.0.0 Release Baseline,<br/>BC Gov Portal & CBC User-Copy Standard"]
        D3["D-03: Red Over-Builds Pruned<br/>(Inline CHARS Toggle, Break Report Removed)"]
        D4["D-04: Dual TurboVeg 3 (31-Table SQLite)<br/>+ Plot_package XML Implemented"]
        D5["D-05: Universal Datasheet Grid<br/>(_Env/_Admin/_Veg/_Humus/_Mineral/_Other/_SU)"]
        D11["D-11: 2026 BECdb v13 / Taxa v19 / LMH25<br/>+ 545 MB BECMaster Orphan Quarantine"]
        D12["D-12: Wave 1–5 Parity Sign-Offs<br/>(OptimizeVeg, Cover Precedence, >250 Plots,<br/>Case Rules, R SDK -> 92 Exports in D-18)"]
        D13["D-13: Instant Plot Navigation<br/>(GetPlotBundle, Multi-Tier Caching,<br/>In-Place Plot Switching)"]
        D15["D-15: Nov 26 Client-Feedback Eval<br/>(4-Card FS882 + Mensuration, BC Gov OIDC,<br/>VPro64 Export, Compact Reports, Map-First Web)"]
        D16["D-16: Self-Contained Fixtures & Guards<br/>(fixtures.manifest.yml, Synth CI Micro-Fixtures,<br/>Spatial Decoupling & Code-Wide Path Guard)"]
        D17["D-17: Self-Contained VPro Account Auth<br/>(/api/auth/*, Ed25519 Offline Tokens, Custodian UI)<br/>+ Hybrid BC_BGC_v13_26 Tile Cache"]
        D18["D-18: Unified VPro Account Cloud Sync<br/>(vpro-sync /api/cloud/v1/*, P0-P2 Hardening,<br/>7 Fuzz Targets & R vpro_login)"]
        D19["D-19: Full-Bleed MapLibre v6 + Terra Draw,<br/>2-Tier BGC Stack & Multi-Shape Web Polygons"]
        D20["D-20: Dec 11 Client Walkthrough & VPro 2.1.0<br/>(Mensuration, FS882 Comboboxes, Flat SU,<br/>Map DRA/KML, Settings, Feedback & Perf)"]
        D21["D-21: VProXP Guide Ingestion, 50 F1 Cards,<br/>8 Tours & Option C Parity (314 RO RPCs)"]
    end

    subgraph ClientConfirm["Client Governance & Domain Confirmation"]
        D1["D-01: Contract Renewal Stack Addendum<br/>(Federated Wails Desktop + R/Postgres)"]
        D6["D-06: Public Portal Download #1<br/>(VPro 2.0 .db vs Legacy .accdb)"]
        D7["D-07: Goldstream Class &<br/>Excluded SiteUnit Suffix Defaults"]
        D8["D-08: Final Wide/Flat Hierarchy<br/>Rank Column Standard"]
        D14["D-14: Read-Only Web BECMaster Server<br/>(Implemented; Prod RedBlueList Sign-Off)"]
    end

    subgraph Scope["Phase 2 / Renewal Scope Boundaries"]
        D9["D-09: Companion Mensuration (VTrees),<br/>CWD & WHA Disposition"]
        D10["D-10: Paper Field Card HTR/OCR vs<br/>Offline Field Tablet PWA Priority"]
    end

    Resolved --> ClientConfirm --> Scope
```

---

## 2. Master Decision & Ambiguity Register

### D-01: Contractual Technology Stack Alignment (`R/Shiny` vs. `Go/Wails/Svelte` Desktop)
* **Severity:** **Critical (Contractual / Governance)**
* **Evidence:**
  * Executed Contract `RE26OCF433` Schedule A Section `1.01` & Item `3` (`0072` Contract PDF pp. 10–11) specify *"using R, R-shiny, PostgreSQL, and other open-source tools for both cloud and local machine environments"* and *"R-based scripts for web and local machine apps"*.
  * On `2026-10-02` (`VproMailExchange` `0017`), desktop UI development pivoted to `app/` (Go + Wails v3 + Svelte 5 inside the unified `Boostao/vpro` monorepo) while retaining `r/` as the headless `vpro` R package (`archive/oct2026-parity-ledgers/CLIENT_SCOPE.md:7-11, 56-65`).
* **Decision Needed from Client (Will MacKenzie / MoF):**
  * Formally ratify the **hybrid architecture** in the 12-month renewal amendment (`Schedule A Section 3.01`): `app/` (`VPro Desktop`) as the local cross-platform desktop workstation + `vpro` / `BEC_R` / `climr` / Quarto / R-Shiny / PostgreSQL for statistical analytics, cloud `BECMaster`, and public `BECWeb 2.0` portal.

---

### D-02: Cross-Platform `v2.0.0` Installer Baseline, BC Gov Portal Branding, CBC User Copy & Feature Gates
* **Status:** **Resolved (`v2.0.0` Clean Baseline Reset, `2026-11-16`)**
* **Evidence & Delivered State:**
  * **Clean `v2.0.0` Release Reset & Matrix:** GitHub Actions `Build and Release` and `Deploy GitHub Pages` publish verified Windows (`amd64`/`arm64` static NSIS `.exe` + `.zip` with zero non-inbox PE DLL imports), macOS Universal (`VPro.app` `.dmg` + `.zip`), and Linux (`amd64`/`arm64` `.deb`, `.rpm`, `.tar.gz`) packages plus the checked R SDK tarball (`vpro-r-sdk.tar.gz`) from a single clean `v2.0.0` baseline (`app/` + `r/` both `2.0.0`), with all validated features default-ON (`config.yml` `release_channel: stable`).
  * **Single-Source Help & CBC Plain-Language Standard:** `docs-src/*.json` serve as the authored single-source JSON truth compiled by `scripts/build-docs-src.mjs` into `app/resources/help_bundle.json`, and all user-facing text (`app/frontend/`, `docs-src/`, `site/`, `README.md`, `ROADMAP.md`, `r/`) follows the CBC-level plain-language lexicon and `whatsNew` / `r/NEWS.md` condenser rules in [`CONTRIBUTING.md`](../../CONTRIBUTING.md#6-user-facing-voice--plain-language-lexicon-cbc-standard).
  * **Code Signing Policy:** Phase 1 builds ship unsigned (`"unsignedNotice": true`) with static `release-manifest.json` + `SHA256SUMS.txt` verification; client (`BC Gov / MoF`) to confirm whether to fund OV/EV Authenticode & Apple Developer ID certificates for Phase 2 rollout.
  * **Product Naming & Branding:** Branded as **`VPro`** (*VENUS — Vegetation and Environment NexUS — Professional*) under the **BC Government Design System** (`BC Sans`, `#003366` BC Navy, `#FCBA19` Gold accent) for the **B.C. Ministry of Forests, Research Branch — Biogeoclimatic Ecosystem Classification (BEC) Program**.
  * **Bundled 2026 `BECWeb` Master Standards (`6873e74`):** Compiled via `app/cmd/standards2026` from **`BECdb_v13_2026.zip`** (`2026-05-28`, `8,900` `USysSiteSeriesNames`, `6,067` `MasterSiteUnitList`) and **`BCPlantTaxa2025_access.zip`** (`2026-02-09`, Version 19 `USysAllSpecs`, `16,728` rows) + `LMH25 (2023)` (`1,566` `USysTableOfLists` rows).

---

### D-03: Disposition of Autonomous Agent Over-Builds Marked RED ("Remove") by Client
* **Status:** **Resolved (`c4cbd1a`, `d630301`)**
* **Evidence & Resolution:**
  * Pruned `PC-ORD Break Report` and standalone `CHARS` forms/menus from `Navigation.svelte` and production views per Will MacKenzie's Red markup (`VPro2.0_Functions` PDF pp. 3, 15).
  * Consolidated CHARS Arctic extensions (`Cover5a..5c`, `SnowCoverregime`, `ActiveLayerDepth`) into an inline **`"Show extended shrub layers"`** toggle across standard FS882, Two-Page, and SIVI forms.

---

### D-04: `TurboVeg 2` (`.dbf` / XML) vs. `TurboVeg 3` (`.sqlite`) Target Format
* **Status:** **Engineered Dual-Format Solution (`266921e`); Ready for Client UAT Confirmation**
* **Evidence & Resolution:**
  * `RE26OCF433` Schedule A `2.iv.(4)` & `VPro2.0_Functions` (`PDF pp. 8–9` `P033, P038`) require both **TurboVeg export and import** (`VproMailExchange` `0031`–`0034`).
  * `app/` `v2.0.0` (`app/internal/interchange/turboveg_sqlite.go` & `turboveg_xml.go`) implements **both** official **31-table `TurboVeg 3` SQLite** import/export (Delphi `TDateTime` + WKT `POINT` + GUIDs) **and** universal **`Plot_package` XML** import/export (natively supported by TurboVeg 2, TurboVeg 3, and JUICE)—covering both modern and legacy phytosociological workflows without dBase `.dbf` truncation.
* **Client Confirmation Item:** Confirm during UAT that `TurboVeg 3` `.sqlite` + `Plot_package` `.xml` satisfies all MoF/JUICE collaborator workflows without requiring legacy dBase III+ `.dbf` writers.

---

### D-05: Scope & Audit Granularity of Direct In-Database Datasheet Editing
* **Status:** **Implemented in `UniversalDatasheetGrid` (`50424d1`); Confirm UAT Defaults**
* **Evidence & Resolution:**
  * Satisfies Will MacKenzie's `YES` / `YES` mandate (`VproMailExchange` `0036` & `0035`, `2026-03-13`) via `UniversalDatasheetGrid.svelte` + `internal/datasheet`, supporting `_Env`, `_Admin`, `_Veg`, `_Humus`, `_Mineral`, `_Other`, and `_SU` with multi-column sort, active-SU scoping, global search, TSV clipboard paste, find/replace, and per-cell transactional `<Project>_Audit` logging.
* **Client Confirmation Item:** Confirm during UAT whether `_Lump` and `_Hierarchy` should remain exclusively in `LumpEditor` / `ClassificationExplorer` or also appear in the raw datasheet table selector.

---

### D-06: Public BECMaster Download Format #1 — Legacy `.accdb` vs. Canonical SQLite `.db`
* **Severity:** **Medium-High (Contract Deliverable `2.iv.1`)**
* **Evidence:**
  * `RE26OCF433` Schedule A Item `2.iv.(1)` (`0072` Contract PDF p. 11) specifies *"Vpro-compatible Access database"* as one of four public download formats from the Shiny map portal.
  * `libmdb` (`mdbtools`) is strictly **read-only** for `.accdb` files across both Go (`accessreader`) and R (`mdbr` / `mdbtoolr`); writing binary `.accdb` on a Linux cloud server without MS Access/ACE requires cloning a pre-built empty `TemplateVP08.accdb` or running Jackcess (Java).
* **Decision Needed from Client:**
  * Once VPro 2.0 (`.db` SQLite) replaces VPro 64, does **"VPro 2.0 SQLite Database (`.db`)"** satisfy `2.iv.(1)`, or must the public portal also generate legacy `.accdb` files for external VPro 64 holdouts?

---

### D-07: Ambiguous Ink Markup on `Goldstream Class`, `Combination Report` & SiteUnit Suffix Filters
* **Severity:** **Medium (Reporting Specification)**
* **Evidence:**
  1. **`Goldstream Class` (`VPro2.0_Functions` PDF p. 12 `image46.png`):** Red strikethroughs cross out 4 alternative display classes (`Presence & Significance`, `Presence & % Cover`, `% Cover`, `Prominence Class`) and cross out `Show: Class / Value`, while `Goldstream Class` sits unmarked just above the orange border—yet `Goldstream Class` depended on the crossed-out `Show: Class / Value` toggle (`V7mdlValueConversions.txt:91-113`)!
  2. **`Combination Veg/Env Report`:** Mentioned in `RE26OCF433` Schedule A `4.a` (`2026-02-17`), then crossed out with red wavy lines on `2026-03-11` (`VPro2.0_Functions` PDF p. 14 `P065`: *"Combination report replace in vegetation summary optional report featuers"*) while `Include Environmental Fields?` on `PDF p. 12` was boxed in **Orange** (*"lower priority needs to be rethought"*).
  3. **SiteUnit Exclusion Phrases (`PDF pp. 12–13` `P054, P060`):** Notes request excluding units with `.support`, `.poor`, `.nudum`, etc., via user-definable filter phrases—exact syntax (suffix list vs. regex/wildcard preset) is unspecified.
* **Decision Needed from Client:**
  * (a) Retain or retire `Goldstream Class`? (b) Confirm exact redesigned layout for environmental header rows in Summary/Long Veg. (c) Confirm default excluded SiteUnit suffixes (`.support`, `.poor`, `.nudum`, `.unassigned`?) and wildcard UI.

---

### D-08: Redesigned "Flat Table" Classification Hierarchy Schema
* **Severity:** **Medium (Data Model Design)**
* **Evidence:**
  * Legacy `<Name>_Hierarchy` uses a 10-column self-referencing adjacency list (`ID, Name, Parent, Level, Tag...`) with in-band `'~'` breakpoint prefixes (`Sample_Hierarchy.sql:2-19`).
  * `VPro2.0_Functions` PDF p. 7 (`P026–P028`) states: *"Hierarchy table design modified to flat table for editability. Most functionality needed but very different approach. Lower priority."* Meanwhile `RE26OCF433` Schedule A `3.e` requires a *"Collapsable tree view of site unit – hierarchy relationships"*.
* **Decision Needed from Client:**
  * Confirm the exact columns of the wide/flat phytosociological hierarchy table (e.g., explicit columns per rank `Class | Order | SubOrder | Alliance | SubAlliance | Association | SubAssociation | Facies | WorkingUnit | SiteSeries` as prototyped in `VPro64.accdb :: tblHierarchyLevels` / `V7mdlReportFlatHierarchy.txt` vs. linked directly to `BECdb` columns `BECAlliance` / `BECSuballiance` in `USysSiteSeriesNames`).

---

### D-09: Scope Status of Companion Mensuration (`VTrees.accdb`), CWD (`FS882-7`) & Wildlife (`FS882-5/6`)
* **Severity:** **Medium (Domain Completeness)**
* **Evidence:**
  * `LMH25_2023_web.pdf` defines physical cards for Mensuration (`FS882-4`), WHA (`FS882-5`), TAW (`FS882-6`), and CWD (`FS882-7`), and `VPRO_ACCESS` / `VPRO_ACCESS_1` include `VTrees.accdb` (`Ver03` with Kozak taper volume & SiteTools batch export—**currently broken on 64-bit Access due to unported 32-bit `Declare Function` calls** in `mdlAPI:25-50`!) plus CWD ribbon prototypes (`CWD01..03.xml`).
  * Neither `RE26OCF433` Schedule A nor `VPro2.0_Functions` mentions `VTrees`, `CWD`, or `WHA`.
* **Decision Needed from Client:**
  * Confirm whether `VTrees.accdb` (broken on 64-bit Office!) and/or CWD/WHA forms remain permanently out-of-scope or should be scheduled as a Phase 2/3 module so mensuration plots are not stranded on 32-bit Access.

---

### D-10: Paper Field Card OCR/ECR vs. Offline Digital Field App Priority
* **Severity:** **Low-Medium (Roadmap Prioritization)**
* **Evidence:**
  * Draft Schedule A (`Jan 20, 2026`, `.docx` `P052`) included *"or from standard paper field forms"*, which Will MacKenzie removed in the Feb 6, 2026 Schedule A (`0076` `P073`: *"off-line digital collection of plot data from any device"*). Legacy `VPro64` also had fillable PDF-XML import (`V7mdlImportXmlPdf.txt`).
* **Decision Needed from Client:**
  * Confirm whether historical paper-card backlog digitization (OCR/HTR + HITL review, documented in [Next-Gen Entry & OCR](../03_future_architecture/next_gen_entry_ocr.md)) is desired alongside offline digital tablet/PWA collection.

---

### D-11: Resolving Inherited `VP08` Schema Anomalies Without Breaking Legacy Compatibility
* **Status:** **Mitigated & Standards Refreshed (`6873e74`, `6056169`)**
* **Evidence & Implemented Mitigations:**
  1. **2026 Standards, `LMH25 (2023)` Codes & Read-Model Isolation (`6873e74`, `7c3ec60`, `cefc1b86`):** `VLists.db`, `bec.db`, `working-unit.db`, `site-codes.db`, `soil-codes.db`, and `parent-codes.db` are refreshed against **`BECdb v13` (`2026-05-28`)**, **`BCPlantTaxonomy v19` (`2026-02-09`, incl. `Codetype = 'XX'`)**, and **`LMH25 (2023)`** (`3c`, `3d`, `v`, `k`, `A.w.th`, `A.w.br`, `CO`, flood `S`, 2022 tree codes); `ReferenceService` provisions its 2-table lookup read-model at `<dataDir>/readmodels/vlists-lookup.db` so it never collides with `<dataDir>/VLists.db` on Windows/macOS, and `r/inst/extdata/*.db.gz` ships gzip-compressed seeds for all 6 support DBs + `Sample.db.gz`.
  2. **`545 MB` `BECMaster_fixing.accdb` Orphan Quarantine (`6056169`):** Streaming Access import automatically detects and quarantines orphan child rows (`Env -> Veg` dropped FK) with full receipt reporting so `PRAGMA foreign_keys = ON` succeeds cleanly across all `71,567` plots.
  3. **Preserved `VP08` Compatibility Quirks:** Legacy column types (`<Project>_Veg.HeightB VARCHAR(255)`, `<Project>_Metadata.ProjectID VARCHAR(20)` vs. `<Project>_Env.ProjectID VARCHAR(30)`, `Int16` `StartDate/EndDate`) remain preserved for strict `VP08` compatibility unless client authorizes a `VP09` schema bump in Phase 2.

---

### D-12: Wave 1–5 Product & Parity Sign-Offs (2026-11-15)
* **Status:** **Resolved & Implemented**
* **Evidence & Settled Decisions:**
  1. **`OptimizeVeg` Retained with Deterministic Safety & Confirmation Gates (`app/internal/projectops/optimizeveg.go`):** Retained `OptimizeVeg` with all five deterministic safety gates (`PreviewOptimizeVeg` exact-byte `COLLATE BINARY` grouping, minimum signed 32-bit `ID` survivor without regenerating singleton IDs, independent numeric maxima with text `HeightB` agreement, non-null consensus metadata blocking `Layer`/field conflicts, and `_Audit` reference protection with `CustodianAuditOverride`) plus the SHA-256 `PreviewDigest` confirmation gate inside a single `BEGIN IMMEDIATE` transaction reserving retired IDs in `__VPRO_ChildIdentity`.
  2. **Standardized Cover Precedence (`app/` & `r/`):** Standardized `cover_precedence` across both tracks: `"strata_totals"` is default for Short-Veg, Summary-Veg, `vpro_veg()`, `vpro_master_veg()`, `vpro_summary_veg()`, and `vpro_matrix()` (`15.0` on canonical fixture plot `108050`, species `ABIE_RK`), while `"sublayer_sum"` is default for BEC Diagnostics, `vpro_pairwise()`, and `vpro_outliers()` (`20.0` on `108050` `ABIE_RK`), with an explicit toggle exposed in both Go (`app/internal/diagnostics`) and R (`cover_precedence = c("strata_totals", "sublayer_sum")` / `c("sublayer_sum", "strata_totals")`).
  3. **Legacy Jet 255-Column `NumPlots > 250` Cap Lifted (`app/internal/vegreport/vegetationworkbook.go`):** Lifted the legacy Jet/Excel 255-column `NumPlots > 250` plot cap for `.xlsx` exports—bounded safely at `NumPlots <= 16,000` (Excel's `16,384`-column limit)—while preserving the `> 250` limit strictly for Summary Vegetation SiteUnit columns.
  4. **Case-Sensitivity Rules & Opt-In Compare/Merge Toggle (`app/internal/projectops/{compare,merge}.go`):** BEC/LMH25 codes and literal `PlotNumber` keys remain case-sensitive (`COLLATE BINARY`) by default, whereas human-readable/catalog names remain case-insensitive, with an explicit opt-in `CaseInsensitiveText` checkbox exposed in Compare/Merge.
  5. **Clean-Slate `89`-Export R 2.0 SDK, Default `AuditStrength = 3` & Fail-Closed Rare-Plant Redaction (`r/NAMESPACE`, `app/internal/vprocore`, `app/internal/cloudsync`):** Finalized the clean-slate `89`-export headless `vpro` `2.0.0` R SDK (`43` `r/R/*.R` files, `6` vignettes, `4` Quarto templates), aligned `vpro_pairwise()` defaults across Go and R (`min_plots = 2L`, `min_constancy = 60`, `noise_constancy = 10`, `min_diff = 0.5`, `min_dd = 0.5`), set default `AuditStrength = 3` (`Edit, Add & Delete`) so new/deleted rows are restorable out of the box, and enforced fail-closed `USysSppAttributes.RedBlueList` rare-plant coordinate truncation (`0.1°` ~10 km lat/lon, `10,000 m` UTM) across `becmaster` queries and published snapshots.

---

### D-13: Instant Plot Navigation Architecture — Batched `GetPlotBundle`, Multi-Tier Caching & In-Place Plot Switching
* **Status:** **Resolved & Implemented**
* **Evidence & Settled Architecture:**
  1. **Single-Snapshot `ContextService.GetPlotBundle(ctx, contextID, plot, includeCapabilities)` (`app/internal/vprocore/plotbundle.go`, `app/domainservices_context.go`):** Added on the existing `ContextService` (preserving strictly **12 Wails services**) to read `Header`, `Veg`, `Humus`, `Mineral`, and `Other` inside one `ReadOnly: true` SQLite WAL snapshot transaction using cached capabilities—preserving exact plot-not-found errors and historical NULL-ID / duplicate / unsafe-int64 isolation (`Vegetation.Reason`, `HumusError`, `MineralError`) while omitting `Audit` (lazy-loaded only when the Audit Trail tab opens).
  2. **`SqliteContext` Caching, 4-Conn `ProjectReadDB` Reuse & Two-Page Static Reference Cache (`app/internal/vprocore/sqlitecontext.go`, `workingunitservice.go`, `vegetationspeciesreference.go`, `app/internal/twopage/twopageparententryreferencecomposition.go`):** Cached `headerCaps` / `childCaps` behind a leaf `capsMu sync.RWMutex` with `InvalidateSchemaCache()` and `OnClose(fn func())`; bumped `ProjectReadDB` (`ProjectReadDatabase(ctx)`) to `4` open/idle connections reused by `WorkingUnitService` in `"env"` mode; serialized species reference reads via `WithCoordinatorConn`; and cached static Two-Page ComboBox reference fields with `ProfileOwnedFiles`, `PRAGMA <alias>.data_version`, and file-stat validation plus `owner.OnClose` eviction.
  3. **Frontend `entryReferenceCache.ts` & Audited In-Place Plot Switching (`app/frontend/src/entry/entryReferenceCache.ts`, `ShellEntryHost.svelte`, `FS882Form.svelte`, `fs882FormController.svelte.ts`, `FS882Modals.svelte`, `LMH25DiagnosticsBar.svelte`):** Registered `entryReferenceCache.ts` with `registerContextDisposer` for automatic context eviction and non-caching of rejected promises across global static catalogues, a 64-entry BEC `(zone, subZone)` LRU, 3-canonical-group $\rightarrow$ 6-form deduplicated `$state.raw` species lists, and a 6-plot `GetPlotBundle` prefetch LRU with in-flight deduplication and explicit write invalidation. Replaced `{#key editorPlotNumber}` (while preserving `{#key $projectState?.contextId}` and `{#key editorEntryForm}`) with an audited in-place `resetForPlot()` boundary across FS882, FS882 (2-Page) (keying only `<TwoPageEntryEditor>` so `twoPageEntrySessions` survives), and SIVI—preserving `activeTab` across plot steps (matching Microsoft Access tab-control ergonomics), confining `{#key headerRevision}` to leaf input grids (incremented only on Undo/diagnostics/restore), and gating `LMH25DiagnosticsBar` (`waitForDraft`) to a single debounced evaluation per plot switch.

---

### D-14: VPro Web Read-Only `BECMaster` Server (`vpro-web`), Fail-Closed `RedBlueList` Redaction, Zero-Write Policy & DigitalOcean Deployment
* **Status:** **Implemented (`c6076926`..`6787a3d1`); Client Sign-Off Pending for `prod` Coordinate Redaction Policy**
* **Evidence & Settled Architecture:**
  1. **Third Delivery Surface — Pure-HTTP Read-Only Server (`app/cmd/vpro-web/`, `app/cmd/vpro-snapshot/`, `app/internal/vprocore/readonly_pool.go`, `app/frontend/vite.web.config.ts`):** Compiled with `-tags vpro_headless` (zero transitive Wails v3, GTK/WebKit, or `accessreader` imports verified by `deps_headless_test.go`), serving the embedded Svelte 5 web SPA over a strict **290-method read-only RPC allowlist** (`app/resources/web_rpc_allowlist.json`: `220` `rpc`, `20` `download`, `50` `prefs` across `12` services, expanded to `306` in `D-15`, bijection-checked at build and startup) backed by a generation-fenced **`ReadOnlyContextPool`** (`mode=ro&immutable=1`, `VPRO_WEB_POOL_SLOTS=6`, `VPRO_WEB_MAX_POOLS=16`) and bounded in-memory LRU cache (`VPRO_WEB_CACHE_MAX_MB=256`).
  2. **Fail-Closed Default-ON `RedBlueList` Coordinate Redaction (Pending Client Sign-Off for `prod`):** Matching `app/internal/cloudsync` and `D-12`, `vpro-snapshot build` defaults to `--redact=true`, loading `USysSppAttributes.RedBlueList` from `VLists.db` (skipping synonym `Codetype='S'`, failing closed if metadata is absent) and truncating `Latitude`, `Longitude`, `UTMEasting`, `UTMNorthing`, `XCoord`, and `YCoord` to **`0.1°` (~10 km)** / **`10,000 m`** UTM for plots with BC CDC Red/Blue-listed taxa, verified by `vpro-snapshot verify`. Overriding redaction is double-gated: `vpro-snapshot build` rejects `--redact=false` alone and requires passing **both** `--redact=false --confirm-unredacted`.
  3. **Zero-Auditing & Zero-Write Policy:** `vpro-snapshot build` strips every `<Project>_Audit` table to **`0` rows** (enforced by `vpro-snapshot verify`), checkpoints WAL to `PRAGMA journal_mode = DELETE` + `ANALYZE` + `VACUUM` (zero `-wal`/`-shm` sidecars), and normalizes bundle readability (`0644`/`0755`), while `sync-snapshot.sh` locks staged Droplet releases down to `0444` files / `0555` directories before verification and activation. At runtime, `vpro-web` executes as non-root `10001:10001` with `read_only: true` rootfs, `cap_drop: ALL`, `no-new-privileges:true`, ephemeral `tmpfs` `/tmp/vpro-exports` (`512 MiB`, `noexec,nosuid`), purely in-memory session preferences (`NewInMemoryDesktopConfig`), server-rewritten export destinations, and zero write/mutation RPC handlers.
  4. **Read-Only R Analytics Semaphore Sizing (~4–5 Peak Concurrent / ~20 Weekly Users):** Container builds default to `INCLUDE_R=true` (`r-base-core` + `vpro` SDK + `climr` + `vegclust` + Quarto `1.6.42`, with `INCLUDE_R=false` producing a ~55 MB Go-only image). Read-only R sidecar handlers (`DetectRRuntime`, `GetCachedPlotClimate`, `ComputePlotClimateAndDualEdatopic`, `RunMultivariateClustering`, `RenderQuartoGuide`) guard against SQLite cache/SU write-backs (`app/internal/rsidecar/readonly_regression_test.go`) and run behind bounded semaphores (`VPRO_WEB_R_CONCURRENCY=2` / `180s`, `VPRO_WEB_EXPORT_CONCURRENCY=3` / `120s`, returning HTTP `503` + `Retry-After: 5` when full).
  5. **DigitalOcean Droplet + GitHub Actions `dev`/`prod` Topology (`deploy/vpro-web/`, `.github/workflows/web-deploy.yml`):** Single-Droplet Caddy 2 (automatic Let's Encrypt HTTPS + HTTP/3 QUIC, `/internal/*` blocked with `404`, optional Basic Auth for non-public `dev`) + Docker Compose (`127.0.0.1:9090` loopback-only reload/stats port), zero-downtime atomic symlink refreshes (`sync-snapshot.sh` + `POST /internal/reload` + instant rollback across 3 retained releases), and CI/CD deploying `main` $\rightarrow$ `dev` and `web-v*` tags $\rightarrow$ `prod` with automatic `/readyz` rollback. See [System Architecture](../02_present_state/system_architecture.md) and [Web Read-Only Deployment Runbook](../05_engineering_and_agents/web_readonly_deployment.md).
* **Decision Needed from Client (Will MacKenzie / MoF):**
  * Confirm before `prod` launch whether public/external **`prod`** `BECMaster` web snapshots must remain fail-closed redacted (`--redact=true`, recommended default) or whether an access-controlled internal deployment is authorized to publish unredacted coordinates (`--redact=false --confirm-unredacted`).

---

### D-15: November 26 Client-Feedback Architecture — Classic 4-Card FS882 + Mensuration, BC Gov OIDC & Default Edit Lock, VPro64 ODBC Export, Compact Reports & Map-First `vpro-web`
* **Status:** **Implemented (`ecc1a12e`); Ready for Client Evaluation Build & DigitalOcean Provisioning Handoff**
* **Evidence & Settled Architecture:**
  1. **Editable 4-Card Classic FS882 + Optional Mensuration Tables (`_TreePlot` [26 cols] & `_Trees` [43 cols]), 4 Layouts & Access Record Selector (`app/internal/vprocore/mensuration.go`, `app/internal/plotentry/mensuration_service.go`, `app/internal/accessimport/mensuration.go`, `app/frontend/src/entry/FS882Form.svelte`, `FS882CardMensuration.svelte`, `FS882AccessRecordBar.svelte`):**
     * Reorganized FS882 around the 4 classic LMH25 cards (**Site**, **Soil**, **Vegetation**, and **Mensuration Card 4**), selectable across **4 card layout modes** (`Single`, `Side-by-Side`, `Top-Down`, `Grid`), paired with a sticky Access-style **Record Selector** (`|<`, `<`, `[N] of M` jump, `>`, `>|`, PlotNumber search, New Plot).
     * Added optional `<Project>_TreePlot` (`26` cols, composite PK `(PlotNumber, SubPlot, MeasurementID)`, 5 Access `-1`/`0` boolean flags) and `<Project>_Trees` (`43` cols + `rowid`) across `vprocore`, `plotentry`, `datasheet`, `accessimport`, `vpro64_export.go`, and `vpro-web` subset downloads. Tables initialize lazily on demand (`EnsureMensurationTables`) so existing 8-table `VP08` databases remain 100% compatible; standalone `VTrees` Kozak taper/SiteTools, CWD, and WHA remain Phase 2 (`D-09`).
  2. **Streamlined 8-Menu Desktop Shell & Unified Work Space (`app/frontend/src/shell/Navigation.svelte`, `App.svelte`, `app/domainservices_context_workspace.go`):**
     * Simplified top-level desktop navigation to the exact 8-menu layout (`Work Space`, `Forms`, `Reports`, `Analysis`, `Project Management`, `Map`, `Interchange`, `Help`), confining `What's New` strictly to the opening screen and removing inner inspector rails / duplicate context strips.
     * Unified Project, Site Unit, and Hierarchy sidebar dropdowns with one-step `Attach`, `Remove`, and `New` actions, direct `.accdb`/`.mdb` attach-and-convert confirmation, and one-click `Export to VPro64`.
  3. **BC Gov OIDC One-Time Machine Sign-In, Central Default Edit Lock & Dev-Only Evaluation Fallback (`app/internal/auth/`, `app/internal/vprocore/edit_lock.go`, `app/domainservices_context_auth.go`, `app/frontend/src/shell/AuthSignInModal.svelte`):**
     * Implemented RFC 7636 Authorization Code + PKCE sign-in over `127.0.0.1:0` against BC Government CSS (`https://loginproxy.gov.bc.ca/auth/realms/standard`, configurable via `VPRO_OIDC_ISSUER`/`VPRO_OIDC_CLIENT_ID`/`VPRO_OIDC_SCOPES`/`VPRO_OIDC_ROLE_CLAIM`), persisting machine identity and cached verified roles at `<configDir>/auth_session.json` (`0600`) for offline field operation and queuing offline activity telemetry (`activity_queue.json`) to HTTP or PostgreSQL `becmaster.download_log`.
     * Enforced **default read-only edit lock** centrally on `SqliteContext` (`edit_lock.go`) and across all Layer-2 mutating services (`TestDesktopEditLockEnforcedAcrossAllMutatingServicesAndBECMaster`): unsigned sessions and `viewer` role cannot mutate projects; `contributor` and `regional_ecologist` unlock working projects; **`custodian` alone** may edit `BECMaster` or protected master fields.
     * Permitted local dev-evaluation sign-in strictly in non-production builds when `VPRO_OIDC_CLIENT_ID` is unset (`buildmode_production.go` compiles dev fallback out of release binaries, and configuring `VPRO_OIDC_CLIENT_ID` disables it automatically).
  4. **VPro64 SQLite-for-ODBC Export Pairing with VBA Importer Replacing User-Facing `VENUS 5` (`app/internal/interchange/vpro64_export.go`, `app/frontend/src/interchange/InterchangeVPro64Tab.svelte`):**
     * Replaced user-facing `VENUS 5` interchange tabs and labels with **`VPro64 Export`**, generating clean single-file `journal_mode=DELETE` + `VACUUM` `VP08` SQLite `.db` files (with optional active SU, Hierarchy, Mensuration, and companion tables) paired with the VPro64 VBA SQLite-ODBC importer for lossless import into Microsoft Access VPro 64 via the 64-bit SQLite3 ODBC driver—resolving the round-trip compatibility need raised in `D-06` while keeping backend `venus5.go` import intact.
  5. **Compact VPro64-Style Reports, Sandboxed HTML Display, Elevated Quarto Unit Report & Map Hybrid Basemaps + BGC Sync (`app/frontend/src/reports/`, `app/internal/spatial/bgc_sync.go`, `app/frontend/src/spatial/`):**
     * Redesigned all 6 Vegetation and Environment reports around compact VPro64-style options with auto-defaults/persistence, safe `ActiveSU = "None"` fallback, one-click `Export to Spreadsheet` (`QuickRun*Workbook` launching desktop spreadsheet or streaming web `.xlsx` download), and sandboxed `Display Report` HTML previews (`HTMLReportPreviewModal.svelte`, `allow-same-origin allow-modals`, no `allow-scripts`).
     * Elevated `Quarto Unit Report` directly into the `Reports` menu (`standaloneQuartoMode` with instant HTML fallback when R/Quarto is absent) and separated `Analysis` into its own top-level menu (`BEC Diagnostic Synthesis` + `R Climate & Clustering`).
     * Added common hybrid basemaps (`Esri World Imagery Hybrid`, `Google Hybrid`, `OpenStreetMap`, `BC Gov Topo`), BC Forest Regions overlay, and SHA-256-verified atomic **BGC Map Sync** (`<dataDir>/maps/bc-bgc-v13.pmtiles`).
  6. **Map-First `vpro-web` Explorer Matching `MoF-Skeena-Research/BEC_plots_Shiny` & DigitalOcean Placeholder Handoff (`app/frontend/src/web/WebBECMasterExplorer.svelte`, `app/cmd/vpro-web/becmaster_http.go`, `app/resources/web_rpc_allowlist.json`):**
     * Redesigned `vpro-web` to land on a Map-First BECMaster Explorer mirroring `BEC_plots_Shiny` (Region / Project / Bounding Box / All tabs, BGC/year/status/stage/publication/quality/accuracy filters via `GET /api/becmaster/filter-options` & `POST /api/becmaster/filter`, live plot count, Classic FS882 Read-Only Card Drawer, `POST /api/becmaster/download` across 6 formats including `vpro64` SQLite, curated external links via `VPRO_WEB_EXTERNAL_LINKS_JSON` defaulting to `BECweb` + `byBEC`, OGL-BC licence & citation, and `306` allowlisted RO RPCs across all 12 services including `QuickRun*Workbook` downloads).
     * Standardized DigitalOcean deployment configs (`deploy/vpro-web/{env.example,docker-compose.yml,Caddyfile,sync-snapshot.sh}`, `.github/workflows/web-deploy.yml`, and [Web Read-Only Deployment Runbook](../05_engineering_and_agents/web_readonly_deployment.md)) with clean placeholder handoff values so operators can provision `dev` and `prod` Droplets, DNS records, and GitHub Environment secrets without code changes.
* **Client Follow-Up Items:**
  * Provide BC Government CSS OIDC Client ID (`VPRO_OIDC_CLIENT_ID`) and confirm role-claim mapping for production desktop builds.
  * Confirm DigitalOcean Droplet domain/IP, GitHub Environment secrets, and `D-14` `prod` coordinate-redaction sign-off to activate live `vpro-web` hosting.

---

### D-16: External Fixture Manifest (`fixtures.manifest.yml`), Hermetic CI Micro-Fixtures, Runtime Spatial Decoupling & Code-Wide Personal-Path Guard (2026-12-01)
* **Status:** **Implemented (`2026-12-01`)**
* **Evidence & Settled Architecture:**
  1. **Declarative External Fixture Manifest & Zero-Dependency Provisioner (`fixtures.manifest.yml`, `scripts/setup-fixtures.py`, `fixtures.local.yml`):**
     * Replaced ad-hoc sibling-directory conventions with a canonical 4-tier YAML manifest at repo root (`schema_version: 1`, `default_cache_subdir: vpro-fixtures`) consumable identically by Python stdlib, Go `yaml/v3`, and R `yaml::read_yaml`: `tier: public` (`vuser.ca` `VPro64.accdb`, legacy templates, support `.accda`/`.accdb` files, and 2026 `BECWeb` zips with pinned SHA-256 checksums), `tier: spatial` (`bc-bgc-v13.pmtiles` & `bc-admin-ecosections-districts.pmtiles` built from BC OpenMaps WFS via `tippecanoe`), `tier: access_exports` (`vpro64_for_ai` sparse-cloned from `https://github.com/boostao/vpro_access.git`), and `tier: private` (local-only provincial/client databases `becmaster_fixing_accdb`, `haida_gwaii_2019_accdb`, `manning_tem_vpro19_accdb`, `sibec_all_2026_zip` bound via `link` into gitignored `fixtures.local.yml`, never downloaded or re-hosted).
     * Stdlib-only `scripts/setup-fixtures.py` provides `fetch` (deduplicated zip-slip-safe archive extraction and SHA-256 verification into `$VPRO_FIXTURE_DIR` / OS cache defaults), `--with-spatial --install-maps`, `--with-access-exports`, `link KEY=PATH`, and `status`/`verify --verify-hash`.
  2. **Hermetic Synthetic CI Micro-Fixtures & Fail-Loud Opt-In Oracle Gating (`app/internal/accessreader/accesstest`, `app/internal/spatial/testdata/`, `app/internal/testfixtures`, `r/tests/testthat/helper-fixtures.R`):**
     * Extracted and expanded a Layer-0 Go multi-table Jet3 (`.mdb`) / Jet4-ACE (`.accdb`) binary builder (`app/internal/accessreader/accesstest`) synthesizing `VP05`–`VP08` projects, companion tables, `VENUS 5.0`, and Mensuration quarantine cases, paired with tiny (`< 25 KB`) committed deterministic `minZoom=3, maxZoom=10` PMTiles v3 test archives (`app/internal/spatial/testdata/`) so CI unconditionally exercises `libmdb` imports, HTTP 206 byte-range serving, and full-resolution `z10` Point-in-Polygon attribution without external archives.
     * Gated all real-archive Go and R oracle tests behind `VPRO_RUN_ORACLE_TESTS=1` (plus `VPRO_RUN_PRIVATE_ORACLE_TESTS=1` for `tier: private` keys) so default `go test ./...`, `testthat::test_local()`, and tarball `R CMD check` runs remain 100% hermetic (`CI == local`), while dev oracle runs fail loudly on missing public or broken overridden fixtures instead of passing via silent skips.
  3. **Runtime Spatial Discovery Decoupling (`app/main.go`, `app/internal/spatial/{pip,pmtilesserver}.go`):**
     * Removed implicit developer-workstation and sibling `spatial_assets` directory probing from runtime spatial asset resolution. `resolveSpatialExtraDirs` / `ResolveSpatialExtraDirs` strictly honors `VPRO_SPATIAL_ASSETS_DIR`, explicit configured directories (`config.yml` `Spatial.AssetsDir`), and executable-adjacent `maps/` directories (after `<dataDir>/maps` and before the embedded `z3..z6` overview).
  4. **Code-Wide Blueprint Personal-Path & External-Sibling Guard (`scripts/okf_checks.d/vpro_domain_parity.py`, `scripts/tests/test_vpro_domain_parity.py`):**
     * Extended `scripts/check-okf.py`'s VPro domain parity plugin with Check #5 scanning tracked/walked non-binary text files across 21 code, test, script, config, and doc extensions (pruning build/packaging outputs and skipping files `> 2 MB` or containing NUL bytes) for personal machine paths (`vpro-personal-path`: Unix `/home/<user>/` & `/Users/<user>/`, Windows single- and JSON-escaped `<drive>:\Users\<user>\`, and local Antigravity `.gemini` agent scratch paths, while allowing Blueprint + VPro synthetic test placeholder usernames and raw historical/oracle fixtures) and hardcoded external sibling directory references (`vpro-external-sibling-path`, while allowing clean upstream GitHub URLs and historical/oracle/decision OKF directories).
     * Aligned `AGENTS.md`, `.agents.local.md.example`, `.github/agents/{vproguy,vba-analyzer}.agent.md`, `vproguy-write` skills, and `okf/05_engineering_and_agents/{desktop_app,r_sdk}_engineering.md` to the self-contained fixture contract and scrubbed personal machine paths from committed code, JSON, R, and PowerShell files.

---

### D-17: Self-Contained VPro Account Auth (`/api/auth/*`, Ed25519 Offline Tokens, 3-Role Custodian UI) & Hybrid `BC_BGC_v13_26` Live/SQLite Tile Caching (2026-12-03)
* **Status:** **Accepted & Implemented (`2026-12-03`)**
* **Owner / Sign-Off:** Will MacKenzie & Kiri Daust (B.C. Ministry of Forests BEC Program) — approved self-contained VPro Login replacing blocked BC Gov CSS OIDC as the primary sign-in path, plus live/offline hybrid `BC_BGC_v13_26` vector tile caching.
* **Context:** Waiting on BC Government CSS OIDC client registration blocked field-ecologist evaluation builds, while bundling gigabyte-scale full-resolution provincial BGC polygon archives into desktop installers was impractical for offline fieldwork. Users also requested creating their own accounts with immediate editing on personal local projects while keeping `BECMaster` read-only unless promoted by a Custodian.
* **Evidence & Settled Architecture:**
  1. **Central Self-Contained VPro Account Server (`app/internal/authserver/`, `app/cmd/vpro-web/{config,server}.go`, `deploy/vpro-web/{docker-compose.yml,env.example}`):**
     * Mounted conditionally at `/api/auth/*` on `vpro-web` whenever `VPRO_AUTH_PG_DSN` is set (keeping empty-DSN read-only deployments untouched with `GET /api/meta` `"authEnabled": false`). Automatically applies the idempotent PostgreSQL `auth` schema (`auth.users`, `auth.refresh_tokens`, `auth.password_resets`, `auth.audit_log`) on startup, enforcing remote PostgreSQL TLS by default and unconditionally in `prod`.
     * Uses OWASP Argon2id password hashing (`m=65536, t=3, p=2`, semaphore-bounded `MaxArgon2Concurrent = 2`, 8s overload backpressure `503`), Ed25519 JWT signing (`alg=EdDSA`, `iss="vpro-auth"`, `mid`, 24h `exp`, 365d `offline_exp`), single-use `FOR UPDATE` refresh token rotation (180d sliding window), atomic `ClaimPasswordResetAttempt` (`MaxResetAttempts = 5`, 30m TTL, 8-char unambiguous codes via Resend HTTPS, STARTTLS SMTP, or dev-only `LogMailer`), O(1) LRU sliding-window rate limiting, rightmost non-private `X-Forwarded-For` IP extraction, and deadlock-free advisory-locked last-custodian & canonical-UUID self-demotion/self-disable guards.
     * Supports case-insensitive `VPRO_AUTH_BOOTSTRAP_ADMINS` promotion to `custodian` on registration and periodic expired-row pruning.
  2. **Desktop VPro Account Client, Verified Offline Tokens, Updated Edit-Lock Policy & CloudSync Role Guards (`app/internal/auth/{vpro_client.go,session_store.go,oidc.go,machine_id_*.go}`, `app/internal/vprocore/edit_lock.go`, `app/domainservices_context_{auth,cloud}.go`):**
     * Added `VPRO_AUTH_BASE_URL` / build-time `-ldflags` `DefaultAuthServerURL` (default `https://vpro.boostao.ca`; dev builds wired to `https://vpro.devl.boostao.ca`) and optional `VPRO_AUTH_PUBLIC_KEY` / `DefaultAuthPublicKey` pinning, with strict HTTPS-or-loopback + cross-origin redirect rejection and zero-exfiltration authoritative URL matching.
     * Cryptographically verifies persisted Ed25519 JWTs locally against an external per-machine identity (`<configDir>/machine_id` `0600` seed + OS machine UUID) so copied `auth_session.json` files fail closed, serializes single-use refresh rotation (`refreshMu`), memoizes hot-path `CachedSessionSummary()` verification, and falls back seamlessly to verified offline access (with 20s transport-error backoff) while failing closed immediately when an account is disabled or revoked (`401`/`403`).
     * **Settled Edit-Lock & Role Policy (3 Canonical Roles):** Unsigned desktop sessions remain locked by default. All signed-in roles (`viewer` / *Read-only*, `contributor` / *Staging (3-way merge)*, legacy `regional_ecologist`, and `custodian` / *Direct Edit & Admin*) unlock editing on **local working projects**; `viewer` remains read-only on `BECMaster` and cannot push to staging; `contributor` unlocks `SubmitProjectToStaging`; **`custodian` alone** unlocks direct `BECMaster` edits, cloud schema/standards/merge/snapshot RPCs, and Custodian user administration (`RegisterAccount`, `SignInWithPassword`, `RequestPasswordReset`, `ConfirmPasswordReset`, `ListAuthUsers`, `UpdateAuthUserRole`, `SetAuthUserDisabled` on `ContextService`, preserving strictly 12 Wails services). Legacy BC Gov OIDC remains available when `VPRO_OIDC_CLIENT_ID` is configured; Dev Evaluation fallback is strictly restricted to non-production builds when neither VPro Account auth nor OIDC is configured.
  3. **Shared Desktop + Web Account Modal & Custodian Users & Roles Admin UI (`app/frontend/src/shell/AuthSignInModal.svelte`, `app/frontend/src/admin/{AuthUsersAdminPanel,CloudSyncAuthPanel}.svelte`, `app/frontend/src/web/{webAuthClient.ts,WebBECMasterExplorer.svelte}`):**
     * Rebuilt `AuthSignInModal.svelte` for both Desktop and Web with Sign In, Create Account (>=10 chars), 2-step Reset Password (8-char code), profile/permission cards, Online/Offline status, and a Custodian **Users & Roles** tab (also surfaced in `CloudSyncAuthPanel.svelte` and the `vpro-web` topbar slide-over drawer when `authEnabled` is true) with generation-fenced async mutations and self-demotion/self-disable guards.
  4. **Hybrid `BC_BGC_v13_26` Live Vector Tiles, Local SQLite MBTiles Cache & Offline PIP Fallback (`app/internal/spatial/{bgc_tile_cache.go,pmtilesserver.go,pip.go,spatial_suggest.go}`, `app/domainservices_spatial.go`, `app/frontend/src/spatial/`, `app/frontend/src/web/WebMapCanvas.svelte`):**
     * Streams official `BC_BGC_v13_26` tiles (`https://tileserver.thebeczone.ca/data/BC_BGC_v13_26/{z}/{x}/{y}.pbf`): Desktop proxies via `/bgc-tiles/{z}/{x}/{y}.pbf` into a local WAL SQLite MBTiles cache (`<dataDir>/maps/bgc-v13-26-cache.sqlite`, singleflight deduplicated, generation-fenced `Clear()`, redirect SSRF/downgrade protection, covering stats index, soft 25,000-tile LRU ceiling keeping `z5..z9` overview pinned); Web Explorer streams directly via HTTPS (`z5..z17`) with explicit local `PMTiles` fallback.
     * Added `GetBGCTileCacheStatus`, `PreCacheBGCOverview` (BC `z5..z9`), `PreCacheBGCArea` (viewport up to `z12`, 2,500-tile safety cap), and `ClearBGCTileCache` on `SpatialService`, offline cached-MVT Point-in-Polygon attribution fallback (`ParseBGCUnitCode`, `MaxCachedZoom()` fast-path) when full-res `bc-bgc-v13.pmtiles` is absent, hover/click BGC polygon inspection across Desktop and Web, and a plain-language **Live BGC v13 Map & Offline Cache** panel in `SpatialMapLayersSyncTab.svelte`.
* **Consequences:**
  * Evaluators and field ecologists can self-register immediately against `vpro.devl.boostao.ca` (dev) or `vpro.boostao.ca` (prod), work offline in the field for up to 365 days on verified Ed25519 tokens, and cache only the BC overview + fieldwork area BGC tiles they need without downloading monolithic archives.
  * Custodians manage Staging and Direct Edit permissions in-app (Desktop or Web) without DBA intervention, while `vpro-web` remains strictly read-only for `BECMaster` data (`306` allowlisted RO RPCs unchanged; all 11 new desktop-only auth and BGC tile cache RPCs return `403 Forbidden` on `/api/rpc/`).

---

### D-18: Unified VPro Account Auth & Isolated HTTPS Cloud Sync Gateway (`vpro-sync`, `/api/cloud/v1/*`) Across Desktop, Web & R (2026-12-04)
* **Status:** **Accepted & Implemented (`2026-12-04`)**
* **Owner / Sign-Off:** Will MacKenzie & Kiri Daust (B.C. Ministry of Forests BEC Program) — feedback from `dev-20261204-r17` highlighted that signing into a VPro Account did not yet authenticate Cloud `BECMaster` Sync; approved unified VPro Account authentication hiding PostgreSQL connection details behind an HTTPS gateway across Desktop, Web, and R.
* **Context:** Prior to `D-18`, Desktop (`app/internal/cloudsync`) and R (`r/R/cloud_*.R`) connected directly to PostgreSQL over TCP `5432` using manual `becmaster.env` credentials and performed `USysSppAttributes.RedBlueList` rare-plant coordinate truncation client-side. Direct PostgreSQL credentials risked exposing raw SQL access past rare-plant redaction, failed behind government firewalls blocking TCP `5432`, required `RPostgres`/`libpq` for R users, and forced users to manage separate credentials after already signing into their VPro Account.
* **Evidence & Settled Architecture:**
  1. **Isolated Headless Cloud Sync Gateway (`app/cmd/vpro-sync/`, `app/internal/cloudgateway/`, `app/internal/cloudsync/{server_ops,server_standards,server_subset,server_queries,server_staging,server_admin,compliance_layer1}.go`, `deploy/vpro-web/`):**
     * Runs as a dedicated headless container (`vpro-sync`, `:8081`, UID `10001`, `read_only: true`, disk-backed `vpro_sync_tmp:/tmp/vpro-sync` volume with startup stale-file sweep) behind Caddy (`/api/cloud/* -> vpro-sync:8081` with `flush_interval -1` for streaming `.db.gz` downloads), keeping `vpro-web` strictly read-only with **zero `BECMaster` PostgreSQL credentials**.
     * **Zero-Private-Key Verification & Live `auth.users` RBAC:** `vpro-sync` never receives `VPRO_AUTH_SIGNING_KEY`; it verifies `Authorization: Bearer <Ed25519 JWT>` via `VPRO_AUTH_PUBLIC_KEY` or lock-free cached `VPRO_AUTH_PUBLIC_KEY_URL` (`http://vpro-web:8080/api/auth/public-key` with separate `refreshMu` `kid`-rotation refresh) and checks live `auth.users` (`id`, `email`, `display_name`, `role`, `disabled`) over a dedicated read-only pool (`VPRO_AUTH_RO_PG_DSN`, `MaxConns = 2`, zero DDL). Live `role` (`viewer` | `contributor` [normalizing legacy `regional_ecologist`] | `custodian`) governs every request immediately; disabled accounts return `403 account_disabled`.
     * **Bounded VPC PostgreSQL Pools, Server-Side Compliance & Unbypassable Redaction:** Connects over private DigitalOcean VPC (`default-tor1`, TLS required on non-loopback hosts checking `hostaddr` + all `Fallbacks`) with `VPRO_CLOUD_PG_CONTRIB_DSN` (`MaxConns <= 4`) and optional `VPRO_CLOUD_PG_CUSTODIAN_DSN` (`MaxConns <= 2`, total `<= 6` protecting shared `cciss-postgres`, plus a cap-2 semaphore on dedicated connections). Enforces fail-closed `USysSppAttributes.RedBlueList` rare-plant truncation (`0.1°` / `10,000 m`, `503 redaction_metadata_missing` if metadata absent/empty) and mandatory `becmaster.download_log` recording unconditionally server-side for non-custodians; runs server-side VP08 Layer-1 compliance validation directly against uploaded staging SQLite `tmpPath` (`compliance_layer1.go`, stripping non-custodian `CustodianOverride`); and caps JSON query responses (`10k` env / `100k` veg / `50k` soil, directing full checkouts to `/subset/pull`), `UserSpeciesManifest` batches (`5,000` max via `ANY($1)`), and gzip decompression (`io.LimitReader`).
     * **Frozen `/api/cloud/v1/*` Surface (22 endpoints):** `/status`, `/standards/{current,current/vlists.db.gz,tables/{table},releases}`, `/subset/{preview,pull}`, `/query/{env,veg,soil,audit}`, `/staging/submissions` (`POST`/`GET`/`GET {id}`/`POST {id}/reject` [contributor-own or custodian-any]/`POST {id}/merge-preview`/`POST {id}/merge`), `/snapshots` (`GET`/`POST`), `/audit/verify`, and `/admin/{download-log,bootstrap,seed-baseline}`.
  2. **Desktop Unified HTTP `CloudTransport` & Simplified Cloud Sync UI (`app/internal/auth/vpro_token.go`, `app/internal/cloudsync/{config.go,config_conn.go,http_transport.go,http_transport_standards.go,http_transport_staging.go}`, `app/domainservices_context_cloud.go`, `app/frontend/src/admin/CloudSync*.svelte`):**
     * Injects `auth.Manager.CloudTokenProvider()` via the Layer-3 seam into `cloudsync.Manager` (preserving zero Layer-2 sibling imports). Whenever signed into a VPro Account without an explicit Direct PG session override, `CloudConfigStatus` auto-selects `transportMode: "vpro_account"`, routes all Cloud Sync RPCs over HTTPS `443` with single-flight `401` refresh + automatic retry, same-origin redirect guards, SHA-256 verification on streamed `.db.gz` standards/subsets, and multipart `.db.gz` uploads (`TestCloudGatewayAndDesktopClientEndToEnd`).
     * `CloudSyncAuthPanel.svelte` displays the active VPro Account server and live role, auto-defaults Custodian role mode, and tucks `Session Credential Override` / `becmaster.env` under collapsed **Advanced: Direct PostgreSQL Connection**.
  3. **Headless R SDK Unified Auth & Cloud HTTP Transport (`r/R/cloud_auth.R`, `r/R/cloud_auth_session.R`, `r/R/cloud_http_client.R`, `r/R/cloud_*.R`, `r/DESCRIPTION`):**
     * Added `vpro_login()`, `vpro_logout()`, and `vpro_auth_status()` (bringing `r/NAMESPACE` to `92` exports and `44` S3 methods across `64` cohesive `r/R/*.R` modules following the `2026-12-05` maintenance splits), storing R sessions in `<vpro_config_dir()>/r_auth_session.json` (`0600`, strictly separate from Desktop's `auth_session.json` so single-use refresh rotation never races Desktop; optional read-only reuse of Desktop's still-valid `"vpro_account"` access token).
     * Extended `vpro_master_connect(mode = c("auto", "cloud", "pg"))` so all 21 `vpro_master_*()` / `vpro_staging_*()` functions work over HTTPS via optional `curl` in `Suggests` with **zero `RPostgres` / `libpq` dependency** in cloud mode while retaining direct PostgreSQL fallback.
  4. **Deck.gl Patch Lockstep Guard *(superseded by `D-19` `@deck.gl/*` removal)*, P0–P2 Security Hardening & Fuzz Coverage (`app/frontend/package.json`, `scripts/check-dep-lockstep.py`):**
     * Pinned required peer `@deck.gl/core` directly alongside `@deck.gl/layers` and `@deck.gl/mapbox` (`^9.4.2`) and extended `check-dep-lockstep.py` across `.github/workflows/*.y*ml` and `.github/actions/*/action.y*ml` to enforce exact semver/toolchain lockstep and prevent WebGL2/WebGPU shaderlib skew (`project_globe_billboard_clipspace` / `project_globe_is_occluded`).
     * Completed `2026-12-05` P0–P2 hardening across `cloudsync`, `cloudgateway`, `authserver` (constant-time Argon2id + async `/api/auth/forgot-password`), `cmd/vpro-web` (`HEAD`-safe `ServeDownload`), `interchange` (TurboVeg nil-resolver guard, streaming SHA-256, `fkRows.Err()`, finite-float & XML size/depth caps), `accessreader` (CGO bounds & UTF-8/NUL checks), and `deploy/vpro-web/` (`sync-snapshot.sh` tar link rejection + `--no-same-owner --no-same-permissions`, `deploy-remote.sh` dedup, `VPRO_WEB_PMTILES_CDN_BASE_URL` & Go env parity), backed by `7` Go `Fuzz*` targets.
* **Consequences:**
  * Ecologists and Custodians sign in once with their VPro Account across Desktop, Web, and R (`vpro_login()`) and use Cloud `BECMaster` Sync over HTTPS `443` with zero `becmaster.env` files, zero exposed PostgreSQL credentials, and unbypassable server-side rare-plant redaction.
  * Deployments without `VPRO_CLOUD_PG_CONTRIB_DSN` keep `vpro-sync` in healthy idle mode (`503 service_unavailable` on `/api/cloud/*`) with zero impact on `vpro-web` or non-VPro databases on `cciss-postgres`.

---

### D-19: Unified Full-Bleed MapLibre v6 + Terra Draw Maps Overhaul, 2-Tier BGC Stack, Go Tile LRU Caches & Multi-Shape Web Polygon Filtering (2026-12-06)
* **Status:** **Accepted & Implemented (`2026-12-06`)**
* **Owner / Sign-Off:** VPro Engineering / B.C. Ministry of Forests BEC Program — unified Desktop (`GeospatialWorkbench`) and Web (`WebBECMasterExplorer` / `WebMapCanvas`) onto one full-bleed BC Gov GIS workstation engine and overlay kit.
* **Context:** Previously Desktop and Web maintained separate map renderers (`@deck.gl/*` on Desktop adding a second WebGL context and shaderlib lockstep fragility; bespoke drag-box-only canvas on Web), called `map.setStyle()` on every basemap/overlay toggle (causing blank flashes and dropped draw state), lost live `BC_BGC_v13_26` visibility below `z5`, stacked banners/legends/download cards that constrained map real estate, and limited Web spatial selection to axis-aligned bounding boxes.
* **Evidence & Settled Architecture:**
  1. **Backend Tile LRU Acceleration & Multi-Shape OR-Union Polygon Filtering (`app/internal/spatial/{bgc_tile_cache.go,bgc_tile_cache_fetch.go,bcproxy.go,becmaster_filter.go,becmaster_filter_exec.go}`, `app/cmd/vpro-web/becmaster_http.go`):**
     * Added bounded thread-safe in-memory LRU caches in front of `BGCTileCache` SQLite reads (`1024` tiles / `32 MiB`, strictly monotonic generation invalidation on `Clear()`, `MaxIdleConnsPerHost = 16`) and `BCGovProxy` (`512` entries / `32 MiB`, `30m` TTL + singleflight deduplication across BC Gov Topo `basemap/`, BC Roads & FSRs `roads/`, and OpenMaps `wms/`).
     * Extended `BECMasterFilterRequest` with `mode: "polygon"`, `polygon`, and `polygons` (`[][][2]float64`) implementing OR-union ray-casting point-in-polygon matching while preserving full `mode: "bbox"` backward compatibility.
  2. **Unified Zero-`setStyle()` MapLibre v6 Engine, 2-Tier `z3..z17` BGC Stack & Offline SDF Glyphs (`app/frontend/src/spatial/engine/{engineKit,mapEngine,mapStyleBuilder,plotLayers,mapPrefs,nad83Utm}.ts`, `app/frontend/src/spatial/geospatialBasemaps.ts`, `app/frontend/public/glyphs/`):**
     * Removed `@deck.gl/core`, `@deck.gl/layers`, `@deck.gl/mapbox`, and `@luma.gl/*` completely; replaced with native MapLibre GL JS v6 GPU circle/line/symbol plot & UTM vector layers (`plotLayers.ts`) with decoupled GeoJSON uploads, toggleable smart clustering, Color-By (`Status`/`BEC Zone`/`Site Unit`), and overlapping-plot click queries for stacked / 10 km-redacted cells.
     * Built a seamless 2-tier BGC stack (`bc-overview.pmtiles` `z3..z5` instant first paint + automatic `z0..z22` offline fallback handing off to live/cached `BC_BGC_v13_26` `z5..z17` Web / `z5..z14` Desktop, `minZoom: 3`) backed by bundled offline Basic Latin SDF glyphs (`VPro-Sans-Regular` & `VPro-Sans-Bold`, `0-255.pbf`) for on-map BGC unit labels and cluster counts.
     * Upgraded zero-key, zero-watermark basemap lineup (`esri-hybrid` default online / `offline-neutral` offline, `bc-gov-topo`, `esri-topo`, `Esri World Streets`, `Esri Light/Dark Gray Canvas` with reference labels, `satellite`, optional custom/Google — preserving saved legacy basemap IDs), added toggleable BC Roads & FSRs, zero-`setStyle()` incremental basemap/overlay swapping, persisted preferences (`vpro.map.prefs.v1`), and exact 6th-order NAD83/GRS80 Transverse Mercator projection + DD/UTM coordinate parser.
  3. **Terra Draw Interactive Suite & Geodesic Metrics (`app/frontend/src/spatial/draw/{drawKit,mapDrawController,geometryMetrics}.ts`):**
     * Integrated `terra-draw` (`^1.40.0`) + `terra-draw-maplibre-gl-adapter` (`^1.5.0`) supporting `select`, `rectangle`, `polygon`, `freehand` (lasso), `circle`, `linestring` (measure), and `point` (drop pin) with undo/redo, keyboard shortcuts (`Esc` honoring `defaultPrevented`, `Delete`, `Ctrl+Z`, `Space` temporary pan), `style.load` re-attach, Chamberlain-Duquette spherical area, Haversine distance/radius, strict axis-aligned rectangle detection, and OR-union client-side plot matching.
  4. **Full-Bleed `SharedMapStage` & VPro Overlay Kit Across Desktop and Web (`app/frontend/src/spatial/{SharedMapStage.svelte,sharedMapStageHelpers.ts,sharedMapStageRuntime.ts,overlays/*}`, `app/frontend/src/styles/vpro-map-overlays.css`, `GeospatialWorkbench.svelte`, `WebBECMasterExplorer.svelte`, `WebMapCanvas.svelte`):**
     * Replaced legacy `GeospatialMapStage`, `SpatialWorkbenchHeader`, and `SpatialMapLegend` with unified 100% full-bleed `SharedMapStage.svelte` featuring VPro-styled floating `MapSearchJumpBar`, `MapDrawToolbar` + live HUD pill, `MapLayersPopover`, `MapNavCluster` (with Fullscreen / `.vmo-stage-zen` fallback), `MapHudStatusStrip` + `MapLegendPopover`, native hover tooltips, `MapOverlapPickerPopup`, and `MapPinCardPopup` (with Desktop `SuggestSpatialAttributes` Ecosection/District/NTS enrichment).
     * **Desktop:** `.content--fullbleed` shell view with auto-collapsed Work Space sidebar on entering Map, silent background BC `z5..z6` BGC cache warm when online & empty, and a collapsible floating right VPro icon rail + 360 px tool sheet (`Plot Inspector`, `AOI -> SU`, `Coordinate & BGC Stamp`, `Offline Sync & Settings`, `Export .gpkg`).
     * **Web:** 100% full-bleed map canvas with floating collapsible Filter drawer (`>= 1200px` open / `< 1200px` pill), exact multi-shape Polygon/Circle/Lasso/BBox controls & 1,200-char capped URL state, and a compact floating bottom Download Dock (`WebDownloadCard.svelte`) with upward `OGL-BC` Licence & Citation popover.
* **Consequences:**
  * Eliminates the second WebGL context and `@deck.gl/*` bundle/shaderlib overhead, removes all basemap/overlay flicker, keeps BGC coverage continuous from `z3` through `z17`, and delivers identical BC Gov GIS workstation ergonomics across Desktop and Web.

---

### D-20: December 11, 2026 Client Walkthrough & VPro 2.1.0 Overhaul Sign-Off (2026-12-11)
* **Status:** **Accepted & Implemented (`2026-12-11`); 3 Follow-Up Specs Deferred Pending Client Inputs**
* **Owner / Sign-Off:** Will MacKenzie (B.C. Ministry of Forests BEC Program) & Bruno Tremblay (BooSTAO) — live Windows 11 walkthrough of `v2.1.1-dev` against `SIBEC_All_2026` (`7,102` plots), `Sample.db`, `Alpine2023`, and `Test.db`.
* **Context:** Hands-on client testing identified 6 critical data/UX blockers and 15 workflow friction points across legacy Access import (`_TreePlot`/`_Trees` mensuration and standalone `*_SU` attach), Classic FS882 paper-card fidelity and editable library comboboxes, active-view preservation and Back/Forward navigation, Flat SU tabular editing with Excel import, Map layer/label reliability and KML relocation, User Settings (`System.DataDir` and `System.RExeLocation`), and an in-app beta-tester feedback loop.
* **Evidence & Settled Decisions:**
  1. **Full Access Mensuration (`_TreePlot`/`_Trees`), Standalone `*_SU`/`*_Hierarchy` Attach & R Mensuration Readers:**
     * Wired `_TreePlot` (`26` cols) and `_Trees` (`43` cols) streaming discovery and import into `InspectAccessDatabase`, `ImportAccessProject`, `ImportAccessStandaloneMensuration`, and `projectops` (`SaveProjectAs`, `ExportSplinterProject`, `CompareProjects`, 3-way `Merge`), verified on `SIBEC_Vpro_test.accdb` (`40` `_TreePlot` + `65` `_Trees` rows).
     * Decoupled `ContextService.InspectAttachableFile` / `AttachWorkspaceResource` from requiring `*_Env` so standalone `*_SU` and `*_Hierarchy` Access files convert and attach directly (`ImportAccessStandaloneSU`, `ImportAccessStandaloneHierarchy`, case-insensitive `CutTableSuffixFold`).
     * Added read-only WAL-safe R SDK readers `vpro_read_mensuration()`, `vpro_tree_plot()`, and `vpro_trees()` (`r/R/read_mensuration.R`, `print`/`as_tibble` S3 methods for `vpro_mensuration`), advancing `r/NAMESPACE` to **`95` exports** and **`46` S3 methods** across **`65`** cohesive `r/R/*.R` modules.
  2. **FS882 Classic Paper-Card Fidelity, Editable `LibraryCombobox`, `USysAllSpecs` Lookup, On-Demand Review Plots & SIVI Field Card:**
     * Defaulted FS882 (and project switches) to Record `1` whenever plots exist instead of blank `PLOT: (New)`, defaulted Side-by-Side to `Card 1: Site` + `Card 3: Vegetation`, consolidated Card 1 into 2 paper chunks with `Entered By`/`Admin Check`/`Office Notes` at the bottom, fixed sticky Record bar scroll bleed, normalized `YYYY-MM-DD` date and `<= 6`-decimal coordinate display, and restored Access constraints (6-digit UTM Easting, 7-digit UTM Northing, UTM Zone `1–60`, UTF-16 length caps bypassing unchanged historical records).
     * Built reusable viewport-aware `LibraryCombobox.svelte` across Card 1 & Card 2 coded fields (showing short code only in the closed input and `code — description` in the open popup while permitting intentional non-standard free-text codes) and a shared hoisted `USysAllSpecs` species lookup popup on Card 3 with read-only italicized botanical names.
     * Converted continuous per-keystroke `LMH25 (2023)` diagnostics into on-demand **`Review Plot`** / **`Review Plots`** (`LMH25ReviewDrawer.svelte`) so partial field plots save without friction; upgraded SIVI (`FS1333`) with a Field Card / Compact Table layout toggle.
  3. **Navigation Architecture, Top-Level `SU / Hierarchy`, Flat SU Table, Compact Datasheet & Standalone Project Metadata:**
     * Moved `Work Space` toggle beside `Forms` on the nav bar, moved VPro Account sign-in into the top header bar, promoted **`SU / Hierarchy`** to a top-level tab, preserved active view on Project/SU/Hierarchy context switches, added Back/Forward view history (`Alt+[` / `Alt+]`) + bidirectional `Go to Map` $\leftrightarrow$ `FS882`, fixed `Reports -> Hierarchy Table` sync, and removed retired `[2-Page]` entries from Quick Jump (`Ctrl+K`).
     * Added inline `+ Add Site Unit` + context menu in `SU -> Plots Tree`, a virtualized 2-column **`Flat SU Table`** (`PlotNumber | SiteUnit`) with TSV Cut/Copy/Paste and zero-dependency `.xlsx`/`.csv`/`.tsv` import preserving leading-zero `PlotNumber`s, a persisted Compact/Ultra-Compact/Comfortable density switcher + spreadsheet Cut/Copy/Paste on `UniversalDatasheetGrid`, and unblocked standalone `Project Metadata` (eliminating the `"Requires clean, unlocked open plot"` gate and false `Draft Unsaved` trap).
  4. **Map DRA Roads WMS Proxy, `z8+` BGC Labels, Deduplicated Live-BGC Notice, Inline Site+Veg Summary & 1-Step Map KML Export:**
     * Replaced opaque ArcGIS roads on `/maps/bc-proxy/roads/{z}/{y}/{x}` with transparent PNG BC OpenMaps DRA WMS (`pub:WHSE_BASEMAPPING.DRA_DGTL_ROAD_ATLAS_MPAR_SP`, EPSG:3857) + bounded retry/backoff, raised `BGC_LABELS_MIN_ZOOM` to `8`, deduplicated the live-BGC notice with an inline `Retry` control, added inline Site+Veg quick plot summary (`GetPlotBundle`) in Plot Inspector, and moved 1-step SU/Project-scoped Google Earth KML export (with native OS Save dialog and `Export & Open in Google Earth` via `OpenFileWithOSDefault`) into Map Export.
  5. **User Settings (`System.DataDir` Go $\leftrightarrow$ R Parity & R Discovery) & Direct-to-GitHub Beta Feedback Loop:**
     * Added `UserSettingsModal.svelte` backed by `LifecycleService` (`GetUserSettings`, `SaveUserSettings`, `DetectRscriptPath`, `TestRscriptPath`, `ChooseDirectory`, `OpenFileInDefaultApp`/`OpenFileWithOSDefault` — preserving strictly **12 Wails services**), storing `System.DataDir` (shared identically by Go `sqlutil.UserDataDir()` and R `vpro_data_dir()` below env/option overrides) and `System.RExeLocation` (with Windows `%LOCALAPPDATA%\Programs\R` auto-discovery) in `config.yml`.
     * Shipped a privacy-safe Direct-to-GitHub Feedback modal across Desktop (`ShellChromeHeader`, `Help` menu, `CommandPalette`, `AboutVProModal`), Web Explorer (`[data-web-feedback-button]`), and Portal (`site/`), targeting `01-field-entry-and-access-parity.yml` / `04-roadmap-feature-proposal.yml` with `AboutInfo.os/arch`, optional screenshot capture & browser dictation, offline Markdown copy, and fail-closed PII/path/coordinate/PlotNumber redaction.
  6. **Go & Frontend Performance Optimizations:**
     * Replaced index-bypassing `typeof(...)` predicates with `ExactTextPlotPredicate`, tuned SQLite connection PRAGMAs (`cache_size=-32768`, `temp_store=MEMORY`, `mmap_size=268435456`, WAL `synchronous=NORMAL`), added single-query `ListPlotCatalog` (`20.7×` faster), `ListAllPlotNumbers` (`128×` faster, allowlisted on `vpro-web` bringing total RO RPCs to `308`), atomic single-tx `CopyPlot` (`4.4×` faster), single cold-boot `NewPMTilesAttributor`, Vite compile-time `__VPRO_WEB_READONLY__` tree-shaking of `web/*` out of Desktop `dist/`, virtualized `SynthesisMatrixTab`, and numeric `Order` Column C polish in Summary Vegetation Excel exports.
* **Deferred / Pending Client Follow-Up Items:**
  * **Hierarchy Table Source & Schema Redesign (`D-08` / Dec 11 `#7`):** Deferred at Will's request until BEC finalizes the updated Hierarchy table definition and source.
  * **Project Metadata `Project ID` + `Campaign` + `Standards` Split (Dec 11 `#27`):** Will MacKenzie and Deborah Obrist to supply a written schema specification before any `VP09` metadata split.
  * **Updated Provincial `Sample.db` & Classic PDF User Manual (Dec 11 `#24`, `#31`):** BC BEC Program to provide a cleaner provincial sample dataset and the legacy "How to use VPro" manual as source material for a classic PDF + in-app User Guide.
* **Consequences:**
  * Resolves all 6 P0 blockers and 15 P1 UX friction items from the December 11 walkthrough across Desktop, R SDK, Web Explorer, and Portal while preserving 100% `VP08` compatibility, strictly 12 Wails services, and hermetic CI (`0E/0W/0N` R check).

---

### D-21: 2004 `VProXP_Userguide.pdf` Ingestion, 50 F1 Field Cards, 8 Guided Tours & Option C VProXP Parity (2026-12-12)
* **Status:** **Accepted & Implemented (`2026-12-12`); Standalone PDF User Manual Deferred Pending Client Inputs**
* **Owner / Sign-Off:** VPro Engineering / B.C. Ministry of Forests BEC Program (standalone PDF manual held pending Will MacKenzie & Deborah Obrist's written Project ID & Standards metadata specification from `D-20`).
* **Context:** Following `D-20` and a forensic pass over the 2004 `VProXP_Userguide.pdf` manual alongside the `Boostao/vpro` desktop/R parity audit, two high-value gaps remained: (1) distilling legacy VProXP guidance (the Three Golden Rules, Report Codes & Formulas, end-to-end `Sample.db` classification workflow, and complete `VP08` table field coverage) into offline-first interactive F1 help and R vignettes, and (2) closing the six remaining Option C VProXP workflow parity gaps across Desktop (`app/`), Web Explorer (`vpro-web`), and user documentation (`docs-src/`).
* **Evidence & Settled Decisions:**
  1. **`VProXP_Userguide.pdf` Distillation, 50 F1 Field Cards, 8 Guided Tours & Refreshed R Vignettes (`31475923`, `5e7504a1`, `d930c411`):**
     * Distilled the 2004 `VProXP_Userguide.pdf` into **7 section-anchored offline F1 User Guides (`31` sections)** in `docs-src/guides.json`—covering VPro 64 migration (`VPro 64 -> 2.0 Quick Locator` and `The Three Golden Rules`), Appendix 1 Report Codes & Formulas (`Lifeform 0–13`, `Layer 01–10`/`05a–05c`, `Presence I–V`, Domin-Krajina `Significance`, `Prominence 1–5`, `Goldstream 0–6`), Option C workflows, and a 7-step worked `Sample.db` classification tutorial.
     * Expanded `docs-src/lmh25_fields.json` from `26` to **`50` LMH25 & VP08 F1 field cards** (adding Admin, Other, Metadata, Audit, Mensuration, SIVI, and Wetland organic soil horizon cards alongside Site, Soil, and Vegetation) plus `3` interactive decision keys.
     * Shipped **8 interactive tours** (`4` core tours + `4` 60-second screen-aware task micro-tours) in `docs-src/tours.json` with bidirectional Guide $\leftrightarrow$ Tour deep-linking (`tourTarget`/`guideTarget`), compiled via `scripts/build-docs-src.mjs` into `app/resources/help_bundle.json` and `site/dist`.
     * Refreshed R SDK vignettes (`r/vignettes/vpro-rosetta-stone.Rmd`, `r/vignettes/getting-started-with-vpro.Rmd`, `r/NEWS.md`, maintaining `95` exports in `r/NAMESPACE`) with current VPro 2.0 navigation, `vpro_read_mensuration()` and shared `vpro_data_dir()` examples, and BEC report code cutoffs.
     * **Explicit Deferral:** Publishing a standalone printable PDF User Manual remains explicitly deferred pending Deborah Obrist and Will MacKenzie's written Project ID & Standards metadata notes (`D-20`) and refreshed provincial `Sample.db` so a frozen PDF does not immediately drift.
  2. **6-Table Desktop Plot Profiling Matching R SDK (`61acf72f`, `app/internal/classification/projectprofile*.go`):**
     * Extended Desktop Plot Profiling (`_Profile`, `ListProjectPlotProfileChoices`, rule validation, and SQL evaluation) from 3 tables (`Env`, `Veg`, `Lump`) to all **6 project tables** (`Env`, `Veg`, `Lump`, `Humus` [`SoilHumus`], `Mineral` [`SoilMineral`], `Admin`), matching the R SDK while preserving `Add`/`Common`/`Subtract` set algebra, `Like`/`Not Like` wildcards, `= NULL` absence, and ACE fixed-decimal cover calibration.
  3. **`USysSppAttributes` Attribute-Query Bulk Lumping (`61acf72f`, `a2ab492e`, `app/internal/lumping/attribute_lump.go`, `app/domainservices_classification.go`):**
     * Added `ListSpeciesAttributeFields`, `ListSpeciesAttributeValues`, `PreviewAttributeLump` (all `3` allowlisted as Web RO `rpc`), and edit-lock-guarded `ApplyAttributeLump` (Desktop-only, HTTP `403` on Web) on `ClassificationService` to query provincial `VLists.USysSppAttributes` / `USysAllSpecs` (e.g., `Wetland_Ind`, `WeedStatus`, `Native`, `RedBlueList`, `Lifeform`), preview matches (with optional project-species scoping), and atomically populate `*_Lump` tables without mutating raw `<Project>_Veg`.
  4. **Hierarchy Bulk & Merge Operations Supporting Negative MS Access Random AutoNumber IDs (`61acf72f`, `a2ab492e`, `bce440de`, `app/internal/classification/hierarchyexplorer_bulk.go`):**
     * Added `SetHierarchyBreaksOnChildren` (toggle `~` breakpoints across direct children or recursive subtrees), `SaveHierarchyUnderNode` (`Save Hierarchy Under Break` into the active project or a standalone `.db` file), and `MergeHierarchyTables` (conflict-checked hierarchy merge with safe ID re-keying) on `ClassificationService`—all edit-lock-guarded and Desktop-only (HTTP `403` on Web).
     * Explicitly accepts negative signed 64-bit integer node IDs (`id != 0`, rejecting only `0`) across hierarchy bulk and merge operations so legacy MS Access `Random` AutoNumber `*_Hierarchy` IDs work without validation failures.
  5. **`Table of SUs with Plots` Report & Summary Vegetation Quick Options Parity (`bc6e3e36`, `a2ab492e`, `app/internal/envreport/sus_with_plots*.go`):**
     * Added `Table of SUs with Plots` (`BuildSUsWithPlotsReport`, `RenderSUsWithPlotsHTML`, and `ExportSUsWithPlotsWorkbook` on `EnvironmentReportService`—all `3` allowlisted on Web RO including download) resolving official `BECdb v13` / `VUser` unit names, optional modifier exclusions (`.support`, `.poor`, `.nudum`), unassigned-plot tracking, sandboxed HTML preview, and formatted `.xlsx` workbooks.
     * Completed Summary Vegetation Quick Options parity exposing inline **`Show: Class | Value`** and **`Use Constancy Format`** controls alongside compact VPro64 report defaults.
  6. **Explicit 2-Step Opt-In Bulk Photo Folder Importer (`Plot-1.jpg`) + Batch Undo & Strict Web Security Boundary (`bc6e3e36`, `a2ab492e`, `app/internal/pictures/bulk_import*.go`, `app/resources/web_rpc_allowlist.json`):**
     * Added Desktop-only `ScanBulkPhotoFolder` (read-only scan matching `PlotNumber-1.jpg`, `PlotNumber_1.jpg`, or `PlotNumber.jpg` against `<Project>_Env`, rejecting symlinks and path traversal, classifying matched/already-imported/unmatched files), `ImportBulkPhotos` (edit-lock-guarded atomic commit into `VPics.db :: tblVPics` with `__VPRO_BulkPhotoImportBatches` / `__VPRO_BulkPhotoImportIdentity` receipts), and `UndoBulkPhotoImport` (one-click atomic batch rollback) on `PictureService`.
     * **Preserved Single-Photo Guard (`app/internal/pictures/pictureimage.go:118`):** Single-photo preview/attach strictly retains its invariant refusing non-literal or inferred filenames (`"picture name is not literal text; no filename was inferred"`). Plot-number matching happens exclusively inside the explicit 2-step scan-then-confirm bulk folder workflow.
     * **Web Explorer Security Boundary (`314` Allowlisted RO RPCs):** Expanded `app/resources/web_rpc_allowlist.json` from `308` to **`314` read-only RPCs** (`236` `rpc`, `50` `prefs`, `28` `download` across `12` services: adding `ListSpeciesAttributeFields`, `ListSpeciesAttributeValues`, `PreviewAttributeLump`, `BuildSUsWithPlotsReport`, `RenderSUsWithPlotsHTML`, and `ExportSUsWithPlotsWorkbook`). Kept `ScanBulkPhotoFolder` (alongside `ImportBulkPhotos`, `UndoBulkPhotoImport`, `ApplyAttributeLump`, `SetHierarchyBreaksOnChildren`, `SaveHierarchyUnderNode`, and `MergeHierarchyTables`) strictly **blocked (`HTTP 403`)** on `vpro-web` so public web clients can never probe server filesystems.
* **Consequences:**
  * Closes the remaining Option C VProXP workflow parity gaps and distills the 2004 `VProXP_Userguide.pdf` into offline-first interactive help (`50` field cards, `7` guides, `8` tours) and refreshed R vignettes while maintaining strictly `12` Wails services, preserving `pictureimage.go:118`'s single-photo guard, keeping `ScanBulkPhotoFolder` blocked (`HTTP 403`) on `vpro-web`, and cleanly deferring a standalone PDF manual until BEC finalizes metadata standards.
