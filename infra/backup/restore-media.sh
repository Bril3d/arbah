#!/usr/bin/env bash
set -euo pipefail

# Restores finalized media objects (originals + WebP variants) from an encrypted Restic
# snapshot into a validated, isolated target directory (excluding staging/).
# Optionally uploads restored finalized objects back into the configured S3 bucket via
# `mc mirror` when --upload-to-s3 is passed.
#
# Usage:
#   ./restore-media.sh <snapshot_id|latest> <target_dir> [--upload-to-s3]

SNAPSHOT_ID="${1:?Usage: restore-media.sh <snapshot_id|latest> <target_dir> [--upload-to-s3]}"
TARGET_DIR="${2:?Usage: restore-media.sh <snapshot_id|latest> <target_dir> [--upload-to-s3]}"
UPLOAD_TO_S3="${3:-}"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=common.sh
. "${SCRIPT_DIR}/common.sh"

arbah_assert_safe_restore_dir "${TARGET_DIR}"
if [ -n "${UPLOAD_TO_S3}" ] && [ "${UPLOAD_TO_S3}" != "--upload-to-s3" ]; then
  arbah_die "Unknown option: ${UPLOAD_TO_S3} (expected --upload-to-s3)"
fi

arbah_configure_restic

RESOLVED_SNAPSHOT="${SNAPSHOT_ID}"
if [ "${SNAPSHOT_ID}" = "latest" ]; then
  RESOLVED_SNAPSHOT="$(arbah_latest_snapshot_id "media")"
  [ -n "${RESOLVED_SNAPSHOT}" ] || arbah_die "No 'media' snapshot found in Restic repository."
fi

mkdir -p "${TARGET_DIR}"
chmod 700 "${TARGET_DIR}"

arbah_log "INFO" "Restoring finalized media from Restic snapshot '${RESOLVED_SNAPSHOT}' -> '${TARGET_DIR}'..."
arbah_restic_cmd restore "${RESOLVED_SNAPSHOT}" \
  --tag "media" \
  --target "${TARGET_DIR}" \
  --exclude "staging" \
  --exclude "staging/**"

# Defense-in-depth: ensure no staging/ directory leaked into restored target.
rm -rf "${TARGET_DIR}/staging"
find "${TARGET_DIR}" -type d -exec chmod 750 {} +
find "${TARGET_DIR}" -type f -exec chmod 640 {} +

RESTORED_COUNT="$(find "${TARGET_DIR}" -type f | wc -l | tr -d ' ')"
arbah_log "INFO" "Restored ${RESTORED_COUNT} media file(s) into '${TARGET_DIR}'."

if [ "${UPLOAD_TO_S3}" = "--upload-to-s3" ]; then
  : "${S3_ENDPOINT:?S3_ENDPOINT must be set for --upload-to-s3}"
  : "${S3_BUCKET:?S3_BUCKET must be set for --upload-to-s3}"
  : "${S3_ACCESS_KEY_ID:?S3_ACCESS_KEY_ID must be set for --upload-to-s3}"
  : "${S3_SECRET_ACCESS_KEY:?S3_SECRET_ACCESS_KEY must be set for --upload-to-s3}"
  arbah_require_cmd mc

  TMP_MC="$(mktemp -d "${TMPDIR:-/tmp}/arbah-mc-restore.XXXXXX")"
  chmod 700 "${TMP_MC}"
  trap 'rm -rf "${TMP_MC}"' EXIT INT TERM

  arbah_log "INFO" "Uploading restored finalized media to bucket '${S3_BUCKET}' (non-destructive; no --remove)..."
  mc --config-dir "${TMP_MC}" alias set arbahdst "${S3_ENDPOINT}" "${S3_ACCESS_KEY_ID}" "${S3_SECRET_ACCESS_KEY}" --api S3v4 >/dev/null
  mc --config-dir "${TMP_MC}" mb --ignore-existing "arbahdst/${S3_BUCKET}" >/dev/null
  mc --config-dir "${TMP_MC}" anonymous set none "arbahdst/${S3_BUCKET}" >/dev/null
  mc --config-dir "${TMP_MC}" mirror --exclude "staging/*" "${TARGET_DIR}" "arbahdst/${S3_BUCKET}"
  arbah_log "INFO" "Uploaded finalized media objects into bucket '${S3_BUCKET}'."
fi
