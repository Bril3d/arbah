# Arbah Multi-Theme Visual & UX Review Gate (`ARBAH_THEME_VISUAL_REVIEW.md`)

**Status:** Code-Grounded Review Completed — Live Browser Screenshots Pending Local/CI Capture  
**Branch:** `feat/multi-theme-engine`  
**Reviewed Theme:** `moto` (*Precision Workshop & Paddock*, v1.0.0) & Admin Theme Editor (`apps/admin/src/pages/ThemesPage.tsx`)  
**Reference Standard:** `docs/design/ARBAH_THEME_RESEARCH.md` & `d:\Dev\Arbah\.agents\skills\frontend-design\SKILL.md`

> **Screenshot Transparency Notice:** Automated visual screenshots across desktop/tablet/mobile viewports were **not captured** in this run. Do **not** treat this review as a visual pixel sign-off. Run the reproducible local capture checklist in Section 4 after starting the API, storefront, and admin servers.

---

## 1. Honest Design Review Gate (Code-Grounded)

| Review Question | Assessment | Evidence / Honest Notes |
| --- | --- | --- |
| Does it resemble a real commercial motorcycle store? | **Yes (structurally)** | Cool mineral canvas (`#F4F5F6`), pitwall charcoal header (`#14181F`), signal vermilion CTA accent (`#C83E1D`), machined `1px` borders, SKU mono tags, and prominent search match commercial powersports expectations (`FC-Moto`, `Meka`, `Triumph`) rather than a generic SaaS landing page. |
| Is it visually distinct from a generic ecommerce template? | **Yes** | Avoids cream/terracotta editorial defaults, pill-button spam, glassmorphism, floating drop shadows, and random gradients. Uses `Space Grotesk` + `Inter` with `tabular-nums` strictly on prices/stock and `font-mono-code` strictly on SKUs/order codes. |
| Does it work for spare-part-only businesses? | **Yes** | Empty `category_grid` and empty category-filtered `featured_products` auto-hide cleanly; products without uploaded images render a structured Moto technical spec-plate (brand, SKU, configuration count, live stock state) instead of broken images or fake stock bikes. |
| Is search prominent enough? | **Yes** | Persistent header search bar (`md+`), mobile menu search form, and optional homepage hero search bar all submit to `/products?q=...`. Backend `ListPublicProducts` searches name, brand, description, and SKU. |
| Is the typography intentional? | **Yes** | `Space Grotesk` (`500`–`700`) for display hierarchy, `Inter` (`400`–`600`) for UI/body readability (`max-w-[60ch]`–`65ch`), mono reserved for SKUs/codes. |
| Are product cards practical? | **Mostly yes** | Display image or spec-plate, stock badge, brand/category, SKU mono tag, title, 2-line description, tabular price, compare-at strikethrough, and `View details` link. |
| Is the mobile experience genuinely usable? | **Mostly yes (minor a11y gaps)** | Responsive grids collapse cleanly (`1 -> 2 -> 3/4` cols), sticky header stays compact, mobile search/categories sit inside `<details>` menu. See Weakness #2 below regarding Escape/click-outside handling. |
| Is the page too dark or visually noisy? | **No** | Light `#F4F5F6` / `#FFFFFF` body surfaces dominate; dark `#14181F` is confined intentionally to the compact header anchor and optional dark promo banner. |
| Are there excessive gradients or decorative shapes? | **No** | Flat architectural surfaces with crisp `1px` `#D2D7DF` structural borders and zero decorative blobs. |
| Does the design rely on unrealistic imagery? | **No** | Zero copyrighted/unlicensed bike photography committed; admin theme previews are original inline SVG wireframes; missing product photos use structured spec plates. |
| Is the spacing consistent? | **Yes** | `max-w-7xl` container with uniform `px-4 sm:px-6 lg:px-8` gutters and consistent vertical section cadence. |
| Is the product information hierarchy correct? | **Yes** | PDP prioritizes gallery/spec plate, brand, title, price, SKU, stock, variant selection, add-to-cart, description, and verified technical specs (`brand`, `sku`, `weight_grams`, options). Compatibility is shown **only** when backed by verified data (currently optional neutral contact notice). |
| Does the storefront look professional enough to sell to a real merchant? | **Conditional** | Strong foundation, but real merchant demos need product-to-media linking (`AUD-061`) so uploaded photos appear directly on product cards and PDPs without falling back to category imagery or spec plates. |
| Is the design inspired by research rather than copied? | **Yes** | Grounded in 20 documented references (14 Moto, 6 Atelier/Maison) with zero copied branding, templates, or source assets. |

---

## 2. Specific Weaknesses Found During Inspection

1. **Product Photography Linking Gap (High Visual Impact):** `catalog.PublicProduct` does not yet link to `public.media` (`AUD-061`). Real merchants uploading product images in Media Library cannot yet bind them directly to product cards or multi-image PDP galleries.
2. **Mobile `<details>` Menu Keyboard/Focus UX (`MotoHeader.astro`):** The mobile menu opens cleanly via native `<details>`/`<summary>`, avoiding extra client JS, but lacks `Escape`-key close and click-outside dismissal.
3. **Unencoded Category Active-Nav Check (`MotoHeader.astro:159`):** `currentPath === '/categories/' + cat.slug` compares the raw slug instead of `encodeURIComponent(cat.slug)` (harmless for standard slugs, inconsistent with `href`).
4. **External Font Loading (`MotoLayout.astro:45-63`):** Google Fonts are loaded externally rather than self-hosted, leaking shopper IP/Referer to Google and adding a network round-trip (system fallbacks prevent layout failure).
5. **Hero Image Aspect / Responsive Variants (`HeroShowcaseSection.astro:83-90`):** Uses plain `<img>` rather than `ResponsiveImage.astro` (since theme settings store a single `image_url`, not variant metadata yet).
6. **Compare-At Price Comparison (`MotoProductCard.astro:24`):** Uses `Number(product.compare_at_price) > Number(product.price)` strictly for rendering the strikethrough badge (monetary display/totals remain server-authoritative).
7. **Admin Bundle Size Notice:** `apps/admin` Vite production build warns that `dist/assets/index-*.js` is `874.35 kB` (`252.17 kB` gzip) because pages are eagerly imported rather than route-lazy-loaded.
8. **Deferred Themes:** `atelier` and `maison` are cleanly registered stubs with SVG schematic cards in Admin, not yet visually implemented storefront themes.

---

## 3. Recommended Improvements (Follow-Up Milestones)

1. Implement `product_media` relational linking + CDN/signed read URLs so real optimized WebP `srcset` galleries appear on Moto cards and PDPs.
2. Add lightweight `Escape` + click-outside dismissal to `MotoHeader.astro` mobile menu and self-host `Space Grotesk` / `Inter` woff2 subsets.
3. Split `apps/admin` routes with `React.lazy` / dynamic route imports to bring initial JS chunk well below `500 kB`.
4. Implement `atelier` and `maison` themes reusing the verified `ThemeConfigDocument` and `SectionRegistry` contracts.

---

## 4. Reproducible Local Screenshot Capture Checklist

When verifying visually in a local browser (or Playwright script), run:

```powershell
# 1. Ensure Docker services (postgres, minio, api) are running and migrated to version 15
docker compose --profile migrate run --rm migrate up

# 2. Start storefront and admin dev servers
Push-Location apps/storefront; npm run dev   # http://alpha.localhost:4321
Push-Location apps/admin;      npm run dev   # http://localhost:5173
```

Capture and inspect the following viewports (`1440×900` desktop, `768×1024` tablet, `390×844` mobile, `320×568` small mobile):
1. Moto homepage — desktop (`1440×900`) & mobile (`390×844`)
2. Product listing (`/products`) — desktop & mobile (verify search bar, category pills, sort, pagination, SKU tags)
3. Product detail (`/products/:slug`) — desktop & mobile (verify gallery/spec-plate, variant chips, stock badge, sticky purchase card, specs table)
4. Cart (`/cart`) & Checkout (`/checkout`)
5. Admin Theme Selector (`/stores/:storeId/themes`) — verify `Moto` active card and `Atelier`/`Maison` planned stubs
6. Admin Section Editor — verify add, move up/down, enable/disable, edit settings, save draft, publish
7. Authenticated Draft Preview — click **Preview draft** → verify `/preview/enter` redirects to storefront with draft preview banner → click **Exit preview**
