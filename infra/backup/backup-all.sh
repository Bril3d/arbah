#!/usr/bin/env bash
set -euo pipefail

# Runs all three Arbah backup datasets sequentially (postgres, media, config).
# Each script acquires the shared flock independently and updates its own status file.

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

"${SCRIPT_DIR}/backup-postgres.sh"
"${SCRIPT_DIR}/backup-media.sh"
"${SCRIPT_DIR}/backup-config.sh"
