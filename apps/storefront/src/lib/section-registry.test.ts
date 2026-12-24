import { describe, expect, it } from 'vitest';
import {
  isSectionAllowedOnPage,
  sanitizePageSections,
  sanitizeSafeInternalHref,
  sanitizeSafeSectionAssetUrl,
} from './section-registry';

describe('section-registry', () => {
  it('enforces per-page section allowlists and drops unknown or disallowed sections', () => {
    expect(isSectionAllowedOnPage('home', 'hero_showcase')).toBe(true);
    expect(isSectionAllowedOnPage('catalog', 'hero_showcase')).toBe(false);
    expect(isSectionAllowedOnPage('product', 'brand_story')).toBe(false);
    expect(isSectionAllowedOnPage('product', 'faq_or_notices')).toBe(true);

    const catalogSections = sanitizePageSections('catalog', [
      {
        id: 'bad-hero',
        type: 'hero_showcase',
        enabled: true,
        settings: { heading: 'Should not render on catalog' },
      },
      {
        id: 'unknown-widget',
        type: 'raw_html_widget',
        enabled: true,
        settings: { html: '<script>alert(1)</script>' },
      },
      {
        id: 'catalog-promo',
        type: 'promo_banner',
        enabled: true,
        settings: {
          label: 'Parts',
          title: 'Track day brake kits',
          description: 'OEM & sintered pads in stock.',
          cta_label: 'Browse brakes',
          cta_href: '/categories/brakes',
          tone: 'dark',
        },
      },
    ]);

    expect(catalogSections).toHaveLength(1);
    expect(catalogSections[0]?.id).toBe('catalog-promo');
    expect(catalogSections[0]?.type).toBe('promo_banner');
  });

  it('rejects duplicate IDs, invalid IDs, disabled sections, and enforces max bounds', () => {
    const manySections = Array.from({ length: 16 }, (_, idx) => ({
      id: `banner-${idx}`,
      type: 'promo_banner',
      enabled: true,
      settings: { title: `Banner ${idx}`, cta_href: '/products' },
    }));
    expect(sanitizePageSections('home', manySections)).toHaveLength(12);
    expect(sanitizePageSections('catalog', manySections)).toHaveLength(4);

    const filtered = sanitizePageSections('home', [
      { id: 'INVALID ID!', type: 'promo_banner', enabled: true, settings: { title: 'Bad ID' } },
      { id: 'disabled-1', type: 'promo_banner', enabled: false, settings: { title: 'Hidden' } },
      { id: 'dup-1', type: 'promo_banner', enabled: true, settings: { title: 'First' } },
      { id: 'dup-1', type: 'promo_banner', enabled: true, settings: { title: 'Duplicate' } },
    ]);

    expect(filtered).toHaveLength(1);
    expect(filtered[0]?.type === 'promo_banner' && filtered[0].settings.title).toBe('First');
  });

  it('sanitizes unsafe URLs, internal CTAs, icons, and preserves plain-text strings safely', () => {
    expect(sanitizeSafeSectionAssetUrl('javascript:alert(1)')).toBeNull();
    expect(sanitizeSafeSectionAssetUrl('data:text/html,<svg onload=alert(1)>')).toBeNull();
    expect(sanitizeSafeSectionAssetUrl('//evil.example.com/img.png')).toBeNull();
    expect(sanitizeSafeSectionAssetUrl('https://user:pass@cdn.example.com/a.webp')).toBeNull();
    expect(sanitizeSafeSectionAssetUrl('https://cdn.example.com/moto.webp')).toBe(
      'https://cdn.example.com/moto.webp',
    );

    expect(sanitizeSafeInternalHref('//evil.example.com', '/products')).toBe('/products');
    expect(sanitizeSafeInternalHref('https://external.example.com', '/products')).toBe('/products');
    expect(sanitizeSafeInternalHref('/products?sort=newest', '/products')).toBe(
      '/products?sort=newest',
    );

    const sanitized = sanitizePageSections('home', [
      {
        id: 'hero-1',
        type: 'hero_showcase',
        enabled: true,
        settings: {
          heading: 'Track <script>alert(1)</script> Parts',
          primary_cta_href: '//evil.com',
          image_url: 'javascript:alert(2)',
          highlights: ['One', 'Two', 'Three', 'Four', 'Five'],
        },
      },
      {
        id: 'strip-1',
        type: 'feature_strip',
        enabled: true,
        settings: {
          items: [
            { title: 'Wrench', description: 'Spec check', icon: 'wrench' },
            { title: 'Evil Icon', description: 'Fallback', icon: 'malicious' },
          ],
        },
      },
      {
        id: 'story-1',
        type: 'brand_story',
        enabled: true,
        settings: {
          heading: 'Workshop Story',
          body: 'Line one.\n\nLine two.',
          callouts: [
            { label: 'Est', value: '2016' },
            { label: 'Focus', value: 'OEM' },
            { label: 'Extra', value: '3' },
            { label: 'Overflow', value: '4' },
          ],
        },
      },
    ]);

    expect(sanitized).toHaveLength(3);
    const hero = sanitized[0]!;
    expect(hero.type).toBe('hero_showcase');
    if (hero.type === 'hero_showcase') {
      expect(hero.settings.heading).toBe('Track <script>alert(1)</script> Parts');
      expect(hero.settings.primary_cta_href).toBe('/products');
      expect(hero.settings.image_url).toBeNull();
      expect(hero.settings.highlights).toHaveLength(4);
    }

    const strip = sanitized[1]!;
    if (strip.type === 'feature_strip') {
      expect(strip.settings.items[1]?.icon).toBe('check');
    }

    const story = sanitized[2]!;
    if (story.type === 'brand_story') {
      expect(story.settings.paragraphs).toEqual(['Line one.', 'Line two.']);
      expect(story.settings.callouts).toHaveLength(3);
    }
  });
});
