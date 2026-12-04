import base64
import os
from pathlib import Path
import stat
import subprocess
import tempfile
import unittest

try:
    import yaml
except ImportError:  # pragma: no cover
    yaml = None

REPO_ROOT = Path(__file__).resolve().parents[2]
SYNC_AUTH_ENV_SH = REPO_ROOT / "deploy" / "vpro-web" / "sync-auth-env.sh"
CONFIGURE_GH_ENV_SH = REPO_ROOT / "deploy" / "vpro-web" / "infra" / "configure-github-env.sh"
WEB_DEPLOY_YML = REPO_ROOT / ".github" / "workflows" / "web-deploy.yml"
DOCKERFILE = REPO_ROOT / "deploy" / "vpro-web" / "Dockerfile"
DOCKER_COMPOSE_YML = REPO_ROOT / "deploy" / "vpro-web" / "docker-compose.yml"
CADDYFILE = REPO_ROOT / "deploy" / "vpro-web" / "Caddyfile"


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
        self.assertNotIn("VPRO_AUTH_MAILER_MODE", raw)
        self.assertNotIn("VPRO_AUTH_MAIL_FROM", raw)
        self.assertNotIn("cp -p .env .env.prev", raw)
        self.assertEqual(raw.count("install -m 600 .env .env.prev"), 2)
        self.assertEqual(raw.count("cp -f Caddyfile Caddyfile.prev"), 2)
        self.assertEqual(raw.count("mv -f Caddyfile.prev Caddyfile"), 4)
        self.assertEqual(raw.count("rm -f .env.prev Caddyfile.prev"), 2)
        self.assertEqual(
            raw.count(
                "if docker compose pull vpro-web && docker compose up -d --remove-orphans "
                "&& docker compose up -d --force-recreate --no-deps caddy && verify_ready; then"
            ),
            2,
        )
        # 2 deploy paths + 4 rollback branches (2 per env) must force-recreate caddy so scp'd Caddyfile inodes reload.
        self.assertEqual(raw.count("docker compose up -d --force-recreate --no-deps caddy"), 6)
        self.assertEqual(raw.count('if [ "${cloud_status}" = "401" ]; then'), 2)
        self.assertEqual(raw.count("${HEALTHCHECK_ORIGIN}/api/cloud/v1/status"), 2)

        if yaml is not None:
            parsed = yaml.safe_load(raw)
            jobs = parsed["jobs"]
            dev_step = jobs["deploy-dev"]["steps"][-1]
            prod_step = jobs["deploy-prod"]["steps"][-1]
            dev_env = dev_step["env"]
            prod_env = prod_step["env"]

            # Syntax-check both deploy shell scripts (including REMOTE_SH heredocs) with bash -n.
            for job_name, step in (("deploy-dev", dev_step), ("deploy-prod", prod_step)):
                script_text = step["run"]
                proc_bash = subprocess.run(
                    ["bash", "-n"],
                    input=script_text.encode("utf-8"),
                    capture_output=True,
                    check=False,
                )
                self.assertEqual(
                    proc_bash.returncode,
                    0,
                    f"{job_name} run script syntax error: {proc_bash.stderr.decode('utf-8', 'replace')}",
                )
                self.assertIn("<<'REMOTE_SH'", script_text)
                remote_body = script_text.split("<<'REMOTE_SH'\n", 1)[1].rsplit("\nREMOTE_SH", 1)[0]
                proc_remote = subprocess.run(
                    ["bash", "-n"],
                    input=remote_body.encode("utf-8"),
                    capture_output=True,
                    check=False,
                )
                self.assertEqual(
                    proc_remote.returncode,
                    0,
                    f"{job_name} REMOTE_SH syntax error: {proc_remote.stderr.decode('utf-8', 'replace')}",
                )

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

        self.assertEqual(
            raw.count("docker compose exec -T vpro-sync curl -fsS --max-time 10 http://127.0.0.1:8081/readyz"),
            2,
        )

        proc_syntax = subprocess.run(["bash", "-n", str(CONFIGURE_GH_ENV_SH)], capture_output=True, check=False)
        self.assertEqual(proc_syntax.returncode, 0, proc_syntax.stderr.decode("utf-8", "replace"))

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
            self.assertIn("VPRO_CLOUD_PG_CUSTODIAN_DSN", sync_env)
            self.assertIn("VPRO_AUTH_RO_PG_DSN", sync_env)
            self.assertIn("VPRO_AUTH_PUBLIC_KEY_URL", sync_env)
            self.assertIn("vpro-sync", services["caddy"]["depends_on"])
            # /tmp/vpro-sync must be disk-backed (named volume) rather than RAM tmpfs inside mem_limit=512m.
            self.assertIn("vpro_sync_tmp:/tmp/vpro-sync", sync_svc.get("volumes", []))
            self.assertIn("vpro_sync_tmp", compose.get("volumes", {}))
            for tfs in sync_svc.get("tmpfs", []):
                self.assertNotIn("/tmp/vpro-sync", str(tfs))

    def test_web_deploy_cloud_sync_configured_and_origin_helpers(self) -> None:
        raw = WEB_DEPLOY_YML.read_text(encoding="utf-8")
        # Extract the exact cloud_sync_configured() definition and HEALTHCHECK_ORIGIN sed snippet from web-deploy.yml.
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


if __name__ == "__main__":
    unittest.main()
