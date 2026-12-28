package catalog

import "testing"

func TestNormalizeCategoryTranslations(t *testing.T) {
	got, err := NormalizeCategoryTranslations(map[string]CategoryTranslation{
		"FR": {Name: "  Casques  ", Description: "  Protection  "},
		"ar": {Name: "خوذات"},
		"en": {Name: "   ", Description: ""},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected blank locale dropped, got %+v", got)
	}
	if got["fr"].Name != "Casques" || got["ar"].Name != "خوذات" {
		t.Fatalf("unexpected normalized values: %+v", got)
	}

	if _, err := NormalizeCategoryTranslations(map[string]CategoryTranslation{
		"de": {Name: "Helme"},
	}); err == nil {
		t.Fatalf("expected unsupported locale error")
	}
}

func TestNormalizeProductTranslations(t *testing.T) {
	got, err := NormalizeProductTranslations(map[string]ProductTranslation{
		"fr": {Name: "Gants moto", ShortDescription: "Cuir", SEOTitle: "Gants"},
		"ar": {Name: "قفازات دراجة", Description: "جلد طبيعي"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got["fr"].ShortDescription != "Cuir" || got["ar"].Name != "قفازات دراجة" {
		t.Fatalf("unexpected product translations: %+v", got)
	}
	if _, err := NormalizeProductTranslations(map[string]ProductTranslation{
		"es": {Name: "Guantes"},
	}); err == nil {
		t.Fatalf("expected unsupported locale error")
	}
}
