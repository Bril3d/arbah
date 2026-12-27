import { afterEach, describe, expect, it } from 'vitest';
import {
  PULSE_DEMO_ASSETS,
  resolvePulseCategoryImage,
  resolvePulseHeroImage,
  resolvePulseProductImage,
} from './demo-media';

describe('pulse demo media', () => {
  const originalEnv = process.env.STOREFRONT_ENABLE_DEMO_MEDIA;

  afterEach(() => {
    if (originalEnv === undefined) {
      delete process.env.STOREFRONT_ENABLE_DEMO_MEDIA;
    } else {
      process.env.STOREFRONT_ENABLE_DEMO_MEDIA = originalEnv;
    }
  });

  it('uses direct Unsplash HTTPS URLs and never random endpoints', () => {
    const values = Object.values(PULSE_DEMO_ASSETS);
    expect(values.length).toBeGreaterThanOrEqual(12);
    for (const asset of values) {
      expect(asset.photoId).toMatch(/^photo-[0-9a-zA-Z-]+$/);
      expect(asset.sourceUrl.startsWith('https://unsplash.com/')).toBe(true);
    }
  });

  it('respects merchant media precedence and STOREFRONT_ENABLE_DEMO_MEDIA=false', () => {
    const hero = resolvePulseHeroImage();
    expect(hero?.src.startsWith('https://images.unsplash.com/photo-')).toBe(true);

    expect(
      resolvePulseProductImage({
        name: 'Oversized Hoodie',
        slug: 'oversized-hoodie',
        image_url: 'https://cdn.example.com/custom.webp',
      }),
    ).toBeNull();

    expect(
      resolvePulseCategoryImage({
        name: 'Denim',
        slug: 'denim',
        image_url: 'https://cdn.example.com/denim.webp',
      }),
    ).toBeNull();

    process.env.STOREFRONT_ENABLE_DEMO_MEDIA = 'false';
    expect(resolvePulseHeroImage()).toBeNull();
  });
});
