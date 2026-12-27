export const SUPPORTED_LOCALES = ['en', 'fr', 'ar'] as const;
export type SupportedLocale = (typeof SUPPORTED_LOCALES)[number];

export const DEFAULT_LOCALE: SupportedLocale = 'en';
export const ADMIN_LOCALE_STORAGE_KEY = 'arbah_admin_locale';

export type TextDirection = 'ltr' | 'rtl';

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

export function normalizeLocale(value: unknown): SupportedLocale {
  if (typeof value !== 'string') return DEFAULT_LOCALE;
  const trimmed = value.trim().toLowerCase();
  return isSupportedLocale(trimmed) ? trimmed : DEFAULT_LOCALE;
}

export function getLocaleDirection(locale: SupportedLocale): TextDirection {
  return LOCALE_META[locale].dir;
}

export function getLocaleBcp47(locale: SupportedLocale): string {
  return LOCALE_META[locale].bcp47;
}

export function readStoredAdminLocale(): SupportedLocale {
  if (typeof window === 'undefined') return DEFAULT_LOCALE;
  try {
    const raw = window.localStorage.getItem(ADMIN_LOCALE_STORAGE_KEY);
    if (!raw) return DEFAULT_LOCALE;
    return normalizeLocale(raw);
  } catch {
    return DEFAULT_LOCALE;
  }
}

export function writeStoredAdminLocale(locale: SupportedLocale): void {
  if (typeof window === 'undefined') return;
  try {
    window.localStorage.setItem(ADMIN_LOCALE_STORAGE_KEY, locale);
  } catch {
    // Ignore storage quota / privacy mode errors safely.
  }
}

export function applyDocumentLocale(locale: SupportedLocale): void {
  if (typeof document === 'undefined') return;
  const html = document.documentElement;
  html.lang = locale;
  html.dir = getLocaleDirection(locale);
}
