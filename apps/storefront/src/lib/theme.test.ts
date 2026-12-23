import { describe, expect, it } from 'vitest';
import { computeAccessibleInk, resolveStoreTheme, sanitizeSafeAssetUrl } from './theme';
import type { PublicStoreResolution } from './types';

function makeStore(publicSettings: Record<string, unknown>): PublicStoreResolution {
  return {
    store_id: '00000000-0000-0000-0000-000000000002',
    tenant_id: '00000000-0000-0000-0000-000000000001',
    store_name: 'Atelier Nord',
    store_slug: 'atelier-nord',
    currency_code: 'USD',
    time_zone: 'UTC',
    domain: 'atelier.example.com',
    public_settings: publicSettings,
  };
}

describe('resolveStoreTheme', () => {
  it('provides cohesive default tokens when public_settings is empty', () => {
    const theme = resolveStoreTheme(makeStore({}));
    expect(theme.brandName).toBe('Atelier Nord');
    expect(theme.tokens.bgCanvas).toBe('#F8F8F6');
    expect(theme.tokens.accentPrimary).toBe('#1B4332');
    expect(theme.tokens.accentPrimaryInk).toBe('#FFFFFF');
    expect(theme.promoBanner).toBeNull();
  });

  it('applies valid white-label palette, font, radius, and promo configuration', () => {
    const theme = resolveStoreTheme(
      makeStore({
        branding: { name: 'Atelier Sol', logo_url: 'https://cdn.example.com/logo.png', tagline: 'Crafted linens' },
        palette: { primary: '#E9C46A', background: '#FAF9F5' },
        font_preset: 'modern',
        radius_preset: 'soft',
        promo: { title: 'Autumn Drop', label: 'Seasonal', cta_href: '/products?sort=newest' },
      }),
    );
    expect(theme.brandName).toBe('Atelier Sol');
    expect(theme.logoUrl).toBe('https://cdn.example.com/logo.png');
    expect(theme.tokens.accentPrimary).toBe('#E9C46A');
    expect(theme.tokens.accentPrimaryInk).toBe('#181816'); // High-contrast dark ink on light gold accent
    expect(theme.tokens.radiusControl).toBe('6px');
    expect(theme.promoBanner?.title).toBe('Autumn Drop');
    expect(theme.promoBanner?.ctaHref).toBe('/products?sort=newest');
  });

  it('rejects CSS/XSS injection attempts in colors, URLs, and CTA links', () => {
    const theme = resolveStoreTheme(
      makeStore({
        palette: { primary: 'red; background:url(javascript:alert(1))' },
        branding: { logo_url: 'javascript:alert(1)' },
        hero: { cta_href: '//evil.example.com/phish' },
      }),
    );
    expect(theme.tokens.accentPrimary).toBe('#1B4332');
    expect(theme.logoUrl).toBeNull();
    expect(theme.heroCtaHref).toBe('/products');
    expect(theme.styleVars).not.toContain('javascript:');
  });

  it('computes accessible contrast and validates asset URLs cleanly', () => {
    expect(computeAccessibleInk('#FFFFFF')).toBe('#181816');
    expect(computeAccessibleInk('#1B4332')).toBe('#FFFFFF');
    expect(sanitizeSafeAssetUrl('/images/hero.jpg')).toBe('/images/hero.jpg');
    expect(sanitizeSafeAssetUrl('data:text/html,<script>')).toBeNull();
  });
});
