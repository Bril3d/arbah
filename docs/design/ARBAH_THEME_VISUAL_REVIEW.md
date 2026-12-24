# Arbah Multi-Theme Visual & UX Review Gate (`ARBAH_THEME_VISUAL_REVIEW.md`)

**Status:** Stabilized & Visually Verified Across Desktop, Tablet & Mobile Viewports (`feat/multi-theme-engine`)  
**Branch:** `feat/multi-theme-engine`  
**Reviewed Theme:** `moto` (*Precision Workshop & Paddock*, v1.0.0) & Admin Theme Editor (`apps/admin/src/pages/ThemesPage.tsx`)  
**Reference Standard:** `docs/design/ARBAH_THEME_RESEARCH.md` & `d:\Dev\Arbah\.agents\skills\frontend-design\SKILL.md`

> **Screenshot Transparency Notice:** Full-page live browser screenshots were captured and visually inspected via Playwright on `http://shop-a.localhost:4321` across desktop (`1440×900`), tablet (`768×1024`), and mobile (`390×844`) — plus overflow checks at `1024×768`, `820×1180`, and `320×568`. Temporary `.playwright-mcp/` screenshot files are intentionally excluded from Git. The small floating dark pill visible in dev screenshots is the Astro dev toolbar (absent in production builds).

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
3. **Unencoded Category Active-Nav Check (`MotoHeader.astro:169`):** Fixed — now compares `encodeURIComponent(cat.slug)` consistently with `href`.
4. **External Font Loading (`MotoLayout.astro:45-63`):** Google Fonts are loaded externally rather than self-hosted, leaking shopper IP/Referer to Google and adding a network round-trip (system fallbacks prevent layout failure).
5. **Hero Image Aspect / Responsive Variants (`HeroShowcaseSection.astro:83-90`):** Uses plain `<img>` rather than `ResponsiveImage.astro` (since theme settings store a single `image_url`, not variant metadata yet).
6. **Compare-At Price Comparison (`MotoProductCard.astro:24`):** Uses `Number(product.compare_at_price) > Number(product.price)` strictly for rendering the strikethrough badge (monetary display/totals remain server-authoritative).
7. **Admin Bundle Size Notice:** `apps/admin` Vite production build warns that `dist/assets/index-*.js` is `874.35 kB` (`252.17 kB` gzip) because pages are eagerly imported rather than route-lazy-loaded.
8. **Deferred Themes:** `atelier` and `maison` are cleanly registered stubs with SVG schematic cards in Admin, not yet visually implemented storefront themes.
9. **Favicon & Dev Encoding Resolved:** Binary 32×32 [favicon.ico](file:///d:/Dev/Arbah/apps/storefront/public/favicon.ico) (matching updated `favicon.svg`) now returns `200 image/x-icon` (0 console 404s). The two seeded dev rows (`machined-brass-scale`, `matte-stoneware-carafe`) containing double-encoded UTF-8 em-dash bytes (`C3 A2 E2 82 AC E2 80 9D` = `â€”`) in `arbah_dev` (`db_encoding = UTF8`) were repaired in place with `chr(8212)` (`E2 80 94`). Regression tests now cover accented Latin, punctuation, Arabic, and Japanese text across both Go JSON validation/PostgreSQL and Astro SSR.
10. **Demo Photography vs. Seeded Copy Context:** The seeded dev store (`Kanso Goods`) contains desk-object names/descriptions while rendering the `moto` flagship theme with Unsplash motorcycle demo photography. When real merchants upload product/category images (and once `product_media` relational linking is implemented), merchant assets automatically replace all demo fallbacks. Set `STOREFRONT_ENABLE_DEMO_MEDIA=false` to disable stock fallbacks entirely.

---

## 2a. Unsplash Moto Demo Photography & Attribution (`demo-media.ts`)

All demo imagery is centralized in [demo-media.ts](file:///d:/Dev/Arbah/apps/storefront/src/themes/moto/demo-media.ts) — zero random endpoints (`source.unsplash.com`), zero hardcoded URLs scattered across components, and zero database writes. All 18 assets return `HTTP 200 image/jpeg`, generate responsive Imgix `srcset` URLs (`auto=format&fit=crop&w={W}&h={H}&q=80`), reserve explicit aspect ratios (`aspect-[4/3]` / `aspect-[16/9]` / `aspect-[16/10]`), and hide cleanly on CDN error.

| Logical ID | Unsplash Photo ID | Photographer | Subject | Source Page |
| --- | --- | --- | --- | --- |
| `moto-hero-custom` | `photo-1566977804756-86fd6278b186` | Unsplash contributor | Custom street motorcycle against steel wall | https://unsplash.com/s/photos/custom-motorcycle |
| `moto-hero-workshop` | `photo-1672659604771-9c7ead1e7c88` | Unsplash contributor | Mechanic servicing red sport bike on lift | https://unsplash.com/s/photos/motorcycle-mechanic |
| `moto-cat-brakes` | `photo-1777140846088-cdfeae50fdaa` | C (`@thecurlyone`) | Front brake disc, caliper & fork leg | https://unsplash.com/s/photos/motorcycle-brake |
| `moto-cat-gear` | `photo-1591216117012-82597d240978` | Unsplash contributor | Rider in armored black leather jacket & gloves | https://unsplash.com/s/photos/motorcycle-jacket |
| `moto-cat-helmets` | `photo-1689782917962-b148f9523c12` | Unsplash contributor | Carbon-fiber racing helmet with gold visor | https://unsplash.com/s/photos/motorcycle-helmet |
| `moto-cat-scooters` | `photo-1519750292352-c9fc17322ed7` | Unsplash contributor | Classic red Vespa urban scooter | https://unsplash.com/s/photos/vespa |
| `moto-cat-exhaust` | `photo-1672626923169-dae917c72864` | Komorebi Photo | Carbon fiber exhaust canister & link pipe | https://unsplash.com/s/photos/motorcycle-exhaust |
| `moto-cat-engine` | `photo-1727545724009-8f731e870188` | Unsplash contributor | Engine block, cooling fins & pushrod | https://unsplash.com/s/photos/motorcycle-engine |
| `moto-prod-yamaha` | `photo-1776723210383-8d18b9aa18c7` | Unsplash contributor | White & orange Yamaha retro-sport bike | https://unsplash.com/s/photos/yamaha-motorcycle |
| `moto-prod-exhaust-wheel` | `photo-1774902410481-5b9e54a55def` | Stas.chann | Performance titanium/carbon slip-on exhaust | https://unsplash.com/s/photos/motorcycle-exhaust |
| `moto-prod-rear-assembly` | `photo-1785100301000-cfdf6b1378a8` | Unsplash contributor | Rear wheel, brake rotor & exhaust assembly | https://unsplash.com/s/photos/motorcycle-parts |
| `moto-prod-tank` | `photo-1770818766129-8cbc8f2a62b5` | Unsplash contributor | Matte Kawasaki fuel tank close-up | https://unsplash.com/s/photos/kawasaki-motorcycle |
| `moto-prod-honda` | `photo-1610202926204-c0c9b7d8f112` | Unsplash contributor | Dark Honda street bike on mountain road | https://unsplash.com/s/photos/honda-motorcycle |
| `moto-prod-helmet-bike` | `photo-1661019204667-2a36ee772cc2` | Unsplash contributor | Full-face helmet resting on sport bike | https://unsplash.com/s/photos/motorcycle-helmet |
| `moto-prod-scooter-detail` | `photo-1762540939322-bc8b4a69192c` | Unsplash contributor | Overhead detail of red Vespa scooter | https://unsplash.com/s/photos/scooter |
| `moto-story-workshop` | `photo-1636761358760-101cabeeb699` | Unsplash contributor | Technician wrenching orange-frame bike | https://unsplash.com/s/photos/motorcycle-workshop |
| `moto-promo-garage` | `photo-1558470602-ae3099eda4c8` | Unsplash contributor | Custom motorcycles parked outside workshop | https://unsplash.com/s/photos/motorcycle-shop |
| `moto-editorial-cafe` | `photo-1520430715151-3f9ee314b87a` | Unsplash contributor | Monochrome cafe racer lineup | https://unsplash.com/s/photos/cafe-racer |

**Rejected During Visual Review:**
- `photo-1622866962035-52a551bc7f9f` — **Rejected** (helmet back displayed profanity; replaced with `photo-1689782917962-b148f9523c12`).
- `photo-1756045429147-5580e0ff6aee` — **Rejected** (awkward overhead rear-fender hero crop; replaced with `photo-1566977804756-86fd6278b186`).
- `photo-1598089505331-9d36865a4453` — **Rejected** (sideways monochrome wheel close-up; replaced with `photo-1774902410481-5b9e54a55def`).

**License:** Unsplash License (free for commercial and non-commercial use without permission; attribution recorded here for transparency).

---

## 2b. Live Playwright Verification Matrix & Bugs Fixed

### Responsive Viewport Matrix (`shop-a.localhost:4321`)
| Viewport | Pages Checked | Horizontal Overflow | Broken Images | Console Errors / Warnings |
| --- | --- | --- | --- | --- |
| `1440×900` | `/`, `/products`, `/products/matte-stoneware-carafe` | `0` (`scrollW: 1425`) | `0` (`8/8`, `4/4`, `3/3` thumbs) | `0` / `0` |
| `1024×768` | `/` | `0` (`scrollW: 1009`) | `0` | `0` / `0` |
| `820×1180` | `/` | `0` (`scrollW: 805`) | `0` | `0` / `0` |
| `768×1024` | `/` | `0` (`scrollW: 753`) | `0` (`8/8`) | `0` / `0` |
| `390×844` | `/`, `/cart`, `/checkout` | `0` (`scrollW: 375`) | `0` (`8/8`) | `0` / `0` |
| `320×568` | `/` | `0` (`scrollW: 305`) | `0` | `0` / `0` |

### Key Stabilization Fixes Verified
- **Critical Preview Exchange Bug (`apps/storefront/src/lib/api-server.ts`):** Removed extra unknown `code` key from `{ exchange_code: code }` so Go's `DecodeStrictJSON` accepts preview exchange requests (`303` redirect, `?code=` stripped, `MotoPreviewBanner` visible, `Exit preview` restores published theme). Tightened `storefront-e2e.test.ts` mock to reject unexpected keys.
- **PDP Interactive 3-Thumbnail Gallery (`pages/products/[slug].astro`):** Verified click swap (`swapped: true`, `aria-pressed: ["false", "true", "false"]`).
- **Card Badge & Mobile Layout (`MotoProductCard.astro`, `FeaturedProductsSection.astro`, `CategoryGridSection.astro`, `HeroShowcaseSection.astro`):** Removed overlapping spec-plate badge, stacked section headers cleanly on `< 640px`, added `min-w-0` on hero search `<input>`, added `"Multiple options"` variable product label, and encoded active nav slug (`encodeURIComponent`).
- **Favicon & Unicode SEO (`public/favicon.ico`, `arbah_dev`):** Zero `/favicon.ico` 404s; PDP title renders `"Matte Stoneware Pour-Over Carafe — Kanso Goods"` (exact U+2014 em-dash).

### Image Optimization Pipeline Status (Verified Against Codebase)
Already implemented in `services/api/internal/modules/media` (pure-Go `github.com/deepteams/webp`): original preservation, 5 responsive WebP tiers (`160/400/800/1200/1600`), CatmullRom resizing, EXIF orientation, lossless alpha, metadata stripping, `public.media_variants` with `FORCE RLS`, cleanup on delete, and `ResponsiveImage.astro` `srcset`. Remaining follow-up: relational `product_media` linking (`AUD-061`).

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
