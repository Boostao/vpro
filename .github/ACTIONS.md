# `Boostao/vpro` GitHub Actions, Composite Actions & CODEOWNERS

This directory holds the continuous integration, nightly dev builds, cross-platform release packaging, DigitalOcean web deployment, GitHub Pages deployment, upstream security/CRAN canary checks, reusable composite actions, Dependabot configuration, and repository ownership rules for **`Boostao/vpro` (`VPro` 2.0)**.

---

## 1. CODEOWNERS, Environments & Execution Policy

- **[`CODEOWNERS`](./CODEOWNERS)** assigns global ownership (`*`) to **`@Boostao/boostao-dev`**, **`@meztez`**, **`@FrankBornais`**, and **`@nic-gauthier`**.
- **Automatic Workflow Execution**: Manual reviewer approval gates (`actions-approval` and required reviewers on `github-pages`) are disabled so pushes to `main`, scheduled nightly dev builds, manual dispatches, and GitHub Pages deployments run automatically without manual approval.
- **GitHub Environments**:
  - `github-pages` — used by `pages.yml` (`deploy`), `dev-builds.yml` (`deploy-pages`), and `release.yml` (`deploy-pages`); retains `main`-branch deployment policy only (required by `actions/deploy-pages@v5`), with no required reviewers.
  - `dev` & `prod` — used by `web-deploy.yml` (`deploy-dev` and `deploy-prod`) to scope DigitalOcean Droplet SSH and optional Central Account Auth / Cloud `BECMaster` Sync secrets and variables.
- **Fork PR Contributor Approval Policy** remains set to `all_external_contributors` so external fork pull requests require maintainer approval prior to running workflows.

---

## 2. Workflow & Automation Inventory

| File | Name | Triggers & Concurrency | Jobs & Runners | Responsibilities |
|---|---|---|---|---|
| [`workflows/ci.yml`](./workflows/ci.yml) | **CI** | `pull_request` $\rightarrow$ `main`<br>`push` $\rightarrow$ `main`<br>(`ci-<workflow>-<ref>`, `cancel-in-progress: github.ref != 'refs/heads/main'`) | 1. `changes` (`ubuntu-24.04`)<br>2. `portal-and-scripts` (`ubuntu-24.04`)<br>3. `app-frontend` (`ubuntu-24.04`)<br>4. `app-backend` (`ubuntu-24.04` + `postgres:16`)<br>5. `app-web` (`ubuntu-24.04`)<br>6. `app-web-playwright` (`ubuntu-24.04`)<br>7. `r-cmd-check-linux` (`ubuntu-24.04` $\times$ R `release` on PR, `release` & `4.4` on push + `postgres:16`)<br>8. `r-cmd-check-cross-os` (`windows-latest`, `macos-latest` $\times$ R `release`)<br>9. `rsidecar-integration` (`ubuntu-24.04`)<br>10. `website-dry-run` (`ubuntu-24.04`, PR only) | Path-filters pushes & PRs via `dorny/paths-filter@v4`; enforces lockstep/brand/OKF/help/shell/YAML hygiene; runs Svelte Prettier check, unit tests, `svelte-check`, and Vite build (+ advisory `npm audit --omit=dev`); runs Go `gofmt`, `go mod tidy -diff`, `go vet`, Wails bindings drift check, expanded `-race` (`TMPDIR=/dev/shm`), 4-shard `internal/integration`, sequential `-p 1` scale suite, Linux desktop build (+ advisory `govulncheck`); verifies headless `cmd/vpro-{web,sync,snapshot}` RPC allowlist, zero Wails/`accessreader` imports, `-race`, builds, and deploy script/YAML checks; runs Playwright Chromium smoke across 4 viewports; runs `R CMD check --no-manual --as-cran` against seeded PostgreSQL 16 `BECMaster`; tests Go $\leftrightarrow$ R sidecar contract; dry-runs unified `/`, `/r/`, and `/blueprint/` website on PRs. |
| [`workflows/dev-builds.yml`](./workflows/dev-builds.yml) | **Nightly Dev Builds** | Daily `schedule` (`0 9 * * *` — 09:00 UTC)<br>`workflow_dispatch` (`force`, `skip_ci_check`)<br>(`dev-builds-main`, `cancel-in-progress: true`) | 1. `plan` (`ubuntu-24.04`)<br>2. `build-windows` (`windows-2022` `amd64`)<br>3. `build-linux` (`ubuntu-24.04` `amd64`)<br>4. `build-vpro64-bridge` (`ubuntu-24.04`)<br>5. `publish-dev` (`ubuntu-24.04`)<br>6. `deploy-pages` (`ubuntu-24.04`, env `github-pages`) | Checks passing CI & `app/` changes (`scripts/release.py dev-plan`); builds Windows x64 per-user NSIS installer and Linux x64 `.deb`/`.rpm` pointed at `RELEASE_AUTH_SERVER_URL=https://vpro.devl.boostao.ca` plus `vpro64-sqlite-bridge.zip`; generates `SHA256SUMS.txt` & `dev-build.json`; publishes `--prerelease` (never `latest`), verifies downloaded bytes, prunes to last 5 dev builds (`prune-dev --keep 5`), and refreshes the GitHub Pages Dev Builds tab. |
| [`workflows/release.yml`](./workflows/release.yml) | **Build and Release** | `workflow_dispatch` (`version`, `scope: full \| r-only`, `prerelease`, `draft`)<br>(`release`, `cancel-in-progress: false`) | 1. `validate` (`ubuntu-24.04`)<br>2. `build-windows` (`windows-2022` $\times$ `amd64`, `arm64`)<br>3. `build-macos` (`macos-15-intel` universal)<br>4. `build-linux` (`ubuntu-24.04` `amd64`, `ubuntu-24.04-arm` `arm64`)<br>5. `build-r` (`ubuntu-24.04`)<br>6. `build-vpro64-bridge` (`ubuntu-24.04`)<br>7. `release` (`ubuntu-24.04`)<br>8. `deploy-pages` (`ubuntu-24.04`, env `github-pages`) | Validates SemVer, lockstep, OKF, `docs-src`, `whats_new`, portal, and (for `full`) frontend + Go tests; builds Windows EXE/ZIP/NSIS (`amd64`/`arm64`), macOS universal `.app`/DMG/ZIP, Linux `.deb`/`.rpm`/`.tar.gz` (`amd64`/`arm64`), checked R SDK tarball (`vpro-r-sdk.tar.gz`), and `vpro64-sqlite-bridge.zip`; verifies PE/ELF/Mach-O headers, DLL imports, and source tag via [`../scripts/release.py`](../scripts/release.py); publishes GitHub Release with `SHA256SUMS.txt` & `release-manifest.json`, re-downloads & verifies every byte, and deploys GitHub Pages when non-draft. |
| [`workflows/web-deploy.yml`](./workflows/web-deploy.yml) | **Web Read-Only Server Deploy** | `push` $\rightarrow$ `main` (path-filtered $\rightarrow$ `dev`)<br>`push` tag `web-v*` ($\rightarrow$ `prod`)<br>`workflow_dispatch` (`environment`, `image_tag`, `include_r`)<br>(`web-deploy-<dev\|prod>`, `cancel-in-progress: false`) | 1. `plan` (`ubuntu-24.04`)<br>2. `build-and-push` (`ubuntu-24.04`)<br>3. `deploy-dev` (`ubuntu-24.04`, env `dev`)<br>4. `deploy-prod` (`ubuntu-24.04`, env `prod`) | Path-filters `main` pushes (`predicate-quantifier: 'some-with-excludes'`); builds & pushes `linux/amd64` container from [`../deploy/vpro-web/Dockerfile`](../deploy/vpro-web/Dockerfile) to `ghcr.io/<repo>/vpro-web` (optional `INCLUDE_R=true\|false`, BuildKit `github_pat` secret, registry cache `buildcache`/`buildcache-lean`); skips deploy cleanly when Droplet secrets are unset, otherwise runs [`../deploy/vpro-web/deploy-remote.sh`](../deploy/vpro-web/deploy-remote.sh) over SSH with atomic `.env` sync and `/readyz` rollback. |
| [`workflows/pages.yml`](./workflows/pages.yml) | **Deploy GitHub Pages** | `push` $\rightarrow$ `main` touching `site/**`, `docs-src/**`, `scripts/**`, `r/**`, `okf/**`, `okf.toml`, `app/resources/standards-2026-provenance.json`, `pages.yml`, or `.github/actions/**`<br>`workflow_dispatch`<br>(`pages`, `cancel-in-progress: false`) | 1. `deploy` (`ubuntu-24.04`, env `github-pages`) | Invokes `./.github/actions/build-pages-site` with `sync-release-manifest: 'true'` and `sync-dev-manifest: 'true'`, uploads `site/dist`, waits for artifact visibility via `scripts/release.py wait-pages-artifact`, and deploys `/`, `/r/`, and `/blueprint/` to GitHub Pages. |
| [`workflows/upstream-canary.yml`](./workflows/upstream-canary.yml) | **Upstream & Cross-OS Canary** | Weekly `schedule` (`17 9 * * 1` — Mon 09:17 UTC)<br>`workflow_dispatch`<br>(`upstream-canary`, `cancel-in-progress: true`) | 1. `security-audit` (`ubuntu-24.04`)<br>2. `r-upstream-suggests-canary` (`ubuntu-24.04`)<br>3. `cross-os-desktop-compile-smoke` (`windows-2022` `windows-amd64`, `macos-15-intel` `macos-universal-host`) | Runs blocking `scripts/check-dep-lockstep.py`, `govulncheck ./...` (`CGO_ENABLED=1` with GTK4/WebKitGTK), and `npm audit --omit=dev --audit-level=high`; runs `R CMD check --no-manual --as-cran` with `_R_CHECK_FORCE_SUGGESTS_: 'true'` against `bcgov/climr` & CRAN; smoke-compiles Windows (`amd64` via [`../scripts/release-windows.ps1`](../scripts/release-windows.ps1)) and macOS CGO desktop binaries. |
| [`dependabot.yml`](./dependabot.yml) | **Dependabot Updates** | Monthly `schedule` (Mon 08:00 `America/Vancouver`) | GitHub Dependabot | Opens grouped monthly PRs for `github-actions` (`/`), `gomod` (`/app`, minor/patch, ignoring coupled `github.com/wailsapp/wails/v3` & `github.com/mattn/go-sqlite3`), `npm` (`/app/frontend`, `geospatial-webgpu` & `frontend-toolchain`, ignoring `@wailsio/runtime` & `typescript` semver-major while `svelte-check@4.7.x` pins TS `^5.0.0 \|\| ^6.0.0`), and `docker` (`/deploy/vpro-web`, `docker-base-images`). |

---

## 3. Reusable Composite Actions (`.github/actions/`)

All shared runner setup and multi-workflow build steps are factored into 5 local composite actions:

| Action | Name | Inputs | Responsibilities | Consumers |
|---|---|---|---|---|
| [`actions/fix-ubuntu-mirror/action.yml`](./actions/fix-ubuntu-mirror/action.yml) | **Fix Ubuntu EC2 APT Mirror** | *(none)* | Rewrites throttled AWS EC2 Ubuntu APT mirrors (`*.ec2.archive.ubuntu.com`) to `azure.archive.ubuntu.com` across `/etc/apt/sources.list`, `/etc/apt/sources.list.d/*.{sources,list}`, and `/etc/apt/mirrors/*`. Safe no-op on Azure/non-EC2 runners. | `ci.yml` (`app-backend`, `app-web-playwright`, `r-cmd-check-linux`, `rsidecar-integration`), `dev-builds.yml` (`build-linux`), `release.yml` (`validate`, `build-linux`, `build-r`), `upstream-canary.yml` (`security-audit`, `r-upstream-suggests-canary`), `build-pages-site` |
| [`actions/setup-wails3/action.yml`](./actions/setup-wails3/action.yml) | **Setup Wails v3 CLI** | *(none)* | Detects `go env GOVERSION`, caches `~/go/bin/wails3` (`wails3.exe` on Windows) under `wails3-v3.1.0-<os>-<arch>-<go_ver>`, installs `github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0` with `CGO_ENABLED=0` on cache miss, and appends `GOPATH/bin` to `GITHUB_PATH`. Pin-checked by [`../scripts/check-dep-lockstep.py`](../scripts/check-dep-lockstep.py). | `ci.yml` (`app-backend`), `dev-builds.yml` (`build-windows`, `build-linux`), `release.yml` (`build-windows`, `build-macos`, `build-linux`) |
| [`actions/install-linux-gtk/action.yml`](./actions/install-linux-gtk/action.yml) | **Install Linux GTK4 & WebKitGTK 6.0 Build Dependencies** | `extra-packages` *(optional, default `''`)* | Installs `libgtk-4-dev`, `libwebkitgtk-6.0-dev`, `libx11-dev`, `pkg-config`, and `build-essential` (`--no-install-recommends`), plus optional extra apt packages (e.g., `file patchelf desktop-file-utils squashfs-tools` for `.deb`/`.rpm` packaging). | `ci.yml` (`app-backend`), `dev-builds.yml` (`build-linux`), `release.yml` (`validate`, `build-linux`), `upstream-canary.yml` (`security-audit`) |
| [`actions/bootstrap-pg-roles/action.yml`](./actions/bootstrap-pg-roles/action.yml) | **Bootstrap PostgreSQL BECMaster CI Roles** | `host`, `port`, `dbname`, `superuser`, `superuser-password`, `contrib-user`, `contrib-password`, `custodian-user`, `custodian-password` | Ensures `postgresql-client` (`psql`) is installed, creates distinct least-privilege contributor (`NOSUPERUSER NOCREATEDB NOCREATEROLE`, default `contrib-user=vpro_contrib`) and custodian (`NOSUPERUSER NOCREATEDB CREATEROLE`, default `custodian-user=vpro_custodian`) roles on `becmaster_ci_test`, grants database privileges, and enables `pgcrypto`. | `ci.yml` (`app-backend`, `r-cmd-check-linux`) |
| [`actions/build-pages-site/action.yml`](./actions/build-pages-site/action.yml) | **Build Unified GitHub Pages Site** | `sync-release-manifest` (`false`), `sync-dev-manifest` (`false`), `release-manifest-path` (`''`), `r-metadata-scope` (`''`) | Runs `fix-ubuntu-mirror`; installs Python `3.13`, `uv`, Node `24`, and R `release` + lean `pkgdown` packages (`cache-version: pkgdown-v2`); optionally syncs `site/release-manifest.json`, `site/dev-manifest.json` (`--keep 5`), and R metadata; compiles `docs-src`, builds BC Gov portal (`site/build.mjs` $\rightarrow$ `/`), R docs (`pkgdown::build_site()` $\rightarrow$ `/r/`), and Boostao Blueprint OKF viewer (`site/dist/blueprint` $\rightarrow$ `/blueprint/`); verifies all expected HTML/SVG/ICO/JSON outputs and bidirectional navigation links. | `ci.yml` (`website-dry-run`), `pages.yml` (`deploy`), `dev-builds.yml` (`deploy-pages`), `release.yml` (`deploy-pages`) |

---

## 4. Blocking CI Hygiene Gates vs. Non-Blocking Advisory Checks

### Blocking Gates (Fail the Build)

| Job (`ci.yml`) | Gate | Exact Command / Enforcement Scope |
|---|---|---|
| `portal-and-scripts` | Dependency lockstep & brand guard | `python3 scripts/check-dep-lockstep.py --strict-brand` — scans **both** `.github/workflows/*.y*ml` and `.github/actions/*/action.y*ml` (`collect_workflow_pins`) for Go toolchain & `wails3` CLI lockstep against `app/go.mod` and `app/frontend/package.json` (`@wailsio/runtime`), validates exact `@deck.gl/*` and `@luma.gl/*` lockstep in `package.json` + `package-lock.json`, and rejects stock Wails/Vite template icons & assets. |
| `portal-and-scripts` | OKF v0.3 & domain parity | `python3 scripts/check-okf.py` (enforces allowlist, links, frontmatter, R `NAMESPACE` symbol parity, 7-DB seed SHA-256 parity, and personal/sibling path guards). |
| `portal-and-scripts` | Help bundle zero-drift | `node scripts/build-docs-src.mjs` followed by `git diff --exit-code -- docs-src app/resources/help_bundle.json`. |
| `portal-and-scripts` | Shell syntax & lint | `bash -n` and `shellcheck -x -P SCRIPTDIR` across `deploy/vpro-web/*.sh`, `deploy/vpro-web/infra/*.sh`, and `scripts/*.sh`. |
| `portal-and-scripts` | Workflow & action YAML validation | Python `yaml.safe_load` across every `.github/workflows/*.y*ml` and `.github/actions/*/action.y*ml` file. |
| `portal-and-scripts` | Portal build & verifier tests | `node site/build.mjs`, `node --test scripts/tests/downloadPortal.test.cjs`, and `python3 -m unittest discover -s scripts/tests -p 'test_*.py'`. |
| `app-frontend` | Formatting, tests, types & bundle | Prettier `npm run format:check`, `npm test`, `npm run check` (`svelte-check`), and `npm run build` (Vite). |
| `app-backend` | Go formatting, module hygiene & vet | `gofmt -l` on all non-vendored `app/**/*.go` (excluding `app/internal/accessreader/third_party/*`), `go mod tidy -diff`, `go vet ./...`, and `wails3 generate bindings -ts -i` + `git diff --exit-code -- frontend/bindings`. |
| `app-backend` | Expanded `-race` + `TMPDIR=/dev/shm` | `go test -race -timeout 15m` with `TMPDIR=/dev/shm` over `.`, `./internal/auth/...`, `./internal/authserver/...`, `./internal/cloudgateway/...`, `./internal/cloudsync/...`, `./internal/diagnostics/...`, `./internal/lifecycle/...`, `./internal/spatial/...`, `./internal/sqlutil/...`, `./internal/vprocore/...`, and `./cmd/vpro-sync/...`. |
| `app-backend` | Functional, 4-shard integration & scale | Remaining functional packages (`-skip 'Scale\|Perf\|71k'`), 4 parallel pairwise-disjoint `internal/integration` shards in `/dev/shm` (live PG16/CloudSync/BECMaster isolated to shard 1), sequential `-p 1 -run 'Scale\|Perf\|71k'` benchmarks (all with `TMPDIR=/dev/shm`), and native Linux desktop binary build (`go build -tags production ... -o bin/VPro .`). |
| `app-web` | Headless `vpro-web` / `vpro-sync` / `vpro-snapshot` checks | [`../scripts/generate-web-rpc-map.mjs`](../scripts/generate-web-rpc-map.mjs) `--check`; `npm run build:web` staged into `app/cmd/vpro-web/static/`; `go list -tags vpro_headless` verifying zero transitive `github.com/wailsapp/wails` and zero `github.com/boostao/vpro/app/internal/accessreader` imports across `./cmd/vpro-web/...`, `./cmd/vpro-sync/...`, and `./cmd/vpro-snapshot/...`; `go vet -tags vpro_headless`; `go test -tags vpro_headless -race -timeout 15m` with `TMPDIR=/dev/shm` over `./cmd/vpro-{snapshot,web,sync}/...` and `./internal/{auth,authserver,cloudgateway}/...`; headless `go build -tags vpro_headless -o /dev/null` for all 3 commands (zero GTK/WebKit); `bash -n` & `shellcheck -x -P SCRIPTDIR` on `deploy/vpro-web/*.sh` and `deploy/vpro-web/infra/*.sh`; and Python `yaml.safe_load` on [`../deploy/vpro-web/docker-compose.yml`](../deploy/vpro-web/docker-compose.yml). |
| `app-web-playwright` | Browser smoke & responsive QA | `npm run test:e2e:smoke` ([`../app/frontend/e2e/run-smoke.mjs`](../app/frontend/e2e/run-smoke.mjs) & [`../app/frontend/e2e/playwright.config.mjs`](../app/frontend/e2e/playwright.config.mjs)): builds hermetic `vpro-snapshot` & `vpro-web` (`-tags vpro_headless`) against `Sample.db` and runs cached Chromium smoke/a11y/overflow checks across 4 viewports (`desktop-1440x900`, `laptop-1366x768`, `tablet-1024x768`, `narrow-390x844`). |
| `r-cmd-check-*` & `rsidecar-integration` | R SDK CRAN check & Go $\leftrightarrow$ R contract | `R CMD check --no-manual --as-cran` (`error-on: "warning"`) on Linux (live seeded PG16), Windows, and macOS; `go test -tags vpro_headless -race -v ./internal/rsidecar/...`. |

### Non-Blocking Advisory Checks (`ci.yml`, `continue-on-error: true`)

- **`app-backend` — `govulncheck ./...`**: Installs `golang.org/x/vuln/cmd/govulncheck@latest` (`CGO_ENABLED=0`) and scans `app/...` without blocking unrelated PRs when a newly published upstream CVE appears mid-sprint.
- **`app-frontend` — `npm audit --omit=dev`**: Audits production frontend dependencies without blocking unrelated PRs.
- Both checks run as **blocking** gates every Monday in [`workflows/upstream-canary.yml`](./workflows/upstream-canary.yml) (`security-audit`, with `npm audit --omit=dev --audit-level=high` and CGO-enabled `govulncheck ./...`).

---

## 5. Shared Remote Deployment Runner ([`../deploy/vpro-web/deploy-remote.sh`](../deploy/vpro-web/deploy-remote.sh))

Both `deploy-dev` (`environment: dev`) and `deploy-prod` (`environment: prod`) in [`workflows/web-deploy.yml`](./workflows/web-deploy.yml) delegate SSH rollout to `deploy/vpro-web/deploy-remote.sh` (skipping gracefully with a step summary notice when `DO_HOST`, `DO_USER`, or `DO_SSH_KEY` is unconfigured):

- **Required Environment Variables**: `TARGET_ENV` (`dev` or `prod`), `DO_HOST`, `DO_USER`, `DO_SSH_KEY`, `GHCR_USERNAME` (`github.actor`), `GHCR_TOKEN` (`secrets.GITHUB_TOKEN`), `TARGET_IMAGE`.
- **Optional Environment Variables**: `DO_SSH_KNOWN_HOSTS` (enforces `StrictHostKeyChecking=yes`; defaults to `accept-new`), `DO_DEPLOY_DIR` (defaults to `/opt/vpro-web`), `VPRO_HEALTHCHECK_URL`.
- **Allowlisted Auth & Cloud Sync Keys Synced Atomically via [`../deploy/vpro-web/sync-auth-env.sh`](../deploy/vpro-web/sync-auth-env.sh)**:
  - Both `dev` and `prod`: `VPRO_AUTH_PG_DSN`, `VPRO_AUTH_RO_PG_DSN`, `VPRO_AUTH_SIGNING_KEY`, `VPRO_AUTH_PUBLIC_KEY`, `VPRO_AUTH_PUBLIC_KEY_URL`, `VPRO_AUTH_BOOTSTRAP_ADMINS`, `VPRO_AUTH_MAILER`, `VPRO_AUTH_ALLOW_LOG_MAILER`, `VPRO_AUTH_FROM_EMAIL`, `VPRO_AUTH_RESEND_API_KEY`, `VPRO_AUTH_SMTP_HOST`, `VPRO_AUTH_SMTP_PORT`, `VPRO_AUTH_SMTP_USER`, `VPRO_AUTH_SMTP_PASS`, `VPRO_CLOUD_PG_CONTRIB_DSN`, `VPRO_CLOUD_PG_CUSTODIAN_DSN`.
  - `dev` only: `VPRO_AUTH_ALLOW_INSECURE_PG_TLS`, `VPRO_CLOUD_ALLOW_INSECURE_PG_TLS`. Intentionally omitted from `deploy-prod` in `web-deploy.yml` and rejected unconditionally by `deploy-remote.sh` if present when `TARGET_ENV=prod`.
  - Least-privilege guard: in `prod`, emits `::warning::` if `VPRO_CLOUD_PG_CONTRIB_DSN` is configured while `VPRO_AUTH_RO_PG_DSN` is unset.
- **Transactional Rollout & Automatic Rollback**:
  1. Backs up remote `Caddyfile` (`Caddyfile.prev`) and `.env` (`install -m 600 .env .env.prev`) before mutating.
  2. Copies [`../deploy/vpro-web/docker-compose.yml`](../deploy/vpro-web/docker-compose.yml), [`../deploy/vpro-web/Caddyfile`](../deploy/vpro-web/Caddyfile), [`../deploy/vpro-web/sync-snapshot.sh`](../deploy/vpro-web/sync-snapshot.sh), and [`../deploy/vpro-web/sync-auth-env.sh`](../deploy/vpro-web/sync-auth-env.sh) via `scp`.
  3. Authenticates `docker login ghcr.io --password-stdin` and streams base64-encoded allowlisted key updates over SSH stdin into `sync-auth-env.sh` (restoring `Caddyfile.prev` on error).
  4. Atomically rewrites `VPRO_IMAGE` (`chmod 600 .env`), pulls `vpro-web`, runs `docker compose up -d --remove-orphans`, force-recreates `caddy`, and executes `verify_ready` (up to 15 $\times$ 2s checks against `VPRO_HEALTHCHECK_URL` or `vpro-web` `http://127.0.0.1:8080/readyz`, `vpro-sync` `http://127.0.0.1:8081/readyz`, and `${HEALTHCHECK_ORIGIN}/api/cloud/v1/status` returning HTTP `401` whenever `VPRO_CLOUD_PG_CONTRIB_DSN` is set).
  5. On failure, automatically restores `Caddyfile.prev` and `.env.prev` (or `PREVIOUS_IMAGE`), restarts containers, and re-verifies `/readyz`.

---

## 6. Architecture Diagrams

### Mermaid Flowchart

```mermaid
flowchart TD
    subgraph Triggers["Triggers & Events"]
        PR["pull_request -> main"]
        PUSH["push -> main"]
        WTAG["push tag web-v*"]
        NIGHTLY["Daily Cron (09:00 UTC)"]
        WEEKLY["Weekly Cron (Mon 09:17 UTC)"]
        MANUAL["workflow_dispatch (Manual)"]
        DEP["Dependabot (Monthly Mon 08:00 PT)"]
    end

    subgraph Envs["GitHub Deployment Environments"]
        GP["github-pages (main branch policy)"]
        ENVDEV["dev (DigitalOcean Droplet)"]
        ENVPROD["prod (DigitalOcean Droplet)"]
    end

    subgraph CI_WF["1. CI (.github/workflows/ci.yml)"]
        CHANGES["changes (dorny/paths-filter@v4)"]
        PORTAL["portal-and-scripts (lockstep, OKF, docs-src, shellcheck, YAML, tests)"]
        FE["app-frontend (Prettier, tests, svelte-check, build, advisory npm audit)"]
        BE["app-backend (gofmt, tidy, vet, bindings, -race, 4-shard int, scale, build, advisory govulncheck)"]
        WEB["app-web (RPC map, headless vpro-web/sync/snapshot -race & build, deploy lint)"]
        PW["app-web-playwright (Chromium smoke across 4 viewports)"]
        RLINUX["r-cmd-check-linux (R release / 4.4 + seeded PG16)"]
        RCROSS["r-cmd-check-cross-os (Windows & macOS)"]
        RSIDECAR["rsidecar-integration (Go <-> R -race)"]
        WEBDRY["website-dry-run (PR only: build-pages-site)"]
    end

    subgraph DEV_WF["2. Nightly Dev Builds (.github/workflows/dev-builds.yml)"]
        DPLAN["plan (dev-plan)"]
        DBUILD["build-windows, build-linux, build-vpro64-bridge"]
        DPUB["publish-dev (prerelease + prune-dev --keep 5)"]
        DPAGES["deploy-pages (build-pages-site -> Pages)"]
    end

    subgraph REL_WF["3. Build and Release (.github/workflows/release.yml)"]
        RVAL["validate (SemVer, lockstep, OKF, whats-new, tests)"]
        RBUILD["build-windows, build-macos, build-linux, build-r, build-vpro64-bridge"]
        RPUB["release (witnesses, SHA256SUMS, GH Release, verify)"]
        RPAGES["deploy-pages (build-pages-site -> Pages)"]
    end

    subgraph WDEP_WF["4. Web Read-Only Server Deploy (.github/workflows/web-deploy.yml)"]
        WPLAN["plan (paths-filter & tag/env resolution)"]
        WPUSH["build-and-push (GHCR linux/amd64)"]
        WDEV["deploy-dev (deploy-remote.sh)"]
        WPROD["deploy-prod (deploy-remote.sh, strict TLS)"]
    end

    subgraph PAGES_WF["5. Deploy GitHub Pages (.github/workflows/pages.yml)"]
        PDEPLOY["deploy (build-pages-site -> / + /r/ + /blueprint/)"]
    end

    subgraph CANARY_WF["6. Upstream & Cross-OS Canary (.github/workflows/upstream-canary.yml)"]
        SECAUDIT["security-audit (lockstep, govulncheck, npm audit high)"]
        RCANARY["r-upstream-suggests-canary (FORCE_SUGGESTS=true)"]
        OSCANARY["cross-os-desktop-compile-smoke (Win x64 & macOS)"]
    end

    DEP -->|"Grouped PRs (actions, gomod, npm, docker)"| PR
    PR --> CHANGES
    PUSH --> CHANGES
    CHANGES --> PORTAL & FE & BE & WEB & PW & RLINUX & RCROSS & RSIDECAR
    CHANGES -->|"PR only"| WEBDRY

    NIGHTLY --> DPLAN
    MANUAL -->|"dev-builds.yml"| DPLAN
    DPLAN -->|"should_build"| DBUILD --> DPUB --> GP --> DPAGES

    MANUAL -->|"release.yml"| RVAL
    RVAL --> RBUILD --> RPUB -->|"if !draft"| GP --> RPAGES

    PUSH -->|"main (web paths)"| WPLAN
    WTAG --> WPLAN
    MANUAL -->|"web-deploy.yml"| WPLAN
    WPLAN -->|"should_build"| WPUSH
    WPLAN -->|"target_env == dev"| ENVDEV --> WDEV
    WPLAN -->|"target_env == prod"| ENVPROD --> WPROD
    WPUSH --> WDEV & WPROD

    PUSH -->|"site/docs-src/scripts/r/okf/actions"| GP
    MANUAL -->|"pages.yml"| GP
    GP --> PDEPLOY

    WEEKLY --> SECAUDIT & RCANARY & OSCANARY
    MANUAL -->|"upstream-canary.yml"| SECAUDIT & RCANARY & OSCANARY
```

### ASCII Pipeline Overview

```text
========================================================================================================
EVENT / TRIGGER                   WORKFLOW & JOBS
========================================================================================================
[1] pull_request -> main       -> ci.yml (cancel-in-progress on PRs; main runs to completion)
[2] push -> main               ->   changes (dorny/paths-filter@v4)
                                      |-- (if portal)           portal-and-scripts
                                      |-- (if app_frontend)     app-frontend
                                      |-- (if app_backend)      app-backend (PG16, TMPDIR=/dev/shm)
                                      |-- (if web)              app-web (headless vpro-web/sync/snapshot)
                                      |-- (if app_frontend|web) app-web-playwright (Chromium, 4 viewports)
                                      |-- (if r)                r-cmd-check-linux (PG16) & cross-os
                                      |-- (if rsidecar)         rsidecar-integration
                                      +-- (PR + website)        website-dry-run (build-pages-site)

[3] Cron: 09:00 UTC daily      -> dev-builds.yml -> plan -> build-windows, build-linux, build-vpro64-bridge
    (or workflow_dispatch)            -> publish-dev (prune-dev --keep 5) -> deploy-pages [github-pages]

[4] workflow_dispatch          -> release.yml -> validate
                                    -> build-windows (amd64/arm64), build-macos (universal),
                                       build-linux (amd64/arm64), build-r, build-vpro64-bridge
                                    -> release (SHA256SUMS + verify) -> deploy-pages [github-pages]

[5] push -> main (web paths)   -> web-deploy.yml -> plan -> build-and-push (GHCR linux/amd64)
    push tag web-v* / dispatch        -> deploy-dev [dev] or deploy-prod [prod] (deploy-remote.sh)

[6] push -> main (site/docs/r) -> pages.yml -> deploy [github-pages] (build-pages-site)
    (or workflow_dispatch)

[7] Cron: Mon 09:17 UTC        -> upstream-canary.yml
    (or workflow_dispatch)          |-- security-audit (lockstep, govulncheck, npm audit --audit-level=high)
                                    |-- r-upstream-suggests-canary (_R_CHECK_FORCE_SUGGESTS_=true)
                                    +-- cross-os-desktop-compile-smoke (windows-2022 & macos-15-intel)

[8] Monthly Mon 08:00 PT       -> Dependabot (github-actions, gomod, npm, docker) -> enters [1]
========================================================================================================
```

---

## 7. `CI` Path-Filter Routing Matrix (`ci.yml`)

Both `push` to `main` and `pull_request` to `main` evaluate the same 7 path filters in `changes` (`dorny/paths-filter@v4`):

| Filter Output | Triggered Jobs | Watched Path Patterns |
|---|---|---|
| `portal` | `portal-and-scripts` | `site/**`, `docs-src/**`, `scripts/**`, `okf/**`, `okf.toml`, `AGENTS.md`, `CLAUDE.md`, `app/AGENTS.md`, `r/AGENTS.md`, `.agents/**`, `r/NAMESPACE`, `app/go.mod`, `app/frontend/package.json`, `app/build/**`, `app/frontend/public/**`, `app/resources/standards-2026-provenance.json`, `app/resources/help_bundle.json`, `deploy/vpro-web/**/*.sh`, `.github/actions/**`, `.github/**` |
| `app_frontend` | `app-frontend`, `app-web-playwright` | `app/frontend/**`, `docs-src/**`, `.github/workflows/ci.yml`, `.github/actions/**` |
| `app_backend` | `app-backend` | `app/**/*.go`, `app/**/*.c`, `app/**/*.h`, `app/go.mod`, `app/go.sum`, `app/resources/**`, `app/build/**`, `app/Taskfile.yml`, `app/frontend/bindings/**`, `docs-src/**`, `scripts/build-docs-src.mjs`, `.github/workflows/ci.yml`, `.github/actions/**` |
| `web` | `app-web`, `app-web-playwright` | `app/frontend/**`, `app/cmd/vpro-web/**`, `app/cmd/vpro-sync/**`, `app/cmd/vpro-snapshot/**`, `app/internal/**`, `app/resources/**`, `app/go.mod`, `app/go.sum`, `deploy/vpro-web/**`, `scripts/generate-web-rpc-map.mjs`, `.github/workflows/ci.yml`, `.github/workflows/web-deploy.yml`, `.github/actions/**` |
| `r` | `r-cmd-check-linux`, `r-cmd-check-cross-os` | `r/**`, `.github/workflows/ci.yml`, `.github/actions/**` |
| `rsidecar` | `rsidecar-integration` | `r/**`, `app/internal/rsidecar/**`, `app/internal/vprocore/**`, `app/internal/sqlutil/**`, `app/internal/listcatalog/**`, `app/internal/references/**`, `app/resources/**`, `app/go.mod`, `app/go.sum`, `.github/workflows/ci.yml`, `.github/actions/**` |
| `website` | `website-dry-run` *(PR only)* | `site/**`, `docs-src/**`, `scripts/**`, `r/**`, `okf/**`, `okf.toml`, `app/resources/standards-2026-provenance.json`, `.github/workflows/ci.yml`, `.github/workflows/pages.yml`, `.github/actions/**` |

---

## 8. Key CI Hardening & Maintenance Invariants

1. **Deduplicated Composite Actions & Lockstep Coverage**: Shared APT mirror rewriting, GTK4/WebKitGTK installation, PostgreSQL role bootstrapping, Wails v3 CLI caching, and unified GitHub Pages builds live in `.github/actions/*`, and [`../scripts/check-dep-lockstep.py`](../scripts/check-dep-lockstep.py) enforces Go and `wails3` pins across both `.github/workflows/*.y*ml` and `.github/actions/*/action.y*ml`.
2. **RAM-Backed SQLite Temp I/O (`TMPDIR=/dev/shm`) & Sharded Integration**: Go `-race`, functional, 4-shard `internal/integration`, sequential `-p 1` `71.5k`/`1M` scale tests (`app-backend`), and headless web/sync/auth `-race` tests (`app-web`) all set `TMPDIR=/dev/shm` to eliminate disk fsync bottlenecks and isolate scale latency benchmarks from cross-package CPU contention.
3. **Dependabot Hygiene (`dependabot.yml`)**: `svelte-check@4.7.x` pins `peer typescript@"^5.0.0 || ^6.0.0"`, so `typescript` semver-major updates (`7.x`) are ignored until `svelte-check` adds dual TS 6+7 / `--tsgo` support; `/deploy/vpro-web` base Docker images (`node`, `golang`, `debian`) are tracked on the same monthly Monday 08:00 `America/Vancouver` cadence.
4. **Concurrency & Branch Safety**: `ci.yml` cancels superseded PR runs while letting `main` pushes finish (`cancel-in-progress: ${{ github.ref != 'refs/heads/main' }}`); `release.yml`, `pages.yml`, and `web-deploy.yml` serialize deployments (`cancel-in-progress: false`) so published releases, GitHub Pages, and Droplet rollouts never race.
