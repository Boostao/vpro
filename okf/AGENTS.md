# `okf/` — Self-Curating Operational Knowledge Framework Protocol (OKF v0.3)

**Read root [`../AGENTS.md`](../AGENTS.md) and [`./index.md`](./index.md) before editing any specification.** Every engineering change that alters architecture, exports, Wails RPCs, or settled domain policies must leave `okf/` synchronized in the same commit.

## 1. Zero Stray Markdown Rule (Enforced Allowlist)

- **Never create ad-hoc `.md` notes** (`*_NOTES.md`, `*_AUDIT.md`, `*_DESIGN.md`, `TODO.md`) inside `app/`, `r/`, `site/`, `docs-src/`, or `scripts/`.
- Only allowlisted markdown paths declared in [`../okf.toml`](../okf.toml) and [`../scripts/check-okf.py`](../scripts/check-okf.py) may exist in the repository:
  - Root docs & entrypoints: `README.md`, `CONTRIBUTING.md`, `SECURITY.md`, `ROADMAP.md`, `AGENTS.md`, `CLAUDE.md`
  - Scoped agent rules: `app/AGENTS.md`, `r/AGENTS.md`, `okf/AGENTS.md`
  - Subdir README/NEWS/ORIGIN docs: `r/README.md`, `r/NEWS.md`, `app/internal/accessreader/third_party/mdbtools/ORIGIN.md`
  - Automation & skills: `.github/**/*.md`, `.agents/skills/**/*.md`
  - Knowledge & archives: `okf/**/*.md`, `archive/**/*.md`
- Machine-specific paths belong exclusively in gitignored `.agents.local.md` (template: [`.agents.local.md.example`](../.agents.local.md.example)) — never commit personal paths.

## 2. Directory Lifecycle, Frontmatter & In-Place Truth Rules

Every `.md` document under `okf/` (except this `okf/AGENTS.md`) requires valid **OKF v0.3 YAML frontmatter** (`title`, `status`, `type`, `verified_at`; root `okf/index.md` also requires `okf_version: "0.3"` and stays `<= 10 KB`):

| Directory | Frontmatter `status` | Lifecycle Role & Editing Rule |
|---|---|---|
| **`01_history_and_evolution/` & `../archive/`** | `frozen` | **Immutable historical provenance.** Never treat as active product scope or feature gating. |
| **`02_present_state/` & `05_engineering_and_agents/`** | `active` | **Living, in-place truth of `HEAD`.** Overwrite stale facts in place (counts, symbol names, file paths, `Status:` banners). **Never append dated changelogs.** |
| **`03_future_architecture/`** | `proposed` | **Unbuilt Phase 2+ proposals.** Graduate to `02_present_state/` when shipped and update [`index.md`](./index.md). |
| **`04_evidence_and_sources/`** | `active` | `citations_index.md` + canonical ADR register [`decisions_and_gaps.md`](./04_evidence_and_sources/decisions_and_gaps.md). Append unique `### D-XX:` entries only for settled decisions or client sign-offs. |

## 3. Same-Commit Synchronization Trigger & Hygiene Gate

Update `okf/` **in the same commit** whenever a change modifies:
1. **`r/NAMESPACE` exports or `r/R/*.R` / `r/vignettes/` / `r/inst/quarto/` counts** → update [`index.md`](./index.md) and [`05_engineering_and_agents/r_sdk_engineering.md`](./05_engineering_and_agents/r_sdk_engineering.md).
2. **Wails services (`app/main.go`), `app/internal/*` DAG layers, or frontend views** → update [`index.md`](./index.md), [`02_present_state/system_architecture.md`](./02_present_state/system_architecture.md), and [`05_engineering_and_agents/desktop_app_engineering.md`](./05_engineering_and_agents/desktop_app_engineering.md).
3. **Domain/BEC oracle rules or policy approval status** → update [`02_present_state/oracles/`](./02_present_state/oracles/) and log a `### D-XX:` entry in [`04_evidence_and_sources/decisions_and_gaps.md`](./04_evidence_and_sources/decisions_and_gaps.md).
4. **Any new `.md` file under `okf/01_*`..`okf/05_*`** → add OKF v0.3 YAML frontmatter and register it in [`index.md`](./index.md).

Before committing, run the vendored Blueprint OKF v0.3 checker (which also executes [`../scripts/okf_checks.d/vpro_domain_parity.py`](../scripts/okf_checks.d/vpro_domain_parity.py)):

```bash
python3 scripts/check-okf.py
```
