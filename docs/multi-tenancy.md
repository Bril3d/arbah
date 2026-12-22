# Multi-Tenant Architecture & Row-Level Security

This document describes Arbah's foundational multi-tenant data model, PostgreSQL Row-Level Security (RLS) policies, role separation, and transaction-local Go execution pattern.

## 1. Tenant vs. Store

- **Tenant (`tenants`):** The top-level merchant/business security boundary. A tenant owns one or more storefronts, carries a globally unique `slug`, and has an explicit `status` (`active`, `suspended`).
- **Store (`stores`):** An individual storefront belonging to one tenant (`tenant_id`). Each store has a tenant-scoped `slug` (`UNIQUE (tenant_id, slug)`), currency (`currency_code`), `time_zone`, and `status`. Separating tenants from stores enables one merchant to operate multiple brands, regional storefronts, or channels without duplicating the platform, and supports transferring or rebranding individual stores cleanly.
- **Users (`users`) & Store Memberships (`store_memberships`):** Users are platform-level identities (`email` normalized and globally unique). A user can belong to multiple stores across one or more tenants via `store_memberships` (`UNIQUE (store_id, user_id)`, roles: `owner`, `admin`, `staff`).

## 2. Database Relationships

```mermaid
erDiagram
    TENANTS ||--o{ STORES : owns
    STORES ||--o{ STORE_MEMBERSHIPS : has
    USERS ||--o{ STORE_MEMBERSHIPS : holds
    STORES ||--o{ STORE_DOMAINS : maps
    STORES ||--|| STORE_SETTINGS : configures

    TENANTS {
        uuid id PK
        text name
        text slug UK
        text status
        timestamptz created_at
        timestamptz updated_at
    }

    USERS {
        uuid id PK
        text email UK
        text name
        timestamptz created_at
        timestamptz updated_at
    }

    STORES {
        uuid id PK
        uuid tenant_id FK
        text name
        text slug
        text status
        char3 currency_code
        text time_zone
        timestamptz created_at
        timestamptz updated_at
    }

    STORE_MEMBERSHIPS {
        uuid id PK
        uuid tenant_id FK
        uuid store_id FK
        uuid user_id FK
        text role
        timestamptz created_at
    }

    STORE_DOMAINS {
        uuid id PK
        uuid tenant_id FK
        uuid store_id FK
        text domain UK
        text verification_status
        boolean is_primary
        timestamptz created_at
        timestamptz updated_at
    }

    STORE_SETTINGS {
        uuid store_id PK
        uuid tenant_id FK
        jsonb settings
        timestamptz created_at
        timestamptz updated_at
    }
```

### Structural Cross-Tenant Integrity

`stores` defines a composite unique constraint `UNIQUE (tenant_id, id)`. Child tables (`store_memberships`, `store_domains`, `store_settings`) reference `FOREIGN KEY (tenant_id, store_id) REFERENCES stores(tenant_id, id)`, making it structurally impossible for a row to pair Tenant A's `tenant_id` with Tenant B's `store_id`.

## 3. Custom Domain Mapping (`store_domains`)

- Every custom domain is normalized (`lowercase`, trimmed, valid hostname characters) and enforced globally unique (`UNIQUE (domain)`), guaranteeing a hostname maps to **at most one store**.
- A partial unique index (`WHERE is_primary = TRUE`) ensures each store has at most one primary domain.
- `verification_status` tracks `pending`, `verified`, or `failed` before traffic is routed to a store.

## 4. Row-Level Security & Role Separation

### Privilege Separation

- **Migration / Owner Role (`MIGRATION_DATABASE_URL` / `TEST_MIGRATION_DATABASE_URL`):** Owns the database tables and executes Goose DDL migrations. Never used by runtime API handlers.
- **Restricted Runtime Role (`DATABASE_URL` / `TEST_DATABASE_URL`):** Connects as a member of `arbah_app` (`NOSUPERUSER`, `NOCREATEDB`, `NOCREATEROLE`, `NOBYPASSRLS`) with only `SELECT, INSERT, UPDATE, DELETE` privileges on application tables. It does **not** own tables and cannot bypass `FORCE ROW LEVEL SECURITY`.

### RLS Policies

`ENABLE ROW LEVEL SECURITY` and `FORCE ROW LEVEL SECURITY` are enabled on all five tenant-owned tables:
- `tenants`: `id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid`
- `stores`: `tenant_id = current_tenant_id AND (current_store_id IS NULL OR id = current_store_id)`
- `store_memberships`, `store_domains`, `store_settings`: `tenant_id = current_tenant_id AND (current_store_id IS NULL OR store_id = current_store_id)`

When `app.current_tenant_id` is unset or empty, `NULLIF(..., '')::uuid` evaluates to `NULL`, causing all reads to return zero rows and all writes to fail `WITH CHECK` (**fail-closed**). When `app.current_store_id` is also set, access is narrowed to that single store within the active tenant.

## 5. Transaction-Local Context in Go (`pgxpool`)

### Why Connection Pooling Requires Transaction-Local Settings

`pgxpool` reuses physical PostgreSQL connections across concurrent HTTP requests. Setting session-level variables (`SET app.current_tenant_id = ...` or `set_config(..., false)`) would leave the previous tenant's ID attached to a pooled connection if a query failed, returned early, or ran outside a reset wrapper.

Instead, Arbah uses `DB.WithTenantTx` in [`services/api/internal/platform/database/tenant.go`](../services/api/internal/platform/database/tenant.go):

1. Validates `TenantContext` (`TenantID` required non-zero UUID; optional `UserID` and `StoreID` validated if provided).
2. Begins a PostgreSQL transaction (`db.pool.Begin(ctx)`).
3. Executes parameterized `set_config` with **`is_local = true`**:
   ```sql
   SELECT
       set_config('app.current_tenant_id', $1, true),
       set_config('app.current_user_id', $2, true),
       set_config('app.current_store_id', $3, true)
   ```
4. Runs the caller's callback within `tx`.
5. Commits on `nil` return, or rolls back on error or panic.

Because `is_local = true` scopes the settings strictly to the active transaction, `COMMIT` and `ROLLBACK` automatically clear all three settings before the connection returns to `pgxpool`.

### Usage Pattern

```go
err := db.WithTenantTx(ctx, database.TenantContext{
    TenantID: resolvedTenantID, // derived server-side from verified session/domain
    UserID:   resolvedUserID,
    StoreID:  resolvedStoreID,  // optional; omit for tenant-wide operations
}, func(ctx context.Context, tx pgx.Tx) error {
    // All queries on tx run under PostgreSQL RLS for resolvedTenantID (and resolvedStoreID).
    return nil
})
```

## 6. Security Trust Boundary & Future Requirements

**RLS is defense-in-depth, not a replacement for application-level authentication and authorization.**

- Never trust a `tenant_id`, `store_id`, or `role` supplied by a browser header, query parameter, or JSON body.
- Server-side middleware (upcoming milestones) must resolve and verify:
  1. Authenticated user identity and active session (Argon2id + opaque server-side sessions + CSRF protection).
  2. Verified `store_memberships` role (`owner`, `admin`, `staff`) for admin actions.
  3. Verified normalized `Host` header against `store_domains` (`verification_status = 'verified'`) for storefront requests.
- **Pre-context operations (future milestones):** Public pre-auth domain resolution (`Host -> tenant_id, store_id`), tenant signup/onboarding, and cross-tenant platform-admin workflows cannot run under an already-known tenant context and will require explicitly audited, narrowly scoped privileged operations in dedicated modules.
- `users` is a platform-level identity table (without `tenant_id` because one user may belong to multiple tenants) and does not carry tenant-scoped RLS; access to user rows must be strictly gated by server-side authentication and membership checks.
