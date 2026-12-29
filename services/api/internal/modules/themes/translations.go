package themes

import (
	"fmt"
	"strings"

	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
)

// ThemeLocaleTranslation holds optional merchant-authored copy overrides for a single locale.
// Existing theme configurations remain completely valid without this field.
// Section overrides are keyed strictly by stable section ID (never array index).
type ThemeLocaleTranslation struct {
	GlobalSettings *ThemeGlobalCopyTranslation      `json:"global_settings,omitempty"`
	Sections       map[string]ThemeSectionCopyPatch `json:"sections,omitempty"`
}

// ThemeGlobalCopyTranslation holds optional translated merchant-editable global text fields.
type ThemeGlobalCopyTranslation struct {
	Tagline           string `json:"tagline,omitempty"`
	Announcement      string `json:"announcement,omitempty"`
	SearchPlaceholder string `json:"search_placeholder,omitempty"`
	SupportNote       string `json:"support_note,omitempty"`
}

// ThemeFeatureItemPatch holds optional translated copy for one item in feature_strip.items.
// Icons and item order remain owned by the structural section config.
type ThemeFeatureItemPatch struct {
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
}

// ThemeCalloutPatch holds optional translated copy for one entry in brand_story.callouts.
type ThemeCalloutPatch struct {
	Label string `json:"label,omitempty"`
	Value string `json:"value,omitempty"`
}

// ThemeSectionCopyPatch holds optional translated merchant-editable copy fields for one section ID.
// Structural settings, URLs, tokens, icons, and layout options are never translatable here.
type ThemeSectionCopyPatch struct {
	Heading           string                  `json:"heading,omitempty"`
	Subheading        string                  `json:"subheading,omitempty"`
	Label             string                  `json:"label,omitempty"`
	Title             string                  `json:"title,omitempty"`
	Description       string                  `json:"description,omitempty"`
	PrimaryCTALabel   string                  `json:"primary_cta_label,omitempty"`
	SecondaryCTALabel string                  `json:"secondary_cta_label,omitempty"`
	CTALabel          string                  `json:"cta_label,omitempty"`
	Body              string                  `json:"body,omitempty"`
	ImageAlt          string                  `json:"image_alt,omitempty"`
	Highlights        []string                `json:"highlights,omitempty"`
	Items             []ThemeFeatureItemPatch `json:"items,omitempty"`
	Callouts          []ThemeCalloutPatch     `json:"callouts,omitempty"`
}

func validateThemeTranslations(raw map[string]ThemeLocaleTranslation) (map[string]ThemeLocaleTranslation, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	if len(raw) > len(stores.SupportedLocaleCodes) {
		return nil, fmt.Errorf("%w: translations contains too many locales", ErrInvalidInput)
	}

	out := make(map[string]ThemeLocaleTranslation, len(raw))
	for rawLocale, entry := range raw {
		loc := strings.ToLower(strings.TrimSpace(rawLocale))
		if !stores.IsSupportedLocale(loc) {
			return nil, fmt.Errorf("%w: unsupported translation locale %q (allowed: en, fr, ar)", ErrInvalidInput, rawLocale)
		}

		var cleanEntry ThemeLocaleTranslation
		if entry.GlobalSettings != nil {
			g, hasGlobal, err := validateGlobalCopyTranslation(*entry.GlobalSettings, loc)
			if err != nil {
				return nil, err
			}
			if hasGlobal {
				cleanEntry.GlobalSettings = &g
			}
		}

		if len(entry.Sections) > 0 {
			if len(entry.Sections) > maxHomeSections+maxCatalogSections+maxProductSections {
				return nil, fmt.Errorf("%w: translations.%s.sections exceeds maximum allowed entries", ErrInvalidInput, loc)
			}
			sections := make(map[string]ThemeSectionCopyPatch, len(entry.Sections))
			for rawID, patch := range entry.Sections {
				secID := strings.TrimSpace(rawID)
				if !sectionIDRegex.MatchString(secID) {
					return nil, fmt.Errorf("%w: translations.%s.sections key %q is not a valid section id", ErrInvalidInput, loc, rawID)
				}
				cleanPatch, hasPatch, err := validateSectionCopyPatch(patch, fmt.Sprintf("translations.%s.sections.%s", loc, secID))
				if err != nil {
					return nil, err
				}
				if hasPatch {
					sections[secID] = cleanPatch
				}
			}
			if len(sections) > 0 {
				cleanEntry.Sections = sections
			}
		}

		if cleanEntry.GlobalSettings != nil || len(cleanEntry.Sections) > 0 {
			out[loc] = cleanEntry
		}
	}

	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

func validateGlobalCopyTranslation(in ThemeGlobalCopyTranslation, loc string) (ThemeGlobalCopyTranslation, bool, error) {
	prefix := fmt.Sprintf("translations.%s.global_settings", loc)
	tagline, err := validateSingleLineText(in.Tagline, prefix+".tagline", 0, maxTaglineLen)
	if err != nil {
		return ThemeGlobalCopyTranslation{}, false, err
	}
	announcement, err := validateSingleLineText(in.Announcement, prefix+".announcement", 0, maxAnnouncementLen)
	if err != nil {
		return ThemeGlobalCopyTranslation{}, false, err
	}
	searchPlaceholder, err := validateSingleLineText(in.SearchPlaceholder, prefix+".search_placeholder", 0, maxSearchPlaceLen)
	if err != nil {
		return ThemeGlobalCopyTranslation{}, false, err
	}
	supportNote, err := validateSingleLineText(in.SupportNote, prefix+".support_note", 0, maxSupportNoteLen)
	if err != nil {
		return ThemeGlobalCopyTranslation{}, false, err
	}
	hasAny := tagline != "" || announcement != "" || searchPlaceholder != "" || supportNote != ""
	return ThemeGlobalCopyTranslation{
		Tagline:           tagline,
		Announcement:      announcement,
		SearchPlaceholder: searchPlaceholder,
		SupportNote:       supportNote,
	}, hasAny, nil
}

func validateSectionCopyPatch(in ThemeSectionCopyPatch, prefix string) (ThemeSectionCopyPatch, bool, error) {
	heading, err := validateSingleLineText(in.Heading, prefix+".heading", 0, maxHeadingLen)
	if err != nil {
		return ThemeSectionCopyPatch{}, false, err
	}
	subheading, err := validateSingleLineText(in.Subheading, prefix+".subheading", 0, maxSubheadingLen)
	if err != nil {
		return ThemeSectionCopyPatch{}, false, err
	}
	label, err := validateSingleLineText(in.Label, prefix+".label", 0, maxCTALabelLen)
	if err != nil {
		return ThemeSectionCopyPatch{}, false, err
	}
	title, err := validateSingleLineText(in.Title, prefix+".title", 0, maxHeadingLen)
	if err != nil {
		return ThemeSectionCopyPatch{}, false, err
	}
	description, err := validateMultiLineText(in.Description, prefix+".description", 0, maxSubheadingLen)
	if err != nil {
		return ThemeSectionCopyPatch{}, false, err
	}
	primaryCTA, err := validateSingleLineText(in.PrimaryCTALabel, prefix+".primary_cta_label", 0, maxCTALabelLen)
	if err != nil {
		return ThemeSectionCopyPatch{}, false, err
	}
	secondaryCTA, err := validateSingleLineText(in.SecondaryCTALabel, prefix+".secondary_cta_label", 0, maxCTALabelLen)
	if err != nil {
		return ThemeSectionCopyPatch{}, false, err
	}
	ctaLabel, err := validateSingleLineText(in.CTALabel, prefix+".cta_label", 0, maxCTALabelLen)
	if err != nil {
		return ThemeSectionCopyPatch{}, false, err
	}
	body, err := validateMultiLineText(in.Body, prefix+".body", 0, maxStoryBodyLen)
	if err != nil {
		return ThemeSectionCopyPatch{}, false, err
	}
	imageAlt, err := validateSingleLineText(in.ImageAlt, prefix+".image_alt", 0, maxImageAltLen)
	if err != nil {
		return ThemeSectionCopyPatch{}, false, err
	}

	var highlights []string
	if len(in.Highlights) > 0 {
		if len(in.Highlights) > 4 {
			return ThemeSectionCopyPatch{}, false, fmt.Errorf("%w: %s.highlights must contain at most 4 items", ErrInvalidInput, prefix)
		}
		highlights = make([]string, 0, len(in.Highlights))
		for i, h := range in.Highlights {
			clean, err := validateSingleLineText(h, fmt.Sprintf("%s.highlights[%d]", prefix, i), 1, maxHighlightLen)
			if err != nil {
				return ThemeSectionCopyPatch{}, false, err
			}
			highlights = append(highlights, clean)
		}
	}

	var items []ThemeFeatureItemPatch
	if len(in.Items) > 0 {
		if len(in.Items) > 4 {
			return ThemeSectionCopyPatch{}, false, fmt.Errorf("%w: %s.items must contain at most 4 entries", ErrInvalidInput, prefix)
		}
		items = make([]ThemeFeatureItemPatch, 0, len(in.Items))
		for i, raw := range in.Items {
			t, err := validateSingleLineText(raw.Title, fmt.Sprintf("%s.items[%d].title", prefix, i), 0, maxFeatureTitleLen)
			if err != nil {
				return ThemeSectionCopyPatch{}, false, err
			}
			d, err := validateSingleLineText(raw.Description, fmt.Sprintf("%s.items[%d].description", prefix, i), 0, maxFeatureDescLen)
			if err != nil {
				return ThemeSectionCopyPatch{}, false, err
			}
			items = append(items, ThemeFeatureItemPatch{Title: t, Description: d})
		}
	}

	var callouts []ThemeCalloutPatch
	if len(in.Callouts) > 0 {
		if len(in.Callouts) > 3 {
			return ThemeSectionCopyPatch{}, false, fmt.Errorf("%w: %s.callouts must contain at most 3 entries", ErrInvalidInput, prefix)
		}
		callouts = make([]ThemeCalloutPatch, 0, len(in.Callouts))
		for i, raw := range in.Callouts {
			l, err := validateSingleLineText(raw.Label, fmt.Sprintf("%s.callouts[%d].label", prefix, i), 0, maxCalloutLabelLen)
			if err != nil {
				return ThemeSectionCopyPatch{}, false, err
			}
			v, err := validateSingleLineText(raw.Value, fmt.Sprintf("%s.callouts[%d].value", prefix, i), 0, maxCalloutValueLen)
			if err != nil {
				return ThemeSectionCopyPatch{}, false, err
			}
			callouts = append(callouts, ThemeCalloutPatch{Label: l, Value: v})
		}
	}

	hasAny := heading != "" || subheading != "" || label != "" || title != "" ||
		description != "" || primaryCTA != "" || secondaryCTA != "" || ctaLabel != "" ||
		body != "" || imageAlt != "" || len(highlights) > 0 || len(items) > 0 || len(callouts) > 0

	return ThemeSectionCopyPatch{
		Heading:           heading,
		Subheading:        subheading,
		Label:             label,
		Title:             title,
		Description:       description,
		PrimaryCTALabel:   primaryCTA,
		SecondaryCTALabel: secondaryCTA,
		CTALabel:          ctaLabel,
		Body:              body,
		ImageAlt:          imageAlt,
		Highlights:        highlights,
		Items:             items,
		Callouts:          callouts,
	}, hasAny, nil
}
