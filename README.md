# Arbah — Multi-Tenant White-Label Commerce Platform

Arbah is a commercial, multi-tenant, white-label e-commerce platform designed to power multiple independent merchants and custom-domain storefronts from a single maintainable codebase.

> **Repository Status:** Go API foundation (`services/api`), multi-stage Dockerized API + PostgreSQL 18 + MinIO Compose environment, multi-tenant RLS, authentication/RBAC, tenant onboarding, custom domains, catalog/inventory/media/cart/orders/payments/pricing modules, Astro storefront (`apps/storefront`), and React merchant admin dashboard (`apps/admin`) are implemented incrementally per verified milestone. Empty placeholder modules are intentionally omitted.

## Core Capabilities (Planned)

- **Multi-tenancy & Isolation:** Merchant accounts (`tenants`), multiple storefronts per tenant (`stores`), verified custom domains, server-side tenant/store resolution, and PostgreSQL Row-Level Security (RLS) as defense in depth.
- **Storefront Experience:** Server-rendered / hybrid Astro + TypeScript storefront with per-store branding, themes, feature flags, SEO metadata, and fast page loads.
- **Merchant Administration:** React + TypeScript merchant dashboard with role-based access control (`platform-admin`, `tenant-owner`, `merchant-admin`, `staff`) and TanStack Router/Query.
- **Commerce Core:** Catalog, variants, inventory with transactional concurrency protection, server-authoritative cart/checkout/orders, immutable order snapshots, and pluggable payment provider adapters.

## Technology Stack

| Layer | Technology |
| --- | --- |
| Backend API | Go, Gin, modular monolith (`/api/v1`), OpenAPI |
| Database | PostgreSQL, `pgx`/`pgxpool`, `sqlc`, versioned SQL migrations |
| Storefront | Astro, TypeScript (strict), Tailwind CSS (SSR / hybrid) |
| Merchant Admin | React, TypeScript (strict), TanStack Router, TanStack Query, Tailwind CSS |
| Local Infra & Deploy | Docker, Docker Compose, VPS (API + PostgreSQL), Cloudflare R2 (media), Vercel (frontend direction) |

See [ADR-0001: Initial Technology Stack](docs/architecture/decisions/0001-initial-stack.md) for the rationale and trade-offs.

## Repository Structure

### Current Repository Layout

```text
.
├── .agents/                          # Workspace agent skills (managed via skills-lock.json)
├── docs/
│   ├── architecture/
│   │   ├── decisions/
│   │   │   └── 0001-initial-stack.md
│   │   └── overview.md
│   ├── development/
│   │   ├── database.md               # PostgreSQL 18, Compose, Goose, and testing guide
│   │   └── git-workflow.md
│   ├── docker-development.md         # Dockerized Go API, dev/prod Compose & workflows
│   ├── media-storage.md              # S3-compatible media uploads (MinIO dev / R2 prod)
│   ├── orders-lifecycle.md           # Order creation, reservations, lifecycle & guest lookup
│   ├── payments-and-cod.md           # Provider-independent payments, COD & webhook boundary
│   ├── shopping-cart.md              # Guest shopping cart, server pricing & RLS isolation
│   └── tenant-onboarding-and-domains.md
├── infra/
│   └── postgres/
│       └── init-runtime-role.sh
├── services/
│   └── api/                          # Go + Gin API, multi-stage Dockerfile, Goose migrations
├── .editorconfig
├── .env.example
├── .gitignore
├── compose.yaml                      # Production-safe base Compose (postgres, api, migrate, test)
├── compose.override.yaml             # Automatic local dev ports, settings & watch rebuilds
├── compose.prod.yaml                 # Explicit production override (no DB port exposure)
├── GEMINI.md                         # Engineering standards, domain rules, and priorities
├── Makefile                          # Common dev/migrate/test commands
├── README.md
└── skills-lock.json
```

### Target Monorepo Layout

Directories below will be introduced incrementally as each vertical slice is implemented (see [Architecture Overview](docs/architecture/overview.md)):

```text
apps/
  storefront/                         # Astro + TypeScript storefront
  admin/                              # React + TypeScript merchant dashboard
services/
  api/                                # Go + Gin modular monolith backend
    cmd/api/
    internal/
      platform/                       # config, database, logging, middleware
      modules/                        # domain modules added per feature milestone
    migrations/
    sql/
    go.mod
    go.sum
packages/
  contracts/                          # shared API schemas/types (when needed)
infra/
  docker/
  compose/
docs/
  architecture/
    decisions/
  development/
```

## Getting Started

1. Review the engineering rules and priorities in [GEMINI.md](GEMINI.md).
2. Copy `.env.example` to `.env` (never commit `.env`):
   ```powershell
   Copy-Item .env.example .env
   ```
3. Build and start PostgreSQL 18 and the Dockerized Go API:
   ```powershell
   docker compose up -d --build
   docker compose ps
   ```
4. Check or apply database migrations via the explicit `migrate` profile:
   ```powershell
   docker compose --profile migrate run --rm migrate status
   docker compose --profile migrate run --rm migrate up
   ```
5. Verify the API health endpoints (replace `8080` with `API_PORT` if customized in `.env`):
   ```powershell
   Invoke-WebRequest http://127.0.0.1:8080/health/live -UseBasicParsing
   Invoke-WebRequest http://127.0.0.1:8080/health/ready -UseBasicParsing
   ```

See [Docker Development Guide](docs/docker-development.md) for `Makefile` targets, Windows PowerShell test commands, production Compose configuration (`compose.prod.yaml`), and local frontend integration.

## Documentation

- [Project Engineering Guide (GEMINI.md)](GEMINI.md)
- [Architecture Overview](docs/architecture/overview.md)
- [ADR-0001: Initial Stack](docs/architecture/decisions/0001-initial-stack.md)
- [Docker Development Environment](docs/docker-development.md)
- [Database Development Workflow](docs/development/database.md)
- [Shopping Cart System](docs/shopping-cart.md)
- [Orders & Order Lifecycle](docs/orders-lifecycle.md)
- [Payments & Cash on Delivery](docs/payments-and-cod.md)
- [Shipping Configuration](docs/shipping.md)
- [Tax Engine & Decimal Calculations](docs/tax-engine.md)
- [Discount & Promotion Engine](docs/discount-engine.md)
- [Public Storefront (Astro)](docs/storefront.md)
- [Store Admin Dashboard (React)](docs/admin-dashboard.md)
- [Production Hardening & VPS Deployment](docs/production-deployment.md)
- [Tenant Onboarding & Custom Domains](docs/tenant-onboarding-and-domains.md)
- [API Service Guide](services/api/README.md)
- [Git & GitHub Workflow](docs/development/git-workflow.md)
