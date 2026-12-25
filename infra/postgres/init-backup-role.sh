#!/bin/bash
set -euo pipefail

# Provisions the dedicated, read-only PostgreSQL backup role (`DB_BACKUP_USER`).
#
# Why BYPASSRLS + pg_read_all_data is required here (and ONLY here):
#   Arbah enforces FORCE ROW LEVEL SECURITY on every tenant-owned table.
#   A naive pg_dump run under a non-privileged role silently omits tenant rows
#   or fails completely. Granting pg_read_all_data + BYPASSRLS strictly to this
#   separate LOGIN backup role allows complete logical dumps across ALL tenants
#   without ever granting DDL/write privileges, SUPERUSER, or touching the
#   restricted `arbah_app` / `DB_APP_USER` application runtime role.
#
# Safe to run both at initial container bootstrap (docker-entrypoint-initdb.d)
# and idempotently against an existing database during upgrades.

if [ -z "${DB_BACKUP_USER:-}" ] || [ -z "${DB_BACKUP_PASSWORD:-}" ]; then
  echo "[init-backup-role] DB_BACKUP_USER or DB_BACKUP_PASSWORD not set; skipping dedicated backup role provisioning."
  exit 0
fi

if [ -n "${APP_DB_USER:-}" ] && [ "${DB_BACKUP_USER}" = "${APP_DB_USER}" ]; then
  echo "[init-backup-role] ERROR: DB_BACKUP_USER must be distinct from APP_DB_USER." >&2
  exit 1
fi

if [ "${DB_BACKUP_USER}" = "arbah_app" ] || [ "${DB_BACKUP_USER}" = "${POSTGRES_USER:-}" ]; then
  echo "[init-backup-role] ERROR: DB_BACKUP_USER must be distinct from arbah_app and POSTGRES_USER." >&2
  exit 1
fi

psql -v ON_ERROR_STOP=1 \
  --username "${POSTGRES_USER}" \
  --dbname "${POSTGRES_DB}" \
  --set=backup_user="${DB_BACKUP_USER}" \
  --set=backup_password="${DB_BACKUP_PASSWORD}" \
  --set=db_name="${POSTGRES_DB}" <<'EOSQL'
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'arbah_backup') THEN
    CREATE ROLE arbah_backup NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION BYPASSRLS;
  END IF;
END
$$;

GRANT pg_read_all_data TO arbah_backup;
GRANT USAGE ON SCHEMA public TO arbah_backup;

SELECT format(
  'CREATE ROLE %I LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION BYPASSRLS PASSWORD %L',
  :'backup_user',
  :'backup_password'
)
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = :'backup_user')
\gexec

SELECT format(
  'ALTER ROLE %I WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION BYPASSRLS PASSWORD %L',
  :'backup_user',
  :'backup_password'
)
\gexec

SELECT format('GRANT arbah_backup TO %I', :'backup_user')
\gexec

SELECT format('GRANT CONNECT ON DATABASE %I TO %I', :'db_name', :'backup_user')
\gexec
EOSQL

echo "[init-backup-role] Provisioned read-only BYPASSRLS backup role '${DB_BACKUP_USER}' (member of arbah_backup)."
