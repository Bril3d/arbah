#!/usr/bin/env bash
set -euo pipefail

# Arbah encrypted infrastructure configuration backup via Restic.
#
# Explicitly includes ONLY required non-secret production configuration files and
# excludes Git history, node_modules, build caches, logs, temporary uploads, demo
# credentials, .env secrets, and private keys.

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=common.sh
. "${SCRIPT_DIR}/common.sh"

START_EPOCH="$(date -u +%s)"
LOCK_ACQUIRED="false"
FAILED_REASON="unexpected_error"

cleanup() {
  local exit_code=$?
  if [ "${LOCK_ACQUIRED}" = "true" ]; then
    arbah_release_lock
  fi
  if [ "${exit_code}" -ne 0 ]; then
    local dur=$(( $(date -u +%s) - START_EPOCH ))
    arbah_record_status "config" "failure" "${dur}" "" "${FAILED_REASON}" || true
  fi
}
trap cleanup EXIT INT TERM

arbah_check_enabled

PROJECT_ROOT="${ARBAH_PROJECT_ROOT:-$(cd "${SCRIPT_DIR}/../.." && pwd)}"
[ -d "${PROJECT_ROOT}" ] || arbah_die "PROJECT_ROOT does not exist: ${PROJECT_ROOT}"

FAILED_REASON="lock_failed"
arbah_acquire_lock
LOCK_ACQUIRED="true"

FAILED_REASON="restic_config_invalid"
arbah_configure_restic
arbah_init_restic_if_needed

declare -a INCLUDE_PATHS=()
for rel in \
  "compose.yaml" \
  "compose.prod.yaml" \
  "infra" \
  "Makefile" \
  ".env.production.example" \
  "README.md"; do
  if [ -e "${PROJECT_ROOT}/${rel}" ]; then
    INCLUDE_PATHS+=("${rel}")
  fi
done

if [ -n "${BACKUP_EXTRA_CONFIG_PATHS:-}" ]; then
  IFS=':' read -r -a extra_arr <<< "${BACKUP_EXTRA_CONFIG_PATHS}"
  for extra in "${extra_arr[@]}"; do
    [ -n "${extra}" ] && [ -e "${extra}" ] && INCLUDE_PATHS+=("${extra}")
  done
fi

if [ "${#INCLUDE_PATHS[@]}" -eq 0 ]; then
  FAILED_REASON="no_config_paths"
  arbah_die "No configuration paths found to back up under ${PROJECT_ROOT}."
fi

arbah_log "INFO" "Backing up ${#INCLUDE_PATHS[@]} non-secret infrastructure config path(s) to Restic..."

FAILED_REASON="restic_upload_failed"
(
  cd "${PROJECT_ROOT}"
  arbah_restic_cmd backup "${INCLUDE_PATHS[@]}" \
    --tag "config" \
    --exclude ".git" \
    --exclude "**/.git" \
    --exclude "node_modules" \
    --exclude "**/node_modules" \
    --exclude "dist" \
    --exclude "**/dist" \
    --exclude "tmp" \
    --exclude "**/tmp" \
    --exclude "services/api/tmp" \
    --exclude "docs/audits" \
    --exclude "*.log" \
    --exclude "*.dump" \
    --exclude "*.dump.enc" \
    --exclude "*.key" \
    --exclude "*.pem" \
    --exclude ".env" \
    --exclude "**/.env" \
    --exclude ".env.production" \
    --exclude "**/.env.production" \
    --exclude "moto-demo-credentials.local" \
    --exclude "**/moto-demo-credentials.local" \
    --host "${BACKUP_HOST_TAG:-$(hostname)}" \
    --quiet
)

SNAPSHOT_ID="$(arbah_latest_snapshot_id "config")"
if [ -z "${SNAPSHOT_ID}" ]; then
  FAILED_REASON="snapshot_verification_failed"
  arbah_die "Restic config backup completed but no 'config' snapshot was found during verification."
fi

DURATION="$(( $(date -u +%s) - START_EPOCH ))"
arbah_record_status "config" "success" "${DURATION}" "${SNAPSHOT_ID}" ""
arbah_log "INFO" "Configuration backup succeeded (snapshot=${SNAPSHOT_ID}, duration=${DURATION}s)."
