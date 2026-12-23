# Arbah API (`services/api`)

Go + Gin modular monolith backend for the Arbah multi-tenant white-label e-commerce platform.

> **Current Milestone (`feat/payment-foundation`):** Foundational HTTP server, typed environment configuration, structured JSON logging (`log/slog`), core middleware (`RequestID`, `AccessLog`, `Recovery`), security controls (CORS, CSRF, rate limiting, body size limits), PostgreSQL 18 `pgxpool` + transaction-local RLS (`WithTenantTx`, `WithAuthUserTx`), authentication/store-RBAC (`/api/v1/auth/*`), tenant onboarding (`/api/v1/tenants`), store & membership management, custom domains with DNS TXT verification, public storefront resolution, multi-tenant product catalog & inventory, MinIO/R2 media uploads, guest shopping cart (`/api/v1/public/cart*`), multi-tenant orders & lifecycle (`/api/v1/public/orders*`, `/api/v1/orders*`), and provider-independent payment architecture with Cash on Delivery (`/api/v1/public/payment-methods`, `/api/v1/payment-methods*`, `/api/v1/payments*`). Live payment gateway adapters and shipping/tax calculators will be added in upcoming milestones.

## Requirements

- **Go:** `1.26.0` or newer (tested on `go1.27.5`; `go 1.26.0` in [go.mod](go.mod))
- **PostgreSQL:** `18` (provided locally via root [compose.yaml](../../compose.yaml) using `postgres:18` on host port `5434`)

## Directory Structure

```text
services/api/
├── cmd/
│   └── api/
│       ├── main.go             # Process entrypoint, DB pool lifecycle & graceful shutdown
│       └── main_test.go
├── internal/
│   ├── config/                 # Typed env configuration & startup validation
│   │   ├── config.go
│   │   └── config_test.go
│   ├── middleware/             # RequestID, AccessLog, Recovery, Auth, CSRF, CORS, Rate Limiting
│   ├── modules/
│   │   ├── cart/               # Store-scoped guest shopping carts, server pricing & stock validation
│   │   ├── catalog/            # Products, hierarchical categories, variants, pricing & public catalog
│   │   ├── identity/           # Authentication, opaque sessions, Argon2id, store RBAC
│   │   ├── inventory/          # Row-locked stock items, adjustments & immutable movement history
│   │   ├── media/              # Presigned image upload authorization, verification & CRUD
│   │   ├── orders/             # Atomic checkout, snapshots, reservations, lifecycle & guest lookup
│   │   ├── payments/           # Provider-independent payments, COD collection, refunds & webhooks
│   │   ├── stores/             # Store management, memberships, custom domains, DNS verification, public resolution
│   │   └── tenants/            # Atomic multi-tenant onboarding
│   ├── platform/
│   │   ├── database/           # pgxpool initialization, bounded ping, and pool closing
│   │   │   ├── database.go
│   │   │   ├── database_test.go
│   │   │   └── integration_test.go
│   │   ├── logging/            # Structured JSON logger (log/slog)
│   │   └── storage/            # Provider-independent S3-compatible object storage (MinIO / R2)
│   └── server/                 # Gin engine, net/http.Server, health endpoints
│       ├── server.go
│       ├── server_test.go
│       └── integration_test.go
├── migrations/
│   └── README.md               # Goose v3.30.2 SQL migration workflow
├── go.mod
├── go.sum
└── README.md
```

## Configuration

Configuration is loaded from process environment variables at startup and validated before connecting to PostgreSQL or binding the HTTP server. Invalid values fail immediately with explicit variable errors (raw environment values and credentials are never echoed in logs or errors).

> **Note for Windows / Host Execution:** Docker Compose automatically interpolates values from the root `.env` file, **but running `go run ./cmd/api` directly on your host does not automatically load `.env`**. Export the variables in your PowerShell session before running the API or tests.

| Variable | Default | Allowed / Format | Description |
| --- | --- | --- | --- |
| `APP_ENV` | `development` | `development`, `test`, `staging`, `production` | Runtime environment (controls Gin mode and log `env` field) |
| `HTTP_ADDR` | `:8080` | `host:port` (port `0`–`65535`) | TCP bind address for the HTTP server |
| `HTTP_READ_TIMEOUT` | `5s` | Positive Go duration (e.g., `5s`) | Maximum duration for reading the entire request |
| `HTTP_WRITE_TIMEOUT` | `10s` | Positive Go duration (e.g., `10s`) | Maximum duration before timing out writes of the response |
| `HTTP_IDLE_TIMEOUT` | `60s` | Positive Go duration (e.g., `60s`) | Maximum idle keep-alive connection wait time |
| `HTTP_SHUTDOWN_TIMEOUT` | `10s` | Positive Go duration (e.g., `10s`) | Maximum grace period to drain active requests on `SIGINT`/`SIGTERM` |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` | Minimum structured log level |
| `DATABASE_URL` | *(required)* | `postgres://...` or `postgresql://...` | Primary PostgreSQL connection string for `pgxpool` |
| `DB_POOL_MAX_CONNS` | `10` | Integer `>= 1` | Maximum connections in `pgxpool` |
| `DB_POOL_MIN_CONNS` | `2` | Integer `0`–`DB_POOL_MAX_CONNS` | Minimum connections maintained in `pgxpool` |
| `DB_POOL_MAX_CONN_LIFETIME` | `1h` | Positive Go duration | Maximum lifetime of a pooled connection |
| `DB_POOL_MAX_CONN_IDLE_TIME` | `30m` | Positive Go duration | Maximum idle duration before closing a pooled connection |
| `DB_HEALTH_CHECK_PERIOD` | `1m` | Positive Go duration | Interval between background idle connection health checks |
| `TRUSTED_PROXIES` | *(empty)* | Comma-separated IPs or CIDRs | Reverse proxies trusted for client IP and `X-Forwarded-Host` |
| `DOMAIN_VERIFICATION_TTL` | `24h` | Positive Go duration | Lifetime of a DNS TXT domain verification challenge |
| `PUBLIC_RESOLUTION_CACHE_TTL` | `1m` | Positive Go duration | In-memory TTL for verified public storefront resolution lookups |
| `DOMAIN_VERIFY_RATE_LIMIT_PER_MINUTE` | `10` | Integer `1`–`10000` | Sustained per-IP rate limit for domain verification triggers |
| `DOMAIN_VERIFY_RATE_LIMIT_BURST` | `5` | Integer `1`–`1000` | Burst allowance for domain verification triggers |
| `CART_COOKIE_NAME` | `arbah_cart` | Valid HTTP cookie name | HttpOnly cookie carrying the guest cart opaque token |
| `CART_COOKIE_SECURE` | `false` (`true` in prod/staging) | Boolean | Enforce HTTPS-only transmission for the guest cart cookie |
| `CART_TTL` | `168h` | `1m`–`2160h` | Sliding guest cart expiration window |
| `CART_CLEANUP_RETENTION` | `0s` | `0s`–`2160h` | Grace duration after expiration before expired cart deletion |
| `ORDERS_LOOKUP_RATE_LIMIT_PER_MINUTE` | `20` | Integer `1`–`10000` | Sustained per-IP rate limit for guest order lookups |
| `ORDERS_LOOKUP_RATE_LIMIT_BURST` | `10` | Integer `1`–`1000` | Burst allowance for guest order lookups |

See the root [`.env.example`](../../.env.example) for dummy local development defaults, [Database Development Workflow](../../docs/development/database.md) for database setup, [Tenant Onboarding & Domains](../../docs/tenant-onboarding-and-domains.md), [Catalog & Inventory](../../docs/catalog-and-inventory.md), [Media & Object Storage](../../docs/media-storage.md), [Shopping Cart](../../docs/shopping-cart.md), [Orders & Lifecycle](../../docs/orders-lifecycle.md), and [Payments & COD](../../docs/payments-and-cod.md).

## Running Locally (Windows PowerShell)

1. Start PostgreSQL 18 from the repository root:
   ```powershell
   Copy-Item .env.example .env
   docker compose up -d postgres
   docker compose ps
   ```
2. Export environment variables in PowerShell and run the API from `services/api/`:
   ```powershell
   $env:APP_ENV = "development"
   $env:HTTP_ADDR = ":8080"
   $env:LOG_LEVEL = "debug"
   $env:DATABASE_URL = "postgres://arbah_dev_user:changeme-local-dev-only@127.0.0.1:5434/arbah_dev?sslmode=disable"
   go run ./cmd/api
   ```

At startup, the API initializes the `pgxpool` pool and performs a bounded `Ping` check before starting the HTTP listener. On `SIGINT` (`Ctrl+C`) or `SIGTERM`, the HTTP server drains active requests first and then cleanly closes the PostgreSQL pool.

## Health Endpoints

All responses return `application/json` and include an `X-Request-ID` response header.

### `GET /health/live`

Reports whether the API process is alive. Does **not** depend on PostgreSQL.

```json
{
  "status": "ok",
  "check": "live",
  "service": "arbah-api",
  "request_id": "9f86d081884c7d659a2feaa0c55ad015"
}
```

### `GET /health/ready`

Performs a bounded (`2s`) PostgreSQL ping check and returns `200 OK` when the API and database are ready, or `503 Service Unavailable` when PostgreSQL is unreachable (without exposing connection strings or internal database error details).

**Ready (`200 OK`):**
```json
{
  "status": "ok",
  "check": "ready",
  "service": "arbah-api",
  "request_id": "4b227777d4dd1fc61c6f884f48641d02"
}
```

**Unavailable (`503 Service Unavailable`):**
```json
{
  "status": "unavailable",
  "check": "ready",
  "service": "arbah-api",
  "request_id": "6e380959ce6dc60da5b7a9b8cccc0247"
}
```

## Verification & Testing

From `services/api/`:

```powershell
# Format, vet, build, and run unit tests (no Docker required)
gofmt -w .
go test ./...
go vet ./...
go build ./...
```

To run PostgreSQL integration tests (requires `postgres-test` running via `docker compose --profile test up -d postgres-test` and `TEST_DATABASE_URL` exported):

```powershell
$env:TEST_DATABASE_URL = "postgres://arbah_test_app:changeme-local-test-app-only@127.0.0.1:5433/arbah_test?sslmode=disable"
$env:TEST_MIGRATION_DATABASE_URL = "postgres://arbah_test_user:changeme-local-test-only@127.0.0.1:5433/arbah_test?sslmode=disable"
go test -tags=integration ./...
```

## Pricing, Shipping, Taxes & Discounts

Store-scoped shipping zones/methods, tax rules (inclusive/exclusive), discount codes/automatic promotions, and cart/order calculation endpoints are implemented under `internal/modules/pricing` and documented in [shipping.md](../../docs/shipping.md), [tax-engine.md](../../docs/tax-engine.md), and [discount-engine.md](../../docs/discount-engine.md).

## Building

From `services/api/`:

```powershell
go build -o bin/api.exe ./cmd/api
```
