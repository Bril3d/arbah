import type { BusinessCategoryId, Locale, PlanId, ShowcaseThemeKey } from '@/lib/site-config';

export interface ThemeShowcaseItem {
  key: ShowcaseThemeKey;
  name: string;
  businessType: string;
  demoStoreName: string;
  demoHandle: string;
  description: string;
  accentHex: string;
  desktopImage: string;
  mobileImage: string;
  ambientImage: string;
}

export interface MarketingCopy {
  lang: Locale;
  dir: 'ltr' | 'rtl';
  nativeName: string;
  meta: {
    title: string;
    description: string;
    themesTitle: string;
    themesDescription: string;
    pricingTitle: string;
    pricingDescription: string;
    registerTitle: string;
    registerDescription: string;
  };
  nav: {
    themes: string;
    platform: string;
    operations: string;
    pricing: string;
    faq: string;
    login: string;
    cta: string;
    skipToContent: string;
    menuLabel: string;
  };
  hero: {
    title: string;
    subtitle: string;
    primaryCta: string;
    secondaryCta: string;
    highlights: string[];
    heroImgAlt: string;
    mobilePreviewAlt: string;
  };
  showcase: {
    eyebrow: string;
    title: string;
    subtitle: string;
    prevLabel: string;
    nextLabel: string;
    viewLiveDemo: string;
    desktopBadge: string;
    mobileBadge: string;
    viewAllThemes: string;
    items: ThemeShowcaseItem[];
  };
  adminShowcase: {
    eyebrow: string;
    title: string;
    subtitle: string;
    tabs: Array<{
      id: 'analytics' | 'themes';
      label: string;
      heading: string;
      description: string;
      image: string;
      alt: string;
      points: string[];
    }>;
  };
  operations: {
    eyebrow: string;
    title: string;
    subtitle: string;
    imgAlt: string;
    pillars: Array<{
      title: string;
      description: string;
    }>;
  };
  steps: {
    eyebrow: string;
    title: string;
    items: Array<{ num: string; title: string; description: string }>;
  };
  localization: {
    eyebrow: string;
    title: string;
    subtitle: string;
    points: string[];
    locales: Array<{ label: string; tag: string; sample: string; dir: 'ltr' | 'rtl' }>;
  };
  shipping: {
    eyebrow: string;
    title: string;
    subtitle: string;
    carriers: Array<{
      name: string;
      monogram: string;
      status: string;
      active: boolean;
      tone: 'emerald' | 'accent' | 'obsidian' | 'muted';
    }>;
    features: Array<{ title: string; description: string }>;
    tracker: {
      carrierLabel: string;
      subtitle: string;
      code: string;
      codAmount: string;
      note: string;
      liveTag: string;
      steps: Array<{ label: string; state: 'active' | 'done' | 'pending' }>;
    };
  };
  pricing: {
    eyebrow: string;
    title: string;
    subtitle: string;
    billingAriaLabel: string;
    monthlyLabel: string;
    annualLabel: string;
    saveBadge: string;
    perMonth: string;
    billedMonthly: string;
    billedAnnual: string;
    footnote: string;
    plans: Array<{
      id: PlanId;
      name: string;
      description: string;
      badge?: string;
      featured?: boolean;
      monthlyPrice: string;
      annualPrice: string;
      currency: string;
      ctaLabel: string;
      features: string[];
    }>;
  };
  register: {
    sideHeadline: string;
    sideSubtitle: string;
    trustItems: string[];
    planCardLabel: string;
    changePlan: string;
    monthlyBilling: string;
    annualBilling: string;
    activationNote: string;
    stepOf: string;
    step1Label: string;
    step2Label: string;
    step1Title: string;
    step1Subtitle: string;
    storeNameLabel: string;
    storeNamePlaceholder: string;
    categoryLabel: string;
    categories: Array<{ id: BusinessCategoryId; label: string }>;
    phoneLabel: string;
    phonePlaceholder: string;
    phoneHelper: string;
    continueBtn: string;
    step2Title: string;
    step2Subtitle: string;
    fullNameLabel: string;
    fullNamePlaceholder: string;
    emailLabel: string;
    emailPlaceholder: string;
    passwordLabel: string;
    passwordPlaceholder: string;
    passwordHint: string;
    showPassword: string;
    hidePassword: string;
    termsPrefix: string;
    backBtn: string;
    submitBtn: string;
    submittingBtn: string;
    alreadyHaveAccount: string;
    loginLink: string;
    successTitle: string;
    successSubtitle: string;
    openDashboardBtn: string;
    errors: {
      storeNameRequired: string;
      categoryRequired: string;
      phoneInvalid: string;
      fullNameRequired: string;
      emailInvalid: string;
      passwordInvalid: string;
      termsRequired: string;
      emailExists: string;
      invalidPlan: string;
      rateLimited: string;
      serverBusy: string;
      networkError: string;
      genericError: string;
    };
  };
  faq: {
    eyebrow: string;
    title: string;
    items: Array<{ q: string; a: string }>;
  };
  finalCta: {
    title: string;
    subtitle: string;
    primaryCta: string;
    secondaryCta: string;
  };
  footer: {
    tagline: string;
    productHeading: string;
    themesHeading: string;
    allThemes: string;
    rights: string;
  };
}

const EN: MarketingCopy = {
  lang: 'en',
  dir: 'ltr',
  nativeName: 'English',
  meta: {
    title: 'Arbah — Your Online Store, Crafted for Tunisia',
    description:
      'Build a distinctive online store in Tunisia. Manage products, orders, Cash on Delivery, analytics, and your own carrier accounts from one platform.',
    themesTitle: 'Storefront Themes — Arbah',
    themesDescription:
      'Explore Moto, Pulse, Atelier, and Maison storefront designs built for Tunisian brands in Arabic, French, and English.',
    pricingTitle: 'Pricing — Arbah',
    pricingDescription:
      'Transparent TND plans with zero commission on Cash on Delivery orders and direct merchant carrier accounts.',
    registerTitle: 'Create your store — Arbah',
    registerDescription:
      'Launch your branded Tunisian online store in minutes with Cash on Delivery, shipping integrations, and Arabic, French, and English storefronts.',
  },
  nav: {
    themes: 'Themes',
    platform: 'Platform',
    operations: 'Shipping',
    pricing: 'Pricing',
    faq: 'FAQ',
    login: 'Log in',
    cta: 'Create store',
    skipToContent: 'Skip to main content',
    menuLabel: 'Main navigation',
  },
  hero: {
    title: 'Your online store. Built to reflect your brand.',
    subtitle:
      'Launch a distinctive storefront, manage products and orders, accept Cash on Delivery, and run your business from one unified platform built for Tunisia.',
    primaryCta: 'Create your store',
    secondaryCta: 'View live demo',
    highlights: ['Distinctive storefront themes', 'Cash on Delivery', 'Arabic, French & English'],
    heroImgAlt: 'Minimalist commercial studio arrangement with leather handbag, ceramic vessel, linen garment, sunglasses, and wrapped parcel on warm limestone',
    mobilePreviewAlt: 'Mobile view of a MotoZone storefront running on Arbah',
  },
  showcase: {
    eyebrow: 'Storefront Themes',
    title: 'One platform. Distinct identities.',
    subtitle:
      'Every business sells differently. Choose a storefront tailored to your catalog, customize your colors and sections, and switch effortlessly on mobile and desktop.',
    prevLabel: 'Previous theme',
    nextLabel: 'Next theme',
    viewLiveDemo: 'View live demo',
    desktopBadge: 'Desktop',
    mobileBadge: 'Mobile',
    viewAllThemes: 'Browse all themes',
    items: [
      {
        key: 'moto',
        name: 'Moto',
        businessType: 'Motorcycles, scooters & parts',
        demoStoreName: 'MotoZone',
        demoHandle: 'motozone.arbah.tn',
        description:
          'Industrial workshop design crafted for spare parts, helmets, and riding gear with SKU search and structured category navigation.',
        accentHex: '#C83E1D',
        desktopImage: '/images/themes/moto-desktop.webp',
        mobileImage: '/images/themes/moto-mobile.webp',
        ambientImage: '/images/editorial/theme-moto-bg.webp',
      },
      {
        key: 'pulse',
        name: 'Pulse',
        businessType: 'Streetwear & clothing labels',
        demoStoreName: 'PULSE',
        demoHandle: 'pulse.arbah.tn',
        description:
          'High-contrast drop aesthetic built for modern apparel brands, seasonal lookbooks, bold typography, and rapid mobile shopping.',
        accentHex: '#6D6AE8',
        desktopImage: '/images/themes/pulse-desktop.webp',
        mobileImage: '/images/themes/pulse-mobile.webp',
        ambientImage: '/images/editorial/theme-pulse-bg.webp',
      },
      {
        key: 'atelier',
        name: 'Atelier',
        businessType: 'Fashion boutiques & capsules',
        demoStoreName: 'Atelier Sofia',
        demoHandle: 'atelier.arbah.tn',
        description:
          'Refined Mediterranean editorial direction tailored for women’s ready-to-wear, linen capsules, and bespoke fashion houses.',
        accentHex: '#7D4E3D',
        desktopImage: '/images/themes/atelier-desktop.webp',
        mobileImage: '/images/themes/atelier-mobile.webp',
        ambientImage: '/images/editorial/theme-atelier-bg.webp',
      },
      {
        key: 'maison',
        name: 'Maison',
        businessType: 'Home decor & living',
        demoStoreName: 'Dar Carthage',
        demoHandle: 'maison.arbah.tn',
        description:
          'Calm architectural storefront designed for ceramics, olivewood furniture, woven textiles, and curated interior objects.',
        accentHex: '#465A4D',
        desktopImage: '/images/themes/maison-desktop.webp',
        mobileImage: '/images/themes/maison-mobile.webp',
        ambientImage: '/images/editorial/theme-maison-bg.webp',
      },
    ],
  },
  adminShowcase: {
    eyebrow: 'Merchant Workspace',
    title: 'Clear control over every sale, stock count, and pixel.',
    subtitle:
      'Manage your entire store from a calm, fast dashboard designed around real daily merchant decisions — from collected revenue and pending COD to storefront customization.',
    tabs: [
      {
        id: 'analytics',
        label: 'Analytics & Orders',
        heading: 'See cash collected separately from pending COD.',
        description:
          'Track confirmed sales, net cash retained, average order value, order and payment statuses, top-selling products, and low-stock alerts across any date range.',
        image: '/images/admin/admin-analytics.webp',
        alt: 'Arbah merchant admin overview showing revenue trends, pending COD, order status breakdown, and low-stock alerts',
        points: [
          'Collected cash separated cleanly from uncollected COD',
          'Store-wide low-stock and out-of-stock variant alerts',
          'Historical order snapshots with clear payment tracking',
        ],
      },
      {
        id: 'themes',
        label: 'Theme Studio',
        heading: 'Customize colors, typography, and sections visually.',
        description:
          'Edit your storefront branding, palette tokens with live contrast verification, announcement bar, and page sections — preview drafts safely before publishing live.',
        image: '/images/admin/admin-themes.webp',
        alt: 'Arbah theme studio showing design token controls, WCAG contrast indicators, and live storefront section schematic',
        points: [
          'Curated palettes with instant contrast checking',
          'Simple section ordering, toggles, and content editing',
          'Draft preview before publishing to your live domain',
        ],
      },
    ],
  },
  operations: {
    eyebrow: 'Orders & Fulfillment',
    title: 'Built around how Tunisian merchants actually ship.',
    subtitle:
      'From receiving an order to preparing the parcel and handing it to your carrier, Arbah keeps every detail organized inside one calm workflow.',
    imgAlt: 'Independent merchant carefully packing neutral knitwear into an unbranded kraft shipping box on a sunlit oak table',
    pillars: [
      {
        title: 'Cash on Delivery built in',
        description: 'Automatic order totals including shipping, taxes, and discounts — calculated reliably on the server.',
      },
      {
        title: 'Catalog, variants & media',
        description: 'Hierarchical categories, size and color variants, SKU tracking, and automatic responsive image optimization.',
      },
      {
        title: 'Your own carrier accounts',
        description: 'Connect your merchant credentials securely so you keep your own negotiated rates and commercial relationship.',
      },
      {
        title: 'Dedicated merchant permissions',
        description: 'Invite team members with clear roles separating storefront editing, daily operations, and store ownership.',
      },
    ],
  },
  steps: {
    eyebrow: 'How It Works',
    title: 'Three clear steps to launch.',
    items: [
      {
        num: '01',
        title: 'Choose your storefront design',
        description: 'Pick the visual direction that fits your products and customize your brand identity, typography, and sections.',
      },
      {
        num: '02',
        title: 'Add your catalog & pricing',
        description: 'Upload product photography, configure variants and stock, set delivery rules, and preview your store on desktop and mobile.',
      },
      {
        num: '03',
        title: 'Confirm orders & ship',
        description: 'Manage incoming Cash on Delivery orders, track inventory movements, and reconcile payouts from one dashboard.',
      },
    ],
  },
  localization: {
    eyebrow: 'Multilingual Commerce',
    title: 'Native in Arabic, French, and English.',
    subtitle:
      'Reach every shopper in Tunisia in the language they prefer. Storefronts and the merchant workspace adapt cleanly between left-to-right and right-to-left layouts.',
    points: [
      'True Arabic RTL layout across navigation, cards, and checkout',
      'Clean bidirectional formatting for SKUs, tracking codes, and TND prices',
      'Translated product titles, categories, and localized SEO URLs',
    ],
    locales: [
      { label: 'Français', tag: 'LTR', sample: 'Nouvelle collection disponible', dir: 'ltr' },
      { label: 'English', tag: 'LTR', sample: 'New season collection live', dir: 'ltr' },
      { label: 'العربية', tag: 'RTL', sample: 'المجموعة الجديدة متوفرة الآن', dir: 'rtl' },
    ],
  },
  shipping: {
    eyebrow: 'Shipping',
    title: 'Ship to every governorate without opening carrier portals.',
    subtitle:
      'Connect your carrier account once, then print waybills, track parcels, and follow Cash on Delivery collection from one simple dashboard.',
    carriers: [
      { name: 'First Delivery Group', monogram: 'FDG', status: 'API v2 ready', active: true, tone: 'emerald' },
      { name: 'Navex Delivery', monogram: 'NVX', status: 'On roadmap', active: false, tone: 'muted' },
      { name: '24 Governorates', monogram: 'TN', status: 'Locality sync', active: true, tone: 'obsidian' },
      { name: 'Pickup Manifests', monogram: 'PDF', status: 'Batch dispatch', active: true, tone: 'accent' },
      { name: 'COD Tracking', monogram: 'TND', status: 'Remittance ledger', active: true, tone: 'emerald' },
    ],
    features: [
      {
        title: 'One-click waybill',
        description: 'Create the shipment and print the carrier label directly from the order page.',
      },
      {
        title: 'Live status tracking',
        description: 'Shipment statuses stay synced automatically so you and your customer always know where the parcel is.',
      },
      {
        title: 'Cash on Delivery tracking',
        description: 'Keep expected, collected, and remitted COD amounts separated clearly from customer order payments.',
      },
      {
        title: 'Rate per zone',
        description: 'Set flat, free, or weight-based delivery fees per governorate or shipping zone.',
      },
    ],
    tracker: {
      carrierLabel: 'First Delivery Group',
      subtitle: 'Illustrative shipment preview',
      code: 'FDG-48213',
      codAmount: '145 TND',
      note: 'Synced with your own merchant carrier account',
      liveTag: 'API v2',
      steps: [
        { label: 'Shipment booked', state: 'active' },
        { label: 'Picked up by courier', state: 'done' },
        { label: 'Out for delivery', state: 'pending' },
        { label: 'Delivered & COD collected', state: 'pending' },
      ],
    },
  },
  pricing: {
    eyebrow: 'Pricing',
    title: 'Simple, transparent pricing in TND.',
    subtitle:
      'Keep 100% of your sales and negotiate your own delivery rates. Zero commission on Cash on Delivery orders.',
    billingAriaLabel: 'Billing cycle',
    monthlyLabel: 'Monthly',
    annualLabel: 'Annual',
    saveBadge: '-20%',
    perMonth: '/ month',
    billedMonthly: 'Billed monthly · Cancel anytime',
    billedAnnual: 'Billed annually · 20% savings applied',
    footnote:
      'Prices shown in Tunisian Dinars (TND). Sample plans for launch — confirm final commercial rates before billing activation. No commission taken on shipping or COD.',
    plans: [
      {
        id: 'starter',
        name: 'Starter',
        description: 'Everything you need to launch your first branded storefront in Tunisia.',
        monthlyPrice: '49',
        annualPrice: '39',
        currency: 'TND',
        ctaLabel: 'Get started',
        features: [
          '1 branded storefront with custom theme studio',
          'Products, variants, SKU & media optimization',
          'Cash on Delivery checkout & order management',
          'Shipping zones, rates & discount codes',
          'Arabic (RTL), French & English storefronts',
        ],
      },
      {
        id: 'growth',
        name: 'Growth',
        description: 'Built for growing Tunisian brands shipping daily across all governorates.',
        badge: 'Popular',
        featured: true,
        monthlyPrice: '99',
        annualPrice: '79',
        currency: 'TND',
        ctaLabel: 'Choose Growth',
        features: [
          'Everything in Starter',
          'First Delivery Group API v2 carrier integration',
          'Waybill generation, pickup manifests & tracking',
          'COD collection & remittance reconciliation ledger',
          'Store-wide analytics & low-stock alerts',
          'Custom verified domain & team roles',
        ],
      },
      {
        id: 'business',
        name: 'Business',
        description: 'For established merchants managing multiple storefronts and larger teams.',
        monthlyPrice: '199',
        annualPrice: '159',
        currency: 'TND',
        ctaLabel: 'Choose Business',
        features: [
          'Everything in Growth',
          'Multiple isolated storefronts under one account',
          'Verified custom domain per storefront',
          'Granular role-based access control',
          'Dedicated onboarding & migration assistance',
        ],
      },
    ],
  },
  register: {
    sideHeadline: 'Built for Tunisian brands ready to sell online.',
    sideSubtitle:
      'Set up your storefront, connect your own carrier account, and start managing Cash on Delivery orders from one calm workspace.',
    trustItems: [
      'Zero commission on Cash on Delivery orders',
      'Arabic (RTL), French & English built in',
      'Isolated merchant workspace & verified custom domains',
    ],
    planCardLabel: 'YOUR PLAN',
    changePlan: 'Change plan',
    monthlyBilling: 'Monthly billing',
    annualBilling: 'Annual billing (-20%)',
    activationNote: 'No payment charged today — plan activation happens after setup.',
    stepOf: 'Step {step} of 2',
    step1Label: 'Your store',
    step2Label: 'Your account',
    step1Title: 'Let’s build your store.',
    step1Subtitle: 'Tell us a little about your business. We’ll prepare your workspace right away.',
    storeNameLabel: 'Store name',
    storeNamePlaceholder: 'e.g. Dar Amira',
    categoryLabel: 'What do you sell?',
    categories: [
      { id: 'fashion', label: 'Clothing & Fashion' },
      { id: 'electronics', label: 'Electronics' },
      { id: 'food_groceries', label: 'Food & Groceries' },
      { id: 'beauty_cosmetics', label: 'Beauty & Cosmetics' },
      { id: 'home_living', label: 'Home & Living' },
      { id: 'sports', label: 'Sports' },
      { id: 'accessories', label: 'Accessories' },
      { id: 'automotive', label: 'Automotive & Parts' },
      { id: 'health_wellness', label: 'Health & Wellness' },
      { id: 'gifts_handmade', label: 'Gifts & Handmade' },
      { id: 'other', label: 'Other' },
    ],
    phoneLabel: 'Phone number',
    phonePlaceholder: '22 123 456',
    phoneHelper: 'We’ll use this to contact you about your store if needed.',
    continueBtn: 'Continue',
    step2Title: 'Create your merchant account.',
    step2Subtitle: 'Sign in details for your private Arbah store console.',
    fullNameLabel: 'Full name',
    fullNamePlaceholder: 'e.g. Amira Ben Ali',
    emailLabel: 'Email address',
    emailPlaceholder: 'you@brand.tn',
    passwordLabel: 'Password',
    passwordPlaceholder: 'Create a strong password',
    passwordHint: 'Use between 8 and 128 characters.',
    showPassword: 'Show password',
    hidePassword: 'Hide password',
    termsPrefix: 'I understand my selected plan starts pending activation and agree to create an Arbah merchant workspace.',
    backBtn: 'Back',
    submitBtn: 'Create my store',
    submittingBtn: 'Creating your store…',
    alreadyHaveAccount: 'Already have a store?',
    loginLink: 'Log in',
    successTitle: 'Your store is ready.',
    successSubtitle: 'Taking you to your merchant dashboard to customize your theme and add products.',
    openDashboardBtn: 'Open dashboard',
    errors: {
      storeNameRequired: 'Enter a store name (at least 2 characters).',
      categoryRequired: 'Choose what best describes what you sell.',
      phoneInvalid: 'Enter a valid 8-digit Tunisian phone number (+216).',
      fullNameRequired: 'Enter your full name (at least 2 characters).',
      emailInvalid: 'Enter a valid email address.',
      passwordInvalid: 'Password must be between 8 and 128 characters.',
      termsRequired: 'Please confirm to create your merchant workspace.',
      emailExists: 'An account with this email already exists. Try logging in instead.',
      invalidPlan: 'The selected plan is no longer available. Please choose another plan.',
      rateLimited: 'Too many attempts. Please wait a minute and try again.',
      serverBusy: 'Our servers are busy right now. Please retry in a few seconds.',
      networkError: 'Unable to reach Arbah right now. Check your connection and try again.',
      genericError: 'Something went wrong while creating your store. Please try again.',
    },
  },
  faq: {
    eyebrow: 'FAQ',
    title: 'Questions merchants ask.',
    items: [
      {
        q: 'Do I need technical skills to use Arbah?',
        a: 'No. You manage products, categories, stock, storefront appearance, orders, and team access directly from your visual merchant dashboard.',
      },
      {
        q: 'Can I preview the storefront designs before launching?',
        a: 'Yes. Every theme in the showcase includes a live demo you can open on desktop or mobile to explore its typography, photography, and layout.',
      },
      {
        q: 'Does Arbah support Arabic right-to-left (RTL)?',
        a: 'Yes. Both the storefronts and the merchant dashboard support Arabic RTL alongside French and English, including proper formatting for prices, SKUs, and order numbers.',
      },
      {
        q: 'Can my customers pay Cash on Delivery?',
        a: 'Yes. Cash on Delivery is built into checkout, order management, and fulfillment tracking with server-verified totals and shipping rules.',
      },
      {
        q: 'Can I connect my own custom domain?',
        a: 'Yes. Each store supports its own verified custom domain alongside isolated multi-tenant data and merchant-specific branding.',
      },
      {
        q: 'How do delivery accounts work?',
        a: 'Each merchant connects their own carrier relationship and keeps their own delivery terms. Arbah does not sit between you and your carrier or take delivery commissions.',
      },
    ],
  },
  finalCta: {
    title: 'Give your brand a storefront it deserves.',
    subtitle:
      'Explore Arbah’s live storefronts and see how your catalog, photography, and brand come together.',
    primaryCta: 'Explore themes',
    secondaryCta: 'View live demo',
  },
  footer: {
    tagline: 'Commerce infrastructure and distinctive storefronts crafted for Tunisian brands.',
    productHeading: 'Platform',
    themesHeading: 'Themes',
    allThemes: 'All themes',
    rights: '© 2026 Arbah. All rights reserved.',
  },
};

const FR: MarketingCopy = {
  lang: 'fr',
  dir: 'ltr',
  nativeName: 'Français',
  meta: {
    title: 'Arbah — Votre boutique en ligne, pensée pour la Tunisie',
    description:
      'Créez une boutique en ligne à votre image en Tunisie. Gérez produits, commandes, paiement à la livraison, analytique et transporteurs depuis une seule plateforme.',
    themesTitle: 'Thèmes boutique — Arbah',
    themesDescription:
      'Découvrez les thèmes Moto, Pulse, Atelier et Maison conçus pour les marques tunisiennes en français, arabe et anglais.',
    pricingTitle: 'Tarifs — Arbah',
    pricingDescription:
      'Des forfaits clairs en TND, sans commission sur le paiement à la livraison et avec vos propres comptes transporteur.',
    registerTitle: 'Créer votre boutique — Arbah',
    registerDescription:
      'Lancez votre boutique en ligne tunisienne en quelques minutes avec paiement à la livraison et interface FR/AR/EN.',
  },
  nav: {
    themes: 'Thèmes',
    platform: 'Plateforme',
    operations: 'Expédition',
    pricing: 'Tarifs',
    faq: 'FAQ',
    login: 'Connexion',
    cta: 'Créer ma boutique',
    skipToContent: 'Aller au contenu principal',
    menuLabel: 'Navigation principale',
  },
  hero: {
    title: 'Votre boutique en ligne. À votre image.',
    subtitle:
      'Créez une vitrine distinctive, gérez vos produits et commandes, acceptez le paiement à la livraison et pilotez toute votre activité depuis une seule plateforme conçue pour la Tunisie.',
    primaryCta: 'Créer ma boutique',
    secondaryCta: 'Voir la démo',
    highlights: ['Thèmes e-commerce soignés', 'Paiement à la livraison', 'Français, Arabe & Anglais'],
    heroImgAlt: 'Composition studio minimaliste avec sac en cuir, céramique artisanale, chemise en lin, lunettes et colis soigné sur pierre claire',
    mobilePreviewAlt: 'Aperçu mobile de la boutique MotoZone sur Arbah',
  },
  showcase: {
    eyebrow: 'Galerie de thèmes',
    title: 'Une plateforme. Des identités uniques.',
    subtitle:
      'Chaque marque a sa propre signature. Choisissez un design adapté à votre catalogue, personnalisez vos couleurs et vos sections, et offrez une expérience fluide sur mobile comme sur ordinateur.',
    prevLabel: 'Thème précédent',
    nextLabel: 'Thème suivant',
    viewLiveDemo: 'Voir la démo',
    desktopBadge: 'Ordinateur',
    mobileBadge: 'Mobile',
    viewAllThemes: 'Voir tous les thèmes',
    items: [
      {
        key: 'moto',
        name: 'Moto',
        businessType: 'Motos, scooters & pièces détachées',
        demoStoreName: 'MotoZone',
        demoHandle: 'motozone.arbah.tn',
        description:
          'Design industriel d’atelier pensé pour les pièces de rechange, casques et équipements pilote avec recherche SKU et navigation claire.',
        accentHex: '#C83E1D',
        desktopImage: '/images/themes/moto-desktop.webp',
        mobileImage: '/images/themes/moto-mobile.webp',
        ambientImage: '/images/editorial/theme-moto-bg.webp',
      },
      {
        key: 'pulse',
        name: 'Pulse',
        businessType: 'Vêtements & labels streetwear',
        demoStoreName: 'PULSE',
        demoHandle: 'pulse.arbah.tn',
        description:
          'Esthétique drop à fort contraste pensée pour les marques de mode urbaine, capsules saisonnières et achats rapides sur mobile.',
        accentHex: '#6D6AE8',
        desktopImage: '/images/themes/pulse-desktop.webp',
        mobileImage: '/images/themes/pulse-mobile.webp',
        ambientImage: '/images/editorial/theme-pulse-bg.webp',
      },
      {
        key: 'atelier',
        name: 'Atelier',
        businessType: 'Boutiques de mode & capsules',
        demoStoreName: 'Atelier Sofia',
        demoHandle: 'atelier.arbah.tn',
        description:
          'Direction éditoriale méditerranéenne raffinée pour le prêt-à-porter féminin, les pièces en lin et les créateurs indépendants.',
        accentHex: '#7D4E3D',
        desktopImage: '/images/themes/atelier-desktop.webp',
        mobileImage: '/images/themes/atelier-mobile.webp',
        ambientImage: '/images/editorial/theme-atelier-bg.webp',
      },
      {
        key: 'maison',
        name: 'Maison',
        businessType: 'Décoration & art de vivre',
        demoStoreName: 'Dar Carthage',
        demoHandle: 'maison.arbah.tn',
        description:
          'Boutique architecturale apaisée conçue pour la céramique, le mobilier en bois d’olivier, les textiles naturels et objets d’intérieur.',
        accentHex: '#465A4D',
        desktopImage: '/images/themes/maison-desktop.webp',
        mobileImage: '/images/themes/maison-mobile.webp',
        ambientImage: '/images/editorial/theme-maison-bg.webp',
      },
    ],
  },
  adminShowcase: {
    eyebrow: 'Espace marchand',
    title: 'Gardez la maîtrise de vos ventes, de votre stock et de votre image.',
    subtitle:
      'Pilotez toute votre boutique depuis un tableau de bord clair et rapide : chiffre d’affaires encaissé, paiements à la livraison en attente, alertes stock et personnalisation du thème.',
    tabs: [
      {
        id: 'analytics',
        label: 'Analytique & Commandes',
        heading: 'Distinguez clairement cash encaissé et COD en attente.',
        description:
          'Suivez vos ventes confirmées, revenus nets, panier moyen, statuts de commande et de paiement, meilleures ventes et ruptures de stock sur la période de votre choix.',
        image: '/images/admin/admin-analytics.webp',
        alt: 'Tableau de bord Arbah affichant la tendance des revenus, COD en attente, statuts de commande et alertes de stock',
        points: [
          'Séparation nette entre paiements encaissés et COD en attente',
          'Alertes globales de stock faible et de rupture',
          'Historique clair des commandes et des transactions',
        ],
      },
      {
        id: 'themes',
        label: 'Studio de thème',
        heading: 'Personnalisez couleurs, typographies et sections sans coder.',
        description:
          'Ajustez l’identité de votre boutique, la palette avec contrôle de contraste, le bandeau d’annonce et l’ordre des sections — avec aperçu brouillon avant publication.',
        image: '/images/admin/admin-themes.webp',
        alt: 'Studio de thème Arbah avec réglages de palette, contrôle de contraste WCAG et aperçu des sections',
        points: [
          'Palettes soignées avec vérification automatique de contraste',
          'Gestion simple de l’ordre et de la visibilité des sections',
          'Aperçu brouillon avant mise en ligne sur votre domaine',
        ],
      },
    ],
  },
  operations: {
    eyebrow: 'Commandes & Expédition',
    title: 'Pensé pour la réalité quotidienne des marchands en Tunisie.',
    subtitle:
      'De la réception d’une commande à la préparation du colis et au suivi transporteur, Arbah rassemble chaque étape dans un seul espace fluide.',
    imgAlt: 'Marchand indépendant préparant soigneusement un colis en carton kraft sur une table en chêne baignée de lumière',
    pillars: [
      {
        title: 'Paiement à la livraison intégré',
        description: 'Totaux recalculés côté serveur incluant frais de port, remises et taxes selon vos règles.',
      },
      {
        title: 'Catalogue, variantes & médias',
        description: 'Catégories hiérarchiques, tailles et couleurs, suivi SKU et optimisation automatique des photos.',
      },
      {
        title: 'Vos propres transporteurs',
        description: 'Connectez vos propres comptes de livraison tout en conservant vos tarifs négociés et votre relation commerciale.',
      },
      {
        title: 'Gestion d’équipe par rôles',
        description: 'Invitez vos collaborateurs avec des permissions précises entre préparation des commandes et administration.',
      },
    ],
  },
  steps: {
    eyebrow: 'Comment ça marche',
    title: 'Trois étapes simples pour lancer.',
    items: [
      {
        num: '01',
        title: 'Choisissez votre thème',
        description: 'Sélectionnez le design qui correspond à votre univers et adaptez votre logo, vos couleurs et vos sections.',
      },
      {
        num: '02',
        title: 'Ajoutez vos produits',
        description: 'Importez vos photos, configurez variantes et stock, puis prévisualisez votre boutique sur ordinateur et mobile.',
      },
      {
        num: '03',
        title: 'Gérez vos commandes',
        description: 'Confirmez les commandes COD, suivez vos niveaux de stock et pilotez vos expéditions depuis un tableau de bord unique.',
      },
    ],
  },
  localization: {
    eyebrow: 'Commerce multilingue',
    title: 'Natif en français, arabe et anglais.',
    subtitle:
      'Adressez chaque client en Tunisie dans sa langue. Vos boutiques et votre espace marchand s’adaptent naturellement en LTR comme en RTL.',
    points: [
      'Vraie mise en page arabe RTL sur toute la boutique et le panier',
      'Affichage clair des SKU, codes de suivi et prix en TND',
      'Contenu traduit par produit et catégorie avec URL optimisées SEO',
    ],
    locales: [
      { label: 'Français', tag: 'LTR', sample: 'Nouvelle collection disponible', dir: 'ltr' },
      { label: 'English', tag: 'LTR', sample: 'New season collection live', dir: 'ltr' },
      { label: 'العربية', tag: 'RTL', sample: 'المجموعة الجديدة متوفرة الآن', dir: 'rtl' },
    ],
  },
  shipping: {
    eyebrow: 'Expédition',
    title: 'Expédiez vers chaque gouvernorat sans quitter votre tableau de bord.',
    subtitle:
      'Connectez votre compte transporteur une seule fois, puis générez les bordereaux, suivez vos colis et contrôlez les encaissements COD depuis une interface claire.',
    carriers: [
      { name: 'First Delivery Group', monogram: 'FDG', status: 'API v2 prête', active: true, tone: 'emerald' },
      { name: 'Navex Delivery', monogram: 'NVX', status: 'Bientôt disponible', active: false, tone: 'muted' },
      { name: '24 Gouvernorats', monogram: 'TN', status: 'Localités synchronisées', active: true, tone: 'obsidian' },
      { name: 'Ramassage groupé', monogram: 'PDF', status: 'Manifestes batch', active: true, tone: 'accent' },
      { name: 'Suivi COD', monogram: 'TND', status: 'Grand livre dédié', active: true, tone: 'emerald' },
    ],
    features: [
      {
        title: 'Bordereau en un clic',
        description: 'Créez l’expédition et imprimez l’étiquette transporteur directement depuis la fiche commande.',
      },
      {
        title: 'Suivi en direct',
        description: 'Les statuts de livraison se mettent à jour automatiquement pour vous et vos clients.',
      },
      {
        title: 'Suivi des encaissements COD',
        description: 'Distinguez clairement les montants attendus, encaissés et reversés par le transporteur.',
      },
      {
        title: 'Tarif par zone',
        description: 'Configurez des frais fixes, gratuits ou selon le poids par gouvernorat ou région.',
      },
    ],
    tracker: {
      carrierLabel: 'First Delivery Group',
      subtitle: 'Aperçu illustratif de suivi',
      code: 'FDG-48213',
      codAmount: '145 TND',
      note: 'Connecté à votre propre compte marchand',
      liveTag: 'API v2',
      steps: [
        { label: 'Expédition créée', state: 'active' },
        { label: 'Prise en charge par le livreur', state: 'done' },
        { label: 'En cours de livraison', state: 'pending' },
        { label: 'Livrée et COD encaissé', state: 'pending' },
      ],
    },
  },
  pricing: {
    eyebrow: 'Tarifs',
    title: 'Des tarifs clairs et transparents en TND.',
    subtitle:
      'Conservez 100 % de vos ventes et vos propres tarifs transporteur. Aucune commission sur le paiement à la livraison.',
    billingAriaLabel: 'Cycle de facturation',
    monthlyLabel: 'Mensuel',
    annualLabel: 'Annuel',
    saveBadge: '-20%',
    perMonth: '/ mois',
    billedMonthly: 'Facturation mensuelle · Sans engagement',
    billedAnnual: 'Facturation annuelle · Remise de 20 % appliquée',
    footnote:
      'Tarifs affichés en dinars tunisiens (TND). Grille indicative de lancement — à confirmer avant activation commerciale. Aucune commission sur vos livraisons ni COD.',
    plans: [
      {
        id: 'starter',
        name: 'Starter',
        description: 'L’essentiel pour lancer votre première marque en ligne en Tunisie.',
        monthlyPrice: '49',
        annualPrice: '39',
        currency: 'TND',
        ctaLabel: 'Commencer',
        features: [
          '1 boutique complète avec studio de thème',
          'Produits, variantes, SKU et optimisation médias',
          'Paiement à la livraison et gestion des commandes',
          'Zones de livraison, tarifs et codes promo',
          'Boutique en français, arabe (RTL) et anglais',
        ],
      },
      {
        id: 'growth',
        name: 'Growth',
        description: 'Idéal pour les marques tunisiennes qui expédient chaque jour.',
        badge: 'Populaire',
        featured: true,
        monthlyPrice: '99',
        annualPrice: '79',
        currency: 'TND',
        ctaLabel: 'Choisir Growth',
        features: [
          'Tout ce qui est inclus dans Starter',
          'Intégration First Delivery Group API v2',
          'Bordereaux, ramassages groupés et suivi colis',
          'Rapprochement COD et journal des reversements',
          'Analytique complète et alertes de stock bas',
          'Domaine personnalisé vérifié et rôles équipe',
        ],
      },
      {
        id: 'business',
        name: 'Business',
        description: 'Pour les enseignes multi-boutiques et les équipes à fort volume.',
        monthlyPrice: '199',
        annualPrice: '159',
        currency: 'TND',
        ctaLabel: 'Choisir Business',
        features: [
          'Tout ce qui est inclus dans Growth',
          'Plusieurs boutiques isolées sous un même compte',
          'Domaine personnalisé vérifié par boutique',
          'Permissions avancées par membre',
          'Accompagnement au lancement et migration',
        ],
      },
    ],
  },
  register: {
    sideHeadline: 'Conçu pour les marques tunisiennes prêtes à vendre.',
    sideSubtitle:
      'Configurez votre vitrine, connectez votre transporteur et gérez vos commandes COD depuis un tableau de bord fluide.',
    trustItems: [
      'Zéro commission sur le paiement à la livraison',
      'Français, Arabe (RTL) et Anglais natifs',
      'Espace marchand isolé et domaines personnalisés vérifiés',
    ],
    planCardLabel: 'VOTRE FORFAIT',
    changePlan: 'Changer de forfait',
    monthlyBilling: 'Facturation mensuelle',
    annualBilling: 'Facturation annuelle (-20 %)',
    activationNote: 'Aucun débit aujourd’hui — l’activation du forfait se fait après configuration.',
    stepOf: 'Étape {step} sur 2',
    step1Label: 'Votre boutique',
    step2Label: 'Votre compte',
    step1Title: 'Créons votre boutique.',
    step1Subtitle: 'Parlez-nous brièvement de votre activité. Nous préparons votre espace immédiatement.',
    storeNameLabel: 'Nom de la boutique',
    storeNamePlaceholder: 'ex. Dar Amira',
    categoryLabel: 'Que vendez-vous ?',
    categories: [
      { id: 'fashion', label: 'Mode & Vêtements' },
      { id: 'electronics', label: 'Électronique' },
      { id: 'food_groceries', label: 'Épicerie & Alimentation' },
      { id: 'beauty_cosmetics', label: 'Beauté & Cosmétiques' },
      { id: 'home_living', label: 'Maison & Déco' },
      { id: 'sports', label: 'Sport' },
      { id: 'accessories', label: 'Accessoires' },
      { id: 'automotive', label: 'Auto & Pièces' },
      { id: 'health_wellness', label: 'Santé & Bien-être' },
      { id: 'gifts_handmade', label: 'Cadeaux & Artisanat' },
      { id: 'other', label: 'Autre' },
    ],
    phoneLabel: 'Numéro de téléphone',
    phonePlaceholder: '22 123 456',
    phoneHelper: 'Utilisé uniquement pour vous contacter au sujet de votre boutique si besoin.',
    continueBtn: 'Continuer',
    step2Title: 'Créez votre compte marchand.',
    step2Subtitle: 'Vos identifiants d’accès à la console privée Arbah.',
    fullNameLabel: 'Nom complet',
    fullNamePlaceholder: 'ex. Amira Ben Ali',
    emailLabel: 'Adresse e-mail',
    emailPlaceholder: 'vous@marque.tn',
    passwordLabel: 'Mot de passe',
    passwordPlaceholder: 'Créez un mot de passe robuste',
    passwordHint: 'Utilisez entre 8 et 128 caractères.',
    showPassword: 'Afficher le mot de passe',
    hidePassword: 'Masquer le mot de passe',
    termsPrefix: 'Je comprends que mon forfait démarre en attente d’activation et j’accepte de créer un espace marchand Arbah.',
    backBtn: 'Retour',
    submitBtn: 'Créer ma boutique',
    submittingBtn: 'Création en cours…',
    alreadyHaveAccount: 'Vous avez déjà une boutique ?',
    loginLink: 'Se connecter',
    successTitle: 'Votre boutique est prête.',
    successSubtitle: 'Redirection vers votre tableau de bord pour personnaliser votre thème et ajouter vos produits.',
    openDashboardBtn: 'Ouvrir le tableau de bord',
    errors: {
      storeNameRequired: 'Saisissez un nom de boutique (2 caractères minimum).',
      categoryRequired: 'Sélectionnez la catégorie qui correspond à votre activité.',
      phoneInvalid: 'Saisissez un numéro tunisien valide à 8 chiffres (+216).',
      fullNameRequired: 'Saisissez votre nom complet (2 caractères minimum).',
      emailInvalid: 'Saisissez une adresse e-mail valide.',
      passwordInvalid: 'Le mot de passe doit contenir entre 8 et 128 caractères.',
      termsRequired: 'Veuillez confirmer pour créer votre espace marchand.',
      emailExists: 'Un compte existe déjà avec cet e-mail. Essayez de vous connecter.',
      invalidPlan: 'Le forfait sélectionné n’est plus disponible. Veuillez en choisir un autre.',
      rateLimited: 'Trop de tentatives. Veuillez patienter une minute avant de réessayer.',
      serverBusy: 'Le service est momentanément sollicité. Réessayez dans quelques secondes.',
      networkError: 'Impossible de joindre Arbah. Vérifiez votre connexion et réessayez.',
      genericError: 'Une erreur est survenue lors de la création. Veuillez réessayer.',
    },
  },
  faq: {
    eyebrow: 'FAQ',
    title: 'Questions fréquentes.',
    items: [
      {
        q: 'Faut-il des compétences techniques pour utiliser Arbah ?',
        a: 'Non. Vous gérez vos produits, catégories, stocks, thèmes, commandes et membres d’équipe depuis votre tableau de bord.',
      },
      {
        q: 'Puis-je tester les thèmes avant de me lancer ?',
        a: 'Oui. Chaque thème présenté dispose d’une démo interactive accessible sur ordinateur et mobile.',
      },
      {
        q: 'L’arabe (RTL) est-il entièrement pris en charge ?',
        a: 'Oui. Les boutiques et le tableau de bord gèrent le français, l’anglais et l’arabe avec un vrai sens de lecture RTL.',
      },
      {
        q: 'Le paiement à la livraison est-il géré ?',
        a: 'Oui. Le parcours de commande intègre le paiement à la livraison avec calcul automatique des frais et suivi des encaissements.',
      },
      {
        q: 'Puis-je utiliser mon propre nom de domaine ?',
        a: 'Oui. Chaque boutique peut être associée à son propre domaine personnalisé vérifié.',
      },
      {
        q: 'Comment fonctionnent les comptes de livraison ?',
        a: 'Vous conservez votre propre contrat transporteur et vos tarifs. Arbah ne prélève aucune commission sur vos livraisons.',
      },
    ],
  },
  finalCta: {
    title: 'Offrez à votre marque une vitrine à sa hauteur.',
    subtitle:
      'Parcourez les boutiques de démonstration Arbah et découvrez comment votre catalogue prend vie.',
    primaryCta: 'Découvrir les thèmes',
    secondaryCta: 'Voir la démo',
  },
  footer: {
    tagline: 'Infrastructure e-commerce et thèmes distinctifs conçus pour les marques tunisiennes.',
    productHeading: 'Plateforme',
    themesHeading: 'Thèmes',
    allThemes: 'Tous les thèmes',
    rights: '© 2026 Arbah. Tous droits réservés.',
  },
};

const AR: MarketingCopy = {
  lang: 'ar',
  dir: 'rtl',
  nativeName: 'العربية',
  meta: {
    title: 'أرباح — متجرك الإلكتروني بهوية تعكس علامتك التجارية',
    description:
      'أنشئ متجرًا إلكترونيًا احترافيًا في تونس. أدر منتجاتك وطلباتك والدفع عند الاستلام والتحليلات وحسابات شركات التوصيل من منصة واحدة.',
    themesTitle: 'قوالب المتاجر — أرباح',
    themesDescription:
      'استعرض قوالب Moto وPulse وAtelier وMaison المصممة للعلامات التجارية التونسية بالعربية والفرنسية والإنجليزية.',
    pricingTitle: 'الأسعار — أرباح',
    pricingDescription:
      'باقات شفافة بالدينار التونسي بدون أي عمولة على الدفع عند الاستلام ومع حساباتك الخاصة لشركات التوصيل.',
    registerTitle: 'أنشئ متجرك — أرباح',
    registerDescription:
      'أطلق متجرك الإلكتروني التونسي في دقائق مع الدفع عند الاستلام وربط الشحن وواجهات بالعربية والفرنسية والإنجليزية.',
  },
  nav: {
    themes: 'القوالب',
    platform: 'المنصة',
    operations: 'الشحن',
    pricing: 'الأسعار',
    faq: 'الأسئلة',
    login: 'دخول',
    cta: 'أنشئ متجرك',
    skipToContent: 'تخطَّ إلى المحتوى الرئيسي',
    menuLabel: 'التنقل الرئيسي',
  },
  hero: {
    title: 'متجرك الإلكتروني. بهوية تعكس علامتك.',
    subtitle:
      'أنشئ واجهة متجر مميزة، أدر المنتجات والطلبات، استقبل الدفع عند الاستلام، وتابع مبيعاتك بالكامل من منصة واحدة مصممة لتونس.',
    primaryCta: 'أنشئ متجرك',
    secondaryCta: 'شاهد العرض المباشر',
    highlights: ['قوالب متاجر احترافية', 'الدفع عند الاستلام', 'عربية وفرنسية وإنجليزية'],
    heroImgAlt: 'تنسيق تجاري أنيق يضم حقيبة جلدية وخزفًا يدويًا وقميصًا من الكتان ونظارة شمسية وصندوق شحن على حجر دافئ',
    mobilePreviewAlt: 'عرض متجر MotoZone على الهاتف عبر منصة أرباح',
  },
  showcase: {
    eyebrow: 'قوالب المتاجر',
    title: 'منصة واحدة. هويات بصرية مختلفة.',
    subtitle:
      'كل نشاط تجاري له طابعه الخاص. اختر القالب الأنسب لمنتجاتك، خصّص ألوانك وأقسامك، وقدّم تجربة تسوق سلسة على الهاتف والحاسوب.',
    prevLabel: 'القالب السابق',
    nextLabel: 'القالب التالي',
    viewLiveDemo: 'شاهد العرض المباشر',
    desktopBadge: 'حاسوب',
    mobileBadge: 'هاتف',
    viewAllThemes: 'تصفح كل القوالب',
    items: [
      {
        key: 'moto',
        name: 'Moto',
        businessType: 'الدراجات النارية والسكوتر وقطع الغيار',
        demoStoreName: 'موتو زون',
        demoHandle: 'motozone.arbah.tn',
        description:
          'تصميم صناعي دقيق لقطع الغيار والخوذات ومعدات القيادة مع بحث سريع بالرمز SKU وتصنيفات واضحة.',
        accentHex: '#C83E1D',
        desktopImage: '/images/themes/moto-desktop.webp',
        mobileImage: '/images/themes/moto-mobile.webp',
        ambientImage: '/images/editorial/theme-moto-bg.webp',
      },
      {
        key: 'pulse',
        name: 'Pulse',
        businessType: 'الملابس وعلامات الستريت وير',
        demoStoreName: 'PULSE',
        demoHandle: 'pulse.arbah.tn',
        description:
          'واجهة جريئة عالية التباين لعلامات الملابس العصرية والإصدارات الموسمية وتجربة تسوق سريعة على الهاتف.',
        accentHex: '#6D6AE8',
        desktopImage: '/images/themes/pulse-desktop.webp',
        mobileImage: '/images/themes/pulse-mobile.webp',
        ambientImage: '/images/editorial/theme-pulse-bg.webp',
      },
      {
        key: 'atelier',
        name: 'Atelier',
        businessType: 'بوتيكات الأزياء والمجموعات الخاصة',
        demoStoreName: 'Atelier Sofia',
        demoHandle: 'atelier.arbah.tn',
        description:
          'تصميم تحريري متوسطي هادئ مخصص للأزياء النسائية والكتان الطبيعي والمجموعات الراقية.',
        accentHex: '#7D4E3D',
        desktopImage: '/images/themes/atelier-desktop.webp',
        mobileImage: '/images/themes/atelier-mobile.webp',
        ambientImage: '/images/editorial/theme-atelier-bg.webp',
      },
      {
        key: 'maison',
        name: 'Maison',
        businessType: 'الديكور والأثاث والمنزل',
        demoStoreName: 'Dar Carthage',
        demoHandle: 'maison.arbah.tn',
        description:
          'متجر معماري أنيق للخزف اليدوي وأثاث خشب الزيتون والمنسوجات الطبيعية والقطع الفنية المنزلية.',
        accentHex: '#465A4D',
        desktopImage: '/images/themes/maison-desktop.webp',
        mobileImage: '/images/themes/maison-mobile.webp',
        ambientImage: '/images/editorial/theme-maison-bg.webp',
      },
    ],
  },
  adminShowcase: {
    eyebrow: 'لوحة تحكم التاجر',
    title: 'رؤية واضحة لكل مبيعاتك ومخزونك ومظهر متجرك.',
    subtitle:
      'أدر متجرك بالكامل من لوحة سريعة وواضحة تجمع المبالغ المحصّلة والدفع عند الاستلام وتنبيهات المخزون ومحرر القوالب.',
    tabs: [
      {
        id: 'analytics',
        label: 'التحليلات والطلبات',
        heading: 'افصل بوضوح بين المبالغ المحصّلة والدفع عند الاستلام.',
        description:
          'تابع المبيعات المؤكدة ومتوسط قيمة الطلب وحالات الدفع والتوصيل وأفضل المنتجات مبيعًا وتنبيهات نفاد المخزون عبر أي فترة زمنية.',
        image: '/images/admin/admin-analytics.webp',
        alt: 'لوحة تحكم أرباح تعرض اتجاهات الإيرادات والدفع عند الاستلام وحالات الطلب وتنبيهات المخزون',
        points: [
          'فصل دقيق بين السيولة المحصّلة ومبالغ COD المنتظرة',
          'تنبيهات شاملة للمنتجات القريبة من النفاد',
          'سجل طلبات تاريخي مع تتبع واضح لحالة الدفع',
        ],
      },
      {
        id: 'themes',
        label: 'محرر القالب',
        heading: 'خصّص الألوان والخطوط والأقسام بدون كتابة كود.',
        description:
          'عدّل هوية متجرك ولوحة الألوان مع فحص التباين وشريط الإعلانات وترتيب الأقسام، وعاين التغييرات قبل نشرها مباشرة.',
        image: '/images/admin/admin-themes.webp',
        alt: 'محرر القوالب في أرباح مع خيارات الألوان وفحص التباين ومخطط الأقسام',
        points: [
          'ألوان متناسقة مع تحقق تلقائي من وضوح التباين',
          'إدارة سهلة لترتيب الأقسام وإظهارها أو إخفائها',
          'معاينة مسودة آمنة قبل النشر على نطاقك',
        ],
      },
    ],
  },
  operations: {
    eyebrow: 'الطلبات والشحن',
    title: 'مصممة على مقاس العمل اليومي للتاجر التونسي.',
    subtitle:
      'من لحظة وصول الطلب وحتى تجهيز الطرد وتسليمه لشركة التوصيل، تنظم أرباح كل خطوة في مسار عمل واحد واضح.',
    imgAlt: 'صاحب متجر مستقل يرتّب ملابس محبوكة بعناية داخل صندوق شحن أنيق على طاولة خشبية مضيئة',
    pillars: [
      {
        title: 'دفع عند الاستلام متكامل',
        description: 'حساب دقيق لإجمالي الطلب والشحن والخصومات والضرائب مباشرة على الخادم.',
      },
      {
        title: 'الكتالوج والمتغيرات والصور',
        description: 'تصنيفات متدرجة ومقاسات وألوان وتتبع SKU وتحسين تلقائي لسرعة تحميل الصور.',
      },
      {
        title: 'حساباتك لدى شركات التوصيل',
        description: 'اربط حساباتك الخاصة مع شركات التوصيل واحتفظ بأسعارك واتفاقياتك التجارية.',
      },
      {
        title: 'صلاحيات فريق واضحة',
        description: 'أضف فريقك بأدوار مخصصة تفصل بين تجهيز الطلبات وإدارة المتجر.',
      },
    ],
  },
  steps: {
    eyebrow: 'كيف تعمل',
    title: 'ثلاث خطوات واضحة للانطلاق.',
    items: [
      {
        num: '01',
        title: 'اختر تصميم متجرك',
        description: 'حدّد القالب الذي يلائم علامتك وخصّص الألوان والخطوط والأقسام.',
      },
      {
        num: '02',
        title: 'أضف منتجاتك وأسعارك',
        description: 'ارفع صور منتجاتك، اضبط المتغيرات والمخزون، وعاين المتجر على الحاسوب والهاتف.',
      },
      {
        num: '03',
        title: 'استقبل الطلبات واشحن',
        description: 'أكّد طلبات الدفع عند الاستلام، تابع حركة المخزون وأدر الشحنات من مكان واحد.',
      },
    ],
  },
  localization: {
    eyebrow: 'تجارة متعددة اللغات',
    title: 'أصيلة بالعربية والفرنسية والإنجليزية.',
    subtitle:
      'تواصل مع كل زبون في تونس باللغة التي يفضلها. تتكيّف الواجهة ولوحة التحكم بسلاسة كاملة بين اتجاه LTR وRTL.',
    points: [
      'تنسيق عربي RTL حقيقي في القوائم والبطاقات وإتمام الطلب',
      'عرض صحيح لأرقام SKU ورموز التتبع والأسعار بالدينار التونسي',
      'ترجمة المنتجات والتصنيفات مع روابط محسّنة لمحركات البحث',
    ],
    locales: [
      { label: 'العربية', tag: 'RTL', sample: 'المجموعة الجديدة متوفرة الآن', dir: 'rtl' },
      { label: 'Français', tag: 'LTR', sample: 'Nouvelle collection disponible', dir: 'ltr' },
      { label: 'English', tag: 'LTR', sample: 'New season collection live', dir: 'ltr' },
    ],
  },
  shipping: {
    eyebrow: 'الشحن والتوصيل',
    title: 'اشحن لكل ولاية دون الحاجة لفتح موقع شركة الشحن.',
    subtitle:
      'اربط حساب شركة التوصيل مرة واحدة، وبعدها أنشئ البوليصة وتابع الشحنات وتحصيل الدفع عند الاستلام كلها من لوحة تحكم واحدة بسيطة.',
    carriers: [
      { name: 'First Delivery Group', monogram: 'FDG', status: 'API v2 جاهزة', active: true, tone: 'emerald' },
      { name: 'Navex Delivery', monogram: 'NVX', status: 'ضمن الخطة القادمة', active: false, tone: 'muted' },
      { name: '24 ولاية', monogram: 'TN', status: 'مزامنة المناطق', active: true, tone: 'obsidian' },
      { name: 'طلبات الاستلام', monogram: 'PDF', status: 'كشوفات مجمّعة', active: true, tone: 'accent' },
      { name: 'تتبع التحصيل', monogram: 'TND', status: 'سجل COD مستقل', active: true, tone: 'emerald' },
    ],
    features: [
      {
        title: 'بوليصة بضغطة واحدة',
        description: 'أنشئ الشحنة واطبع البوليصة مباشرة من صفحة الطلب داخل لوحة التحكم.',
      },
      {
        title: 'تتبع مباشر',
        description: 'تتحدث حالة الشحنة تلقائيًا لتبقى أنت وعميلك على اطلاع دائم بمكان الطرد.',
      },
      {
        title: 'تحصيل الدفع عند الاستلام',
        description: 'فصل واضح بين المبالغ المتوقعة والمحصّلة والمحوّلة من شركة التوصيل.',
      },
      {
        title: 'سعر لكل ولاية ومنطقة',
        description: 'حدّد مصاريف الشحن لكل ولاية أو فعّل الشحن المجاني أو حسب الوزن.',
      },
    ],
    tracker: {
      carrierLabel: 'First Delivery Group',
      subtitle: 'معاينة توضيحية لتتبع الشحنة',
      code: 'FDG-48213',
      codAmount: '145 TND',
      note: 'مربوط مباشرة بحسابك لدى شركة التوصيل',
      liveTag: 'API v2',
      steps: [
        { label: 'تم حجز الشحنة', state: 'active' },
        { label: 'استلمها المندوب', state: 'done' },
        { label: 'في الطريق للتوصيل', state: 'pending' },
        { label: 'تم التسليم وتحصيل المبلغ', state: 'pending' },
      ],
    },
  },
  pricing: {
    eyebrow: 'الأسعار',
    title: 'باقات واضحة وشفافة بالدينار التونسي.',
    subtitle:
      'احتفظ بكامل أرباحك وأسعارك المتفاوض عليها مع شركات التوصيل. بدون أي عمولة على الدفع عند الاستلام.',
    billingAriaLabel: 'فترة الدفع',
    monthlyLabel: 'شهري',
    annualLabel: 'سنوي',
    saveBadge: 'وفّر 20%',
    perMonth: '/ شهريًا',
    billedMonthly: 'دفع شهري · يمكنك الإلغاء في أي وقت',
    billedAnnual: 'دفع سنوي · شامل خصم 20%',
    footnote:
      'الأسعار معروضة بالدينار التونسي (TND). باقات مبدئية للإطلاق — يُرجى تأكيد التسعيرة النهائية قبل التفعيل التجاري. لا توجد أي عمولة على الشحن أو COD.',
    plans: [
      {
        id: 'starter',
        name: 'Starter',
        description: 'كل ما تحتاجه لإطلاق متجرك الأول بهوية احترافية في تونس.',
        monthlyPrice: '49',
        annualPrice: '39',
        currency: 'TND',
        ctaLabel: 'ابدأ الآن',
        features: [
          'متجر واحد مع محرر القوالب وتخصيص الهوية',
          'المنتجات والمتغيرات وSKU وتحسين الصور تلقائيًا',
          'الدفع عند الاستلام وإدارة الطلبات الكاملة',
          'مناطق وأسعار الشحن ورموز الخصم',
          'واجهة بالعربية (RTL) والفرنسية والإنجليزية',
        ],
      },
      {
        id: 'growth',
        name: 'Growth',
        description: 'مصممة للعلامات التجارية التونسية التي تشحن يوميًا لكل الولايات.',
        badge: 'الأكثر اختيارًا',
        featured: true,
        monthlyPrice: '99',
        annualPrice: '79',
        currency: 'TND',
        ctaLabel: 'اختر Growth',
        features: [
          'كل مميزات باقة Starter',
          'ربط مباشر مع First Delivery Group API v2',
          'إصدار البوالص وطلبات الاستلام وتتبع الشحنات',
          'مطابقة مبالغ COD وسجل التحويلات المالية',
          'تحليلات شاملة وتنبيهات نفاد المخزون',
          'نطاق مخصص موثّق وصلاحيات فريق العمل',
        ],
      },
      {
        id: 'business',
        name: 'Business',
        description: 'للعلامات التجارية الكبيرة التي تدير عدة متاجر وفرق عمل متعددة.',
        monthlyPrice: '199',
        annualPrice: '159',
        currency: 'TND',
        ctaLabel: 'اختر Business',
        features: [
          'كل مميزات باقة Growth',
          'عدة متاجر مستقلة تحت حساب واحد',
          'نطاق مخصص موثّق لكل متجر',
          'تحكم دقيق في صلاحيات الأعضاء',
          'مرافقة خاصة عند الإطلاق ونقل البيانات',
        ],
      },
    ],
  },
  register: {
    sideHeadline: 'مصممة للعلامات التجارية التونسية الجاهزة للبيع.',
    sideSubtitle:
      'جهّز واجهة متجرك، اربط حساب شركة التوصيل الخاصة بك، وأدر طلبات الدفع عند الاستلام من لوحة تحكم واحدة.',
    trustItems: [
      'بدون أي عمولة على طلبات الدفع عند الاستلام',
      'دعم أصيل للعربية (RTL) والفرنسية والإنجليزية',
      'مساحة متجر معزولة ونطاقات مخصصة موثّقة',
    ],
    planCardLabel: 'الباقة المختارة',
    changePlan: 'تغيير الباقة',
    monthlyBilling: 'دفع شهري',
    annualBilling: 'دفع سنوي (-20%)',
    activationNote: 'لا يتم خصم أي مبلغ اليوم — يتم تفعيل الباقة بعد إعداد متجرك.',
    stepOf: 'الخطوة {step} من 2',
    step1Label: 'متجرك',
    step2Label: 'حسابك',
    step1Title: 'لنبدأ ببناء متجرك.',
    step1Subtitle: 'أخبرنا قليلاً عن نشاطك التجاري وسنجهّز مساحتك فورًا.',
    storeNameLabel: 'اسم المتجر',
    storeNamePlaceholder: 'مثال: دار أميرة',
    categoryLabel: 'ماذا تبيع؟',
    categories: [
      { id: 'fashion', label: 'ملابس وأزياء' },
      { id: 'electronics', label: 'إلكترونيات' },
      { id: 'food_groceries', label: 'مواد غذائية' },
      { id: 'beauty_cosmetics', label: 'تجميل وعناية' },
      { id: 'home_living', label: 'منزل وديكور' },
      { id: 'sports', label: 'رياضة' },
      { id: 'accessories', label: 'إكسسوارات' },
      { id: 'automotive', label: 'سيارات وقطع غيار' },
      { id: 'health_wellness', label: 'صحة وعافية' },
      { id: 'gifts_handmade', label: 'هدايا وحرف يدوية' },
      { id: 'other', label: 'أخرى' },
    ],
    phoneLabel: 'رقم الهاتف',
    phonePlaceholder: '22 123 456',
    phoneHelper: 'نستخدمه للتواصل معك بخصوص متجرك عند الحاجة فقط.',
    continueBtn: 'متابعة',
    step2Title: 'أنشئ حساب التاجر الخاص بك.',
    step2Subtitle: 'بيانات الدخول إلى لوحة تحكم متجرك على أرباح.',
    fullNameLabel: 'الاسم الكامل',
    fullNamePlaceholder: 'مثال: أميرة بن علي',
    emailLabel: 'البريد الإلكتروني',
    emailPlaceholder: 'you@brand.tn',
    passwordLabel: 'كلمة المرور',
    passwordPlaceholder: 'اختر كلمة مرور قوية',
    passwordHint: 'استخدم من 8 إلى 128 حرفًا.',
    showPassword: 'إظهار كلمة المرور',
    hidePassword: 'إخفاء كلمة المرور',
    termsPrefix: 'أفهم أن الباقة المختارة تبدأ بحالة قيد التفعيل وأوافق على إنشاء مساحة متجر أرباح.',
    backBtn: 'رجوع',
    submitBtn: 'أنشئ متجري',
    submittingBtn: 'جارٍ إنشاء متجرك…',
    alreadyHaveAccount: 'لديك متجر بالفعل؟',
    loginLink: 'تسجيل الدخول',
    successTitle: 'متجرك جاهز الآن.',
    successSubtitle: 'جارٍ تحويلك إلى لوحة التحكم لتخصيص القالب وإضافة منتجاتك.',
    openDashboardBtn: 'افتح لوحة التحكم',
    errors: {
      storeNameRequired: 'أدخل اسم المتجر (حرفان على الأقل).',
      categoryRequired: 'اختر النشاط الأقرب لما تبيعه.',
      phoneInvalid: 'أدخل رقم هاتف تونسي صحيح من 8 أرقام (+216).',
      fullNameRequired: 'أدخل اسمك الكامل (حرفان على الأقل).',
      emailInvalid: 'أدخل بريدًا إلكترونيًا صحيحًا.',
      passwordInvalid: 'يجب أن تتراوح كلمة المرور بين 8 و128 حرفًا.',
      termsRequired: 'يرجى التأكيد للمتابعة وإنشاء متجرك.',
      emailExists: 'يوجد حساب مسجل بهذا البريد بالفعل. جرّب تسجيل الدخول.',
      invalidPlan: 'الباقة المختارة غير متاحة حاليًا. اختر باقة أخرى.',
      rateLimited: 'محاولات كثيرة. انتظر دقيقة وحاول مجددًا.',
      serverBusy: 'الخدمة مشغولة حاليًا. يرجى المحاولة بعد ثوانٍ.',
      networkError: 'تعذر الاتصال بأرباح. تحقق من اتصالك بالإنترنت وأعد المحاولة.',
      genericError: 'حدث خطأ أثناء إنشاء متجرك. يرجى المحاولة مرة أخرى.',
    },
  },
  faq: {
    eyebrow: 'الأسئلة الشائعة',
    title: 'أسئلة يطرحها التجار.',
    items: [
      {
        q: 'هل أحتاج إلى خبرة تقنية لاستخدام أرباح؟',
        a: 'لا. إدارة المنتجات والتصنيفات والمخزون وتصميم المتجر والطلبات وفريق العمل تتم كلها من لوحة تحكم بصرية بسيطة.',
      },
      {
        q: 'هل يمكنني معاينة القوالب قبل الإطلاق؟',
        a: 'نعم. يتضمن كل قالب في المعرض رابط عرض مباشر يمكنك تصفحه على الحاسوب والهاتف.',
      },
      {
        q: 'هل اللغة العربية (RTL) مدعومة بالكامل؟',
        a: 'نعم. تدعم المتاجر ولوحة التحكم العربية والفرنسية والإنجليزية مع اتجاه RTL كامل وعزل صحيح للأسعار والرموز.',
      },
      {
        q: 'هل الدفع عند الاستلام مدعوم؟',
        a: 'نعم. مسار الشراء وإدارة الطلبات والمتابعة مصمم بالكامل للدفع عند الاستلام وحساب الشحن بدقة على الخادم.',
      },
      {
        q: 'هل يمكنني ربط نطاقي الخاص؟',
        a: 'نعم. يدعم كل متجر نطاقًا مخصصًا موثّقًا وهوية بصرية مستقلة.',
      },
      {
        q: 'كيف تعمل حسابات التوصيل؟',
        a: 'يحتفظ كل تاجر بعلاقته المباشرة وأسعاره مع شركة التوصيل دون أي عمولة من أرباح على الشحن.',
      },
    ],
  },
  finalCta: {
    title: 'امنح علامتك واجهة متجر تليق بها.',
    subtitle:
      'تصفّح عروض أرباح المباشرة وشاهد كيف تبرز منتجاتك وهويتك بأفضل صورة.',
    primaryCta: 'اكتشف القوالب',
    secondaryCta: 'شاهد العرض المباشر',
  },
  footer: {
    tagline: 'بنية تجارة إلكترونية ومتاجر مميزة مصممة للعلامات التونسية.',
    productHeading: 'المنصة',
    themesHeading: 'القوالب',
    allThemes: 'كل القوالب',
    rights: '© 2026 أرباح. جميع الحقوق محفوظة.',
  },
};

export const DICTIONARIES: Readonly<Record<Locale, MarketingCopy>> = {
  en: EN,
  fr: FR,
  ar: AR,
};

export function getCopy(locale: Locale): MarketingCopy {
  return DICTIONARIES[locale] ?? EN;
}
