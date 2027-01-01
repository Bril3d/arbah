package themes

import (
	"strings"
	"testing"
)

func TestResolvePresetForBusinessType(t *testing.T) {
	cases := []struct {
		businessType string
		wantPreset   PresetKey
		wantTheme    ThemeKey
	}{
		{"fashion", PresetFashion, ThemeKeyPulse},
		{"accessories", PresetFashion, ThemeKeyPulse},
		{"beauty_cosmetics", PresetBeauty, ThemeKeyAtelier},
		{"health_wellness", PresetBeauty, ThemeKeyAtelier},
		{"home_living", PresetHomeLiving, ThemeKeyMaison},
		{"gifts_handmade", PresetHomeLiving, ThemeKeyPulse},
		{"automotive", PresetAutomotive, ThemeKeyMoto},
		{"electronics", PresetElectronics, ThemeKeyVolt},
		{"sports", PresetElectronics, ThemeKeyMotion},
		{"food_groceries", PresetGeneral, ThemeKeyPulse},
		{"other", PresetGeneral, ThemeKeyPulse},
		{"unknown_future_category", PresetGeneral, ThemeKeyPulse},
		{"", PresetGeneral, ThemeKeyPulse},
	}

	reg := DefaultRegistry()
	for _, tc := range cases {
		rec := RecommendForBusinessType(tc.businessType, "Test Store")
		if rec.PresetKey != tc.wantPreset {
			t.Errorf("businessType=%q preset=%q, want %q", tc.businessType, rec.PresetKey, tc.wantPreset)
		}
		if rec.ThemeKey != tc.wantTheme {
			t.Errorf("businessType=%q theme=%q, want %q", tc.businessType, rec.ThemeKey, tc.wantTheme)
		}
		meta, ok := reg.Lookup(rec.ThemeKey)
		if !ok || !meta.Selectable {
			t.Fatalf("recommended theme %q must be registered and selectable", rec.ThemeKey)
		}

		// Every preset config MUST pass full strict theme validation (no silent fallback!).
		raw, err := MarshalConfigJSON(rec.ThemeKey, rec.Config)
		if err != nil {
			t.Fatalf("businessType=%q failed strict validation: %v", tc.businessType, err)
		}
		if len(raw) == 0 {
			t.Fatalf("businessType=%q produced empty config JSON", tc.businessType)
		}

		// Non-automotive presets must never contain motorcycle copy or fake stats/countdowns.
		lower := strings.ToLower(string(raw))
		if tc.wantPreset != PresetAutomotive {
			for _, forbidden := range []string{"motorcycle", "workshop", "oem & aftermarket", "city rebels", "own the now", "10,000 happy", "4.9/5"} {
				if strings.Contains(lower, forbidden) {
					t.Errorf("businessType=%q preset=%q leaked forbidden copy %q", tc.businessType, tc.wantPreset, forbidden)
				}
			}
			// Must ship EN, FR, and AR localized starter copy.
			if _, hasFR := rec.Config.Translations["fr"]; !hasFR {
				t.Errorf("businessType=%q missing fr translation", tc.businessType)
			}
			if _, hasAR := rec.Config.Translations["ar"]; !hasAR {
				t.Errorf("businessType=%q missing ar translation", tc.businessType)
			}
		}
	}
}

func TestValidateStarterAssetURLs(t *testing.T) {
	valid := []string{
		"/images/starter/fashion-hero.webp",
		"/images/starter/beauty-hero.webp",
		"/images/starter/home-hero.webp",
		"/images/starter/electronics-hero.webp",
		"/images/starter/general-hero.webp",
	}
	for _, u := range valid {
		if _, err := ValidateAssetURL(u); err != nil {
			t.Errorf("expected valid starter asset URL %q, got %v", u, err)
		}
	}

	invalid := []string{
		"/images/starter/../secret.webp",
		"/images/starter/evil.svg",
		"/images/starter/foo.webp?x=1",
		"/images/other/foo.webp",
		"//evil.com/a.webp",
	}
	for _, u := range invalid {
		if _, err := ValidateAssetURL(u); err == nil {
			t.Errorf("expected invalid asset URL %q to be rejected", u)
		}
	}
}
