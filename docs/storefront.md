# Multi-Tenant Public Storefront (`apps/storefront`)

`apps/storefront` is the server-rendered Astro 7.5 + TypeScript + Tailwind CSS v4 + React 19 multi-theme customer-facing storefront for the Arbah white-label commerce platform.

## Architecture & Multi-Tenant Isolation

- **Server-side Host Resolution (`output: 'server'` with `@astrojs/node`)**:
  - Every request resolves the store exclusively from the validated HTTP `Host` header (or `X-Forwarded-Host` only when `STOREFRONT_TRUST_FORWARDED_HOST=true`).
  - Client query parameters, headers, or request bodies carrying `tenant_id` or `store_id` are never trusted.
  - All SSR pages set `Cache-Control: private, no-store` and `Vary: Host, X-Forwarded-Host, Cookie` so tenant responses never leak across domains in caches.
- **Same-Origin Origin Verification (`src/middleware.ts` + BFF Proxy `src/pages/api/storefront/[...path].ts`)**:
  - Restricts browser mutations to an explicit allowlist of public endpoints (`public/cart*`, `public/shipping-methods`, `public/payment-methods`, `public/orders`, `public/orders/lookup`, and preview exit).
  - Enforces same-origin `Origin` and `Sec-Fetch-Site` verification on state-changing requests.
  - Forwards `X-Forwarded-Host` and `arbah_cart` `HttpOnly` cookies transparently to the Go API without storing cart, preview, or guest order tokens in `localStorage` or `sessionStorage`.
  - Sets a scoped, short-lived `HttpOnly` `arbah_order_receipt` cookie (`Path=/orders`, `SameSite=Lax`) after checkout/lookup so order receipts render server-side without putting secret guest tokens in URLs.

## Multi-Theme Engine & Moto Flagship Theme

See [THEME_ENGINE.md](file:///d:/Dev/Arbah/docs/architecture/THEME_ENGINE.md) and [ARBAH_THEME_RESEARCH.md](file:///d:/Dev/Arbah/docs/design/ARBAH_THEME_RESEARCH.md) for the full design system, section registry, and theme lifecycle.

- **Compile-Time Theme Registry (`src/lib/theme-registry.ts`)**: Allowlists `moto` (`implemented`, selectable), plus planned stubs `atelier` and `maison` (`registered_stub`, falling back deterministically to `moto`). Dynamic imports from untrusted input are prohibited.
- **Section Registry (`src/lib/section-registry.ts`)**: Controlled, page-allowlisted sections (`hero_showcase`, `category_grid`, `featured_products`, `feature_strip`, `promo_banner`, `brand_story`, `faq_or_notices`) with strict schema/URL validation and zero arbitrary HTML/JS.
- **Moto Flagship Theme (`src/themes/moto/`)**: Industrial-sporty storefront (*Precision Workshop & Paddock*) using `Space Grotesk` + `Inter`, cool mineral canvas (`#F4F5F6`), dark pitwall header (`#14181F`), signal vermilion accent (`#C83E1D`), prominent catalog/SKU search, responsive images via `ResponsiveImage.astro` (falling back cleanly to technical spec plates when media is absent), and Moto-styled listing, PDP, cart, checkout, and order views.
- **Authenticated Draft Preview (`/preview/enter` & `/api/storefront/preview/exit`)**: Exchanges a short-lived (`60s`), single-use code for a store-scoped `HttpOnly` `arbah_theme_preview` cookie (`15m`, `no-store`, `Referrer-Policy: no-referrer`), verifies active membership server-side, and renders `MotoPreviewBanner.astro` with a one-click exit form.
- **Legacy Compatibility**: If `/api/v1/public/theme` returns `404`, `src/lib/store-context.ts` falls back to `resolvePublicStore` + `resolveStoreTheme` (`src/lib/theme.ts`).

## Local Development

### 1. Start PostgreSQL & Go API
From repository root:

```powershell
Copy-Item .env.example .env
docker compose up -d --build
docker compose --profile migrate run --rm migrate up
```

Ensure `API_CORS_ALLOWED_ORIGINS` and `TRUSTED_PROXIES` in `.env` cover your local API connection (the storefront server talks to `API_BASE_URL`, e.g., `http://127.0.0.1:8080/api/v1`, so `127.0.0.1` must be in `TRUSTED_PROXIES` for `X-Forwarded-Host` resolution).

### 2. Install & Run Storefront
From `apps/storefront/`:

```powershell
Copy-Item .env.example .env
npm install
npm run dev
```

### 3. Testing Multiple Storefronts Locally
Use distinct `.localhost` subdomains (which resolve to `127.0.0.1` in modern browsers without editing `hosts`):
- Store A custom verified domain: `alpha.localhost` -> visit `http://alpha.localhost:4321/`
- Store B custom verified domain: `beta.localhost` -> visit `http://beta.localhost:4321/`

Or, for quick single-store local preview on `http://localhost:4321`, set `STOREFRONT_DEV_FALLBACK_HOST=alpha.localhost` in `apps/storefront/.env` (active only when `NODE_ENV=development`).

## Commands

From `apps/storefront/`:

```powershell
npm run check   # Astro + TypeScript strict type-checking
npm run build   # Type-check + production Node SSR build (dist/)
npm test        # Vitest unit tests + compiled SSR multi-tenant E2E tests
npm start       # Run production standalone server (node ./dist/server/entry.mjs)
```

## Current Backend Limitations

- **Product & Variant Media**: The backend `PublicProduct` and `PublicVariant` responses currently do not attach resolved public media image URLs from `product_media`/`media` (`PublicCategory.image_url` and `CartItem.image_url` are optional/nullable). When image URLs are absent, the storefront renders high-contrast architectural typographic plates showing brand, SKU, variant/edition info, and live stock availability.
- **Guest Order Confirmation Lookup**: `GET /api/v1/public/orders/:orderNumber` requires the `X-Order-Access-Token` header returned once on `POST /api/v1/public/orders`, handled transparently via the same-origin `HttpOnly` `arbah_order_receipt` cookie and manual lookup form at `/orders/lookup`.
