import type { PageKey, SectionType, ThemeKey, ThemeStatus } from './types';

export interface ThemeDefinition {
  key: ThemeKey;
  name: string;
  version: string;
  description: string;
  status: ThemeStatus;
  selectable: boolean;
  fontPresets: readonly string[];
  radiusPresets: readonly string[];
  allowedSections: Readonly<Record<PageKey, readonly SectionType[]>>;
}

export interface ResolvedThemeDefinition {
  requestedKey: string | null;
  resolvedKey: ThemeKey;
  fellBack: boolean;
  definition: ThemeDefinition;
}

const HOME_SECTIONS: readonly SectionType[] = [
  'hero_showcase',
  'category_grid',
  'featured_products',
  'feature_strip',
  'promo_banner',
  'brand_story',
  'faq_or_notices',
];

const CATALOG_SECTIONS: readonly SectionType[] = [
  'promo_banner',
  'feature_strip',
  'faq_or_notices',
];

const PRODUCT_SECTIONS: readonly SectionType[] = [
  'feature_strip',
  'faq_or_notices',
  'promo_banner',
];

const MOTO_DEFINITION: ThemeDefinition = {
  key: 'moto',
  name: 'Moto Flagship',
  version: '1.0.0',
  description:
    'Precision workshop & paddock storefront built for motorcycles, scooters, spare parts, and riding gear.',
  status: 'implemented',
  selectable: true,
  fontPresets: ['moto_industrial', 'moto_technical'],
  radiusPresets: ['machined', 'sharp', 'soft'],
  allowedSections: {
    home: HOME_SECTIONS,
    catalog: CATALOG_SECTIONS,
    product: PRODUCT_SECTIONS,
  },
};

const PULSE_DEFINITION: ThemeDefinition = {
  key: 'pulse',
  name: 'Pulse Streetwear',
  version: '1.0.0',
  description:
    'High-contrast drop & lookbook storefront crafted for clothing brands, streetwear labels, and seasonal capsules.',
  status: 'implemented',
  selectable: true,
  fontPresets: ['pulse_condensed', 'moto_industrial'],
  radiusPresets: ['flat', 'sharp', 'soft'],
  allowedSections: {
    home: HOME_SECTIONS,
    catalog: CATALOG_SECTIONS,
    product: PRODUCT_SECTIONS,
  },
};

const VOLT_DEFINITION: ThemeDefinition = {
  key: 'volt',
  name: 'Volt Electronics',
  version: '1.0.0',
  description:
    'Obsidian-violet consumer electronics storefront featuring bento spotlights, quick category tiles, and ranked top picks.',
  status: 'implemented',
  selectable: true,
  fontPresets: ['volt_geometric', 'modern'],
  radiusPresets: ['rounded', 'soft'],
  allowedSections: {
    home: HOME_SECTIONS,
    catalog: CATALOG_SECTIONS,
    product: PRODUCT_SECTIONS,
  },
};

const MOTION_DEFINITION: ThemeDefinition = {
  key: 'motion',
  name: 'Motion Athletic',
  version: '1.0.0',
  description:
    'High-impact dark carbon & volt-lime gym equipment storefront featuring kinetic reveal motion, dark category tiles, and workout collection bands.',
  status: 'implemented',
  selectable: true,
  fontPresets: ['motion_athletic', 'moto_industrial'],
  radiusPresets: ['sharp', 'machined'],
  allowedSections: {
    home: HOME_SECTIONS,
    catalog: CATALOG_SECTIONS,
    product: PRODUCT_SECTIONS,
  },
};

const ATELIER_DEFINITION: ThemeDefinition = {
  key: 'atelier',
  name: 'Atelier Beauty',
  version: '1.0.0',
  description:
    'Blush-editorial cosmetics & skincare storefront with live bag sidebar, circular category avatars, and soft serif typography.',
  status: 'implemented',
  selectable: true,
  fontPresets: ['atelier_serif', 'editorial', 'modern'],
  radiusPresets: ['rounded', 'soft'],
  allowedSections: {
    home: HOME_SECTIONS,
    catalog: CATALOG_SECTIONS,
    product: PRODUCT_SECTIONS,
  },
};

const MAISON_DEFINITION: ThemeDefinition = {
  key: 'maison',
  name: 'Maison Living',
  version: '1.0.0',
  description:
    'Warm Scandinavian furniture & home storefront featuring linen neutrals, circular space categories, and architectural story panels.',
  status: 'implemented',
  selectable: true,
  fontPresets: ['maison_sans', 'editorial', 'modern'],
  radiusPresets: ['soft', 'sharp'],
  allowedSections: {
    home: HOME_SECTIONS,
    catalog: CATALOG_SECTIONS,
    product: PRODUCT_SECTIONS,
  },
};

/**
 * Compile-time allowlist of storefront themes.
 * Dynamic imports from database or request input are strictly prohibited.
 */
export const THEME_REGISTRY: Readonly<Record<ThemeKey, ThemeDefinition>> = {
  moto: MOTO_DEFINITION,
  pulse: PULSE_DEFINITION,
  volt: VOLT_DEFINITION,
  atelier: ATELIER_DEFINITION,
  maison: MAISON_DEFINITION,
  motion: MOTION_DEFINITION,
};

const REGISTERED_ORDER: readonly ThemeKey[] = ['moto', 'pulse', 'volt', 'atelier', 'maison', 'motion'];

export function getRegisteredThemes(): ThemeDefinition[] {
  return REGISTERED_ORDER.map((key) => THEME_REGISTRY[key]);
}

export function isImplementedThemeKey(themeKey: string | null | undefined): themeKey is ThemeKey {
  if (!themeKey) return false;
  const normalized = themeKey.trim().toLowerCase();
  if (
    normalized !== 'moto' &&
    normalized !== 'pulse' &&
    normalized !== 'volt' &&
    normalized !== 'atelier' &&
    normalized !== 'maison' &&
    normalized !== 'motion'
  ) {
    return false;
  }
  return THEME_REGISTRY[normalized].status === 'implemented';
}

/**
 * Resolves a requested theme key deterministically against the compile-time allowlist.
 * Unknown, missing, or stub/unimplemented themes cleanly fall back to Moto.
 */
export function resolveThemeDefinition(themeKey?: string | null): ResolvedThemeDefinition {
  const normalized = typeof themeKey === 'string' ? themeKey.trim().toLowerCase() : '';
  if (
    normalized === 'moto' ||
    normalized === 'pulse' ||
    normalized === 'volt' ||
    normalized === 'atelier' ||
    normalized === 'maison' ||
    normalized === 'motion'
  ) {
    const def = THEME_REGISTRY[normalized];
    if (def.status === 'implemented') {
      return {
        requestedKey: normalized,
        resolvedKey: def.key,
        fellBack: false,
        definition: def,
      };
    }
    return {
      requestedKey: normalized,
      resolvedKey: 'moto',
      fellBack: true,
      definition: MOTO_DEFINITION,
    };
  }

  return {
    requestedKey: normalized || null,
    resolvedKey: 'moto',
    fellBack: true,
    definition: MOTO_DEFINITION,
  };
}
