#!/usr/bin/env bash
set -euo pipefail

# Applies conservative per-dataset retention policy and prunes unreferenced data.
# Supports --dry-run to preview deletions safely without modifying the repository.
#
# Usage:
#   ./prune-backups.sh [--dry-run]

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=common.sh
. "${SCRIPT_DIR}/common.sh"

DRY_RUN="false"
if [ "${1:-}" = "--dry-run" ]; then
  DRY_RUN="true"
elif [ -n "${1:-}" ]; then
  arbah_die "Unknown argument: ${1} (usage: prune-backups.sh [--dry-run])"
fi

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
    arbah_record_status "prune" "failure" "${dur}" "" "${FAILED_REASON}" || true
  fi
}
trap cleanup EXIT INT TERM

arbah_check_enabled

KEEP_DAILY="${BACKUP_RETENTION_DAILY:-7}"
KEEP_WEEKLY="${BACKUP_RETENTION_WEEKLY:-4}"
KEEP_MONTHLY="${BACKUP_RETENTION_MONTHLY:-12}"

for val in "${KEEP_DAILY}" "${KEEP_WEEKLY}" "${KEEP_MONTHLY}"; do
  [[ "${val}" =~ ^[0-9]+$ ]] || arbah_die "Retention values must be non-negative integers."
done
if [ "${KEEP_DAILY}" -eq 0 ] && [ "${KEEP_WEEKLY}" -eq 0 ] && [ "${KEEP_MONTHLY}" -eq 0 ]; then
  arbah_die "Refusing retention policy where daily, weekly, and monthly are all 0."
fi

FAILED_REASON="lock_failed"
arbah_acquire_lock
LOCK_ACQUIRED="true"

FAILED_REASON="restic_config_invalid"
arbah_configure_restic

FAILED_REASON="restic_forget_failed"
for dataset in postgres media config; do
  arbah_log "INFO" "Applying retention policy for dataset='${dataset}' (daily=${KEEP_DAILY}, weekly=${KEEP_WEEKLY}, monthly=${KEEP_MONTHLY}, dry_run=${DRY_RUN})..."
  forget_args=(
    forget
    --tag "${dataset}"
    --group-by "host,tags"
    --keep-daily "${KEEP_DAILY}"
    --keep-weekly "${KEEP_WEEKLY}"
    --keep-monthly "${KEEP_MONTHLY}"
  )
  if [ "${DRY_RUN}" = "true" ]; then
    forget_args+=(--dry-run)
  fi
  arbah_restic_cmd "${forget_args[@]}"
done

if [ "${DRY_RUN}" = "false" ]; then
  FAILED_REASON="restic_prune_failed"
  arbah_log "INFO" "Pruning unreferenced Restic packs..."
  arbah_restic_cmd prune
fi

DURATION="$(( $(date -u +%s) - START_EPOCH ))"
arbah_record_status "prune" "success" "${DURATION}" "" ""
arbah_log "INFO" "Retention cleanup completed (dry_run=${DRY_RUN}, duration=${DURATION}s)."
