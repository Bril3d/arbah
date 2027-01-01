export const SUPPORTED_LOCALES = ['en', 'fr', 'ar'] as const;
export type Locale = (typeof SUPPORTED_LOCALES)[number];

export const THEME_KEYS = ['moto', 'pulse', 'volt', 'atelier', 'maison', 'motion'] as const;
export type ShowcaseThemeKey = (typeof THEME_KEYS)[number];

export const PLAN_IDS = ['starter', 'growth', 'pro', 'business'] as const;
export type PlanId = (typeof PLAN_IDS)[number];

export const BILLING_INTERVALS = ['monthly', 'annual'] as const;
export type BillingInterval = (typeof BILLING_INTERVALS)[number];

export const BUSINESS_CATEGORY_IDS = [
  'fashion',
  'electronics',
  'food_groceries',
  'beauty_cosmetics',
  'home_living',
  'sports',
  'accessories',
  'automotive',
  'health_wellness',
  'gifts_handmade',
  'other',
] as const;
export type BusinessCategoryId = (typeof BUSINESS_CATEGORY_IDS)[number];

const DEFAULT_SITE_URL = 'https://arbah.tn';
const DEFAULT_PREVIEW_ORIGIN = 'http://localhost:4321';
const DEFAULT_ADMIN_URL = 'http://localhost:5173';
const DEFAULT_API_BASE_URL = 'http://localhost:8088/api/v1';

function sanitizeOrigin(raw: string | undefined, fallback: string): string {
  const candidate = (raw ?? '').trim().replace(/\/+$/, '');
  if (!candidate) return fallback;
  try {
    const parsed = new URL(candidate);
    if (
      (parsed.protocol === 'https:' || parsed.protocol === 'http:') &&
      !parsed.username &&
      !parsed.password &&
      parsed.pathname === '/' &&
      !parsed.search &&
      !parsed.hash
    ) {
      return parsed.origin;
    }
    return fallback;
  } catch {
    return fallback;
  }
}

export function getSiteUrl(): string {
  return sanitizeOrigin(import.meta.env.PUBLIC_SITE_URL, DEFAULT_SITE_URL);
}

/**
 * Strictly allowlisted storefront origin serving the isolated /showcase/* demo stores.
 * Visitors can never supply arbitrary preview URLs.
 */
export function getStorefrontPreviewOrigin(): string {
  return sanitizeOrigin(import.meta.env.PUBLIC_STOREFRONT_PREVIEW_ORIGIN, DEFAULT_PREVIEW_ORIGIN);
}

export function getAdminOrigin(): string {
  return sanitizeOrigin(import.meta.env.PUBLIC_ADMIN_URL, DEFAULT_ADMIN_URL);
}

export function getApiBaseUrl(): string {
  const raw = (import.meta.env.PUBLIC_API_BASE_URL ?? '').trim().replace(/\/+$/, '');
  if (!raw) return DEFAULT_API_BASE_URL;
  try {
    const parsed = new URL(raw);
    if ((parsed.protocol === 'https:' || parsed.protocol === 'http:') && !parsed.username && !parsed.password && !parsed.search && !parsed.hash) {
      return `${parsed.origin}${parsed.pathname.replace(/\/+$/, '')}`;
    }
    return DEFAULT_API_BASE_URL;
  } catch {
    return DEFAULT_API_BASE_URL;
  }
}

export function buildAdminLoginUrl(): string {
  return `${getAdminOrigin()}/login`;
}

export function buildRegisterUrl(planId: PlanId, billing: BillingInterval, locale: Locale): string {
  const safePlan: PlanId = (PLAN_IDS as readonly string[]).includes(planId) ? planId : 'starter';
  const safeBilling: BillingInterval = billing === 'annual' ? 'annual' : 'monthly';
  const base = localePath('/register/', locale);
  const qs = new URLSearchParams({ plan: safePlan, billing: safeBilling }).toString();
  return `${base}?${qs}`;
}

export function buildShowcaseUrl(themeKey: ShowcaseThemeKey, locale: Locale): string {
  if (!(THEME_KEYS as readonly string[]).includes(themeKey)) {
    throw new Error(`Unsupported theme key: ${themeKey}`);
  }
  const origin = getStorefrontPreviewOrigin();
  const prefix = locale === 'en' ? '' : `/${locale}`;
  return `${origin}${prefix}/showcase/${themeKey}`;
}

export interface OnboardingAction {
  configured: boolean;
  href: string | null;
  kind: 'url' | 'email' | 'none';
}

export function getOnboardingAction(): OnboardingAction {
  const rawUrl = (import.meta.env.PUBLIC_EARLY_ACCESS_URL ?? '').trim();
  if (rawUrl) {
    try {
      const parsed = new URL(rawUrl);
      if (
        (parsed.protocol === 'https:' || parsed.protocol === 'http:') &&
        !parsed.username &&
        !parsed.password
      ) {
        return { configured: true, href: parsed.toString(), kind: 'url' };
      }
    } catch {
      // ignore invalid URL
    }
  }
  const rawEmail = (import.meta.env.PUBLIC_EARLY_ACCESS_EMAIL ?? '').trim();
  if (rawEmail && /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(rawEmail)) {
    return { configured: true, href: `mailto:${rawEmail}`, kind: 'email' };
  }
  return { configured: false, href: null, kind: 'none' };
}

export function localePath(path: string, locale: Locale): string {
  const clean = path.startsWith('/') ? path : `/${path}`;
  if (locale === 'en') return clean;
  return clean === '/' ? `/${locale}/` : `/${locale}${clean}`;
}

export function buildHreflangSet(basePath: string) {
  const site = getSiteUrl();
  const clean = basePath.startsWith('/') ? basePath : `/${basePath}`;
  return [
    { hreflang: 'en', href: `${site}${localePath(clean, 'en')}` },
    { hreflang: 'fr', href: `${site}${localePath(clean, 'fr')}` },
    { hreflang: 'ar', href: `${site}${localePath(clean, 'ar')}` },
    { hreflang: 'x-default', href: `${site}${localePath(clean, 'en')}` },
  ];
}
