# Arbah Production & Staging Deployment Guide (Linux VPS)

This guide covers deploying Arbah on a single Linux VPS using standard Docker Compose — Coolify is optional and not required.

> **Security notice:** Commands marked **[ENV]** require replacing placeholder domains, emails, or secrets with your environment values. Commands marked **[SAFE]** are read-only checks or reproducible builds. Never commit `.env.staging` or `.env.production` and never load `compose.override.yaml` on a VPS.

---

## 1. VPS Sizing & Stack Overview

- **Target OS:** Ubuntu 26.04 LTS (or Ubuntu 24.04 LTS / Debian 12) `amd64`/`arm64`.
- **Target VPS baseline:** **4 vCPU, 8 GB RAM, 72 GB SSD**.
- **Active Compose services** (`compose.yaml` + `compose.prod.yaml` [+ `compose.staging.yaml`]):

| Service | Purpose | Network(s) | `mem_limit` | Host Port |
| --- | --- | --- | --- | --- |
| `postgres` (`postgres:18`) | Primary DB (`postgres_data:/var/lib/postgresql`) | `backend` (`internal: true`) | `1g` | None |
| `redis` (`redis:7.4-alpine`) | Disposable storefront cache (`256mb` LRU, no persistence) | `backend` | `320m` | None |
| `api` (Go distroless) | REST API `:8080`, internal metrics & `/internal/tls-ask` `:9091` | `backend`, `edge` | `512m` | None |
| `worker` (Go distroless) | Durable PG job queue (WebP optimization, carrier tracking sync), metrics `:9092` | `backend`, `egress` | `512m` | None |
| `storefront` (Node 24 SSR) | Multi-tenant Astro SSR storefront `:4321` | `edge` | `512m` | None |
| `admin` (unprivileged Nginx) | React merchant dashboard SPA `:8080` | `edge` | `128m` | None |
| `caddy` (`caddy:2.9.1-alpine`) | TLS termination, reverse proxy, `on_demand_tls` | `edge`, `backend` | `256m` | `80`, `443`, `443/udp` |
| `minio` (`selfhosted-media` profile) | Private S3-compatible object storage `:9000` (console `:9001` disabled/unexposed) | `backend` | `512m` | None |
| `minio-init` (`selfhosted-media` profile) | Creates private bucket, sets `anonymous set none`, adds 1-day `staging/` expiry | `backend` | — | None |
| `migrate` (`migrate` profile) | One-shot Goose `v3.30.2` migration runner (`POSTGRES_USER`) | `backend` | — | None |

> Total `mem_limit` ceiling across all running Arbah containers is **3,776 MB (~3.69 GiB)**, leaving ~4.2 GB headroom on an 8 GB VPS for OS/kernel, page cache, backup staging, or a separate isolated stack (e.g., WordPress with explicit `mem_limit`).

---

## 2. Environment Modes: Staging vs. Production

| Setting | Staging (`compose.staging.yaml` + `.env.staging`) | Production (`compose.prod.yaml` + `.env.production`) |
| --- | --- | --- |
| `COMPOSE_PROJECT_NAME` | `arbah-staging` (isolated volumes/networks) | Default or `arbah-prod` |
| `APP_ENV` | Forced `staging` on `api` and `worker` | Default `production` (parameterized via `${APP_ENV:-production}`) |
| `MAIL_PROVIDER` (API) | Default `disabled` allowed for private testing | **Mandatory `smtp`**, `SMTP_TLS_MODE=starttls\|tls`, `https://` `MAIL_BASE_URL` |
| `MAIL_*` / `SMTP_*` (Worker) | **Not required** (worker never sends email) | **Not required** (worker never sends email) |
| `CSRF_SECRET` (API) | **Mandatory** (≥ 32 chars) | **Mandatory** (≥ 32 chars) |
| `CSRF_SECRET` (Worker) | **Not required** | **Not required** |
| `SESSION_COOKIE_SECURE` / `CART_COOKIE_SECURE` | **Mandatory `true`** | **Mandatory `true`** |
| `STOREFRONT_ENABLE_DEMO_MEDIA` | Default `true` | Default `false` |
| `EDGE_SUBNET` / `TRUSTED_PROXIES` | `172.29.0.0/24` | `172.28.0.0/24` |
| `BACKUP_ENABLED` | `false` (for disposable staging data) | `true` with off-VPS Restic repo before live merchants |

### Worker Networking
- `worker` runs on `backend` (`internal: true`) to reach PostgreSQL, Redis, and MinIO, plus a dedicated `egress` bridge network (zero published ports, not attached to `caddy`/`admin`/`storefront`) so `delivery.tracking_sync` can make outbound HTTPS requests to carrier APIs (e.g., First Delivery Group).
- `minio` runs strictly on `backend` — never on `edge` and never exposing console port `:9001`.

---

## 3. DNS Configuration **[ENV]**

### Staging Example (`khaled.tn` — do not modify existing portfolio records)

| Record | Type | Value | Purpose |
| --- | --- | --- | --- |
| `api-staging.khaled.tn` | `A` | `141.95.86.37` | Go API (HTTPS) |
| `admin-staging.khaled.tn` | `A` | `141.95.86.37` | React Merchant Admin (HTTPS) |
| `arbah-staging.khaled.tn` | `A` | `141.95.86.37` | Demo/staging storefront (HTTPS) |
| `upload-staging.khaled.tn` | `A` | `141.95.86.37` | Scoped MinIO presigned PUT uploads (`PUT`/`OPTIONS /<bucket>/staging/*` only) |
| `_arbah-verification.arbah-staging.khaled.tn` | `TXT` | `arbah-domain-verification=<token>` | Generated in Admin → Domains after store creation |

### Production Example

| Record | Type | Value | Purpose |
| --- | --- | --- | --- |
| `api.example.com` | `A` | `<VPS_IP>` | Go API (HTTPS) |
| `admin.example.com` | `A` | `<VPS_IP>` | React Merchant Admin (HTTPS) |
| `upload.example.com` | `A` | `<VPS_IP>` | Scoped MinIO presigned PUT uploads (self-hosted media profile) |
| `shop.merchant.com` | `CNAME` / `A` | `<VPS_IP>` | Merchant custom storefront domain |
| `_arbah-verification.shop.merchant.com` | `TXT` | `arbah-domain-verification=<token>` | Generated in Admin → Domains |

> Add `AAAA` records **only** after verifying working public IPv6 and firewall rules. Do **not** add placeholder `AAAA` records.

---

## 4. Firewall, SSH & Docker Setup **[ENV]**

```bash
# Harden SSH (verify key auth in a second terminal before closing!)
sudo tee /etc/ssh/sshd_config.d/99-arbah-hardening.conf >/dev/null <<'EOF'
PermitRootLogin no
PasswordAuthentication no
KbdInteractiveAuthentication no
PubkeyAuthentication yes
AllowUsers deploy
EOF
sudo sshd -t && sudo systemctl reload ssh

# UFW: allow ONLY SSH, HTTP, and HTTPS publicly.
# Never expose 5432, 6379, 8080, 9000, 9001, 9091, or 9092.
sudo ufw default deny incoming
sudo ufw default allow outgoing
sudo ufw allow OpenSSH
sudo ufw allow 80/tcp
sudo ufw allow 443/tcp
sudo ufw allow 443/udp
sudo ufw enable
sudo ufw status verbose

# Install Docker Engine + Compose v2
# (If get.docker.com does not yet support the Ubuntu 26.04 codename, install docker.io + docker-compose-v2.)
curl -fsSL https://get.docker.com | sudo sh
sudo usermod -aG docker "$USER"
newgrp docker
docker --version
docker compose version
```

---

## 5. Repository & Environment Configuration **[ENV]**

```bash
sudo mkdir -p /opt/arbah
sudo chown "$USER":"$USER" /opt/arbah
git clone https://github.com/Bril3d/arbah.git /opt/arbah
cd /opt/arbah

# For staging:
cp .env.staging.example .env.staging
chmod 600 .env.staging

# For production:
# cp .env.production.example .env.production
# chmod 600 .env.production

# Generate unique strong secrets (never reuse across environments!):
openssl rand -hex 24    # POSTGRES_PASSWORD
openssl rand -hex 24    # DB_APP_PASSWORD
openssl rand -hex 24    # DB_BACKUP_PASSWORD
openssl rand -hex 24    # REDIS_PASSWORD
openssl rand -hex 32    # CSRF_SECRET (>= 32 chars)
openssl rand -base64 32 # DELIVERY_CREDENTIALS_KEY (32 bytes base64)
openssl rand -hex 24    # MINIO_ROOT_PASSWORD
```

### Key Required Variables
- `API_DOMAIN`, `ADMIN_DOMAIN`, `MEDIA_UPLOAD_DOMAIN`, `PLATFORM_BASE_DOMAIN`, `ACME_EMAIL`
- `API_CORS_ALLOWED_ORIGINS` (exact HTTPS origin(s), no wildcards)
- `PUBLIC_ADMIN_API_BASE_URL` (baked into `admin` image at build time — rebuild `admin` if `API_DOMAIN` changes)
- `EDGE_SUBNET` and matching `TRUSTED_PROXIES` (tightened CIDR so sibling stacks on the same VPS cannot spoof `X-Forwarded-*`)
- `POSTGRES_USER` (migration owner) vs `DB_APP_USER` (`arbah_app` `NOBYPASSRLS`) vs `DB_BACKUP_USER` (`arbah_backup` read-only `BYPASSRLS`)
- `REDIS_PASSWORD`
- `S3_PROVIDER`, `S3_ENDPOINT`, `S3_PRESIGN_ENDPOINT`, `MEDIA_PUBLIC_BASE_URL`, `S3_BUCKET`, `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY`, `S3_USE_PATH_STYLE`
- `DELIVERY_CREDENTIALS_KEY`, `DELIVERY_CREDENTIALS_KEY_ID` (optional `DELIVERY_CREDENTIALS_LEGACY_KEYS` for key rotation)
- `MAIL_PROVIDER`, `MAIL_FROM_ADDRESS`, `MAIL_FROM_NAME`, `MAIL_BASE_URL`, `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_TLS_MODE` (mandatory `smtp` in production; `disabled` allowed in staging)

---

## 6. Deployment & Migrations (Staging Command Sequence)

Always pass explicit `-f` flags so `compose.override.yaml` is never loaded:

```bash
cd /opt/arbah

# 1. Validate rendered Compose configuration
docker compose --env-file .env.staging \
  -f compose.yaml -f compose.prod.yaml -f compose.staging.yaml \
  --profile selfhosted-media config --quiet

# 2. Start PostgreSQL, Redis, MinIO, and bucket initialization first
docker compose --env-file .env.staging \
  -f compose.yaml -f compose.prod.yaml -f compose.staging.yaml \
  --profile selfhosted-media up -d postgres redis minio minio-init

# 3. Run Goose migrations explicitly via the isolated migrate profile
docker compose --env-file .env.staging \
  -f compose.yaml -f compose.prod.yaml -f compose.staging.yaml \
  --profile migrate run --rm migrate status

docker compose --env-file .env.staging \
  -f compose.yaml -f compose.prod.yaml -f compose.staging.yaml \
  --profile migrate run --rm migrate up

# 4. Build and start the full stack
docker compose --env-file .env.staging \
  -f compose.yaml -f compose.prod.yaml -f compose.staging.yaml \
  --profile selfhosted-media up -d --build

# 5. Verify health and ensure no internal ports are published
docker compose --env-file .env.staging \
  -f compose.yaml -f compose.prod.yaml -f compose.staging.yaml \
  --profile selfhosted-media ps
sudo ss -tulpn
```

For production, omit `-f compose.staging.yaml` and replace `.env.staging` with `.env.production`.

---

## 7. Self-Hosted MinIO & Presigned Uploads

- `minio` runs strictly on the internal `backend` network; console port `:9001` is never exposed.
- `minio-init` creates the private bucket (`anonymous set none`) and applies a 1-day expiration lifecycle rule to `staging/`.
- `api` and `worker` declare optional dependencies (`required: false`) on `minio` (`service_healthy`) and `minio-init` (`service_completed_successfully`), so they wait automatically when `--profile selfhosted-media` is enabled without breaking future Cloudflare R2 deployments.
- Public media reads flow **only** through the Go API (`GET/HEAD /api/v1/public/media/:id` via `MEDIA_PUBLIC_BASE_URL`).
- Browser presigned PUT uploads flow through `https://<MEDIA_UPLOAD_DOMAIN>/<S3_BUCKET>/staging/*` via [infra/caddy/Caddyfile](../infra/caddy/Caddyfile); Caddy allows **only** `PUT`/`OPTIONS` up to `12MB` and returns `403 Forbidden` for all other methods and paths.
- When migrating to Cloudflare R2 later, set `S3_PROVIDER=r2`, `S3_ENDPOINT=https://<ACCOUNT_ID>.r2.cloudflarestorage.com`, `S3_PRESIGN_ENDPOINT=`, `S3_REGION=auto`, `S3_USE_PATH_STYLE=false`, and omit `--profile selfhosted-media`.

---

## 8. Verification & Storefront Onboarding

```bash
# Public HTTPS health checks
curl -fsS https://api-staging.khaled.tn/health/live
curl -fsS https://api-staging.khaled.tn/health/ready
curl -fsS https://admin-staging.khaled.tn/healthz

# Confirm internal endpoints and bucket listings are blocked
curl -s -o /dev/null -w "%{http_code}\n" https://api-staging.khaled.tn/metrics
curl -s -o /dev/null -w "%{http_code}\n" "https://api-staging.khaled.tn/internal/tls-ask?domain=api-staging.khaled.tn"
curl -s -o /dev/null -w "%{http_code}\n" https://upload-staging.khaled.tn/arbah-staging-media/
```

To bring the storefront hostname live:
1. Open `https://admin-staging.khaled.tn` → register/sign in → create a tenant and store.
2. Add a product with an image (verifies presigned PUT through `upload-staging.khaled.tn`, async `worker` WebP optimization, and API media serving).
3. In **Domains**, register `arbah-staging.khaled.tn`, create the returned `_arbah-verification.arbah-staging` `TXT` record, and click **Verify DNS**.
4. **Publish** the storefront theme (migration `00029` enforces explicit publication before `on_demand_tls.ask` and storefront SSR serve the domain).

---

## 9. Backups, Retention & Disaster Recovery

Arbah uses **Restic** for encrypted, deduplicated off-VPS backups of PostgreSQL (`DB_BACKUP_USER` read-only `BYPASSRLS`), finalized product media (excluding `staging/`), and non-secret infrastructure config.

- Architecture, schedules, retention, monitoring: [docs/operations/BACKUPS.md](operations/BACKUPS.md)
- Fresh-VPS recovery runbook: [docs/operations/DISASTER_RECOVERY.md](operations/DISASTER_RECOVERY.md)
- Baseline objectives: **DB RPO ≤ 6h**, **Media RPO ≤ 24h**, **RTO ~15–45m**.
- Staging may keep `BACKUP_ENABLED=false` while holding disposable test data; enable `BACKUP_ENABLED=true` with an external repository before storing real customer/merchant data.

---

## 10. Updates & Rollback

```bash
cd /opt/arbah
# 1. Snapshot DB before updating (when backups are enabled)
set -a && . ./.env.production && set +a && ./infra/backup/backup-postgres.sh

# 2. Record current commit for rollback
git rev-parse HEAD > /tmp/arbah-prev-commit

# 3. Pull release, inspect/run migrations, rebuild & restart
git pull --ff-only origin main
docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml --profile migrate run --rm migrate status
docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml --profile migrate run --rm migrate up
docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml --profile selfhosted-media up -d --build
```

**Rollback:**
```bash
git checkout "$(cat /tmp/arbah-prev-commit)"
docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml --profile selfhosted-media up -d --build
```
*(If a migration was incompatible with the previous binary, restore the pre-deploy backup with `infra/backup/restore-postgres.sh` into a verified database before restoring traffic.)*

---

## 11. Windows Local Development Notes

Local Windows development continues using `docker compose up -d --build` (which automatically loads `compose.override.yaml` with Mailpit, MinIO, and localhost ports `5434`, `6379`, `8080`/`8088`, `9000`, `9001`, `1025`, `8025`). Run `apps/storefront` (`npm run dev`, `:4321`) and `apps/admin` (`npm run dev`, `:5173`) directly on the host. See [Docker Development Guide](docker-development.md).
