#!/usr/bin/env bash
set -euo pipefail

# Lists snapshots stored in the configured encrypted Restic repository.
# Usage:
#   ./list-backups.sh [--tag postgres|media|config] [--json]

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=common.sh
. "${SCRIPT_DIR}/common.sh"

TAG=""
JSON_OUT="false"
while [ $# -gt 0 ]; do
  case "$1" in
    --tag)
      shift
      TAG="${1:?--tag requires a value}"
      ;;
    --json)
      JSON_OUT="true"
      ;;
    *)
      arbah_die "Unknown argument: $1 (usage: list-backups.sh [--tag postgres|media|config] [--json])"
      ;;
  esac
  shift
done

arbah_configure_restic

args=(snapshots)
if [ -n "${TAG}" ]; then
  args+=(--tag "${TAG}")
fi
if [ "${JSON_OUT}" = "true" ]; then
  args+=(--json)
fi

arbah_restic_cmd "${args[@]}"
