#!/usr/bin/env bash
set -euo pipefail

# Restores non-secret infrastructure configuration from an encrypted Restic snapshot
# into a validated, isolated target directory (never overwrites live /opt/arbah directly).
#
# Usage:
#   ./restore-config.sh <snapshot_id|latest> <target_dir>

SNAPSHOT_ID="${1:?Usage: restore-config.sh <snapshot_id|latest> <target_dir>}"
TARGET_DIR="${2:?Usage: restore-config.sh <snapshot_id|latest> <target_dir>}"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=common.sh
. "${SCRIPT_DIR}/common.sh"

arbah_assert_safe_restore_dir "${TARGET_DIR}"
arbah_configure_restic

RESOLVED_SNAPSHOT="${SNAPSHOT_ID}"
if [ "${SNAPSHOT_ID}" = "latest" ]; then
  RESOLVED_SNAPSHOT="$(arbah_latest_snapshot_id "config")"
  [ -n "${RESOLVED_SNAPSHOT}" ] || arbah_die "No 'config' snapshot found in Restic repository."
fi

mkdir -p "${TARGET_DIR}"
chmod 700 "${TARGET_DIR}"

arbah_log "INFO" "Restoring configuration from Restic snapshot '${RESOLVED_SNAPSHOT}' -> '${TARGET_DIR}'..."
arbah_restic_cmd restore "${RESOLVED_SNAPSHOT}" --tag "config" --target "${TARGET_DIR}"

FILE_COUNT="$(find "${TARGET_DIR}" -type f | wc -l | tr -d ' ')"
arbah_log "INFO" "Restored ${FILE_COUNT} configuration file(s) into '${TARGET_DIR}'. Review diffs before copying into live deployment."
