#!/usr/bin/env bash
set -euo pipefail

# Verifies Restic repository integrity (and optionally reads a subset of packed data).
# Records status JSON and Prometheus textfile metrics under BACKUP_STATUS_DIR.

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
    arbah_record_status "check" "failure" "${dur}" "" "${FAILED_REASON}" || true
  fi
}
trap cleanup EXIT INT TERM

arbah_check_enabled

READ_SUBSET="${BACKUP_CHECK_READ_DATA_SUBSET:-5%}"

FAILED_REASON="lock_failed"
arbah_acquire_lock
LOCK_ACQUIRED="true"

FAILED_REASON="restic_config_invalid"
arbah_configure_restic

FAILED_REASON="restic_check_failed"
arbah_log "INFO" "Running Restic integrity check (read-data-subset=${READ_SUBSET})..."
if [ -n "${READ_SUBSET}" ] && [ "${READ_SUBSET}" != "0" ] && [ "${READ_SUBSET}" != "none" ]; then
  arbah_restic_cmd check --read-data-subset="${READ_SUBSET}"
else
  arbah_restic_cmd check
fi

DURATION="$(( $(date -u +%s) - START_EPOCH ))"
arbah_record_status "check" "success" "${DURATION}" "" ""
arbah_log "INFO" "Restic integrity check succeeded (duration=${DURATION}s)."
