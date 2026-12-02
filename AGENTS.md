# `Boostao/vpro` — Monorepo Engineering & Multi-Agent Router

Welcome to **`Boostao/vpro`**, the unified repository for **`VPro` 2.0** (*VENUS — Vegetation and Environment NexUS — Professional*), built for the **B.C. Ministry of Forests, Research Branch — Biogeoclimatic Ecosystem Classification (BEC) Program** (Contract `RE26OCF433`).

## 1. Authoritative Routing Map (Read Scoped Contracts Before Editing)

To avoid context bloat while preserving 100% of engineering invariants, instructions are layered by subsystem:

| Scope | Scoped Agent Contract | Deep Engineering Playbook / Specification |
|---|---|---|
| **Monorepo Root (`/*`)** | **`AGENTS.md`** *(this file)* · [`CLAUDE.md`](./CLAUDE.md) · [`.github/copilot-instructions.md`](./.github/copilot-instructions.md) | [`okf/index.md`](./okf/index.md) · [`okf/04_evidence_and_sources/decisions_and_gaps.md`](./okf/04_evidence_and_sources/decisions_and_gaps.md) |
| **Knowledge & Curation (`okf/`)** | **[`okf/AGENTS.md`](./okf/AGENTS.md)** | [`okf/index.md`](./okf/index.md) · [`okf/04_evidence_and_sources/decisions_and_gaps.md`](./okf/04_evidence_and_sources/decisions_and_gaps.md) |
| **Desktop Workstation (`app/`)** | **[`app/AGENTS.md`](./app/AGENTS.md)** | **[`okf/05_engineering_and_agents/desktop_app_engineering.md`](./okf/05_engineering_and_agents/desktop_app_engineering.md)** · [`okf/02_present_state/system_architecture.md`](./okf/02_present_state/system_architecture.md) |
| **Headless R SDK (`r/`)** | **[`r/AGENTS.md`](./r/AGENTS.md)** | **[`okf/05_engineering_and_agents/r_sdk_engineering.md`](./okf/05_engineering_and_agents/r_sdk_engineering.md)** · [`okf/03_future_architecture/analytics_and_governance.md`](./okf/03_future_architecture/analytics_and_governance.md) |
| **Empirical Access & BEC Oracles** | [`okf/02_present_state/oracles/`](./okf/02_present_state/oracles/) | 9 disposable-VM DAO & BEC math/validation contracts + [`okf/02_present_state/data_dictionary.md`](./okf/02_present_state/data_dictionary.md) |

---

## 2. Monorepo Directory Layout

- **`app/`** — **VPro 2.0 Desktop Workstation** (`module github.com/boostao/vpro/app`): Go `1.27+` (`CGO_ENABLED=1`), Wails v3 (`v3.1.0`), Svelte 5, MapLibre GL JS v6 + WebGPU + offline `PMTiles`, SQLite `VP08` (`WAL`), vendored C `libmdb` (`mdbtools 1.0.1`), `pgx/v5` Cloud `BECMaster` sync, and native `.xlsx`/`.gpkg`/TurboVeg 3 SQLite+XML/`.rds` interchange.
- **`r/`** — **Headless `vpro` R Companion SDK** (`R >= 4.4.0`, **zero Shiny/widgets**): WAL-safe `RSQLite`/`duckdb` readers, 2026 `BCPlantTaxonomy v19` & `BECdb v13` harmonization, `vegan`/`vegclust`/`indicspecies` phytosociology, `sf` GeoPackage, `bcgov/climr` $\rightarrow$ Ministry `aSMR` edatopic grids, BEC diagnostics, PostgreSQL `BECMaster` cloud sync/snapshots, and Quarto BEC guides.
- **`okf/`** — **Operational Knowledge Framework**: authoritative specifications across `01_history_and_evolution/`, `02_present_state/` (incl. `oracles/`), `03_future_architecture/`, `04_evidence_and_sources/`, and `05_engineering_and_agents/`, governed by [`okf/AGENTS.md`](./okf/AGENTS.md) (in-place sync on every export/RPC/policy change; zero stray `.md` files outside allowlisted paths).
- **`docs-src/`** — Authored single-source JSON (`lmh25_fields.json`, `guides.json`, `tours.json`, `shortcuts.json`, `whats_new.json`, `data_use_agreement.json`) compiled by `scripts/build-docs-src.mjs` into `app/resources/help_bundle.json` (plain CBC-level user copy; update `whats_new.json` before tagging any release per [`CONTRIBUTING.md`](./CONTRIBUTING.md#6-user-facing-voice--plain-language-lexicon-cbc-standard)).
- **`site/`** — BC Government Design System (`BC Sans`, `#003366` BC Navy, `#FCBA19` Gold) static-manifest download & documentation portal (`site/build.mjs` $\rightarrow$ `site/dist`, `site/release-manifest.json`).
- **`scripts/`** — Help compiler (`build-docs-src.mjs`), declarative external fixture provisioner (`setup-fixtures.py`), release packaging/PE DLL validator (`release.py`, `release-windows.ps1`), OKF v0.3 hygiene checker (`check-okf.py` + `okf_checks.d/vpro_domain_parity.py`), and script/portal test suites (`scripts/tests/`).
- **`archive/`** — Historical October 2026 parity ledgers (`archive/oct2026-parity-ledgers/`) and September 2026 R prototype notes (`archive/sep2026-r-prototype-notes/`); **historical provenance only — never governs scope or feature gating**.
- **`.github/`** — Unified CI/Pages/Release workflows, Copilot instructions, specialized agents (`vba-analyzer`, `vproguy`), and prompts (`vproguy-write`).

---

## 3. Shared `VP08`, BEC & Cloud `BECMaster` Domain Invariants

Both `app/` (Go) and `r/` (R) share one physical data contract and **must never diverge** on these rules:

1. **7-Database SQLite Family (`WAL` Mode) & `_table_metadata` (`'VP08'`):**
   - `<Project>.db` (8 tables per `<P>_`: `_Env`, `_Admin`, `_Veg`, `_Humus` [`SoilHumus`], `_Mineral` [`SoilMineral`], `_Other`, `_Audit`, `_Metadata`, plus optional `*_SU`, `*_Hierarchy` with `~` breakpoints, `*_Lump`, `*_Profile`, and `__VPRO_*` receipt/cache/identity tables), `VPro64.db`, `VLists.db` (`BCPlantTaxonomy v19`, `BECdb v13`, `LMH25 2023`), `VUser.db`, `VMetaData.db`, `VMessageBoard.db`, and `VPics.db` (uniformly seeded as `*.db.gz` in `r/inst/extdata/`).
   - Do not invent `_Env.StartDate` or an `Env -> Metadata` FK (dead legacy VBA). Embedded `app/resources/*.db` read-models (including `<dataDir>/readmodels/vlists-lookup.db` for `ReferenceService`) never replace or collide with `VLists.db` / `VUser.db`.
2. **Literal Text `PlotNumber` (`Text 7`):**
   - Always SQLite `TEXT` / Go `string` / R `character` (`typeof(PlotNumber) = 'text'`, `CAST(PlotNumber AS BLOB) = CAST(? AS BLOB)`), preserving leading zeroes (e.g., `'00337'`).
3. **Access `BOOLEAN`, `float32` Cover Narrowing, `99%` Lump Cap & ACE Rounding:**
   - Disk SQLite & `_Audit` store `true = -1`, `false = 0`, `NULL` = unset.
   - Narrow cover inputs to IEEE-754 `float32` *before* `< 100` (`99.999996` passes; `99.999999` narrows to `100` and rejects). Cap summed lumped (`*_Lump`) and fallback `TotalA`/`TotalB` strata covers at `99%` without mutating raw `<Project>_Veg`.
   - Format `double` to 15 significant decimal digits before half-away rounding (`1.005 -> 1.01`, [`VALUE_CONVERSIONS.md`](./okf/02_present_state/oracles/VALUE_CONVERSIONS.md)).
4. **`LMH25 (2023)` Soil Horizon Depth Sign & Ordering:**
   - Upland organic `SoilHumus` (`L`, `F`, `H`) measures **upward** from `0 cm` (`UpperDepth > LowerDepth`, ordered `UpperDepth DESC`); wetland organic (`Of`, `Om`, `Oh`) and `SoilMineral` (`A`, `B`, `C`, `R`, `W`) measure **downward** (`UpperDepth < LowerDepth`, ordered `UpperDepth ASC`).
5. **Catalogue Asymmetry, UTF-16 Bounds, Atomic Provenance & Cloud `BECMaster`:**
   - `VLists.USysAllSpecs.Lifeform` is `INT32` vs. `VUser.USysUserSpp.LifeForm` `INT16`; short-veg layer keys join `LayerCode.Layer1234567` (never padded `LayerCode.LayerCode`).
   - Enforce UTF-16 code-unit limits (`PlotNumber <= 7`, `Species <= 8`, `Horizon <= 8`, `Texture <= 4`, `Colour <= 14`).
   - Wrap every local write in `BEGIN IMMEDIATE` with `<Project>_Audit` (`AuditStrength` `0..3`, default `3` = `Edit, Add & Delete`) + monotonic `__VPRO_*` child ID reservations (never reusing deleted IDs).
   - PostgreSQL `BECMaster` sync (`app/internal/cloudsync` & `r/R/cloud_*.R`) operates over 3 isolated schemas (`becmaster`, `staging`, `standards`; `31` tables total) with TLS, secret redaction, fail-closed `USysSppAttributes.RedBlueList` `0.1°` (~10 km) / `10,000 m` rare-plant coordinate truncation, pre-upload compliance gating, `SERIALIZABLE` Custodian 3-way merge, and SHA-256 hash-chained `becmaster.audit` (`prev_hash` $\rightarrow$ `row_hash`).

---

## 4. Identical Cross-OS `vpro_data_dir()` & `vpro_config_dir()` Resolution

Go (`app/internal/sqlutil/sqlutil_foundation.go`: `UserDataDir()`, `UserConfigDir()`) and R (`r/R/workspace.R`: `vpro_data_dir()`, `vpro_config_dir()` — **never `rappdirs`**) resolve workspace paths identically (treating empty `""` env vars as unset):

| Function / Role | Priority 1: Explicit Override | Windows | macOS (`Darwin`) | Linux / Unix |
|---|---|---|---|---|
| **Data Dir** (`VLists.db`, `VUser.db`, `projects/`, `maps/`) | R `getOption("vpro.data_dir")`, then `VPRO_DATA_DIR` | `%LOCALAPPDATA%/vpro` *(fallback `%USERPROFILE%/AppData/Local/vpro`)* | `~/Library/Application Support/vpro` | `${XDG_DATA_HOME:-~/.local/share}/vpro` |
| **Config Dir** (`config.yml`) | R `getOption("vpro.config_dir")`, then `VPRO_CONFIG_DIR` | `%APPDATA%/vpro` | `~/Library/Application Support/vpro` | `${XDG_CONFIG_HOME:-~/.config}/vpro` |

---

## 5. Self-Contained Fixtures, Hermetic Tests & Worktree Isolation

`Boostao/vpro` is **100% self-contained** — default builds, frontend checks, Go tests, and R `testthat` / `R CMD check` runs are hermetic (`CI == local`) using in-tree synthetic micro-fixtures (`app/internal/accessreader/accesstest`, `app/internal/spatial/testdata/`, and `r/inst/extdata/*.db.gz`) with **zero external sibling repository requirements**.

- **Declarative External Fixtures (`fixtures.manifest.yml` + `scripts/setup-fixtures.py`):** Optional real Access archives (`vuser.ca`, `BECWeb`), full-resolution `z3..z10` BC OpenMaps `PMTiles`, and decompiled VBA exports (`vpro64_for_ai`) are provisioned on demand into the OS cache dir (`$VPRO_FIXTURE_DIR`, defaulting to `${XDG_CACHE_HOME:-~/.cache}/vpro-fixtures`, `~/Library/Caches/vpro-fixtures`, or `%LOCALAPPDATA%/vpro-fixtures`) — **never mutate original `.accdb`/`.mdb`/`.zip` files**:
  - `python3 scripts/setup-fixtures.py fetch` — download and SHA-256-verify `tier: public` fixtures (`VPro64.accdb`, legacy templates, `BECdb_v13_2026.zip`, `BCPlantTaxa2025_access.zip`).
  - `python3 scripts/setup-fixtures.py fetch --with-spatial --install-maps` — build `bc-bgc-v13.pmtiles` & `bc-admin-ecosections-districts.pmtiles` from BC OpenMaps WFS via `tippecanoe` and install into `<vpro_data_dir>/maps/`.
  - `python3 scripts/setup-fixtures.py fetch --with-access-exports` — sparse-clone `VPro64_forAI` (`vpro64_for_ai`) from `https://github.com/boostao/vpro_access.git`.
  - `python3 scripts/setup-fixtures.py link KEY=/abs/path` — bind local-only `tier: private` databases (`becmaster_fixing_accdb`, `haida_gwaii_2019_accdb`, `manning_tem_vpro19_accdb`, `sibec_all_2026_zip`) or custom local copies into gitignored `fixtures.local.yml` (override file path via `VPRO_FIXTURES_FILE`).
  - `python3 scripts/setup-fixtures.py status` / `verify --verify-hash` — inspect resolved fixture paths and validate checksums.
- **Opt-In Dev Oracle Verification (`CI == local` by Default):** Real-archive Go (`app/internal/testfixtures`) and R (`r/tests/testthat/helper-fixtures.R`) oracle tests skip cleanly unless `VPRO_RUN_ORACLE_TESTS=1` is set (and fail loudly if a required public or overridden fixture is missing). Set `VPRO_RUN_PRIVATE_ORACLE_TESTS=1` to require linked `tier: private` fixtures as well.
- **Local Machine Notes & Parallel Worktree Convention:** Keep machine-specific toolchain or environment notes in gitignored `.agents.local.md` (copy from [`.agents.local.md.example`](./.agents.local.md.example); never commit personal paths). Isolate each mutating parallel subagent in `../vpro.worktrees/waveN-<track>` with strictly disjoint file ownership (never concurrently edit `app/frontend/bindings/`, `r/DESCRIPTION`, or generated `r/NAMESPACE` / `r/man/*.Rd`).

---

## 6. Quick Monorepo Validation Matrix

```bash
# 1. Desktop Frontend (Node 24+: Svelte 5 unit tests, svelte-check & Vite bundle)
(cd app/frontend && npm test && npm run check && npm run build)

# 2. Desktop Go Backend & Wails TS bindings
#    Always export GOTOOLCHAIN=go1.27.4+auto when XDG_CONFIG_HOME is isolated (so distros
#    defaulting /usr/bin/go to GOTOOLCHAIN=local still switch to go1.27.4 from app/go.mod)
(cd app && GOTOOLCHAIN=go1.27.4+auto go test ./...)
(cd app && GOTOOLCHAIN=go1.27.4+auto wails3 generate bindings -ts -i)

# 3. Headless R Companion SDK (optional air format, roxygen2, testthat & tarball R CMD check: 0E/0W/0N)
bash scripts/format-r.sh
(cd r && Rscript -e "roxygen2::roxygenise()" && Rscript -e "testthat::test_local(stop_on_failure = TRUE)")
(cd r && R CMD build . && R CMD check --no-manual vpro_*.tar.gz && rm -rf vpro_*.tar.gz vpro.Rcheck)

# 4. Root Offline F1 Help Bundle, OKF/Dep Hygiene, BC Gov Release Portal & Packaging Scripts
python3 scripts/check-okf.py && python3 scripts/check-dep-lockstep.py
python3 -m unittest discover -s scripts/tests -p 'test_*.py'
node scripts/build-docs-src.mjs && node site/build.mjs && node --test scripts/tests/downloadPortal.test.cjs
```

