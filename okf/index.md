---
okf_version: "0.3"
title: "VPro 2.0 — Operational Knowledge Framework"
description: "Master knowledge manifest, Past/Present/Future trajectory, document index, and starter prompt for Boostao/vpro."
verified_at: "2026-12-05"
---

# VPro 2.0 — Operational Knowledge Framework (`okf`)

**System:** VPro (*VENUS — Vegetation and Environment NexUS — Professional*) — B.C. Ministry of Forests BEC Program (Will H. MacKenzie, Contract `RE26OCF433`)  
**Lineage:** Russell Klassen (`VENUSPro 97` → `VPro 64`, `1997–2023`) → BooSTAO IT Consultancy Ltd. (`Boostao/vpro`, `2026`)  
**Baseline (`2026-12-05`):** Desktop `app/` (`v2.1.0-preview`, `12` Wails services) · `vpro-web` (`/api/auth/*`) + `vpro-sync` (`/api/cloud/v1/*`) / `vpro-snapshot` · R SDK `r/` (`92` exports, `58` files)

## 1. Executive Summary

VPro is BC's ecological informatics platform (**TurboVeg + JUICE** equivalent) for **BEC**, **TEM**, **SIBEC**, **CHARS**, and **CCISS**:

1. **Past (`1997–2023`):** `VENUSPro 97` → `VPro 64` (`VP01`–`VP08`) hit x64 `PtrSafe` crashes, dead 32-bit ActiveX, `2 GB` Access caps (`545 MB` `BECMaster`), single-user `QueryDef` mutation, and `11` confirmed VBA bugs ([Legacy Architecture](./01_history_and_evolution/legacy_architecture.md)).
2. **Present (`2026` — Unified `Boostao/vpro`):** Three schema-compatible surfaces share one **7-DB SQLite `VP08` (`WAL`) + `config.yml` + Cloud `BECMaster`** contract ([System Architecture](./02_present_state/system_architecture.md), [Capability Matrix](./02_present_state/capability_matrix.md)):
   - **`app/` Desktop Workstation:** Go `1.27+`, Wails `v3.1.0`, Svelte 5 (8-menu shell), 4-layer DAG (`12` Wails services), CGO `libmdb`, 2026 `BECdb v13` + `BCPlantTaxonomy v19` + `LMH25 (2023)`, Editable 4-Card FS882 + Mensuration, VPro Account login (Ed25519 offline tokens + Custodian Users & Roles + optional OIDC) & central edit lock, Datasheet, Dual-Pane `SU`/`Hierarchy`, compact Reports + Quarto, MapLibre v6 + hybrid `BC_BGC_v13_26` cache + `PMTiles`, HTTPS/PG Cloud `BECMaster` (`D-18`), VPro64 ODBC & `TurboVeg 3` interchange, offline `F1` help, and BC Gov portal (`site/`).
   - **`r/` Headless R SDK (`92` exports):** Zero-Shiny `R >= 4.4.0` package (`58` `r/R/*.R` files, `0E/0W/0N` `R CMD check`) for WAL reads, `vegan`/`vegclust`, `climr` → `aSMR`, BEC diagnostics, guarded `*_SU` write-back, `vpro_login()` + HTTPS/PG Cloud `BECMaster`, `6` vignettes, and Quarto guides.
   - **`vpro-web`, `vpro-sync` & `vpro-snapshot` (`deploy/vpro-web/`):** Headless `-tags vpro_headless` services behind Caddy: read-only `vpro-web` (`ReadOnlyContextPool`, `306` RO RPCs, Map-First Explorer, `/api/auth/*`, `RedBlueList`-redacted snapshots, optional R sidecar) and isolated `vpro-sync` (`/api/cloud/v1/*` HTTPS gateway, live `auth.users` RBAC, server-side compliance & rare-plant redaction, VPC Postgres pools).
3. **Future (`2026–2027+`):** `BECWeb 2.0`, enterprise code signing, offline Field Tablet PWA + HITL card OCR (`Outcome 6`), and Phase 2 `VTrees`/CWD/WHA ([Target Stack](./03_future_architecture/target_stack_recommendation.md)).

## 2. Past → Present → Future Trajectory

```mermaid
flowchart TB
    subgraph Past["01. PAST (1997-2023): MS Access Monolith"]
        P1["VENUSPro 97 -> VPro 64 (.mdb/.accdb · VP01-VP08)"]
        P2["Terminal Debt: x64 PtrSafe, 32-bit OCX, 2 GB Cap, 11 VBA Bugs"]
        P1 --> P2
    end
    subgraph Present["02. PRESENT (2026): Unified Boostao/vpro Monorepo"]
        C1["app/ Desktop (v2.1.0-preview · Go 1.27 · Wails v3.1 · Svelte 5 · 12 Services)"]
        C2["r/ Headless R SDK (92 Exports · 58 Files · Zero Shiny · WAL + HTTPS/PG Cloud)"]
        C4["vpro-web (306 RO RPCs · /api/auth) + vpro-sync (/api/cloud/v1 · Caddy)"]
        C3["Delivery: 2026 Standards · Offline F1 Help · Portal + /r/ + /blueprint/"]
        C1 <-->|"7-DB VP08 WAL + R Sidecar + /api/cloud/v1"| C2
        C4 -->|"Immutable RO VP08 + HTTPS Cloud Sync"| C2
        C1 --> C3
    end
    subgraph Future["03. FUTURE (2026-2027+): Cloud & Field Expansion"]
        F1["BECWeb 2.0 · Enterprise Signing · Prod Cloud Rollout"]
        F2["Field Tablet PWA + HITL Card OCR · VTrees/CWD/WHA"]
        F2 --> F1
    end
    Past ==>|"CGO libmdb Promotion"| Present
    Present ==>|"Cloud Rollout"| Future
```

## 3. Document Manifest

Agent contracts: [`AGENTS.md`](../AGENTS.md) · [`app/AGENTS.md`](../app/AGENTS.md) · [`r/AGENTS.md`](../r/AGENTS.md) · [`okf/AGENTS.md`](./AGENTS.md)

| ID | Document | Summary |
|---|---|---|
| `01.1` | [Version Matrix](./01_history_and_evolution/version_matrix.md) | 1997–2026 lineage (`VENUSPro 97` → `VPro 64` → `Boostao/vpro`), 37 `vuser.ca` builds. |
| `01.2` | [Legacy Architecture](./01_history_and_evolution/legacy_architecture.md) | Access/DAO/VBA/COM forensics, 22 DBs, x64 `PtrSafe` bugs, 11 defects. |
| `01.3` | [Site Archive Manifest](./01_history_and_evolution/site_archive_manifest.md) | Cryptographic inventory of `vuser.ca` (`200` files) & local SHA-256 matches. |
| `02.1` | [Domain Model](./02_present_state/domain_model.md) | Personas, `LMH25 (2015/2023)` cards, 7 invariants, and BEC/VPro taxonomy. |
| `02.2` | [Core Workflows](./02_present_state/core_workflows.md) | Flows for Access import, entry, QA, 3-way merge, profiling, diagnostics, GIS. |
| `02.3` | [System Architecture](./02_present_state/system_architecture.md) | `app/` 4-layer DAG (`12` Wails services, Svelte 5), `r/` SDK, read-only `vpro-web`. |
| `02.4` | [Capability Matrix](./02_present_state/capability_matrix.md) | 4-way parity audit: VPro 64 vs. Triage/`RE26OCF433` vs. `r/` vs. `app/`. |
| `02.5` | [Data Dictionary](./02_present_state/data_dictionary.md) | ER diagram & column specs for `VP08` tables, 2026 catalogues, and `__VPRO_*`. |
| `02.6` | **Empirical Oracles (`02_present_state/oracles/`)** | [Coordinate Conversions](./02_present_state/oracles/COORDINATE_CONVERSIONS.md) · [Diagnostic Classification](./02_present_state/oracles/DIAGNOSTIC_CLASSIFICATION.md) · [Env Code Validation](./02_present_state/oracles/ENVIRONMENT_CODE_VALIDATION.md) · [Report Quality Filter](./02_present_state/oracles/REPORT_QUALITY_FILTER.md) · [Short-Veg Layer Mapping](./02_present_state/oracles/SHORT_VEG_LAYER_MAPPING_DESIGN.md) · [Short-Veg Strata Oracle](./02_present_state/oracles/SHORT_VEG_LAYER_STRATA_ORACLE.md) · [Value Conversions](./02_present_state/oracles/VALUE_CONVERSIONS.md) · [Veg Code Validation](./02_present_state/oracles/VEGETATION_CODE_VALIDATION.md) · [Veg Optimization Policy](./02_present_state/oracles/VEGETATION_OPTIMIZATION_POLICY.md). |
| `03.1` | [Transition & Adoption](./03_future_architecture/transition_and_adoption.md) | UX continuity, `545 MB` `BECMaster` qualification, desktop-to-cloud rollout. |
| `03.2` | [Next-Gen Entry & OCR](./03_future_architecture/next_gen_entry_ocr.md) | Outcome 6 offline PWA + FS882/FS1333 HTR/VLM lexicon solver & HITL UI. |
| `03.3` | [Analytics & Governance](./03_future_architecture/analytics_and_governance.md) | MapLibre v6/WebGPU GIS, Cloud `BECMaster` Postgres + OIDC, `GeoPackage`, `TurboVeg 3`, `climr`. |
| `03.4` | [Target Stack](./03_future_architecture/target_stack_recommendation.md) | Federated Wails + headless R + Cloud Postgres/Quarto rationale. |
| `03.5` | [Automations](./03_future_architecture/intelligent_automation_and_abstractions.md) | `Auto-1`..`Auto-7` (`PMTiles`, `LMH25` rules, Diagnostics, 3-way merge, `LumpSpec`, R sidecar). |
| `03.6` | [Docs, Help & Portal](./03_future_architecture/documentation_help_and_release_portal.md) | `docs-src/` offline `F1` help, tours, BC Gov portal (`site/`), signing roadmap. |
| `04.1` | [Citations Index](./04_evidence_and_sources/citations_index.md) | Mapping to contracts, 106 emails, manuals, `vuser.ca`, and source lines. |
| `04.2` | [Decisions & Gaps](./04_evidence_and_sources/decisions_and_gaps.md) | ADR register (`D-01`–`D-18`) & open client/cloud governance sign-offs. |
| `05.1` | [Desktop Engineering](./05_engineering_and_agents/desktop_app_engineering.md) | Go 4-layer DAG, 12 services, CGO `libmdb`, COM, Svelte 5, `cloudsync`. |
| `05.2` | [R SDK Engineering](./05_engineering_and_agents/r_sdk_engineering.md) | Zero-Shiny boundary, WAL guards, oracle calibration, Cloud `BECMaster`, `R CMD check`. |
| `05.3` | [Web Read-Only Runbook](./05_engineering_and_agents/web_readonly_deployment.md) | `vpro-web` / `vpro-snapshot` DigitalOcean, Caddy, Docker, `RedBlueList` runbook. |
| `05.4` | [VPro64 SQLite Importer](./05_engineering_and_agents/vpro64_sqlite_import.md) | Access VBA SQLite-ODBC importer (`V7mdlImportSQLite.bas`) & bridge bundle. |

## Starter Prompt

```text
You are working on VPro 2.0 (Boostao/vpro — B.C. Ministry of Forests BEC Program). Before proposing or making changes:
1. Read in order: `AGENTS.md`, the scoped contract (`app/AGENTS.md`, `r/AGENTS.md`, or `okf/AGENTS.md`), `okf/index.md`, `okf/04_evidence_and_sources/decisions_and_gaps.md`, and relevant `okf/02_present_state/` specs & `oracles/`.
2. Respect VP08, LMH25, and architecture hard invariants:
   - 7-DB SQLite WAL (`VP08`), literal TEXT `PlotNumber` (`'00337'`), Access booleans (`-1`/`0`), `float32` cover narrowing `< 100`, `99%` lump/strata cap, ACE 15-sig-digit rounding, `LMH25` horizon depth signs (`L/F/H` upward `DESC`; `Of/Om/Oh` & mineral downward `ASC`), atomic `BEGIN IMMEDIATE` + `<Project>_Audit` + monotonic `__VPRO_*` IDs.
   - `app/`: 4-layer acyclic DAG, strictly 12 Wails services, `-ts -i` bindings, `$state.snapshot(...)` before IPC.
   - `r/`: strictly headless (zero Shiny/UI deps, no `rappdirs`), RO WAL default, `0E/0W/0N` tarball `R CMD check`.
   - Plain CBC-level user copy (`CONTRIBUTING.md` §6); keep `okf/` synced in place.
3. Validate before finishing:
   - `python3 scripts/check-okf.py && python3 scripts/check-dep-lockstep.py && python3 -m unittest discover -s scripts/tests -p 'test_*.py'`
   - `(cd app/frontend && npm test && npm run check && npm run build)` and `(cd app && GOTOOLCHAIN=go1.27.4+auto go test ./...)`
   - `(cd r && Rscript -e "roxygen2::roxygenise()" && Rscript -e "testthat::test_local(stop_on_failure = TRUE)")`

Task: <describe your task here>
```
