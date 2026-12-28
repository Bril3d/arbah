package stores

import (
	"encoding/json"
	"testing"
)

func TestNormalizeLocaleSettings(t *testing.T) {
	showFalse := false
	got, err := NormalizeLocaleSettings(UpdateLocaleSettingsInput{
		DefaultLocale:        "FR",
		EnabledLocales:       []string{"fr", "AR", "fr", "en"},
		ShowLanguageSwitcher: &showFalse,
	})
	if err != nil {
		t.Fatalf("expected valid locale settings, got %v", err)
	}
	if got.DefaultLocale != "fr" {
		t.Fatalf("expected default_locale=fr, got %q", got.DefaultLocale)
	}
	if len(got.EnabledLocales) != 3 || got.EnabledLocales[0] != "fr" || got.EnabledLocales[1] != "ar" || got.EnabledLocales[2] != "en" {
		t.Fatalf("unexpected deduplicated enabled_locales: %v", got.EnabledLocales)
	}
	if got.ShowLanguageSwitcher {
		t.Fatalf("expected show_language_switcher=false")
	}

	// Reject default not in enabled_locales
	if _, err := NormalizeLocaleSettings(UpdateLocaleSettingsInput{
		DefaultLocale:  "ar",
		EnabledLocales: []string{"en", "fr"},
	}); err == nil {
		t.Fatalf("expected error when default_locale is disabled")
	}

	// Reject unsupported locale
	if _, err := NormalizeLocaleSettings(UpdateLocaleSettingsInput{
		DefaultLocale:  "en",
		EnabledLocales: []string{"en", "es"},
	}); err == nil {
		t.Fatalf("expected error for unsupported locale")
	}

	// Reject empty enabled list
	if _, err := NormalizeLocaleSettings(UpdateLocaleSettingsInput{
		DefaultLocale:  "en",
		EnabledLocales: []string{},
	}); err == nil {
		t.Fatalf("expected error for empty enabled_locales")
	}
}

func TestParsePublicLocaleSettings(t *testing.T) {
	def := ParsePublicLocaleSettings(nil)
	if def.DefaultLocale != "en" || len(def.EnabledLocales) != 3 || !def.ShowLanguageSwitcher {
		t.Fatalf("unexpected defaults: %+v", def)
	}

	parsed := ParsePublicLocaleSettings(json.RawMessage(`{"locale":{"default_locale":"ar","enabled_locales":["ar","fr"],"show_language_switcher":true}}`))
	if parsed.DefaultLocale != "ar" || len(parsed.EnabledLocales) != 2 {
		t.Fatalf("unexpected parsed locale: %+v", parsed)
	}

	corrupt := ParsePublicLocaleSettings(json.RawMessage(`{"locale":{"default_locale":"de","enabled_locales":["de"]}}`))
	if corrupt.DefaultLocale != "en" || len(corrupt.EnabledLocales) != 3 {
		t.Fatalf("expected safe fallback on corrupt locale, got %+v", corrupt)
	}
}
