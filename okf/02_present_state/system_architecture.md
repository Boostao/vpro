---
title: "Present State System Architecture (app/, vpro-web, vpro-sync & r/)"
status: active
type: architecture
verified_at: "2026-12-13"
---

# Present State System Architecture (`Boostao/vpro`: `app/`, `vpro-web` & `r/`)

> **Navigation:** [Master Index](../index.md) | **Present State:** [Domain Model](./domain_model.md) · [Core Workflows](./core_workflows.md) · `System Architecture` · [Capability Matrix](./capability_matrix.md) · [Data Dictionary](./data_dictionary.md) · [Oracles](./oracles/DIAGNOSTIC_CLASSIFICATION.md) | **Playbooks:** [Desktop Engineering](../05_engineering_and_agents/desktop_app_engineering.md) · [R SDK Engineering](../05_engineering_and_agents/r_sdk_engineering.md) · [Web Read-Only Deployment](../05_engineering_and_agents/web_readonly_deployment.md)

---

## 1. Unified Monorepo Multi-Surface Topology (`Boostao/vpro`)

Following the October–November 2026 architectural qualification and November 2026 monorepo unification (`VproMailExchange` `0017`, `2026-10-02`; `archive/oct2026-parity-ledgers/CLIENT_SCOPE.md`; `98e214df`), VPro's production codebase lives in the unified **`Boostao/vpro`** monorepo as **three complementary, schema-compatible delivery surfaces** sharing an identical 7-database SQLite (`VP08`) family, `config.yml`, and PostgreSQL `BECMaster` contract:

1. **Primary Interactive Desktop Track — `app/` (`github.com/boostao/vpro/app`, `v2.1.0-preview`):** Cross-platform desktop workstation built on **Go `1.27.0` (`toolchain go1.27.4`)**, **Wails v3 (`v3.1.0`)**, **Svelte 5 (`^5.59.2`, Runes mode, Vite `__VPRO_WEB_READONLY__` tree-shaking of `web/*`)**, **MapLibre GL JS (`^6.20.0`) native GPU layers + Terra Draw (`^1.40.0` / `terra-draw-maplibre-gl-adapter` `^1.5.0`) + worker-native HTTP `/{archive}/{z}/{x}/{y}.pbf` PMTiles vector tiles (with `pmtiles` `^4.5.0` `206` fallback for external CDNs) + 2-tier `BC_BGC_v13_26` stack (`bc-overview.pmtiles` `z3..z5` + live/cached SQLite MBTiles `bgc-v13-26-cache.sqlite` with Go LRU caches & async non-blocking pruning, expanded `2048`-entry / `128 MiB` `bcproxy` DRA Roads WMS proxy with `ETag`/`304`, tuned MapLibre v6 tile cache, single-shot `deferEngineMount`, incremental `swapBgcSourceIncremental`, automatic `>1,000`-plot clustering, `z8+` BGC labels, 1-step Map KML export, inline Site+Veg quick plot summary & offline Latin SDF glyphs)**, **Tailwind CSS v4 (`^4.3.5`)**, **CGO SQLite (`github.com/mattn/go-sqlite3` `v1.14.53`, `WAL` mode with tuned PRAGMAs & `ExactTextPlotPredicate` index usage)**, **`pgx/v5` (`v5.13.0`)** (`app/internal/cloudsync`), **self-contained VPro Account auth (Ed25519 offline tokens + Custodian Users & Roles + optional BC Gov OIDC PKCE) & central edit-lock (`app/internal/auth/`, `app/internal/vprocore/edit_lock.go`)**, **User Settings (`config.yml` `System.DataDir` shared Go $\leftrightarrow$ R + `System.RExeLocation` with Windows `%LOCALAPPDATA%\Programs\R` discovery)**, **Direct-to-GitHub Feedback modal**, and an embedded C amalgamation of **`mdbtools` `1.0.1` (`libmdb`)** supporting full Access `_TreePlot`/`_Trees` mensuration import and standalone `*_SU`/`*_Hierarchy` attach across `windows`, `linux`, and `darwin` (`app/go.mod`, `app/frontend/package.json`, `app/internal/accessreader/reader.go`).
2. **Headless R Statistical & Companion SDK Track — `r/` (`vpro` `v2.1.0-preview` · `95` exports):** Clean-slate companion R package (`65` `r/R/*.R` files, `0` `>800L`, max `797L`, `95` exports, `46` S3 methods, `R >= 4.4.0`, zero Shiny/widgets, strict partial-match & `codetools` clean, `0E/0W/0N` tarball `R CMD check`, qualified on 71,567-plot `BECMaster`) executing concurrent read-only SQLite WAL queries alongside `app/` via `RSQLite`/`data.table`/optional `duckdb`, honoring shared `config.yml` `System.DataDir` overrides (`vpro_data_dir()`), providing tidy FS882 mensuration readers (`vpro_read_mensuration()`, `vpro_tree_plot()`, `vpro_trees()`), community matrices, multivariate BEC clustering, `sf` GeoPackage export, `LMH25 (2023)` pedon validation, `climr` normals & Ministry `aSMR` modelling, dual edatopic grids, BEC diagnostics, guarded candidate `*_SU` write-back, unified VPro Account sign-in (`vpro_login()`/`vpro_logout()`/`vpro_auth_status()`) + HTTPS `/api/cloud/v1/*` and direct PostgreSQL `BECMaster` cloud sync/staging/snapshots (`r/R/cloud_*.R`), and Quarto BEC ecosystem guides (`r/DESCRIPTION`, `r/NEWS.md`).
3. **Pure-HTTP Read-Only Web Server, Central Auth Host & Isolated Cloud Sync Gateway — `app/cmd/vpro-web`, `app/cmd/vpro-sync` & `app/cmd/vpro-snapshot` (`deploy/vpro-web/`):** Stateless, hardened services compiled with `-tags vpro_headless` (zero Wails v3, GTK/WebKit, or `accessreader` dependencies): `vpro-web` serves immutable `BECMaster` / `VP08` SQLite snapshots (`mode=ro&immutable=1`, `journal_mode=DELETE`, `0`-row `<Project>_Audit`, fail-closed `RedBlueList` coordinate redaction) through a concurrent **`ReadOnlyContextPool`**, a **Map-First `BEC_plots_Shiny`-aligned Web BECMaster Explorer** (serving worker-native `/pmtiles/{archive}/{z}/{x}/{y}.pbf` vector tiles with `Accept-Encoding` gzip negotiation, `Vary: Accept-Encoding`, and version-gated `immutable`/`must-revalidate` caching, plus live HTTPS `BC_BGC_v13_26` tiles from `tileserver.thebeczone.ca`, transparent DRA Roads WMS overlay, inline Site+Veg quick plot summary, Direct-to-GitHub Feedback modal & keyboard shortcuts, `PreviewCache` + `ETag`/`304` + `gzip`-accelerated `/api/becmaster/{filter-options,filter}` & `/api/becmaster/download`, `pmtilesManifest` in `/api/meta`, `immutable` `/glyphs/*` & `/fonts/*` static headers, `HEAD`-safe single-use `/api/downloads/*`, `VPRO_WEB_EXTERNAL_LINKS_JSON`, Classic FS882 Read-Only Card Drawer, OGL-BC licence & citation), an optional central **`/api/auth/*` account server** (`app/internal/authserver`, mounted when `VPRO_AUTH_PG_DSN` is set, managing PostgreSQL `auth` schema, Argon2id passwords, constant-time `/forgot-password`, Ed25519 JWTs, and Custodian Users & Roles), a strict **314-method read-only RPC allowlist** (`12` services: `236` `rpc`, `50` `prefs`, `28` `download`), the embedded Svelte 5 web SPA (`vite.web.config.ts`), and an optional semaphore-bounded read-only R/Quarto sidecar (`climr`/`vegclust`/Quarto); alongside **`vpro-sync`** (`app/cmd/vpro-sync`, `app/internal/cloudgateway`), a separate zero-private-key container routed by Caddy at `/api/cloud/*` providing the authenticated HTTPS Cloud `BECMaster` Sync Gateway (`/api/cloud/v1/*`, `D-18`) with live `auth.users` RBAC (`regional_ecologist -> contributor` normalized), server-side VP08 Layer-1 compliance validation on staging upload, forced non-custodian `download_log`, hard JSON query row caps, semaphore-bounded dedicated PG connections, unbypassable server-side rare-plant redaction, and `hostaddr` + `Fallbacks` remote PG TLS enforcement ([Section 5](#5-pure-http-read-only-web-server-appcmdvpro-web--appcmdvpro-snapshot), [Web Read-Only Deployment Runbook](../05_engineering_and_agents/web_readonly_deployment.md)).

```mermaid
flowchart TB
    subgraph Shared["Shared Local Persistence Contract"]
        CFG["config.yml + auth_session.json (0600)<br/>(Replaces HKCU\...\VPro64 Registry & Legacy JSON)"]
        FAM["7-DB Canonical SQLite Family<br/>VPro64.db, VLists.db (2026), VUser.db,<br/>VMetaData.db, VMessageBoard.db, VPics.db"]
        PROJ["User Project SQLite Files (<Project>.db, WAL Mode)<br/>8 VP08 Core Tables + optional _TreePlot/_Trees + *_SU/_Hierarchy/_Lump/_Profile"]
        MDB["Legacy MS Access (.mdb / .accdb)<br/>VP05, VP06, VP07, VP08 + 545 MB BECMaster"]
    end

    subgraph Desktop["Primary Desktop App: app/ (github.com/boostao/vpro/app · 4-Layer Go DAG + Wails v3)"]
        UI["Svelte 5 Runes Frontend (app/frontend · Vite 8 + Tailwind v4)<br/>Top-Level SU/Hierarchy · FS882 Comboboxes + SIVI Card · User Settings · GitHub Feedback · Full-Bleed Map"]
        IPC["Wails v3 Typed IPC Bridge (-ts -i)<br/>Strictly 12 Domain Services + Close Nonce + VPro Account Auth / OIDC & Central Edit Lock"]
        CTX["Dual-Connection SqliteContext (app/internal/vprocore)<br/>1) Pinned :memory: RO Coordinator + ProjectReadDB (4 conns, cached caps)<br/>2) Lazy rw+WAL ProjectDB Writer (FK=ON, busy_timeout=5000, edit_lock.go)"]
        CAT["2026 Embedded SHA-256 Read-Model Catalogues<br/>BECdb v13, BCPlantTaxonomy v19, LMH25 (2023), bc-overview.pmtiles + BGC Sync"]
        CGO["app/internal/accessreader + accessimport (Win/Linux/macOS)<br/>Vendored libmdb 1.0.1 + Orphan Quarantine + _TreePlot/_Trees Import"]
        EXP["Interchange & Cloud Sync (app/internal/interchange + cloudsync)<br/>VPro64 ODBC .db, TurboVeg 3 SQLite+XML, .gpkg, .rds, .xlsx, .pdf, .kml, HTTPS/PG BECMaster"]
    end

    subgraph HeadlessR["Headless R Companion SDK & Sidecar: r/ (vpro · 95 Exports · 65 Files)"]
        RSIDE["app/internal/rsidecar Out-of-Process Rscript Bridge"]
        RAPI["r/ — vpro R SDK (R >= 4.4 + RSQLite WAL / DuckDB / RPostgres)<br/>climr -> aSMR, vegclust, Dual Edatopic Grids, Cloud Sync & Quarto"]
    end

    subgraph WebServer["Read-Only Web Server: app/cmd/vpro-web & vpro-snapshot (-tags vpro_headless)"]
        SNAPCLI["cmd/vpro-snapshot (build & verify)<br/>Fail-Closed RedBlueList Redaction · 0-Row Audit · DELETE/VACUUM"]
        WHTTP["cmd/vpro-web (:8080 Public + 127.0.0.1:9090 Reload/Stats)<br/>Map-First Explorer · /api/becmaster/* · 314-Method RO Allowlist · Semaphores"]
        WPOOL["ReadOnlyContextPool (mode=ro&immutable=1)<br/>Keyed by (Dataset, SU, Hierarchy) · In-Memory Session Prefs"]
    end

    UI <-->|"JSON IPC ($state.snapshot)"| IPC
    IPC --> CTX
    IPC --> CAT
    IPC --> CGO
    IPC --> EXP
    IPC <-->|"Quoted Rscript CLI"| RSIDE
    RSIDE --> RAPI
    CTX <--> CFG
    CTX -->|"mode=ro (net/url escaped)"| FAM
    CTX <-->|"RO Snapshots + RW WAL Tx"| PROJ
    CGO -->|"Streaming Read + Orphan Quarantine"| MDB
    CGO -->|"Atomic os.Link VP08 .db"| PROJ
    RAPI <-->|"Concurrent WAL RO + Guarded *_SU"| PROJ
    RAPI --> FAM
    PROJ -->|"Offline Snapshot Build"| SNAPCLI
    SNAPCLI -->|"Immutable Bundle + manifest.json"| WPOOL
    WHTTP --> WPOOL
    WHTTP -->|"Bounded Semaphore (RO Guard)"| RSIDE
```

---

## 2. Verified Technology Stack (`Boostao/vpro` — `app/` `v2.1.0-preview`)

| Architectural Layer | Component / Module | Exact Version | Source Evidence |
|---|---|---|---|
| **Backend Language** | Go (`github.com/boostao/vpro/app`, `CGO_ENABLED=1`, `toolchain go1.27.4`) | `go 1.27.0` (`toolchain go1.27.4`) | `app/go.mod`, `.github/workflows/release.yml` |
| **Desktop Shell & IPC** | Wails v3 (`github.com/wailsapp/wails/v3` + `@wailsio/runtime`, `wails3 generate bindings -ts -i`) | `v3.1.0` | `app/go.mod`, `app/frontend/package.json` |
| **Primary SQL Engine** | CGO SQLite3 (`github.com/mattn/go-sqlite3`, `PRAGMA journal_mode = WAL`) | `v1.14.53` | `app/go.mod`, `app/internal/vprocore/sqlitecontext.go` |
| **Cloud `BECMaster` Driver** | Pure-Go PostgreSQL (`github.com/jackc/pgx/v5`, `pgxpool`, `CopyFrom`, `Batch`) | `v5.13.0` | `app/go.mod`, `app/internal/cloudsync/` |
| **Access Binary Reader** | Internal CGO `accessreader` wrapping vendored `mdbtools` (`libmdb`) on `linux \|\| windows \|\| darwin` | `1.0.1` (`-fvisibility=hidden`, Win `-static`) | `internal/accessreader/reader.go:1-16` |
| **Windows Native Shell/COM** | `github.com/go-ole/go-ole` (`IFileDialog` / `IShellItem` COM syscalls, balanced STA) | `v1.3.0` | `app/go.mod`, `app/internal/pictures/` |
| **Document, Auth & Interchange** | `excelize/v2` (`.xlsx`), `go-pdf/fpdf` + `LiberationSans` (`.pdf`), `golang.org/x/crypto` (Argon2id/Ed25519), `golang.org/x/text`, `go.yaml.in/yaml/v3` | `v2.11.1`, `v0.12.0`, `v0.60.0`, `v0.44.0`, `v3.0.6` | `app/go.mod`, `app/resources/fonts/`, `app/internal/auth/` |
| **Frontend & GIS Mapping** | Svelte 5 (`^5.59.2`), `typescript` (`~6.0.3`), `maplibre-gl` (`^6.20.0`), `terra-draw` (`^1.40.0`), `terra-draw-maplibre-gl-adapter` (`^1.5.0`), `pmtiles` (`^4.5.0`), offline Latin SDF glyphs | Svelte 5.59 + MapLibre 6.20 + Terra Draw 1.40 | `app/frontend/package.json`, `app/frontend/public/glyphs/` |
| **CSS, Fonts & Icons** | Tailwind CSS v4 (`@tailwindcss/vite`), `18` stylesheets (`vpro.css` & `workbenches.css` barrels + `13` modular `src/styles/*.css` incl. `vpro-map-overlays.css`, `0` `>750L`, max `697L`), `@lucide/svelte`, BC Sans WOFF2 (`site/`, `app/frontend/src/`) | `^4.3.5`, `^1.83.0` | `app/frontend/package.json`, `app/frontend/src/styles/`, `site/fonts/` |
| **Bundler, Static QA & Test Suites** | Vite 8 (`^8.4.0`), `svelte-check` (`^4.7.8`), Prettier (`^3.10.1`), Node `24+` single-pass `app/frontend/scripts/run-tests.mjs` (`235` `.test.cjs` suites + `13` modules in `app/frontend/tests/helpers/`), `91` Python script tests (`scripts/tests/`), Go tests (`785` `*_test.go`) + `7` `Fuzz*` targets, `staticcheck` (`0` warnings) & `govulncheck` (`0` vulnerabilities) | `^8.4.0` / Node `24+` | `app/frontend/package.json`, `.github/workflows/ci.yml`, `scripts/tests/` |

---

## 3. Backend Go 4-Layer Acyclic Architecture (`692` Production `.go` Files)

### 3.1 Startup Lifecycle, VPro Account Auth & Edit Lock, Non-Destructive Recovery & Guarded Window Close
Unlike legacy `VPro64.accdb`—which silently resets or crashes when linked `.accdb` paths move (`VPro64_forAI/Modules/V7mdlSplash.txt:70-137`)—`app/main.go` enforces deterministic startup, build-tier (`dev` | `alpha` | `release`), default edit-lock, and shutdown contracts:

1. **Startup, Single-Pass Spatial Init & Recovery Mode (`app/main.go`, `app/internal/lifecycle/{startupservice,settings,buildinfo}.go`):** Resolves `<UserConfigDir>/config.yml` and effective `UserDataDir()` (`VPRO_DATA_DIR` > `config.yml` `System.DataDir` > OS default, shared identically with R `vpro_data_dir()`), verifies SHA-256 hashes of all 6 support databases (`VPro64.db`, `VLists.db`, `VUser.db`, `VMetaData.db`, `VMessageBoard.db`, `VPics.db` in `databasefamily.go`), provisions `<dataDir>/readmodels/vlists-lookup.db` alongside the embedded reference `.db` read-models, constructs `PMTilesAttributor` strictly once on cold boot (`TestColdBootConstructsSinglePMTilesAttributor`), initializes `BGCTileCache` (`<dataDir>/maps/bgc-v13-26-cache.sqlite`), and opens `SQLiteProjectService`. If `config.yml`, a support database (e.g., `VUser.db`), or a configured external `.db` fails validation, `StartupService` enters non-destructive recovery mode (backing up corrupt `.db` files byte-for-byte before restoring clean seeds) so the user can relocate `.db` paths or materialize `Sample.db` **without overwriting `config.yml` without backup**.
2. **Self-Contained VPro Account Auth, Verified Offline Tokens & Central Edit Lock (`app/internal/auth/`, `app/internal/authserver/`, `app/internal/vprocore/edit_lock.go`, `app/domainservices_context_{auth,cloud}.go`):** Desktop starts with editing **locked by default** until the user signs in or creates a VPro account against the central `vpro-web` `/api/auth/*` server (`VPRO_AUTH_BASE_URL` or build-time `-ldflags` `DefaultAuthServerURL`, defaulting to `https://vpro.boostao.ca` in prod and `https://vpro.devl.boostao.ca` in dev; legacy BC Gov CSS OIDC PKCE remains available when `VPRO_OIDC_CLIENT_ID` is configured). Persisted Ed25519 JWTs (`<configDir>/auth_session.json` `0600`) are verified locally against an external per-machine identity (`<configDir>/machine_id` `0600` seed + OS machine UUID) and optional pinned public key (`VPRO_AUTH_PUBLIC_KEY` / `DefaultAuthPublicKey`), enabling offline fieldwork for up to 365 days while silently refreshing online (serialized via `refreshMu`, 20s transport-failure backoff, fail-closed on `401`/`403` revocation/disablement). `SetContextEditLockProvider` binds the verified cached session to `SqliteContext` so all Layer-2 mutations and CloudSync RPCs enforce the approved role model (`D-17`): unsigned sessions remain locked; all signed-in roles (`viewer`, `contributor`, legacy `regional_ecologist`, `custodian`) unlock local working-project edits; `contributor` unlocks staging (`SubmitProjectToStaging`); **`custodian` alone** edits `BECMaster`, executes cloud schema/standards/merge/snapshot RPCs, and manages users/roles. Dev-only evaluation sign-in is compiled out of production builds (`buildmode_production.go`) and strictly gated to `!accountAuthConfigured && !oidcConfigured`.
3. **Cryptographic Nonce Window-Close Handshake (`app/internal/lifecycle/closeservice.go`, `app/main.go`):** Prevents data loss from dirty forms or in-flight workbook publications when the OS window close button is clicked:

```mermaid
sequenceDiagram
    actor User
    participant OS as Native Window (Wails v3)
    participant CS as Go CloseService
    participant App as Svelte 5 App.svelte / CloseConfirm

    User->>OS: Click Window [X] or Quit
    OS->>CS: WindowClosing / ShouldQuit event
    CS->>OS: event.Cancel() (block immediate exit)
    CS->>CS: Mint 128-bit random prefix + monotonic nonce
    CS-->>App: Emit "vpro:close-request" (nonce)
    alt Clean state (no dirty editors or active publications)
        App->>CS: ConfirmClose(nonce)
        CS->>OS: Application.Quit()
    else Unsaved drafts or in-flight export
        App->>User: Render CloseConfirm.svelte modal
        alt User chooses "Discard & Close"
            User->>App: Confirm discard
            App->>CS: ConfirmClose(nonce)
            CS->>OS: Application.Quit()
        else User chooses "Stay & Save"
            User->>App: Cancel close
            App->>CS: CancelClose(nonce)
        end
    end
```

### 3.2 Dual-Connection `SqliteContext`, Batched `GetPlotBundle` & Stale-Tab Isolation (`app/internal/vprocore/sqlitecontext.go`)
Legacy Access rewrote shared `QueryDefs` on disk (`SetCurrentProject`), making multi-window/multi-user operation unsafe. `app/` replaces this with an isolated connection and caching design (`app/internal/vprocore/sqlitecontext.go`, `plotbundle.go`, `sqliteprojectservice.go`):

* **Connection 1 — Pinned `:memory:` Read Coordinator (`MaxOpenConns(1)`):**
  * Attaches `VPro64.db`, `VLists.db`, `VUser.db`, `VMetaData.db`, `VMessageBoard.db`, active `<Project>.db`, and optional `<SU>.db`, `<Hierarchy>.db`, `<Profile>.db` using SQLite URI **`mode=ro`**, verifying `os.SameFile` before and after `ATTACH DATABASE` to prevent TOCTOU path swapping (`sqlitecontext.go`).
  * Validates exact column counts, indexes, and `_table_metadata` (`'VP08'`) across all 8 project tables, synthesizes temporary `:memory:` SQL views (`Filtered_Env`, `USysEnv`, `USysVeg`, `USysVegA..D`, `USysHumus`, `USysMineral`, `USysOther`, `USysAuditTrail`, `USysMetadata`, `MasterSiteUnitList`, `USysSU`, `USysHierarchy`), and serializes `VLists`/`VUser` species reference reads (`vegetationspeciesreference.go`) via `WithCoordinatorConn` (matching `soilchildreference.go`).
* **Connection 2 — Pooled Read-Only Project Handle (`ProjectReadDB`), Tuned PRAGMAs & Lazy Writer (`ProjectDB`):**
  * `ProjectReadDB` (`ProjectReadDatabase(ctx)`, `SetMaxOpenConns(4)` / `SetMaxIdleConns(4)`) and `sqlutil/sqlite_open.go` apply tuned SQLite PRAGMAs (`cache_size=-32768`, `temp_store=MEMORY`, `mmap_size=268435456`, WAL `synchronous=NORMAL`) and index-friendly `ExactTextPlotPredicate` lookups (replacing index-bypassing `typeof(...)` filters) for fast scoped queries, single-query `ListPlotCatalog`, `ListAllPlotNumbers`, `ContextService.GetPlotBundle`, and `WorkingUnitService.GetWorkingUnitChoices("env")`.
  * `ProjectDB` opens lazily with `mode=rw&_foreign_keys=on&_busy_timeout=5000` (`MaxOpenConns(2)`) solely for atomic `BEGIN IMMEDIATE ... COMMIT` transactions writing `<Project>_Env`, `<Project>_Admin`, child tables, `<Project>_Audit`, atomic single-tx `CopyPlot`, and `__VPRO_*` receipt tables.
* **Schema Capability Cache, Batched `GetPlotBundle` & Two-Page Static Reference Cache:**
  * `SqliteContext` caches `headerCaps` and `childCaps` behind a leaf `capsMu sync.RWMutex` (`CachedHeaderCapabilities` / `CachedChildCapabilities` returning defensive map clones), exposes `InvalidateSchemaCache()` for DDL/migration paths, and invokes `OnClose(fn func())` teardown hooks on context close.
  * `ContextService.GetPlotBundle(ctx, contextID, plot, includeCapabilities)` (`app/internal/vprocore/plotbundle.go`, `app/domainservices_context.go`) reads `Header`, `Veg`, `Humus`, `Mineral`, and `Other` in a single `ReadOnly: true` SQLite WAL snapshot transaction using cached capabilities—preserving exact historical NULL-ID / duplicate / unsafe-int64 isolation (`Vegetation.Reason`, `HumusError`, `MineralError`) while omitting `Audit` (lazy-loaded when the Audit Trail tab opens).
  * Two-Page static ComboBox reference fields (`app/internal/twopage/twopageparententryreferencecomposition.go`, excluding plot-filtered `SubZone`/`SiteSeries` and dynamic `project`/`working-unit`/`bec-series` readers) are cached per `(owner, contextID, form, listsAlias, readers)` with `ProfileOwnedFiles`, `PRAGMA <alias>.data_version`, and file-stat validation, evicted via `owner.OnClose`, and defensively cloned to preserve exact `TwoPageEntryReferenceSnapshot` wire parity.
* **128-Bit `contextID` Epoch Fencing (`contextservice.go`):** Every project/SU/hierarchy switch mints a new 128-bit hex `contextID`. Every mutation and scoped query checks the caller's `contextID`, deterministically rejecting late IPC calls from stale UI views.

### 3.3 4-Layer Acyclic Package Decomposition & 12 Registered Wails Services
Wave 1C–1D consolidated the earlier 86 flat root Wails services into a strict **4-layer acyclic `app/internal/*` DAG** enforced by automated architectural tests (`app/internal/integration/architecture_dag_test.go`), registering **strictly 12 cohesive domain services** in `app/main.go` (`app/domainservices_*.go`):

* **Layer 0 — Embedded Assets & Foundations:** `app/resources` (`resources/embed.go` single-embedding `Sample.db`/`vlists.db` via `singleFileFS` for `-2.16 MB` / `2.06 MiB` binary deduplication while exporting `embed.FS` / `[]byte` assets + `RepoRoot()`), `internal/sqlutil`, `internal/accessreader` (`linux || windows || darwin`), `internal/accessimport` (incl. `mensuration.go` `_TreePlot`/`_Trees`), `internal/accessinventory`, `internal/accesslayout`, `internal/accesscompare`, `internal/fs882layout`, `internal/listcatalog`, `internal/reports/subzonematrix`.
* **Layer 1 — Core Context, Reference Catalogues, Auth & Shared Engines:** `internal/auth` (`vpro_client.go`, `oidc.go`, `session_store.go`, `machine_id_{other,windows}.go`, `telemetry.go`, `buildmode_{dev,production}.go`), `internal/references` (`BECService`, `ReferenceService`, `Site/Soil/Parent/Geology/Region/Quality` code services), `internal/vprocore` (`SQLiteContext` with `beginReadSnapshot`, `edit_lock.go` central edit-lock & `BECMaster` gate, `mensuration.go` `_TreePlot`/`_Trees` DDL/IO, `DesktopConfig`, `report_preferences_handler.go`, 7-DB `DatabaseFamily` seeding `VPics.db` on cold boot, `ProjectService`, `ContextService`, `PlotService`), `internal/sourceform`, `internal/reports/reportcore` (incl. shared atomic XLSX export `workbook_export.go`). *(Standalone server-only `internal/authserver` powers `/api/auth/*` inside `app/cmd/vpro-web` without desktop/Wails coupling.)*
* **Layer 2 — Independent Domain Packages (zero sibling imports):** `internal/lifecycle`, `internal/plotentry` (incl. `mensuration_service.go`), `internal/sivi`, `internal/twopage`, `internal/datasheet`, `internal/classification`, `internal/lumping`, `internal/diagnostics`, `internal/lmh25rules`, `internal/projectops`, `internal/rsidecar`, `internal/validation`, `internal/vegreport`, `internal/envreport`, `internal/spatial` (incl. `bgc_tile_cache.go`, `bgc_sync.go` & BECMaster filter engine), `internal/pictures`, `internal/interchange` (incl. `vpro64_export.go`), `internal/cloudsync` (plus cross-domain `internal/integration`).
* **Layer 3 — Thin Wails Host (`package main` in `app/` — 12 Bound Services):**

| # | Registered Wails Service (`app/main.go`) | Backing Domain Package(s) & Core Responsibilities |
|---:|---|---|
| `1` | **`LifecycleService`** | Startup activation/recovery hints, cryptographic close nonce (`CloseService`), `USysUserLog` review, User Settings (`GetUserSettings`, `SaveUserSettings`, `DetectRscriptPath`, `TestRscriptPath`), cross-OS `ChooseDirectory` & guarded `OpenFileInDefaultApp`/`OpenFileWithOSDefault` |
| `2` | **`ContextService`** | Active `Project`/`SU`/`Hierarchy` switching, 128-bit `contextID` fencing, unified Work Space `Attach`/`Remove`/`New` & `.accdb`/`.mdb` attach-convert (incl. standalone `*_SU` & `*_Hierarchy` without `_Env`), `New/SaveAs/Splinter/Compare/Merge` (`internal/projectops`, preserving `_TreePlot`/`_Trees`), fast `ListPlotCatalog`/`ListAllPlotNumbers`, atomic single-tx `CopyPlot`, scoped plot lookup & single-snapshot `GetPlotBundle`, VPro Account auth & Custodian user management (`RegisterAccount`, `SignInWithPassword`, `RequestPasswordReset`, `ConfirmPasswordReset`, `ListAuthUsers`, `UpdateAuthUserRole`, `SetAuthUserDisabled`, plus OIDC & `GetEditLockStatus` in `internal/auth`), 19 role-guarded `cloudsync` RPCs |
| `3` | **`PlotEntryService`** | Editable 4-Card Classic FS882 + Mensuration Card 4 (`_TreePlot`/`_Trees` CRUD & `EnsureMensurationTables`), `GetAllLists()` reference catalog for `LibraryCombobox`, Two-Page (`internal/twopage`), FS1333 SIVI (`internal/sivi`), inline CHARS toggle, on-demand `LMH25` pedon/edatopic Review Plots (`internal/lmh25rules`), standalone `ProjectMetadata` presets & auto-derivation |
| `4` | **`DatasheetService`** | Universal editable compact spreadsheet grid (`_Env`, `_Admin`, `_Veg`, `_Humus`, `_Mineral`, `_Other`, `_SU`, plus optional `_TreePlot` & `_Trees`), global search, TSV Cut/Copy/Paste (`internal/datasheet`) |
| `5` | **`ClassificationService`** | Top-level `SU / Hierarchy` Explorer (Dual-Pane tree + inline `+ Add Site Unit` + virtualized 2-col `Flat SU Table` w/ Excel/TSV import & clipboard), edit-lock-guarded Hierarchy Bulk & Merge ops (`SetHierarchyBreaksOnChildren`, `SaveHierarchyUnderNode`, `MergeHierarchyTables` supporting negative Access Random AutoNumber node IDs `id != 0`), `Env <-> SU` sync, **6-table Plot Profiling** (`Env`/`Veg`/`Lump`/`Humus`/`Mineral`/`Admin`), `Combine Species` (`*_Lump` + `LumpSpec` + `USysSppAttributes` attribute-query bulk lumping), reactive virtualized BEC Diagnostics (`internal/diagnostics`), R Sidecar (`internal/rsidecar` honoring configured `System.RExeLocation` + Windows `%LOCALAPPDATA%\Programs\R` discovery, Quarto HTML/PDF & instant HTML fallback) |
| `6` | **`ValidationService`** | Batch `USysTableOfLists` picklist & numeric bounds compliance gate, 1:N FK integrity, `SpeciesCodeCheck`, transactional `OptimizeVeg` |
| `7` | **`ImportExportService`** | Access `VP05`–`VP08` (`545 MB` `BECMaster` streaming + orphan quarantine + full `_TreePlot`/`_Trees` & standalone `ImportAccessStandaloneMensuration`/`SU`/`Hierarchy`), **VPro64 SQLite-for-ODBC export (`vpro64_export.go`)**, **official `TurboVeg 3` 31-table SQLite & `Plot_package` XML**, `.gpkg`, `.rds`, Long/Wide CSV & `.zip`, `User Species`, Label PDF, legacy `VENUS 5.0` backend importer |
| `8` | **`VegetationReportService`** | Compact VPro64-style Summary & Long Vegetation + Lifeform & Species Attributes previews, Summary Veg Quick Options (`Show: Class \| Value`, `Use Constancy Format`), `QuickRun*Workbook` (`.xlsx` w/ numeric `Order` Column C polish + desktop spreadsheet launch), `Render*HTMLReport`, SiteUnit suffix exclusions |
| `9` | **`EnvironmentReportService`** | Compact VPro64-style Long Environment, Site Unit Summary (mean/quartiles + qualitative), Subzone Matrix, and **`Table of SUs with Plots`** (`BuildSUsWithPlotsReport`, `RenderSUsWithPlotsHTML`, `ExportSUsWithPlotsWorkbook`) previews & exports, `QuickRun*Workbook` (`.xlsx` + desktop spreadsheet launch), `Render*HTMLReport`, live `System.RExeLocation` R sidecar runtime options |
| `10` | **`SpatialService`** | Unified MapLibre v6 + worker-native HTTP `/{archive}/{z}/{x}/{y}.pbf` vector tile server (`ServePMTilesVectorTile` in `pmtilesserver.go`: pooled PMTiles v3 readers, numeric `Accept-Encoding` gzip negotiation + Brotli/Zstd/non-gzip decompression fallback, `Vary: Accept-Encoding`, version-gated `immutable` vs. `must-revalidate` cache headers, strong `ETag`/`304`/`204`/`HEAD`, replacing main-thread `pmtiles://` `addProtocol` `206` stalls while retaining `206` fallback for external CDNs), 2-tier `BC_BGC_v13_26` live/SQLite MBTiles cache (`bgc_tile_cache.go` bounded in-memory LRU, async non-blocking `schedulePrune` drained on `Close()`, resilient retry transport & HTTP/2 pool, `/bgc-tiles/{z}/{x}/{y}.pbf` w/ `Vary: Accept-Encoding`, `GetBGCTileCacheStatus`, `PreCacheBGCOverview`, `PreCacheBGCArea`, `ClearBGCTileCache`, race-safe offline MVT PIP fallback), expanded `bcproxy.go` LRU (`2048` entries / `128 MiB` / `4h` TTL / `ETag` / `304` + singleflight + retry for BC Gov Topo, transparent PNG DRA Roads WMS `pub:WHSE_BASEMAPPING.DRA_DGTL_ROAD_ATLAS_MPAR_SP`, OpenMaps WMS), atomic `SyncLatestBGCMap` / `GetBGCMapSyncStatus`, fast-coordinate `FilterBECMasterPlots` (skipping redundant geodesy & inactive `_Admin` joins while preserving BC normalization & `RedBlueList` rare-plant truncation, `bbox` + multi-shape OR-union `polygon`/`polygons`) / `GetBECMasterFilterOptions`, single-tx `GetSpatialWorkbenchPayload`, NAD83 `UTM <-> DD` geodetic QA, FlatGeobuf BGC/Ecosection/District auto-stamp, multi-shape AOI $\rightarrow$ `*_SU`, 1-step Map KML 2.1 export (`D-19`, `D-22`) |
| `11` | **`PictureService`** | Cold-boot `VPics.db` seeding, plot photo browser, metadata editing, native OS file selection, creation/deletion/restoration, and Desktop-only 2-step opt-in Bulk Photo Folder Importer (`ScanBulkPhotoFolder`, `ImportBulkPhotos`, `UndoBulkPhotoImport`, `HTTP 403` on Web) preserving `pictureimage.go:118`'s single-photo no-filename-inference guard |
| `12` | **`HelpService`** | Offline `F1` `LMH25 (2023)` & `VP08` contextual help (`resources/help_bundle.json`: `50` field cards, `3` decision keys, `7` section-anchored guides [`31` sections], `8` guided tours/micro-tours w/ Guide $\leftrightarrow$ Tour deep-linking), shortcuts, `What's New`, safe `Reset Workspace to Sample`, `About & Standards Stamps` (incl. `OS`/`Arch` diagnostics for Feedback) |

### 3.4 Native Access `.mdb`/`.accdb` CGO Ingestion Pipeline (`accessreader` & `accessimport`)
`app/` eliminates runtime dependence on Microsoft Access, Windows ACE/Jet ODBC drivers, or PowerShell COM by embedding a cross-platform fork of **MDB Tools `1.0.1` (`libmdb`)** compiled directly via CGO (`app/internal/accessreader/reader.go:1-40`):

```mermaid
flowchart LR
    File[".mdb / .accdb File<br/>(VP05..VP08 + 545 MB BECMaster)"] -->|"Read-Only Stream<br/>(Win/Linux/macOS)"| LibMDB["CGO internal/accessreader<br/>Vendored libmdb 1.0.1 C<br/>(-fvisibility=hidden, Win -static)"]
    LibMDB -->|"Sticky C Error Guards<br/>Nanosecond DATETIME"| Inspect["InspectAccessDatabase()<br/>Detect *_Env + Version Tag<br/>Count Rows & Check Eligibility"]
    Inspect --> Stage["internal/accessimport<br/>Streaming SQLite Staging<br/>VP05/06/07 -> VP08 + Orphan Quarantine"]
    Stage -->|"SHA-256 Source Check<br/>+ Companion Tables"| Validate["inspectFileContext()<br/>Verify 8 VP08 Tables,<br/>Indexes & Foreign Keys"]
    Validate -->|"Atomic Publish"| Dest["Canonical <Target>.db (WAL)<br/>+ Optional Context Switch"]
```

* **Key Hardening Guarantees (`internal/interchange/accessprojectimport.go`):**
  * Rejects embedded `U+0000` NUL truncation, corrupt Jet3/Jet4 memo/OLE page chains, and lossy character conversions via sticky C error codes (`GO_MDB_ERROR_*`).
  * Compiles cleanly across **Windows (`amd64`/`arm64`, `-static` MinGW linking with zero non-inbox PE DLLs), Linux (`-fvisibility=hidden` isolating vendored `fakeglib` from GTK4), and macOS Universal (`darwin`)**.
  * Upgrades **`VP05`**, **`VP06`**, and **`VP07`** to canonical `VP08`, streams **`545 MB` `BECMaster_fixing.accdb` (`71,567` plots, `1.65M` veg rows)** with automatic orphan-row quarantine so `PRAGMA foreign_keys = ON` succeeds cleanly, imports `<P>_TreePlot` (`26` cols) and `<P>_Trees` (`43` cols) mensuration tables (both bundled and via `ImportAccessStandaloneMensuration`), and attaches/imports standalone `*_SU`, `*_Hierarchy`, `*_Lump`, and `*_Profile` tables without requiring `*_Env`.

---

## 4. Frontend Svelte 5 Architecture (`297+` focused `.svelte` components, Top-Level `SU / Hierarchy` & Streamlined Shell)

### 4.1 Reactive State, Session Machines, Reference Caching & In-Place Plot Switching
* **Svelte 5 Runes + Class Session Machines:** Uses Svelte 5 Runes (`$state`, `$state.raw`, `$derived`, `$effect`, `$props`, `untrack`) paired with stateful TypeScript session classes cached across view switches so unsaved drafts and preview snapshots survive tab navigation and block context-switch/close barriers (`41a09f8`, `d630301`). Compile-time `__VPRO_WEB_READONLY__` (`vite.config.ts`) tree-shakes `web/*` (`WebBECMasterExplorer`) completely out of Desktop `dist/`, while `SynthesisMatrixTab.svelte` and `FlatSUTable.svelte` virtualize large species/plot grids.
* **Multi-Tier Reference & Prefetch Cache (`app/frontend/src/entry/entryReferenceCache.ts`):** Registered with `registerContextDisposer` (`contextSessionRegistry.ts`) for automatic context-switch eviction and strict non-caching of rejected promises. Caches frozen global static catalogues (including single-RPC `PlotEntryService.GetAllLists()` for `LibraryCombobox.svelte`), a 64-entry BEC `(zone, subZone)` LRU, coordinate/working-unit preferences, per-context capabilities and dynamic lookups, 3-canonical-group $\rightarrow$ 6-form deduplicated species lists (`SubVegAXL_BC`/`SubVegAXL`/`SubVegAhtXL`, `SubVegCXL`/`SubVegChtXL`, `SubVegDXL`) stored in `$state.raw`, and a 6-plot per-context `GetPlotBundle` prefetch LRU (shared with Map's inline Site+Veg quick plot summary) with in-flight promise deduplication and explicit mutation invalidation.
* **Editable 4-Card Classic FS882, `LibraryCombobox`, `USysAllSpecs` Lookup, On-Demand Review Plots & SIVI Card:** `FS882Form.svelte` defaults to Record `1` when plots exist (never blank `(New)`), consolidates Card 1 into 2 paper chunks with office fields (`Entered By`, `Admin Check`, `Office Notes`) at the bottom, defaults Side-by-Side to `Card 1: Site` + `Card 3: Vegetation`, enforces Access field constraints (`fs882FieldConstraints.ts`: 6-digit UTM Easting, 7-digit Northing, UTM Zone `1–60`, UTF-16 caps bypassing unchanged historical records), renders reusable viewport-aware `LibraryCombobox.svelte` across Card 1 & Card 2 coded fields (short code only in closed input, `code — description` in popup, non-standard free-text allowed) and a hoisted `USysAllSpecs` lookup with italicized botanical names on Card 3, provides on-demand **`Review Plot`** / **`Review Plots`** (`LMH25ReviewDrawer.svelte`, eliminating per-keystroke RPCs so partial plots save effortlessly), offers **`Go to Map`** round-trip navigation (`data-go-to-map-btn`), and upgrades SIVI (`FS1333`) with a Field Card / Compact Table toggle.
* **Proxy Detachment & Generation-Fenced Async Reads:** Before calling Wails v3 bindings or `structuredClone`, Svelte 5 deep proxies are stripped with `$state.snapshot(...)` (or stored in `$state.raw`), while `ReadRequests` (`readRequests.ts`) and post-await generation checks prevent stale async results from populating remounted views.
* **Vendor & Sub-Editor Code Splitting (`e9fdb9d`):** Report workbenches, FS882 sub-editors, `UserSettingsModal`, `FeedbackModal`, and `vendor-maplibre` / `vendor-terradraw` chunks are lazy-loaded via dynamic `import(...)` with Vite worker asset bundling (`16960a8`) and offline Latin SDF glyphs (`app/frontend/public/glyphs/`).
* **MapLibre GL JS v6 60 FPS Spatial Pipeline (`D-22`):** `SharedMapStage.svelte` + `sharedMapStageRuntime.ts` + `spatial/engine/{mapEngine,mapStyleBuilder,plotLayers,mapPrefs}.ts` enforce single-shot `deferEngineMount` (waiting for initial Desktop payload or Web `pmtilesManifest`, queueing `pendingCameraAction` [`flyToPlot`/`flyToCoordinate`/`fitToBounds`] so Desktop `"Go to Map"` replays cleanly on `handleEngineLoad`), zero-`setStyle()` incremental `swapBgcSourceIncremental` (deduplicated via `buildBgcStack` / `makeAdminLayers`, updating both `bgcOverview` and `bgcLive` plus `registerMapStyleAdminConfig` and `?v=` version params), MapLibre v6 cache tuning (`refreshExpiredTiles: false`, `cancelPendingTileRequestsWhileZooming: false`, `maxTileCacheZoomLevels: 10`, `maxTileCacheSize: 2048`, `fadeDuration: 0`, `maxParallelImageRequests: 16`, `WEB_LIVE_BGC_MAX_ZOOM: 12`), lazy `bc_admin_pmtiles` registration on first toggle, slimmed plot GeoJSON properties, `rAF`-throttled `mousemove`/`viewport`/`ResizeObserver` callbacks with `cancelAnimationFrame` teardown, and automatic clustering above `1,000` plots (`AUTO_CLUSTER_PLOT_THRESHOLD = 1000`, explicit user toggle `clusterPlotsExplicit` tracked separately from unrelated `localStorage` prefs).

### 4.2 UI Component & View Hierarchy (Top-Level `SU / Hierarchy` Desktop Shell & Map-First Web Shell)

```mermaid
flowchart TD
    App["App.svelte (Root Shell · Back/Forward History · Active-View Context Preservation)"]
    Hdr["ShellChromeHeader.svelte (Brand Home · VPro Account Sign-In · Feedback · Settings · Quick Jump · Notifications)"]
    Nav["Navigation.svelte (Work Space Toggle · Forms · SU / Hierarchy · Reports · Analysis · Project Management · Map · Interchange · Help)"]
    Side["Work Space Sidebar (#project-context)<br/>Project / SU / Hierarchy (Attach/Remove/New) · Standalone Access SU/Hierarchy/Mensuration · Export to VPro64"]
    Help["HelpDrawer.svelte (F1 LMH25) + OnboardingTour.svelte + AuthSignInModal + UserSettingsModal + FeedbackModal + CloseConfirm"]

    App --> Hdr
    App --> Nav
    App --> Side
    App --> Help

    subgraph Editors["Forms, Datasheet & Classification"]
        FS882["FS882Form.svelte (Paper-Faithful 4-Card + LibraryCombobox + USysAllSpecs + On-Demand Review Plots + Go to Map + SIVI Card)"]
        TwoPage["TwoPageEntryEditor.svelte (Full Soil/Veg CRUD & Restore)"]
        Grid["UniversalDatasheetGrid.svelte (Compact/Ultra-Compact/Comfortable + Cut/Copy/Paste · _Env.._Trees)"]
        ProjAdm["ProjectAdminWorkbench.svelte (New/SaveAs/Splinter/Compare/3-Way Merge/QA/Cloud Sync) + Standalone ProjectMetadataEditor"]
        ClassEx["ClassificationExplorer.svelte (Dual-Pane Tree + Inline Add Unit + Virtualized Flat SU Table w/ Excel/TSV Import) + LumpEditor"]
    end

    subgraph Synthesis["Reports, Analysis, Map & Interchange"]
        VegEnv["7 Compact VPro64 Reports (Summary/Long Veg & Env · Lifeform · SubzoneMatrix · Table of SUs with Plots)<br/>Summary Veg Quick Options · QuickRun Spreadsheet Launch + Sandboxed HTMLReportPreviewModal + Elevated Quarto Unit Report"]
        Diag["Analysis Menu: ClassificationSynthesisView.svelte (Virtualized BEC Diagnostics) + RSidecarWorkbench.svelte (climr/vegclust)"]
        Map3D["GeospatialWorkbench.svelte + SharedMapStage (DRA Roads WMS · z8+ BGC · Inline Site+Veg Summary · 1-Step KML Export)"]
        Hub["InterchangeHub.svelte (VPro64 Export, TurboVeg 3 SQLite+XML, .gpkg, .rds, CSV .zip, KML)"]
    end

    App --> Editors
    App --> Synthesis
```

### 4.3 Graduated Release-Channel Configuration (`config.yml`)
Wave 1A (`c4cbd1a`) graduated all validated desktop workflows to **default-ON** in standard builds, replacing the historical 79 `VITE_*` / 62 `VPRO_*` demo environment flags (`archive/oct2026-parity-ledgers/`) with a clean `release_channel: stable | experimental` setting in `config.yml` and pruning client-retired `CHARS` standalone forms and `PC-ORD Break Report` menus. Offline extraction tools under `app/cmd/` (`cmd/standards2026`, `cmd/accessinventory`, `cmd/fs882layout`, `cmd/*codefixture`) compile 2026 `BECWeb` standards and Access twip geometry into deterministic embedded assets under `app/resources/`.

---

## 5. Pure-HTTP Read-Only Web Server (`app/cmd/vpro-web` & `app/cmd/vpro-snapshot`)

To publish **`BECMaster`** and provincial `VP08` datasets for browser-based exploration, mapping, diagnostics, and read-only R analytics without duplicating backend domain logic, `app/` compiles a third delivery surface from the same 4-layer `app/internal/*` packages:

* **Headless Build Tag Isolation (`-tags vpro_headless`):** Build-tag splits across `internal/vprocore`, `internal/lifecycle`, `internal/pictures`, and `internal/interchange` compile `cmd/vpro-web` and `cmd/vpro-snapshot` with `CGO_ENABLED=1` (`go-sqlite3` only) and **zero** transitive `github.com/wailsapp/wails` or `internal/accessreader` (`libmdb`) imports—mechanically enforced by `TestHeadlessZeroWailsAndAccessReaderDeps` (`app/cmd/vpro-web/deps_headless_test.go`).
* **Concurrent `ReadOnlyContextPool` (`app/internal/vprocore/readonly_pool.go`, `sqlitecontext_readonly.go`, `desktopconfig_memory.go`):** Replaces desktop's single mutable `SqliteContext` with a bounded pool (`VPRO_WEB_POOL_SLOTS=6` slots per `(DatasetID, SU, Hierarchy)` key, `VPRO_WEB_MAX_POOLS=16` keys) opening snapshot SQLite files strictly with `mode=ro&immutable=1`. Each catalog generation issues generation-fenced `vproweb1:` context IDs (`ErrStaleWebContext` on reload), binds per-session preferences strictly in memory (`NewInMemoryDesktopConfig`), and supports atomic zero-downtime `Reload` triggered via loopback `POST /internal/reload`.
* **Map-First `BEC_plots_Shiny`-Aligned Web BECMaster Explorer (`app/frontend/src/web/WebBECMasterExplorer.svelte`, `WebMapCanvas.svelte`, `app/cmd/vpro-web/becmaster_http.go`):**
  * Lands directly on a **100% full-bleed `SharedMapStage`** interactive BC map (with single-shot `deferEngineMount`, incremental `swapBgcSourceIncremental`, MapLibre v6 cache tuning, lazy `bc_admin_pmtiles`, `rAF`-throttled interactions, and automatic `>1,000`-plot clustering) with a floating collapsible left Filter drawer (`>= 1200px` open, `< 1200px` pill), Region / Project / Map Area (`bbox` + exact multi-shape OR-union `polygon`/`circle`/`lasso`) / All filters, BGC Zone/Subzone, Year, Successional Status, Structural Stage, Publication, Site/Veg/Soil Quality, and Location Accuracy filters backed by **`GET /api/becmaster/filter-options`** and **`POST /api/becmaster/filter`** (accelerated via zero-copy `PreviewCache.GetView`, strong `ETag`/`304`, pooled `gzipAPIMiddleware` w/ `Vary: Accept-Encoding`, and fast coordinate/optional-`_Admin` SQL scans preserving BC normalization & `RedBlueList` truncation), plus Color-By, overlapping-plot picker, coordinate jump, and worker-native `/{archive}/{z}/{x}/{y}.pbf` + 2-tier `z3..z17` BGC polygons + labels.
  * Clicking any plot (or choosing from the overlapping-plot picker on stacked/10 km-redacted cells) opens a **Classic FS882 Read-Only Card Drawer** (Site, Soil, Veg, optional Mensuration; zero edit inputs, zero Audit tab).
  * A compact floating bottom **Download Dock** (`WebDownloadCard.svelte`) with an expandable **Licence & Citation** (`OGL-BC`) popover drives **`POST /api/becmaster/download`** across 6 semaphore-bounded formats: **`vpro64`** (clean single-file `journal_mode=DELETE` + `VACUUM` `VP08` SQLite `.db` ready for VPro 2.0 or VPro64 ODBC import), **`csv`** (ZIP), **`gpkg`** (OGC GeoPackage), **`rds`** (RData), **`turboveg`** (`XML` or `SQLite`), and **`kml`**.
  * Surfaces curated external BEC links (`BECweb`, `byBEC`, overridable via **`VPRO_WEB_EXTERNAL_LINKS_JSON`**), Open Government Licence – British Columbia (`OGL-BC`) licence + citation metadata, `"authEnabled"` status, and resolved **`pmtilesManifest`** via `GET /api/meta`, alongside Datasheet, all 7 compact Reports + Quarto Unit Report, Analysis tabs, worker-native `/pmtiles/{archive}/{z}/{x}/{y}.pbf` + live HTTPS `BC_BGC_v13_26` map polygons, `immutable` `/glyphs/*` & `/fonts/*` static headers, and optional topbar **Sign In / Custodian Users & Roles** drawer (`app/frontend/src/web/webAuthClient.ts`).
* **Optional Central VPro Account Auth Server (`app/internal/authserver/`) & Isolated Cloud Sync Gateway (`app/cmd/vpro-sync/`, `app/internal/cloudgateway/`):** `vpro-web` mounts `/api/auth/{public-key,register,login,refresh,logout,me,forgot-password,reset-password,admin/users*}` when `VPRO_AUTH_PG_DSN` is configured (empty DSN keeps `vpro-web` in pure read-only snapshot mode with `authEnabled: false`), managing an isolated PostgreSQL `auth` schema (`users`, `refresh_tokens`, `password_resets`, `audit_log`), Argon2id passwords (`MaxArgon2Concurrent = 2`, constant-time Argon2id + async mail dispatch on `/forgot-password`), Ed25519 JWTs (24h online / 365d offline), single-use refresh rotation, Resend/SMTP/dev-log password reset codes, O(1) LRU rate limiting, and Custodian role administration (`D-17`). Separately, `vpro-sync` (`:8081`, Caddy `/api/cloud/*`, `D-18`) serves the authenticated HTTPS Cloud `BECMaster` Sync Gateway (`/api/cloud/v1/*`) across Desktop and R using zero-private-key Ed25519 verification (`VPRO_AUTH_PUBLIC_KEY` / lock-free `/api/auth/public-key` refresh), live read-only `auth.users` RBAC (`VPRO_AUTH_RO_PG_DSN`, normalizing `regional_ecologist -> contributor`), server-side VP08 Layer-1 compliance validation on staging upload (`compliance_layer1.go`), forced non-custodian `download_log`, hard JSON query row caps (`10k`/`100k`/`50k`), bounded VPC PostgreSQL pools (`MaxConns <= 6` total + semaphore-bounded dedicated connections), `hostaddr` + `Fallbacks` remote PG TLS enforcement, and unbypassable server-side `RedBlueList` rare-plant redaction—leaving `vpro-web` with zero `BECMaster` PostgreSQL credentials.
* **Strict 314-Method Read-Only RPC Allowlist & Web SPA Transport (`app/resources/web_rpc_allowlist.json`, `app/cmd/vpro-web/{rpc_router.go,downloads.go}`, `app/frontend/vite.web.config.ts`):**
  * Exposes exactly **314 read-only methods** across all 12 domain services (`236` `rpc`, `50` `prefs`, `28` `download` — including `ContextService.ListPlotCatalog` / `ListAllPlotNumbers`, Option C `ClassificationService.{ListSpeciesAttributeFields,ListSpeciesAttributeValues,PreviewAttributeLump}`, `EnvironmentReportService.{BuildSUsWithPlotsReport,RenderSUsWithPlotsHTML,ExportSUsWithPlotsWorkbook}`, and all `QuickRun*Workbook` web download handlers forcing `SavePreferences=false`, `OpenInSpreadsheet=false`, server-minted `DestinationPath`, and scrubbed response paths), verified both at frontend build time (`node scripts/generate-web-rpc-map.mjs --check`) and by a strict startup bijection check in `NewRPCRouter` (every allowlisted method has a handler; no unlisted handler may register). Desktop-only filesystem scanners and mutators (`PictureService.ScanBulkPhotoFolder`, `ImportBulkPhotos`, `UndoBulkPhotoImport`, `ClassificationService.ApplyAttributeLump`, `SetHierarchyBreaksOnChildren`, `SaveHierarchyUnderNode`, `MergeHierarchyTables`) are explicitly excluded and return `HTTP 403`. Single-use `/api/downloads/*` entries (`ServeDownload`) are `HEAD`-safe (consuming/deleting tokens and temp files only on `GET`).
  * `vite.web.config.ts` swaps `@wailsio/runtime` for the HTTP transport shim (`/api/rpc/<Service>/<Method>`, `/api/becmaster/*`, `/api/downloads/*`, `/api/meta`, `/pmtiles/*`, `/maps/*`), embedding the compiled `dist-web/` SPA into `vpro-web` (`static_embed.go`). Client-supplied filesystem paths are unconditionally ignored and rewritten to server-controlled temp directories under `tmpfs` `/tmp/vpro-exports`.
* **Read-Only R Sidecar (`climr`, `vegclust`, Quarto) with Bounded Semaphores:** `app/cmd/vpro-web/rpc_handlers_envreport.go` routes `DetectRRuntime`, `GetCachedPlotClimate`, `ComputePlotClimateAndDualEdatopic`, `RunMultivariateClustering`, and `RenderQuartoGuide` (returning HTML or HTML+PDF ZIP downloads) through `app/internal/rsidecar` with read-only SQLite write-back guards (`app/internal/rsidecar/readonly_regression_test.go`). Heavy jobs are bounded by `VPRO_WEB_R_CONCURRENCY=2` (`180s` timeout) and `VPRO_WEB_EXPORT_CONCURRENCY=3` (`120s` timeout) semaphores—returning HTTP `503 Service Unavailable` with `Retry-After: 5` when saturated—paired with a bounded in-memory LRU preview cache (`VPRO_WEB_CACHE_MAX_MB=256`).
* **Immutable Snapshot Publisher & Deployment (`app/cmd/vpro-snapshot/{publish,stage,verify,discover,manifest,redact}.go`, `deploy/vpro-web/`, `.github/workflows/web-deploy.yml`):** `vpro-snapshot build` / `verify` builds SHA-256-verified immutable `VP08` bundles (5 core support DBs + project/auxiliary DBs in `journal_mode = DELETE`, `VACUUM` + `ANALYZE`, `0`-row `<Project>_Audit`, fail-closed `RedBlueList` coordinate truncation by default, `0644`/`0755` portable bundle permissions). Production and staging run via Docker Compose (`read_only: true`, UID `10001:10001`, `cap_drop: ALL`, Caddy 2 automatic HTTPS + HTTP/3, loopback-only `:9090` control listener, shared `deploy-remote.sh` CI runner, and `sync-snapshot.sh` rejecting tar symlinks/hardlinks, extracting with `--no-same-owner --no-same-permissions`, and locking releases to `0444`/`0555` before `vpro-snapshot verify` and atomic symlink reload). See the [Web Read-Only Deployment Runbook](../05_engineering_and_agents/web_readonly_deployment.md) and [`D-14` / `D-15` / `D-17` / `D-18` / `D-21` / `D-22`](../04_evidence_and_sources/decisions_and_gaps.md).
