# Database Development Workflow

This guide documents PostgreSQL 18 infrastructure, connection pooling, health checks, Docker Compose setup, Goose SQL migrations, integration testing, and security practices for Arbah.

## 1. PostgreSQL Version Selection

Arbah targets **PostgreSQL 18** (`postgres:18` official Docker image, never floating `latest`).

- **Persistent Volume Layout:** Starting with PostgreSQL 18, the official Docker image stores versioned cluster data under `/var/lib/postgresql/<major>/docker` and defines `/var/lib/postgresql` as the volume root. `compose.yaml` mounts persistent named volumes at `/var/lib/postgresql`.
- **Driver Compatibility:** `services/api` uses `github.com/jackc/pgx/v5` (`v5.13.0`) with `pgxpool` (compatible with Go `1.26+` / `1.27.5` and PostgreSQL 18). No ORM is used.

## 2. Connection Pool & Readiness Architecture

The `services/api/internal/platform/database` package manages `pgxpool.Pool`:

- **Startup Validation:** `config.Load()` validates `DATABASE_URL` and pool bounds (`DB_POOL_MAX_CONNS`, `DB_POOL_MIN_CONNS`, `DB_POOL_MAX_CONN_LIFETIME`, `DB_POOL_MAX_CONN_IDLE_TIME`, `DB_HEALTH_CHECK_PERIOD`) without echoing raw connection strings or passwords.
- **Explicit Connectivity Check:** `database.New()` parses `DATABASE_URL`, configures `pgxpool.Config`, initializes the pool, and immediately executes a bounded `Ping` (`5s` timeout). If PostgreSQL is unreachable, the pool is closed and API startup fails clearly.
- **Readiness vs. Liveness:**
  - `GET /health/live` checks only that the HTTP process is alive (`200 OK`), independent of PostgreSQL.
  - `GET /health/ready` runs a bounded (`2s`) database `Ping` via the `server.ReadinessChecker` interface: returns `200 OK` when PostgreSQL responds and `503 Service Unavailable` when unavailable—never exposing connection strings, hostnames, or internal SQL/driver errors to clients.
- **Graceful Shutdown:** On `SIGINT`/`SIGTERM`, `cmd/api/main.go` drains in-flight HTTP requests before calling `db.Close()` to release pooled connections and stop background health-check goroutines.

## 3. Local Docker Compose Setup

Root [`compose.yaml`](../../compose.yaml) defines two isolated PostgreSQL 18 services bound strictly to `127.0.0.1` (no public network exposure):

| Service | Compose Profile | Default Host Port | Named Volume | Purpose |
| --- | --- | --- | --- | --- |
| `postgres` | *(default)* | `127.0.0.1:5434` (`POSTGRES_PORT`) | `postgres_data` | Local development database |
| `postgres-test` | `test` | `127.0.0.1:5433` (`POSTGRES_TEST_PORT`) | `postgres_test_data` | Isolated integration test database |

Both services use `pg_isready` health checks and completely separate named volumes. Starting the default environment (`docker compose up -d postgres`) does not start `postgres-test`.

> **Why Port `5434`:** Host port `5434` is used by default for Docker Compose `postgres` so it does not conflict with any host-installed PostgreSQL service listening on `5432` (such as Windows `postgresql-x64-16`), while container-internal PostgreSQL still listens on standard port `5432`.

## 4. Windows PowerShell Commands

### Initialize `.env` (one-time)

```powershell
Copy-Item .env.example .env
```

Never commit `.env` or real credentials.

### Start and Inspect Databases

```powershell
# Start the development database
docker compose up -d postgres

# Start the isolated test database (only when running integration tests)
docker compose --profile test up -d postgres-test

# Check service health
docker compose ps

# View development database logs
docker compose logs -f postgres

# Stop services without deleting data volumes
docker compose down
```

> **Caution:** Never run `docker compose down -v` in routine workflows—it permanently deletes named database volumes (`postgres_data` / `postgres_test_data`).

### Configure Environment Variables in PowerShell

Docker Compose reads `.env` for container interpolation, **but `go run` and `go test` on the host do not automatically load `.env`**. Set variables in your PowerShell session:

```powershell
# Development API runtime (restricted arbah_app_user role on port 5434)
$env:DATABASE_URL = "postgres://arbah_app_user:changeme-local-app-only@127.0.0.1:5434/arbah_dev?sslmode=disable"

# Development migration owner (runs Goose DDL migrations on port 5434)
$env:MIGRATION_DATABASE_URL = "postgres://arbah_dev_user:changeme-local-dev-only@127.0.0.1:5434/arbah_dev?sslmode=disable"

# Integration test runtime (restricted arbah_test_app role on port 5433)
$env:TEST_DATABASE_URL = "postgres://arbah_test_app:changeme-local-test-app-only@127.0.0.1:5433/arbah_test?sslmode=disable"

# Integration test migration owner (runs Goose DDL migrations on port 5433)
$env:TEST_MIGRATION_DATABASE_URL = "postgres://arbah_test_user:changeme-local-test-only@127.0.0.1:5433/arbah_test?sslmode=disable"
```

### Run Tests

```powershell
cd services/api

# Run unit tests (no Docker required)
go test ./...

# Run PostgreSQL integration tests (requires postgres-test + TEST_DATABASE_URL)
go test -tags=integration ./...
```

Integration tests fail immediately if `TEST_DATABASE_URL` is missing, does not target a test database, or matches `DATABASE_URL`. They never touch the development database or run `DROP DATABASE`.

## 5. Migrations (Goose `v3.30.2`)

SQL migrations live in [`services/api/migrations/`](../../services/api/migrations/README.md) and use **Goose** (`github.com/pressly/goose/v3` pinned at `v3.30.2`).

- Migrations are **explicit operations**—never run automatically on API startup.
- Always run Goose using `MIGRATION_DATABASE_URL` (the table-owner role), **never** the restricted `DATABASE_URL` runtime role.

From `services/api/` (with `MIGRATION_DATABASE_URL` set):

```powershell
go run github.com/pressly/goose/v3/cmd/goose@v3.30.2 -dir migrations postgres $env:MIGRATION_DATABASE_URL status
go run github.com/pressly/goose/v3/cmd/goose@v3.30.2 -dir migrations postgres $env:MIGRATION_DATABASE_URL up
go run github.com/pressly/goose/v3/cmd/goose@v3.30.2 -dir migrations postgres $env:MIGRATION_DATABASE_URL down
```

See [`services/api/migrations/README.md`](../../services/api/migrations/README.md) for naming conventions, `-- +goose Up` / `-- +goose Down` blocks, and rollback rules.

## 6. Security Precautions & Multi-Tenant RLS

- **Parameterized SQL only:** Never concatenate user input into SQL strings; always use `pgx` positional parameters (`$1`, `$2`, ...).
- **Least privilege:** Runtime connections (`DATABASE_URL` / `TEST_DATABASE_URL`) use a restricted `arbah_app` member role (`NOSUPERUSER`, `NOBYPASSRLS`) that does not own tables.
- **Multi-Tenant RLS & Transaction Context:** See [Multi-Tenant Architecture & RLS](../multi-tenancy.md) for the schema, `FORCE ROW LEVEL SECURITY` policies, and `DB.WithTenantTx` transaction-local context helper.
