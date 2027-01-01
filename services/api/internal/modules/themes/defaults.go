package themes

import (
	"encoding/json"
	"fmt"
	"strings"
)

const defaultMotoVersion = "1.0.0"

var (
	defaultHomeAllowedSections = []string{
		string(SectionTypeHeroShowcase),
		string(SectionTypeCategoryGrid),
		string(SectionTypeFeaturedProducts),
		string(SectionTypeFeatureStrip),
		string(SectionTypePromoBanner),
		string(SectionTypeBrandStory),
		string(SectionTypeFAQOrNotices),
	}
	defaultCatalogAllowedSections = []string{
		string(SectionTypePromoBanner),
		string(SectionTypeFeatureStrip),
		string(SectionTypeFAQOrNotices),
	}
	defaultProductAllowedSections = []string{
		string(SectionTypeFeatureStrip),
		string(SectionTypeFAQOrNotices),
		string(SectionTypePromoBanner),
	}
)

// NewRegistry builds an immutable ThemeRegistry from ordered theme definitions.
func NewRegistry(items ...ThemeMetadata) (*ThemeRegistry, error) {
	reg := &ThemeRegistry{
		order:  make([]ThemeKey, 0, len(items)),
		themes: make(map[ThemeKey]ThemeMetadata, len(items)),
	}
	for _, item := range items {
		key := ThemeKey(strings.ToLower(strings.TrimSpace(string(item.Key))))
		if !isKnownDBThemeKey(key) {
			return nil, fmt.Errorf("%w: unsupported theme key %q", ErrInvalidInput, item.Key)
		}
		if _, exists := reg.themes[key]; exists {
			return nil, fmt.Errorf("%w: duplicate theme key %q", ErrInvalidInput, key)
		}
		if !semverRegex.MatchString(strings.TrimSpace(item.Version)) {
			return nil, fmt.Errorf("%w: invalid theme version %q", ErrInvalidInput, item.Version)
		}
		item.Key = key
		item.Version = strings.TrimSpace(item.Version)
		reg.order = append(reg.order, key)
		reg.themes[key] = cloneThemeMetadata(item)
	}
	return reg, nil
}

// DefaultRegistry returns the production allowlisted theme registry.
// Moto is the sole selectable flagship theme; Atelier and Maison are registered as planned.
func DefaultRegistry() *ThemeRegistry {
	reg, _ := NewRegistry(
		ThemeMetadata{
			Key:           ThemeKeyMoto,
			Name:          "Moto Flagship",
			Version:       defaultMotoVersion,
			Description:   "Precision workshop & paddock storefront built for motorcycles, scooters, spare parts, and riding gear.",
			Status:        ThemeStatusImplemented,
			Selectable:    true,
			FontPresets:   []string{"moto_industrial", "moto_technical"},
			RadiusPresets: []string{"machined", "sharp", "soft"},
			AllowedSections: map[PageKey][]string{
				PageKeyHome:    append([]string(nil), defaultHomeAllowedSections...),
				PageKeyCatalog: append([]string(nil), defaultCatalogAllowedSections...),
				PageKeyProduct: append([]string(nil), defaultProductAllowedSections...),
			},
		},
		ThemeMetadata{
			Key:           ThemeKeyPulse,
			Name:          "Pulse Streetwear",
			Version:       "1.0.0",
			Description:   "High-contrast drop & lookbook storefront crafted for clothing brands, streetwear labels, and seasonal capsules.",
			Status:        ThemeStatusImplemented,
			Selectable:    true,
			FontPresets:   []string{"pulse_condensed", "moto_industrial"},
			RadiusPresets: []string{"flat", "sharp", "soft"},
			AllowedSections: map[PageKey][]string{
				PageKeyHome:    append([]string(nil), defaultHomeAllowedSections...),
				PageKeyCatalog: append([]string(nil), defaultCatalogAllowedSections...),
				PageKeyProduct: append([]string(nil), defaultProductAllowedSections...),
			},
		},
		ThemeMetadata{
			Key:           ThemeKeyVolt,
			Name:          "Volt Electronics",
			Version:       "1.0.0",
			Description:   "Obsidian-violet consumer electronics storefront featuring bento spotlights, quick category tiles, and ranked top picks.",
			Status:        ThemeStatusImplemented,
			Selectable:    true,
			FontPresets:   []string{"volt_geometric", "modern"},
			RadiusPresets: []string{"rounded", "soft"},
			AllowedSections: map[PageKey][]string{
				PageKeyHome:    append([]string(nil), defaultHomeAllowedSections...),
				PageKeyCatalog: append([]string(nil), defaultCatalogAllowedSections...),
				PageKeyProduct: append([]string(nil), defaultProductAllowedSections...),
			},
		},
		ThemeMetadata{
			Key:           ThemeKeyAtelier,
			Name:          "Atelier Beauty",
			Version:       "1.0.0",
			Description:   "Blush-editorial cosmetics & skincare storefront with live bag sidebar, circular category avatars, and soft serif typography.",
			Status:        ThemeStatusImplemented,
			Selectable:    true,
			FontPresets:   []string{"atelier_serif", "editorial", "modern"},
			RadiusPresets: []string{"rounded", "soft"},
			AllowedSections: map[PageKey][]string{
				PageKeyHome:    append([]string(nil), defaultHomeAllowedSections...),
				PageKeyCatalog: append([]string(nil), defaultCatalogAllowedSections...),
				PageKeyProduct: append([]string(nil), defaultProductAllowedSections...),
			},
		},
		ThemeMetadata{
			Key:           ThemeKeyMaison,
			Name:          "Maison Living",
			Version:       "1.0.0",
			Description:   "Warm Scandinavian furniture & home storefront featuring linen neutrals, circular space categories, and architectural story panels.",
			Status:        ThemeStatusImplemented,
			Selectable:    true,
			FontPresets:   []string{"maison_sans", "editorial", "modern"},
			RadiusPresets: []string{"soft", "sharp"},
			AllowedSections: map[PageKey][]string{
				PageKeyHome:    append([]string(nil), defaultHomeAllowedSections...),
				PageKeyCatalog: append([]string(nil), defaultCatalogAllowedSections...),
				PageKeyProduct: append([]string(nil), defaultProductAllowedSections...),
			},
		},
		ThemeMetadata{
			Key:           ThemeKeyMotion,
			Name:          "Motion Athletic",
			Version:       "1.0.0",
			Description:   "High-impact dark carbon & volt-lime gym equipment storefront featuring kinetic reveal motion, dark category tiles, and workout collection bands.",
			Status:        ThemeStatusImplemented,
			Selectable:    true,
			FontPresets:   []string{"motion_athletic", "moto_industrial"},
			RadiusPresets: []string{"sharp", "machined"},
			AllowedSections: map[PageKey][]string{
				PageKeyHome:    append([]string(nil), defaultHomeAllowedSections...),
				PageKeyCatalog: append([]string(nil), defaultCatalogAllowedSections...),
				PageKeyProduct: append([]string(nil), defaultProductAllowedSections...),
			},
		},
	)
	return reg
}

// Lookup returns metadata for key if registered.
func (r *ThemeRegistry) Lookup(key ThemeKey) (ThemeMetadata, bool) {
	if r == nil {
		return ThemeMetadata{}, false
	}
	meta, ok := r.themes[key]
	if !ok {
		return ThemeMetadata{}, false
	}
	return cloneThemeMetadata(meta), true
}

// List returns all registered themes in deterministic order.
func (r *ThemeRegistry) List() []ThemeMetadata {
	if r == nil {
		return nil
	}
	out := make([]ThemeMetadata, 0, len(r.order))
	for _, k := range r.order {
		out = append(out, cloneThemeMetadata(r.themes[k]))
	}
	return out
}

func cloneThemeMetadata(in ThemeMetadata) ThemeMetadata {
	out := in
	out.FontPresets = append([]string(nil), in.FontPresets...)
	out.RadiusPresets = append([]string(nil), in.RadiusPresets...)
	if in.AllowedSections != nil {
		out.AllowedSections = make(map[PageKey][]string, len(in.AllowedSections))
		for pk, list := range in.AllowedSections {
			out.AllowedSections[pk] = append([]string(nil), list...)
		}
	}
	return out
}

// DefaultThemeConfig constructs a valid baseline configuration for themeKey,
// optionally adapting safe fields from legacy store_settings.settings->'public'.
func DefaultThemeConfig(themeKey ThemeKey, storeName string, legacyPublicSettings json.RawMessage) ThemeConfigDocument {
	brandName := strings.TrimSpace(storeName)
	if brandName == "" || len([]rune(brandName)) > maxBrandNameLen {
		if len([]rune(brandName)) > maxBrandNameLen {
			brandName = string([]rune(brandName)[:maxBrandNameLen])
		} else {
			brandName = "Arbah Moto Store"
		}
	}

	if themeKey == ThemeKeyPulse {
		doc := defaultPulseThemeConfig(brandName)
		applyLegacyPublicSettings(&doc, legacyPublicSettings)
		return doc
	}

	if themeKey == ThemeKeyVolt {
		doc := defaultVoltThemeConfig(brandName)
		applyLegacyPublicSettings(&doc, legacyPublicSettings)
		return doc
	}

	if themeKey == ThemeKeyAtelier {
		doc := defaultAtelierThemeConfig(brandName)
		applyLegacyPublicSettings(&doc, legacyPublicSettings)
		return doc
	}

	if themeKey == ThemeKeyMaison {
		doc := defaultMaisonThemeConfig(brandName)
		applyLegacyPublicSettings(&doc, legacyPublicSettings)
		return doc
	}

	if themeKey == ThemeKeyMotion {
		doc := defaultMotionThemeConfig(brandName)
		applyLegacyPublicSettings(&doc, legacyPublicSettings)
		return doc
	}

	fontPreset := "moto_industrial"
	radiusPreset := "machined"
	if themeKey == ThemeKeyAtelier || themeKey == ThemeKeyMaison {
		fontPreset = "editorial"
		radiusPreset = "sharp"
	}

	doc := ThemeConfigDocument{
		GlobalSettings: GlobalSettings{
			Branding: ThemeBranding{
				BrandName:    brandName,
				Tagline:      "OEM & aftermarket components, machines, and workshop essentials.",
				LogoURL:      nil,
				Announcement: nil,
			},
			Tokens: ThemeTokens{
				PalettePreset:  "paddock_light",
				BgCanvas:       "#F4F5F6",
				BgSurface:      "#FFFFFF",
				BgMuted:        "#E8EBEE",
				HeaderBg:       "#14181F",
				TextInk:        "#14181F",
				TextMuted:      "#4A5568",
				BorderHairline: "#D2D7DF",
				AccentPrimary:  "#C83E1D",
				AccentSecond:   "#1E3A5F",
				FontPreset:     fontPreset,
				RadiusPreset:   radiusPreset,
			},
			Header: ThemeHeaderSettings{
				ShowSearch:        true,
				SearchPlaceholder: "Search parts, SKUs, bikes, or brands",
				ShowOrderLookup:   true,
			},
			Footer: ThemeFooterSettings{
				SupportNote:   "Workshop support Mon-Sat · Verified shipping rates at checkout",
				ShowStoreMeta: true,
			},
			SEO: ThemeSEOSettings{
				Title:       truncateRunes(brandName+" — Motorcycles, Parts & Gear", maxSEOTitleLen),
				Description: "Shop active inventory, verified SKUs, and workshop equipment.",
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
							"heading":             truncateRunes(brandName+" — Built for street, track, and workshop", maxHeadingLen),
							"subheading":          "Browse live in-stock machines, service kits, and OEM hardware.",
							"primary_cta_label":   "Shop catalog",
							"primary_cta_href":    "/products",
							"secondary_cta_label": "Track order",
							"secondary_cta_href":  "/orders/lookup",
							"image_url":           nil,
							"image_alt":           "",
							"show_search_bar":     true,
							"highlights":          []any{"Live inventory counts", "Verified SKU lookup", "Server-calculated shipping"},
						},
					},
					{
						ID:      "categories-overview",
						Type:    SectionTypeCategoryGrid,
						Enabled: true,
						Settings: map[string]any{
							"heading":    "Shop by category",
							"subheading": "Navigate active departments and replacement assemblies.",
							"max_items":  6,
							"layout":     "grid",
						},
					},
					{
						ID:      "featured-newest",
						Type:    SectionTypeFeaturedProducts,
						Enabled: true,
						Settings: map[string]any{
							"heading":       "In-stock arrivals",
							"subheading":    "Active inventory ready for dispatch.",
							"filter":        "newest",
							"category_slug": nil,
							"limit":         8,
							"columns":       4,
						},
					},
					{
						ID:      "workshop-guarantees",
						Type:    SectionTypeFeatureStrip,
						Enabled: true,
						Settings: map[string]any{
							"heading": "Workshop standards",
							"items": []any{
								map[string]any{
									"title":       "Verified SKU stock",
									"description": "Every listing tracks real-time inventory availability.",
									"icon":        "gauge",
								},
								map[string]any{
									"title":       "Transparent checkout",
									"description": "Shipping, tax, and discounts are calculated server-side.",
									"icon":        "shield",
								},
								map[string]any{
									"title":       "Parts & vehicle support",
									"description": "Structured specs and clear order tracking after purchase.",
									"icon":        "wrench",
								},
							},
						},
					},
				},
			},
			Catalog: CatalogPageConfig{
				Sections: []PageSection{},
				Settings: CatalogPageSettings{
					GridColumns:       4,
					ShowSKUOnCards:    true,
					ShowStockBadge:    true,
					ShowCategoryPills: true,
				},
			},
			Product: ProductPageConfig{
				Sections: []PageSection{},
				Settings: ProductPageSettings{
					ShowSpecsTable:          true,
					ShowWeight:              true,
					ShowCompatibilityNotice: false,
				},
			},
		},
	}

	applyLegacyPublicSettings(&doc, legacyPublicSettings)
	return doc
}

func applyLegacyPublicSettings(doc *ThemeConfigDocument, raw json.RawMessage) {
	if len(raw) == 0 {
		return
	}
	var legacy map[string]any
	if err := json.Unmarshal(raw, &legacy); err != nil || len(legacy) == 0 {
		return
	}

	branding := legacyMap(legacy, "branding")
	palette := legacyMap(legacy, "palette")
	hero := legacyMap(legacy, "hero")
	promo := legacyMap(legacy, "promo")
	seo := legacyMap(legacy, "seo")

	if v, ok := legacyString(branding["name"], legacy["brand_name"]); ok {
		if clean, err := validateSingleLineText(v, "brand_name", 1, maxBrandNameLen); err == nil {
			doc.GlobalSettings.Branding.BrandName = clean
		}
	}
	if v, ok := legacyString(branding["tagline"], legacy["tagline"]); ok {
		if clean, err := validateSingleLineText(v, "tagline", 1, maxTaglineLen); err == nil {
			doc.GlobalSettings.Branding.Tagline = clean
		}
	}
	if v, ok := legacyString(branding["logo_url"], legacy["logo_url"]); ok {
		if clean, err := ValidateAssetURL(v); err == nil {
			doc.GlobalSettings.Branding.LogoURL = &clean
		}
	}
	if v, ok := legacyString(legacy["announcement"]); ok {
		if clean, err := validateSingleLineText(v, "announcement", 1, maxAnnouncementLen); err == nil {
			doc.GlobalSettings.Branding.Announcement = &clean
		}
	}

	applyHex := func(dst *string, vals ...any) {
		if v, ok := legacyString(vals...); ok {
			if hexColor, err := ValidateHexColor(v); err == nil {
				*dst = hexColor
				doc.GlobalSettings.Tokens.PalettePreset = "custom"
			}
		}
	}
	applyHex(&doc.GlobalSettings.Tokens.BgCanvas, palette["background"], legacy["background_color"])
	applyHex(&doc.GlobalSettings.Tokens.BgSurface, palette["surface"], legacy["surface_color"])
	applyHex(&doc.GlobalSettings.Tokens.BgMuted, palette["muted"], legacy["muted_color"])
	applyHex(&doc.GlobalSettings.Tokens.TextInk, palette["text"], legacy["text_color"])
	applyHex(&doc.GlobalSettings.Tokens.TextMuted, palette["text_muted"], legacy["text_muted_color"])
	applyHex(&doc.GlobalSettings.Tokens.BorderHairline, palette["border"], legacy["border_color"])
	applyHex(&doc.GlobalSettings.Tokens.AccentPrimary, palette["primary"], legacy["primary_color"], legacy["accent_color"])
	applyHex(&doc.GlobalSettings.Tokens.AccentSecond, palette["secondary"], legacy["secondary_color"])

	if v, ok := legacyString(seo["title"]); ok {
		if clean, err := validateSingleLineText(v, "seo.title", 1, maxSEOTitleLen); err == nil {
			doc.GlobalSettings.SEO.Title = clean
		}
	}
	if v, ok := legacyString(seo["description"]); ok {
		if clean, err := validateSingleLineText(v, "seo.description", 1, maxSEODescLen); err == nil {
			doc.GlobalSettings.SEO.Description = clean
		}
	}

	// Adapt hero section if legacy hero fields exist.
	if len(doc.Pages.Home.Sections) > 0 && doc.Pages.Home.Sections[0].Type == SectionTypeHeroShowcase {
		hs := doc.Pages.Home.Sections[0].Settings
		if v, ok := legacyString(hero["title"], legacy["hero_title"]); ok {
			if clean, err := validateSingleLineText(v, "heading", 1, maxHeadingLen); err == nil {
				hs["heading"] = clean
			}
		}
		if v, ok := legacyString(hero["subtitle"], legacy["hero_subtitle"]); ok {
			if clean, err := validateSingleLineText(v, "subheading", 1, maxSubheadingLen); err == nil {
				hs["subheading"] = clean
			}
		}
		if v, ok := legacyString(hero["cta_label"]); ok {
			if clean, err := validateSingleLineText(v, "primary_cta_label", 1, maxCTALabelLen); err == nil {
				hs["primary_cta_label"] = clean
			}
		}
		if v, ok := legacyString(hero["cta_href"]); ok {
			if clean, err := ValidateInternalHref(v); err == nil {
				hs["primary_cta_href"] = clean
			}
		}
		if v, ok := legacyString(hero["image_url"]); ok {
			if clean, err := ValidateAssetURL(v); err == nil {
				hs["image_url"] = clean
			}
		}
	}

	// Append promo banner if legacy promo title is configured.
	if promoTitle, ok := legacyString(promo["title"]); ok {
		if cleanTitle, err := validateSingleLineText(promoTitle, "promo.title", 1, maxHeadingLen); err == nil {
			label := "Store release"
			if v, ok := legacyString(promo["label"]); ok {
				if clean, err := validateSingleLineText(v, "promo.label", 1, maxCTALabelLen); err == nil {
					label = clean
				}
			}
			desc := "Explore active stock and server-verified shipping rates at checkout."
			if v, ok := legacyString(promo["description"]); ok {
				if clean, err := validateMultiLineText(v, "promo.description", 1, maxSubheadingLen); err == nil {
					desc = clean
				}
			}
			ctaLabel := "View all items"
			if v, ok := legacyString(promo["cta_label"]); ok {
				if clean, err := validateSingleLineText(v, "promo.cta_label", 1, maxCTALabelLen); err == nil {
					ctaLabel = clean
				}
			}
			ctaHref := "/products"
			if v, ok := legacyString(promo["cta_href"]); ok {
				if clean, err := ValidateInternalHref(v); err == nil {
					ctaHref = clean
				}
			}
			doc.Pages.Home.Sections = append(doc.Pages.Home.Sections, PageSection{
				ID:      "legacy-promo",
				Type:    SectionTypePromoBanner,
				Enabled: true,
				Settings: map[string]any{
					"label":       label,
					"title":       cleanTitle,
					"description": desc,
					"cta_label":   ctaLabel,
					"cta_href":    ctaHref,
					"tone":        "accent",
				},
			})
		}
	}
}

func legacyMap(m map[string]any, key string) map[string]any {
	raw, ok := m[key]
	if !ok {
		return nil
	}
	sub, ok := raw.(map[string]any)
	if !ok {
		return nil
	}
	return sub
}

func legacyString(candidates ...any) (string, bool) {
	for _, c := range candidates {
		s, ok := c.(string)
		if ok && strings.TrimSpace(s) != "" {
			return s, true
		}
	}
	return "", false
}

func defaultPulseThemeConfig(storeName string) ThemeConfigDocument {
	brandName := strings.TrimSpace(storeName)
	if brandName == "" {
		brandName = "PULSE"
	}
	announcement := "LIMITED DROP — NEW SEASON LIVE NOW"
	return ThemeConfigDocument{
		GlobalSettings: GlobalSettings{
			Branding: ThemeBranding{
				BrandName:    brandName,
				Tagline:      "Fast drops. Fresh silhouettes. Always one step ahead.",
				LogoURL:      nil,
				Announcement: &announcement,
			},
			Tokens: ThemeTokens{
				PalettePreset:  "pulse_acid",
				BgCanvas:       "#FFFFFF",
				BgSurface:      "#FFFFFF",
				BgMuted:        "#F4F4F5",
				HeaderBg:       "#000000",
				TextInk:        "#000000",
				TextMuted:      "#52525B",
				BorderHairline: "#E4E4E7",
				AccentPrimary:  "#D4F500",
				AccentSecond:   "#000000",
				FontPreset:     "pulse_condensed",
				RadiusPreset:   "flat",
			},
			Header: ThemeHeaderSettings{
				ShowSearch:        true,
				SearchPlaceholder: "Search hoodies, jackets, tees, denim",
				ShowOrderLookup:   true,
			},
			Footer: ThemeFooterSettings{
				SupportNote:   "Worldwide-ready dispatch · Verified shipping & returns policy at checkout",
				ShowStoreMeta: true,
			},
			SEO: ThemeSEOSettings{
				Title:       truncateRunes(brandName+" — Streetwear & Seasonal Drops", maxSEOTitleLen),
				Description: "Shop limited-run outerwear, hoodies, denim, and contemporary streetwear.",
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
							"heading":             "OWN THE NOW",
							"subheading":          "Fast drops. Fresh looks. Always one step ahead.",
							"primary_cta_label":   "Shop the drop",
							"primary_cta_href":    "/products",
							"secondary_cta_label": "Explore collections",
							"secondary_cta_href":  "/products?sort=newest",
							"image_url":           nil,
							"image_alt":           "Streetwear model in outerwear and sunglasses",
							"show_search_bar":     false,
							"highlights":          []any{"Y2K revival", "Baggy fits", "Tech wear"},
						},
					},
					{
						ID:      "drop-banner",
						Type:    SectionTypePromoBanner,
						Enabled: true,
						Settings: map[string]any{
							"label":       "Limited drop",
							"title":       "CITY REBELS",
							"description": "Oversized. Bold. Unapologetic. Small-batch outerwear and heavyweight essentials.",
							"cta_label":   "Shop now",
							"cta_href":    "/products?sort=newest",
							"tone":        "accent",
						},
					},
					{
						ID:      "trend-collections",
						Type:    SectionTypeCategoryGrid,
						Enabled: true,
						Settings: map[string]any{
							"heading":    "Trend collections",
							"subheading": "Curated edits across outerwear, fleece, denim, and daily uniforms.",
							"max_items":  5,
							"layout":     "rail",
						},
					},
					{
						ID:      "trend-forecast",
						Type:    SectionTypeFeaturedProducts,
						Enabled: true,
						Settings: map[string]any{
							"heading":       "Trend forecast",
							"subheading":    "Standout arrivals from the latest release.",
							"filter":        "newest",
							"category_slug": nil,
							"limit":         8,
							"columns":       4,
						},
					},
					{
						ID:      "community-lookbook",
						Type:    SectionTypeBrandStory,
						Enabled: true,
						Settings: map[string]any{
							"heading":   "#" + strings.ToUpper(strings.ReplaceAll(truncateRunes(brandName, 16), " ", "")) + "FIT",
							"body":      "See how our community styles oversized outerwear, relaxed denim, and heavyweight layers from the latest drops.",
							"image_url": nil,
							"image_alt": "Urban streetwear lookbook outfits",
							"callouts": []any{
								map[string]any{"label": "Silhouette", "value": "Oversized"},
								map[string]any{"label": "Drops", "value": "Small batch"},
							},
						},
					},
					{
						ID:      "store-standards",
						Type:    SectionTypeFeatureStrip,
						Enabled: true,
						Settings: map[string]any{
							"heading": "Why shop with us",
							"items": []any{
								map[string]any{
									"title":       "Limited editions",
									"description": "Curated styles in focused seasonal runs.",
									"icon":        "check",
								},
								map[string]any{
									"title":       "Fast shipping",
									"description": "Transparent rates calculated at checkout.",
									"icon":        "truck",
								},
								map[string]any{
									"title":       "Easy returns",
									"description": "Clear exchange guidance on every order.",
									"icon":        "gauge",
								},
								map[string]any{
									"title":       "Secure checkout",
									"description": "Verified order tracking from cart to door.",
									"icon":        "shield",
								},
							},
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
	}
}

func defaultVoltThemeConfig(brandName string) ThemeConfigDocument {
	heroImg := "/images/starter/volt-hero.webp"
	return ThemeConfigDocument{
		GlobalSettings: GlobalSettings{
			Branding: ThemeBranding{
				BrandName:    brandName,
				Tagline:      "Smart devices, precision audio, and everyday tech essentials.",
				LogoURL:      nil,
				Announcement: strPtr("Free shipping information & transparent COD totals at checkout"),
			},
			Tokens: ThemeTokens{
				PalettePreset:  "volt_electric",
				BgCanvas:       "#FFFFFF",
				BgSurface:      "#FFFFFF",
				BgMuted:        "#F5F4FA",
				HeaderBg:       "#FFFFFF",
				TextInk:        "#0A0A14",
				TextMuted:      "#5B5B73",
				BorderHairline: "#E6E6F0",
				AccentPrimary:  "#5B2EFF",
				AccentSecond:   "#0A0A14",
				FontPreset:     "volt_geometric",
				RadiusPreset:   "rounded",
			},
			Header: ThemeHeaderSettings{
				ShowSearch:        true,
				SearchPlaceholder: "Search phones, laptops, audio, accessories...",
				ShowOrderLookup:   true,
			},
			Footer: ThemeFooterSettings{
				SupportNote:   "Genuine specifications · Transparent shipping rates at checkout",
				ShowStoreMeta: true,
			},
			SEO: ThemeSEOSettings{
				Title:       truncateRunes(brandName+" — Electronics & Smart Devices", maxSEOTitleLen),
				Description: "Discover smartphones, laptops, precision audio, cameras, and everyday electronics.",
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
							"heading":             "Future Technology Today.",
							"subheading":          "Explore the latest smart devices, studio audio, and everyday essentials.",
							"primary_cta_label":   "Shop Now",
							"primary_cta_href":    "/products",
							"secondary_cta_label": "Track Order",
							"secondary_cta_href":  "/orders/lookup",
							"image_url":           heroImg,
							"image_alt":           "Modern flagship electronics arranged in a dark violet studio",
							"show_search_bar":     false,
							"highlights":          []any{"Verified specs", "Live stock", "Order tracking"},
						},
					},
					{
						ID:      "categories-overview",
						Type:    SectionTypeCategoryGrid,
						Enabled: true,
						Settings: map[string]any{
							"heading":    "Featured Collections",
							"subheading": "Browse active departments across phones, computing, audio, and gear.",
							"max_items":  8,
							"layout":     "grid",
						},
					},
					{
						ID:      "spotlight-banner",
						Type:    SectionTypePromoBanner,
						Enabled: true,
						Settings: map[string]any{
							"label":       "Limited time",
							"title":       "Engineered for Performance.",
							"description": "Power through work, gaming, and daily listening with curated hardware.",
							"cta_label":   "Explore Deals",
							"cta_href":    "/products?sort=newest",
							"tone":        "accent",
						},
					},
					{
						ID:      "featured-newest",
						Type:    SectionTypeFeaturedProducts,
						Enabled: true,
						Settings: map[string]any{
							"heading":       "New Arrivals",
							"subheading":    "Recently added devices and accessories ready to order.",
							"filter":        "newest",
							"category_slug": nil,
							"limit":         8,
							"columns":       4,
						},
					},
					{
						ID:      "store-standards",
						Type:    SectionTypeFeatureStrip,
						Enabled: true,
						Settings: map[string]any{
							"heading": "Why shop with us",
							"items": []any{
								map[string]any{
									"title":       "Secure Checkout",
									"description": "Server-calculated totals before you confirm.",
									"icon":        "shield",
								},
								map[string]any{
									"title":       "Fast Delivery",
									"description": "Tracked delivery across every region.",
									"icon":        "truck",
								},
								map[string]any{
									"title":       "Clear Specs",
									"description": "Detailed model info and live stock status.",
									"icon":        "gauge",
								},
								map[string]any{
									"title":       "Easy Tracking",
									"description": "Check order updates anytime with your reference.",
									"icon":        "check",
								},
							},
						},
					},
					{
						ID:      "brand-story",
						Type:    SectionTypeBrandStory,
						Enabled: true,
						Settings: map[string]any{
							"heading":   "Built for clarity.",
							"body":      "Every product listing displays verified specifications, real availability, and transparent cash-on-delivery totals before you order.",
							"image_url": nil,
							"image_alt": "",
							"callouts": []any{
								map[string]any{"label": "Catalog", "value": "Curated tech"},
								map[string]any{"label": "Stock", "value": "Live inventory"},
								map[string]any{"label": "Checkout", "value": "Transparent COD"},
							},
						},
					},
				},
			},
			Catalog: CatalogPageConfig{
				Sections: []PageSection{},
				Settings: CatalogPageSettings{
					GridColumns:       4,
					ShowSKUOnCards:    true,
					ShowStockBadge:    true,
					ShowCategoryPills: true,
				},
			},
			Product: ProductPageConfig{
				Sections: []PageSection{},
				Settings: ProductPageSettings{
					ShowSpecsTable:          true,
					ShowWeight:              true,
					ShowCompatibilityNotice: false,
				},
			},
		},
		Translations: map[string]ThemeLocaleTranslation{
			"fr": {
				GlobalSettings: &ThemeGlobalCopyTranslation{
					Tagline:           "Appareils connectés, audio haute précision et essentiels high-tech.",
					Announcement:      "Livraison suivie et paiement à la livraison transparent",
					SearchPlaceholder: "Rechercher téléphones, PC, audio, accessoires...",
					SupportNote:       "Caractéristiques vérifiées · Frais de livraison calculés au paiement",
				},
				Sections: map[string]ThemeSectionCopyPatch{
					"hero-main": {
						Heading:           "La technologie d’aujourd’hui.",
						Subheading:        "Découvrez les derniers appareils connectés, l’audio studio et nos essentiels tech.",
						PrimaryCTALabel:   "Découvrir",
						SecondaryCTALabel: "Suivre ma commande",
						ImageAlt:          "Appareils électroniques dans un studio sombre violet",
						Highlights:        []string{"Fiches vérifiées", "Stock en direct", "Suivi simple"},
					},
					"categories-overview": {
						Heading:    "Collections phares",
						Subheading: "Parcourez nos rayons téléphonie, informatique, audio et accessoires.",
					},
					"spotlight-banner": {
						Label:       "À la une",
						Title:       "Conçu pour la performance.",
						Description: "Équipez-vous pour le travail, le gaming et l’écoute au quotidien.",
						CTALabel:    "Voir la sélection",
					},
					"featured-newest": {
						Heading:    "Nouveautés",
						Subheading: "Appareils et accessoires récemment ajoutés.",
					},
					"store-standards": {
						Heading: "Nos engagements",
						Items: []ThemeFeatureItemPatch{
							{Title: "Paiement sécurisé", Description: "Total calculé côté serveur avant confirmation."},
							{Title: "Livraison rapide", Description: "Expédition suivie dans toute la région."},
							{Title: "Fiches claires", Description: "Spécifications détaillées et stock réel."},
							{Title: "Suivi facile", Description: "Consultez votre commande grâce à votre référence."},
						},
					},
					"brand-story": {
						Heading: "Pensé pour la clarté.",
						Body:    "Chaque fiche présente des spécifications vérifiées, un stock réel et des frais transparents.",
						Callouts: []ThemeCalloutPatch{
							{Label: "Catalogue", Value: "Tech sélectionnée"},
							{Label: "Stock", Value: "Temps réel"},
							{Label: "Paiement", Value: "À la livraison"},
						},
					},
				},
			},
			"ar": {
				GlobalSettings: &ThemeGlobalCopyTranslation{
					Tagline:           "أجهزة ذكية وصوتيات عالية الدقة وإلكترونيات عملية يومية.",
					Announcement:      "توصيل متتبّع والدفع عند الاستلام بكل شفافية",
					SearchPlaceholder: "ابحث عن الهواتف، الحواسيب، الصوتيات، الإكسسوارات...",
					SupportNote:       "مواصفات واضحة · تكلفة التوصيل محسوبة بدقة عند إتمام الطلب",
				},
				Sections: map[string]ThemeSectionCopyPatch{
					"hero-main": {
						Heading:           "تكنولوجيا المستقبل اليوم.",
						Subheading:        "اكتشف أحدث الأجهزة الذكية والصوتيات الاحترافية وأساسيات التقنية.",
						PrimaryCTALabel:   "تسوّق الآن",
						SecondaryCTALabel: "تتبّع الطلب",
						ImageAlt:          "أجهزة إلكترونية حديثة في استوديو داكن بإضاءة بنفسجية",
						Highlights:        []string{"مواصفات دقيقة", "مخزون مباشر", "تتبّع الطلب"},
					},
					"categories-overview": {
						Heading:    "مجموعات مختارة",
						Subheading: "تصفّح الأقسام النشطة في الهواتف والحواسيب والصوتيات والإكسسوارات.",
					},
					"spotlight-banner": {
						Label:       "مختارات مميزة",
						Title:       "أداء متقدّم لكل يوم.",
						Description: "تجهيزات عملية للعمل والألعاب والاستماع اليومي.",
						CTALabel:    "استكشف العروض",
					},
					"featured-newest": {
						Heading:    "أحدث الإصدارات",
						Subheading: "أجهزة وإكسسوارات مضافة حديثًا وجاهزة للطلب.",
					},
					"store-standards": {
						Heading: "لماذا تتسوّق معنا",
						Items: []ThemeFeatureItemPatch{
							{Title: "طلب آمن", Description: "تُحسب التكلفة بدقة قبل تأكيد الطلب."},
							{Title: "توصيل سريع", Description: "توصيل متتبّع إلى جميع المناطق."},
							{Title: "مواصفات واضحة", Description: "تفاصيل دقيقة وحالة مخزون محدّثة."},
							{Title: "تتبّع سهل", Description: "تابع طلبك في أي وقت برمز المرجع."},
						},
					},
					"brand-story": {
						Heading: "وضوح في كل تفصيل.",
						Body:    "يعرض كل منتج مواصفات موثوقة وحالة توفر فعلية وتكلفة دفع عند الاستلام واضحة.",
						Callouts: []ThemeCalloutPatch{
							{Label: "الكتالوج", Value: "تقنية منتقاة"},
							{Label: "المخزون", Value: "مباشر ودقيق"},
							{Label: "الدفع", Value: "عند الاستلام"},
						},
					},
				},
			},
		},
	}
}

func defaultAtelierThemeConfig(brandName string) ThemeConfigDocument {
	heroImg := "/images/starter/beauty-hero.webp"
	return ThemeConfigDocument{
		GlobalSettings: GlobalSettings{
			Branding: ThemeBranding{
				BrandName:    brandName,
				Tagline:      "Skincare, makeup, and daily self-care curated with intention.",
				LogoURL:      nil,
				Announcement: nil,
			},
			Tokens: ThemeTokens{
				PalettePreset:  "atelier_blush",
				BgCanvas:       "#FDF8F9",
				BgSurface:      "#FFFFFF",
				BgMuted:        "#FCECF1",
				HeaderBg:       "#FFFFFF",
				TextInk:        "#2D1C22",
				TextMuted:      "#6E5860",
				BorderHairline: "#F2DEE4",
				AccentPrimary:  "#D94B72",
				AccentSecond:   "#58323E",
				FontPreset:     "atelier_serif",
				RadiusPreset:   "rounded",
			},
			Header: ThemeHeaderSettings{
				ShowSearch:        true,
				SearchPlaceholder: "Search skincare, makeup, haircare...",
				ShowOrderLookup:   true,
			},
			Footer: ThemeFooterSettings{
				SupportNote:   "Authentic products · Transparent COD totals at checkout",
				ShowStoreMeta: true,
			},
			SEO: ThemeSEOSettings{
				Title:       truncateRunes(brandName+" — Beauty & Skincare", maxSEOTitleLen),
				Description: "Discover skincare, makeup, fragrance, and everyday self-care essentials.",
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
							"heading":             "Real Beauty, Brighter You",
							"subheading":          "Skincare. Makeup. Self-care. All in one serene place.",
							"primary_cta_label":   "Shop the Glow",
							"primary_cta_href":    "/products",
							"secondary_cta_label": "Track Order",
							"secondary_cta_href":  "/orders/lookup",
							"image_url":           heroImg,
							"image_alt":           "Radiant natural skincare beauty editorial portrait",
							"show_search_bar":     false,
							"highlights":          []any{"100% Original", "Clear Details", "Fast Delivery"},
						},
					},
					{
						ID:      "categories-overview",
						Type:    SectionTypeCategoryGrid,
						Enabled: true,
						Settings: map[string]any{
							"heading":    "Shop by Routine",
							"subheading": "Explore skincare, makeup, haircare, and fragrance.",
							"max_items":  7,
							"layout":     "grid",
						},
					},
					{
						ID:      "spotlight-banner",
						Type:    SectionTypePromoBanner,
						Enabled: true,
						Settings: map[string]any{
							"label":       "Curated Care",
							"title":       "Beauty Begins With You",
							"description": "Radiant skin. Calm rituals. Thoughtfully chosen formulas.",
							"cta_label":   "Shop Now",
							"cta_href":    "/products?sort=newest",
							"tone":        "accent",
						},
					},
					{
						ID:      "featured-newest",
						Type:    SectionTypeFeaturedProducts,
						Enabled: true,
						Settings: map[string]any{
							"heading":       "Best Sellers",
							"subheading":    "Everyday beauty favorites ready to order.",
							"filter":        "newest",
							"category_slug": nil,
							"limit":         8,
							"columns":       4,
						},
					},
					{
						ID:      "store-standards",
						Type:    SectionTypeFeatureStrip,
						Enabled: true,
						Settings: map[string]any{
							"heading": "Why shop with us",
							"items": []any{
								map[string]any{
									"title":       "Fast Delivery",
									"description": "Tracked delivery across every region.",
									"icon":        "truck",
								},
								map[string]any{
									"title":       "100% Authentic",
									"description": "Clear product details and verified stock.",
									"icon":        "shield",
								},
								map[string]any{
									"title":       "Easy Returns",
									"description": "Simple order support from cart to door.",
									"icon":        "gauge",
								},
								map[string]any{
									"title":       "Secure Checkout",
									"description": "Transparent cash-on-delivery totals.",
									"icon":        "check",
								},
							},
						},
					},
					{
						ID:      "brand-story",
						Type:    SectionTypeBrandStory,
						Enabled: true,
						Settings: map[string]any{
							"heading":   "Small Cart, Big Confidence",
							"body":      "Treat yourself to honest ingredients, calm routines, and transparent pricing before every order.",
							"image_url": nil,
							"image_alt": "",
							"callouts": []any{
								map[string]any{"label": "Ritual", "value": "Daily glow"},
								map[string]any{"label": "Checkout", "value": "Transparent COD"},
							},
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
					ShowWeight:              true,
					ShowCompatibilityNotice: false,
				},
			},
		},
		Translations: map[string]ThemeLocaleTranslation{
			"fr": {
				GlobalSettings: &ThemeGlobalCopyTranslation{
					Tagline:           "Soins visage, maquillage et rituels beauté choisis avec soin.",
					SearchPlaceholder: "Rechercher soins, maquillage, cheveux...",
					SupportNote:       "Produits authentiques · Livraison et paiement transparents",
				},
				Sections: map[string]ThemeSectionCopyPatch{
					"hero-main": {
						Heading:           "La beauté au naturel",
						Subheading:        "Soins. Maquillage. Bien-être. Tout au même endroit.",
						PrimaryCTALabel:   "Découvrir",
						SecondaryCTALabel: "Suivre ma commande",
						ImageAlt:          "Portrait éditorial beauté naturelle",
						Highlights:        []string{"Authentique", "Fiches claires", "Livraison rapide"},
					},
					"categories-overview": {
						Heading:    "Parcourir par routine",
						Subheading: "Explorez soins, maquillage, cheveux et parfums.",
					},
					"spotlight-banner": {
						Label:       "Sélection soin",
						Title:       "La beauté commence par vous",
						Description: "Une peau lumineuse et des rituels tout en douceur.",
						CTALabel:    "Voir la sélection",
					},
					"featured-newest": {
						Heading:    "Les essentiels",
						Subheading: "Nos soins et favoris beauté prêts à commander.",
					},
					"store-standards": {
						Heading: "Nos engagements",
						Items: []ThemeFeatureItemPatch{
							{Title: "Livraison rapide", Description: "Expédition suivie dans toute la région."},
							{Title: "100% authentique", Description: "Fiches détaillées et stock vérifié."},
							{Title: "Retours simples", Description: "Accompagnement clair sur chaque commande."},
							{Title: "Paiement sécurisé", Description: "Total transparent à la livraison."},
						},
					},
					"brand-story": {
						Heading: "Petit panier, grande confiance",
						Body:    "Des essentiels choisis avec exigence, des fiches claires et un paiement transparent.",
						Callouts: []ThemeCalloutPatch{
							{Label: "Rituel", Value: "Éclat quotidien"},
							{Label: "Paiement", Value: "À la livraison"},
						},
					},
				},
			},
			"ar": {
				GlobalSettings: &ThemeGlobalCopyTranslation{
					Tagline:           "عناية بالبشرة ومكياج وروتين جمال يومي مختار بعناية.",
					SearchPlaceholder: "ابحثي عن العناية بالبشرة، المكياج، الشعر...",
					SupportNote:       "منتجات أصلية · تكلفة التوصيل واضحة عند إتمام الطلب",
				},
				Sections: map[string]ThemeSectionCopyPatch{
					"hero-main": {
						Heading:           "جمال طبيعي وإشراقة يومية",
						Subheading:        "عناية بالبشرة. مكياج. عطور. كل ما تحتاجينه في مكان واحد.",
						PrimaryCTALabel:   "تسوّقي الآن",
						SecondaryCTALabel: "تتبّع الطلب",
						ImageAlt:          "صورة تحريرية لجمال طبيعي وإشراقة ناعمة",
						Highlights:        []string{"أصلي 100%", "معلومات واضحة", "توصيل سريع"},
					},
					"categories-overview": {
						Heading:    "تسوّقي حسب الروتين",
						Subheading: "استكشفي العناية بالبشرة والمكياج والشعر والعطور.",
					},
					"spotlight-banner": {
						Label:       "عناية مختارة",
						Title:       "الجمال يبدأ بكِ",
						Description: "إشراقة هادئة وروتين يومي متوازن.",
						CTALabel:    "اكتشفي المجموعة",
					},
					"featured-newest": {
						Heading:    "الأكثر طلبًا",
						Subheading: "مستحضرات العناية والجمال الجاهزة للطلب.",
					},
					"store-standards": {
						Heading: "لماذا تتسوّقين معنا",
						Items: []ThemeFeatureItemPatch{
							{Title: "توصيل سريع", Description: "توصيل متتبّع إلى جميع المناطق."},
							{Title: "أصلي 100%", Description: "تفاصيل واضحة ومخزون موثّق."},
							{Title: "استبدال سهل", Description: "دعم واضح في كل خطوة."},
							{Title: "دفع آمن", Description: "تكلفة شفافة عند الاستلام."},
						},
					},
					"brand-story": {
						Heading: "سلة صغيرة، ثقة كبيرة",
						Body:    "دلّلي نفسك باختيارات واضحة وأسعار شفافة وتجربة طلب مريحة.",
						Callouts: []ThemeCalloutPatch{
							{Label: "الروتين", Value: "إشراقة يومية"},
							{Label: "الدفع", Value: "عند الاستلام"},
						},
					},
				},
			},
		},
	}
}

func defaultMaisonThemeConfig(brandName string) ThemeConfigDocument {
	heroImg := "/images/starter/home-hero.webp"
	return ThemeConfigDocument{
		GlobalSettings: GlobalSettings{
			Branding: ThemeBranding{
				BrandName:    brandName,
				Tagline:      "Thoughtfully crafted furniture for calmer, warmer living spaces.",
				LogoURL:      nil,
				Announcement: strPtr("Natural materials · Tracked delivery & transparent COD totals"),
			},
			Tokens: ThemeTokens{
				PalettePreset:  "maison_nordic",
				BgCanvas:       "#FAF8F4",
				BgSurface:      "#FFFFFF",
				BgMuted:        "#EFE9DF",
				HeaderBg:       "#FFFFFF",
				TextInk:        "#24201B",
				TextMuted:      "#6E655A",
				BorderHairline: "#E6DDD0",
				AccentPrimary:  "#7C5A3E",
				AccentSecond:   "#3E463B",
				FontPreset:     "maison_sans",
				RadiusPreset:   "soft",
			},
			Header: ThemeHeaderSettings{
				ShowSearch:        true,
				SearchPlaceholder: "Search sofas, chairs, tables, lighting...",
				ShowOrderLookup:   true,
			},
			Footer: ThemeFooterSettings{
				SupportNote:   "Timeless craft · Shipping calculated clearly at checkout",
				ShowStoreMeta: true,
			},
			SEO: ThemeSEOSettings{
				Title:       truncateRunes(brandName+" — Furniture & Home Living", maxSEOTitleLen),
				Description: "Discover sofas, dining tables, chairs, lighting, and warm essentials for your home.",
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
							"heading":             "Furniture for a Kinder, Calmer Home",
							"subheading":          "Thoughtfully designed pieces that bring comfort, warm materials, and quiet clarity into your space.",
							"primary_cta_label":   "Shop Now",
							"primary_cta_href":    "/products",
							"secondary_cta_label": "Track Order",
							"secondary_cta_href":  "/orders/lookup",
							"image_url":           heroImg,
							"image_alt":           "Sunlit Scandinavian living room with oatmeal linen sofa and solid oak table",
							"show_search_bar":     false,
							"highlights":          []any{"Natural Materials", "Clear Dimensions", "Tracked Delivery"},
						},
					},
					{
						ID:      "store-standards",
						Type:    SectionTypeFeatureStrip,
						Enabled: true,
						Settings: map[string]any{
							"heading": "Our Standards",
							"items": []any{
								map[string]any{"title": "Thoughtful Materials", "description": "Selected wood, linen, and lasting finishes.", "icon": "check"},
								map[string]any{"title": "Tracked Delivery", "description": "Reliable shipping calculated at checkout.", "icon": "truck"},
								map[string]any{"title": "Easy Returns", "description": "Clear support across every order.", "icon": "gauge"},
								map[string]any{"title": "Secure Checkout", "description": "Transparent cash-on-delivery totals.", "icon": "shield"},
							},
						},
					},
					{
						ID:      "categories-overview",
						Type:    SectionTypeCategoryGrid,
						Enabled: true,
						Settings: map[string]any{
							"heading":    "Find Furniture for Every Space",
							"subheading": "Browse active rooms and interior collections.",
							"max_items":  8,
							"layout":     "grid",
						},
					},
					{
						ID:      "spotlight-banner",
						Type:    SectionTypePromoBanner,
						Enabled: true,
						Settings: map[string]any{
							"label":       "Featured Collection",
							"title":       "Modern Living Room Collection",
							"description": "Sofas, coffee tables, and calm textures designed for everyday life.",
							"cta_label":   "Explore",
							"cta_href":    "/products",
							"tone":        "accent",
						},
					},
					{
						ID:      "featured-newest",
						Type:    SectionTypeFeaturedProducts,
						Enabled: true,
						Settings: map[string]any{
							"heading":       "Our Most Loved Furniture",
							"subheading":    "Timeless silhouettes crafted to anchor every room.",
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
							"heading":   "Timeless Design for Modern Life",
							"body":      "We focus on honest proportions, warm tactile materials, and functional pieces designed to age gracefully in real homes.",
							"image_url": nil,
							"image_alt": "",
							"callouts": []any{
								map[string]any{"label": "Materials", "value": "Natural oak & linen"},
								map[string]any{"label": "Craft", "value": "Built to last"},
								map[string]any{"label": "Checkout", "value": "Transparent COD"},
							},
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
					ShowWeight:              true,
					ShowCompatibilityNotice: false,
				},
			},
		},
		Translations: map[string]ThemeLocaleTranslation{
			"fr": {
				GlobalSettings: &ThemeGlobalCopyTranslation{
					Tagline:           "Mobilier intemporel pensé pour des intérieurs chaleureux et apaisants.",
					Announcement:      "Matières naturelles · Livraison suivie et paiement transparent",
					SearchPlaceholder: "Rechercher canapés, chaises, tables, luminaires...",
					SupportNote:       "Savoir-faire durable · Frais de livraison calculés au paiement",
				},
				Sections: map[string]ThemeSectionCopyPatch{
					"hero-main": {
						Heading:           "Du mobilier pour un intérieur apaisant",
						Subheading:        "Des pièces pensées pour conjuguer confort, matières naturelles et lignes épurées.",
						PrimaryCTALabel:   "Découvrir",
						SecondaryCTALabel: "Suivre ma commande",
						ImageAlt:          "Salon scandinave lumineux avec canapé en lin et table en chêne",
						Highlights:        []string{"Matières naturelles", "Dimensions claires", "Livraison suivie"},
					},
					"store-standards": {
						Heading: "Nos engagements",
						Items: []ThemeFeatureItemPatch{
							{Title: "Matières choisies", Description: "Bois, lin et finitions durables."},
							{Title: "Livraison suivie", Description: "Expédition fiable calculée au panier."},
							{Title: "Retours simples", Description: "Accompagnement clair sur chaque commande."},
							{Title: "Paiement sécurisé", Description: "Total transparent à la livraison."},
						},
					},
					"categories-overview": {
						Heading:    "Du mobilier pour chaque espace",
						Subheading: "Parcourez nos collections par pièce.",
					},
					"spotlight-banner": {
						Label:       "Collection phare",
						Title:       "Collection Salon Moderne",
						Description: "Canapés, tables basses et textures douces pour le quotidien.",
						CTALabel:    "Explorer",
					},
					"featured-newest": {
						Heading:    "Nos pièces favorites",
						Subheading: "Des silhouettes intemporelles pour structurer votre intérieur.",
					},
					"brand-story": {
						Heading: "Un design intemporel pour la vie moderne",
						Body:    "Des proportions justes, des matières chaleureuses et des pièces conçues pour durer.",
						Callouts: []ThemeCalloutPatch{
							{Label: "Matières", Value: "Chêne & lin naturel"},
							{Label: "Finition", Value: "Fait pour durer"},
							{Label: "Paiement", Value: "À la livraison"},
						},
					},
				},
			},
			"ar": {
				GlobalSettings: &ThemeGlobalCopyTranslation{
					Tagline:           "أثاث عصري دافئ مصمم لمساحات منزلية هادئة ومريحة.",
					Announcement:      "خامات طبيعية · توصيل متتبّع ودفع شفاف عند الاستلام",
					SearchPlaceholder: "ابحث عن الأرائك، الكراسي، الطاولات، الإضاءة...",
					SupportNote:       "جودة تدوم · تكلفة التوصيل موضّحة عند إتمام الطلب",
				},
				Sections: map[string]ThemeSectionCopyPatch{
					"hero-main": {
						Heading:           "أثاث لمنزل أكثر هدوءًا ودفئًا",
						Subheading:        "قطع مصممة بعناية لتجمع بين الراحة والخامات الطبيعية والخطوط البسيطة.",
						PrimaryCTALabel:   "تسوّق الآن",
						SecondaryCTALabel: "تتبّع الطلب",
						ImageAlt:          "غرفة معيشة إسكندنافية مشرقة بأريكة كتان وطاولة خشب بلوط",
						Highlights:        []string{"خامات طبيعية", "أبعاد واضحة", "توصيل متتبّع"},
					},
					"store-standards": {
						Heading: "معاييرنا",
						Items: []ThemeFeatureItemPatch{
							{Title: "خامات طبيعية", Description: "خشب وكتان وتشطيبات متينة."},
							{Title: "توصيل متتبّع", Description: "شحن موثوق يُحسب عند إتمام الطلب."},
							{Title: "استبدال سهل", Description: "دعم واضح في كل خطوة."},
							{Title: "دفع آمن", Description: "تكلفة شفافة عند الاستلام."},
						},
					},
					"categories-overview": {
						Heading:    "أثاث يناسب كل مساحة",
						Subheading: "تصفّح المجموعات المتوفرة حسب الغرفة.",
					},
					"spotlight-banner": {
						Label:       "مجموعة مميزة",
						Title:       "مجموعة غرفة المعيشة العصرية",
						Description: "أرائك وطاولات قهوة وتفاصيل هادئة للحياة اليومية.",
						CTALabel:    "استكشف",
					},
					"featured-newest": {
						Heading:    "أكثر القطع طلبًا",
						Subheading: "تصاميم خالدة تمنح كل غرفة طابعها الخاص.",
					},
					"brand-story": {
						Heading: "تصميم خالد لحياة عصرية",
						Body:    "نركز على التوازن والبساطة والخامات الطبيعية لصنع قطع تعيش معك طويلاً.",
						Callouts: []ThemeCalloutPatch{
							{Label: "الخامات", Value: "بلوط وكتان طبيعي"},
							{Label: "الجودة", Value: "مصمّم ليدوم"},
							{Label: "الدفع", Value: "عند الاستلام"},
						},
					},
				},
			},
		},
	}
}

func defaultMotionThemeConfig(brandName string) ThemeConfigDocument {
	return ThemeConfigDocument{
		GlobalSettings: GlobalSettings{
			Branding: ThemeBranding{
				BrandName:    brandName,
				Tagline:      "Performance gym equipment, free weights, and training gear built to last.",
				LogoURL:      nil,
				Announcement: strPtr("Built for athletes · Tracked delivery & transparent COD checkout"),
			},
			Tokens: ThemeTokens{
				PalettePreset:  "motion_volt",
				BgCanvas:       "#FFFFFF",
				BgSurface:      "#FFFFFF",
				BgMuted:        "#F3F5F7",
				HeaderBg:       "#0D1014",
				TextInk:        "#0D1014",
				TextMuted:      "#4B5563",
				BorderHairline: "#E2E8F0",
				AccentPrimary:  "#C7F000",
				AccentSecond:   "#0D1014",
				FontPreset:     "motion_athletic",
				RadiusPreset:   "sharp",
			},
			Header: ThemeHeaderSettings{
				ShowSearch:        true,
				SearchPlaceholder: "Search dumbbells, kettlebells, racks, gear...",
				ShowOrderLookup:   true,
			},
			Footer: ThemeFooterSettings{
				SupportNote:   "Heavy-duty specifications · Shipping calculated clearly at checkout",
				ShowStoreMeta: true,
			},
			SEO: ThemeSEOSettings{
				Title:       truncateRunes(brandName+" — Gym Equipment & Athletic Gear", maxSEOTitleLen),
				Description: "Shop strength equipment, cardio machines, conditioning tools, and training accessories.",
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
							"heading":             "UNLEASH YOUR POWER",
							"subheading":          "Heavy-duty gear. Real performance. Built for athletes who train hard every day.",
							"primary_cta_label":   "Shop Now",
							"primary_cta_href":    "/products",
							"secondary_cta_label": "Explore Collections",
							"secondary_cta_href":  "/products?sort=newest",
							"image_url":           nil,
							"image_alt":           "Dark athletic strength training studio",
							"show_search_bar":     false,
							"highlights":          []any{"Top Quality", "Live Inventory", "Fast Delivery"},
						},
					},
					{
						ID:      "categories-overview",
						Type:    SectionTypeCategoryGrid,
						Enabled: true,
						Settings: map[string]any{
							"heading":    "Browse by Category",
							"subheading": "Navigate strength, cardio, recovery, and conditioning gear.",
							"max_items":  8,
							"layout":     "grid",
						},
					},
					{
						ID:      "featured-newest",
						Type:    SectionTypeFeaturedProducts,
						Enabled: true,
						Settings: map[string]any{
							"heading":       "Featured Equipment",
							"subheading":    "Commercial-grade tools ready for your training space.",
							"filter":        "newest",
							"category_slug": nil,
							"limit":         8,
							"columns":       4,
						},
					},
					{
						ID:      "spotlight-banner",
						Type:    SectionTypePromoBanner,
						Enabled: true,
						Settings: map[string]any{
							"label":       "Best Value",
							"title":       "Build Your Home Gym",
							"description": "Everything you need for strength, conditioning, and daily mobility.",
							"cta_label":   "Shop Equipment",
							"cta_href":    "/products",
							"tone":        "accent",
						},
					},
					{
						ID:      "brand-story",
						Type:    SectionTypeBrandStory,
						Enabled: true,
						Settings: map[string]any{
							"heading":   "TRAIN HARD. STAY FOCUSED. BE YOUR BEST.",
							"body":      "Every listing shows accurate specs, live stock availability, and transparent cash-on-delivery totals before you confirm.",
							"image_url": nil,
							"image_alt": "",
							"callouts": []any{
								map[string]any{"label": "Specs", "value": "Weight & grade listed"},
								map[string]any{"label": "Stock", "value": "Live inventory"},
								map[string]any{"label": "Delivery", "value": "Tracked shipping"},
							},
						},
					},
					{
						ID:      "store-standards",
						Type:    SectionTypeFeatureStrip,
						Enabled: true,
						Settings: map[string]any{
							"heading": "Why Shop With Us",
							"items": []any{
								map[string]any{"title": "Fast Delivery", "description": "Tracked dispatch to every region.", "icon": "truck"},
								map[string]any{"title": "Secure Checkout", "description": "Server-calculated totals every time.", "icon": "shield"},
								map[string]any{"title": "Easy Returns", "description": "Clear support across every order.", "icon": "gauge"},
								map[string]any{"title": "Quality Guarantee", "description": "Durable gear built for daily training.", "icon": "check"},
							},
						},
					},
				},
			},
			Catalog: CatalogPageConfig{
				Sections: []PageSection{},
				Settings: CatalogPageSettings{
					GridColumns:       4,
					ShowSKUOnCards:    true,
					ShowStockBadge:    true,
					ShowCategoryPills: true,
				},
			},
			Product: ProductPageConfig{
				Sections: []PageSection{},
				Settings: ProductPageSettings{
					ShowSpecsTable:          true,
					ShowWeight:              true,
					ShowCompatibilityNotice: false,
				},
			},
		},
		Translations: map[string]ThemeLocaleTranslation{
			"fr": {
				GlobalSettings: &ThemeGlobalCopyTranslation{
					Tagline:           "Équipement de musculation, haltères et matériel sportif haute résistance.",
					Announcement:      "Conçu pour les athlètes · Livraison suivie et paiement à la livraison",
					SearchPlaceholder: "Rechercher haltères, kettlebells, bancs, racks...",
					SupportNote:       "Spécifications détaillées · Livraison calculée au panier",
				},
				Sections: map[string]ThemeSectionCopyPatch{
					"hero-main": {
						Heading:           "LIBÉREZ VOTRE PUISSANCE",
						Subheading:        "Équipement robuste. Performance réelle. Pensé pour l’entraînement intensif.",
						PrimaryCTALabel:   "Voir le catalogue",
						SecondaryCTALabel: "Explorer",
						ImageAlt:          "Studio de musculation sombre",
						Highlights:        []string{"Haute qualité", "Stock réel", "Livraison rapide"},
					},
					"categories-overview": {
						Heading:    "Parcourir par catégorie",
						Subheading: "Force, cardio, récupération et accessoires.",
					},
					"featured-newest": {
						Heading:    "Équipements phares",
						Subheading: "Matériel durable prêt pour votre salle.",
					},
					"spotlight-banner": {
						Label:       "Sélection pro",
						Title:       "Créez votre Home Gym",
						Description: "Tout l’essentiel pour la force, le HIIT et la mobilité.",
						CTALabel:    "Voir le matériel",
					},
					"brand-story": {
						Heading: "ENTRAÎNEZ-VOUS DUR. RESTEZ CONCENTRÉ.",
						Body:    "Des fiches techniques claires, un stock réel et un total transparent avant chaque commande.",
						Callouts: []ThemeCalloutPatch{
							{Label: "Fiches", Value: "Poids & specs clairs"},
							{Label: "Stock", Value: "Temps réel"},
							{Label: "Livraison", Value: "Suivie"},
						},
					},
					"store-standards": {
						Heading: "Pourquoi nous choisir",
						Items: []ThemeFeatureItemPatch{
							{Title: "Livraison rapide", Description: "Expédition suivie dans toute la région."},
							{Title: "Paiement sécurisé", Description: "Total vérifié côté serveur."},
							{Title: "Retours simples", Description: "Support clair sur chaque commande."},
							{Title: "Qualité durable", Description: "Matériel conçu pour durer."},
						},
					},
				},
			},
			"ar": {
				GlobalSettings: &ThemeGlobalCopyTranslation{
					Tagline:           "معدات جيم وأوزان حرة وأجهزة تدريب مصممة للأداء العالي.",
					Announcement:      "للرياضيين · توصيل متتبّع والدفع عند الاستلام",
					SearchPlaceholder: "ابحث عن الدمبل، الكيتل بل، البنش، الأوزان...",
					SupportNote:       "مواصفات دقيقة · تكلفة التوصيل موضّحة عند إتمام الطلب",
				},
				Sections: map[string]ThemeSectionCopyPatch{
					"hero-main": {
						Heading:           "أطلق قوتك الحقيقية",
						Subheading:        "معدات متينة وأداء احترافي لكل من يتدرب بجدية كل يوم.",
						PrimaryCTALabel:   "تسوّق الآن",
						SecondaryCTALabel: "استكشف المجموعات",
						ImageAlt:          "صالة تدريب رياضي داكنة",
						Highlights:        []string{"جودة عالية", "مخزون مباشر", "توصيل سريع"},
					},
					"categories-overview": {
						Heading:    "تصفّح حسب القسم",
						Subheading: "القوة، الكارديو، المرونة، والاستشفاء.",
					},
					"featured-newest": {
						Heading:    "معدات مميزة",
						Subheading: "أدوات احترافية جاهزة لتجهيز صالتك.",
					},
					"spotlight-banner": {
						Label:       "أفضل قيمة",
						Title:       "جهّز جيم منزلك",
						Description: "كل ما تحتاجه للقوة واللياقة والتدريب اليومي.",
						CTALabel:    "تسوّق المعدات",
					},
					"brand-story": {
						Heading: "تدرّب بقوة. حافظ على تركيزك.",
						Body:    "نعرض المواصفات والأوزان وتوفر المخزون وتكلفة التوصيل بوضوح قبل تأكيد الطلب.",
						Callouts: []ThemeCalloutPatch{
							{Label: "المواصفات", Value: "الأوزان واضحة"},
							{Label: "المخزون", Value: "مباشر ودقيق"},
							{Label: "التوصيل", Value: "متتبّع بالكامل"},
						},
					},
					"store-standards": {
						Heading: "لماذا تتسوّق معنا",
						Items: []ThemeFeatureItemPatch{
							{Title: "توصيل سريع", Description: "شحن متتبّع إلى جميع المناطق."},
							{Title: "طلب آمن", Description: "إجمالي محسوب بدقة قبل التأكيد."},
							{Title: "استبدال سهل", Description: "دعم واضح في كل خطوة."},
							{Title: "ضمان الجودة", Description: "معدات متينة للاستخدام المكثف."},
						},
					},
				},
			},
		},
	}
}

func strPtr(s string) *string {
	return &s
}

func truncateRunes(s string, maxLen int) string {
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	return string(r[:maxLen])
}
