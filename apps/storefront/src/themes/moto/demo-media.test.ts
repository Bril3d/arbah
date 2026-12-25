import { afterEach, describe, expect, it } from 'vitest';
import {
  buildUnsplashUrl,
  isDemoMediaEnabled,
  listAllMotoDemoAssets,
  resolveMotoBrandStoryImage,
  resolveMotoCategoryImage,
  resolveMotoHeroImage,
  resolveMotoProductGallery,
  resolveMotoProductImage,
  resolveMotoPromoImage,
} from './demo-media';

describe('Moto centralized demo media registry', () => {
  const prevEnv = process.env['STOREFRONT_ENABLE_DEMO_MEDIA'];

  afterEach(() => {
    if (prevEnv === undefined) {
      delete process.env['STOREFRONT_ENABLE_DEMO_MEDIA'];
    } else {
      process.env['STOREFRONT_ENABLE_DEMO_MEDIA'] = prevEnv;
    }
  });

  it('uses only direct verified https://images.unsplash.com/photo- URLs with unique IDs', () => {
    const assets = listAllMotoDemoAssets();
    expect(assets.length).toBeGreaterThanOrEqual(15);

    const seenPhotoIds = new Set<string>();
    for (const asset of assets) {
      expect(asset.photoId).toMatch(/^photo-\d+-[a-z0-9]+$/i);
      expect(seenPhotoIds.has(asset.photoId)).toBe(false);
      seenPhotoIds.add(asset.photoId);
      expect(asset.alt.length).toBeGreaterThan(10);
      expect(asset.sourceUrl.startsWith('https://unsplash.com/')).toBe(true);
      const url = buildUnsplashUrl(asset.photoId, 800, 600);
      expect(url.startsWith('https://images.unsplash.com/photo-')).toBe(true);
      expect(url).toContain('auto=format&fit=crop&w=800&h=600');
      expect(url).not.toContain('source.unsplash.com');
    }
  });

  it('matches motorcycle subjects accurately by keyword and generates responsive variants', () => {
    const brakeImg = resolveMotoProductImage({
      slug: 'sintered-brake-pads',
      name: 'Sintered Front Brake Pads',
      brand: 'Brembo',
      short_description: 'High friction brake pads',
    });
    expect(brakeImg?.asset.id).toBe('moto-cat-brakes');
    expect(brakeImg?.variants.map((v) => v.width)).toEqual([400, 800, 1200]);

    const helmetCat = resolveMotoCategoryImage({
      slug: 'helmets',
      name: 'Full-Face Helmets',
      description: 'DOT and ECE certified helmets',
    });
    expect(helmetCat?.asset.id).toBe('moto-cat-helmets');

    const scooterCat = resolveMotoCategoryImage({
      slug: 'urban-scooters',
      name: 'Urban Scooters',
      description: 'City Vespa commuters',
    });
    expect(scooterCat?.asset.id).toBe('moto-cat-scooters');
  });

  it('provides distinct gallery photos and deterministic hero/story/promo imagery', () => {
    const gallery = resolveMotoProductGallery({
      slug: 'sport-exhaust-kit',
      name: 'Titanium Exhaust Slip-On',
      brand: 'Akrapovic',
      short_description: 'Lightweight exhaust canister',
    });
    expect(gallery.length).toBe(3);
    expect(new Set(gallery.map((g) => g.asset.id)).size).toBe(3);

    expect(resolveMotoHeroImage('apex-moto')?.src).toContain('w=1200');
    expect(resolveMotoBrandStoryImage('Our Workshop')?.src).toContain('w=1200');
    expect(resolveMotoPromoImage('Weekend Track Sale')?.src).toContain('w=1200');
  });

  it('disables all demo stock fallbacks cleanly when STOREFRONT_ENABLE_DEMO_MEDIA=false', () => {
    process.env['STOREFRONT_ENABLE_DEMO_MEDIA'] = 'false';
    expect(isDemoMediaEnabled()).toBe(false);
    expect(resolveMotoHeroImage('apex-moto')).toBeNull();
    expect(resolveMotoCategoryImage({ slug: 'helmets', name: 'Helmets' })).toBeNull();
    expect(resolveMotoProductImage({ slug: 'pad-1', name: 'Pad' })).toBeNull();
    expect(resolveMotoProductGallery({ slug: 'pad-1', name: 'Pad' })).toEqual([]);
    expect(resolveMotoBrandStoryImage('Story')).toBeNull();
    expect(resolveMotoPromoImage('Promo')).toBeNull();
  });
});
