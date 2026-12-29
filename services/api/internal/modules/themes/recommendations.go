package themes

import (
	"fmt"
	"strings"
)

// ThemeRecommendationRule maps a merchant registration business_type to its
// preferred dedicated theme/preset and a safe, implemented fallback theme/preset.
//
// When a preferred theme (such as Atelier or Maison) flips from ThemeStatusPlanned
// to ThemeStatusImplemented + Selectable: true in ThemeRegistry, future registrations
// automatically receive it without modifying onboarding code or existing stores.
type ThemeRecommendationRule struct {
	BusinessType    string    `json:"business_type"`
	PreferredTheme  ThemeKey  `json:"preferred_theme"`
	PreferredPreset PresetKey `json:"preferred_preset"`
	FallbackTheme   ThemeKey  `json:"fallback_theme"`
	FallbackPreset  PresetKey `json:"fallback_preset"`
}

// RecommendationRegistry holds the centralized, immutable mapping from business
// categories to preferred/fallback themes and starter presets.
type RecommendationRegistry struct {
	rules       map[string]ThemeRecommendationRule
	order       []string
	defaultRule ThemeRecommendationRule
}

// DefaultRecommendationRegistry returns the canonical category-to-theme mapping
// aligned with the 11 registration business types in apps/marketing.
func DefaultRecommendationRegistry() *RecommendationRegistry {
	return NewRecommendationRegistry(
		ThemeRecommendationRule{
			BusinessType:    "other",
			PreferredTheme:  ThemeKeyPulse,
			PreferredPreset: PresetGeneral,
			FallbackTheme:   ThemeKeyPulse,
			FallbackPreset:  PresetGeneral,
		},
		ThemeRecommendationRule{
			BusinessType:    "fashion",
			PreferredTheme:  ThemeKeyPulse,
			PreferredPreset: PresetFashion,
			FallbackTheme:   ThemeKeyPulse,
			FallbackPreset:  PresetFashion,
		},
		ThemeRecommendationRule{
			BusinessType:    "electronics",
			PreferredTheme:  ThemeKeyVolt,
			PreferredPreset: PresetElectronics,
			FallbackTheme:   ThemeKeyPulse,
			FallbackPreset:  PresetElectronics,
		},
		ThemeRecommendationRule{
			BusinessType:    "food_groceries",
			PreferredTheme:  ThemeKeyPulse,
			PreferredPreset: PresetGeneral,
			FallbackTheme:   ThemeKeyPulse,
			FallbackPreset:  PresetGeneral,
		},
		ThemeRecommendationRule{
			BusinessType:    "beauty_cosmetics",
			PreferredTheme:  ThemeKeyAtelier,
			PreferredPreset: PresetBeauty,
			FallbackTheme:   ThemeKeyPulse,
			FallbackPreset:  PresetBeauty,
		},
		ThemeRecommendationRule{
			BusinessType:    "home_living",
			PreferredTheme:  ThemeKeyMaison,
			PreferredPreset: PresetHomeLiving,
			FallbackTheme:   ThemeKeyPulse,
			FallbackPreset:  PresetHomeLiving,
		},
		ThemeRecommendationRule{
			BusinessType:    "sports",
			PreferredTheme:  ThemeKeyMotion,
			PreferredPreset: PresetElectronics,
			FallbackTheme:   ThemeKeyPulse,
			FallbackPreset:  PresetElectronics,
		},
		ThemeRecommendationRule{
			BusinessType:    "accessories",
			PreferredTheme:  ThemeKeyPulse,
			PreferredPreset: PresetFashion,
			FallbackTheme:   ThemeKeyPulse,
			FallbackPreset:  PresetFashion,
		},
		ThemeRecommendationRule{
			BusinessType:    "automotive",
			PreferredTheme:  ThemeKeyMoto,
			PreferredPreset: PresetAutomotive,
			FallbackTheme:   ThemeKeyPulse,
			FallbackPreset:  PresetGeneral,
		},
		ThemeRecommendationRule{
			BusinessType:    "health_wellness",
			PreferredTheme:  ThemeKeyAtelier,
			PreferredPreset: PresetBeauty,
			FallbackTheme:   ThemeKeyPulse,
			FallbackPreset:  PresetBeauty,
		},
		ThemeRecommendationRule{
			BusinessType:    "gifts_handmade",
			PreferredTheme:  ThemeKeyPulse,
			PreferredPreset: PresetHomeLiving,
			FallbackTheme:   ThemeKeyPulse,
			FallbackPreset:  PresetHomeLiving,
		},
	)
}

// NewRecommendationRegistry constructs an immutable RecommendationRegistry with an explicit default rule.
func NewRecommendationRegistry(defaultRule ThemeRecommendationRule, rules ...ThemeRecommendationRule) *RecommendationRegistry {
	rr := &RecommendationRegistry{
		rules:       make(map[string]ThemeRecommendationRule, len(rules)+1),
		order:       make([]string, 0, len(rules)+1),
		defaultRule: normalizeRule(defaultRule),
	}
	all := append([]ThemeRecommendationRule{defaultRule}, rules...)
	for _, raw := range all {
		r := normalizeRule(raw)
		if r.BusinessType == "" {
			continue
		}
		if _, exists := rr.rules[r.BusinessType]; !exists {
			rr.order = append(rr.order, r.BusinessType)
		}
		rr.rules[r.BusinessType] = r
	}
	return rr
}

func normalizeRule(r ThemeRecommendationRule) ThemeRecommendationRule {
	r.BusinessType = strings.ToLower(strings.TrimSpace(r.BusinessType))
	r.PreferredTheme = ThemeKey(strings.ToLower(strings.TrimSpace(string(r.PreferredTheme))))
	r.FallbackTheme = ThemeKey(strings.ToLower(strings.TrimSpace(string(r.FallbackTheme))))
	return r
}

// List returns all registered recommendation rules in deterministic order.
func (rr *RecommendationRegistry) List() []ThemeRecommendationRule {
	if rr == nil {
		return nil
	}
	out := make([]ThemeRecommendationRule, 0, len(rr.order))
	for _, bt := range rr.order {
		out = append(out, rr.rules[bt])
	}
	return out
}

// LookupRule returns the rule for businessType, or the safe default rule when unknown/empty.
func (rr *RecommendationRegistry) LookupRule(businessType string) ThemeRecommendationRule {
	if rr == nil {
		return ThemeRecommendationRule{
			BusinessType:    "other",
			PreferredTheme:  ThemeKeyPulse,
			PreferredPreset: PresetGeneral,
			FallbackTheme:   ThemeKeyPulse,
			FallbackPreset:  PresetGeneral,
		}
	}
	key := strings.ToLower(strings.TrimSpace(businessType))
	if rule, ok := rr.rules[key]; ok {
		return rule
	}
	return rr.defaultRule
}

// ValidateAgainst verifies every rule references known themes in themeReg and
// that every FallbackTheme is currently implemented and selectable.
func (rr *RecommendationRegistry) ValidateAgainst(themeReg *ThemeRegistry) error {
	if rr == nil {
		return fmt.Errorf("%w: recommendation registry must not be nil", ErrInvalidInput)
	}
	if themeReg == nil {
		return fmt.Errorf("%w: theme registry must not be nil", ErrInvalidInput)
	}
	for _, rule := range rr.List() {
		if _, ok := themeReg.Lookup(rule.PreferredTheme); !ok {
			return fmt.Errorf("%w: rule %q references unknown preferred theme %q", ErrInvalidInput, rule.BusinessType, rule.PreferredTheme)
		}
		fbMeta, ok := themeReg.Lookup(rule.FallbackTheme)
		if !ok {
			return fmt.Errorf("%w: rule %q references unknown fallback theme %q", ErrInvalidInput, rule.BusinessType, rule.FallbackTheme)
		}
		if fbMeta.Status != ThemeStatusImplemented || !fbMeta.Selectable {
			return fmt.Errorf("%w: rule %q fallback theme %q must be implemented and selectable", ErrInvalidInput, rule.BusinessType, rule.FallbackTheme)
		}
	}
	return nil
}

// Resolve selects the preferred theme if implemented and selectable in themeReg;
// otherwise falls back safely to the rule's FallbackTheme + FallbackPreset.
// It NEVER returns a planned or unrenderable theme.
func (rr *RecommendationRegistry) Resolve(themeReg *ThemeRegistry, businessType, storeName string) (ThemeRecommendation, error) {
	if themeReg == nil {
		return ThemeRecommendation{}, fmt.Errorf("%w: theme registry must not be nil", ErrInvalidInput)
	}
	rule := rr.LookupRule(businessType)

	chosenTheme := rule.FallbackTheme
	chosenPreset := rule.FallbackPreset

	if meta, ok := themeReg.Lookup(rule.PreferredTheme); ok && meta.Status == ThemeStatusImplemented && meta.Selectable {
		chosenTheme = rule.PreferredTheme
		chosenPreset = rule.PreferredPreset
	}

	chosenMeta, ok := themeReg.Lookup(chosenTheme)
	if !ok || chosenMeta.Status != ThemeStatusImplemented || !chosenMeta.Selectable {
		return ThemeRecommendation{}, fmt.Errorf("%w: no implemented selectable theme available for business_type %q", ErrInvalidInput, businessType)
	}

	brandName := strings.TrimSpace(storeName)
	if brandName == "" {
		brandName = "Arbah Store"
	}
	brandName = truncateRunes(brandName, maxBrandNameLen)

	var doc ThemeConfigDocument
	if chosenTheme == ThemeKeyMoto && chosenPreset == PresetAutomotive {
		doc = DefaultThemeConfig(ThemeKeyMoto, brandName, nil)
	} else if chosenTheme == ThemeKeyVolt && chosenPreset == PresetElectronics {
		doc = DefaultThemeConfig(ThemeKeyVolt, brandName, nil)
	} else if chosenTheme == ThemeKeyAtelier && chosenPreset == PresetBeauty {
		doc = DefaultThemeConfig(ThemeKeyAtelier, brandName, nil)
	} else if chosenTheme == ThemeKeyMaison && chosenPreset == PresetHomeLiving {
		doc = DefaultThemeConfig(ThemeKeyMaison, brandName, nil)
	} else if chosenTheme == ThemeKeyMotion {
		doc = DefaultThemeConfig(ThemeKeyMotion, brandName, nil)
	} else {
		spec := starterSpecFor(chosenPreset)
		spec.ThemeKey = chosenTheme
		doc = buildStarterConfig(brandName, spec)
	}

	return ThemeRecommendation{
		ThemeKey:     chosenTheme,
		ThemeVersion: chosenMeta.Version,
		PresetKey:    chosenPreset,
		Config:       doc,
	}, nil
}
