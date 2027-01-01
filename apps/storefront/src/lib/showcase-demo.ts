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
export const SHOWCASE_THEME_KEYS = ['moto', 'pulse', 'volt', 'atelier', 'maison', 'motion'] as const;
export type ShowcaseThemeKey = (typeof SHOWCASE_THEME_KEYS)[number];

export function isShowcaseThemeKey(raw: string | undefined): raw is ShowcaseThemeKey {
  if (!raw) return false;
  return (SHOWCASE_THEME_KEYS as readonly string[]).includes(raw.trim().toLowerCase());
}

export interface ScheduledThemePreview {
  themeKey: 'atelier' | 'maison';
  name: string;
  brandWordmark: string;
  eyebrow: string;
  headline: string;
  subtitle: string;
  heroImage: string;
  heroAlt: string;
  ctaLabel: string;
  accent: string;
  canvas: string;
  surface: string;
  ink: string;
  muted: string;
  categories: string[];
  items: Array<{ title: string; meta: string; price: string; image: string; alt: string }>;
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
        palette_preset: 'paddock_light',
        bg_canvas: '#FFFFFF',
        bg_surface: '#FFFFFF',
        bg_muted: '#F1F5F9',
        header_bg: '#FFFFFF',
        text_ink: '#0B1B24',
        text_muted: '#526570',
        border_hairline: '#E2E8F0',
        accent_primary: '#12B886',
        accent_secondary: '#0B1B24',
        font_preset: 'moto_industrial',
        radius_preset: 'rounded',
      },
      header: {
        show_search: true,
        search_placeholder: isAr ? 'ابحث عن المنتجات أو الرموز...' : isFr ? 'Rechercher un produit…' : 'Search products…',
        show_order_lookup: true,
      },
      footer: {
        support_note: isAr ? 'توصيل متتبّع والدفع عند الاستلام' : isFr ? 'Livraison suivie & paiement à la livraison' : 'Tracked delivery & Cash on Delivery',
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
              heading: isAr ? 'انطلق بذكاء، عِش بحرية.' : isFr ? 'Roulez malin, vivez plus loin.' : 'Ride Smarter, Move Faster.',
              subheading: isAr
                ? 'دراجات وسكوترات ومعدات حماية أصلية لكل يوم، مع دفع شفاف عند الاستلام.'
                : isFr
                  ? 'Équipements, casques et pièces vérifiées pour la ville comme pour la route.'
                  : 'Verified parts, helmets, and urban riding gear crafted for every commute and weekend ride.',
              primary_cta_label: isAr ? 'تسوّق المجموعة' : isFr ? 'Voir la collection' : 'Shop the Collection',
              primary_cta_href: '#catalog',
              secondary_cta_label: isAr ? 'تصفّح الفئات' : isFr ? 'Catégories' : 'Browse Categories',
              secondary_cta_href: '#categories',
              image_url: motoImageUrl('moto-hero-custom', 1400, 900),
              image_alt: 'Urban street motorcycle rider',
              show_search_bar: false,
              highlights: isAr
                ? ['مخزون مباشر', 'بحث بالـ SKU', 'دفع عند الاستلام']
                : isFr
                  ? ['Stock en direct', 'Recherche SKU', 'Paiement à la livraison']
                  : ['Live Inventory', 'Verified SKUs', 'Cash on Delivery'],
            },
          },
          {
            id: 'categories-overview',
            type: 'category_grid',
            enabled: true,
            settings: {
              heading: isAr ? 'تسوّق حسب الفئة' : isFr ? 'Parcourir par catégorie' : 'Shop by Category',
              subheading: '',
              max_items: 6,
              layout: 'grid',
            },
          },
          {
            id: 'featured-newest',
            type: 'featured_products',
            enabled: true,
            settings: {
              heading: isAr ? 'المعدات المميزة' : isFr ? 'Sélection phare' : 'Featured Rides & Gear',
              subheading: isAr ? 'أداء وجودة متوفرة الآن للشحن الفوري.' : isFr ? 'Performance et disponibilité immédiate.' : 'Performance gear ready for immediate dispatch.',
              filter: 'newest',
              category_slug: null,
              limit: 4,
              columns: 4,
            },
          },
          {
            id: 'promo-trio',
            type: 'promo_banner',
            enabled: true,
            settings: {
              label: '',
              title: isAr ? 'انطلق أبعد كل يوم' : isFr ? 'Allez plus loin chaque jour' : 'Ride Further Together',
              description: isAr ? 'معدات موثوقة للطريق والمدينة.' : isFr ? 'Équipement fiable pour la route.' : 'Upgraded gear built for daily riders.',
              cta_label: isAr ? 'تسوّق الآن' : isFr ? 'Découvrir' : 'Shop Now',
              cta_href: '#catalog',
              tone: 'dark',
            },
          },
          {
            id: 'store-standards',
            type: 'feature_strip',
            enabled: true,
            settings: {
              heading: '',
              items: [
                { title: isAr ? 'توصيل سريع' : isFr ? 'Livraison rapide' : 'Fast Delivery', description: isAr ? 'شحن متتبّع لكل الولايات.' : isFr ? 'Expédition suivie partout.' : 'Tracked dispatch nationwide.', icon: 'truck' },
                { title: isAr ? 'مواصفات دقيقة' : isFr ? 'Fiches vérifiées' : 'Verified Specs', description: isAr ? 'بحث مباشر برمز SKU.' : isFr ? 'Recherche rapide par SKU.' : 'Direct SKU & fitment lookup.', icon: 'shield' },
                { title: isAr ? 'استبدال سهل' : isFr ? 'Retours simples' : 'Easy Returns', description: isAr ? 'دعم واضح للطلبات.' : isFr ? 'Accompagnement réactif.' : 'Simple order support.', icon: 'gauge' },
                { title: isAr ? 'دفع آمن' : isFr ? 'Paiement sécurisé' : 'Cash on Delivery', description: isAr ? 'إجمالي شفاف قبل التأكيد.' : isFr ? 'Total transparent serveur.' : 'Server-calculated totals.', icon: 'check' },
              ],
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
      brandWordmark: 'ATELIER SOFIA',
      eyebrow: isAr ? 'مجموعة ربيع وصيف 2026' : isFr ? 'Collection Printemps · Été' : 'Spring · Summer Capsule',
      headline: isAr ? 'قصّات هادئة. أناقة يومية.' : isFr ? 'Lignes pures. Allure méditerranéenne.' : 'Quiet tailoring. Sunlit form.',
      subtitle: isAr
        ? 'أزياء معاصرة مصنوعة من الكتان والحرير الطبيعي بتصاميم خالدة.'
        : isFr
          ? 'Prêt-à-porter en lin lavé et soie naturelle, dessiné en petites séries à Tunis.'
          : 'Contemporary silhouettes in washed linen, fluid wool, and natural silk crafted in small runs.',
      heroImage: '/images/showcase/atelier-hero.webp',
      heroAlt: 'Atelier Sofia linen maxi dress under sunlit Mediterranean arches',
      ctaLabel: isAr ? 'اكتشف المجموعة' : isFr ? 'Découvrir la collection' : 'Shop the collection',
      accent: '#7D4E3D',
      canvas: '#FAF7F3',
      surface: '#FFFFFF',
      ink: '#1E1A17',
      muted: '#6E6259',
      categories: isAr
        ? ['الفساتين', 'المعاطف', 'الحقائب', 'الأزياء الحريرية']
        : isFr
          ? ['Robes', 'Manteaux', 'Maroquinerie', 'Soie']
          : ['Dresses', 'Outerwear', 'Leather', 'Silk'],
      items: [
        {
          title: isAr ? 'فستان كتان رملي' : isFr ? 'Robe en lin sable' : 'Sand Linen Maxi Dress',
          meta: isAr ? 'كتان طبيعي' : isFr ? 'Lin lavé' : 'Washed Linen',
          price: '245.00 TND',
          image: '/images/showcase/atelier-hero.webp',
          alt: 'Sand Linen Maxi Dress',
        },
        {
          title: isAr ? 'معطف صوف ناعم' : isFr ? 'Manteau laine fluide' : 'Tailored Taupe Wool Coat',
          meta: isAr ? 'إصدار محدود' : isFr ? 'Série limitée' : 'Tailored Edit',
          price: '420.00 TND',
          image: '/images/showcase/atelier-coat.webp',
          alt: 'Tailored Taupe Wool Coat',
        },
        {
          title: isAr ? 'حقيبة جلد كونياك' : isFr ? 'Cabas cuir cognac' : 'Cognac Leather Tote',
          meta: isAr ? 'صناعة يدوية' : isFr ? 'Artisanal' : 'Vegetable-Tanned',
          price: '310.00 TND',
          image: '/images/showcase/atelier-tote.webp',
          alt: 'Cognac Leather Tote',
        },
        {
          title: isAr ? 'قميص حرير عاجي' : isFr ? 'Chemise soie ivoire' : 'Ivory Mulberry Silk Shirt',
          meta: isAr ? 'حرير طبيعي' : isFr ? 'Soie naturelle' : 'Core Wardrobe',
          price: '195.00 TND',
          image: '/images/showcase/atelier-silk.webp',
          alt: 'Ivory Mulberry Silk Shirt',
        },
      ],
    };
  }
  return {
    themeKey,
    name: 'Maison',
    brandWordmark: 'DAR CARTHAGE',
    eyebrow: isAr ? 'منزل ومعيشة · تونس' : isFr ? 'Maison & Art de vivre' : 'Home & Objects · Tunisia',
    headline: isAr ? 'مواد أصيلة لمساحات دافئة.' : isFr ? 'Matières brutes, intérieurs apaisés.' : 'Tactile craft for calm living.',
    subtitle: isAr
      ? 'قطع خشب زيتون، خزف يدوي ومنسوجات طبيعية تضفي هدوءًا معماريًا على منزلك.'
      : isFr
        ? 'Céramiques façonnées à la main, bois d’olivier et textiles naturels de créateurs tunisiens.'
        : 'Hand-thrown ceramics, sculpted olivewood furniture, and natural woven textiles from Tunisian ateliers.',
    heroImage: '/images/showcase/maison-table.webp',
    heroAlt: 'Sculpted Tunisian olivewood side table in sunlit plaster interior',
    ctaLabel: isAr ? 'استعرض القطع' : isFr ? 'Voir les objets' : 'Explore objects',
    accent: '#465A4D',
    canvas: '#F5F4EF',
    surface: '#FFFFFF',
    ink: '#1C221E',
    muted: '#5D665F',
    categories: isAr
      ? ['الأثاث', 'الإضاءة', 'المنسوجات', 'الخزف']
      : isFr
        ? ['Mobilier', 'Luminaires', 'Textiles', 'Céramique']
        : ['Furniture', 'Lighting', 'Textiles', 'Ceramics'],
    items: [
      {
        title: isAr ? 'طاولة جانبية خشب زيتون' : isFr ? 'Table basse bois d’olivier' : 'Olivewood Side Table',
        meta: isAr ? 'أثاث منحوت' : isFr ? 'Pièce unique' : 'Carved Furniture',
        price: '540.00 TND',
        image: '/images/showcase/maison-table.webp',
        alt: 'Sculpted olivewood side table',
      },
      {
        title: isAr ? 'مصباح خيزران منسوج' : isFr ? 'Suspension rotin tressé' : 'Woven Rattan Pendant',
        meta: isAr ? 'إضاءة طبيعية' : isFr ? 'Luminaire' : 'Natural Lighting',
        price: '280.00 TND',
        image: '/images/showcase/maison-lamp.webp',
        alt: 'Woven rattan pendant lamp',
      },
      {
        title: isAr ? 'بطانية قطن وافل' : isFr ? 'Plaid coton gaufré' : 'Sage Waffle Cotton Throw',
        meta: isAr ? 'منسوجات ناعمة' : isFr ? 'Linge de maison' : 'Soft Textiles',
        price: '165.00 TND',
        image: '/images/showcase/maison-throw.webp',
        alt: 'Sage waffle cotton throw blanket',
      },
      {
        title: isAr ? 'مزهرية طين نابل' : isFr ? 'Vase céramique Nabeul' : 'Glazed Clay Vessel',
        meta: isAr ? 'خزف يدوي' : isFr ? 'Atelier Nabeul' : 'Wheel-Thrown',
        price: '115.00 TND',
        image: '/images/showcase/maison-ceramic.webp',
        alt: 'Glazed Tunisian clay ceramic vessel',
      },
    ],
  };
}

function buildVoltDemo(locale: SupportedLocale): {
  ctx: StorefrontContext;
  products: PublicProduct[];
  categoryProductsBySlug: Record<string, PublicProduct[]>;
} {
  const isAr = locale === 'ar';
  const isFr = locale === 'fr';
  const brandName = isAr ? 'فولت تك' : 'VoltTech';
  const categories: PublicCategory[] = [
    { id: 'demo-v-1', name: isAr ? 'الهواتف' : isFr ? 'Smartphones' : 'Smartphones', slug: 'smartphones', description: '', image_url: '/images/starter/volt-hero.webp', sort_order: 1 },
    { id: 'demo-v-2', name: isAr ? 'الحواسيب' : isFr ? 'PC Portables' : 'Laptops', slug: 'laptops', description: '', image_url: '/images/volt/volt-laptop.webp', sort_order: 2 },
    { id: 'demo-v-3', name: isAr ? 'الصوتيات' : isFr ? 'Audio' : 'Audio', slug: 'audio', description: '', image_url: '/images/volt/volt-audio-violet.webp', sort_order: 3 },
    { id: 'demo-v-4', name: isAr ? 'الكاميرات' : isFr ? 'Caméras' : 'Cameras', slug: 'cameras', description: '', image_url: '/images/volt/volt-camera-lime.webp', sort_order: 4 },
    { id: 'demo-v-5', name: isAr ? 'ساعات ذكية' : isFr ? 'Montres' : 'Smartwatches', slug: 'smartwatches', description: '', image_url: null, sort_order: 5 },
    { id: 'demo-v-6', name: isAr ? 'ألعاب' : isFr ? 'Gaming' : 'Gaming', slug: 'gaming', description: '', image_url: null, sort_order: 6 },
    { id: 'demo-v-7', name: isAr ? 'إكسسوارات' : isFr ? 'Accessoires' : 'Accessories', slug: 'accessories', description: '', image_url: null, sort_order: 7 },
    { id: 'demo-v-8', name: isAr ? 'أجهزة لوحية' : isFr ? 'Tablettes' : 'Tablets', slug: 'tablets', description: '', image_url: null, sort_order: 8 },
  ];

  const baseMeta = {
    store_id: 'demo-volt',
    description: '',
    short_description: '',
    seo_title: '',
    seo_description: '',
  };
  const products: PublicProduct[] = [
    {
      ...baseMeta,
      id: 'demo-vp-1', name: isAr ? 'حاسوب ألترا بوك 14' : isFr ? 'Ultrabook Air 14"' : 'Ultrabook Air 14"', slug: 'ultrabook-air-14',
      product_type: 'simple', brand: 'Volt', sku: 'VLT-LT-14', price: '3299.00', currency_code: 'TND', in_stock: true, available_quantity: 12,
      image_url: '/images/volt/volt-laptop.webp', image_alt: 'Ultrabook Air 14', variants: [], categories: categories.slice(1, 2),
    },
    {
      ...baseMeta,
      id: 'demo-vp-2', name: isAr ? 'سماعات ستوديو برو ANC' : isFr ? 'Casque Studio Pro ANC' : 'Studio Pro ANC Headphones', slug: 'studio-pro-anc',
      product_type: 'simple', brand: 'Volt', sku: 'VLT-AU-02', price: '549.00', compare_at_price: '699.00', currency_code: 'TND', in_stock: true, available_quantity: 20,
      image_url: '/images/volt/volt-audio-violet.webp', image_alt: 'Studio Pro ANC Headphones', variants: [], categories: categories.slice(2, 3),
    },
    {
      ...baseMeta,
      id: 'demo-vp-3', name: isAr ? 'كاميرا ميرورليس R50' : isFr ? 'Caméra Mirrorless R50' : 'Mirrorless Camera R50', slug: 'mirrorless-r50',
      product_type: 'simple', brand: 'Volt', sku: 'VLT-CM-50', price: '2199.00', currency_code: 'TND', in_stock: true, available_quantity: 6,
      image_url: '/images/volt/volt-camera-lime-sq.webp', image_alt: 'Mirrorless Camera R50', variants: [], categories: categories.slice(3, 4),
    },
    {
      ...baseMeta,
      id: 'demo-vp-4', name: isAr ? 'سماعات أير ويف اللاسلكية' : isFr ? 'Casque AirWave Wireless' : 'AirWave Wireless Headphones', slug: 'airwave-wireless',
      product_type: 'simple', brand: 'Volt', sku: 'VLT-AU-08', price: '389.00', compare_at_price: '449.00', currency_code: 'TND', in_stock: true, available_quantity: 15,
      image_url: '/images/volt/volt-audio-ice-sq.webp', image_alt: 'AirWave Wireless Headphones', variants: [], categories: categories.slice(2, 3),
    },
    {
      ...baseMeta,
      id: 'demo-vp-5', name: isAr ? 'باقة الأجهزة الذكية' : isFr ? 'Pack Essentiels Smart' : 'Smart Essentials Bundle', slug: 'smart-essentials-bundle',
      product_type: 'simple', brand: 'Volt', sku: 'VLT-BD-01', price: '1899.00', currency_code: 'TND', in_stock: true, available_quantity: 8,
      image_url: '/images/starter/volt-hero.webp', image_alt: 'Smart Essentials Bundle', variants: [], categories: categories.slice(0, 1),
    },
  ];

  const doc: ThemeConfigDocument = {
    global_settings: {
      branding: {
        brand_name: brandName,
        tagline: isAr ? 'أجهزة ذكية وصوتيات عالية الدقة.' : isFr ? 'Appareils connectés et audio haute précision.' : 'Smart devices, precision audio, and everyday tech essentials.',
        logo_url: null,
        announcement: isAr ? 'توصيل متتبّع والدفع عند الاستلام' : isFr ? 'Livraison suivie & paiement à la livraison' : 'Tracked delivery & transparent COD checkout',
      },
      tokens: {
        palette_preset: 'volt_electric',
        bg_canvas: '#FFFFFF',
        bg_surface: '#FFFFFF',
        bg_muted: '#F5F4FA',
        header_bg: '#FFFFFF',
        text_ink: '#0A0A14',
        text_muted: '#5B5B73',
        border_hairline: '#E6E6F0',
        accent_primary: '#5B2EFF',
        accent_secondary: '#0A0A14',
        font_preset: 'volt_geometric',
        radius_preset: 'rounded',
      },
      header: { show_search: true, search_placeholder: isAr ? 'ابحث عن المنتجات...' : isFr ? 'Rechercher un produit...' : 'Search products...', show_order_lookup: true },
      footer: { support_note: isAr ? 'مواصفات دقيقة ودفع عند الاستلام' : isFr ? 'Fiches vérifiées · Paiement à la livraison' : 'Verified specifications · Cash on Delivery', show_store_meta: true },
      seo: { title: `${brandName} — Electronics`, description: 'Electronics & Smart Devices' },
    },
    pages: {
      home: {
        sections: [
          {
            id: 'hero-main', type: 'hero_showcase', enabled: true,
            settings: {
              heading: isAr ? 'تكنولوجيا المستقبل اليوم.' : isFr ? 'La technologie d’aujourd’hui.' : 'Future Technology Today.',
              subheading: isAr ? 'اكتشف أحدث الأجهزة الذكية والصوتيات الاحترافية.' : isFr ? 'Découvrez les derniers appareils connectés et l’audio studio.' : 'Explore the latest smart devices and studio audio.',
              primary_cta_label: isAr ? 'تسوّق الآن' : isFr ? 'Découvrir' : 'Shop Now',
              primary_cta_href: '#catalog',
              secondary_cta_label: isAr ? 'تتبّع الطلب' : isFr ? 'Suivre' : 'Track Order',
              secondary_cta_href: '#orders',
              image_url: '/images/starter/volt-hero.webp',
              image_alt: 'Volt studio electronics hero',
              show_search_bar: false,
              highlights: isAr ? ['توصيل سريع', 'مخزون مباشر', 'دفع عند الاستلام'] : isFr ? ['Livraison rapide', 'Stock réel', 'Paiement à la livraison'] : ['Fast Delivery', 'Live Inventory', 'Secure Checkout'],
            },
          },
          {
            id: 'categories-overview', type: 'category_grid', enabled: true,
            settings: { heading: isAr ? 'مجموعات مختارة' : isFr ? 'Collections phares' : 'Featured Collections', subheading: '', max_items: 8, layout: 'grid' },
          },
          {
            id: 'spotlight-banner', type: 'promo_banner', enabled: true,
            settings: { label: isAr ? 'مختارات مميزة' : isFr ? 'Focus' : 'Featured Pick', title: isAr ? 'أداء فائق.' : isFr ? 'Puissance pure.' : 'Engineered for Performance.', description: isAr ? 'حواسيب وصوتيات متطورة لكل يوم.' : isFr ? 'Conçu pour créer et travailler.' : 'Power through work, gaming, and daily listening.', cta_label: isAr ? 'تسوّق الآن' : isFr ? 'Découvrir' : 'Shop Now', cta_href: '#catalog', tone: 'accent' },
          },
          {
            id: 'featured-newest', type: 'featured_products', enabled: true,
            settings: { heading: isAr ? 'أحدث الإصدارات' : isFr ? 'Nouveautés' : 'New Arrivals', subheading: '', filter: 'newest', category_slug: null, limit: 4, columns: 4 },
          },
          {
            id: 'store-standards', type: 'feature_strip', enabled: true,
            settings: {
              heading: '',
              items: [
                { title: isAr ? 'دفع آمن' : isFr ? 'Paiement sécurisé' : 'Secure Checkout', description: isAr ? 'حساب شفاف قبل التأكيد.' : isFr ? 'Totaux vérifiés serveur.' : 'Server-verified totals.', icon: 'shield' },
                { title: isAr ? 'توصيل سريع' : isFr ? 'Livraison rapide' : 'Fast Delivery', description: isAr ? 'شحن متتبّع لكل المناطق.' : isFr ? 'Expédition suivie.' : 'Tracked shipping nationwide.', icon: 'truck' },
                { title: isAr ? 'مواصفات دقيقة' : isFr ? 'Fiches claires' : 'Clear Specs', description: isAr ? 'تفاصيل كاملة لكل جهاز.' : isFr ? 'Détails et stock réels.' : 'Verified details & stock.', icon: 'gauge' },
                { title: isAr ? 'تتبّع سهل' : isFr ? 'Suivi simple' : 'Easy Tracking', description: isAr ? 'حالة طلبك برمز المرجع.' : isFr ? 'Suivez par référence.' : 'Track anytime by reference.', icon: 'check' },
              ],
            },
          },
          {
            id: 'brand-story', type: 'brand_story', enabled: true,
            settings: {
              heading: isAr ? 'وضوح في كل تفصيل.' : isFr ? 'Pensé pour la clarté.' : 'Built for clarity.',
              body: isAr ? 'كل منتج يعرض مواصفات واضحة وتوفر مباشر وتكلفة شفافة عند الطلب.' : isFr ? 'Spécifications vérifiées, stock réel et livraison transparente.' : 'Every listing presents verified specs, live stock status, and transparent COD totals.',
              image_url: null, image_alt: '',
              callouts: [
                { label: isAr ? 'الكتالوج' : isFr ? 'Catalogue' : 'Catalog', value: isAr ? 'تقنية منتقاة' : isFr ? 'Tech choisie' : 'Curated tech' },
                { label: isAr ? 'المخزون' : isFr ? 'Stock' : 'Stock', value: isAr ? 'مباشر' : isFr ? 'Temps réel' : 'Live inventory' },
                { label: isAr ? 'الدفع' : isFr ? 'Paiement' : 'Checkout', value: isAr ? 'عند الاستلام' : isFr ? 'À la livraison' : 'Transparent COD' },
              ],
            },
          },
        ],
      },
      catalog: { sections: [], settings: { grid_columns: 4, show_sku_on_cards: true, show_stock_badge: true, show_category_pills: true } },
      product: { sections: [], settings: { show_specs_table: true, show_weight: true, show_compatibility_notice: false } },
    },
  };

  const payload: PublicThemeResolution = {
    store_id: 'demo-volt',
    store_name: brandName,
    store_slug: 'volt-demo',
    currency_code: 'TND',
    time_zone: 'Africa/Tunis',
    domain: 'demo.arbah.tn',
    theme_key: 'volt',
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
        store_id: 'demo-volt',
        tenant_id: 'demo',
        store_name: brandName,
        store_slug: 'volt-demo',
        currency_code: 'TND',
        time_zone: 'Africa/Tunis',
        domain: 'demo.arbah.tn',
        public_settings: {},
      },
      theme,
      themeKey: 'volt' as ThemeKey,
      isPreview: false,
      previewRevision: null,
      categories,
      cartItemCount: 0,
      locale,
      dir: getLocaleDirection(locale),
      localeConfig,
      basePathname: '/showcase/volt',
      hreflangLinks: buildHreflangLinks({ domain: 'demo.arbah.tn', basePathname: '/showcase/volt', config: localeConfig }),
      localeHref: (path) => buildLocalizedPathname(path.startsWith('#') ? `/showcase/volt${path}` : path, locale, localeConfig.default_locale),
      t: createTranslator(locale),
    },
    products,
    categoryProductsBySlug: {},
  };
}

function buildAtelierDemo(locale: SupportedLocale): {
  ctx: StorefrontContext;
  products: PublicProduct[];
  categoryProductsBySlug: Record<string, PublicProduct[]>;
} {
  const isAr = locale === 'ar';
  const isFr = locale === 'fr';
  const brandName = isAr ? 'أتيليه بيوتي' : 'Atelier';
  const categories: PublicCategory[] = [
    { id: 'demo-a-1', name: isAr ? 'العناية بالبشرة' : isFr ? 'Soins visage' : 'Skincare', slug: 'skincare', description: isAr ? 'سيرومات ومنظفات يومية' : isFr ? 'Sérums & nettoyants' : 'Serums & daily cleansers', image_url: '/images/atelier/atelier-serum.webp', sort_order: 1 },
    { id: 'demo-a-2', name: isAr ? 'المكياج' : isFr ? 'Maquillage' : 'Makeup', slug: 'makeup', description: isAr ? 'أحمر شفاه ولمسات ناعمة' : isFr ? 'Teints & lèvres velours' : 'Velvet lips & soft tints', image_url: '/images/atelier/atelier-lipstick.webp', sort_order: 2 },
    { id: 'demo-a-3', name: isAr ? 'الترطيب' : isFr ? 'Hydratation' : 'Moisturizers', slug: 'moisturizers', description: isAr ? 'كريمات مرطّبة لكل يوم' : isFr ? 'Crèmes douces jour & nuit' : 'Barrier-loving daily creams', image_url: '/images/atelier/atelier-cream.webp', sort_order: 3 },
    { id: 'demo-a-4', name: isAr ? 'الهدايا' : isFr ? 'Coffrets' : 'Gift Sets', slug: 'gift-sets', description: isAr ? 'مجموعات روتين متكاملة' : isFr ? 'Rituels prêts à offrir' : 'Curated routine bundles', image_url: '/images/atelier/atelier-giftbag.webp', sort_order: 4 },
  ];

  const baseMeta = { store_id: 'demo-atelier', description: '', short_description: '', seo_title: '', seo_description: '' };
  const products: PublicProduct[] = [
    {
      ...baseMeta, id: 'demo-ap-1',
      name: isAr ? 'سيروم الإشراقة اليومي' : isFr ? 'Sérum Éclat Radieux' : 'Glow Radiance Serum',
      short_description: isAr ? 'إشراقة وترطيب خفيف' : isFr ? 'Éclat & hydratation légère' : 'Brightening & daily glow',
      slug: 'glow-radiance-serum',
      product_type: 'simple', brand: 'Atelier', sku: 'ATL-SR-01', price: '89.00', compare_at_price: '115.00', currency_code: 'TND', in_stock: true, available_quantity: 18,
      image_url: '/images/atelier/atelier-serum.webp', image_alt: 'Glow Radiance Serum', variants: [], categories: categories.slice(0, 1),
    },
    {
      ...baseMeta, id: 'demo-ap-2',
      name: isAr ? 'أحمر شفاه مخملي روز' : isFr ? 'Rouge à Lèvres Velours' : 'Matte Rose Lipstick',
      short_description: isAr ? 'لون ناعم ومريح للشفاه' : isFr ? 'Fini mat doux & velouté' : 'Soft rose-nude velvet finish',
      slug: 'matte-rose-lipstick',
      product_type: 'simple', brand: 'Atelier', sku: 'ATL-LP-04', price: '54.00', compare_at_price: '69.00', currency_code: 'TND', in_stock: true, available_quantity: 25,
      image_url: '/images/atelier/atelier-lipstick.webp', image_alt: 'Matte Rose Lipstick', variants: [], categories: categories.slice(1, 2),
    },
    {
      ...baseMeta, id: 'demo-ap-3',
      name: isAr ? 'كريم الترطيب الليلي' : isFr ? 'Crème Hydratation Douce' : 'Hydra Rose Moisturizer',
      short_description: isAr ? 'ترطيب عميق بملمس خفيف' : isFr ? 'Hydratation longue durée' : 'Deep moisture, silky texture',
      slug: 'hydra-rose-moisturizer',
      product_type: 'simple', brand: 'Atelier', sku: 'ATL-CR-02', price: '76.00', currency_code: 'TND', in_stock: true, available_quantity: 14,
      image_url: '/images/atelier/atelier-cream.webp', image_alt: 'Hydra Rose Moisturizer', variants: [], categories: categories.slice(2, 3),
    },
    {
      ...baseMeta, id: 'demo-ap-4',
      name: isAr ? 'مجموعة العناية الفاخرة' : isFr ? 'Coffret Rituel Beauté' : 'Signature Care Gift Set',
      short_description: isAr ? 'روتين متكامل في عبوة أنيقة' : isFr ? 'Routine complète en coffret' : 'Complete ritual, gift ready',
      slug: 'signature-care-gift-set',
      product_type: 'simple', brand: 'Atelier', sku: 'ATL-GF-09', price: '165.00', currency_code: 'TND', in_stock: true, available_quantity: 9,
      image_url: '/images/atelier/atelier-giftbag.webp', image_alt: 'Signature Care Gift Set', variants: [], categories: categories.slice(3, 4),
    },
    {
      ...baseMeta, id: 'demo-ap-5',
      name: isAr ? 'روتين الإشراقة المتكامل' : isFr ? 'Trio Éclat Quotidien' : 'Daily Glow Routine Trio',
      short_description: isAr ? 'ثلاث خطوات لبشرة متوازنة' : isFr ? '3 étapes pour une peau nette' : 'Three steps for calm skin',
      slug: 'daily-glow-trio',
      product_type: 'simple', brand: 'Atelier', sku: 'ATL-TR-03', price: '198.00', currency_code: 'TND', in_stock: true, available_quantity: 10,
      image_url: '/images/atelier/atelier-banner.webp', image_alt: 'Daily Glow Routine Trio', variants: [], categories: categories.slice(0, 1),
    },
    {
      ...baseMeta, id: 'demo-ap-6',
      name: isAr ? 'مرطّب الورد النقي' : isFr ? 'Soin Rose Purifiant' : 'Velvet Rose Cream',
      short_description: isAr ? 'تهدئة وترطيب لطيف' : isFr ? 'Apaise & nourrit en douceur' : 'Soothing everyday hydration',
      slug: 'velvet-rose-cream',
      product_type: 'simple', brand: 'Atelier', sku: 'ATL-CR-06', price: '68.00', currency_code: 'TND', in_stock: true, available_quantity: 12,
      image_url: '/images/atelier/atelier-cream.webp', image_alt: 'Velvet Rose Cream', variants: [], categories: categories.slice(2, 3),
    },
    {
      ...baseMeta, id: 'demo-ap-7',
      name: isAr ? 'سيروم النياسيناميد' : isFr ? 'Sérum Niacinamide' : 'Niacinamide Glow Drops',
      short_description: isAr ? 'موازنة وتنعيم البشرة' : isFr ? 'Équilibre & lisse le grain' : 'Balances & refines texture',
      slug: 'niacinamide-glow-drops',
      product_type: 'simple', brand: 'Atelier', sku: 'ATL-SR-08', price: '82.00', currency_code: 'TND', in_stock: true, available_quantity: 16,
      image_url: '/images/atelier/atelier-serum.webp', image_alt: 'Niacinamide Glow Drops', variants: [], categories: categories.slice(0, 1),
    },
    {
      ...baseMeta, id: 'demo-ap-8',
      name: isAr ? 'تينت الشفاه الناعم' : isFr ? 'Encre à Lèvres Rose' : 'Soft Matte Lip Tint',
      short_description: isAr ? 'ثبات لطيف ولون طبيعي' : isFr ? 'Tenue légère & teinte rose' : 'Weightless natural rose tint',
      slug: 'soft-matte-lip-tint',
      product_type: 'simple', brand: 'Atelier', sku: 'ATL-LP-11', price: '49.00', currency_code: 'TND', in_stock: true, available_quantity: 22,
      image_url: '/images/atelier/atelier-lipstick.webp', image_alt: 'Soft Matte Lip Tint', variants: [], categories: categories.slice(1, 2),
    },
  ];

  const doc: ThemeConfigDocument = {
    global_settings: {
      branding: {
        brand_name: brandName,
        tagline: isAr ? 'مستحضرات عناية بالبشرة وجمال بتصميم هادئ وتفاصيل واضحة.' : isFr ? 'Soins visage, maquillage et rituels quotidiens épurés.' : 'Thoughtful skincare and beauty essentials crafted for calm, radiant routines.',
        logo_url: null,
        announcement: null,
      },
      tokens: {
        palette_preset: 'atelier_blush',
        bg_canvas: '#FDF8F9',
        bg_surface: '#FFFFFF',
        bg_muted: '#FCECF1',
        header_bg: '#FFFFFF',
        text_ink: '#2D1C22',
        text_muted: '#6E5860',
        border_hairline: '#F2DEE4',
        accent_primary: '#D94B72',
        accent_secondary: '#58323E',
        font_preset: 'atelier_serif',
        radius_preset: 'rounded',
      },
      header: { show_search: true, search_placeholder: isAr ? 'ابحثي عن العناية بالبشرة، المكياج...' : isFr ? 'Rechercher soins, maquillage...' : 'Search skincare, makeup, haircare...', show_order_lookup: true },
      footer: { support_note: isAr ? 'منتجات أصلية · توصيل متتبّع والدفع عند الاستلام' : isFr ? 'Produits authentiques · Livraison suivie & COD' : 'Authentic goods · Tracked delivery & Cash on Delivery', show_store_meta: true },
      seo: { title: `${brandName} — Beauty & Skincare`, description: 'Skincare & Cosmetics' },
    },
    pages: {
      home: {
        sections: [
          {
            id: 'hero-main', type: 'hero_showcase', enabled: true,
            settings: {
              heading: isAr ? 'بشرة صحية وإشراقة تبدأ هنا.' : isFr ? 'Une peau saine commence ici.' : 'Healthy Skin Starts Here.',
              subheading: isAr ? 'تركيبات لطيفة وعناية يومية واضحة تبرز جمالكِ الطبيعي بثقة.' : isFr ? 'Des soins épurés et efficaces conçus pour révéler votre éclat naturel.' : 'Clean, considered skincare and beauty essentials designed to reveal your natural glow.',
              primary_cta_label: isAr ? 'تسوّقي الأكثر طلبًا' : isFr ? 'Voir les essentiels' : 'Shop Bestsellers',
              primary_cta_href: '#catalog',
              secondary_cta_label: isAr ? 'استكشفي الروتين' : isFr ? 'Découvrir la routine' : 'Explore Routine',
              secondary_cta_href: '/products',
              image_url: '/images/starter/beauty-hero.webp',
              image_alt: 'Radiant natural beauty portrait',
              show_search_bar: false,
              highlights: isAr ? ['أصلي 100%', 'تفاصيل واضحة', 'الدفع عند الاستلام'] : isFr ? ['100% Authentique', 'Fiches claires', 'Paiement à la livraison'] : ['100% Original', 'Clear Details', 'Cash on Delivery'],
            },
          },
          {
            id: 'brand-story', type: 'brand_story', enabled: true,
            settings: {
              heading: isAr ? 'عناية لطيفة تحترم بشرتكِ وروتينكِ.' : isFr ? 'Des soins pensés pour votre peau au quotidien.' : 'Skincare crafted for calm, radiant rituals.',
              body: isAr ? 'نختار مستحضرات بتركيبات واضحة وتفاصيل شفافة ومخزون مباشر حتى تبني روتينًا يوميًا بثقة وبساطة.' : isFr ? 'Nous privilégions la clarté des formules, le stock réel et un accompagnement attentif pour des routines simples et sereines.' : 'We curate clean, effective essentials with clear product details, live availability, and simple everyday routines — without compromise.',
              image_url: '/images/atelier/atelier-banner.webp',
              image_alt: 'Minimal skincare bottles arranged in soft blush daylight',
              callouts: [
                { label: isAr ? 'التركيبات' : isFr ? 'Sélection' : 'Curation', value: isAr ? 'منتجات أصلية' : isFr ? 'Soins authentiques' : 'Authentic goods' },
                { label: isAr ? 'المخزون' : isFr ? 'Stock' : 'Inventory', value: isAr ? 'محدّث مباشر' : isFr ? 'Temps réel' : 'Live counts' },
                { label: isAr ? 'الدفع' : isFr ? 'Paiement' : 'Checkout', value: isAr ? 'عند الاستلام' : isFr ? 'À la livraison' : 'Transparent COD' },
              ],
            },
          },
          {
            id: 'store-standards', type: 'feature_strip', enabled: true,
            settings: {
              heading: '',
              items: [
                { title: isAr ? 'أصلي 100%' : isFr ? '100% authentique' : 'Authentic Selection', description: isAr ? 'تفاصيل واضحة ومخزون موثّق.' : isFr ? 'Fiches et stock vérifiés.' : 'Verified listings and live stock.', icon: 'shield' },
                { title: isAr ? 'توصيل متتبّع' : isFr ? 'Livraison suivie' : 'Tracked Delivery', description: isAr ? 'شحن موثوق لجميع المناطق.' : isFr ? 'Expédition suivie partout.' : 'Reliable nationwide shipping.', icon: 'truck' },
                { title: isAr ? 'استبدال سهل' : isFr ? 'Retours simples' : 'Easy Returns', description: isAr ? 'دعم واضح في كل خطوة.' : isFr ? 'Accompagnement attentif.' : 'Clear and simple order support.', icon: 'gauge' },
                { title: isAr ? 'دفع شفاف' : isFr ? 'Paiement transparent' : 'Cash on Delivery', description: isAr ? 'إجمالي محسوب بدقة عند الطلب.' : isFr ? 'Total vérifié serveur.' : 'Server-calculated checkout totals.', icon: 'check' },
              ],
            },
          },
          {
            id: 'categories-overview', type: 'category_grid', enabled: true,
            settings: {
              heading: isAr ? 'اكتشفي العناية الأنسب لبشرتكِ.' : isFr ? 'Trouvez le soin fait pour vous.' : 'Discover the care that fits your skin.',
              subheading: isAr ? 'تصفّحي أقسامنا للوصول السريع إلى السيرومات والمرطّبات والمكياج.' : isFr ? 'Parcourez nos catégories pour composer votre routine visage et maquillage.' : 'Browse by ritual to quickly find serums, moisturizers, makeup, and curated sets.',
              max_items: 4,
              layout: 'grid',
            },
          },
          {
            id: 'featured-newest', type: 'featured_products', enabled: true,
            settings: { heading: isAr ? 'الأكثر طلبًا' : isFr ? 'Nos incontournables' : 'Bestsellers', subheading: '', filter: 'newest', category_slug: null, limit: 8, columns: 4 },
          },
          {
            id: 'spotlight-banner', type: 'promo_banner', enabled: true,
            settings: { label: isAr ? 'روتين متكامل' : isFr ? 'Votre rituel' : 'Routine Builder', title: isAr ? 'ابنِ روتين العناية المثالي لكِ' : isFr ? 'Composez votre routine idéale' : 'Build your perfect daily routine', description: isAr ? 'مستحضرات متناسقة لترطيب وإشراقة متوازنة كل يوم.' : isFr ? 'Des essentiels complémentaires pour une peau douce et lumineuse.' : 'Simple, paired essentials designed for calm and balanced everyday care.', cta_label: isAr ? 'تسوّقي الآن' : isFr ? 'Découvrir' : 'Shop Now', cta_href: '#catalog', tone: 'accent' },
          },
          {
            id: 'faq-main', type: 'faq_or_notices', enabled: true,
            settings: {
              heading: isAr ? 'كل ما تحتاجين معرفته' : isFr ? 'Tout ce qu’il faut savoir' : 'Everything You Need to Know',
              items: [
                { question: isAr ? 'كيف أتتبّع طلبي؟' : isFr ? 'Comment suivre ma commande ?' : 'How do I track my order?', answer: isAr ? 'استخدمي صفحة تتبّع الطلب وأدخلي رقم المرجع للحصول على الحالة المباشرة.' : isFr ? 'Utilisez la page Suivre ma commande avec votre référence pour voir le statut en direct.' : 'Open the Track Order page and enter your order reference to view live dispatch updates.' },
                { question: isAr ? 'هل يتوفر الدفع عند الاستلام؟' : isFr ? 'Le paiement à la livraison est-il disponible ?' : 'Is Cash on Delivery available?', answer: isAr ? 'نعم، مع إجمالي شفاف محسوب بالكامل قبل تأكيد الطلب.' : isFr ? 'Oui, avec un total transparent calculé côté serveur avant validation.' : 'Yes. Totals, shipping, and discounts are transparently calculated before you confirm.' },
                { question: isAr ? 'هل الأسعار والمخزون محدّثان؟' : isFr ? 'Les prix et stocks sont-ils à jour ?' : 'Are stock levels live?', answer: isAr ? 'نعم، يتم تحديث التوفر مباشرة من مخزون المتجر.' : isFr ? 'Oui, les quantités reflètent directement le stock réel de la boutique.' : 'Yes. Product availability reflects live store inventory at checkout.' },
              ],
            },
          },
        ],
      },
      catalog: { sections: [], settings: { grid_columns: 4, show_sku_on_cards: false, show_stock_badge: true, show_category_pills: true } },
      product: { sections: [], settings: { show_specs_table: true, show_weight: true, show_compatibility_notice: false } },
    },
  };

  const payload: PublicThemeResolution = {
    store_id: 'demo-atelier', store_name: brandName, store_slug: 'atelier-demo',
    currency_code: 'TND', time_zone: 'Africa/Tunis', domain: 'demo.arbah.tn',
    theme_key: 'atelier', theme_version: '1.0.0', revision: 1, is_draft: false, config: doc,
    locale: { default_locale: locale, enabled_locales: ['en', 'fr', 'ar'], show_language_switcher: true },
  };
  const localeConfig = resolveStoreLocaleConfig(payload.locale);
  const theme = resolveConfiguredTheme(payload, locale, localeConfig.default_locale);

  return {
    ctx: {
      ok: true, host: 'demo.arbah.tn',
      store: { store_id: 'demo-atelier', tenant_id: 'demo', store_name: brandName, store_slug: 'atelier-demo', currency_code: 'TND', time_zone: 'Africa/Tunis', domain: 'demo.arbah.tn', public_settings: {} },
      theme, themeKey: 'atelier' as ThemeKey, isPreview: false, previewRevision: null,
      categories, cartItemCount: 0, locale, dir: getLocaleDirection(locale), localeConfig,
      basePathname: '/showcase/atelier',
      hreflangLinks: buildHreflangLinks({ domain: 'demo.arbah.tn', basePathname: '/showcase/atelier', config: localeConfig }),
      localeHref: (path) => buildLocalizedPathname(path.startsWith('#') ? `/showcase/atelier${path}` : path, locale, localeConfig.default_locale),
      t: createTranslator(locale),
    },
    products,
    categoryProductsBySlug: {},
  };
}

function buildMaisonDemo(locale: SupportedLocale): {
  ctx: StorefrontContext;
  products: PublicProduct[];
  categoryProductsBySlug: Record<string, PublicProduct[]>;
} {
  const isAr = locale === 'ar';
  const isFr = locale === 'fr';
  const brandName = isAr ? 'دار ميزون' : 'Nordic';
  const categories: PublicCategory[] = [
    { id: 'demo-m-1', name: isAr ? 'غرفة المعيشة' : isFr ? 'Salon' : 'Living Room', slug: 'living-room', description: '', image_url: '/images/maison/maison-sofa.webp', sort_order: 1 },
    { id: 'demo-m-2', name: isAr ? 'غرفة النوم' : isFr ? 'Chambre' : 'Bedroom', slug: 'bedroom', description: '', image_url: '/images/maison/maison-bedroom.webp', sort_order: 2 },
    { id: 'demo-m-3', name: isAr ? 'الطاولات' : isFr ? 'Tables' : 'Tables', slug: 'tables', description: '', image_url: '/images/showcase/maison-table.webp', sort_order: 3 },
    { id: 'demo-m-4', name: isAr ? 'الإضاءة' : isFr ? 'Luminaires' : 'Lighting', slug: 'lighting', description: '', image_url: '/images/showcase/maison-lamp.webp', sort_order: 4 },
    { id: 'demo-m-5', name: isAr ? 'المنسوجات' : isFr ? 'Textiles' : 'Textiles', slug: 'textiles', description: '', image_url: '/images/showcase/maison-throw.webp', sort_order: 5 },
    { id: 'demo-m-6', name: isAr ? 'الخزف والديكور' : isFr ? 'Céramique' : 'Decor', slug: 'decor', description: '', image_url: '/images/showcase/maison-ceramic.webp', sort_order: 6 },
  ];

  const baseMeta = { store_id: 'demo-maison', description: '', short_description: '', seo_title: '', seo_description: '' };
  const products: PublicProduct[] = [
    {
      ...baseMeta, id: 'demo-mp-1',
      name: isAr ? 'أريكة لونا كتان' : isFr ? 'Canapé Luna en lin' : 'Luna Linen Sofa', slug: 'luna-linen-sofa',
      product_type: 'simple', brand: 'Maison', sku: 'MSN-SF-01', price: '1890.00', currency_code: 'TND', in_stock: true, available_quantity: 5,
      image_url: '/images/maison/maison-sofa.webp', image_alt: 'Luna Linen Sofa', variants: [], categories: categories.slice(0, 1),
    },
    {
      ...baseMeta, id: 'demo-mp-2',
      name: isAr ? 'طاولة قهوة خشب زيتون' : isFr ? 'Table basse bois d’olivier' : 'Olivewood Side Table', slug: 'olivewood-side-table',
      product_type: 'simple', brand: 'Maison', sku: 'MSN-TB-04', price: '540.00', currency_code: 'TND', in_stock: true, available_quantity: 9,
      image_url: '/images/showcase/maison-table.webp', image_alt: 'Olivewood Side Table', variants: [], categories: categories.slice(2, 3),
    },
    {
      ...baseMeta, id: 'demo-mp-3',
      name: isAr ? 'مصباح خيزران منسوج' : isFr ? 'Suspension rotin tressé' : 'Woven Rattan Pendant', slug: 'woven-rattan-pendant',
      product_type: 'simple', brand: 'Maison', sku: 'MSN-LM-02', price: '280.00', currency_code: 'TND', in_stock: true, available_quantity: 12,
      image_url: '/images/showcase/maison-lamp.webp', image_alt: 'Woven Rattan Pendant', variants: [], categories: categories.slice(3, 4),
    },
    {
      ...baseMeta, id: 'demo-mp-4',
      name: isAr ? 'سرير بلوط نورديك' : isFr ? 'Lit plateforme chêne' : 'Nordic Oak Bed Frame', slug: 'nordic-oak-bed-frame',
      product_type: 'simple', brand: 'Maison', sku: 'MSN-BD-07', price: '1490.00', compare_at_price: '1690.00', currency_code: 'TND', in_stock: true, available_quantity: 4,
      image_url: '/images/maison/maison-bedroom.webp', image_alt: 'Nordic Oak Bed Frame', variants: [], categories: categories.slice(1, 2),
    },
  ];

  const doc: ThemeConfigDocument = {
    global_settings: {
      branding: {
        brand_name: brandName,
        tagline: isAr ? 'أثاث عصري دافئ لمساحات منزلية هادئة ومريحة.' : isFr ? 'Mobilier intemporel pour des intérieurs apaisants.' : 'Thoughtfully crafted furniture for calmer, warmer living spaces.',
        logo_url: null,
        announcement: isAr ? 'خامات طبيعية · توصيل متتبّع ودفع عند الاستلام' : isFr ? 'Matières naturelles · Livraison suivie et paiement à la livraison' : 'Natural materials · Tracked delivery & transparent COD totals',
      },
      tokens: {
        palette_preset: 'maison_nordic',
        bg_canvas: '#FAF8F4',
        bg_surface: '#FFFFFF',
        bg_muted: '#EFE9DF',
        header_bg: '#FFFFFF',
        text_ink: '#24201B',
        text_muted: '#6E655A',
        border_hairline: '#E6DDD0',
        accent_primary: '#7C5A3E',
        accent_secondary: '#3E463B',
        font_preset: 'maison_sans',
        radius_preset: 'soft',
      },
      header: { show_search: true, search_placeholder: isAr ? 'ابحث عن الأثاث...' : isFr ? 'Rechercher un meuble...' : 'Search sofas, chairs, tables...', show_order_lookup: true },
      footer: { support_note: isAr ? 'جودة تدوم ودفع عند الاستلام' : isFr ? 'Savoir-faire durable · Paiement à la livraison' : 'Timeless craft · Cash on Delivery', show_store_meta: true },
      seo: { title: `${brandName} — Furniture & Home Living`, description: 'Furniture & Home Living' },
    },
    pages: {
      home: {
        sections: [
          {
            id: 'hero-main', type: 'hero_showcase', enabled: true,
            settings: {
              heading: isAr ? 'أثاث لمنزل أكثر هدوءًا ودفئًا' : isFr ? 'Du mobilier pour un intérieur apaisant' : 'Furniture for a Kinder, Calmer Home',
              subheading: isAr ? 'قطع مصممة بعناية لتجمع بين الراحة والخامات الطبيعية.' : isFr ? 'Des pièces pensées pour conjuguer confort et matières naturelles.' : 'Thoughtfully designed pieces that bring comfort, warm materials, and quiet clarity into your space.',
              primary_cta_label: isAr ? 'تسوّق الآن' : isFr ? 'Découvrir' : 'Shop Now',
              primary_cta_href: '#catalog',
              secondary_cta_label: isAr ? 'تتبّع الطلب' : isFr ? 'Suivre' : 'Track Order',
              secondary_cta_href: '#orders',
              image_url: '/images/maison/maison-bedroom.webp',
              image_alt: 'Sunlit Scandinavian bedroom with natural oak bed frame',
              show_search_bar: false,
              highlights: isAr ? ['خامات طبيعية', 'أبعاد واضحة', 'توصيل متتبّع'] : isFr ? ['Matières naturelles', 'Dimensions claires', 'Livraison suivie'] : ['Natural Materials', 'Clear Dimensions', 'Tracked Delivery'],
            },
          },
          {
            id: 'store-standards', type: 'feature_strip', enabled: true,
            settings: {
              heading: '',
              items: [
                { title: isAr ? 'خامات طبيعية' : isFr ? 'Matières choisies' : 'Thoughtful Materials', description: isAr ? 'خشب وكتان طبيعي.' : isFr ? 'Bois, lin et finitions.' : 'Selected wood & linen.', icon: 'check' },
                { title: isAr ? 'توصيل متتبّع' : isFr ? 'Livraison suivie' : 'Tracked Delivery', description: isAr ? 'شحن موثوق بكل المناطق.' : isFr ? 'Expédition fiable.' : 'Reliable nationwide shipping.', icon: 'truck' },
                { title: isAr ? 'استبدال سهل' : isFr ? 'Retours simples' : 'Easy Returns', description: isAr ? 'دعم واضح للعملاء.' : isFr ? 'Accompagnement clair.' : 'Clear order support.', icon: 'gauge' },
                { title: isAr ? 'دفع آمن' : isFr ? 'Paiement sécurisé' : 'Secure Checkout', description: isAr ? 'دفع عند الاستلام.' : isFr ? 'Total transparent.' : 'Transparent COD totals.', icon: 'shield' },
              ],
            },
          },
          {
            id: 'categories-overview', type: 'category_grid', enabled: true,
            settings: { heading: isAr ? 'أثاث يناسب كل مساحة' : isFr ? 'Du mobilier pour chaque espace' : 'Find Furniture for Every Space', subheading: '', max_items: 8, layout: 'grid' },
          },
          {
            id: 'spotlight-banner', type: 'promo_banner', enabled: true,
            settings: { label: isAr ? 'مجموعة مميزة' : isFr ? 'COLLECTION PHARE' : 'FEATURED COLLECTION', title: isAr ? 'مجموعة غرفة المعيشة' : isFr ? 'Collection Salon Moderne' : 'Modern Living Room Collection', description: isAr ? 'أرائك وطاولات وتفاصيل هادئة.' : isFr ? 'Canapés, tables basses et textures douces.' : 'Sofas, coffee tables, and calm textures designed for real life.', cta_label: isAr ? 'استكشف' : isFr ? 'Explorer' : 'Explore', cta_href: '#catalog', tone: 'accent' },
          },
          {
            id: 'featured-newest', type: 'featured_products', enabled: true,
            settings: { heading: isAr ? 'أكثر القطع طلبًا' : isFr ? 'Nos pièces favorites' : 'Our Most Loved Furniture', subheading: '', filter: 'newest', category_slug: null, limit: 4, columns: 4 },
          },
          {
            id: 'brand-story', type: 'brand_story', enabled: true,
            settings: {
              heading: isAr ? 'تصميم خالد لحياة عصرية' : isFr ? 'Un design intemporel pour la vie moderne' : 'Timeless Design for Modern Life',
              body: isAr ? 'نركز على التوازن والبساطة والخامات الطبيعية لصنع قطع تعيش معك طويلاً.' : isFr ? 'Des proportions justes, des matières chaleureuses et des pièces conçues pour durer.' : 'We create functional, serene furniture using warm natural materials and thoughtful craftsmanship.',
              image_url: '/images/showcase/maison-table.webp', image_alt: 'Sculpted solid olivewood table',
              callouts: [
                { label: isAr ? 'الخامات' : isFr ? 'Matières' : 'Materials', value: isAr ? 'بلوط وكتان طبيعي' : isFr ? 'Chêne & lin naturel' : 'Natural oak & linen' },
                { label: isAr ? 'الجودة' : isFr ? 'Finition' : 'Craft', value: isAr ? 'مصمّم ليدوم' : isFr ? 'Fait pour durer' : 'Built to last' },
                { label: isAr ? 'الدفع' : isFr ? 'Paiement' : 'Checkout', value: isAr ? 'عند الاستلام' : isFr ? 'À la livraison' : 'Transparent COD' },
              ],
            },
          },
        ],
      },
      catalog: { sections: [], settings: { grid_columns: 4, show_sku_on_cards: false, show_stock_badge: true, show_category_pills: true } },
      product: { sections: [], settings: { show_specs_table: true, show_weight: true, show_compatibility_notice: false } },
    },
  };

  const payload: PublicThemeResolution = {
    store_id: 'demo-maison', store_name: brandName, store_slug: 'maison-demo',
    currency_code: 'TND', time_zone: 'Africa/Tunis', domain: 'demo.arbah.tn',
    theme_key: 'maison', theme_version: '1.0.0', revision: 1, is_draft: false, config: doc,
    locale: { default_locale: locale, enabled_locales: ['en', 'fr', 'ar'], show_language_switcher: true },
  };
  const localeConfig = resolveStoreLocaleConfig(payload.locale);
  const theme = resolveConfiguredTheme(payload, locale, localeConfig.default_locale);

  return {
    ctx: {
      ok: true, host: 'demo.arbah.tn',
      store: { store_id: 'demo-maison', tenant_id: 'demo', store_name: brandName, store_slug: 'maison-demo', currency_code: 'TND', time_zone: 'Africa/Tunis', domain: 'demo.arbah.tn', public_settings: {} },
      theme, themeKey: 'maison' as ThemeKey, isPreview: false, previewRevision: null,
      categories, cartItemCount: 0, locale, dir: getLocaleDirection(locale), localeConfig,
      basePathname: '/showcase/maison',
      hreflangLinks: buildHreflangLinks({ domain: 'demo.arbah.tn', basePathname: '/showcase/maison', config: localeConfig }),
      localeHref: (path) => buildLocalizedPathname(path.startsWith('#') ? `/showcase/maison${path}` : path, locale, localeConfig.default_locale),
      t: createTranslator(locale),
    },
    products,
    categoryProductsBySlug: {},
  };
}

function buildMotionDemo(locale: SupportedLocale): {
  ctx: StorefrontContext;
  products: PublicProduct[];
  categoryProductsBySlug: Record<string, PublicProduct[]>;
} {
  const isAr = locale === 'ar';
  const isFr = locale === 'fr';
  const brandName = isAr ? 'موشن جيم' : 'PeakForce';
  const categories: PublicCategory[] = [
    { id: 'demo-g-1', name: isAr ? 'القوة' : isFr ? 'Force' : 'Strength', slug: 'strength', description: '', image_url: null, sort_order: 1 },
    { id: 'demo-g-2', name: isAr ? 'كارديو' : isFr ? 'Cardio' : 'Cardio', slug: 'cardio', description: '', image_url: null, sort_order: 2 },
    { id: 'demo-g-3', name: isAr ? 'المرونة' : isFr ? 'Mobilité' : 'Yoga & Mobility', slug: 'mobility', description: '', image_url: null, sort_order: 3 },
    { id: 'demo-g-4', name: isAr ? 'كيتل بل' : isFr ? 'Kettlebells' : 'Kettlebells', slug: 'kettlebells', description: '', image_url: null, sort_order: 4 },
    { id: 'demo-g-5', name: isAr ? 'الاستشفاء' : isFr ? 'Récupération' : 'Recovery', slug: 'recovery', description: '', image_url: null, sort_order: 5 },
    { id: 'demo-g-6', name: isAr ? 'مكملات' : isFr ? 'Suppléments' : 'Supplements', slug: 'supplements', description: '', image_url: null, sort_order: 6 },
    { id: 'demo-g-7', name: isAr ? 'ملابس' : isFr ? 'Tenues' : 'Apparel', slug: 'apparel', description: '', image_url: null, sort_order: 7 },
    { id: 'demo-g-8', name: isAr ? 'إكسسوارات' : isFr ? 'Accessoires' : 'Accessories', slug: 'accessories', description: '', image_url: null, sort_order: 8 },
  ];

  const baseMeta = { store_id: 'demo-motion', description: '', short_description: '', seo_title: '', seo_description: '' };
  const products: PublicProduct[] = [
    {
      ...baseMeta, id: 'demo-gp-1',
      name: isAr ? 'طقم دمبل قابل للتعديل' : isFr ? 'Haltères réglables 24kg' : 'Adjustable Dumbbell Set', slug: 'adjustable-dumbbell-set',
      product_type: 'simple', brand: 'Motion', sku: 'MTN-DB-24', price: '649.00', compare_at_price: '799.00', currency_code: 'TND', in_stock: true, available_quantity: 10,
      image_url: 'https://images.unsplash.com/photo-1583454110551-21f2fa2afe61?auto=format&fit=crop&w=800&q=80', image_alt: 'Adjustable Dumbbell Set', variants: [], categories: categories.slice(0, 1),
    },
    {
      ...baseMeta, id: 'demo-gp-2',
      name: isAr ? 'كيتل بل احترافي 16 كغ' : isFr ? 'Kettlebell compétition 16kg' : 'Competition Kettlebell 16kg', slug: 'competition-kettlebell-16',
      product_type: 'simple', brand: 'Motion', sku: 'MTN-KB-16', price: '189.00', compare_at_price: '229.00', currency_code: 'TND', in_stock: true, available_quantity: 18,
      image_url: 'https://images.unsplash.com/photo-1517963879433-6ad2b056d712?auto=format&fit=crop&w=800&q=80', image_alt: 'Competition Kettlebell', variants: [], categories: categories.slice(3, 4),
    },
    {
      ...baseMeta, id: 'demo-gp-3',
      name: isAr ? 'طقم بار أولمبي 100 كغ' : isFr ? 'Barre olympique + disques' : 'Olympic Barbell Set', slug: 'olympic-barbell-set',
      product_type: 'simple', brand: 'Motion', sku: 'MTN-BB-100', price: '980.00', currency_code: 'TND', in_stock: true, available_quantity: 6,
      image_url: 'https://images.unsplash.com/photo-1517836357463-d25dfeac3438?auto=format&fit=crop&w=800&q=80', image_alt: 'Olympic Barbell Set', variants: [], categories: categories.slice(0, 1),
    },
    {
      ...baseMeta, id: 'demo-gp-4',
      name: isAr ? 'بنش تدريب قابل للتعديل' : isFr ? 'Banc de musculation pro' : 'Adjustable Training Bench', slug: 'adjustable-training-bench',
      product_type: 'simple', brand: 'Motion', sku: 'MTN-BN-02', price: '540.00', compare_at_price: '650.00', currency_code: 'TND', in_stock: true, available_quantity: 8,
      image_url: 'https://images.unsplash.com/photo-1576678927484-cc907957088c?auto=format&fit=crop&w=800&q=80', image_alt: 'Adjustable Training Bench', variants: [], categories: categories.slice(1, 2),
    },
  ];

  const doc: ThemeConfigDocument = {
    global_settings: {
      branding: {
        brand_name: brandName,
        tagline: isAr ? 'معدات جيم وأوزان حرة مصممة للأداء العالي.' : isFr ? 'Matériel de musculation et équipement haute performance.' : 'Performance gym equipment and training gear built to last.',
        logo_url: null,
        announcement: isAr ? 'للرياضيين · توصيل متتبّع والدفع عند الاستلام' : isFr ? 'Conçu pour les athlètes · Livraison suivie & COD' : 'Built for athletes · Tracked delivery & transparent COD checkout',
      },
      tokens: {
        palette_preset: 'motion_volt',
        bg_canvas: '#FFFFFF', bg_surface: '#FFFFFF', bg_muted: '#F3F5F7',
        header_bg: '#0D1014', text_ink: '#0D1014', text_muted: '#4B5563',
        border_hairline: '#E2E8F0', accent_primary: '#C7F000', accent_secondary: '#0D1014',
        font_preset: 'motion_athletic', radius_preset: 'sharp',
      },
      header: { show_search: true, search_placeholder: isAr ? 'ابحث عن الدمبل، الكيتل بل...' : isFr ? 'Rechercher haltères, racks...' : 'Search equipment, weights, gear...', show_order_lookup: true },
      footer: { support_note: isAr ? 'مواصفات دقيقة ودفع عند الاستلام' : isFr ? 'Specs vérifiées · Paiement à la livraison' : 'Heavy-duty specs · Cash on Delivery', show_store_meta: true },
      seo: { title: `${brandName} — Gym Equipment`, description: 'Gym Equipment & Athletic Gear' },
    },
    pages: {
      home: {
        sections: [
          {
            id: 'hero-main', type: 'hero_showcase', enabled: true,
            settings: {
              heading: isAr ? 'أطلق قوتك الحقيقية' : isFr ? 'LIBÉREZ VOTRE PUISSANCE' : 'UNLEASH YOUR POWER',
              subheading: isAr ? 'معدات متينة وأداء احترافي لكل من يتدرب بجدية.' : isFr ? 'Équipement robuste. Performance réelle.' : 'Premium gear. Proven performance. Built for athletes.',
              primary_cta_label: isAr ? 'تسوّق الآن' : isFr ? 'Voir le catalogue' : 'Shop Now',
              primary_cta_href: '#catalog',
              secondary_cta_label: isAr ? 'استكشف' : isFr ? 'Explorer' : 'Explore Collections',
              secondary_cta_href: '#collections',
              image_url: null, image_alt: 'Athletic battle rope training', show_search_bar: false,
              highlights: isAr ? ['جودة عالية', 'مخزون مباشر', 'توصيل سريع'] : isFr ? ['Haute qualité', 'Stock réel', 'Livraison rapide'] : ['Top Quality', 'Live Inventory', 'Fast Delivery'],
            },
          },
          {
            id: 'categories-overview', type: 'category_grid', enabled: true,
            settings: { heading: isAr ? 'تصفّح حسب القسم' : isFr ? 'PARCOURIR PAR CATÉGORIE' : 'BROWSE BY CATEGORY', subheading: '', max_items: 8, layout: 'grid' },
          },
          {
            id: 'featured-newest', type: 'featured_products', enabled: true,
            settings: { heading: isAr ? 'معدات مميزة' : isFr ? 'ÉQUIPEMENTS PHARES' : 'FEATURED EQUIPMENT', subheading: '', filter: 'newest', category_slug: null, limit: 4, columns: 4 },
          },
          {
            id: 'spotlight-banner', type: 'promo_banner', enabled: true,
            settings: { label: isAr ? 'أفضل قيمة' : isFr ? 'SÉLECTION PRO' : 'BEST VALUE', title: isAr ? 'جهّز جيم منزلك' : isFr ? 'CRÉEZ VOTRE HOME GYM' : 'ULTIMATE HOME GYM', description: isAr ? 'كل ما تحتاجه للقوة واللياقة.' : isFr ? 'Tout pour la force et le HIIT.' : 'Everything you need to build a complete strength space.', cta_label: isAr ? 'تسوّق المعدات' : isFr ? 'Voir le matériel' : 'Shop Equipment', cta_href: '#catalog', tone: 'accent' },
          },
          {
            id: 'brand-story', type: 'brand_story', enabled: true,
            settings: {
              heading: isAr ? 'تدرّب بقوة. حافظ على تركيزك.' : isFr ? 'ENTRAÎNEZ-VOUS DUR. RESTEZ CONCENTRÉ.' : 'TRAIN HARD. STAY FOCUSED. BE YOUR BEST.',
              body: isAr ? 'مواصفات دقيقة وأوزان واضحة وتكلفة شفافة قبل كل طلب.' : isFr ? 'Fiches techniques claires, stock réel et livraison suivie.' : 'Verified weight specs, real availability, and transparent cash-on-delivery totals.',
              image_url: null, image_alt: '',
              callouts: [
                { label: isAr ? 'المواصفات' : isFr ? 'Fiches' : 'Specs', value: isAr ? 'الأوزان واضحة' : isFr ? 'Poids clairs' : 'Weight & grade listed' },
                { label: isAr ? 'المخزون' : isFr ? 'Stock' : 'Stock', value: isAr ? 'مباشر' : isFr ? 'Temps réel' : 'Live inventory' },
                { label: isAr ? 'التوصيل' : isFr ? 'Livraison' : 'Delivery', value: isAr ? 'متتبّع' : isFr ? 'Suivie' : 'Tracked shipping' },
              ],
            },
          },
          {
            id: 'store-standards', type: 'feature_strip', enabled: true,
            settings: {
              heading: isAr ? 'لماذا تتسوّق معنا' : isFr ? 'POURQUOI NOUS CHOISIR' : 'WHY SHOP WITH US',
              items: [
                { title: isAr ? 'توصيل سريع' : isFr ? 'Livraison rapide' : 'Fast Delivery', description: isAr ? 'شحن لكل المناطق.' : isFr ? 'Expédition suivie.' : 'Tracked dispatch nationwide.', icon: 'truck' },
                { title: isAr ? 'طلب آمن' : isFr ? 'Paiement sécurisé' : 'Secure Checkout', description: isAr ? 'إجمالي موثّق.' : isFr ? 'Totaux vérifiés.' : 'Server-calculated totals.', icon: 'shield' },
                { title: isAr ? 'استبدال سهل' : isFr ? 'Retours simples' : 'Easy Returns', description: isAr ? 'دعم واضح.' : isFr ? 'Support clair.' : 'Clear order support.', icon: 'gauge' },
                { title: isAr ? 'ضمان الجودة' : isFr ? 'Qualité durable' : 'Quality Guarantee', description: isAr ? 'معدات متينة.' : isFr ? 'Matériel robuste.' : 'Built for heavy training.', icon: 'check' },
              ],
            },
          },
        ],
      },
      catalog: { sections: [], settings: { grid_columns: 4, show_sku_on_cards: true, show_stock_badge: true, show_category_pills: true } },
      product: { sections: [], settings: { show_specs_table: true, show_weight: true, show_compatibility_notice: false } },
    },
  };

  const payload: PublicThemeResolution = {
    store_id: 'demo-motion', store_name: brandName, store_slug: 'motion-demo',
    currency_code: 'TND', time_zone: 'Africa/Tunis', domain: 'demo.arbah.tn',
    theme_key: 'motion', theme_version: '1.0.0', revision: 1, is_draft: false, config: doc,
    locale: { default_locale: locale, enabled_locales: ['en', 'fr', 'ar'], show_language_switcher: true },
  };
  const localeConfig = resolveStoreLocaleConfig(payload.locale);
  const theme = resolveConfiguredTheme(payload, locale, localeConfig.default_locale);

  return {
    ctx: {
      ok: true, host: 'demo.arbah.tn',
      store: { store_id: 'demo-motion', tenant_id: 'demo', store_name: brandName, store_slug: 'motion-demo', currency_code: 'TND', time_zone: 'Africa/Tunis', domain: 'demo.arbah.tn', public_settings: {} },
      theme, themeKey: 'motion' as ThemeKey, isPreview: false, previewRevision: null,
      categories, cartItemCount: 0, locale, dir: getLocaleDirection(locale), localeConfig,
      basePathname: '/showcase/motion',
      hreflangLinks: buildHreflangLinks({ domain: 'demo.arbah.tn', basePathname: '/showcase/motion', config: localeConfig }),
      localeHref: (path) => buildLocalizedPathname(path.startsWith('#') ? `/showcase/motion${path}` : path, locale, localeConfig.default_locale),
      t: createTranslator(locale),
    },
    products,
    categoryProductsBySlug: {},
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
  if (themeKey === 'volt') {
    return { mode: 'live' as const, definition: def, ...buildVoltDemo(locale) };
  }
  if (themeKey === 'atelier') {
    return { mode: 'live' as const, definition: def, ...buildAtelierDemo(locale) };
  }
  if (themeKey === 'maison') {
    return { mode: 'live' as const, definition: def, ...buildMaisonDemo(locale) };
  }
  if (themeKey === 'motion') {
    return { mode: 'live' as const, definition: def, ...buildMotionDemo(locale) };
  }
  return { mode: 'scheduled' as const, definition: def, preview: getScheduledThemePreview(themeKey, locale) };
}
