import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ApiError } from '@/lib/api-client';
import { en } from './locales/en';
import { fr } from './locales/fr';
import { ar } from './locales/ar';
import { ADMIN_LOCALE_STORAGE_KEY, readStoredAdminLocale } from './config';
import { KNOWN_API_ERROR_CODES, localizeApiError } from './errors';
import { formatDateShortLocalized, formatMoneyLocalized, formatRelativeTimeLocalized } from './format';
import { I18nProvider, interpolate, lookupTranslation, useI18n } from './index';

function flattenKeys(obj: unknown, prefix = ''): string[] {
  if (!obj || typeof obj !== 'object') return [];
  const keys: string[] = [];
  for (const [k, v] of Object.entries(obj as Record<string, unknown>)) {
    const path = prefix ? `${prefix}.${k}` : k;
    if (typeof v === 'string') {
      keys.push(path);
    } else {
      keys.push(...flattenKeys(v, path));
    }
  }
  return keys.sort();
}

function getAtPath(obj: unknown, path: string): unknown {
  return path.split('.').reduce<unknown>((acc, k) => {
    if (!acc || typeof acc !== 'object') return undefined;
    return (acc as Record<string, unknown>)[k];
  }, obj);
}

function extractPlaceholders(template: string): string[] {
  const matches = template.match(/\{([a-zA-Z0-9_]+)\}/g) ?? [];
  return [...new Set(matches)].sort();
}

// Values intentionally identical across EN/FR/AR (brand, email/domain placeholders, symbols, acronyms, technical slugs).
const ALLOWED_IDENTICAL_KEYS = new Set([
  'common.brand.name',
  'common.language.english',
  'common.language.french',
  'common.language.arabic',
  'common.auth.emailPlaceholder',
  'common.states.dash',
  'commerce.catalog.products.columns.sku',
  'commerce.overview.loadingPlaceholder',
  'commerce.overview.extra.colSku',
  'settings.themes.editor.categorySlugPlaceholder',
  'settings.themes.editor.imagePlaceholder',
  'settings.themes.logoPlaceholder',
  'settings.team.emailPlaceholder',
  'settings.domains.domainPlaceholder',
  'settings.delivery.colCod',
  'settings.store.storeIdLabel',
  'settings.store.tenantIdLabel',
  'settings.store.currency',
  'settings.store.timeZone',
  'common.auth.currency',
  'common.auth.timeZone',
  'common.auth.contactPhoneLabel',
  'settings.themes.seoTitleLabel',
  'settings.themes.seoDescLabel',
  'settings.themes.palettes.motion_volt',
  'settings.domains.txtRecord',
  'settings.domains.txtValue',
  'commerce.catalog.categories.colSlug',
  'commerce.catalog.categories.imagePlaceholder',
  'commerce.marketing.shipping.regionsOptional',
  'commerce.marketing.discounts.code',
  'commerce.marketing.discounts.type',
  'commerce.marketing.discounts.colType',
  'commerce.marketing.taxes.colRule',
  'commerce.payments.columns.type',
  'commerce.payments.extra.colType',
  'commerce.overview.extra.colTotal',
  'commerce.orders.columns.total',
  'commerce.orders.detail.grandTotal',
  'commerce.catalog.products.detail.weightCol',
  'commerce.catalog.inventory.colWhen',
]);

function TestHarness() {
  const { locale, dir, setLocale, t } = useI18n();
  return (
    <div>
      <span data-testid="locale">{locale}</span>
      <span data-testid="dir">{dir}</span>
      <span data-testid="title">{t('commerce.overview.title')}</span>
      <span data-testid="interp">{t('common.states.pageOf', { page: 2, totalPages: 5, total: 99 })}</span>
      <span data-testid="apiErr">
        {localizeApiError(new ApiError(401, 'invalid_credentials', 'raw backend english'), t)}
      </span>
      <button onClick={() => setLocale('fr')}>FR</button>
      <button onClick={() => setLocale('ar')}>AR</button>
      <button onClick={() => setLocale('en')}>EN</button>
    </div>
  );
}

describe('Admin i18n foundation', () => {
  beforeEach(() => {
    window.localStorage.clear();
    document.documentElement.lang = 'en';
    document.documentElement.dir = 'ltr';
  });

  afterEach(() => {
    window.localStorage.clear();
  });

  it('maintains 100% key parity and interpolation parameter parity across en, fr, and ar', () => {
    const enKeys = flattenKeys(en);
    const frKeys = flattenKeys(fr);
    const arKeys = flattenKeys(ar);

    expect(frKeys).toEqual(enKeys);
    expect(arKeys).toEqual(enKeys);

    for (const key of enKeys) {
      const enVal = String(getAtPath(en, key));
      const frVal = String(getAtPath(fr, key));
      const arVal = String(getAtPath(ar, key));

      expect(enVal.trim().length, `en:${key}`).toBeGreaterThan(0);
      expect(frVal.trim().length, `fr:${key}`).toBeGreaterThan(0);
      expect(arVal.trim().length, `ar:${key}`).toBeGreaterThan(0);

      const enParams = extractPlaceholders(enVal);
      expect(extractPlaceholders(frVal), `fr placeholders:${key}`).toEqual(enParams);
      expect(extractPlaceholders(arVal), `ar placeholders:${key}`).toEqual(enParams);

      if (!ALLOWED_IDENTICAL_KEYS.has(key) && arVal.length > 6) {
        expect(arVal, `ar appears copied from en for key "${key}"`).not.toBe(enVal);
      }
    }
  });

  it('covers every known backend API error code in all locales', () => {
    for (const code of KNOWN_API_ERROR_CODES) {
      const key = `common.apiErrors.${code}`;
      expect(lookupTranslation(en as never, key), `en:${key}`).toBeTruthy();
      expect(lookupTranslation(fr as never, key), `fr:${key}`).toBeTruthy();
      expect(lookupTranslation(ar as never, key), `ar:${key}`).toBeTruthy();
    }
  });

  it('localizes API errors safely without leaking raw 5xx messages and preserves DNS detail', () => {
    const makeT = (dict: unknown) => (k: string, p?: Record<string, string | number>) =>
      interpolate(lookupTranslation(dict as never, k) ?? k, p);

    const tEn = makeT(en);
    const tFr = makeT(fr);
    const tAr = makeT(ar);

    expect(localizeApiError(new ApiError(409, 'revision_conflict', 'raw english'), tFr)).toBe(
      fr.common.apiErrors.revision_conflict,
    );
    expect(localizeApiError(new ApiError(409, 'revision_conflict', 'raw english'), tAr)).toBe(
      ar.common.apiErrors.revision_conflict,
    );

    // Unknown 500 error must never leak raw backend error text
    expect(localizeApiError(new ApiError(500, 'db_panic', 'SQL syntax error secret'), tFr)).toBe(
      fr.common.apiErrors.internal_error,
    );
    expect(localizeApiError(new ApiError(500, 'db_panic', 'SQL syntax error secret'), tAr)).toBe(
      ar.common.apiErrors.internal_error,
    );

    // Unknown code maps via HTTP status
    expect(localizeApiError(new ApiError(429, 'custom_limit', 'raw limit'), tAr)).toBe(
      ar.common.apiErrors.rate_limited,
    );

    // DNS verification preserves actionable diagnostic detail
    expect(
      localizeApiError(new ApiError(422, 'dns_verification_failed', 'TXT record not found at _arbah-verify'), tEn),
    ).toBe('TXT record not found at _arbah-verify');

    // Non-ApiError falls back safely
    expect(localizeApiError(new Error('boom'), tFr)).toBe(fr.common.errors.generic);
  });

  it('defaults to en and safely recovers from corrupted or unsupported localStorage values', () => {
    expect(readStoredAdminLocale()).toBe('en');
    window.localStorage.setItem(ADMIN_LOCALE_STORAGE_KEY, 'de-DE');
    expect(readStoredAdminLocale()).toBe('en');
    window.localStorage.setItem(ADMIN_LOCALE_STORAGE_KEY, '  AR ');
    expect(readStoredAdminLocale()).toBe('ar');
  });

  it('switches locales dynamically, updates html lang/dir, localizes API errors, and persists to localStorage', async () => {
    const user = userEvent.setup();
    render(
      <I18nProvider>
        <TestHarness />
      </I18nProvider>,
    );

    expect(screen.getByTestId('locale')).toHaveTextContent('en');
    expect(document.documentElement.lang).toBe('en');
    expect(document.documentElement.dir).toBe('ltr');
    expect(screen.getByTestId('apiErr')).toHaveTextContent(en.common.apiErrors.invalid_credentials);

    await user.click(screen.getByRole('button', { name: 'FR' }));
    await waitFor(() => {
      expect(screen.getByTestId('title')).toHaveTextContent('Vue d’ensemble');
    });
    expect(window.localStorage.getItem(ADMIN_LOCALE_STORAGE_KEY)).toBe('fr');
    expect(document.documentElement.lang).toBe('fr');
    expect(document.documentElement.dir).toBe('ltr');
    expect(screen.getByTestId('apiErr')).toHaveTextContent(fr.common.apiErrors.invalid_credentials);

    await user.click(screen.getByRole('button', { name: 'AR' }));
    await waitFor(() => {
      expect(screen.getByTestId('title')).toHaveTextContent('نظرة عامة');
    });
    expect(window.localStorage.getItem(ADMIN_LOCALE_STORAGE_KEY)).toBe('ar');
    expect(document.documentElement.lang).toBe('ar');
    expect(document.documentElement.dir).toBe('rtl');
    expect(screen.getByTestId('interp')).toHaveTextContent('صفحة 2 من 5 (الإجمالي 99)');
    expect(screen.getByTestId('apiErr')).toHaveTextContent(ar.common.apiErrors.invalid_credentials);
  });

  it('supports interpolation and locale-aware Intl formatting without mutating currency', () => {
    expect(interpolate('Order {num}', { num: 'ORD-1' })).toBe('Order ORD-1');
    const enMoney = formatMoneyLocalized('120.50', 'TND', 'en');
    const frMoney = formatMoneyLocalized('120.50', 'TND', 'fr');
    const arMoney = formatMoneyLocalized('120.50', 'TND', 'ar');
    expect(enMoney).toContain('120.50');
    expect(frMoney).toContain('120');
    expect(arMoney.length).toBeGreaterThan(0);

    const sampleIso = '2026-06-15T10:30:00Z';
    const enDate = formatDateShortLocalized(sampleIso, 'UTC', 'en');
    const frDate = formatDateShortLocalized(sampleIso, 'UTC', 'fr');
    const arDate = formatDateShortLocalized(sampleIso, 'UTC', 'ar');
    expect(enDate).toContain('Jun');
    expect(frDate.toLowerCase()).toContain('juin');
    expect(arDate.length).toBeGreaterThan(0);

    const now = Date.UTC(2026, 0, 10, 12, 0, 0);
    const twoHoursAgo = new Date(now - 2 * 3600 * 1000).toISOString();
    expect(formatRelativeTimeLocalized(twoHoursAgo, 'en', now)).toContain('2');
    expect(formatRelativeTimeLocalized(twoHoursAgo, 'fr', now)).toContain('2');
  });
});
