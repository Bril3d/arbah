package stores

import (
	"encoding/json"
	"fmt"
	"strings"
)

// SupportedLocaleCodes enumerates the initial supported storefront languages in canonical order.
var SupportedLocaleCodes = []string{"en", "fr", "ar"}

// LocaleSettings configures storefront internationalization without affecting currency or financial math.
// Persisted safely at public.store_settings.settings -> 'public' -> 'locale'.
type LocaleSettings struct {
	DefaultLocale        string   `json:"default_locale"`
	EnabledLocales       []string `json:"enabled_locales"`
	ShowLanguageSwitcher bool     `json:"show_language_switcher"`
}

// UpdateLocaleSettingsInput holds validated replacement parameters for store locale configuration.
type UpdateLocaleSettingsInput struct {
	DefaultLocale        string   `json:"default_locale"`
	EnabledLocales       []string `json:"enabled_locales"`
	ShowLanguageSwitcher *bool    `json:"show_language_switcher"`
}

// DefaultLocaleSettings returns the backward-compatible default when a store has not yet configured locales.
func DefaultLocaleSettings() LocaleSettings {
	return LocaleSettings{
		DefaultLocale:        "en",
		EnabledLocales:       append([]string(nil), SupportedLocaleCodes...),
		ShowLanguageSwitcher: true,
	}
}

// IsSupportedLocale reports whether code is an allowlisted storefront locale.
func IsSupportedLocale(code string) bool {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "en", "fr", "ar":
		return true
	default:
		return false
	}
}

// NormalizeLocaleSettings validates and normalizes merchant locale settings.
// default_locale must be supported and explicitly included in enabled_locales.
func NormalizeLocaleSettings(input UpdateLocaleSettingsInput) (LocaleSettings, error) {
	defaultLoc := strings.ToLower(strings.TrimSpace(input.DefaultLocale))
	if !IsSupportedLocale(defaultLoc) {
		return LocaleSettings{}, fmt.Errorf("%w: default_locale must be one of en, fr, ar", ErrInvalidInput)
	}
	if len(input.EnabledLocales) == 0 {
		return LocaleSettings{}, fmt.Errorf("%w: enabled_locales must contain at least one supported locale", ErrInvalidInput)
	}

	seen := make(map[string]struct{}, len(input.EnabledLocales))
	enabled := make([]string, 0, len(input.EnabledLocales))
	for _, raw := range input.EnabledLocales {
		loc := strings.ToLower(strings.TrimSpace(raw))
		if !IsSupportedLocale(loc) {
			return LocaleSettings{}, fmt.Errorf("%w: unsupported locale %q (allowed: en, fr, ar)", ErrInvalidInput, raw)
		}
		if _, dup := seen[loc]; dup {
			continue
		}
		seen[loc] = struct{}{}
		enabled = append(enabled, loc)
	}
	if _, ok := seen[defaultLoc]; !ok {
		return LocaleSettings{}, fmt.Errorf("%w: default_locale %q must be included in enabled_locales", ErrInvalidInput, defaultLoc)
	}

	showSwitcher := true
	if input.ShowLanguageSwitcher != nil {
		showSwitcher = *input.ShowLanguageSwitcher
	}

	return LocaleSettings{
		DefaultLocale:        defaultLoc,
		EnabledLocales:       enabled,
		ShowLanguageSwitcher: showSwitcher,
	}, nil
}

// ParsePublicLocaleSettings extracts and safely normalizes locale settings from a store's
// public_settings JSON object, falling back to DefaultLocaleSettings() when absent or malformed.
func ParsePublicLocaleSettings(publicSettings json.RawMessage) LocaleSettings {
	defaults := DefaultLocaleSettings()
	if len(publicSettings) == 0 {
		return defaults
	}
	var wrapper struct {
		Locale *struct {
			DefaultLocale        string   `json:"default_locale"`
			EnabledLocales       []string `json:"enabled_locales"`
			ShowLanguageSwitcher *bool    `json:"show_language_switcher"`
		} `json:"locale"`
	}
	if err := json.Unmarshal(publicSettings, &wrapper); err != nil || wrapper.Locale == nil {
		return defaults
	}
	normalized, err := NormalizeLocaleSettings(UpdateLocaleSettingsInput{
		DefaultLocale:        wrapper.Locale.DefaultLocale,
		EnabledLocales:       wrapper.Locale.EnabledLocales,
		ShowLanguageSwitcher: wrapper.Locale.ShowLanguageSwitcher,
	})
	if err != nil {
		return defaults
	}
	return normalized
}
