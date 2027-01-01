# Theme Implementation Contract & Category-to-Theme Architecture

This document defines the minimum contract required for any storefront theme in Arbah and explains how new dedicated themes (such as `atelier` and `maison`) are activated without rewriting merchant onboarding, registration, or existing store data.

---

## 1. Architectural Principles

1. **PostgreSQL + Go API own commerce & selection truth.** Themes are strictly presentation layers rendered from sanitized `PublicThemeResolution` payloads and live commerce APIs.
2. **Compile-time allowlists only.** Neither the Go backend nor the Astro storefront performs dynamic imports based on database strings or HTTP headers. Every theme must be explicitly registered in both Go (`services/api/internal/modules/themes/defaults.go`) and Astro (`apps/storefront/src/lib/theme-registry.ts`).
3. **Never provision a planned theme.** `RecommendationRegistry.Resolve()` in `services/api/internal/modules/themes/recommendations.go` only returns a rule's `PreferredTheme` when `Status == ThemeStatusImplemented && Selectable == true`. Otherwise it transparently falls back to the rule's `FallbackTheme` + `FallbackPreset`.
4. **No silent auto-migration of existing merchants.** Activating a new dedicated theme affects *future* registrations and explicit merchant theme switches in Admin. Existing stores keep their persisted `store_themes` row (`theme_key`, `draft_config`, `published_config`) untouched.
5. **Multilingual by default (EN / FR / AR + RTL).** All starter presets emit localized `global_settings` and section-ID-keyed `translations` including nested arrays (`highlights`, `brand_story.callouts`, `feature_strip.items`). Theme markup must use CSS logical properties (`ps-*`, `pe-*`, `ms-*`, `me-*`, `start-*`, `end-*`, `text-start`) and `rtl-flip` on directional arrows.

---

## 2. Shared Commerce vs Theme-Specific Presentation Boundaries

| Layer | Shared Across All Themes | Theme-Specific (Dedicated per Theme) |
|---|---|---|
| **Backend & API** | Auth, sessions, RLS, tenants, stores, domains, catalog, variants, media, inventory, cart, checkout, orders, COD/payments, shipping, taxes, discounts, `ThemeConfigDocument`, `RecommendationRegistry`, draft preview tokens, Redis invalidation | Theme metadata entry in `DefaultRegistry()`, optional font/radius presets, optional starter preset copy & curated local assets |
| **Storefront Data & Logic** | `store-context.ts`, `api-client`, `theme.ts` sanitizers & translation merger, `section-registry.ts`, `i18n/` platform dictionaries, cart/checkout API calls, `ResponsiveImage.astro`, SEO/robots/sitemap gates | Header, footer, navigation rhythm, homepage section components, catalog layout, product detail layout, cart drawer/page UI, checkout visual shell, typography pairing, motion, empty-state framing |
| **Security & Isolation** | `sanitizeSingleLineText`, `sanitizeSafeAssetUrl`, `/images/starter/[a-z0-9-]+.webp` allowlist, strict CSP, `00029` publish gate (`published_config IS NOT NULL`) | Never embed merchant-entered HTML/JS, never hardcode another theme's lookbook/demo imagery when rendering starter presets or real merchant stores |

---

## 3. Minimum Theme Implementation Contract

A theme is considered **ready to flip to `implemented` + `selectable: true`** only when all of the following are satisfied:

### 3.1 Go Backend (`services/api/internal/modules/themes/`)
1. **Theme metadata in `defaults.go`:**
   - `Key` matching `ThemeKey` (`moto`, `pulse`, `atelier`, `maison`, etc.)
   - Valid semver `Version` (e.g., `"1.0.0"`)
   - `Status: ThemeStatusImplemented` and `Selectable: true`
   - Explicit `FontPresets`, `RadiusPresets`, and `AllowedSections` for `home`, `catalog`, and `product`
2. **Valid default/starter config:**
   - Passes `ValidateThemeConfig(reg, themeKey, doc)` strictly
   - Ships `fr` and `ar` entries in `doc.Translations` (including `highlights`, `callouts`, `items`)
   - Uses only allowlisted asset URLs (e.g., `/images/starter/<name>.webp` or merchant-uploaded R2/MinIO media)
   - Contains zero fake social proof, fake countdowns, or cross-vertical copy leakage
3. **Database compatibility:**
   - Verify the `store_themes` table `CHECK` constraint on `theme_key` includes the new key (already includes `moto`, `pulse`, `atelier`, `maison`).

### 3.2 Astro Storefront (`apps/storefront/src/`)
1. **Registry entry in `lib/theme-registry.ts`:**
   - Set `status: 'implemented'` and `selectable: true`
   - Ensure `fontPresets` and `radiusPresets` match the Go registry and exist in `lib/theme.ts` (`FONT_PRESETS`, `RADIUS_PRESETS`)
2. **Theme dispatcher wiring:**
   - Implement dedicated theme directory `src/themes/<key>/` containing:
     - Layout shell (`<Key>Header.astro`, `<Key>Footer.astro`)
     - Homepage section renderer (`<Key>SectionRenderer.astro`) supporting all allowed section types (`hero_showcase`, `category_grid`, `featured_products`, `feature_strip`, `promo_banner`, `brand_story`, `faq_or_notices`)
     - Catalog, Product detail, Product card, Cart, and Checkout views matching the theme's visual identity (while reusing shared API/cart/checkout logic)
3. **Strict isolation & RTL compliance:**
   - Zero hardcoded fallback photography from unrelated verticals (e.g., no streetwear lookbook photos on beauty/home starters)
   - Zero horizontal overflow across `320px–1440px` in LTR (`en`, `fr`) and RTL (`ar`)
   - Keyboard-accessible controls, visible focus states, and semantic HTML
   - Proper `<bdi dir="ltr">` bidi isolation for SKUs, order references, prices, and phone numbers in RTL

### 3.3 Nested Translation Merging
- `ThemeSectionCopyPatch` supports:
  - Flat strings: `heading`, `subheading`, `label`, `title`, `description`, `primary_cta_label`, `secondary_cta_label`, `cta_label`, `body`, `image_alt`
  - Nested arrays (merged by index while preserving structural fields such as icons and ordering):
    - `highlights: string[]` (`hero_showcase`, max 6)
    - `callouts: { label?: string; value?: string }[]` (`brand_story`, max 3)
    - `items: { title?: string; description?: string }[]` (`feature_strip`, max 4)

---

## 4. Category-to-Theme Mapping (`RecommendationRegistry`)

All 11 registration categories in `apps/marketing/src/i18n/index.ts` map explicitly in `services/api/internal/modules/themes/recommendations.go`:

| Business Category ID | Preferred Theme | Preferred Preset | Current Fallback Theme | Current Fallback Preset |
|---|---|---|---|---|
| `fashion` | `pulse` | `fashion` | `pulse` | `fashion` |
| `electronics` | `pulse` | `electronics` | `pulse` | `electronics` |
| `food_groceries` | `pulse` | `general` | `pulse` | `general` |
| `beauty_cosmetics` | `atelier` *(planned)* | `beauty` | `pulse` | `beauty` |
| `home_living` | `maison` *(planned)* | `home_living` | `pulse` | `home_living` |
| `sports` | `pulse` | `electronics` | `pulse` | `electronics` |
| `accessories` | `atelier` *(planned)* | `fashion` | `pulse` | `fashion` |
| `automotive` | `moto` | `automotive` | `pulse` | `general` |
| `health_wellness` | `atelier` *(planned)* | `beauty` | `pulse` | `beauty` |
| `gifts_handmade` | `atelier` *(planned)* | `home_living` | `pulse` | `home_living` |
| `other` | `pulse` | `general` | `pulse` | `general` |

---

## 5. How to Activate a New Theme (e.g., `atelier`)

1. Implement `apps/storefront/src/themes/atelier/` satisfying Section 3.2 and wire it into the storefront theme switch.
2. Flip `atelier` to `status: 'implemented', selectable: true` in `apps/storefront/src/lib/theme-registry.ts`.
3. Flip `ThemeKeyAtelier` to `Status: ThemeStatusImplemented, Selectable: true` in `services/api/internal/modules/themes/defaults.go`.
4. Ensure `FontPresets` in Go include the preset used by any starter spec resolved to `atelier` (or add a dedicated `atelier` starter preset in `presets.go`).
5. Run `go test ./internal/modules/themes/... ./internal/modules/onboarding/...` — `RecommendationRegistry.Resolve()` automatically provisions `atelier` for `beauty_cosmetics`, `health_wellness`, `accessories`, and `gifts_handmade` without modifying onboarding handlers, registration forms, or existing merchant stores.
