import type {
  BrandStorySettings,
  CategoryGridSettings,
  FAQOrNoticesSettings,
  FeatureStripSettings,
  FeaturedProductsSettings,
  HeroShowcaseSettings,
  PageKey,
  PageSection,
  PromoBannerSettings,
  SectionType,
  ThemeConfigDocument,
  ThemeTokens,
} from './types';

export interface PalettePresetDefinition {
  key: 'paddock_light' | 'asphalt_contrast' | 'pulse_acid' | 'volt_electric' | 'atelier_blush' | 'maison_nordic' | 'motion_volt';
  label: string;
  description: string;
  tokens: Omit<ThemeTokens, 'palette_preset' | 'font_preset' | 'radius_preset'>;
}

export const PALETTE_PRESETS: PalettePresetDefinition[] = [
  {
    key: 'paddock_light',
    label: 'Paddock Light',
    description: 'Cool mineral canvas with Pitwall dark header and Signal Vermilion accent.',
    tokens: {
      bg_canvas: '#F4F5F6',
      bg_surface: '#FFFFFF',
      bg_muted: '#E8EBEE',
      header_bg: '#14181F',
      text_ink: '#14181F',
      text_muted: '#4A5568',
      border_hairline: '#D2D7DF',
      accent_primary: '#C83E1D',
      accent_secondary: '#1E3A5F',
    },
  },
  {
    key: 'asphalt_contrast',
    label: 'Asphalt Contrast',
    description: 'Higher-contrast workshop slate surfaces with deep crimson action tone.',
    tokens: {
      bg_canvas: '#ECEFF3',
      bg_surface: '#FFFFFF',
      bg_muted: '#DCE1E8',
      header_bg: '#0B0F14',
      text_ink: '#0B0F14',
      text_muted: '#374151',
      border_hairline: '#BFC7D3',
      accent_primary: '#B91C1C',
      accent_secondary: '#0F172A',
    },
  },
  {
    key: 'pulse_acid',
    label: 'Pulse Acid Lime',
    description: 'Stark void black and optic white streetwear contrast with electric acid lime accent.',
    tokens: {
      bg_canvas: '#FFFFFF',
      bg_surface: '#FFFFFF',
      bg_muted: '#F4F4F5',
      header_bg: '#000000',
      text_ink: '#000000',
      text_muted: '#52525B',
      border_hairline: '#E4E4E7',
      accent_primary: '#D4F500',
      accent_secondary: '#000000',
    },
  },
  {
    key: 'motion_volt',
    label: 'Motion Volt',
    description: 'Carbon dark obsidian with electric volt-lime accents engineered for gym equipment & athletic gear.',
    tokens: {
      bg_canvas: '#FFFFFF',
      bg_surface: '#FFFFFF',
      bg_muted: '#F3F5F7',
      header_bg: '#0D1014',
      text_ink: '#0D1014',
      text_muted: '#4B5563',
      border_hairline: '#E2E8F0',
      accent_primary: '#C7F000',
      accent_secondary: '#0D1014',
    },
  },
  {
    key: 'maison_nordic',
    label: 'Maison Nordic',
    description: 'Warm alabaster canvas, espresso ink, and natural walnut accents crafted for furniture & home living.',
    tokens: {
      bg_canvas: '#FAF8F4',
      bg_surface: '#FFFFFF',
      bg_muted: '#EFE9DF',
      header_bg: '#FFFFFF',
      text_ink: '#24201B',
      text_muted: '#6E655A',
      border_hairline: '#E6DDD0',
      accent_primary: '#7C5A3E',
      accent_secondary: '#3E463B',
    },
  },
  {
    key: 'atelier_blush',
    label: 'Atelier Blush',
    description: 'Airy blush-ivory canvas, soft rose-plum serif headings, and berry-rose actions built for cosmetics.',
    tokens: {
      bg_canvas: '#FDF8F9',
      bg_surface: '#FFFFFF',
      bg_muted: '#FCECF1',
      header_bg: '#FFFFFF',
      text_ink: '#2D1C22',
      text_muted: '#6E5860',
      border_hairline: '#F2DEE4',
      accent_primary: '#D94B72',
      accent_secondary: '#58323E',
    },
  },
  {
    key: 'volt_electric',
    label: 'Volt Electric Violet',
    description: 'Optic-white canvas, deep obsidian spotlights, and electric violet accent built for electronics.',
    tokens: {
      bg_canvas: '#FFFFFF',
      bg_surface: '#FFFFFF',
      bg_muted: '#F5F4FA',
      header_bg: '#FFFFFF',
      text_ink: '#0A0A14',
      text_muted: '#5B5B73',
      border_hairline: '#E6E6F0',
      accent_primary: '#5B2EFF',
      accent_secondary: '#0A0A14',
    },
  },
];

export const PAGE_SECTION_LIMITS: Record<PageKey, number> = {
  home: 12,
  catalog: 4,
  product: 4,
};

export const DEFAULT_ALLOWED_SECTIONS: Record<PageKey, SectionType[]> = {
  home: [
    'hero_showcase',
    'category_grid',
    'featured_products',
    'feature_strip',
    'promo_banner',
    'brand_story',
    'faq_or_notices',
  ],
  catalog: ['promo_banner', 'feature_strip', 'faq_or_notices'],
  product: ['feature_strip', 'faq_or_notices', 'promo_banner'],
};

export const SECTION_CATALOG: Record<
  SectionType,
  { label: string; description: string }
> = {
  hero_showcase: {
    label: 'Hero showcase',
    description: 'Primary storefront banner with headline, search bar, CTAs, and highlights.',
  },
  category_grid: {
    label: 'Category grid',
    description: 'Grid or rail of active product categories (auto-hides when store has none).',
  },
  featured_products: {
    label: 'Featured products',
    description: 'Live products grid filtered by newest arrivals or a specific category.',
  },
  feature_strip: {
    label: 'Workshop feature strip',
    description: '2 to 4 concise credibility items with technical icons.',
  },
  promo_banner: {
    label: 'Promotional banner',
    description: 'High-contrast callout band linking to a store collection or page.',
  },
  brand_story: {
    label: 'Brand story',
    description: 'Workshop background prose paired with optional media and key callouts.',
  },
  faq_or_notices: {
    label: 'FAQ & notices',
    description: 'Structured buyer questions, OEM verification notes, and pickup policies.',
  },
};

export const HEX_COLOR_RE = /^#[0-9a-fA-F]{6}$/;
export const SECTION_ID_RE = /^[a-z0-9][a-z0-9_-]{0,47}$/;
export const INTERNAL_HREF_RE = /^\/[a-zA-Z0-9/_?=&%-]*$/;

export function isValidHexColor(value: string): boolean {
  return HEX_COLOR_RE.test(value.trim());
}

function channelLuminance(hexPair: string): number {
  const srgb = Number.parseInt(hexPair, 16) / 255;
  return srgb <= 0.03928 ? srgb / 12.92 : Math.pow((srgb + 0.055) / 1.055, 2.4);
}

export function relativeLuminance(hex: string): number | null {
  if (!isValidHexColor(hex)) return null;
  const clean = hex.trim().slice(1);
  const r = channelLuminance(clean.slice(0, 2));
  const g = channelLuminance(clean.slice(2, 4));
  const b = channelLuminance(clean.slice(4, 6));
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

export function getContrastRatio(hexA: string, hexB: string): number | null {
  const lumA = relativeLuminance(hexA);
  const lumB = relativeLuminance(hexB);
  if (lumA === null || lumB === null) return null;
  const lighter = Math.max(lumA, lumB);
  const darker = Math.min(lumA, lumB);
  return (lighter + 0.05) / (darker + 0.05);
}

export function evaluateContrastAgainstInk(
  bgHex: string,
  darkInkHex: string,
): { ratio: number; inkHex: string; passesAA: boolean } | null {
  if (!isValidHexColor(bgHex)) return null;
  const whiteRatio = getContrastRatio(bgHex, '#FFFFFF') ?? 1;
  const safeDark = isValidHexColor(darkInkHex) ? darkInkHex : '#14181F';
  const darkRatio = getContrastRatio(bgHex, safeDark) ?? 1;
  if (whiteRatio >= darkRatio) {
    return { ratio: whiteRatio, inkHex: '#FFFFFF', passesAA: whiteRatio >= 4.5 };
  }
  return { ratio: darkRatio, inkHex: safeDark, passesAA: darkRatio >= 4.5 };
}

const PUBLIC_MEDIA_PATH_RE = /^\/api\/v1\/public\/media\/[0-9a-fA-F-]{36}(?:\?variant=(?:thumbnail|small|medium|large|xlarge))?$/;
const STARTER_ASSET_PATH_RE = /^\/images\/starter\/[a-z0-9][a-z0-9-]{0,48}\.webp$/;

export function isValidAssetUrl(raw: string): boolean {
  const trimmed = raw.trim();
  if (!trimmed || trimmed.length > 512) return false;
  if (trimmed.startsWith('//')) return false;
  if (/[\s\u0000-\u001F\u007F]/.test(trimmed)) return false;
  if (PUBLIC_MEDIA_PATH_RE.test(trimmed) || STARTER_ASSET_PATH_RE.test(trimmed)) return true;
  try {
    const parsed = new URL(trimmed);
    if (parsed.protocol !== 'https:' && parsed.protocol !== 'http:') return false;
    if (parsed.username || parsed.password) return false;
    if (!parsed.hostname) return false;
    return true;
  } catch {
    return false;
  }
}

export function isValidInternalHref(raw: string): boolean {
  const trimmed = raw.trim();
  if (!trimmed || trimmed.length > 200) return false;
  if (trimmed.startsWith('//')) return false;
  return INTERNAL_HREF_RE.test(trimmed);
}

export function hasControlChars(raw: string): boolean {
  return /[\u0000-\u0008\u000B\u000C\u000E-\u001F\u007F]/.test(raw);
}

export function createDefaultSection(type: SectionType, existingIds: string[]): PageSection {
  const baseId = type.replace(/_/g, '-');
  let candidate = `${baseId}-1`;
  let counter = 1;
  const existingSet = new Set(existingIds);
  while (existingSet.has(candidate)) {
    counter += 1;
    candidate = `${baseId}-${counter}`;
  }

  switch (type) {
    case 'hero_showcase': {
      const settings: HeroShowcaseSettings = {
        heading: 'Precision machines, parts, and riding equipment',
        subheading: 'Browse verified inventory with real-time availability and SKU lookup.',
        primary_cta_label: 'Shop catalog',
        primary_cta_href: '/products',
        secondary_cta_label: 'Track order',
        secondary_cta_href: '/orders/lookup',
        image_url: null,
        image_alt: '',
        show_search_bar: true,
        highlights: ['Live inventory counts', 'Verified SKU lookup'],
      };
      return { id: candidate, type, enabled: true, settings: { ...settings } };
    }
    case 'category_grid': {
      const settings: CategoryGridSettings = {
        heading: 'Shop by category',
        subheading: 'Explore machines, maintenance hardware, and riding gear.',
        max_items: 6,
        layout: 'grid',
      };
      return { id: candidate, type, enabled: true, settings: { ...settings } };
    }
    case 'featured_products': {
      const settings: FeaturedProductsSettings = {
        heading: 'Featured stock',
        subheading: 'Recently updated products ready for dispatch.',
        filter: 'newest',
        category_slug: '',
        limit: 8,
        columns: 4,
      };
      return { id: candidate, type, enabled: true, settings: { ...settings } };
    }
    case 'feature_strip': {
      const settings: FeatureStripSettings = {
        heading: 'Workshop standards',
        items: [
          {
            title: 'Verified SKU stock',
            description: 'Quantities update directly from store inventory.',
            icon: 'check',
          },
          {
            title: 'Workshop support',
            description: 'Direct assistance for part specifications and orders.',
            icon: 'wrench',
          },
        ],
      };
      return { id: candidate, type, enabled: true, settings: { ...settings } };
    }
    case 'promo_banner': {
      const settings: PromoBannerSettings = {
        label: 'Catalog highlight',
        title: 'Inspect all in-stock hardware and riding gear',
        description: 'Filter by category, price, or exact part number.',
        cta_label: 'Browse catalog',
        cta_href: '/products',
        tone: 'dark',
      };
      return { id: candidate, type, enabled: true, settings: { ...settings } };
    }
    case 'brand_story': {
      const settings: BrandStorySettings = {
        heading: 'Built for riders and workshops',
        body: 'We supply inspected motorcycles, OEM replacement hardware, and workshop-grade tools backed by transparent pricing and inventory.',
        image_url: null,
        image_alt: '',
        callouts: [
          { label: 'Fulfillment', value: 'Server-verified rates' },
          { label: 'Catalog', value: 'OEM & aftermarket' },
        ],
      };
      return { id: candidate, type, enabled: true, settings: { ...settings } };
    }
    case 'faq_or_notices': {
      const settings: FAQOrNoticesSettings = {
        heading: 'Ordering & workshop notices',
        items: [
          {
            question: 'How do I verify part compatibility?',
            answer: 'Match the listed OEM/manufacturer SKU or contact our workshop team before ordering.',
          },
        ],
      };
      return { id: candidate, type, enabled: true, settings: { ...settings } };
    }
  }
}

export interface ValidationIssue {
  path: string;
  message: string;
}

export function validateThemeConfig(
  config: ThemeConfigDocument,
  allowedSections: Record<PageKey, SectionType[]> = DEFAULT_ALLOWED_SECTIONS,
): ValidationIssue[] {
  const issues: ValidationIssue[] = [];
  const { branding, tokens, header, footer, seo } = config.global_settings;

  if (!branding.brand_name.trim()) {
    issues.push({ path: 'global_settings.branding.brand_name', message: 'Brand name is required.' });
  } else if (branding.brand_name.trim().length > 80 || hasControlChars(branding.brand_name)) {
    issues.push({ path: 'global_settings.branding.brand_name', message: 'Brand name must be 1–80 valid characters.' });
  }

  if (branding.tagline.trim().length > 160 || hasControlChars(branding.tagline)) {
    issues.push({ path: 'global_settings.branding.tagline', message: 'Tagline must be at most 160 characters.' });
  }

  if (branding.announcement && (branding.announcement.trim().length > 140 || hasControlChars(branding.announcement))) {
    issues.push({ path: 'global_settings.branding.announcement', message: 'Announcement must be at most 140 characters.' });
  }

  if (branding.logo_url && branding.logo_url.trim() && !isValidAssetUrl(branding.logo_url)) {
    issues.push({
      path: 'global_settings.branding.logo_url',
      message: 'Logo URL must be a valid https:// or http:// URL without whitespace or credentials.',
    });
  }

  if (header.search_placeholder.trim().length > 80) {
    issues.push({ path: 'global_settings.header.search_placeholder', message: 'Search placeholder must be <= 80 characters.' });
  }
  if (footer.support_note.trim().length > 200) {
    issues.push({ path: 'global_settings.footer.support_note', message: 'Support note must be <= 200 characters.' });
  }
  if (seo.title.trim().length > 90) {
    issues.push({ path: 'global_settings.seo.title', message: 'SEO title must be <= 90 characters.' });
  }
  if (seo.description.trim().length > 160) {
    issues.push({ path: 'global_settings.seo.description', message: 'SEO description must be <= 160 characters.' });
  }

  const colorFields: Array<[keyof ThemeTokens, string]> = [
    ['bg_canvas', 'Canvas background'],
    ['bg_surface', 'Surface background'],
    ['bg_muted', 'Muted background'],
    ['header_bg', 'Header background'],
    ['text_ink', 'Primary ink'],
    ['text_muted', 'Muted ink'],
    ['border_hairline', 'Border hairline'],
    ['accent_primary', 'Primary accent'],
    ['accent_secondary', 'Secondary accent'],
  ];

  for (const [key, label] of colorFields) {
    const val = String(tokens[key] ?? '');
    if (!isValidHexColor(val)) {
      issues.push({
        path: `global_settings.tokens.${key}`,
        message: `${label} must be a valid 6-digit hex color (#RRGGBB).`,
      });
    }
  }

  const pages: Array<[PageKey, PageSection[]]> = [
    ['home', config.pages.home.sections],
    ['catalog', config.pages.catalog.sections],
    ['product', config.pages.product.sections],
  ];

  for (const [pageKey, sections] of pages) {
    const maxCount = PAGE_SECTION_LIMITS[pageKey];
    if (sections.length > maxCount) {
      issues.push({
        path: `pages.${pageKey}.sections`,
        message: `${pageKey} page allows at most ${maxCount} sections.`,
      });
    }
    const allowed = new Set(allowedSections[pageKey] ?? DEFAULT_ALLOWED_SECTIONS[pageKey]);
    const seenIds = new Set<string>();

    sections.forEach((sec, idx) => {
      const prefix = `pages.${pageKey}.sections.${idx}`;
      if (!SECTION_ID_RE.test(sec.id)) {
        issues.push({ path: `${prefix}.id`, message: `Section ID "${sec.id}" is invalid.` });
      }
      if (seenIds.has(sec.id)) {
        issues.push({ path: `${prefix}.id`, message: `Duplicate section ID "${sec.id}" on ${pageKey}.` });
      }
      seenIds.add(sec.id);

      if (!allowed.has(sec.type)) {
        issues.push({
          path: `${prefix}.type`,
          message: `Section type "${sec.type}" is not allowed on ${pageKey} page.`,
        });
      }

      issues.push(...validateSectionSettings(sec, prefix));
    });
  }

  // Serialized payload size bound (64 KiB)
  const serializedBytes = new TextEncoder().encode(JSON.stringify(config)).length;
  if (serializedBytes > 65536) {
    issues.push({
      path: 'config',
      message: `Configuration payload (${serializedBytes} bytes) exceeds 64 KiB limit.`,
    });
  }

  return issues;
}

export function validateSectionSettings(sec: PageSection, prefix = `section.${sec.id}`): ValidationIssue[] {
  const issues: ValidationIssue[] = [];
  const s = sec.settings ?? {};

  switch (sec.type) {
    case 'hero_showcase': {
      const heading = typeof s.heading === 'string' ? s.heading.trim() : '';
      const subheading = typeof s.subheading === 'string' ? s.subheading.trim() : '';
      const primaryLabel = typeof s.primary_cta_label === 'string' ? s.primary_cta_label.trim() : '';
      const primaryHref = typeof s.primary_cta_href === 'string' ? s.primary_cta_href.trim() : '';
      const secondaryLabel = typeof s.secondary_cta_label === 'string' ? s.secondary_cta_label.trim() : '';
      const secondaryHref = typeof s.secondary_cta_href === 'string' ? s.secondary_cta_href.trim() : '';
      const imageUrl = typeof s.image_url === 'string' ? s.image_url.trim() : '';
      const imageAlt = typeof s.image_alt === 'string' ? s.image_alt.trim() : '';
      const highlights = Array.isArray(s.highlights) ? s.highlights : [];

      if (!heading || heading.length > 120) {
        issues.push({ path: `${prefix}.heading`, message: 'Hero heading is required (1–120 chars).' });
      }
      if (subheading.length > 280) {
        issues.push({ path: `${prefix}.subheading`, message: 'Hero subheading must be <= 280 chars.' });
      }
      if (primaryLabel.length > 40) {
        issues.push({ path: `${prefix}.primary_cta_label`, message: 'Primary CTA label must be <= 40 chars.' });
      }
      if (primaryHref && !isValidInternalHref(primaryHref)) {
        issues.push({ path: `${prefix}.primary_cta_href`, message: 'Primary CTA path must be a safe internal path starting with /.' });
      }
      if (primaryLabel && !primaryHref) {
        issues.push({ path: `${prefix}.primary_cta_href`, message: 'Primary CTA path is required when label is set.' });
      }
      if (secondaryLabel.length > 40) {
        issues.push({ path: `${prefix}.secondary_cta_label`, message: 'Secondary CTA label must be <= 40 chars.' });
      }
      if (secondaryHref && !isValidInternalHref(secondaryHref)) {
        issues.push({ path: `${prefix}.secondary_cta_href`, message: 'Secondary CTA path must be a safe internal path starting with /.' });
      }
      if (imageUrl && !isValidAssetUrl(imageUrl)) {
        issues.push({ path: `${prefix}.image_url`, message: 'Hero image URL must be a valid https:// or http:// URL.' });
      }
      if (imageAlt.length > 160) {
        issues.push({ path: `${prefix}.image_alt`, message: 'Image alt text must be <= 160 chars.' });
      }
      if (highlights.length > 4) {
        issues.push({ path: `${prefix}.highlights`, message: 'Hero highlights allow at most 4 items.' });
      }
      highlights.forEach((h, i) => {
        if (typeof h !== 'string' || !h.trim() || h.trim().length > 60) {
          issues.push({ path: `${prefix}.highlights.${i}`, message: `Highlight #${i + 1} must be 1–60 chars.` });
        }
      });
      break;
    }
    case 'category_grid': {
      const heading = typeof s.heading === 'string' ? s.heading.trim() : '';
      const subheading = typeof s.subheading === 'string' ? s.subheading.trim() : '';
      const maxItems = Number(s.max_items);
      if (!heading || heading.length > 120) {
        issues.push({ path: `${prefix}.heading`, message: 'Category grid heading is required (1–120 chars).' });
      }
      if (subheading.length > 280) {
        issues.push({ path: `${prefix}.subheading`, message: 'Subheading must be <= 280 chars.' });
      }
      if (!Number.isInteger(maxItems) || maxItems < 3 || maxItems > 12) {
        issues.push({ path: `${prefix}.max_items`, message: 'Max items must be an integer between 3 and 12.' });
      }
      break;
    }
    case 'featured_products': {
      const heading = typeof s.heading === 'string' ? s.heading.trim() : '';
      const subheading = typeof s.subheading === 'string' ? s.subheading.trim() : '';
      const filter = s.filter === 'category' ? 'category' : 'newest';
      const categorySlug = typeof s.category_slug === 'string' ? s.category_slug.trim() : '';
      const limit = Number(s.limit);
      if (!heading || heading.length > 120) {
        issues.push({ path: `${prefix}.heading`, message: 'Featured products heading is required (1–120 chars).' });
      }
      if (subheading.length > 280) {
        issues.push({ path: `${prefix}.subheading`, message: 'Subheading must be <= 280 chars.' });
      }
      if (filter === 'category' && !categorySlug) {
        issues.push({ path: `${prefix}.category_slug`, message: 'Select a category when filtering by category.' });
      }
      if (!Number.isInteger(limit) || limit < 2 || limit > 12) {
        issues.push({ path: `${prefix}.limit`, message: 'Product limit must be between 2 and 12.' });
      }
      break;
    }
    case 'feature_strip': {
      const heading = typeof s.heading === 'string' ? s.heading.trim() : '';
      const items = Array.isArray(s.items) ? s.items : [];
      if (heading.length > 120) {
        issues.push({ path: `${prefix}.heading`, message: 'Heading must be <= 120 chars.' });
      }
      if (items.length < 2 || items.length > 4) {
        issues.push({ path: `${prefix}.items`, message: 'Feature strip requires between 2 and 4 items.' });
      }
      items.forEach((rawItem, i) => {
        const item = (rawItem ?? {}) as Record<string, unknown>;
        const title = typeof item.title === 'string' ? item.title.trim() : '';
        const desc = typeof item.description === 'string' ? item.description.trim() : '';
        if (!title || title.length > 60) {
          issues.push({ path: `${prefix}.items.${i}.title`, message: `Item #${i + 1} title is required (1–60 chars).` });
        }
        if (desc.length > 160) {
          issues.push({ path: `${prefix}.items.${i}.description`, message: `Item #${i + 1} description must be <= 160 chars.` });
        }
      });
      break;
    }
    case 'promo_banner': {
      const label = typeof s.label === 'string' ? s.label.trim() : '';
      const title = typeof s.title === 'string' ? s.title.trim() : '';
      const desc = typeof s.description === 'string' ? s.description.trim() : '';
      const ctaLabel = typeof s.cta_label === 'string' ? s.cta_label.trim() : '';
      const ctaHref = typeof s.cta_href === 'string' ? s.cta_href.trim() : '';
      if (label.length > 40) {
        issues.push({ path: `${prefix}.label`, message: 'Label must be <= 40 chars.' });
      }
      if (!title || title.length > 120) {
        issues.push({ path: `${prefix}.title`, message: 'Promo banner title is required (1–120 chars).' });
      }
      if (desc.length > 280) {
        issues.push({ path: `${prefix}.description`, message: 'Promo description must be <= 280 chars.' });
      }
      if (ctaLabel.length > 40) {
        issues.push({ path: `${prefix}.cta_label`, message: 'CTA label must be <= 40 chars.' });
      }
      if (ctaHref && !isValidInternalHref(ctaHref)) {
        issues.push({ path: `${prefix}.cta_href`, message: 'CTA path must be a safe internal path starting with /.' });
      }
      if (ctaLabel && !ctaHref) {
        issues.push({ path: `${prefix}.cta_href`, message: 'CTA path is required when CTA label is set.' });
      }
      break;
    }
    case 'brand_story': {
      const heading = typeof s.heading === 'string' ? s.heading.trim() : '';
      const body = typeof s.body === 'string' ? s.body.trim() : '';
      const imageUrl = typeof s.image_url === 'string' ? s.image_url.trim() : '';
      const imageAlt = typeof s.image_alt === 'string' ? s.image_alt.trim() : '';
      const callouts = Array.isArray(s.callouts) ? s.callouts : [];
      if (!heading || heading.length > 120) {
        issues.push({ path: `${prefix}.heading`, message: 'Brand story heading is required (1–120 chars).' });
      }
      if (!body || body.length > 1200) {
        issues.push({ path: `${prefix}.body`, message: 'Brand story body is required (1–1200 chars).' });
      }
      if (imageUrl && !isValidAssetUrl(imageUrl)) {
        issues.push({ path: `${prefix}.image_url`, message: 'Image URL must be a valid https:// or http:// URL.' });
      }
      if (imageAlt.length > 160) {
        issues.push({ path: `${prefix}.image_alt`, message: 'Image alt text must be <= 160 chars.' });
      }
      if (callouts.length > 3) {
        issues.push({ path: `${prefix}.callouts`, message: 'Brand story allows at most 3 callouts.' });
      }
      callouts.forEach((rawC, i) => {
        const c = (rawC ?? {}) as Record<string, unknown>;
        const lbl = typeof c.label === 'string' ? c.label.trim() : '';
        const val = typeof c.value === 'string' ? c.value.trim() : '';
        if (!lbl || lbl.length > 40 || !val || val.length > 60) {
          issues.push({
            path: `${prefix}.callouts.${i}`,
            message: `Callout #${i + 1} requires label (<= 40) and value (<= 60).`,
          });
        }
      });
      break;
    }
    case 'faq_or_notices': {
      const heading = typeof s.heading === 'string' ? s.heading.trim() : '';
      const items = Array.isArray(s.items) ? s.items : [];
      if (!heading || heading.length > 120) {
        issues.push({ path: `${prefix}.heading`, message: 'FAQ heading is required (1–120 chars).' });
      }
      if (items.length < 1 || items.length > 6) {
        issues.push({ path: `${prefix}.items`, message: 'FAQ & notices requires between 1 and 6 items.' });
      }
      items.forEach((rawItem, i) => {
        const item = (rawItem ?? {}) as Record<string, unknown>;
        const q = typeof item.question === 'string' ? item.question.trim() : '';
        const a = typeof item.answer === 'string' ? item.answer.trim() : '';
        if (!q || q.length > 120 || !a || a.length > 400) {
          issues.push({
            path: `${prefix}.items.${i}`,
            message: `FAQ #${i + 1} requires question (<= 120) and answer (<= 400).`,
          });
        }
      });
      break;
    }
  }

  return issues;
}

export function buildPreviewOrigin(domain: string): string {
  const configured = import.meta.env.VITE_STOREFRONT_PREVIEW_ORIGIN;
  if (typeof configured === 'string' && configured.trim()) {
    return configured.trim().replace(/\/+$/, '');
  }
  const cleanDomain = domain.trim().replace(/^https?:\/\//i, '').replace(/\/+$/, '');
  const isHttps = typeof window !== 'undefined' && window.location.protocol === 'https:';
  if (isHttps) {
    return `https://${cleanDomain}`;
  }
  // Local/dev HTTP default matches Astro storefront dev port 4321
  if (cleanDomain.includes(':')) {
    return `http://${cleanDomain}`;
  }
  return `http://${cleanDomain}:4321`;
}

export function buildPreviewUrl(domain: string, exchangeCode: string): string {
  const origin = buildPreviewOrigin(domain);
  return `${origin}/preview/enter?code=${encodeURIComponent(exchangeCode)}`;
}
