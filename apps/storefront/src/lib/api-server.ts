import type {
  ApiErrorPayload,
  Cart,
  PageMeta,
  PreviewExchangeResult,
  PublicCategory,
  PublicOrder,
  PublicPaymentMethod,
  PublicProduct,
  PublicShippingMethod,
  PublicStoreResolution,
  PublicThemeResolution,
} from './types';

export interface BackendResponse<T> {
  ok: boolean;
  status: number;
  data?: T;
  errorCode?: string;
  errorMessage?: string;
  setCookies: string[];
}

export function getApiBaseUrl(): string {
  const raw =
    process.env['API_BASE_URL'] ??
    import.meta.env?.API_BASE_URL ??
    process.env['PUBLIC_API_BASE_URL'] ??
    import.meta.env?.PUBLIC_API_BASE_URL ??
    'http://127.0.0.1:8080/api/v1';
  return raw.replace(/\/+$/, '');
}

export async function callBackendApi<T>(
  host: string,
  path: string,
  options: {
    method?: string;
    cookieHeader?: string | null;
    body?: string | null;
    headers?: Record<string, string>;
    timeoutMs?: number;
  } = {},
): Promise<BackendResponse<T>> {
  const baseUrl = getApiBaseUrl();
  const cleanPath = path.startsWith('/') ? path : `/${path}`;
  const url = `${baseUrl}${cleanPath}`;

  const headers: Record<string, string> = {
    Accept: 'application/json',
    'X-Forwarded-Host': host,
    ...options.headers,
  };
  if (options.cookieHeader) {
    headers['Cookie'] = options.cookieHeader;
  }
  if (options.body !== undefined && options.body !== null) {
    headers['Content-Type'] = 'application/json';
  }

  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), options.timeoutMs ?? 6000);

  try {
    const resp = await fetch(url, {
      method: options.method ?? 'GET',
      headers,
      body: options.body ?? undefined,
      signal: controller.signal,
    });

    const getSetCookie = (resp.headers as Headers & { getSetCookie?: () => string[] }).getSetCookie;
    const setCookies = typeof getSetCookie === 'function' ? getSetCookie.call(resp.headers) : [];

    const text = await resp.text();
    let parsed: unknown = undefined;
    if (text) {
      try {
        parsed = JSON.parse(text);
      } catch {
        parsed = undefined;
      }
    }

    if (!resp.ok) {
      const errBody = (parsed ?? {}) as ApiErrorPayload;
      return {
        ok: false,
        status: resp.status,
        errorCode: errBody.error?.code ?? 'api_error',
        errorMessage: errBody.error?.message ?? 'Storefront request could not be completed.',
        setCookies,
      };
    }

    return {
      ok: true,
      status: resp.status,
      data: parsed as T,
      setCookies,
    };
  } catch {
    return {
      ok: false,
      status: 503,
      errorCode: 'upstream_unavailable',
      errorMessage: 'Storefront backend service is currently unreachable.',
      setCookies: [],
    };
  } finally {
    clearTimeout(timer);
  }
}

export interface ProductQueryParams {
  page?: number;
  limit?: number;
  q?: string;
  category?: string;
  sort?: string;
  min_price?: string;
  max_price?: string;
}

export function buildProductQueryString(params: ProductQueryParams): string {
  const qs = new URLSearchParams();
  if (params.page && params.page > 0) qs.set('page', String(params.page));
  if (params.limit && params.limit > 0) qs.set('limit', String(params.limit));
  if (params.q && params.q.trim()) qs.set('q', params.q.trim());
  if (params.category && params.category.trim()) qs.set('category', params.category.trim());
  if (params.sort && params.sort.trim()) qs.set('sort', params.sort.trim());
  if (params.min_price && params.min_price.trim()) qs.set('min_price', params.min_price.trim());
  if (params.max_price && params.max_price.trim()) qs.set('max_price', params.max_price.trim());
  const str = qs.toString();
  return str ? `?${str}` : '';
}

export async function resolvePublicStore(host: string): Promise<BackendResponse<{ store: PublicStoreResolution }>> {
  return callBackendApi<{ store: PublicStoreResolution }>(host, '/public/store-resolution');
}

export function unwrapThemeResolution(payload: unknown): PublicThemeResolution | null {
  if (!payload || typeof payload !== 'object' || Array.isArray(payload)) {
    return null;
  }
  const obj = payload as Record<string, unknown>;
  const candidate =
    obj['theme'] && typeof obj['theme'] === 'object'
      ? obj['theme']
      : obj['preview'] && typeof obj['preview'] === 'object'
        ? obj['preview']
        : obj;
  if (!candidate || typeof candidate !== 'object' || Array.isArray(candidate)) {
    return null;
  }
  const rec = candidate as Record<string, unknown>;
  if (typeof rec['store_id'] === 'string' && rec['config'] && typeof rec['config'] === 'object') {
    return rec as unknown as PublicThemeResolution;
  }
  return null;
}

export async function fetchPublicTheme(
  host: string,
): Promise<BackendResponse<PublicThemeResolution | { theme?: PublicThemeResolution }>> {
  return callBackendApi<PublicThemeResolution | { theme?: PublicThemeResolution }>(host, '/public/theme');
}

export async function exchangeThemePreviewCode(
  host: string,
  code: string,
): Promise<BackendResponse<PreviewExchangeResult>> {
  return callBackendApi<PreviewExchangeResult>(host, '/public/theme-preview/exchange', {
    method: 'POST',
    body: JSON.stringify({ exchange_code: code, code }),
  });
}

export async function fetchPublicThemePreview(
  host: string,
  previewToken: string,
): Promise<BackendResponse<PublicThemeResolution | { preview?: PublicThemeResolution; theme?: PublicThemeResolution }>> {
  return callBackendApi<PublicThemeResolution | { preview?: PublicThemeResolution; theme?: PublicThemeResolution }>(
    host,
    '/public/theme-preview',
    {
      headers: { 'X-Theme-Preview-Token': previewToken },
    },
  );
}

export async function exitThemePreview(
  host: string,
  previewToken: string,
): Promise<BackendResponse<unknown>> {
  return callBackendApi(host, '/public/theme-preview/exit', {
    method: 'POST',
    headers: { 'X-Theme-Preview-Token': previewToken },
  });
}

export async function fetchPublicCategories(host: string): Promise<BackendResponse<{ categories: PublicCategory[] }>> {
  return callBackendApi<{ categories: PublicCategory[] }>(host, '/public/categories');
}

export async function fetchPublicProducts(
  host: string,
  params: ProductQueryParams = {},
): Promise<BackendResponse<{ products: PublicProduct[]; pagination: PageMeta }>> {
  return callBackendApi<{ products: PublicProduct[]; pagination: PageMeta }>(
    host,
    `/public/products${buildProductQueryString(params)}`,
  );
}

export async function fetchPublicCategoryProducts(
  host: string,
  slug: string,
  params: ProductQueryParams = {},
): Promise<BackendResponse<{ products: PublicProduct[]; pagination: PageMeta }>> {
  return callBackendApi<{ products: PublicProduct[]; pagination: PageMeta }>(
    host,
    `/public/categories/${encodeURIComponent(slug)}/products${buildProductQueryString(params)}`,
  );
}

export async function fetchPublicProduct(
  host: string,
  slug: string,
): Promise<BackendResponse<{ product: PublicProduct }>> {
  return callBackendApi<{ product: PublicProduct }>(host, `/public/products/${encodeURIComponent(slug)}`);
}

export async function fetchPublicCart(
  host: string,
  cookieHeader: string | null,
): Promise<BackendResponse<{ cart: Cart }>> {
  return callBackendApi<{ cart: Cart }>(host, '/public/cart', { cookieHeader });
}

export async function fetchPublicPaymentMethods(
  host: string,
): Promise<BackendResponse<{ payment_methods: PublicPaymentMethod[] }>> {
  return callBackendApi<{ payment_methods: PublicPaymentMethod[] }>(host, '/public/payment-methods');
}

export async function fetchPublicShippingMethods(
  host: string,
  cookieHeader: string | null,
  dest: { country_code: string; region_code?: string; postal_code?: string },
): Promise<BackendResponse<{ zone: { id: string; name: string } | null; shipping_methods: PublicShippingMethod[] }>> {
  const qs = new URLSearchParams({ country_code: dest.country_code });
  if (dest.region_code) qs.set('region_code', dest.region_code);
  if (dest.postal_code) qs.set('postal_code', dest.postal_code);
  return callBackendApi(host, `/public/shipping-methods?${qs.toString()}`, { cookieHeader });
}

export async function fetchPublicOrder(
  host: string,
  orderNumber: string,
  accessToken: string,
): Promise<BackendResponse<{ order: PublicOrder }>> {
  return callBackendApi<{ order: PublicOrder }>(host, `/public/orders/${encodeURIComponent(orderNumber)}`, {
    headers: { 'X-Order-Access-Token': accessToken },
  });
}
