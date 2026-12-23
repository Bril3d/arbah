# Multi-Tenant Public Storefront (`apps/storefront`)

`apps/storefront` is the server-rendered Astro 5 + TypeScript + Tailwind CSS v4 + React 19 customer-facing storefront for the Arbah white-label commerce platform.

## Architecture & Multi-Tenant Isolation

- **Server-side Host Resolution (`output: 'server'` with `@astrojs/node`)**:
  - Every request resolves the store exclusively from the validated HTTP `Host` header (or `X-Forwarded-Host` only when `STOREFRONT_TRUST_FORWARDED_HOST=true`).
  - Client query parameters, headers, or request bodies carrying `tenant_id` or `store_id` are never trusted.
  - All SSR pages set `Cache-Control: private, no-store` and `Vary: Host, X-Forwarded-Host, Cookie` so tenant responses never leak across domains in caches.
- **Same-Origin BFF Proxy (`src/pages/api/storefront/[...path].ts`)**:
  - Restricts browser mutations to an explicit allowlist of public endpoints (`public/cart*`, `public/shipping-methods`, `public/payment-methods`, `public/orders`, `public/orders/lookup`).
  - Enforces same-origin `Origin` verification on state-changing requests.
  - Forwards `X-Forwarded-Host` and `arbah_cart` `HttpOnly` cookies transparently to the Go API without storing cart or guest order tokens in `localStorage` or `sessionStorage`.
  - Sets a scoped, short-lived `HttpOnly` `arbah_order_receipt` cookie (`Path=/orders`, `SameSite=Lax`) after checkout/lookup so order receipts render server-side without putting secret guest tokens in URLs.

## White-Label Design System

Stores customize branding safely via `store_settings.public` (`public_settings`) validated by `src/lib/theme.ts`:
- `branding`: `name`, `tagline`, `logo_url`
- `palette`: `primary`, `secondary`, `background`, `surface`, `muted`, `text`, `text_muted`, `border` (strict 6-digit `#RRGGBB` validation + WCAG foreground ink contrast computation)
- `font_preset`: `editorial` (`Newsreader` + `Plus Jakarta Sans`), `modern`, `classic`
- `radius_preset`: `sharp`, `soft`, `rounded`
- `hero`: `title`, `subtitle`, `cta_label`, `cta_href` (relative paths only), `image_url`
- `promo`: `label`, `title`, `description`, `cta_label`, `cta_href`
- `announcement`: top bar store notice
- `seo`: `title`, `description`

Invalid CSS, `javascript:` URLs, or missing settings fall back cleanly to the default **Architectural Editorial Showroom** theme.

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
