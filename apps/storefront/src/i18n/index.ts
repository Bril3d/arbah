import {
  DEFAULT_LOCALE,
  getLocaleDirection,
  type SupportedLocale,
  type TextDirection,
} from './config';
import { ar } from './locales/ar';
import { en } from './locales/en';
import { fr } from './locales/fr';

type DictionaryNode = { [key: string]: string | DictionaryNode };

const DICTIONARIES: Readonly<Record<SupportedLocale, DictionaryNode>> = {
  en: en as unknown as DictionaryNode,
  fr: fr as unknown as DictionaryNode,
  ar: ar as unknown as DictionaryNode,
};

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

export type Translator = (key: string, params?: Record<string, string | number>) => string;

export function createTranslator(locale: SupportedLocale = DEFAULT_LOCALE): Translator {
  const dict = DICTIONARIES[locale] ?? DICTIONARIES.en;
  return (key, params) => {
    const val = lookupTranslation(dict, key) ?? lookupTranslation(DICTIONARIES.en, key) ?? key;
    return interpolate(val, params);
  };
}

export function getStorefrontLocaleMeta(locale: SupportedLocale): {
  locale: SupportedLocale;
  dir: TextDirection;
  t: Translator;
} {
  return {
    locale,
    dir: getLocaleDirection(locale),
    t: createTranslator(locale),
  };
}
