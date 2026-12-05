# VPro Product Roadmap (`Boostao/vpro`)

This roadmap outlines the planned milestones for **VPro** (*VENUS — Vegetation and Environment NexUS — Professional*) across **VPro Desktop**, the **`vpro` R Companion Package**, **VPro Web Explorer**, and **Provincial Cloud `BECMaster`** for the **B.C. Ministry of Forests, Research Branch — BEC Program**.

*(Aligned with the client function review and long-term architecture notes in [`okf/03_future_architecture/`](./okf/03_future_architecture/target_stack_recommendation.md) and [`okf/04_evidence_and_sources/decisions_and_gaps.md`](./okf/04_evidence_and_sources/decisions_and_gaps.md).)*

---

## Horizon 1 — Desktop & R Companion Foundation (`v2.0` Complete · `v2.1` Preview Active)

**Goal:** Deliver a reliable daily replacement for Microsoft Access `VPro 64` that field technicians, regional BEC ecologists, and quantitative analysts can count on.

- **Verified VPro 64 Workflow Parity & Client-Guided Ergonomics:** Classic 4-Card `FS882` with Mensuration Card 4 (`_TreePlot` and `_Trees`) across 4 display layouts and an Access-style Record Selector, `Two-Page` and `SIVI` forms with optional extended shrub layers, multi-plot 11-table Datasheet editing (including optional Mensuration tables), streamlined 8-menu Work Space, project create/save-as/split/compare/3-way merge, vegetation duplicate cleanup, Site Unit / Hierarchy / Lumping / Plot Profiling, `LMH25 (2023)` field checks, compact VPro64-style reports with instant HTML preview and direct Quarto Unit Reports, live `BGC v13` 3D Map with offline field caching and hybrid basemaps, `VPro64` (`.db`) export + Access `.accdb`/`.mdb` import + `TurboVeg 3` / GeoPackage / `.rds` / `.xlsx` / PDF exchange, and live BEC diagnostic synthesis under a dedicated `Analysis` menu.
- **Unified BC Government Design & Branding:** Consistent BC Government Navy and Gold visual language (`BC Sans` and crisp custom icons) across VPro Desktop, VPro Web Explorer, the download and documentation portal, and the `vpro` R package reference site.
- **Field-Ready Screen Layouts & Accurate Guided Tours:** Smooth layouts across desktop monitors, `1366×768` field laptops, ruggedized field tablets (`1024×768` / `768×1024`), and narrow windows (`390×844`), paired with self-adjusting step-by-step tours and a one-click standards stamp under `Help -> About`.
- **Streamlined `vpro` R Companion API & Cross-Tool Agreement:** `92` exported R functions—including `vpro_login()` for unified Cloud `BECMaster` access—backed by automated checks confirming identical ecological calculations between VPro Desktop and R.
- **Clean, Maintainable Project Structure:** Well-organized code modules, self-contained fixtures and tests, and automated multi-screen quality checks.

---

## Horizon 2 — Provincial Cloud `BECMaster` & `BECWeb 2.0` (`v2.1–v2.2` — In Progress)

**Goal:** Transition regional BEC projects from emailed database attachments to a shared, auditable provincial repository while preserving fast offline field work.

- **VPro Account Sign-In, Custodian Roles & Unified Cloud Sync (In `v2.1` Preview):** Self-contained VPro Account sign-in with long-lived offline field access and in-app Custodian `Users & Roles` management (`Read-only`, `Staging (3-way merge)`, `Direct Edit & Admin`) works across VPro Desktop, VPro Web Explorer, and R (`vpro_login()`), connecting Cloud `BECMaster` Sync over an encrypted web connection with no separate database credentials and automatic 10 km rare-species coordinate protection. Optional BC Government single sign-on (`IDIR` / `BCeID`) remains ready once client credentials are issued.
- **Map-First Web `BECMaster` Explorer & Public `BECWeb 2.0` Rollout:** Read-only Map-First Web Explorer (live `BGC v13` map, Region/Project/Bounding Box/BGC/quality filters, read-only FS882 plot cards, reports, and 6-format subset downloads) is live in preview; next step is production Ministry hosting sign-off, rare-species coordinate policy confirmation, and public online Site Unit guides.
- **Approved Regional `BECdb` Unit Additions & Production Custodian Workflows:** Enable regional ecologists to propose new site series or site units and transition regional teams onto production pre-upload compliance checks, conflict-checked 3-way merge review, tamper-evident audit logs, download tracking, and dated `BECMaster` snapshots.

---

## Horizon 3 — Field Mobility, Card Transcription & Forestry Companions (`v3.0`)

**Goal:** Eliminate post-field transcription bottlenecks and integrate companion forestry workflows once Cloud `BECMaster` is proven in daily use.

- **Code-Signed Windows & Notarized macOS Installers:** Add official Windows Authenticode and Apple Developer ID signing so installers open without security warnings on managed BC Government workstations.
- **Offline Field Tablet Capture:** Mobile-friendly offline plot entry for rugged tablets in zero-connectivity field sites with clean, conflict-free upload into VPro Desktop and Cloud `BECMaster`.
- **Assisted Field Card Transcription:** Optional local handwriting recognition for scanned `FS882` and `FS1333` Rite-in-the-Rain field cards, guided by `BCPlantTaxonomy` species lists and `LMH25` horizon/substrate rules with side-by-side human review.
- **Deferred Utilities & Companion Forestry Modules:** Evaluate and add deferred utilities (`Herbarium`, `Colour-Theme`, `Hierarchy Diagram`, `Print All Labels`) and companion forestry workbenches (standalone `VTrees` timber volume / Kozak taper / SiteTools integration beyond FS882 Card 4 mensuration, Coarse Woody Debris `CWD`, and Wildlife Habitat Assessment `WHA`) tracked in [`okf/04_evidence_and_sources/decisions_and_gaps.md`](./okf/04_evidence_and_sources/decisions_and_gaps.md).
