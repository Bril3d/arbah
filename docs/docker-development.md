# Dockerized Go API & Complete Development Environment

This guide documents the containerized local development workflow, production Compose separation, database migration tooling, local frontend integration, and backup practices for the Arbah platform.

---

## 1. Required Tools

- **Docker Engine / Docker Desktop** (`27.x+`) with **Docker Compose v2** (`docker compose`) and **BuildKit** enabled.
- **Go** (`>= 1.26.10`) for running unit and PostgreSQL integration tests on the host (optional if only running containers).
- **GNU Make** (optional — Windows PowerShell equivalents are listed alongside every Make target below).
- **Node.js** (`20+` / `22+`) on the host when running the Astro storefront and React merchant admin locally.

---

## 2. Initial Setup

1. Copy `.env.example` to `.env` at the repository root (`.env` is gitignored — never commit it):
   ```powershell
   Copy-Item .env.example .env
   ```
2. Replace dummy secrets in `.env`, especially `CSRF_SECRET` (minimum 32 characters), `POSTGRES_PASSWORD`, and `DB_APP_PASSWORD`.
3. **Port conflicts on host:**
   - Development PostgreSQL binds to `127.0.0.1:${POSTGRES_PORT:-5434}:5432` (default `5434` to avoid conflicting with a host PostgreSQL service on `5432`).
   - Test PostgreSQL binds to `127.0.0.1:${POSTGRES_TEST_PORT:-5433}:5432`.
   - The Dockerized API binds to `127.0.0.1:${API_PORT:-8080}:8080`. If port `8080` is occupied on your workstation, set `API_PORT=8088` (or another free port) in `.env` and point `PUBLIC_API_BASE_URL` / `VITE_API_BASE_URL` to `http://localhost:8088/api/v1`.

---

## 3. Architecture & Environment Separation

| File | Purpose | Loaded When |
| --- | --- | --- |
| [compose.yaml](file:///d:/Dev/Arbah/compose.yaml) | Production-safe base (`postgres`, `api`, `migrate` profile, `postgres-test` profile) | Always |
| [compose.override.yaml](file:///d:/Dev/Arbah/compose.override.yaml) | Local dev ports (`postgres:5434`, `api:8080`), `APP_ENV=development`, `SESSION_COOKIE_SECURE=false`, `develop.watch` rebuilds | Automatically on `docker compose ...` |
| [compose.prod.yaml](file:///d:/Dev/Arbah/compose.prod.yaml) | Production runtime (`APP_ENV=production`, `LOG_LEVEL=info`, `SESSION_COOKIE_SECURE=true`, required secrets/CORS, no PostgreSQL port exposure) | Explicitly with `-f compose.yaml -f compose.prod.yaml` |

### Container Security Properties

- **Go API (`services/api/Dockerfile`, target `runtime`):** Multi-stage build using `golang:1.26.10-bookworm` (`CGO_ENABLED=0`, BuildKit cache & bind mounts for `go.mod`/`go.sum`) into `gcr.io/distroless/static-debian12:nonroot` running as `nonroot:nonroot` (UID/GID `65532`) with `read_only: true`, `cap_drop: [ALL]`, and `no-new-privileges:true`.
- **Database least privilege:** Inside `compose.yaml`, `api` connects to `postgres:5432` over the internal Compose network using `DB_APP_USER` (`arbah_app_user` -> `arbah_app`, `NOSUPERUSER NOBYPASSRLS`) — never `localhost` and never the privileged `POSTGRES_USER` migration owner.
- **Health checks:** `api` starts only after `postgres` passes `pg_isready` (`condition: service_healthy`), and `api` reports readiness via `/usr/local/bin/api -healthcheck` probing `GET http://127.0.0.1:8080/health/ready`.

---

## 4. Starting, Watching & Stopping Services

| Action | Makefile | Windows PowerShell |
| --- | --- | --- |
| Build & start dev stack (`postgres` + `api`) | `make up` | `docker compose up -d --build` |
| Auto-rebuild API on Go code changes | — | `docker compose watch` |
| Stop containers (preserves volumes) | `make down` | `docker compose down` |
| Clean stopped containers & orphans (preserves volumes) | `make clean` | `docker compose --profile test --profile migrate down --remove-orphans` |
| Stream all logs | `make logs` | `docker compose logs -f` |
| Stream API logs | `make api-logs` | `docker compose logs -f api` |
| Rebuild images | `make build` | `docker compose build` |
| Check service health | — | `docker compose --profile test ps` |

> **Data Safety:** Never use `docker compose down -v` in routine workflows — it permanently destroys `postgres_data` and `postgres_test_data`.

---

## 5. Database Migrations

API startup never executes migrations automatically. Migrations run only when explicitly invoked via the isolated `migrate` service (`alpine:3.21` non-root user + pinned `goose v3.30.2`) using `POSTGRES_USER` (`MIGRATION_DATABASE_URL`):

| Action | Makefile | Windows PowerShell |
| --- | --- | --- |
| Inspect migration status | `make migrate-status` | `docker compose --profile migrate run --rm migrate status` |
| Apply pending migrations | `make migrate-up` | `docker compose --profile migrate run --rm migrate up` |

For running migrations against the isolated test database (`postgres-test`), run Goose against `TEST_MIGRATION_DATABASE_URL` as documented in [Database Development Workflow](database.md).

---

## 6. Running Tests

### Via Makefile (Linux/macOS/WSL/Git Bash)

```bash
make test
```

### Via Windows PowerShell

1. Ensure `postgres-test` is running (`127.0.0.1:5433`, separate `postgres_test_data` volume):
   ```powershell
   docker compose --profile test up -d postgres-test
   ```
2. Export `.env` variables in your PowerShell session and run unit, integration, vet, and build checks from `services/api/`:
   ```powershell
   Get-Content .env | Where-Object { $_ -match '^\s*[^#][^=]*=' } | ForEach-Object {
       $k, $v = $_ -split '=', 2
       [Environment]::SetEnvironmentVariable($k.Trim(), $v.Trim(), 'Process')
   }
   Push-Location services/api
   go test -count=1 ./...
   go test -tags=integration -count=1 ./...
   go vet -tags=integration ./...
   go build ./...
   Pop-Location
   ```

Integration tests execute under the restricted `arbah_test_app` (`arbah_app`) role and verify tenant RLS, authentication, onboarding, RBAC, custom domains, and `SECURITY DEFINER` privilege boundaries.

---

## 7. Local Frontend Integration (Astro & React)

During development, Astro (`apps/storefront`, default `http://localhost:4321`) and React Merchant Admin (`apps/admin`, default `http://localhost:5173`) run directly on the host outside Docker and communicate with the Dockerized API:

- Ensure `API_CORS_ALLOWED_ORIGINS` in `.env` includes `http://localhost:4321,http://localhost:5173` (wildcard `*` is prohibited when credentials are enabled).
- Point `PUBLIC_API_BASE_URL` (Astro) and `VITE_API_BASE_URL` (React) to `http://localhost:${API_PORT:-8080}/api/v1`.
- In development (`compose.override.yaml`), `SESSION_COOKIE_SECURE` is `"false"` so `HttpOnly` session cookies and CSRF cookies work over `http://localhost`.

---

## 8. Production Deployment Differences

Start production containers explicitly bypassing `compose.override.yaml`:

```bash
docker compose -f compose.yaml -f compose.prod.yaml up -d --build
```

Key differences enforced by [compose.yaml](file:///d:/Dev/Arbah/compose.yaml) + [compose.prod.yaml](file:///d:/Dev/Arbah/compose.prod.yaml):
- `compose.override.yaml` is **not** loaded — `postgres` does not expose any port on host interfaces, and `develop.watch` is absent.
- `APP_ENV=production`, `LOG_LEVEL=info`, and `SESSION_COOKIE_SECURE=true` are hard-enforced.
- `CSRF_SECRET`, `API_CORS_ALLOWED_ORIGINS`, and `TRUSTED_PROXIES` have no fallback defaults and fail fast if unset.
- `api` binds `127.0.0.1:${API_PORT:-8080}:8080` so TLS termination (Nginx, Caddy, Traefik, or Coolify/reverse proxy) runs in front and sets `X-Forwarded-Host` / `X-Forwarded-For` from an IP in `TRUSTED_PROXIES`.

---

## 9. Persistent Volumes & Backups

- `postgres_data` persists development/production database state across `docker compose down` / image rebuilds.
- `postgres_test_data` stores isolated integration test data separately.

### Logical Backup & Restore Verification

```powershell
# Create compressed logical backup from the postgres container
docker compose exec -T postgres pg_dump -U arbah_dev_user -d arbah_dev -Fc > arbah_dev.dump

# Verify/restore into an isolated database before relying on backups in production
Get-Content arbah_dev.dump -AsByteStream | docker compose exec -T postgres pg_restore -U arbah_dev_user -d arbah_restore_check --clean --if-exists
```

Production deployments must schedule automated off-host backups and periodically test restores before storing customer data.
