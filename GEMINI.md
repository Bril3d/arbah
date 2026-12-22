# GEMINI.md — Multi-tenant White-label Commerce Platform

## 1. Project mission

Build a production-minded, reusable e-commerce platform that can power multiple independent merchants from one codebase.

The platform must support:
- Multiple merchant accounts (tenants).
- One or more storefronts per tenant.
- A custom domain for each storefront, with domain verification.
- Per-store branding, themes, settings, and feature configuration.
- Separate merchant administration and role-based permissions.
- Product catalog, variants, inventory, carts, checkout, orders, payments, customers, shipping, and promotions.
- A maintainable path from a shared SaaS deployment to optional dedicated deployments for larger customers.

This is a commercial product intended to be maintained and resold as a platform. Prefer reusable configuration and modules over copying/forking the codebase for each merchant.

## 2. Agreed technology direction

Treat these as the current defaults. Before changing one, explain the reason and trade-offs.

### Backend
- Language: Go.
- HTTP framework: Gin.
- Architecture: modular monolith initially; do not introduce microservices without a demonstrated need.
- Database: PostgreSQL.
- Database access: pgx/pgxpool and sqlc for typed queries where appropriate.
- Schema changes: versioned SQL migrations. Use one migration tool consistently; inspect the repository before selecting or adding one.
- API style: versioned REST JSON API, starting at `/api/v1`.
- API documentation: OpenAPI.

### Storefront
- Astro + TypeScript.
- Tailwind CSS.
- Use SSR or hybrid rendering for tenant-aware storefront pages.
- Use static generation only for content that is genuinely static.
- Product, price, inventory, cart, checkout, and account data must not be treated as permanently static.
- Preserve SEO, accessible markup, responsive layouts, and fast page loading.

### Merchant admin
- React + TypeScript.
- TanStack Router for routing.
- TanStack Query for server state and API caching.
- Use a consistent accessible component system. Do not add a UI library until the project has selected one.

### Infrastructure
- Docker and Docker Compose for reproducible local development.
- PostgreSQL must have persistent storage in any persistent environment.
- Cloudflare R2 is the preferred object-storage direction for product media.
- Vercel is the initial preferred hosting direction for the Astro storefront and admin, if it fits the required custom-domain model.
- Run the Go API and PostgreSQL on a VPS initially.
- Coolify is optional deployment tooling, not an architectural dependency. Keep deployment possible with ordinary Docker Compose.
- Do not introduce Kubernetes, Redis, message brokers, or other infrastructure until a concrete requirement justifies them.

If the actual repository differs from these defaults, inspect it first and describe the difference before making disruptive changes.

## 3. Architecture principles

### Modular monolith first
Organize the Go API into clear business modules with explicit boundaries. Keep transport handlers, business logic, persistence, and infrastructure concerns separate.

Prefer:
- Small, cohesive packages.
- Explicit interfaces where they provide a real boundary or improve testing.
- Dependency injection through constructors.
- Simple control flow.
- Standard library functionality where sufficient.

Avoid:
- Microservices for hypothetical future scale.
- Giant service files or god packages.
- Circular dependencies.
- Premature abstraction and generic frameworks.
- Duplicated business logic between storefront and admin.

### Suggested backend structure

Adapt this to the actual repository rather than blindly creating every directory:

```text
apps/
  storefront/                 # Astro storefront
  admin/                      # React merchant dashboard
services/
  api/
    cmd/api/                  # application entry point
    internal/
      platform/               # config, database, logging, middleware
      modules/
        identity/
        tenants/
        stores/
        catalog/
        inventory/
        carts/
        checkout/
        orders/
        payments/
        customers/
        shipping/
        promotions/
    migrations/
    sql/
    go.mod
packages/
  contracts/                  # shared API schemas/types only if useful
infra/
  docker/
  compose/
docs/
  architecture/
  decisions/
```

Do not create empty placeholder modules. Add a module when implementing a real feature.

## 4. Multi-tenancy and isolation — critical

Security boundaries between merchants are a core product requirement, not a later enhancement.

### Domain and request resolution
- A storefront domain must be mapped server-side to a verified store/domain record.
- Normalize and validate hostnames before lookup.
- Trust forwarded host/protocol headers only when the request comes through a configured trusted proxy.
- Never trust a tenant ID, store ID, role, or permission supplied by the browser as proof of access.
- Resolve the authenticated user, tenant membership, and store access on the server for every protected operation.
- A user may belong to more than one tenant; always verify the active membership and requested store access.

### Data model
- Treat a tenant as the merchant/customer security boundary.
- Model stores separately so a tenant can operate more than one storefront in the future.
- Store-owned records should carry the appropriate `tenant_id` and `store_id`.
- Use foreign keys, NOT NULL constraints, unique constraints, and check constraints to enforce valid relationships.
- Tenant-scoped unique values should generally use composite uniqueness, such as `(tenant_id, slug)` or `(store_id, sku)`, where that matches the domain.
- Add indexes for actual tenant-scoped lookup paths. Common indexes often begin with the relevant tenant/store key.
- Do not use a single global slug or SKU constraint if the business rule is scoped to a tenant or store.

### Query isolation
- Every tenant-owned query must be scoped by the authorized tenant/store.
- Do not rely only on frontend filtering.
- Use PostgreSQL Row-Level Security (RLS) as defense in depth where appropriate.
- If using RLS with a connection pool, set tenant context transaction-locally (for example, with `set_config(..., true)`) inside the transaction. Never leave tenant state on a pooled connection between requests.
- Make missing tenant context fail closed.
- Document any intentionally cross-tenant operation and restrict it to explicitly authorized platform administration.
- Never add a “temporary” unscoped query to make a feature work.

### Required isolation tests
For each tenant-owned module, test that:
- Tenant A cannot read Tenant B's records.
- Tenant A cannot update or delete Tenant B's records by guessing IDs.
- A user without membership cannot access a tenant's admin data.
- A store domain resolves only to its configured store.
- Changing a client-supplied tenant/store identifier cannot bypass server-side authorization.

Treat a cross-tenant data leak as a release-blocking security defect.

## 5. Identity, authentication, and authorization

- Do not implement cryptographic primitives or password storage schemes from scratch.
- Use a maintained, well-reviewed Go library for session management and password hashing.
- Prefer opaque server-side sessions for browser-based storefront/admin authentication.
- Store session identifiers in cookies with `HttpOnly`, `Secure` in production, and an appropriate `SameSite` policy.
- Add CSRF protection for cookie-authenticated state-changing requests.
- Never store browser session tokens or access tokens in `localStorage`.
- Hash passwords using Argon2id through a maintained implementation and sensible parameters; never store plaintext passwords.
- Make email verification, password reset, session revocation, and rate limiting part of the authentication design.
- Use OIDC/OAuth only through established libraries and provider flows.
- Enforce authorization server-side on every protected endpoint.
- Keep platform-admin, tenant-owner, merchant-admin, staff, and customer permissions distinct.
- Do not assume that authentication implies authorization.

Before choosing an auth library, inspect its maintenance status, security history, compatibility with Gin, and session/cookie model. Explain the choice before adding it.

## 6. E-commerce domain rules

Keep business rules in backend modules, not only in UI code.

### Catalog and inventory
- Support products, variants, categories, product media, and store-specific catalog settings.
- Define SKU uniqueness scope explicitly.
- Validate prices, stock changes, and product status on the server.
- Protect stock updates from race conditions using transactions and appropriate locking or conditional updates.
- Keep inventory adjustments auditable.

### Carts, checkout, and orders
- Recalculate prices, discounts, shipping, taxes, and totals on the server at checkout.
- Never trust totals sent by the browser.
- Use transactions for operations that must commit together.
- Use idempotency keys for retryable checkout/payment operations where appropriate.
- Persist an order snapshot so later catalog edits do not rewrite historical order details.
- Define explicit order and payment state transitions; reject invalid transitions.
- Do not mark an order paid merely because the browser returns from a payment page.

### Payments
- Put payment providers behind a provider-specific adapter/interface.
- Verify webhook signatures using the provider's official mechanism.
- Make webhook processing idempotent.
- Never log secrets, full card data, or sensitive payment credentials.
- Keep payment-provider configuration scoped to the correct tenant/store.

### Money, currency, and time
- Never use floating-point types for monetary calculations.
- Use exact decimal or integer-minor-unit representation with explicit rounding rules.
- Store the currency code with monetary values.
- Use `TIMESTAMPTZ` for real-world instants and UTC internally.
- Apply store locale/time-zone preferences only for presentation and business rules that explicitly require local time.

## 7. API conventions

- Use `/api/v1` for the initial API version.
- Keep request/response DTOs separate from database models.
- Validate all external input at the API boundary.
- Use parameterized SQL; never concatenate user input into SQL statements.
- Return consistent error shapes and appropriate HTTP status codes.
- Do not expose stack traces, SQL errors, secrets, or internal implementation details to clients.
- Add request IDs and structured logs.
- Apply request size limits, timeouts, rate limits, and explicit CORS allowlists.
- Keep CORS narrow; do not use wildcard origins with credentialed requests.
- Generate or update OpenAPI documentation when endpoints change.
- Keep API contracts backward-compatible where practical; document breaking changes.

## 8. Frontend rules

- Use TypeScript strict mode.
- Keep components small and focused.
- Keep server state in TanStack Query in the admin; avoid duplicating it in local state.
- Use local component state only for transient UI state.
- Do not put secrets or privileged credentials in frontend code.
- Never treat hidden UI controls as authorization.
- Handle loading, empty, validation, success, and error states.
- Build mobile-first, accessible interfaces with keyboard support and visible focus states.
- Use semantic HTML and meaningful labels.
- Avoid generic template-looking UI. Follow the selected brand direction and create a consistent design system.
- Avoid unnecessary client-side JavaScript on the Astro storefront.
- Add analytics or tracking only with an explicit product requirement and privacy review.

## 9. Security baseline

For every feature, consider authentication, authorization, tenant isolation, validation, abuse/rate limiting, data exposure, and auditability.

- Keep secrets in environment variables or a secret manager; never commit `.env` files or credentials.
- Provide `.env.example` with dummy values only.
- Validate and normalize input at trust boundaries.
- Use parameterized queries.
- Escape output appropriately; do not construct unsafe HTML.
- Restrict file upload types, size, and content; use generated object names and private storage defaults where appropriate.
- Do not expose private object-storage buckets.
- Set secure HTTP headers.
- Keep dependencies minimal and maintained.
- Review skill files, scripts, MCP servers, and generated commands before granting filesystem, shell, or network access.
- Do not bypass a security scanner warning with `--bypass-audit` just to install a skill.
- Do not run destructive commands, database resets, production migrations, deployments, or paid-resource changes without explicit user approval.

## 10. Testing and quality

Write tests with features; do not postpone all testing until the end.

Backend:
- Unit-test business rules.
- Integration-test PostgreSQL queries and transactions against PostgreSQL, not only mocks.
- Test validation, authorization, and tenant isolation.
- Test concurrent inventory/checkout behavior where relevant.
- Test payment webhook signature handling and idempotency.

Frontend:
- Type-check and lint.
- Test important component behavior.
- Use browser end-to-end tests for login, tenant switching, product management, cart, checkout, and order management.

Before considering a task complete:
1. Run the relevant formatter.
2. Run relevant unit and integration tests.
3. Run type checks and lint where configured.
4. Build the affected app/module.
5. Report exactly what passed, what failed, and what was not run.

Do not claim tests passed unless you actually ran them.

## 11. Docker and deployment

- Use multi-stage Docker builds.
- Run application containers as non-root users where practical.
- Pin production image versions; avoid floating `latest` tags.
- Add health checks and graceful shutdown.
- Keep application containers stateless.
- Persist PostgreSQL data in a named volume or managed persistent storage.
- Keep secrets out of Docker images and committed Compose files.
- Separate development and production configuration.
- Backups must be automated, retained, and periodically restore-tested before production stores real customer data.
- Use TLS for all public traffic.
- Keep deployment scripts reproducible and documented.
- Coolify may orchestrate Compose deployments, but the application must not depend on Coolify-specific behavior.

## 12. Engineering workflow for the agent

For every non-trivial task:

1. Inspect the repository, existing conventions, tests, and relevant documentation before editing.
2. Summarize the task and propose a short implementation plan.
3. Identify data-model, API, UI, security, and migration impacts.
4. Implement the smallest complete solution consistent with the architecture.
5. Add or update tests.
6. Run checks and inspect the final diff.
7. Summarize changed files, decisions, commands run, test results, and remaining risks.

Additional rules:
- Do not rewrite unrelated files.
- Do not add dependencies without explaining why they are needed.
- Prefer official documentation for current framework APIs. If Context7 or another documentation MCP is configured, use it; otherwise consult official docs.
- Do not invent package names, CLI flags, skill names, APIs, or configuration options. Verify them.
- When uncertain, inspect the installed dependency version and its documentation rather than guessing.
- Ask before introducing a significant architecture change.
- If requirements are ambiguous but a safe, reversible implementation is possible, state the assumption and proceed.
- Keep documentation updated when architecture or setup changes.

## 13. Definition of done

A feature is not complete until:
- It works end-to-end for the intended user role.
- Tenant/store authorization is enforced server-side.
- Relevant tests are added and pass.
- Migrations are reversible or have a documented rollback/recovery plan.
- API and user-facing error states are handled.
- No secrets or sensitive data are exposed.
- Relevant documentation is updated.
- The final response reports actual verification results.

## 14. Current product priorities

Build in small, testable increments. Suggested order:

1. Repository structure, local Docker Compose, configuration, logging, health endpoint.
2. PostgreSQL schema/migrations and tenant/store/domain model.
3. Identity, sessions, memberships, roles, and tenant isolation tests.
4. Store configuration, verified domains, themes, and feature settings.
5. Catalog, categories, product variants, and media.
6. Inventory.
7. Cart and checkout.
8. Orders and payment-provider integration.
9. Shipping, promotions, and customer management.
10. Merchant admin workflows, storefront polish, monitoring, backups, and deployment hardening.

Do not implement all modules in one pass. Complete and verify one vertical slice at a time.
