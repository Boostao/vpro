#!/usr/bin/env bash
set -euo pipefail

# Shared SSH deployment runner invoked by .github/workflows/web-deploy.yml for
# both dev and prod DigitalOcean Droplets.
#
# Required environment variables:
#   TARGET_ENV     ("dev" or "prod")
#   DO_HOST        Target Droplet IP or hostname
#   DO_USER        Target SSH deploy user
#   DO_SSH_KEY     SSH private key PEM content
#   GHCR_USERNAME  GHCR registry username
#   GHCR_TOKEN     GHCR registry token
#   TARGET_IMAGE   Full container image reference (repo:tag)
#
# Optional environment variables:
#   DO_SSH_KNOWN_HOSTS, DO_DEPLOY_DIR (default: /opt/vpro-web),
#   VPRO_HEALTHCHECK_URL, plus allowlisted VPRO_AUTH_* / VPRO_CLOUD_* keys.

TARGET_ENV="${TARGET_ENV:-}"
TARGET_IMAGE="${TARGET_IMAGE:-}"
case "${TARGET_ENV}" in
  dev|prod) ;;
  *)
    echo "deploy-remote: ERROR: TARGET_ENV must be 'dev' or 'prod' (got '${TARGET_ENV}')" >&2
    exit 1
    ;;
esac

for req_var in DO_HOST DO_USER DO_SSH_KEY GHCR_USERNAME GHCR_TOKEN TARGET_IMAGE; do
  if [ -z "${!req_var:-}" ]; then
    echo "deploy-remote: ERROR: required environment variable ${req_var} is empty" >&2
    exit 1
  fi
done

if [ "${TARGET_ENV}" = "prod" ]; then
  if [ -n "${VPRO_AUTH_ALLOW_INSECURE_PG_TLS:-}" ] || [ -n "${VPRO_CLOUD_ALLOW_INSECURE_PG_TLS:-}" ]; then
    echo "deploy-remote: ERROR: insecure PostgreSQL TLS overrides are forbidden in prod" >&2
    exit 1
  fi
  if [ -n "${VPRO_CLOUD_PG_CONTRIB_DSN:-}" ] && [ -z "${VPRO_AUTH_RO_PG_DSN:-}" ]; then
    echo "::warning::VPRO_AUTH_RO_PG_DSN is unset in prod; vpro-sync will fall back to read-write VPRO_AUTH_PG_DSN. Configure a distinct read-only PostgreSQL role for least privilege."
  fi
fi

DEPLOY_DIR="${DO_DEPLOY_DIR:-/opt/vpro-web}"
case "${DEPLOY_DIR}" in
  *$'\n'*|*$'\r'*)
    echo "deploy-remote: ERROR: DO_DEPLOY_DIR must not contain CR/LF characters" >&2
    exit 1
    ;;
esac
case "${GHCR_USERNAME}" in
  *$'\n'*|*$'\r'*)
    echo "deploy-remote: ERROR: GHCR_USERNAME must not contain CR/LF characters" >&2
    exit 1
    ;;
esac

SSH_DIR="$(mktemp -d)"
cleanup() {
  rm -rf "${SSH_DIR}"
}
trap cleanup EXIT
chmod 700 "${SSH_DIR}"

printf '%s\n' "${DO_SSH_KEY}" > "${SSH_DIR}/id_deploy"
chmod 600 "${SSH_DIR}/id_deploy"

SSH_OPTS=(-i "${SSH_DIR}/id_deploy" -o BatchMode=yes -o ConnectTimeout=15)
if [ -n "${DO_SSH_KNOWN_HOSTS:-}" ]; then
  printf '%s\n' "${DO_SSH_KNOWN_HOSTS}" > "${SSH_DIR}/known_hosts"
  chmod 600 "${SSH_DIR}/known_hosts"
  SSH_OPTS+=(-o StrictHostKeyChecking=yes -o "UserKnownHostsFile=${SSH_DIR}/known_hosts")
else
  SSH_OPTS+=(-o StrictHostKeyChecking=accept-new -o "UserKnownHostsFile=${SSH_DIR}/known_hosts")
fi

AUTH_KEYS=(
  VPRO_AUTH_PG_DSN
  VPRO_AUTH_RO_PG_DSN
  VPRO_AUTH_SIGNING_KEY
  VPRO_AUTH_PUBLIC_KEY
  VPRO_AUTH_PUBLIC_KEY_URL
  VPRO_AUTH_BOOTSTRAP_ADMINS
  VPRO_AUTH_MAILER
  VPRO_AUTH_ALLOW_LOG_MAILER
  VPRO_AUTH_FROM_EMAIL
  VPRO_AUTH_RESEND_API_KEY
  VPRO_AUTH_SMTP_HOST
  VPRO_AUTH_SMTP_PORT
  VPRO_AUTH_SMTP_USER
  VPRO_AUTH_SMTP_PASS
  VPRO_CLOUD_PG_CONTRIB_DSN
  VPRO_CLOUD_PG_CUSTODIAN_DSN
)
if [ "${TARGET_ENV}" = "dev" ]; then
  AUTH_KEYS+=(
    VPRO_AUTH_ALLOW_INSECURE_PG_TLS
    VPRO_CLOUD_ALLOW_INSECURE_PG_TLS
  )
fi

AUTH_UPDATES_FILE="${SSH_DIR}/auth_env_updates"
: > "${AUTH_UPDATES_FILE}"
chmod 600 "${AUTH_UPDATES_FILE}"
for auth_key in "${AUTH_KEYS[@]}"; do
  if [ -n "${!auth_key+x}" ] && [ -n "${!auth_key}" ]; then
    printf '%s\t%s\n' "${auth_key}" "$(printf '%s' "${!auth_key}" | base64 -w 0)" >> "${AUTH_UPDATES_FILE}"
  fi
done

REMOTE="${DO_USER}@${DO_HOST}"
Q_DEPLOY_DIR="$(printf '%q' "${DEPLOY_DIR}")"
Q_TARGET_IMAGE="$(printf '%q' "${TARGET_IMAGE}")"
Q_HEALTHCHECK_URL="$(printf '%q' "${VPRO_HEALTHCHECK_URL:-}")"

# shellcheck disable=SC2029
ssh "${SSH_OPTS[@]}" "${REMOTE}" bash -s -- "${Q_DEPLOY_DIR}" <<'REMOTE_PREP'
set -euo pipefail
DEPLOY_DIR="$1"
mkdir -p "${DEPLOY_DIR}"
cd "${DEPLOY_DIR}"
if [ -f Caddyfile ]; then
  cp -f Caddyfile Caddyfile.prev
fi
REMOTE_PREP

scp "${SSH_OPTS[@]}" \
  deploy/vpro-web/docker-compose.yml \
  deploy/vpro-web/Caddyfile \
  deploy/vpro-web/sync-snapshot.sh \
  deploy/vpro-web/sync-auth-env.sh \
  "${REMOTE}:${DEPLOY_DIR}/"

{
  printf '%s\n' "${GHCR_USERNAME}"
  printf '%s\n' "${GHCR_TOKEN}"
} | ssh "${SSH_OPTS[@]}" "${REMOTE}" \
  'set -eu; IFS= read -r ghcr_user; docker login ghcr.io --username "${ghcr_user}" --password-stdin'

# shellcheck disable=SC2029
ssh "${SSH_OPTS[@]}" "${REMOTE}" bash -s -- "${Q_DEPLOY_DIR}" <<'REMOTE_ENV_BACKUP'
set -euo pipefail
DEPLOY_DIR="$1"
cd "${DEPLOY_DIR}"
chmod +x sync-snapshot.sh sync-auth-env.sh
[ -f .env ] || { echo "ERROR: ${DEPLOY_DIR}/.env is missing (copy deploy/vpro-web/env.example first)" >&2; exit 1; }
umask 077
install -m 600 .env .env.prev
REMOTE_ENV_BACKUP

if [ -s "${AUTH_UPDATES_FILE}" ]; then
  if ! {
    printf '%s\n' "${DEPLOY_DIR}"
    cat "${AUTH_UPDATES_FILE}"
  } | ssh "${SSH_OPTS[@]}" "${REMOTE}" \
    'set -eu; IFS= read -r deploy_dir; exec "${deploy_dir}/sync-auth-env.sh" "${deploy_dir}/.env"'; then
    # shellcheck disable=SC2029
    ssh "${SSH_OPTS[@]}" "${REMOTE}" bash -s -- "${Q_DEPLOY_DIR}" <<'REMOTE_AUTH_ROLLBACK' || true
set -euo pipefail
DEPLOY_DIR="$1"
cd "${DEPLOY_DIR}"
if [ -f Caddyfile.prev ]; then
  mv -f Caddyfile.prev Caddyfile
fi
rm -f .env.prev
REMOTE_AUTH_ROLLBACK
    exit 1
  fi
fi

# shellcheck disable=SC2029
ssh "${SSH_OPTS[@]}" "${REMOTE}" \
  bash -s -- "${Q_DEPLOY_DIR}" "${Q_TARGET_IMAGE}" "${Q_HEALTHCHECK_URL}" <<'REMOTE_SH'
set -euo pipefail
DEPLOY_DIR="$1"
TARGET_IMAGE="$2"
HEALTHCHECK_URL="$3"
HEALTHCHECK_ORIGIN=""
if [ -n "${HEALTHCHECK_URL}" ]; then
  HEALTHCHECK_ORIGIN="$(printf '%s' "${HEALTHCHECK_URL}" | sed -E 's#^(https?://[^/]+).*#\1#')"
fi

cd "${DEPLOY_DIR}"
chmod +x sync-snapshot.sh sync-auth-env.sh
[ -f .env ] || { echo "ERROR: ${DEPLOY_DIR}/.env is missing (copy deploy/vpro-web/env.example first)" >&2; exit 1; }

PREVIOUS_IMAGE="$(grep -E '^VPRO_IMAGE=' .env | tail -n 1 | cut -d '=' -f 2- | tr -d '\r' || true)"
PREVIOUS_IMAGE="${PREVIOUS_IMAGE#\"}"
PREVIOUS_IMAGE="${PREVIOUS_IMAGE%\"}"
PREVIOUS_IMAGE="${PREVIOUS_IMAGE#\'}"
PREVIOUS_IMAGE="${PREVIOUS_IMAGE%\'}"

update_env_image() {
  local img="$1"
  local tmp_env
  umask 077
  tmp_env="$(mktemp "${DEPLOY_DIR}/.env.tmp.XXXXXX")"
  chmod 600 "${tmp_env}"
  if grep -qE '^VPRO_IMAGE=' .env; then
    awk -v img="${img}" 'BEGIN{FS=OFS="="} $1=="VPRO_IMAGE"{$0="VPRO_IMAGE="img} {print}' .env > "${tmp_env}"
  else
    cat .env > "${tmp_env}"
    printf '\nVPRO_IMAGE=%s\n' "${img}" >> "${tmp_env}"
  fi
  mv -f "${tmp_env}" .env
  chmod 600 .env
}

cloud_sync_configured() {
  awk -F'=' '$1=="VPRO_CLOUD_PG_CONTRIB_DSN" { val=substr($0, index($0, "=")+1); gsub(/\r$/, "", val); gsub(/^["\047]|["\047]$/, "", val); last=val } END { exit (length(last) > 0 ? 0 : 1) }' .env
}

verify_ready() {
  local check_cloud_route=0
  local web_ok=0
  local sync_ok=0
  local cloud_route_ok=1
  local cloud_status=""
  local attempt=0
  if [ -n "${HEALTHCHECK_ORIGIN}" ] && cloud_sync_configured; then
    check_cloud_route=1
  fi
  while [ "${attempt}" -lt 15 ]; do
    attempt=$((attempt + 1))
    web_ok=0
    if [ -n "${HEALTHCHECK_URL}" ]; then
      if curl -fsS --max-time 10 "${HEALTHCHECK_URL}" >/dev/null 2>&1; then
        web_ok=1
      fi
    else
      if docker compose exec -T vpro-web curl -fsS --max-time 10 http://127.0.0.1:8080/readyz >/dev/null 2>&1; then
        web_ok=1
      fi
    fi
    cloud_route_ok=1
    cloud_status=""
    if [ "${check_cloud_route}" -eq 1 ]; then
      cloud_route_ok=0
      cloud_status="$(curl -sS -o /dev/null -w '%{http_code}' --max-time 10 "${HEALTHCHECK_ORIGIN}/api/cloud/v1/status" 2>/dev/null || true)"
      if [ "${cloud_status}" = "401" ]; then
        cloud_route_ok=1
      fi
    fi
    sync_ok=0
    if docker compose exec -T vpro-sync curl -fsS --max-time 10 http://127.0.0.1:8081/readyz >/dev/null 2>&1; then
      sync_ok=1
    fi
    if [ "${web_ok}" -eq 1 ] && [ "${cloud_route_ok}" -eq 1 ] && [ "${sync_ok}" -eq 1 ]; then
      return 0
    fi
    sleep 2
  done
  echo "ERROR: verify_ready timed out (web_ok=${web_ok}, sync_ok=${sync_ok}, check_cloud_route=${check_cloud_route}, cloud_route_ok=${cloud_route_ok}, cloud_status=${cloud_status:-none})" >&2
  return 1
}

echo "Deploying ${TARGET_IMAGE} (previous: ${PREVIOUS_IMAGE:-<none>})..."
update_env_image "${TARGET_IMAGE}"

DEPLOY_OK=0
if docker compose pull vpro-web && docker compose up -d --remove-orphans && docker compose up -d --force-recreate --no-deps caddy && verify_ready; then
  DEPLOY_OK=1
fi

if [ "${DEPLOY_OK}" -ne 1 ]; then
  echo "ERROR: deployment failed (pull/up/readyz) for ${TARGET_IMAGE}!" >&2
  if [ -f Caddyfile.prev ]; then
    echo "Restoring previous Caddyfile..." >&2
    mv -f Caddyfile.prev Caddyfile
  fi
  if [ -f .env.prev ]; then
    echo "Restoring previous .env (image + auth config) and rolling back..." >&2
    mv -f .env.prev .env
    chmod 600 .env
    docker compose pull vpro-web || true
    docker compose up -d --remove-orphans || true
    docker compose up -d --force-recreate --no-deps caddy || true
    if verify_ready; then
      echo "Rollback succeeded and /readyz is healthy." >&2
    else
      echo "CRITICAL: Rollback also failed /readyz!" >&2
    fi
  elif [ -n "${PREVIOUS_IMAGE}" ] && [ "${PREVIOUS_IMAGE}" != "${TARGET_IMAGE}" ]; then
    echo "Rolling back to ${PREVIOUS_IMAGE}..." >&2
    update_env_image "${PREVIOUS_IMAGE}"
    docker compose pull vpro-web || true
    docker compose up -d --remove-orphans || true
    docker compose up -d --force-recreate --no-deps caddy || true
    if verify_ready; then
      echo "Rollback to ${PREVIOUS_IMAGE} succeeded and /readyz is healthy." >&2
    else
      echo "CRITICAL: Rollback to ${PREVIOUS_IMAGE} also failed /readyz!" >&2
    fi
  fi
  exit 1
fi
rm -f .env.prev Caddyfile.prev
echo "Deployment verified healthy: ${TARGET_IMAGE}"
REMOTE_SH
