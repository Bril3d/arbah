import type { AstroGlobal } from 'astro';
import {
  buildHreflangLinks,
  buildLocalizedPathname,
  getLocaleDirection,
  localizeCategory,
  parseLocalizedPathname,
  resolveActiveLocale,
  resolveStoreLocaleConfig,
  STOREFRONT_LOCALE_COOKIE,
  type StoreLocaleConfig,
  type SupportedLocale,
  type TextDirection,
} from '@/i18n/config';
import { createTranslator, type Translator } from '@/i18n';
import {
  fetchPublicCart,
  fetchPublicCategories,
  fetchPublicTheme,
  fetchPublicThemePreview,
  resolvePublicStore,
  unwrapThemeResolution,
} from './api-server';
import {
  clearThemePreviewCookie,
  extractCookieValue,
  isRequestHttps,
  THEME_PREVIEW_COOKIE,
} from './preview-cookie';
import { extractValidatedHost } from './tenant';
import { resolveConfiguredTheme, resolveStoreTheme, type StoreTheme } from './theme';
import type { PublicCategory, PublicStoreResolution, ThemeKey } from './types';

export interface StorefrontContext {
  ok: true;
  host: string;
  store: PublicStoreResolution;
  theme: StoreTheme;
  themeKey: ThemeKey;
  isPreview: boolean;
  previewRevision: number | null;
  categories: PublicCategory[];
  cartItemCount: number;
  locale: SupportedLocale;
  dir: TextDirection;
  localeConfig: StoreLocaleConfig;
  basePathname: string;
  hreflangLinks: Array<{ hreflang: string; href: string }>;
  localeHref: (path: string) => string;
  t: Translator;
}

export interface StorefrontUnavailable {
  ok: false;
  status: number;
  host: string | null;
  code: 'invalid_host' | 'store_not_found' | 'upstream_unavailable' | 'locale_disabled';
  title: string;
  message: string;
}

export async function loadStorefrontContext(
  Astro: Pick<AstroGlobal, 'request' | 'response'> & {
    url?: URL;
    locals?: Partial<App.Locals>;
  },
): Promise<StorefrontContext | StorefrontUnavailable> {
  Astro.response.headers.set('Cache-Control', 'private, no-store');
  Astro.response.headers.set('Vary', 'Host, X-Forwarded-Host, Cookie');
  Astro.response.headers.set('X-Content-Type-Options', 'nosniff');
  Astro.response.headers.set('X-Frame-Options', 'DENY');
  Astro.response.headers.set('Referrer-Policy', 'strict-origin-when-cross-origin');

  const host = extractValidatedHost(Astro.request);
  if (!host) {
    Astro.response.status = 400;
    return {
      ok: false,
      status: 400,
      host: null,
      code: 'invalid_host',
      title: 'Storefront address invalid',
      message: 'This storefront requires a valid configured hostname.',
    };
  }

  const cookieHeader = Astro.request.headers.get('cookie');
  const previewToken = extractCookieValue(cookieHeader, THEME_PREVIEW_COOKIE);
  const cookieLocale = extractCookieValue(cookieHeader, STOREFRONT_LOCALE_COOKIE);
  const isHttps = isRequestHttps(Astro.request);

  const reqPath = Astro.locals?.basePathname ?? parseLocalizedPathname(Astro.url?.pathname ?? '/').basePathname;
  const urlLocale =
    Astro.locals?.urlLocale ?? parseLocalizedPathname(Astro.url?.pathname ?? '/').locale;

  let isPreview = false;
  let previewRevision: number | null = null;
  let store: PublicStoreResolution | null = null;
  let rawThemePayload: import('./types').PublicThemeResolution | null = null;
  let rawLocaleConfig: unknown = null;

  if (previewToken) {
    const previewRes = await fetchPublicThemePreview(host, previewToken);
    const previewResolved = previewRes.ok ? unwrapThemeResolution(previewRes.data) : null;
    if (previewResolved) {
      isPreview = true;
      previewRevision = previewResolved.revision;
      rawLocaleConfig = previewResolved.locale ?? null;
      rawThemePayload = previewResolved;
      store = {
        store_id: previewResolved.store_id,
        tenant_id: '',
        store_name: previewResolved.store_name,
        store_slug: previewResolved.store_slug,
        currency_code: previewResolved.currency_code,
        time_zone: previewResolved.time_zone,
        domain: previewResolved.domain || host,
        public_settings: rawLocaleConfig ? { locale: rawLocaleConfig } : {},
      };
    } else if (previewRes.status === 401 || previewRes.status === 403 || previewRes.status === 404) {
      Astro.response.headers.append('Set-Cookie', clearThemePreviewCookie(isHttps));
    }
  }

  if (!store) {
    const themeRes = await fetchPublicTheme(host);
    const resolvedThemePayload = themeRes.ok ? unwrapThemeResolution(themeRes.data) : null;

    if (resolvedThemePayload) {
      rawLocaleConfig = resolvedThemePayload.locale ?? null;
      rawThemePayload = resolvedThemePayload;
      store = {
        store_id: resolvedThemePayload.store_id,
        tenant_id: '',
        store_name: resolvedThemePayload.store_name,
        store_slug: resolvedThemePayload.store_slug,
        currency_code: resolvedThemePayload.currency_code,
        time_zone: resolvedThemePayload.time_zone,
        domain: resolvedThemePayload.domain || host,
        public_settings: rawLocaleConfig ? { locale: rawLocaleConfig } : {},
      };
    } else if (themeRes.status === 404) {
      // Graceful fallback for legacy /public/store-resolution backends & test fixtures.
      const storeRes = await resolvePublicStore(host);
      if (!storeRes.ok || !storeRes.data?.store) {
        const status = storeRes.status === 503 ? 503 : 404;
        Astro.response.status = status;
        return {
          ok: false,
          status,
          host,
          code: status === 503 ? 'upstream_unavailable' : 'store_not_found',
          title: status === 503 ? 'Storefront temporarily unavailable' : 'Storefront unavailable',
          message:
            status === 503
              ? 'We cannot reach the storefront service right now. Try again shortly.'
              : 'No active, verified store is configured for this domain.',
        };
      }
      store = storeRes.data.store;
      rawLocaleConfig = store.public_settings?.['locale'] ?? null;
    } else {
      const status = themeRes.status === 503 ? 503 : 404;
      Astro.response.status = status;
      return {
        ok: false,
        status,
        host,
        code: status === 503 ? 'upstream_unavailable' : 'store_not_found',
        title: status === 503 ? 'Storefront temporarily unavailable' : 'Storefront unavailable',
        message:
          status === 503
            ? 'We cannot reach the storefront service right now. Try again shortly.'
            : 'No active, verified store is configured for this domain.',
      };
    }
  }

  const localeConfig = resolveStoreLocaleConfig(rawLocaleConfig);
  if (urlLocale && !localeConfig.enabled_locales.includes(urlLocale)) {
    const tFallback = createTranslator(localeConfig.default_locale);
    Astro.response.status = 404;
    return {
      ok: false,
      status: 404,
      host,
      code: 'locale_disabled',
      title: tFallback('errors.localeDisabledTitle'),
      message: tFallback('errors.localeDisabledMessage'),
    };
  }

  const locale = resolveActiveLocale({
    urlLocale,
    cookieLocale,
    config: localeConfig,
  });
  const theme: StoreTheme = rawThemePayload
    ? resolveConfiguredTheme(rawThemePayload, locale, localeConfig.default_locale)
    : resolveStoreTheme(store);
  const dir = getLocaleDirection(locale);
  const t = createTranslator(locale);
  const hreflangLinks = buildHreflangLinks({
    domain: store.domain,
    basePathname: reqPath,
    config: localeConfig,
  });
  const localeHref = (path: string) =>
    buildLocalizedPathname(path, locale, localeConfig.default_locale);

  const hasCartCookie = Boolean(cookieHeader && cookieHeader.includes('arbah_cart='));

  const [catRes, cartRes] = await Promise.all([
    fetchPublicCategories(host),
    hasCartCookie ? fetchPublicCart(host, cookieHeader) : Promise.resolve(null),
  ]);

  const categories = (catRes.ok && catRes.data?.categories ? catRes.data.categories : []).map((c) =>
    localizeCategory(c, locale, localeConfig.default_locale),
  );
  const cartItemCount = cartRes?.ok && cartRes.data?.cart ? cartRes.data.cart.item_count : 0;

  return {
    ok: true,
    host,
    store,
    theme,
    themeKey: theme.themeKey,
    isPreview,
    previewRevision,
    categories,
    cartItemCount,
    locale,
    dir,
    localeConfig,
    basePathname: reqPath,
    hreflangLinks,
    localeHref,
    t,
  };
}
