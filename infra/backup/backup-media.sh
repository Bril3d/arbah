#!/usr/bin/env bash
set -euo pipefail

# Arbah encrypted media backup via Restic.
#
# Backs up ONLY finalized tenant-owned media assets (originals + WebP variants under
# `tenants/`), explicitly excluding temporary `staging/` uploads so abandoned or
# unverified uploads are never persisted permanently.
#
# Supported sources:
#   - S3-compatible bucket (default: self-hosted MinIO, R2, Backblaze B2, AWS S3)
#     using `mc mirror --exclude "staging/*"`.
#   - Local directory (MEDIA_BACKUP_SOURCE_DIR) for isolated development/CI tests only.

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
    arbah_record_status "media" "failure" "${dur}" "" "${FAILED_REASON}" || true
  fi
}
trap cleanup EXIT INT TERM

arbah_check_enabled

FAILED_REASON="lock_failed"
arbah_acquire_lock
LOCK_ACQUIRED="true"

FAILED_REASON="restic_config_invalid"
arbah_configure_restic
arbah_init_restic_if_needed

TMP_DIR="$(mktemp -d "${TMPDIR:-/tmp}/arbah-media-backup.XXXXXX")"
chmod 700 "${TMP_DIR}"
STAGE_DIR="${TMP_DIR}/objects"
mkdir -p "${STAGE_DIR}"

if [ -n "${MEDIA_BACKUP_SOURCE_DIR:-}" ]; then
  if [ ! -d "${MEDIA_BACKUP_SOURCE_DIR}" ]; then
    FAILED_REASON="media_source_missing"
    arbah_die "MEDIA_BACKUP_SOURCE_DIR does not exist: ${MEDIA_BACKUP_SOURCE_DIR}"
  fi
  arbah_log "INFO" "Mirroring finalized media from local source directory (excluding staging/)..."
  FAILED_REASON="media_mirror_failed"
  if command -v rsync >/dev/null 2>&1; then
    rsync -a --exclude "staging/" --exclude "staging/**" "${MEDIA_BACKUP_SOURCE_DIR%/}/" "${STAGE_DIR}/"
  else
    cp -a "${MEDIA_BACKUP_SOURCE_DIR%/}/." "${STAGE_DIR}/"
    rm -rf "${STAGE_DIR}/staging"
  fi
else
  : "${S3_ENDPOINT:?S3_ENDPOINT must be set for S3 media backup}"
  : "${S3_BUCKET:?S3_BUCKET must be set for S3 media backup}"

  # Prefer dedicated read-only backup identity when configured; fail closed if only one var is set.
  BACKUP_S3_USER=""
  BACKUP_S3_PASS=""
  if [ -n "${MINIO_BACKUP_USER:-}" ] || [ -n "${MINIO_BACKUP_PASSWORD:-}" ]; then
    if [ -z "${MINIO_BACKUP_USER:-}" ] || [ -z "${MINIO_BACKUP_PASSWORD:-}" ]; then
      FAILED_REASON="invalid_backup_credentials"
      arbah_die "Both MINIO_BACKUP_USER and MINIO_BACKUP_PASSWORD must be set when using the dedicated backup identity."
    fi
    BACKUP_S3_USER="${MINIO_BACKUP_USER}"
    BACKUP_S3_PASS="${MINIO_BACKUP_PASSWORD}"
    arbah_log "INFO" "Using dedicated read-only backup S3 identity (MINIO_BACKUP_USER)."
  else
    : "${S3_ACCESS_KEY_ID:?S3_ACCESS_KEY_ID (or MINIO_BACKUP_USER/MINIO_BACKUP_PASSWORD) must be set for S3 media backup}"
    : "${S3_SECRET_ACCESS_KEY:?S3_SECRET_ACCESS_KEY (or MINIO_BACKUP_USER/MINIO_BACKUP_PASSWORD) must be set for S3 media backup}"
    BACKUP_S3_USER="${S3_ACCESS_KEY_ID}"
    BACKUP_S3_PASS="${S3_SECRET_ACCESS_KEY}"
  fi

  arbah_require_cmd mc
  MC_CFG="${TMP_DIR}/mc"
  mkdir -p "${MC_CFG}"
  chmod 700 "${MC_CFG}"

  arbah_log "INFO" "Mirroring finalized objects from bucket '${S3_BUCKET}/tenants' (excluding staging/)..."
  FAILED_REASON="s3_mirror_failed"
  mc --config-dir "${MC_CFG}" alias set arbahsrc "${S3_ENDPOINT}" "${BACKUP_S3_USER}" "${BACKUP_S3_PASS}" --api S3v4 >/dev/null
  # Mirror ONLY finalized tenants/ prefix directly (trailing slash avoids root-stat 403 under least-privilege policy).
  mkdir -p "${STAGE_DIR}/tenants"
  mc --config-dir "${MC_CFG}" mirror --quiet --exclude "staging/*" "arbahsrc/${S3_BUCKET}/tenants/" "${STAGE_DIR}/tenants/"
  rm -rf "${STAGE_DIR}/staging"
fi

OBJECT_COUNT="$(find "${STAGE_DIR}" -type f | wc -l | tr -d ' ')"
arbah_log "INFO" "Staged ${OBJECT_COUNT} finalized media file(s). Uploading encrypted snapshot to Restic..."

FAILED_REASON="restic_upload_failed"
(
  cd "${STAGE_DIR}"
  arbah_restic_cmd backup . \
    --tag "media" \
    --exclude "staging" \
    --exclude "staging/**" \
    --host "${BACKUP_HOST_TAG:-$(hostname)}" \
    --quiet
)

SNAPSHOT_ID="$(arbah_latest_snapshot_id "media")"
if [ -z "${SNAPSHOT_ID}" ]; then
  FAILED_REASON="snapshot_verification_failed"
  arbah_die "Restic media backup completed but no 'media' snapshot was found during verification."
fi

DURATION="$(( $(date -u +%s) - START_EPOCH ))"
arbah_record_status "media" "success" "${DURATION}" "${SNAPSHOT_ID}" ""
arbah_log "INFO" "Media backup succeeded (snapshot=${SNAPSHOT_ID}, files=${OBJECT_COUNT}, duration=${DURATION}s)."
