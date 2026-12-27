package main

type demoCategory struct {
	Name        string
	Slug        string
	Description string
	SortOrder   int
}

type demoVariant struct {
	SKU            string
	Price          string
	CompareAtPrice string
	Options        map[string]string
	Stock          int
	WeightGrams    int
}

type demoProduct struct {
	Name             string
	Slug             string
	ShortDescription string
	Description      string
	Brand            string
	CategorySlug     string
	ProductType      string // "simple" or "variable"
	SKU              string
	Price            string
	CompareAtPrice   string
	Stock            int
	WeightGrams      int
	Variants         []demoVariant
}

var pulseDemoCategories = []demoCategory{
	{Name: "Y2K Revival", Slug: "y2k-revival", Description: "Throwback silhouettes, zip layers, and bold contrast trims.", SortOrder: 1},
	{Name: "Tech Wear", Slug: "tech-wear", Description: "Weather-ready shells, utility straps, and modular streetwear.", SortOrder: 2},
	{Name: "Street Core", Slug: "street-core", Description: "Heavyweight hoodies, washed denim, and everyday drop essentials.", SortOrder: 3},
	{Name: "Utility Edge", Slug: "utility-edge", Description: "Relaxed cargo trousers, structured overshirts, and workwear cuts.", SortOrder: 4},
	{Name: "Sporty Chic", Slug: "sporty-chic", Description: "Track-inspired fleece, cropped outerwear, and clean studio basics.", SortOrder: 5},
}

var pulseDemoProducts = []demoProduct{
	{
		Name:             "City Rebels Oversized Puffer Jacket",
		Slug:             "city-rebels-oversized-puffer-jacket",
		ShortDescription: "High-loft glossy shell puffer cut for an unmistakable oversized silhouette.",
		Description:      "Signature piece from the City Rebels drop. Built with wind-resistant matte-gloss nylon, high funnel collar, hidden storm cuffs, and deep welt pockets for layering over heavyweight fleece.",
		Brand:            "PULSE LAB",
		CategorySlug:     "tech-wear",
		ProductType:      "variable",
		Variants: []demoVariant{
			{SKU: "PLS-PUF-BLK-S", Price: "289.00", CompareAtPrice: "340.00", Options: map[string]string{"Size": "S", "Color": "Black"}, Stock: 4, WeightGrams: 920},
			{SKU: "PLS-PUF-BLK-M", Price: "289.00", CompareAtPrice: "340.00", Options: map[string]string{"Size": "M", "Color": "Black"}, Stock: 9, WeightGrams: 960},
			{SKU: "PLS-PUF-BLK-L", Price: "289.00", CompareAtPrice: "340.00", Options: map[string]string{"Size": "L", "Color": "Black"}, Stock: 6, WeightGrams: 1000},
			{SKU: "PLS-PUF-BLK-XL", Price: "289.00", CompareAtPrice: "340.00", Options: map[string]string{"Size": "XL", "Color": "Black"}, Stock: 3, WeightGrams: 1050},
		},
	},
	{
		Name:             "Volt Heavyweight Graphic Hoodie",
		Slug:             "volt-heavyweight-graphic-hoodie",
		ShortDescription: "480gsm brushed cotton hoodie with dropped shoulders and backprint.",
		Description:      "Cut wide with a boxy torso and structured double-layer hood. Garment-washed for a lived-in hand feel that keeps its shape through heavy rotation.",
		Brand:            "PULSE",
		CategorySlug:     "street-core",
		ProductType:      "variable",
		Variants: []demoVariant{
			{SKU: "PLS-HDY-BLK-S", Price: "149.00", Options: map[string]string{"Size": "S", "Color": "Void Black"}, Stock: 12, WeightGrams: 680},
			{SKU: "PLS-HDY-BLK-M", Price: "149.00", Options: map[string]string{"Size": "M", "Color": "Void Black"}, Stock: 15, WeightGrams: 710},
			{SKU: "PLS-HDY-BLK-L", Price: "149.00", Options: map[string]string{"Size": "L", "Color": "Void Black"}, Stock: 10, WeightGrams: 740},
		},
	},
	{
		Name:             "Vintage Wash Baggy Denim Jacket",
		Slug:             "vintage-wash-baggy-denim-jacket",
		ShortDescription: "14oz enzyme-washed rigid denim with relaxed dropped sleeves.",
		Description:      "Inspired by late-90s street archives with oversized chest pockets, tonal bar-tack reinforcement, and oxidized metal shank buttons.",
		Brand:            "PULSE ARCHIVE",
		CategorySlug:     "street-core",
		ProductType:      "variable",
		Variants: []demoVariant{
			{SKU: "PLS-DNM-IND-M", Price: "219.00", CompareAtPrice: "260.00", Options: map[string]string{"Size": "M", "Color": "Washed Indigo"}, Stock: 7, WeightGrams: 890},
			{SKU: "PLS-DNM-IND-L", Price: "219.00", CompareAtPrice: "260.00", Options: map[string]string{"Size": "L", "Color": "Washed Indigo"}, Stock: 5, WeightGrams: 930},
		},
	},
	{
		Name:             "Core Boxy White Tee",
		Slug:             "core-boxy-white-tee",
		ShortDescription: "280gsm combed cotton tee with thick ribbed crew neckline.",
		Description:      "Our foundational daily silhouette. Pre-shrunk heavyweight jersey with wide short sleeves and a crisp straight hem.",
		Brand:            "PULSE",
		CategorySlug:     "sporty-chic",
		ProductType:      "variable",
		Variants: []demoVariant{
			{SKU: "PLS-TEE-WHT-S", Price: "69.00", Options: map[string]string{"Size": "S", "Color": "Optic White"}, Stock: 22, WeightGrams: 260},
			{SKU: "PLS-TEE-WHT-M", Price: "69.00", Options: map[string]string{"Size": "M", "Color": "Optic White"}, Stock: 30, WeightGrams: 280},
			{SKU: "PLS-TEE-WHT-L", Price: "69.00", Options: map[string]string{"Size": "L", "Color": "Optic White"}, Stock: 18, WeightGrams: 300},
		},
	},
	{
		Name:             "Signal Red Oversized Graphic Tee",
		Slug:             "signal-red-oversized-graphic-tee",
		ShortDescription: "Statement red heavyweight jersey tee with boxy drop fit.",
		Description:      "Built to anchor monochrome cargo or raw denim looks. Durable high-density print finishes on soft ring-spun cotton.",
		Brand:            "PULSE",
		CategorySlug:     "y2k-revival",
		ProductType:      "simple",
		SKU:              "PLS-TEE-RED-OS",
		Price:            "79.00",
		CompareAtPrice:   "95.00",
		Stock:            14,
		WeightGrams:      290,
	},
	{
		Name:             "Structured Oversized Street Blazer",
		Slug:             "structured-oversized-street-blazer",
		ShortDescription: "Sharp shoulder tailoring softened with relaxed streetwear proportions.",
		Description:      "Single-breasted silhouette designed to drape cleanly over hoodies, crop tops, or crisp tees. Fully lined interior with concealed pocket.",
		Brand:            "PULSE STUDIO",
		CategorySlug:     "utility-edge",
		ProductType:      "variable",
		Variants: []demoVariant{
			{SKU: "PLS-BLZ-CHR-S", Price: "249.00", Options: map[string]string{"Size": "S", "Color": "Charcoal"}, Stock: 6, WeightGrams: 640},
			{SKU: "PLS-BLZ-CHR-M", Price: "249.00", Options: map[string]string{"Size": "M", "Color": "Charcoal"}, Stock: 4, WeightGrams: 670},
		},
	},
	{
		Name:             "Modular Shell Zip Track Jacket",
		Slug:             "modular-shell-zip-track-jacket",
		ShortDescription: "Lightweight crinkle nylon shell with contrast piping and bungee hem.",
		Description:      "Packable outer layer engineered for movement between city streets and studio nights. Two-way matte zipper and breathable mesh lining.",
		Brand:            "PULSE LAB",
		CategorySlug:     "tech-wear",
		ProductType:      "simple",
		SKU:              "PLS-TRK-NYL-M",
		Price:            "179.00",
		Stock:            3,
		WeightGrams:      410,
	},
	{
		Name:             "Relaxed Utility Parachute Cargo",
		Slug:             "relaxed-utility-parachute-cargo",
		ShortDescription: "Wide-leg cotton twill cargo trousers with articulated knee pleats.",
		Description:      "Six-pocket utility layout featuring drawstring ankle toggles so you can wear them stacked wide or cinched clean over sneakers.",
		Brand:            "PULSE ARCHIVE",
		CategorySlug:     "utility-edge",
		ProductType:      "variable",
		Variants: []demoVariant{
			{SKU: "PLS-CRG-KHK-30", Price: "165.00", Options: map[string]string{"Size": "30", "Color": "Stone"}, Stock: 9, WeightGrams: 580},
			{SKU: "PLS-CRG-KHK-32", Price: "165.00", Options: map[string]string{"Size": "32", "Color": "Stone"}, Stock: 11, WeightGrams: 600},
			{SKU: "PLS-CRG-BLK-34", Price: "165.00", Options: map[string]string{"Size": "34", "Color": "Black"}, Stock: 8, WeightGrams: 620},
		},
	},
	{
		Name:             "Y2K Contrast Zip Hoodie",
		Slug:             "y2k-contrast-zip-hoodie",
		ShortDescription: "Cropped-waist full-zip fleece with oversized double hood.",
		Description:      "Throwback paneling updated in dense cotton loopback fleece with custom brushed pull hardware.",
		Brand:            "PULSE",
		CategorySlug:     "y2k-revival",
		ProductType:      "simple",
		SKU:              "PLS-ZIP-Y2K-M",
		Price:            "159.00",
		CompareAtPrice:   "189.00",
		Stock:            11,
		WeightGrams:      650,
	},
	{
		Name:             "Heavy Loopback Pullover Sweat",
		Slug:             "heavy-loopback-pullover-sweat",
		ShortDescription: "Minimal unbranded crewneck fleece built for clean layering.",
		Description:      "Soft diagonal-weave loopback cotton with wide ribbed cuffs and relaxed shoulder seam.",
		Brand:            "PULSE",
		CategorySlug:     "sporty-chic",
		ProductType:      "simple",
		SKU:              "PLS-SWT-GRY-L",
		Price:            "119.00",
		Stock:            19,
		WeightGrams:      560,
	},
	{
		Name:             "Monochrome Raw Leather Moto Jacket",
		Slug:             "monochrome-raw-leather-moto-jacket",
		ShortDescription: "Limited capsule faux-leather cropped jacket with asymmetrical zip.",
		Description:      "Structured outerwear crafted with brushed gunmetal snaps, angled zip pockets, and sleek satin lining.",
		Brand:            "PULSE LAB",
		CategorySlug:     "street-core",
		ProductType:      "simple",
		SKU:              "PLS-LTH-BLK-L",
		Price:            "329.00",
		Stock:            2,
		WeightGrams:      1150,
	},
	{
		Name:             "Archive Capsule Windbreaker (Sold Out)",
		Slug:             "archive-capsule-windbreaker",
		ShortDescription: "First-run translucent shell windbreaker from the previous capsule.",
		Description:      "Small-batch numbered drop item kept visible as an archive reference for sold-out storefront badge QA.",
		Brand:            "PULSE ARCHIVE",
		CategorySlug:     "tech-wear",
		ProductType:      "simple",
		SKU:              "PLS-ARC-WND-01",
		Price:            "199.00",
		Stock:            0,
		WeightGrams:      320,
	},
}
