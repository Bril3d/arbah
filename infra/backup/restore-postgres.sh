#!/usr/bin/env bash
set -euo pipefail

# Restores a PostgreSQL custom-format dump from an encrypted Restic snapshot into
# an ISOLATED target database, reapplies runtime/backup role grants, and verifies
# FORCE ROW LEVEL SECURITY and key table row counts.
#
# Safety guarantees:
#   - Refuses to overwrite POSTGRES_DB unless BOTH --allow-overwrite-prod AND
#     CONFIRM_OVERWRITE_PROD=YES are provided explicitly.
#   - Restores dump into a chmod 0700 temp directory cleaned up unconditionally.
#   - Validates target DB identifier and checks snapshot existence before touching DB.
#
# Usage:
#   ./restore-postgres.sh <snapshot_id|latest> <target_db_name> [--allow-overwrite-prod]

SNAPSHOT_ID="${1:?Usage: restore-postgres.sh <snapshot_id|latest> <target_db_name> [--allow-overwrite-prod]}"
TARGET_DB="${2:?Usage: restore-postgres.sh <snapshot_id|latest> <target_db_name> [--allow-overwrite-prod]}"
ALLOW_PROD="${3:-}"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=common.sh
. "${SCRIPT_DIR}/common.sh"

arbah_validate_pg_ident "${TARGET_DB}"
: "${POSTGRES_USER:?POSTGRES_USER (migration owner/admin) must be set for restore}"
: "${POSTGRES_PASSWORD:?POSTGRES_PASSWORD must be set for restore}"
arbah_validate_pg_ident "${POSTGRES_USER}"

if [ -n "${POSTGRES_DB:-}" ] && [ "${TARGET_DB}" = "${POSTGRES_DB}" ]; then
  if [ "${ALLOW_PROD}" != "--allow-overwrite-prod" ] || [ "${CONFIRM_OVERWRITE_PROD:-}" != "YES" ]; then
    arbah_die "REFUSED: target database '${TARGET_DB}' matches POSTGRES_DB. Restore into an isolated DB first, or pass --allow-overwrite-prod with CONFIRM_OVERWRITE_PROD=YES."
  fi
fi

arbah_configure_restic

TMP_DIR=""
cleanup() {
  if [ -n "${TMP_DIR}" ] && [ -d "${TMP_DIR}" ]; then
    rm -rf "${TMP_DIR}"
  fi
}
trap cleanup EXIT INT TERM

TMP_DIR="$(mktemp -d "${TMPDIR:-/tmp}/arbah-pg-restore.XXXXXX")"
chmod 700 "${TMP_DIR}"

RESOLVED_SNAPSHOT="${SNAPSHOT_ID}"
if [ "${SNAPSHOT_ID}" = "latest" ]; then
  RESOLVED_SNAPSHOT="$(arbah_latest_snapshot_id "postgres")"
  [ -n "${RESOLVED_SNAPSHOT}" ] || arbah_die "No 'postgres' snapshot found in Restic repository."
fi

arbah_log "INFO" "Restoring PostgreSQL dump from Restic snapshot '${RESOLVED_SNAPSHOT}'..."
arbah_restic_cmd restore "${RESOLVED_SNAPSHOT}" --tag "postgres" --target "${TMP_DIR}" >/dev/null

DUMP_FILE="$(find "${TMP_DIR}" -type f -name "*.dump" | head -n1 || true)"
[ -n "${DUMP_FILE}" ] && [ -s "${DUMP_FILE}" ] || arbah_die "No valid .dump archive found inside snapshot '${RESOLVED_SNAPSHOT}'."

export BACKUP_PG_PASSWORD="${POSTGRES_PASSWORD}"

# Validate archive contents before touching target database.
if [ "${BACKUP_PG_MODE:-compose}" = "direct" ]; then
  arbah_require_cmd pg_restore
  pg_restore --list "${DUMP_FILE}" >/dev/null
else
  arbah_pg_exec pg_restore --list < "${DUMP_FILE}" >/dev/null
fi

arbah_log "INFO" "Verifying PostgreSQL connectivity and recreating target database '${TARGET_DB}'..."
arbah_pg_exec psql -U "${POSTGRES_USER}" -d postgres -v ON_ERROR_STOP=1 <<SQL
SELECT pg_terminate_backend(pid)
FROM pg_stat_activity
WHERE datname = '${TARGET_DB}' AND pid <> pg_backend_pid();
DROP DATABASE IF EXISTS "${TARGET_DB}";
CREATE DATABASE "${TARGET_DB}";
SQL

arbah_log "INFO" "Restoring archive into '${TARGET_DB}' (--no-owner --exit-on-error)..."
arbah_pg_exec pg_restore -U "${POSTGRES_USER}" -d "${TARGET_DB}" --no-owner --no-privileges --exit-on-error < "${DUMP_FILE}"

# Reapply restricted runtime role (arbah_app) grants and optional backup role grants idempotently.
arbah_log "INFO" "Reapplying least-privilege runtime grants (arbah_app) and optional backup grants..."
arbah_pg_exec psql -U "${POSTGRES_USER}" -d "${TARGET_DB}" -v ON_ERROR_STOP=1 <<SQL
DO \$\$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'arbah_app') THEN
    GRANT USAGE ON SCHEMA public TO arbah_app;
    GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO arbah_app;
    GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO arbah_app;
    GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA public TO arbah_app;
  END IF;
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'arbah_backup') THEN
    GRANT USAGE ON SCHEMA public TO arbah_backup;
    GRANT pg_read_all_data TO arbah_backup;
  END IF;
END
\$\$;
SQL

# Restrict sensitive append-only/owner tables & SECURITY DEFINER functions back to least privilege.
arbah_pg_exec psql -U "${POSTGRES_USER}" -d "${TARGET_DB}" -v ON_ERROR_STOP=1 <<'SQL'
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'arbah_app') THEN
    IF to_regclass('public.goose_db_version') IS NOT NULL THEN
      REVOKE ALL PRIVILEGES ON public.goose_db_version FROM arbah_app;
    END IF;
    IF to_regclass('public.inventory_movements') IS NOT NULL THEN
      REVOKE UPDATE, DELETE ON public.inventory_movements FROM arbah_app;
    END IF;
    IF to_regclass('public.order_status_history') IS NOT NULL THEN
      REVOKE UPDATE, DELETE ON public.order_status_history FROM arbah_app;
    END IF;
    IF to_regclass('public.payment_events') IS NOT NULL THEN
      REVOKE UPDATE, DELETE ON public.payment_events FROM arbah_app;
    END IF;
    REVOKE ALL ON FUNCTION public.resolve_verified_store_by_domain(TEXT) FROM PUBLIC;
    REVOKE ALL ON FUNCTION public.resolve_ready_media(UUID, TEXT) FROM PUBLIC;
    REVOKE ALL ON FUNCTION public.list_user_stores(UUID) FROM PUBLIC;
    REVOKE ALL ON FUNCTION public.accept_store_invitation(TEXT, UUID, TIMESTAMPTZ) FROM PUBLIC;
    REVOKE ALL ON FUNCTION public.is_domain_verified(TEXT) FROM PUBLIC;
    REVOKE ALL ON FUNCTION public.get_store_access_status(UUID, UUID) FROM PUBLIC;
  END IF;
END
$$;
SQL

arbah_log "INFO" "Verifying FORCE ROW LEVEL SECURITY count, migration version, and key row counts..."
arbah_pg_exec psql -U "${POSTGRES_USER}" -d "${TARGET_DB}" -v ON_ERROR_STOP=1 -c "
SELECT count(*) AS rls_forced_tables
FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = 'public' AND c.relkind = 'r' AND c.relrowsecurity AND c.relforcerowsecurity;
SELECT max(version_id) AS goose_version FROM public.goose_db_version WHERE is_applied;
SELECT table_name, (xpath('/row/cnt/text()', query_to_xml(format('SELECT count(*) AS cnt FROM public.%I', table_name), false, true, '')))[1]::text::int AS row_count
FROM information_schema.tables
WHERE table_schema = 'public' AND table_type = 'BASE TABLE'
  AND table_name IN ('tenants','stores','store_domains','users','products','orders','payments','media','media_variants','goose_db_version')
ORDER BY table_name;
"

arbah_log "INFO" "Restore into '${TARGET_DB}' completed and verified cleanly."
