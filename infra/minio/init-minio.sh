#!/bin/sh
set -eu

# Idempotent least-privilege MinIO initializer for Arbah self-hosted media storage.
# Runs ONLY inside the one-shot `minio-init` container with root credentials.
# Application containers (`api`, `worker`) receive ONLY the scoped app identity
# (S3_ACCESS_KEY_ID / S3_SECRET_ACCESS_KEY) — never MINIO_ROOT_USER / MINIO_ROOT_PASSWORD.
#
# Never prints passwords, secret keys, or tokens to stdout/stderr.

: "${MINIO_ROOT_USER:?MINIO_ROOT_USER must be set}"
: "${MINIO_ROOT_PASSWORD:?MINIO_ROOT_PASSWORD must be set}"
: "${S3_BUCKET:?S3_BUCKET must be set}"
: "${S3_ACCESS_KEY_ID:?S3_ACCESS_KEY_ID must be set}"
: "${S3_SECRET_ACCESS_KEY:?S3_SECRET_ACCESS_KEY must be set}"

MINIO_ENDPOINT="${MINIO_ENDPOINT:-http://minio:9000}"
MC_CFG="/tmp/mc"

# Validate bucket name (S3 naming rules, prevents policy JSON injection).
case "${S3_BUCKET}" in
  *[!a-z0-9.-]*|""|.*|*.|-*|*-)
    echo "init-minio: S3_BUCKET contains invalid characters" >&2
    exit 1
    ;;
esac
if [ "${#S3_BUCKET}" -lt 3 ] || [ "${#S3_BUCKET}" -gt 63 ]; then
  echo "init-minio: S3_BUCKET length must be between 3 and 63" >&2
  exit 1
fi

# Prevent reusing MinIO root credentials as application credentials.
if [ "${S3_ACCESS_KEY_ID}" = "${MINIO_ROOT_USER}" ]; then
  echo "init-minio: S3_ACCESS_KEY_ID must be distinct from MINIO_ROOT_USER (least privilege required)" >&2
  exit 1
fi
if [ "${#S3_SECRET_ACCESS_KEY}" -lt 8 ]; then
  echo "init-minio: S3_SECRET_ACCESS_KEY must be at least 8 characters" >&2
  exit 1
fi

# Validate optional backup identity if configured.
HAS_BACKUP_USER="false"
if [ -n "${MINIO_BACKUP_USER:-}" ] || [ -n "${MINIO_BACKUP_PASSWORD:-}" ]; then
  : "${MINIO_BACKUP_USER:?MINIO_BACKUP_USER must be set when MINIO_BACKUP_PASSWORD is set}"
  : "${MINIO_BACKUP_PASSWORD:?MINIO_BACKUP_PASSWORD must be set when MINIO_BACKUP_USER is set}"
  if [ "${MINIO_BACKUP_USER}" = "${MINIO_ROOT_USER}" ] || [ "${MINIO_BACKUP_USER}" = "${S3_ACCESS_KEY_ID}" ]; then
    echo "init-minio: MINIO_BACKUP_USER must be distinct from root and app identities" >&2
    exit 1
  fi
  if [ "${#MINIO_BACKUP_PASSWORD}" -lt 8 ]; then
    echo "init-minio: MINIO_BACKUP_PASSWORD must be at least 8 characters" >&2
    exit 1
  fi
  HAS_BACKUP_USER="true"
fi

rm -rf "${MC_CFG}"
mkdir -p "${MC_CFG}"
chmod 700 "${MC_CFG}"
trap 'rm -rf "${MC_CFG}" /tmp/arbah-app-policy.json /tmp/arbah-backup-policy.json' EXIT INT TERM

mc --config-dir "${MC_CFG}" alias set local "${MINIO_ENDPOINT}" "${MINIO_ROOT_USER}" "${MINIO_ROOT_PASSWORD}" >/dev/null

# 1. Ensure private bucket exists and anonymous access is strictly disabled.
mc --config-dir "${MC_CFG}" mb --ignore-existing "local/${S3_BUCKET}" >/dev/null
mc --config-dir "${MC_CFG}" anonymous set none "local/${S3_BUCKET}" >/dev/null

# 2. Enforce 1-day expiration lifecycle rule on temporary staging/ uploads.
mc --config-dir "${MC_CFG}" ilm rule rm --all --force "local/${S3_BUCKET}" >/dev/null 2>&1 || true
mc --config-dir "${MC_CFG}" ilm rule add --prefix staging/ --expire-days 1 "local/${S3_BUCKET}" >/dev/null

# 3. Create/update least-privilege application policy (NO bucket admin, NO root list, NO policy edits).
cat > /tmp/arbah-app-policy.json <<EOF
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Sid": "ArbahAppBucketLocation",
      "Effect": "Allow",
      "Action": [
        "s3:GetBucketLocation"
      ],
      "Resource": [
        "arn:aws:s3:::${S3_BUCKET}"
      ]
    },
    {
      "Sid": "ArbahAppListScopedPrefixes",
      "Effect": "Allow",
      "Action": [
        "s3:ListBucket"
      ],
      "Resource": [
        "arn:aws:s3:::${S3_BUCKET}"
      ],
      "Condition": {
        "StringLike": {
          "s3:prefix": [
            "staging",
            "staging/*",
            "tenants",
            "tenants/*"
          ]
        }
      }
    },
    {
      "Sid": "ArbahAppObjectReadWriteDelete",
      "Effect": "Allow",
      "Action": [
        "s3:GetObject",
        "s3:PutObject",
        "s3:DeleteObject"
      ],
      "Resource": [
        "arn:aws:s3:::${S3_BUCKET}/staging/*",
        "arn:aws:s3:::${S3_BUCKET}/tenants/*"
      ]
    }
  ]
}
EOF

mc --config-dir "${MC_CFG}" admin policy create local arbah-app-policy /tmp/arbah-app-policy.json >/dev/null

# 4. Provision/rotate dedicated application user and attach ONLY arbah-app-policy.
mc --config-dir "${MC_CFG}" admin user add local "${S3_ACCESS_KEY_ID}" "${S3_SECRET_ACCESS_KEY}" >/dev/null
mc --config-dir "${MC_CFG}" admin user enable local "${S3_ACCESS_KEY_ID}" >/dev/null
mc --config-dir "${MC_CFG}" admin policy attach local arbah-app-policy --user "${S3_ACCESS_KEY_ID}" >/dev/null

# 5. Optional dedicated read-only backup identity (tenants/ only; denies staging/ and writes/deletes).
if [ "${HAS_BACKUP_USER}" = "true" ]; then
  cat > /tmp/arbah-backup-policy.json <<EOF
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Sid": "ArbahBackupBucketLocation",
      "Effect": "Allow",
      "Action": [
        "s3:GetBucketLocation"
      ],
      "Resource": [
        "arn:aws:s3:::${S3_BUCKET}"
      ]
    },
    {
      "Sid": "ArbahBackupListTenantsPrefix",
      "Effect": "Allow",
      "Action": [
        "s3:ListBucket"
      ],
      "Resource": [
        "arn:aws:s3:::${S3_BUCKET}"
      ],
      "Condition": {
        "StringLike": {
          "s3:prefix": [
            "tenants",
            "tenants/*"
          ]
        }
      }
    },
    {
      "Sid": "ArbahBackupReadTenantsOnly",
      "Effect": "Allow",
      "Action": [
        "s3:GetObject"
      ],
      "Resource": [
        "arn:aws:s3:::${S3_BUCKET}/tenants/*"
      ]
    }
  ]
}
EOF
  mc --config-dir "${MC_CFG}" admin policy create local arbah-backup-policy /tmp/arbah-backup-policy.json >/dev/null
  mc --config-dir "${MC_CFG}" admin user add local "${MINIO_BACKUP_USER}" "${MINIO_BACKUP_PASSWORD}" >/dev/null
  mc --config-dir "${MC_CFG}" admin user enable local "${MINIO_BACKUP_USER}" >/dev/null
  mc --config-dir "${MC_CFG}" admin policy attach local arbah-backup-policy --user "${MINIO_BACKUP_USER}" >/dev/null
fi

echo "init-minio: bucket '${S3_BUCKET}' private, staging/ 1d lifecycle set, least-privilege app identity configured."
