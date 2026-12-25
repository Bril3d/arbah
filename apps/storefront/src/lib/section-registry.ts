import type { PageKey, SectionType } from './types';

export type FeatureIconKey = 'wrench' | 'shield' | 'truck' | 'gauge' | 'check';
export type PromoTone = 'accent' | 'dark' | 'surface';

export interface HeroShowcaseSettings {
  heading: string;
  subheading: string;
  primary_cta_label: string;
  primary_cta_href: string;
  secondary_cta_label: string | null;
  secondary_cta_href: string | null;
  image_url: string | null;
  image_alt: string;
  show_search_bar: boolean;
  highlights: string[];
}

export interface CategoryGridSettings {
  heading: string;
  subheading: string;
  max_items: number;
  layout: 'grid' | 'rail';
}

export interface FeaturedProductsSettings {
  heading: string;
  subheading: string;
  filter: 'newest' | 'category';
  category_slug: string | null;
  limit: number;
  columns: 3 | 4;
}

export interface FeatureStripItem {
  title: string;
  description: string;
  icon: FeatureIconKey;
}

export interface FeatureStripSettings {
  heading: string | null;
  items: FeatureStripItem[];
}

export interface PromoBannerSettings {
  label: string | null;
  title: string;
  description: string;
  cta_label: string;
  cta_href: string;
  tone: PromoTone;
}

export interface BrandStoryCallout {
  label: string;
  value: string;
}

export interface BrandStorySettings {
  heading: string;
  body: string;
  paragraphs: string[];
  image_url: string | null;
  image_alt: string;
  callouts: BrandStoryCallout[];
}

export interface FaqOrNoticeItem {
  question: string;
  answer: string;
}

export interface FaqOrNoticesSettings {
  heading: string;
  items: FaqOrNoticeItem[];
}

export type SanitizedPageSection =
  | { id: string; type: 'hero_showcase'; enabled: boolean; settings: HeroShowcaseSettings }
  | { id: string; type: 'category_grid'; enabled: boolean; settings: CategoryGridSettings }
  | { id: string; type: 'featured_products'; enabled: boolean; settings: FeaturedProductsSettings }
  | { id: string; type: 'feature_strip'; enabled: boolean; settings: FeatureStripSettings }
  | { id: string; type: 'promo_banner'; enabled: boolean; settings: PromoBannerSettings }
  | { id: string; type: 'brand_story'; enabled: boolean; settings: BrandStorySettings }
  | { id: string; type: 'faq_or_notices'; enabled: boolean; settings: FaqOrNoticesSettings };

export const SECTION_PAGE_ALLOWLIST: Readonly<Record<PageKey, readonly SectionType[]>> = {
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

export const PAGE_MAX_SECTIONS: Readonly<Record<PageKey, number>> = {
  home: 12,
  catalog: 4,
  product: 4,
};

const SECTION_ID_RE = /^[a-z0-9][a-z0-9_-]{0,47}$/;
const INTERNAL_HREF_RE = /^\/[a-zA-Z0-9/_?=&%-]*$/;
const CATEGORY_SLUG_RE = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;
const FEATURE_ICONS = new Set<FeatureIconKey>(['wrench', 'shield', 'truck', 'gauge', 'check']);
const PROMO_TONES = new Set<PromoTone>(['accent', 'dark', 'surface']);

// eslint-disable-next-line no-control-regex
const SINGLE_LINE_CTRL_RE = /[\u0000-\u001F\u007F]/g;
// eslint-disable-next-line no-control-regex
const MULTI_LINE_CTRL_RE = /[\u0000-\u0008\u000B\u000C\u000E-\u001F\u007F]/g;

export function sanitizeSingleLineText(val: unknown, fallback: string, maxLen: number): string {
  if (typeof val !== 'string') return fallback;
  const cleaned = val.replace(SINGLE_LINE_CTRL_RE, ' ').trim().slice(0, maxLen).trim();
  return cleaned || fallback;
}

export function sanitizeOptionalSingleLine(val: unknown, maxLen: number): string | null {
  if (typeof val !== 'string') return null;
  const cleaned = val.replace(SINGLE_LINE_CTRL_RE, ' ').trim().slice(0, maxLen).trim();
  return cleaned || null;
}

export function sanitizeMultiLineText(val: unknown, fallback: string, maxLen: number): string {
  if (typeof val !== 'string') return fallback;
  const cleaned = val
    .replace(/\r\n/g, '\n')
    .replace(MULTI_LINE_CTRL_RE, '')
    .trim()
    .slice(0, maxLen)
    .trim();
  return cleaned || fallback;
}

export function sanitizeSafeSectionAssetUrl(val: unknown): string | null {
  if (typeof val !== 'string') return null;
  const trimmed = val.trim();
  if (!trimmed || trimmed.length > 512 || SINGLE_LINE_CTRL_RE.test(trimmed)) return null;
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

export function sanitizeSafeInternalHref(val: unknown, fallback: string): string {
  if (typeof val !== 'string') return fallback;
  const trimmed = val.trim();
  if (
    !trimmed ||
    trimmed.length > 200 ||
    !trimmed.startsWith('/') ||
    trimmed.startsWith('//') ||
    !INTERNAL_HREF_RE.test(trimmed)
  ) {
    return fallback;
  }
  return trimmed;
}

function asRecord(val: unknown): Record<string, unknown> {
  if (val && typeof val === 'object' && !Array.isArray(val)) {
    return val as Record<string, unknown>;
  }
  return {};
}

function clampInt(val: unknown, min: number, max: number, fallback: number): number {
  if (typeof val !== 'number' || !Number.isFinite(val)) return fallback;
  const rounded = Math.trunc(val);
  if (rounded < min) return min;
  if (rounded > max) return max;
  return rounded;
}

function sanitizeHeroShowcase(settings: Record<string, unknown>): HeroShowcaseSettings | null {
  const heading = sanitizeOptionalSingleLine(settings['heading'], 120);
  if (!heading) return null;

  const secondaryLabel = sanitizeOptionalSingleLine(settings['secondary_cta_label'], 40);
  const secondaryHref = secondaryLabel
    ? sanitizeSafeInternalHref(settings['secondary_cta_href'], '/orders/lookup')
    : null;

  const rawHighlights = Array.isArray(settings['highlights']) ? settings['highlights'] : [];
  const highlights: string[] = [];
  for (const h of rawHighlights) {
    if (highlights.length >= 4) break;
    const clean = sanitizeOptionalSingleLine(h, 60);
    if (clean) highlights.push(clean);
  }

  return {
    heading,
    subheading: sanitizeSingleLineText(settings['subheading'], '', 280),
    primary_cta_label: sanitizeSingleLineText(settings['primary_cta_label'], 'Shop catalog', 40),
    primary_cta_href: sanitizeSafeInternalHref(settings['primary_cta_href'], '/products'),
    secondary_cta_label: secondaryLabel,
    secondary_cta_href: secondaryHref,
    image_url: sanitizeSafeSectionAssetUrl(settings['image_url']),
    image_alt: sanitizeSingleLineText(settings['image_alt'], '', 160),
    show_search_bar: typeof settings['show_search_bar'] === 'boolean' ? settings['show_search_bar'] : true,
    highlights,
  };
}

function sanitizeCategoryGrid(settings: Record<string, unknown>): CategoryGridSettings | null {
  const heading = sanitizeOptionalSingleLine(settings['heading'], 120);
  if (!heading) return null;
  const layout = settings['layout'] === 'rail' ? 'rail' : 'grid';
  return {
    heading,
    subheading: sanitizeSingleLineText(settings['subheading'], '', 280),
    max_items: clampInt(settings['max_items'], 3, 12, 6),
    layout,
  };
}

function sanitizeFeaturedProducts(settings: Record<string, unknown>): FeaturedProductsSettings | null {
  const heading = sanitizeOptionalSingleLine(settings['heading'], 120);
  if (!heading) return null;
  const rawSlug =
    typeof settings['category_slug'] === 'string'
      ? settings['category_slug'].trim().toLowerCase()
      : '';
  const validSlug = rawSlug && CATEGORY_SLUG_RE.test(rawSlug) ? rawSlug : null;
  const filter = settings['filter'] === 'category' && validSlug ? 'category' : 'newest';
  const columns = settings['columns'] === 3 ? 3 : 4;

  return {
    heading,
    subheading: sanitizeSingleLineText(settings['subheading'], '', 280),
    filter,
    category_slug: filter === 'category' ? validSlug : null,
    limit: clampInt(settings['limit'], 2, 12, 8),
    columns,
  };
}

function sanitizeFeatureStrip(settings: Record<string, unknown>): FeatureStripSettings | null {
  const rawItems = Array.isArray(settings['items']) ? settings['items'] : [];
  const items: FeatureStripItem[] = [];
  for (const entry of rawItems) {
    if (items.length >= 4) break;
    const obj = asRecord(entry);
    const title = sanitizeOptionalSingleLine(obj['title'], 60);
    if (!title) continue;
    const description = sanitizeSingleLineText(obj['description'], '', 160);
    const rawIcon = typeof obj['icon'] === 'string' ? obj['icon'].trim().toLowerCase() : 'check';
    const icon: FeatureIconKey = FEATURE_ICONS.has(rawIcon as FeatureIconKey)
      ? (rawIcon as FeatureIconKey)
      : 'check';
    items.push({ title, description, icon });
  }
  if (items.length < 2) return null;

  return {
    heading: sanitizeOptionalSingleLine(settings['heading'], 120),
    items,
  };
}

function sanitizePromoBanner(settings: Record<string, unknown>): PromoBannerSettings | null {
  const title = sanitizeOptionalSingleLine(settings['title'], 120);
  if (!title) return null;
  const rawTone = typeof settings['tone'] === 'string' ? settings['tone'].trim().toLowerCase() : 'accent';
  const tone: PromoTone = PROMO_TONES.has(rawTone as PromoTone) ? (rawTone as PromoTone) : 'accent';

  return {
    label: sanitizeOptionalSingleLine(settings['label'], 40),
    title,
    description: sanitizeMultiLineText(settings['description'], '', 280),
    cta_label: sanitizeSingleLineText(settings['cta_label'], 'Shop catalog', 40),
    cta_href: sanitizeSafeInternalHref(settings['cta_href'], '/products'),
    tone,
  };
}

function sanitizeBrandStory(settings: Record<string, unknown>): BrandStorySettings | null {
  const heading = sanitizeOptionalSingleLine(settings['heading'], 120);
  const body = sanitizeMultiLineText(settings['body'], '', 1200);
  if (!heading || !body) return null;

  const paragraphs = body
    .split(/\n{2,}|\n/)
    .map((p) => p.trim())
    .filter(Boolean);
  if (paragraphs.length === 0) return null;

  const rawCallouts = Array.isArray(settings['callouts']) ? settings['callouts'] : [];
  const callouts: BrandStoryCallout[] = [];
  for (const entry of rawCallouts) {
    if (callouts.length >= 3) break;
    const obj = asRecord(entry);
    const label = sanitizeOptionalSingleLine(obj['label'], 40);
    const value = sanitizeOptionalSingleLine(obj['value'], 60);
    if (label && value) {
      callouts.push({ label, value });
    }
  }

  return {
    heading,
    body,
    paragraphs,
    image_url: sanitizeSafeSectionAssetUrl(settings['image_url']),
    image_alt: sanitizeSingleLineText(settings['image_alt'], '', 160),
    callouts,
  };
}

function sanitizeFaqOrNotices(settings: Record<string, unknown>): FaqOrNoticesSettings | null {
  const heading = sanitizeOptionalSingleLine(settings['heading'], 120);
  if (!heading) return null;

  const rawItems = Array.isArray(settings['items']) ? settings['items'] : [];
  const items: FaqOrNoticeItem[] = [];
  for (const entry of rawItems) {
    if (items.length >= 6) break;
    const obj = asRecord(entry);
    const question = sanitizeOptionalSingleLine(obj['question'], 120);
    const answer = sanitizeMultiLineText(obj['answer'], '', 400);
    if (question && answer) {
      items.push({ question, answer });
    }
  }
  if (items.length === 0) return null;

  return { heading, items };
}

export function isSectionAllowedOnPage(page: PageKey, sectionType: string): sectionType is SectionType {
  return SECTION_PAGE_ALLOWLIST[page].includes(sectionType as SectionType);
}

/**
 * Validates and sanitizes an untrusted array of page sections against the allowlisted
 * section registry, per-page allowlist, max bounds, and typed settings schemas.
 */
export function sanitizePageSections(
  page: PageKey,
  rawSections: unknown,
  options: { includeDisabled?: boolean } = {},
): SanitizedPageSection[] {
  if (!Array.isArray(rawSections)) return [];

  const maxCount = PAGE_MAX_SECTIONS[page];
  const seenIds = new Set<string>();
  const result: SanitizedPageSection[] = [];

  for (const raw of rawSections) {
    if (result.length >= maxCount) break;
    const obj = asRecord(raw);
    const rawId = typeof obj['id'] === 'string' ? obj['id'].trim().toLowerCase() : '';
    if (!rawId || !SECTION_ID_RE.test(rawId) || seenIds.has(rawId)) {
      continue;
    }

    const enabled = obj['enabled'] !== false;
    if (!options.includeDisabled && !enabled) {
      seenIds.add(rawId);
      continue;
    }

    const rawType = typeof obj['type'] === 'string' ? obj['type'].trim() : '';
    if (!isSectionAllowedOnPage(page, rawType)) {
      continue;
    }

    const settingsObj = asRecord(obj['settings']);
    let sanitized: SanitizedPageSection | null = null;

    switch (rawType) {
      case 'hero_showcase': {
        const s = sanitizeHeroShowcase(settingsObj);
        if (s) sanitized = { id: rawId, type: 'hero_showcase', enabled, settings: s };
        break;
      }
      case 'category_grid': {
        const s = sanitizeCategoryGrid(settingsObj);
        if (s) sanitized = { id: rawId, type: 'category_grid', enabled, settings: s };
        break;
      }
      case 'featured_products': {
        const s = sanitizeFeaturedProducts(settingsObj);
        if (s) sanitized = { id: rawId, type: 'featured_products', enabled, settings: s };
        break;
      }
      case 'feature_strip': {
        const s = sanitizeFeatureStrip(settingsObj);
        if (s) sanitized = { id: rawId, type: 'feature_strip', enabled, settings: s };
        break;
      }
      case 'promo_banner': {
        const s = sanitizePromoBanner(settingsObj);
        if (s) sanitized = { id: rawId, type: 'promo_banner', enabled, settings: s };
        break;
      }
      case 'brand_story': {
        const s = sanitizeBrandStory(settingsObj);
        if (s) sanitized = { id: rawId, type: 'brand_story', enabled, settings: s };
        break;
      }
      case 'faq_or_notices': {
        const s = sanitizeFaqOrNotices(settingsObj);
        if (s) sanitized = { id: rawId, type: 'faq_or_notices', enabled, settings: s };
        break;
      }
    }

    if (sanitized) {
      seenIds.add(rawId);
      result.push(sanitized);
    }
  }

  return result;
}
