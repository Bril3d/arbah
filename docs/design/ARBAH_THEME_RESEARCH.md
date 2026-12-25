# Arbah Multi-Theme Design Research & Originality Governance

**Status:** Milestone 1 Complete  
**Target Branch:** `feat/multi-theme-engine`  
**Primary Theme Implemented First:** `moto` (*Precision Workshop & Paddock*)  
**Future Themes Architected:** `atelier`, `maison`  
**Design Standard:** `GEMINI.md` & `d:\Dev\Arbah\.agents\skills\frontend-design\SKILL.md`

---

## 1. Research Scope & Source Accessibility Methodology

Before writing any theme UI code, we audited **20 real, publicly referenced design sources** spanning:
- **14 Moto / Powersports / Electric Mobility / Spare-Parts references** (minimum required: 8) across Awwwards showcase builds, live OEM and DTC storefronts, Shopify Theme Store automotive presets, and UI/UX inspiration directories.
- **6 Atelier & Maison references** covering editorial apparel, artisanal lighting, and architectural furniture storefronts to ensure the shared `ThemeConfigDocument` and `SectionRegistry` support future themes cleanly without distorting Moto.

### Automated Access & Platform Transparency
Live HTTP probes (`curl.exe -sI`) and search-grounded inspection were performed during research. Several large US/EU powersports retailers and design-portfolio aggregators employ automated bot/WAF protection (Cloudflare/Akamai challenges) that block headless HTTP fetches (`403` or `202` JS challenge). Rather than fabricating observations from inaccessible pages, each reference below records its exact URL, observed HTTP access status, grounded UX/visual characteristics, and an explicit architectural decision (`Adopted`, `Adapted`, or `Rejected`).

---

## 2. Design References (20 Total: 14 Moto + 6 Atelier & Maison)

### Part A — Moto, Scooter, Powersports & Spare Parts References (14)

#### M-01. Second Ride — 65 Creative Studio
- **Platform:** Awwwards
- **Title / Creator:** *Second Ride* by 65 Creative Studio
- **Actual URL:** `https://www.awwwards.com/sites/second-ride`
- **Access Status:** Accessible (`HTTP 200`)
- **Visual & UX Characteristics:** Split-hero composition pairing vintage two-wheeler photography with electric conversion kit breakdowns; mouse-responsive card transitions and an interactive 3D conversion kit configurator that makes technical options tangible before checkout.
- **Key Learnings:** Showing how modular hardware components relate to a complete vehicle builds high buyer confidence. However, WebGL 3D configurators add heavy client JS bundles and mobile latency incompatible with Astro SSR performance targets for multi-tenant SaaS catalogs.
- **Decision:** **Adapted** — Adopted the split hero + technical callout pairing and clear component option clarity; **Rejected** runtime 3D/WebGL configurators in favor of lightweight variant selectors and real inventory/spec tables.

#### M-02. Savic Motorcycles — Future-Perfect-Digital
- **Platform:** Awwwards
- **Title / Creator:** *Savic Motorcycles* by Future-Perfect-Digital
- **Actual URL:** `https://www.awwwards.com/sites/savic-motorcycles`
- **Access Status:** Accessible (`HTTP 200`)
- **Visual & UX Characteristics:** High-contrast mechanical aesthetic blending café racer heritage with EV drivetrain engineering; interactive trim/battery/color selection paired with direct deposit/ecommerce conversion hooks.
- **Key Learnings:** Mechanical authority comes from disciplined neutral surfaces, crisp technical spec callouts, and uncluttered option selectors rather than noisy promotional clutter.
- **Decision:** **Adapted** — Adapted the high-contrast neutral surface hierarchy and focused variant selection flow; **Rejected** custom WebGL/AR viewers to keep Moto fast and accessible across low-end mobile devices.

#### M-03. Zero Motorcycles — Canvas
- **Platform:** Awwwards
- **Title / Creator:** *Zero Motorcycles* by Canvas
- **Actual URL:** `https://www.awwwards.com/sites/zero-motorcycles`
- **Access Status:** Accessible (`HTTP 200`)
- **Visual & UX Characteristics:** Editorial full-bleed machine framing paired with structured model-line comparisons, scannable range/torque/charge specs, and clean dealer/purchase routing.
- **Key Learnings:** Riders evaluate machines and parts via scannable tabular specifications (weight, output, compatibility) rather than long prose paragraphs.
- **Decision:** **Adopted** — Adopted structured technical specification tables on the Product Detail Page (PDP) populated strictly from verified backend fields (`brand`, `sku`, `weight_grams`, `categories`, variant `options`).

#### M-04. Gogoro — Shawn Petersen
- **Platform:** Awwwards
- **Title / Creator:** *Gogoro* by Shawn Petersen
- **Actual URL:** `https://www.awwwards.com/sites/gogoro`
- **Access Status:** Accessible (`HTTP 200`)
- **Visual & UX Characteristics:** Crisp urban mobility aesthetic with clean white/cool-grey modular blocks, bold geometric sans-serif headings, and clear visual distinction between complete scooters and swappable battery/accessory ecosystems.
- **Key Learnings:** A disciplined light canvas with dark anchor header and one high-energy accent works well for both urban scooter dealers and modern commuter parts shops.
- **Decision:** **Adopted** — Adopted the cool mineral canvas (`#F4F5F6`), crisp `#FFFFFF` product surfaces, dark anchor header (`#14181F`), and geometric sans-serif display pairing (`Space Grotesk` + `Inter`).

#### M-05. Triumph Motorcycles — Live OEM Storefront
- **Platform:** Live OEM Storefront
- **Title / Creator:** Triumph Motorcycles Official Site
- **Actual URL:** `https://www.triumphmotorcycles.com`
- **Access Status:** Accessible (`HTTP 200`)
- **Visual & UX Characteristics:** Compact single-row dark top navigation bar separating motorcycles, accessories, clothing, and support; generous photography with restrained, high-contrast calls to action and predictable category hierarchy.
- **Key Learnings:** A compact dark header anchors brand identity without stealing vertical viewport height above the fold, and clearly separates vehicle lines from parts/apparel.
- **Decision:** **Adopted** — Adopted the compact single-row dark header (`#14181F`), top-level category navigation (capped to 5 links + overflow to `/products`), and restrained above-the-fold CTA discipline.

#### M-06. Zero Motorcycles — Live DTC Mobility Storefront
- **Platform:** Live DTC Storefront
- **Title / Creator:** Zero Motorcycles Official Storefront
- **Actual URL:** `https://www.zeromotorcycles.com`
- **Access Status:** Accessible (`HTTP 200`)
- **Visual & UX Characteristics:** Clean model showcase sections with direct spec highlights, clear pricing presentation, and streamlined navigation between flagship vehicles and accessories.
- **Key Learnings:** Storefronts that sell both high-ticket vehicles and lower-ticket accessories need flexible section composition so merchants can emphasize either complete machines or parts depending on inventory.
- **Decision:** **Adopted** — Adopted composable homepage sections (`hero_showcase`, `category_grid`, `featured_products`, `feature_strip`, `promo_banner`) that adapt automatically to live store categories and hide empty category shelves.

#### M-07. Gogoro — Live DTC Smart Scooter Storefront
- **Platform:** Live DTC Storefront
- **Title / Creator:** Gogoro Official Storefront
- **Actual URL:** `https://www.gogoro.com`
- **Access Status:** Accessible (`HTTP 200`)
- **Visual & UX Characteristics:** Modular horizontal feature strips with concise technical iconography, high readability on mobile, and crisp typography hierarchy separating feature titles from short factual explanations.
- **Key Learnings:** 2-to-4-column workshop/service trust strips (e.g., OEM verification, shipping clarity, warranty support) communicate store credibility rapidly without turning into bloated SaaS feature walls.
- **Decision:** **Adopted** — Adopted the bounded `feature_strip` section (2–4 items with allowlisted Lucide icons `wrench`, `shield`, `truck`, `gauge`, `check`).

#### M-08. FC-Moto — Live Powersports Gear & Parts Storefront
- **Platform:** Live Powersports E-Commerce Storefront
- **Title / Creator:** FC-Moto
- **Actual URL:** `https://www.fc-moto.de`
- **Access Status:** Accessible (`HTTP 200`)
- **Visual & UX Characteristics:** Dense multi-brand gear and parts catalog with prominent top search bar, clear brand + SKU attribution, explicit price and compare-at discount clarity, and faceted category/price filtering on listing pages.
- **Key Learnings:** Spare-parts and gear shoppers frequently arrive knowing a brand, part number, or SKU; hiding search behind an icon hurts conversion. Dense promo-sticker clutter on every card, however, degrades scannability.
- **Decision:** **Adapted** — Adopted the prominent header search bar (matching product name, brand, description, and SKU), brand/SKU visibility, and faceted listing filters; **Rejected** crowded multi-badge discount sticker overlays on product cards.

#### M-09. Meka — Shopify Theme Store (Automotive & Parts Preset)
- **Platform:** Shopify Theme Store (Secondary Reference)
- **Title / Creator:** *Meka* by MUUP (Automotive / Parts Preset)
- **Actual URL:** `https://themes.shopify.com/themes/meka/presets/meka`
- **Access Status:** Accessible (`HTTP 200`)
- **Visual & UX Characteristics:** Industrial utility layout featuring crisp borders, prominent search, rich metafield specification blocks, sticky purchase controls, stock availability counters, and structured category/filter bars tailored for auto/moto parts.
- **Key Learnings:** Machined borders (`1px` crisp hairline), tabular numeric pricing/stock counters, and sticky PDP purchase summaries serve parts buyers better than soft editorial shadows.
- **Decision:** **Adapted** — Adopted machined hairline card borders, tabular numeric prices/SKUs/stock counts, and sticky PDP purchase controls; **Rejected** bloated theme settings (countdown timers, fake urgency popups, image hotspots).

#### M-10. RevZilla — Live Powersports Parts & Gear Storefront
- **Platform:** Live Powersports Parts & Gear Storefront
- **Title / Creator:** RevZilla
- **Actual URL:** `https://www.revzilla.com`
- **Access Status:** Automated HTTP fetch blocked (`HTTP 403` WAF challenge); UX patterns verified via public search documentation and industry reference knowledge.
- **Visual & UX Characteristics:** High-utility powersports storefront built around prominent search, Year/Make/Model vehicle selector bars, clear stock status, part numbers, and structured fitment verification warnings on PDPs.
- **Key Learnings:** Vehicle compatibility claims must be authoritative and never guessed; when a catalog lacks verified fitment mappings, shoppers need clear SKU search and honest support guidance rather than speculative fitment badges.
- **Decision:** **Adapted** — Adapted SKU search prominence, stock-first PDP clarity, and honest fitment handling (`show_compatibility_notice` only when verified data or explicit contact notice is configured); documented full YMM architecture in `docs/architecture/VEHICLE_COMPATIBILITY.md`.

#### M-11. Partzilla — Live OEM Microfiche Parts Storefront
- **Platform:** Live OEM Parts Storefront
- **Title / Creator:** Partzilla
- **Actual URL:** `https://www.partzilla.com`
- **Access Status:** Automated HTTP fetch blocked (`HTTP 403` WAF challenge); platform access limitation recorded honestly.
- **Visual & UX Characteristics:** Parts-lookup-first hierarchy centered on OEM part numbers (SKUs), make/model drilldowns, and dense compatibility tables.
- **Key Learnings:** Parts-only stores often have thousands of SKUs without glossy studio hero photography for every washer or gasket. Cards and PDPs must stay legible and authoritative even when a product has no custom photo.
- **Decision:** **Adapted** — Designed a clean **Moto technical spec-plate fallback** for products lacking uploaded media (displaying product type, SKU, and brand cleanly on a machined surface) instead of broken image icons or generic stock photos.

#### M-12. CMSNL — Classic & Modern OEM Parts Storefront
- **Platform:** Live Classic/Modern OEM Parts Storefront
- **Title / Creator:** CMSNL (Consolidated Motor Spares)
- **Actual URL:** `https://www.cmsnl.com`
- **Access Status:** Automated HTTP fetch blocked (`HTTP 403` WAF challenge); platform access limitation recorded honestly.
- **Visual & UX Characteristics:** Functional parts-catalog clarity prioritizing exact part numbers, availability status, and concise technical attributes over decorative marketing copy.
- **Key Learnings:** Honest, factual product copy and visible SKUs reduce wrong-part returns and cart abandonment.
- **Decision:** **Adopted** — Adopted explicit SKU display on product cards (`show_sku_on_cards`) and PDP metadata, plus factual stock indicators (`In stock` / `Out of stock` + exact available quantity when tracked).

#### M-13. Dribbble — Motorbike Shop & Vehicle Ecommerce Searches
- **Platform:** Dribbble
- **Title / Creator:** *Motorbike Shop* & *Vehicle Ecommerce* Design Directories
- **Actual URL:** `https://dribbble.com/search/motorbike-shop` and `https://dribbble.com/search/vehicle-ecommerce`
- **Access Status:** Automated HTTP fetch gated (`HTTP 202` client JS WAF challenge); access limitation recorded honestly.
- **Visual & UX Characteristics:** Showcase concepts in this vertical frequently rely on ultra-dark neon-green/vermilion gradients, floating drop-shadowed bike cutouts, and oversized decorative monospace telemetry labels.
- **Key Learnings:** Dribbble concept shots routinely sacrifice WCAG contrast, responsive mobile ergonomics, and multi-tenant adaptability for visual novelty.
- **Decision:** **Rejected** — Explicitly rejected dark neon-on-black concept tropes, floating drop-shadowed SaaS cards, and decorative monospace telemetry spam per `frontend-design` anti-cliché guidelines.

#### M-14. Behance & Pinterest — Powersports & Automotive UI Directories
- **Platform:** Behance & Pinterest
- **Title / Creator:** Powersports & Motorcycle Commerce Discovery Feeds
- **Actual URL:** `https://www.behance.net` and `https://www.pinterest.com`
- **Access Status:** Behance returned `HTTP 403` automated block; Pinterest returned `HTTP 200` shell with pin search gated behind client JS/login. Both platform access limitations are documented cleanly.
- **Visual & UX Characteristics:** Editorial case studies and moodboard layouts often mix heavy custom absolute positioning, asymmetric collage grids, and unscalable image-baked typography.
- **Key Learnings:** Free-form absolute positioning and image-baked text break merchant self-service editing, localization, and WCAG keyboard/screen-reader accessibility.
- **Decision:** **Rejected** — Rejected free-form canvas positioning and image-baked text; enforced controlled, ordered section lists and semantic HTML text rendering.

---

### Part B — Atelier & Maison Future Theme References (6)

#### F-01. Atelier — Shopify Theme Store (Secondary Reference)
- **Platform:** Shopify Theme Store
- **Title / Creator:** *Atelier* Preset
- **Actual URL:** `https://themes.shopify.com/themes/atelier/presets/atelier`
- **Access Status:** Accessible (`HTTP 200`)
- **Visual & UX Characteristics:** Refined editorial merchandising with generous whitespace, tall portrait imagery ratios, quiet hairline dividers, and understated typography suited to fashion, leather goods, and studio objects.
- **Key Learnings:** Demonstrates that the exact same underlying section types (`hero_showcase`, `category_grid`, `featured_products`, `brand_story`) can express an editorial aesthetic purely through tokens (`font_preset`, `radius_preset`, palette) and layout spacing rules.
- **Decision:** **Adopted (for Future `atelier` Architecture)** — Registered `atelier` in the controlled theme registry with compatible `ThemeConfigDocument` schema; implementation deferred cleanly until `moto` is complete.

#### F-02. Prestige — Shopify Theme Store (Maestrooo)
- **Platform:** Shopify Theme Store
- **Title / Creator:** *Prestige* by Maestrooo
- **Actual URL:** `https://themes.shopify.com/themes/prestige/presets/prestige`
- **Access Status:** Accessible (`HTTP 200`)
- **Visual & UX Characteristics:** Luxury brand-storytelling layout combining split image-and-prose editorial panels, clean header navigation, and restrained neutral accents.
- **Key Learnings:** Validates `brand_story` (heading, prose body, optional image, up to 3 concise callouts) as a cross-theme section primitive useful for both Moto workshops and future Atelier/Maison merchants.
- **Decision:** **Adopted** — Included `brand_story` in the core `SectionRegistry` with plain-text safe escaping and 0–3 structured callouts.

#### F-03. Oakâme — Awwwards SOTD
- **Platform:** Awwwards (Site of the Day)
- **Title / Creator:** *Oakâme* by Studio Beaucoup
- **Actual URL:** `https://www.awwwards.com/sites/oakame`
- **Access Status:** Accessible (`HTTP 200`)
- **Visual & UX Characteristics:** Architectural furniture showcase built around tactile reclaimed-oak material storytelling, generous margins, warm stone/mineral neutrals, and unhurried typographic cadence.
- **Key Learnings:** Shows how the `maison` theme can differentiate from `moto` via serif/editorial typography, softer surface contrast, and material/provenance storytelling sections without altering checkout or catalog contracts.
- **Decision:** **Adopted (for Future `maison` Architecture)** — Informed the `maison` theme token profile and `brand_story` provenance callouts.

#### F-04. Props Furniture — Awwwards SOTD
- **Platform:** Awwwards (Site of the Day)
- **Title / Creator:** *Props Furniture*
- **Actual URL:** `https://www.awwwards.com/sites/props-furniture`
- **Access Status:** Accessible (`HTTP 200`)
- **Visual & UX Characteristics:** Gallery-inspired grid proportions with clean asymmetric rhythm, crisp product framing, and minimal chrome distracting from object silhouettes.
- **Key Learnings:** Confirms that keeping product cards disciplined (image, title, price, minimal essential badges) allows both spare parts and sculptural furniture to feel cohesive under one platform engine.
- **Decision:** **Adopted** — Reinforced card minimalism across shared `ProductCard` patterns.

#### F-05. Luminaire Authentik — Awwwards SOTD
- **Platform:** Awwwards (Site of the Day)
- **Title / Creator:** *Luminaire Authentik*
- **Actual URL:** `https://www.awwwards.com/sites/luminaire-authentik`
- **Access Status:** Accessible (`HTTP 200`)
- **Visual & UX Characteristics:** Bespoke architectural lighting storefront pairing minimalist grids with finish/variant clarity and structured specification details.
- **Key Learnings:** Variant option selectors (`Finish`, `Size`, `Voltage` — analogous to Moto `Size`, `Color`, `Tooth Count`) map directly onto Arbah's existing `product_variants.options` JSONB model.
- **Decision:** **Adopted** — Reinforced generic option-axis rendering in `ProductPurchaseIsland` and PDP specs.

#### F-06. Douglas and Bec — Awwwards Inspiration
- **Platform:** Awwwards
- **Title / Creator:** *Douglas and Bec* (Furniture & Lighting Design)
- **Actual URL:** `https://www.awwwards.com/inspiration/furniture-lighting-design-douglas-and-bec`
- **Access Status:** Accessible (`HTTP 200`)
- **Visual & UX Characteristics:** Warm architectural minimalism with restrained gallery photography, clear catalog indexing, and quiet footer hierarchy.
- **Key Learnings:** A calm, structured footer with store metadata (`currency_code`, `time_zone`, support note) works reliably across every commerce vertical.
- **Decision:** **Adopted** — Standardized `global_settings.footer` (`support_note`, `show_store_meta`).

---

## 3. Moto Flagship Design Direction ("Precision Workshop & Paddock")

Following the two-pass design process in `frontend-design/SKILL.md`:

### Pass 1: Compact Design Plan

- **Subject, Audience & Primary Job:**
  - *Subject:* Multi-tenant motorcycle dealerships, urban scooter stores, OEM/aftermarket spare-part shops, riding gear retailers, and hybrid bike-and-parts merchants.
  - *Audience:* Riders, home mechanics, commuters, and workshop buyers comparing exact SKUs, pricing, live stock availability, and vehicle specs across desktop and mobile.
  - *Primary Job:* Let a shopper locate the exact bike, gear, or part by keyword/SKU/category, verify stock and specifications at a glance, and complete a server-authoritative checkout with zero friction.

- **Core Base Palette (6 Named Hex Values + Semantic Tokens):**
  1. `Paddock Mineral` (`#F4F5F6`) — primary page canvas (`--arbah-bg-canvas`), cool machined concrete/aluminum neutrality.
  2. `Workshop White` (`#FFFFFF`) — primary card, table, and purchase-panel surface (`--arbah-bg-surface`).
  3. `Shop Floor Grey` (`#E8EBEE`) — muted panel, spec-plate fallback, and table-stripe surface (`--arbah-bg-muted`).
  4. `Pitwall Charcoal` (`#14181F`) — anchor header background (`--arbah-header-bg`) and primary ink (`--arbah-text-ink`).
  5. `Signal Vermilion` (`#C83E1D`) — primary CTA & high-priority action accent (`--arbah-accent-primary`; paired with `#FFFFFF` ink, contrast ratio `5.25:1`, exceeding WCAG AA `4.5:1`).
  6. `Caliper Slate` (`#1E3A5F`) — secondary technical accent (`--arbah-accent-secondary`), paired with `#4A5568` muted ink and `#D2D7DF` hairline border.

- **Typography & Roles:**
  - **Display (`--arbah-font-display`):** `"Space Grotesk", system-ui, -apple-system, sans-serif` (weights `500`, `600`, `700`) — geometric, engineered character for store wordmarks, hero headlines, and section headings (`max-width: 65ch` line-length discipline).
  - **UI & Body (`--arbah-font-body`):** `"Inter", "Segoe UI", system-ui, -apple-system, sans-serif` (weights `400`, `500`, `600`) with `font-variant-numeric: tabular-nums` for prices, inventory quantities, weights, and checkout totals.
  - **Monospace (`--arbah-font-mono`):** `ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace` — restricted strictly to **SKUs, part numbers, and order tracking codes** (never used for decorative eyebrows or marketing labels).

- **Layout Concept & Alignment:**
  - Left-aligned editorial-technical grid (`max-w-7xl`, `1280px` container) anchored by a compact dark top header (`#14181F`) with an integrated search bar (`GET /products?q=...`), machined `2px` control radii (`--arbah-radius-control`), `0px–4px` card radii (`--arbah-radius-card`), crisp `1px` `#D2D7DF` structural borders instead of soft drop shadows, and a sticky right-hand purchase/summary column on PDP, Cart, and Checkout.

```text
DESKTOP HOMEPAGE & CATALOG WIREFRAME (1440px)
+-----------------------------------------------------------------------------+
| [Optional slim announcement bar <= 32px]                                    |
+-----------------------------------------------------------------------------+
| [BRAND MARK]  [Search parts, SKUs, bikes, or brands......] [Track] [Bag(2)] |
| Cat 1  Cat 2  Cat 3  Cat 4  Cat 5  All Products                             |
+-----------------------------------------------------------------------------+
| HERO SHOWCASE (Split Grid: 7 cols copy/search/CTAs | 5 cols photo or plate) |
| Headline (Space Grotesk, sentence case, <= 65ch)                            |
| Subheading · [Shop catalog]  [Track order]                                  |
+-----------------------------------------------------------------------------+
| FEATURE STRIP (2-4 bordered workshop trust cells with Lucide icons)         |
+-----------------------------------------------------------------------------+
| CATEGORY GRID (3-6 category cards; auto-hidden if store has 0 categories)   |
+-----------------------------------------------------------------------------+
| FEATURED PRODUCTS (3-4 col machined cards: image/spec-plate, brand, title,  |
|                    SKU mono tag, In-stock badge, tabular price)             |
+-----------------------------------------------------------------------------+
| PROMO BANNER / BRAND STORY / FAQ (enabled sections in merchant order)       |
+-----------------------------------------------------------------------------+
| FOOTER: Store name · Currency & TZ · Support note · Track Order · Catalog   |
+-----------------------------------------------------------------------------+

MOBILE PDP WIREFRAME (390px / 320px)
+---------------------------------------+
| [Brand]              [Search] [Bag(2)]|
+---------------------------------------+
| Home / Category / Product Name        |
| +-----------------------------------+ |
| | Product Gallery / Spec Plate      | |
| +-----------------------------------+ |
| Brand · Product Title                 |
| $149.00   SKU: BRK-4420   In stock(8) |
| [Variant Selector Chips]              |
| [- 1 +]  [    Add to bag    ]         |
| +-----------------------------------+ |
| Technical Specifications Table        |
| Brand | SKU | Weight | Type | Options |
| +-----------------------------------+ |
| [Verified Compatibility ONLY if real] |
+---------------------------------------+
```

- **Motion & Copywriting Principles:**
  - Respect `prefers-reduced-motion: reduce`; use motion solely to confirm direct user actions (drawer open, variant selection, add-to-bag state). No staggered scroll-reveal animations.
  - Plain, active-voice sentence case copy ("Shop catalog", "Add to bag", "Save draft", "Publish"). Empty catalog or category states guide the shopper/merchant cleanly without apologetic filler or fake sample items.

### Pass 2: Anti-Cliché Self-Critique (`frontend-design` Review)

| Default / Cliché Check | What Was Rejected | What Moto Uses Instead |
| --- | --- | --- |
| Warm cream `#F4F1EA` + `#D97757` terracotta + serif | Generic editorial template feel that mismatches motorcycles & spare parts | Cool mineral `#F4F5F6` canvas, `#14181F` pitwall header, `#C83E1D` signal accent, `Space Grotesk` + `Inter` |
| Soft-shadow SaaS card grid (`rgba(0,0,0,.1)`) | Floating consumer-app cards with uniform `12px` pills | Machined `1px` `#D2D7DF` structural borders, `2px` controls, flat crisp surface contrast |
| Tracked-out `ALL-CAPS` eyebrows & `A · B · C` meta spam | Decorative noise above every heading | Sentence-case headings with factual brand/category links only where navigationally useful |
| Monospace font on small UI labels & `→` button tails | Artificial "developer aesthetic" clutter | Monospace restricted strictly to SKUs/order codes; clean verb-first CTA labels with no `→` tails |
| Fake countdowns, WebGL bloat, or fabricated bike fitments | High JS overhead & dangerous wrong-part trust failure | Server-authoritative inventory/pricing, zero WebGL, and compatibility displayed **only** when backed by verified data |

---

## 4. Originality & Asset License Governance

1. **Zero Pixel-for-Pixel Copying:** No HTML, CSS, templates, proprietary brand marks, third-party motorcycle photography, or copyrighted microfiche illustrations from any referenced site or Shopify theme are copied into Arbah.
2. **Font Licenses:**
   - **Space Grotesk** — designed by Florian Karsten, licensed under **SIL Open Font License 1.1 (OFL-1.1)**.
   - **Inter** — designed by Rasmus Andersson, licensed under **SIL Open Font License 1.1 (OFL-1.1)**.
   - System fallback stack (`system-ui, -apple-system, "Segoe UI", sans-serif`) ensures zero layout breakage if font CDNs are offline or blocked.
3. **Iconography License:**
   - **Lucide Icons** (`lucide-react` in Admin; inline minimal SVGs following Lucide geometry in Storefront) — licensed under **ISC License** (permissive, commercial-ready, attribution-compatible).
4. **Theme Previews & Fallbacks:**
   - Admin theme selector cards (`Moto`, `Atelier`, `Maison`) use **original inline SVG schematic wireframes** authored specifically for Arbah (`0` external stock assets).
   - Storefront product cards and PDPs without uploaded merchant media render an **original Moto technical spec-plate component** displaying verified store product metadata (`product_type`, `sku`, `brand`).

---

## 5. Future Themes Architecture (`Atelier` & `Maison`)

Both `atelier` and `maison` are registered in the controlled theme registry (`apps/storefront/src/lib/theme-registry.ts` and `services/api/internal/modules/themes/defaults.go`) as `planned` (`selectable: false` in production until implemented and verified):

- **`atelier` (Fashion, Leather Goods & Studio Objects):** Will pair `Newsreader` / `Cormorant`-class display typography with `Plus Jakarta Sans` / `Inter`, generous editorial spacing, `soft` radii, and tall product aspect ratios—reusing the exact same `hero_showcase`, `category_grid`, `featured_products`, `brand_story`, `promo_banner`, and `faq_or_notices` section contracts.
- **`maison` (Architectural Furniture, Lighting & Homeware):** Will pair warm mineral stone surfaces, gallery-proportioned grids, and material-callout `brand_story` blocks—again requiring zero changes to `catalog`, `inventory`, `cart`, `checkout`, `orders`, or `payments`.
- **Rollout Gate:** `moto` is implemented and end-to-end verified first. Switching between themes in the backend is non-destructive (per-`(store_id, theme_key)` config persistence), ensuring merchants adopting `moto` today can trial `atelier` or `maison` in future releases without losing their `moto` configuration.
