package themes

import (
	"encoding/json"
	"strings"
)

// PresetKey identifies a category-aware starter preset applied only when a new
// store is provisioned. Existing merchants and published configs are never modified.
type PresetKey string

const (
	PresetFashion     PresetKey = "fashion"
	PresetBeauty      PresetKey = "beauty"
	PresetHomeLiving  PresetKey = "home_living"
	PresetAutomotive  PresetKey = "automotive"
	PresetElectronics PresetKey = "electronics"
	PresetGeneral     PresetKey = "general"
)

// ThemeRecommendation describes the initial theme implementation and starter
// configuration selected for a merchant's business category during provisioning.
type ThemeRecommendation struct {
	ThemeKey     ThemeKey
	ThemeVersion string
	PresetKey    PresetKey
	Config       ThemeConfigDocument
}

type starterPresetSpec struct {
	PresetKey       PresetKey
	ThemeKey        ThemeKey
	PalettePreset   string
	FontPreset      string
	RadiusPreset    string
	BgCanvas        string
	BgSurface       string
	BgMuted         string
	HeaderBg        string
	TextInk         string
	TextMuted       string
	BorderHairline  string
	AccentPrimary   string
	AccentSecondary string
	HeroImageURL    string
	HeroImageAltEN  string
	HeroImageAltFR  string
	HeroImageAltAR  string
	EN              starterCopy
	FR              starterCopy
	AR              starterCopy
}

type starterCopy struct {
	Tagline           string
	SearchPlaceholder string
	SupportNote       string
	SEOTitleSuffix    string
	SEODescription    string
	HeroHeading       string
	HeroSubheading    string
	PrimaryCTA        string
	SecondaryCTA      string
	Highlights        []string
	CatHeading        string
	CatSubheading     string
	ProdHeading       string
	ProdSubheading    string
	StoryHeading      string
	StoryBody         string
	StoryCallouts     [][2]string
	StripHeading      string
	StripItems        [][3]string // title, description, icon
}

// ResolvePresetForBusinessType maps any registration business_type to its
// canonical starter PresetKey via the centralized RecommendationRegistry.
func ResolvePresetForBusinessType(businessType string) PresetKey {
	rule := DefaultRecommendationRegistry().LookupRule(businessType)
	return rule.FallbackPreset
}

// RecommendForBusinessType returns the initial selectable theme and starter
// ThemeConfigDocument for a newly provisioned store via DefaultRecommendationRegistry.
// Only implemented selectable themes are ever returned.
func RecommendForBusinessType(businessType, storeName string) ThemeRecommendation {
	rec, err := DefaultRecommendationRegistry().Resolve(DefaultRegistry(), businessType, storeName)
	if err == nil {
		return rec
	}
	// Ultimate defensive fallback (never returns a planned theme).
	return ThemeRecommendation{
		ThemeKey:     ThemeKeyPulse,
		ThemeVersion: "1.0.0",
		PresetKey:    PresetGeneral,
		Config:       buildStarterConfig(truncateRunes(strings.TrimSpace(storeName), maxBrandNameLen), starterSpecFor(PresetGeneral)),
	}
}

// MarshalConfigJSON validates and serializes doc using the default theme registry.
func MarshalConfigJSON(themeKey ThemeKey, doc ThemeConfigDocument) ([]byte, error) {
	_, raw, err := ValidateThemeConfig(DefaultRegistry(), themeKey, doc)
	if err != nil {
		return nil, err
	}
	return raw, nil
}

// MustMarshalConfigJSON serializes a preset config, falling back safely to standard marshaling.
func MarshalRecommendedJSON(rec ThemeRecommendation) ([]byte, error) {
	raw, err := MarshalConfigJSON(rec.ThemeKey, rec.Config)
	if err == nil {
		return raw, nil
	}
	return json.Marshal(rec.Config)
}

func starterSpecFor(preset PresetKey) starterPresetSpec {
	switch preset {
	case PresetFashion:
		return starterPresetSpec{
			PresetKey:       PresetFashion,
			ThemeKey:        ThemeKeyPulse,
			PalettePreset:   "fashion_editorial",
			FontPreset:      "moto_industrial",
			RadiusPreset:    "sharp",
			BgCanvas:        "#FAF9F7",
			BgSurface:       "#FFFFFF",
			BgMuted:         "#F1EFEA",
			HeaderBg:        "#141413",
			TextInk:         "#141413",
			TextMuted:       "#57534E",
			BorderHairline:  "#E4E0D8",
			AccentPrimary:   "#C8A27A",
			AccentSecondary: "#1F2937",
			HeroImageURL:    "/images/starter/fashion-hero.webp",
			HeroImageAltEN:  "Editorial apparel showcase",
			HeroImageAltFR:  "Présentation éditoriale prêt-à-porter",
			HeroImageAltAR:  "عرض أزياء تحريري أنيق",
			EN: starterCopy{
				Tagline:           "Everyday silhouettes and curated wardrobe essentials.",
				SearchPlaceholder: "Search dresses, shirts, coats, accessories",
				SupportNote:       "Order updates and delivery details are shown at checkout.",
				SEOTitleSuffix:    " — Fashion & Wardrobe Essentials",
				SEODescription:    "Explore contemporary apparel, seasonal pieces, and everyday wardrobe essentials.",
				HeroHeading:       "Find what fits your style",
				HeroSubheading:    "Explore considered silhouettes, everyday layers, and curated pieces designed to move with you.",
				PrimaryCTA:        "Explore collection",
				SecondaryCTA:      "Track order",
				Highlights:        []string{"Everyday fits", "Seasonal pieces", "Curated essentials"},
				CatHeading:        "Shop by collection",
				CatSubheading:     "Browse active categories across your wardrobe.",
				ProdHeading:       "Latest arrivals",
				ProdSubheading:    "Recently added pieces ready to order.",
				StoryHeading:      "Designed for daily wear",
				StoryBody:         "We focus on versatile garments, balanced cuts, and clean details that transition naturally from morning to evening.",
				StoryCallouts:     [][2]string{{"Style", "Timeless everyday"}, {"Catalog", "Curated edits"}},
				StripHeading:      "Shopping with us",
				StripItems: [][3]string{
					{"Clear sizing details", "Product pages present specifications and available options.", "check"},
					{"Transparent totals", "Prices and delivery costs are calculated at checkout.", "shield"},
					{"Order tracking", "Follow every order directly with your reference number.", "truck"},
				},
			},
			FR: starterCopy{
				Tagline:           "Silhouettes du quotidien et essentiels de garde-robe.",
				SearchPlaceholder: "Rechercher robes, chemises, manteaux, accessoires",
				SupportNote:       "Les détails de livraison et de suivi s’affichent lors de la commande.",
				HeroHeading:       "Découvrez notre collection",
				HeroSubheading:    "Des coupes actuelles, des matières soignées et des essentiels pensés pour votre quotidien.",
				PrimaryCTA:        "Voir la collection",
				SecondaryCTA:      "Suivre ma commande",
				Highlights:        []string{"Coupes du quotidien", "Pièces de saison", "Essentiels choisis"},
				CatHeading:        "Parcourir par catégorie",
				CatSubheading:     "Explorez nos sélections actives.",
				ProdHeading:       "Nouveautés",
				ProdSubheading:    "Les dernières pièces ajoutées au catalogue.",
				StoryHeading:      "Pensé pour tous les jours",
				StoryBody:         "Des pièces faciles à associer, conçues pour allier confort, allure et durabilité au fil des saisons.",
				StoryCallouts:     [][2]string{{"Style", "Intemporel"}, {"Catalogue", "Sélection choisie"}},
				StripHeading:      "Votre expérience d’achat",
				StripItems: [][3]string{
					{"Tailles détaillées", "Chaque fiche indique les options disponibles.", "check"},
					{"Totaux transparents", "Prix et frais de livraison calculés à la commande.", "shield"},
					{"Suivi de commande", "Suivez chaque commande avec votre référence.", "truck"},
				},
			},
			AR: starterCopy{
				Tagline:           "أزياء يومية وتصاميم مختارة بعناية لإطلالتك.",
				SearchPlaceholder: "ابحث عن الفساتين، القمصان، المعاطف، الإكسسوارات",
				SupportNote:       "تفاصيل التوصيل وتتبّع الطلب تظهر بوضوح عند إتمام الشراء.",
				HeroHeading:       "اكتشف مجموعتنا",
				HeroSubheading:    "تصاميم عصرية وقطع يومية مختارة لتناسب ذوقك في كل الأوقات.",
				PrimaryCTA:        "تصفّح المجموعة",
				SecondaryCTA:      "تتبّع الطلب",
				Highlights:        []string{"قصّات يومية", "قطع موسمية", "أساسيات مختارة"},
				CatHeading:        "تسوّق حسب التصنيف",
				CatSubheading:     "استكشف الأقسام المتاحة في المتجر.",
				ProdHeading:       "أحدث الإضافات",
				ProdSubheading:    "القطع المضافة حديثًا والمتوفرة للطلب.",
				StoryHeading:      "مصمّمة لإطلالتك اليومية",
				StoryBody:         "نركّز على قطع عملية وأنيقة سهلة التنسيق لترافقك براحة وأناقة كل يوم.",
				StoryCallouts:     [][2]string{{"الأسلوب", "يومي أنيق"}, {"المجموعة", "اختيارات منتقاة"}},
				StripHeading:      "مزايا التسوق معنا",
				StripItems: [][3]string{
					{"تفاصيل واضحة", "تظهر المقاسات والخيارات المتاحة في كل صفحة منتج.", "check"},
					{"أسعار شفافة", "تُحسب الأسعار وتكلفة التوصيل بوضوح عند الدفع.", "shield"},
					{"تتبّع الطلب", "تابع حالة طلبك مباشرة باستخدام رمز الطلب.", "truck"},
				},
			},
		}

	case PresetBeauty:
		return starterPresetSpec{
			PresetKey:       PresetBeauty,
			ThemeKey:        ThemeKeyPulse,
			PalettePreset:   "beauty_soft",
			FontPreset:      "moto_industrial",
			RadiusPreset:    "soft",
			BgCanvas:        "#FBF8F6",
			BgSurface:       "#FFFFFF",
			BgMuted:         "#F3ECE7",
			HeaderBg:        "#231B18",
			TextInk:         "#231B18",
			TextMuted:       "#6B5D57",
			BorderHairline:  "#E8DFD9",
			AccentPrimary:   "#C8958F",
			AccentSecondary: "#4A5D52",
			HeroImageURL:    "/images/starter/beauty-hero.webp",
			HeroImageAltEN:  "Minimalist skincare and beauty care editorial",
			HeroImageAltFR:  "Présentation éditoriale beauté et soins",
			HeroImageAltAR:  "عرض تحريري لمنتجات العناية والجمال",
			EN: starterCopy{
				Tagline:           "Gentle daily rituals and curated beauty care.",
				SearchPlaceholder: "Search skincare, haircare, fragrance, wellness",
				SupportNote:       "Product details and checkout totals are clearly displayed before confirming.",
				SEOTitleSuffix:    " — Beauty & Daily Care",
				SEODescription:    "Explore skincare, fragrance, and everyday self-care essentials.",
				HeroHeading:       "Made for everyday rituals",
				HeroSubheading:    "Discover thoughtful skincare, fragrance, and self-care essentials curated for simple daily routines.",
				PrimaryCTA:        "Explore essentials",
				SecondaryCTA:      "Track order",
				Highlights:        []string{"Daily care", "Simple routines", "Curated selection"},
				CatHeading:        "Explore categories",
				CatSubheading:     "Browse care essentials by routine.",
				ProdHeading:       "New in the collection",
				ProdSubheading:    "Recently added beauty and wellness products.",
				StoryHeading:      "Simple, thoughtful care",
				StoryBody:         "Build a calm routine around clear product details, honest descriptions, and dependable everyday essentials.",
				StoryCallouts:     [][2]string{{"Focus", "Daily rituals"}, {"Catalog", "Clear details"}},
				StripHeading:      "Carefully presented",
				StripItems: [][3]string{
					{"Clear product info", "Read descriptions and available options before ordering.", "check"},
					{"Transparent pricing", "All totals and delivery charges are shown at checkout.", "shield"},
					{"Easy order tracking", "Check your order status anytime using your reference.", "truck"},
				},
			},
			FR: starterCopy{
				Tagline:           "Rituels quotidiens et soins beauté sélectionnés.",
				SearchPlaceholder: "Rechercher soins visage, cheveux, parfums",
				SupportNote:       "Les détails produits et le total de livraison s’affichent avant confirmation.",
				HeroHeading:       "Pensé pour vos rituels",
				HeroSubheading:    "Découvrez une sélection de soins et d’essentiels beauté pour une routine simple et agréable.",
				PrimaryCTA:        "Découvrir les soins",
				SecondaryCTA:      "Suivre ma commande",
				Highlights:        []string{"Soins du quotidien", "Routine simple", "Sélection choisie"},
				CatHeading:        "Explorer par catégorie",
				CatSubheading:     "Parcourez nos gammes de soins.",
				ProdHeading:       "Nouveautés",
				ProdSubheading:    "Produits beauté et bien-être récemment ajoutés.",
				StoryHeading:      "Une routine tout en douceur",
				StoryBody:         "Des fiches claires et une sélection dédiée aux essentiels du quotidien.",
				StoryCallouts:     [][2]string{{"Focus", "Rituels du jour"}, {"Catalogue", "Détails clairs"}},
				StripHeading:      "Présenté avec soin",
				StripItems: [][3]string{
					{"Infos produits claires", "Consultez descriptions et options avant de commander.", "check"},
					{"Prix transparents", "Tous les frais sont affichés avant confirmation.", "shield"},
					{"Suivi simple", "Vérifiez le statut de votre commande à tout moment.", "truck"},
				},
			},
			AR: starterCopy{
				Tagline:           "روتين عناية يومي ومنتجات جمال مختارة بعناية.",
				SearchPlaceholder: "ابحث عن العناية بالبشرة، الشعر، العطور",
				SupportNote:       "تظهر تفاصيل المنتجات وتكلفة التوصيل بوضوح قبل تأكيد الطلب.",
				HeroHeading:       "لروتينك اليومي بكل بساطة",
				HeroSubheading:    "اكتشف تشكيلة مختارة من مستحضرات العناية والجمال لروتين هادئ ومتوازن.",
				PrimaryCTA:        "اكتشف المستحضرات",
				SecondaryCTA:      "تتبّع الطلب",
				Highlights:        []string{"عناية يومية", "روتين متوازن", "اختيارات منتقاة"},
				CatHeading:        "تصفّح الأقسام",
				CatSubheading:     "استكشف مجموعات العناية والجمال.",
				ProdHeading:       "أحدث المنتجات",
				ProdSubheading:    "مستحضرات العناية المضافة حديثًا.",
				StoryHeading:      "جمال يبدأ بالبساطة",
				StoryBody:         "نقدّم أوصافًا واضحة وتشكيلة مختارة تساعدك على اختيار الأنسب لروتينك اليومي.",
				StoryCallouts:     [][2]string{{"التركيز", "روتين يومي"}, {"الكتالوج", "معلومات واضحة"}},
				StripHeading:      "معروض بعناية",
				StripItems: [][3]string{
					{"معلومات واضحة", "اقرأ الأوصاف والخيارات المتاحة قبل الطلب.", "check"},
					{"أسعار شفافة", "تظهر جميع التكاليف ورسوم التوصيل بوضوح.", "shield"},
					{"تتبّع سهل", "تحقّق من حالة طلبك في أي وقت.", "truck"},
				},
			},
		}

	case PresetHomeLiving:
		return starterPresetSpec{
			PresetKey:       PresetHomeLiving,
			ThemeKey:        ThemeKeyPulse,
			PalettePreset:   "home_warm",
			FontPreset:      "moto_industrial",
			RadiusPreset:    "sharp",
			BgCanvas:        "#F7F4EF",
			BgSurface:       "#FFFFFF",
			BgMuted:         "#ECE7DF",
			HeaderBg:        "#1E1C19",
			TextInk:         "#1E1C19",
			TextMuted:       "#5F5A52",
			BorderHairline:  "#DFD8CE",
			AccentPrimary:   "#C9936B",
			AccentSecondary: "#2F3E37",
			HeroImageURL:    "/images/starter/home-hero.webp",
			HeroImageAltEN:  "Warm minimalist home living interior",
			HeroImageAltFR:  "Intérieur chaleureux et décoration maison",
			HeroImageAltAR:  "ديكور منزلي دافئ وعصري",
			EN: starterCopy{
				Tagline:           "Warm objects and essentials for thoughtful spaces.",
				SearchPlaceholder: "Search decor, lighting, ceramics, textiles",
				SupportNote:       "Delivery fees and order confirmation details are calculated at checkout.",
				SEOTitleSuffix:    " — Home & Living",
				SEODescription:    "Explore ceramics, lighting, textiles, and curated objects for your home.",
				HeroHeading:       "Calm pieces for your home",
				HeroSubheading:    "Explore tactile objects, warm textiles, and everyday essentials shaped for welcoming interiors.",
				PrimaryCTA:        "Explore collection",
				SecondaryCTA:      "Track order",
				Highlights:        []string{"Home essentials", "Warm materials", "Curated decor"},
				CatHeading:        "Browse by room",
				CatSubheading:     "Discover active collections across the store.",
				ProdHeading:       "Latest additions",
				ProdSubheading:    "Objects recently added to the catalog.",
				StoryHeading:      "Objects made to live with",
				StoryBody:         "Curate calm, functional corners with timeless shapes and honest everyday materials.",
				StoryCallouts:     [][2]string{{"Palette", "Warm neutrals"}, {"Spaces", "Living & dining"}},
				StripHeading:      "Store standards",
				StripItems: [][3]string{
					{"Detailed dimensions", "Specifications are displayed clearly on every product page.", "check"},
					{"Clear checkout", "Pricing and delivery fees are calculated transparently.", "shield"},
					{"Order tracking", "Follow delivery progress with your order reference.", "truck"},
				},
			},
			FR: starterCopy{
				Tagline:           "Objets chaleureux et essentiels pour un intérieur apaisant.",
				SearchPlaceholder: "Rechercher déco, luminaires, céramiques, textiles",
				SupportNote:       "Les frais de livraison s’affichent clairement avant la confirmation.",
				HeroHeading:       "Des pièces pour votre intérieur",
				HeroSubheading:    "Découvrez des objets utiles, des matières chaleureuses et des essentiels de décoration.",
				PrimaryCTA:        "Voir la collection",
				SecondaryCTA:      "Suivre ma commande",
				Highlights:        []string{"Maison & déco", "Matières chaleureuses", "Sélection choisie"},
				CatHeading:        "Explorer par catégorie",
				CatSubheading:     "Découvrez nos collections pour la maison.",
				ProdHeading:       "Dernières nouveautés",
				ProdSubheading:    "Objets récemment ajoutés au catalogue.",
				StoryHeading:      "Des objets pensés pour durer",
				StoryBody:         "Des formes sobres et des matières agréables pour composer un intérieur à votre image.",
				StoryCallouts:     [][2]string{{"Palette", "Tons neutres"}, {"Espaces", "Salon & table"}},
				StripHeading:      "Nos engagements",
				StripItems: [][3]string{
					{"Dimensions détaillées", "Chaque fiche indique les caractéristiques utiles.", "check"},
					{"Commande transparente", "Prix et livraison calculés clairement.", "shield"},
					{"Suivi de livraison", "Suivez votre commande grâce à votre référence.", "truck"},
				},
			},
			AR: starterCopy{
				Tagline:           "قطع ديكور وأساسيات دافئة لمساحات مريحة وأنيقة.",
				SearchPlaceholder: "ابحث عن الديكور، الإضاءة، الخزف، المنسوجات",
				SupportNote:       "تُحسب تكلفة التوصيل وتفاصيل الطلب بوضوح عند إتمام الشراء.",
				HeroHeading:       "تفاصيل هادئة لمنزلك",
				HeroSubheading:    "اكتشف قطعًا عملية وخامات دافئة تضفي لمسة مميزة على كل زاوية في بيتك.",
				PrimaryCTA:        "تصفّح المجموعة",
				SecondaryCTA:      "تتبّع الطلب",
				Highlights:        []string{"ديكور منزلي", "خامات طبيعية", "اختيارات أنيقة"},
				CatHeading:        "تصفّح حسب القسم",
				CatSubheading:     "استكشف مجموعات المنزل المتوفرة.",
				ProdHeading:       "أحدث الإضافات",
				ProdSubheading:    "القطع المضافة حديثًا إلى المتجر.",
				StoryHeading:      "قطع تعيش معك كل يوم",
				StoryBody:         "تصاميم متوازنة وأشكال بسيطة تساعدك على تنسيق منزل عملي ودافئ.",
				StoryCallouts:     [][2]string{{"الألوان", "درجات دافئة"}, {"المساحات", "المعيشة والضيافة"}},
				StripHeading:      "معايير المتجر",
				StripItems: [][3]string{
					{"أبعاد واضحة", "تظهر المواصفات في كل صفحة منتج.", "check"},
					{"دفع شفاف", "الأسعار ورسوم التوصيل محسوبة بوضوح.", "shield"},
					{"تتبّع الطلب", "تابع التوصيل باستخدام رمز الطلب.", "truck"},
				},
			},
		}

	case PresetElectronics:
		return starterPresetSpec{
			PresetKey:       PresetElectronics,
			ThemeKey:        ThemeKeyPulse,
			PalettePreset:   "tech_clean",
			FontPreset:      "moto_industrial",
			RadiusPreset:    "sharp",
			BgCanvas:        "#FFFFFF",
			BgSurface:       "#FFFFFF",
			BgMuted:         "#F1F5F9",
			HeaderBg:        "#0F172A",
			TextInk:         "#0F172A",
			TextMuted:       "#475569",
			BorderHairline:  "#CBD5E1",
			AccentPrimary:   "#60A5FA",
			AccentSecondary: "#0F172A",
			HeroImageURL:    "/images/starter/electronics-hero.webp",
			HeroImageAltEN:  "Modern workspace and electronics showcase",
			HeroImageAltFR:  "Présentation moderne high-tech et accessoires",
			HeroImageAltAR:  "عرض عصري للإلكترونيات والإكسسوارات",
			EN: starterCopy{
				Tagline:           "Everyday electronics, accessories, and practical gear.",
				SearchPlaceholder: "Search devices, cables, audio, accessories",
				SupportNote:       "Specifications, stock availability, and order totals are verified at checkout.",
				SEOTitleSuffix:    " — Electronics & Accessories",
				SEODescription:    "Explore everyday tech essentials, accessories, and practical gear.",
				HeroHeading:       "Explore our essentials",
				HeroSubheading:    "Find practical devices, accessories, and gear presented with clear specs and real availability.",
				PrimaryCTA:        "Shop catalog",
				SecondaryCTA:      "Track order",
				Highlights:        []string{"Clear specs", "Live stock", "Tracked orders"},
				CatHeading:        "Shop by category",
				CatSubheading:     "Browse active departments and accessories.",
				ProdHeading:       "Recently added",
				ProdSubheading:    "Latest items available in the catalog.",
				StoryHeading:      "Built for everyday clarity",
				StoryBody:         "Every listing focuses on straightforward specifications, transparent pricing, and simple order follow-up.",
				StoryCallouts:     [][2]string{{"Specs", "Clearly listed"}, {"Checkout", "Server-verified"}},
				StripHeading:      "How we work",
				StripItems: [][3]string{
					{"Live availability", "Stock status reflects store inventory accurately.", "gauge"},
					{"Verified totals", "Delivery charges and discounts are calculated server-side.", "shield"},
					{"Order tracking", "Inspect order status anytime with your reference code.", "truck"},
				},
			},
			FR: starterCopy{
				Tagline:           "Électronique du quotidien, accessoires et équipements pratiques.",
				SearchPlaceholder: "Rechercher appareils, câbles, audio, accessoires",
				SupportNote:       "Caractéristiques, disponibilité et total sont vérifiés lors de la commande.",
				HeroHeading:       "Découvrez nos essentiels",
				HeroSubheading:    "Trouvez vos appareils et accessoires avec des fiches claires et une disponibilité réelle.",
				PrimaryCTA:        "Voir le catalogue",
				SecondaryCTA:      "Suivre ma commande",
				Highlights:        []string{"Fiches claires", "Stock réel", "Suivi simple"},
				CatHeading:        "Parcourir par catégorie",
				CatSubheading:     "Explorez nos rayons et accessoires.",
				ProdHeading:       "Ajoutés récemment",
				ProdSubheading:    "Les derniers articles disponibles.",
				StoryHeading:      "La clarté avant tout",
				StoryBody:         "Des fiches techniques lisibles, des tarifs transparents et un suivi de commande direct.",
				StoryCallouts:     [][2]string{{"Fiches", "Claires et utiles"}, {"Commande", "Vérifiée serveur"}},
				StripHeading:      "Notre fonctionnement",
				StripItems: [][3]string{
					{"Disponibilité réelle", "Le stock reflète l’inventaire de la boutique.", "gauge"},
					{"Totaux vérifiés", "Livraison et remises calculées côté serveur.", "shield"},
					{"Suivi de commande", "Consultez le statut grâce à votre référence.", "truck"},
				},
			},
			AR: starterCopy{
				Tagline:           "إلكترونيات وإكسسوارات عملية للاستخدام اليومي.",
				SearchPlaceholder: "ابحث عن الأجهزة، الكابلات، الصوتيات، الإكسسوارات",
				SupportNote:       "تُعرض المواصفات والتوفر وإجمالي الطلب بوضوح قبل التأكيد.",
				HeroHeading:       "اكتشف أساسياتنا",
				HeroSubheading:    "تصفّح الأجهزة والإكسسوارات بمواصفات واضحة وتوفر محدّث.",
				PrimaryCTA:        "تصفّح الكتالوج",
				SecondaryCTA:      "تتبّع الطلب",
				Highlights:        []string{"مواصفات واضحة", "توفر محدّث", "تتبّع الطلب"},
				CatHeading:        "تسوّق حسب القسم",
				CatSubheading:     "استكشف الأقسام والإكسسوارات المتاحة.",
				ProdHeading:       "أضيف حديثًا",
				ProdSubheading:    "أحدث المنتجات المتوفرة للطلب.",
				StoryHeading:      "وضوح في كل تفصيل",
				StoryBody:         "نعرض المواصفات والأسعار بشفافية مع تجربة تتبّع سهلة بعد كل طلب.",
				StoryCallouts:     [][2]string{{"المواصفات", "موضّحة بالكامل"}, {"الإجمالي", "محسوب بدقة"}},
				StripHeading:      "كيف نعمل",
				StripItems: [][3]string{
					{"توفر فعلي", "تعكس حالة المخزون المتاح بدقة.", "gauge"},
					{"إجمالي موثّق", "تحسب رسوم التوصيل والخصومات تلقائيًا.", "shield"},
					{"تتبّع الطلب", "تابع حالة طلبك برمز المرجع.", "truck"},
				},
			},
		}

	default: // PresetGeneral
		return starterPresetSpec{
			PresetKey:       PresetGeneral,
			ThemeKey:        ThemeKeyPulse,
			PalettePreset:   "arbah_neutral",
			FontPreset:      "moto_industrial",
			RadiusPreset:    "soft",
			BgCanvas:        "#FAFAF9",
			BgSurface:       "#FFFFFF",
			BgMuted:         "#F1F1EF",
			HeaderBg:        "#18181B",
			TextInk:         "#18181B",
			TextMuted:       "#52525B",
			BorderHairline:  "#E4E4E7",
			AccentPrimary:   "#5FA88E",
			AccentSecondary: "#18181B",
			HeroImageURL:    "/images/starter/general-hero.webp",
			HeroImageAltEN:  "Clean curated online store display",
			HeroImageAltFR:  "Présentation soignée de produits du quotidien",
			HeroImageAltAR:  "عرض أنيق لمنتجات المتجر",
			EN: starterCopy{
				Tagline:           "Curated products for everyday moments.",
				SearchPlaceholder: "Search products",
				SupportNote:       "Pricing, availability, and delivery details are shown clearly at checkout.",
				SEOTitleSuffix:    " — Online Store",
				SEODescription:    "Explore our curated selection of everyday essentials.",
				HeroHeading:       "Discover our collection",
				HeroSubheading:    "Browse our curated essentials and find what fits your everyday needs.",
				PrimaryCTA:        "Shop catalog",
				SecondaryCTA:      "Track order",
				Highlights:        []string{"Curated catalog", "Clear pricing", "Order tracking"},
				CatHeading:        "Browse categories",
				CatSubheading:     "Explore available collections.",
				ProdHeading:       "New arrivals",
				ProdSubheading:    "Recently added products ready to explore.",
				StoryHeading:      "Made for everyday moments",
				StoryBody:         "Every product is presented with honest details, clear pricing, and straightforward ordering.",
				StoryCallouts:     [][2]string{{"Catalog", "Everyday essentials"}, {"Orders", "Simple tracking"}},
				StripHeading:      "Store standards",
				StripItems: [][3]string{
					{"Clear product details", "Check options and availability before placing an order.", "check"},
					{"Transparent checkout", "Order totals and delivery rates appear clearly at checkout.", "shield"},
					{"Order follow-up", "Track your order using your unique reference code.", "truck"},
				},
			},
			FR: starterCopy{
				Tagline:           "Une sélection soignée pour le quotidien.",
				SearchPlaceholder: "Rechercher un produit",
				SupportNote:       "Les prix, la disponibilité et la livraison s’affichent clairement avant confirmation.",
				HeroHeading:       "Découvrez notre collection",
				HeroSubheading:    "Parcourez notre sélection d’essentiels pensés pour accompagner votre quotidien.",
				PrimaryCTA:        "Voir le catalogue",
				SecondaryCTA:      "Suivre ma commande",
				Highlights:        []string{"Sélection choisie", "Prix clairs", "Suivi de commande"},
				CatHeading:        "Parcourir les catégories",
				CatSubheading:     "Explorez nos collections disponibles.",
				ProdHeading:       "Nouveautés",
				ProdSubheading:    "Produits récemment ajoutés.",
				StoryHeading:      "Pensé pour le quotidien",
				StoryBody:         "Chaque article est présenté avec des informations claires et une commande simple.",
				StoryCallouts:     [][2]string{{"Catalogue", "Essentiels"}, {"Commandes", "Suivi simple"}},
				StripHeading:      "Nos engagements",
				StripItems: [][3]string{
					{"Infos claires", "Consultez options et disponibilité avant achat.", "check"},
					{"Paiement transparent", "Totaux et livraison affichés à la commande.", "shield"},
					{"Suivi de commande", "Suivez votre colis avec votre référence.", "truck"},
				},
			},
			AR: starterCopy{
				Tagline:           "تشكيلة مختارة بعناية لاحتياجاتك اليومية.",
				SearchPlaceholder: "ابحث عن منتج",
				SupportNote:       "تظهر الأسعار والتوفر وتفاصيل التوصيل بوضوح عند إتمام الطلب.",
				HeroHeading:       "اكتشف مجموعتنا",
				HeroSubheading:    "تصفّح أساسياتنا المختارة واختر ما يناسب احتياجاتك اليومية.",
				PrimaryCTA:        "تصفّح الكتالوج",
				SecondaryCTA:      "تتبّع الطلب",
				Highlights:        []string{"تشكيلة مختارة", "أسعار واضحة", "تتبّع الطلب"},
				CatHeading:        "تصفّح التصنيفات",
				CatSubheading:     "استكشف المجموعات المتاحة.",
				ProdHeading:       "وصلنا حديثًا",
				ProdSubheading:    "أحدث المنتجات المضافة إلى المتجر.",
				StoryHeading:      "لتفاصيل يومك بكل سهولة",
				StoryBody:         "نقدّم كل منتج بمعلومات واضحة وأسعار شفافة وتجربة طلب ميسّرة.",
				StoryCallouts:     [][2]string{{"الكتالوج", "أساسيات يومية"}, {"الطلبات", "تتبّع بسيط"}},
				StripHeading:      "معايير المتجر",
				StripItems: [][3]string{
					{"تفاصيل واضحة", "راجع الخيارات والتوفر قبل تأكيد الطلب.", "check"},
					{"أسعار شفافة", "تظهر التكلفة ورسوم التوصيل بوضوح.", "shield"},
					{"تتبّع الطلب", "تابع حالة طلبك باستخدام رمز المرجع.", "truck"},
				},
			},
		}
	}
}

func buildStarterConfig(brandName string, spec starterPresetSpec) ThemeConfigDocument {
	callouts := make([]any, 0, len(spec.EN.StoryCallouts))
	for _, c := range spec.EN.StoryCallouts {
		callouts = append(callouts, map[string]any{"label": c[0], "value": c[1]})
	}
	stripItems := make([]any, 0, len(spec.EN.StripItems))
	for _, it := range spec.EN.StripItems {
		stripItems = append(stripItems, map[string]any{"title": it[0], "description": it[1], "icon": it[2]})
	}
	highlights := make([]any, 0, len(spec.EN.Highlights))
	for _, h := range spec.EN.Highlights {
		highlights = append(highlights, h)
	}

	var imageVal any = spec.HeroImageURL
	if strings.TrimSpace(spec.HeroImageURL) == "" {
		imageVal = nil
	}

	return ThemeConfigDocument{
		GlobalSettings: GlobalSettings{
			Branding: ThemeBranding{
				BrandName:    brandName,
				Tagline:      spec.EN.Tagline,
				LogoURL:      nil,
				Announcement: nil,
			},
			Tokens: ThemeTokens{
				PalettePreset:  spec.PalettePreset,
				BgCanvas:       spec.BgCanvas,
				BgSurface:      spec.BgSurface,
				BgMuted:        spec.BgMuted,
				HeaderBg:       spec.HeaderBg,
				TextInk:        spec.TextInk,
				TextMuted:      spec.TextMuted,
				BorderHairline: spec.BorderHairline,
				AccentPrimary:  spec.AccentPrimary,
				AccentSecond:   spec.AccentSecondary,
				FontPreset:     spec.FontPreset,
				RadiusPreset:   spec.RadiusPreset,
			},
			Header: ThemeHeaderSettings{
				ShowSearch:        true,
				SearchPlaceholder: spec.EN.SearchPlaceholder,
				ShowOrderLookup:   true,
			},
			Footer: ThemeFooterSettings{
				SupportNote:   spec.EN.SupportNote,
				ShowStoreMeta: true,
			},
			SEO: ThemeSEOSettings{
				Title:       truncateRunes(brandName+spec.EN.SEOTitleSuffix, maxSEOTitleLen),
				Description: spec.EN.SEODescription,
			},
		},
		Pages: PagesConfig{
			Home: HomePageConfig{
				Sections: []PageSection{
					{
						ID:      "hero-main",
						Type:    SectionTypeHeroShowcase,
						Enabled: true,
						Settings: map[string]any{
							"heading":             spec.EN.HeroHeading,
							"subheading":          spec.EN.HeroSubheading,
							"primary_cta_label":   spec.EN.PrimaryCTA,
							"primary_cta_href":    "/products",
							"secondary_cta_label": spec.EN.SecondaryCTA,
							"secondary_cta_href":  "/orders/lookup",
							"image_url":           imageVal,
							"image_alt":           spec.HeroImageAltEN,
							"show_search_bar":     false,
							"highlights":          highlights,
						},
					},
					{
						ID:      "categories-overview",
						Type:    SectionTypeCategoryGrid,
						Enabled: true,
						Settings: map[string]any{
							"heading":    spec.EN.CatHeading,
							"subheading": spec.EN.CatSubheading,
							"max_items":  6,
							"layout":     "grid",
						},
					},
					{
						ID:      "featured-newest",
						Type:    SectionTypeFeaturedProducts,
						Enabled: true,
						Settings: map[string]any{
							"heading":       spec.EN.ProdHeading,
							"subheading":    spec.EN.ProdSubheading,
							"filter":        "newest",
							"category_slug": nil,
							"limit":         8,
							"columns":       4,
						},
					},
					{
						ID:      "brand-story",
						Type:    SectionTypeBrandStory,
						Enabled: true,
						Settings: map[string]any{
							"heading":   spec.EN.StoryHeading,
							"body":      spec.EN.StoryBody,
							"image_url": nil,
							"image_alt": "",
							"callouts":  callouts,
						},
					},
					{
						ID:      "store-standards",
						Type:    SectionTypeFeatureStrip,
						Enabled: true,
						Settings: map[string]any{
							"heading": spec.EN.StripHeading,
							"items":   stripItems,
						},
					},
				},
			},
			Catalog: CatalogPageConfig{
				Sections: []PageSection{},
				Settings: CatalogPageSettings{
					GridColumns:       4,
					ShowSKUOnCards:    false,
					ShowStockBadge:    true,
					ShowCategoryPills: true,
				},
			},
			Product: ProductPageConfig{
				Sections: []PageSection{},
				Settings: ProductPageSettings{
					ShowSpecsTable:          true,
					ShowWeight:              false,
					ShowCompatibilityNotice: false,
				},
			},
		},
		Translations: map[string]ThemeLocaleTranslation{
			"fr": buildLocaleTranslation(spec.FR, spec.HeroImageAltFR),
			"ar": buildLocaleTranslation(spec.AR, spec.HeroImageAltAR),
		},
	}
}

func buildLocaleTranslation(c starterCopy, heroAlt string) ThemeLocaleTranslation {
	var callouts []ThemeCalloutPatch
	if len(c.StoryCallouts) > 0 {
		callouts = make([]ThemeCalloutPatch, 0, len(c.StoryCallouts))
		for _, pair := range c.StoryCallouts {
			callouts = append(callouts, ThemeCalloutPatch{Label: pair[0], Value: pair[1]})
		}
	}
	var stripItems []ThemeFeatureItemPatch
	if len(c.StripItems) > 0 {
		stripItems = make([]ThemeFeatureItemPatch, 0, len(c.StripItems))
		for _, it := range c.StripItems {
			stripItems = append(stripItems, ThemeFeatureItemPatch{Title: it[0], Description: it[1]})
		}
	}
	return ThemeLocaleTranslation{
		GlobalSettings: &ThemeGlobalCopyTranslation{
			Tagline:           c.Tagline,
			SearchPlaceholder: c.SearchPlaceholder,
			SupportNote:       c.SupportNote,
		},
		Sections: map[string]ThemeSectionCopyPatch{
			"hero-main": {
				Heading:           c.HeroHeading,
				Subheading:        c.HeroSubheading,
				PrimaryCTALabel:   c.PrimaryCTA,
				SecondaryCTALabel: c.SecondaryCTA,
				ImageAlt:          heroAlt,
				Highlights:        c.Highlights,
			},
			"categories-overview": {
				Heading:    c.CatHeading,
				Subheading: c.CatSubheading,
			},
			"featured-newest": {
				Heading:    c.ProdHeading,
				Subheading: c.ProdSubheading,
			},
			"brand-story": {
				Heading:  c.StoryHeading,
				Body:     c.StoryBody,
				Callouts: callouts,
			},
			"store-standards": {
				Heading: c.StripHeading,
				Items:   stripItems,
			},
		},
	}
}
