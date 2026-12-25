# Arbah Disaster Recovery Runbook (Fresh VPS Recovery)

**Scenario:** The original Arbah VPS and all of its local disks are permanently destroyed. A fresh Ubuntu 24.04 LTS VPS has been provisioned. The external Restic backup repository URL, credentials, and encryption password remain safely available offline.

> **Safety rule:** Never overwrite an active production database without explicit operator confirmation. Perform steps 7–12 on the fresh VPS (or an isolated database) and verify health before switching DNS.

---

## Recovery Checklist (20 Steps)

### 1. Provision the New VPS
- Ubuntu 24.04 LTS (`amd64`/`arm64`), recommended **4 vCPU / 8 GB RAM / SSD**.
- Create a non-root sudo user (e.g., `deploy`), enable SSH key auth, and harden SSH + UFW (allow only `OpenSSH`, `80/tcp`, `443/tcp`, `443/udp`).

### 2. Install Docker, Compose v2, Restic & MinIO Client (`mc`)
```bash
curl -fsSL https://get.docker.com | sudo sh
sudo usermod -aG docker "$USER"
newgrp docker

sudo apt-get update
sudo apt-get install -y restic postgresql-client jq

# Install mc (MinIO client) for S3 media restore if not installed yet:
curl -fsSL https://dl.min.io/client/mc/release/linux-amd64/mc -o /tmp/mc
sudo install -m 0755 /tmp/mc /usr/local/bin/mc
rm -f /tmp/mc
```

### 3. Retrieve the Arbah Repository
```bash
sudo mkdir -p /opt/arbah /etc/arbah /var/lib/arbah-backup
sudo chown "$USER":"$USER" /opt/arbah
sudo chmod 700 /etc/arbah /var/lib/arbah-backup
git clone https://github.com/Bril3d/arbah.git /opt/arbah
cd /opt/arbah
```

### 4. Configure Production Secrets
```bash
cp .env.production.example .env.production
chmod 600 .env.production
```
Populate `.env.production` from your offline password manager (rotate compromised credentials immediately if the old VPS was breached: `POSTGRES_PASSWORD`, `DB_APP_PASSWORD`, `DB_BACKUP_PASSWORD`, `CSRF_SECRET`, `MINIO_ROOT_PASSWORD`, `S3_SECRET_ACCESS_KEY`, `BACKUP_AWS_SECRET_ACCESS_KEY`).

### 5. Configure the External Backup Repository
Write the Restic encryption password from your offline vault:
```bash
sudo tee /etc/arbah/restic-password >/dev/null <<'EOF'
<PASTE_OFFLINE_RESTIC_PASSWORD>
EOF
sudo chmod 600 /etc/arbah/restic-password
```
Verify `BACKUP_ENABLED=true`, `BACKUP_REPOSITORY`, `BACKUP_PASSWORD_FILE=/etc/arbah/restic-password`, and backup backend credentials are set in `.env.production`.

### 6. List Available Restic Snapshots
```bash
set -a && . /opt/arbah/.env.production && set +a
./infra/backup/list-backups.sh
./infra/backup/list-backups.sh --tag postgres
./infra/backup/list-backups.sh --tag media
./infra/backup/list-backups.sh --tag config
```
Confirm recent healthy snapshots exist for all three datasets and run `./infra/backup/check-backup.sh`.

### 7. Start Fresh PostgreSQL (and Optional Self-Hosted MinIO)
```bash
# If using self-hosted production media (no Cloudflare R2):
docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml \
  --profile selfhosted-media up -d postgres minio minio-init

# Wait until healthy:
docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml ps
```

### 8. Restore PostgreSQL Roles & Database
`init-runtime-role.sh` and `init-backup-role.sh` create `arbah_app`, `DB_APP_USER`, `arbah_backup`, and `DB_BACKUP_USER` on first boot. Restore the database snapshot (replace `<SNAP_ID>` with the verified snapshot ID or `latest`):
```bash
# Restore into an isolated DB first for verification:
./infra/backup/restore-postgres.sh <SNAP_ID> arbah_restore_verify

# Once verified, restore into POSTGRES_DB (requires explicit confirmation):
CONFIRM_OVERWRITE_PROD=YES \
  ./infra/backup/restore-postgres.sh <SNAP_ID> "${POSTGRES_DB}" --allow-overwrite-prod
```

### 9. Restore All Finalized Media
```bash
./infra/backup/restore-media.sh latest /tmp/arbah-media-restore --upload-to-s3
# Verify object count, then clean staging dir:
rm -rf /tmp/arbah-media-restore
```
*(No stale `staging/` temporary uploads are restored.)*

### 10. Restore Required Configuration (Inspect Before Copying)
```bash
./infra/backup/restore-config.sh latest /tmp/arbah-config-restore
diff -ru /tmp/arbah-config-restore/infra /opt/arbah/infra || true
rm -rf /tmp/arbah-config-restore
```

### 11. Re-verify PostgreSQL Roles, Ownership & Permissions
`restore-postgres.sh` automatically reapplies least-privilege grants for `arbah_app` and `arbah_backup`. Confirm manually:
```bash
docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml exec -T postgres \
  psql -U "${POSTGRES_USER}" -d "${POSTGRES_DB}" -c \
  "SELECT rolname, rolsuper, rolbypassrls FROM pg_roles WHERE rolname IN ('arbah_app', '${DB_APP_USER}', 'arbah_backup', '${DB_BACKUP_USER}') ORDER BY rolname;"
```
Expected:
- `arbah_app` / `${DB_APP_USER}`: `rolsuper=f`, `rolbypassrls=f`
- `arbah_backup` / `${DB_BACKUP_USER}`: `rolsuper=f`, `rolbypassrls=t`

### 12. Verify Goose Migration State
```bash
docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml \
  --profile migrate run --rm migrate status
```
Ensure all migrations match the checked-out release (e.g., `00001`–`00018`). If the deployed release has newer migrations, run `migrate up`.

### 13. Start the Go API
```bash
docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml up -d --build api
docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml exec -T api /usr/local/bin/api -healthcheck
```

### 14. Start Storefront, Admin & Caddy
```bash
docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml \
  --profile selfhosted-media up -d --build
docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml ps
```

### 15. Verify Custom-Domain Configuration & Update DNS
Update `A`/`CNAME` records for `api.example.com`, `admin.example.com`, and merchant custom domains to the new VPS IP.
*(Domain TXT verification records remain valid in PostgreSQL.)*

### 16. Verify TLS & Caddy Configuration
```bash
curl -fsS https://api.example.com/health/live
curl -fsS https://api.example.com/health/ready
curl -fsS https://admin.example.com/healthz
curl -fsI https://<verified-merchant-domain>/
```

### 17. Verify Product Images & Optimized WebP Variants
Open a product page on a verified merchant storefront and confirm:
- Original and `?variant=small`/`medium` URLs via `/api/v1/public/media/:id` return `HTTP 200` with `Cache-Control: public, max-age=31536000, immutable`.
- Uploading a new test image in Admin succeeds end-to-end.

### 18. Verify Multi-Tenant Isolation
Confirm without tenant context `arbah_app` reads `0` rows from tenant tables:
```bash
docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml exec -T postgres \
  psql -U "${DB_APP_USER}" -d "${POSTGRES_DB}" -c "SELECT count(*) FROM public.orders;"
```
Expected: `0`.

### 19. Verify Orders, Inventory & Authentication
- Sign in to Admin as a merchant owner.
- Verify recent orders, product stock counts, shipping/tax rules, and payment methods match pre-failure state.
- Run a quick storefront checkout smoke test (and cancel if using a test order).

### 20. Resume Scheduled Backups & Take Immediate Baseline Snapshot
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

./infra/backup/backup-all.sh
./infra/backup/backup-status.sh
```

Record the recovery completion time, snapshot IDs used, and any follow-up actions in your incident log.
