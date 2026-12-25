import type { AstroGlobal } from 'astro';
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
}

export interface StorefrontUnavailable {
  ok: false;
  status: number;
  host: string | null;
  code: 'invalid_host' | 'store_not_found' | 'upstream_unavailable';
  title: string;
  message: string;
}

export async function loadStorefrontContext(
  Astro: Pick<AstroGlobal, 'request' | 'response'>,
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
  const isHttps = isRequestHttps(Astro.request);

  let isPreview = false;
  let previewRevision: number | null = null;
  let store: PublicStoreResolution | null = null;
  let theme: StoreTheme | null = null;

  if (previewToken) {
    const previewRes = await fetchPublicThemePreview(host, previewToken);
    const previewResolved = previewRes.ok ? unwrapThemeResolution(previewRes.data) : null;
    if (previewResolved) {
      isPreview = true;
      previewRevision = previewResolved.revision;
      store = {
        store_id: previewResolved.store_id,
        tenant_id: '',
        store_name: previewResolved.store_name,
        store_slug: previewResolved.store_slug,
        currency_code: previewResolved.currency_code,
        time_zone: previewResolved.time_zone,
        domain: previewResolved.domain || host,
        public_settings: {},
      };
      theme = resolveConfiguredTheme(previewResolved);
    } else if (previewRes.status === 401 || previewRes.status === 403 || previewRes.status === 404) {
      Astro.response.headers.append('Set-Cookie', clearThemePreviewCookie(isHttps));
    }
  }

  if (!store || !theme) {
    const themeRes = await fetchPublicTheme(host);
    const resolvedThemePayload = themeRes.ok ? unwrapThemeResolution(themeRes.data) : null;

    if (resolvedThemePayload) {
      store = {
        store_id: resolvedThemePayload.store_id,
        tenant_id: '',
        store_name: resolvedThemePayload.store_name,
        store_slug: resolvedThemePayload.store_slug,
        currency_code: resolvedThemePayload.currency_code,
        time_zone: resolvedThemePayload.time_zone,
        domain: resolvedThemePayload.domain || host,
        public_settings: {},
      };
      theme = resolveConfiguredTheme(resolvedThemePayload);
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
      theme = resolveStoreTheme(store);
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

  const hasCartCookie = Boolean(cookieHeader && cookieHeader.includes('arbah_cart='));

  const [catRes, cartRes] = await Promise.all([
    fetchPublicCategories(host),
    hasCartCookie ? fetchPublicCart(host, cookieHeader) : Promise.resolve(null),
  ]);

  const categories = catRes.ok && catRes.data?.categories ? catRes.data.categories : [];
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
  };
}
