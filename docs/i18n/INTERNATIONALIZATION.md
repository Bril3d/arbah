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
  - Never modify unrelated base columns; invalidate Redis `product_list`, `categories`, and `product_detail` caches on update.
- Admin editor: `apps/admin/src/components/catalog/ProductTranslationsCard.tsx` mounted on `ProductDetailPage`.
- Storefront projection: `localizeCategory()` and `localizeProduct()` run automatically at page boundaries (`store-context.ts`, `index.astro`, `products/index.astro`, `products/[slug].astro`, `categories/[slug].astro`) using deterministic fallback:
  1. Requested language translation (when non-blank).
  2. Store default language translation (when non-blank).
  3. Existing original unlocalized column value.
- `sitemap.xml.ts` emits URLs for every merchant-enabled locale (excluding disabled locales).
- Astro 7 middleware preserves `locals.urlLocale` and `locals.basePathname` across `context.rewrite()` passes (`if (locals.urlLocale === undefined)`).

No existing merchant records are overwritten and no external AI translation API is called.

---

## 6. How to Add a Fourth Language

1. Add the locale code (e.g. `'es'`) to `SUPPORTED_LOCALES` and `LOCALE_META` in:
   - `services/api/internal/modules/stores/locale.go`
   - `apps/admin/src/i18n/config.ts`
   - `apps/storefront/src/i18n/config.ts` (and regex in `parseLocalizedPathname`)
2. Copy `en` dictionaries to `locales/es` in both `apps/admin/src/i18n/` and `apps/storefront/src/i18n/`.
3. Register the dynamic loader branch in `apps/admin/src/i18n/index.tsx` and static entry in `apps/storefront/src/i18n/index.ts`.
4. Run `i18n.test.tsx` (admin) and `i18n.test.ts` (storefront) — key-parity assertions automatically fail if any key is missing or blank.
