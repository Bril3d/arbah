package catalog

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
)

const (
	maxTranslationNameLen        = 200
	maxTranslationShortDescLen   = 500
	maxTranslationDescriptionLen = 10000
	maxTranslationSEOTitleLen    = 200
	maxTranslationSEODescLen     = 500
)

// CategoryTranslation holds optional localized merchant copy for a category.
// Only present non-empty fields are persisted; missing values fall back to store default / base columns.
type CategoryTranslation struct {
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
}

// ProductTranslation holds optional localized merchant copy for a product.
// Language-independent fields (SKU, price, stock, weight, media, IDs) are excluded by design.
type ProductTranslation struct {
	Name             string `json:"name,omitempty"`
	Description      string `json:"description,omitempty"`
	ShortDescription string `json:"short_description,omitempty"`
	SEOTitle         string `json:"seo_title,omitempty"`
	SEODescription   string `json:"seo_description,omitempty"`
}

// NormalizeCategoryTranslations validates locale keys, trims whitespace, rejects unsupported
// locales or oversized fields, and strips completely empty locale objects.
func NormalizeCategoryTranslations(raw map[string]CategoryTranslation) (map[string]CategoryTranslation, error) {
	if len(raw) == 0 {
		return map[string]CategoryTranslation{}, nil
	}
	out := make(map[string]CategoryTranslation, len(raw))
	for locRaw, val := range raw {
		loc := strings.ToLower(strings.TrimSpace(locRaw))
		if !stores.IsSupportedLocale(loc) {
			return nil, fmt.Errorf("%w: unsupported translation locale %q (allowed: en, fr, ar)", ErrInvalidInput, locRaw)
		}
		name := strings.TrimSpace(val.Name)
		desc := strings.TrimSpace(val.Description)
		if utf8.RuneCountInString(name) > maxTranslationNameLen {
			return nil, fmt.Errorf("%w: translation %s.name exceeds %d characters", ErrInvalidInput, loc, maxTranslationNameLen)
		}
		if utf8.RuneCountInString(desc) > maxTranslationDescriptionLen {
			return nil, fmt.Errorf("%w: translation %s.description exceeds %d characters", ErrInvalidInput, loc, maxTranslationDescriptionLen)
		}
		if name == "" && desc == "" {
			continue
		}
		out[loc] = CategoryTranslation{Name: name, Description: desc}
	}
	return out, nil
}

// NormalizeProductTranslations validates locale keys, trims whitespace, rejects unsupported
// locales or oversized fields, and strips completely empty locale objects.
func NormalizeProductTranslations(raw map[string]ProductTranslation) (map[string]ProductTranslation, error) {
	if len(raw) == 0 {
		return map[string]ProductTranslation{}, nil
	}
	out := make(map[string]ProductTranslation, len(raw))
	for locRaw, val := range raw {
		loc := strings.ToLower(strings.TrimSpace(locRaw))
		if !stores.IsSupportedLocale(loc) {
			return nil, fmt.Errorf("%w: unsupported translation locale %q (allowed: en, fr, ar)", ErrInvalidInput, locRaw)
		}
		name := strings.TrimSpace(val.Name)
		desc := strings.TrimSpace(val.Description)
		shortDesc := strings.TrimSpace(val.ShortDescription)
		seoTitle := strings.TrimSpace(val.SEOTitle)
		seoDesc := strings.TrimSpace(val.SEODescription)

		if utf8.RuneCountInString(name) > maxTranslationNameLen {
			return nil, fmt.Errorf("%w: translation %s.name exceeds %d characters", ErrInvalidInput, loc, maxTranslationNameLen)
		}
		if utf8.RuneCountInString(shortDesc) > maxTranslationShortDescLen {
			return nil, fmt.Errorf("%w: translation %s.short_description exceeds %d characters", ErrInvalidInput, loc, maxTranslationShortDescLen)
		}
		if utf8.RuneCountInString(desc) > maxTranslationDescriptionLen {
			return nil, fmt.Errorf("%w: translation %s.description exceeds %d characters", ErrInvalidInput, loc, maxTranslationDescriptionLen)
		}
		if utf8.RuneCountInString(seoTitle) > maxTranslationSEOTitleLen {
			return nil, fmt.Errorf("%w: translation %s.seo_title exceeds %d characters", ErrInvalidInput, loc, maxTranslationSEOTitleLen)
		}
		if utf8.RuneCountInString(seoDesc) > maxTranslationSEODescLen {
			return nil, fmt.Errorf("%w: translation %s.seo_description exceeds %d characters", ErrInvalidInput, loc, maxTranslationSEODescLen)
		}
		if name == "" && desc == "" && shortDesc == "" && seoTitle == "" && seoDesc == "" {
			continue
		}
		out[loc] = ProductTranslation{
			Name:             name,
			Description:      desc,
			ShortDescription: shortDesc,
			SEOTitle:         seoTitle,
			SEODescription:   seoDesc,
		}
	}
	return out, nil
}

// MergeCategoryTranslations merges a partial locale PATCH into existing category translations.
// Locales omitted from patch are preserved verbatim; locales supplied in patch replace that
// locale's entry (or remove it when both name and description are blank).
func MergeCategoryTranslations(existing, patch map[string]CategoryTranslation) (map[string]CategoryTranslation, error) {
	merged := make(map[string]CategoryTranslation, len(existing)+len(patch))
	for k, v := range existing {
		merged[k] = v
	}
	for locRaw, val := range patch {
		loc := strings.ToLower(strings.TrimSpace(locRaw))
		if !stores.IsSupportedLocale(loc) {
			return nil, fmt.Errorf("%w: unsupported translation locale %q (allowed: en, fr, ar)", ErrInvalidInput, locRaw)
		}
		name := strings.TrimSpace(val.Name)
		desc := strings.TrimSpace(val.Description)
		if utf8.RuneCountInString(name) > maxTranslationNameLen {
			return nil, fmt.Errorf("%w: translation %s.name exceeds %d characters", ErrInvalidInput, loc, maxTranslationNameLen)
		}
		if utf8.RuneCountInString(desc) > maxTranslationDescriptionLen {
			return nil, fmt.Errorf("%w: translation %s.description exceeds %d characters", ErrInvalidInput, loc, maxTranslationDescriptionLen)
		}
		if name == "" && desc == "" {
			delete(merged, loc)
			continue
		}
		merged[loc] = CategoryTranslation{Name: name, Description: desc}
	}
	return merged, nil
}

// MergeProductTranslations merges a partial locale PATCH into existing product translations.
// Locales omitted from patch are preserved verbatim; locales supplied in patch replace that
// locale's entry (or remove it when all fields are blank).
func MergeProductTranslations(existing, patch map[string]ProductTranslation) (map[string]ProductTranslation, error) {
	merged := make(map[string]ProductTranslation, len(existing)+len(patch))
	for k, v := range existing {
		merged[k] = v
	}
	for locRaw, val := range patch {
		loc := strings.ToLower(strings.TrimSpace(locRaw))
		if !stores.IsSupportedLocale(loc) {
			return nil, fmt.Errorf("%w: unsupported translation locale %q (allowed: en, fr, ar)", ErrInvalidInput, locRaw)
		}
		name := strings.TrimSpace(val.Name)
		desc := strings.TrimSpace(val.Description)
		shortDesc := strings.TrimSpace(val.ShortDescription)
		seoTitle := strings.TrimSpace(val.SEOTitle)
		seoDesc := strings.TrimSpace(val.SEODescription)
		if utf8.RuneCountInString(name) > maxTranslationNameLen {
			return nil, fmt.Errorf("%w: translation %s.name exceeds %d characters", ErrInvalidInput, loc, maxTranslationNameLen)
		}
		if utf8.RuneCountInString(shortDesc) > maxTranslationShortDescLen {
			return nil, fmt.Errorf("%w: translation %s.short_description exceeds %d characters", ErrInvalidInput, loc, maxTranslationShortDescLen)
		}
		if utf8.RuneCountInString(desc) > maxTranslationDescriptionLen {
			return nil, fmt.Errorf("%w: translation %s.description exceeds %d characters", ErrInvalidInput, loc, maxTranslationDescriptionLen)
		}
		if utf8.RuneCountInString(seoTitle) > maxTranslationSEOTitleLen {
			return nil, fmt.Errorf("%w: translation %s.seo_title exceeds %d characters", ErrInvalidInput, loc, maxTranslationSEOTitleLen)
		}
		if utf8.RuneCountInString(seoDesc) > maxTranslationSEODescLen {
			return nil, fmt.Errorf("%w: translation %s.seo_description exceeds %d characters", ErrInvalidInput, loc, maxTranslationSEODescLen)
		}
		if name == "" && desc == "" && shortDesc == "" && seoTitle == "" && seoDesc == "" {
			delete(merged, loc)
			continue
		}
		merged[loc] = ProductTranslation{
			Name:             name,
			Description:      desc,
			ShortDescription: shortDesc,
			SEOTitle:         seoTitle,
			SEODescription:   seoDesc,
		}
	}
	return merged, nil
}

// MarshalCategoryTranslations encodes normalized category translations as JSONB text.
func MarshalCategoryTranslations(t map[string]CategoryTranslation) ([]byte, error) {
	if len(t) == 0 {
		return []byte("{}"), nil
	}
	return json.Marshal(t)
}

// MarshalProductTranslations encodes normalized product translations as JSONB text.
func MarshalProductTranslations(t map[string]ProductTranslation) ([]byte, error) {
	if len(t) == 0 {
		return []byte("{}"), nil
	}
	return json.Marshal(t)
}

// DecodeCategoryTranslations safely parses JSONB translations from PostgreSQL.
func DecodeCategoryTranslations(raw []byte) map[string]CategoryTranslation {
	if len(raw) == 0 {
		return nil
	}
	var out map[string]CategoryTranslation
	if err := json.Unmarshal(raw, &out); err != nil || len(out) == 0 {
		return nil
	}
	return out
}

// DecodeProductTranslations safely parses JSONB translations from PostgreSQL.
func DecodeProductTranslations(raw []byte) map[string]ProductTranslation {
	if len(raw) == 0 {
		return nil
	}
	var out map[string]ProductTranslation
	if err := json.Unmarshal(raw, &out); err != nil || len(out) == 0 {
		return nil
	}
	return out
}
