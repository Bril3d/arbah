import type { Locale, ShowcaseThemeKey } from '@/lib/site-config';

export interface ThemeShowcaseItem {
  key: ShowcaseThemeKey;
  name: string;
  businessType: string;
  demoStoreName: string;
  status: 'live' | 'scheduled';
  statusLabel: string;
  description: string;
  accentHex: string;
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
  };
  nav: {
    themes: string;
    platform: string;
    delivery: string;
    pricing: string;
    faq: string;
    cta: string;
    skipToContent: string;
    menuLabel: string;
  };
  hero: {
    eyebrow: string;
    title: string;
    subtitle: string;
    primaryCta: string;
    secondaryCta: string;
    trustItems: string[];
    deckLabel: string;
    deckHint: string;
    deckAction: string;
  };
  showcase: {
    eyebrow: string;
    title: string;
    subtitle: string;
    desktopLabel: string;
    mobileLabel: string;
    prevLabel: string;
    nextLabel: string;
    exploreTheme: string;
    loadingPreview: string;
    offlineHint: string;
    liveBadge: string;
    scheduledBadge: string;
    items: ThemeShowcaseItem[];
  };
  platform: {
    eyebrow: string;
    title: string;
    subtitle: string;
    cards: Array<{
      title: string;
      description: string;
      tag: string;
      tone: 'light' | 'dark';
    }>;
  };
  howItWorks: {
    eyebrow: string;
    title: string;
    steps: Array<{ num: string; title: string; description: string }>;
  };
  delivery: {
    eyebrow: string;
    title: string;
    subtitle: string;
    principle: string;
    carriers: Array<{
      name: string;
      status: string;
      tone: 'pending' | 'soon';
      description: string;
    }>;
  };
  localization: {
    eyebrow: string;
    title: string;
    subtitle: string;
    note: string;
  };
  pricing: {
    eyebrow: string;
    title: string;
    subtitle: string;
    cardTitle: string;
    cardBody: string;
    points: string[];
    cta: string;
  };
  faq: {
    eyebrow: string;
    title: string;
    items: Array<{ q: string; a: string }>;
  };
  earlyAccess: {
    eyebrow: string;
    title: string;
    subtitle: string;
    primaryCta: string;
    pendingNotice: string;
    emailLabel: string;
    secondaryLink: string;
  };
  footer: {
    tagline: string;
    productHeading: string;
    resourcesHeading: string;
    allThemes: string;
    rights: string;
  };
}

const EN: MarketingCopy = {
  lang: 'en',
  dir: 'ltr',
  nativeName: 'English',
  meta: {
    title: 'Arbah — Multi-Tenant Ecommerce Platform for Tunisian Merchants',
    description:
      'Launch and manage your Tunisian online store with real storefront themes, Arabic RTL, Cash on Delivery, inventory, analytics, and your own carrier accounts.',
    themesTitle: 'Storefront Themes — Arbah',
    themesDescription:
      'Explore Arbah’s live Moto and Pulse themes and scheduled Atelier and Maison previews with Arabic, French, and English support.',
  },
  nav: {
    themes: 'Themes',
    platform: 'Platform',
    delivery: 'Delivery',
    pricing: 'Pricing',
    faq: 'FAQ',
    cta: 'Request early access',
    skipToContent: 'Skip to main content',
    menuLabel: 'Main navigation',
  },
  hero: {
    eyebrow: 'Built for Tunisia · Multi-tenant SaaS',
    title: 'Launch your online store with real craft and full control',
    subtitle:
      'One platform connecting distinctive storefronts, Arabic RTL, Cash on Delivery, inventory, financial tracking, and your own Tunisian carrier accounts.',
    primaryCta: 'Request early access',
    secondaryCta: 'Explore themes',
    trustItems: ['Cash on Delivery ready', 'Arabic, French & English', 'Merchant-owned carriers'],
    deckLabel: 'Interactive storefront preview',
    deckHint: 'Real Arbah theme renderer · Fictional demo data',
    deckAction: 'Open full preview',
  },
  showcase: {
    eyebrow: 'Live Theme Showcase',
    title: 'One platform. Different ways to stand out.',
    subtitle:
      'Switch between Arbah’s storefront themes powered by our actual Astro theme renderer with fictional demo catalogs — no static mockups.',
    desktopLabel: 'Desktop',
    mobileLabel: 'Mobile',
    prevLabel: 'Previous theme',
    nextLabel: 'Next theme',
    exploreTheme: 'Explore this theme',
    loadingPreview: 'Loading live preview…',
    offlineHint: 'Start the storefront server to load the interactive frame, or open the preview route directly.',
    liveBadge: 'Available now',
    scheduledBadge: 'Coming soon',
    items: [
      {
        key: 'moto',
        name: 'Moto',
        businessType: 'Motorcycles, scooters & spare parts',
        demoStoreName: 'MotoZone',
        status: 'live',
        statusLabel: 'Available now',
        description:
          'Industrial workshop storefront with SKU lookup, vehicle fitment context, live stock visibility, and sharp catalog grids.',
        accentHex: '#C83E1D',
      },
      {
        key: 'pulse',
        name: 'Pulse',
        businessType: 'Clothing & streetwear labels',
        demoStoreName: 'PULSE',
        status: 'live',
        statusLabel: 'Available now',
        description:
          'High-contrast drop storefront built for seasonal clothing capsules, oversized lookbooks, and dedicated cart/checkout views.',
        accentHex: '#6D6AE8',
      },
      {
        key: 'atelier',
        name: 'Atelier',
        businessType: 'Fashion boutiques',
        demoStoreName: 'Atelier Sofia',
        status: 'scheduled',
        statusLabel: 'Coming soon',
        description:
          'Scheduled editorial theme for women’s fashion, capsule collections, and boutique brands. Previewing design direction.',
        accentHex: '#8E5A46',
      },
      {
        key: 'maison',
        name: 'Maison',
        businessType: 'Home decor & living',
        demoStoreName: 'Maison Carthage',
        status: 'scheduled',
        statusLabel: 'Coming soon',
        description:
          'Scheduled architectural theme for ceramics, rugs, lighting, and Tunisian craft interiors. Previewing design direction.',
        accentHex: '#4F6255',
      },
    ],
  },
  platform: {
    eyebrow: 'Platform Overview',
    title: 'Everything you need behind a clean storefront.',
    subtitle:
      'Every merchant operates inside an isolated tenant with PostgreSQL Row-Level Security, dedicated admin roles, and server-verified totals.',
    cards: [
      {
        title: 'Storefront & Themes',
        description: 'Section-based customization with draft preview, safe publishing, custom domains, and zero arbitrary code.',
        tag: 'Storefront',
        tone: 'dark',
      },
      {
        title: 'Products, Variants & Media',
        description: 'Simple and variable products, hierarchical categories, secure two-phase uploads, and automatic responsive WebP variants.',
        tag: 'Catalog',
        tone: 'light',
      },
      {
        title: 'Orders & Inventory',
        description: 'Server-calculated shipping, taxes, and discounts with transactional stock protection and explicit order transitions.',
        tag: 'Operations',
        tone: 'light',
      },
      {
        title: 'Analytics & Low-Stock Alerts',
        description: 'Accurate store-wide PostgreSQL aggregations across date ranges with clear separation of collected revenue and pending COD.',
        tag: 'Analytics',
        tone: 'dark',
      },
      {
        title: 'Financial Ledger',
        description: 'Immutable payment transactions tracking collections, partial refunds, reversals, and reconciliation without float drift.',
        tag: 'Accounting',
        tone: 'light',
      },
      {
        title: 'Delivery Management',
        description: 'Encrypted store-owned carrier credentials, shipment attempts, append-only tracking events, pickup batches, and manual COD checks.',
        tag: 'Fulfillment',
        tone: 'dark',
      },
    ],
  },
  howItWorks: {
    eyebrow: 'How It Works',
    title: 'Three clear steps from setup to fulfillment.',
    steps: [
      {
        num: '01',
        title: 'Create your store',
        description: 'Configure your tenant, connect your custom domain with server verification, and invite team members with role-based permissions.',
      },
      {
        num: '02',
        title: 'Customize your theme & add products',
        description: 'Choose an available storefront theme, arrange structured sections, upload product media, and preview drafts before publishing.',
      },
      {
        num: '03',
        title: 'Receive orders & manage fulfillment',
        description: 'Confirm Cash on Delivery orders, dispatch through your connected carrier account, track parcel states, and reconcile COD payouts.',
      },
    ],
  },
  delivery: {
    eyebrow: 'Delivery Management',
    title: 'Your carrier account. Your commercial terms.',
    subtitle:
      'Arbah is software — not a delivery intermediary. Connect your own carrier credentials encrypted with AES-256-GCM.',
    principle: 'Arbah never shares API keys across merchants or collects delivery fees on your behalf.',
    carriers: [
      {
        name: 'First Delivery Group Tunisia',
        status: 'Implemented · Live verification pending',
        tone: 'pending',
        description:
          'API v2 adapter complete with locality caching, single COD shipments (0–999 DT), distributed rate limiting, 21-state tracking polling, cancellations, and pickup batches. Final live test awaits authorized merchant credentials.',
      },
      {
        name: 'Navex Delivery',
        status: 'Coming soon',
        tone: 'soon',
        description:
          'Queued in the provider registry as coming soon until official Navex API documentation and merchant sandbox credentials are provided.',
      },
    ],
  },
  localization: {
    eyebrow: 'Multilingual & RTL',
    title: 'Speak naturally to every Tunisian shopper.',
    subtitle:
      'Full English, French, and Arabic support across the merchant dashboard and storefront themes — including true RTL layout and bidirectional SKU/number isolation.',
    note: 'Localized URLs, hreflang metadata, and per-product / per-category translations built in.',
  },
  pricing: {
    eyebrow: 'Early Access Pricing',
    title: 'Transparent terms before we lock plans.',
    subtitle:
      'Public self-registration and subscription billing are not live yet. Early-access merchants work directly with us while final Tunisian pricing tiers are finalized.',
    cardTitle: 'Early-Access Cohort',
    cardBody:
      'No hidden fees or invented pricing tables. Join the early-access list to test Arbah with your real catalog and help shape launch plans.',
    points: [
      'Direct onboarding for early Tunisian merchants',
      'Full multi-tenant store, catalog, and COD order workflows',
      'Merchant-owned carrier integrations with no delivery markup',
      'Final subscription pricing shared transparently before launch',
    ],
    cta: 'Request early access',
  },
  faq: {
    eyebrow: 'FAQ',
    title: 'Common questions, honest answers.',
    items: [
      {
        q: 'How does Arbah work?',
        a: 'Arbah is a multi-tenant ecommerce platform: each merchant gets an isolated store with its own admin dashboard, verified domain, theme configuration, catalog, orders, and encrypted carrier connections.',
      },
      {
        q: 'Do I need technical knowledge?',
        a: 'No coding is required to run day-to-day operations. You manage products, categories, themes, sections, orders, and shipments from the merchant dashboard.',
      },
      {
        q: 'Which store themes are available today?',
        a: 'Moto (motorcycles, scooters, and spare parts) and Pulse (clothing and streetwear) are implemented and available now. Atelier (fashion boutiques) and Maison (home & living) are scheduled next.',
      },
      {
        q: 'Is Arabic RTL fully supported?',
        a: 'Yes. English, French, and Arabic (with proper RTL layout, localized URLs, and bidirectional isolation for SKUs, tracking codes, and prices) are built into both the storefront and admin dashboard.',
      },
      {
        q: 'How do delivery accounts work?',
        a: 'You connect your own carrier account and keep your own rates and payouts. First Delivery Group Tunisia is implemented and awaiting live merchant credential verification; Navex is coming soon.',
      },
      {
        q: 'Does Arbah support Cash on Delivery (COD)?',
        a: 'Yes. COD orders, server-side totals, carrier shipment amounts, and manual carrier COD collection/remittance reconciliation are built in.',
      },
      {
        q: 'Are online card or wallet payments live yet?',
        a: 'Not yet. The internal payment ledger and provider-independent payment architecture are implemented, while live Tunisian gateways (such as Flouci or Konnect) are planned for a future milestone.',
      },
      {
        q: 'How are subscriptions priced?',
        a: 'Final pricing tiers are not locked yet. We are onboarding early-access merchants first and will publish clear pricing before opening public self-registration.',
      },
    ],
  },
  earlyAccess: {
    eyebrow: 'Early Access',
    title: 'Ready to launch your next Tunisian storefront?',
    subtitle:
      'Public self-registration is opening soon. Request early access to preview Arbah with your brand and catalog.',
    primaryCta: 'Request early access',
    pendingNotice:
      'Early-access intake endpoint is not configured in this environment yet. Set PUBLIC_EARLY_ACCESS_URL or PUBLIC_EARLY_ACCESS_EMAIL in apps/marketing/.env to activate submissions.',
    emailLabel: 'Contact via email',
    secondaryLink: 'Explore live themes',
  },
  footer: {
    tagline: 'Multi-tenant ecommerce infrastructure built for Tunisian merchants.',
    productHeading: 'Platform',
    resourcesHeading: 'Explore',
    allThemes: 'All themes',
    rights: '© 2026 Arbah. Early-access preview.',
  },
};

const FR: MarketingCopy = {
  lang: 'fr',
  dir: 'ltr',
  nativeName: 'Français',
  meta: {
    title: 'Arbah — Plateforme e-commerce multi-boutiques pour marchands tunisiens',
    description:
      'Lancez et pilotez votre boutique en ligne tunisienne avec de vrais thèmes, arabe RTL, paiement à la livraison, stock, analytique et vos propres comptes transporteurs.',
    themesTitle: 'Thèmes boutique — Arbah',
    themesDescription:
      'Découvrez les thèmes Moto et Pulse disponibles ainsi que les aperçus planifiés Atelier et Maison avec support arabe, français et anglais.',
  },
  nav: {
    themes: 'Thèmes',
    platform: 'Plateforme',
    delivery: 'Livraison',
    pricing: 'Tarifs',
    faq: 'FAQ',
    cta: 'Demander un accès anticipé',
    skipToContent: 'Aller au contenu principal',
    menuLabel: 'Navigation principale',
  },
  hero: {
    eyebrow: 'Conçu pour la Tunisie · SaaS multi-tenant',
    title: 'Lancez votre boutique en ligne avec une vraie identité et un contrôle total',
    subtitle:
      'Une seule plateforme réunissant des boutiques distinctives, arabe RTL, paiement à la livraison, gestion de stock, suivi financier et vos propres comptes transporteurs tunisiens.',
    primaryCta: 'Demander un accès anticipé',
    secondaryCta: 'Explorer les thèmes',
    trustItems: ['Paiement à la livraison', 'Arabe, Français & Anglais', 'Transporteurs propriétaires'],
    deckLabel: 'Aperçu interactif de boutique',
    deckHint: 'Vrai moteur de thèmes Arbah · Données fictives',
    deckAction: 'Ouvrir l’aperçu complet',
  },
  showcase: {
    eyebrow: 'Galerie de thèmes en direct',
    title: 'Une plateforme. Plusieurs façons de se démarquer.',
    subtitle:
      'Passez d’un thème Arbah à l’autre via notre vrai moteur Astro et des catalogues de démonstration fictifs — pas de simples images figées.',
    desktopLabel: 'Ordinateur',
    mobileLabel: 'Mobile',
    prevLabel: 'Thème précédent',
    nextLabel: 'Thème suivant',
    exploreTheme: 'Explorer ce thème',
    loadingPreview: 'Chargement de l’aperçu…',
    offlineHint: 'Démarrez le serveur storefront pour charger le cadre interactif, ou ouvrez la route de démonstration.',
    liveBadge: 'Disponible',
    scheduledBadge: 'Bientôt',
    items: [
      {
        key: 'moto',
        name: 'Moto',
        businessType: 'Motos, scooters & pièces détachées',
        demoStoreName: 'MotoZone',
        status: 'live',
        statusLabel: 'Disponible',
        description:
          'Boutique atelier industrielle avec recherche SKU, compatibilité véhicule, stock en direct et grilles nettes.',
        accentHex: '#C83E1D',
      },
      {
        key: 'pulse',
        name: 'Pulse',
        businessType: 'Vêtements & labels streetwear',
        demoStoreName: 'PULSE',
        status: 'live',
        statusLabel: 'Disponible',
        description:
          'Boutique à fort contraste pensée pour les drops, lookbooks et parcours panier/commande dédiés.',
        accentHex: '#6D6AE8',
      },
      {
        key: 'atelier',
        name: 'Atelier',
        businessType: 'Boutiques de mode',
        demoStoreName: 'Atelier Sofia',
        status: 'scheduled',
        statusLabel: 'Bientôt',
        description:
          'Thème éditorial planifié pour les maisons de mode et collections capsule. Aperçu de la direction artistique.',
        accentHex: '#8E5A46',
      },
      {
        key: 'maison',
        name: 'Maison',
        businessType: 'Décoration & maison',
        demoStoreName: 'Maison Carthage',
        status: 'scheduled',
        statusLabel: 'Bientôt',
        description:
          'Thème architectural planifié pour la céramique, les tapis, luminaires et objets artisanaux. Aperçu visuel.',
        accentHex: '#4F6255',
      },
    ],
  },
  platform: {
    eyebrow: 'Vue d’ensemble',
    title: 'Tout ce qu’il faut derrière une vitrine soignée.',
    subtitle:
      'Chaque marchand évolue dans un espace isolé protégé par PostgreSQL RLS, des rôles d’administration dédiés et des calculs vérifiés côté serveur.',
    cards: [
      {
        title: 'Vitrine & Thèmes',
        description: 'Personnalisation par sections avec aperçu brouillon, publication sécurisée et domaines personnalisés.',
        tag: 'Boutique',
        tone: 'dark',
      },
      {
        title: 'Produits, Variantes & Médias',
        description: 'Produits simples et variables, catégories hiérarchiques, téléversements sécurisés et variantes WebP automatiques.',
        tag: 'Catalogue',
        tone: 'light',
      },
      {
        title: 'Commandes & Stock',
        description: 'Livraison, taxes et remises calculées côté serveur avec protection transactionnelle du stock.',
        tag: 'Opérations',
        tone: 'light',
      },
      {
        title: 'Analytique & Alertes stock',
        description: 'Agrégations PostgreSQL fiables séparant clairement revenus encaissés et COD en attente.',
        tag: 'Analytique',
        tone: 'dark',
      },
      {
        title: 'Journal financier',
        description: 'Transactions immuables pour encaissements, remboursements partiels, annulations et rapprochement.',
        tag: 'Finance',
        tone: 'light',
      },
      {
        title: 'Gestion des livraisons',
        description: 'Identifiants transporteurs chiffrés par boutique, suivi immuable, bons d’enlèvement et rapprochement COD manuel.',
        tag: 'Logistique',
        tone: 'dark',
      },
    ],
  },
  howItWorks: {
    eyebrow: 'Fonctionnement',
    title: 'Trois étapes claires de la création à l’expédition.',
    steps: [
      {
        num: '01',
        title: 'Créez votre boutique',
        description: 'Configurez votre espace marchand, vérifiez votre domaine personnalisé et gérez les permissions de votre équipe.',
      },
      {
        num: '02',
        title: 'Personnalisez votre thème et vos produits',
        description: 'Choisissez un thème disponible, agencez les sections, ajoutez vos photos et prévisualisez avant publication.',
      },
      {
        num: '03',
        title: 'Recevez et expédiez vos commandes',
        description: 'Confirmez les commandes COD, créez les colis sur votre compte transporteur et suivez les états jusqu’au rapprochement.',
      },
    ],
  },
  delivery: {
    eyebrow: 'Livraison',
    title: 'Votre compte transporteur. Vos tarifs négociés.',
    subtitle:
      'Arbah est un logiciel — pas un intermédiaire logistique. Connectez vos propres identifiants chiffrés en AES-256-GCM.',
    principle: 'Arbah ne partage jamais les clés API entre marchands et n’encaisse jamais les frais de livraison à votre place.',
    carriers: [
      {
        name: 'First Delivery Group Tunisia',
        status: 'Implémenté · Vérification en direct en attente',
        tone: 'pending',
        description:
          'Connecteur API v2 complet : localités en cache, envoi COD unitaire (0–999 DT), limitation de débit distribuée, suivi 21 états, annulations et bons d’enlèvement.',
      },
      {
        name: 'Navex Delivery',
        status: 'Bientôt disponible',
        tone: 'soon',
        description:
          'En attente de la documentation API officielle Navex et d’identifiants de test marchands.',
      },
    ],
  },
  localization: {
    eyebrow: 'Multilingue & RTL',
    title: 'Parlez naturellement à chaque client en Tunisie.',
    subtitle:
      'Support complet en anglais, français et arabe dans le tableau de bord et la boutique — avec vraie mise en page RTL et isolation bidirectionnelle des SKU et prix.',
    note: 'URL localisées, balises hreflang et traductions produits / catégories intégrées.',
  },
  pricing: {
    eyebrow: 'Accès anticipé',
    title: 'Une tarification transparente avant le lancement public.',
    subtitle:
      'L’inscription publique et la facturation ne sont pas encore ouvertes. Nous accompagnons les premiers marchands avant de figer les offres finales.',
    cardTitle: 'Programme Accès Anticipé',
    cardBody:
      'Aucun tarif inventé ni frais caché. Rejoignez les premiers testeurs pour évaluer Arbah avec votre vrai catalogue.',
    points: [
      'Accompagnement direct des premiers marchands tunisiens',
      'Boutique isolée, catalogue, stock et commandes COD inclus',
      'Transporteurs propriétaires sans marge sur la livraison',
      'Grille tarifaire définitive partagée avant ouverture publique',
    ],
    cta: 'Demander un accès anticipé',
  },
  faq: {
    eyebrow: 'FAQ',
    title: 'Questions fréquentes, réponses honnêtes.',
    items: [
      {
        q: 'Comment fonctionne Arbah ?',
        a: 'Chaque marchand dispose d’une boutique isolée avec son propre tableau de bord, domaine vérifié, thème, catalogue, commandes et comptes transporteurs chiffrés.',
      },
      {
        q: 'Faut-il des compétences techniques ?',
        a: 'Non. Vous gérez vos produits, catégories, thèmes, sections, commandes et expéditions directement depuis l’interface marchand.',
      },
      {
        q: 'Quels thèmes sont disponibles aujourd’hui ?',
        a: 'Moto (motos, scooters et pièces) et Pulse (vêtements et streetwear) sont opérationnels. Atelier et Maison sont prévus prochainement.',
      },
      {
        q: 'L’arabe RTL est-il pris en charge ?',
        a: 'Oui, entièrement dans la boutique et le tableau de bord, avec URL localisées et isolation LTR pour les SKU, numéros de suivi et montants.',
      },
      {
        q: 'Comment fonctionnent les comptes de livraison ?',
        a: 'Vous connectez votre propre compte transporteur. First Delivery Group Tunisia est implémenté (vérification en direct en attente) ; Navex arrive bientôt.',
      },
      {
        q: 'Le paiement à la livraison (COD) est-il géré ?',
        a: 'Oui, de bout en bout avec calcul serveur des totaux et suivi manuel du rapprochement COD transporteur.',
      },
      {
        q: 'Les paiements en ligne sont-ils actifs ?',
        a: 'Pas encore. Le journal financier et l’architecture multi-fournisseurs sont prêts ; les passerelles tunisiennes (Flouci, Konnect) seront intégrées ultérieurement.',
      },
      {
        q: 'Quels sont les tarifs d’abonnement ?',
        a: 'Les tarifs finaux ne sont pas encore arrêtés. Les marchands en accès anticipé seront informés avant l’ouverture publique.',
      },
    ],
  },
  earlyAccess: {
    eyebrow: 'Accès anticipé',
    title: 'Prêt à lancer votre boutique tunisienne ?',
    subtitle:
      'L’inscription en libre-service ouvre bientôt. Demandez un accès anticipé pour tester Arbah avec votre marque.',
    primaryCta: 'Demander un accès anticipé',
    pendingNotice:
      'Le point de contact d’accès anticipé n’est pas encore configuré dans cet environnement. Définissez PUBLIC_EARLY_ACCESS_URL ou PUBLIC_EARLY_ACCESS_EMAIL dans apps/marketing/.env.',
    emailLabel: 'Contacter par email',
    secondaryLink: 'Voir les thèmes en direct',
  },
  footer: {
    tagline: 'Infrastructure e-commerce multi-boutiques conçue pour les marchands tunisiens.',
    productHeading: 'Plateforme',
    resourcesHeading: 'Explorer',
    allThemes: 'Tous les thèmes',
    rights: '© 2026 Arbah. Aperçu d’accès anticipé.',
  },
};

const AR: MarketingCopy = {
  lang: 'ar',
  dir: 'rtl',
  nativeName: 'العربية',
  meta: {
    title: 'أرباح — منصة التجارة الإلكترونية متعددة المتاجر للتجار التونسيين',
    description:
      'أطلق وأدر متجرك الإلكتروني في تونس بقوالب متاجر حقيقية، دعم كامل للعربية RTL، الدفع عند الاستلام، المخزون، التحليلات وربط شركات التوصيل الخاصة بك.',
    themesTitle: 'قوالب المتاجر — أرباح',
    themesDescription:
      'استعرض قوالب أرباح الجاهزة Moto وPulse ومعاينات Atelier وMaison المجدولة مع دعم العربية والفرنسية والإنجليزية.',
  },
  nav: {
    themes: 'القوالب',
    platform: 'المنصة',
    delivery: 'التوصيل',
    pricing: 'الأسعار',
    faq: 'الأسئلة الشائعة',
    cta: 'اطلب وصولًا مبكرًا',
    skipToContent: 'تخطَّ إلى المحتوى الرئيسي',
    menuLabel: 'التنقل الرئيسي',
  },
  hero: {
    eyebrow: 'مبنية لتونس · منصة SaaS متعددة المتاجر',
    title: 'أطلق متجرك الإلكتروني بهوية حقيقية وتحكم كامل',
    subtitle:
      'منصة واحدة تجمع متاجر متميزة، دعم العربية RTL، الدفع عند الاستلام، إدارة المخزون، التتبع المالي وربط حساباتك الخاصة لدى شركات التوصيل التونسية.',
    primaryCta: 'اطلب وصولًا مبكرًا',
    secondaryCta: 'استعرض القوالب',
    trustItems: ['جاهزة للدفع عند الاستلام', 'عربية وفرنسية وإنجليزية', 'حسابات توصيل مستقلة لكل تاجر'],
    deckLabel: 'معاينة تفاعلية للمتجر',
    deckHint: 'محرك قوالب أرباح الحقيقي · بيانات تجريبية',
    deckAction: 'فتح المعاينة الكاملة',
  },
  showcase: {
    eyebrow: 'معرض القوالب المباشر',
    title: 'منصة واحدة. طرق مختلفة للتميز.',
    subtitle:
      'تنقّل بين قوالب أرباح عبر محرك Astro الفعلي وكتالوجات تجريبية وهمية — وليست مجرد صور ثابتة.',
    desktopLabel: 'حاسوب',
    mobileLabel: 'هاتف',
    prevLabel: 'القالب السابق',
    nextLabel: 'القالب التالي',
    exploreTheme: 'استكشف هذا القالب',
    loadingPreview: 'جارٍ تحميل المعاينة المباشرة…',
    offlineHint: 'شغّل خادم المتجر لتحميل المعاينة التفاعلية، أو افتح رابط المعاينة مباشرة.',
    liveBadge: 'متاح الآن',
    scheduledBadge: 'قريبًا',
    items: [
      {
        key: 'moto',
        name: 'Moto',
        businessType: 'الدراجات النارية والسكوتر وقطع الغيار',
        demoStoreName: 'موتو زون',
        status: 'live',
        statusLabel: 'متاح الآن',
        description:
          'واجهة صناعية مخصصة لقطع الغيار مع بحث بالرمز SKU، عرض التوافق، حالة المخزون المباشرة وتنظيم دقيق للكتالوج.',
        accentHex: '#C83E1D',
      },
      {
        key: 'pulse',
        name: 'Pulse',
        businessType: 'الملابس وعلامات الستريت وير',
        demoStoreName: 'PULSE',
        status: 'live',
        statusLabel: 'متاح الآن',
        description:
          'قالب عالي التباين للإصدارات الموسمية والملابس العصرية مع تجربة سلة ودفع مصممة خصيصًا له.',
        accentHex: '#6D6AE8',
      },
      {
        key: 'atelier',
        name: 'Atelier',
        businessType: 'بوتيكات الأزياء',
        demoStoreName: 'Atelier Sofia',
        status: 'scheduled',
        statusLabel: 'قريبًا',
        description:
          'قالب تحريري مجدول لدور الأزياء والمجموعات الخاصة. معاينة مبدئية لاتجاه التصميم.',
        accentHex: '#8E5A46',
      },
      {
        key: 'maison',
        name: 'Maison',
        businessType: 'الديكور والمنزل',
        demoStoreName: 'Maison Carthage',
        status: 'scheduled',
        statusLabel: 'قريبًا',
        description:
          'قالب معماري مجدول للخزف والسجاد والإضاءة والحرف التونسية. معاينة مبدئية لاتجاه التصميم.',
        accentHex: '#4F6255',
      },
    ],
  },
  platform: {
    eyebrow: 'نظرة على المنصة',
    title: 'كل ما تحتاجه خلف واجهة متجر أنيقة.',
    subtitle:
      'يعمل كل تاجر داخل بيئة معزولة تمامًا بحماية PostgreSQL RLS، وصلاحيات فريق مخصصة، وحسابات موثّقة على الخادم.',
    cards: [
      {
        title: 'الواجهة والقوالب',
        description: 'تخصيص الأقسام مع معاينة مسودة، نشر آمن، ونطاقات مخصصة بدون شيفرات عشوائية.',
        tag: 'المتجر',
        tone: 'dark',
      },
      {
        title: 'المنتجات والمتغيرات والصور',
        description: 'منتجات بسيطة ومتعددة الخيارات، تصنيفات هرمية، رفع آمن وتوليد تلقائي لصور WebP متجاوبة.',
        tag: 'الكتالوج',
        tone: 'light',
      },
      {
        title: 'الطلبات والمخزون',
        description: 'حساب الشحن والضرائب والخصومات على الخادم مع حماية معاملات المخزون وحالات الطلب الواضحة.',
        tag: 'العمليات',
        tone: 'light',
      },
      {
        title: 'التحليلات وتنبيهات النفاد',
        description: 'إحصائيات دقيقة مباشرة من PostgreSQL تفصل بين المبالغ المحصّلة والدفع عند الاستلام المنتظر.',
        tag: 'التحليلات',
        tone: 'dark',
      },
      {
        title: 'السجل المالي',
        description: 'سجل معاملات غير قابل للتعديل للتحصيل والاسترداد الجزئي والمطابقة المالية بدقة عشرية كاملة.',
        tag: 'المالية',
        tone: 'light',
      },
      {
        title: 'إدارة التوصيل',
        description: 'بيانات اعتماد مشفّرة لكل متجر، تتبع حالة الشحنات، دفعات الاستلام والمطابقة اليدوية لمبالغ COD.',
        tag: 'الشحن',
        tone: 'dark',
      },
    ],
  },
  howItWorks: {
    eyebrow: 'كيف تعمل',
    title: 'ثلاث خطوات واضحة من الإعداد حتى التسليم.',
    steps: [
      {
        num: '01',
        title: 'أنشئ متجرك',
        description: 'أعدّ حساب متجرك، اربط نطاقك المخصص وتحقق منه، وأضف فريقك بصلاحيات محددة.',
      },
      {
        num: '02',
        title: 'خصّص القالب وأضف المنتجات',
        description: 'اختر قالبًا متاحًا، رتّب الأقسام، ارفع صور المنتجات وعاين المسودة قبل النشر.',
      },
      {
        num: '03',
        title: 'استقبل الطلبات وأدر الشحن',
        description: 'أكّد طلبات الدفع عند الاستلام، أنشئ الشحنات عبر حسابك لدى شركة التوصيل وتابعها حتى المطابقة.',
      },
    ],
  },
  delivery: {
    eyebrow: 'إدارة التوصيل',
    title: 'حسابك لدى شركة التوصيل. شروطك التجارية.',
    subtitle:
      'أرباح منصة برمجية وليست وسيط شحن. اربط حسابك الخاص بمفاتيح مشفّرة عبر AES-256-GCM.',
    principle: 'لا تشارك أرباح مفاتيح API بين التجار ولا تحصّل رسوم التوصيل نيابةً عنهم.',
    carriers: [
      {
        name: 'First Delivery Group Tunisia',
        status: 'مُنفّذ · بانتظار التحقق بمفاتيح حقيقية',
        tone: 'pending',
        description:
          'تكامل API v2 كامل مع تخزين مؤقت للمناطق، شحن COD مفرد (0–999 د.ت)، تحديد معدل الطلبات الموزّع، تتبع 21 حالة، الإلغاء ودفعات الاستلام.',
      },
      {
        name: 'Navex Delivery',
        status: 'قريبًا',
        tone: 'soon',
        description:
          'مُسجّل ضمن قائمة الشركات القادمة إلى حين توفر التوثيق الرسمي ومفاتيح الاختبار.',
      },
    ],
  },
  localization: {
    eyebrow: 'تعدد اللغات و RTL',
    title: 'تحدث بطبيعية مع كل متسوق في تونس.',
    subtitle:
      'دعم متكامل للعربية والفرنسية والإنجليزية في لوحة التحكم وقوالب المتاجر — مع اتجاه RTL حقيقي وعزل صحيح لأرقام SKU والتتبع والأسعار.',
    note: 'روابط محلية ووسوم hreflang وترجمات مخصصة لكل منتج وتصنيف.',
  },
  pricing: {
    eyebrow: 'تسعير الوصول المبكر',
    title: 'شفافية كاملة قبل تثبيت الباقات.',
    subtitle:
      'التسجيل العام والفوترة لم تُطلق بعد. نعمل مع أوائل التجار حاليًا قبل الإعلان عن الأسعار النهائية.',
    cardTitle: 'مجموعة الوصول المبكر',
    cardBody:
      'بدون أسعار افتراضية أو رسوم مخفية. انضم لتجربة أرباح مع منتجاتك الحقيقية ومشاركتنا ملاحظاتك.',
    points: [
      'مرافقة مباشرة للتجار الأوائل في تونس',
      'متجر معزول وكتالوج ومخزون وطلبات COD كاملة',
      'ربط شركات التوصيل الخاصة بك دون عمولة شحن',
      'إعلان واضح لأسعار الاشتراك قبل الإطلاق العام',
    ],
    cta: 'اطلب وصولًا مبكرًا',
  },
  faq: {
    eyebrow: 'الأسئلة الشائعة',
    title: 'أسئلة متكررة، إجابات صادقة.',
    items: [
      {
        q: 'كيف تعمل منصة أرباح؟',
        a: 'يحصل كل تاجر على متجر معزول بالكامل مع لوحة تحكم خاصة، نطاق موثّق، قالب، كتالوج، طلبات وحسابات توصيل مشفّرة.',
      },
      {
        q: 'هل أحتاج إلى خبرة تقنية؟',
        a: 'لا. إدارة المنتجات والتصنيفات والقوالب والطلبات والشحنات تتم كلها من لوحة التحكم.',
      },
      {
        q: 'ما هي القوالب المتاحة اليوم؟',
        a: 'قالب Moto (الدراجات والسكوتر وقطع الغيار) وقالب Pulse (الملابس والستريت وير) متاحان الآن. قالب Atelier وقالب Maison قيد الجدولة.',
      },
      {
        q: 'هل العربية RTL مدعومة بالكامل؟',
        a: 'نعم، في المتجر ولوحة التحكم مع روابط محلية وعزل صحيح لرموز SKU وأرقام التتبع والمبالغ.',
      },
      {
        q: 'كيف يعمل ربط شركات التوصيل؟',
        a: 'تربط حسابك الخاص مباشرة مع الشركة. تكامل First Delivery Group Tunisia مكتمل وبانتظار التحقق بمفاتيح تاجر حقيقية، وNavex قريبًا.',
      },
      {
        q: 'هل الدفع عند الاستلام (COD) مدعوم؟',
        a: 'نعم، مع حساب المجاميع على الخادم والمطابقة اليدوية لتحصيل وتحويلات شركة التوصيل.',
      },
      {
        q: 'هل الدفع الإلكتروني بالبطاقة مفعّل الآن؟',
        a: 'ليس بعد. السجل المالي والبنية القابلة للربط جاهزان، بينما ستُضاف بوابات الدفع التونسية مثل Flouci وKonnect في مرحلة قادمة.',
      },
      {
        q: 'كيف يتم تسعير الاشتراكات؟',
        a: 'لم تُعتمد الباقات النهائية بعد. سيتم الإعلان عن الأسعار بوضوح بعد مرحلة الوصول المبكر وقبل فتح التسجيل العام.',
      },
    ],
  },
  earlyAccess: {
    eyebrow: 'الوصول المبكر',
    title: 'جاهز لإطلاق متجرك التونسي القادم؟',
    subtitle:
      'التسجيل الذاتي العام سيُفتح قريبًا. اطلب وصولًا مبكرًا لتجربة أرباح مع علامتك التجارية.',
    primaryCta: 'اطلب وصولًا مبكرًا',
    pendingNotice:
      'رابط استقبال طلبات الوصول المبكر غير مُعد في هذه البيئة بعد. أضف PUBLIC_EARLY_ACCESS_URL أو PUBLIC_EARLY_ACCESS_EMAIL في apps/marketing/.env لتفعيله.',
    emailLabel: 'تواصل عبر البريد الإلكتروني',
    secondaryLink: 'استعرض القوالب المباشرة',
  },
  footer: {
    tagline: 'بنية تجارة إلكترونية متعددة المتاجر مصممة للتجار التونسيين.',
    productHeading: 'المنصة',
    resourcesHeading: 'استكشف',
    allThemes: 'كل القوالب',
    rights: '© 2026 أرباح. معاينة الوصول المبكر.',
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
