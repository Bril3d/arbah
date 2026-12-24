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
			Key:           ThemeKeyAtelier,
			Name:          "Atelier",
			Version:       "1.0.0",
			Description:   "Editorial craft and bespoke collection layout (scheduled for a future release).",
			Status:        ThemeStatusPlanned,
			Selectable:    false,
			FontPresets:   []string{"editorial", "modern"},
			RadiusPresets: []string{"sharp", "soft"},
			AllowedSections: map[PageKey][]string{
				PageKeyHome:    append([]string(nil), defaultHomeAllowedSections...),
				PageKeyCatalog: append([]string(nil), defaultCatalogAllowedSections...),
				PageKeyProduct: append([]string(nil), defaultProductAllowedSections...),
			},
		},
		ThemeMetadata{
			Key:           ThemeKeyMaison,
			Name:          "Maison",
			Version:       "1.0.0",
			Description:   "Warm architectural home and lifestyle showcase (scheduled for a future release).",
			Status:        ThemeStatusPlanned,
			Selectable:    false,
			FontPresets:   []string{"editorial", "modern"},
			RadiusPresets: []string{"soft", "sharp"},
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

func truncateRunes(s string, maxLen int) string {
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	return string(r[:maxLen])
}
