package themes

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	// MaxThemeRequestBytes bounds incoming JSON request bodies on theme management endpoints (128 KiB).
	MaxThemeRequestBytes = 128 * 1024
	// MaxThemeConfigBytes bounds serialized ThemeConfigDocument JSON size (64 KiB).
	MaxThemeConfigBytes = 64 * 1024

	maxHomeSections    = 12
	maxCatalogSections = 4
	maxProductSections = 4

	maxBrandNameLen    = 80
	maxTaglineLen      = 160
	maxAnnouncementLen = 140
	maxSearchPlaceLen  = 100
	maxSupportNoteLen  = 200
	maxSEOTitleLen     = 90
	maxSEODescLen      = 160
	maxHeadingLen      = 120
	maxSubheadingLen   = 280
	maxStoryBodyLen    = 1200
	maxCTALabelLen     = 40
	maxImageAltLen     = 160
	maxHighlightLen    = 60
	maxFeatureTitleLen = 60
	maxFeatureDescLen  = 160
	maxCalloutLabelLen = 40
	maxCalloutValueLen = 60
	maxFAQQuestionLen  = 120
	maxFAQAnswerLen    = 400
	maxAssetURLLen     = 512
	maxInternalHrefLen = 200
	maxCategorySlugLen = 80
)

var (
	semverRegex             = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	hexColorRegex           = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	sectionIDRegex          = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,47}$`)
	internalHrefRegex       = regexp.MustCompile(`^/[a-zA-Z0-9/_?=&%-]*$`)
	slugRegex               = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	publicMediaPathPattern  = regexp.MustCompile(`^/api/v1/public/media/[0-9a-fA-F-]{36}(?:\?variant=(?:thumbnail|small|medium|large|xlarge))?$`)
	starterAssetPathPattern = regexp.MustCompile(`^/images/starter/[a-z0-9][a-z0-9-]{0,48}\.webp$`)
)

func isKnownDBThemeKey(key ThemeKey) bool {
	switch key {
	case ThemeKeyMoto, ThemeKeyPulse, ThemeKeyVolt, ThemeKeyAtelier, ThemeKeyMaison, ThemeKeyMotion:
		return true
	default:
		return false
	}
}

// ParseThemeKey normalizes a theme key parameter against reg.
func ParseThemeKey(reg *ThemeRegistry, raw string) (ThemeMetadata, error) {
	key := ThemeKey(strings.ToLower(strings.TrimSpace(raw)))
	meta, ok := reg.Lookup(key)
	if !ok {
		return ThemeMetadata{}, fmt.Errorf("%w: unsupported theme key %q", ErrInvalidInput, raw)
	}
	return meta, nil
}

// ValidateHexColor validates a strict 6-digit #RRGGBB hex color and returns its uppercase canonical form.
func ValidateHexColor(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if !hexColorRegex.MatchString(trimmed) {
		return "", fmt.Errorf("%w: color %q must be a strict 6-digit hex value (#RRGGBB)", ErrInvalidInput, raw)
	}
	return strings.ToUpper(trimmed), nil
}

// ValidateAssetURL strictly validates an external http/https image or logo URL.
func ValidateAssetURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("%w: url must not be empty", ErrInvalidInput)
	}
	if len(trimmed) > maxAssetURLLen {
		return "", fmt.Errorf("%w: url must not exceed %d characters", ErrInvalidInput, maxAssetURLLen)
	}
	if strings.HasPrefix(trimmed, "//") {
		return "", fmt.Errorf("%w: protocol-relative urls are not allowed", ErrInvalidInput)
	}
	for i := 0; i < len(trimmed); i++ {
		b := trimmed[i]
		if b <= 0x20 || b == 0x7f || b == '\\' {
			return "", fmt.Errorf("%w: url contains disallowed whitespace or control characters", ErrInvalidInput)
		}
	}
	if publicMediaPathPattern.MatchString(trimmed) || starterAssetPathPattern.MatchString(trimmed) {
		return trimmed, nil
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("%w: malformed url", ErrInvalidInput)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && scheme != "http" {
		return "", fmt.Errorf("%w: url scheme must be http or https", ErrInvalidInput)
	}
	if u.Host == "" {
		return "", fmt.Errorf("%w: url host is required", ErrInvalidInput)
	}
	if u.User != nil {
		return "", fmt.Errorf("%w: url userinfo is not allowed", ErrInvalidInput)
	}
	return u.String(), nil
}

// ValidateInternalHref strictly validates a storefront-internal CTA path beginning with '/'.
func ValidateInternalHref(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > maxInternalHrefLen {
		return "", fmt.Errorf("%w: internal href must be 1-%d characters", ErrInvalidInput, maxInternalHrefLen)
	}
	if strings.HasPrefix(trimmed, "//") {
		return "", fmt.Errorf("%w: protocol-relative paths are not allowed", ErrInvalidInput)
	}
	if !internalHrefRegex.MatchString(trimmed) {
		return "", fmt.Errorf("%w: internal href must start with '/' and contain only safe path/query characters", ErrInvalidInput)
	}
	return trimmed, nil
}

// ValidateThemeConfig validates and normalizes a complete ThemeConfigDocument for themeKey
// against the allowlists in reg and serializes canonical JSON bounded by MaxThemeConfigBytes.
func ValidateThemeConfig(reg *ThemeRegistry, themeKey ThemeKey, doc ThemeConfigDocument) (ThemeConfigDocument, []byte, error) {
	meta, err := ParseThemeKey(reg, string(themeKey))
	if err != nil {
		return ThemeConfigDocument{}, nil, err
	}

	out := doc

	// Global branding
	brandName, err := validateSingleLineText(doc.GlobalSettings.Branding.BrandName, "global_settings.branding.brand_name", 1, maxBrandNameLen)
	if err != nil {
		return ThemeConfigDocument{}, nil, err
	}
	tagline, err := validateSingleLineText(doc.GlobalSettings.Branding.Tagline, "global_settings.branding.tagline", 1, maxTaglineLen)
	if err != nil {
		return ThemeConfigDocument{}, nil, err
	}
	logoURL, err := validateOptionalAssetURL(doc.GlobalSettings.Branding.LogoURL, "global_settings.branding.logo_url")
	if err != nil {
		return ThemeConfigDocument{}, nil, err
	}
	announcement, err := validateOptionalSingleLineText(doc.GlobalSettings.Branding.Announcement, "global_settings.branding.announcement", maxAnnouncementLen)
	if err != nil {
		return ThemeConfigDocument{}, nil, err
	}
	out.GlobalSettings.Branding = ThemeBranding{
		BrandName:    brandName,
		Tagline:      tagline,
		LogoURL:      logoURL,
		Announcement: announcement,
	}

	// Tokens
	tokens, err := validateTokens(meta, doc.GlobalSettings.Tokens)
	if err != nil {
		return ThemeConfigDocument{}, nil, err
	}
	out.GlobalSettings.Tokens = tokens

	// Header
	searchPlaceholder, err := validateSingleLineText(doc.GlobalSettings.Header.SearchPlaceholder, "global_settings.header.search_placeholder", 1, maxSearchPlaceLen)
	if err != nil {
		return ThemeConfigDocument{}, nil, err
	}
	out.GlobalSettings.Header = ThemeHeaderSettings{
		ShowSearch:        doc.GlobalSettings.Header.ShowSearch,
		SearchPlaceholder: searchPlaceholder,
		ShowOrderLookup:   doc.GlobalSettings.Header.ShowOrderLookup,
	}

	// Footer
	supportNote, err := validateSingleLineText(doc.GlobalSettings.Footer.SupportNote, "global_settings.footer.support_note", 0, maxSupportNoteLen)
	if err != nil {
		return ThemeConfigDocument{}, nil, err
	}
	out.GlobalSettings.Footer = ThemeFooterSettings{
		SupportNote:   supportNote,
		ShowStoreMeta: doc.GlobalSettings.Footer.ShowStoreMeta,
	}

	// SEO
	seoTitle, err := validateSingleLineText(doc.GlobalSettings.SEO.Title, "global_settings.seo.title", 1, maxSEOTitleLen)
	if err != nil {
		return ThemeConfigDocument{}, nil, err
	}
	seoDesc, err := validateSingleLineText(doc.GlobalSettings.SEO.Description, "global_settings.seo.description", 1, maxSEODescLen)
	if err != nil {
		return ThemeConfigDocument{}, nil, err
	}
	out.GlobalSettings.SEO = ThemeSEOSettings{
		Title:       seoTitle,
		Description: seoDesc,
	}

	// Pages
	homeSections, err := validatePageSections(meta, PageKeyHome, doc.Pages.Home.Sections, maxHomeSections)
	if err != nil {
		return ThemeConfigDocument{}, nil, err
	}
	catalogSections, err := validatePageSections(meta, PageKeyCatalog, doc.Pages.Catalog.Sections, maxCatalogSections)
	if err != nil {
		return ThemeConfigDocument{}, nil, err
	}
	productSections, err := validatePageSections(meta, PageKeyProduct, doc.Pages.Product.Sections, maxProductSections)
	if err != nil {
		return ThemeConfigDocument{}, nil, err
	}

	if doc.Pages.Catalog.Settings.GridColumns != 3 && doc.Pages.Catalog.Settings.GridColumns != 4 {
		return ThemeConfigDocument{}, nil, fmt.Errorf("%w: pages.catalog.settings.grid_columns must be 3 or 4", ErrInvalidInput)
	}

	out.Pages = PagesConfig{
		Home: HomePageConfig{
			Sections: homeSections,
		},
		Catalog: CatalogPageConfig{
			Sections: catalogSections,
			Settings: doc.Pages.Catalog.Settings,
		},
		Product: ProductPageConfig{
			Sections: productSections,
			Settings: doc.Pages.Product.Settings,
		},
	}

	translations, err := validateThemeTranslations(doc.Translations)
	if err != nil {
		return ThemeConfigDocument{}, nil, err
	}
	out.Translations = translations

	raw, err := json.Marshal(out)
	if err != nil {
		return ThemeConfigDocument{}, nil, fmt.Errorf("%w: serialize theme config: %v", ErrInvalidInput, err)
	}
	if len(raw) > MaxThemeConfigBytes {
		return ThemeConfigDocument{}, nil, fmt.Errorf("%w: theme config serialized size (%d bytes) exceeds %d byte limit", ErrInvalidInput, len(raw), MaxThemeConfigBytes)
	}
	return out, raw, nil
}

func validateTokens(meta ThemeMetadata, in ThemeTokens) (ThemeTokens, error) {
	palettePreset := strings.ToLower(strings.TrimSpace(in.PalettePreset))
	switch palettePreset {
	case "paddock_light", "asphalt_contrast", "pulse_acid", "volt_electric", "atelier_blush", "maison_nordic", "motion_volt",
		"fashion_editorial", "beauty_soft", "home_warm", "tech_clean", "arbah_neutral",
		"custom":
	default:
		return ThemeTokens{}, fmt.Errorf("%w: unsupported palette_preset %q", ErrInvalidInput, in.PalettePreset)
	}

	fontPreset := strings.ToLower(strings.TrimSpace(in.FontPreset))
	if !containsString(meta.FontPresets, fontPreset) {
		return ThemeTokens{}, fmt.Errorf("%w: font_preset %q is not allowed for theme %q", ErrInvalidInput, in.FontPreset, meta.Key)
	}

	radiusPreset := strings.ToLower(strings.TrimSpace(in.RadiusPreset))
	if !containsString(meta.RadiusPresets, radiusPreset) {
		return ThemeTokens{}, fmt.Errorf("%w: radius_preset %q is not allowed for theme %q", ErrInvalidInput, in.RadiusPreset, meta.Key)
	}

	bgCanvas, err := ValidateHexColor(in.BgCanvas)
	if err != nil {
		return ThemeTokens{}, fmt.Errorf("global_settings.tokens.bg_canvas: %w", err)
	}
	bgSurface, err := ValidateHexColor(in.BgSurface)
	if err != nil {
		return ThemeTokens{}, fmt.Errorf("global_settings.tokens.bg_surface: %w", err)
	}
	bgMuted, err := ValidateHexColor(in.BgMuted)
	if err != nil {
		return ThemeTokens{}, fmt.Errorf("global_settings.tokens.bg_muted: %w", err)
	}
	headerBg, err := ValidateHexColor(in.HeaderBg)
	if err != nil {
		return ThemeTokens{}, fmt.Errorf("global_settings.tokens.header_bg: %w", err)
	}
	textInk, err := ValidateHexColor(in.TextInk)
	if err != nil {
		return ThemeTokens{}, fmt.Errorf("global_settings.tokens.text_ink: %w", err)
	}
	textMuted, err := ValidateHexColor(in.TextMuted)
	if err != nil {
		return ThemeTokens{}, fmt.Errorf("global_settings.tokens.text_muted: %w", err)
	}
	borderHairline, err := ValidateHexColor(in.BorderHairline)
	if err != nil {
		return ThemeTokens{}, fmt.Errorf("global_settings.tokens.border_hairline: %w", err)
	}
	accentPrimary, err := ValidateHexColor(in.AccentPrimary)
	if err != nil {
		return ThemeTokens{}, fmt.Errorf("global_settings.tokens.accent_primary: %w", err)
	}
	accentSecond, err := ValidateHexColor(in.AccentSecond)
	if err != nil {
		return ThemeTokens{}, fmt.Errorf("global_settings.tokens.accent_secondary: %w", err)
	}

	return ThemeTokens{
		PalettePreset:  palettePreset,
		BgCanvas:       bgCanvas,
		BgSurface:      bgSurface,
		BgMuted:        bgMuted,
		HeaderBg:       headerBg,
		TextInk:        textInk,
		TextMuted:      textMuted,
		BorderHairline: borderHairline,
		AccentPrimary:  accentPrimary,
		AccentSecond:   accentSecond,
		FontPreset:     fontPreset,
		RadiusPreset:   radiusPreset,
	}, nil
}

func validatePageSections(meta ThemeMetadata, page PageKey, sections []PageSection, maxCount int) ([]PageSection, error) {
	if len(sections) > maxCount {
		return nil, fmt.Errorf("%w: pages.%s.sections exceeds maximum of %d sections", ErrInvalidInput, page, maxCount)
	}

	allowed := meta.AllowedSections[page]
	seenIDs := make(map[string]struct{}, len(sections))
	out := make([]PageSection, 0, len(sections))

	for idx, sec := range sections {
		id := strings.TrimSpace(sec.ID)
		if !sectionIDRegex.MatchString(id) {
			return nil, fmt.Errorf("%w: pages.%s.sections[%d].id %q is invalid", ErrInvalidInput, page, idx, sec.ID)
		}
		if _, dup := seenIDs[id]; dup {
			return nil, fmt.Errorf("%w: pages.%s.sections[%d].id %q is duplicated", ErrInvalidInput, page, idx, id)
		}
		seenIDs[id] = struct{}{}

		secType := SectionType(strings.ToLower(strings.TrimSpace(string(sec.Type))))
		if !containsString(allowed, string(secType)) {
			return nil, fmt.Errorf("%w: section type %q is not allowed on page %q", ErrInvalidInput, sec.Type, page)
		}
		if sec.Settings == nil {
			return nil, fmt.Errorf("%w: pages.%s.sections[%d].settings is required", ErrInvalidInput, page, idx)
		}

		cleanSettings, err := validateSectionSettings(secType, sec.Settings)
		if err != nil {
			return nil, fmt.Errorf("pages.%s.sections[%d] (%s): %w", page, idx, secType, err)
		}

		out = append(out, PageSection{
			ID:       id,
			Type:     secType,
			Enabled:  sec.Enabled,
			Settings: cleanSettings,
		})
	}
	return out, nil
}

func validateSectionSettings(secType SectionType, in map[string]any) (map[string]any, error) {
	switch secType {
	case SectionTypeHeroShowcase:
		return validateHeroShowcaseSettings(in)
	case SectionTypeCategoryGrid:
		return validateCategoryGridSettings(in)
	case SectionTypeFeaturedProducts:
		return validateFeaturedProductsSettings(in)
	case SectionTypeFeatureStrip:
		return validateFeatureStripSettings(in)
	case SectionTypePromoBanner:
		return validatePromoBannerSettings(in)
	case SectionTypeBrandStory:
		return validateBrandStorySettings(in)
	case SectionTypeFAQOrNotices:
		return validateFAQOrNoticesSettings(in)
	default:
		return nil, fmt.Errorf("%w: unsupported section type %q", ErrInvalidInput, secType)
	}
}

func validateHeroShowcaseSettings(in map[string]any) (map[string]any, error) {
	if err := ensureAllowedKeys(in,
		"heading", "subheading", "primary_cta_label", "primary_cta_href",
		"secondary_cta_label", "secondary_cta_href", "image_url", "image_alt",
		"show_search_bar", "highlights",
	); err != nil {
		return nil, err
	}

	heading, err := reqStringField(in, "heading", 1, maxHeadingLen)
	if err != nil {
		return nil, err
	}
	subheading, err := optStringField(in, "subheading", maxSubheadingLen)
	if err != nil {
		return nil, err
	}
	primaryLabel, err := reqStringField(in, "primary_cta_label", 1, maxCTALabelLen)
	if err != nil {
		return nil, err
	}
	primaryHrefRaw, err := reqStringField(in, "primary_cta_href", 1, maxInternalHrefLen)
	if err != nil {
		return nil, err
	}
	primaryHref, err := ValidateInternalHref(primaryHrefRaw)
	if err != nil {
		return nil, fmt.Errorf("primary_cta_href: %w", err)
	}

	secondaryLabel, err := optStringField(in, "secondary_cta_label", maxCTALabelLen)
	if err != nil {
		return nil, err
	}
	secondaryHrefRaw, err := optStringField(in, "secondary_cta_href", maxInternalHrefLen)
	if err != nil {
		return nil, err
	}
	var secondaryHref any = nil
	if secondaryLabel != "" || secondaryHrefRaw != "" {
		if secondaryLabel == "" || secondaryHrefRaw == "" {
			return nil, fmt.Errorf("%w: secondary_cta_label and secondary_cta_href must both be provided when secondary CTA is used", ErrInvalidInput)
		}
		cleanHref, err := ValidateInternalHref(secondaryHrefRaw)
		if err != nil {
			return nil, fmt.Errorf("secondary_cta_href: %w", err)
		}
		secondaryHref = cleanHref
	}

	imageURL, err := optNullableAssetURLField(in, "image_url")
	if err != nil {
		return nil, err
	}
	imageAlt, err := optStringField(in, "image_alt", maxImageAltLen)
	if err != nil {
		return nil, err
	}
	showSearchBar, err := reqBoolField(in, "show_search_bar")
	if err != nil {
		return nil, err
	}
	highlights, err := optStringSliceField(in, "highlights", 4, 1, maxHighlightLen)
	if err != nil {
		return nil, err
	}

	var secLabelOut any = nil
	if secondaryLabel != "" {
		secLabelOut = secondaryLabel
	}
	var imgURLOut any = nil
	if imageURL != nil {
		imgURLOut = *imageURL
	}

	return map[string]any{
		"heading":             heading,
		"subheading":          subheading,
		"primary_cta_label":   primaryLabel,
		"primary_cta_href":    primaryHref,
		"secondary_cta_label": secLabelOut,
		"secondary_cta_href":  secondaryHref,
		"image_url":           imgURLOut,
		"image_alt":           imageAlt,
		"show_search_bar":     showSearchBar,
		"highlights":          highlights,
	}, nil
}

func validateCategoryGridSettings(in map[string]any) (map[string]any, error) {
	if err := ensureAllowedKeys(in, "heading", "subheading", "max_items", "layout"); err != nil {
		return nil, err
	}
	heading, err := reqStringField(in, "heading", 1, maxHeadingLen)
	if err != nil {
		return nil, err
	}
	subheading, err := optStringField(in, "subheading", maxSubheadingLen)
	if err != nil {
		return nil, err
	}
	maxItems, err := reqIntField(in, "max_items", 3, 12)
	if err != nil {
		return nil, err
	}
	layoutRaw, err := reqStringField(in, "layout", 1, 16)
	if err != nil {
		return nil, err
	}
	layout := strings.ToLower(layoutRaw)
	if layout != "grid" && layout != "rail" {
		return nil, fmt.Errorf("%w: layout must be 'grid' or 'rail'", ErrInvalidInput)
	}
	return map[string]any{
		"heading":    heading,
		"subheading": subheading,
		"max_items":  maxItems,
		"layout":     layout,
	}, nil
}

func validateFeaturedProductsSettings(in map[string]any) (map[string]any, error) {
	if err := ensureAllowedKeys(in, "heading", "subheading", "filter", "category_slug", "limit", "columns"); err != nil {
		return nil, err
	}
	heading, err := reqStringField(in, "heading", 1, maxHeadingLen)
	if err != nil {
		return nil, err
	}
	subheading, err := optStringField(in, "subheading", maxSubheadingLen)
	if err != nil {
		return nil, err
	}
	filterRaw, err := reqStringField(in, "filter", 1, 16)
	if err != nil {
		return nil, err
	}
	filter := strings.ToLower(filterRaw)
	if filter != "newest" && filter != "category" {
		return nil, fmt.Errorf("%w: filter must be 'newest' or 'category'", ErrInvalidInput)
	}
	catSlugRaw, err := optStringField(in, "category_slug", maxCategorySlugLen)
	if err != nil {
		return nil, err
	}
	var catSlugOut any = nil
	if catSlugRaw != "" {
		slug := strings.ToLower(catSlugRaw)
		if !slugRegex.MatchString(slug) {
			return nil, fmt.Errorf("%w: category_slug must be a valid URL slug", ErrInvalidInput)
		}
		catSlugOut = slug
	}
	if filter == "category" && catSlugOut == nil {
		return nil, fmt.Errorf("%w: category_slug is required when filter is 'category'", ErrInvalidInput)
	}
	limit, err := reqIntField(in, "limit", 2, 12)
	if err != nil {
		return nil, err
	}
	columns, err := reqIntField(in, "columns", 3, 4)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"heading":       heading,
		"subheading":    subheading,
		"filter":        filter,
		"category_slug": catSlugOut,
		"limit":         limit,
		"columns":       columns,
	}, nil
}

func validateFeatureStripSettings(in map[string]any) (map[string]any, error) {
	if err := ensureAllowedKeys(in, "heading", "items"); err != nil {
		return nil, err
	}
	heading, err := optStringField(in, "heading", maxHeadingLen)
	if err != nil {
		return nil, err
	}
	rawItems, ok := extractObjectSlice(in["items"])
	if !ok {
		return nil, fmt.Errorf("%w: items must be an array of objects", ErrInvalidInput)
	}
	if len(rawItems) < 2 || len(rawItems) > 4 {
		return nil, fmt.Errorf("%w: items must contain between 2 and 4 entries", ErrInvalidInput)
	}

	items := make([]map[string]any, 0, len(rawItems))
	for i, item := range rawItems {
		if err := ensureAllowedKeys(item, "title", "description", "icon"); err != nil {
			return nil, fmt.Errorf("items[%d]: %w", i, err)
		}
		title, err := reqStringField(item, "title", 1, maxFeatureTitleLen)
		if err != nil {
			return nil, fmt.Errorf("items[%d].%w", i, err)
		}
		desc, err := optStringField(item, "description", maxFeatureDescLen)
		if err != nil {
			return nil, fmt.Errorf("items[%d].%w", i, err)
		}
		iconRaw, err := reqStringField(item, "icon", 1, 16)
		if err != nil {
			return nil, fmt.Errorf("items[%d].%w", i, err)
		}
		icon := strings.ToLower(iconRaw)
		switch icon {
		case "wrench", "shield", "truck", "gauge", "check":
		default:
			return nil, fmt.Errorf("%w: items[%d].icon %q is not allowlisted", ErrInvalidInput, i, icon)
		}
		items = append(items, map[string]any{
			"title":       title,
			"description": desc,
			"icon":        icon,
		})
	}
	return map[string]any{
		"heading": heading,
		"items":   items,
	}, nil
}

func validatePromoBannerSettings(in map[string]any) (map[string]any, error) {
	if err := ensureAllowedKeys(in, "label", "title", "description", "cta_label", "cta_href", "tone"); err != nil {
		return nil, err
	}
	label, err := optStringField(in, "label", maxCTALabelLen)
	if err != nil {
		return nil, err
	}
	title, err := reqStringField(in, "title", 1, maxHeadingLen)
	if err != nil {
		return nil, err
	}
	desc, err := optMultiLineField(in, "description", maxSubheadingLen)
	if err != nil {
		return nil, err
	}
	ctaLabel, err := optStringField(in, "cta_label", maxCTALabelLen)
	if err != nil {
		return nil, err
	}
	ctaHrefRaw, err := optStringField(in, "cta_href", maxInternalHrefLen)
	if err != nil {
		return nil, err
	}
	ctaHref := ""
	if ctaLabel != "" || ctaHrefRaw != "" {
		if ctaLabel == "" || ctaHrefRaw == "" {
			return nil, fmt.Errorf("%w: cta_label and cta_href must both be provided when promo CTA is set", ErrInvalidInput)
		}
		ctaHref, err = ValidateInternalHref(ctaHrefRaw)
		if err != nil {
			return nil, fmt.Errorf("cta_href: %w", err)
		}
	}
	toneRaw, err := reqStringField(in, "tone", 1, 16)
	if err != nil {
		return nil, err
	}
	tone := strings.ToLower(toneRaw)
	if tone != "accent" && tone != "dark" && tone != "surface" {
		return nil, fmt.Errorf("%w: tone must be 'accent', 'dark', or 'surface'", ErrInvalidInput)
	}
	return map[string]any{
		"label":       label,
		"title":       title,
		"description": desc,
		"cta_label":   ctaLabel,
		"cta_href":    ctaHref,
		"tone":        tone,
	}, nil
}

func validateBrandStorySettings(in map[string]any) (map[string]any, error) {
	if err := ensureAllowedKeys(in, "heading", "body", "image_url", "image_alt", "callouts"); err != nil {
		return nil, err
	}
	heading, err := reqStringField(in, "heading", 1, maxHeadingLen)
	if err != nil {
		return nil, err
	}
	body, err := reqMultiLineField(in, "body", 1, maxStoryBodyLen)
	if err != nil {
		return nil, err
	}
	imageURL, err := optNullableAssetURLField(in, "image_url")
	if err != nil {
		return nil, err
	}
	imageAlt, err := optStringField(in, "image_alt", maxImageAltLen)
	if err != nil {
		return nil, err
	}

	callouts := make([]map[string]any, 0)
	if rawCallouts, exists := in["callouts"]; exists && rawCallouts != nil {
		arr, ok := extractObjectSlice(rawCallouts)
		if !ok {
			return nil, fmt.Errorf("%w: callouts must be an array of objects", ErrInvalidInput)
		}
		if len(arr) > 3 {
			return nil, fmt.Errorf("%w: callouts must contain at most 3 entries", ErrInvalidInput)
		}
		for i, c := range arr {
			if err := ensureAllowedKeys(c, "label", "value"); err != nil {
				return nil, fmt.Errorf("callouts[%d]: %w", i, err)
			}
			lbl, err := reqStringField(c, "label", 1, maxCalloutLabelLen)
			if err != nil {
				return nil, fmt.Errorf("callouts[%d].%w", i, err)
			}
			val, err := reqStringField(c, "value", 1, maxCalloutValueLen)
			if err != nil {
				return nil, fmt.Errorf("callouts[%d].%w", i, err)
			}
			callouts = append(callouts, map[string]any{
				"label": lbl,
				"value": val,
			})
		}
	}

	var imgURLOut any = nil
	if imageURL != nil {
		imgURLOut = *imageURL
	}
	return map[string]any{
		"heading":   heading,
		"body":      body,
		"image_url": imgURLOut,
		"image_alt": imageAlt,
		"callouts":  callouts,
	}, nil
}

func validateFAQOrNoticesSettings(in map[string]any) (map[string]any, error) {
	if err := ensureAllowedKeys(in, "heading", "items"); err != nil {
		return nil, err
	}
	heading, err := optStringField(in, "heading", maxHeadingLen)
	if err != nil {
		return nil, err
	}
	rawItems, ok := extractObjectSlice(in["items"])
	if !ok {
		return nil, fmt.Errorf("%w: items must be an array of objects", ErrInvalidInput)
	}
	if len(rawItems) < 1 || len(rawItems) > 6 {
		return nil, fmt.Errorf("%w: items must contain between 1 and 6 entries", ErrInvalidInput)
	}
	items := make([]map[string]any, 0, len(rawItems))
	for i, item := range rawItems {
		if err := ensureAllowedKeys(item, "question", "answer"); err != nil {
			return nil, fmt.Errorf("items[%d]: %w", i, err)
		}
		q, err := reqStringField(item, "question", 1, maxFAQQuestionLen)
		if err != nil {
			return nil, fmt.Errorf("items[%d].%w", i, err)
		}
		a, err := reqMultiLineField(item, "answer", 1, maxFAQAnswerLen)
		if err != nil {
			return nil, fmt.Errorf("items[%d].%w", i, err)
		}
		items = append(items, map[string]any{
			"question": q,
			"answer":   a,
		})
	}
	return map[string]any{
		"heading": heading,
		"items":   items,
	}, nil
}

func ensureAllowedKeys(m map[string]any, allowed ...string) error {
	set := make(map[string]struct{}, len(allowed))
	for _, k := range allowed {
		set[k] = struct{}{}
	}
	for k := range m {
		if _, ok := set[k]; !ok {
			return fmt.Errorf("%w: unknown setting key %q", ErrInvalidInput, k)
		}
	}
	return nil
}

func reqStringField(m map[string]any, key string, minLen, maxLen int) (string, error) {
	raw, exists := m[key]
	if !exists || raw == nil {
		return "", fmt.Errorf("%w: %s is required", ErrInvalidInput, key)
	}
	s, ok := raw.(string)
	if !ok {
		return "", fmt.Errorf("%w: %s must be a string", ErrInvalidInput, key)
	}
	return validateSingleLineText(s, key, minLen, maxLen)
}

func optStringField(m map[string]any, key string, maxLen int) (string, error) {
	raw, exists := m[key]
	if !exists || raw == nil {
		return "", nil
	}
	s, ok := raw.(string)
	if !ok {
		return "", fmt.Errorf("%w: %s must be a string", ErrInvalidInput, key)
	}
	return validateSingleLineText(s, key, 0, maxLen)
}

func reqMultiLineField(m map[string]any, key string, minLen, maxLen int) (string, error) {
	raw, exists := m[key]
	if !exists || raw == nil {
		return "", fmt.Errorf("%w: %s is required", ErrInvalidInput, key)
	}
	s, ok := raw.(string)
	if !ok {
		return "", fmt.Errorf("%w: %s must be a string", ErrInvalidInput, key)
	}
	return validateMultiLineText(s, key, minLen, maxLen)
}

func optMultiLineField(m map[string]any, key string, maxLen int) (string, error) {
	raw, exists := m[key]
	if !exists || raw == nil {
		return "", nil
	}
	s, ok := raw.(string)
	if !ok {
		return "", fmt.Errorf("%w: %s must be a string", ErrInvalidInput, key)
	}
	return validateMultiLineText(s, key, 0, maxLen)
}

func reqBoolField(m map[string]any, key string) (bool, error) {
	raw, exists := m[key]
	if !exists || raw == nil {
		return false, fmt.Errorf("%w: %s is required", ErrInvalidInput, key)
	}
	b, ok := raw.(bool)
	if !ok {
		return false, fmt.Errorf("%w: %s must be a boolean", ErrInvalidInput, key)
	}
	return b, nil
}

func reqIntField(m map[string]any, key string, minVal, maxVal int) (int, error) {
	raw, exists := m[key]
	if !exists || raw == nil {
		return 0, fmt.Errorf("%w: %s is required", ErrInvalidInput, key)
	}
	n, ok := extractStrictInt(raw)
	if !ok {
		return 0, fmt.Errorf("%w: %s must be an integer", ErrInvalidInput, key)
	}
	if n < minVal || n > maxVal {
		return 0, fmt.Errorf("%w: %s must be between %d and %d", ErrInvalidInput, key, minVal, maxVal)
	}
	return n, nil
}

func extractStrictInt(raw any) (int, bool) {
	switch v := raw.(type) {
	case int:
		return v, true
	case int64:
		return int(v), true
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Trunc(v) != v {
			return 0, false
		}
		if v > float64(math.MaxInt32) || v < float64(math.MinInt32) {
			return 0, false
		}
		return int(v), true
	case json.Number:
		n, err := v.Int64()
		if err != nil {
			return 0, false
		}
		return int(n), true
	default:
		return 0, false
	}
}

func optNullableAssetURLField(m map[string]any, key string) (*string, error) {
	raw, exists := m[key]
	if !exists || raw == nil {
		return nil, nil
	}
	s, ok := raw.(string)
	if !ok {
		return nil, fmt.Errorf("%w: %s must be a string or null", ErrInvalidInput, key)
	}
	return validateOptionalAssetURL(&s, key)
}

func optStringSliceField(m map[string]any, key string, maxItems, minItemLen, maxItemLen int) ([]string, error) {
	raw, exists := m[key]
	if !exists || raw == nil {
		return []string{}, nil
	}
	var items []any
	switch v := raw.(type) {
	case []any:
		items = v
	case []string:
		items = make([]any, len(v))
		for i, s := range v {
			items[i] = s
		}
	default:
		return nil, fmt.Errorf("%w: %s must be an array of strings", ErrInvalidInput, key)
	}
	if len(items) > maxItems {
		return nil, fmt.Errorf("%w: %s must contain at most %d items", ErrInvalidInput, key, maxItems)
	}
	out := make([]string, 0, len(items))
	for i, item := range items {
		s, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("%w: %s[%d] must be a string", ErrInvalidInput, key, i)
		}
		clean, err := validateSingleLineText(s, fmt.Sprintf("%s[%d]", key, i), minItemLen, maxItemLen)
		if err != nil {
			return nil, err
		}
		out = append(out, clean)
	}
	return out, nil
}

func validateOptionalAssetURL(raw *string, field string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil, nil
	}
	clean, err := ValidateAssetURL(trimmed)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	return &clean, nil
}

func validateOptionalSingleLineText(raw *string, field string, maxLen int) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil, nil
	}
	clean, err := validateSingleLineText(trimmed, field, 1, maxLen)
	if err != nil {
		return nil, err
	}
	return &clean, nil
}

func validateSingleLineText(raw, field string, minLen, maxLen int) (string, error) {
	if !utf8.ValidString(raw) {
		return "", fmt.Errorf("%w: %s must be valid UTF-8", ErrInvalidInput, field)
	}
	clean := strings.TrimSpace(raw)
	for _, r := range clean {
		if r < 0x20 || r == 0x7f {
			return "", fmt.Errorf("%w: %s contains disallowed control characters", ErrInvalidInput, field)
		}
	}
	n := len([]rune(clean))
	if n < minLen {
		return "", fmt.Errorf("%w: %s must be at least %d characters", ErrInvalidInput, field, minLen)
	}
	if n > maxLen {
		return "", fmt.Errorf("%w: %s must not exceed %d characters", ErrInvalidInput, field, maxLen)
	}
	return clean, nil
}

func validateMultiLineText(raw, field string, minLen, maxLen int) (string, error) {
	if !utf8.ValidString(raw) {
		return "", fmt.Errorf("%w: %s must be valid UTF-8", ErrInvalidInput, field)
	}
	clean := strings.TrimSpace(strings.ReplaceAll(raw, "\r\n", "\n"))
	for _, r := range clean {
		if (r < 0x20 && r != '\n' && r != '\t') || r == 0x7f {
			return "", fmt.Errorf("%w: %s contains disallowed control characters", ErrInvalidInput, field)
		}
	}
	n := len([]rune(clean))
	if n < minLen {
		return "", fmt.Errorf("%w: %s must be at least %d characters", ErrInvalidInput, field, minLen)
	}
	if n > maxLen {
		return "", fmt.Errorf("%w: %s must not exceed %d characters", ErrInvalidInput, field, maxLen)
	}
	return clean, nil
}

func extractObjectSlice(raw any) ([]map[string]any, bool) {
	switch v := raw.(type) {
	case []map[string]any:
		return v, true
	case []any:
		out := make([]map[string]any, 0, len(v))
		for _, elem := range v {
			m, ok := elem.(map[string]any)
			if !ok {
				return nil, false
			}
			out = append(out, m)
		}
		return out, true
	default:
		return nil, false
	}
}

func containsString(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}
