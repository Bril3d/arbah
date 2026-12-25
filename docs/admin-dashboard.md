# Store Admin Dashboard (`apps/admin`)

`apps/admin` is the merchant administration dashboard for the Arbah multi-tenant white-label commerce platform.

## Technology Stack

- **React 19 + TypeScript (strict mode, `noUncheckedIndexedAccess`)**
- **Vite** + **Tailwind CSS v4**
- **shadcn/ui** component primitives backed by **Radix UI**
- **TanStack Router** for typed client routing and route guards
- **TanStack Query** for server state synchronization and cache invalidation
- **React Hook Form + Zod** for form validation
- **Vitest + React Testing Library** for unit and integration tests

## Authentication, CSRF, and Tenant Isolation

- **Opaque `HttpOnly` Cookie Sessions**: The API sets `arbah_session` (`HttpOnly`, `SameSite=Lax`, `Secure` in production) and `arbah_csrf`. No session or access tokens are ever stored in `localStorage` or `sessionStorage`.
- **CSRF Double-Submit Protection**: Mutating requests (`POST`, `PATCH`, `DELETE`) attach `X-CSRF-Token` from the `arbah_csrf` cookie (bootstrapped via `GET /api/v1/auth/csrf` when needed, with one automatic refresh retry if `csrf_failed` occurs).
- **Server-Verified Store Context**: Visiting `/stores/:storeId/*` verifies store membership server-side via `GET /api/v1/stores/:storeId` (with `X-Store-ID`). `StoreProvider` resolves role capabilities (`owner`, `admin`, `staff`) from `GET /api/v1/stores/:storeId/members` without treating UI hiding as security; all authorization is enforced by the Go API and PostgreSQL RLS.
- **Non-Secret Store Registry**: Because the Go API does not yet expose a `GET /api/v1/me/stores` membership listing endpoint, `apps/admin` stores only non-secret store identifier references (`id`, `tenant_id`, `name`, `slug`, `currency_code`) per `userId` in `localStorage`, and always re-verifies access against the API on load.

## Implemented Capabilities

- **Auth & Onboarding**: Sign in, register, logout, protected route redirects (`?redirect=...`), session restoration on refresh, business tenant onboarding (`POST /api/v1/tenants`), connect to existing store by ID, create additional stores in the same tenant.
- **Overview**: Real paginated totals (orders, catalog count, payments), recent orders table, pending order/COD counts, and an explicit note that full period analytics are not yet exposed by the API.
- **Orders & Order Details**: Search, status/payment filtering, pagination, immutable line-item/tax/discount/address snapshots, server-validated status/fulfillment transitions, carrier & tracking updates, status history timeline, cancellation with inventory/coupon release confirmation, and COD collection confirmation.
- **Payments**: Enable/toggle Cash on Delivery (`cod`), inspect payment ledger & event details, confirm COD collection, and record manual COD refunds (with an explicit note that no live online payment gateway is integrated yet).
- **Catalog, Variants & Categories**: Create/edit/archive simple and variable products, SEO fields, category assignments, complete variant SKU/option/price CRUD, and hierarchical category CRUD with circular-parent error handling.
- **Inventory**: Inspect `stock_quantity`, `reserved_quantity`, and `available_quantity`, low-stock warnings (`<= 5`), `track_inventory` and `allow_negative` toggles (`owner`/`admin`), stock adjustments with mandatory audit reasons, and immutable movement ledger.
- **Media Library**: Client-side MIME/size validation (`<= 10 MB`), short-lived presigned PUT upload directly to MinIO/S3, upload completion verification, status filtering (`ready`/`pending`/`failed`), `alt_text` editing, URL copy, and asset deletion without any storage credentials in the browser.
- **Shipping, Taxes & Discounts**: Missing-weight policy, shipping zones & flat/free/weight-based/min-order-free methods, tax-inclusive toggle & jurisdiction rules (with merchant legal responsibility notice), coupon & automatic discounts with caps, usage limits, dates, and category targeting.
- **Custom Domains & Team**: Custom domain registration, DNS TXT challenge display & verification, primary domain switching, team membership additions by email, role edits, and last-owner protection feedback.
- **Storefront Themes Editor (`/stores/$storeId/themes`)**: Select themes (`Moto` active; `Atelier`/`Maison` shown as planned stubs), non-destructive theme switching preserving prior configs, global branding & palette editor with hex/URL validation and contrast-safe defaults, page selection (`home`, `catalog`, `product`), ordered section CRUD (add, remove with confirmation, enable/disable, move up/down, structured settings editor + Media Library picker + category picker), optimistic-concurrency draft saving (`409 revision_conflict` recovery), draft reset, authenticated draft preview launcher (single-use code to verified store domain; multi-domain picker; zero-domain notice), atomic publish, and unsaved-changes navigation guard.

## Documented Backend Gaps (Not Fabricated in UI)

The following capabilities are intentionally surfaced honestly or omitted until corresponding Go API endpoints are added:
1. **No global user memberships list (`GET /api/v1/me/stores`)**: Operators use the store switcher/remembered bookmarks or enter a verified Store ID.
2. **No Customers module**: Excluded from sidebar navigation per architecture requirements.
3. **No Product-to-Media attachment API**: Media assets upload and verify in the Media Library independently (and can be picked for theme hero/brand-story images); product gallery linking awaits a catalog media endpoint.
4. **No period analytics or store-wide low-stock summary API**: Overview displays live counts from fetched pages without fabricated metrics or charts.
5. **No Vehicle Compatibility / YMM module**: Proposed in [VEHICLE_COMPATIBILITY.md](file:///d:/Dev/Arbah/docs/architecture/VEHICLE_COMPATIBILITY.md); no fabricated fitments are shown.

## Local Development

```powershell
cd apps/admin
Copy-Item .env.example .env
npm install
npm run dev
```

Open `http://localhost:5173`. Ensure `API_CORS_ALLOWED_ORIGINS` in the root `.env` includes `http://localhost:5173` and `VITE_API_BASE_URL` matches the running Go API (e.g., `http://localhost:8088/api/v1` or `http://localhost:8080/api/v1`).

## Commands

```powershell
npm run check   # TypeScript strict check (tsc -b --noEmit)
npm run test    # Vitest unit and component integration suite
npm run build   # Production TypeScript + Vite bundle
```
