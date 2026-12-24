import { describe, expect, it } from 'vitest';
import {
  buildCanonicalUrl,
  buildProductJsonLd,
  buildResponsiveSrcSet,
  extractOptionAxes,
  formatMoney,
  formatPriceRange,
  resolveResponsiveImageAttrs,
} from './format';
import type { PublicProduct, PublicStoreResolution } from './types';

describe('format helpers and SEO structured data', () => {
  it('formats currency amounts and variable price ranges', () => {
    expect(formatMoney('49.50', 'USD')).toBe('$49.50');

    const variableProd: PublicProduct = {
      id: 'p1',
      store_id: 's1',
      name: 'Merino Overshirt',
      slug: 'merino-overshirt',
      description: 'Fine wool.',
      short_description: 'Fine wool',
      product_type: 'variable',
      min_price: '120.00',
      max_price: '145.00',
      currency_code: 'USD',
      seo_title: '',
      seo_description: '',
      in_stock: true,
    };
    expect(formatPriceRange(variableProd)).toBe('$120.00 – $145.00');
  });

  it('builds tenant canonical URLs and Product JSON-LD offers', () => {
    const store: PublicStoreResolution = {
      store_id: 's1',
      tenant_id: 't1',
      store_name: 'Kanso Goods',
      store_slug: 'kanso',
      currency_code: 'USD',
      time_zone: 'UTC',
      domain: 'kanso.example.com',
      public_settings: {},
    };
    const canonical = buildCanonicalUrl(store.domain, '/products/ceramic-pour-over');
    expect(canonical).toBe('https://kanso.example.com/products/ceramic-pour-over');

    const product: PublicProduct = {
      id: 'p1',
      store_id: 's1',
      name: 'Ceramic Pour Over',
      slug: 'ceramic-pour-over',
      description: 'Hand-thrown stoneware dripper.',
      short_description: 'Stoneware dripper',
      product_type: 'simple',
      sku: 'CPO-01',
      price: '38.00',
      currency_code: 'USD',
      seo_title: 'Ceramic Pour Over',
      seo_description: 'Hand-thrown stoneware dripper.',
      in_stock: true,
    };

    const ld = buildProductJsonLd(store, product, canonical);
    expect(ld['@type']).toBe('Product');
    expect((ld['offers'] as Record<string, unknown>)['price']).toBe('38.00');
    expect((ld['offers'] as Record<string, unknown>)['availability']).toBe('https://schema.org/InStock');
  });

  it('extracts deterministic option axes from variants', () => {
    const axes = extractOptionAxes([
      { id: 'v1', sku: 'S-BLK', price: '20.00', currency_code: 'USD', options: { Size: 'S', Color: 'Black' }, in_stock: true },
      { id: 'v2', sku: 'M-WHT', price: '20.00', currency_code: 'USD', options: { Size: 'M', Color: 'White' }, in_stock: false },
    ]);
    expect(axes).toEqual([
      { name: 'Size', values: ['S', 'M'] },
      { name: 'Color', values: ['Black', 'White'] },
    ]);
  });

  it('builds responsive srcset sorted by width, filters unsafe URLs, and falls back to original image', () => {
    const variants = [
      { name: 'large', url: 'https://cdn.example.com/v/large.webp', mime_type: 'image/webp', width: 1200, height: 900 },
      { name: 'thumbnail', url: 'https://cdn.example.com/v/thumb.webp', mime_type: 'image/webp', width: 160, height: 120 },
      { name: 'evil', url: 'javascript:alert(1)', mime_type: 'image/webp', width: 400, height: 300 },
      { name: 'medium', url: 'https://cdn.example.com/v/med.webp', mime_type: 'image/webp', width: 800, height: 600 },
    ];
    expect(buildResponsiveSrcSet(variants)).toBe(
      'https://cdn.example.com/v/thumb.webp 160w, https://cdn.example.com/v/med.webp 800w, https://cdn.example.com/v/large.webp 1200w',
    );

    const attrs = resolveResponsiveImageAttrs({
      src: 'https://cdn.example.com/original.jpg',
      variants,
      preferredWidth: 800,
    });
    expect(attrs.src).toBe('https://cdn.example.com/v/med.webp');
    expect(attrs.width).toBe(800);
    expect(attrs.height).toBe(600);
    expect(attrs.srcset).toContain('1200w');
    expect(attrs.srcset).not.toContain('javascript:');

    const fallback = resolveResponsiveImageAttrs({
      src: 'https://cdn.example.com/original.jpg',
      width: 640,
      height: 480,
      variants: [],
    });
    expect(fallback).toEqual({
      src: 'https://cdn.example.com/original.jpg',
      width: 640,
      height: 480,
    });
  });
});
