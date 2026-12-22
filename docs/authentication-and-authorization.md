# Authentication, Sessions & Store-Level RBAC

This document describes Arbah's authentication, server-side session management, CSRF/CORS protections, and store-level Role-Based Access Control (RBAC) integrated with PostgreSQL Row-Level Security (RLS).

## 1. Authentication Architecture Overview

- **Platform-Scoped Identity:** `users`, `user_credentials`, and `sessions` are platform-level identity tables, independent of any single tenant so a user can authenticate without an active tenant context and hold memberships across multiple stores/tenants.
- **Opaque Server-Side Sessions:** No JWTs are issued. Clients receive a cryptographically random opaque token (`256`-bit CSPRNG encoded as URL-safe base64) inside an `HttpOnly`, `SameSite=Lax` cookie; PostgreSQL stores only its SHA-256 hex digest (`sessions.token_hash`).
- **Password Storage:** Passwords (`8`–`128` characters, non-blank) are hashed using **Argon2id** via `github.com/alexedwards/argon2id` (`Memory: 64 MiB`, `Iterations: 3`, `Parallelism: 2`, `SaltLength: 16`, `KeyLength: 32`) and compared in constant time. Login executes a dummy Argon2id verification on unknown emails to reduce timing side-channels and always returns a generic `401` (`"invalid email or password"`).

## 2. Login & Session Lifecycle

```mermaid
sequenceDiagram
    actor Client
    participant API as Go/Gin API
    participant Rate as Rate Limiter
    participant Auth as Identity Service
    participant DB as PostgreSQL (arbah_app)

    Client->>API: POST /api/v1/auth/login (email, password)
    API->>Rate: Check per-IP limit (429 if exceeded)
    Rate-->>API: Allowed
    API->>Auth: Normalize email & verify Argon2id
    Auth->>DB: SELECT user + password_hash
    alt Invalid email or password
        Auth-->>API: ErrInvalidCredentials
        API-->>Client: 401 Generic Error
    else Valid credentials
        Auth->>Auth: Generate 256-bit opaque token + SHA-256 hash
        Auth->>DB: TX: Revoke prior session (if cookie sent) + INSERT sessions
        Auth-->>API: Raw token + User DTO
        API-->>Client: 200 OK + Set-Cookie (HttpOnly, SameSite=Lax, Secure in prod) + CSRF cookie
    end
```

### Session Rules

- **Rotation on Login:** If the client already holds a session cookie when logging in, the old session row is atomically marked `revoked_at = NOW()` and replaced with a new token/session (session fixation protection).
- **Throttled Activity Tracking:** `Authenticate` updates `sessions.last_activity_at` only when `SESSION_ACTIVITY_UPDATE_INTERVAL` (default `5m`) has elapsed, avoiding unnecessary writes on every request.
- **Expiration & Revocation:** `GetValidSessionAndUser` rejects any session where `revoked_at IS NOT NULL` or `expires_at <= NOW()`. Logout (`POST /api/v1/auth/logout`) revokes the current session and clears both session and CSRF cookies; `RevokeAllUserSessions` revokes all active sessions for a user.

## 3. Cookie, CSRF & CORS Configuration

| Control | Configuration | Behavior |
| --- | --- | --- |
| Session cookie | `SESSION_COOKIE_NAME` (`arbah_session`), `HttpOnly: true`, `SameSite: Lax`, `Path: /`, `Secure: true` in `staging`/`production` | Raw token never readable by browser JS or stored in `localStorage`/`sessionStorage`. |
| CSRF protection | `CSRF_COOKIE_NAME` (`arbah_csrf`), `CSRF_SECRET` (>= 32 bytes required in deployed envs) | HMAC-SHA256 signed double-submit cookie + `X-CSRF-Token` header verified with constant-time equality, plus `Origin` allowlist check on unsafe requests (`POST`, `PUT`, `PATCH`, `DELETE`). |
| CORS | `API_CORS_ALLOWED_ORIGINS` (`http://localhost:4321,http://localhost:5173` default) | `github.com/gin-contrib/cors` with `AllowCredentials: true`; wildcard `*` origins are rejected at startup. |
| Rate limiting | `AUTH_RATE_LIMIT_PER_MINUTE` (`10`), `AUTH_RATE_LIMIT_BURST` (`5`) | Per-client-IP token bucket (`golang.org/x/time/rate`) on `/api/v1/auth/register` and `/api/v1/auth/login` returning `429` + `Retry-After`. |
| Payload & headers | `MaxBodyBytes` (`1 MiB` global, `64 KiB` auth), `SecurityHeaders` | Rejects oversized JSON with `413`; sets `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy`, and `Cache-Control: no-store` on `/api/v1/auth/*`. |

## 4. Store Membership Verification & RBAC

```mermaid
flowchart LR
    Req["HTTP Request (session cookie + :store_id / X-Store-ID)"] --> Auth["RequireAuth Middleware"]
    Auth -->|"401 if missing/expired/revoked"| Reject401["401 Unauthorized"]
    Auth -->|"Verified principal.UserID"| CSRF["RequireValidCSRF (for mutations)"]
    CSRF -->|"403 if invalid/missing CSRF"| Reject403A["403 Forbidden"]
    CSRF --> RBAC["RequireStorePermission(perm)"]
    RBAC --> Lookup["DB.WithAuthUserTx(userID) -> store_memberships"]
    Lookup -->|"No membership or insufficient role"| Reject403B["403 Forbidden"]
    Lookup -->|"Verified (tenant_id, store_id, role)"| TenantTx["DB.WithTenantTx(TenantContext)"]
    TenantTx --> RLS["PostgreSQL FORCE RLS (tenant_id + store_id)"]
```

### Role Permission Matrix

| Permission | `owner` | `admin` | `staff` | Intended Scope |
| --- | --- | --- | --- | --- |
| `store:read` | Allow | Allow | Allow | Read store-scoped resources |
| `store:operations` | Allow | Allow | Allow | Restricted day-to-day operations |
| `store:manage` | Allow | Allow | Deny | Store settings, domains, staff memberships |
| `store:ownership` | Allow | Deny | Deny | Ownership-sensitive actions (transfer, billing ownership, deletion) |

## 5. RLS Integration (`00004_create_auth_and_membership_lookup.sql`)

To authorize a user against a requested `store_id` without trusting any client-supplied `tenant_id`, the server must look up `(tenant_id, store_id, role)` in `store_memberships` **before** `app.current_tenant_id` is known.

Migration `00004` adds a narrowly scoped `FOR SELECT` policy on `store_memberships`:

- `store_memberships_self_lookup`: allows `SELECT` **only when** `app.current_tenant_id` is unset, `app.current_store_id` is unset, and `user_id = current_setting('app.current_user_id', true)::uuid`.
- `DB.WithAuthUserTx(ctx, userID, fn)` sets only `app.current_user_id` transaction-locally (`is_local = true`).
- Whenever `app.current_tenant_id` is set (inside `DB.WithTenantTx`), `store_memberships_self_lookup` evaluates to `FALSE` and full tenant/store isolation applies.
- All business queries execute under `DB.WithTenantTx(ctx, authz.TenantContext(), ...)` using the restricted `arbah_app` role (`NOSUPERUSER`, `NOBYPASSRLS`, non-owner).

## 6. Security Assumptions & Deferred Controls

### Implemented
- Argon2id password hashing with per-password random salts and timing-equalized login checks.
- Opaque 256-bit session tokens stored only as SHA-256 hashes; HttpOnly/SameSite=Lax/Secure cookies; login session rotation; single and per-user session revocation.
- Double-submit HMAC CSRF protection, strict non-wildcard credentialed CORS, per-IP auth rate limiting, strict JSON decoding (`DisallowUnknownFields`), and request size caps.
- Pre-tenant `WithAuthUserTx` membership verification bridging to `WithTenantTx` + `FORCE ROW LEVEL SECURITY`.

### Intentionally Deferred to Upcoming Milestones
- **Email verification & password reset flows** (requires transactional email adapter and verification/reset token tables).
- **Store/tenant creation & membership management endpoints** (belongs to tenant/store onboarding milestone).
- **Multi-factor authentication (MFA) & account lockout/audit log persistence**.
- **Distributed rate limiting store** (currently in-memory per API instance; single-VPS deployment assumes single API process or sticky/reverse-proxy limits until Redis is justified).
