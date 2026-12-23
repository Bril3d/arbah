import type { AstroGlobal } from 'astro';
import { fetchPublicCart, fetchPublicCategories, resolvePublicStore } from './api-server';
import { extractValidatedHost } from './tenant';
import { resolveStoreTheme, type StoreTheme } from './theme';
import type { PublicCategory, PublicStoreResolution } from './types';

export interface StorefrontContext {
  ok: true;
  host: string;
  store: PublicStoreResolution;
  theme: StoreTheme;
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

  const store = storeRes.data.store;
  const theme = resolveStoreTheme(store);

  const cookieHeader = Astro.request.headers.get('cookie');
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
    categories,
    cartItemCount,
  };
}
