# ADR-0001: Initial Technology Stack

- **Status:** Accepted
- **Date:** 2026-12-22
- **Deciders:** Platform Architecture / Engineering

## Context

Arbah is a commercial multi-tenant, white-label e-commerce platform intended to serve multiple independent merchants and custom-domain storefronts from a single codebase, while remaining maintainable and deployable both as a shared SaaS and as optional dedicated customer deployments.

We need an initial technology stack that provides:
- Strong static typing, predictable concurrency, and low operational overhead for the core commerce API.
- Robust relational integrity, transactional guarantees, and Row-Level Security (RLS) for strict tenant isolation.
- Fast, SEO-friendly, multi-tenant storefront rendering with minimal client-side JavaScript.
- A responsive, type-safe single-page application for merchant operations.
- Reproducible local development and straightforward VPS/cloud deployment without premature infrastructure complexity.

## Decision

We adopt the following initial stack (as defined in `GEMINI.md`):

### Backend
- **Language & HTTP Framework:** Go with Gin, structured as a **modular monolith** exposing a versioned REST JSON API under `/api/v1` documented via OpenAPI.
- **Database & Access:** PostgreSQL with `pgx`/`pgxpool` and `sqlc` for type-safe SQL queries, plus a single consistent versioned SQL migration tool (selected when the API module is initialized).

### Storefront
- **Framework:** Astro + TypeScript (strict mode) + Tailwind CSS, using SSR or hybrid rendering for tenant-aware pages (static generation only for genuinely static, non-tenant content).

### Merchant Admin
- **Framework:** React + TypeScript (strict mode) + TanStack Router + TanStack Query + Tailwind CSS, with a single consistent accessible UI component system selected before adding UI dependencies.

### Infrastructure & Hosting Direction
- **Local Development:** Docker and Docker Compose with persistent PostgreSQL storage.
- **Object Storage:** Cloudflare R2 for product media with private storage defaults.
- **Initial Hosting:** VPS running Go API and PostgreSQL via standard Docker Compose (Coolify optional, never required); Vercel as the initial direction for Astro storefront and React admin if compatible with the custom-domain model.
- **Deferred Infrastructure:** Kubernetes, Redis, and message brokers are explicitly deferred until a concrete requirement justifies them.

## Alternatives Considered

- **Microservices from day one:** Rejected due to operational overhead, distributed transaction complexity, and slower iteration for a small team. The modular monolith preserves clean domain boundaries if extraction is ever needed later.
- **Node.js / TypeScript monolith backend:** Viable, but Go + `pgx` + `sqlc` offers superior single-binary deployment, predictable memory usage on VPS hardware, explicit error handling, and strong concurrency semantics.
- **Purely static storefront (SSG):** Rejected because multi-tenant custom domains, dynamic inventory, pricing, carts, checkout, and customer sessions require request-time server resolution.
- **NoSQL / document database:** Rejected because e-commerce inventory, orders, ledger/money consistency, and multi-tenant relational/RLS constraints strongly benefit from PostgreSQL ACID transactions and relational constraints.

## Consequences

### Positive
- Single-binary Go backend and standard PostgreSQL simplify deployment, backups, and dedicated customer installs.
- `sqlc` + PostgreSQL RLS keep SQL explicit, auditable, and isolated without ORM magic hiding queries.
- Astro SSR/hybrid maximizes storefront performance and SEO while React + TanStack Query optimizes interactive merchant workflows.

### Trade-offs & Mitigations
- **Cross-language contracts (Go API + TypeScript frontends):** Mitigated by maintaining OpenAPI specifications and generating or validating contracts in `packages/contracts/` when useful.
- **Single PostgreSQL database initially:** Requires disciplined transaction-local tenant scoping, RLS policies, and mandatory cross-tenant isolation tests in every tenant-owned module.
- **Hosting constraints:** Vercel custom-domain limits for white-label multi-tenancy must be verified before production; Astro's adapter model allows relocating storefront SSR to a VPS/container if needed.
