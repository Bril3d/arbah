package themes

import (
	"errors"
	"strings"
	"testing"
)

func TestRecommendationRegistry_ValidateDefault(t *testing.T) {
	rr := DefaultRecommendationRegistry()
	themeReg := DefaultRegistry()

	if err := rr.ValidateAgainst(themeReg); err != nil {
		t.Fatalf("default recommendation registry must validate against default theme registry: %v", err)
	}

	// Verify all 11 registration categories from apps/marketing are explicitly mapped.
	expectedCategories := []string{
		"fashion",
		"electronics",
		"food_groceries",
		"beauty_cosmetics",
		"home_living",
		"sports",
		"accessories",
		"automotive",
		"health_wellness",
		"gifts_handmade",
		"other",
	}
	got := make(map[string]bool, len(rr.List()))
	for _, r := range rr.List() {
		got[r.BusinessType] = true
	}
	for _, cat := range expectedCategories {
		if !got[cat] {
			t.Errorf("missing explicit recommendation rule for registration category %q", cat)
		}
	}
}

func TestRecommendationRegistry_PreferredPlannedFallsBackSafely(t *testing.T) {
	rr := DefaultRecommendationRegistry()
	themeReg := DefaultRegistry()

	// All 5 core themes are now implemented; verify default lookup maps home_living -> maison.
	if rec, err := rr.Resolve(themeReg, "home_living", "Dar El Bey"); err != nil {
		t.Fatalf("home_living: unexpected Resolve error: %v", err)
	} else if rec.ThemeKey != ThemeKeyMaison || rec.PresetKey != PresetHomeLiving {
		t.Errorf("home_living resolved (%q, %q), want (maison, home_living)", rec.ThemeKey, rec.PresetKey)
	}
}

func TestRecommendationRegistry_FutureThemeActivationRequiresNoOnboardingChange(t *testing.T) {
	rr := DefaultRecommendationRegistry()

	// Simulate flipping Atelier from ThemeStatusPlanned/false to ThemeStatusImplemented/true.
	futureReg, err := NewRegistry(
		ThemeMetadata{
			Key:           ThemeKeyMoto,
			Name:          "Moto Flagship",
			Version:       "1.0.0",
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
			Name:          "Atelier",
			Version:       "2.0.0",
			Status:        ThemeStatusImplemented,
			Selectable:    true,
			FontPresets:   []string{"atelier_serif", "moto_industrial", "editorial", "modern"},
			RadiusPresets: []string{"rounded", "sharp", "soft"},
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
		ThemeMetadata{
			Key:           ThemeKeyMotion,
			Name:          "Motion Athletic",
			Version:       "1.0.0",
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
	if err != nil {
		t.Fatalf("failed to construct future registry: %v", err)
	}

	if err := rr.ValidateAgainst(futureReg); err != nil {
		t.Fatalf("validation failed against future registry: %v", err)
	}

	// beauty_cosmetics should now automatically receive Atelier 2.0.0.
	rec, err := rr.Resolve(futureReg, "beauty_cosmetics", "Noor Botanics")
	if err != nil {
		t.Fatalf("expected Atelier resolution: %v", err)
	}
	if rec.ThemeKey != ThemeKeyAtelier {
		t.Errorf("beauty_cosmetics resolved=%q, want %q", rec.ThemeKey, ThemeKeyAtelier)
	}
	if rec.ThemeVersion != "2.0.0" {
		t.Errorf("beauty_cosmetics version=%q, want 2.0.0", rec.ThemeVersion)
	}
	if _, _, err := ValidateThemeConfig(futureReg, rec.ThemeKey, rec.Config); err != nil {
		t.Fatalf("activated Atelier starter config must pass strict validation: %v", err)
	}

	// home_living prefers Maison, which is still planned, so it MUST still fall back safely to Pulse.
	homeRec, err := rr.Resolve(futureReg, "home_living", "Dar El Bey")
	if err != nil {
		t.Fatalf("expected safe fallback for home_living: %v", err)
	}
	if homeRec.ThemeKey != ThemeKeyPulse {
		t.Errorf("home_living resolved=%q, want %q while Maison is planned", homeRec.ThemeKey, ThemeKeyPulse)
	}
}

func TestRecommendationRegistry_RejectsInvalidReferencesAndUnselectableFallback(t *testing.T) {
	themeReg := DefaultRegistry()

	badPreferred := NewRecommendationRegistry(
		ThemeRecommendationRule{
			BusinessType:    "other",
			PreferredTheme:  ThemeKey("nonexistent"),
			PreferredPreset: PresetGeneral,
			FallbackTheme:   ThemeKeyPulse,
			FallbackPreset:  PresetGeneral,
		},
	)
	if err := badPreferred.ValidateAgainst(themeReg); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput for unknown preferred theme, got %v", err)
	}

	// Construct an isolated registry where maison is marked planned to verify safe fallback.
	plannedFallback := NewRecommendationRegistry(
		ThemeRecommendationRule{
			BusinessType:    "other",
			PreferredTheme:  ThemeKeyMaison,
			PreferredPreset: PresetHomeLiving,
			FallbackTheme:   ThemeKeyMaison, // planned in plannedOnlyReg below
			FallbackPreset:  PresetHomeLiving,
		},
	)
	plannedOnlyReg, _ := NewRegistry(
		ThemeMetadata{
			Key: ThemeKeyMaison, Name: "Maison", Version: "1.0.0",
			Status: ThemeStatusPlanned, Selectable: false,
			FontPresets: []string{"maison_sans"}, RadiusPresets: []string{"soft"},
			AllowedSections: map[PageKey][]string{
				PageKeyHome: append([]string(nil), defaultHomeAllowedSections...),
			},
		},
	)
	if err := plannedFallback.ValidateAgainst(plannedOnlyReg); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput for planned fallback theme, got %v", err)
	}

	if _, err := plannedFallback.Resolve(plannedOnlyReg, "other", "Test"); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("expected Resolve to fail closed when fallback is not selectable, got %v", err)
	}
}

func TestRecommendationRegistry_UnknownCategoryAndNestedTranslations(t *testing.T) {
	rr := DefaultRecommendationRegistry()
	themeReg := DefaultRegistry()

	rec, err := rr.Resolve(themeReg, "future_unmapped_vertical", "Souk Nova")
	if err != nil {
		t.Fatalf("unknown category should resolve default rule cleanly: %v", err)
	}
	if rec.ThemeKey != ThemeKeyPulse || rec.PresetKey != PresetGeneral {
		t.Errorf("got (%q, %q), want (pulse, general)", rec.ThemeKey, rec.PresetKey)
	}

	// Verify nested callouts & feature_strip.items translations are emitted & validated for FR/AR.
	for _, cat := range []string{"fashion", "beauty_cosmetics", "home_living", "electronics", "other"} {
		r, err := rr.Resolve(themeReg, cat, "Test Store")
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", cat, err)
		}
		for _, loc := range []string{"fr", "ar"} {
			tr, ok := r.Config.Translations[loc]
			if !ok {
				t.Fatalf("%s: missing %s translation", cat, loc)
			}
			storyPatch := tr.Sections["brand-story"]
			if len(storyPatch.Callouts) == 0 {
				t.Errorf("%s (%s): expected translated brand-story callouts", cat, loc)
			}
			stripPatch := tr.Sections["store-standards"]
			if len(stripPatch.Items) == 0 {
				t.Errorf("%s (%s): expected translated store-standards items", cat, loc)
			}
			for _, it := range stripPatch.Items {
				if strings.TrimSpace(it.Title) == "" || strings.TrimSpace(it.Description) == "" {
					t.Errorf("%s (%s): empty translated feature_strip item field: %+v", cat, loc, it)
				}
			}
		}
	}
}
