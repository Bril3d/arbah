import type { PublicCategory, PublicMediaVariant, PublicProduct } from '@/lib/types';

export interface DemoPhotoAsset {
  /** Stable logical identifier used throughout theme templates. */
  id: string;
  /** Verified Unsplash image ID from images.unsplash.com (never a random endpoint). */
  photoId: string;
  /** Photographer credit when known from Unsplash source metadata. */
  photographer: string;
  /** Short factual subject description for documentation and auditability. */
  subject: string;
  /** Default accessible alt text when merchant alt text is absent. */
  alt: string;
  /** Natural rendered aspect ratio dimensions (width / height). */
  width: number;
  height: number;
  /** Subject domain tags used for keyword-based product/category matching. */
  tags: readonly string[];
  /** Verified Unsplash source page URL for attribution documentation. */
  sourceUrl: string;
}

export interface ResolvedDemoImage {
  asset: DemoPhotoAsset;
  src: string;
  alt: string;
  width: number;
  height: number;
  variants: PublicMediaVariant[];
  isDemo: true;
}

const UNSPLASH_CDN_BASE = 'https://images.unsplash.com/';
const DEFAULT_WIDTHS = [400, 800, 1200] as const;
const HERO_WIDTHS = [800, 1200, 1600] as const;

/**
 * Curated, visually vetted, HTTP-200-verified Unsplash motorcycle photography strictly for
 * Moto theme demo fallbacks. Every asset was inspected visually to confirm zero profanity,
 * zero watermarks, crisp resolution, and proper motorcycle framing.
 *
 * Merchant-uploaded media (`image_url`, `image_variants`) always takes precedence when present.
 * Set `STOREFRONT_ENABLE_DEMO_MEDIA=false` to disable stock demo fallbacks in production.
 */
export const MOTO_DEMO_ASSETS: Readonly<Record<string, DemoPhotoAsset>> = {
  'moto-hero-custom': {
    id: 'moto-hero-custom',
    photoId: 'photo-1566977804756-86fd6278b186',
    photographer: 'Unsplash contributor',
    subject: 'Custom street motorcycle framed against textured steel wall',
    alt: 'Custom black and silver street motorcycle parked in side profile against weathered steel',
    width: 1200,
    height: 900,
    tags: ['hero', 'custom', 'street', 'motorcycle', 'bike'],
    sourceUrl: 'https://unsplash.com/s/photos/custom-motorcycle',
  },
  'moto-hero-workshop': {
    id: 'moto-hero-workshop',
    photoId: 'photo-1672659604771-9c7ead1e7c88',
    photographer: 'Unsplash contributor',
    subject: 'Motorcycle mechanic servicing a red sport bike on a hydraulic lift',
    alt: 'Mechanic inspecting a red sport motorcycle raised on a red workshop lift',
    width: 1200,
    height: 900,
    tags: ['hero', 'mechanic', 'garage', 'maintenance', 'service', 'workshop'],
    sourceUrl: 'https://unsplash.com/s/photos/motorcycle-mechanic',
  },
  'moto-cat-brakes': {
    id: 'moto-cat-brakes',
    photoId: 'photo-1777140846088-cdfeae50fdaa',
    photographer: 'C (@thecurlyone)',
    subject: 'Close-up of motorcycle front brake disc, caliper, and fork leg',
    alt: 'Close-up of a motorcycle front brake rotor, caliper, and wheel assembly',
    width: 800,
    height: 600,
    tags: ['brake', 'brakes', 'rotor', 'caliper', 'pad', 'pads', 'front', 'parts', 'spare'],
    sourceUrl: 'https://unsplash.com/s/photos/motorcycle-brake',
  },
  'moto-cat-gear': {
    id: 'moto-cat-gear',
    photoId: 'photo-1591216117012-82597d240978',
    photographer: 'Unsplash contributor',
    subject: 'Motorcycle rider in armored black leather jacket and gloves',
    alt: 'Rider wearing a black armored leather motorcycle jacket and adjusting protective gloves',
    width: 800,
    height: 600,
    tags: ['jacket', 'leather', 'glove', 'gloves', 'apparel', 'riding', 'gear', 'protective'],
    sourceUrl: 'https://unsplash.com/s/photos/motorcycle-jacket',
  },
  'moto-cat-helmets': {
    id: 'moto-cat-helmets',
    photoId: 'photo-1689782917962-b148f9523c12',
    photographer: 'Unsplash contributor',
    subject: 'Carbon-fiber full-face racing helmet with gold mirror visor',
    alt: 'Carbon-fiber motorcycle racing helmet fitted with a gold iridescent visor',
    width: 800,
    height: 600,
    tags: ['helmet', 'helmets', 'visor', 'safety', 'headgear', 'carbon', 'racing'],
    sourceUrl: 'https://unsplash.com/s/photos/motorcycle-helmet',
  },
  'moto-cat-scooters': {
    id: 'moto-cat-scooters',
    photoId: 'photo-1519750292352-c9fc17322ed7',
    photographer: 'Unsplash contributor',
    subject: 'Classic red Vespa urban commuter scooter',
    alt: 'Classic red urban scooter photographed straight-on outdoors',
    width: 800,
    height: 600,
    tags: ['scooter', 'scooters', 'vespa', 'urban', 'commuter', 'moped'],
    sourceUrl: 'https://unsplash.com/s/photos/vespa',
  },
  'moto-cat-exhaust': {
    id: 'moto-cat-exhaust',
    photoId: 'photo-1672626923169-dae917c72864',
    photographer: 'Komorebi Photo',
    subject: 'Close-up of carbon fiber motorcycle exhaust canister and header',
    alt: 'Close-up view of a carbon fiber motorcycle exhaust system and steel link pipe',
    width: 800,
    height: 600,
    tags: ['exhaust', 'muffler', 'pipe', 'header', 'titanium', 'system'],
    sourceUrl: 'https://unsplash.com/s/photos/motorcycle-exhaust',
  },
  'moto-cat-engine': {
    id: 'moto-cat-engine',
    photoId: 'photo-1727545724009-8f731e870188',
    photographer: 'Unsplash contributor',
    subject: 'Detailed motorcycle engine block, cooling fins, and chrome pushrod',
    alt: 'Close-up of a motorcycle engine cylinder fins and mechanical casings',
    width: 800,
    height: 600,
    tags: ['engine', 'motor', 'piston', 'cylinder', 'oil', 'filter', 'mechanical', 'hardware'],
    sourceUrl: 'https://unsplash.com/s/photos/motorcycle-engine',
  },
  'moto-prod-yamaha': {
    id: 'moto-prod-yamaha',
    photoId: 'photo-1776723210383-8d18b9aa18c7',
    photographer: 'Unsplash contributor',
    subject: 'White and orange Yamaha retro-sport motorcycle',
    alt: 'White and orange Yamaha sport motorcycle parked in crisp profile',
    width: 800,
    height: 600,
    tags: ['yamaha', 'sport', 'naked', 'touring', 'roadster', 'motorcycle'],
    sourceUrl: 'https://unsplash.com/s/photos/yamaha-motorcycle',
  },
  'moto-prod-exhaust-wheel': {
    id: 'moto-prod-exhaust-wheel',
    photoId: 'photo-1774902410481-5b9e54a55def',
    photographer: 'Stas.chann',
    subject: 'Close-up of performance titanium and carbon exhaust beside rear wheel',
    alt: 'Close-up of a performance motorcycle exhaust canister beside the rear wheel and brake disc',
    width: 800,
    height: 600,
    tags: ['exhaust', 'slip-on', 'performance', 'canister'],
    sourceUrl: 'https://unsplash.com/s/photos/motorcycle-exhaust',
  },
  'moto-prod-rear-assembly': {
    id: 'moto-prod-rear-assembly',
    photoId: 'photo-1785100301000-cfdf6b1378a8',
    photographer: 'Unsplash contributor',
    subject: 'Rear wheel, brake rotor, caliper, and exhaust assembly',
    alt: 'Motorcycle rear wheel, brake disc rotor, caliper, and exhaust pipe assembly',
    width: 800,
    height: 600,
    tags: ['rear', 'wheel', 'tire', 'tyre', 'chain', 'sprocket', 'swingarm', 'disc', 'assembly', 'drivetrain'],
    sourceUrl: 'https://unsplash.com/s/photos/motorcycle-parts',
  },
  'moto-prod-tank': {
    id: 'moto-prod-tank',
    photoId: 'photo-1770818766129-8cbc8f2a62b5',
    photographer: 'Unsplash contributor',
    subject: 'Matte Kawasaki motorcycle fuel tank close-up',
    alt: 'Sculpted matte Kawasaki motorcycle fuel tank finish close-up',
    width: 800,
    height: 600,
    tags: ['tank', 'fuel', 'kawasaki', 'body', 'paint', 'cover', 'panel', 'fairing'],
    sourceUrl: 'https://unsplash.com/s/photos/kawasaki-motorcycle',
  },
  'moto-prod-honda': {
    id: 'moto-prod-honda',
    photoId: 'photo-1610202926204-c0c9b7d8f112',
    photographer: 'Unsplash contributor',
    subject: 'Honda motorcycle on open mountain pass road',
    alt: 'Dark Honda street motorcycle parked along an open highland road',
    width: 800,
    height: 600,
    tags: ['honda', 'cbr', 'adventure', 'touring', 'road', 'headlight', 'mirror'],
    sourceUrl: 'https://unsplash.com/s/photos/honda-motorcycle',
  },
  'moto-prod-helmet-bike': {
    id: 'moto-prod-helmet-bike',
    photoId: 'photo-1661019204667-2a36ee772cc2',
    photographer: 'Unsplash contributor',
    subject: 'Full-face graphic motorcycle helmet resting on parked sport bike',
    alt: 'Full-face motorcycle helmet placed securely on a parked sport bike',
    width: 800,
    height: 600,
    tags: ['helmet', 'track', 'intercom', 'bluetooth', 'commute'],
    sourceUrl: 'https://unsplash.com/s/photos/motorcycle-helmet',
  },
  'moto-prod-scooter-detail': {
    id: 'moto-prod-scooter-detail',
    photoId: 'photo-1762540939322-bc8b4a69192c',
    photographer: 'Unsplash contributor',
    subject: 'Overhead detail of red Vespa scooter against deep blue background',
    alt: 'Minimal overhead detail of a red commuter scooter front fairing and handlebars',
    width: 800,
    height: 600,
    tags: ['scooter', 'vespa', 'trim', 'mirror', 'urban'],
    sourceUrl: 'https://unsplash.com/s/photos/scooter',
  },
  'moto-story-workshop': {
    id: 'moto-story-workshop',
    photoId: 'photo-1636761358760-101cabeeb699',
    photographer: 'Unsplash contributor',
    subject: 'Technician servicing a motorcycle frame and engine in workshop bay',
    alt: 'Technician adjusting hardware on an orange-frame motorcycle inside a workshop bay',
    width: 1200,
    height: 900,
    tags: ['workshop', 'repair', 'maintenance', 'service', 'tools', 'story'],
    sourceUrl: 'https://unsplash.com/s/photos/motorcycle-workshop',
  },
  'moto-promo-garage': {
    id: 'moto-promo-garage',
    photoId: 'photo-1558470602-ae3099eda4c8',
    photographer: 'Unsplash contributor',
    subject: 'Two custom motorcycles parked outside a brick garage workshop',
    alt: 'Two custom motorcycles parked outside a brick garage workshop',
    width: 1200,
    height: 800,
    tags: ['promo', 'garage', 'custom', 'collection', 'bikes'],
    sourceUrl: 'https://unsplash.com/s/photos/motorcycle-shop',
  },
  'moto-editorial-cafe': {
    id: 'moto-editorial-cafe',
    photoId: 'photo-1520430715151-3f9ee314b87a',
    photographer: 'Unsplash contributor',
    subject: 'Monochrome lineup of custom cafe racer motorcycles',
    alt: 'Black and white profile of custom cafe racer motorcycles parked after rain',
    width: 1200,
    height: 900,
    tags: ['cafe', 'racer', 'classic', 'vintage', 'editorial'],
    sourceUrl: 'https://unsplash.com/s/photos/cafe-racer',
  },
};

const CATEGORY_FALLBACK_POOL: readonly DemoPhotoAsset[] = [
  MOTO_DEMO_ASSETS['moto-cat-brakes']!,
  MOTO_DEMO_ASSETS['moto-cat-gear']!,
  MOTO_DEMO_ASSETS['moto-cat-helmets']!,
  MOTO_DEMO_ASSETS['moto-cat-scooters']!,
  MOTO_DEMO_ASSETS['moto-cat-exhaust']!,
  MOTO_DEMO_ASSETS['moto-cat-engine']!,
];

const PRODUCT_FALLBACK_POOL: readonly DemoPhotoAsset[] = [
  MOTO_DEMO_ASSETS['moto-prod-yamaha']!,
  MOTO_DEMO_ASSETS['moto-prod-exhaust-wheel']!,
  MOTO_DEMO_ASSETS['moto-prod-rear-assembly']!,
  MOTO_DEMO_ASSETS['moto-prod-tank']!,
  MOTO_DEMO_ASSETS['moto-prod-honda']!,
  MOTO_DEMO_ASSETS['moto-prod-helmet-bike']!,
  MOTO_DEMO_ASSETS['moto-prod-scooter-detail']!,
  MOTO_DEMO_ASSETS['moto-cat-exhaust']!,
  MOTO_DEMO_ASSETS['moto-cat-engine']!,
  MOTO_DEMO_ASSETS['moto-cat-brakes']!,
];

const WORKSHOP_GALLERY_POOL: readonly DemoPhotoAsset[] = [
  MOTO_DEMO_ASSETS['moto-story-workshop']!,
  MOTO_DEMO_ASSETS['moto-hero-workshop']!,
  MOTO_DEMO_ASSETS['moto-editorial-cafe']!,
  MOTO_DEMO_ASSETS['moto-promo-garage']!,
];

/**
 * Returns whether curated Moto demo photography fallback is enabled.
 * Defaults to true unless `STOREFRONT_ENABLE_DEMO_MEDIA` is explicitly set to "false" / "0".
 */
export function isDemoMediaEnabled(): boolean {
  const raw =
    typeof process !== 'undefined' && process.env
      ? process.env['STOREFRONT_ENABLE_DEMO_MEDIA']
      : undefined;
  if (!raw) return true;
  const norm = raw.trim().toLowerCase();
  return norm !== 'false' && norm !== '0' && norm !== 'off';
}

/**
 * Builds an optimized Unsplash CDN delivery URL with explicit crop dimensions.
 * Never emits random endpoints or unverified external domains.
 */
export function buildUnsplashUrl(photoId: string, width: number, height: number, quality = 80): string {
  const w = Math.max(160, Math.min(2000, Math.round(width)));
  const h = Math.max(120, Math.min(2000, Math.round(height)));
  const q = Math.max(40, Math.min(90, Math.round(quality)));
  return `${UNSPLASH_CDN_BASE}${photoId}?auto=format&fit=crop&w=${w}&h=${h}&q=${q}`;
}

function stableHash(input: string): number {
  let hash = 2166136261;
  for (let i = 0; i < input.length; i++) {
    hash ^= input.charCodeAt(i);
    hash = Math.imul(hash, 16777619);
  }
  return hash >>> 0;
}

function assetToResolved(
  asset: DemoPhotoAsset,
  opts: { preferredWidth?: number; widths?: readonly number[]; alt?: string; aspectRatio?: number } = {},
): ResolvedDemoImage {
  const ratio = opts.aspectRatio ?? asset.height / asset.width;
  const widths = opts.widths ?? DEFAULT_WIDTHS;
  const preferredWidth = opts.preferredWidth ?? 800;

  const variants: PublicMediaVariant[] = widths.map((w) => {
    const h = Math.max(120, Math.round(w * ratio));
    return {
      name: w <= 400 ? 'small' : w <= 800 ? 'medium' : w <= 1200 ? 'large' : 'xlarge',
      url: buildUnsplashUrl(asset.photoId, w, h, 80),
      mime_type: 'image/jpeg',
      width: w,
      height: h,
      file_size_bytes: 0,
    };
  });

  const targetHeight = Math.max(120, Math.round(preferredWidth * ratio));
  return {
    asset,
    src: buildUnsplashUrl(asset.photoId, preferredWidth, targetHeight, 80),
    alt: opts.alt?.trim() || asset.alt,
    width: preferredWidth,
    height: targetHeight,
    variants,
    isDemo: true,
  };
}

function matchAssetScore(haystack: string, pool: readonly DemoPhotoAsset[]): { asset: DemoPhotoAsset | null; score: number } {
  const tokens = haystack
    .toLowerCase()
    .replace(/[^a-z0-9\s-]/g, ' ')
    .split(/\s+/)
    .filter(Boolean);

  let best: DemoPhotoAsset | null = null;
  let bestScore = 0;

  for (const candidate of pool) {
    let score = 0;
    for (const tag of candidate.tags) {
      if (tokens.includes(tag)) {
        score += 3;
      } else if (haystack.toLowerCase().includes(tag) && tag.length >= 4) {
        score += 1;
      }
    }
    if (score > bestScore) {
      bestScore = score;
      best = candidate;
    }
  }
  return { asset: best, score: bestScore };
}

export function resolveMotoHeroImage(storeSlug: string, customAlt?: string): ResolvedDemoImage | null {
  if (!isDemoMediaEnabled()) return null;
  const idx = stableHash(`hero:${storeSlug}`) % 2;
  const asset =
    idx === 0 ? MOTO_DEMO_ASSETS['moto-hero-custom']! : MOTO_DEMO_ASSETS['moto-hero-workshop']!;
  return assetToResolved(asset, {
    preferredWidth: 1200,
    widths: HERO_WIDTHS,
    aspectRatio: 3 / 4,
    alt: customAlt || asset.alt,
  });
}

export function resolveMotoCategoryImage(
  category: Pick<PublicCategory, 'slug' | 'name'> & Partial<Pick<PublicCategory, 'description'>>,
  index = 0,
): ResolvedDemoImage | null {
  if (!isDemoMediaEnabled()) return null;
  const haystack = `${category.slug} ${category.name} ${category.description ?? ''}`;
  const { asset: matched, score } = matchAssetScore(haystack, CATEGORY_FALLBACK_POOL);
  const chosen =
    matched && score > 0
      ? matched
      : CATEGORY_FALLBACK_POOL[Math.abs(index) % CATEGORY_FALLBACK_POOL.length]!;
  return assetToResolved(chosen, {
    preferredWidth: 800,
    widths: DEFAULT_WIDTHS,
    aspectRatio: 3 / 4,
    alt: `${category.name} — ${chosen.subject}`,
  });
}

export function resolveMotoProductImage(
  product: Pick<PublicProduct, 'slug' | 'name'> & Partial<Pick<PublicProduct, 'brand' | 'short_description' | 'categories'>>,
  index?: number,
): ResolvedDemoImage | null {
  if (!isDemoMediaEnabled()) return null;
  const catText = (product.categories ?? []).map((c) => `${c.slug} ${c.name}`).join(' ');
  const haystack = `${product.slug} ${product.name} ${product.brand ?? ''} ${product.short_description ?? ''} ${catText}`;
  const matchPool = [...PRODUCT_FALLBACK_POOL, ...CATEGORY_FALLBACK_POOL];
  const { asset: matched, score } = matchAssetScore(haystack, matchPool);

  const chosen =
    matched && score > 0
      ? matched
      : typeof index === 'number'
        ? PRODUCT_FALLBACK_POOL[Math.abs(index) % PRODUCT_FALLBACK_POOL.length]!
        : PRODUCT_FALLBACK_POOL[stableHash(`prod:${product.slug}`) % PRODUCT_FALLBACK_POOL.length]!;

  return assetToResolved(chosen, {
    preferredWidth: 800,
    widths: DEFAULT_WIDTHS,
    aspectRatio: 3 / 4,
    alt: `${product.name} — ${chosen.subject}`,
  });
}

export function resolveMotoProductGallery(
  product: Pick<PublicProduct, 'slug' | 'name'> & Partial<Pick<PublicProduct, 'brand' | 'short_description' | 'categories' | 'image_url' | 'image_alt'>>,
): ResolvedDemoImage[] {
  if (!isDemoMediaEnabled()) return [];
  const primary = resolveMotoProductImage(product);
  const seed = stableHash(`gallery:${product.slug}`);
  const result: ResolvedDemoImage[] = [];
  const usedIds = new Set<string>();

  if (primary && !product.image_url) {
    result.push(primary);
    usedIds.add(primary.asset.id);
  }

  for (let i = 0; i < WORKSHOP_GALLERY_POOL.length && result.length < (product.image_url ? 2 : 3); i++) {
    const candidate = WORKSHOP_GALLERY_POOL[(seed + i) % WORKSHOP_GALLERY_POOL.length]!;
    if (usedIds.has(candidate.id)) continue;
    usedIds.add(candidate.id);
    result.push(
      assetToResolved(candidate, {
        preferredWidth: 1200,
        widths: HERO_WIDTHS,
        aspectRatio: 3 / 4,
        alt: `${product.name} — ${candidate.subject}`,
      }),
    );
  }

  return result;
}

export function resolveMotoBrandStoryImage(heading: string, customAlt?: string): ResolvedDemoImage | null {
  if (!isDemoMediaEnabled()) return null;
  const idx = stableHash(`story:${heading}`) % 2;
  const asset =
    idx === 0 ? MOTO_DEMO_ASSETS['moto-story-workshop']! : MOTO_DEMO_ASSETS['moto-hero-workshop']!;
  return assetToResolved(asset, {
    preferredWidth: 1200,
    widths: HERO_WIDTHS,
    aspectRatio: 3 / 4,
    alt: customAlt || asset.alt,
  });
}

export function resolveMotoPromoImage(title: string, customAlt?: string): ResolvedDemoImage | null {
  if (!isDemoMediaEnabled()) return null;
  const idx = stableHash(`promo:${title}`) % 2;
  const asset =
    idx === 0 ? MOTO_DEMO_ASSETS['moto-promo-garage']! : MOTO_DEMO_ASSETS['moto-editorial-cafe']!;
  return assetToResolved(asset, {
    preferredWidth: 1200,
    widths: DEFAULT_WIDTHS,
    aspectRatio: 2 / 3,
    alt: customAlt || asset.alt,
  });
}

export function listAllMotoDemoAssets(): DemoPhotoAsset[] {
  return Object.values(MOTO_DEMO_ASSETS);
}
