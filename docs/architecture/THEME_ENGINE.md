# Arbah Controlled Multi-Theme Engine Architecture (`THEME_ENGINE.md`)

**Status:** Milestone 1 Specification  
**Branch:** `feat/multi-theme-engine`  
**Applies To:** `services/api` (Go/Gin/PostgreSQL), `apps/storefront` (Astro SSR + React Islands), `apps/admin` (React + TanStack Router/Query)

---

## 1. Architectural Principles & Shared Commerce Boundary

Arbah is a multi-tenant white-label commerce platform. Themes control **presentation, branding tokens, and bounded page section composition**; they **never** own or alter business rules.

### Strictly Theme-Independent Commerce Core
The following backend modules and storefront BFF contracts remain completely independent of `theme_key` and theme configuration:
- **Tenant & Store Domain Resolution:** `services/api/internal/modules/stores` (`ExtractHostFromRequest`, `ResolvePublicStore`, `resolve_verified_store_by_domain`).
- **Identity, Auth & RBAC:** `services/api/internal/modules/identity` (`RequireAuth`, `RequireStorePermission`, `PermStoreRead`, `PermStoreManage`, `arbah_session` + `arbah_csrf`).
- **Catalog & Inventory:** `services/api/internal/modules/catalog` & `inventory` (server-authoritative active statuses, SKUs, variant options, stock locking).
- **Cart, Pricing, Checkout, Orders & Payments:** `services/api/internal/modules/cart`, `pricing`, `checkout`, `orders`, `payments` (server-calculated subtotals, shipping rates, tax rules, discount codes, `Idempotency-Key` enforcement, `arbah_cart` / `arbah_order_receipt` `HttpOnly` cookies, and same-origin `/api/storefront/*` proxy).

Storefront interactive islands (`ProductPurchaseIsland.tsx`, `CartIsland.tsx`, `CheckoutIsland.tsx`, `OrderLookupIsland.tsx`) consume CSS custom properties (`--arbah-*`) injected by the active theme layout so commerce behavior never forks per theme.

---

## 2. Controlled Theme Registry & Section Registry

### 2.1 Compile-Time Allowlisted Theme Registry
Themes are defined in static, compile-time TypeScript and Go allowlists—never loaded dynamically from user input, URLs, or database strings (`import(userInput)` is strictly prohibited).

| `theme_key` | Display Name | Version | Production Status | Behavior |
| --- | --- | --- | --- | --- |
| `moto` | Moto Flagship | `1.0.0` | `implemented` (`selectable: true`) | Full storefront layout, sections, listing, PDP, cart, checkout, order views |
| `atelier` | Atelier | `1.0.0` | `planned` (`selectable: false`) | Registered metadata stub; production `SwitchActiveTheme` rejects; storefront falls back deterministically to `moto` |
| `maison` | Maison | `1.0.0` | `planned` (`selectable: false`) | Registered metadata stub; production `SwitchActiveTheme` rejects; storefront falls back deterministically to `moto` |

**Deterministic Fallback:** In `apps/storefront/src/lib/theme-registry.ts`, `resolveThemeDefinition(themeKey)` checks the static registry map. If `themeKey` is missing, unrecognized, or not `implemented`, it resolves cleanly to `moto` with sanitized defaults—never throwing an unhandled render error.

### 2.2 Allowlisted Section Registry & Per-Page Rules
Pages accept an ordered list of typed sections validated against both a global section registry and a **per-page allowlist**:

| Section `type` | Allowed Pages | Key Settings (Strict Schema — Unknown Keys Rejected) | Empty / Sparse Catalog Rule |
| --- | --- | --- | --- |
| `hero_showcase` | `home` | `heading` (<=120), `subheading` (<=280), `primary_cta_label` (<=40), `primary_cta_href` (internal), `secondary_cta_*?`, `image_url?`, `image_alt?`, `show_search_bar`, `highlights` (<=4) | Always valid; falls back to crisp typography/plate if `image_url` is null |
| `category_grid` | `home` | `heading`, `subheading`, `max_items` (`3..12`), `layout` (`grid` \| `rail`) | Auto-hides when `categories.length === 0` |
| `featured_products` | `home` | `heading`, `subheading`, `filter` (`newest` \| `category`), `category_slug?`, `limit` (`2..12`), `columns` (`3` \| `4`) | Never fabricates products; category-filtered sections with 0 matches hide cleanly if other active products exist; shows honest empty notice only when store has 0 active products |
| `feature_strip` | `home`, `catalog`, `product` | `heading?`, `items` (`2..4` items: `title`, `description`, `icon` ∈ `{wrench, shield, truck, gauge, check}`) | Always valid |
| `promo_banner` | `home`, `catalog`, `product` | `label?`, `title`, `description`, `cta_label`, `cta_href`, `tone` (`accent` \| `dark` \| `surface`) | Always valid |
| `brand_story` | `home` | `heading`, `body` (<=1200 plain text), `image_url?`, `image_alt?`, `callouts` (`0..3` `{label, value}`) | Rendered as auto-escaped `<p>` paragraphs; `set:html` prohibited |
| `faq_or_notices` | `home`, `catalog`, `product` | `heading`, `items` (`1..6` `{question, answer}`) | Always valid |

**Section Bounds:**
- `home`: max `12` sections. If all sections are disabled or auto-hidden, the homepage renders a minimal fallback panel with the store brand name, catalog search form, and link to `/products`.
- `catalog`: max `4` sections + typed `catalog.settings` (`grid_columns: 3|4`, `show_sku_on_cards`, `show_stock_badge`, `show_category_pills`).
- `product`: max `4` sections + typed `product.settings` (`show_specs_table`, `show_weight`, `show_compatibility_notice`).

---

## 3. PostgreSQL Schema, RLS & Multi-Tenant Isolation

Implemented in `services/api/migrations/00015_create_store_themes.sql` (reversible Goose migration). All tables enforce composite foreign keys to `public.stores(tenant_id, id)` and strict Row-Level Security matching `00003_enable_tenant_rls.sql` and `00007_create_catalog_and_inventory.sql`.

### 3.1 Tables

1. **`public.store_theme_selections`**
   - `store_id UUID PRIMARY KEY`
   - `tenant_id UUID NOT NULL`
   - `active_theme_key TEXT NOT NULL DEFAULT 'moto'` (`CHECK (active_theme_key IN ('moto', 'atelier', 'maison'))`)
   - `revision INTEGER NOT NULL DEFAULT 1` (`CHECK (revision >= 1)`)
   - `switched_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`
   - `updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`
   - `updated_by UUID NULL REFERENCES public.users(id) ON DELETE SET NULL`
   - Composite FK `(tenant_id, store_id) REFERENCES public.stores(tenant_id, id) ON DELETE CASCADE`.

2. **`public.store_theme_configs`** *(per-`(store_id, theme_key)` non-destructive storage)*
   - `id UUID PRIMARY KEY DEFAULT gen_random_uuid()`
   - `tenant_id UUID NOT NULL`, `store_id UUID NOT NULL`
   - `theme_key TEXT NOT NULL` (`CHECK (theme_key IN ('moto', 'atelier', 'maison'))`)
   - `theme_version TEXT NOT NULL` (`CHECK (theme_version ~ '^[0-9]+\.[0-9]+\.[0-9]+$')`)
   - `draft_config JSONB NOT NULL` (`CHECK (jsonb_typeof(draft_config) = 'object')`)
   - `published_config JSONB NULL` (`CHECK (published_config IS NULL OR jsonb_typeof(published_config) = 'object')`)
   - `revision INTEGER NOT NULL DEFAULT 1` (`CHECK (revision >= 1)`)
   - `published_revision INTEGER NULL` (`CHECK (published_revision IS NULL OR published_revision >= 1)`)
   - `published_at TIMESTAMPTZ NULL`, `published_by UUID NULL`, `updated_by UUID NULL`
   - `created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`, `updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`
   - `UNIQUE (store_id, theme_key)` and composite FK `(tenant_id, store_id) REFERENCES public.stores(tenant_id, id) ON DELETE CASCADE`.

3. **`public.store_theme_preview_sessions`** *(store-scoped, single-use-code, revocable draft preview)*
   - `id UUID PRIMARY KEY DEFAULT gen_random_uuid()`
   - `tenant_id UUID NOT NULL`, `store_id UUID NOT NULL`
   - `user_id UUID NOT NULL REFERENCES public.users(id) ON DELETE CASCADE`
   - `theme_key TEXT NOT NULL` (`CHECK (theme_key IN ('moto', 'atelier', 'maison'))`)
   - `exchange_code_hash TEXT NOT NULL UNIQUE` (`^[0-9a-f]{64}$`)
   - `preview_token_hash TEXT NULL UNIQUE` (`^[0-9a-f]{64}$`)
   - `code_expires_at TIMESTAMPTZ NOT NULL`, `consumed_at TIMESTAMPTZ NULL`
   - `expires_at TIMESTAMPTZ NOT NULL`, `revoked_at TIMESTAMPTZ NULL`, `created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`
   - Composite FK `(tenant_id, store_id) REFERENCES public.stores(tenant_id, id) ON DELETE CASCADE`.

### 3.2 RLS & Restricted Runtime Role (`arbah_app`)
Every table executes:
- `ENABLE ROW LEVEL SECURITY` and `FORCE ROW LEVEL SECURITY`
- Policy scoped to transaction-local `set_config('app.current_tenant_id', ..., true)` and optional `app.current_store_id` via `DB.WithTenantTx`
- Minimal `SELECT, INSERT, UPDATE, DELETE` grants to `arbah_app` (`NOBYPASSRLS`)

### 3.3 Public `SECURITY DEFINER` Resolution Function
- Existing `public.resolve_verified_store_by_domain(p_domain TEXT)` in `00006_harden_public_domain_resolution.sql` keeps its exact signature and behavior unchanged.
- New `public.resolve_published_store_theme_by_domain(p_domain TEXT)` mirrors `00006` hardening:
  - `LANGUAGE SQL STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp`
  - `REVOKE ALL FROM PUBLIC; GRANT EXECUTE TO arbah_app;`
  - Enforces DNS hostname syntax, `d.verification_status = 'verified'`, `s.status = 'active'`, `t.status = 'active'` in `WHERE`.
  - Uses `LEFT JOIN` on `store_theme_selections` and `store_theme_configs` (with `stc.published_config IS NOT NULL` inside the `LEFT JOIN ... ON` clause, never in `WHERE`) so newly created verified stores with no saved theme row still resolve cleanly with default Moto configuration.
  - **Never** projects `draft_config`.

---

## 4. Validation, Optimistic Concurrency & Publishing Lifecycle

### 4.1 Input & Payload Validation
- **Request Body Cap:** `131,072` bytes (`128 KiB`) middleware cap on theme routes; serialized `ThemeConfigDocument` capped at `65,536` bytes (`64 KiB`).
- **Colors:** Strict 6-digit hex `^#[0-9a-fA-F]{6}$`. Storefront `computeAccessibleInk()` enforces readable foreground contrast (`>= 4.5:1`) on both `accent_primary` and `header_bg`.
- **Asset URLs (`ValidateAssetURL`):** Rejects empty-after-trim, length > `512`, control chars, whitespace, userinfo, protocol-relative `//`, and any scheme other than `https:` / `http:` (`javascript:`, `data:`, `vbscript:`, `file:`, `blob:` rejected with `400 invalid_input`).
- **Internal CTAs (`ValidateInternalHref`):** Must begin with `/` (not `//`), length <= `200`, matching `^/[a-zA-Z0-9/_?=&%-]*$`.
- **Section IDs:** `^[a-z0-9][a-z0-9_-]{0,47}$`, unique within a page.

### 4.2 Transactional Mutations & Optimistic Concurrency
All mutations (`SaveDraft`, `PublishTheme`, `ResetDraftToPublished`, `SwitchActiveTheme`) lock the parent `public.stores` row (`SELECT 1 FROM public.stores WHERE id = $1::uuid FOR UPDATE`) first to serialize concurrent initial row creation and prevent lost updates:
- **`SaveDraft`:** Checks `expected_revision` (`0` if config row does not yet exist). Mismatch returns `409 revision_conflict`. Increments `revision` atomically; leaves `published_config` untouched.
- **`PublishTheme`:** Atomically copies `draft_config` -> `published_config` (or initializes defaults if unpublished), increments `revision`, sets `published_revision = newRevision`, sets `published_at = NOW()`, optionally activates `theme_key` in `store_theme_selections`, and immediately invalidates in-process `ThemeCache`.
- **`SwitchActiveTheme`:** Updates `store_theme_selections.active_theme_key` (`expected_selection_revision` checked if supplied) and inserts defaults for the target `theme_key` **only if absent** (`ON CONFLICT DO NOTHING`), preserving prior themes' `draft_config` and `published_config` non-destructively.
- **`ResetDraftToPublished`:** Restores `draft_config` from `published_config` (or theme defaults if never published) and increments `revision`.

---

## 5. Authenticated Draft Preview Flow

Draft previews never rely on query-string bypasses, `localStorage` tokens, public draft endpoints, or RLS relaxation:

```text
Admin UI (store:read + CSRF)
  |-- 1. POST /api/v1/stores/:storeID/themes/:themeKey/preview-sessions
  |<--   { exchange_code (60s TTL), expires_at (15m), preview_domains (verified only) }
  |
  v  Opens https://<verified-domain>/preview/enter?code=<exchange_code>
Astro SSR (/preview/enter)
  |-- 2. Extract & validate Host -> POST /api/v1/public/theme-preview/exchange
  |<--   Go validates host -> store_id, atomically consumes single-use exchange_code,
  |      verifies active store_memberships (store:read), returns preview_token
  |-- 3. Sets HttpOnly, SameSite=Lax, Path=/, Max-Age=900 cookie: arbah_theme_preview
  |      with Cache-Control: no-store, Referrer-Policy: no-referrer -> 303 Redirect /
  |
Astro SSR Page Request (loadStorefrontContext)
  |-- 4. Cookie arbah_theme_preview present -> GET /api/v1/public/theme-preview
  |      (Host + X-Theme-Preview-Token header)
  |<--   200 { is_draft: true, config: draft_config } OR 401 (expired/revoked/wrong store)
  |      On 401: clears cookie and falls back cleanly to published theme
  |
Exit Preview
  |-- 5. POST /api/storefront/preview/exit (same-origin verified)
  |-- 6. Calls POST /api/v1/public/theme-preview/exit (revokes DB session) & clears cookie
```

---

## 6. Cache-Control, ETag & Vary Matrix

| Endpoint / Surface | `Cache-Control` | `ETag` / `Vary` | Rationale |
| --- | --- | --- | --- |
| `GET /api/v1/public/theme` | `public, max-age=30, must-revalidate` | `W/"<store_id>:<theme_key>:<rev_or_default>:<meta_hash>"`; `Vary: Host, X-Forwarded-Host` | Zero PII, zero cookies, published config only; gated by `storesSvc.ResolvePublicStore(host)` so suspended/unverified domains fail closed immediately; supports `304 Not Modified` |
| `GET /api/v1/public/theme-preview*` / `/preview/enter` / `/api/storefront/preview/exit` | `no-store` | `Vary: Host, X-Forwarded-Host, X-Theme-Preview-Token` | Authenticated draft-only data; never stored in shared caches |
| `GET/PUT/POST /api/v1/stores/:storeID/themes*` | `no-store` | Authenticated admin scope | Draft configs & preview tokens |
| `GET /api/v1/public/cart*`, `/orders*`, `/auth/*` | `no-store` | Cookie / customer scope | Customer-private responses |
| Astro SSR HTML (`loadStorefrontContext`) | `private, no-store` | `Vary: Host, X-Forwarded-Host, Cookie` | Embeds cart item count & optional draft preview banner |

### Legacy `store_settings.public` Compatibility
If `/api/v1/public/theme` returns `404` against an older/mock backend, `apps/storefront/src/lib/store-context.ts` falls back to `resolvePublicStore(host)` + `resolveStoreTheme(store)` (`apps/storefront/src/lib/theme.ts`), preserving all existing `theme.test.ts` behavior. On the Go side, when a store has no `store_theme_configs` row yet, `defaults.go` applies safe legacy `store_settings.public` branding/palette overrides onto the default Moto `ThemeConfigDocument`.

### Centralized Demo Photography & Merchant Replacement Strategy
Moto demo photography lives strictly inside [demo-media.ts](file:///d:/Dev/Arbah/apps/storefront/src/themes/moto/demo-media.ts) as read-only fallback metadata referencing 18 visually vetted, `HTTP 200`-verified Unsplash `photo-*` assets (no random endpoints, no DB writes, no changes to `product_media` or S3/MinIO security). Resolution order:
1. Real merchant imagery (`settings.image_url`, `category.image_url`, `product.image_url`, `product.image_variants`) **always wins**.
2. If absent and `STOREFRONT_ENABLE_DEMO_MEDIA` is not `false`/`0`/`off`, Moto selects deterministic responsive Imgix URLs (`400w`/`800w`/`1200w`/`1600w`) matched by category/product keywords.
3. If `STOREFRONT_ENABLE_DEMO_MEDIA=false` (or an external CDN request fails), components render the clean machined spec-plate/muted fallback surface with zero layout shift.

---

## 7. Prohibited Patterns Checklist (R6)

- [x] No free-form drag-and-drop or canvas-based page builder
- [x] No absolute positioning layout builders or arbitrary column-resizing grids
- [x] No bloated settings panels (strictly bounded `ThemeConfigDocument`)
- [x] No arbitrary HTML/CSS/JS input fields, `set:html`, or `dangerouslySetInnerHTML` for merchant content
- [x] No merchant-uploaded frontend code or dynamic `import(userInput)`
- [x] No unsafe URL schemes (`javascript:`, `data:`, `vbscript:`, `//`)
- [x] No Redis, Valkey, message brokers, or Kubernetes introduced
- [x] No RLS bypasses (`BYPASSRLS`, superuser runtime queries, or unscoped queries)
- [x] No `localStorage` / `sessionStorage` auth or preview tokens
