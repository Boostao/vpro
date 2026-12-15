---
title: "Read-Only Web Server & Snapshot Deployment Runbook"
status: active
type: runbook
verified_at: "2026-12-13"
---

# Read-Only Web Server, Cloud Sync Gateway & Snapshot Deployment Runbook (`vpro-web`, `vpro-sync` & `vpro-snapshot`)

> **Navigation:** [Master Index](../index.md) | **Engineering & Agents:** [Desktop App Engineering](./desktop_app_engineering.md) · [R SDK Engineering](./r_sdk_engineering.md) · `Web Read-Only Deployment` | **Related:** [System Architecture](../02_present_state/system_architecture.md) · [Decisions & Gaps (`D-14` · `D-15` · `D-17` · `D-18` · `D-22`)](../04_evidence_and_sources/decisions_and_gaps.md)

---

## 1. Architecture Overview

**`vpro-web`** is VPro 2.0's third delivery surface: a pure-HTTP, stateless, read-only web viewer and **Map-First `BECMaster` Explorer** (mirroring `MoF-Skeena-Research/BEC_plots_Shiny`) for immutable **`BECMaster`** / `VP08` SQLite snapshots, sized for **~4–5 peak concurrent (~20 weekly) BEC ecologists** on a single DigitalOcean Droplet.

```mermaid
flowchart TB
    User["Browser (BEC Ecologist / Reviewer)"]
    Caddy["Caddy 2 Reverse Proxy (vpro-caddy)<br/>Ports 80, 443 TCP+UDP (HTTP/1.1, H2, H3 QUIC)<br/>Auto Let's Encrypt TLS · zstd/gzip · /internal/* -> 404"]

    subgraph Web["vpro-web Container (UID 10001:10001 · read_only rootfs · cap_drop ALL)"]
        HTTP["Public HTTP :8080<br/>Map-First Embedded Svelte 5 SPA · /api/meta · /api/becmaster/* (PreviewCache+gzip)<br/>Optional /api/auth/* · /api/rpc/* (314 RO) · /api/downloads/* · /pmtiles/{archive}/{z}/{x}/{y}.pbf · /maps/* · /healthz · /readyz"]
        INT["Loopback Control 127.0.0.1:9090<br/>POST /internal/reload · GET /internal/stats"]
        POOL["ReadOnlyContextPool (mode=ro&immutable=1)<br/>Keyed by (DatasetID, SU, Hierarchy) · Bounded LRU Cache"]
        SEM["Worker Semaphores (503 + Retry-After: 5)<br/>Exports (default 3, 120s) · R Sidecar (default 2, 180s)"]
        RSIDE["Optional R Layer (INCLUDE_R=true)<br/>R >= 4.4 + vpro SDK + climr + vegclust + Quarto 1.6.42"]
        TMP["tmpfs /tmp/vpro-exports (512 MiB, noexec, nosuid)<br/>Ephemeral Exports, Quarto Artifacts & Ref Read-Models"]
    end

    subgraph Sync["vpro-sync Container (UID 10001:10001 · read_only rootfs · cap_drop ALL · 512 MiB)"]
        SYNCAPI["Internal HTTP :8081 (/api/cloud/v1/* · /healthz · /readyz)<br/>Ed25519 Verify-Only + Live auth.users Role Check<br/>Split CONTRIB & CUSTODIAN PG Pools (Idle 503 if Unconfigured)"]
        SYNCTMP["Disk-Backed Scratch Volume (/tmp/vpro-sync)<br/>Streaming VP08 Subset Pulls & Multipart Uploads"]
    end

    subgraph HostRO["Droplet Read-Only Host Volumes (/srv/vpro/)"]
        SNAP["/srv/vpro/data/current -> releases/&lt;snapshotId&gt; (0555/0444)<br/>manifest.json + 5 Core Support DBs + VP08 Project DBs (DELETE mode, 0 Audit rows)"]
        TILES["/srv/vpro/pmtiles (:ro) or CDN Base URL"]
        PICS["/srv/vpro/pictures (:ro) + optional VPics.db"]
    end

    User -->|"HTTPS / HTTP3"| Caddy
    Caddy -->|"reverse_proxy /api/cloud/* -> :8081 (300s)"| SYNCAPI
    Caddy -->|"reverse_proxy :8080 (180s timeout)"| HTTP
    SYNCAPI --> SYNCTMP
    HTTP --> POOL
    HTTP --> SEM
    SEM --> RSIDE
    SEM --> TMP
    POOL -->|"Immutable RO SQLite"| SNAP
    RSIDE -->|"RO SQLite + Ephemeral Output"| SNAP
    RSIDE --> TMP
    HTTP --> TILES
    HTTP --> PICS
    INT -.->|"Atomic Swap + Cache Purge"| POOL
```

### Key Hardening & Build Properties
- **Headless Go Binaries (`-tags vpro_headless`):** Built in [`deploy/vpro-web/Dockerfile`](../../deploy/vpro-web/Dockerfile) with `CGO_ENABLED=1` (`go-sqlite3` only) and **zero** Wails v3, GTK/WebKit, or `accessreader` (`libmdb`) transitive dependencies (enforced by [`app/cmd/vpro-web/deps_headless_test.go`](../../app/cmd/vpro-web/deps_headless_test.go)). `/usr/local/bin/vpro-web`, `/usr/local/bin/vpro-sync`, and `/usr/local/bin/vpro-snapshot` all ship in the container image.
- **Isolated Cloud Sync Gateway Container (`vpro-sync`, `app/cmd/vpro-sync` + `app/internal/cloudgateway`, `D-18`):** Runs as a separate hardened container (`UID 10001:10001`, `read_only: true`, `cap_drop: [ALL]`, `mem_limit: 512m`, `cpus: 0.5`, port `:8081` behind Caddy `handle /api/cloud/*` with `flush_interval -1` and 300s timeouts). Holds **only** the `BECMaster` PostgreSQL gateway pools (`VPRO_CLOUD_PG_CONTRIB_DSN`, optional `VPRO_CLOUD_PG_CUSTODIAN_DSN`) plus read-only `auth.users` lookup (`VPRO_AUTH_RO_PG_DSN`) and verify-only Ed25519 public key (`VPRO_AUTH_PUBLIC_KEY` or `VPRO_AUTH_PUBLIC_KEY_URL` defaulting to `http://vpro-web:8080/api/auth/public-key`) — **never** `VPRO_AUTH_SIGNING_KEY`. Uses disk-backed volume `vpro_sync_tmp:/tmp/vpro-sync` so large `VP08` SQLite subset pulls and multipart uploads never consume container RAM. When `VPRO_CLOUD_PG_CONTRIB_DSN` is unset, `vpro-sync` runs in healthy idle mode (`/healthz` `200`, `/api/cloud/*` `503 service_unavailable`).
- **Map-First `BECMaster` Explorer Endpoints, `PreviewCache`/Gzip & Worker-Native Tile Serving (`app/cmd/vpro-web/{becmaster_http,becmaster_subset_db,becmaster_export_formats,cache,server,static_embed,downloads}.go`, `app/internal/spatial/{pmtilesserver,bcproxy,bgc_tile_cache,becmaster_filter_*}.go`, `deploy/vpro-web/Caddyfile`, `WebBECMasterExplorer.svelte`, `D-22`):**
  - `GET /api/becmaster/filter-options` — returns distinct BGC Zones/Subzones, Forest Regions, ProjectIDs, publication flags, quality tiers, and survey year bounds for the active snapshot; cached in zero-copy `PreviewCache.GetView` (keyed by snapshot generation + `ContextID`) with strong `ETag` / `304 Not Modified` (`X-VPro-Cache: HIT|MISS`) and pooled `gzipAPIMiddleware` (`1024 B` threshold, numeric `Accept-Encoding` `q`-weight parsing, unconditional `Vary: Accept-Encoding`).
  - `POST /api/becmaster/filter` — evaluates Region / Project / Bounding Box / multi-shape OR-union Polygon / All modes plus BGC, year, successional status, structural stage, publication, Site/Veg/Soil quality, and location accuracy filters using the fast coordinate normalization path (skipping redundant geodesy calls and inactive `_Admin` joins while preserving BC normalization & fail-closed `RedBlueList` rare-plant truncation), backed by `PreviewCache.GetView` (keyed by generation + `ContextID` + canonical request), strong `ETag`/`304`, and pooled `gzipAPIMiddleware`.
  - `POST /api/becmaster/download` — runs behind the export semaphore (`VPRO_WEB_EXPORT_CONCURRENCY`) to stream filtered subsets in 6 formats: **`vpro64`** (clean `journal_mode=DELETE` + `VACUUM` single-file `VP08` SQLite `.db` compatible with VPro 2.0 and VPro64 ODBC import), **`csv`** (ZIP), **`gpkg`** (OGC GeoPackage), **`rds`** (RData), **`turboveg`** (`XML` or `SQLite`), and **`kml`**. Single-use `/api/downloads/<token>` delivery (`ServeDownload` in `app/cmd/vpro-web/downloads.go`) is **`HEAD`-safe** — `HEAD` returns file metadata/headers while preserving the token and temp file, consuming and deleting them strictly on `GET` (excluded from `gzipAPIMiddleware`).
  - `GET /api/meta` — surfaces published snapshot provenance, standards stamps, Open Government Licence – British Columbia (`OGL-BC`) licence & citation text, `"authEnabled"` boolean, resolved **`pmtilesManifest`** (enabling single-shot `deferEngineMount` without pre-load manifest drops or `setStyle()` reloads), and curated external BEC links (`BECweb`, `byBEC`, overridable via **`VPRO_WEB_EXTERNAL_LINKS_JSON`**).
  - **Worker-Native PMTiles `.pbf` Endpoint, Expanded `bcproxy` & Immutable Static Assets (`D-22`):** `/pmtiles/{archive}/{z}/{x}/{y}.pbf` and `/maps/{archive}/{z}/{x}/{y}.pbf` invoke `spatial.ServePMTilesVectorTile` backed by pooled PMTiles v3 readers so MapLibre GL JS v6 Web Workers fetch and decode MVT tiles off the main UI thread (replacing main-thread `pmtiles://` `addProtocol` `206` stalls while retaining RFC 7233 `206` fallback for external `VPRO_WEB_PMTILES_CDN_BASE_URL`). Negotiates `Content-Encoding: gzip` strictly against numeric `Accept-Encoding` `q` weights (decompressing Brotli/Zstd or non-gzip clients via `decompressPMTilesChunk`), emits `Vary: Accept-Encoding`, serves strong per-tile `ETag` + `304`/`204`/`HEAD`, and restricts `Cache-Control: public, max-age=31536000, immutable` strictly to non-overview archives carrying `?v=...` (`public, max-age=3600, must-revalidate` otherwise). `bcproxy` runs an expanded `2048`-entry / `128 MiB` / `4h` TTL LRU with `ETag`/`304`, `BGCTileCache` prunes asynchronously on a drained background goroutine, and both `static_embed.go` and `deploy/vpro-web/Caddyfile` apply `Cache-Control: public, max-age=31536000, immutable` across `/assets/*`, `/pmtiles/*`, `/glyphs/*`, and `/fonts/*` (never `index.html` or `/api/*`). On the browser client, `WebBECMasterExplorer` + `WebMapCanvas` + `SharedMapStage` apply single-shot `deferEngineMount`, incremental `swapBgcSourceIncremental`, MapLibre v6 cache tuning (`refreshExpiredTiles: false`, `maxTileCacheZoomLevels: 10`, `maxTileCacheSize: 2048`), lazy `bc_admin_pmtiles`, `rAF`-throttled interactions, and automatic `>1,000`-plot clustering (`clusterPlotsExplicit` tracked separately from unrelated prefs).
- **Optional Central Account Auth Server (`app/internal/authserver`, `/api/auth/*`):** When `VPRO_AUTH_PG_DSN` is configured, `vpro-web` automatically applies the idempotent PostgreSQL `auth` schema (`auth.users`, `auth.refresh_tokens`, `auth.password_resets`, `auth.audit_log`) on startup and mounts `/api/auth/{public-key,register,login,refresh,logout,me,forgot-password,reset-password,admin/users*}` (`"authEnabled": true` in `/api/meta` and `/internal/stats`). Leaving `VPRO_AUTH_PG_DSN` empty preserves pure read-only snapshot startup (`"authEnabled": false`, zero PostgreSQL connection). Remote PostgreSQL hosts require TLS by default and unconditionally in `prod`; Argon2id hashing is concurrency-bounded (`MaxArgon2Concurrent = 2`, `GOMEMLIMIT` default `1400MiB`), Ed25519 JWTs support 365-day desktop offline verification, and Custodians manage user roles from either VPro Desktop or the Web Explorer topbar drawer (`D-17`).
- **Strict 314-Method Read-Only RPC Allowlist:** Every `/api/rpc/<Service>/<Method>` call is gated against [`app/resources/web_rpc_allowlist.json`](../../app/resources/web_rpc_allowlist.json) (`314` methods across `12` services: `236` `rpc`, `50` `prefs`, `28` `download` — including `ContextService.{ListPlotCatalog,ListAllPlotNumbers}`, Option C `ClassificationService.{ListSpeciesAttributeFields,ListSpeciesAttributeValues,PreviewAttributeLump}`, `EnvironmentReportService.{BuildSUsWithPlotsReport,RenderSUsWithPlotsHTML,ExportSUsWithPlotsWorkbook}`, and all `QuickRun*Workbook` web download handlers forcing `SavePreferences=false`, `OpenInSpreadsheet=false`, server-minted `DestinationPath`, and scrubbed response paths). Build-time verification (`node scripts/generate-web-rpc-map.mjs --check`) and startup bijection checks in [`app/cmd/vpro-web/rpc_router.go`](../../app/cmd/vpro-web/rpc_router.go) guarantee that zero mutation endpoints or desktop-only filesystem scanners (including `PictureService.ScanBulkPhotoFolder`, `ImportBulkPhotos`, `UndoBulkPhotoImport`, `ApplyAttributeLump`, `SetHierarchyBreaksOnChildren`, `SaveHierarchyUnderNode`, and `MergeHierarchyTables`) are exposed (all return `HTTP 403`).
- **Zero-Write / Zero-Audit Container Posture:** Container runs as non-root `10001:10001` with `read_only: true`, `cap_drop: [ALL]`, `no-new-privileges:true`, and `tmpfs` mounts for `/tmp` (`64 MiB`) and `/tmp/vpro-exports` (`512 MiB`, `noexec,nosuid`). Published SQLite databases have `0` rows in `<Project>_Audit` and open strictly with `mode=ro&immutable=1`. Session preferences stay in memory (`NewInMemoryDesktopConfig`) with zero server-side persistence.
- **Two Container Image Flavors (`INCLUDE_R` Build Arg):**

| Build Option | Approximate Image Size | Capabilities | When to Use |
|---|---:|---|---|
| **`INCLUDE_R=true`** *(default)* | ~1.4–1.8 GB | Full read-only viewer, maps, `.xlsx`/`.gpkg`/`.rds`/TurboVeg 3 exports **plus** out-of-process R sidecar (`vpro` SDK, `climr -> aSMR`, `vegclust`, `vegan`, Quarto `1.6.42` HTML/PDF guides) | Standard **`dev`** and **`prod`** deployments |
| **`INCLUDE_R=false`** | ~55 MB | Full read-only viewer, maps, diagnostics, and Go-native exports; sets `VPRO_RSCRIPT_PATH=none` & `VPRO_QUARTO_PATH=none` (R sidecar endpoints gracefully report unavailable) | Ultra-lean viewer-only deployments or constrained hosts |

---

## 2. DigitalOcean Droplet Provisioning Checklist

Complete these steps once logged into DigitalOcean before triggering the first GitHub Actions deploy for `dev` or `prod`.

### 2.1 Droplet Sizing & OS
- **OS Image:** Ubuntu 24.04 LTS (`linux/amd64`).
- **Region:** Toronto (`tor1`, Canadian data residency) or San Francisco (`sfo3`, lowest West Coast latency to BC).
- **Recommended Sizing:**
  - **`prod` (with `INCLUDE_R=true` + OS page cache for 545 MB `BECMaster` SQLite):** **2 vCPU / 4 GB RAM** minimum (80 GB NVMe/SSD; upgrade to **4 vCPU / 8 GB RAM** if sustained R `climr`/`vegclust` concurrency grows). Set `VPRO_MEM_LIMIT=3g`–`4g` and `VPRO_CPUS=1.5`–`3.0` in `.env` so the host OS retains RAM for SQLite page caching.
  - **`dev` (staging / reviewer preview):** **1–2 vCPU / 2 GB RAM** (50 GB SSD; `2 vCPU / 2–4 GB RAM` recommended when exercising `INCLUDE_R=true`). Default `.env` sets `VPRO_MEM_LIMIT=2g` and `VPRO_CPUS=1.5`.
- **Disk Budget:** Plan for ~3× snapshot size (default `--keep 3` retained releases) plus optional provincial `PMTiles` archives and plot pictures.

### 2.2 DNS Records (Configure Before First Caddy Start)
Create DNS records pointing to the Droplet's public IP before starting Caddy so automatic Let's Encrypt ACME certificate issuance succeeds immediately:
- `A` record: `becmaster-dev.<your-domain>` $\rightarrow$ `<dev-droplet-ipv4>` (and `becmaster.<your-domain>` $\rightarrow$ `<prod-droplet-ipv4>`).
- `AAAA` record *(if IPv6 enabled on the Droplet)*: matching Droplet IPv6 address.

### 2.3 Firewall Rules (Strict Minimal Exposure)
Apply via DigitalOcean Cloud Firewall (and optionally `ufw` on the host):

| Port / Protocol | Direction | Exposure | Purpose |
|---|---|---|---|
| **TCP `80`** | Inbound | Public (`0.0.0.0/0`, `::/0`) | Let's Encrypt ACME HTTP-01 + automatic HTTP $\rightarrow$ HTTPS redirect |
| **TCP `443`** | Inbound | Public (`0.0.0.0/0`, `::/0`) | HTTPS (HTTP/1.1 & HTTP/2) served by Caddy |
| **UDP `443`** | Inbound | Public (`0.0.0.0/0`, `::/0`) | HTTP/3 (QUIC) served by Caddy |
| **TCP `22`** | Inbound | Restricted (admin + CI SSH) | SSH administration & GitHub Actions deployment |
| **TCP `9090`** | **BLOCKED** | **Host loopback `127.0.0.1` ONLY** | `vpro-web` `/internal/reload` & `/internal/stats` — **never expose publicly** |
| **TCP `8080`** | **BLOCKED** | Internal Docker bridge only | `vpro-web` app port (reached exclusively via Caddy) |

> [!CAUTION]
> **Port `9090` MUST remain loopback-only (`127.0.0.1:9090:9090` in [`deploy/vpro-web/docker-compose.yml`](../../deploy/vpro-web/docker-compose.yml)).** Never open TCP `9090` in DigitalOcean Cloud Firewall or UFW. As defense-in-depth, [`deploy/vpro-web/Caddyfile`](../../deploy/vpro-web/Caddyfile) also returns HTTP `404` for all `/internal/*` paths.

### 2.4 Host Bootstrap (Docker, Deploy User & Directory Layout)
Run once on the provisioned Ubuntu 24.04 Droplet:

```bash
# 1. Install Docker Engine + Docker Compose v2 plugin (official Docker apt repo)
curl -fsSL https://get.docker.com | sudo sh
sudo systemctl enable --now docker

# 2. Create a dedicated non-root deploy user in the docker group
sudo useradd --create-home --shell /bin/bash deploy
sudo usermod -aG docker deploy
DEPLOY_HOME="$(getent passwd deploy | cut -d: -f6)"
sudo install -d -m 0700 -o deploy -g deploy "$DEPLOY_HOME/.ssh"
# Add the public key corresponding to GitHub secret DO_SSH_KEY into "$DEPLOY_HOME/.ssh/authorized_keys"
# sudo chmod 0600 "$DEPLOY_HOME/.ssh/authorized_keys" && sudo chown deploy:deploy "$DEPLOY_HOME/.ssh/authorized_keys"

# 3. Create the canonical /srv/vpro host directory layout
#    Owned deploy:10001 (0755) on /srv/vpro/{data,data/releases,pmtiles,pictures}
#    so `deploy` runs sync-snapshot.sh and PMTiles uploads without root while
#    container UID 10001:10001 reads immutable 0444/0555 snapshot bundles.
sudo mkdir -p /srv/vpro/deploy /srv/vpro/data/releases /srv/vpro/pmtiles /srv/vpro/pictures /etc/vpro
sudo chown deploy:deploy /srv/vpro/deploy && sudo chmod 0755 /srv/vpro/deploy
sudo chown deploy:10001 /srv/vpro/data /srv/vpro/data/releases /srv/vpro/pmtiles /srv/vpro/pictures
sudo chmod 0755 /srv/vpro/data /srv/vpro/data/releases /srv/vpro/pmtiles /srv/vpro/pictures
sudo chown root:root /etc/vpro && sudo chmod 0700 /etc/vpro
```

> [!NOTE]
> **Deploy Directory Alignment:** [`.github/workflows/web-deploy.yml`](../../.github/workflows/web-deploy.yml) defaults `DO_DEPLOY_DIR` to `/opt/vpro-web` when the secret is unset. To keep all runtime files consolidated under `/srv/vpro/deploy`, set the GitHub Environment secret `DO_DEPLOY_DIR=/srv/vpro/deploy` (or create `/opt/vpro-web` owned by `deploy:deploy` if using the default).

```bash
# 4. Seed .env in your chosen deploy directory from deploy/vpro-web/env.example
#    and set VPRO_ENV, VPRO_DOMAIN, VPRO_IMAGE, VPRO_MEM_LIMIT, VPRO_CPUS
cp env.example /srv/vpro/deploy/.env
chmod 0640 /srv/vpro/deploy/.env
```

- **Optional Basic Auth for Non-Public `dev`:** Uncomment the `@protected` / `basic_auth` block in [`deploy/vpro-web/Caddyfile`](../../deploy/vpro-web/Caddyfile) (leaving `/healthz` and `/readyz` unauthenticated for CI health checks) using `docker compose exec caddy caddy hash-password --plaintext 'CHANGE_ME'`. Note that CI copies `deploy/vpro-web/Caddyfile` on deploy, so keep persistent `dev` auth configuration either in a tracked environment-specific branch/override or via a host-managed Caddy include if required.
- **Cold-Start Snapshot Prerequisite:** Publish and activate at least one verified snapshot bundle via `sync-snapshot.sh` so `/srv/vpro/data/current` exists before the first `docker compose up -d` (Docker bind-mounts `/srv/vpro/data/current` read-only at `/data` and `/srv/vpro/data` read-only at `/srv/vpro/data`).

---

## 3. Software-as-Code Provisioning (`deploy/vpro-web/infra/`)

All DigitalOcean, Cloudflare, Droplet bootstrap, GitHub Environment, and initial snapshot seeding steps are codified as idempotent, reusable Bash scripts under `deploy/vpro-web/infra/` so `devl` and `prod` stay reproducible without manual console drift.

### 3.1 Topology, Naming & Locality

| Resource | `devl` (`--env devl`) | `prod` (`--env prod`) | Notes |
|---|---|---|---|
| **DigitalOcean Team / Context** | `BECtools_developers` (`doctl --context vpro`) | `BECtools_developers` (`doctl --context vpro`) | Both projects live in the same DO team |
| **DigitalOcean Project** | `vpro-devl` (`Development`) | `vpro-prod` (`Production`) | `provision-do.sh` ensures both projects exist on every run |
| **Region & VPC Locality** | `tor1` · `default-tor1` VPC (`22f458d9-5654-4aee-95e0-4401bd4a2c8f`) | `tor1` · `default-tor1` VPC (`22f458d9-5654-4aee-95e0-4401bd4a2c8f`) | Canadian data residency + shared VPC locality with regional BEC services |
| **Droplet & Size** | `vpro-web-devl` (`s-2vcpu-4gb`, Ubuntu 24.04 x64) | `vpro-web-prod` (`s-2vcpu-4gb`, Ubuntu 24.04 x64) | `VPRO_MEM_LIMIT=2g` / `1.5` CPU (`devl`); `3g` / `1.75` CPU (`prod`) |
| **Cloud Firewall** | `vpro-web-devl-fw` | `vpro-web-prod-fw` | Inbound: TCP `22` (configurable `--ssh-cidr`), TCP `80`, TCP+UDP `443` only; loopback `:9090` never exposed |
| **Cloudflare Zone & FQDN** | `boostao.ca` $\rightarrow$ `vpro.devl.boostao.ca` | `boostao.ca` $\rightarrow$ `vpro.boostao.ca` | **DNS-only (`proxied: false`)** so Caddy handles Let's Encrypt ACME, HTTP/3 QUIC, and `PMTiles` HTTP `Range` cleanly |
| **GitHub Environment** | `dev` (`Boostao/vpro`) | `prod` (`Boostao/vpro`) | Stores all 6 SSH/healthcheck deployment secrets |
| **Host Data Ownership** | `/srv/vpro/{data,data/releases,pmtiles,pictures}` owned `deploy:10001` (`0755`) | Same | Lets `deploy` run `sync-snapshot.sh` and `PMTiles` uploads without root while container UID `10001:10001` reads `0444`/`0555` bundles |

### 3.2 Script Inventory

| Script | Responsibility |
|---|---|
| [`deploy/vpro-web/infra/env.defaults.sh`](../../deploy/vpro-web/infra/env.defaults.sh) | Shared defaults (`DO_CONTEXT`, `DO_REGION`, `DO_VPC_UUID`, `CF_ZONE`, `GH_REPO`, `/srv/vpro/deploy`) and `resolve_vpro_env_defaults <devl\|prod>` helper |
| [`deploy/vpro-web/infra/provision-do.sh`](../../deploy/vpro-web/infra/provision-do.sh) | Idempotently ensures both `vpro-devl` & `vpro-prod` DO Projects, target Droplet, project resource assignment, and Cloud Firewall — reconciling existing firewall rules on `--ssh-cidr` change while preserving attached droplets/tags (`--projects-only`, `--ssh-cidr`, `--json`) |
| [`deploy/vpro-web/infra/configure-dns.sh`](../../deploy/vpro-web/infra/configure-dns.sh) | Idempotently creates or updates the Cloudflare `A` record in `boostao.ca` via `cf` CLI with strict `0..255` IPv4 octet validation and preserved `cf` stderr diagnostics (DNS-only `proxied=false`, `ttl=300` by default) |
| [`deploy/vpro-web/infra/bootstrap-droplet.sh`](../../deploy/vpro-web/infra/bootstrap-droplet.sh) | Waits for SSH readiness, installs Docker Engine + Compose v2 & `unattended-upgrades`, hardens `sshd` (`99-vpro-hardening.conf`), creates password-locked `deploy` user in `docker` group, provisions `/srv/vpro/*` (`deploy:10001`, `0755`) and `/etc/vpro` (`root:root`, `0700`), uploads compose/Caddy/`sync-snapshot.sh`/`sync-auth-env.sh` (array-quoted `SUDO`, trapped `TMP_ENV`, `bash -s --` cleanup), and writes `0600` `.env` (preserving existing `.env` unless `--overwrite-env`) |
| [`deploy/vpro-web/infra/configure-github-env.sh`](../../deploy/vpro-web/infra/configure-github-env.sh) | Ensures GitHub Environment (`dev` or `prod`), pins ED25519 host key via `ssh-keyscan`, sets the 6 SSH/healthcheck deployment secrets, and optionally sets all `VPRO_AUTH_*` / `VPRO_CLOUD_*` / `VPRO_AUTH_RO_PG_DSN` secrets & variables (`--auth-only`, `--generate-auth-signing-key`, `--from-auth-env`, and file-backed secret ingestion) without echoing private keys |
| [`deploy/vpro-web/infra/seed-initial-snapshot.sh`](../../deploy/vpro-web/infra/seed-initial-snapshot.sh) | Runs fail-closed local `vpro-snapshot verify` first, then either triggers zero-downtime `sync-snapshot.sh` if `vpro-web` is running or cold-seeds `/srv/vpro/data/releases/<snapshotId>` (`0444`/`0555`, extracted with `--no-same-owner --no-same-permissions` via BSD-portable `mktemp -d` + remote `EXIT` trap) + atomic `/srv/vpro/data/current` symlink before first deploy |
| [`deploy/vpro-web/infra/provision-all.sh`](../../deploy/vpro-web/infra/provision-all.sh) | End-to-end orchestrator running all steps with an ephemeral Ed25519 deploy keypair (shredded on exit), optional `--pmtiles-dir` rsync, optional `--snapshot-bundle` seed, and optional `--trigger-deploy` dispatch |
| [`deploy/vpro-web/deploy-remote.sh`](../../deploy/vpro-web/deploy-remote.sh) | Shared SSH deployment runner invoked by `.github/workflows/web-deploy.yml` for both `deploy-dev` and `deploy-prod` (eliminating inline single-quoted SSH interpolations via `bash -s --` + `printf '%q'` / stdin transfers, enforcing `prod` PostgreSQL TLS guards, warning when `VPRO_AUTH_RO_PG_DSN` is unset in `prod`, and rolling back `.env.prev` on `/readyz` failure) |

### 3.3 Secrets Management Posture

- **No DigitalOcean Droplet Secrets Manager:** DigitalOcean does not provide a standalone Droplet Secrets Manager service. Secrets are never baked into Git, container images, or Droplet user-data.
- **Zero `BECMaster` PostgreSQL Credentials on `vpro-web` (Isolated in `vpro-sync`):** The public `vpro-web` container serves ecological plots strictly from pre-built, immutable SQLite snapshot bundles and holds **zero** `BECMaster` PostgreSQL privileges. When optional VPro Account authentication is enabled (`D-17`), `VPRO_AUTH_PG_DSN` on `vpro-web` uses a least-privilege role scoped **exclusively** to the `auth` schema. Cloud `BECMaster` PostgreSQL credentials (`VPRO_CLOUD_PG_CONTRIB_DSN`, `VPRO_CLOUD_PG_CUSTODIAN_DSN`) live **exclusively** in the isolated `vpro-sync` container (`D-18`), which conversely holds **zero** `VPRO_AUTH_SIGNING_KEY` and only read-only `auth.users` access (`VPRO_AUTH_RO_PG_DSN`). All secrets stay in the host-side `0600`/`0640` `.env` file, never in Git or container images, and are redacted from logs/errors.
- **CI/CD Deployment Secrets in GitHub Environments (`dev` / `prod`):** `provision-all.sh` generates an ephemeral Ed25519 keypair in a temporary `0700` directory, authorizes only the public key on `deploy`, uploads the private key directly to GitHub Environment secret `DO_SSH_KEY` via stdin, and shreds/deletes the local private key on exit.
- **Future Scheduled `BECMaster` Snapshot Extraction:** When automated PostgreSQL $\rightarrow$ `vpro-snapshot` builds are added later, store read-only PG extraction credentials either in a dedicated GitHub Actions Environment (for off-box runner builds) or in a root-only host file (`/etc/vpro/snapshot-pg.env`, `root:root`, `0600`, inside `/etc/vpro` `0700`) that is **never** bind-mounted into the `vpro-web` container.

### 3.4 Replicating `vpro-prod` (`vpro.boostao.ca`)

Once `vpro-devl` (`vpro.devl.boostao.ca`) is validated and `D-14` redaction policy sign-off is confirmed, provision `vpro-prod` end-to-end with one command (requires authenticated `doctl --context vpro`, `cf`, and `gh` CLIs):

```bash
# One-command idempotent prod provisioning + PMTiles + initial verified snapshot + CI deploy
deploy/vpro-web/infra/provision-all.sh \
  --env prod \
  --pmtiles-dir /path/to/local/pmtiles \
  --snapshot-bundle /path/to/verified-becmaster-snapshot \
  --vpro-snapshot-bin ./vpro-snapshot \
  --trigger-deploy
```

Or run the discrete steps individually when auditing or re-running a single stage:

```bash
# 1. DigitalOcean projects (vpro-devl + vpro-prod), Droplet (vpro-web-prod) & firewall
DO_OUT="$(deploy/vpro-web/infra/provision-do.sh --env prod --json)"
PROD_IP="$(printf '%s' "${DO_OUT}" | jq -er '.DROPLET_IP')"

# 2. Cloudflare DNS A record (vpro.boostao.ca -> PROD_IP, DNS-only)
deploy/vpro-web/infra/configure-dns.sh --env prod --ip "${PROD_IP}"

# 3. Bootstrap Droplet with a dedicated Ed25519 deploy keypair
deploy/vpro-web/infra/bootstrap-droplet.sh \
  --env prod --host "${PROD_IP}" --deploy-pubkey /tmp/prod_deploy.pub

# 4. Configure GitHub Environment 'prod' secrets (6 secrets incl. pinned host key)
deploy/vpro-web/infra/configure-github-env.sh \
  --env prod --host "${PROD_IP}" --ssh-key-file /tmp/prod_deploy

# 5. Verify locally & cold-seed initial snapshot before first web-deploy.yml run
deploy/vpro-web/infra/seed-initial-snapshot.sh \
  --host "${PROD_IP}" --bundle /path/to/verified-becmaster-snapshot --ssh-key /tmp/prod_deploy

# 6. Enable required reviewer protection on GitHub Environment 'prod', then tag web-v* or dispatch:
gh workflow run web-deploy.yml --repo Boostao/vpro -f environment=prod
```

---

## 4. GitHub Environments & Secrets Checklist

[`.github/workflows/web-deploy.yml`](../../.github/workflows/web-deploy.yml) builds `linux/amd64` container images to `ghcr.io/<owner>/<repo>/vpro-web` and deploys both `dev` and `prod` through shared [`deploy/vpro-web/deploy-remote.sh`](../../deploy/vpro-web/deploy-remote.sh) over SSH (`bash -s --` + stdin secret streaming, zero inline single-quoted SSH interpolations) with automatic `/readyz` rollback. All shell scripts under `deploy/vpro-web/` and `scripts/` are syntax-checked (`bash -n`) and linted (`shellcheck -x -P SCRIPTDIR`) as a blocking gate in `.github/workflows/ci.yml`.

### 4.1 Trigger & Environment Routing
- **Push to `main`** (changing `app/**`, `r/**`, `deploy/vpro-web/**`, or `.github/workflows/web-deploy.yml`): builds & pushes `:dev-<short_sha>` + `:dev`, then deploys to GitHub Environment **`dev`**.
- **Git tag `web-v*`** (e.g., `web-v1.0.0`): builds & pushes `:web-v*` + `:latest`, then deploys to GitHub Environment **`prod`**.
- **Manual `workflow_dispatch`:** Choose `environment` (`dev` | `prod`), optional existing GHCR `image_tag` (skips rebuild), and `include_r` (`true` default | `false` for ~55 MB Go-only image).
- **Graceful Skip Gate:** If `DO_HOST`, `DO_USER`, or `DO_SSH_KEY` is not yet set on the target environment, the build/push still succeeds and the SSH deploy step skips cleanly with a reminder in the job summary.
- **Recommended GitHub Environment Protection (`prod`):** Require at least 1 reviewer approval on the `prod` GitHub Environment and restrict deployments to `web-v*` tags / protected branches.

### 4.2 Exact Secrets & Variables Per Environment (`dev` and `prod`)

**Required / Core Deployment Secrets:**

| Secret Name | Required | Example Value / Notes |
|---|---|---|
| **`DO_HOST`** | **Yes** | Droplet public IPv4 or FQDN (e.g., `203.0.113.10` or `becmaster-dev.example.com`) |
| **`DO_USER`** | **Yes** | Non-root SSH user in `docker` group (e.g., `deploy`) |
| **`DO_SSH_KEY`** | **Yes** | Dedicated Ed25519 private key (PEM/OpenSSH format) authorized on the Droplet |
| **`DO_DEPLOY_DIR`** | Optional | Remote directory holding `docker-compose.yml`, `Caddyfile`, `sync-snapshot.sh`, `sync-auth-env.sh`, and `.env` (defaults to `/opt/vpro-web`; set `/srv/vpro/deploy` to match the `/srv/vpro/` layout) |
| **`VPRO_HEALTHCHECK_URL`** | Optional | External readiness URL verified after deploy (e.g., `https://becmaster-dev.example.com/readyz` or `https://becmaster.example.com/readyz`). If omitted, CI probes `http://127.0.0.1:8080/readyz` inside `vpro-web`. |
| **`DO_SSH_KNOWN_HOSTS`** | Optional *(recommended)* | Output of `ssh-keyscan -t ed25519 <DO_HOST>` to enforce `StrictHostKeyChecking=yes` instead of `accept-new` |

**Optional Central Account Auth (`/api/auth/*`) Secrets & Variables:**

When set on GitHub Environment `dev` or `prod`, [`web-deploy.yml`](../../.github/workflows/web-deploy.yml) streams any non-empty `VPRO_AUTH_*` values strictly over SSH stdin (base64-encoded, never via CLI args or logs) to [`deploy/vpro-web/sync-auth-env.sh`](../../deploy/vpro-web/sync-auth-env.sh), which atomically upserts them into `${DO_DEPLOY_DIR}/.env` (`chmod 600`) while preserving untouched keys and backing up `.env.prev` for automatic rollback if `/readyz` fails:

| Name | Kind | Notes |
|---|---|---|
| **`VPRO_AUTH_PG_DSN`** | **Secret** | PostgreSQL URI scoped to the `auth` schema (`sslmode=require` on remote hosts) |
| **`VPRO_AUTH_SIGNING_KEY`** | **Secret** | Base64-encoded 32-byte Ed25519 seed (or 64-byte key) persisted across restarts |
| **`VPRO_AUTH_RESEND_API_KEY`** | **Secret** | Optional Resend HTTPS API key for password reset emails |
| **`VPRO_AUTH_SMTP_PASS`** | **Secret** | Optional SMTP relay password |
| **`VPRO_AUTH_BOOTSTRAP_ADMINS`** | **Variable** *(or Secret)* | Comma-separated Custodian emails auto-promoted on registration |
| **`VPRO_AUTH_MAILER`** | **Variable** *(or Secret)* | `auto` (default), `resend`, `smtp`, or `log` (dev only) |
| **`VPRO_AUTH_ALLOW_LOG_MAILER`** | **Variable** *(or Secret)* | Leave unset/`false` in `prod` |
| **`VPRO_AUTH_FROM_EMAIL`** | **Variable** *(or Secret)* | Sender address (e.g., `VPro Accounts <noreply@boostao.ca>`) |
| **`VPRO_AUTH_SMTP_HOST` / `VPRO_AUTH_SMTP_PORT` / `VPRO_AUTH_SMTP_USER`** | **Variable** *(or Secret)* | Optional SMTP relay host, port (`587`/`465`), and username |
| **`VPRO_AUTH_ALLOW_INSECURE_PG_TLS`** | **Variable** *(dev only)* | Dev-only opt-in; intentionally never synced by `deploy-prod` |

**Optional Isolated Cloud Sync Gateway (`vpro-sync`, `/api/cloud/v1/*`) Secrets & Variables:**

Synced alongside `VPRO_AUTH_*` via [`deploy/vpro-web/sync-auth-env.sh`](../../deploy/vpro-web/sync-auth-env.sh) (leave `VPRO_CLOUD_PG_CONTRIB_DSN` empty to run `vpro-sync` in healthy idle mode):

| Name | Kind | Notes |
|---|---|---|
| **`VPRO_CLOUD_PG_CONTRIB_DSN`** | **Secret** | Least-privilege PostgreSQL URI for viewer/contributor reads, `download_log`, and `staging` submissions (`sslmode=require` on remote hosts; never passed to `vpro-web`; pool size `VPRO_CLOUD_PG_CONTRIB_MAX_CONNS`, clamped `1..4`) |
| **`VPRO_CLOUD_PG_CUSTODIAN_DSN`** | **Secret** | Optional elevated PostgreSQL URI used **only** after live `auth.users` confirms `role == "custodian"` & `!disabled` (merge, reject, standards publish, snapshot publish; pool size `VPRO_CLOUD_PG_CUSTODIAN_MAX_CONNS`, clamped `1..2`, total `<= 6`) |
| **`VPRO_AUTH_RO_PG_DSN`** | **Secret** | Dedicated read-only PostgreSQL URI scoped to `SELECT` on `auth.users` (Compose falls back to read-write `VPRO_AUTH_PG_DSN` strictly for dev convenience; **always** set a distinct read-only role in `prod` — `deploy-remote.sh` warns if unset in `prod`) |
| **`VPRO_AUTH_PUBLIC_KEY` / `VPRO_AUTH_PUBLIC_KEY_URL`** | **Variable** | Optional pinned base64 Ed25519 public key or URL (Compose defaults to `http://vpro-web:8080/api/auth/public-key`; `vpro-sync` never receives `VPRO_AUTH_SIGNING_KEY`) |
| **`VPRO_CLOUD_ALLOW_INSECURE_PG_TLS`** | **Variable** *(dev only)* | Dev-only opt-in to relax remote `BECMaster` PG TLS checks; unconditionally rejected by `deploy-remote.sh` in `prod` |
| **`VPRO_SYNC_MEM_LIMIT` / `VPRO_SYNC_CPUS` / `VPRO_SYNC_GOMEMLIMIT`** | **Variable** | Container resource bounds (defaults `512m` / `0.5` / `384MiB`; `VPRO_SYNC_GOMEMLIMIT` included in `sync-auth-env.sh` allowlist; large files stream via disk volume `vpro_sync_tmp:/tmp/vpro-sync`) |

Update auth secrets/variables on an existing environment at any time via:
```bash
deploy/vpro-web/infra/configure-github-env.sh --auth-only --env devl \
  --auth-pg-dsn-file /tmp/pg.dsn \
  --generate-auth-signing-key \
  --auth-bootstrap-admins "Will.MacKenzie@gov.bc.ca,Kiri.Daust@gov.bc.ca" \
  --auth-mailer auto
```

### 4.3 GHCR Pull Authentication (Private Repository Note)
- **During CI Deploys:** `web-deploy.yml` authenticates the Droplet to `ghcr.io` using `${{ github.actor }}` + `${{ secrets.GITHUB_TOKEN }}` (`packages: read`).
- **Standalone Droplet Pulls (`sync-snapshot.sh` Cold Bootstrap / Manual Maintenance):** If the `Boostao/vpro` repository or its GHCR package is **private**, run `docker login ghcr.io` once on the Droplet as `deploy` with a fine-grained/classic GitHub PAT scoped strictly to **`read:packages`** so standalone `docker run` (used by `sync-snapshot.sh` when `vpro-web` is not yet running) and manual `docker compose pull` can pull images without CI.

---

## 5. Periodic Snapshot Publishing & Zero-Downtime Refresh Runbook

Snapshots are built **offline** on a custodian workstation or build host from a canonical `VP08` SQLite database (never mutating source `.db` files), verified cryptographically, transferred to the Droplet, and activated with zero downtime.

### 5.1 Build & Verify Immutable Snapshot (Off-Box)
```bash
# Build headless vpro-snapshot CLI from repo root (or run from container image)
(cd app && CGO_ENABLED=1 GOTOOLCHAIN=go1.27.5+auto go build -tags vpro_headless -o ../vpro-snapshot ./cmd/vpro-snapshot)

# 1. Build immutable, redacted snapshot bundle (does NOT mutate --source)
./vpro-snapshot build \
  --source /path/to/BECMaster.db \
  --vlists /path/to/VLists.db \
  --support-dir /path/to/database-family \
  --snapshot-id becmaster-2026-11 \
  --label "BECMaster Provincial Snapshot (Nov 2026)" \
  --out /tmp/becmaster-2026-11

# 2. Verify SHA-256 digests, non-WAL DELETE header (1,1), mode=ro&immutable=1 openability,
#    VP08 schema integrity, 0-row <Project>_Audit, and RedBlueList coordinate redaction
./vpro-snapshot verify --bundle /tmp/becmaster-2026-11

# 3. Package compressed tarball for transfer to the Droplet
tar -C /tmp -czf /tmp/becmaster-2026-11.tar.gz becmaster-2026-11
```

What `vpro-snapshot build` guarantees (`app/cmd/vpro-snapshot/{publish,stage,verify,discover,manifest,redact}.go`):
1. Stages all 5 core `VP08` support databases (`VPro64.db`, `VLists.db`, `VUser.db`, `VMetaData.db`, `VMessageBoard.db`; `VPics.db` is optionally mounted separately via `VPRO_WEB_VPICS_PATH` or alongside `/srv/vpro/pictures`) and project/auxiliary `.db` files into a clean sibling staging directory.
2. Applies fail-closed `USysSppAttributes.RedBlueList` coordinate truncation (`--redact=true` by default).
3. Strips every `<Project>_Audit` table to **`0` rows**.
4. Finalizes every `.db` file: `PRAGMA wal_checkpoint(TRUNCATE)` $\rightarrow$ `PRAGMA journal_mode = DELETE` $\rightarrow$ `ANALYZE` & `VACUUM` $\rightarrow$ removes any `-wal`/`-shm`/`-journal` sidecars $\rightarrow$ verifies `mode=ro&immutable=1` openability and `PRAGMA quick_check`.
5. Writes deterministic `manifest.json` (`schemaVersion: 1`, `snapshotId`, `publishedAt`, `redacted`, `redactedPlotCount`, `standards`, `supportFiles`, `auxiliaryFiles`, `datasets`) and normalizes permissions to world-readable `0644` files / `0755` directories (`sync-snapshot.sh` then locks staged Droplet releases down to `0444`/`0555` before calling `vpro-snapshot verify`).

### 5.2 Transfer & Zero-Downtime Activation on the Droplet
```bash
# Transfer tarball to the Droplet
scp /tmp/becmaster-2026-11.tar.gz deploy@<DO_HOST>:/tmp/

# On the Droplet: stage, verify, atomically flip symlink, reload, verify /readyz & prune old releases
ssh deploy@<DO_HOST> \
  '/srv/vpro/deploy/sync-snapshot.sh /tmp/becmaster-2026-11.tar.gz --compose-dir /srv/vpro/deploy --data-root /srv/vpro/data --keep 3'
```

What [`deploy/vpro-web/sync-snapshot.sh`](../../deploy/vpro-web/sync-snapshot.sh) executes atomically:
1. Validates archive paths and entry types: rejects absolute paths, `..` traversal, and **any symlink, hardlink, or special file entry** via `tar -tv` (`^[^d-]`), extracts strictly with **`--no-same-owner --no-same-permissions`**, and parses `.env` safely even without a trailing EOF newline (`|| [ -n "${raw_key}" ]`). Reads `snapshotId` from `manifest.json` (refusing to overwrite the currently active release).
2. Enforces `0444`/`0555` permissions and moves the bundle into `/srv/vpro/data/releases/<snapshotId>`.
3. Runs `/usr/local/bin/vpro-snapshot verify --bundle ...` inside the running `vpro-web` container (or via standalone `docker run --rm` during first-time cold bootstrap before `vpro-web` starts). On failure, deletes the staged release and exits without touching `current`.
4. Atomically flips the relative symlink `/srv/vpro/data/current -> releases/<snapshotId>` via `mktemp -d` + `ln -s` + `mv -Tf` (valid identically on the host and inside the `/srv/vpro/data:ro` bind mount, with `EXIT` cleanup).
5. Sends `POST http://127.0.0.1:9090/internal/reload` to swap `ReadOnlyContextPool` to the new catalog generation and purge stale preview caches, then polls `/readyz` for up to 10 seconds.
6. **Automatic Rollback on Reload Failure:** If `/internal/reload` or `/readyz` fails, `sync-snapshot.sh` flips `/srv/vpro/data/current` back to the previous release and re-triggers `/internal/reload`.
7. Prunes inactive releases beyond `--keep 3` using portable Python3/`stat` mtime ordering (no GNU-only `find -printf`, always preserving the active release).

### 5.3 Instant Manual Rollback
Because `--keep 3` retains the last three verified bundles in `/srv/vpro/data/releases/`, rolling back to a previous snapshot takes under 2 seconds without restarting containers:

```bash
# List retained releases and current target
ls -la /srv/vpro/data/releases /srv/vpro/data/current

# Atomically repoint symlink to a retained release and trigger live reload
ln -s "releases/<previous-snapshot-id>" /srv/vpro/data/.current.rollback
mv -Tf /srv/vpro/data/.current.rollback /srv/vpro/data/current
curl -fsS -X POST http://127.0.0.1:9090/internal/reload
curl -fsS http://127.0.0.1:9090/readyz
```

---

## 6. Client Sign-Off Gate: Fail-Closed `RedBlueList` Coordinate Redaction

Consistent with `app/internal/cloudsync` and [`D-12` / `D-14`](../04_evidence_and_sources/decisions_and_gaps.md), **`vpro-snapshot build` enforces BC Conservation Data Centre (CDC) rare-plant coordinate redaction fail-closed by default (`--redact=true`)**:

- **Detection Rule (`app/cmd/vpro-snapshot/redact.go`):** Loads `USysSppAttributes.RedBlueList` from `VLists.db` (skipping synonym rows with `Codetype = 'S'`). If `VLists.db` lacks `USysSppAttributes` or required columns, `build` and `verify` **fail closed**.
- **Truncation Applied:** For every plot containing a Red- or Blue-listed taxon in `<Project>_Veg`, all six `_Env` coordinate columns (`Latitude`, `Longitude`, `UTMEasting`, `UTMNorthing`, `XCoord`, `YCoord`) are truncated to **`0.1°` (~10 km)** lat/lon and **`10,000 m`** UTM grid precision.
- **Manifest & Verification:** `manifest.json` records `"redacted": true` and exact per-dataset and total `redactedPlotCount`. `vpro-snapshot verify` re-scans every published project database to guarantee zero unredacted sensitive coordinates remain and exact `redactedPlotCount` parity.
- **Explicit Double-Gate Opt-Out (Requires Written Client Sign-Off):**
  - Passing `--redact=false` alone is **rejected** with an error.
  - Publishing unredacted coordinates requires passing **both** flags explicitly:
    ```bash
    ./vpro-snapshot build --source ... --out ... --redact=false --confirm-unredacted
    ```
  - **Policy Gate (`D-14`):** Keep `--redact=true` on all public or semi-public deployments until B.C. Ministry of Forests (Will MacKenzie) provides written sign-off confirming whether `prod` must remain redacted or whether an authenticated internal deployment may publish unredacted coordinates.

---

## 7. Runtime Configuration & Operational Diagnostics

### 7.1 Core `VPRO_WEB_*` Knobs ([`app/cmd/vpro-web/config.go`](../../app/cmd/vpro-web/config.go), [`deploy/vpro-web/env.example`](../../deploy/vpro-web/env.example) & [`deploy/vpro-web/docker-compose.yml`](../../deploy/vpro-web/docker-compose.yml))

All Go configuration variables for `vpro-web` and `vpro-sync` are mapped 1-to-1 across `env.example` and `docker-compose.yml`:

| Variable | Default | Purpose |
|---|---|---|
| `VPRO_WEB_ENV` | `dev` | Deployment environment label (`dev` or `prod`, mapped from `VPRO_ENV`) exposed in `/api/meta` |
| `VPRO_WEB_DATA_DIR` | `/srv/vpro/data/current` *(Compose)* | Active immutable snapshot directory (required unless `--dev-sample` is passed) |
| `VPRO_WEB_VPICS_PATH` | *(empty — auto-detected)* | Optional explicit path to `VPics.db` inside the container (auto-detected from snapshot bundle when empty) |
| `VPRO_WEB_R_CONCURRENCY` / `VPRO_WEB_R_TIMEOUT` | `2` / `180s` | Bounded R sidecar semaphore & per-job timeout (`503` + `Retry-After: 5` when saturated) |
| `VPRO_WEB_EXPORT_CONCURRENCY` / `VPRO_WEB_EXPORT_TIMEOUT` | `3` / `120s` | Bounded `.xlsx`/`.gpkg`/`.rds`/TurboVeg 3 export semaphore & timeout |
| `VPRO_WEB_POOL_SLOTS` / `VPRO_WEB_MAX_POOLS` | `6` / `16` | Read-only SQLite connection slots per `(Dataset, SU, Hierarchy)` key & max pooled keys |
| `VPRO_WEB_CACHE_MAX_MB` | `256` | Bounded in-memory LRU preview/summary response cache budget (MiB) |
| `VPRO_WEB_PMTILES_DIR` / `VPRO_WEB_PMTILES_CDN_BASE_URL` | `/pmtiles` / *(empty)* | Local read-only `PMTiles` directory or external CDN/Spaces base URL (`docker-compose.yml` also accepts legacy alias `VPRO_PMTILES_CDN_BASE_URL` as fallback) |
| `VPRO_WEB_EXTERNAL_LINKS_JSON` | `BECweb` + `byBEC` | Optional JSON array `[{"label","url","description"}]` overriding curated external BEC links returned in `GET /api/meta` (strict `http`/`https` validation, unknown fields rejected) |
| `VPRO_GOMEMLIMIT` | `1400MiB` | Soft Go runtime memory limit (`GOMEMLIMIT`) leaving headroom for Argon2id, `tmpfs` exports, and R workers inside `VPRO_MEM_LIMIT` |
| `VPRO_CLOUD_PG_CONTRIB_MAX_CONNS` / `VPRO_CLOUD_PG_CUSTODIAN_MAX_CONNS` | `4` / `2` | Isolated `vpro-sync` PostgreSQL pool caps (clamped `1..4` / `1..2`, total `<= 6`; paired with `VPRO_SYNC_MEM_LIMIT=512m`, `VPRO_SYNC_CPUS=0.5`, `VPRO_SYNC_GOMEMLIMIT=384MiB`) |

### 7.2 Optional Central Account Auth `VPRO_AUTH_*` Knobs (`app/internal/authserver` & `deploy/vpro-web/env.example`)

Leave `VPRO_AUTH_PG_DSN` empty to run `vpro-web` without user accounts (`authEnabled: false`). When configured:

| Variable | Default | Purpose |
|---|---|---|
| `VPRO_AUTH_PG_DSN` | *(empty — disabled)* | PostgreSQL connection URI scoped to the `auth` schema (automatically bootstrapped idempotently on startup; remote hosts require TLS checking `hostaddr` + `Fallbacks` by default and unconditionally in `prod`) |
| `VPRO_AUTH_ALLOW_INSECURE_PG_TLS` | `false` | Dev-only opt-in to bypass remote PostgreSQL TLS check when `VPRO_WEB_ENV=dev` (unconditionally rejected in `prod`) |
| `VPRO_AUTH_SIGNING_KEY` | *(empty)* | Base64-encoded Ed25519 32-byte seed or 64-byte private key for JWT signing (required in `prod` unless `VPRO_AUTH_SIGNING_KEY_FILE` is set; dev falls back to an ephemeral key) |
| `VPRO_AUTH_SIGNING_KEY_FILE` | *(empty)* | Optional filesystem path to load/persist the Ed25519 signing key (`0600` auto-created if missing; under `read_only: true` in Compose, requires a writable persistent volume owned by `10001:10001` — prefer `VPRO_AUTH_SIGNING_KEY` via `0600` `.env` or GitHub secrets) |
| `VPRO_AUTH_BOOTSTRAP_ADMINS` | *(empty)* | Comma-separated emails auto-promoted to `custodian` (Direct Edit & Admin) on registration (case-insensitive) |
| `VPRO_AUTH_MAILER` | `auto` | Password reset email transport: `auto` (Resend $\rightarrow$ SMTP $\rightarrow$ log), `resend`, `smtp`, or `log` (dev only) |
| `VPRO_AUTH_ALLOW_LOG_MAILER` | `false` | Explicit opt-in required to permit `LogMailer` in `prod` (leave `false` in production so reset emails are delivered) |
| `VPRO_AUTH_FROM_EMAIL` | `VPro Accounts <noreply@boostao.ca>` | Sender address for password reset code emails |
| `VPRO_AUTH_RESEND_API_KEY` | *(empty)* | Resend HTTPS API key (`POST https://api.resend.com/emails`) |
| `VPRO_AUTH_SMTP_HOST` / `VPRO_AUTH_SMTP_PORT` | *(empty)* / `587` | SMTP relay host and port (`587` STARTTLS or `465` implicit TLS) |
| `VPRO_AUTH_SMTP_USER` / `VPRO_AUTH_SMTP_PASS` | *(empty)* | Optional SMTP authentication credentials (redacted from all logs/errors) |

### 7.3 Placeholder Handoff Summary (Values to Replace at Provisioning)
All checked-in deployment files use safe placeholder values so no real IP, domain, or secret is committed to Git. Before going live on DigitalOcean, replace:
1. **Droplet `.env` (from [`deploy/vpro-web/env.example`](../../deploy/vpro-web/env.example)):** `VPRO_ENV` (`dev` | `prod`), `VPRO_DOMAIN` (`becmaster-dev.<domain>` / `becmaster.<domain>`), `VPRO_IMAGE` (pin immutable `web-v*` tag in `prod`), `VPRO_MEM_LIMIT` / `VPRO_CPUS`, and optional `VPRO_WEB_PMTILES_CDN_BASE_URL` / `VPRO_WEB_EXTERNAL_LINKS_JSON`.
2. **DNS Records:** `A` (and optional `AAAA`) pointing `VPRO_DOMAIN` to the Droplet public IP before first Caddy start.
3. **GitHub Environment Secrets (`dev` and `prod`):** `DO_HOST`, `DO_USER`, `DO_SSH_KEY`, plus optional `DO_DEPLOY_DIR` (`/srv/vpro/deploy`), `VPRO_HEALTHCHECK_URL`, and `DO_SSH_KNOWN_HOSTS`.
4. **Initial Snapshot:** Build, verify (`vpro-snapshot verify`), transfer, and activate at least one bundle via `sync-snapshot.sh` so `/srv/vpro/data/current` exists before first `docker compose up -d`.

### 7.4 Health, Readiness & Loopback Inspection Commands
```bash
# Public liveness, readiness, snapshot/standards/external-links metadata & BECMaster filter options
curl -fsS https://<VPRO_DOMAIN>/healthz
curl -fsS https://<VPRO_DOMAIN>/readyz
curl -fsS https://<VPRO_DOMAIN>/api/meta
curl -fsS https://<VPRO_DOMAIN>/api/becmaster/filter-options

# Loopback-only operational stats (pool slots, reload count, cache usage, in-flight export/R counts)
curl -fsS http://127.0.0.1:9090/internal/stats

# Container logs & health status
docker compose -f /srv/vpro/deploy/docker-compose.yml ps
docker compose -f /srv/vpro/deploy/docker-compose.yml logs --tail=100 vpro-web caddy

# Local developer smoke test (no external BECMaster snapshot required)
(cd app && CGO_ENABLED=1 GOTOOLCHAIN=go1.27.5+auto go run -tags vpro_headless ./cmd/vpro-web --dev-sample)
```
