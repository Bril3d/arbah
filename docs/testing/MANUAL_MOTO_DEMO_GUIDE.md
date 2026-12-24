# MotoZone Manual Testing Guide (`MANUAL_MOTO_DEMO_GUIDE.md`)

This guide walks you through manually testing the **MotoZone** motorcycle ecommerce storefront, multi-page catalog pagination, COD checkout, Merchant Admin workflows, role-based access control (RBAC), and theme preview/publish lifecycle on your local machine.

> **Security Note:** Generated passwords for development accounts are **never committed to Git**. They are stored exclusively in the gitignored file `services/api/tmp/moto-demo-credentials.local` (mode `0600`).

---

## 1. Local Development URLs

| Surface | URL | Purpose |
| --- | --- | --- |
| **MotoZone Storefront** | `http://motozone.localhost:4321` | Public storefront (Moto theme, `TND`, 10 categories, 44 products, 16 variants) |
| **Merchant Admin** | `http://localhost:5173` | Store operations, catalog, inventory, orders, themes & team |
| **Go API** | `http://127.0.0.1:8088/api/v1` | REST API (`arbah-api-1` in Docker) |
| **Health Ready Probe** | `http://127.0.0.1:8088/health/ready` | Verifies API + PostgreSQL readiness |
| **MinIO Console (local)** | `http://127.0.0.1:9001` | Inspect local S3 object storage (`arbah-media` private bucket) |

*(Modern Chromium/Edge/Firefox resolve `*.localhost` to `127.0.0.1` automatically — no `/etc/hosts` edit required.)*

---

## 2. Seeding, Resetting & Retrieving Credentials (PowerShell)

Run all commands from the repository root (`d:\Dev\Arbah`). Ensure PostgreSQL (`5434`) and `arbah-api-1` (`8088`) are running and migrated to version 15.

### Seed or re-run idempotently
```powershell
Push-Location services/api
Get-Content ../../.env | ForEach-Object {
  if ($_ -match '^(DATABASE_URL|MIGRATION_DATABASE_URL)=(.+)$') {
    [Environment]::SetEnvironmentVariable($matches[1], $matches[2], 'Process')
  }
}
$env:APP_ENV = 'development'
go run ./cmd/seed-moto-demo
Pop-Location
```

### Retrieve generated local dev credentials
```powershell
Get-Content services/api/tmp/moto-demo-credentials.local
```

### Reset ONLY the MotoZone & Sandbox demo tenants (requires confirmation)
```powershell
Push-Location services/api
Get-Content ../../.env | ForEach-Object {
  if ($_ -match '^(DATABASE_URL|MIGRATION_DATABASE_URL)=(.+)$') {
    [Environment]::SetEnvironmentVariable($matches[1], $matches[2], 'Process')
  }
}
$env:APP_ENV = 'development'
go run ./cmd/seed-moto-demo -reset -confirm-reset
Pop-Location
```

*Safety guarantees:* `seed-moto-demo` refuses to run when `APP_ENV` is `production` or `staging`, refuses `-reset` without `-confirm-reset`, rejects `SUPERUSER`/`BYPASSRLS` database roles, and **never touches unrelated tenants or stores**.

---

## 3. Dedicated Manual Testing Accounts

| Account Email | Store / Role | What to Test |
| --- | --- | --- |
| `owner@arbah.test` | **Arbah Sandbox Org** (`owner`) | Tenant/store onboarding, creating additional stores, store switching, confirming **403** when attempting to access MotoZone |
| `moto.owner@arbah.test` | **MotoZone** (`owner`) | Full access: products, categories, inventory, orders, shipping/taxes/discounts, payment methods, themes, domains & team management |
| `moto.manager@arbah.test` | **MotoZone** (`admin` — manager) | Manage catalog, inventory, orders, themes; verify **403** when attempting ownership-only actions (such as granting the `owner` role) |
| `moto.staff@arbah.test` | **MotoZone** (`staff`) | Read store data, create draft theme previews, and handle operational order/COD tasks; verify **403** when creating products or publishing themes |

*(Arbah's RBAC model defines `owner`, `admin`, and `staff` store roles. `moto.manager@arbah.test` uses the `admin` role.)*

---

## 4. Public Customer Storefront Walkthrough

1. **Browse homepage:** Open `http://motozone.localhost:4321`.
   - Confirm hero motorcycle photography, 10 department category cards, featured in-stock arrivals, workshop feature strip, `MOTO10` promo banner, and brand story section.
2. **Search by keyword or SKU:**
   - Search `Brembo` → finds brake pads.
   - Search `MZ-ELC-NGK-CR9EIX` → finds exact NGK Iridium spark plug.
   - Search `nonexistent-part-999` → shows honest empty state with **Reset filters**.
3. **Category & price filtering + sorting:**
   - Click **Helmets** pill → lists 5 helmets (`/categories/helmets`).
   - Filter `min_price=100`, `max_price=500`, sort `Price: low to high` → verify order updates and pagination resets to page 1.
4. **Catalog pagination (44 products, 12 per page → 4 pages):**
   - Open `http://motozone.localhost:4321/products`.
   - Verify header summary shows `Showing 1–12 of 44 items`, `Previous` is disabled (`aria-disabled="true"`), page `1` is highlighted.
   - Click **Page 2** → URL updates to `?page=2`, shows `13–24 of 44` distinct items with zero duplicates.
   - Click **Page 4** (last page) → shows `37–44 of 44` (8 items), `Next` is disabled.
   - Open `?page=99` directly → displays `Page 99 is out of range` with **Return to page 1**.
   - Refresh and use browser Back/Forward → query params and page state persist cleanly.
5. **Product details, variants & stock:**
   - Open **Shark Ridill 2 Full-Face Helmet** (`/products/shark-ridill-2-full-face-helmet`).
   - Switch gallery thumbnails (`1`, `2`, `3`) and verify main image swaps.
   - Select **Size `M`** (`11 available`) → Add to cart works; select **Size `L`** (`Out of stock`) → button disables cleanly.
6. **Cart & COD Checkout:**
   - Open `/cart`, adjust quantity, and apply sample promo code **`MOTO10`** (10% off orders over `150.00 TND`).
   - Proceed to `/checkout`. Use country **`Tunisia` (`TN`)** to see **Standard Courier (`9.00 TND`)** or **Free Delivery over `300 TND`**.
   - Choose **Cash on Delivery**, submit order, and confirm the order reference + guest receipt page (`/orders/ORD-...`) render with `pending` status.

---

## 5. Merchant Admin & RBAC Walkthrough

> **Store Discovery Note:** Because the API does not yet expose a cross-tenant `GET /auth/stores` endpoint, paste the **MotoZone Store ID** under **Connect by Store ID** on `/stores` after logging in:
>
> `33f3553c-81be-4e3c-962e-99b03f3b08ef`

1. **Log in as `moto.owner@arbah.test`** at `http://localhost:5173`.
2. **Open `MotoZone`** using the Store ID above (or navigate directly to `http://localhost:5173/stores/33f3553c-81be-4e3c-962e-99b03f3b08ef`).
3. **Products & Categories:** Verify 44 products and 10 categories load. Create a test draft product, confirm it does **not** appear publicly, then archive or keep as desired.
4. **Inventory:** Adjust stock on any item and verify the immutable inventory movement history records your user and reason.
5. **Orders & Payments:** Open the order placed in Section 4, update fulfillment status, and confirm Cash on Delivery collection on **Payments**.
6. **Themes, Draft Preview & Publish:**
   - Open **Themes**, switch to **Pages & sections**, edit the Hero heading, click **Save draft**.
   - Click **Preview draft** → opens `http://motozone.localhost:4321/` with the dark **Draft Preview** banner and your unpublished heading (verify regular incognito shoppers still see the published heading!).
   - Click **Exit preview** → banner clears and published heading returns.
   - Return to Admin and click **Publish** (or **Reset draft** to discard changes).
7. **Test Manager (`moto.manager@arbah.test`):**
   - Sign out and sign back in as `moto.manager@arbah.test`.
   - Confirm catalog/inventory/orders/theme editing work, while granting the `owner` role on **Team** is rejected by the API (`403`).
8. **Test Staff (`moto.staff@arbah.test`):**
   - Sign out and sign back in as `moto.staff@arbah.test`.
   - Confirm operational pages open, manage-only navigation items are hidden, and direct API attempts to create products or publish themes return `403`.
   - Confirm staff can still launch **Preview draft**.
9. **Test Cross-Tenant Isolation (`owner@arbah.test`):**
   - Sign in as `owner@arbah.test` → confirm access only to **Arbah Sandbox Store**, never **MotoZone**.

---

## 6. Known Limitations

- **Locale:** Storefront UI is currently English (`en`); French localization (`fr`) is not yet implemented.
- **Currency precision:** `TND` prices are stored using PostgreSQL `numeric(12,2)` (2 decimal places rather than 3-decimal millimes).
- **Vehicle compatibility:** No Year/Make/Model fitment table is implemented yet (`docs/architecture/VEHICLE_COMPATIBILITY.md` documents the planned design). Products state general technical specs only.
- **Product media linking:** Uploaded Media Library assets are not yet relationally linked to products (`AUD-061`). Demo photography comes from `apps/storefront/src/themes/moto/demo-media.ts` and can be turned off with `STOREFRONT_ENABLE_DEMO_MEDIA=false`.
- **Single-theme release:** Only `moto` is currently implemented; `atelier` and `maison` remain planned stubs.
