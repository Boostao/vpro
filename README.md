# VPro 2.0 (`Boostao/vpro`) <img src="r/man/figures/logo.svg" align="right" height="128" alt="vpro Hex Logo" />

Ecological plot management, field validation, classification, 3D mapping, and synthesis software for the **B.C. Ministry of Forests, Research Branch — Biogeoclimatic Ecosystem Classification (BEC) Program** (*VENUS — Vegetation and Environment NexUS — Professional*).

- **Download & Documentation Portal:** <https://boostao.github.io/vpro/>
- **VPro Web Explorer (Preview):** <https://vpro.devl.boostao.ca>
- **R Companion Package Reference:** <https://boostao.github.io/vpro/r/>
- **Operational Knowledge Base (OKF v0.3 Viewer):** <https://boostao.github.io/vpro/blueprint/>
- **Source Repository:** <https://github.com/Boostao/vpro>

---

## Desktop App, R Companion Package & Web Explorer

`Boostao/vpro` brings together a standalone desktop application, a scriptable R package, and a read-only web explorer sharing the same local VPro project files (`.db`), 2026 provincial standards, VPro Account sign-in, and Cloud `BECMaster` repository:

1. **VPro Desktop ([`app/`](./app/))** — Standalone workstation app for Windows, macOS, and Linux—no Microsoft Access needed. Work across a streamlined 8-menu Work Space (`Work Space`, `Forms`, `Reports`, `Analysis`, `Project Management`, `Map`, `Interchange`, `Help`), import legacy VPro 64 `.accdb` and `.mdb` projects directly (including `71,567`-plot `BECMaster` archives), enter and validate Classic 4-Card `FS882` (Site, Soil, Vegetation, and Mensuration Card 4), `Two-Page`, and `FS1333 (SIVI)` field cards (with optional extended shrub layers), bulk-edit across an 11-table Datasheet (including optional Mensuration tables), organize `Site Unit` and `Hierarchy` classifications, browse live `BGC v13` zones with offline field caching and hybrid basemaps on the 3D Map, run compact VPro64-style reports with instant HTML preview and Quarto Unit Reports, run live BEC Differential and Pairwise Synthesis (`.xlsx`), sign in once with a VPro Account for offline editing, Custodian role management, and Cloud `BECMaster` Sync (no separate database password required), browse offline `F1` `LMH25 (2023)` field help, and exchange open formats (`VPro64` `.db` export with optional Access importer, `TurboVeg 3`, `GeoPackage`, CSV, and R `.rds`).
2. **`vpro` R Companion Package ([`r/`](./r/), `R >= 4.4.0`)** — Scriptable R package (`92` exported functions) that reads local VPro projects safely alongside an open Desktop session. Harmonize plots with built-in `2026` `BCPlantTaxonomy v19` (`16,728` species) and `BECdb v13`, build `vegan`/`vegclust` community matrices and noise clusters, compute `climr` climate normals and `aSMR` edatopic grids, run BEC diagnostic fidelity tables, render BC Gov styled Quarto Site Unit and BGC guides, and sign in with `vpro_login()` to query and sync with Cloud `BECMaster` over a secure web connection with no separate database credentials needed.
3. **VPro Web Explorer (Preview)** — Browser-based, map-first `BECMaster` explorer requiring no install. Browse published `BECMaster` snapshots on a live `BGC v13` map, filter plots by `Region`, `Project`, `Bounding Box`, BGC zone, survey year, or quality, inspect read-only FS882 plot cards, run reports and analysis views, manage VPro user roles as a custodian, and download filtered subsets (`VPro64`, CSV, `GeoPackage`, R, `TurboVeg 3`, or KML) with automatic 10 km rare-species coordinate protection.

---

## Quickstart

### 1. Install VPro Desktop (`app/`)

Download the Windows installer or portable `.zip`, macOS Universal `.dmg`, or Linux `.deb`/`.rpm` with SHA-256 verification from **<https://boostao.github.io/vpro/>** (or try recent preview installers on the **Dev Builds** page).

### 2. Install the `vpro` R Companion Package (`r/`)

Install directly from the `r/` subdirectory of `Boostao/vpro`:

```r
# Recommended (pak)
pak::pak("Boostao/vpro/r")

# Or via remotes
remotes::install_github("Boostao/vpro", subdir = "r")
```

Connect safely alongside your local VPro workspace, explore the built-in `Sample` project, or sign in with your VPro Account to connect to Cloud `BECMaster`:

```r
library(vpro)

# Locate VPro workspace folders and list saved projects
vpro_data_dir()
vpro_config_dir()
vpro_list_projects()

# Open the built-in Sample project (or call vpro_connect() for your active Desktop project)
ws <- vpro_connect("Sample")
std <- vpro_standards()
env <- vpro_env(ws)
mat <- vpro_matrix(ws, transform = "hellinger")
diag <- vpro_diagnostics(ws)

# Optional: sign in once with your VPro Account to connect to Cloud BECMaster
vpro_login()
cloud <- vpro_master_connect()
```

---

## Monorepo Architecture

| Path | Role & Key Contents |
|---|---|
| **[`app/`](./app/)** | **VPro Desktop, Web Explorer & Cloud Sync Gateway** (`github.com/boostao/vpro/app`): Thin Wails host (`12` domain services), 4-layer acyclic `app/internal/*` Go DAG, embedded 2026 standards (`app/resources/`), Svelte 5 + MapLibre v6/WebGPU frontend (`app/frontend/`), read-only `vpro-web` (`/api/auth/*`), and isolated HTTPS `vpro-sync` (`/api/cloud/v1/*`). Guide: [`app/AGENTS.md`](./app/AGENTS.md). |
| **[`r/`](./r/)** | **Headless `vpro` R Companion SDK** (`R >= 4.4.0`): `92` exported functions, `testthat` suite, `6` vignettes, BC Gov Quarto templates (`r/inst/quarto/`), unified `vpro_login()` + HTTPS/PG Cloud `BECMaster` sync, and `pkgdown` reference (<https://boostao.github.io/vpro/r/>). Guide: [`r/AGENTS.md`](./r/AGENTS.md). |
| **[`okf/`](./okf/index.md)** | **Operational Knowledge Framework**: Past/Present/Future forensics, [`VP08` Data Dictionary](./okf/02_present_state/data_dictionary.md), [9 Empirical Access/BEC Oracles](./okf/02_present_state/oracles/), and [Deep Engineering Playbooks](./okf/05_engineering_and_agents/). |
| **[`docs-src/`](./docs-src/)** | Authored single-source JSON (`LMH25 2023` fields, user guides, 4 spotlight tours, keyboard shortcuts, `whats_new.json` release notes, and 9-clause `BECWeb` Data Use Agreement) compiled into `app/resources/help_bundle.json`. |
| **[`site/`](./site/)** | BC Government Design System (`BC Sans`, `#003366` BC Navy, `#FCBA19` Gold) zero-API-call static-manifest release & documentation portal (<https://boostao.github.io/vpro/>). |
| **[`scripts/`](./scripts/)** | Help bundle compiler (`build-docs-src.mjs`), declarative external fixture provisioner (`setup-fixtures.py`), OKF/lockstep checkers (`check-okf.py`, `check-dep-lockstep.py`), cross-platform release orchestrator (`release.py`, `release-windows.ps1`), and portal/packaging tests (`scripts/tests/`). |
| **[`.github/`](./.github/)** | Unified CI/CD (`ci.yml`, `pages.yml`, `release.yml`, `web-deploy.yml`), [Copilot instructions](./.github/copilot-instructions.md), and domain agents (`vba-analyzer`, `vproguy`). |
| **[`archive/`](./archive/oct2026-parity-ledgers/)** | Historical October 2026 parity ledgers preserved strictly for provenance reference. |

---

## Authoritative Documentation (`okf/`)

- **Master Manifest & BEC Domain Taxonomy:** [`okf/index.md`](./okf/index.md)
- **System Architecture (`app/` 4-Layer Go DAG + `r/` R SDK + `vpro-web`/`vpro-sync`):** [`okf/02_present_state/system_architecture.md`](./okf/02_present_state/system_architecture.md)
- **Capability & Client Triage Matrix:** [`okf/02_present_state/capability_matrix.md`](./okf/02_present_state/capability_matrix.md)
- **Canonical `VP08` Data Dictionary & 2026 Standards:** [`okf/02_present_state/data_dictionary.md`](./okf/02_present_state/data_dictionary.md)
- **Empirical Access & BEC Oracles (`9` Specs):** [`okf/02_present_state/oracles/`](./okf/02_present_state/oracles/)
- **Governance, GIS, Interchange & Automation Specs:** [`okf/03_future_architecture/analytics_and_governance.md`](./okf/03_future_architecture/analytics_and_governance.md) · [`intelligent_automation_and_abstractions.md`](./okf/03_future_architecture/intelligent_automation_and_abstractions.md) · [`documentation_help_and_release_portal.md`](./okf/03_future_architecture/documentation_help_and_release_portal.md)
- **Deep Engineering Playbooks:** [`desktop_app_engineering.md`](./okf/05_engineering_and_agents/desktop_app_engineering.md) · [`r_sdk_engineering.md`](./okf/05_engineering_and_agents/r_sdk_engineering.md) · [`web_readonly_deployment.md`](./okf/05_engineering_and_agents/web_readonly_deployment.md)

---

## Developer Build & Validation Quickstart

### Prerequisites
- **Desktop (`app/`):** Go `1.27+` (`CGO_ENABLED=1`), Node `24+`, `wails3` (`v3.1.0`), plus GTK4/WebKitGTK 6.0 dev packages on Linux or MinGW/LLVM-MinGW + `makensis` on Windows.
- **R Companion SDK (`r/`):** R `>= 4.4.0` (`Rscript`), `quarto` CLI (optional), and `air` formatter (optional).

```bash
# --- Desktop Workstation (app/) ---
(cd app && wails3 dev)                                         # Live native dev window
(cd app && wails3 generate bindings -ts -i)                    # Regenerate TS interface bindings (-i required)
(cd app/frontend && npm test && npm run check && npm run build)
(cd app && GOTOOLCHAIN=go1.27.4+auto go test ./...)
(cd app && wails3 task linux:build)
(cd app && wails3 task windows:build)

# --- Headless R Companion SDK (r/) ---
(cd r && Rscript -e "roxygen2::roxygenise()")
(cd r && Rscript -e "testthat::test_local(stop_on_failure = TRUE)")
(cd r && R CMD build . && R CMD check --no-manual vpro_*.tar.gz && rm -rf vpro_*.tar.gz vpro.Rcheck)

# --- OKF Hygiene, Dependency Lockstep, Offline Help Bundle, Release Portal & Packaging Checks ---
python3 scripts/check-okf.py && python3 scripts/check-dep-lockstep.py
python3 -m unittest discover -s scripts/tests -p 'test_*.py'
node scripts/build-docs-src.mjs && node site/build.mjs && node --test scripts/tests/downloadPortal.test.cjs
```

## Governance, Roadmap & Security

- **[Product Roadmap](./ROADMAP.md)** — Multi-horizon trajectory (`v2.0` foundation -> `v2.1–v2.2` Provincial Cloud `BECMaster` & Web Explorer rollout -> `v3.0` Field Tablet Capture, Card Transcription & Companion Forestry Modules).
- **[Contributing & Release Runbook](./CONTRIBUTING.md)** — 4-tier dependency update policy, annual `BECdb`/`BCPlantTaxonomy` standards ingestion, 5-tier testing pyramid, plain-language copy rules, and BC field-season release cadence.
- **[Security & Ecological Data Custody](./SECURITY.md)** — Vulnerability reporting, encrypted Cloud `BECMaster` access controls, rare-species coordinate protection, and local-first `VP08` data safety.

## License

Licensed under the [Apache License, Version 2.0](./LICENSE).
