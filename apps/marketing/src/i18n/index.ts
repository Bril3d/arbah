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
    perYear: string;
    billedMonthly: string;
    billedAnnualTemplate: string;
    footnote: string;
    plans: Array<{
      id: PlanId;
      name: string;
      description: string;
      badge?: string;
      includesPrefix?: string;
      ctaLabel: string;
      features: string[];
    }>;
    comparison: {
      title: string;
      subtitle: string;
      featureCol: string;
      includedAria: string;
      notIncludedAria: string;
      mobileScrollHint: string;
      groups: Array<{
        heading: string;
        rows: Array<{
          label: string;
          starter: boolean | string;
          growth: boolean | string;
          pro: boolean | string;
          business: boolean | string;
        }>;
      }>;
    };
    faq: {
      eyebrow: string;
      title: string;
      items: Array<{ q: string; a: string }>;
    };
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
        key: 'volt',
        name: 'Volt',
        businessType: 'Electronics, audio & smart tech',
        demoStoreName: 'VoltTech',
        demoHandle: 'volt.arbah.tn',
        description:
          'High-contrast obsidian and electric violet electronics storefront built for smartphones, laptops, studio audio, and clear specifications.',
        accentHex: '#5B2EFF',
        desktopImage: '/images/themes/volt-desktop.webp',
        mobileImage: '/images/themes/volt-mobile.webp',
        ambientImage: '/images/editorial/theme-volt-bg.webp',
      },
      {
        key: 'atelier',
        name: 'Atelier',
        businessType: 'Cosmetics, skincare & beauty',
        demoStoreName: 'Atelier',
        demoHandle: 'atelier.arbah.tn',
        description:
          'Airy blush-ivory cosmetics storefront with serif editorial headings, routine browsing, and a persistent live shopping bag sidebar.',
        accentHex: '#D94B72',
        desktopImage: '/images/themes/atelier-desktop.webp',
        mobileImage: '/images/themes/atelier-mobile.webp',
        ambientImage: '/images/editorial/theme-atelier-bg.webp',
      },
      {
        key: 'maison',
        name: 'Maison',
        businessType: 'Furniture, decor & home living',
        demoStoreName: 'Nordic',
        demoHandle: 'maison.arbah.tn',
        description:
          'Warm alabaster and walnut Nordic furniture storefront designed for living rooms, bedrooms, lighting, and timeless home objects.',
        accentHex: '#7C5A3E',
        desktopImage: '/images/themes/maison-desktop.webp',
        mobileImage: '/images/themes/maison-mobile.webp',
        ambientImage: '/images/editorial/theme-maison-bg.webp',
      },
      {
        key: 'motion',
        name: 'Motion',
        businessType: 'Gym equipment & athletic gear',
        demoStoreName: 'PeakForce',
        demoHandle: 'motion.arbah.tn',
        description:
          'Carbon-dark athletic storefront with electric volt accents engineered for dumbbells, kettlebells, racks, and training gear.',
        accentHex: '#C7F000',
        desktopImage: '/images/themes/motion-desktop.webp',
        mobileImage: '/images/themes/motion-mobile.webp',
        ambientImage: '/images/editorial/theme-motion-bg.webp',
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
    title: 'Choose the plan that fits your business.',
    subtitle:
      'Start small. Grow when you’re ready. Keep control of your sales, your catalog, and your customer relationships.',
    billingAriaLabel: 'Billing cycle',
    monthlyLabel: 'Monthly',
    annualLabel: 'Annual',
    saveBadge: 'Save 2 months',
    perMonth: '/ month',
    perYear: '/ year',
    billedMonthly: 'Billed monthly · No sales commission',
    billedAnnualTemplate: 'Save {savings} · ≈ {equiv}/mo',
    footnote:
      'Prices shown in Tunisian Dinars (TND). No Arbah sales commission or per-order fee. Third-party carrier fees and future online payment gateway fees still apply where applicable. Account activation follows setup.',
    plans: [
      {
        id: 'starter',
        name: 'Starter',
        description: 'Start selling online with your first Tunisian storefront.',
        ctaLabel: 'Start selling',
        features: [
          '1 branded storefront',
          'Products, variants & SKUs',
          'Inventory & low-stock alerts',
          'Cash on Delivery & order management',
          'Responsive media optimization',
          'Arabic (RTL), French & English',
        ],
      },
      {
        id: 'growth',
        name: 'Growth',
        badge: 'Most popular',
        description: 'Grow your business with custom domains, discounts, and analytics.',
        includesPrefix: 'Everything in Starter, plus:',
        ctaLabel: 'Grow my business',
        features: [
          'Custom domain verification',
          'Discount codes & shipping zones',
          'Tax rules & pricing engine',
          'Store-wide sales & COD analytics',
          'Theme Studio branding & draft preview',
          'Role-based team access (Owner, Admin, Staff)',
        ],
      },
      {
        id: 'pro',
        name: 'Pro',
        description: 'Take full control with carrier integration and financial reconciliation.',
        includesPrefix: 'Everything in Growth, plus:',
        ctaLabel: 'Get more control',
        features: [
          'First Delivery Group API v2 integration',
          'Waybill generation & pickup manifests',
          'Shipment tracking sync',
          'COD collection & remittance ledger',
          'Cash-flow & refund transaction ledger',
          'Navex integration (on roadmap)',
        ],
      },
      {
        id: 'business',
        name: 'Business',
        description: 'Scale multiple brands from isolated storefronts under one account.',
        includesPrefix: 'Everything in Pro, plus:',
        ctaLabel: 'Scale my business',
        features: [
          'Multiple storefronts under one tenant',
          'Strict tenant & store data isolation',
          'Independent domain & branding per store',
          'Granular store-level member roles',
          'Dedicated multi-language catalog per brand',
          'Independent payment & shipping setup per store',
        ],
      },
    ],
    comparison: {
      title: 'Compare plans side by side',
      subtitle: 'Built strictly on real Arbah capabilities — zero hidden transaction commissions.',
      featureCol: 'Feature',
      includedAria: 'Included',
      notIncludedAria: 'Not included',
      mobileScrollHint: 'Swipe horizontally to compare all plans →',
      groups: [
        {
          heading: 'Store & catalog',
          rows: [
            { label: 'Storefronts under one account', starter: '1', growth: '1', pro: '1', business: 'Multiple' },
            { label: 'Products, variants & SKUs', starter: true, growth: true, pro: true, business: true },
            { label: 'Automatic WebP image optimization', starter: true, growth: true, pro: true, business: true },
            { label: 'Inventory & low-stock alerts', starter: true, growth: true, pro: true, business: true },
            { label: 'Theme Studio & draft preview', starter: true, growth: true, pro: true, business: true },
            { label: 'Arabic (RTL), French & English', starter: true, growth: true, pro: true, business: true },
            { label: 'Verified custom domain', starter: false, growth: true, pro: true, business: true },
          ],
        },
        {
          heading: 'Sales & operations',
          rows: [
            { label: 'Cash on Delivery checkout', starter: true, growth: true, pro: true, business: true },
            { label: 'Order snapshots & status tracking', starter: true, growth: true, pro: true, business: true },
            { label: 'Shipping zones & delivery rates', starter: true, growth: true, pro: true, business: true },
            { label: 'Discount codes & tax rules', starter: false, growth: true, pro: true, business: true },
            { label: 'Sales & pending COD analytics', starter: false, growth: true, pro: true, business: true },
            { label: 'First Delivery Group API v2', starter: false, growth: false, pro: true, business: true },
            { label: 'Waybills & pickup manifests', starter: false, growth: false, pro: true, business: true },
            { label: 'COD remittance reconciliation ledger', starter: false, growth: false, pro: true, business: true },
          ],
        },
        {
          heading: 'Teams & architecture',
          rows: [
            { label: 'Arbah sales commission', starter: '0%', growth: '0%', pro: '0%', business: '0%' },
            { label: 'Store-level RBAC (Owner/Admin/Staff)', starter: false, growth: true, pro: true, business: true },
            { label: 'Isolated multi-tenant RLS security', starter: true, growth: true, pro: true, business: true },
            { label: 'Multi-store branding & settings', starter: false, growth: false, pro: false, business: true },
          ],
        },
      ],
    },
    faq: {
      eyebrow: 'Pricing FAQ',
      title: 'Common questions about plans.',
      items: [
        {
          q: 'Do I pay any commission on my sales?',
          a: 'No. Arbah does not charge sales commissions or per-order fees. Third-party carrier delivery charges and any external payment provider fees still apply under your own contracts.',
        },
        {
          q: 'How does annual billing work?',
          a: 'Annual plans equal 10 monthly payments instead of 12, saving 2 full months every year (58 TND on Starter, 118 TND on Growth, 198 TND on Pro, and 358 TND on Business).',
        },
        {
          q: 'Am I charged when I register?',
          a: 'No payment is collected during registration today. Your selected plan is saved in pending activation status so you can set up your store first.',
        },
        {
          q: 'Can I change my selected plan later?',
          a: 'Yes. You can switch your selected plan before activation or adjust as your catalog and fulfillment needs grow.',
        },
        {
          q: 'Can I use my own custom domain?',
          a: 'Yes. Custom domain verification is supported so your storefront runs under your own brand domain.',
        },
        {
          q: 'Are delivery carrier fees included?',
          a: 'No. Each merchant connects their own carrier relationship (for example, First Delivery Group) and pays their carrier directly using their negotiated rates.',
        },
      ],
    },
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
    annualBilling: 'Annual billing (save 2 months)',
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
        key: 'volt',
        name: 'Volt',
        businessType: 'Électronique, audio & tech',
        demoStoreName: 'VoltTech',
        demoHandle: 'volt.arbah.tn',
        description:
          'Boutique électronique contrastée obsidienne et violet électrique conçue pour les smartphones, PC portables, audio et fiches techniques claires.',
        accentHex: '#5B2EFF',
        desktopImage: '/images/themes/volt-desktop.webp',
        mobileImage: '/images/themes/volt-mobile.webp',
        ambientImage: '/images/editorial/theme-volt-bg.webp',
      },
      {
        key: 'atelier',
        name: 'Atelier',
        businessType: 'Cosmétiques, soins & beauté',
        demoStoreName: 'Atelier',
        demoHandle: 'atelier.arbah.tn',
        description:
          'Boutique beauté lumineuse rose poudré avec typographie serif éditoriale, parcours par routine et panier latéral en direct.',
        accentHex: '#D94B72',
        desktopImage: '/images/themes/atelier-desktop.webp',
        mobileImage: '/images/themes/atelier-mobile.webp',
        ambientImage: '/images/editorial/theme-atelier-bg.webp',
      },
      {
        key: 'maison',
        name: 'Maison',
        businessType: 'Mobilier, déco & maison',
        demoStoreName: 'Nordic',
        demoHandle: 'maison.arbah.tn',
        description:
          'Boutique nordique chaleureuse en albâtre et noyer pensée pour le salon, la chambre, les luminaires et les objets durables.',
        accentHex: '#7C5A3E',
        desktopImage: '/images/themes/maison-desktop.webp',
        mobileImage: '/images/themes/maison-mobile.webp',
        ambientImage: '/images/editorial/theme-maison-bg.webp',
      },
      {
        key: 'motion',
        name: 'Motion',
        businessType: 'Matériel de sport & musculation',
        demoStoreName: 'PeakForce',
        demoHandle: 'motion.arbah.tn',
        description:
          'Boutique athlétique sombre aux accents volt électriques conçue pour les haltères, kettlebells, bancs et équipements d’entraînement.',
        accentHex: '#C7F000',
        desktopImage: '/images/themes/motion-desktop.webp',
        mobileImage: '/images/themes/motion-mobile.webp',
        ambientImage: '/images/editorial/theme-motion-bg.webp',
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
    title: 'Choisissez le forfait adapté à votre activité.',
    subtitle:
      'Démarrez simplement. Évoluez à votre rythme. Gardez le contrôle de vos ventes, de votre catalogue et de vos clients.',
    billingAriaLabel: 'Cycle de facturation',
    monthlyLabel: 'Mensuel',
    annualLabel: 'Annuel',
    saveBadge: '2 mois offerts',
    perMonth: '/ mois',
    perYear: '/ an',
    billedMonthly: 'Facturé chaque mois · 0 % de commission',
    billedAnnualTemplate: 'Économisez {savings} · ≈ {equiv}/mois',
    footnote:
      'Tarifs affichés en dinars tunisiens (TND). Aucune commission Arbah sur vos ventes ni frais par commande. Les frais transporteurs et prestataires de paiement tiers restent à votre charge.',
    plans: [
      {
        id: 'starter',
        name: 'Starter',
        description: 'Lancez votre première boutique en ligne en Tunisie.',
        ctaLabel: 'Commencer à vendre',
        features: [
          '1 boutique personnalisable',
          'Produits, variantes et SKU',
          'Stocks et alertes de rupture',
          'Paiement à la livraison et commandes',
          'Optimisation automatique des images',
          'Français, Arabe (RTL) et Anglais',
        ],
      },
      {
        id: 'growth',
        name: 'Growth',
        badge: 'Plus populaire',
        description: 'Développez votre marque avec domaine propre, promos et analytique.',
        includesPrefix: 'Tout dans Starter, plus :',
        ctaLabel: 'Développer ma boutique',
        features: [
          'Domaine personnalisé vérifié',
          'Codes promo et zones de livraison',
          'Règles fiscales et moteur tarifaire',
          'Analytique ventes et COD en attente',
          'Studio de thème et aperçu brouillon',
          'Gestion d’équipe par rôles',
        ],
      },
      {
        id: 'pro',
        name: 'Pro',
        description: 'Gardez la maîtrise avec vos transporteurs et le rapprochement COD.',
        includesPrefix: 'Tout dans Growth, plus :',
        ctaLabel: 'Prendre le contrôle',
        features: [
          'Intégration First Delivery Group API v2',
          'Bordereaux PDF et ramassages groupés',
          'Synchronisation du suivi colis',
          'Journal de rapprochement COD',
          'Grand livre des paiements et remboursements',
          'Navex Delivery (feuille de route)',
        ],
      },
      {
        id: 'business',
        name: 'Business',
        description: 'Pilotez plusieurs marques depuis des boutiques isolées.',
        includesPrefix: 'Tout dans Pro, plus :',
        ctaLabel: 'Passer à l’échelle',
        features: [
          'Plusieurs boutiques sous un même compte',
          'Isolation stricte des données par boutique',
          'Domaine et branding distincts par marque',
          'Permissions fines par membre et boutique',
          'Catalogue multilingue indépendant',
          'Transporteurs et paiements propres à chaque boutique',
        ],
      },
    ],
    comparison: {
      title: 'Comparer les forfaits en détail',
      subtitle: 'Basé strictement sur les fonctionnalités réelles d’Arbah, sans frais cachés.',
      featureCol: 'Fonctionnalité',
      includedAria: 'Inclus',
      notIncludedAria: 'Non inclus',
      mobileScrollHint: 'Faites défiler horizontalement pour comparer →',
      groups: [
        {
          heading: 'Boutique et catalogue',
          rows: [
            { label: 'Boutiques par compte', starter: '1', growth: '1', pro: '1', business: 'Multiples' },
            { label: 'Produits, variantes et SKU', starter: true, growth: true, pro: true, business: true },
            { label: 'Optimisation WebP automatique', starter: true, growth: true, pro: true, business: true },
            { label: 'Gestion des stocks et alertes', starter: true, growth: true, pro: true, business: true },
            { label: 'Studio de thème et aperçu brouillon', starter: true, growth: true, pro: true, business: true },
            { label: 'Français, Arabe (RTL) et Anglais', starter: true, growth: true, pro: true, business: true },
            { label: 'Domaine personnalisé vérifié', starter: false, growth: true, pro: true, business: true },
          ],
        },
        {
          heading: 'Ventes et opérations',
          rows: [
            { label: 'Paiement à la livraison (COD)', starter: true, growth: true, pro: true, business: true },
            { label: 'Historique commandes et statuts', starter: true, growth: true, pro: true, business: true },
            { label: 'Zones et tarifs de livraison', starter: true, growth: true, pro: true, business: true },
            { label: 'Codes promo et taxes', starter: false, growth: true, pro: true, business: true },
            { label: 'Analytique ventes et COD en attente', starter: false, growth: true, pro: true, business: true },
            { label: 'First Delivery Group API v2', starter: false, growth: false, pro: true, business: true },
            { label: 'Bordereaux et ramassages groupés', starter: false, growth: false, pro: true, business: true },
            { label: 'Rapprochement des reversements COD', starter: false, growth: false, pro: true, business: true },
          ],
        },
        {
          heading: 'Équipe et architecture',
          rows: [
            { label: 'Commission Arbah sur les ventes', starter: '0 %', growth: '0 %', pro: '0 %', business: '0 %' },
            { label: 'Rôles équipe (Owner/Admin/Staff)', starter: false, growth: true, pro: true, business: true },
            { label: 'Sécurité multi-tenant RLS isolée', starter: true, growth: true, pro: true, business: true },
            { label: 'Multi-boutiques et branding indépendant', starter: false, growth: false, pro: false, business: true },
          ],
        },
      ],
    },
    faq: {
      eyebrow: 'FAQ Tarifs',
      title: 'Questions fréquentes sur les forfaits.',
      items: [
        {
          q: 'Prenez-vous une commission sur mes ventes ?',
          a: 'Non. Arbah ne prélève aucune commission sur vos ventes ni de frais par commande. Les frais de livraison et éventuels frais de paiement tiers restent régis par vos propres contrats.',
        },
        {
          q: 'Comment fonctionne la facturation annuelle ?',
          a: 'Le paiement annuel correspond à 10 mensualités au lieu de 12 : 2 mois offerts chaque année (58 TND sur Starter, 118 TND sur Growth, 198 TND sur Pro et 358 TND sur Business).',
        },
        {
          q: 'Suis-je débité lors de l’inscription ?',
          a: 'Aucun paiement n’est demandé à l’inscription. Votre forfait est enregistré en attente d’activation pendant que vous préparez votre boutique.',
        },
        {
          q: 'Puis-je changer de forfait plus tard ?',
          a: 'Oui. Vous pouvez ajuster votre choix avant activation ou évoluer au fur et à mesure de votre croissance.',
        },
        {
          q: 'Puis-je connecter mon propre nom de domaine ?',
          a: 'Oui. La vérification DNS de domaine personnalisé est prise en charge pour afficher votre marque sur votre propre adresse.',
        },
        {
          q: 'Les frais de livraison sont-ils inclus ?',
          a: 'Non. Chaque marchand connecte son propre compte transporteur (ex. First Delivery Group) et règle ses expéditions selon ses tarifs négociés.',
        },
      ],
    },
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
    annualBilling: 'Facturation annuelle (2 mois offerts)',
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
        key: 'volt',
        name: 'Volt',
        businessType: 'الإلكترونيات والصوتيات والأجهزة الذكية',
        demoStoreName: 'VoltTech',
        demoHandle: 'volt.arbah.tn',
        description:
          'واجهة إلكترونيات عالية التباين بلمسات بنفسجية كهربائية مخصصة للهواتف والحواسيب والصوتيات مع مواصفات واضحة.',
        accentHex: '#5B2EFF',
        desktopImage: '/images/themes/volt-desktop.webp',
        mobileImage: '/images/themes/volt-mobile.webp',
        ambientImage: '/images/editorial/theme-volt-bg.webp',
      },
      {
        key: 'atelier',
        name: 'Atelier',
        businessType: 'مستحضرات التجميل والعناية بالبشرة',
        demoStoreName: 'Atelier',
        demoHandle: 'atelier.arbah.tn',
        description:
          'متجر جمال هادئ بدرجات الورد الفاتح وخطوط أنيقة مع تصفّح حسب الروتين وشريط سلة تسوق مباشر.',
        accentHex: '#D94B72',
        desktopImage: '/images/themes/atelier-desktop.webp',
        mobileImage: '/images/themes/atelier-mobile.webp',
        ambientImage: '/images/editorial/theme-atelier-bg.webp',
      },
      {
        key: 'maison',
        name: 'Maison',
        businessType: 'الأثاث والديكور والمنزل',
        demoStoreName: 'Nordic',
        demoHandle: 'maison.arbah.tn',
        description:
          'متجر أثاث اسكندنافي دافئ بألوان طبيعية مخصص لغرف المعيشة والنوم والإضاءة وقطع الديكور الراقية.',
        accentHex: '#7C5A3E',
        desktopImage: '/images/themes/maison-desktop.webp',
        mobileImage: '/images/themes/maison-mobile.webp',
        ambientImage: '/images/editorial/theme-maison-bg.webp',
      },
      {
        key: 'motion',
        name: 'Motion',
        businessType: 'معدات الجيم واللياقة البدنية',
        demoStoreName: 'PeakForce',
        demoHandle: 'motion.arbah.tn',
        description:
          'متجر رياضي داكن بلمسات فولت نيون مصمّم للدمبل والكيتل بل ومقاعد التدريب ومعدات القوة.',
        accentHex: '#C7F000',
        desktopImage: '/images/themes/motion-desktop.webp',
        mobileImage: '/images/themes/motion-mobile.webp',
        ambientImage: '/images/editorial/theme-motion-bg.webp',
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
    title: 'اختر الباقة الأنسب لنشاطك التجاري.',
    subtitle:
      'ابدأ بخطوة بسيطة، وتوسّع عندما تكون جاهزًا. احتفظ بالتحكم الكامل في مبيعاتك وكتالوجك وعلاقتك بعملائك.',
    billingAriaLabel: 'فترة الدفع',
    monthlyLabel: 'شهري',
    annualLabel: 'سنوي',
    saveBadge: 'وفّر شهرين',
    perMonth: '/ شهريًا',
    perYear: '/ سنويًا',
    billedMonthly: 'دفع شهري · بدون عمولة مبيعات',
    billedAnnualTemplate: 'وفّر {savings} · ≈ {equiv}/شهر',
    footnote:
      'الأسعار معروضة بالدينار التونسي (TND). لا تفرض أرباح أي عمولة على المبيعات أو رسوم لكل طلب. تبقى رسوم شركات التوصيل وخدمات الدفع الخارجية خاضعة لعقودك الخاصة.',
    plans: [
      {
        id: 'starter',
        name: 'Starter',
        description: 'ابدأ البيع عبر الإنترنت بمتجرك التونسي الأول.',
        ctaLabel: 'ابدأ البيع',
        features: [
          'متجر واحد بهويتك',
          'المنتجات والمتغيرات ورموز SKU',
          'إدارة المخزون وتنبيهات النفاد',
          'الدفع عند الاستلام وإدارة الطلبات',
          'تحسين تلقائي للصور',
          'العربية (RTL) والفرنسية والإنجليزية',
        ],
      },
      {
        id: 'growth',
        name: 'Growth',
        badge: 'الأكثر اختيارًا',
        description: 'نمِّ متجرك بنطاق خاص وتخفيضات وتحليلات واضحة.',
        includesPrefix: 'كل مميزات Starter، بالإضافة إلى:',
        ctaLabel: 'نمِّ متجري',
        features: [
          'ربط وتوثيق نطاق خاص',
          'رموز الخصم ومناطق الشحن',
          'قواعد الضرائب وحساب الأسعار',
          'تحليلات المبيعات وCOD المنتظر',
          'محرر القوالب ومعاينة المسودة',
          'إدارة فريق العمل بالأدوار',
        ],
      },
      {
        id: 'pro',
        name: 'Pro',
        description: 'تحكم كامل مع ربط الشحن ومطابقة الدفع عند الاستلام.',
        includesPrefix: 'كل مميزات Growth، بالإضافة إلى:',
        ctaLabel: 'تحكم أكبر',
        features: [
          'ربط First Delivery Group API v2',
          'إصدار البوالص وطلبات الاستلام',
          'مزامنة تتبع الشحنات',
          'سجل مطابقة تحصيلات COD',
          'سجل المعاملات والاسترجاعات المالية',
          'Navex Delivery (ضمن الخطة)',
        ],
      },
      {
        id: 'business',
        name: 'Business',
        description: 'أدر عدة علامات تجارية من متاجر معزولة تحت حساب واحد.',
        includesPrefix: 'كل مميزات Pro، بالإضافة إلى:',
        ctaLabel: 'وسّع أعمالي',
        features: [
          'عدة متاجر تحت حساب واحد',
          'عزل أمني كامل للبيانات لكل متجر',
          'نطاق وهوية مستقلة لكل علامة',
          'صلاحيات دقيقة حسب المتجر والعضو',
          'كتالوج متعدد اللغات مستقل',
          'إعدادات شحن ودفع مستقلة لكل متجر',
        ],
      },
    ],
    comparison: {
      title: 'مقارنة الباقات بالتفصيل',
      subtitle: 'مبنية فقط على الميزات الموجودة فعليًا في أرباح بدون عمولات مخفية.',
      featureCol: 'الميزة',
      includedAria: 'متوفر',
      notIncludedAria: 'غير متوفر',
      mobileScrollHint: 'اسحب أفقيًا لمقارنة جميع الباقات ←',
      groups: [
        {
          heading: 'المتجر والكتالوج',
          rows: [
            { label: 'عدد المتاجر تحت حساب واحد', starter: '1', growth: '1', pro: '1', business: 'متعددة' },
            { label: 'المنتجات والمتغيرات وSKU', starter: true, growth: true, pro: true, business: true },
            { label: 'تحسين صور WebP تلقائيًا', starter: true, growth: true, pro: true, business: true },
            { label: 'إدارة المخزون وتنبيهات النفاد', starter: true, growth: true, pro: true, business: true },
            { label: 'محرر القالب ومعاينة المسودة', starter: true, growth: true, pro: true, business: true },
            { label: 'العربية (RTL) والفرنسية والإنجليزية', starter: true, growth: true, pro: true, business: true },
            { label: 'نطاق مخصص موثّق', starter: false, growth: true, pro: true, business: true },
          ],
        },
        {
          heading: 'المبيعات والعمليات',
          rows: [
            { label: 'الدفع عند الاستلام (COD)', starter: true, growth: true, pro: true, business: true },
            { label: 'سجل الطلبات وحالات التنفيذ', starter: true, growth: true, pro: true, business: true },
            { label: 'مناطق وأسعار التوصيل', starter: true, growth: true, pro: true, business: true },
            { label: 'رموز الخصم وقواعد الضرائب', starter: false, growth: true, pro: true, business: true },
            { label: 'تحليلات المبيعات وCOD المنتظر', starter: false, growth: true, pro: true, business: true },
            { label: 'First Delivery Group API v2', starter: false, growth: false, pro: true, business: true },
            { label: 'البوالص وكشوفات الاستلام', starter: false, growth: false, pro: true, business: true },
            { label: 'مطابقة تحويلات COD', starter: false, growth: false, pro: true, business: true },
          ],
        },
        {
          heading: 'الفريق والبنية التحتية',
          rows: [
            { label: 'عمولة أرباح على المبيعات', starter: '0%', growth: '0%', pro: '0%', business: '0%' },
            { label: 'صلاحيات الفريق (Owner/Admin/Staff)', starter: false, growth: true, pro: true, business: true },
            { label: 'عزل متعدد المتاجر RLS', starter: true, growth: true, pro: true, business: true },
            { label: 'تعدد المتاجر والهويات', starter: false, growth: false, pro: false, business: true },
          ],
        },
      ],
    },
    faq: {
      eyebrow: 'أسئلة حول الأسعار',
      title: 'أسئلة شائعة عن الباقات.',
      items: [
        {
          q: 'هل توجد أي عمولة على المبيعات؟',
          a: 'لا. لا تفرض أرباح أي عمولة على المبيعات أو رسوم لكل طلب. تبقى رسوم شركات التوصيل وأي بوابات دفع خارجية ضمن عقودك الخاصة.',
        },
        {
          q: 'كيف يعمل الدفع السنوي؟',
          a: 'الاشتراك السنوي يعادل 10 أشهر بدلاً من 12 شهرًا — أي توفير شهرين كاملين كل سنة (58 د.ت في Starter و118 د.ت في Growth و198 د.ت في Pro و358 د.ت في Business).',
        },
        {
          q: 'هل يتم خصم أي مبلغ عند التسجيل؟',
          a: 'لا يتم تحصيل أي مبلغ عند التسجيل حاليًا. تُحفظ باقتك المختارة بحالة قيد التفعيل حتى تجهّز متجرك.',
        },
        {
          q: 'هل يمكنني تغيير الباقة لاحقًا؟',
          a: 'نعم. يمكنك تعديل اختيارك قبل التفعيل أو الترقية مع نمو متجرك واحتياجات الشحن.',
        },
        {
          q: 'هل يمكنني استخدام نطاقي الخاص؟',
          a: 'نعم. يدعم النظام ربط وتوثيق النطاقات المخصصة لتعمل واجهة متجرك باسم علامتك.',
        },
        {
          q: 'هل تشمل الباقة رسوم التوصيل؟',
          a: 'لا. يحتفظ كل تاجر بحسابه المباشر مع شركة التوصيل (مثل First Delivery Group) ويدفع وفق أسعاره المتفاوض عليها.',
        },
      ],
    },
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
    annualBilling: 'دفع سنوي (وفّر شهرين)',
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
