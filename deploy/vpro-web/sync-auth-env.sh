#!/usr/bin/env bash
set -euo pipefail

# Atomically upsert allowlisted VPRO_AUTH_* keys into a Docker Compose .env file
# from base64-encoded "KEY<TAB>B64VALUE" lines read strictly from stdin.
#
# Security properties:
# - Never accepts secrets via CLI arguments (only stdin).
# - Never echoes or logs any secret values (logs only key names).
# - Rejects keys outside the VPRO_AUTH_* allowlist and rejects CR/LF/NUL bytes.
# - Preserves all untouched lines, comments, and keys in .env verbatim.
# - Writes via umask 077 temp file + chmod 600 + atomic mv -f.

if [ $# -ne 1 ]; then
  echo "sync-auth-env: ERROR: usage: sync-auth-env.sh <env-file>" >&2
  exit 2
fi

ENV_FILE="$1"
if [ ! -f "${ENV_FILE}" ]; then
  echo "sync-auth-env: ERROR: target .env file does not exist: ${ENV_FILE}" >&2
  exit 1
fi

is_allowed_key() {
  case "$1" in
    VPRO_AUTH_PG_DSN|\
    VPRO_AUTH_RO_PG_DSN|\
    VPRO_AUTH_ALLOW_INSECURE_PG_TLS|\
    VPRO_AUTH_SIGNING_KEY|\
    VPRO_AUTH_SIGNING_KEY_FILE|\
    VPRO_AUTH_PUBLIC_KEY|\
    VPRO_AUTH_PUBLIC_KEY_URL|\
    VPRO_AUTH_BOOTSTRAP_ADMINS|\
    VPRO_AUTH_MAILER|\
    VPRO_AUTH_ALLOW_LOG_MAILER|\
    VPRO_AUTH_FROM_EMAIL|\
    VPRO_AUTH_RESEND_API_KEY|\
    VPRO_AUTH_SMTP_HOST|\
    VPRO_AUTH_SMTP_PORT|\
    VPRO_AUTH_SMTP_USER|\
    VPRO_AUTH_SMTP_PASS|\
    VPRO_CLOUD_PG_CONTRIB_DSN|\
    VPRO_CLOUD_PG_CUSTODIAN_DSN|\
    VPRO_CLOUD_ALLOW_INSECURE_PG_TLS|\
    VPRO_SYNC_MEM_LIMIT|\
    VPRO_SYNC_CPUS|\
    VPRO_SYNC_GOMEMLIMIT)
      return 0
      ;;
    *)
      return 1
      ;;
  esac
}

decode_base64_value() {
  local b64="$1"
  local tmp_raw
  tmp_raw="$(mktemp "${WORK_DIR}/val.XXXXXX")"
  if ! printf '%s' "${b64}" | base64 -d > "${tmp_raw}" 2>/dev/null; then
    rm -f "${tmp_raw}"
    return 1
  fi
  # Reject NUL, CR, or LF bytes so a value can never inject extra .env lines.
  local byte_len stripped_len
  byte_len="$(wc -c < "${tmp_raw}" | tr -d '[:space:]')"
  stripped_len="$(tr -d '\000\012\015' < "${tmp_raw}" | wc -c | tr -d '[:space:]')"
  if [ "${byte_len}" -ne "${stripped_len}" ]; then
    rm -f "${tmp_raw}"
    return 2
  fi
  cat "${tmp_raw}"
  rm -f "${tmp_raw}"
}

format_compose_env_value() {
  local val="$1"
  local bs="\\"
  if [[ "${val}" != *"'"* && "${val}" != *"${bs}" ]]; then
    printf "'%s'" "${val}"
  else
    local esc="${val//\\/\\\\}"
    esc="${esc//\"/\\\"}"
    esc="${esc//\$/\$\$}"
    printf '"%s"' "${esc}"
  fi
}

umask 077
ENV_DIR="$(dirname "${ENV_FILE}")"
WORK_DIR="$(mktemp -d "${ENV_DIR}/.vpro-auth-sync.XXXXXX")"
FINAL_TMP=""
cleanup() {
  rm -rf "${WORK_DIR}"
  if [ -n "${FINAL_TMP}" ]; then
    rm -f "${FINAL_TMP}"
  fi
}
trap cleanup EXIT

CUR_ENV="${WORK_DIR}/env.current"
install -m 600 "${ENV_FILE}" "${CUR_ENV}"

UPDATED_KEYS=()

while IFS= read -r raw_line || [ -n "${raw_line}" ]; do
  raw_line="${raw_line%$'\r'}"
  [ -n "${raw_line}" ] || continue

  key="${raw_line%%[$' \t']*}"
  rest="${raw_line#"${key}"}"
  b64="${rest#"${rest%%[![:space:]]*}"}"

  if ! is_allowed_key "${key}"; then
    if [[ "${key}" =~ ^[A-Za-z_][A-Za-z0-9_]*$ ]]; then
      echo "sync-auth-env: ERROR: disallowed env key '${key}'" >&2
    else
      echo "sync-auth-env: ERROR: disallowed or malformed env key" >&2
    fi
    exit 1
  fi
  if [ -z "${b64}" ]; then
    continue
  fi

  decoded=""
  if ! decoded="$(decode_base64_value "${b64}")"; then
    echo "sync-auth-env: ERROR: invalid value encoding for '${key}'" >&2
    exit 1
  fi
  if [ -z "${decoded}" ]; then
    continue
  fi

  formatted="$(format_compose_env_value "${decoded}")"
  next_env="${WORK_DIR}/env.next"
  found=0
  : > "${next_env}"
  chmod 600 "${next_env}"

  while IFS= read -r env_line || [ -n "${env_line}" ]; do
    env_line="${env_line%$'\r'}"
    if [[ "${env_line}" == "${key}="* ]]; then
      if [ "${found}" -eq 0 ]; then
        printf '%s=%s\n' "${key}" "${formatted}" >> "${next_env}"
        found=1
      fi
    else
      printf '%s\n' "${env_line}" >> "${next_env}"
    fi
  done < "${CUR_ENV}"

  if [ "${found}" -eq 0 ]; then
    printf '%s=%s\n' "${key}" "${formatted}" >> "${next_env}"
  fi

  mv -f "${next_env}" "${CUR_ENV}"
  UPDATED_KEYS+=("${key}")
done

if [ "${#UPDATED_KEYS[@]}" -eq 0 ]; then
  echo "sync-auth-env: no VPRO_AUTH_* keys provided; ${ENV_FILE} unchanged."
  exit 0
fi

FINAL_TMP="$(mktemp "${ENV_DIR}/.env.auth.tmp.XXXXXX")"
chmod 600 "${FINAL_TMP}"
cat "${CUR_ENV}" > "${FINAL_TMP}"
mv -f "${FINAL_TMP}" "${ENV_FILE}"
FINAL_TMP=""
chmod 600 "${ENV_FILE}"

SORTED_NAMES="$(printf '%s\n' "${UPDATED_KEYS[@]}" | LC_ALL=C sort -u | paste -sd ',' -)"
echo "sync-auth-env: upserted ${#UPDATED_KEYS[@]} key(s) into ${ENV_FILE}: ${SORTED_NAMES}"
