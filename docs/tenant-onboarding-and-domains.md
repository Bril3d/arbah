# Tenant Onboarding, Store Management & Custom Domains

This document describes the architecture, security boundaries, RLS integration, and operational details of Milestone 6 (`feat/tenant-onboarding`).

---

## 1. Overview

Authenticated platform users can:
1. Create a business tenant together with its initial active store and owner membership (`POST /api/v1/tenants`).
2. List accessible stores and create additional stores within an authorized tenant (`GET/POST /api/v1/tenants/:tenantID/stores`).
3. Read and update permitted store settings (`GET/PATCH /api/v1/stores/:storeID`).
4. Manage store memberships (`GET/POST/PATCH/DELETE /api/v1/stores/:storeID/members`) under owner/admin/staff RBAC.
5. Register, manage, verify (DNS TXT), promote primary, and remove custom domains (`GET/POST/PATCH/DELETE /api/v1/stores/:storeID/domains`, `POST /api/v1/stores/:storeID/domains/:domainID/verify`).
6. Resolve verified active storefronts publicly by incoming `Host` (`GET /api/v1/public/store-resolution`).

---

## 2. Tenant Onboarding Flow

Tenant creation occurs before a tenant row exists in PostgreSQL. Instead of disabling RLS or elevating the runtime role (`arbah_app`), the backend:
1. Authenticates the user server-side from the opaque session cookie (`RequireAuth` + `RequireValidCSRF`).
2. Validates and normalizes `tenant_name`, `tenant_slug`, `store_name`, `store_slug`, `currency_code`, and `time_zone`.
3. Generates server-side UUIDv4 identifiers for `tenantID` and `storeID` via `crypto/rand`.
4. Opens a single transaction via `database.DB.WithTenantTx` setting transaction-local `app.current_tenant_id = newTenantID` and `app.current_user_id = principal.UserID`.
5. Executes `INSERT INTO tenants` -> `INSERT INTO stores` -> `INSERT INTO store_memberships (role = 'owner')` -> `INSERT INTO store_settings ('{}'::jsonb)` inside that single transaction.
6. Rolls back completely on any failure (duplicate slug, constraint violation, or DB failure).

Client-supplied `user_id` or `tenant_id` fields are rejected by strict JSON decoding (`DisallowUnknownFields`) and ignored at the service boundary.

```mermaid
sequenceDiagram
    autonumber
    actor User as Authenticated User
    participant API as Go/Gin API (tenants)
    participant DB as PostgreSQL 18 (arbah_app + RLS)

    User->>API: POST /api/v1/tenants (Session cookie + X-CSRF-Token)
    API->>API: Validate & normalize names, slugs, ISO currency, IANA TZ
    API->>API: Generate server-side tenantID & storeID (UUIDv4)
    API->>DB: BEGIN + set_config(app.current_tenant_id, app.current_user_id, true)
    DB->>DB: INSERT INTO tenants (id = tenantID)
    DB->>DB: INSERT INTO stores (id = storeID, tenant_id = tenantID)
    DB->>DB: INSERT INTO store_memberships (user_id = authUserID, role = 'owner')
    DB->>DB: INSERT INTO store_settings (store_id = storeID, settings = '{}')
    alt All inserts succeed
        DB-->>API: COMMIT
        API-->>User: 201 Created (tenant, store, owner membership)
    else Constraint or SQL error
        DB-->>API: ROLLBACK
        API-->>User: 409 Conflict / 400 Bad Request / 500
    end
```

---

## 3. Store Management & Membership Permissions

### Store Endpoints

| Endpoint | Method | Auth + CSRF | Required Role / Access | Permitted Behavior |
| --- | --- | --- | --- | --- |
| `/api/v1/tenants` | `POST` | Session + CSRF | Any authenticated user | Atomic tenant + initial store + owner membership |
| `/api/v1/tenants/:tenantID/stores` | `GET` | Session | Member of >=1 store in `tenantID` | Returns only stores in `tenantID` where caller is a member |
| `/api/v1/tenants/:tenantID/stores` | `POST` | Session + CSRF | `owner` or `admin` in >=1 store of `tenantID` | Creates new active store & assigns caller `owner` |
| `/api/v1/stores/:storeID` | `GET` | Session | `owner`, `admin`, `staff` (`store:read`) | Reads store metadata |
| `/api/v1/stores/:storeID` | `PATCH` | Session + CSRF | `owner`, `admin` (`store:manage`) | Updates `name`, `slug`, `currency_code`, `time_zone` only |

Generic `PATCH /api/v1/stores/:storeID` rejects `status`, `tenant_id`, and unknown fields via strict JSON decoding.

### Membership Permission Matrix

| Action | Endpoint | `owner` | `admin` | `staff` | Non-member |
| --- | --- | --- | --- | --- | --- |
| List members | `GET /stores/:storeID/members` | Allowed | Allowed | Denied (403) | Denied (403) |
| Add `staff` / `admin` by email | `POST /stores/:storeID/members` | Allowed | Allowed | Denied (403) | Denied (403) |
| Add `owner` by email | `POST /stores/:storeID/members` | Allowed | Denied (403) | Denied (403) | Denied (403) |
| Change `staff`/`admin` role | `PATCH /stores/:storeID/members/:userID` | Allowed | Allowed (non-owner targets only) | Denied (403) | Denied (403) |
| Promote to / demote `owner` | `PATCH /stores/:storeID/members/:userID` | Allowed (if >1 owner remains) | Denied (403) | Denied (403) | Denied (403) |
| Remove `staff` / `admin` | `DELETE /stores/:storeID/members/:userID` | Allowed | Allowed | Denied (403) | Denied (403) |
| Remove `owner` | `DELETE /stores/:storeID/members/:userID` | Allowed (if >1 owner remains) | Denied (403) | Denied (403) | Denied (403) |

Concurrency safety: `UpdateMemberRole` and `RemoveMember` lock the parent `stores` row (`SELECT ... FOR UPDATE`) before counting owners and applying changes, preventing concurrent requests from removing or demoting the last owner.

---

## 4. Custom Domains & DNS TXT Verification

### Domain Normalization

Custom domains are validated and normalized via `golang.org/x/net/idna` (`idna.Lookup.ToASCII`):
- Trims whitespace and trailing dots, lowercases ASCII output, and converts IDNs to Punycode (`bücher.example` -> `xn--bcher-kva.example`).
- Rejects schemes (`http://`), paths, ports, credentials (`user@`), query/fragments, wildcards (`*`), raw IPv4/IPv6 addresses, single-label hostnames (`localhost`), numeric TLDs, and malformed labels.
- Global uniqueness is enforced by `store_domains_domain_unique` (`UNIQUE (domain)`).

### DNS TXT Challenge Format & Verification

When a domain is registered (`POST /api/v1/stores/:storeID/domains`):
1. The backend generates 32 random bytes from `crypto/rand`, encodes them as base64url (`rawToken`), and stores **only** the lowercase SHA-256 hex digest (`verification_token_hash`) alongside `verification_expires_at` (`NOW() + DOMAIN_VERIFICATION_TTL`, default `24h`).
2. The one-time DNS TXT instructions are returned to the administrator:
   - Record Type: `TXT`
   - Record Name: `_arbah-verification.<normalized-domain>`
   - Record Value: `arbah-domain-verification=<rawToken>`
3. Calling `POST /api/v1/stores/:storeID/domains/:domainID/verify` (rate-limited via `DOMAIN_VERIFY_RATE_LIMIT_PER_MINUTE` / `DOMAIN_VERIFY_RATE_LIMIT_BURST`):
   - Rejects expired challenges (`409 verification_expired`), marking status `failed` until regenerated via `PATCH {"regenerate_verification": true}`.
   - Performs a bounded `net.Resolver.LookupTXT` query for `_arbah-verification.<domain>`.
   - Constant-time compares the SHA-256 hash of any matching `arbah-domain-verification=...` value against `verification_token_hash`.
   - On match, marks the domain `verified`, sets `verified_at = NOW()`, clears `verification_token_hash` and `verification_expires_at`, and promotes `is_primary = true` if the store has no primary domain yet.

```mermaid
sequenceDiagram
    autonumber
    actor Admin as Store Owner / Admin
    participant API as Go/Gin API (stores)
    participant DB as PostgreSQL 18 (store_domains)
    participant DNS as Authoritative DNS

    Admin->>API: POST /api/v1/stores/:storeID/domains {"domain": "shop.example.com"}
    API->>API: Normalize domain (IDNA ToASCII) & generate CSPRNG token + SHA-256 hash
    API->>DB: INSERT store_domains (status='pending', token_hash, expires_at)
    API-->>Admin: 201 Created (domain + one-time TXT record name & value)

    Admin->>DNS: Publish TXT _arbah-verification.shop.example.com = "arbah-domain-verification=<token>"

    Admin->>API: POST /api/v1/stores/:storeID/domains/:domainID/verify (CSRF + Rate Limiter)
    API->>DB: Load domain + verification_token_hash + expires_at (RLS scoped)
    API->>API: Check expiration
    API->>DNS: LookupTXT("_arbah-verification.shop.example.com")
    API->>API: Constant-time SHA-256 comparison
    alt TXT matches & unexpired
        API->>DB: Lock store row, set status='verified', clear token_hash, set primary if none
        API->>API: Evict public domain resolution cache
        API-->>Admin: 200 OK (verified domain)
    else Mismatch or DNS failure
        API->>DB: Set status='failed'
        API-->>Admin: 422 Unprocessable Entity
    end
```

### Primary Domain & Deletion Rules

- Partial unique index `store_domains_one_primary_per_store_idx` (`UNIQUE (store_id) WHERE is_primary = TRUE`) enforces at most one primary domain per store.
- Concurrent `PATCH /stores/:storeID/domains/:domainID` (`{"is_primary": true}`) requests lock the parent `stores` row (`FOR UPDATE`) so primary promotion never races or violates uniqueness.
- Only `verified` domains may be promoted to primary.
- `DELETE /stores/:storeID/domains/:domainID` allows deleting unverified (`pending`/`failed`) domains, blocks deleting the **last verified domain** (`409 Conflict`), and requires promoting another verified domain before deleting an active primary domain.

---

## 5. Public Storefront Resolution & Trusted Proxy Configuration

`GET /api/v1/public/store-resolution` resolves the incoming storefront hostname to safe public metadata (`store_id`, `tenant_id`, `store_name`, `store_slug`, `currency_code`, `time_zone`, `domain`, and `public_settings = settings -> 'public'`).

### RLS Protection via Scoped Lookup Function (`SECURITY DEFINER`)

Because `tenants`, `stores`, `store_domains`, and `store_settings` enforce `FORCE ROW LEVEL SECURITY`, unauthenticated storefront requests have no `app.current_tenant_id` context before host resolution.

#### Why `SECURITY DEFINER` Is Used (and Why Alternatives Are Riskier)

- **Rejected base-table public RLS policy (`app.public_lookup_domain`):** Adding a public `FOR SELECT` RLS policy across `tenants`, `stores`, `store_domains`, and `store_settings` would grant `arbah_app` direct `SELECT *` access to base columns (including `store_domains.verification_token_hash` and private keys inside `store_settings.settings`) whenever that setting is populated.
- **Rejected runtime `BYPASSRLS` / migration-owner app connection:** Granting `BYPASSRLS` or running application queries as the migration owner eliminates RLS defense-in-depth across the entire database.
- **Rejected SQL view alternative:** A view owned by the migration owner accepts arbitrary caller `WHERE` predicates and does not enforce scalar-only hostname validation or `LIMIT 1` in the same sealed boundary.
- **Selected narrow `SECURITY DEFINER` function:** `public.resolve_verified_store_by_domain(p_domain TEXT)` isolates the privilege boundary to a single read-only, scalar-input SQL query returning at most one verified, active storefront.

#### Security Properties (`00005` & `00006`)

- **Owner & privileges:** Owned by the dedicated migration owner role (`arbah_dev_user` in development, `arbah_test_user` in test) — never `arbah_app` or login runtime roles. `REVOKE ALL ... FROM PUBLIC` and `GRANT EXECUTE ... TO arbah_app` ensure unauthorized roles cannot call it and `arbah_app` has no `GRANT OPTION`.
- **Default & schema hardening:** `00006_harden_public_domain_resolution.sql` enforces `REVOKE CREATE ON SCHEMA public FROM PUBLIC` (preventing runtime roles from creating shadowing objects in `public`) and global `ALTER DEFAULT PRIVILEGES REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC` for the migration owner.
- **Fixed safe `search_path`:** `SET search_path = pg_catalog, pg_temp` omits `public` completely and pins `pg_temp` last, while all referenced tables (`public.store_domains`, `public.stores`, `public.tenants`, `public.store_settings`) are explicitly schema-qualified.
- **Strict SQL hostname validation:** Inside the function itself, `p_domain` is trimmed/lowercased (with at most one optional trailing dot stripped) and checked for length `1..253`, RFC DNS label syntax (`>= 2` `[a-z0-9-]` labels), non-numeric TLD, and absence of whitespace, schemes, paths, ports, IP literals, or wildcards.
- **Exact public return fields:** Returns only `(store_id UUID, tenant_id UUID, store_name TEXT, store_slug TEXT, currency_code CHAR(3), time_zone TEXT, domain TEXT, public_settings JSONB)` where `public_settings` projects `settings -> 'public'` only when it is a JSON object (defaulting otherwise to `'{}'::jsonb`). Users, memberships, `verification_token_hash`, and private `store_settings` keys are never exposed.
- **No RLS bypass or persistent context:** The Go repository runs it inside `pgx.TxOptions{AccessMode: pgx.ReadOnly}` and sets zero session/transaction GUCs; `FORCE ROW LEVEL SECURITY` stays intact on all 5 tenant tables, so direct `SELECT` queries by `arbah_app` without `app.current_tenant_id` continue to return `0` rows.

### Trusted Proxy & Host Validation

- **Direct connections / untrusted peers:** `X-Forwarded-Host` is ignored unless `RemoteAddr` matches a CIDR/IP in `TRUSTED_PROXIES`.
- **Trusted reverse proxy:** In production behind Caddy, Nginx, Traefik, or a cloud load balancer, configure `TRUSTED_PROXIES` with the proxy's private IP or CIDR (for example, `10.0.0.0/8` or `127.0.0.1,::1`). Ensure the proxy overwrites (not appends) `X-Forwarded-Host` and strips client-supplied forwarded headers.
- Duplicate `Host` headers, multi-value comma-separated `X-Forwarded-Host` headers, paths, credentials, and raw IP hosts return `400 Bad Request` (`invalid_host`).
- Query parameters such as `?tenant_id=` or `?store_id=` are completely ignored.
- Unknown, unverified, suspended-store, and suspended-tenant hosts all return the identical generic `404 Not Found` (`store_not_found`) payload.

### Cache Behavior & Invalidation

- Verified lookup results are cached in-memory (`ResolutionCache`) keyed by normalized hostname for `PUBLIC_RESOLUTION_CACHE_TTL` (default `1m`).
- HTTP responses include `Cache-Control: no-store` and `Vary: Host, X-Forwarded-Host` so downstream clients/browsers do not serve stale suspended storefronts.
- Any `UpdateStore`, `VerifyDomain`, `UpdateDomain`, or `DeleteDomain` immediately evicts the affected domain/store entries from the in-memory cache.
- Suspension workflows should invoke `Service.InvalidateStoreCache(storeID)` or `Service.InvalidateTenantCache(tenantID)` (and TTL bounds staleness to `PUBLIC_RESOLUTION_CACHE_TTL` if status changes occur out-of-band).

```mermaid
flowchart TD
    Req["GET /api/v1/public/store-resolution"] --> ProxyCheck{"RemoteAddr in TRUSTED_PROXIES?"}
    ProxyCheck -- Yes --> ReadXFH["Read single X-Forwarded-Host (fallback Host)"]
    ProxyCheck -- No --> ReadHost["Ignore X-Forwarded-Host; read Host"]
    ReadXFH --> ValidateHost["Reject duplicate Host, comma-injection, paths, IPs; IDNA normalize"]
    ReadHost --> ValidateHost
    ValidateHost -- Invalid --> Err400["400 Bad Request (invalid_host)"]
    ValidateHost -- Valid domain --> CacheCheck{"In-memory TTL cache hit?"}
    CacheCheck -- Hit --> Resp200["200 OK (safe public storefront metadata)"]
    CacheCheck -- Miss --> DBLookup["READ ONLY tx: resolve_verified_store_by_domain(domain)"]
    DBLookup -- "No row (unknown / unverified / suspended)" --> Err404["404 Not Found (store_not_found)"]
    DBLookup -- Active & verified --> CacheSet["Store in cache (TTL)"] --> Resp200
```

---

## 6. Remaining Security Limitations & Future Work

- **TLS certificate automation:** ACME / custom-domain TLS termination is intentionally out of scope for this milestone and handled by the edge proxy/platform layer.
- **Email invitations:** `POST /stores/:storeID/members` adds existing platform users by normalized email; invite-by-email token flows and transactional email delivery will follow in a dedicated milestone.
- **Distributed cache invalidation:** `ResolutionCache` is process-local with short TTL (`1m`). Multi-instance API deployments without shared cache invalidation will experience up to `PUBLIC_RESOLUTION_CACHE_TTL` propagation delay on out-of-band suspension unless backed by a future pub/sub or short TTL.
- **Role-scoped `SECURITY DEFINER` privilege & deployment requirements:**
  - The migration owner role that owns `public.resolve_verified_store_by_domain` must hold RLS-exempt read privilege (`BYPASSRLS` or equivalent managed-DB migration owner privilege) to read across `tenants`, `stores`, `store_domains`, and `store_settings`, while runtime connections MUST always use the restricted `arbah_app` role (`NOSUPERUSER NOBYPASSRLS`).
  - Keep `CREATE` on schema `public` revoked from `PUBLIC` and `arbah_app`, and run migrations with the same dedicated migration role so `ALTER DEFAULT PRIVILEGES REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC` applies to future functions.
