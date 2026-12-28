export const SUPPORTED_LOCALES = ['en', 'fr', 'ar'] as const;
export type SupportedLocale = (typeof SUPPORTED_LOCALES)[number];
export type TextDirection = 'ltr' | 'rtl';

export const DEFAULT_LOCALE: SupportedLocale = 'en';
export const STOREFRONT_LOCALE_COOKIE = 'arbah_locale';

export interface StoreLocaleConfig {
  default_locale: SupportedLocale;
  enabled_locales: SupportedLocale[];
  show_language_switcher: boolean;
}

export const LOCALE_META: Readonly<
  Record<
    SupportedLocale,
    {
      code: SupportedLocale;
      nativeName: string;
      bcp47: string;
      dir: TextDirection;
    }
  >
> = {
  en: { code: 'en', nativeName: 'English', bcp47: 'en-US', dir: 'ltr' },
  fr: { code: 'fr', nativeName: 'Français', bcp47: 'fr-FR', dir: 'ltr' },
  ar: { code: 'ar', nativeName: 'العربية', bcp47: 'ar-TN', dir: 'rtl' },
};

export function isSupportedLocale(value: unknown): value is SupportedLocale {
  return typeof value === 'string' && (SUPPORTED_LOCALES as readonly string[]).includes(value);
}

export function normalizeLocale(value: unknown): SupportedLocale | null {
  if (typeof value !== 'string') return null;
  const trimmed = value.trim().toLowerCase();
  return isSupportedLocale(trimmed) ? trimmed : null;
}

export function getLocaleDirection(locale: SupportedLocale): TextDirection {
  return LOCALE_META[locale].dir;
}

export function getLocaleBcp47(locale: SupportedLocale): string {
  return LOCALE_META[locale].bcp47;
}

export function defaultStoreLocaleConfig(): StoreLocaleConfig {
  return {
    default_locale: DEFAULT_LOCALE,
    enabled_locales: [...SUPPORTED_LOCALES],
    show_language_switcher: true,
  };
}

/**
 * Safely parses and normalizes merchant locale configuration returned from
 * either /public/theme (.locale) or /public/store-resolution (.public_settings.locale).
 */
export function resolveStoreLocaleConfig(raw: unknown): StoreLocaleConfig {
  const fallback = defaultStoreLocaleConfig();
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) {
    return fallback;
  }
  const obj = raw as Record<string, unknown>;
  const enabledRaw = Array.isArray(obj['enabled_locales']) ? obj['enabled_locales'] : null;
  const enabled: SupportedLocale[] = [];
  if (enabledRaw) {
    for (const item of enabledRaw) {
      const loc = normalizeLocale(item);
      if (loc && !enabled.includes(loc)) {
        enabled.push(loc);
      }
    }
  }
  if (enabled.length === 0) {
    return fallback;
  }
  const defCandidate = normalizeLocale(obj['default_locale']);
  const default_locale =
    defCandidate && enabled.includes(defCandidate) ? defCandidate : enabled[0]!;
  const show_language_switcher =
    typeof obj['show_language_switcher'] === 'boolean' ? obj['show_language_switcher'] : true;

  return { default_locale, enabled_locales: enabled, show_language_switcher };
}

/**
 * Resolves the visitor's active locale strictly respecting merchant-enabled locales.
 * Precedence:
 * 1. Explicit URL prefix (/en, /fr, /ar) if enabled
 * 2. Visitor cookie (arbah_locale) if enabled
 * 3. Store default_locale
 */
export function resolveActiveLocale(input: {
  urlLocale?: SupportedLocale | null;
  cookieLocale?: string | null;
  config: StoreLocaleConfig;
}): SupportedLocale {
  const { urlLocale, cookieLocale, config } = input;
  if (urlLocale && config.enabled_locales.includes(urlLocale)) {
    return urlLocale;
  }
  const normCookie = normalizeLocale(cookieLocale);
  if (normCookie && config.enabled_locales.includes(normCookie)) {
    return normCookie;
  }
  return config.default_locale;
}

const EXCLUDED_PREFIXES = ['/api/', '/preview/', '/_astro/', '/favicon', '/robots.txt', '/sitemap.xml'];

export function parseLocalizedPathname(pathname: string): {
  locale: SupportedLocale | null;
  basePathname: string;
} {
  const clean = pathname.startsWith('/') ? pathname : `/${pathname}`;
  if (EXCLUDED_PREFIXES.some((p) => clean === p || clean.startsWith(p))) {
    return { locale: null, basePathname: clean };
  }
  const match = clean.match(/^\/(en|fr|ar)(?:\/(.*))?$/i);
  if (!match) {
    return { locale: null, basePathname: clean };
  }
  const loc = normalizeLocale(match[1]);
  const rest = match[2] ? `/${match[2]}` : '/';
  return { locale: loc, basePathname: rest };
}

export function buildLocalizedPathname(
  basePathname: string,
  locale: SupportedLocale,
  defaultLocale: SupportedLocale,
  alwaysPrefix = false,
): string {
  const clean = basePathname.startsWith('/') ? basePathname : `/${basePathname}`;
  if (!alwaysPrefix && locale === defaultLocale) {
    return clean;
  }
  if (clean === '/') {
    return `/${locale}`;
  }
  return `/${locale}${clean}`;
}

export function buildHreflangLinks(input: {
  domain: string;
  basePathname: string;
  config: StoreLocaleConfig;
  protocol?: string;
}): Array<{ hreflang: string; href: string }> {
  const proto =
    input.domain.endsWith('.localhost') ||
    input.domain.endsWith('.local') ||
    input.domain.endsWith('.test')
      ? 'http:'
      : (input.protocol ?? 'https:');

  const links: Array<{ hreflang: string; href: string }> = input.config.enabled_locales.map((loc) => ({
    hreflang: loc,
    href: `${proto}//${input.domain}${buildLocalizedPathname(input.basePathname, loc, input.config.default_locale)}`,
  }));

  links.push({
    hreflang: 'x-default',
    href: `${proto}//${input.domain}${buildLocalizedPathname(input.basePathname, input.config.default_locale, input.config.default_locale)}`,
  });

  return links;
}

/**
 * Resolves merchant-managed localized content using deterministic fallback:
 * 1. Requested locale
 * 2. Store default locale
 * 3. Existing original unlocalized field
 */
export function resolveLocalizedContent(
  original: string | null | undefined,
  translations: Record<string, string | null | undefined> | null | undefined,
  locale: SupportedLocale,
  defaultLocale: SupportedLocale,
): string {
  const pick = (loc: SupportedLocale): string | null => {
    const val = translations?.[loc];
    return typeof val === 'string' && val.trim().length > 0 ? val : null;
  };
  return pick(locale) ?? pick(defaultLocale) ?? (original ?? '');
}

/**
 * Projects localized merchant copy onto a PublicCategory using
 * requested -> store default -> original fallback. Never alters slug or IDs.
 */
export function localizeCategory<
  T extends {
    name: string;
    description: string;
    translations?: Record<string, { name?: string; description?: string }>;
  },
>(cat: T, locale: SupportedLocale, defaultLocale: SupportedLocale): T {
  const tr = cat.translations;
  if (!tr) return cat;
  const pick = (loc: SupportedLocale, field: 'name' | 'description'): string | null => {
    const val = tr[loc]?.[field];
    return typeof val === 'string' && val.trim().length > 0 ? val : null;
  };
  return {
    ...cat,
    name: pick(locale, 'name') ?? pick(defaultLocale, 'name') ?? cat.name,
    description: pick(locale, 'description') ?? pick(defaultLocale, 'description') ?? cat.description,
  };
}

/**
 * Projects localized merchant copy onto a PublicProduct using
 * requested -> store default -> original fallback. Never alters SKU, price, stock, or media.
 */
export function localizeProduct<
  T extends {
    name: string;
    description: string;
    short_description: string;
    seo_title: string;
    seo_description: string;
    translations?: Record<
      string,
      {
        name?: string;
        description?: string;
        short_description?: string;
        seo_title?: string;
        seo_description?: string;
      }
    >;
  },
>(prod: T, locale: SupportedLocale, defaultLocale: SupportedLocale): T {
  const tr = prod.translations;
  if (!tr) return prod;
  const pick = (
    loc: SupportedLocale,
    field: 'name' | 'description' | 'short_description' | 'seo_title' | 'seo_description',
  ): string | null => {
    const val = tr[loc]?.[field];
    return typeof val === 'string' && val.trim().length > 0 ? val : null;
  };
  return {
    ...prod,
    name: pick(locale, 'name') ?? pick(defaultLocale, 'name') ?? prod.name,
    description: pick(locale, 'description') ?? pick(defaultLocale, 'description') ?? prod.description,
    short_description:
      pick(locale, 'short_description') ?? pick(defaultLocale, 'short_description') ?? prod.short_description,
    seo_title: pick(locale, 'seo_title') ?? pick(defaultLocale, 'seo_title') ?? prod.seo_title,
    seo_description:
      pick(locale, 'seo_description') ?? pick(defaultLocale, 'seo_description') ?? prod.seo_description,
  };
}

export function buildLocaleCookieHeader(locale: SupportedLocale, isHttps: boolean): string {
  const parts = [
    `${STOREFRONT_LOCALE_COOKIE}=${locale}`,
    'Path=/',
    'Max-Age=31536000',
    'SameSite=Lax',
  ];
  if (isHttps) parts.push('Secure');
  return parts.join('; ');
}
