# Arbah Production Deployment Guide (Linux VPS)

This guide covers deploying Arbah (Go API, PostgreSQL 18, Astro storefront, React merchant admin, and Caddy reverse proxy with TLS) on a fresh Linux VPS using standard Docker Compose — Coolify is optional and not required.

> **Security notice:** Commands marked **[ENV]** require replacing placeholder domains, emails, or secrets with your production values. Commands marked **[SAFE]** are read-only checks or reproducible builds.

---

## 1. VPS Prerequisites

- Ubuntu 24.04 LTS (or Debian 12) `amd64`/`arm64` VPS.
- Minimum recommended sizing for initial production: **2 vCPU, 4 GB RAM, 40 GB SSD**.
- Non-root sudo operator account (e.g., `deploy`).
- S3-compatible object storage bucket (e.g., Cloudflare R2 or private AWS S3) for product media.
- Separate off-host bucket/storage target for encrypted database backups.

---

## 2. DNS Configuration **[ENV]**

Create records pointing to your VPS public IPv4 (and IPv6 if enabled):

| Record | Type | Value | Purpose |
| --- | --- | --- | --- |
| `api.example.com` | `A` | `<VPS_IP>` | Go API (HTTPS) |
| `admin.example.com` | `A` | `<VPS_IP>` | React Merchant Admin (HTTPS) |
| `shop.merchant.com` | `CNAME` / `A` | `<VPS_IP>` | Merchant custom storefront domain |
| `_arbah-verification.shop.merchant.com` | `TXT` | `arbah-domain-verification=<token>` | Domain ownership verification (generated in Admin → Domains) |

---

## 3. Firewall & SSH Hardening **[ENV]**

```bash
# Harden SSH: disable password login and root SSH login after verifying key auth works.
sudo tee /etc/ssh/sshd_config.d/99-arbah-hardening.conf >/dev/null <<'EOF'
PermitRootLogin no
PasswordAuthentication no
KbdInteractiveAuthentication no
PubkeyAuthentication yes
AllowUsers deploy
EOF
sudo sshd -t && sudo systemctl reload ssh

# Configure UFW: allow ONLY SSH, HTTP, and HTTPS publicly.
# PostgreSQL (5432), API (8080), metrics (9091), and MinIO MUST stay closed externally.
sudo ufw default deny incoming
sudo ufw default allow outgoing
sudo ufw allow OpenSSH
sudo ufw allow 80/tcp
sudo ufw allow 443/tcp
sudo ufw allow 443/udp
sudo ufw enable
sudo ufw status verbose
```

---

## 4. Docker Installation

```bash
# Official Docker Engine + Compose v2 plugin on Ubuntu 24.04 LTS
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

cp .env.production.example .env.production
chmod 600 .env.production

# Generate strong secrets (never reuse across dev/test/prod):
openssl rand -hex 24   # -> POSTGRES_PASSWORD
openssl rand -hex 24   # -> DB_APP_PASSWORD
openssl rand -hex 32   # -> CSRF_SECRET
openssl rand -base64 32 # -> BACKUP_ENCRYPTION_PASSPHRASE (also store offline!)
```

Edit `.env.production` carefully:
- `APP_ENV=production`, `SESSION_COOKIE_SECURE=true`, `CART_COOKIE_SECURE=true`
- `API_CORS_ALLOWED_ORIGINS=https://admin.example.com` (explicit HTTPS origin, no wildcards)
- `PUBLIC_ADMIN_API_BASE_URL=https://api.example.com/api/v1`
- `TRUSTED_PROXIES=172.16.0.0/12,10.0.0.0/8` (Docker internal bridge CIDRs only)
- `POSTGRES_USER` (migration owner) and `DB_APP_USER` (restricted `arbah_app` runtime login) must be distinct.

### Secret Rotation

- **`CSRF_SECRET`**: Rotate in `.env.production` and restart `api` (`docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml up -d api`). Existing CSRF tokens become invalid and clients re-bootstrap automatically via `GET /api/v1/auth/csrf`.
- **`DB_APP_PASSWORD`**: Update the PostgreSQL role password via `ALTER ROLE`, update `.env.production`, then recreate `api`.
- **`S3_SECRET_ACCESS_KEY`**: Create a new scoped R2/S3 key, update `.env.production`, recreate `api`, verify upload, then revoke the old key.

---

## 6. Database Initialization & Migrations

PostgreSQL starts **without** exposing port `5432` to the host. `init-runtime-role.sh` creates `arbah_app` (`NOSUPERUSER NOBYPASSRLS`) and `DB_APP_USER` on first volume initialization. API startup never runs migrations automatically.

```bash
cd /opt/arbah

# Start PostgreSQL first and wait for healthy state
docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml up -d postgres
docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml ps postgres

# Run versioned Goose migrations explicitly via the isolated migrate profile
docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml --profile migrate run --rm migrate status
docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml --profile migrate run --rm migrate up
```

---

## 7. Application Deployment & Reverse Proxy (Caddy)

### Why Caddy?

Caddy 2 is chosen over Nginx for Arbah's white-label SaaS edge proxy because:
- It provisions and renews Let's Encrypt/ZeroSSL certificates automatically with zero certbot cron fragility.
- Native `on_demand_tls.ask` gates custom merchant domain TLS issuance dynamically against PostgreSQL via the internal-only API endpoint (`http://api:9091/internal/tls-ask`), preventing TLS abuse for unknown or unverified domains.
- Minimal, auditable declarative config ([Caddyfile](../infra/caddy/Caddyfile)) with safe defaults and HTTP->HTTPS redirects built in.

```bash
cd /opt/arbah
docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml up -d --build
docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml ps
```

Verify health endpoints **[SAFE]**:

```bash
curl -fsS https://api.example.com/health/live
curl -fsS https://api.example.com/health/ready
curl -fsS https://admin.example.com/healthz
```

---

## 8. Custom Merchant Domains & TLS Verification

1. Merchant signs into `https://admin.example.com` and opens **Domains**.
2. Register `shop.merchant.com` → API generates a CSPRNG challenge, stores only its SHA-256 hash, and returns the one-time DNS TXT record `_arbah-verification.shop.merchant.com`.
3. Merchant adds the TXT record **and** points `shop.merchant.com` (`CNAME`/`A`) to the VPS.
4. Merchant clicks **Verify DNS** (`POST /api/v1/stores/:storeID/domains/:domainID/verify`).
5. On first HTTPS visit to `https://shop.merchant.com`, Caddy queries `http://api:9091/internal/tls-ask?domain=shop.merchant.com` over the internal `backend` network:
   - Verified + active store + active tenant → `200 OK` → Caddy issues and auto-renews TLS cert.
   - Unknown, unverified, or suspended domain → `404 Not Found` → Caddy refuses TLS handshake.

**Important:** Real public domain DNS propagation and live Let's Encrypt certificate issuance/renewal must be verified on the target VPS before onboarding paying merchants. Monitor certificate expiration externally (e.g., Uptime Kuma, Blackbox Exporter, or synthetic checks).

---

## 9. Object Storage (Cloudflare R2 / S3-Compatible)

- Create a **private** production bucket (e.g., `arbah-prod-media`). Do not enable anonymous bucket listing or direct write access.
- Generate a least-privilege API token scoped **only** to `Object Read & Write` on `arbah-prod-media`.
- Configure CORS on the R2/S3 bucket to allow `PUT` from `https://admin.example.com` (needed for direct browser presigned uploads).
- Public media delivery should use a dedicated read-only CDN/custom domain mapped to `S3_PUBLIC_BASE_URL` (e.g., `https://media.example.com`).
- MinIO is **not** deployed in `compose.prod.yaml` (used only in `compose.override.yaml` for local dev).

---

## 10. Initial Platform & Merchant Onboarding

1. Visit `https://admin.example.com/login` → **Register** an operator account.
2. Create the initial business tenant and storefront (`POST /api/v1/tenants`).
3. Add categories, products/variants, inventory stock, shipping zones/methods, tax rules, and enable Cash on Delivery (`Payments`).
4. Register and verify the storefront's custom domain under **Domains**.

---

## 11. Backups, Retention & Disaster Recovery

Scripts are provided under `infra/backup/`:

- **Backup:** [backup-postgres.sh](../infra/backup/backup-postgres.sh) runs `pg_dump -Fc --no-owner`, encrypts via OpenSSL AES-256-CBC PBKDF2 (200,000 iterations), writes a SHA-256 checksum, optionally uploads to `BACKUP_OFFHOST_S3_URI` (`--sse AES256`), and deletes local backups older than `BACKUP_RETENTION_DAYS`.
- **List:** [list-backups.sh](../infra/backup/list-backups.sh).
- **Restore & verify:** [restore-postgres.sh](../infra/backup/restore-postgres.sh) verifies the SHA-256 checksum, refuses to overwrite `POSTGRES_DB` without `--allow-overwrite-prod`, restores into an isolated DB, and prints `FORCE ROW LEVEL SECURITY` table count and row counts.
- **Schedule:** Install [arbah-backup.cron.example](../infra/backup/arbah-backup.cron.example) in root/deploy crontab.

### Recovery Objectives (Initial Single-VPS Baseline)

- **RPO:** up to **24 hours** (daily logical backups; reduce cron interval or add WAL archiving/managed Postgres for tighter RPO).
- **RTO:** typically **15–45 minutes** depending on DB size and VPS provisioning time.

Run a non-destructive restore drill into an isolated database (`arbah_restore_drill`) at least monthly.

---

## 12. Observability & Monitoring

- **Structured JSON logs:** Every API container request logs `request_id`, `method`, `path`, `route`, `status`, and `duration_ms` without cookies, headers, query strings, or bodies. View via `docker compose -f compose.yaml -f compose.prod.yaml logs -f api`.
- **Internal Prometheus metrics (`METRICS_ADDR=0.0.0.0:9091`):** Available **only** inside the internal `backend` network (never routed by Caddy). Scrape `http://api:9091/metrics` from Prometheus/VictoriaMetrics/Grafana Agent placed on `backend`:
  - `arbah_http_requests_total`, `arbah_http_request_duration_seconds`
  - `arbah_http_errors_total`, `arbah_auth_failures_total`, `arbah_rate_limit_events_total`
  - `arbah_checkout_failures_total`, `arbah_db_errors_total`
  - `arbah_db_pool_*` live `pgxpool` saturation gauges/counters
- **External synthetic probes:** Monitor `https://api.example.com/health/ready` and `https://admin.example.com/healthz` every 60s.

---

## 13. Updates & Rollback

```bash
cd /opt/arbah
# 1. Take a pre-deploy encrypted backup
set -a && . ./.env.production && set +a && ./infra/backup/backup-postgres.sh

# 2. Record current commit for rollback
git rev-parse HEAD > /tmp/arbah-prev-commit

# 3. Pull release, run migrations if needed, and rebuild containers
git pull --ff-only origin main
docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml --profile migrate run --rm migrate status
docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml --profile migrate run --rm migrate up
docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml up -d --build
```

**Rollback:**
```bash
git checkout "$(cat /tmp/arbah-prev-commit)"
docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml up -d --build
```
*(If a migration was incompatible, restore the pre-deploy backup using `restore-postgres.sh` into a verified DB before cutting traffic over.)*

---

## 14. Windows Local Development Notes

Local Windows development continues using `docker compose up -d --build` (which automatically loads `compose.override.yaml` with MinIO and localhost ports `5434`, `8080`/`8088`, `9000`, `9001`). Run `apps/storefront` (`npm run dev`, port `4321`) and `apps/admin` (`npm run dev`, port `5173`) directly on the host. See [Docker Development Guide](docker-development.md).
