# Copilot Instructions — VPro 2.0 (`Boostao/vpro`)

Treat [`AGENTS.md`](../AGENTS.md) as the single source of truth for monorepo architecture, `VP08`/`LMH25`/Cloud `BECMaster` invariants, and workflow rules. Read [`okf/index.md`](../okf/index.md) and the scoped contract for the subsystem you modify before editing non-trivial code — do not duplicate rules into this file:

- **Desktop Workstation (`app/`):** [`app/AGENTS.md`](../app/AGENTS.md) → [`okf/05_engineering_and_agents/desktop_app_engineering.md`](../okf/05_engineering_and_agents/desktop_app_engineering.md)
- **Headless R Companion SDK (`r/`):** [`r/AGENTS.md`](../r/AGENTS.md) → [`okf/05_engineering_and_agents/r_sdk_engineering.md`](../okf/05_engineering_and_agents/r_sdk_engineering.md)
- **Knowledge & Empirical Oracles (`okf/`):** [`okf/AGENTS.md`](../okf/AGENTS.md) → [`okf/index.md`](../okf/index.md) & [`okf/02_present_state/oracles/`](../okf/02_present_state/oracles/)

## Quick Verification

```bash
# OKF v0.3 hygiene, dependency lockstep, help bundle, BC Gov portal & script tests
python3 scripts/check-okf.py && python3 scripts/check-dep-lockstep.py
python3 -m unittest discover -s scripts/tests -p 'test_*.py'
node scripts/build-docs-src.mjs && node site/build.mjs && node --test scripts/tests/downloadPortal.test.cjs

# Desktop workstation (app/)
(cd app/frontend && npm test && npm run check && npm run build)
(cd app && GOTOOLCHAIN=go1.27.4+auto go test ./...)

# Headless R Companion SDK (r/)
bash scripts/format-r.sh
(cd r && Rscript -e "roxygen2::roxygenise()" && Rscript -e "testthat::test_local(stop_on_failure = TRUE)")
```
