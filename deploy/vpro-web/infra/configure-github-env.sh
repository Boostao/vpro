#!/usr/bin/env bash
set -euo pipefail

# Idempotently create/ensure the target GitHub Environment (dev or prod) and
# configure deployment secrets plus optional VPRO_AUTH_* secrets/variables for
# .github/workflows/web-deploy.yml.

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
VPRO_INFRA_SCRIPT_NAME="configure-github-env.sh"
# shellcheck source=env.defaults.sh
source "${SCRIPT_DIR}/env.defaults.sh"

ENV_ARG="devl"
HOST=""
SSH_KEY_FILE=""
OVERRIDE_REPO=""
OVERRIDE_USER=""
OVERRIDE_DEPLOY_DIR=""
OVERRIDE_DOMAIN=""
AUTH_ONLY=0
FROM_AUTH_ENV=0

# Optional VPRO_AUTH_* and VPRO_CLOUD_* secret files (never accepted as plain CLI argv values)
AUTH_PG_DSN_FILE=""
AUTH_RO_PG_DSN_FILE=""
AUTH_SIGNING_KEY_FILE=""
AUTH_PUBLIC_KEY_FILE=""
GENERATE_AUTH_SIGNING_KEY=0
AUTH_RESEND_API_KEY_FILE=""
AUTH_SMTP_PASS_FILE=""
CLOUD_PG_CONTRIB_DSN_FILE=""
CLOUD_PG_CUSTODIAN_DSN_FILE=""

# Optional VPRO_AUTH_* and VPRO_CLOUD_* GitHub Environment variables
AUTH_BOOTSTRAP_ADMINS=""
AUTH_MAILER=""
AUTH_ALLOW_LOG_MAILER=""
AUTH_FROM_EMAIL=""
AUTH_SMTP_HOST=""
AUTH_SMTP_PORT=""
AUTH_SMTP_USER=""
AUTH_ALLOW_INSECURE_PG_TLS=""
AUTH_PUBLIC_KEY_URL=""
CLOUD_ALLOW_INSECURE_PG_TLS=""

usage() {
  cat <<'EOF'
Usage:
  configure-github-env.sh --host <ip> --ssh-key-file <private-key-path> [options]
  configure-github-env.sh --auth-only [--env <devl|prod>] [auth-options]

Idempotently ensures the GitHub Environment (dev or prod) exists and sets the
6 deployment secrets required by .github/workflows/web-deploy.yml:
  DO_HOST, DO_USER, DO_SSH_KEY, DO_SSH_KNOWN_HOSTS, DO_DEPLOY_DIR, VPRO_HEALTHCHECK_URL

Optionally configures Central Account Auth (/api/auth/*) and Cloud BECMaster
Sync (/api/cloud/v1/*) secrets & variables synced atomically into
${DO_DEPLOY_DIR}/.env by web-deploy.yml:
  Secrets:   VPRO_AUTH_PG_DSN, VPRO_AUTH_RO_PG_DSN, VPRO_AUTH_SIGNING_KEY,
             VPRO_AUTH_PUBLIC_KEY, VPRO_AUTH_RESEND_API_KEY, VPRO_AUTH_SMTP_PASS,
             VPRO_CLOUD_PG_CONTRIB_DSN, VPRO_CLOUD_PG_CUSTODIAN_DSN
  Variables: VPRO_AUTH_BOOTSTRAP_ADMINS, VPRO_AUTH_MAILER, VPRO_AUTH_ALLOW_LOG_MAILER,
             VPRO_AUTH_FROM_EMAIL, VPRO_AUTH_SMTP_HOST, VPRO_AUTH_SMTP_PORT,
             VPRO_AUTH_SMTP_USER, VPRO_AUTH_PUBLIC_KEY_URL,
             VPRO_AUTH_ALLOW_INSECURE_PG_TLS (dev only),
             VPRO_CLOUD_ALLOW_INSECURE_PG_TLS (dev only)

Options:
  --env <devl|prod>                     Target environment (default: devl; maps to GH env dev|prod)
  --host <ip>                           Droplet public IPv4 or hostname (required unless --auth-only)
  --ssh-key-file <path>                 Deploy user Ed25519 private key path (required unless --auth-only)
  --repo <owner/repo>                   GitHub repository (default: Boostao/vpro)
  --user <deploy-user>                  Droplet SSH deploy user (default: deploy)
  --deploy-dir <dir>                    Remote deploy directory (default: /srv/vpro/deploy)
  --domain <fqdn>                       Override VPRO_DOMAIN for VPRO_HEALTHCHECK_URL
  --auth-only                           Configure only VPRO_AUTH_*/VPRO_CLOUD_* secrets/vars (skip DO SSH secrets)
  --from-auth-env                       Also read any non-empty VPRO_AUTH_*/VPRO_CLOUD_* variables from process env
  --auth-pg-dsn-file <path>             Read VPRO_AUTH_PG_DSN secret from file
  --auth-signing-key-file <path>        Read VPRO_AUTH_SIGNING_KEY secret from file
  --generate-auth-signing-key           Generate fresh 32-byte base64 Ed25519 seed for VPRO_AUTH_SIGNING_KEY
  --auth-resend-api-key-file <path>     Read VPRO_AUTH_RESEND_API_KEY secret from file
  --auth-smtp-pass-file <path>          Read VPRO_AUTH_SMTP_PASS secret from file
  --auth-bootstrap-admins <csv>         Set VPRO_AUTH_BOOTSTRAP_ADMINS variable
  --auth-mailer <auto|resend|smtp|log>  Set VPRO_AUTH_MAILER variable
  --auth-allow-log-mailer <true|false>  Set VPRO_AUTH_ALLOW_LOG_MAILER variable
  --auth-from-email <addr>              Set VPRO_AUTH_FROM_EMAIL variable
  --auth-smtp-host <host>               Set VPRO_AUTH_SMTP_HOST variable
  --auth-smtp-port <port>               Set VPRO_AUTH_SMTP_PORT variable
  --auth-smtp-user <user>               Set VPRO_AUTH_SMTP_USER variable
  --auth-allow-insecure-pg-tls <bool>   Set VPRO_AUTH_ALLOW_INSECURE_PG_TLS variable (dev only)
  --auth-ro-pg-dsn-file <path>          Read VPRO_AUTH_RO_PG_DSN secret from file (for vpro-sync)
  --auth-public-key-file <path>         Read VPRO_AUTH_PUBLIC_KEY secret from file (optional static pubkey)
  --auth-public-key-url <url>           Set VPRO_AUTH_PUBLIC_KEY_URL variable (default in-cluster vpro-web URL)
  --cloud-pg-contrib-dsn-file <path>    Read VPRO_CLOUD_PG_CONTRIB_DSN secret from file (for vpro-sync)
  --cloud-pg-custodian-dsn-file <path>  Read VPRO_CLOUD_PG_CUSTODIAN_DSN secret from file (for vpro-sync)
  --cloud-allow-insecure-pg-tls <bool>  Set VPRO_CLOUD_ALLOW_INSECURE_PG_TLS variable (dev only)
  -h, --help                            Show this help message
EOF
}

while [ $# -gt 0 ]; do
  case "$1" in
    --env)
      [ $# -ge 2 ] || vpro_infra_die "--env requires a value"
      ENV_ARG="$2"
      shift 2
      ;;
    --host)
      [ $# -ge 2 ] || vpro_infra_die "--host requires a value"
      HOST="$2"
      shift 2
      ;;
    --ssh-key-file)
      [ $# -ge 2 ] || vpro_infra_die "--ssh-key-file requires a path"
      SSH_KEY_FILE="$2"
      shift 2
      ;;
    --repo)
      [ $# -ge 2 ] || vpro_infra_die "--repo requires owner/repo"
      OVERRIDE_REPO="$2"
      shift 2
      ;;
    --user)
      [ $# -ge 2 ] || vpro_infra_die "--user requires a value"
      OVERRIDE_USER="$2"
      shift 2
      ;;
    --deploy-dir)
      [ $# -ge 2 ] || vpro_infra_die "--deploy-dir requires a value"
      OVERRIDE_DEPLOY_DIR="$2"
      shift 2
      ;;
    --domain)
      [ $# -ge 2 ] || vpro_infra_die "--domain requires a value"
      OVERRIDE_DOMAIN="$2"
      shift 2
      ;;
    --auth-only)
      AUTH_ONLY=1
      shift
      ;;
    --from-auth-env)
      FROM_AUTH_ENV=1
      shift
      ;;
    --auth-pg-dsn-file)
      [ $# -ge 2 ] || vpro_infra_die "--auth-pg-dsn-file requires a path"
      AUTH_PG_DSN_FILE="$2"
      shift 2
      ;;
    --auth-signing-key-file)
      [ $# -ge 2 ] || vpro_infra_die "--auth-signing-key-file requires a path"
      AUTH_SIGNING_KEY_FILE="$2"
      shift 2
      ;;
    --generate-auth-signing-key)
      GENERATE_AUTH_SIGNING_KEY=1
      shift
      ;;
    --auth-resend-api-key-file)
      [ $# -ge 2 ] || vpro_infra_die "--auth-resend-api-key-file requires a path"
      AUTH_RESEND_API_KEY_FILE="$2"
      shift 2
      ;;
    --auth-smtp-pass-file)
      [ $# -ge 2 ] || vpro_infra_die "--auth-smtp-pass-file requires a path"
      AUTH_SMTP_PASS_FILE="$2"
      shift 2
      ;;
    --auth-bootstrap-admins)
      [ $# -ge 2 ] || vpro_infra_die "--auth-bootstrap-admins requires a value"
      AUTH_BOOTSTRAP_ADMINS="$2"
      shift 2
      ;;
    --auth-mailer)
      [ $# -ge 2 ] || vpro_infra_die "--auth-mailer requires a value"
      AUTH_MAILER="$2"
      shift 2
      ;;
    --auth-allow-log-mailer)
      [ $# -ge 2 ] || vpro_infra_die "--auth-allow-log-mailer requires a value"
      AUTH_ALLOW_LOG_MAILER="$2"
      shift 2
      ;;
    --auth-from-email)
      [ $# -ge 2 ] || vpro_infra_die "--auth-from-email requires a value"
      AUTH_FROM_EMAIL="$2"
      shift 2
      ;;
    --auth-smtp-host)
      [ $# -ge 2 ] || vpro_infra_die "--auth-smtp-host requires a value"
      AUTH_SMTP_HOST="$2"
      shift 2
      ;;
    --auth-smtp-port)
      [ $# -ge 2 ] || vpro_infra_die "--auth-smtp-port requires a value"
      AUTH_SMTP_PORT="$2"
      shift 2
      ;;
    --auth-smtp-user)
      [ $# -ge 2 ] || vpro_infra_die "--auth-smtp-user requires a value"
      AUTH_SMTP_USER="$2"
      shift 2
      ;;
    --auth-allow-insecure-pg-tls)
      [ $# -ge 2 ] || vpro_infra_die "--auth-allow-insecure-pg-tls requires a value"
      AUTH_ALLOW_INSECURE_PG_TLS="$2"
      shift 2
      ;;
    --auth-ro-pg-dsn-file)
      [ $# -ge 2 ] || vpro_infra_die "--auth-ro-pg-dsn-file requires a path"
      AUTH_RO_PG_DSN_FILE="$2"
      shift 2
      ;;
    --auth-public-key-file)
      [ $# -ge 2 ] || vpro_infra_die "--auth-public-key-file requires a path"
      AUTH_PUBLIC_KEY_FILE="$2"
      shift 2
      ;;
    --auth-public-key-url)
      [ $# -ge 2 ] || vpro_infra_die "--auth-public-key-url requires a value"
      AUTH_PUBLIC_KEY_URL="$2"
      shift 2
      ;;
    --cloud-pg-contrib-dsn-file)
      [ $# -ge 2 ] || vpro_infra_die "--cloud-pg-contrib-dsn-file requires a path"
      CLOUD_PG_CONTRIB_DSN_FILE="$2"
      shift 2
      ;;
    --cloud-pg-custodian-dsn-file)
      [ $# -ge 2 ] || vpro_infra_die "--cloud-pg-custodian-dsn-file requires a path"
      CLOUD_PG_CUSTODIAN_DSN_FILE="$2"
      shift 2
      ;;
    --cloud-allow-insecure-pg-tls)
      [ $# -ge 2 ] || vpro_infra_die "--cloud-allow-insecure-pg-tls requires a value"
      CLOUD_ALLOW_INSECURE_PG_TLS="$2"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      vpro_infra_die "unknown option: $1"
      ;;
  esac
done

vpro_infra_require_cmd gh

resolve_vpro_env_defaults "${ENV_ARG}"
[ -n "${OVERRIDE_REPO}" ] && GH_REPO="${OVERRIDE_REPO}"
[ -n "${OVERRIDE_USER}" ] && VPRO_DEPLOY_USER="${OVERRIDE_USER}"
[ -n "${OVERRIDE_DEPLOY_DIR}" ] && VPRO_DEPLOY_DIR="${OVERRIDE_DEPLOY_DIR}"
[ -n "${OVERRIDE_DOMAIN}" ] && VPRO_DOMAIN="${OVERRIDE_DOMAIN}"

if [ -n "${AUTH_SIGNING_KEY_FILE}" ] && [ "${GENERATE_AUTH_SIGNING_KEY}" -eq 1 ]; then
  vpro_infra_die "cannot combine --auth-signing-key-file and --generate-auth-signing-key"
fi
if [ "${GENERATE_AUTH_SIGNING_KEY}" -eq 1 ]; then
  vpro_infra_require_cmd openssl
fi

if [ "${FROM_AUTH_ENV}" -eq 1 ]; then
  [ -n "${AUTH_BOOTSTRAP_ADMINS}" ] || AUTH_BOOTSTRAP_ADMINS="${VPRO_AUTH_BOOTSTRAP_ADMINS:-}"
  [ -n "${AUTH_MAILER}" ] || AUTH_MAILER="${VPRO_AUTH_MAILER:-}"
  [ -n "${AUTH_ALLOW_LOG_MAILER}" ] || AUTH_ALLOW_LOG_MAILER="${VPRO_AUTH_ALLOW_LOG_MAILER:-}"
  [ -n "${AUTH_FROM_EMAIL}" ] || AUTH_FROM_EMAIL="${VPRO_AUTH_FROM_EMAIL:-}"
  [ -n "${AUTH_SMTP_HOST}" ] || AUTH_SMTP_HOST="${VPRO_AUTH_SMTP_HOST:-}"
  [ -n "${AUTH_SMTP_PORT}" ] || AUTH_SMTP_PORT="${VPRO_AUTH_SMTP_PORT:-}"
  [ -n "${AUTH_SMTP_USER}" ] || AUTH_SMTP_USER="${VPRO_AUTH_SMTP_USER:-}"
  [ -n "${AUTH_ALLOW_INSECURE_PG_TLS}" ] || AUTH_ALLOW_INSECURE_PG_TLS="${VPRO_AUTH_ALLOW_INSECURE_PG_TLS:-}"
  [ -n "${AUTH_PUBLIC_KEY_URL}" ] || AUTH_PUBLIC_KEY_URL="${VPRO_AUTH_PUBLIC_KEY_URL:-}"
  [ -n "${CLOUD_ALLOW_INSECURE_PG_TLS}" ] || CLOUD_ALLOW_INSECURE_PG_TLS="${VPRO_CLOUD_ALLOW_INSECURE_PG_TLS:-}"
fi

if [ "${GH_ENV}" = "prod" ] && [ -n "${AUTH_ALLOW_INSECURE_PG_TLS}" ]; then
  case "$(printf '%s' "${AUTH_ALLOW_INSECURE_PG_TLS}" | tr '[:upper:]' '[:lower:]')" in
    false|0|no) ;;
    *) vpro_infra_die "VPRO_AUTH_ALLOW_INSECURE_PG_TLS cannot be enabled on prod" ;;
  esac
fi

if [ "${GH_ENV}" = "prod" ] && [ -n "${CLOUD_ALLOW_INSECURE_PG_TLS}" ]; then
  case "$(printf '%s' "${CLOUD_ALLOW_INSECURE_PG_TLS}" | tr '[:upper:]' '[:lower:]')" in
    false|0|no) ;;
    *) vpro_infra_die "VPRO_CLOUD_ALLOW_INSECURE_PG_TLS cannot be enabled on prod" ;;
  esac
fi

if [ -n "${AUTH_MAILER}" ]; then
  case "${AUTH_MAILER}" in
    auto|resend|smtp|log) ;;
    *) vpro_infra_die "--auth-mailer must be auto, resend, smtp, or log (got '${AUTH_MAILER}')" ;;
  esac
fi

read_secret_file() {
  local path="$1" label="$2"
  if [ ! -f "${path}" ] || [ ! -r "${path}" ] || [ ! -s "${path}" ]; then
    vpro_infra_die "${label} file is missing, unreadable, or empty: ${path}"
  fi
  tr -d '\r\n' < "${path}"
}

set_gh_secret_value() {
  local name="$1" val="$2"
  printf '%s' "${val}" | gh secret set "${name}" --repo "${GH_REPO}" --env "${GH_ENV}"
  AUTH_SECRETS_SET+=("${name}")
}

set_gh_var_value() {
  local name="$1" val="$2"
  gh variable set "${name}" --repo "${GH_REPO}" --env "${GH_ENV}" --body "${val}"
  AUTH_VARS_SET+=("${name}")
}

if [ "${AUTH_ONLY}" -eq 0 ]; then
  vpro_infra_require_cmd ssh-keyscan
  [ -n "${HOST}" ] || vpro_infra_die "--host is required (or pass --auth-only)"
  [ -n "${SSH_KEY_FILE}" ] || vpro_infra_die "--ssh-key-file is required (or pass --auth-only)"
  if [ ! -f "${SSH_KEY_FILE}" ] || [ ! -r "${SSH_KEY_FILE}" ] || [ ! -s "${SSH_KEY_FILE}" ]; then
    vpro_infra_die "SSH private key file is missing, unreadable, or empty: ${SSH_KEY_FILE}"
  fi
fi

vpro_infra_log "Ensuring GitHub Environment '${GH_ENV}' exists on '${GH_REPO}'..."
gh api --method PUT "repos/${GH_REPO}/environments/${GH_ENV}" >/dev/null

if [ "${AUTH_ONLY}" -eq 0 ]; then
  vpro_infra_log "Scanning ED25519 SSH host key for '${HOST}'..."
  KNOWN_HOSTS="$(ssh-keyscan -t ed25519 -T 10 "${HOST}" 2>/dev/null | grep -E ' ssh-ed25519 ' || true)"
  [ -n "${KNOWN_HOSTS}" ] || vpro_infra_die "ssh-keyscan returned no ED25519 host key for '${HOST}'"

  HEALTHCHECK_URL="https://${VPRO_DOMAIN}/readyz"

  vpro_infra_log "Setting 6 deployment secrets on GitHub Environment '${GH_ENV}' (${GH_REPO})..."
  printf '%s' "${HOST}" | gh secret set DO_HOST --repo "${GH_REPO}" --env "${GH_ENV}"
  printf '%s' "${VPRO_DEPLOY_USER}" | gh secret set DO_USER --repo "${GH_REPO}" --env "${GH_ENV}"
  gh secret set DO_SSH_KEY --repo "${GH_REPO}" --env "${GH_ENV}" < "${SSH_KEY_FILE}"
  printf '%s\n' "${KNOWN_HOSTS}" | gh secret set DO_SSH_KNOWN_HOSTS --repo "${GH_REPO}" --env "${GH_ENV}"
  printf '%s' "${VPRO_DEPLOY_DIR}" | gh secret set DO_DEPLOY_DIR --repo "${GH_REPO}" --env "${GH_ENV}"
  printf '%s' "${HEALTHCHECK_URL}" | gh secret set VPRO_HEALTHCHECK_URL --repo "${GH_REPO}" --env "${GH_ENV}"
fi

AUTH_SECRETS_SET=()
AUTH_VARS_SET=()

# Optional VPRO_AUTH_* secrets (never echoed to stdout/stderr)
if [ -n "${AUTH_PG_DSN_FILE}" ]; then
  set_gh_secret_value VPRO_AUTH_PG_DSN "$(read_secret_file "${AUTH_PG_DSN_FILE}" "VPRO_AUTH_PG_DSN")"
elif [ "${FROM_AUTH_ENV}" -eq 1 ] && [ -n "${VPRO_AUTH_PG_DSN:-}" ]; then
  set_gh_secret_value VPRO_AUTH_PG_DSN "${VPRO_AUTH_PG_DSN}"
fi

if [ "${GENERATE_AUTH_SIGNING_KEY}" -eq 1 ]; then
  set_gh_secret_value VPRO_AUTH_SIGNING_KEY "$(openssl rand -base64 32 | tr -d '\r\n')"
elif [ -n "${AUTH_SIGNING_KEY_FILE}" ]; then
  set_gh_secret_value VPRO_AUTH_SIGNING_KEY "$(read_secret_file "${AUTH_SIGNING_KEY_FILE}" "VPRO_AUTH_SIGNING_KEY")"
elif [ "${FROM_AUTH_ENV}" -eq 1 ] && [ -n "${VPRO_AUTH_SIGNING_KEY:-}" ]; then
  set_gh_secret_value VPRO_AUTH_SIGNING_KEY "${VPRO_AUTH_SIGNING_KEY}"
fi

if [ -n "${AUTH_RESEND_API_KEY_FILE}" ]; then
  set_gh_secret_value VPRO_AUTH_RESEND_API_KEY "$(read_secret_file "${AUTH_RESEND_API_KEY_FILE}" "VPRO_AUTH_RESEND_API_KEY")"
elif [ "${FROM_AUTH_ENV}" -eq 1 ] && [ -n "${VPRO_AUTH_RESEND_API_KEY:-}" ]; then
  set_gh_secret_value VPRO_AUTH_RESEND_API_KEY "${VPRO_AUTH_RESEND_API_KEY}"
fi

if [ -n "${AUTH_SMTP_PASS_FILE}" ]; then
  set_gh_secret_value VPRO_AUTH_SMTP_PASS "$(read_secret_file "${AUTH_SMTP_PASS_FILE}" "VPRO_AUTH_SMTP_PASS")"
elif [ "${FROM_AUTH_ENV}" -eq 1 ] && [ -n "${VPRO_AUTH_SMTP_PASS:-}" ]; then
  set_gh_secret_value VPRO_AUTH_SMTP_PASS "${VPRO_AUTH_SMTP_PASS}"
fi

if [ -n "${AUTH_RO_PG_DSN_FILE}" ]; then
  set_gh_secret_value VPRO_AUTH_RO_PG_DSN "$(read_secret_file "${AUTH_RO_PG_DSN_FILE}" "VPRO_AUTH_RO_PG_DSN")"
elif [ "${FROM_AUTH_ENV}" -eq 1 ] && [ -n "${VPRO_AUTH_RO_PG_DSN:-}" ]; then
  set_gh_secret_value VPRO_AUTH_RO_PG_DSN "${VPRO_AUTH_RO_PG_DSN}"
fi

if [ -n "${AUTH_PUBLIC_KEY_FILE}" ]; then
  set_gh_secret_value VPRO_AUTH_PUBLIC_KEY "$(read_secret_file "${AUTH_PUBLIC_KEY_FILE}" "VPRO_AUTH_PUBLIC_KEY")"
elif [ "${FROM_AUTH_ENV}" -eq 1 ] && [ -n "${VPRO_AUTH_PUBLIC_KEY:-}" ]; then
  set_gh_secret_value VPRO_AUTH_PUBLIC_KEY "${VPRO_AUTH_PUBLIC_KEY}"
fi

if [ -n "${CLOUD_PG_CONTRIB_DSN_FILE}" ]; then
  set_gh_secret_value VPRO_CLOUD_PG_CONTRIB_DSN "$(read_secret_file "${CLOUD_PG_CONTRIB_DSN_FILE}" "VPRO_CLOUD_PG_CONTRIB_DSN")"
elif [ "${FROM_AUTH_ENV}" -eq 1 ] && [ -n "${VPRO_CLOUD_PG_CONTRIB_DSN:-}" ]; then
  set_gh_secret_value VPRO_CLOUD_PG_CONTRIB_DSN "${VPRO_CLOUD_PG_CONTRIB_DSN}"
fi

if [ -n "${CLOUD_PG_CUSTODIAN_DSN_FILE}" ]; then
  set_gh_secret_value VPRO_CLOUD_PG_CUSTODIAN_DSN "$(read_secret_file "${CLOUD_PG_CUSTODIAN_DSN_FILE}" "VPRO_CLOUD_PG_CUSTODIAN_DSN")"
elif [ "${FROM_AUTH_ENV}" -eq 1 ] && [ -n "${VPRO_CLOUD_PG_CUSTODIAN_DSN:-}" ]; then
  set_gh_secret_value VPRO_CLOUD_PG_CUSTODIAN_DSN "${VPRO_CLOUD_PG_CUSTODIAN_DSN}"
fi

# Optional VPRO_AUTH_* and VPRO_CLOUD_* non-secret GitHub Environment variables
[ -n "${AUTH_BOOTSTRAP_ADMINS}" ] && set_gh_var_value VPRO_AUTH_BOOTSTRAP_ADMINS "${AUTH_BOOTSTRAP_ADMINS}"
[ -n "${AUTH_MAILER}" ] && set_gh_var_value VPRO_AUTH_MAILER "${AUTH_MAILER}"
[ -n "${AUTH_ALLOW_LOG_MAILER}" ] && set_gh_var_value VPRO_AUTH_ALLOW_LOG_MAILER "${AUTH_ALLOW_LOG_MAILER}"
[ -n "${AUTH_FROM_EMAIL}" ] && set_gh_var_value VPRO_AUTH_FROM_EMAIL "${AUTH_FROM_EMAIL}"
[ -n "${AUTH_SMTP_HOST}" ] && set_gh_var_value VPRO_AUTH_SMTP_HOST "${AUTH_SMTP_HOST}"
[ -n "${AUTH_SMTP_PORT}" ] && set_gh_var_value VPRO_AUTH_SMTP_PORT "${AUTH_SMTP_PORT}"
[ -n "${AUTH_SMTP_USER}" ] && set_gh_var_value VPRO_AUTH_SMTP_USER "${AUTH_SMTP_USER}"
[ -n "${AUTH_ALLOW_INSECURE_PG_TLS}" ] && set_gh_var_value VPRO_AUTH_ALLOW_INSECURE_PG_TLS "${AUTH_ALLOW_INSECURE_PG_TLS}"
[ -n "${AUTH_PUBLIC_KEY_URL}" ] && set_gh_var_value VPRO_AUTH_PUBLIC_KEY_URL "${AUTH_PUBLIC_KEY_URL}"
[ -n "${CLOUD_ALLOW_INSECURE_PG_TLS}" ] && set_gh_var_value VPRO_CLOUD_ALLOW_INSECURE_PG_TLS "${CLOUD_ALLOW_INSECURE_PG_TLS}"

if [ "${AUTH_ONLY}" -eq 1 ]; then
  vpro_infra_log "GitHub Environment '${GH_ENV}' auth config updated (secrets=[${AUTH_SECRETS_SET[*]:-none}], vars=[${AUTH_VARS_SET[*]:-none}])."
else
  vpro_infra_log "GitHub Environment '${GH_ENV}' configured (host=${HOST}, user=${VPRO_DEPLOY_USER}, deploy_dir=${VPRO_DEPLOY_DIR}, healthcheck=${HEALTHCHECK_URL}, auth_secrets=[${AUTH_SECRETS_SET[*]:-none}], auth_vars=[${AUTH_VARS_SET[*]:-none}])."
fi
