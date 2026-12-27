# Caching Architecture

## Overview

Arbah uses **Redis** as a disposable, cache-aside acceleration layer strictly for **public, anonymous storefront reads**. PostgreSQL remains the single source of truth with `FORCE ROW LEVEL SECURITY` enabled on every tenant-owned table.

If Redis is unavailable, restarted, or evicts keys, the API degrades gracefully to PostgreSQL without failing startup or returning errors to customers.

## Key Namespace & Tenant Isolation

All keys are built through `services/api/internal/platform/cache` (`StoreVersionKey` and `StoreDataKey`) and strictly validated to reject colons, whitespace, or oversized segments:

```text
<prefix>:v1:store:<storeID>:ver:<scope>
<prefix>:v1:store:<storeID>:<scope>:g<generation>:<sha256_prefix_32hex>
```

- **Store isolation:** Every key begins with the verified `storeID` resolved server-side from the incoming storefront domain via `resolve_verified_store_by_domain`.
- **Canonical hashing:** Query filters, slugs, and pagination parameters are SHA-256 hashed into a fixed-length suffix so untrusted query strings cannot inject Redis keys or bloat key length.
- **No `KEYS` or `SCAN`:** Invalidation bumps a single O(1) store-scoped generation counter (`INCR`), immediately making stale entries unreachable until TTL expiration.

## What Is Cached

| Namespace | Scope | Default TTL | Bypass Rules |
| --- | --- | --- | --- |
| Published theme resolution | `theme` | `5m` (`CACHE_TTL_THEME`) | Always verifies domain via `ResolvePublicStore` first |
| Public categories list | `catalog` | `3m` (`CACHE_TTL_CATEGORIES`) | None |
| Public product detail | `catalog` | `60s` (`CACHE_TTL_PRODUCT_DETAIL`) | None |
| Public product & category listings | `catalog` | `30s` (`CACHE_TTL_PRODUCT_LIST`) | Search strings > 64 chars or `page > 10` |

## What Is NEVER Cached in Redis

- Sessions, authentication tokens, CSRF secrets, or RBAC decisions.
- Merchant admin routes and draft configurations.
- Draft theme preview tokens or preview responses.
- Customer profiles, guest carts, checkout calculations, orders, or payments.
- Private store settings or unverified/suspended domains.
- Inventory reservations or user-specific pricing/discounts.

## Stampede Protection & TTL Jitter

- `cache.GetOrLoad` coalesces concurrent cache misses for the same key per process via `golang.org/x/sync/singleflight`.
- Writes apply symmetric ±10% TTL jitter (`JitterTTL`) so entries created together do not expire simultaneously.
- When Redis caching is enabled for themes, the process-local `ThemeCache` is bypassed to avoid dual-cache inconsistency across instances.

## Post-Commit Invalidation

Generation counters are incremented **only after** the underlying PostgreSQL transaction commits successfully:

- **Themes (`ver:theme`):** `PublishTheme`, `SwitchActiveTheme`, `stores.UpdateStore`, domain verify/delete.
- **Catalog (`ver:catalog`):**
  - `catalog`: create/update/archive category, product, variant; attach/update/detach product media.
  - `inventory`: `AdjustInventory`, `UpdateConfig`.
  - `media`: when async processing marks media `ready`, on sync `ready`, and on `Delete`.
  - `orders`: non-replayed `CreatePublicOrder` and `CancelOrder`.
  - `stores`: `UpdateStore`, domain verify/delete.

## Restart & Eviction Behavior

Redis runs with `--save ""` and `--appendonly no` (purely ephemeral). After a Redis restart or eviction:
1. Generation counters reset to `0`.
2. All cached data keys are absent.
3. Subsequent requests miss cleanly, reload fresh authoritative state from PostgreSQL, and repopulate Redis.
