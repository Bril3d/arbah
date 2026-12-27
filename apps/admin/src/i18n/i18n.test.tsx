import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { en } from './locales/en';
import { fr } from './locales/fr';
import { ar } from './locales/ar';
import { ADMIN_LOCALE_STORAGE_KEY, readStoredAdminLocale } from './config';
import { formatMoneyLocalized, formatRelativeTimeLocalized } from './format';
import { I18nProvider, interpolate, useI18n } from './index';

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

function TestHarness() {
  const { locale, dir, setLocale, t } = useI18n();
  return (
    <div>
      <span data-testid="locale">{locale}</span>
      <span data-testid="dir">{dir}</span>
      <span data-testid="title">{t('commerce.overview.title')}</span>
      <span data-testid="interp">{t('common.states.pageOf', { page: 2, totalPages: 5, total: 99 })}</span>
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

  it('maintains 100% key parity across en, fr, and ar with no empty strings', () => {
    const enKeys = flattenKeys(en);
    const frKeys = flattenKeys(fr);
    const arKeys = flattenKeys(ar);

    expect(frKeys).toEqual(enKeys);
    expect(arKeys).toEqual(enKeys);

    for (const key of enKeys) {
      expect(String(getAtPath(en, key)).trim().length, `en:${key}`).toBeGreaterThan(0);
      expect(String(getAtPath(fr, key)).trim().length, `fr:${key}`).toBeGreaterThan(0);
      expect(String(getAtPath(ar, key)).trim().length, `ar:${key}`).toBeGreaterThan(0);
    }
  });

  it('defaults to en and safely recovers from corrupted or unsupported localStorage values', () => {
    expect(readStoredAdminLocale()).toBe('en');
    window.localStorage.setItem(ADMIN_LOCALE_STORAGE_KEY, 'de-DE');
    expect(readStoredAdminLocale()).toBe('en');
    window.localStorage.setItem(ADMIN_LOCALE_STORAGE_KEY, '  AR ');
    expect(readStoredAdminLocale()).toBe('ar');
  });

  it('switches locales dynamically, updates html lang/dir, and persists to localStorage', async () => {
    const user = userEvent.setup();
    render(
      <I18nProvider>
        <TestHarness />
      </I18nProvider>,
    );

    expect(screen.getByTestId('locale')).toHaveTextContent('en');
    expect(document.documentElement.lang).toBe('en');
    expect(document.documentElement.dir).toBe('ltr');

    await user.click(screen.getByRole('button', { name: 'FR' }));
    await waitFor(() => {
      expect(screen.getByTestId('title')).toHaveTextContent('Vue d’ensemble');
    });
    expect(window.localStorage.getItem(ADMIN_LOCALE_STORAGE_KEY)).toBe('fr');
    expect(document.documentElement.lang).toBe('fr');
    expect(document.documentElement.dir).toBe('ltr');

    await user.click(screen.getByRole('button', { name: 'AR' }));
    await waitFor(() => {
      expect(screen.getByTestId('title')).toHaveTextContent('نظرة عامة');
    });
    expect(window.localStorage.getItem(ADMIN_LOCALE_STORAGE_KEY)).toBe('ar');
    expect(document.documentElement.lang).toBe('ar');
    expect(document.documentElement.dir).toBe('rtl');
    expect(screen.getByTestId('interp')).toHaveTextContent('صفحة 2 من 5 (الإجمالي 99)');
  });

  it('supports interpolation and locale-aware Intl formatting without mutating currency', () => {
    expect(interpolate('Order {num}', { num: 'ORD-1' })).toBe('Order ORD-1');
    const enMoney = formatMoneyLocalized('120.50', 'TND', 'en');
    const frMoney = formatMoneyLocalized('120.50', 'TND', 'fr');
    const arMoney = formatMoneyLocalized('120.50', 'TND', 'ar');
    expect(enMoney).toContain('120.50');
    expect(frMoney).toContain('120');
    expect(arMoney.length).toBeGreaterThan(0);

    const now = Date.UTC(2026, 0, 10, 12, 0, 0);
    const twoHoursAgo = new Date(now - 2 * 3600 * 1000).toISOString();
    expect(formatRelativeTimeLocalized(twoHoursAgo, 'en', now)).toContain('2');
    expect(formatRelativeTimeLocalized(twoHoursAgo, 'fr', now)).toContain('2');
  });
});
