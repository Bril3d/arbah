import { describe, expect, it } from 'vitest';
import {
  computeAccessibleInk,
  resolveConfiguredTheme,
  resolveStoreTheme,
  sanitizeSafeAssetUrl,
} from './theme';
import type { PublicStoreResolution, PublicThemeResolution } from './types';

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

function makeThemeResolution(overrides: Partial<PublicThemeResolution> = {}): PublicThemeResolution {
  return {
    store_id: '00000000-0000-0000-0000-000000000101',
    store_name: 'Apex Moto Supply',
    store_slug: 'apex-moto',
    currency_code: 'USD',
    time_zone: 'UTC',
    domain: 'apex.localhost',
    theme_key: 'moto',
    theme_version: '1.0.0',
    revision: 2,
    published_at: '2026-12-24T12:00:00Z',
    is_draft: false,
    config: {
      global_settings: {
        branding: {
          brand_name: 'Apex Moto Supply',
          tagline: 'OEM & track-tested components',
          logo_url: 'https://cdn.example.com/apex.webp',
          announcement: 'Free shipping over $150',
        },
        tokens: {
          palette_preset: 'paddock_light',
          bg_canvas: '#F4F5F6',
          bg_surface: '#FFFFFF',
          bg_muted: '#E8EBEE',
          header_bg: '#14181F',
          text_ink: '#14181F',
          text_muted: '#4A5568',
          border_hairline: '#D2D7DF',
          accent_primary: '#C83E1D',
          accent_secondary: '#1E3A5F',
          font_preset: 'moto_industrial',
          radius_preset: 'machined',
        },
        header: {
          show_search: true,
          search_placeholder: 'Search parts, SKUs, bikes',
          show_order_lookup: true,
        },
        footer: {
          support_note: 'Workshop support Mon-Sat',
          show_store_meta: true,
        },
        seo: {
          title: 'Apex Moto Supply',
          description: 'Motorcycle parts and gear',
        },
      },
      pages: {
        home: {
          sections: [
            {
              id: 'hero-main',
              type: 'hero_showcase',
              enabled: true,
              settings: {
                heading: 'Precision parts for street and track',
                subheading: 'Verified stock and SKU search.',
                primary_cta_label: 'Shop catalog',
                primary_cta_href: '/products',
              },
            },
          ],
        },
        catalog: {
          sections: [],
          settings: {
            grid_columns: 4,
            show_sku_on_cards: true,
            show_stock_badge: true,
            show_category_pills: true,
          },
        },
        product: {
          sections: [],
          settings: {
            show_specs_table: true,
            show_weight: true,
            show_compatibility_notice: false,
          },
        },
      },
    },
    ...overrides,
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
    expect(theme.tokens.radiusControl).toBe('8px');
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
    expect(computeAccessibleInk('#C83E1D')).toBe('#FFFFFF');
    expect(computeAccessibleInk('#14181F')).toBe('#FFFFFF');
    expect(sanitizeSafeAssetUrl('/images/hero.jpg')).toBe('/images/hero.jpg');
    expect(sanitizeSafeAssetUrl('data:text/html,<script>')).toBeNull();
  });
});

describe('resolveConfiguredTheme', () => {
  it('resolves Moto tokens, accessible header/accent inks, and sanitized sections', () => {
    const resolved = resolveConfiguredTheme(makeThemeResolution());
    expect(resolved.themeKey).toBe('moto');
    expect(resolved.fellBackFromTheme).toBeNull();
    expect(resolved.tokens.headerBg).toBe('#14181F');
    expect(resolved.tokens.headerInk).toBe('#FFFFFF');
    expect(resolved.tokens.accentPrimary).toBe('#C83E1D');
    expect(resolved.tokens.accentPrimaryInk).toBe('#FFFFFF');
    expect(resolved.tokens.fontDisplay).toContain('Space Grotesk');
    expect(resolved.styleVars).toContain('--arbah-header-bg:#14181F');
    expect(resolved.styleVars).toContain('--arbah-header-ink:#FFFFFF');
    expect(resolved.pages.home.sections).toHaveLength(1);
  });

  it('computes dark header ink on light header_bg and falls back cleanly from unimplemented themes', () => {
    const res = makeThemeResolution({ theme_key: 'legacy_stub' });
    res.config.global_settings.tokens.header_bg = '#F4F5F6';
    res.config.global_settings.tokens.accent_primary = '#F59E0B';
    res.config.global_settings.branding.logo_url = 'javascript:alert(1)';

    const resolved = resolveConfiguredTheme(res);
    expect(resolved.themeKey).toBe('moto');
    expect(resolved.fellBackFromTheme).toBe('legacy_stub');
    expect(resolved.tokens.headerInk).toBe('#181816');
    expect(resolved.tokens.accentPrimaryInk).toBe('#181816');
    expect(resolved.logoUrl).toBeNull();
  });

  it('projects merchant-authored theme copy translations by stable section ID with fallback', () => {
    const res = makeThemeResolution({
      config: {
        ...makeThemeResolution().config,
        translations: {
          fr: {
            global_settings: {
              tagline: 'Pièces OEM et compétition',
              announcement: 'Livraison offerte dès 150 TND',
              search_placeholder: 'Rechercher pièces ou SKU',
              support_note: 'Support atelier lun–sam',
            },
            sections: {
              'hero-main': {
                heading: 'Pièces de précision route et piste',
                subheading: 'Stock vérifié en direct.',
                primary_cta_label: 'Voir le catalogue',
                highlights: ['Stock réel', 'SKU vérifié'],
              },
            },
          },
          ar: {
            sections: {
              'hero-main': {
                heading: 'اكتشف مجموعتنا',
              },
            },
          },
        },
      },
    });

    // Arabic request: uses AR heading, falls back to FR default for untranslated fields
    const arTheme = resolveConfiguredTheme(res, 'ar', 'fr');
    expect(arTheme.heroTitle).toBe('اكتشف مجموعتنا');
    expect(arTheme.heroSubtitle).toBe('Stock vérifié en direct.');
    expect(arTheme.heroCtaLabel).toBe('Voir le catalogue');
    expect(arTheme.tagline).toBe('Pièces OEM et compétition');
    expect(arTheme.announcement).toBe('Livraison offerte dès 150 TND');
    expect(arTheme.header.search_placeholder).toBe('Rechercher pièces ou SKU');
    expect(arTheme.footer.support_note).toBe('Support atelier lun–sam');

    // English request with English default falls back to base content unchanged
    const enTheme = resolveConfiguredTheme(res, 'en', 'en');
    expect(enTheme.heroTitle).toBe('Precision parts for street and track');
    expect(enTheme.tagline).toBe('OEM & track-tested components');

    // Reordered / missing section ID never applies translations by array index
    res.config.pages.home.sections[0]!.id = 'renamed-hero';
    const renamedTheme = resolveConfiguredTheme(res, 'ar', 'fr');
    expect(renamedTheme.heroTitle).toBe('Precision parts for street and track');
  });
});
