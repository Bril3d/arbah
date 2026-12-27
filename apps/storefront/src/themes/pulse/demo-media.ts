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
 * Seeded Unsplash clothing & streetwear photo URLs for Pulse theme demo fallbacks.
 * Merchant-uploaded media (`image_url`, `image_variants`) always takes precedence when present.
 * Set `STOREFRONT_ENABLE_DEMO_MEDIA=false` to disable stock demo fallbacks in production.
 */
export const PULSE_DEMO_ASSETS: Readonly<Record<string, PulseDemoAsset>> = {
  'pulse-hero-main': {
    id: 'pulse-hero-main',
    photoId: 'photo-1529139574466-a303027c1d8b',
    subject: 'Editorial streetwear fashion model portrait with sunglasses',
    alt: 'Editorial fashion model in bold streetwear outerwear and sunglasses',
    width: 1200,
    height: 1500,
    tags: ['hero', 'editorial', 'sunglasses', 'jacket', 'streetwear'],
    sourceUrl: 'https://unsplash.com/s/photos/streetwear-fashion',
  },
  'pulse-drop-outerwear': {
    id: 'pulse-drop-outerwear',
    photoId: 'photo-1551028719-00167b16eac5',
    subject: 'Black statement outerwear jacket',
    alt: 'Black structured streetwear jacket closeup',
    width: 800,
    height: 1000,
    tags: ['jacket', 'outerwear', 'leather', 'black', 'drop', 'promo'],
    sourceUrl: 'https://unsplash.com/s/photos/black-jacket',
  },
  'pulse-col-streetwear': {
    id: 'pulse-col-streetwear',
    photoId: 'photo-1515886657613-9f3515b0c78f',
    subject: 'Vibrant urban streetwear outfit set',
    alt: 'Model wearing bright coordinated streetwear set',
    width: 800,
    height: 1067,
    tags: ['y2k', 'set', 'tracksuit', 'sporty', 'streetwear', 'yellow', 'urban'],
    sourceUrl: 'https://unsplash.com/s/photos/streetwear',
  },
  'pulse-col-techwear': {
    id: 'pulse-col-techwear',
    photoId: 'photo-1548883354-7622d03aca70',
    subject: 'Heavyweight black graphic hoodie',
    alt: 'Model in oversized black streetwear hoodie',
    width: 800,
    height: 1067,
    tags: ['hoodie', 'tech', 'techwear', 'black', 'fleece', 'drop'],
    sourceUrl: 'https://unsplash.com/s/photos/hoodie',
  },
  'pulse-col-denim': {
    id: 'pulse-col-denim',
    photoId: 'photo-1516762689617-e1cffcef479d',
    subject: 'Vintage wash denim jacket and white tee',
    alt: 'Layered vintage wash denim jacket over white tee',
    width: 800,
    height: 1067,
    tags: ['denim', 'jean', 'jacket', 'vintage', 'street', 'core'],
    sourceUrl: 'https://unsplash.com/s/photos/denim',
  },
  'pulse-col-utility': {
    id: 'pulse-col-utility',
    photoId: 'photo-1617137968427-85924c800a22',
    subject: 'Structured mens urban tailoring and layers',
    alt: 'Contemporary menswear layered urban look',
    width: 800,
    height: 1067,
    tags: ['men', 'utility', 'tailored', 'layer', 'coat', 'minimal'],
    sourceUrl: 'https://unsplash.com/s/photos/mens-fashion',
  },
  'pulse-col-sporty': {
    id: 'pulse-col-sporty',
    photoId: 'photo-1609873814058-a8928924184a',
    subject: 'Relaxed pullover hoodie streetwear edit',
    alt: 'Relaxed fit hoodie styled for everyday streetwear',
    width: 800,
    height: 1067,
    tags: ['hoodie', 'sweatshirt', 'sporty', 'casual', 'fleece'],
    sourceUrl: 'https://unsplash.com/s/photos/oversized-hoodie',
  },
  'pulse-prod-tees': {
    id: 'pulse-prod-tees',
    photoId: 'photo-1523381210434-271e8be1f52b',
    subject: 'Rack of oversized cotton t-shirts',
    alt: 'Minimal rack of heavyweight cotton t-shirts',
    width: 800,
    height: 1067,
    tags: ['tee', 't-shirt', 'shirt', 'cotton', 'oversized', 'basics'],
    sourceUrl: 'https://unsplash.com/s/photos/oversized-tshirt',
  },
  'pulse-prod-white-tee': {
    id: 'pulse-prod-white-tee',
    photoId: 'photo-1521572163474-6864f9cf17ab',
    subject: 'Classic crisp white tee',
    alt: 'Model wearing a clean white heavyweight t-shirt',
    width: 800,
    height: 1067,
    tags: ['white', 'tee', 't-shirt', 'minimal', 'essential'],
    sourceUrl: 'https://unsplash.com/s/photos/white-t-shirt',
  },
  'pulse-prod-red-tee': {
    id: 'pulse-prod-red-tee',
    photoId: 'photo-1521498542256-5aeb47ba2b36',
    subject: 'Bold red graphic streetwear tee',
    alt: 'Streetwear model wearing bold red t-shirt',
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
    tags: ['blazer', 'coat', 'suit', 'tailored', 'women', 'editorial'],
    sourceUrl: 'https://unsplash.com/s/photos/blazer',
  },
  'pulse-prod-capsule': {
    id: 'pulse-prod-capsule',
    photoId: 'photo-1512436991641-6745cdb1723f',
    subject: 'Curated clothing capsule rack',
    alt: 'Boutique clothing rack showing seasonal apparel capsule',
    width: 800,
    height: 1067,
    tags: ['collection', 'capsule', 'store', 'boutique', 'apparel'],
    sourceUrl: 'https://unsplash.com/s/photos/clothing-store',
  },
  'pulse-prod-hoodie-flat': {
    id: 'pulse-prod-hoodie-flat',
    photoId: 'photo-1544441893-675973e31985',
    subject: 'Minimal folded hoodie & apparel display',
    alt: 'Styled streetwear garments ready for seasonal drop',
    width: 800,
    height: 1067,
    tags: ['hoodie', 'flatlay', 'fleece', 'drop', 'shop'],
    sourceUrl: 'https://unsplash.com/s/photos/apparel',
  },
  'pulse-look-1': {
    id: 'pulse-look-1',
    photoId: 'photo-1721152531778-47bb07d618bc',
    subject: 'Urban fashion lookbook portrait',
    alt: 'Urban streetwear outfit captured outdoors for lookbook',
    width: 800,
    height: 1067,
    tags: ['lookbook', 'urban', 'outfit', 'street'],
    sourceUrl: 'https://unsplash.com/s/photos/urban-streetwear',
  },
  'pulse-look-2': {
    id: 'pulse-look-2',
    photoId: 'photo-1674704740432-1a0bc951164',
    subject: 'Denim jacket and sunglasses portrait',
    alt: 'Model wearing denim jacket and dark sunglasses',
    width: 800,
    height: 1067,
    tags: ['lookbook', 'denim', 'sunglasses', 'men'],
    sourceUrl: 'https://unsplash.com/s/photos/denim-jacket',
  },
  'pulse-look-3': {
    id: 'pulse-look-3',
    photoId: 'photo-1762343935832-b065ea3e781b',
    subject: 'Woman in denim jacket and sunglasses',
    alt: 'Woman wearing relaxed denim jacket and sunglasses',
    width: 800,
    height: 1067,
    tags: ['lookbook', 'denim', 'women', 'sunglasses'],
    sourceUrl: 'https://unsplash.com/s/photos/fashion-sunglasses',
  },
  'pulse-look-4': {
    id: 'pulse-look-4',
    photoId: 'photo-1683844399879-0122f0dffda6',
    subject: 'Street style jean jacket and shades',
    alt: 'Streetwear model in jean jacket and eyewear',
    width: 800,
    height: 1067,
    tags: ['lookbook', 'jean', 'eyewear', 'street'],
    sourceUrl: 'https://unsplash.com/s/photos/street-style',
  },
  'pulse-look-5': {
    id: 'pulse-look-5',
    photoId: 'photo-1496747611176-843222e1e57c',
    subject: 'Editorial print summer fashion portrait',
    alt: 'Editorial fashion model wearing printed seasonal silhouette',
    width: 800,
    height: 1067,
    tags: ['print', 'summer', 'dress', 'women', 'forecast', 'editorial'],
    sourceUrl: 'https://unsplash.com/s/photos/editorial-fashion-photography',
  },
};

export const PULSE_COLLECTION_POOL: readonly string[] = [
  'pulse-col-streetwear',
  'pulse-col-techwear',
  'pulse-col-denim',
  'pulse-col-utility',
  'pulse-col-sporty',
];

export const PULSE_LOOKBOOK_POOL: readonly string[] = [
  'pulse-look-1',
  'pulse-look-2',
  'pulse-look-3',
  'pulse-look-4',
  'pulse-look-5',
];

export const PULSE_FORECAST_POOL: readonly string[] = [
  'pulse-look-5',
  'pulse-col-streetwear',
  'pulse-drop-outerwear',
];

const PULSE_PRODUCT_POOL: readonly string[] = [
  'pulse-col-techwear',
  'pulse-drop-outerwear',
  'pulse-col-denim',
  'pulse-prod-white-tee',
  'pulse-col-utility',
  'pulse-prod-red-tee',
  'pulse-prod-blazer',
  'pulse-col-sporty',
  'pulse-prod-tees',
  'pulse-prod-capsule',
  'pulse-prod-hoodie-flat',
  'pulse-look-1',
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

function matchAssetByKeywords(text: string, pool: readonly string[], index: number): string {
  const normalized = text.toLowerCase();
  let bestId = pool[index % pool.length]!;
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
  const assetId = matchAssetByKeywords(
    `${category.name} ${category.slug}`,
    PULSE_COLLECTION_POOL,
    index,
  );
  return buildPulseResolvedImage(assetId, { altOverride: category.name });
}

export function resolvePulseProductImage(
  product: Pick<PublicProduct, 'name' | 'slug' | 'brand' | 'image_url'>,
  index = 0,
): ResolvedPulseDemoImage | null {
  if (product.image_url) return null;
  const assetId = matchAssetByKeywords(
    `${product.name} ${product.slug} ${product.brand ?? ''}`,
    PULSE_PRODUCT_POOL,
    index,
  );
  return buildPulseResolvedImage(assetId, { altOverride: product.name });
}
