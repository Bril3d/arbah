import type { SupportedLocale } from '@/i18n/config';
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
  ThemeGlobalCopyTranslation,
  ThemeHeaderSettings,
  ThemeKey,
  ThemeLocaleTranslation,
  ThemeSectionCopyPatch,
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
  motion_athletic: {
    display: '"Barlow Condensed", "Space Grotesk", "Inter", system-ui, sans-serif',
    body: '"Inter", "Segoe UI", system-ui, -apple-system, sans-serif',
  },
  maison_sans: {
    display: '"DM Sans", "Plus Jakarta Sans", "Inter", system-ui, -apple-system, sans-serif',
    body: '"DM Sans", "Inter", "Segoe UI", system-ui, -apple-system, sans-serif',
  },
  atelier_serif: {
    display: '"Playfair Display", "Newsreader", Georgia, "Times New Roman", serif',
    body: '"Plus Jakarta Sans", "Inter", "Segoe UI", system-ui, -apple-system, sans-serif',
  },
  volt_geometric: {
    display: '"Plus Jakarta Sans", "Inter", system-ui, -apple-system, sans-serif',
    body: '"Inter", "Plus Jakarta Sans", "Segoe UI", system-ui, -apple-system, sans-serif',
  },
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
  soft: { control: '8px', card: '10px' },
  rounded: { control: '12px', card: '16px' },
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

function pickGlobalCopy(
  translations: Record<string, ThemeLocaleTranslation> | undefined,
  field: keyof ThemeGlobalCopyTranslation,
  locale?: SupportedLocale,
  defaultLocale?: SupportedLocale,
): string | null {
  if (!translations) return null;
  const order: Array<SupportedLocale | undefined> = [locale, defaultLocale];
  for (const loc of order) {
    if (!loc) continue;
    const raw = translations[loc]?.global_settings?.[field];
    if (typeof raw === 'string' && raw.trim().length > 0) {
      return raw.trim();
    }
  }
  return null;
}

function applySectionCopyTranslations(
  sections: SanitizedPageSection[],
  translations: Record<string, ThemeLocaleTranslation> | undefined,
  locale?: SupportedLocale,
  defaultLocale?: SupportedLocale,
): SanitizedPageSection[] {
  if (!translations || (!locale && !defaultLocale)) {
    return sections;
  }

  const pickField = (
    sectionId: string,
    field: Exclude<keyof ThemeSectionCopyPatch, 'highlights'>,
  ): string | null => {
    const order: Array<SupportedLocale | undefined> = [locale, defaultLocale];
    for (const loc of order) {
      if (!loc) continue;
      const val = translations[loc]?.sections?.[sectionId]?.[field];
      if (typeof val === 'string' && val.trim().length > 0) {
        return val.trim();
      }
    }
    return null;
  };

  const pickHighlights = (sectionId: string): string[] | null => {
    const order: Array<SupportedLocale | undefined> = [locale, defaultLocale];
    for (const loc of order) {
      if (!loc) continue;
      const arr = translations[loc]?.sections?.[sectionId]?.highlights;
      if (Array.isArray(arr) && arr.length > 0) {
        const clean = arr
          .filter((item): item is string => typeof item === 'string')
          .map((item) => sanitizeSingleLineText(item, '', 60))
          .filter((item) => item.length > 0)
          .slice(0, 4);
        if (clean.length > 0) return clean;
      }
    }
    return null;
  };

  const pickCallouts = (sectionId: string): Array<{ label?: string; value?: string }> | null => {
    const order: Array<SupportedLocale | undefined> = [locale, defaultLocale];
    for (const loc of order) {
      if (!loc) continue;
      const arr = translations[loc]?.sections?.[sectionId]?.callouts;
      if (Array.isArray(arr) && arr.length > 0) {
        return arr.slice(0, 3);
      }
    }
    return null;
  };

  const pickFeatureItems = (sectionId: string): Array<{ title?: string; description?: string }> | null => {
    const order: Array<SupportedLocale | undefined> = [locale, defaultLocale];
    for (const loc of order) {
      if (!loc) continue;
      const arr = translations[loc]?.sections?.[sectionId]?.items;
      if (Array.isArray(arr) && arr.length > 0) {
        return arr.slice(0, 4);
      }
    }
    return null;
  };

  return sections.map((sec) => {
    const id = sec.id;
    switch (sec.type) {
      case 'hero_showcase': {
        const heading = pickField(id, 'heading');
        const subheading = pickField(id, 'subheading');
        const primaryLabel = pickField(id, 'primary_cta_label');
        const secondaryLabel = pickField(id, 'secondary_cta_label');
        const imageAlt = pickField(id, 'image_alt');
        const highlights = pickHighlights(id);
        return {
          ...sec,
          settings: {
            ...sec.settings,
            heading: heading ? sanitizeText(heading, sec.settings.heading, 120) : sec.settings.heading,
            subheading: subheading ? sanitizeText(subheading, sec.settings.subheading, 280) : sec.settings.subheading,
            primary_cta_label: primaryLabel
              ? sanitizeText(primaryLabel, sec.settings.primary_cta_label, 40)
              : sec.settings.primary_cta_label,
            secondary_cta_label: secondaryLabel
              ? sanitizeText(secondaryLabel, sec.settings.secondary_cta_label ?? '', 40)
              : sec.settings.secondary_cta_label,
            image_alt: imageAlt ? sanitizeText(imageAlt, sec.settings.image_alt, 160) : sec.settings.image_alt,
            highlights: highlights ?? sec.settings.highlights,
          },
        };
      }
      case 'category_grid': {
        const heading = pickField(id, 'heading');
        const subheading = pickField(id, 'subheading');
        return {
          ...sec,
          settings: {
            ...sec.settings,
            heading: heading ? sanitizeText(heading, sec.settings.heading, 120) : sec.settings.heading,
            subheading: subheading ? sanitizeText(subheading, sec.settings.subheading, 280) : sec.settings.subheading,
          },
        };
      }
      case 'featured_products': {
        const heading = pickField(id, 'heading');
        const subheading = pickField(id, 'subheading');
        return {
          ...sec,
          settings: {
            ...sec.settings,
            heading: heading ? sanitizeText(heading, sec.settings.heading, 120) : sec.settings.heading,
            subheading: subheading ? sanitizeText(subheading, sec.settings.subheading, 280) : sec.settings.subheading,
          },
        };
      }
      case 'promo_banner': {
        const label = pickField(id, 'label');
        const title = pickField(id, 'title');
        const description = pickField(id, 'description');
        const ctaLabel = pickField(id, 'cta_label');
        return {
          ...sec,
          settings: {
            ...sec.settings,
            label: label ? sanitizeText(label, sec.settings.label ?? '', 40) : sec.settings.label,
            title: title ? sanitizeText(title, sec.settings.title, 120) : sec.settings.title,
            description: description
              ? sanitizeMultiLineText(description, sec.settings.description, 280)
              : sec.settings.description,
            cta_label: ctaLabel ? sanitizeText(ctaLabel, sec.settings.cta_label, 40) : sec.settings.cta_label,
          },
        };
      }
      case 'brand_story': {
        const heading = pickField(id, 'heading');
        const body = pickField(id, 'body');
        const imageAlt = pickField(id, 'image_alt');
        const calloutPatches = pickCallouts(id);
        const callouts = calloutPatches
          ? sec.settings.callouts.map((c, idx) => {
              const patch = calloutPatches[idx];
              if (!patch) return c;
              return {
                label:
                  typeof patch.label === 'string' && patch.label.trim()
                    ? sanitizeText(patch.label, c.label, 40)
                    : c.label,
                value:
                  typeof patch.value === 'string' && patch.value.trim()
                    ? sanitizeText(patch.value, c.value, 60)
                    : c.value,
              };
            })
          : sec.settings.callouts;
        return {
          ...sec,
          settings: {
            ...sec.settings,
            heading: heading ? sanitizeText(heading, sec.settings.heading, 120) : sec.settings.heading,
            body: body ? sanitizeMultiLineText(body, sec.settings.body, 1200) : sec.settings.body,
            image_alt: imageAlt ? sanitizeText(imageAlt, sec.settings.image_alt, 160) : sec.settings.image_alt,
            callouts,
          },
        };
      }
      case 'feature_strip': {
        const heading = pickField(id, 'heading');
        const itemPatches = pickFeatureItems(id);
        const items = itemPatches
          ? sec.settings.items.map((it, idx) => {
              const patch = itemPatches[idx];
              if (!patch) return it;
              return {
                ...it,
                title:
                  typeof patch.title === 'string' && patch.title.trim()
                    ? sanitizeText(patch.title, it.title, 60)
                    : it.title,
                description:
                  typeof patch.description === 'string' && patch.description.trim()
                    ? sanitizeText(patch.description, it.description, 160)
                    : it.description,
              };
            })
          : sec.settings.items;
        return {
          ...sec,
          settings: {
            ...sec.settings,
            heading: heading ? sanitizeText(heading, sec.settings.heading ?? '', 120) : sec.settings.heading,
            items,
          },
        };
      }
      case 'faq_or_notices': {
        const heading = pickField(id, 'heading');
        return {
          ...sec,
          settings: {
            ...sec.settings,
            heading: heading ? sanitizeText(heading, sec.settings.heading ?? '', 120) : sec.settings.heading,
          },
        };
      }
      default:
        return sec;
    }
  });
}

/**
 * Resolves a structured PublicThemeResolution payload (from GET /api/v1/public/theme or /theme-preview)
 * through the compile-time theme registry, section registry, and token sanitizers.
 * Optional locale/defaultLocale apply merchant-authored theme copy translations using
 * requested locale -> store default locale -> base content fallback, keyed by stable section ID.
 */
export function resolveConfiguredTheme(
  res: PublicThemeResolution,
  locale?: SupportedLocale,
  defaultLocale?: SupportedLocale,
): StoreTheme {
  const reg = resolveThemeDefinition(res.theme_key);
  const config = (res.config ?? {}) as Partial<ThemeConfigDocument>;
  const translations = config.translations;
  const globalSettings = config.global_settings;
  const branding = globalSettings?.branding;
  const rawTokens = globalSettings?.tokens;
  const rawHeader = globalSettings?.header;
  const rawFooter = globalSettings?.footer;
  const rawSeo = globalSettings?.seo;
  const rawPages = config.pages;

  const brandName = sanitizeText(branding?.brand_name, res.store_name || 'Arbah Moto Store', 80);
  const baseTagline = sanitizeText(
    branding?.tagline,
    'OEM & aftermarket components, machines, and workshop essentials.',
    160,
  );
  const trTagline = pickGlobalCopy(translations, 'tagline', locale, defaultLocale);
  const tagline = trTagline ? sanitizeText(trTagline, baseTagline, 160) : baseTagline;
  const logoUrl = sanitizeSafeAssetUrl(branding?.logo_url);
  const baseAnnouncement = sanitizeOptionalText(branding?.announcement, 140);
  const trAnnouncement = pickGlobalCopy(translations, 'announcement', locale, defaultLocale);
  const announcement = trAnnouncement ? sanitizeOptionalText(trAnnouncement, 140) : baseAnnouncement;

  const THEME_TOKEN_DEFAULTS: Record<string, {
    bgCanvas: string; bgMuted: string; headerBg: string; textInk: string;
    textMuted: string; borderHairline: string; accentPrimary: string; accentSecondary: string;
    font: string; radius: string;
  }> = {
    moto: { bgCanvas: '#F4F5F6', bgMuted: '#E8EBEE', headerBg: '#14181F', textInk: '#14181F', textMuted: '#4A5568', borderHairline: '#D2D7DF', accentPrimary: '#C83E1D', accentSecondary: '#1E3A5F', font: 'moto_industrial', radius: 'machined' },
    pulse: { bgCanvas: '#FFFFFF', bgMuted: '#F4F4F5', headerBg: '#000000', textInk: '#000000', textMuted: '#52525B', borderHairline: '#E4E4E7', accentPrimary: '#D4F500', accentSecondary: '#000000', font: 'pulse_condensed', radius: 'flat' },
    volt: { bgCanvas: '#FFFFFF', bgMuted: '#F5F4FA', headerBg: '#FFFFFF', textInk: '#0A0A14', textMuted: '#5B5B73', borderHairline: '#E6E6F0', accentPrimary: '#5B2EFF', accentSecondary: '#0A0A14', font: 'volt_geometric', radius: 'rounded' },
    atelier: { bgCanvas: '#FDF8F9', bgMuted: '#FCECF1', headerBg: '#FFFFFF', textInk: '#2D1C22', textMuted: '#6E5860', borderHairline: '#F2DEE4', accentPrimary: '#D94B72', accentSecondary: '#58323E', font: 'atelier_serif', radius: 'rounded' },
    maison: { bgCanvas: '#FAF8F4', bgMuted: '#EFE9DF', headerBg: '#FFFFFF', textInk: '#24201B', textMuted: '#6E655A', borderHairline: '#E6DDD0', accentPrimary: '#7C5A3E', accentSecondary: '#3E463B', font: 'maison_sans', radius: 'soft' },
    motion: { bgCanvas: '#FFFFFF', bgMuted: '#F3F5F7', headerBg: '#0D1014', textInk: '#0D1014', textMuted: '#4B5563', borderHairline: '#E2E8F0', accentPrimary: '#C7F000', accentSecondary: '#0D1014', font: 'motion_athletic', radius: 'sharp' },
  };
  const dflt = THEME_TOKEN_DEFAULTS[reg.resolvedKey] ?? THEME_TOKEN_DEFAULTS['moto']!;
  const bgCanvas = sanitizeHex(rawTokens?.bg_canvas, dflt.bgCanvas);
  const bgSurface = sanitizeHex(rawTokens?.bg_surface, '#FFFFFF');
  const bgMuted = sanitizeHex(rawTokens?.bg_muted, dflt.bgMuted);
  const headerBg = sanitizeHex(rawTokens?.header_bg, dflt.headerBg);
  const headerInk = computeAccessibleInk(headerBg);
  const textInk = sanitizeHex(rawTokens?.text_ink, dflt.textInk);
  const textMuted = sanitizeHex(rawTokens?.text_muted, dflt.textMuted);
  const borderHairline = sanitizeHex(rawTokens?.border_hairline, dflt.borderHairline);
  const accentPrimary = sanitizeHex(rawTokens?.accent_primary, dflt.accentPrimary);
  const accentPrimaryInk = computeAccessibleInk(accentPrimary);
  const accentSecondary = sanitizeHex(rawTokens?.accent_secondary, dflt.accentSecondary);

  const fontKey =
    typeof rawTokens?.font_preset === 'string'
      ? rawTokens.font_preset.trim().toLowerCase()
      : dflt.font;
  const fonts = FONT_PRESETS[fontKey] ?? FONT_PRESETS[dflt.font]!;

  const radiusKey =
    typeof rawTokens?.radius_preset === 'string'
      ? rawTokens.radius_preset.trim().toLowerCase()
      : dflt.radius;
  const radii = RADIUS_PRESETS[radiusKey] ?? RADIUS_PRESETS[dflt.radius]!;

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

  const baseSearchPlaceholder = sanitizeText(
    rawHeader?.search_placeholder,
    'Search parts, SKUs, bikes, or brands',
    80,
  );
  const trSearchPlaceholder = pickGlobalCopy(translations, 'search_placeholder', locale, defaultLocale);
  const header: ThemeHeaderSettings = {
    show_search: typeof rawHeader?.show_search === 'boolean' ? rawHeader.show_search : true,
    search_placeholder: trSearchPlaceholder
      ? sanitizeText(trSearchPlaceholder, baseSearchPlaceholder, 80)
      : baseSearchPlaceholder,
    show_order_lookup:
      typeof rawHeader?.show_order_lookup === 'boolean' ? rawHeader.show_order_lookup : true,
  };

  const baseSupportNote = sanitizeMultiLineText(
    rawFooter?.support_note,
    'Workshop support Mon–Sat · Verified shipping rates at checkout',
    180,
  );
  const trSupportNote = pickGlobalCopy(translations, 'support_note', locale, defaultLocale);
  const footer: ThemeFooterSettings = {
    support_note: trSupportNote
      ? sanitizeMultiLineText(trSupportNote, baseSupportNote, 180)
      : baseSupportNote,
    show_store_meta:
      typeof rawFooter?.show_store_meta === 'boolean' ? rawFooter.show_store_meta : true,
  };

  const seoTitle = sanitizeText(rawSeo?.title, `${brandName} — Motorcycles, Parts & Gear`, 90);
  const seoDescription = sanitizeText(rawSeo?.description, tagline, 160);

  const homeSections = applySectionCopyTranslations(
    sanitizePageSections('home', rawPages?.home?.sections),
    translations,
    locale,
    defaultLocale,
  );
  const catalogSections = applySectionCopyTranslations(
    sanitizePageSections('catalog', rawPages?.catalog?.sections),
    translations,
    locale,
    defaultLocale,
  );
  const productSections = applySectionCopyTranslations(
    sanitizePageSections('product', rawPages?.product?.sections),
    translations,
    locale,
    defaultLocale,
  );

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
