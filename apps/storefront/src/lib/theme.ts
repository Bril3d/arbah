import type { PublicStoreResolution } from './types';

export interface PromoBannerConfig {
  label: string;
  title: string;
  description: string;
  ctaLabel: string;
  ctaHref: string;
}

export interface StoreTheme {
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
  tokens: {
    bgCanvas: string;
    bgSurface: string;
    bgMuted: string;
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
  };
  styleVars: string;
}

const HEX_COLOR_RE = /^#[0-9a-fA-F]{6}$/;

const FONT_PRESETS: Record<string, { display: string; body: string }> = {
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
  if (typeof val !== 'string') return fallback;
  const cleaned = val.trim().slice(0, maxLen);
  return cleaned || fallback;
}

function sanitizeOptionalText(val: unknown, maxLen = 180): string | null {
  if (typeof val !== 'string') return null;
  const cleaned = val.trim().slice(0, maxLen);
  return cleaned || null;
}

export function sanitizeSafeAssetUrl(val: unknown): string | null {
  if (typeof val !== 'string') return null;
  const trimmed = val.trim();
  if (!trimmed || trimmed.length > 512) return null;
  if (trimmed.startsWith('/')) {
    return trimmed.startsWith('//') ? null : trimmed;
  }
  try {
    const parsed = new URL(trimmed);
    if (parsed.protocol === 'https:' || parsed.protocol === 'http:') {
      return parsed.toString();
    }
    return null;
  } catch {
    return null;
  }
}

function sanitizeSafeInternalHref(val: unknown, fallback: string): string {
  if (typeof val !== 'string') return fallback;
  const trimmed = val.trim();
  if (!trimmed || !trimmed.startsWith('/') || trimmed.startsWith('//')) {
    return fallback;
  }
  return trimmed.slice(0, 200);
}

/**
 * Computes accessible foreground contrast (#FFFFFF or #181816) against an arbitrary hex accent.
 */
export function computeAccessibleInk(bgHex: string): string {
  const clean = bgHex.replace('#', '');
  const r = parseInt(clean.slice(0, 2), 16) / 255;
  const g = parseInt(clean.slice(2, 4), 16) / 255;
  const b = parseInt(clean.slice(4, 6), 16) / 255;
  const toLinear = (c: number) => (c <= 0.03928 ? c / 12.92 : Math.pow((c + 0.055) / 1.055, 2.4));
  const luminance = 0.2126 * toLinear(r) + 0.7152 * toLinear(g) + 0.0722 * toLinear(b);
  return luminance > 0.42 ? '#181816' : '#FFFFFF';
}

function getRecord(obj: Record<string, unknown>, key: string): Record<string, unknown> {
  const raw = obj[key];
  if (raw && typeof raw === 'object' && !Array.isArray(raw)) {
    return raw as Record<string, unknown>;
  }
  return {};
}

/**
 * Builds a sanitized, theme-consistent white-label token bundle from verified public store settings.
 * Missing or invalid values fall back cleanly to the default Arbah architectural showroom palette.
 */
export function resolveStoreTheme(store: PublicStoreResolution): StoreTheme {
  const settings = store.public_settings ?? {};
  const branding = getRecord(settings, 'branding');
  const palette = getRecord(settings, 'palette');
  const hero = getRecord(settings, 'hero');
  const promo = getRecord(settings, 'promo');
  const seo = getRecord(settings, 'seo');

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
  const textInk = sanitizeHex(palette['text'] ?? settings['text_color'], '#181816');
  const textMuted = sanitizeHex(palette['text_muted'] ?? settings['text_muted_color'], '#5B5A55');
  const borderHairline = sanitizeHex(palette['border'] ?? settings['border_color'], '#DEDCD6');
  const accentPrimary = sanitizeHex(
    palette['primary'] ?? settings['primary_color'] ?? settings['accent_color'],
    '#1B4332',
  );
  const accentPrimaryInk = computeAccessibleInk(accentPrimary);
  const accentSecondary = sanitizeHex(palette['secondary'] ?? settings['secondary_color'], '#9A6B2F');

  const fontKey = typeof settings['font_preset'] === 'string' ? settings['font_preset'].toLowerCase() : 'editorial';
  const fonts = FONT_PRESETS[fontKey] ?? FONT_PRESETS['editorial']!;

  const radiusKey = typeof settings['radius_preset'] === 'string' ? settings['radius_preset'].toLowerCase() : 'sharp';
  const radii = RADIUS_PRESETS[radiusKey] ?? RADIUS_PRESETS['sharp']!;

  const heroTitle = sanitizeText(
    hero['title'] ?? settings['hero_title'],
    `${brandName} — Considered essentials for daily living`,
    120,
  );
  const heroSubtitle = sanitizeText(
    hero['subtitle'] ?? settings['hero_subtitle'],
    tagline,
    240,
  );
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
      description: sanitizeText(promo['description'], 'Explore active stock and transparent store shipping rates at checkout.', 200),
      ctaLabel: sanitizeText(promo['cta_label'], 'View all items', 40),
      ctaHref: sanitizeSafeInternalHref(promo['cta_href'], '/products'),
    };
  }

  const seoTitle = sanitizeText(seo['title'], `${brandName} — Online Store`, 90);
  const seoDescription = sanitizeText(seo['description'], tagline, 160);

  const tokens = {
    bgCanvas,
    bgSurface,
    bgMuted,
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
  };

  const styleVars = [
    `--arbah-bg-canvas:${tokens.bgCanvas}`,
    `--arbah-bg-surface:${tokens.bgSurface}`,
    `--arbah-bg-muted:${tokens.bgMuted}`,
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
  ].join(';');

  return {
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
    tokens,
    styleVars,
  };
}
