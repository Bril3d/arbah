# Arbah Backups, Persistent Media & Operational Architecture

This guide documents how Arbah protects merchant data, product images, and infrastructure configuration on an affordable single Linux VPS **without requiring Cloudflare R2**, Kubernetes, AWS, or a second application server.

> **Important status distinction:** Implementing and testing these scripts against a local or CI Restic repository proves the backup and restore mechanics work. **Real offsite backups are NOT active until you provision an external destination, configure `/etc/arbah/restic-password` and `.env.production`, run `restic init`, and verify a scheduled run succeeds.**

---

## 1. Initial Single-VPS Production Architecture

On one Linux VPS (recommended **4 vCPU / 8 GB RAM / SSD** for early Tunisian merchants):

| Component | Purpose | Persistence | Public Exposure |
| --- | --- | --- | --- |
| **Caddy 2** | TLS termination, HTTPS redirects, `on_demand_tls` for custom merchant domains | `caddy_data`, `caddy_config` | `80/tcp`, `443/tcp`, `443/udp` |
| **Go API** | Modular monolith REST API, media delivery proxy, internal metrics (`:9091`) | Stateless | Via Caddy (`api.example.com`) |
| **Astro Storefront** | Multi-theme SSR storefront + BFF proxy | Stateless | Via Caddy (verified merchant domains) |
| **React Admin** | Merchant dashboard SPA | Stateless | Via Caddy (`admin.example.com`) |
| **PostgreSQL 18** | Primary relational database with `FORCE ROW LEVEL SECURITY` | `postgres_data` named volume | Internal `backend` network only |
| **Self-hosted MinIO** (`selfhosted-media` profile) | Private S3-compatible bucket storing finalized originals + WebP variants | `minio_prod_data` named volume | Internal `backend`/`edge` only (optional HTTPS `staging/` PUT route) |
| **Restic (host systemd timers)** | Encrypted, deduplicated external backups of DB, media, and config | Independent off-VPS destination | Outbound only |

Redis is intentionally omitted until concrete traffic or distributed rate-limiting requirements justify it.

---

## 2. Production Media Strategy (No Cloudflare R2 Required)

Arbah's storage layer (`services/api/internal/platform/storage`) is already 100% provider-independent on top of `aws-sdk-go-v2/service/s3`.

| Environment | `S3_PROVIDER` | `S3_ENDPOINT` | `S3_REGION` | `S3_USE_PATH_STYLE` | Public Delivery |
| --- | --- | --- | --- | --- | --- |
| **Development** | `minio` | `http://minio:9000` | `us-east-1` | `true` | Go API `/api/v1/public/media/:id` |
| **Initial VPS Prod (No R2)** | `minio` | `http://minio:9000` | `us-east-1` | `true` | Go API `MEDIA_PUBLIC_BASE_URL=https://api.example.com` |
| **Future R2** | `r2` | `https://<ACCOUNT_ID>.r2.cloudflarestorage.com` | `auto` | `false` | Go API or CDN custom domain |
| **Future Backblaze B2 / S3** | `s3` | `https://s3.<region>.backblazeb2.com` | `<region>` | `false` | Go API or CDN custom domain |

### Persistent Volumes & Key Layout

- Self-hosted production MinIO stores objects on the Docker named volume `minio_prod_data` (survives container restarts, deployments, image upgrades, and `docker compose down` / `up` — never run `down -v`).
- **Temporary / unverified uploads:** `staging/tenants/{tenantID}/stores/{storeID}/media/{mediaID}{ext}` — blocked from public URL generation, automatically expired by bucket lifecycle rule (`1 day`) and cleaned by `/usr/local/bin/api -cleanup-media`.
- **Finalized immutable assets (backed up):**
  - Originals: `tenants/{tenantID}/stores/{storeID}/media/{mediaID}-{promotionID}{ext}`
  - Optimized WebP variants: `tenants/{tenantID}/stores/{storeID}/media/{mediaID}/variants/{promotionID}/{tier}.webp`
- **Public access & caching:** `GET/HEAD /api/v1/public/media/:id` serves only `ready`, non-`staging/` objects belonging to active stores and active tenants via `public.resolve_ready_media`, returning `Cache-Control: public, max-age=31536000, immutable`, `X-Content-Type-Options: nosniff`, `Cross-Origin-Resource-Policy: cross-origin`, and `ETag`/`304`.
- **Direct browser uploads without exposing MinIO console:** See `infra/caddy/Caddyfile.selfhosted-media.example` for an optional HTTPS route allowing **only** signed `PUT`/`OPTIONS` requests to `/<S3_BUCKET>/staging/*`. MinIO console (`:9001`) is never routed publicly.
- **Demo media:** Set `STOREFRONT_ENABLE_DEMO_MEDIA=false` in production once merchants upload their own imagery. Merchant-owned media always overrides demo media.

### Migrating to Cloudflare R2 Later (Zero Code Changes)

1. Create a private R2 bucket and least-privilege `Object Read & Write` API key.
2. Mirror existing finalized media from MinIO to R2 (`mc mirror --exclude "staging/*" local/arbah-prod-media r2/arbah-prod-media`).
3. Update `S3_PROVIDER`, `S3_ENDPOINT`, `S3_PRESIGN_ENDPOINT`, `S3_REGION`, `S3_USE_PATH_STYLE`, `S3_ACCESS_KEY_ID`, and `S3_SECRET_ACCESS_KEY` in `.env.production`.
4. Recreate `api` (`docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml up -d api`).
5. Verify uploads & public delivery, then optionally stop the `selfhosted-media` profile.

---

## 3. Why External Backups Are Separate from Media Storage

Product-media storage serves live storefront images and is **on the same VPS** in the initial setup. External backups protect against:
- Total VPS disk failure or accidental deletion
- Provider suspension or misconfiguration
- Ransomware or accidental `DELETE` inside MinIO/PostgreSQL
- Broken migrations or operator mistakes

**Always use separate credentials** for `BACKUP_*` vs. `S3_*` product-media storage.

---

## 4. PostgreSQL Backup Role & `FORCE ROW LEVEL SECURITY`

Arbah enforces `FORCE ROW LEVEL SECURITY` on every tenant-owned table. The runtime role (`arbah_app` / `DB_APP_USER`) has `NOSUPERUSER` and `NOBYPASSRLS` and fails closed (returning 0 rows) without transaction-local tenant context.

- Running `pg_dump` as `DB_APP_USER` would **silently omit tenant data**.
- Running `pg_dump` as `POSTGRES_USER` needlessly exposes DDL/superuser credentials to scheduled backup jobs.

**Solution (`infra/postgres/init-backup-role.sh`):**
- Creates a dedicated `arbah_backup` group role and `DB_BACKUP_USER` login role with:
  `LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION BYPASSRLS` + `GRANT pg_read_all_data TO arbah_backup`.
- `BYPASSRLS` + `pg_read_all_data` allows complete read-only `pg_dump -Fc --no-owner --no-privileges` across **every tenant**, including `users`, `user_credentials`, `sessions`, `orders`, `payments`, `inventory`, `themes`, `media`, and `goose_db_version`, while denying `INSERT`, `UPDATE`, `DELETE`, `DROP`, and `ALTER`.
- `arbah_app` and `DB_APP_USER` remain strictly `NOSUPERUSER NOBYPASSRLS`.

To provision `DB_BACKUP_USER` on an **already-initialized** PostgreSQL volume:

```bash
set -a && . /opt/arbah/.env.production && set +a
docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml \
  exec -T \
    -e POSTGRES_USER="${POSTGRES_USER}" \
    -e POSTGRES_DB="${POSTGRES_DB}" \
    -e APP_DB_USER="${DB_APP_USER}" \
    -e DB_BACKUP_USER="${DB_BACKUP_USER}" \
    -e DB_BACKUP_PASSWORD="${DB_BACKUP_PASSWORD}" \
    postgres bash /docker-entrypoint-initdb.d/02-init-backup-role.sh
```

Note on globals/roles: `pg_dumpall --globals-only` requires superuser access to `pg_authid`. Instead of storing password hashes in backup archives, Arbah intentionally recreates roles idempotently during recovery using `init-runtime-role.sh` and `init-backup-role.sh` with credentials from `.env.production`.

---

## 5. Restic Datasets, Encryption, Schedules & Retention

### Separate Datasets

| Tag | Script | Included | Excluded |
| --- | --- | --- | --- |
| `postgres` | `infra/backup/backup-postgres.sh` | Verified custom-format `pg_dump -Fc --no-owner --no-privileges` across all schemas/tenants | Partial/unverified dumps (validated via `pg_restore --list` before upload) |
| `media` | `infra/backup/backup-media.sh` | Finalized S3 objects under `tenants/` (originals + WebP variants) | `staging/` unverified/abandoned uploads |
| `config` | `infra/backup/backup-config.sh` | `compose.yaml`, `compose.prod.yaml`, `infra/`, `Makefile`, `.env.production.example`, `README.md`, optional `BACKUP_EXTRA_CONFIG_PATHS` | `.git`, `node_modules`, `dist`, `tmp`, `services/api/tmp`, `docs/audits`, `*.log`, `*.dump*`, `*.key`, `*.pem`, `.env`, `.env.production`, `moto-demo-credentials.local` |

### Encryption

- Restic encrypts all repository data, filenames, and metadata client-side using **AES-256-CTR + Poly1305-AES MAC** with scrypt-derived keys before bytes leave the VPS.
- Store the repository password ONLY in a `chmod 600` file outside Git (e.g., `/etc/arbah/restic-password`).
- **Critical:** Keep an offline copy of `/etc/arbah/restic-password` and your external repository URL/credentials in a password manager (or offline encrypted vault). **Without the password, encrypted backups cannot be recovered.**

### Default Schedules & Retention

| Job | Schedule (UTC) | Systemd Timer | Default Retention |
| --- | --- | --- | --- |
| PostgreSQL dump | Every 6 hours (`00,06,12,18:15`) | `arbah-backup-db.timer` | 7 daily, 4 weekly, 12 monthly |
| Finalized media | Daily (`02:30`) | `arbah-backup-media.timer` | 7 daily, 4 weekly, 12 monthly |
| Infra config | Daily (`03:00`) | `arbah-backup-config.timer` | 7 daily, 4 weekly, 12 monthly |
| Integrity check | Weekly (Sun `04:00`, `--read-data-subset=5%`) | `arbah-backup-check.timer` | — |
| Forget & prune | Weekly (Sun `05:00`) | `arbah-backup-prune.timer` | Per-dataset (`--group-by host,tags`) |

### Recovery Point Objective (RPO) & WAL/PITR Evaluation

- **Database RPO:** up to **6 hours** (logical dump interval).
- **Media RPO:** up to **24 hours** (daily media sync).
- **Why not WAL archiving / PITR yet?** Continuous WAL archiving (e.g., pgBackRest/WAL-G) adds operational complexity and requires reliable object-storage versioning/monitoring. For initial Tunisian merchants on a single VPS, 6-hour verified logical dumps are dramatically simpler, safer, and cheaper to maintain. Re-evaluate PITR when merchant GMV or compliance requires RPO < 1 hour.

---

## 6. Configuring a Real External Backup Provider

### Option A — S3-Compatible (e.g., Backblaze B2, Wasabi, Scaleway, AWS S3)

```bash
# Example .env.production values (use a SEPARATE bucket & key from product media!)
BACKUP_ENABLED=true
BACKUP_STORAGE_BACKEND=s3
BACKUP_REPOSITORY=s3:https://s3.eu-central-003.backblazeb2.com/arbah-prod-backups
BACKUP_PASSWORD_FILE=/etc/arbah/restic-password
BACKUP_S3_REGION=eu-central-003
BACKUP_AWS_ACCESS_KEY_ID=<backup-only-key-id>
BACKUP_AWS_SECRET_ACCESS_KEY=<backup-only-secret-key>
```

### Option B — SFTP (e.g., Hetzner Storage Box)

```bash
BACKUP_ENABLED=true
BACKUP_STORAGE_BACKEND=sftp
BACKUP_REPOSITORY=sftp:u123456@u123456.your-storagebox.de:/backups/arbah
BACKUP_PASSWORD_FILE=/etc/arbah/restic-password
BACKUP_SFTP_KEY_FILE=/etc/arbah/backup_ed25519
```

### Initialize the Repository (Once)

```bash
sudo mkdir -p /etc/arbah /var/lib/arbah-backup
sudo chmod 700 /etc/arbah /var/lib/arbah-backup
openssl rand -base64 32 | sudo tee /etc/arbah/restic-password >/dev/null
sudo chmod 600 /etc/arbah/restic-password

set -a && . /opt/arbah/.env.production && set +a
export RESTIC_REPOSITORY="$BACKUP_REPOSITORY" RESTIC_PASSWORD_FILE="$BACKUP_PASSWORD_FILE"
export AWS_ACCESS_KEY_ID="$BACKUP_AWS_ACCESS_KEY_ID" AWS_SECRET_ACCESS_KEY="$BACKUP_AWS_SECRET_ACCESS_KEY"
restic init
```

*(Note: A paid external storage account — e.g., Backblaze B2 or Hetzner Storage Box — is still required for real offsite disaster survival.)*

---

## 7. Scheduling (Systemd Timers)

Systemd timers are preferred over cron because they isolate backup logs in `journald`, apply `NoNewPrivileges=true` / `PrivateTmp=true` / `ProtectSystem=strict` / `UMask=0077`, survive reboots, and catch up missed runs (`Persistent=true`).

### Install & Enable

```bash
sudo cp /opt/arbah/infra/backup/systemd/arbah-backup-*.service /etc/systemd/system/
sudo cp /opt/arbah/infra/backup/systemd/arbah-backup-*.timer /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now \
  arbah-backup-db.timer \
  arbah-backup-media.timer \
  arbah-backup-config.timer \
  arbah-backup-check.timer \
  arbah-backup-prune.timer
systemctl list-timers 'arbah-backup-*'
```

### Temporarily Disable (e.g., During Disaster Recovery)

```bash
sudo systemctl disable --now \
  arbah-backup-db.timer \
  arbah-backup-media.timer \
  arbah-backup-config.timer \
  arbah-backup-check.timer \
  arbah-backup-prune.timer
```

### Uninstall

```bash
sudo rm -f /etc/systemd/system/arbah-backup-*.service /etc/systemd/system/arbah-backup-*.timer
sudo systemctl daemon-reload
```

---

## 8. Manual Commands & Monitoring

```bash
set -a && . /opt/arbah/.env.production && set +a
cd /opt/arbah

# Run backups manually
./infra/backup/backup-postgres.sh
./infra/backup/backup-media.sh
./infra/backup/backup-config.sh
./infra/backup/backup-all.sh

# List snapshots
./infra/backup/list-backups.sh
./infra/backup/list-backups.sh --tag postgres

# Integrity check & dry-run retention preview
./infra/backup/check-backup.sh
./infra/backup/prune-backups.sh --dry-run

# Local monitoring status (exits nonzero on failed/missing/stale datasets!)
./infra/backup/backup-status.sh
./infra/backup/backup-status.sh --json
```

### Metrics & Alerting

- Every script writes per-dataset JSON status files and Prometheus textfile metrics to `${BACKUP_STATUS_DIR}/arbah_backup.prom`:
  - `arbah_backup_last_success_timestamp_seconds{dataset="..."}`
  - `arbah_backup_last_duration_seconds{dataset="..."}`
  - `arbah_backup_last_status{dataset="..."}` (`1` = success, `0` = failure)
- Scrape with `node_exporter --collector.textfile.directory=/var/lib/arbah-backup` or alert on `backup-status.sh` exit code. The Go API intentionally does **not** mount backup state or hold backup credentials.
- Set `BACKUP_NOTIFY_CMD=/usr/local/bin/notify-arbah-backup` to receive failure alerts (receives `dataset` and secret-free `reason` as arguments).

---

## 9. Storage Growth, Monitoring & Cost Estimation

### Cost Estimation Formula

Do not assume fixed vendor pricing; estimate monthly external storage as:

```text
External backup storage =
  compressed PostgreSQL dump history (deduplicated)
  + deduplicated finalized media (originals + WebP variants)
  + configuration snapshots (negligible, < 1 MB)
  + provider overhead (metadata, snapshots, minimum billing increments)
```

Restic deduplicates unchanged media blobs across daily snapshots (so 30 daily snapshots of 5 GB of unchanged product images consume ~5 GB, not 150 GB), **but does not eliminate storage costs** as merchants add new images and order history grows.

### Image Variant Overhead

Each static uploaded image creates up to 5 WebP variants (`160px`, `400px`, `800px`, `1200px`, `1600px`, never upscaled). Expect total media storage per product photo to be roughly `1.2x–1.6x` the original file size after WebP compression.

### Monitoring VPS Disk Space & Scaling Triggers

- Check disk usage regularly: `df -h`, `docker system df`, and `du -sh /var/lib/docker/volumes/arbah_*`.
- Alert when root disk exceeds **75%**.
- **Move media to external object storage (R2/B2/S3)** when `minio_prod_data` approaches 40–50% of VPS disk or egress bandwidth degrades storefront latency.
- **Move PostgreSQL to a dedicated server or managed PG** when CPU/RAM contention slows checkout/admin queries or DB size exceeds comfortable single-VPS restore windows.
- **Upgrade VPS (CPU/RAM/NVMe)** when sustained memory > 75% or `pgxpool` wait counts (`arbah_db_pool_empty_acquire_count_total`) climb steadily.

---

## 10. Security Review & Residual Risks

- **Privilege separation:** `arbah_app` remains `NOSUPERUSER NOBYPASSRLS`; `DB_BACKUP_USER` is read-only (`pg_read_all_data + BYPASSRLS`) and never used by the API.
- **No plaintext dumps left on disk:** `backup-postgres.sh` uses a `0700` `mktemp -d` dir and `0600` file, wiped unconditionally on `EXIT`/`INT`/`TERM`.
- **No concurrent races:** Shared `flock` prevents overlapping backup/prune runs.
- **Secret handling:** Scripts never echo passwords or passphrases; `.env`, `.env.production`, keys, and `moto-demo-credentials.local` are excluded from config backups.
- **Path & overwrite safety:** Restore scripts reject `/`, system dirs, relative paths, and `..` traversal, and refuse overwriting `POSTGRES_DB` without both `--allow-overwrite-prod` and `CONFIRM_OVERWRITE_PROD=YES`.
- **Residual risk — Ransomware / Repository Deletion:** A compromised VPS holding read/write external backup credentials can delete remote Restic snapshots **unless the remote provider enforces append-only/Object Lock immutability** (e.g., Backblaze B2 Object Lock in Governance/Compliance mode, S3 Object Lock, or Hetzner Storage Box immutable snapshots). Configure **write-only/append-only** credentials for scheduled backups and keep a separate prune key if stronger ransomware resistance is required.
- **Residual risk — Unconfigured Offsite Account:** Local/CI tests do not constitute production offsite protection.
- **Residual risk — Host Disk Encryption & Docker Socket:** Backup scripts invoked via Compose require access to the Docker daemon (root-equivalent on Linux). Keep SSH hardened and run scheduled backups as a dedicated operator account or root systemd unit with `ProtectSystem=strict`.
