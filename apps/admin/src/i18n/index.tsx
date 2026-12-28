import React, { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import {
  applyDocumentLocale,
  DEFAULT_LOCALE,
  getLocaleDirection,
  normalizeLocale,
  readStoredAdminLocale,
  type SupportedLocale,
  type TextDirection,
  writeStoredAdminLocale,
} from './config';
import {
  formatDateShortLocalized,
  formatDateTimeLocalized,
  formatMoneyLocalized,
  formatNumberLocalized,
  formatRelativeTimeLocalized,
} from './format';
import { en } from './locales/en';

type DictionaryNode = { [key: string]: string | DictionaryNode };

const dictionaryCache: Partial<Record<SupportedLocale, DictionaryNode>> = {
  en: en as unknown as DictionaryNode,
};

async function loadLocaleDictionary(locale: SupportedLocale): Promise<DictionaryNode> {
  const cached = dictionaryCache[locale];
  if (cached) return cached;
  if (locale === 'fr') {
    const mod = await import('./locales/fr');
    dictionaryCache.fr = mod.fr as unknown as DictionaryNode;
    return dictionaryCache.fr;
  }
  if (locale === 'ar') {
    const mod = await import('./locales/ar');
    dictionaryCache.ar = mod.ar as unknown as DictionaryNode;
    return dictionaryCache.ar;
  }
  return dictionaryCache.en!;
}

export function lookupTranslation(
  dict: DictionaryNode,
  key: string,
): string | undefined {
  const parts = key.split('.');
  let cur: string | DictionaryNode | undefined = dict;
  for (const part of parts) {
    if (!cur || typeof cur === 'string') return undefined;
    cur = cur[part];
  }
  return typeof cur === 'string' ? cur : undefined;
}

export function interpolate(
  template: string,
  params?: Record<string, string | number>,
): string {
  if (!params) return template;
  return template.replace(/\{([a-zA-Z0-9_]+)\}/g, (_, k: string) =>
    Object.prototype.hasOwnProperty.call(params, k) ? String(params[k]) : `{${k}}`,
  );
}

export interface I18nContextValue {
  locale: SupportedLocale;
  dir: TextDirection;
  isRtl: boolean;
  isLoadingLocale: boolean;
  setLocale: (next: SupportedLocale) => void;
  t: (key: string, params?: Record<string, string | number>) => string;
  formatMoney: (amount: string | null | undefined, currency: string) => string;
  formatNumber: (value: number, options?: Intl.NumberFormatOptions) => string;
  formatDateTime: (iso: string | null | undefined, timeZone?: string) => string;
  formatDateShort: (iso: string | null | undefined, timeZone?: string) => string;
  formatRelativeTime: (iso: string | null | undefined, nowMs?: number) => string;
}

const I18nContext = createContext<I18nContextValue | null>(null);

export function I18nProvider({
  children,
  initialLocale,
}: {
  children: React.ReactNode;
  initialLocale?: SupportedLocale;
}) {
  const [locale, setLocaleState] = useState<SupportedLocale>(() =>
    initialLocale ? normalizeLocale(initialLocale) : readStoredAdminLocale(),
  );
  const [dict, setDict] = useState<DictionaryNode>(
    () => dictionaryCache[locale] ?? (en as unknown as DictionaryNode),
  );
  const [isLoadingLocale, setIsLoadingLocale] = useState<boolean>(
    () => !dictionaryCache[locale],
  );

  // Sync document lang & dir immediately on locale change (and initial mount).
  useEffect(() => {
    applyDocumentLocale(locale);
  }, [locale]);

  // Lazy-load active non-English locale dictionary on demand.
  useEffect(() => {
    let active = true;
    const cached = dictionaryCache[locale];
    if (cached) {
      setDict(cached);
      setIsLoadingLocale(false);
      return;
    }
    setIsLoadingLocale(true);
    void loadLocaleDictionary(locale).then((loaded) => {
      if (!active) return;
      setDict(loaded);
      setIsLoadingLocale(false);
    });
    return () => {
      active = false;
    };
  }, [locale]);

  const setLocale = useCallback((next: SupportedLocale) => {
    const safe = normalizeLocale(next);
    setLocaleState(safe);
    writeStoredAdminLocale(safe);
    applyDocumentLocale(safe);
  }, []);

  const t = useCallback(
    (key: string, params?: Record<string, string | number>) => {
      const value =
        lookupTranslation(dict, key) ??
        lookupTranslation(dictionaryCache.en!, key) ??
        key;
      return interpolate(value, params);
    },
    [dict],
  );

  const dir = getLocaleDirection(locale);
  const isRtl = dir === 'rtl';

  const value = useMemo<I18nContextValue>(
    () => ({
      locale,
      dir,
      isRtl,
      isLoadingLocale,
      setLocale,
      t,
      formatMoney: (amount, currency) => formatMoneyLocalized(amount, currency, locale),
      formatNumber: (num, options) => formatNumberLocalized(num, locale, options),
      formatDateTime: (iso, tz) => formatDateTimeLocalized(iso, tz, locale),
      formatDateShort: (iso, tz) => formatDateShortLocalized(iso, tz, locale),
      formatRelativeTime: (iso, nowMs) => formatRelativeTimeLocalized(iso, locale, nowMs),
    }),
    [locale, dir, isRtl, isLoadingLocale, setLocale, t],
  );

  return <I18nContext.Provider value={value}>{children}</I18nContext.Provider>;
}

export function useI18n(): I18nContextValue {
  const ctx = useContext(I18nContext);
  if (ctx) return ctx;
  // Safe fallback for isolated unit tests rendering components without I18nProvider.
  const fallbackDict = dictionaryCache.en!;
  return {
    locale: DEFAULT_LOCALE,
    dir: 'ltr',
    isRtl: false,
    isLoadingLocale: false,
    setLocale: () => {},
    t: (key, params) => interpolate(lookupTranslation(fallbackDict, key) ?? key, params),
    formatMoney: (amount, currency) => formatMoneyLocalized(amount, currency, DEFAULT_LOCALE),
    formatNumber: (num, options) => formatNumberLocalized(num, DEFAULT_LOCALE, options),
    formatDateTime: (iso, tz) => formatDateTimeLocalized(iso, tz, DEFAULT_LOCALE),
    formatDateShort: (iso, tz) => formatDateShortLocalized(iso, tz, DEFAULT_LOCALE),
    formatRelativeTime: (iso, nowMs) => formatRelativeTimeLocalized(iso, DEFAULT_LOCALE, nowMs),
  };
}
