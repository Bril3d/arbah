#!/usr/bin/env bash
set -euo pipefail

# Arbah encrypted PostgreSQL logical backup script (pg_dump -Fc + OpenSSL AES-256-CBC PBKDF2).
# Safe to run on cron via systemd timer or crontab. Never logs passwords or passphrases.
#
# Required env vars:
#   BACKUP_DIR                    e.g. /var/backups/arbah/postgres
#   BACKUP_ENCRYPTION_PASSPHRASE  strong random passphrase
#   POSTGRES_DB / POSTGRES_USER   database target (defaulted from Compose container)
# Optional env vars:
#   BACKUP_RETENTION_DAYS         default: 30
#   BACKUP_OFFHOST_S3_URI         e.g. s3://arbah-prod-backups/postgres
#   COMPOSE_ARGS                  default: "-f compose.yaml -f compose.prod.yaml"

: "${BACKUP_DIR:?BACKUP_DIR must be set}"
: "${BACKUP_ENCRYPTION_PASSPHRASE:?BACKUP_ENCRYPTION_PASSPHRASE must be set}"
: "${POSTGRES_DB:?POSTGRES_DB must be set}"
: "${POSTGRES_USER:?POSTGRES_USER must be set}"

RETENTION_DAYS="${BACKUP_RETENTION_DAYS:-30}"
COMPOSE_ARGS="${COMPOSE_ARGS:--f compose.yaml -f compose.prod.yaml}"
TIMESTAMP="$(date -u +%Y%m%dT%H%M%SZ)"
OUT_FILE="${BACKUP_DIR}/arbah_${POSTGRES_DB}_${TIMESTAMP}.dump.enc"
CHECKSUM_FILE="${OUT_FILE}.sha256"

mkdir -p "${BACKUP_DIR}"
chmod 700 "${BACKUP_DIR}"

echo "[backup] Starting encrypted backup of ${POSTGRES_DB} -> ${OUT_FILE}"
# shellcheck disable=SC2086
docker compose ${COMPOSE_ARGS} exec -T postgres \
  pg_dump -U "${POSTGRES_USER}" -d "${POSTGRES_DB}" -Fc --no-owner \
  | openssl enc -aes-256-cbc -pbkdf2 -iter 200000 -salt \
      -pass env:BACKUP_ENCRYPTION_PASSPHRASE \
      -out "${OUT_FILE}"

chmod 600 "${OUT_FILE}"

# Verify encrypted artifact is non-empty and record SHA-256 integrity checksum.
test -s "${OUT_FILE}"
sha256sum "${OUT_FILE}" > "${CHECKSUM_FILE}"
chmod 600 "${CHECKSUM_FILE}"

echo "[backup] Created $(du -h "${OUT_FILE}" | cut -f1) encrypted dump + checksum."

if [ -n "${BACKUP_OFFHOST_S3_URI:-}" ]; then
  if command -v aws >/dev/null 2>&1; then
    echo "[backup] Uploading backup & checksum to ${BACKUP_OFFHOST_S3_URI}"
    aws s3 cp "${OUT_FILE}" "${BACKUP_OFFHOST_S3_URI%/}/$(basename "${OUT_FILE}")" --sse AES256
    aws s3 cp "${CHECKSUM_FILE}" "${BACKUP_OFFHOST_S3_URI%/}/$(basename "${CHECKSUM_FILE}")" --sse AES256
  else
    echo "[backup] WARNING: BACKUP_OFFHOST_S3_URI is set but aws CLI is not installed." >&2
    exit 1
  fi
fi

# Enforce local retention policy cleanly.
find "${BACKUP_DIR}" -maxdepth 1 -type f \( -name "arbah_*.dump.enc" -o -name "arbah_*.dump.enc.sha256" \) -mtime "+${RETENTION_DAYS}" -delete
echo "[backup] Completed successfully (retention=${RETENTION_DAYS}d)."
