---
title: "Documentation, Offline F1 Help & Release Portal Architecture"
status: proposed
type: proposal
verified_at: "2026-12-12"
---

# In-App Contextual Help, Guided Onboarding & Official Release Portal Architecture

> **Navigation:** [Master Index](../index.md) | **Future Architecture:** [Transition & Adoption](./transition_and_adoption.md) · [Next-Gen Entry & OCR](./next_gen_entry_ocr.md) · [Analytics & Governance](./analytics_and_governance.md) · [Target Stack Recommendation](./target_stack_recommendation.md) · [Automations & Abstractions](./intelligent_automation_and_abstractions.md) · `Docs, Help & Release Portal` | **Related:** [Capability Matrix](../02_present_state/capability_matrix.md) · [Decisions & Gaps](../04_evidence_and_sources/decisions_and_gaps.md)

---

## 1. Historical Deficit Audit & `v2.0.0` Resolution Summary

Cross-examining legacy `VPro64` documentation assets against the October 2026 `VPro Desktop` (`app/`) baseline (`51d29cf`) identified two user-facing delivery gaps—**both now remediated in Wave 5 (`2928fd7`, `8182ee7`, `aa99f9e`, `56d4062`) and aligned to the `v2.0.0` CBC plain-language baseline**:

### 1.1 Pre-Wave 5 In-App Help Deficit $\rightarrow$ Resolved in `HelpService` (`8182ee7`)
* **Legacy Baseline (`VPro64`):** Shipped compiled offline HTML Help (`VPro.chm`), **26 task-specific PDF/DOCX guides** (`VPro64/Helpfiles/`), `F12` contextual help (`Macros/AutoKeys.txt`), inline `LMH25` code legends on data-entry tabs (`Veg Other`), `About VPro` (`USysAbout`), and a 48-entry startup `What's New` log (`tblWhatsNew`).
* **Pre-Wave 5 State (`51d29cf`) $\rightarrow$ `v2.1.0` Production State (`D-21`):** Formerly a single disabled `What's New` stub; now ships a full **100% offline `HelpService` + `HelpDrawer.svelte` + `OnboardingTour.svelte`** authored in `docs-src/*.json` (using the CBC plain-language user lexicon and `whatsNew` condenser in [`CONTRIBUTING.md`](../../CONTRIBUTING.md#6-user-facing-voice--plain-language-lexicon-cbc-standard)) and compiled by `scripts/build-docs-src.mjs` into embedded `app/resources/help_bundle.json`: **`50` LMH25 (2023) & VP08 F1 field cards** (covering Site, Soil, Wetland organic soils, Vegetation, Mensuration, SIVI, Admin, Other, Metadata, and Audit) + `3` interactive decision keys, **`7` section-anchored User Guides (`31` sections)** distilling the 2004 `VProXP_Userguide.pdf` (including the `VPro 64 -> 2.0` quick locator, Three Golden Rules, Appendix 1 Report Codes & Formulas, Option C workflows—6-table Plot Profiling, By Species Attribute bulk lumping, Hierarchy Bulk & Merge, Table of SUs with Plots, Summary Veg Quick Options, and opt-in Bulk Photo Folder Import + Undo—and the 7-step `Sample.db` worked classification tutorial), **`8` guided tours** (`4` core + `4` 60-second screen-aware task micro-tours) with bidirectional Guide $\leftrightarrow$ Tour deep-linking, `?` keyboard shortcut cheat-sheet, `What's New` unread counter, lock-safe `Reset Workspace to Sample`, and `About VPro & Standards Libraries`. A standalone printable PDF User Manual remains explicitly deferred per `D-21` pending Deborah Obrist and Will MacKenzie's written Project ID & Standards metadata specification.

### 1.2 Pre-Wave 5 Deployment Portal Audit $\rightarrow$ Resolved in `site/` (`aa99f9e`, `56d4062`)
The October 2026 draft page (`docs/index.html` @ `51d29cf`) had five production defects, all resolved in the current **`site/` $\rightarrow$ `site/dist` BC Gov Design System portal** deployed by `.github/workflows/pages.yml`:
1. **Compiled CSS & Self-Hosted `BC Sans` WOFF2 (Play CDN Eliminated):** Removed runtime `cdn.tailwindcss.com` and consumer emojis in favor of self-hosted `BCSans-*.woff2` + `ibm-plex-mono-*.woff2` (`site/fonts/`) and compiled BC Gov Design System CSS (`#003366` BC Navy, `#FCBA19` Gold).
2. **Accurate `VPro` & `vuser.ca` Branding:** Corrected product identity to **`VPro`** (*VENUS — Vegetation and Environment NexUS — Professional*), historical lineage to **`VPro 64` (`vuser.ca`)**, macOS bundle to **`VPro.app`**, and embedded the official 9-clause `BECWeb` Data Use Agreement (`docs-src/data_use_agreement.json`).
3. **Zero-Rate-Limit Static `release-manifest.json` (`scripts/release.py sync-release-manifest`):** Eliminated browser `api.github.com` calls (`60 req/hr` corporate NAT exhaustion), hydrating `site/release-manifest.json` at CI build time with populated `<noscript>` direct download links and copyable SHA-256 badges (clean `v2.0.0` baseline).
4. **Isolated Public Artifact (`site/dist` vs. `archive/oct2026-parity-ledgers/`):** `.github/workflows/pages.yml` uploads strictly `site/dist`, keeping archived engineering contracts out of GitHub Pages.
5. **Phase 1 Unsigned Checksum Policy (`D-02`) & Phase 2 Code Signing Option:** Phase 1 installers publish unsigned (`"unsignedNotice": true`) with explicit `SHA256SUMS.txt` verification; optional OV/EV Authenticode and Apple Developer ID notarization remain ready to enable once funded by BC Gov / MoF.

---

## 2. Single-Source Documentation & Offline In-App Help Architecture

To eliminate drift between web documentation (`BECWeb 2.0` / Release Portal) and offline field laptops, VPRO 2.0 adopts a **Single-Source Markdown/Quarto Pipeline** feeding both the static website and an embedded, 100% offline **In-App Help & `LMH25` Reference Drawer**:

```mermaid
flowchart LR
    subgraph Source["Single-Source Authoring (docs-src/)"]
        Guides["Task Workflows & Migration Guides (.md / .qmd)<br/>• Migrating from VPro 64<br/>• FS882 / SIVI Entry & Shortcuts<br/>• SU, Profiling, Lumping & Reports"]
        LMH["Structured LMH25 (2023) Field Dictionary (JSON/MD)<br/>• SITE 1–37, SOIL 1–34, VEG 1–10, SIVI 1–52<br/>• Keys 9.3, 9.4 (rSMR), 9.6 (rSNR), Cover Charts"]
        WhatsNew["Structured Release & Library Changelog<br/>(Replaces legacy tblWhatsNew)"]
    end

    subgraph Build["CI Compile Step"]
        Bundle["Embedded App Help Index (resources/help-bundle.json)<br/>+ Pre-Built MiniSearch / FlexSearch Index"]
        WebOut["Static Public Docs & Release Portal (_site/)<br/>+ Quarto BECWeb 2.0 Hub (Schedule A 6)"]
    end

    subgraph AppUX["VPro Desktop (app/) Offline UX (Svelte 5)"]
        F1["Contextual F1 Slide-Over Drawer<br/>Auto-jumps to focused FS882/SIVI field's<br/>LMH25 (2023) definition, codes & soil/SMR key"]
        Tours["Interactive Step-by-Step Guided Tours<br/>Non-destructive spotlight walkthroughs on Sample.db"]
        About["Help Menu Suite (Navigation.svelte)<br/>• Searchable User Guide (F1) · Shortcuts (?)<br/>• What's New · About & VLists/BECdb Stamps"]
    end

    Guides --> Bundle --> AppUX
    LMH --> Bundle
    WhatsNew --> Bundle
    Guides --> WebOut
    LMH --> WebOut
    WhatsNew --> WebOut
```

### 2.1 Four Core In-App Help Capabilities (`HelpService` + `HelpDrawer.svelte`)

1. **Context-Sensitive `F1` Field & `LMH25 (2023)` Inspector (`100% Offline`):**
   * Bind a `data-help-id` attribute (e.g., `site.moisture_regime`, `humus.upper_depth`, `veg.cover6`, `sivi.plot_type`) to every input in `HeaderEditor.svelte`, `FS882Form.svelte`, `TwoPageEntryEditor.svelte`, and report option panels.
   * Pressing **`F1`** (or clicking the subtle `?` icon on any section header) opens a non-modal right-hand **Help Drawer** pinned directly to that field's **`LMH25 (2023)`** specification: field number, measurement unit, valid picklist codes (`USysTableOfLists`), directional rules (e.g., upward upland humus depth `12 -> 9 cm`), interactive `rSMR`/`rSNR` decision keys (`Keys 9.3–9.6`), and the visual `% Cover` comparison chart (`LMH25_2023_web.pdf` p. 274).
2. **"Coming from VPro 64" Interactive Guided Tours & Screen-Aware Micro-Tours (`OnboardingTour.svelte`):**
   * Ship **`8` interactive spotlight tours** (`4` core tours + `4` 60-second screen-aware task micro-tours) running safely against `Sample.db`, each bidirectionally linked (`guideTarget` $\leftrightarrow$ `tourTarget`) to its matching F1 User Guide section:
     * *Core Tour 1 — Work Space, Account Access & Import:* Left `#project-context` sidebar (replaces floating `Data Centre`), top-header VPro Account sign-in, importing `.mdb`/`.accdb` (`VP05`–`VP08`, mensuration, standalone SU/Hierarchy) into SQLite, and VPro64/open interchange.
     * *Core Tour 2 — Classic 4-Card FS882 & Datasheet Entry:* Paper-faithful Site/Soil/Veg/Mensuration Card 4, editable library dropdowns, on-demand Review Plots, SIVI Field Card, and compact Multi-Plot Datasheet editing.
     * *Core Tour 3 — SU / Hierarchy Explorer & Combine Species:* Dual-pane `SU`/`Hierarchy` tree, Flat SU Table with Excel import, tilde (`~`) breakpoints, Hierarchy Bulk & Merge tools, 6-table Plot Profiling, and Combine Species (presets, wildcards & By Species Attribute bulk lumping).
     * *Core Tour 4 — Full-Bleed BGC v13 Map, Analysis & Reports:* BGC v13 map with DRA Roads, Draw/Measure & 1-step KML, live BEC differential diagnostics, all 7 compact VPro64-style reports (including Table of SUs with Plots and Summary Veg Quick Options), and R/Quarto guides.
     * *4 Screen-Aware 60-Second Task Micro-Tours:* `micro-vpro64-quick-start`, `micro-fs882-entry-qa`, `micro-classification-lumping`, and `micro-map-reports-sample` surfaced contextually based on the user's active view.
3. **Keyboard Shortcut Overlay (`Ctrl+/` or `?`):** Instant modal cheat-sheet listing every keyboard accelerator (`Enter`, `Shift+Enter`, `Ctrl+Tab`, `Ctrl+F` Find Plot, `Ctrl+S` Save, `F1` Field Help, `Esc` revert).
4. **Functional `Help` Menu (`Navigation.svelte:78`):**
   * `VPRO User Guide & LMH25 Reference (F1)`
   * `Interactive Walkthroughs`
   * `Keyboard Shortcuts (?)`
   * `What's New / Release Notes` (highlighting unread updates since last launch, preserving `VPro64` `frmWhatsNew` behavior)
   * `Reset Workspace to Sample` (safe non-destructive recovery, replacing Orange-marked `Set all to Sample` on `VPro2.0_Functions` p. 19)
   * `About VPRO & Standards Libraries` (displays exact app build SHA, SQLite schema `VP08`, active `VLists` species list version/hash, `BECdb` version, and support contact).

---

## 3. Official BC Government-Standard Release & Documentation Portal

### 3.1 Visual Design System & Institutional Polish (`@bcgov/design-tokens`)
To replace `vuser.ca` (`http://vuser.ca/vpro64/index.htm`) and unify seamlessly with **`BECWeb 2.0` (`RE26OCF433` Schedule A `6`)**, the public release and documentation portal must adhere to the **BC Government Digital Design System** (` WCAG 2.1 AA+`):

| Design Token / Element | Specification | Replaces in Draft `docs/index.html` |
|---|---|---|
| **Typography** | **`BC Sans`** (`@bcgov/bc-sans` self-hosted WOFF2) for UI/headings + **`IBM Plex Mono`** for checksums, CLI snippets, and BEC codes (`SBS dk 1 /01`). | System generic sans + uncompiled CDN styles. |
| **Color Palette** | **BC Navy (`#003366`)** primary header/authority bar with **BC Gold (`#FCBA19`)** `2px–4px` bottom rule; **Surface White (`#FFFFFF`)** & **Light Neutral (`#F2F2F2`)**; **Text (`#313132`)**; **Semantic Status** (`#2E8540` Verified/Success, `#FCBA19` Advisory, `#D8292F` Alert); subtle forest accent (`#1E5128`) reserved strictly for BEC program secondary badges. | Consumer emerald gradients & Tailwind Play CDN. |
| **Iconography & Tone** | Clean monochrome **Lucide / official platform SVG icons** (Windows, Apple, Linux, Checksum Shield, Book, Map); **zero emojis**; authoritative plain-language government technical writing. | Emojis (`🌲 🪟 🍎 🐧`) & `"Wails Edition"` internal naming. |
| **Branding & Crest Governance** | Official product name **`VPro`** (*VENUS — Vegetation and Environment NexUS — Professional*), branded for **B.C. Ministry of Forests, Research Branch — Biogeoclimatic Ecosystem Classification (BEC) Program** (`https://www.for.gov.bc.ca/hre/becweb/`). Fix historical copy to **`VPro 64`** & **`vuser.ca`**, and embed the official 9-clause **MoF BEC Data Use Agreement & citation block** (`BECWeb/resources/information-requests/Data-request-use.html`) on public dataset downloads. | Inaccurate `"VPRO 6.x & vprouser.ca"`, `"Wails Edition"`, & generic footer. |

### 3.2 Zero-Rate-Limit Static Release Architecture & Code Signing

```mermaid
flowchart LR
    Tag["Git Tag v2.x.y Push"] --> BuildCI["GitHub Actions Release Matrix<br/>• Win amd64 & arm64 (OV/EV Authenticode Signed)<br/>• macOS Universal .dmg (Developer ID + Notarized)<br/>• Linux amd64 & arm64 (.deb / .rpm / .tar.gz)"]
    BuildCI --> Manifest["Generate Static release-manifest.json<br/>+ SHA256SUMS.txt + SBOM<br/>(Baked at Build Time — Zero Browser API Calls!)"]
    Manifest --> SiteBuild["Vite / Quarto Static Build (site-dist/)<br/>Compiled CSS · BC Sans WOFF2 · User Guides ·<br/>Excludes Internal *_CONTRACT.md Dev Specs"]
    SiteBuild --> Deploy["Deploy Dedicated Artifact to Pages / BECWeb 2.0"]
```

1. **Eliminate Runtime `api.github.com` Calls (`release-manifest.json`):**
   * During `.github/workflows/release.yml`, generate a signed static **`release-manifest.json`** (containing latest stable version, optional preview/RC channel metadata, exact byte sizes, release dates, direct asset URLs, SHA-256 digests, and bundled `VLists`/`BECdb` versions) and commit/inject it into the static site build.
   * Result: **Zero `60 req/hr` IP rate-limiting** on `gov.bc.ca` networks, instant first-paint rendering with `<noscript>` static fallback links already populated in HTML, and clean support for both **Preview/RC** and **Stable** channels during client UAT (`Email 0003`).
2. **Isolate Public Site Source (`site/` vs. `docs/`):**
   * Move internal engineering parity specs (`docs/*_CONTRACT.md`, `MIGRATION_EVIDENCE.md`) out of the published web root; compile the portal with Vite/Tailwind CLI (or Quarto) into `site/dist` and upload *only* `site/dist` in `.github/workflows/pages.yml` (removing `enablement: true` once Pages is configured in repo settings to prevent `HTTP 403/404` deploy failures).
3. **Enterprise Code Signing & Trusted Installers:**
   * **Windows (`amd64` & `arm64`):** Sign both `vpro.exe` and the NSIS installer via **Azure Trusted Signing / OV-EV Authenticode** so BC Government Windows 11 Defender SmartScreen & AppLocker trust the installer without command-line workarounds.
   * **macOS (`Universal .dmg`):** Rename bundle from `vpro-wails.app` to **`VPRO.app`**, sign with Apple `Developer ID Application`, and `xcrun notarytool` staple so Gatekeeper opens cleanly on first click.
4. **Rich Release Portal Information Architecture:**
   * **Hero & One-Click Smart Download:** Auto-detected OS/arch primary installer button + file size, release date, bundled **Provincial Species List (`v15+`) / `BECdb (`v12+`)** stamps, and one-click copyable SHA-256 badge.
   * **"Migrating from VPro 64" Quick-Start Strip:** 3 visual cards (*1. Install VPRO 2.0 — No Access Runtime Needed*, *2. Import Existing `.accdb`/`.mdb` Projects*, *3. Sync Standards & Export Reports*).
   * **Searchable Online Documentation & `LMH25 (2023)` Field Reference:** Same content as the in-app `F1` drawer, deep-linkable by URL for email/Teams support.
   * **Version Archive & Changelog Ledger:** Clean tabular release history (mirroring the clarity ecologists valued on `vuser.ca`, upgraded to modern government standards) plus direct links to `BECWeb 2.0` and the Public `BECMaster` map portal.
