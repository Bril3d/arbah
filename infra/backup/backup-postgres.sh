#!/usr/bin/env bash
set -euo pipefail

# Arbah encrypted PostgreSQL backup via Restic (dedicated read-only BYPASSRLS role).
#
# Safety guarantees:
#   - Uses DB_BACKUP_USER (NOSUPERUSER, pg_read_all_data + BYPASSRLS), never arbah_app.
#   - Dumps to a chmod 0600 file inside a chmod 0700 mktemp directory, verifies the
#     complete archive with `pg_restore --list`, THEN uploads to Restic so partial
#     or failed dumps are never recorded as valid backups.
#   - Unconditionally removes temporary plaintext files on exit/error/signal.
#   - Prevents overlapping executions with flock.
#   - Records status JSON and Prometheus textfile metrics without leaking secrets.

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=common.sh
. "${SCRIPT_DIR}/common.sh"

START_EPOCH="$(date -u +%s)"
TMP_DIR=""
LOCK_ACQUIRED="false"
FAILED_REASON="unexpected_error"

cleanup() {
  local exit_code=$?
  if [ -n "${TMP_DIR}" ] && [ -d "${TMP_DIR}" ]; then
    rm -rf "${TMP_DIR}"
  fi
  if [ "${LOCK_ACQUIRED}" = "true" ]; then
    arbah_release_lock
  fi
  if [ "${exit_code}" -ne 0 ]; then
    local dur=$(( $(date -u +%s) - START_EPOCH ))
    arbah_record_status "postgres" "failure" "${dur}" "" "${FAILED_REASON}" || true
  fi
}
trap cleanup EXIT INT TERM

arbah_check_enabled

: "${POSTGRES_DB:?POSTGRES_DB must be set}"
: "${DB_BACKUP_USER:?DB_BACKUP_USER must be set (dedicated read-only BYPASSRLS backup role)}"
: "${DB_BACKUP_PASSWORD:?DB_BACKUP_PASSWORD must be set}"

arbah_validate_pg_ident "${POSTGRES_DB}"
arbah_validate_pg_ident "${DB_BACKUP_USER}"

if [ "${DB_BACKUP_USER}" = "arbah_app" ] || { [ -n "${DB_APP_USER:-}" ] && [ "${DB_BACKUP_USER}" = "${DB_APP_USER}" ]; }; then
  FAILED_REASON="invalid_backup_role"
  arbah_die "DB_BACKUP_USER must not be the restricted runtime role (would silently omit FORCE RLS rows)."
fi

FAILED_REASON="lock_failed"
arbah_acquire_lock
LOCK_ACQUIRED="true"

FAILED_REASON="restic_config_invalid"
arbah_configure_restic
arbah_init_restic_if_needed

TMP_DIR="$(mktemp -d "${TMPDIR:-/tmp}/arbah-pg-backup.XXXXXX")"
chmod 700 "${TMP_DIR}"
TIMESTAMP="$(date -u +%Y%m%dT%H%M%SZ)"
DUMP_FILE="${TMP_DIR}/arbah_${POSTGRES_DB}_${TIMESTAMP}.dump"

export BACKUP_PG_PASSWORD="${DB_BACKUP_PASSWORD}"

arbah_log "INFO" "Starting PostgreSQL custom-format dump for '${POSTGRES_DB}' as role '${DB_BACKUP_USER}'..."
FAILED_REASON="pg_dump_failed"
arbah_pg_exec pg_dump -U "${DB_BACKUP_USER}" -d "${POSTGRES_DB}" -Fc --no-owner --no-privileges > "${DUMP_FILE}"
chmod 600 "${DUMP_FILE}"

if [ ! -s "${DUMP_FILE}" ]; then
  FAILED_REASON="pg_dump_empty"
  arbah_die "pg_dump produced an empty archive."
fi

# Verify archive integrity before uploading to Restic (rejects partial/corrupt dumps).
FAILED_REASON="pg_dump_corrupt"
if [ "${BACKUP_PG_MODE:-compose}" = "direct" ]; then
  arbah_require_cmd pg_restore
  pg_restore --list "${DUMP_FILE}" >/dev/null
else
  arbah_pg_exec pg_restore --list < "${DUMP_FILE}" >/dev/null
fi

DUMP_BYTES="$(wc -c < "${DUMP_FILE}" | tr -d ' ')"
arbah_log "INFO" "Verified PostgreSQL archive integrity (${DUMP_BYTES} bytes). Uploading encrypted snapshot to Restic..."

FAILED_REASON="restic_upload_failed"
arbah_restic_cmd backup "${DUMP_FILE}" \
  --tag "postgres" \
  --tag "db:${POSTGRES_DB}" \
  --host "${BACKUP_HOST_TAG:-$(hostname)}" \
  --quiet

SNAPSHOT_ID="$(arbah_latest_snapshot_id "postgres")"
if [ -z "${SNAPSHOT_ID}" ]; then
  FAILED_REASON="snapshot_verification_failed"
  arbah_die "Restic backup completed but no 'postgres' snapshot was found during verification."
fi

DURATION="$(( $(date -u +%s) - START_EPOCH ))"
arbah_record_status "postgres" "success" "${DURATION}" "${SNAPSHOT_ID}" ""
arbah_log "INFO" "PostgreSQL backup succeeded (snapshot=${SNAPSHOT_ID}, bytes=${DUMP_BYTES}, duration=${DURATION}s)."
