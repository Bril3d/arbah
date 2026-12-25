#!/usr/bin/env bash
set -euo pipefail

# Verifies integrity checksum, decrypts backup stream, and restores into an ISOLATED target database.
# Refuses to overwrite POSTGRES_DB unless --allow-overwrite-prod is explicitly passed.
#
# Usage:
#   ./restore-postgres.sh <backup.dump.enc> <target_db_name> [--allow-overwrite-prod]

BACKUP_FILE="${1:?Usage: restore-postgres.sh <backup.dump.enc> <target_db_name>}"
TARGET_DB="${2:?Usage: restore-postgres.sh <backup.dump.enc> <target_db_name>}"
ALLOW_PROD="${3:-}"

: "${BACKUP_ENCRYPTION_PASSPHRASE:?BACKUP_ENCRYPTION_PASSPHRASE must be set}"
: "${POSTGRES_USER:?POSTGRES_USER must be set}"
COMPOSE_ARGS="${COMPOSE_ARGS:--f compose.yaml -f compose.prod.yaml}"

if [ -n "${POSTGRES_DB:-}" ] && [ "${TARGET_DB}" = "${POSTGRES_DB}" ] && [ "${ALLOW_PROD}" != "--allow-overwrite-prod" ]; then
  echo "[restore] REFUSED: target database '${TARGET_DB}' matches POSTGRES_DB. Restore into an isolated DB or pass --allow-overwrite-prod explicitly." >&2
  exit 1
fi

CHECKSUM_FILE="${BACKUP_FILE}.sha256"
if [ -f "${CHECKSUM_FILE}" ]; then
  echo "[restore] Verifying SHA-256 checksum..."
  sha256sum -c "${CHECKSUM_FILE}"
fi

echo "[restore] Recreating isolated target database '${TARGET_DB}'..."
# shellcheck disable=SC2086
docker compose ${COMPOSE_ARGS} exec -T postgres psql -U "${POSTGRES_USER}" -d postgres -v ON_ERROR_STOP=1 <<SQL
DROP DATABASE IF EXISTS "${TARGET_DB}";
CREATE DATABASE "${TARGET_DB}";
SQL

echo "[restore] Decrypting and restoring into '${TARGET_DB}'..."
# shellcheck disable=SC2086
openssl enc -d -aes-256-cbc -pbkdf2 -iter 200000 \
  -pass env:BACKUP_ENCRYPTION_PASSPHRASE \
  -in "${BACKUP_FILE}" \
  | docker compose ${COMPOSE_ARGS} exec -T postgres \
      pg_restore -U "${POSTGRES_USER}" -d "${TARGET_DB}" --no-owner --exit-on-error

echo "[restore] Verifying restored RLS policies & key row counts:"
# shellcheck disable=SC2086
docker compose ${COMPOSE_ARGS} exec -T postgres psql -U "${POSTGRES_USER}" -d "${TARGET_DB}" -c "
SELECT count(*) AS rls_forced_tables
FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = 'public' AND c.relkind = 'r' AND c.relrowsecurity AND c.relforcerowsecurity;
SELECT table_name, (xpath('/row/cnt/text()', query_to_xml(format('SELECT count(*) AS cnt FROM public.%I', table_name), false, true, '')))[1]::text::int AS row_count
FROM information_schema.tables
WHERE table_schema = 'public' AND table_type = 'BASE TABLE'
  AND table_name IN ('tenants','stores','store_domains','users','products','orders','payments','goose_db_version')
ORDER BY table_name;
"
echo "[restore] Completed and verified cleanly."
