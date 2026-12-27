import {
  sanitizeMultiLineText,
  sanitizeOptionalSingleLine,
  sanitizePageSections,
  sanitizeSafeInternalHref,
  sanitizeSingleLineText,
  type SanitizedPageSection,
} from './section-registry';
import { resolveThemeDefinition, type ThemeDefinition } from './theme-registry';
import type {
  CatalogPageSettings,
  ProductPageSettings,
  PublicStoreResolution,
  PublicThemeResolution,
  ThemeConfigDocument,
  ThemeFooterSettings,
  ThemeHeaderSettings,
  ThemeKey,
} from './types';

export interface PromoBannerConfig {
  label: string;
  title: string;
  description: string;
  ctaLabel: string;
  ctaHref: string;
}

export interface StoreThemeTokens {
  bgCanvas: string;
  bgSurface: string;
  bgMuted: string;
  headerBg: string;
  headerInk: string;
  textInk: string;
  textMuted: string;
  borderHairline: string;
  accentPrimary: string;
  accentPrimaryInk: string;
  accentSecondary: string;
  radiusControl: string;
  radiusCard: string;
  fontDisplay: string;
  fontBody: string;
  fontMono: string;
}

export interface StoreTheme {
  themeKey: ThemeKey;
  themeVersion: string;
  themeDefinition: ThemeDefinition;
  fellBackFromTheme: string | null;
  brandName: string;
  tagline: string;
  logoUrl: string | null;
  seoTitle: string;
  seoDescription: string;
  heroTitle: string;
  heroSubtitle: string;
  heroCtaLabel: string;
  heroCtaHref: string;
  heroImageUrl: string | null;
  announcement: string | null;
  promoBanner: PromoBannerConfig | null;
  header: ThemeHeaderSettings;
  footer: ThemeFooterSettings;
  pages: {
    home: {
      sections: SanitizedPageSection[];
    };
    catalog: {
      sections: SanitizedPageSection[];
      settings: CatalogPageSettings;
    };
    product: {
      sections: SanitizedPageSection[];
      settings: ProductPageSettings;
    };
  };
  tokens: StoreThemeTokens;
  styleVars: string;
}

const HEX_COLOR_RE = /^#[0-9a-fA-F]{6}$/;
const MONO_FONT_STACK = 'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace';

const FONT_PRESETS: Record<string, { display: string; body: string }> = {
  pulse_condensed: {
    display: '"Barlow Condensed", "Space Grotesk", "Inter", system-ui, sans-serif',
    body: '"Inter", "Segoe UI", system-ui, -apple-system, sans-serif',
  },
  moto_industrial: {
    display: '"Space Grotesk", "Inter", system-ui, -apple-system, sans-serif',
    body: '"Inter", "Segoe UI", system-ui, -apple-system, sans-serif',
  },
  moto_technical: {
    display: '"Inter", "Space Grotesk", system-ui, -apple-system, sans-serif',
    body: '"Inter", "Segoe UI", system-ui, -apple-system, sans-serif',
  },
  editorial: {
    display: '"Newsreader", Georgia, "Times New Roman", serif',
    body: '"Plus Jakarta Sans", "Segoe UI", system-ui, -apple-system, sans-serif',
  },
  modern: {
    display: '"Plus Jakarta Sans", "Segoe UI", system-ui, -apple-system, sans-serif',
    body: '"Plus Jakarta Sans", "Segoe UI", system-ui, -apple-system, sans-serif',
  },
  classic: {
    display: 'Georgia, "Times New Roman", serif',
    body: '"Segoe UI", system-ui, -apple-system, sans-serif',
  },
};

const RADIUS_PRESETS: Record<string, { control: string; card: string }> = {
  flat: { control: '0px', card: '0px' },
  machined: { control: '2px', card: '2px' },
  sharp: { control: '2px', card: '0px' },
  soft: { control: '6px', card: '4px' },
  rounded: { control: '10px', card: '8px' },
};

function sanitizeHex(val: unknown, fallback: string): string {
  if (typeof val !== 'string') return fallback;
  const trimmed = val.trim();
  return HEX_COLOR_RE.test(trimmed) ? trimmed : fallback;
}

function sanitizeText(val: unknown, fallback: string, maxLen = 160): string {
  return sanitizeSingleLineText(val, fallback, maxLen);
}

function sanitizeOptionalText(val: unknown, maxLen = 180): string | null {
  return sanitizeOptionalSingleLine(val, maxLen);
}

export function sanitizeSafeAssetUrl(val: unknown): string | null {
  if (typeof val !== 'string') return null;
  const trimmed = val.trim();
  if (!trimmed || trimmed.length > 512) return null;
  if (trimmed.startsWith('/')) {
    return trimmed.startsWith('//') || trimmed.includes('\\') ? null : trimmed;
  }
  try {
    const parsed = new URL(trimmed);
    if (
      (parsed.protocol === 'https:' || parsed.protocol === 'http:') &&
      !parsed.username &&
      !parsed.password
    ) {
      return parsed.toString();
    }
    return null;
  } catch {
    return null;
  }
}

/**
 * Computes WCAG-accessible foreground contrast (#FFFFFF or #181816) against an arbitrary 6-digit hex color.
 */
export function computeAccessibleInk(bgHex: string): string {
  const clean = HEX_COLOR_RE.test(bgHex.trim()) ? bgHex.trim().replace('#', '') : '14181F';
  const r = parseInt(clean.slice(0, 2), 16) / 255;
  const g = parseInt(clean.slice(2, 4), 16) / 255;
  const b = parseInt(clean.slice(4, 6), 16) / 255;
  const toLinear = (c: number) => (c <= 0.03928 ? c / 12.92 : Math.pow((c + 0.055) / 1.055, 2.4));
  const luminance = 0.2126 * toLinear(r) + 0.7152 * toLinear(g) + 0.0722 * toLinear(b);
  return luminance > 0.179 ? '#181816' : '#FFFFFF';
}

function getRecord(obj: Record<string, unknown>, key: string): Record<string, unknown> {
  const raw = obj[key];
  if (raw && typeof raw === 'object' && !Array.isArray(raw)) {
    return raw as Record<string, unknown>;
  }
  return {};
}

function buildStyleVars(tokens: StoreThemeTokens): string {
  return [
    `--arbah-bg-canvas:${tokens.bgCanvas}`,
    `--arbah-bg-surface:${tokens.bgSurface}`,
    `--arbah-bg-muted:${tokens.bgMuted}`,
    `--arbah-header-bg:${tokens.headerBg}`,
    `--arbah-header-ink:${tokens.headerInk}`,
    `--arbah-text-ink:${tokens.textInk}`,
    `--arbah-text-muted:${tokens.textMuted}`,
    `--arbah-border-hairline:${tokens.borderHairline}`,
    `--arbah-accent-primary:${tokens.accentPrimary}`,
    `--arbah-accent-primary-ink:${tokens.accentPrimaryInk}`,
    `--arbah-accent-secondary:${tokens.accentSecondary}`,
    `--arbah-radius-control:${tokens.radiusControl}`,
    `--arbah-radius-card:${tokens.radiusCard}`,
    `--arbah-font-display:${tokens.fontDisplay}`,
    `--arbah-font-body:${tokens.fontBody}`,
    `--arbah-font-mono:${tokens.fontMono}`,
  ].join(';');
}

function defaultHomeSections(input: {
  brandName: string;
  heroTitle: string;
  heroSubtitle: string;
  heroCtaLabel: string;
  heroCtaHref: string;
  heroImageUrl: string | null;
  promoBanner: PromoBannerConfig | null;
}): SanitizedPageSection[] {
  const sections: SanitizedPageSection[] = [
    {
      id: 'hero-main',
      type: 'hero_showcase',
      enabled: true,
      settings: {
        heading: input.heroTitle,
        subheading: input.heroSubtitle,
        primary_cta_label: input.heroCtaLabel,
        primary_cta_href: input.heroCtaHref,
        secondary_cta_label: 'Track order',
        secondary_cta_href: '/orders/lookup',
        image_url: input.heroImageUrl,
        image_alt: input.brandName,
        show_search_bar: true,
        highlights: ['Live inventory counts', 'Verified SKU lookup', 'Server-calculated shipping'],
      },
    },
    {
      id: 'categories-overview',
      type: 'category_grid',
      enabled: true,
      settings: {
        heading: 'Shop by category',
        subheading: 'Navigate active departments and replacement assemblies.',
        max_items: 6,
        layout: 'grid',
      },
    },
    {
      id: 'featured-newest',
      type: 'featured_products',
      enabled: true,
      settings: {
        heading: 'In-stock arrivals',
        subheading: 'Active inventory ready for dispatch.',
        filter: 'newest',
        category_slug: null,
        limit: 8,
        columns: 4,
      },
    },
  ];

  if (input.promoBanner) {
    sections.push({
      id: 'legacy-promo',
      type: 'promo_banner',
      enabled: true,
      settings: {
        label: input.promoBanner.label,
        title: input.promoBanner.title,
        description: input.promoBanner.description,
        cta_label: input.promoBanner.ctaLabel,
        cta_href: input.promoBanner.ctaHref,
        tone: 'accent',
      },
    });
  }

  return sections;
}

/**
 * Resolves a structured PublicThemeResolution payload (from GET /api/v1/public/theme or /theme-preview)
 * through the compile-time theme registry, section registry, and token sanitizers.
 */
export function resolveConfiguredTheme(res: PublicThemeResolution): StoreTheme {
  const reg = resolveThemeDefinition(res.theme_key);
  const config = (res.config ?? {}) as Partial<ThemeConfigDocument>;
  const globalSettings = config.global_settings;
  const branding = globalSettings?.branding;
  const rawTokens = globalSettings?.tokens;
  const rawHeader = globalSettings?.header;
  const rawFooter = globalSettings?.footer;
  const rawSeo = globalSettings?.seo;
  const rawPages = config.pages;

  const brandName = sanitizeText(branding?.brand_name, res.store_name || 'Arbah Moto Store', 80);
  const tagline = sanitizeText(
    branding?.tagline,
    'OEM & aftermarket components, machines, and workshop essentials.',
    160,
  );
  const logoUrl = sanitizeSafeAssetUrl(branding?.logo_url);
  const announcement = sanitizeOptionalText(branding?.announcement, 140);

  const isPulse = reg.resolvedKey === 'pulse';
  const bgCanvas = sanitizeHex(rawTokens?.bg_canvas, isPulse ? '#FFFFFF' : '#F4F5F6');
  const bgSurface = sanitizeHex(rawTokens?.bg_surface, '#FFFFFF');
  const bgMuted = sanitizeHex(rawTokens?.bg_muted, isPulse ? '#F4F4F5' : '#E8EBEE');
  const headerBg = sanitizeHex(rawTokens?.header_bg, isPulse ? '#000000' : '#14181F');
  const headerInk = computeAccessibleInk(headerBg);
  const textInk = sanitizeHex(rawTokens?.text_ink, isPulse ? '#000000' : '#14181F');
  const textMuted = sanitizeHex(rawTokens?.text_muted, isPulse ? '#52525B' : '#4A5568');
  const borderHairline = sanitizeHex(rawTokens?.border_hairline, isPulse ? '#E4E4E7' : '#D2D7DF');
  const accentPrimary = sanitizeHex(rawTokens?.accent_primary, isPulse ? '#D4F500' : '#C83E1D');
  const accentPrimaryInk = computeAccessibleInk(accentPrimary);
  const accentSecondary = sanitizeHex(rawTokens?.accent_secondary, isPulse ? '#000000' : '#1E3A5F');

  const fontKey =
    typeof rawTokens?.font_preset === 'string'
      ? rawTokens.font_preset.trim().toLowerCase()
      : isPulse
        ? 'pulse_condensed'
        : 'moto_industrial';
  const fonts = FONT_PRESETS[fontKey] ?? FONT_PRESETS[isPulse ? 'pulse_condensed' : 'moto_industrial']!;

  const radiusKey =
    typeof rawTokens?.radius_preset === 'string'
      ? rawTokens.radius_preset.trim().toLowerCase()
      : isPulse
        ? 'flat'
        : 'machined';
  const radii = RADIUS_PRESETS[radiusKey] ?? RADIUS_PRESETS[isPulse ? 'flat' : 'machined']!;

  const tokens: StoreThemeTokens = {
    bgCanvas,
    bgSurface,
    bgMuted,
    headerBg,
    headerInk,
    textInk,
    textMuted,
    borderHairline,
    accentPrimary,
    accentPrimaryInk,
    accentSecondary,
    radiusControl: radii.control,
    radiusCard: radii.card,
    fontDisplay: fonts.display,
    fontBody: fonts.body,
    fontMono: MONO_FONT_STACK,
  };

  const header: ThemeHeaderSettings = {
    show_search: typeof rawHeader?.show_search === 'boolean' ? rawHeader.show_search : true,
    search_placeholder: sanitizeText(
      rawHeader?.search_placeholder,
      'Search parts, SKUs, bikes, or brands',
      80,
    ),
    show_order_lookup:
      typeof rawHeader?.show_order_lookup === 'boolean' ? rawHeader.show_order_lookup : true,
  };

  const footer: ThemeFooterSettings = {
    support_note: sanitizeMultiLineText(
      rawFooter?.support_note,
      'Workshop support Mon–Sat · Verified shipping rates at checkout',
      180,
    ),
    show_store_meta:
      typeof rawFooter?.show_store_meta === 'boolean' ? rawFooter.show_store_meta : true,
  };

  const seoTitle = sanitizeText(rawSeo?.title, `${brandName} — Motorcycles, Parts & Gear`, 90);
  const seoDescription = sanitizeText(rawSeo?.description, tagline, 160);

  const homeSections = sanitizePageSections('home', rawPages?.home?.sections);
  const catalogSections = sanitizePageSections('catalog', rawPages?.catalog?.sections);
  const productSections = sanitizePageSections('product', rawPages?.product?.sections);

  const rawCatalogSettings = rawPages?.catalog?.settings;
  const catalogSettings: CatalogPageSettings = {
    grid_columns: rawCatalogSettings?.grid_columns === 3 ? 3 : 4,
    show_sku_on_cards:
      typeof rawCatalogSettings?.show_sku_on_cards === 'boolean'
        ? rawCatalogSettings.show_sku_on_cards
        : true,
    show_stock_badge:
      typeof rawCatalogSettings?.show_stock_badge === 'boolean'
        ? rawCatalogSettings.show_stock_badge
        : true,
    show_category_pills:
      typeof rawCatalogSettings?.show_category_pills === 'boolean'
        ? rawCatalogSettings.show_category_pills
        : true,
  };

  const rawProductSettings = rawPages?.product?.settings;
  const productSettings: ProductPageSettings = {
    show_specs_table:
      typeof rawProductSettings?.show_specs_table === 'boolean'
        ? rawProductSettings.show_specs_table
        : true,
    show_weight:
      typeof rawProductSettings?.show_weight === 'boolean'
        ? rawProductSettings.show_weight
        : true,
    show_compatibility_notice:
      typeof rawProductSettings?.show_compatibility_notice === 'boolean'
        ? rawProductSettings.show_compatibility_notice
        : false,
  };

  const heroSection = homeSections.find((s) => s.type === 'hero_showcase');
  const promoSection = homeSections.find((s) => s.type === 'promo_banner');

  const heroTitle =
    heroSection?.type === 'hero_showcase'
      ? heroSection.settings.heading
      : `${brandName} — Built for street, track, and workshop`;
  const heroSubtitle =
    heroSection?.type === 'hero_showcase' ? heroSection.settings.subheading : tagline;
  const heroCtaLabel =
    heroSection?.type === 'hero_showcase' ? heroSection.settings.primary_cta_label : 'Shop catalog';
  const heroCtaHref =
    heroSection?.type === 'hero_showcase' ? heroSection.settings.primary_cta_href : '/products';
  const heroImageUrl =
    heroSection?.type === 'hero_showcase' ? heroSection.settings.image_url : null;

  const promoBanner: PromoBannerConfig | null =
    promoSection?.type === 'promo_banner'
      ? {
          label: promoSection.settings.label ?? 'Store update',
          title: promoSection.settings.title,
          description: promoSection.settings.description,
          ctaLabel: promoSection.settings.cta_label,
          ctaHref: promoSection.settings.cta_href,
        }
      : null;

  return {
    themeKey: reg.resolvedKey,
    themeVersion: res.theme_version || reg.definition.version,
    themeDefinition: reg.definition,
    fellBackFromTheme: reg.fellBack ? reg.requestedKey : null,
    brandName,
    tagline,
    logoUrl,
    seoTitle,
    seoDescription,
    heroTitle,
    heroSubtitle,
    heroCtaLabel,
    heroCtaHref,
    heroImageUrl,
    announcement,
    promoBanner,
    header,
    footer,
    pages: {
      home: { sections: homeSections },
      catalog: { sections: catalogSections, settings: catalogSettings },
      product: { sections: productSections, settings: productSettings },
    },
    tokens,
    styleVars: buildStyleVars(tokens),
  };
}

/**
 * Legacy compatibility resolver reading store_settings.public when /api/v1/public/theme
 * is unavailable (e.g., older backends or existing unit/mock tests).
 */
export function resolveStoreTheme(store: PublicStoreResolution): StoreTheme {
  const settings = store.public_settings ?? {};
  const branding = getRecord(settings, 'branding');
  const palette = getRecord(settings, 'palette');
  const hero = getRecord(settings, 'hero');
  const promo = getRecord(settings, 'promo');
  const seo = getRecord(settings, 'seo');
  const reg = resolveThemeDefinition('moto');

  const brandName = sanitizeText(branding['name'] ?? settings['brand_name'], store.store_name, 80);
  const tagline = sanitizeText(
    branding['tagline'] ?? settings['tagline'],
    'Curated goods, everyday clarity, direct from our storefront.',
    140,
  );
  const logoUrl = sanitizeSafeAssetUrl(branding['logo_url'] ?? settings['logo_url']);

  const bgCanvas = sanitizeHex(palette['background'] ?? settings['background_color'], '#F8F8F6');
  const bgSurface = sanitizeHex(palette['surface'] ?? settings['surface_color'], '#FFFFFF');
  const bgMuted = sanitizeHex(palette['muted'] ?? settings['muted_color'], '#EFECE6');
  const headerBg = sanitizeHex(palette['header_bg'] ?? settings['header_bg'], '#14181F');
  const headerInk = computeAccessibleInk(headerBg);
  const textInk = sanitizeHex(palette['text'] ?? settings['text_color'], '#181816');
  const textMuted = sanitizeHex(palette['text_muted'] ?? settings['text_muted_color'], '#5B5A55');
  const borderHairline = sanitizeHex(palette['border'] ?? settings['border_color'], '#DEDCD6');
  const accentPrimary = sanitizeHex(
    palette['primary'] ?? settings['primary_color'] ?? settings['accent_color'],
    '#1B4332',
  );
  const accentPrimaryInk = computeAccessibleInk(accentPrimary);
  const accentSecondary = sanitizeHex(palette['secondary'] ?? settings['secondary_color'], '#9A6B2F');

  const fontKey =
    typeof settings['font_preset'] === 'string'
      ? settings['font_preset'].toLowerCase()
      : 'moto_industrial';
  const fonts = FONT_PRESETS[fontKey] ?? FONT_PRESETS['moto_industrial']!;

  const radiusKey =
    typeof settings['radius_preset'] === 'string' ? settings['radius_preset'].toLowerCase() : 'sharp';
  const radii = RADIUS_PRESETS[radiusKey] ?? RADIUS_PRESETS['sharp']!;

  const heroTitle = sanitizeText(
    hero['title'] ?? settings['hero_title'],
    `${brandName} — Considered essentials for daily living`,
    120,
  );
  const heroSubtitle = sanitizeText(hero['subtitle'] ?? settings['hero_subtitle'], tagline, 240);
  const heroCtaLabel = sanitizeText(hero['cta_label'], 'Browse collection', 40);
  const heroCtaHref = sanitizeSafeInternalHref(hero['cta_href'], '/products');
  const heroImageUrl = sanitizeSafeAssetUrl(hero['image_url']);

  const announcement = sanitizeOptionalText(settings['announcement'], 140);

  let promoBanner: PromoBannerConfig | null = null;
  const promoTitle = sanitizeOptionalText(promo['title'], 100);
  if (promoTitle) {
    promoBanner = {
      label: sanitizeText(promo['label'], 'Store release', 40),
      title: promoTitle,
      description: sanitizeText(
        promo['description'],
        'Explore active stock and transparent store shipping rates at checkout.',
        200,
      ),
      ctaLabel: sanitizeText(promo['cta_label'], 'View all items', 40),
      ctaHref: sanitizeSafeInternalHref(promo['cta_href'], '/products'),
    };
  }

  const seoTitle = sanitizeText(seo['title'], `${brandName} — Online Store`, 90);
  const seoDescription = sanitizeText(seo['description'], tagline, 160);

  const tokens: StoreThemeTokens = {
    bgCanvas,
    bgSurface,
    bgMuted,
    headerBg,
    headerInk,
    textInk,
    textMuted,
    borderHairline,
    accentPrimary,
    accentPrimaryInk,
    accentSecondary,
    radiusControl: radii.control,
    radiusCard: radii.card,
    fontDisplay: fonts.display,
    fontBody: fonts.body,
    fontMono: MONO_FONT_STACK,
  };

  return {
    themeKey: reg.resolvedKey,
    themeVersion: reg.definition.version,
    themeDefinition: reg.definition,
    fellBackFromTheme: null,
    brandName,
    tagline,
    logoUrl,
    seoTitle,
    seoDescription,
    heroTitle,
    heroSubtitle,
    heroCtaLabel,
    heroCtaHref,
    heroImageUrl,
    announcement,
    promoBanner,
    header: {
      show_search: true,
      search_placeholder: 'Search parts, SKUs, bikes, or brands',
      show_order_lookup: true,
    },
    footer: {
      support_note: 'Verified inventory · Server-calculated shipping and tax at checkout',
      show_store_meta: true,
    },
    pages: {
      home: {
        sections: defaultHomeSections({
          brandName,
          heroTitle,
          heroSubtitle,
          heroCtaLabel,
          heroCtaHref,
          heroImageUrl,
          promoBanner,
        }),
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
    tokens,
    styleVars: buildStyleVars(tokens),
  };
}
