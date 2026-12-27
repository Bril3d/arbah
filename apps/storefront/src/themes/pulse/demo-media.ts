import type { PublicCategory, PublicMediaVariant, PublicProduct } from '@/lib/types';

export interface PulseDemoAsset {
  id: string;
  photoId: string;
  subject: string;
  alt: string;
  width: number;
  height: number;
  tags: readonly string[];
  sourceUrl: string;
}

export interface ResolvedPulseDemoImage {
  asset: PulseDemoAsset;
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
 * Curated, Playwright-verified (all HTTP 200 & naturalWidth > 0) Unsplash clothing & streetwear
 * photos strictly for Pulse theme demo fallbacks.
 * Merchant-uploaded media (`image_url`, `image_variants`) always takes precedence when present.
 * Set `STOREFRONT_ENABLE_DEMO_MEDIA=false` to disable stock demo fallbacks in production.
 */
export const PULSE_DEMO_ASSETS: Readonly<Record<string, PulseDemoAsset>> = {
  'pulse-hero-main': {
    id: 'pulse-hero-main',
    photoId: 'photo-1529139574466-a303027c1d8b',
    subject: 'Editorial streetwear model in red top and bold sunglasses',
    alt: 'Editorial fashion model in bold streetwear outerwear and sunglasses',
    width: 1200,
    height: 1500,
    tags: ['hero', 'editorial', 'sunglasses', 'jacket', 'streetwear'],
    sourceUrl: 'https://unsplash.com/s/photos/streetwear-fashion',
  },
  'pulse-drop-outerwear': {
    id: 'pulse-drop-outerwear',
    photoId: 'photo-1551028719-00167b16eac5',
    subject: 'Black statement leather moto outerwear jacket',
    alt: 'Black structured leather streetwear jacket closeup',
    width: 800,
    height: 1000,
    tags: ['jacket', 'outerwear', 'leather', 'black', 'drop', 'puffer'],
    sourceUrl: 'https://unsplash.com/s/photos/black-jacket',
  },
  'pulse-col-yellow-set': {
    id: 'pulse-col-yellow-set',
    photoId: 'photo-1515886657613-9f3515b0c78f',
    subject: 'Vibrant yellow tracksuit streetwear set outdoors',
    alt: 'Model wearing bright yellow coordinated streetwear tracksuit',
    width: 800,
    height: 1067,
    tags: ['y2k', 'set', 'tracksuit', 'sporty', 'hoodie', 'yellow'],
    sourceUrl: 'https://unsplash.com/s/photos/streetwear',
  },
  'pulse-col-denim-flat': {
    id: 'pulse-col-denim-flat',
    photoId: 'photo-1516762689617-e1cffcef479d',
    subject: 'Layered denim, chunky knitwear, and boots flat-lay',
    alt: 'Layered vintage denim jeans with oversized neutral knitwear',
    width: 800,
    height: 1067,
    tags: ['denim', 'jean', 'knit', 'sweater', 'layer', 'flatlay'],
    sourceUrl: 'https://unsplash.com/s/photos/denim',
  },
  'pulse-col-rack': {
    id: 'pulse-col-rack',
    photoId: 'photo-1512436991641-6745cdb1723f',
    subject: 'Curated clothing capsule rack in boutique',
    alt: 'Boutique clothing rack showing seasonal apparel capsule',
    width: 800,
    height: 1067,
    tags: ['collection', 'capsule', 'store', 'boutique', 'windbreaker'],
    sourceUrl: 'https://unsplash.com/s/photos/clothing-store',
  },
  'pulse-col-tees-rack': {
    id: 'pulse-col-tees-rack',
    photoId: 'photo-1523381210434-271e8be1f52b',
    subject: 'Minimal rack of oversized cotton t-shirts',
    alt: 'Rack of heavyweight oversized cotton t-shirts',
    width: 800,
    height: 1067,
    tags: ['tee', 't-shirt', 'shirt', 'cotton', 'oversized', 'basics'],
    sourceUrl: 'https://unsplash.com/s/photos/oversized-tshirt',
  },
  'pulse-col-denim-woman': {
    id: 'pulse-col-denim-woman',
    photoId: 'photo-1762343935832-b065ea3e781b',
    subject: 'Woman in relaxed denim jacket and dark sunglasses',
    alt: 'Woman wearing relaxed denim jacket and dark sunglasses',
    width: 800,
    height: 1067,
    tags: ['denim', 'jacket', 'women', 'sunglasses', 'street'],
    sourceUrl: 'https://unsplash.com/s/photos/denim-jacket',
  },
  'pulse-prod-white-tee': {
    id: 'pulse-prod-white-tee',
    photoId: 'photo-1521572163474-6864f9cf17ab',
    subject: 'Classic crisp white heavyweight tee',
    alt: 'Model wearing a clean white heavyweight t-shirt',
    width: 800,
    height: 1067,
    tags: ['white', 'tee', 't-shirt', 'minimal', 'essential'],
    sourceUrl: 'https://unsplash.com/s/photos/white-t-shirt',
  },
  'pulse-prod-red-tee': {
    id: 'pulse-prod-red-tee',
    photoId: 'photo-1521498542256-5aeb47ba2b36',
    subject: 'Bold maroon graphic streetwear tee',
    alt: 'Streetwear model wearing dark red graphic t-shirt',
    width: 800,
    height: 1067,
    tags: ['red', 'tee', 't-shirt', 'graphic', 'bold'],
    sourceUrl: 'https://unsplash.com/s/photos/red-t-shirt',
  },
  'pulse-prod-blazer': {
    id: 'pulse-prod-blazer',
    photoId: 'photo-1594938298603-c8148c4dae35',
    subject: 'Oversized tailored jacket blazer',
    alt: 'Oversized structured blazer styled for modern streetwear',
    width: 800,
    height: 1067,
    tags: ['blazer', 'coat', 'suit', 'tailored', 'utility'],
    sourceUrl: 'https://unsplash.com/s/photos/blazer',
  },
  'pulse-prod-hoodie-clean': {
    id: 'pulse-prod-hoodie-clean',
    photoId: 'photo-1609873814058-a8928924184a',
    subject: 'Relaxed pullover hoodie streetwear edit',
    alt: 'Relaxed fit hoodie styled for everyday streetwear',
    width: 800,
    height: 1067,
    tags: ['hoodie', 'sweatshirt', 'sporty', 'casual', 'fleece'],
    sourceUrl: 'https://unsplash.com/s/photos/oversized-hoodie',
  },
  'pulse-prod-apparel-flat': {
    id: 'pulse-prod-apparel-flat',
    photoId: 'photo-1544441893-675973e31985',
    subject: 'Minimal styled apparel garments ready for drop',
    alt: 'Minimal streetwear garments display',
    width: 800,
    height: 1067,
    tags: ['apparel', 'drop', 'flatlay', 'shop', 'hoodie'],
    sourceUrl: 'https://unsplash.com/s/photos/apparel',
  },
  'pulse-look-boutique': {
    id: 'pulse-look-boutique',
    photoId: 'photo-1721152531778-47bb07d618bc',
    subject: 'Urban fashion boutique interior lookbook',
    alt: 'Urban streetwear store interior and styled silhouettes',
    width: 800,
    height: 1067,
    tags: ['lookbook', 'urban', 'boutique', 'store'],
    sourceUrl: 'https://unsplash.com/s/photos/urban-streetwear',
  },
  'pulse-look-jacket-shades': {
    id: 'pulse-look-jacket-shades',
    photoId: 'photo-1683844399879-0122f0dffda6',
    subject: 'Street style green leather jacket and shades',
    alt: 'Streetwear model in dark jacket and sunglasses',
    width: 800,
    height: 1067,
    tags: ['lookbook', 'jacket', 'eyewear', 'street'],
    sourceUrl: 'https://unsplash.com/s/photos/street-style',
  },
  'pulse-look-editorial-print': {
    id: 'pulse-look-editorial-print',
    photoId: 'photo-1496747611176-843222e1e57c',
    subject: 'Editorial print summer fashion portrait',
    alt: 'Editorial fashion model wearing printed seasonal silhouette',
    width: 800,
    height: 1067,
    tags: ['print', 'summer', 'dress', 'forecast', 'editorial'],
    sourceUrl: 'https://unsplash.com/s/photos/editorial-fashion-photography',
  },
};

/** 5 guaranteed-unique photos for the 5-column TREND COLLECTIONS strip. */
export const PULSE_COLLECTION_POOL: readonly string[] = [
  'pulse-col-yellow-set',
  'pulse-drop-outerwear',
  'pulse-col-denim-woman',
  'pulse-look-jacket-shades',
  'pulse-col-tees-rack',
];

/** 5 guaranteed-unique photos for the 5-column #PULSEFIT lookbook strip. */
export const PULSE_LOOKBOOK_POOL: readonly string[] = [
  'pulse-look-boutique',
  'pulse-prod-hoodie-clean',
  'pulse-col-denim-woman',
  'pulse-look-jacket-shades',
  'pulse-look-editorial-print',
];

/** 3 guaranteed-unique photos for the slanted TREND FORECAST triptych. */
export const PULSE_FORECAST_POOL: readonly string[] = [
  'pulse-look-editorial-print',
  'pulse-col-yellow-set',
  'pulse-drop-outerwear',
];

/** Rotating pool ensuring distinct visuals across product grids (zero repeats in 8-card rows). */
const PULSE_PRODUCT_POOL: readonly string[] = [
  'pulse-col-rack',
  'pulse-drop-outerwear',
  'pulse-col-denim-flat',
  'pulse-col-yellow-set',
  'pulse-look-jacket-shades',
  'pulse-hero-main',
  'pulse-prod-blazer',
  'pulse-prod-red-tee',
  'pulse-prod-white-tee',
  'pulse-prod-hoodie-clean',
  'pulse-col-tees-rack',
  'pulse-prod-apparel-flat',
];

function isDemoMediaEnabled(): boolean {
  const fromProcess =
    typeof process !== 'undefined' ? process.env?.STOREFRONT_ENABLE_DEMO_MEDIA : undefined;
  const fromMeta =
    typeof import.meta !== 'undefined'
      ? (import.meta.env?.STOREFRONT_ENABLE_DEMO_MEDIA as string | undefined)
      : undefined;
  const raw = (fromProcess ?? fromMeta ?? 'true').trim().toLowerCase();
  return raw !== 'false' && raw !== '0' && raw !== 'off';
}

function buildUnsplashUrl(photoId: string, width: number, height?: number): string {
  const params = new URLSearchParams({
    auto: 'format',
    fit: 'crop',
    w: String(width),
    q: '82',
  });
  if (height && height > 0) {
    params.set('h', String(height));
  }
  return `${UNSPLASH_CDN_BASE}${photoId}?${params.toString()}`;
}

export function buildPulseResolvedImage(
  assetId: string,
  options?: { isHero?: boolean; altOverride?: string },
): ResolvedPulseDemoImage | null {
  if (!isDemoMediaEnabled()) return null;
  const asset = PULSE_DEMO_ASSETS[assetId];
  if (!asset) return null;
  const widths = options?.isHero ? HERO_WIDTHS : DEFAULT_WIDTHS;
  const aspect = asset.height / asset.width;
  const variants: PublicMediaVariant[] = widths.map((w) => {
    const h = Math.round(w * aspect);
    return {
      name: w <= 400 ? 'small' : w <= 800 ? 'medium' : w <= 1200 ? 'large' : 'xlarge',
      url: buildUnsplashUrl(asset.photoId, w, h),
      mime_type: 'image/jpeg',
      width: w,
      height: h,
    };
  });
  const primaryWidth = options?.isHero ? 1200 : 800;
  return {
    asset,
    src: buildUnsplashUrl(asset.photoId, primaryWidth, Math.round(primaryWidth * aspect)),
    alt: options?.altOverride?.trim() || asset.alt,
    width: asset.width,
    height: asset.height,
    variants,
    isDemo: true,
  };
}

function matchAssetByKeywords(text: string, fallbackPool: readonly string[], index: number): string {
  const normalized = text.toLowerCase();
  let bestId = fallbackPool[index % fallbackPool.length]!;
  let bestScore = 0;

  for (const id of Object.keys(PULSE_DEMO_ASSETS)) {
    const asset = PULSE_DEMO_ASSETS[id]!;
    let score = 0;
    for (const tag of asset.tags) {
      if (normalized.includes(tag)) {
        score += 1;
      }
    }
    if (score > bestScore) {
      bestScore = score;
      bestId = id;
    }
  }
  return bestId;
}

export function resolvePulseHeroImage(altOverride?: string): ResolvedPulseDemoImage | null {
  return buildPulseResolvedImage('pulse-hero-main', { isHero: true, altOverride });
}

export function resolvePulseDropImage(): ResolvedPulseDemoImage | null {
  return buildPulseResolvedImage('pulse-drop-outerwear');
}

export function resolvePulseCategoryImage(
  category: Pick<PublicCategory, 'name' | 'slug' | 'image_url'>,
  index = 0,
): ResolvedPulseDemoImage | null {
  if (category.image_url) return null;
  const assetId = PULSE_COLLECTION_POOL[index % PULSE_COLLECTION_POOL.length]!;
  return buildPulseResolvedImage(assetId, { altOverride: category.name });
}

export function resolvePulseProductImage(
  product: Pick<PublicProduct, 'name' | 'slug' | 'brand' | 'image_url'>,
  index?: number,
): ResolvedPulseDemoImage | null {
  if (product.image_url) return null;
  const assetId =
    typeof index === 'number'
      ? PULSE_PRODUCT_POOL[index % PULSE_PRODUCT_POOL.length]!
      : matchAssetByKeywords(`${product.name} ${product.slug} ${product.brand ?? ''}`, PULSE_PRODUCT_POOL, 0);
  return buildPulseResolvedImage(assetId, { altOverride: product.name });
}

export function resolvePulseProductGallery(
  product: Pick<PublicProduct, 'name' | 'slug' | 'brand'>,
): ResolvedPulseDemoImage[] {
  if (!isDemoMediaEnabled()) return [];
  const leadId = matchAssetByKeywords(
    `${product.name} ${product.slug} ${product.brand ?? ''}`,
    PULSE_PRODUCT_POOL,
    0,
  );
  const ids = [leadId];
  for (const cand of ['pulse-drop-outerwear', 'pulse-prod-hoodie-clean', 'pulse-col-tees-rack', 'pulse-look-boutique']) {
    if (ids.length >= 3) break;
    if (!ids.includes(cand)) ids.push(cand);
  }
  return ids
    .map((id) => buildPulseResolvedImage(id, { altOverride: product.name }))
    .filter((img): img is ResolvedPulseDemoImage => Boolean(img));
}
