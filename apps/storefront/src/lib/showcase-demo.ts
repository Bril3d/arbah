import {
  buildHreflangLinks,
  buildLocalizedPathname,
  getLocaleDirection,
  resolveStoreLocaleConfig,
  type SupportedLocale,
} from '@/i18n/config';
import { createTranslator } from '@/i18n';
import type { StorefrontContext } from '@/lib/store-context';
import { resolveThemeDefinition } from '@/lib/theme-registry';
import { resolveConfiguredTheme } from '@/lib/theme';
import type {
  PublicCategory,
  PublicProduct,
  PublicThemeResolution,
  ThemeConfigDocument,
  ThemeKey,
} from '@/lib/types';
import { buildPulseResolvedImage } from '@/themes/pulse/demo-media';
import { buildUnsplashUrl, MOTO_DEMO_ASSETS } from '@/themes/moto/demo-media';

/** Strict compile-time allowlist for public, zero-PII theme showcase previews. */
export const SHOWCASE_THEME_KEYS = ['moto', 'pulse', 'atelier', 'maison'] as const;
export type ShowcaseThemeKey = (typeof SHOWCASE_THEME_KEYS)[number];

export function isShowcaseThemeKey(raw: string | undefined): raw is ShowcaseThemeKey {
  if (!raw) return false;
  return (SHOWCASE_THEME_KEYS as readonly string[]).includes(raw.trim().toLowerCase());
}

export interface ScheduledThemePreview {
  themeKey: 'atelier' | 'maison';
  name: string;
  badge: string;
  headline: string;
  subtitle: string;
  accent: string;
  canvas: string;
  surface: string;
  ink: string;
  muted: string;
  categories: string[];
  items: Array<{ title: string; meta: string; price: string; swatch: string }>;
}

function motoImageUrl(assetId: string, w = 800, h = 1000): string {
  const a = MOTO_DEMO_ASSETS[assetId];
  return a ? buildUnsplashUrl(a.photoId, w, h, 80) : '';
}

function pulseImageUrl(assetId: string): string {
  return buildPulseResolvedImage(assetId)?.src ?? '';
}

function buildMotoDemo(locale: SupportedLocale): {
  ctx: StorefrontContext;
  products: PublicProduct[];
  categoryProductsBySlug: Record<string, PublicProduct[]>;
} {
  const isAr = locale === 'ar';
  const isFr = locale === 'fr';
  const brandName = isAr ? 'موتو زون' : 'MotoZone';
  const categories: PublicCategory[] = [
    {
      id: 'demo-moto-cat-1',
      name: isAr ? 'الخوذات' : isFr ? 'Casques' : 'Helmets',
      slug: 'helmets',
      description: isAr ? 'خوذات طرقية وسباقية' : isFr ? 'Casques intégraux et urbains' : 'Full-face and urban helmets',
      image_url: motoImageUrl('moto-cat-helmets', 800, 1000),
      sort_order: 1,
    },
    {
      id: 'demo-moto-cat-2',
      name: isAr ? 'الفرامل' : isFr ? 'Freinage' : 'Brakes',
      slug: 'brakes',
      description: isAr ? 'أقراص ووسادات أصلية' : isFr ? 'Disques et plaquettes' : 'Rotors, calipers & pads',
      image_url: motoImageUrl('moto-cat-brakes', 800, 1000),
      sort_order: 2,
    },
    {
      id: 'demo-moto-cat-3',
      name: isAr ? 'العوادم' : isFr ? 'Échappements' : 'Exhaust',
      slug: 'exhaust',
      description: isAr ? 'أنظمة عادم كربونية' : isFr ? 'Silencieux carbone et titane' : 'Carbon & titanium slip-ons',
      image_url: motoImageUrl('moto-cat-exhaust', 800, 1000),
      sort_order: 3,
    },
    {
      id: 'demo-moto-cat-4',
      name: isAr ? 'ملابس القيادة' : isFr ? 'Équipement' : 'Riding Gear',
      slug: 'gear',
      description: isAr ? 'سترات جلدية وقفازات' : isFr ? 'Blousons et gants homologués' : 'Armored jackets & gloves',
      image_url: motoImageUrl('moto-cat-gear', 800, 1000),
      sort_order: 4,
    },
    {
      id: 'demo-moto-cat-5',
      name: isAr ? 'سكوتر' : isFr ? 'Scooters' : 'Scooters',
      slug: 'scooters',
      description: isAr ? 'قطع وإكسسوارات حضرية' : isFr ? 'Pièces et accessoires urbains' : 'Urban commuter parts',
      image_url: motoImageUrl('moto-cat-scooters', 800, 1000),
      sort_order: 5,
    },
    {
      id: 'demo-moto-cat-6',
      name: isAr ? 'المحرك' : isFr ? 'Moteur' : 'Engine',
      slug: 'engine',
      description: isAr ? 'زيوت وفلاتر وصيانة' : isFr ? 'Entretien et filtration' : 'Service kits & filtration',
      image_url: motoImageUrl('moto-cat-engine', 800, 1000),
      sort_order: 6,
    },
  ];

  const products: PublicProduct[] = [
    {
      id: 'demo-moto-p1',
      store_id: 'demo-moto',
      name: isAr ? 'خوذة كربون برو آر' : isFr ? 'Casque Carbon Pro-R' : 'Carbon Pro-R Helmet',
      slug: 'carbon-pro-r-helmet',
      description: '',
      short_description: isAr ? 'غلاف كربون خفيف مع واقي ذهبي' : isFr ? 'Coque carbone légère' : 'Lightweight carbon shell with gold visor',
      product_type: 'simple',
      brand: 'AERO-X',
      sku: 'MZ-HLM-204',
      price: '485.00',
      currency_code: 'TND',
      seo_title: '',
      seo_description: '',
      categories: [categories[0]!],
      image_url: motoImageUrl('moto-cat-helmets', 800, 1000),
      image_alt: 'Carbon Pro-R Helmet',
      in_stock: true,
      available_quantity: 14,
    },
    {
      id: 'demo-moto-p2',
      store_id: 'demo-moto',
      name: isAr ? 'طقم فرامل أمامي عائم' : isFr ? 'Kit Disque Frein Avant' : 'Floating Front Brake Rotor',
      slug: 'floating-front-brake-rotor',
      description: '',
      short_description: isAr ? 'فولاذ مقاوم للحرارة 320 مم' : isFr ? 'Acier inox 320 mm' : '320mm stainless track rotor',
      product_type: 'simple',
      brand: 'BREM-TN',
      sku: 'MZ-BRK-320',
      price: '269.00',
      currency_code: 'TND',
      seo_title: '',
      seo_description: '',
      categories: [categories[1]!],
      image_url: motoImageUrl('moto-cat-brakes', 800, 1000),
      image_alt: 'Floating Front Brake Rotor',
      in_stock: true,
      available_quantity: 9,
    },
    {
      id: 'demo-moto-p3',
      store_id: 'demo-moto',
      name: isAr ? 'عادم تيتانيوم سبورت' : isFr ? 'Échappement Titane Sport' : 'Titanium Sport Slip-On',
      slug: 'titanium-sport-slip-on',
      description: '',
      short_description: isAr ? 'نهاية كربون وصوت رياضي متوازن' : isFr ? 'Embout carbone homologué' : 'Carbon end-cap performance canister',
      product_type: 'simple',
      brand: 'VORTEX',
      sku: 'MZ-EXH-88',
      price: '740.00',
      currency_code: 'TND',
      seo_title: '',
      seo_description: '',
      categories: [categories[2]!],
      image_url: motoImageUrl('moto-cat-exhaust', 800, 1000),
      image_alt: 'Titanium Sport Slip-On',
      in_stock: true,
      available_quantity: 5,
    },
    {
      id: 'demo-moto-p4',
      store_id: 'demo-moto',
      name: isAr ? 'سترة جلدية مدرعة' : isFr ? 'Blouson Cuir Renforcé' : 'Armored Leather Jacket',
      slug: 'armored-leather-jacket',
      description: '',
      short_description: isAr ? 'حماية CE مستوى 2 للكتف والمرفق' : isFr ? 'Protections CE niveau 2' : 'CE Level-2 shoulder & elbow armor',
      product_type: 'simple',
      brand: 'CORSA',
      sku: 'MZ-JKT-09',
      price: '615.00',
      currency_code: 'TND',
      seo_title: '',
      seo_description: '',
      categories: [categories[3]!],
      image_url: motoImageUrl('moto-cat-gear', 800, 1000),
      image_alt: 'Armored Leather Jacket',
      in_stock: true,
      available_quantity: 11,
    },
  ];

  const doc: ThemeConfigDocument = {
    global_settings: {
      branding: {
        brand_name: brandName,
        tagline: isAr
          ? 'قطع غيار الدراجات النارية والسكوتر ومعدات القيادة'
          : isFr
            ? 'Pièces moto, scooter et équipement pilote en Tunisie'
            : 'Motorcycles, scooters, spare parts & riding gear',
        announcement: isAr
          ? 'دفع عند الاستلام في جميع الولايات التونسية · عرض تجريبي'
          : isFr
            ? 'Paiement à la livraison dans toute la Tunisie · Démo'
            : 'Cash on delivery across Tunisia · Demo storefront',
      },
      tokens: {
        palette_preset: 'paddock_slate',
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
        search_placeholder: isAr ? 'ابحث بالاسم أو رمز القطعة...' : isFr ? 'Rechercher une pièce ou SKU…' : 'Search parts or SKU…',
        show_order_lookup: false,
      },
      footer: {
        support_note: isAr ? 'عرض تجريبي' : isFr ? 'Aperçu de démonstration' : 'Demo storefront',
        show_store_meta: true,
      },
      seo: {
        title: `${brandName} — Demo`,
        description: isAr ? 'عرض تجريبي' : 'Demo storefront',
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
              heading: isAr ? 'قطع دقيقة. جاهزة للطريق.' : isFr ? 'Pièces de précision. Prêtes à rouler.' : 'Precision parts. Built for the road.',
              subheading: isAr
                ? 'تجهيزات السائق وقطع الصيانة للدراجات النارية والسكوتر.'
                : isFr
                  ? 'Équipement pilote et pièces de rechange pour motos et scooters.'
                  : 'Verified spare parts, helmets, and riding equipment with fast nationwide COD.',
              primary_cta_label: isAr ? 'تصفّح الكتالوج' : isFr ? 'Voir le catalogue' : 'Browse catalog',
              primary_cta_href: '#catalog',
              secondary_cta_label: isAr ? 'الفئات' : isFr ? 'Catégories' : 'Categories',
              secondary_cta_href: '#categories',
              image_url: motoImageUrl('moto-hero-custom', 1200, 1400),
              image_alt: 'Custom street motorcycle',
              show_search_bar: false,
              highlights: isAr
                ? ['مخزون مباشر', 'بحث بالـ SKU', 'دفع عند الاستلام']
                : isFr
                  ? ['Stock en direct', 'Recherche SKU', 'Paiement à la livraison']
                  : ['Live stock', 'SKU lookup', 'Cash on delivery'],
            },
          },
          {
            id: 'categories-overview',
            type: 'category_grid',
            enabled: true,
            settings: {
              heading: isAr ? 'تسوّق حسب الفئة' : isFr ? 'Parcourir par catégorie' : 'Shop by category',
              subheading: isAr ? 'الأقسام الأساسية للدراجات والسكوتر.' : isFr ? 'Pièces techniques et équipement.' : 'Core workshop departments and rider gear.',
              max_items: 6,
              layout: 'grid',
            },
          },
          {
            id: 'featured-newest',
            type: 'featured_products',
            enabled: true,
            settings: {
              heading: isAr ? 'وصل حديثًا' : isFr ? 'Nouveautés en stock' : 'In-stock arrivals',
              subheading: isAr ? 'قطع متوفرة للشحن الفوري.' : isFr ? 'Disponibles pour expédition rapide.' : 'Ready for immediate dispatch.',
              filter: 'newest',
              category_slug: null,
              limit: 4,
              columns: 4,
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
          show_compatibility_notice: true,
        },
      },
    },
  };

  const payload: PublicThemeResolution = {
    store_id: 'demo-moto',
    store_name: brandName,
    store_slug: 'motozone-demo',
    currency_code: 'TND',
    time_zone: 'Africa/Tunis',
    domain: 'demo.arbah.tn',
    theme_key: 'moto',
    theme_version: '1.0.0',
    revision: 1,
    is_draft: false,
    config: doc,
    locale: { default_locale: locale, enabled_locales: ['en', 'fr', 'ar'], show_language_switcher: true },
  };
  const localeConfig = resolveStoreLocaleConfig(payload.locale);
  const theme = resolveConfiguredTheme(payload, locale, localeConfig.default_locale);

  return {
    ctx: {
      ok: true,
      host: 'demo.arbah.tn',
      store: {
        store_id: 'demo-moto',
        tenant_id: 'demo',
        store_name: brandName,
        store_slug: 'motozone-demo',
        currency_code: 'TND',
        time_zone: 'Africa/Tunis',
        domain: 'demo.arbah.tn',
        public_settings: {},
      },
      theme,
      themeKey: 'moto' as ThemeKey,
      isPreview: false,
      previewRevision: null,
      categories,
      cartItemCount: 0,
      locale,
      dir: getLocaleDirection(locale),
      localeConfig,
      basePathname: '/showcase/moto',
      hreflangLinks: buildHreflangLinks({ domain: 'demo.arbah.tn', basePathname: '/showcase/moto', config: localeConfig }),
      localeHref: (path) => buildLocalizedPathname(path.startsWith('#') ? `/showcase/moto${path}` : path, locale, localeConfig.default_locale),
      t: createTranslator(locale),
    },
    products,
    categoryProductsBySlug: {},
  };
}

function buildPulseDemo(locale: SupportedLocale): {
  ctx: StorefrontContext;
  products: PublicProduct[];
  categoryProductsBySlug: Record<string, PublicProduct[]>;
} {
  const isAr = locale === 'ar';
  const isFr = locale === 'fr';
  const brandName = 'PULSE';
  const categories: PublicCategory[] = [
    { id: 'demo-p-c1', name: isAr ? 'السترات' : isFr ? 'Vestes' : 'Outerwear', slug: 'outerwear', description: '', image_url: pulseImageUrl('pulse-drop-outerwear'), sort_order: 1 },
    { id: 'demo-p-c2', name: isAr ? 'مجموعات' : isFr ? 'Ensembles' : 'Sets', slug: 'sets', description: '', image_url: pulseImageUrl('pulse-col-yellow-set'), sort_order: 2 },
    { id: 'demo-p-c3', name: isAr ? 'دينيم' : isFr ? 'Denim' : 'Denim', slug: 'denim', description: '', image_url: pulseImageUrl('pulse-col-denim-woman'), sort_order: 3 },
    { id: 'demo-p-c4', name: isAr ? 'هوديز' : isFr ? 'Hoodies' : 'Hoodies', slug: 'hoodies', description: '', image_url: pulseImageUrl('pulse-prod-hoodie-clean'), sort_order: 4 },
    { id: 'demo-p-c5', name: isAr ? 'تيشيرت' : isFr ? 'T-Shirts' : 'Heavy Tees', slug: 'tees', description: '', image_url: pulseImageUrl('pulse-col-tees-rack'), sort_order: 5 },
  ];

  const products: PublicProduct[] = [
    {
      id: 'demo-pulse-p1',
      store_id: 'demo-pulse',
      name: isAr ? 'جاكيت جلد أوفرسايز' : isFr ? 'Veste Cuir Oversize' : 'City Moto Leather Jacket',
      slug: 'city-moto-leather-jacket',
      description: '',
      short_description: isAr ? 'قصة واسعة وبطانة خفيفة' : isFr ? 'Coupe oversize structurée' : 'Structured heavyweight shell',
      product_type: 'simple',
      brand: 'PULSE',
      sku: 'PLS-001',
      price: '289.00',
      currency_code: 'TND',
      seo_title: '',
      seo_description: '',
      categories: [categories[0]!],
      image_url: pulseImageUrl('pulse-drop-outerwear'),
      in_stock: true,
      available_quantity: 12,
    },
    {
      id: 'demo-pulse-p2',
      store_id: 'demo-pulse',
      name: isAr ? 'طقم رياضي أصفر' : isFr ? 'Ensemble Tracksuit Acid' : 'Acid Tracksuit Capsule',
      slug: 'acid-tracksuit-capsule',
      description: '',
      short_description: isAr ? 'قطن ثقيل 420 غ' : isFr ? 'Coton lourd 420g' : '420gsm brushed cotton fleece',
      product_type: 'simple',
      brand: 'PULSE',
      sku: 'PLS-002',
      price: '175.00',
      currency_code: 'TND',
      seo_title: '',
      seo_description: '',
      categories: [categories[1]!],
      image_url: pulseImageUrl('pulse-col-yellow-set'),
      in_stock: true,
      available_quantity: 18,
    },
    {
      id: 'demo-pulse-p3',
      store_id: 'demo-pulse',
      name: isAr ? 'تيشيرت قطن أبيض ثقيل' : isFr ? 'T-Shirt Heavyweight Blanc' : 'Boxy Heavyweight Tee',
      slug: 'boxy-heavyweight-tee',
      description: '',
      short_description: isAr ? 'ياقة عالية وقصة مربعة' : isFr ? 'Coupe boxy 280g' : '280gsm drop-shoulder silhouette',
      product_type: 'simple',
      brand: 'PULSE',
      sku: 'PLS-003',
      price: '79.00',
      currency_code: 'TND',
      seo_title: '',
      seo_description: '',
      categories: [categories[4]!],
      image_url: pulseImageUrl('pulse-prod-white-tee'),
      in_stock: true,
      available_quantity: 35,
    },
    {
      id: 'demo-pulse-p4',
      store_id: 'demo-pulse',
      name: isAr ? 'هودي فليس كاجوال' : isFr ? 'Hoodie Fleece Relax' : 'Relaxed Pullover Hoodie',
      slug: 'relaxed-pullover-hoodie',
      description: '',
      short_description: isAr ? 'مريح للارتداء اليومي' : isFr ? 'Coupe ample du quotidien' : 'Everyday heavyweight fleece',
      product_type: 'simple',
      brand: 'PULSE',
      sku: 'PLS-004',
      price: '139.00',
      currency_code: 'TND',
      seo_title: '',
      seo_description: '',
      categories: [categories[3]!],
      image_url: pulseImageUrl('pulse-prod-hoodie-clean'),
      in_stock: true,
      available_quantity: 21,
    },
  ];

  const doc: ThemeConfigDocument = {
    global_settings: {
      branding: {
        brand_name: brandName,
        tagline: isAr
          ? 'أزياء الشارع والإصدارات المحدودة في تونس'
          : isFr
            ? 'Streetwear contemporain & drops limités'
            : 'Limited streetwear drops & everyday capsules',
        announcement: isAr
          ? 'إصدار محدود متاح الآن · عرض تجريبي'
          : isFr
            ? 'NOUVEAU DROP EN LIGNE · Démo Arbah'
            : 'LIMITED DROP LIVE NOW · Demo storefront',
      },
      tokens: {
        palette_preset: 'pulse_neon',
        bg_canvas: '#FFFFFF',
        bg_surface: '#F6F6F6',
        bg_muted: '#EFEFEF',
        header_bg: '#0D0D0D',
        text_ink: '#0D0D0D',
        text_muted: '#525252',
        border_hairline: '#E2E2E2',
        accent_primary: '#D4FF00',
        accent_secondary: '#0D0D0D',
        font_preset: 'pulse_condensed',
        radius_preset: 'flat',
      },
      header: {
        show_search: true,
        search_placeholder: isAr ? 'ابحث عن قطعة...' : isFr ? 'Rechercher un article…' : 'Search drops…',
        show_order_lookup: false,
      },
      footer: {
        support_note: isAr ? 'عرض تجريبي' : isFr ? 'Aperçu de démonstration' : 'Demo storefront',
        show_store_meta: true,
      },
      seo: {
        title: `${brandName} — Demo`,
        description: isAr ? 'عرض تجريبي' : 'Demo storefront',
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
              heading: isAr ? 'امتلك اللحظة' : isFr ? 'DOMINE L’INSTANT' : 'OWN THE NOW',
              subheading: isAr ? 'إصدارات سريعة. قصات عصرية.' : isFr ? 'Drops rapides. Coupes nettes.' : 'Fast drops. Fresh fits. Always one step ahead.',
              primary_cta_label: isAr ? 'تسوّق الإصدار' : isFr ? 'Voir le drop' : 'Shop the drop',
              primary_cta_href: '#catalog',
              secondary_cta_label: '',
              secondary_cta_href: '',
              image_url: pulseImageUrl('pulse-hero-main'),
              image_alt: 'Pulse streetwear editorial',
              show_search_bar: false,
              highlights: ['Y2K', 'Oversized', 'Techwear'],
            },
          },
          {
            id: 'categories-overview',
            type: 'category_grid',
            enabled: true,
            settings: {
              heading: isAr ? 'المجموعات الرائجة' : isFr ? 'COLLECTIONS' : 'TREND COLLECTIONS',
              subheading: '',
              max_items: 5,
              layout: 'grid',
            },
          },
          {
            id: 'featured-newest',
            type: 'featured_products',
            enabled: true,
            settings: {
              heading: isAr ? 'أحدث القطع' : isFr ? 'DERNIÈRES PIÈCES' : 'LATEST DROPS',
              subheading: '',
              filter: 'newest',
              category_slug: null,
              limit: 4,
              columns: 4,
            },
          },
        ],
      },
      catalog: {
        sections: [],
        settings: {
          grid_columns: 4,
          show_sku_on_cards: false,
          show_stock_badge: true,
          show_category_pills: true,
        },
      },
      product: {
        sections: [],
        settings: {
          show_specs_table: false,
          show_weight: false,
          show_compatibility_notice: false,
        },
      },
    },
  };

  const payload: PublicThemeResolution = {
    store_id: 'demo-pulse',
    store_name: brandName,
    store_slug: 'pulse-demo',
    currency_code: 'TND',
    time_zone: 'Africa/Tunis',
    domain: 'demo.arbah.tn',
    theme_key: 'pulse',
    theme_version: '1.0.0',
    revision: 1,
    is_draft: false,
    config: doc,
    locale: { default_locale: locale, enabled_locales: ['en', 'fr', 'ar'], show_language_switcher: true },
  };
  const localeConfig = resolveStoreLocaleConfig(payload.locale);
  const theme = resolveConfiguredTheme(payload, locale, localeConfig.default_locale);

  return {
    ctx: {
      ok: true,
      host: 'demo.arbah.tn',
      store: {
        store_id: 'demo-pulse',
        tenant_id: 'demo',
        store_name: brandName,
        store_slug: 'pulse-demo',
        currency_code: 'TND',
        time_zone: 'Africa/Tunis',
        domain: 'demo.arbah.tn',
        public_settings: {},
      },
      theme,
      themeKey: 'pulse' as ThemeKey,
      isPreview: false,
      previewRevision: null,
      categories,
      cartItemCount: 0,
      locale,
      dir: getLocaleDirection(locale),
      localeConfig,
      basePathname: '/showcase/pulse',
      hreflangLinks: buildHreflangLinks({ domain: 'demo.arbah.tn', basePathname: '/showcase/pulse', config: localeConfig }),
      localeHref: (path) => buildLocalizedPathname(path.startsWith('#') ? `/showcase/pulse${path}` : path, locale, localeConfig.default_locale),
      t: createTranslator(locale),
    },
    products,
    categoryProductsBySlug: {},
  };
}

export function getScheduledThemePreview(
  themeKey: 'atelier' | 'maison',
  locale: SupportedLocale,
): ScheduledThemePreview {
  const isAr = locale === 'ar';
  const isFr = locale === 'fr';
  if (themeKey === 'atelier') {
    return {
      themeKey,
      name: 'Atelier',
      badge: isAr ? 'قريبًا · قالب مجدول' : isFr ? 'Bientôt · Thème planifié' : 'Coming soon · Scheduled theme',
      headline: isAr ? 'دار صوفية — أزياء تحريرية' : isFr ? 'Maison Sofia — Mode éditoriale' : 'Atelier Sofia — Editorial Fashion',
      subtitle: isAr
        ? 'معاينة اتجاه التصميم لقالب Atelier المخصص للبوتيكات ودور الأزياء.'
        : isFr
          ? 'Aperçu de la direction artistique du thème Atelier pour les boutiques de mode.'
          : 'Design-system preview for the upcoming Atelier theme crafted for fashion boutiques and capsule houses.',
      accent: '#8E5A46',
      canvas: '#FAF7F3',
      surface: '#FFFFFF',
      ink: '#1F1B18',
      muted: '#6E6259',
      categories: isAr
        ? ['فساتين', 'كتان', 'معاطف', 'إكسسوارات']
        : isFr
          ? ['Robes', 'Lin lavé', 'Manteaux', 'Accessoires']
          : ['Dresses', 'Washed Linen', 'Tailoring', 'Accessories'],
      items: [
        { title: isAr ? 'فستان كتان رملي' : isFr ? 'Robe en lin sable' : 'Sand Linen Dress', meta: 'SS26 Capsule', price: '245.00 TND', swatch: '#E8DDD1' },
        { title: isAr ? 'معطف صوف خفيف' : isFr ? 'Manteau laine fluide' : 'Fluid Wool Coat', meta: 'Tailored', price: '420.00 TND', swatch: '#D6C8BC' },
        { title: isAr ? 'حقيبة جلد طبيعي' : isFr ? 'Cabas cuir naturel' : 'Natural Leather Tote', meta: 'Artisanal', price: '310.00 TND', swatch: '#C9B29F' },
        { title: isAr ? 'قميص حرير عاجي' : isFr ? 'Chemise soie ivoire' : 'Ivory Silk Shirt', meta: 'Core Edit', price: '195.00 TND', swatch: '#EFEAE3' },
      ],
    };
  }
  return {
    themeKey,
    name: 'Maison',
    badge: isAr ? 'قريبًا · قالب مجدول' : isFr ? 'Bientôt · Thème planifié' : 'Coming soon · Scheduled theme',
    headline: isAr ? 'دار قرطاج — منزل ومعيشة' : isFr ? 'Dar Carthage — Maison & Objet' : 'Maison Carthage — Home & Living',
    subtitle: isAr
      ? 'معاينة اتجاه التصميم لقالب Maison المخصص للديكور والأثاث والخزف.'
      : isFr
        ? 'Aperçu de la direction artistique du thème Maison pour la décoration et le mobilier.'
        : 'Design-system preview for the upcoming Maison theme built for ceramics, linen, furniture, and home objects.',
    accent: '#4F6255',
    canvas: '#F5F4EF',
    surface: '#FFFFFF',
    ink: '#1C221E',
    muted: '#5D665F',
    categories: isAr
      ? ['خزف', 'سجاد', 'إضاءة', 'منسوجات']
      : isFr
        ? ['Céramique', 'Tapis', 'Luminaires', 'Linge']
        : ['Ceramics', 'Rugs', 'Lighting', 'Linens'],
    items: [
      { title: isAr ? 'مزهرية طين يدوية' : isFr ? 'Vase terre façonnée' : 'Hand-Thrown Clay Vase', meta: 'Nabeul Studio', price: '115.00 TND', swatch: '#DCE0D9' },
      { title: isAr ? 'مصباح خيزران معلق' : isFr ? 'Suspension rotin tressé' : 'Woven Pendant Lamp', meta: 'Lighting', price: '280.00 TND', swatch: '#E6E1D5' },
      { title: isAr ? 'طقم مناشف قطن' : isFr ? 'Parure coton gaufré' : 'Waffle Cotton Throw', meta: 'Textiles', price: '165.00 TND', swatch: '#D2D9D2' },
      { title: isAr ? 'طاولة قهوة زيتون' : isFr ? 'Table basse bois d’olivier' : 'Olivewood Side Table', meta: 'Furniture', price: '540.00 TND', swatch: '#DDD5C7' },
    ],
  };
}

export function buildShowcaseDemo(themeKey: ShowcaseThemeKey, locale: SupportedLocale) {
  const def = resolveThemeDefinition(themeKey).definition;
  if (themeKey === 'moto') {
    return { mode: 'live' as const, definition: def, ...buildMotoDemo(locale) };
  }
  if (themeKey === 'pulse') {
    return { mode: 'live' as const, definition: def, ...buildPulseDemo(locale) };
  }
  return { mode: 'scheduled' as const, definition: def, preview: getScheduledThemePreview(themeKey, locale) };
}
