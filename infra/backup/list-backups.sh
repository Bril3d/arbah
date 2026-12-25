#!/usr/bin/env bash
set -euo pipefail

: "${BACKUP_DIR:?BACKUP_DIR must be set}"

ls -lh "${BACKUP_DIR}"/arbah_*.dump.enc 2>/dev/null || echo "No encrypted backups found in ${BACKUP_DIR}."
