package catalog

import (
	"errors"
	"testing"
)

func TestDecimalPriceAndCompareAtValidation(t *testing.T) {
	valid := []struct {
		in        string
		wantStr   string
		wantMinor int64
	}{
		{"0", "0.00", 0},
		{"19.9", "19.90", 1990},
		{"19.99", "19.99", 1999},
		{" 1000.00 ", "1000.00", 100000},
	}
	for _, tc := range valid {
		gotStr, gotMinor, err := ParseDecimalPrice(tc.in, "price")
		if err != nil {
			t.Fatalf("ParseDecimalPrice(%q) unexpected error: %v", tc.in, err)
		}
		if gotStr != tc.wantStr || gotMinor != tc.wantMinor {
			t.Errorf("ParseDecimalPrice(%q) = (%q, %d), want (%q, %d)", tc.in, gotStr, gotMinor, tc.wantStr, tc.wantMinor)
		}
	}

	for _, bad := range []string{"", "-1.00", "19.999", "abc", "12.3.4", "1e5"} {
		if _, _, err := ParseDecimalPrice(bad, "price"); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("ParseDecimalPrice(%q) expected ErrInvalidInput, got %v", bad, err)
		}
	}

	if got, err := ValidateCompareAtPrice("19.99", "25.00"); err != nil || got != "25.00" {
		t.Fatalf("ValidateCompareAtPrice valid failed: got=%q err=%v", got, err)
	}
	if _, err := ValidateCompareAtPrice("19.99", "15.00"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput when compare_at_price < price, got %v", err)
	}
}

func TestNormalizeVariantOptions(t *testing.T) {
	_, sig1, err := NormalizeVariantOptions(map[string]string{"Size": "M", "Color": "Black"})
	if err != nil {
		t.Fatalf("NormalizeVariantOptions error: %v", err)
	}
	_, sig2, err := NormalizeVariantOptions(map[string]string{" color ": "black", "SIZE": " m "})
	if err != nil {
		t.Fatalf("NormalizeVariantOptions error: %v", err)
	}
	if sig1 != sig2 {
		t.Fatalf("signatures should match regardless of key order/casing: %q vs %q", sig1, sig2)
	}

	if _, _, err := NormalizeVariantOptions(map[string]string{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for empty options, got %v", err)
	}
	if _, _, err := NormalizeVariantOptions(map[string]string{"Size": "M", "size": "L"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for duplicate case-insensitive keys, got %v", err)
	}
}

func TestNormalizeProductFilter(t *testing.T) {
	minP, maxP := "10", "50.5"
	f, err := NormalizeProductFilter(ProductFilter{
		Page:     2,
		Limit:    25,
		Search:   " tee ",
		Sort:     "PRICE_ASC",
		MinPrice: &minP,
		MaxPrice: &maxP,
	}, false)
	if err != nil {
		t.Fatalf("NormalizeProductFilter error: %v", err)
	}
	if f.Page != 2 || f.Limit != 25 || f.Search != "tee" || f.Sort != "price_asc" || *f.MinPrice != "10.00" || *f.MaxPrice != "50.50" {
		t.Fatalf("unexpected normalized filter: %+v", f)
	}

	badMin, badMax := "50", "10"
	if _, err := NormalizeProductFilter(ProductFilter{MinPrice: &badMin, MaxPrice: &badMax}, false); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for min_price > max_price, got %v", err)
	}
	if _, err := NormalizeProductFilter(ProductFilter{Sort: "random()"}, false); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for invalid sort, got %v", err)
	}
}
