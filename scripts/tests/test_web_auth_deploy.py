import base64
import io
import os
from pathlib import Path
import re
import stat
import subprocess
import tarfile
import tempfile
import unittest

try:
    import yaml
except ImportError:  # pragma: no cover
    yaml = None

REPO_ROOT = Path(__file__).resolve().parents[2]
SYNC_AUTH_ENV_SH = REPO_ROOT / "deploy" / "vpro-web" / "sync-auth-env.sh"
SYNC_SNAPSHOT_SH = REPO_ROOT / "deploy" / "vpro-web" / "sync-snapshot.sh"
DEPLOY_REMOTE_SH = REPO_ROOT / "deploy" / "vpro-web" / "deploy-remote.sh"
BOOTSTRAP_DROPLET_SH = REPO_ROOT / "deploy" / "vpro-web" / "infra" / "bootstrap-droplet.sh"
CONFIGURE_DNS_SH = REPO_ROOT / "deploy" / "vpro-web" / "infra" / "configure-dns.sh"
CONFIGURE_GH_ENV_SH = REPO_ROOT / "deploy" / "vpro-web" / "infra" / "configure-github-env.sh"
SEED_SNAPSHOT_SH = REPO_ROOT / "deploy" / "vpro-web" / "infra" / "seed-initial-snapshot.sh"
WEB_DEPLOY_YML = REPO_ROOT / ".github" / "workflows" / "web-deploy.yml"
DOCKERFILE = REPO_ROOT / "deploy" / "vpro-web" / "Dockerfile"
DOCKER_COMPOSE_YML = REPO_ROOT / "deploy" / "vpro-web" / "docker-compose.yml"
ENV_EXAMPLE = REPO_ROOT / "deploy" / "vpro-web" / "env.example"
CADDYFILE = REPO_ROOT / "deploy" / "vpro-web" / "Caddyfile"


def extract_quoted_heredocs(script_text: str, prefix: str = "REMOTE_") -> list[tuple[str, str]]:
    """Return list of (tag, body) for single-quoted heredocs matching <<'<prefix>*'."""
    out: list[tuple[str, str]] = []
    lines = script_text.splitlines()
    i = 0
    while i < len(lines):
        m = re.search(rf"<<'({re.escape(prefix)}[A-Z0-9_]*)'", lines[i])
        if m:
            tag = m.group(1)
            body_lines: list[str] = []
            i += 1
            while i < len(lines) and lines[i].strip() != tag:
                body_lines.append(lines[i])
                i += 1
            out.append((tag, "\n".join(body_lines) + "\n"))
        i += 1
    return out


def encode_updates(items: list[tuple[str, str]]) -> bytes:
    lines = []
    for k, v in items:
        b64 = base64.b64encode(v.encode("utf-8")).decode("ascii")
        lines.append(f"{k}\t{b64}\n")
    return "".join(lines).encode("utf-8")


class WebAuthDeploySyncTests(unittest.TestCase):
    def test_sync_auth_env_upserts_preserves_existing_chmod_600_and_redacts_output(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            env_path = Path(tmp) / ".env"
            env_path.write_text(
                "# Header comment\n"
                "VPRO_ENV=dev\n"
                "VPRO_IMAGE=ghcr.io/boostao/vpro/vpro-web:dev\n"
                "VPRO_AUTH_PG_DSN=\n"
                "VPRO_AUTH_MAILER=log\n",
                encoding="utf-8",
            )
            os.chmod(env_path, 0o644)

            secret_dsn = "postgres://admin:p$ss+w/d?x=1&y=2@db.example.com:25060/vpro?sslmode=require"
            secret_key = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789+/=="
            secret_smtp_pass = "quote'and$dollar\\slash\"end"
            secret_trailing_slash = "resend_key_trailing\\"
            from_email = "VPro Accounts <noreply@boostao.ca>"

            payload = encode_updates([
                ("VPRO_AUTH_PG_DSN", secret_dsn),
                ("VPRO_AUTH_SIGNING_KEY", secret_key),
                ("VPRO_AUTH_BOOTSTRAP_ADMINS", "Will.MacKenzie@gov.bc.ca,Kiri.Daust@gov.bc.ca"),
                ("VPRO_AUTH_MAILER", "auto"),
                ("VPRO_AUTH_FROM_EMAIL", from_email),
                ("VPRO_AUTH_SMTP_PASS", secret_smtp_pass),
                ("VPRO_AUTH_RESEND_API_KEY", secret_trailing_slash),
                ("VPRO_SYNC_GOMEMLIMIT", "384MiB"),
            ])

            proc = subprocess.run(
                ["bash", str(SYNC_AUTH_ENV_SH), str(env_path)],
                input=payload,
                capture_output=True,
                check=False,
            )
            self.assertEqual(proc.returncode, 0, proc.stderr.decode("utf-8", "replace"))
            combined_out = proc.stdout.decode("utf-8", "replace") + proc.stderr.decode("utf-8", "replace")
            for secret in (secret_dsn, secret_key, secret_smtp_pass, secret_trailing_slash, "p$ss+w/d"):
                self.assertNotIn(secret, combined_out)
            self.assertIn("VPRO_AUTH_PG_DSN", combined_out)
            self.assertIn("VPRO_AUTH_SIGNING_KEY", combined_out)

            mode = stat.S_IMODE(env_path.stat().st_mode)
            self.assertEqual(mode, 0o600)

            content = env_path.read_text(encoding="utf-8")
            self.assertIn("# Header comment\n", content)
            self.assertIn("VPRO_ENV=dev\n", content)
            self.assertIn("VPRO_IMAGE=ghcr.io/boostao/vpro/vpro-web:dev\n", content)
            self.assertEqual(content.count("VPRO_AUTH_PG_DSN="), 1)
            self.assertEqual(content.count("VPRO_AUTH_MAILER="), 1)
            self.assertIn(f"VPRO_AUTH_PG_DSN='{secret_dsn}'\n", content)
            self.assertIn(f"VPRO_AUTH_SIGNING_KEY='{secret_key}'\n", content)
            self.assertIn("VPRO_AUTH_MAILER='auto'\n", content)
            self.assertIn(f"VPRO_AUTH_FROM_EMAIL='{from_email}'\n", content)
            self.assertIn('VPRO_AUTH_SMTP_PASS="quote\'and$$dollar\\\\slash\\"end"\n', content)
            self.assertIn('VPRO_AUTH_RESEND_API_KEY="resend_key_trailing\\\\"\n', content)
            self.assertIn("VPRO_SYNC_GOMEMLIMIT='384MiB'\n", content)

    def test_sync_auth_env_rejects_disallowed_key_and_newlines_without_mutating(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            env_path = Path(tmp) / ".env"
            original = "VPRO_ENV=dev\nVPRO_IMAGE=old\n"
            env_path.write_text(original, encoding="utf-8")

            proc_key = subprocess.run(
                ["bash", str(SYNC_AUTH_ENV_SH), str(env_path)],
                input=encode_updates([("VPRO_IMAGE", "evil")]),
                capture_output=True,
                check=False,
            )
            self.assertNotEqual(proc_key.returncode, 0)
            self.assertEqual(env_path.read_text(encoding="utf-8"), original)

            proc_nl = subprocess.run(
                ["bash", str(SYNC_AUTH_ENV_SH), str(env_path)],
                input=encode_updates([("VPRO_AUTH_MAILER", "auto\nVPRO_IMAGE=evil")]),
                capture_output=True,
                check=False,
            )
            self.assertNotEqual(proc_nl.returncode, 0)
            self.assertEqual(env_path.read_text(encoding="utf-8"), original)

            raw_secret_line = b"postgres://secret:topsecret@db.example.com/vpro\n"
            proc_bad_key = subprocess.run(
                ["bash", str(SYNC_AUTH_ENV_SH), str(env_path)],
                input=raw_secret_line,
                capture_output=True,
                check=False,
            )
            self.assertNotEqual(proc_bad_key.returncode, 0)
            self.assertNotIn(b"topsecret", proc_bad_key.stderr)
            self.assertEqual(env_path.read_text(encoding="utf-8"), original)

    def test_web_deploy_workflow_and_configure_script_contract(self) -> None:
        raw = WEB_DEPLOY_YML.read_text(encoding="utf-8")
        deploy_raw = DEPLOY_REMOTE_SH.read_text(encoding="utf-8")
        for text in (raw, deploy_raw):
            self.assertNotIn("VPRO_AUTH_MAILER_MODE", text)
            self.assertNotIn("VPRO_AUTH_MAIL_FROM", text)
            self.assertNotIn("cp -p .env .env.prev", text)
            # No inline single-quoted SSH string interpolations for DEPLOY_DIR / GHCR_USERNAME.
            self.assertNotIn("'${DEPLOY_DIR}'", text)
            self.assertNotIn("'${GHCR_USERNAME}'", text)

        self.assertEqual(raw.count("bash deploy/vpro-web/deploy-remote.sh"), 2)
        self.assertEqual(deploy_raw.count("install -m 600 .env .env.prev"), 1)
        self.assertEqual(deploy_raw.count("cp -f Caddyfile Caddyfile.prev"), 1)
        self.assertEqual(deploy_raw.count("mv -f Caddyfile.prev Caddyfile"), 2)
        self.assertEqual(deploy_raw.count("rm -f .env.prev Caddyfile.prev"), 1)
        self.assertEqual(
            deploy_raw.count(
                "if docker compose pull vpro-web && docker compose up -d --remove-orphans "
                "&& docker compose up -d --force-recreate --no-deps caddy && verify_ready; then"
            ),
            1,
        )
        # 1 deploy path + 2 rollback branches must force-recreate caddy so scp'd Caddyfile inodes reload.
        self.assertEqual(deploy_raw.count("docker compose up -d --force-recreate --no-deps caddy"), 3)
        self.assertEqual(deploy_raw.count('if [ "${cloud_status}" = "401" ]; then'), 1)
        self.assertEqual(deploy_raw.count("${HEALTHCHECK_ORIGIN}/api/cloud/v1/status"), 1)
        self.assertEqual(
            deploy_raw.count("docker compose exec -T vpro-sync curl -fsS --max-time 10 http://127.0.0.1:8081/readyz"),
            1,
        )

        # Syntax-check deploy-remote.sh and every embedded REMOTE_* heredoc with bash -n.
        proc_deploy_syntax = subprocess.run(["bash", "-n", str(DEPLOY_REMOTE_SH)], capture_output=True, check=False)
        self.assertEqual(proc_deploy_syntax.returncode, 0, proc_deploy_syntax.stderr.decode("utf-8", "replace"))
        heredocs = extract_quoted_heredocs(deploy_raw, "REMOTE_")
        self.assertGreaterEqual(len(heredocs), 4)
        for tag, body in heredocs:
            proc_remote = subprocess.run(
                ["bash", "-n"],
                input=body.encode("utf-8"),
                capture_output=True,
                check=False,
            )
            self.assertEqual(
                proc_remote.returncode,
                0,
                f"deploy-remote.sh {tag} syntax error: {proc_remote.stderr.decode('utf-8', 'replace')}",
            )

        # Defense-in-depth: deploy-remote.sh rejects insecure PG TLS overrides in prod.
        for bad_var in ("VPRO_AUTH_ALLOW_INSECURE_PG_TLS", "VPRO_CLOUD_ALLOW_INSECURE_PG_TLS"):
            env = {
                "PATH": os.environ.get("PATH", "/usr/bin:/bin"),
                "TARGET_ENV": "prod",
                "DO_HOST": "127.0.0.1",
                "DO_USER": "deploy",
                "DO_SSH_KEY": "fake-key",
                "GHCR_USERNAME": "ci",
                "GHCR_TOKEN": "tok",
                "TARGET_IMAGE": "ghcr.io/boostao/vpro/vpro-web:web-v1.0.0",
                bad_var: "true",
            }
            proc_guard = subprocess.run(
                ["bash", str(DEPLOY_REMOTE_SH)],
                env=env,
                capture_output=True,
                check=False,
            )
            self.assertNotEqual(proc_guard.returncode, 0)
            self.assertIn("forbidden in prod", proc_guard.stderr.decode("utf-8", "replace"))

        if yaml is not None:
            parsed = yaml.safe_load(raw)
            jobs = parsed["jobs"]
            dev_step = jobs["deploy-dev"]["steps"][-1]
            prod_step = jobs["deploy-prod"]["steps"][-1]
            dev_env = dev_step["env"]
            prod_env = prod_step["env"]

            self.assertEqual(dev_env.get("TARGET_ENV"), "dev")
            self.assertEqual(prod_env.get("TARGET_ENV"), "prod")
            self.assertIn("deploy/vpro-web/deploy-remote.sh", dev_step["run"])
            self.assertIn("deploy/vpro-web/deploy-remote.sh", prod_step["run"])

            expected_common = {
                "VPRO_AUTH_PG_DSN",
                "VPRO_AUTH_RO_PG_DSN",
                "VPRO_AUTH_SIGNING_KEY",
                "VPRO_AUTH_PUBLIC_KEY",
                "VPRO_AUTH_PUBLIC_KEY_URL",
                "VPRO_AUTH_RESEND_API_KEY",
                "VPRO_AUTH_SMTP_PASS",
                "VPRO_AUTH_BOOTSTRAP_ADMINS",
                "VPRO_AUTH_MAILER",
                "VPRO_AUTH_ALLOW_LOG_MAILER",
                "VPRO_AUTH_FROM_EMAIL",
                "VPRO_AUTH_SMTP_HOST",
                "VPRO_AUTH_SMTP_PORT",
                "VPRO_AUTH_SMTP_USER",
                "VPRO_CLOUD_PG_CONTRIB_DSN",
                "VPRO_CLOUD_PG_CUSTODIAN_DSN",
            }
            for key in expected_common:
                self.assertIn(key, dev_env)
                self.assertIn(key, prod_env)
            self.assertIn("VPRO_AUTH_ALLOW_INSECURE_PG_TLS", dev_env)
            self.assertNotIn("VPRO_AUTH_ALLOW_INSECURE_PG_TLS", prod_env)
            self.assertIn("VPRO_CLOUD_ALLOW_INSECURE_PG_TLS", dev_env)
            self.assertNotIn("VPRO_CLOUD_ALLOW_INSECURE_PG_TLS", prod_env)

        proc_syntax = subprocess.run(["bash", "-n", str(CONFIGURE_GH_ENV_SH)], capture_output=True, check=False)
        self.assertEqual(proc_syntax.returncode, 0, proc_syntax.stderr.decode("utf-8", "replace"))

        proc_help = subprocess.run(["bash", str(CONFIGURE_GH_ENV_SH), "--help"], capture_output=True, check=False)
        self.assertEqual(proc_help.returncode, 0)
        help_out = proc_help.stdout.decode("utf-8", "replace")
        for expected_var in (
            "VPRO_AUTH_RO_PG_DSN",
            "VPRO_AUTH_PUBLIC_KEY",
            "VPRO_AUTH_PUBLIC_KEY_URL",
            "VPRO_CLOUD_PG_CONTRIB_DSN",
            "VPRO_CLOUD_PG_CUSTODIAN_DSN",
            "VPRO_CLOUD_ALLOW_INSECURE_PG_TLS",
        ):
            self.assertIn(expected_var, help_out)

        proc_prod_guard = subprocess.run(
            [
                "bash",
                str(CONFIGURE_GH_ENV_SH),
                "--auth-only",
                "--env",
                "prod",
                "--auth-allow-insecure-pg-tls",
                "true",
            ],
            capture_output=True,
            check=False,
        )
        self.assertNotEqual(proc_prod_guard.returncode, 0)
        self.assertIn("VPRO_AUTH_ALLOW_INSECURE_PG_TLS", proc_prod_guard.stderr.decode("utf-8", "replace"))

        proc_cloud_prod_guard = subprocess.run(
            [
                "bash",
                str(CONFIGURE_GH_ENV_SH),
                "--auth-only",
                "--env",
                "prod",
                "--cloud-allow-insecure-pg-tls",
                "true",
            ],
            capture_output=True,
            check=False,
        )
        self.assertNotEqual(proc_cloud_prod_guard.returncode, 0)
        self.assertIn("VPRO_CLOUD_ALLOW_INSECURE_PG_TLS", proc_cloud_prod_guard.stderr.decode("utf-8", "replace"))

    def test_vpro_sync_isolation_dockerfile_compose_caddy_and_env_sync(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            env_path = Path(tmp) / ".env"
            env_path.write_text("VPRO_ENV=dev\nVPRO_IMAGE=ghcr.io/boostao/vpro/vpro-web:dev\n", encoding="utf-8")
            contrib_dsn = "postgres://vpro_contrib:CloudSecret123@db.example.com:5432/becmaster?sslmode=require"
            cust_dsn = "postgres://vpro_cust:CustSecret456@db.example.com:5432/becmaster?sslmode=require"
            auth_ro_dsn = "postgres://vpro_auth_ro:AuthROSecret789@db.example.com:5432/vpro_auth?sslmode=require"

            proc = subprocess.run(
                ["bash", str(SYNC_AUTH_ENV_SH), str(env_path)],
                input=encode_updates([
                    ("VPRO_CLOUD_PG_CONTRIB_DSN", contrib_dsn),
                    ("VPRO_CLOUD_PG_CUSTODIAN_DSN", cust_dsn),
                    ("VPRO_AUTH_RO_PG_DSN", auth_ro_dsn),
                    ("VPRO_AUTH_PUBLIC_KEY_URL", "http://vpro-web:8080/api/auth/public-key"),
                ]),
                capture_output=True,
                check=False,
            )
            self.assertEqual(proc.returncode, 0, proc.stderr.decode("utf-8", "replace"))
            combined_out = proc.stdout.decode("utf-8", "replace") + proc.stderr.decode("utf-8", "replace")
            for secret in (contrib_dsn, cust_dsn, auth_ro_dsn, "CloudSecret123", "CustSecret456", "AuthROSecret789"):
                self.assertNotIn(secret, combined_out)

        dockerfile_raw = DOCKERFILE.read_text(encoding="utf-8")
        self.assertIn("go build -tags vpro_headless -trimpath -ldflags=\"-s -w\" -o /out/vpro-sync ./cmd/vpro-sync", dockerfile_raw)
        self.assertIn("COPY --from=go-builder --chmod=0755 /out/vpro-sync /usr/local/bin/vpro-sync", dockerfile_raw)

        caddy_raw = CADDYFILE.read_text(encoding="utf-8")
        self.assertIn("handle /api/cloud/*", caddy_raw)
        self.assertIn("reverse_proxy vpro-sync:8081", caddy_raw)
        self.assertIn("flush_interval -1", caddy_raw)

        compose_raw = DOCKER_COMPOSE_YML.read_text(encoding="utf-8")
        if yaml is not None:
            compose = yaml.safe_load(compose_raw)
            services = compose["services"]
            self.assertIn("vpro-web", services)
            self.assertIn("vpro-sync", services)
            self.assertIn("caddy", services)

            web_env = services["vpro-web"]["environment"]
            sync_svc = services["vpro-sync"]
            sync_env = sync_svc["environment"]

            # Strict credential isolation: vpro-web NEVER sees BECMaster PG creds; vpro-sync NEVER sees signing key.
            self.assertNotIn("VPRO_CLOUD_PG_CONTRIB_DSN", web_env)
            self.assertNotIn("VPRO_CLOUD_PG_CUSTODIAN_DSN", web_env)
            self.assertNotIn("VPRO_AUTH_SIGNING_KEY", sync_env)
            self.assertNotIn("VPRO_AUTH_SIGNING_KEY_FILE", sync_env)

            self.assertEqual(sync_svc["entrypoint"], ["/usr/local/bin/vpro-sync"])
            self.assertTrue(sync_svc["read_only"])
            self.assertIn("512m", str(sync_svc["mem_limit"]))
            self.assertIn("VPRO_CLOUD_PG_CONTRIB_DSN", sync_env)
            self.assertIn("VPRO_CLOUD_PG_CONTRIB_MAX_CONNS", sync_env)
            self.assertIn("VPRO_CLOUD_PG_CUSTODIAN_DSN", sync_env)
            self.assertIn("VPRO_CLOUD_PG_CUSTODIAN_MAX_CONNS", sync_env)
            self.assertIn("VPRO_AUTH_RO_PG_DSN", sync_env)
            self.assertIn("VPRO_AUTH_PUBLIC_KEY_URL", sync_env)
            self.assertEqual(
                web_env.get("VPRO_WEB_PMTILES_CDN_BASE_URL"),
                "${VPRO_WEB_PMTILES_CDN_BASE_URL:-${VPRO_PMTILES_CDN_BASE_URL:-}}",
            )
            for key in (
                "VPRO_WEB_EXPORT_TIMEOUT",
                "VPRO_WEB_R_TIMEOUT",
                "VPRO_WEB_POOL_SLOTS",
                "VPRO_WEB_MAX_POOLS",
                "VPRO_WEB_EXTERNAL_LINKS_JSON",
                "VPRO_WEB_VPICS_PATH",
            ):
                self.assertIn(key, web_env)
            self.assertIn("vpro-sync", services["caddy"]["depends_on"])
            # /tmp/vpro-sync must be disk-backed (named volume) rather than RAM tmpfs inside mem_limit=512m.
            self.assertIn("vpro_sync_tmp:/tmp/vpro-sync", sync_svc.get("volumes", []))
            self.assertIn("vpro_sync_tmp", compose.get("volumes", {}))
            for tfs in sync_svc.get("tmpfs", []):
                self.assertNotIn("/tmp/vpro-sync", str(tfs))

        env_example_raw = ENV_EXAMPLE.read_text(encoding="utf-8")
        self.assertIn("\nVPRO_WEB_PMTILES_CDN_BASE_URL=\n", env_example_raw)
        self.assertNotIn("\nVPRO_PMTILES_CDN_BASE_URL=\n", env_example_raw)
        self.assertIn("read_only: true", env_example_raw)
        for documented_key in (
            "VPRO_CLOUD_PG_CONTRIB_MAX_CONNS=",
            "VPRO_CLOUD_PG_CUSTODIAN_MAX_CONNS=",
            "VPRO_WEB_EXPORT_TIMEOUT=",
            "VPRO_WEB_R_TIMEOUT=",
            "VPRO_WEB_POOL_SLOTS=",
            "VPRO_WEB_MAX_POOLS=",
            "VPRO_WEB_EXTERNAL_LINKS_JSON=",
            "VPRO_WEB_VPICS_PATH=",
        ):
            self.assertIn(documented_key, env_example_raw)

    def test_web_deploy_cloud_sync_configured_and_origin_helpers(self) -> None:
        raw = DEPLOY_REMOTE_SH.read_text(encoding="utf-8")
        # Extract the exact cloud_sync_configured() definition and HEALTHCHECK_ORIGIN sed snippet from deploy-remote.sh.
        start = raw.index("cloud_sync_configured() {")
        lines = raw[start:].splitlines()
        fn_lines: list[str] = []
        for line in lines:
            fn_lines.append(line)
            if line.strip() == "}":
                break
        fn_def = "\n".join(fn_lines)

        origin_line = next(
            line.strip()
            for line in raw.splitlines()
            if "HEALTHCHECK_ORIGIN=\"$(printf" in line
        )

        with tempfile.TemporaryDirectory() as tmp:
            env_file = Path(tmp) / ".env"
            cases = [
                ("VPRO_ENV=dev\nVPRO_CLOUD_PG_CONTRIB_DSN=\n", False),
                ("VPRO_CLOUD_PG_CONTRIB_DSN=''\n", False),
                ('VPRO_CLOUD_PG_CONTRIB_DSN=""\r\n', False),
                ("VPRO_CLOUD_PG_CONTRIB_DSN='postgres://u:p@10.0.0.2:5432/becmaster_dev?sslmode=require'\n", True),
                ('VPRO_CLOUD_PG_CONTRIB_DSN="postgres://u:p@10.0.0.2:5432/becmaster_dev?sslmode=require"\r\n', True),
                ("VPRO_CLOUD_PG_CONTRIB_DSN=postgres://u:p@10.0.0.2:5432/becmaster_dev?sslmode=require\n", True),
                ("VPRO_CLOUD_PG_CONTRIB_DSN=postgres://old\nVPRO_CLOUD_PG_CONTRIB_DSN=\n", False),
            ]
            for env_text, expected in cases:
                env_file.write_text(env_text, encoding="utf-8")
                proc = subprocess.run(
                    ["bash", "-euo", "pipefail", "-c", f"cd '{tmp}'\n{fn_def}\ncloud_sync_configured"],
                    capture_output=True,
                    check=False,
                )
                self.assertEqual(
                    proc.returncode == 0,
                    expected,
                    f"cloud_sync_configured mismatch for {env_text!r}: rc={proc.returncode} err={proc.stderr!r}",
                )
                self.assertEqual(proc.stdout, b"")

        for url, expected_origin in (
            ("https://vpro.devl.boostao.ca/readyz", "https://vpro.devl.boostao.ca"),
            ("https://vpro.boostao.ca:8443/readyz?probe=1", "https://vpro.boostao.ca:8443"),
            ("https://vpro.boostao.ca", "https://vpro.boostao.ca"),
        ):
            proc = subprocess.run(
                ["bash", "-euo", "pipefail", "-c", f'HEALTHCHECK_URL="{url}"\n{origin_line}\nprintf "%s" "${{HEALTHCHECK_ORIGIN}}"'],
                capture_output=True,
                check=False,
            )
            self.assertEqual(proc.returncode, 0, proc.stderr.decode("utf-8", "replace"))
            self.assertEqual(proc.stdout.decode("utf-8"), expected_origin)

    def test_sync_snapshot_rejects_symlinks_hardlinks_traversal_and_is_portable(self) -> None:
        sync_raw = SYNC_SNAPSHOT_SH.read_text(encoding="utf-8")
        self.assertIn("--no-same-owner --no-same-permissions", sync_raw)
        self.assertIn('|| [ -n "${raw_key}" ]', sync_raw)
        self.assertNotIn(".current.next.$$", sync_raw)
        self.assertNotIn("-printf", sync_raw)

        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            data_root = tmp_path / "data"
            compose_dir = tmp_path / "compose"
            compose_dir.mkdir()
            # Intentionally omit trailing newline in .env to verify read loop handles EOF line.
            (compose_dir / ".env").write_text(f"VPRO_DATA_ROOT={data_root}", encoding="utf-8")

            def write_tar(name: str, builder) -> Path:
                tar_path = tmp_path / name
                with tarfile.open(tar_path, "w:gz") as tf:
                    builder(tf)
                return tar_path

            manifest_bytes = b'{"snapshotId":"snap-1"}\n'

            def add_manifest(tf: tarfile.TarFile) -> None:
                info = tarfile.TarInfo("manifest.json")
                info.size = len(manifest_bytes)
                tf.addfile(info, io.BytesIO(manifest_bytes))

            def add_symlink(tf: tarfile.TarFile) -> None:
                add_manifest(tf)
                sym = tarfile.TarInfo("evil_link")
                sym.type = tarfile.SYMTYPE
                sym.linkname = "/etc/passwd"
                tf.addfile(sym)

            def add_hardlink(tf: tarfile.TarFile) -> None:
                add_manifest(tf)
                hl = tarfile.TarInfo("evil_hardlink")
                hl.type = tarfile.LNKTYPE
                hl.linkname = "manifest.json"
                tf.addfile(hl)

            def add_traversal(tf: tarfile.TarFile) -> None:
                add_manifest(tf)
                info = tarfile.TarInfo("../escape.txt")
                info.size = 4
                tf.addfile(info, io.BytesIO(b"nope"))

            def add_absolute(tf: tarfile.TarFile) -> None:
                add_manifest(tf)
                info = tarfile.TarInfo("/tmp/abs.txt")
                info.size = 4
                tf.addfile(info, io.BytesIO(b"nope"))

            cases = [
                ("symlink.tar.gz", add_symlink, "symlink"),
                ("hardlink.tar.gz", add_hardlink, "hardlink"),
                ("traversal.tar.gz", add_traversal, "unsafe"),
                ("absolute.tar.gz", add_absolute, "unsafe"),
            ]
            for filename, builder, expected_err in cases:
                tar_path = write_tar(filename, builder)
                proc = subprocess.run(
                    [
                        "bash",
                        str(SYNC_SNAPSHOT_SH),
                        str(tar_path),
                        "--compose-dir",
                        str(compose_dir),
                    ],
                    capture_output=True,
                    check=False,
                )
                self.assertNotEqual(proc.returncode, 0, f"{filename} should be rejected")
                stderr = proc.stderr.decode("utf-8", "replace").lower()
                self.assertIn(expected_err, stderr, f"unexpected stderr for {filename}: {stderr}")

    def test_infra_scripts_hardening_heredocs_and_dns_ipv4_validation(self) -> None:
        # Verify bash -n on every deploy script and embedded heredoc.
        all_scripts = sorted((REPO_ROOT / "deploy" / "vpro-web").glob("*.sh")) + sorted(
            (REPO_ROOT / "deploy" / "vpro-web" / "infra").glob("*.sh")
        )
        self.assertGreaterEqual(len(all_scripts), 9)
        for script in all_scripts:
            proc = subprocess.run(["bash", "-n", str(script)], capture_output=True, check=False)
            self.assertEqual(proc.returncode, 0, f"{script.name}: {proc.stderr.decode('utf-8', 'replace')}")

        boot_raw = BOOTSTRAP_DROPLET_SH.read_text(encoding="utf-8")
        self.assertIn("sync-auth-env.sh", boot_raw)
        self.assertIn("trap cleanup_tmp_env EXIT", boot_raw)
        self.assertNotIn("${SUDO} ", boot_raw)
        for tag, body in extract_quoted_heredocs(boot_raw, "REMOTE_"):
            proc = subprocess.run(["bash", "-n"], input=body.encode("utf-8"), capture_output=True, check=False)
            self.assertEqual(proc.returncode, 0, f"bootstrap-droplet.sh {tag}: {proc.stderr.decode('utf-8', 'replace')}")

        seed_raw = SEED_SNAPSHOT_SH.read_text(encoding="utf-8")
        self.assertNotIn("vpro-seed-XXXXXX.tar.gz", seed_raw)
        self.assertNotIn(".current.seed.$$", seed_raw)
        self.assertIn("REMOTE_TMP_DIR=", seed_raw)
        for tag, body in extract_quoted_heredocs(seed_raw, "REMOTE_"):
            proc = subprocess.run(["bash", "-n"], input=body.encode("utf-8"), capture_output=True, check=False)
            self.assertEqual(proc.returncode, 0, f"seed-initial-snapshot.sh {tag}: {proc.stderr.decode('utf-8', 'replace')}")

        dns_raw = CONFIGURE_DNS_SH.read_text(encoding="utf-8")
        self.assertNotIn("2>/dev/null", dns_raw)

        # Validate configure-dns.sh rejects out-of-range IPv4 octets using stub cf/jq on PATH.
        with tempfile.TemporaryDirectory() as tmp:
            stub_bin = Path(tmp) / "bin"
            stub_bin.mkdir()
            for cmd in ("cf", "jq"):
                stub = stub_bin / cmd
                stub.write_text("#!/usr/bin/env bash\nexit 0\n", encoding="utf-8")
                os.chmod(stub, 0o755)
            env = {**os.environ, "PATH": f"{stub_bin}:{os.environ.get('PATH', '')}"}
            for bad_ip in ("256.0.0.1", "999.999.999.999", "01.2.3.4", "1.2.3"):
                proc = subprocess.run(
                    ["bash", str(CONFIGURE_DNS_SH), "--ip", bad_ip],
                    env=env,
                    capture_output=True,
                    check=False,
                )
                self.assertNotEqual(proc.returncode, 0, f"expected invalid IPv4 rejection for {bad_ip}")
                self.assertIn("invalid IPv4 address", proc.stderr.decode("utf-8", "replace"))


if __name__ == "__main__":
    unittest.main()
