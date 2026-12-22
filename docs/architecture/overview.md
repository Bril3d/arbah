# Architecture Overview

## Purpose

Arbah is a commercial multi-tenant, white-label e-commerce platform engineered to run multiple independent merchants and custom-domain storefronts from a single codebase, with a clean path from a shared SaaS deployment to optional dedicated deployments for larger merchants.

## Proposed Monorepo Structure

The repository follows a monorepo layout separating deployable apps, backend services, shared contracts, infrastructure definitions, and documentation. Directories and backend modules are created **only when implementing a real milestone**—no empty placeholder modules are generated ahead of time.

```text
arbah/
├── apps/
│   ├── storefront/                 # Astro + TypeScript + Tailwind CSS (SSR/hybrid storefront)
│   └── admin/                      # React + TypeScript + TanStack Router/Query (merchant dashboard)
├── services/
│   └── api/                        # Go + Gin modular monolith (/api/v1)
│       ├── cmd/
│       │   └── api/                # Application entry point & composition root
│       ├── internal/
│       │   ├── platform/           # Cross-cutting infrastructure (config, db, logging, middleware, auth)
│       │   └── modules/            # Bounded business modules (added per vertical slice):
│       │       ├── identity/       # Users, sessions, password resets, MFA/verification
│       │       ├── tenants/        # Merchant accounts and memberships
│       │       ├── stores/         # Storefronts, custom domains, verification, themes, settings
│       │       ├── catalog/        # Products, variants, categories, media metadata
│       │       ├── inventory/      # Stock levels, reservations, auditable adjustments
│       │       ├── carts/          # Shopping carts and line items
│       │       ├── checkout/       # Server-side pricing, tax, shipping calculation, idempotency
│       │       ├── orders/         # Order snapshots, state machine, fulfillment tracking
│       │       ├── payments/       # Provider adapters, webhook verification, idempotent processing
│       │       ├── customers/      # Store-scoped customer profiles and addresses
│       │       ├── shipping/       # Zones, rates, and fulfillment rules
│       │       └── promotions/     # Discounts, coupons, and eligibility rules
│       ├── migrations/             # Versioned SQL migrations (reversible or documented rollback)
│       ├── sql/                    # sqlc query definitions and generated typed queries
│       ├── go.mod
│       └── go.sum
├── packages/
│   └── contracts/                  # OpenAPI specs and shared API types (added when useful)
├── infra/
│   ├── docker/                     # Multi-stage Dockerfiles (non-root runtime containers)
│   └── compose/                    # Local dev and VPS Docker Compose definitions
└── docs/
    ├── architecture/
    │   ├── overview.md
    │   └── decisions/              # Architecture Decision Records (ADRs)
    └── development/
        └── git-workflow.md
```

## Architectural Principles

### 1. Modular Monolith Backend

- The Go backend (`services/api`) is structured as a modular monolith with explicit package boundaries separating HTTP transport, domain logic, persistence, and infrastructure.
- Modules communicate through explicit Go interfaces and constructor-injected dependencies—no circular imports, no god packages, and no microservices unless justified by measurable scale or isolation constraints.
- Business rules (pricing, totals, stock validation, state transitions, authorization) live exclusively on the backend, never only in the storefront or admin UI.

### 2. Multi-Tenancy and Data Isolation (Critical Security Boundary)

- **Tenants vs. Stores:** A `tenant` represents the merchant security boundary; a tenant can own one or more `stores` (storefronts), each with one or more verified custom domains, themes, and configuration.
- **Server-Side Domain & Auth Resolution:**
  - Storefront hostnames are normalized, validated, and resolved server-side to a verified store record. Forwarded host/protocol headers are trusted only from configured trusted proxies.
  - Client-supplied `tenant_id`, `store_id`, roles, or permissions are never trusted as authorization proof. Every protected request resolves the authenticated session, active tenant membership, and store access on the server.
- **Database Isolation & Planned PostgreSQL RLS Strategy:**
  - Tenant/store-owned tables carry explicit `tenant_id` (and `store_id` where applicable) with foreign keys, `NOT NULL`, and composite uniqueness constraints (e.g., `(tenant_id, slug)` or `(store_id, sku)`).
  - Every tenant-owned query is parameterized and scoped to the authorized tenant/store.
  - **PostgreSQL Row-Level Security (RLS) plan:** Once tenant/store schemas are introduced, PostgreSQL RLS policies will provide defense in depth on tenant-owned tables. Because the API uses `pgxpool` connection pooling, tenant context will always be set transaction-locally inside an explicit transaction (`SELECT set_config('app.current_tenant_id', $1, true)`), ensuring pooled connections never leak tenant state across requests and missing context fails closed.
  - Application database roles will avoid `SUPERUSER` / `BYPASSRLS` privileges so RLS policies remain enforced.
  - Every tenant-owned module requires automated cross-tenant isolation tests against real PostgreSQL.

### 3. Database Infrastructure & Connection Lifecycle

- **PostgreSQL 18 (`postgres:18`):** Standardized across local Docker development and isolated integration testing (`compose.yaml`).
- **`pgx/v5` (`pgxpool`):** Direct typed SQL access without an ORM; pool bounds (`DB_POOL_MAX_CONNS`, `DB_POOL_MIN_CONNS`), lifetimes, idle timeouts, and background health checks are configured via environment variables and validated at startup.
- **Lifecycle & Readiness:** Startup validates connectivity with a bounded `Ping` before accepting HTTP traffic; `/health/live` remains independent of the database while `/health/ready` performs a bounded ping returning `503` when PostgreSQL is unavailable. Graceful shutdown drains HTTP requests before closing `pgxpool`.
- **Migrations (`pressly/goose/v3`):** Plain SQL migrations under `services/api/migrations/` run as explicit operational commands—never automatically during API startup.

### 3. Authentication & Authorization

- Browser authentication for storefront and admin uses opaque server-side sessions stored in `HttpOnly`, `SameSite`, and (in production) `Secure` cookies, paired with CSRF protection for state-changing requests.
- Passwords are hashed using Argon2id via a maintained Go library.
- Role scopes (`platform-admin`, `tenant-owner`, `merchant-admin`, `staff`, `customer`) are strictly separated and verified server-side per endpoint.

### 4. Money, Time, and Consistency

- Monetary values use exact integer minor units or fixed-point decimal representations—never floating-point types—paired with explicit currency codes and rounding rules.
- Timestamps use `TIMESTAMPTZ` in UTC internally; store time zones are applied only for presentation or explicit local-time business rules.
- Multi-step state mutations (checkout, inventory reservation/deduction, order creation, webhook processing) execute inside database transactions with appropriate locking and idempotency keys.

### 5. Frontend Separation

- **Storefront (`apps/storefront`):** Astro + TypeScript with SSR/hybrid rendering for tenant-aware pages, minimal client-side JavaScript, strong SEO, and semantic/accessible markup. Dynamic catalog, pricing, inventory, cart, checkout, and account routes are never statically cached across tenants.
- **Merchant Admin (`apps/admin`):** React + TypeScript SPA using TanStack Router and TanStack Query. Server state lives in TanStack Query; local state is reserved for transient UI state.

### 6. Deployment & Infrastructure Direction

- **Local Development:** Docker Compose running PostgreSQL (with persistent named volume) and supporting services.
- **Production Direction:** Go API and PostgreSQL on a VPS (deployable via standard Docker Compose, with Coolify optional and never a hard dependency), Cloudflare R2 (private defaults) for product media, and Vercel for Astro/React frontends if compatible with the custom-domain architecture.
- Avoid unnecessary infrastructure (Kubernetes, Redis, message brokers) until a concrete operational requirement demands it.

## Implementation Roadmap

Work proceeds in small, vertically integrated, tested milestones (per `GEMINI.md` §14):

1. Repository foundation & Git workflow *(completed)*
2. Backend skeleton, configuration, structured logging, middleware, `/health/live` & `/health/ready` *(completed)*
3. PostgreSQL 18 Docker Compose, `pgxpool` connection pool, DB readiness, Goose migrations & integration tests *(current milestone)*
4. Tenant/store/domain PostgreSQL schema, RLS policies & isolation tests
5. Identity, sessions, memberships, roles & RBAC enforcement
6. Store configuration, verified domains, themes & feature flags
7. Catalog, categories, variants & media
8. Inventory & auditable stock adjustments
9. Cart & checkout
10. Orders & payment provider adapters
11. Shipping, promotions & customer management
12. Admin workflows, storefront polish, observability, backups & deployment hardening
