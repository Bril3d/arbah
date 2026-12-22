# Arbah — Multi-Tenant White-Label Commerce Platform

Arbah is a commercial, multi-tenant, white-label e-commerce platform designed to power multiple independent merchants and custom-domain storefronts from a single maintainable codebase.

> **Repository Status:** Go API foundation (`services/api`) and local PostgreSQL 18 Docker Compose infrastructure are implemented. Storefront (`apps/storefront`), merchant admin (`apps/admin`), and business domain schemas/modules will be added incrementally per verified milestone. Empty placeholder modules are intentionally omitted.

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
│   └── development/
│       ├── database.md               # PostgreSQL 18, Compose, Goose, and testing guide
│       └── git-workflow.md
├── services/
│   └── api/                          # Go + Gin API + pgxpool + Goose migrations
├── .editorconfig
├── .env.example
├── .gitignore
├── compose.yaml                      # PostgreSQL 18 dev & isolated test services
├── GEMINI.md                         # Engineering standards, domain rules, and priorities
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
3. Start the local PostgreSQL 18 development container:
   ```powershell
   docker compose up -d postgres
   docker compose ps
   ```
4. Set `DATABASE_URL` in your PowerShell session and run the Go API (see [Database Development Guide](docs/development/database.md) and [API README](services/api/README.md)):
   ```powershell
   $env:DATABASE_URL = "postgres://arbah_dev_user:changeme-local-dev-only@127.0.0.1:5434/arbah_dev?sslmode=disable"
   cd services/api
   go run ./cmd/api
   ```

## Documentation

- [Project Engineering Guide (GEMINI.md)](GEMINI.md)
- [Architecture Overview](docs/architecture/overview.md)
- [ADR-0001: Initial Stack](docs/architecture/decisions/0001-initial-stack.md)
- [Database Development Workflow](docs/development/database.md)
- [API Service Guide](services/api/README.md)
- [Git & GitHub Workflow](docs/development/git-workflow.md)
