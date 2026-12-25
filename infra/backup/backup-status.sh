#!/usr/bin/env bash
set -euo pipefail

# Local backup health/status inspection command.
# Reports last successful run, duration, snapshot ID, staleness, and failure reason
# (without leaking secrets). Exits nonzero if any required dataset is missing,
# failed, or older than its configured staleness threshold.
#
# Usage:
#   ./backup-status.sh [--json]

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=common.sh
. "${SCRIPT_DIR}/common.sh"

STATUS_DIR="${BACKUP_STATUS_DIR:-/var/lib/arbah-backup}"
JSON_OUT="false"
if [ "${1:-}" = "--json" ]; then
  JSON_OUT="true"
elif [ -n "${1:-}" ]; then
  arbah_die "Unknown argument: ${1} (usage: backup-status.sh [--json])"
fi

NOW_EPOCH="$(date -u +%s)"
EXIT_CODE=0

max_age_for() {
  case "$1" in
    postgres) echo $(( ${BACKUP_MAX_AGE_DB_HOURS:-12} * 3600 )) ;;
    media)    echo $(( ${BACKUP_MAX_AGE_MEDIA_HOURS:-36} * 3600 )) ;;
    config)   echo $(( ${BACKUP_MAX_AGE_CONFIG_HOURS:-36} * 3600 )) ;;
    check)    echo $(( ${BACKUP_MAX_AGE_CHECK_HOURS:-192} * 3600 )) ;;
    *)        echo 0 ;;
  esac
}

if [ "${JSON_OUT}" = "true" ]; then
  printf '['
fi

FIRST="true"
for ds in postgres media config check; do
  file="${STATUS_DIR}/${ds}.json"
  max_age="$(max_age_for "${ds}")"
  state="missing"
  st="missing"
  last_ok=""
  last_ep=0
  dur=0
  snap=""
  reason="no status recorded"

  if [ -f "${file}" ]; then
    st="$(sed -n 's/.*"status":"\([^"]*\)".*/\1/p' "${file}" | head -n1 || echo "unknown")"
    last_ok="$(sed -n 's/.*"last_success_at":"\([^"]*\)".*/\1/p' "${file}" | head -n1 || true)"
    last_ep="$(sed -n 's/.*"last_success_epoch":\([0-9]*\).*/\1/p' "${file}" | head -n1 || echo "0")"
    dur="$(sed -n 's/.*"duration_seconds":\([0-9]*\).*/\1/p' "${file}" | head -n1 || echo "0")"
    snap="$(sed -n 's/.*"snapshot_id":"\([^"]*\)".*/\1/p' "${file}" | head -n1 || true)"
    reason="$(sed -n 's/.*"failure_reason":"\([^"]*\)".*/\1/p' "${file}" | head -n1 || true)"
    age=$(( NOW_EPOCH - ${last_ep:-0} ))

    if [ "${st}" != "success" ]; then
      state="failed"
      EXIT_CODE=1
    elif [ "${last_ep:-0}" -eq 0 ] || { [ "${max_age}" -gt 0 ] && [ "${age}" -gt "${max_age}" ]; }; then
      state="stale"
      reason="last success exceeded max age (${max_age}s)"
      EXIT_CODE=1
    else
      state="ok"
    fi
  else
    EXIT_CODE=1
  fi

  if [ "${JSON_OUT}" = "true" ]; then
    if [ "${FIRST}" = "false" ]; then
      printf ','
    fi
    FIRST="false"
    printf '{"dataset":"%s","health":"%s","last_status":"%s","last_success_at":"%s","duration_seconds":%s,"snapshot_id":"%s","reason":"%s"}' \
      "${ds}" "${state}" "${st}" "$(arbah_json_escape "${last_ok}")" "${dur}" "$(arbah_json_escape "${snap}")" "$(arbah_json_escape "${reason}")"
  else
    printf '%-10s health=%-8s status=%-8s last_success=%-20s dur=%ss snapshot=%s%s\n' \
      "${ds}" "${state}" "${st}" "${last_ok:-never}" "${dur}" "${snap:--}" "${reason:+ reason=${reason}}"
  fi
done

if [ "${JSON_OUT}" = "true" ]; then
  printf ']\n'
fi

exit "${EXIT_CODE}"
