#!/usr/bin/env bash
set -euo pipefail

# Automated end-to-end backup, restore, RLS isolation, media checksum, failure-path,
# retention, and S3-compatible Restic repository integration tests.
#
# Runs entirely against isolated temporary infrastructure (zero paid accounts needed).
# Expected env vars (provided by CI or local isolated test harness):
#   POSTGRES_HOST, POSTGRES_PORT, POSTGRES_DB, POSTGRES_USER, POSTGRES_PASSWORD
#   DB_APP_USER, DB_APP_PASSWORD, DB_BACKUP_USER, DB_BACKUP_PASSWORD
#   S3_ENDPOINT, S3_ACCESS_KEY_ID, S3_SECRET_ACCESS_KEY (isolated MinIO)
#   MINIO_BACKUP_BUCKET (optional, defaults to arbah-restic-test-backups)

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PROJECT_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"

TEST_ROOT="$(mktemp -d "${TMPDIR:-/tmp}/arbah-dr-test.XXXXXX")"
chmod 700 "${TEST_ROOT}"
cleanup() {
  rm -rf "${TEST_ROOT}"
}
trap cleanup EXIT INT TERM

PASS_COUNT=0
assert_ok() {
  local desc="$1"
  shift
  if "$@"; then
    echo "PASS: ${desc}"
    PASS_COUNT=$((PASS_COUNT + 1))
  else
    echo "FAIL: ${desc}" >&2
    exit 1
  fi
}

assert_fails() {
  local desc="$1"
  shift
  if "$@" >/dev/null 2>&1; then
    echo "FAIL (expected nonzero exit): ${desc}" >&2
    exit 1
  else
    echo "PASS (rejected as expected): ${desc}"
    PASS_COUNT=$((PASS_COUNT + 1))
  fi
}

# Common test configuration
export BACKUP_ENABLED="true"
export BACKUP_ALLOW_LOCAL_REPO="true"
export BACKUP_AUTO_INIT_REPO="true"
export BACKUP_PG_MODE="direct"
export TMPDIR="${TEST_ROOT}/tmp"
mkdir -p "${TMPDIR}"
chmod 700 "${TMPDIR}"
export BACKUP_STATUS_DIR="${TEST_ROOT}/status"
export BACKUP_LOCK_FILE="${TEST_ROOT}/backup.lock"
export BACKUP_PASSWORD_FILE="${TEST_ROOT}/restic-password"
export BACKUP_REPOSITORY="${TEST_ROOT}/restic-repo"
export BACKUP_CHECK_READ_DATA_SUBSET="100%"
export BACKUP_RETENTION_DAILY="7"
export BACKUP_RETENTION_WEEKLY="4"
export BACKUP_RETENTION_MONTHLY="12"
export BACKUP_HOST_TAG="arbah-dr-ci"
mkdir -p "${BACKUP_STATUS_DIR}"
chmod 700 "${BACKUP_STATUS_DIR}"

printf '%s\n' "ci-test-restic-strong-passphrase-value" > "${BACKUP_PASSWORD_FILE}"
chmod 600 "${BACKUP_PASSWORD_FILE}"

: "${POSTGRES_HOST:=127.0.0.1}"
: "${POSTGRES_PORT:=5432}"
: "${POSTGRES_DB:=arbah_test}"
: "${POSTGRES_USER:=arbah_test_user}"
: "${POSTGRES_PASSWORD:=ci_migrator_password}"
: "${DB_APP_USER:=arbah_test_app}"
: "${DB_APP_PASSWORD:=ci_app_password}"
: "${DB_BACKUP_USER:=arbah_test_backup}"
: "${DB_BACKUP_PASSWORD:=ci_backup_password}"
export POSTGRES_HOST POSTGRES_PORT POSTGRES_DB POSTGRES_USER POSTGRES_PASSWORD
export DB_APP_USER DB_APP_PASSWORD DB_BACKUP_USER DB_BACKUP_PASSWORD

echo "=== 1. Provision dedicated read-only BYPASSRLS backup role ==="
PGPASSWORD="${POSTGRES_PASSWORD}" APP_DB_USER="${DB_APP_USER}" \
  psql -h "${POSTGRES_HOST}" -p "${POSTGRES_PORT}" -U "${POSTGRES_USER}" -d "${POSTGRES_DB}" -v ON_ERROR_STOP=1 >/dev/null <<'SQL'
SELECT 1;
SQL
PGPASSWORD="${POSTGRES_PASSWORD}" APP_DB_USER="${DB_APP_USER}" \
  bash -c 'export PGHOST="$1" PGPORT="$2" PGPASSWORD="$3"; shift 3; "$@"' _ \
  "${POSTGRES_HOST}" "${POSTGRES_PORT}" "${POSTGRES_PASSWORD}" \
  "${PROJECT_ROOT}/infra/postgres/init-backup-role.sh"

# Verify backup role is NOSUPERUSER, BYPASSRLS, and strictly read-only.
ROLE_FLAGS="$(PGPASSWORD="${POSTGRES_PASSWORD}" psql -h "${POSTGRES_HOST}" -p "${POSTGRES_PORT}" -U "${POSTGRES_USER}" -d "${POSTGRES_DB}" -tAc "SELECT rolsuper::text || ',' || rolbypassrls::text FROM pg_roles WHERE rolname = '${DB_BACKUP_USER}'")"
assert_ok "backup role is NOSUPERUSER + BYPASSRLS" test "${ROLE_FLAGS}" = "false,true"

APP_FLAGS="$(PGPASSWORD="${POSTGRES_PASSWORD}" psql -h "${POSTGRES_HOST}" -p "${POSTGRES_PORT}" -U "${POSTGRES_USER}" -d "${POSTGRES_DB}" -tAc "SELECT rolsuper::text || ',' || rolbypassrls::text FROM pg_roles WHERE rolname = '${DB_APP_USER}'")"
assert_ok "runtime role stays NOSUPERUSER + NOBYPASSRLS" test "${APP_FLAGS}" = "false,false"

assert_fails "backup role cannot INSERT into tenants" \
  env PGPASSWORD="${DB_BACKUP_PASSWORD}" psql -h "${POSTGRES_HOST}" -p "${POSTGRES_PORT}" -U "${DB_BACKUP_USER}" -d "${POSTGRES_DB}" -v ON_ERROR_STOP=1 \
  -c "INSERT INTO public.tenants (name, slug, status) VALUES ('Hack', 'hack-dr', 'active')"

echo "=== 2. Seed two isolated tenants (tenants, stores, products, orders, media) ==="
TENANT_A="11111111-aaaa-4111-8111-111111111111"
TENANT_B="22222222-bbbb-4222-8222-222222222222"
STORE_A="11111111-aaaa-4111-8111-222222222222"
STORE_B="22222222-bbbb-4222-8222-222222222222"
USER_A="11111111-aaaa-4111-8111-333333333333"
USER_B="22222222-bbbb-4222-8222-333333333333"
PROD_A="11111111-aaaa-4111-8111-444444444444"
PROD_B="22222222-bbbb-4222-8222-444444444444"
MEDIA_A="11111111-aaaa-4111-8111-555555555555"
MEDIA_B="22222222-bbbb-4222-8222-555555555555"
CART_A="11111111-aaaa-4111-8111-666666666666"
CART_B="22222222-bbbb-4222-8222-666666666666"
ORDER_A="11111111-aaaa-4111-8111-777777777777"
ORDER_B="22222222-bbbb-4222-8222-777777777777"

PGPASSWORD="${POSTGRES_PASSWORD}" psql -h "${POSTGRES_HOST}" -p "${POSTGRES_PORT}" -U "${POSTGRES_USER}" -d "${POSTGRES_DB}" -v ON_ERROR_STOP=1 >/dev/null <<SQL
INSERT INTO public.tenants (id, name, slug, status) VALUES
  ('${TENANT_A}', 'DR Tenant Alpha', 'dr-alpha', 'active'),
  ('${TENANT_B}', 'DR Tenant Beta',  'dr-beta',  'active')
ON CONFLICT (id) DO NOTHING;

INSERT INTO public.users (id, email, name) VALUES
  ('${USER_A}', 'dr-alpha@example.test', 'Alpha Owner'),
  ('${USER_B}', 'dr-beta@example.test',  'Beta Owner')
ON CONFLICT (id) DO NOTHING;

INSERT INTO public.stores (id, tenant_id, name, slug, status, currency_code, time_zone) VALUES
  ('${STORE_A}', '${TENANT_A}', 'Alpha Store', 'alpha', 'active', 'TND', 'Africa/Tunis'),
  ('${STORE_B}', '${TENANT_B}', 'Beta Store',  'beta',  'active', 'TND', 'Africa/Tunis')
ON CONFLICT (id) DO NOTHING;

INSERT INTO public.products (id, tenant_id, store_id, name, slug, status, product_type, sku, price, currency_code) VALUES
  ('${PROD_A}', '${TENANT_A}', '${STORE_A}', 'Alpha Helmet', 'alpha-helmet', 'active', 'simple', 'ALPHA-H1', 120.00, 'TND'),
  ('${PROD_B}', '${TENANT_B}', '${STORE_B}', 'Beta Jacket',  'beta-jacket',  'active', 'simple', 'BETA-J1',  250.00, 'TND')
ON CONFLICT (id) DO NOTHING;

INSERT INTO public.media (id, tenant_id, store_id, object_key, original_filename, mime_type, file_size_bytes, width, height, alt_text, upload_status, created_by, expires_at, verified_sha256) VALUES
  ('${MEDIA_A}', '${TENANT_A}', '${STORE_A}', 'tenants/${TENANT_A}/stores/${STORE_A}/media/${MEDIA_A}-promo1.png', 'alpha.png', 'image/png', 1024, 800, 600, 'Alpha img', 'ready', '${USER_A}', NOW() + interval '1 day', repeat('a', 64)),
  ('${MEDIA_B}', '${TENANT_B}', '${STORE_B}', 'tenants/${TENANT_B}/stores/${STORE_B}/media/${MEDIA_B}-promo2.png', 'beta.png',  'image/png', 2048, 800, 600, 'Beta img',  'ready', '${USER_B}', NOW() + interval '1 day', repeat('b', 64))
ON CONFLICT (id) DO NOTHING;

INSERT INTO public.carts (id, tenant_id, store_id, token_hash, status, currency_code, expires_at) VALUES
  ('${CART_A}', '${TENANT_A}', '${STORE_A}', repeat('1', 64), 'converted', 'TND', NOW() + interval '1 day'),
  ('${CART_B}', '${TENANT_B}', '${STORE_B}', repeat('2', 64), 'converted', 'TND', NOW() + interval '1 day')
ON CONFLICT (id) DO NOTHING;

INSERT INTO public.orders (id, tenant_id, store_id, cart_id, order_number, guest_access_token_hash, customer_name, customer_email, currency_code, subtotal, grand_total, order_status, payment_status, fulfillment_status) VALUES
  ('${ORDER_A}', '${TENANT_A}', '${STORE_A}', '${CART_A}', 'DR-A-0001', repeat('3', 64), 'Amine', 'amine@example.test', 'TND', 120.00, 120.00, 'pending', 'unpaid', 'unfulfilled'),
  ('${ORDER_B}', '${TENANT_B}', '${STORE_B}', '${CART_B}', 'DR-B-0001', repeat('4', 64), 'Salma', 'salma@example.test', 'TND', 250.00, 250.00, 'pending', 'unpaid', 'unfulfilled')
ON CONFLICT (id) DO NOTHING;
SQL

echo "=== 3. PostgreSQL encrypted backup & isolated restore + FORCE RLS verification ==="
assert_ok "backup-postgres.sh succeeds with DB_BACKUP_USER" "${SCRIPT_DIR}/backup-postgres.sh"

# Ensure no plaintext .dump files linger in TMPDIR.
LEFTOVER_DUMPS="$({ find "${TMPDIR}" -maxdepth 3 -name "arbah_${POSTGRES_DB}_*.dump" 2>/dev/null || true; } | wc -l | tr -d ' ')"
assert_ok "zero plaintext dumps left on disk" test "${LEFTOVER_DUMPS}" -eq 0

RESTORE_DB="arbah_restore_drill"
assert_ok "restore-postgres.sh restores into isolated DB" "${SCRIPT_DIR}/restore-postgres.sh" "latest" "${RESTORE_DB}"

# Verify BOTH tenants' records are present in restored DB (proves BYPASSRLS backup worked!).
for tbl in tenants stores products orders media; do
  cnt="$(PGPASSWORD="${POSTGRES_PASSWORD}" psql -h "${POSTGRES_HOST}" -p "${POSTGRES_PORT}" -U "${POSTGRES_USER}" -d "${RESTORE_DB}" -tAc "SELECT count(*) FROM public.${tbl} WHERE id IN ('${TENANT_A}','${TENANT_B}','${STORE_A}','${STORE_B}','${PROD_A}','${PROD_B}','${ORDER_A}','${ORDER_B}','${MEDIA_A}','${MEDIA_B}')")"
  assert_ok "restored ${tbl} contains BOTH tenants' rows (${cnt})" test "${cnt}" -eq 2
done

# Verify restored runtime role (arbah_app / DB_APP_USER) STILL enforces FORCE RLS!
NO_CTX_CNT="$(PGPASSWORD="${DB_APP_PASSWORD}" psql -h "${POSTGRES_HOST}" -p "${POSTGRES_PORT}" -U "${DB_APP_USER}" -d "${RESTORE_DB}" -tAc "SELECT count(*) FROM public.orders")"
assert_ok "restored DB fails closed (0 rows without tenant context)" test "${NO_CTX_CNT}" -eq 0

TENANT_A_ONLY="$(PGPASSWORD="${DB_APP_PASSWORD}" psql -h "${POSTGRES_HOST}" -p "${POSTGRES_PORT}" -U "${DB_APP_USER}" -d "${RESTORE_DB}" -v ON_ERROR_STOP=1 -tAc "BEGIN; SELECT set_config('app.current_tenant_id', '${TENANT_A}', true); SELECT count(*) FROM public.orders; COMMIT;" | grep -E '^[0-9]+$' | tail -n1)"
assert_ok "restored DB isolates Tenant A under runtime role" test "${TENANT_A_ONLY}" -eq 1

assert_fails "restored DB keeps goose_db_version inaccessible to runtime role" \
  env PGPASSWORD="${DB_APP_PASSWORD}" psql -h "${POSTGRES_HOST}" -p "${POSTGRES_PORT}" -U "${DB_APP_USER}" -d "${RESTORE_DB}" -v ON_ERROR_STOP=1 -c "SELECT * FROM public.goose_db_version"

assert_fails "restored DB keeps inventory_movements append-only for runtime role" \
  env PGPASSWORD="${DB_APP_PASSWORD}" psql -h "${POSTGRES_HOST}" -p "${POSTGRES_PORT}" -U "${DB_APP_USER}" -d "${RESTORE_DB}" -v ON_ERROR_STOP=1 -c "DELETE FROM public.inventory_movements"

# Drop temporary restored DB cleanly.
PGPASSWORD="${POSTGRES_PASSWORD}" psql -h "${POSTGRES_HOST}" -p "${POSTGRES_PORT}" -U "${POSTGRES_USER}" -d postgres -v ON_ERROR_STOP=1 -c "DROP DATABASE IF EXISTS \"${RESTORE_DB}\";" >/dev/null

echo "=== 4. Media backup & restore test (isolated MinIO S3 mirror + staging exclusion + checksums) ==="
MEDIA_SRC_DIR="${TEST_ROOT}/media-src"
mkdir -p "${MEDIA_SRC_DIR}/tenants/${TENANT_A}/stores/${STORE_A}/media/variants" "${MEDIA_SRC_DIR}/staging/tenants/${TENANT_A}"
dd if=/dev/urandom bs=1024 count=4 of="${MEDIA_SRC_DIR}/tenants/${TENANT_A}/stores/${STORE_A}/media/${MEDIA_A}-promo1.png" 2>/dev/null
dd if=/dev/urandom bs=512 count=3 of="${MEDIA_SRC_DIR}/tenants/${TENANT_A}/stores/${STORE_A}/media/variants/medium.webp" 2>/dev/null
printf 'unverified-temp-upload' > "${MEDIA_SRC_DIR}/staging/tenants/${TENANT_A}/abandoned.png"

ORIG_SUM="$(sha256sum "${MEDIA_SRC_DIR}/tenants/${TENANT_A}/stores/${STORE_A}/media/${MEDIA_A}-promo1.png" | awk '{print $1}')"
WEBP_SUM="$(sha256sum "${MEDIA_SRC_DIR}/tenants/${TENANT_A}/stores/${STORE_A}/media/variants/medium.webp" | awk '{print $1}')"

if [ -n "${S3_ENDPOINT:-}" ] && command -v mc >/dev/null 2>&1; then
  MC_TEST_CFG="${TEST_ROOT}/mc"
  mkdir -p "${MC_TEST_CFG}"
  SRC_BUCKET="arbah-dr-media-src"
  DST_BUCKET="arbah-dr-media-restored"
  mc --config-dir "${MC_TEST_CFG}" alias set testminio "${S3_ENDPOINT}" "${S3_ACCESS_KEY_ID}" "${S3_SECRET_ACCESS_KEY}" --api S3v4 >/dev/null
  mc --config-dir "${MC_TEST_CFG}" mb --ignore-existing "testminio/${SRC_BUCKET}" >/dev/null
  mc --config-dir "${MC_TEST_CFG}" anonymous set none "testminio/${SRC_BUCKET}" >/dev/null
  mc --config-dir "${MC_TEST_CFG}" mirror "${MEDIA_SRC_DIR}" "testminio/${SRC_BUCKET}" >/dev/null

  assert_ok "backup-media.sh succeeds from isolated MinIO S3 bucket" \
    env S3_BUCKET="${SRC_BUCKET}" "${SCRIPT_DIR}/backup-media.sh"

  # Verify partial MINIO_BACKUP_USER configuration fails closed instead of falling back to app creds.
  assert_fails "backup-media.sh rejects partial MINIO_BACKUP_USER without password" \
    env S3_BUCKET="${SRC_BUCKET}" MINIO_BACKUP_USER="partial_backup_user" MINIO_BACKUP_PASSWORD="" "${SCRIPT_DIR}/backup-media.sh"

  # Verify least-privilege init-minio.sh creates distinct read-only backup identity that can
  # read tenants/ only and cannot read staging/, write, or delete.
  DR_APP_USER="arbah_dr_app_user"
  DR_APP_PASS="arbah_dr_app_secret_1234"
  DR_BACKUP_USER="arbah_dr_backup_user"
  DR_BACKUP_PASS="arbah_dr_backup_secret_1234"
  assert_ok "init-minio.sh provisions least-privilege app and backup identities" \
    env MINIO_ENDPOINT="${S3_ENDPOINT}" MINIO_ROOT_USER="${S3_ACCESS_KEY_ID}" MINIO_ROOT_PASSWORD="${S3_SECRET_ACCESS_KEY}" \
      S3_BUCKET="${SRC_BUCKET}" S3_ACCESS_KEY_ID="${DR_APP_USER}" S3_SECRET_ACCESS_KEY="${DR_APP_PASS}" \
      MINIO_BACKUP_USER="${DR_BACKUP_USER}" MINIO_BACKUP_PASSWORD="${DR_BACKUP_PASS}" \
      sh "${SCRIPT_DIR}/../minio/init-minio.sh"
  assert_ok "backup-media.sh succeeds using dedicated read-only MINIO_BACKUP_USER" \
    env S3_BUCKET="${SRC_BUCKET}" MINIO_BACKUP_USER="${DR_BACKUP_USER}" MINIO_BACKUP_PASSWORD="${DR_BACKUP_PASS}" \
      S3_ACCESS_KEY_ID="" S3_SECRET_ACCESS_KEY="" "${SCRIPT_DIR}/backup-media.sh"
  mc --config-dir "${MC_TEST_CFG}" alias set testbackup "${S3_ENDPOINT}" "${DR_BACKUP_USER}" "${DR_BACKUP_PASS}" --api S3v4 >/dev/null
  assert_fails "backup identity cannot read staging/" \
    mc --config-dir "${MC_TEST_CFG}" cat "testbackup/${SRC_BUCKET}/staging/tenants/${TENANT_A}/abandoned.png"
  assert_fails "backup identity cannot upload to tenants/" \
    mc --config-dir "${MC_TEST_CFG}" cp "${MEDIA_SRC_DIR}/staging/tenants/${TENANT_A}/abandoned.png" "testbackup/${SRC_BUCKET}/tenants/${TENANT_A}/should-fail.png"
  assert_fails "backup identity cannot delete finalized object" \
    mc --config-dir "${MC_TEST_CFG}" rm "testbackup/${SRC_BUCKET}/tenants/${TENANT_A}/stores/${STORE_A}/media/${MEDIA_A}-promo1.png"

  MEDIA_RESTORE_DIR="${TEST_ROOT}/media-restored"
  assert_ok "restore-media.sh restores & uploads into fresh S3 bucket" \
    env S3_BUCKET="${DST_BUCKET}" "${SCRIPT_DIR}/restore-media.sh" "latest" "${MEDIA_RESTORE_DIR}" --upload-to-s3
else
  assert_ok "backup-media.sh succeeds from local source dir" \
    env MEDIA_BACKUP_SOURCE_DIR="${MEDIA_SRC_DIR}" "${SCRIPT_DIR}/backup-media.sh"

  MEDIA_RESTORE_DIR="${TEST_ROOT}/media-restored"
  assert_ok "restore-media.sh restores finalized media" \
    "${SCRIPT_DIR}/restore-media.sh" "latest" "${MEDIA_RESTORE_DIR}"
fi

RESTORED_ORIG_SUM="$(sha256sum "${MEDIA_RESTORE_DIR}/tenants/${TENANT_A}/stores/${STORE_A}/media/${MEDIA_A}-promo1.png" | awk '{print $1}')"
RESTORED_WEBP_SUM="$(sha256sum "${MEDIA_RESTORE_DIR}/tenants/${TENANT_A}/stores/${STORE_A}/media/variants/medium.webp" | awk '{print $1}')"
assert_ok "restored original image SHA-256 matches" test "${ORIG_SUM}" = "${RESTORED_ORIG_SUM}"
assert_ok "restored WebP variant SHA-256 matches" test "${WEBP_SUM}" = "${RESTORED_WEBP_SUM}"
assert_ok "staging/ temp upload excluded from backup/restore" test ! -e "${MEDIA_RESTORE_DIR}/staging"

echo "=== 5. Config backup & exclusion test ==="
FAKE_ROOT="${TEST_ROOT}/fake-project"
mkdir -p "${FAKE_ROOT}/infra/caddy" "${FAKE_ROOT}/.git" "${FAKE_ROOT}/node_modules/pkg" "${FAKE_ROOT}/services/api/tmp"
printf 'services: {}\n' > "${FAKE_ROOT}/compose.yaml"
printf 'services: {}\n' > "${FAKE_ROOT}/compose.prod.yaml"
printf 'example.com {}\n' > "${FAKE_ROOT}/infra/caddy/Caddyfile"
printf 'SECRET=do-not-backup\n' > "${FAKE_ROOT}/.env.production"
printf 'DEMO_PW=do-not-backup\n' > "${FAKE_ROOT}/services/api/tmp/moto-demo-credentials.local"
printf 'ref: refs/heads/main\n' > "${FAKE_ROOT}/.git/HEAD"
printf 'module.exports = {}\n' > "${FAKE_ROOT}/node_modules/pkg/index.js"

assert_ok "backup-config.sh succeeds" env ARBAH_PROJECT_ROOT="${FAKE_ROOT}" "${SCRIPT_DIR}/backup-config.sh"
CFG_RESTORE_DIR="${TEST_ROOT}/config-restored"
assert_ok "restore-config.sh restores config snapshot" "${SCRIPT_DIR}/restore-config.sh" "latest" "${CFG_RESTORE_DIR}"
assert_ok "config snapshot includes compose.yaml & Caddyfile" test -f "${CFG_RESTORE_DIR}/compose.yaml" -a -f "${CFG_RESTORE_DIR}/infra/caddy/Caddyfile"
assert_ok "config snapshot excludes .env.production" test ! -e "${CFG_RESTORE_DIR}/.env.production"
assert_ok "config snapshot excludes moto-demo-credentials.local" test ! -e "${CFG_RESTORE_DIR}/services/api/tmp/moto-demo-credentials.local"
assert_ok "config snapshot excludes .git and node_modules" test ! -e "${CFG_RESTORE_DIR}/.git" -a ! -e "${CFG_RESTORE_DIR}/node_modules"

echo "=== 6. Integrity check, retention prune, list, and status monitoring ==="
assert_ok "check-backup.sh succeeds (100% read-data)" "${SCRIPT_DIR}/check-backup.sh"
assert_ok "list-backups.sh lists snapshots" "${SCRIPT_DIR}/list-backups.sh" --tag postgres
assert_ok "prune-backups.sh --dry-run succeeds" "${SCRIPT_DIR}/prune-backups.sh" --dry-run
assert_ok "prune-backups.sh preserves all 3 datasets" "${SCRIPT_DIR}/prune-backups.sh"
for ds_tag in postgres media config; do
  sc="$(BACKUP_REPOSITORY="${BACKUP_REPOSITORY}" BACKUP_PASSWORD_FILE="${BACKUP_PASSWORD_FILE}" "${SCRIPT_DIR}/list-backups.sh" --tag "${ds_tag}" --json | grep -o '"short_id"' | wc -l | tr -d ' ')"
  assert_ok "retention kept >=1 '${ds_tag}' snapshot (${sc})" test "${sc}" -ge 1
done
assert_ok "backup-status.sh exits 0 when all datasets healthy" "${SCRIPT_DIR}/backup-status.sh" --json
assert_ok "Prometheus textfile metrics written" grep -q "arbah_backup_last_success_timestamp_seconds" "${BACKUP_STATUS_DIR}/arbah_backup.prom"

echo "=== 7. Failure-path tests (all MUST fail safely without leaking secrets) ==="
assert_fails "missing password file rejected" env BACKUP_PASSWORD_FILE="${TEST_ROOT}/nonexistent-pw" "${SCRIPT_DIR}/list-backups.sh"

WRONG_PW="${TEST_ROOT}/wrong-pw"
printf '%s\n' "totally-wrong-password" > "${WRONG_PW}"
chmod 600 "${WRONG_PW}"
assert_fails "wrong encryption password rejected" env BACKUP_AUTO_INIT_REPO="false" BACKUP_PASSWORD_FILE="${WRONG_PW}" "${SCRIPT_DIR}/list-backups.sh"
assert_fails "unreachable/invalid S3 destination rejected" env BACKUP_TIMEOUT_SECONDS="10" BACKUP_AUTO_INIT_REPO="false" BACKUP_REPOSITORY="s3:http://127.0.0.1:1/unreachable-bucket" BACKUP_AWS_ACCESS_KEY_ID="bad" BACKUP_AWS_SECRET_ACCESS_KEY="bad" "${SCRIPT_DIR}/list-backups.sh"
assert_fails "local repo refused without BACKUP_ALLOW_LOCAL_REPO=true" env BACKUP_ALLOW_LOCAL_REPO="false" "${SCRIPT_DIR}/list-backups.sh"
assert_fails "failed pg_dump exits nonzero & records failure" env DB_BACKUP_PASSWORD="wrong-db-password" "${SCRIPT_DIR}/backup-postgres.sh"
assert_fails "backup-status.sh exits nonzero after failed postgres backup" "${SCRIPT_DIR}/backup-status.sh"
assert_fails "restore into active POSTGRES_DB refused without confirmation" "${SCRIPT_DIR}/restore-postgres.sh" "latest" "${POSTGRES_DB}"
assert_fails "restore missing snapshot ID rejected" "${SCRIPT_DIR}/restore-postgres.sh" "deadbeef" "arbah_missing_snap"
assert_fails "restore-media rejects / path" "${SCRIPT_DIR}/restore-media.sh" "latest" "/"
assert_fails "restore-media rejects relative traversal path" "${SCRIPT_DIR}/restore-media.sh" "latest" "../escape"
assert_fails "restore-media rejects /etc path" "${SCRIPT_DIR}/restore-media.sh" "latest" "/etc"

# Concurrent backup lock test (flock).
if command -v flock >/dev/null 2>&1; then
  (
    exec 9>"${BACKUP_LOCK_FILE}"
    flock -x 9
    sleep 2
  ) &
  LOCK_PID=$!
  sleep 0.3
  assert_fails "concurrent overlapping backup rejected by lock" "${SCRIPT_DIR}/backup-config.sh"
  wait "${LOCK_PID}"
fi

echo "=== 8. S3-compatible external Restic repository test (MinIO) ==="
if [ -n "${S3_ENDPOINT:-}" ] && command -v mc >/dev/null 2>&1; then
  BACKUP_BUCKET="${MINIO_BACKUP_BUCKET:-arbah-restic-test-backups}"
  MC_TEST_CFG="${TEST_ROOT}/mc"
  mkdir -p "${MC_TEST_CFG}"
  mc --config-dir "${MC_TEST_CFG}" alias set testminio "${S3_ENDPOINT}" "${S3_ACCESS_KEY_ID}" "${S3_SECRET_ACCESS_KEY}" --api S3v4 >/dev/null
  mc --config-dir "${MC_TEST_CFG}" mb --ignore-existing "testminio/${BACKUP_BUCKET}" >/dev/null
  mc --config-dir "${MC_TEST_CFG}" anonymous set none "testminio/${BACKUP_BUCKET}" >/dev/null

  assert_ok "S3-backed Restic config backup succeeds" \
    env BACKUP_STORAGE_BACKEND="s3" \
        BACKUP_REPOSITORY="s3:${S3_ENDPOINT}/${BACKUP_BUCKET}" \
        BACKUP_AWS_ACCESS_KEY_ID="${S3_ACCESS_KEY_ID}" \
        BACKUP_AWS_SECRET_ACCESS_KEY="${S3_SECRET_ACCESS_KEY}" \
        ARBAH_PROJECT_ROOT="${FAKE_ROOT}" \
        "${SCRIPT_DIR}/backup-config.sh"

  assert_ok "S3-backed Restic check succeeds" \
    env BACKUP_STORAGE_BACKEND="s3" \
        BACKUP_REPOSITORY="s3:${S3_ENDPOINT}/${BACKUP_BUCKET}" \
        BACKUP_AWS_ACCESS_KEY_ID="${S3_ACCESS_KEY_ID}" \
        BACKUP_AWS_SECRET_ACCESS_KEY="${S3_SECRET_ACCESS_KEY}" \
        "${SCRIPT_DIR}/check-backup.sh"
fi

echo ""
echo "ALL ${PASS_COUNT} BACKUP & DISASTER RECOVERY TESTS PASSED!"
