package themes

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestValidateThemeTranslations(t *testing.T) {
	reg := DefaultRegistry()

	t.Run("backward compatible when translations omitted", func(t *testing.T) {
		doc := DefaultThemeConfig(ThemeKeyMoto, "MotoZone", nil)
		validated, raw, err := ValidateThemeConfig(reg, ThemeKeyMoto, doc)
		if err != nil {
			t.Fatalf("expected valid default config: %v", err)
		}
		if validated.Translations != nil {
			t.Fatalf("expected nil translations, got %+v", validated.Translations)
		}
		if strings.Contains(string(raw), `"translations"`) {
			t.Fatalf("expected omitempty to exclude translations from JSON: %s", raw)
		}
	})

	t.Run("valid fr and ar overrides keyed by stable section id", func(t *testing.T) {
		doc := DefaultThemeConfig(ThemeKeyPulse, "PULSE", nil)
		doc.Translations = map[string]ThemeLocaleTranslation{
			"fr": {
				GlobalSettings: &ThemeGlobalCopyTranslation{
					Tagline:      "Drops rapides. Silhouettes fraîches.",
					Announcement: "DROP LIMITÉ EN LIGNE",
				},
				Sections: map[string]ThemeSectionCopyPatch{
					"hero-main": {
						Heading:         "MAÎTRISE L'INSTANT",
						Subheading:      "Nouvelle capsule disponible.",
						PrimaryCTALabel: "Voir le drop",
						Highlights:      []string{"Y2K", "Coupes amples"},
					},
				},
			},
			"ar": {
				Sections: map[string]ThemeSectionCopyPatch{
					"hero-main": {
						Heading: "اكتشف مجموعتنا",
					},
				},
			},
			"en": {
				// All blank entry should be dropped cleanly
				GlobalSettings: &ThemeGlobalCopyTranslation{Tagline: "   "},
			},
		}

		validated, raw, err := ValidateThemeConfig(reg, ThemeKeyPulse, doc)
		if err != nil {
			t.Fatalf("unexpected validation error: %v", err)
		}
		if len(validated.Translations) != 2 {
			t.Fatalf("expected 2 non-empty locales (fr, ar), got %d: %+v", len(validated.Translations), validated.Translations)
		}
		if validated.Translations["ar"].Sections["hero-main"].Heading != "اكتشف مجموعتنا" {
			t.Fatalf("arabic heading mismatch")
		}
		var roundTrip ThemeConfigDocument
		if err := json.Unmarshal(raw, &roundTrip); err != nil {
			t.Fatalf("unmarshal round-trip failed: %v", err)
		}
		if roundTrip.Translations["fr"].GlobalSettings.Announcement != "DROP LIMITÉ EN LIGNE" {
			t.Fatalf("round-trip announcement mismatch")
		}
	})

	t.Run("rejects unsupported locale", func(t *testing.T) {
		doc := DefaultThemeConfig(ThemeKeyMoto, "MotoZone", nil)
		doc.Translations = map[string]ThemeLocaleTranslation{
			"de": {GlobalSettings: &ThemeGlobalCopyTranslation{Tagline: "Hallo"}},
		}
		_, _, err := ValidateThemeConfig(reg, ThemeKeyMoto, doc)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput, got %v", err)
		}
	})

	t.Run("rejects invalid section id key", func(t *testing.T) {
		doc := DefaultThemeConfig(ThemeKeyMoto, "MotoZone", nil)
		doc.Translations = map[string]ThemeLocaleTranslation{
			"fr": {
				Sections: map[string]ThemeSectionCopyPatch{
					"../bad id": {Heading: "Nope"},
				},
			},
		}
		_, _, err := ValidateThemeConfig(reg, ThemeKeyMoto, doc)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput, got %v", err)
		}
	})

	t.Run("rejects oversized text and too many highlights", func(t *testing.T) {
		doc := DefaultThemeConfig(ThemeKeyMoto, "MotoZone", nil)
		doc.Translations = map[string]ThemeLocaleTranslation{
			"fr": {
				Sections: map[string]ThemeSectionCopyPatch{
					"hero-main": {
						Heading: strings.Repeat("a", maxHeadingLen+1),
					},
				},
			},
		}
		if _, _, err := ValidateThemeConfig(reg, ThemeKeyMoto, doc); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput for oversized heading, got %v", err)
		}

		doc.Translations = map[string]ThemeLocaleTranslation{
			"fr": {
				Sections: map[string]ThemeSectionCopyPatch{
					"hero-main": {
						Highlights: []string{"1", "2", "3", "4", "5"},
					},
				},
			},
		}
		if _, _, err := ValidateThemeConfig(reg, ThemeKeyMoto, doc); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput for >4 highlights, got %v", err)
		}
	})
}
