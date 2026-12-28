import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import {
  buildHreflangLinks,
  buildLocalizedPathname,
  localizeCategory,
  localizeProduct,
  parseLocalizedPathname,
  resolveActiveLocale,
  resolveLocalizedContent,
  resolveStoreLocaleConfig,
} from './config';
import { formatMoneyLocalized, formatTimestampLocalized } from './format';
import { createTranslator, interpolate } from './index';
import { ar } from './locales/ar';
import { en } from './locales/en';
import { fr } from './locales/fr';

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

describe('Storefront i18n foundation', () => {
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

  it('normalizes merchant store locale settings safely and enforces enabled list fallback', () => {
    const cfg = resolveStoreLocaleConfig({
      default_locale: 'fr',
      enabled_locales: ['fr', 'ar', 'fr', 'de'],
      show_language_switcher: true,
    });
    expect(cfg).toEqual({
      default_locale: 'fr',
      enabled_locales: ['fr', 'ar'],
      show_language_switcher: true,
    });

    // Disabled saved cookie falls back to store default_locale
    expect(resolveActiveLocale({ cookieLocale: 'en', config: cfg })).toBe('fr');
    // Enabled saved cookie honored
    expect(resolveActiveLocale({ cookieLocale: 'ar', config: cfg })).toBe('ar');
    // URL prefix takes precedence over cookie if enabled
    expect(resolveActiveLocale({ urlLocale: 'ar', cookieLocale: 'fr', config: cfg })).toBe('ar');
    // Disabled URL prefix ignored in fallback helper
    expect(resolveActiveLocale({ urlLocale: 'en', cookieLocale: 'ar', config: cfg })).toBe('ar');
    // Corrupt settings fall back safely to default 3 locales
    expect(resolveStoreLocaleConfig(null).enabled_locales).toEqual(['en', 'fr', 'ar']);
  });

  it('parses and builds localized URLs without interfering with API/preview routes', () => {
    expect(parseLocalizedPathname('/ar/products/helmet')).toEqual({
      locale: 'ar',
      basePathname: '/products/helmet',
    });
    expect(parseLocalizedPathname('/fr')).toEqual({ locale: 'fr', basePathname: '/' });
    expect(parseLocalizedPathname('/products')).toEqual({ locale: null, basePathname: '/products' });
    expect(parseLocalizedPathname('/api/storefront/cart')).toEqual({
      locale: null,
      basePathname: '/api/storefront/cart',
    });
    expect(parseLocalizedPathname('/preview/enter')).toEqual({
      locale: null,
      basePathname: '/preview/enter',
    });

    expect(buildLocalizedPathname('/products', 'fr', 'fr')).toBe('/products');
    expect(buildLocalizedPathname('/products', 'ar', 'fr')).toBe('/ar/products');
    expect(buildLocalizedPathname('/', 'ar', 'fr')).toBe('/ar');

    const links = buildHreflangLinks({
      domain: 'moto.example.com',
      basePathname: '/products',
      config: { default_locale: 'fr', enabled_locales: ['fr', 'ar'], show_language_switcher: true },
    });
    expect(links).toEqual([
      { hreflang: 'fr', href: 'https://moto.example.com/products' },
      { hreflang: 'ar', href: 'https://moto.example.com/ar/products' },
      { hreflang: 'x-default', href: 'https://moto.example.com/products' },
    ]);
  });

  it('resolves merchant localized content with requested -> store default -> original fallback', () => {
    const tr = { fr: 'Casque intégral', ar: 'خوذة كاملة' };
    expect(resolveLocalizedContent('Full-face helmet', tr, 'ar', 'fr')).toBe('خوذة كاملة');
    expect(resolveLocalizedContent('Full-face helmet', tr, 'en', 'fr')).toBe('Casque intégral');
    expect(resolveLocalizedContent('Full-face helmet', {}, 'ar', 'en')).toBe('Full-face helmet');
  });

  it('translates, interpolates, and formats money/dates with Intl without changing currency', () => {
    const tAr = createTranslator('ar');
    expect(tAr('product.addToCart')).toBe('أضف إلى السلة');
    expect(tAr('common.pageOf', { page: 2, totalPages: 4 })).toBe('صفحة 2 من 4');
    expect(interpolate('{a}-{b}', { a: 1 })).toBe('1-{b}');

    expect(formatMoneyLocalized('149.90', 'TND', 'en')).toContain('149.90');
    expect(formatMoneyLocalized('149.90', 'TND', 'fr')).toContain('149');
    expect(formatTimestampLocalized('2026-06-01T12:00:00Z', 'Africa/Tunis', 'ar').length).toBeGreaterThan(0);

    const cat = localizeCategory(
      { name: 'Helmets', description: 'Protective gear', slug: 'helmets', translations: { ar: { name: 'خوذات' } } },
      'ar',
      'en',
    );
    expect(cat.name).toBe('خوذات');
    expect(cat.description).toBe('Protective gear');
    expect(cat.slug).toBe('helmets');

    const prod = localizeProduct(
      {
        name: 'Carbon Helmet',
        description: 'Base desc',
        short_description: 'Short',
        seo_title: 'SEO Base',
        seo_description: 'SEO Desc',
        translations: { fr: { name: 'Casque carbone', seo_title: 'Casque SEO' } },
      },
      'ar',
      'fr',
    );
    expect(prod.name).toBe('Casque carbone');
    expect(prod.seo_title).toBe('Casque SEO');
    expect(prod.description).toBe('Base desc');
  });

  it('isolates only merchant SKU values as LTR via <bdi dir="ltr"> (I18N-005 regression)', () => {
    const files = [
      '../components/ProductPurchaseIsland.tsx',
      '../themes/pulse/PulseProductPurchaseIsland.tsx',
      '../components/CartIsland.tsx',
    ];
    for (const rel of files) {
      const src = readFileSync(resolve(import.meta.dirname, rel), 'utf8');
      expect(src, `${rel} must isolate SKU with <bdi dir="ltr">`).toContain('<bdi dir="ltr">');
      expect(src, `${rel} must not wrap translated SKU label in dir="ltr"`).not.toMatch(
        /<span[^>]*dir="ltr"[^>]*>\s*\{t\('product\.sku'\)\}/,
      );
    }
  });
});
