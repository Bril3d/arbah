package pricing

import (
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"

	"github.com/Bril3d/arbah/services/api/internal/modules/catalog"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
)

const (
	rateScale = int64(1_000_000) // 100.0000% = 1,000,000 parts-per-million
)

var (
	countryRegex      = regexp.MustCompile(`^[A-Z]{2}$`)
	discountCodeRegex = regexp.MustCompile(`^[A-Z0-9_-]{3,40}$`)
	rateRegex         = regexp.MustCompile(`^\d{1,3}(?:\.\d{1,4})?$`)
	postalRangeRegex  = regexp.MustCompile(`^([A-Z0-9]+)-([A-Z0-9]+)$`)
)

// ParseRatePercent parses a 0..100 percentage string (up to 4 fractional digits) into
// its canonical 4-decimal string and scaled integer parts-per-million (where 100% = 1,000,000).
func ParseRatePercent(raw, field string) (string, int64, error) {
	s := strings.TrimSpace(raw)
	if !rateRegex.MatchString(s) {
		return "", 0, fmt.Errorf("%w: %s must be a decimal percentage between 0 and 100 with up to 4 decimal places", ErrInvalidInput, field)
	}
	wholeStr := s
	fracStr := "0000"
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		wholeStr = s[:dot]
		fracStr = s[dot+1:]
		for len(fracStr) < 4 {
			fracStr += "0"
		}
	}
	whole, err := strconv.ParseInt(wholeStr, 10, 64)
	if err != nil {
		return "", 0, fmt.Errorf("%w: invalid %s", ErrInvalidInput, field)
	}
	frac, err := strconv.ParseInt(fracStr, 10, 64)
	if err != nil {
		return "", 0, fmt.Errorf("%w: invalid %s", ErrInvalidInput, field)
	}
	ppm := whole*10_000 + frac
	if ppm < 0 || ppm > rateScale {
		return "", 0, fmt.Errorf("%w: %s must be between 0 and 100", ErrInvalidInput, field)
	}
	return fmt.Sprintf("%d.%04d", whole, frac), ppm, nil
}

// RoundHalfUpDiv computes round(num / den) with ties (>= 0.5) rounded half-up using big.Int
// to eliminate int64 overflow and floating-point inaccuracy.
func RoundHalfUpDiv(num, den int64) int64 {
	if den <= 0 || num <= 0 {
		return 0
	}
	n := big.NewInt(num)
	d := big.NewInt(den)
	half := new(big.Int).Div(d, big.NewInt(2))
	n.Add(n, half)
	q := new(big.Int).Div(n, d)
	return q.Int64()
}

// RoundHalfUpMulDiv computes round((a * b) / den) with big.Int half-up rounding.
func RoundHalfUpMulDiv(a, b, den int64) int64 {
	if a <= 0 || b <= 0 || den <= 0 {
		return 0
	}
	num := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	d := big.NewInt(den)
	half := new(big.Int).Div(d, big.NewInt(2))
	num.Add(num, half)
	return new(big.Int).Div(num, d).Int64()
}

// FormatMinor formats non-negative minor units as a 2-decimal currency string.
func FormatMinor(minor int64) string {
	if minor < 0 {
		minor = 0
	}
	return fmt.Sprintf("%d.%02d", minor/100, minor%100)
}

// NormalizeCountryCode validates an ISO 2-letter country code.
func NormalizeCountryCode(raw, field string) (string, error) {
	c := strings.ToUpper(strings.TrimSpace(raw))
	if !countryRegex.MatchString(c) {
		return "", fmt.Errorf("%w: %s must be a 2-letter ISO country code", ErrInvalidInput, field)
	}
	return c, nil
}

// NormalizeDiscountCode validates and uppercases a customer-facing discount code.
func NormalizeDiscountCode(raw string) (string, error) {
	c := strings.ToUpper(strings.TrimSpace(raw))
	if !discountCodeRegex.MatchString(c) {
		return "", fmt.Errorf("%w: discount code must be 3-40 uppercase alphanumeric, '_' or '-' characters", ErrInvalidInput)
	}
	return c, nil
}

// NormalizeDestination validates shipping/tax lookup destination input.
func NormalizeDestination(in Destination) (Destination, error) {
	country, err := NormalizeCountryCode(in.CountryCode, "country_code")
	if err != nil {
		return Destination{}, err
	}
	region := strings.ToUpper(strings.TrimSpace(in.RegionCode))
	if len([]rune(region)) > 50 {
		return Destination{}, fmt.Errorf("%w: region_code must not exceed 50 characters", ErrInvalidInput)
	}
	postal := strings.ToUpper(strings.TrimSpace(in.PostalCode))
	if len([]rune(postal)) > 32 {
		return Destination{}, fmt.Errorf("%w: postal_code must not exceed 32 characters", ErrInvalidInput)
	}
	return Destination{
		CountryCode: country,
		RegionCode:  region,
		PostalCode:  postal,
	}, nil
}

// MatchesPostalPattern checks exact match, trailing '*' prefix match, or numeric range match.
func MatchesPostalPattern(pattern, postal string) bool {
	p := strings.ToUpper(strings.TrimSpace(pattern))
	if p == "" || p == "*" {
		return true
	}
	target := strings.ToUpper(strings.TrimSpace(postal))
	if target == "" {
		return false
	}
	if strings.HasSuffix(p, "*") {
		prefix := strings.TrimSuffix(p, "*")
		return strings.HasPrefix(target, prefix)
	}
	if m := postalRangeRegex.FindStringSubmatch(p); len(m) == 3 {
		lowNum, err1 := strconv.ParseInt(m[1], 10, 64)
		highNum, err2 := strconv.ParseInt(m[2], 10, 64)
		valNum, err3 := strconv.ParseInt(target, 10, 64)
		if err1 == nil && err2 == nil && err3 == nil {
			return valNum >= lowNum && valNum <= highNum
		}
		return target >= m[1] && target <= m[2]
	}
	return target == p
}

// ZonesOverlap detects ambiguous overlapping enabled shipping zones for the same store.
func ZonesOverlap(a, b ShippingZone) bool {
	if !a.Enabled || !b.Enabled {
		return false
	}
	if !slicesIntersect(a.Countries, b.Countries) {
		return false
	}
	// Regions overlap if either matches whole country (empty) or share any region.
	if len(a.Regions) > 0 && len(b.Regions) > 0 && !slicesIntersect(a.Regions, b.Regions) {
		return false
	}
	// Postal patterns overlap if either matches any postal (empty) or share/intersect patterns.
	if len(a.PostalPatterns) > 0 && len(b.PostalPatterns) > 0 && !postalSetsOverlap(a.PostalPatterns, b.PostalPatterns) {
		return false
	}
	return true
}

func slicesIntersect(a, b []string) bool {
	set := make(map[string]struct{}, len(a))
	for _, x := range a {
		set[strings.ToUpper(strings.TrimSpace(x))] = struct{}{}
	}
	for _, y := range b {
		if _, ok := set[strings.ToUpper(strings.TrimSpace(y))]; ok {
			return true
		}
	}
	return false
}

func postalSetsOverlap(a, b []string) bool {
	for _, pa := range a {
		for _, pb := range b {
			na := strings.ToUpper(strings.TrimSpace(pa))
			nb := strings.ToUpper(strings.TrimSpace(pb))
			if na == nb || na == "*" || nb == "*" {
				return true
			}
			if strings.HasSuffix(na, "*") && strings.HasPrefix(nb, strings.TrimSuffix(na, "*")) {
				return true
			}
			if strings.HasSuffix(nb, "*") && strings.HasPrefix(na, strings.TrimSuffix(nb, "*")) {
				return true
			}
		}
	}
	return false
}

func normalizeStringSliceUpper(in []string, maxLen int, isCountry bool) ([]string, error) {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		v := strings.ToUpper(strings.TrimSpace(raw))
		if v == "" {
			continue
		}
		if isCountry {
			if _, err := NormalizeCountryCode(v, "countries"); err != nil {
				return nil, err
			}
		} else if len([]rune(v)) > maxLen {
			return nil, fmt.Errorf("%w: entry exceeds %d characters", ErrInvalidInput, maxLen)
		}
		if _, dup := seen[v]; !dup {
			seen[v] = struct{}{}
			out = append(out, v)
		}
	}
	return out, nil
}

func normalizeUUIDSlice(in []string, field string) ([]string, error) {
	if len(in) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		id, ok := stores.NormalizeUUID(raw)
		if !ok {
			return nil, fmt.Errorf("%w: %s contains invalid UUID", ErrInvalidInput, field)
		}
		if _, dup := seen[id]; !dup {
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	return out, nil
}

func validateShippingMethodConfig(methodType, price string, cond ShippingConditions) (string, ShippingConditions, error) {
	normType := strings.ToLower(strings.TrimSpace(methodType))
	switch normType {
	case MethodFlatRate, MethodFree, MethodWeightBased, MethodMinOrderFree:
	default:
		return "", ShippingConditions{}, fmt.Errorf("%w: method_type must be flat_rate, free, weight_based, or min_order_free", ErrInvalidInput)
	}

	rawPrice := strings.TrimSpace(price)
	if rawPrice == "" {
		rawPrice = "0.00"
	}
	normPrice, _, err := catalog.ParseDecimalPrice(rawPrice, "price")
	if err != nil {
		return "", ShippingConditions{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if normType == MethodFree {
		normPrice = "0.00"
	}

	outCond := ShippingConditions{
		MinWeightGrams: cond.MinWeightGrams,
		MaxWeightGrams: cond.MaxWeightGrams,
		BaseWeightGram: cond.BaseWeightGram,
		RequireMinimum: cond.RequireMinimum,
	}
	if strings.TrimSpace(cond.MinOrderAmount) != "" {
		s, _, err := catalog.ParseDecimalPrice(cond.MinOrderAmount, "conditions.min_order_amount")
		if err != nil {
			return "", ShippingConditions{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
		outCond.MinOrderAmount = s
	}
	if strings.TrimSpace(cond.MaxOrderAmount) != "" {
		s, _, err := catalog.ParseDecimalPrice(cond.MaxOrderAmount, "conditions.max_order_amount")
		if err != nil {
			return "", ShippingConditions{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
		outCond.MaxOrderAmount = s
	}
	if strings.TrimSpace(cond.PerKgPrice) != "" {
		s, _, err := catalog.ParseDecimalPrice(cond.PerKgPrice, "conditions.per_kg_price")
		if err != nil {
			return "", ShippingConditions{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
		outCond.PerKgPrice = s
	}
	if normType == MethodMinOrderFree && outCond.MinOrderAmount == "" {
		return "", ShippingConditions{}, fmt.Errorf("%w: min_order_free requires conditions.min_order_amount", ErrInvalidInput)
	}
	for _, tier := range cond.Tiers {
		if tier.MaxWeightGrams <= 0 {
			return "", ShippingConditions{}, fmt.Errorf("%w: tier max_weight_grams must be positive", ErrInvalidInput)
		}
		tp, _, err := catalog.ParseDecimalPrice(tier.Price, "tiers.price")
		if err != nil {
			return "", ShippingConditions{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
		outCond.Tiers = append(outCond.Tiers, WeightTier{
			MaxWeightGrams: tier.MaxWeightGrams,
			Price:          tp,
		})
	}
	if outCond.MinWeightGrams != nil && *outCond.MinWeightGrams < 0 {
		return "", ShippingConditions{}, fmt.Errorf("%w: min_weight_grams must be non-negative", ErrInvalidInput)
	}
	if outCond.MaxWeightGrams != nil && *outCond.MaxWeightGrams < 0 {
		return "", ShippingConditions{}, fmt.Errorf("%w: max_weight_grams must be non-negative", ErrInvalidInput)
	}
	if outCond.BaseWeightGram != nil && *outCond.BaseWeightGram < 0 {
		return "", ShippingConditions{}, fmt.Errorf("%w: base_weight_grams must be non-negative", ErrInvalidInput)
	}
	return normPrice, outCond, nil
}
