# Arbah Internationalization (i18n), Multilingual Themes & RTL Architecture

## 1. Supported Locales

| Code | Native Name | BCP 47 | Direction |
| --- | --- | --- | --- |
| `en` | English | `en-US` | `ltr` |
| `fr` | Français | `fr-FR` | `ltr` |
| `ar` | العربية | `ar-TN` | `rtl` |

Locale affects **display only** (UI labels, formatting, direction, SEO tags). Financial calculations, exact decimal/minor-unit amounts, currency codes, and time zones remain strictly independent of language.

---

## 2. Admin Dashboard Internationalization (`apps/admin`)

### Storage & Persistence
- Stored in browser `localStorage` under key **`arbah_admin_locale`**.
- Never persisted to PostgreSQL and never shared across browsers or devices.
- Defaults to `en` when unset, unavailable (private browsing), or corrupted/unsupported.
- A synchronous inline bootstrap script in `apps/admin/index.html` reads `arbah_admin_locale` **before** React mounts to set `<html lang="..." dir="...">`, preventing flash of wrong direction or language.

### Structure
```text
apps/admin/src/i18n/
  config.ts               # Supported locales, direction map, safe localStorage helpers
  format.ts               # Locale-aware Intl money, number, date/time, relative time
  index.tsx               # I18nProvider, useI18n(), lazy locale loading, interpolation
  i18n.test.tsx           # 100% key parity + persistence + RTL + Intl tests
  locales/
    en/                   # common.ts, commerce.ts, settings.ts, index.ts
    fr/                   # exact key parity
    ar/                   # exact key parity
```
- Only `en` is bundled eagerly as the deterministic fallback; `fr` and `ar` load lazily via dynamic `import()` and are cached in memory per session.
- Language selector (`apps/admin/src/components/shared/LanguageSelector.tsx`) renders readable native names (`English`, `Français`, `العربية`) with active checkmark in `AdminShell`, `StoreSelectorPage`, and `LoginPage`.

### Admin RTL Implementation
- `<html lang="ar" dir="rtl">` and `<div dir={dir}>` applied dynamically without reload or logout.
- Logical Tailwind utilities (`border-e`, `start-*`, `end-*`, `ps-*`, `pe-*`, `ms-*`, `me-*`, `text-start`, `text-end`) across `AdminShell`, `dialog.tsx`, `alert-dialog.tsx`, `select.tsx`, `table.tsx`, and 18 admin pages/components.
- Technical identifiers (emails, slugs, currency codes, IDs, time zones) use `dir="ltr"` isolation.
- Directional icons (`LogOut`, `ArrowRight`) apply `.rtl-flip`; non-directional icons (`Search`, `Check`, `X`, brand marks) stay unmirrored.
- Typography adds **Noto Sans Arabic** (`400;500;600;700`) with adjusted Arabic line-height (`1.6`).

---

## 3. Storefront Multilingual Architecture (`apps/storefront`)

### Merchant Locale Configuration (Zero DB Migration)
Store locale preferences are persisted safely inside the existing tenant-isolated JSONB column **`public.store_settings.settings -> 'public' -> 'locale'`**:

```json
{
  "default_locale": "fr",
  "enabled_locales": ["fr", "en", "ar"],
  "show_language_switcher": true
}
```

- Admin endpoints (`services/api/internal/modules/stores/`):
  - `GET /api/v1/stores/:storeID/settings/locale` (`store:read`)
  - `PATCH /api/v1/stores/:storeID/settings/locale` (`store:manage` + CSRF)
- Validation enforces:
  - `enabled_locales` must be non-empty, deduplicated, and within `["en", "fr", "ar"]`.
  - `default_locale` must be included in `enabled_locales`.
- Updating locale settings invalidates both the in-process theme resolution cache and shared Redis `theme` / `product_list` caches.
- `themes.PublicThemeResolution` exposes `locale` parsed from `legacy_public_settings` and includes the legacy-settings hash inside its ETag.
- When unconfigured, stores safely default to `{ default_locale: "en", enabled_locales: ["en", "fr", "ar"], show_language_switcher: true }`.

### Shared Storefront i18n Layer
```text
apps/storefront/src/i18n/
  config.ts               # Locale resolution, URL prefix parser, hreflang builder, content fallback
  format.ts               # Intl money, price range, timestamp formatting
  index.ts                # createTranslator(locale) + interpolation
  i18n.test.ts            # 100% key parity + config + routing + SEO + Intl tests
  locales/
    en.ts
    fr.ts
    ar.ts
```

### Visitor Locale Resolution Precedence
1. Explicit URL prefix (`/en/...`, `/fr/...`, `/ar/...`) if enabled for the store. If a disabled locale prefix is requested, SSR returns HTTP `404` (`locale_disabled`).
2. Visitor cookie **`arbah_locale`** (separate from admin `localStorage`) if enabled for the store.
3. Store's `default_locale`.

### SEO & Localized Routing
- Handled cleanly inside `apps/storefront/src/middleware.ts` via `context.rewrite()` so zero route files are duplicated and Host-based custom-domain tenant resolution is unaffected.
- `/api/*`, `/preview/*`, `/_astro/*`, `/favicon*`, `/robots.txt`, and `/sitemap.xml` are excluded from locale prefix rewriting.
- Default-locale URLs remain unprefixed (`/`, `/products`, `/cart`, `/checkout`, `/orders/lookup`), preserving full backward compatibility. Non-default enabled locales use `/fr/...`, `/ar/...`, or `/en/...`.
- `MotoLayout` and `PulseLayout` emit `<html lang={ctx.locale} dir={ctx.dir}>`, canonical `<link rel="canonical">`, and `<link rel="alternate" hreflang="...">` (plus `x-default`) for all enabled locales.
- **Noto Sans Arabic** is appended to the font request **only when `ctx.locale === 'ar'`**.

---

## 4. Themes Coverage & RTL

- **Moto (`moto`)** — Implemented: dynamic `lang`/`dir`, `hreflang`, `LanguageSwitcher`, translated header/footer/preview banner, logical RTL CSS across cards and sections.
- **Pulse (`pulse`)** — Implemented: dynamic `lang`/`dir`, `hreflang`, `LanguageSwitcher`, translated header/footer/preview banner, logical RTL CSS including reversed hero gradient (`rtl:bg-gradient-to-l`), RTL mobile navigation drawer, and RTL mobile catalog filter drawer.
- **Atelier (`atelier`) & Maison (`maison`)** — Currently `registered_stub` (`selectable: false`) in `theme-registry.ts` with no `.astro` templates yet. Because all i18n, routing, SEO, `LanguageSwitcher`, and RTL tokens live in the shared layer (`src/i18n/`, `src/middleware.ts`, `src/lib/store-context.ts`, `src/styles/global.css`), future themes inherit full EN/FR/AR + RTL automatically.

---

## 5. Merchant Content Localization (`00024_add_catalog_translations.sql`)

Added optional, forward-only, reversible `translations JSONB NOT NULL DEFAULT '{}'::jsonb` columns (with `CHECK (jsonb_typeof(translations) = 'object')`) to `public.categories` and `public.products`:
- Zero extra JOINs on storefront catalog queries.
- Inherits existing `FORCE ROW LEVEL SECURITY` policies automatically.
- Language-independent fields (`sku`, `price`, `compare_at_price`, `stock`, `weight_grams`, `media`, IDs) are excluded by design.
- Dedicated endpoints (`services/api/internal/modules/catalog/translations_http.go`):
  - `GET/PATCH /api/v1/categories/:id/translations`
  - `GET/PATCH /api/v1/products/:id/translations`
  - Strict JSON decoding (`DecodeStrictJSON` rejects unknown fields and trailing tokens); unsupported locale codes return HTTP `400`.
  - Concurrency-safe partial merge: `UpdateCategoryTranslations` and `UpdateProductTranslations` lock the target row (`SELECT translations ... FOR UPDATE`) inside `WithTenantTx` and merge via `MergeCategoryTranslations` / `MergeProductTranslations`. Omitted locales are preserved; sending an explicit all-blank entry (e.g. `{"en": {}}`) removes only that locale key.
  - Never modify unrelated base columns; `invalidateCatalogCache` bumps all three Redis catalog cache namespaces (`product_list`, `product_detail`, and `categories`) on update.
- Admin editors:
  - `apps/admin/src/components/catalog/ProductTranslationsCard.tsx` mounted on `ProductDetailPage`.
  - `apps/admin/src/components/catalog/CategoryTranslationsDialog.tsx` wired from `CategoriesPage`.
  - Both track `dirtyLocales`, preserve unsaved edits across tab switches, display default-locale badges and missing-translation indicators, respect `canManage`, and send only modified locales on save.
- Storefront projection & islands:
  - `localizeCategory()` and `localizeProduct()` run automatically at page boundaries (`store-context.ts`, `index.astro`, `products/index.astro`, `products/[slug].astro`, `categories/[slug].astro`) using deterministic fallback:
    1. Requested language translation (when non-blank).
    2. Store default language translation (when non-blank).
    3. Existing original unlocalized column value.
  - Interactive React islands (`CartIsland`, `PulseCartIsland`, `OrderLookupIsland`, `CheckoutIsland`, `PulseCheckoutIsland`) and shared flow hooks (`useCartFlow`, `useCheckoutFlow`) consume `locale` and `defaultLocale` from Astro pages, use `createTranslator(locale)` and `formatMoneyLocalized`, isolate LTR inputs (`email`, `phone`, `ISO`, `postal`, `coupon`, `order_number`, `access_token`), and preserve the active locale prefix on navigation.
  - Note: `ProductPurchaseIsland` and `PulseProductPurchaseIsland` remain follow-up work for PDP interactive micro-copy localization.
- `sitemap.xml.ts` emits URLs for every merchant-enabled locale (excluding disabled locales).
- Astro 7 middleware preserves `locals.urlLocale` and `locals.basePathname` across `context.rewrite()` passes (`if (locals.urlLocale === undefined)`).

No existing merchant records are overwritten and no external AI translation API is called.

---

## 6. Merchant-Editable Theme Content Audit & Proposal

Audit of `services/api/internal/modules/themes/{models,defaults,validation}.go` classifies every theme configuration field into four categories:

| Category | Fields | Current Status |
| --- | --- | --- |
| **Platform UI text** | Navigation chrome, buttons, badges, cart/checkout/order forms, empty/error states, pagination, preview banner | Localized via `apps/storefront/src/i18n/locales/{en,fr,ar}.ts` |
| **Merchant-editable copy** | `global_settings.branding.{brand_name, tagline, announcement}`, `header.search_placeholder`, `footer.support_note`, `seo.{title, description}`; section settings: `hero_showcase.{heading, subheading, primary_cta_label, secondary_cta_label, image_alt, highlights[]}`, `category_grid.{heading, subheading}`, `featured_products.{heading, subheading}`, `feature_strip.{heading, items[].title, items[].description}`, `promo_banner.{label, title, description, cta_label}`, `brand_story.{heading, body, image_alt, callouts[].label, callouts[].value}`, `faq_or_notices.{heading, items[].question, items[].answer}` | Single-locale string in `store_theme_configs.{draft,published}_config` JSONB |
| **Structural config** | `id`, `type`, `enabled`, `max_items`, `layout`, `filter`, `category_slug`, `limit`, `columns`, `tone`, `icon`, `show_search`, `show_order_lookup`, `show_store_meta`, `show_search_bar`, `grid_columns`, `show_sku_on_cards`, `show_stock_badge`, `show_category_pills`, `show_specs_table`, `show_weight`, `show_compatibility_notice` | Language-independent (never translate) |
| **Assets, tokens & URLs** | `branding.logo_url`, `tokens.*`, `image_url`, `primary_cta_href`, `secondary_cta_href`, `cta_href` | Language-independent (never translate) |

### Recommended Non-Destructive Localization Model (Deferred Follow-Up)
When merchant-editable theme translation is prioritized, add an optional `translations` map to `ThemeConfigDocument` (keeping existing fields as the fallback/default-locale source so zero existing configs, previews, or published stores break):

```json
{
  "translations": {
    "fr": {
      "global_settings": {
        "branding": { "tagline": "...", "announcement": "..." },
        "header": { "search_placeholder": "..." },
        "footer": { "support_note": "..." },
        "seo": { "title": "...", "description": "..." }
      },
      "sections": {
        "hero-main": {
          "heading": "...",
          "subheading": "...",
          "primary_cta_label": "...",
          "highlights": ["..."]
        }
      }
    }
  }
}
```

Projection rule matches catalog content (`requested locale` → `store default locale` → `base field`). Validation must reuse existing single-line/multi-line length bounds and allowlisted locale keys (`en`, `fr`, `ar`).

---

## 7. How to Add a Fourth Language

1. Add the locale code (e.g. `'es'`) to `SUPPORTED_LOCALES` and `LOCALE_META` in:
   - `services/api/internal/modules/stores/locale.go`
   - `apps/admin/src/i18n/config.ts`
   - `apps/storefront/src/i18n/config.ts` (and regex in `parseLocalizedPathname`)
2. Copy `en` dictionaries to `locales/es` in both `apps/admin/src/i18n/` and `apps/storefront/src/i18n/`.
3. Register the dynamic loader branch in `apps/admin/src/i18n/index.tsx` and static entry in `apps/storefront/src/i18n/index.ts`.
4. Run `i18n.test.tsx` (admin) and `i18n.test.ts` (storefront) — key-parity assertions automatically fail if any key is missing or blank.
