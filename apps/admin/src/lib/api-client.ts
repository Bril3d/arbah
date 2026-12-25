import type { ApiErrorEnvelope } from './types';

export type {
  BrandStoryCallout,
  BrandStorySettings,
  CatalogPageConfig,
  CatalogPageSettings,
  CategoryGridSettings,
  FAQItem,
  FAQOrNoticesSettings,
  FeatureStripIcon,
  FeatureStripItem,
  FeatureStripSettings,
  FeaturedProductsSettings,
  FontPreset,
  GlobalSettings,
  HeroShowcaseSettings,
  HomePageConfig,
  PageKey,
  PageSection,
  PagesConfig,
  PalettePreset,
  PreviewSessionCreated,
  ProductPageConfig,
  ProductPageSettings,
  PromoBannerSettings,
  RadiusPreset,
  SectionType,
  StoreThemeConfig,
  StoreThemeState,
  StoreThemesOverview,
  ThemeBranding,
  ThemeConfigDocument,
  ThemeFooterSettings,
  ThemeHeaderSettings,
  ThemeKey,
  ThemeMetadata,
  ThemeSEOSettings,
  ThemeStatus,
  ThemeSummary,
  ThemeTokens,
} from './types';

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly requestId?: string;

  constructor(status: number, code: string, message: string, requestId?: string) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.requestId = requestId;
  }
}

export function getApiBaseUrl(): string {
  const configured = import.meta.env.VITE_API_BASE_URL;
  if (typeof configured === 'string' && configured.trim()) {
    return configured.trim().replace(/\/+$/, '');
  }
  return 'http://localhost:8088/api/v1';
}

const CSRF_COOKIE_NAME = 'arbah_csrf';
let csrfMemoryToken: string | null = null;
let onUnauthenticatedCallback: (() => void) | null = null;

export function setUnauthenticatedHandler(cb: (() => void) | null): void {
  onUnauthenticatedCallback = cb;
}

export function clearMemoryCsrf(): void {
  csrfMemoryToken = null;
}

export function readCookieValue(name: string): string | null {
  if (typeof document === 'undefined') return null;
  const cookies = document.cookie ? document.cookie.split(';') : [];
  for (const part of cookies) {
    const idx = part.indexOf('=');
    if (idx < 0) continue;
    const key = part.slice(0, idx).trim();
    if (key === name) {
      try {
        return decodeURIComponent(part.slice(idx + 1).trim());
      } catch {
        return part.slice(idx + 1).trim();
      }
    }
  }
  return null;
}

async function ensureCsrfToken(forceRefresh = false): Promise<string> {
  if (!forceRefresh) {
    const fromCookie = readCookieValue(CSRF_COOKIE_NAME);
    if (fromCookie) {
      csrfMemoryToken = fromCookie;
      return fromCookie;
    }
    if (csrfMemoryToken) {
      return csrfMemoryToken;
    }
  }

  const resp = await fetch(`${getApiBaseUrl()}/auth/csrf`, {
    method: 'GET',
    credentials: 'include',
    headers: { Accept: 'application/json' },
  });
  if (!resp.ok) {
    throw new ApiError(resp.status, 'csrf_bootstrap_failed', 'Could not initialize CSRF protection token.');
  }
  const data = (await resp.json()) as { csrf_token?: string };
  const token = data.csrf_token ?? readCookieValue(CSRF_COOKIE_NAME) ?? '';
  if (!token) {
    throw new ApiError(500, 'csrf_missing', 'CSRF token was not issued by the API.');
  }
  csrfMemoryToken = token;
  return token;
}

export interface RequestOptions {
  method?: 'GET' | 'POST' | 'PATCH' | 'PUT' | 'DELETE';
  body?: unknown;
  storeId?: string;
  skipAuthRedirect?: boolean;
}

async function executeRequest<T>(
  path: string,
  options: RequestOptions,
  isRetryAfterCsrf: boolean,
): Promise<T> {
  const method = options.method ?? 'GET';
  const cleanPath = path.startsWith('/') ? path : `/${path}`;
  const url = `${getApiBaseUrl()}${cleanPath}`;

  const headers: Record<string, string> = {
    Accept: 'application/json',
  };
  if (options.storeId) {
    headers['X-Store-ID'] = options.storeId;
  }

  const isUnsafe = method !== 'GET';
  const isLoginOrRegister = cleanPath === '/auth/login' || cleanPath === '/auth/register';
  if (isUnsafe && !isLoginOrRegister) {
    const csrf = await ensureCsrfToken(isRetryAfterCsrf);
    headers['X-CSRF-Token'] = csrf;
  }

  let encodedBody: string | undefined;
  if (options.body !== undefined) {
    headers['Content-Type'] = 'application/json';
    encodedBody = JSON.stringify(options.body);
  }

  let resp: Response;
  try {
    resp = await fetch(url, {
      method,
      credentials: 'include',
      headers,
      body: encodedBody,
    });
  } catch {
    throw new ApiError(503, 'network_error', 'Unable to connect to the Arbah API server.');
  }

  const rawText = await resp.text();
  let parsed: unknown = undefined;
  if (rawText) {
    try {
      parsed = JSON.parse(rawText);
    } catch {
      parsed = undefined;
    }
  }

  if (!resp.ok) {
    const errEnv = (parsed ?? {}) as ApiErrorEnvelope;
    const code = errEnv.error?.code ?? 'api_error';
    const message = errEnv.error?.message ?? `Request failed with HTTP ${resp.status}`;

    if (
      resp.status === 403 &&
      code === 'csrf_failed' &&
      isUnsafe &&
      !isLoginOrRegister &&
      !isRetryAfterCsrf
    ) {
      return executeRequest<T>(path, options, true);
    }

    if (resp.status === 401 && !options.skipAuthRedirect && onUnauthenticatedCallback) {
      onUnauthenticatedCallback();
    }

    throw new ApiError(resp.status, code, message, errEnv.request_id);
  }

  return parsed as T;
}

export async function apiRequest<T>(path: string, options: RequestOptions = {}): Promise<T> {
  return executeRequest<T>(path, options, false);
}

/**
 * Sets CSRF memory token explicitly (e.g. from /auth/login response when cookie visibility differs).
 */
export function primeCsrfToken(token: string | undefined): void {
  if (token) {
    csrfMemoryToken = token;
  }
}
