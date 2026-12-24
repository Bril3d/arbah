package catalog

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
)

const (
	maxSKULength        = 64
	maxBrandLength      = 120
	maxShortDescLength  = 500
	maxDescLength       = 10000
	maxSEOTitleLength   = 160
	maxSEODescLength    = 320
	maxImageURLLength   = 500
	maxVariantOptions   = 10
	maxOptionTextLength = 64
	defaultPage         = 1
	defaultPageLimit    = 20
	maxPageLimit        = 100
)

var (
	decimalPriceRegex      = regexp.MustCompile(`^\d{1,10}(?:\.\d{1,2})?$`)
	skuRegex               = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	publicMediaPathPattern = regexp.MustCompile(`^/api/v1/public/media/[0-9a-fA-F-]{36}(?:\?variant=(?:thumbnail|small|medium|large|xlarge))?$`)
)

// ParseDecimalPrice parses a non-negative decimal price string without floating-point arithmetic,
// returning its canonical 2-decimal-place string representation and integer minor units.
func ParseDecimalPrice(raw, field string) (string, int64, error) {
	s := strings.TrimSpace(raw)
	if !decimalPriceRegex.MatchString(s) {
		return "", 0, fmt.Errorf("%w: %s must be a non-negative decimal amount with up to 2 decimal places", ErrInvalidInput, field)
	}

	wholePart := s
	fracPart := "00"
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		wholePart = s[:dot]
		fracPart = s[dot+1:]
		if len(fracPart) == 1 {
			fracPart += "0"
		}
	}

	whole, err := strconv.ParseInt(wholePart, 10, 64)
	if err != nil || whole < 0 || whole > 9999999999 {
		return "", 0, fmt.Errorf("%w: %s exceeds allowed numeric range", ErrInvalidInput, field)
	}
	cents, err := strconv.ParseInt(fracPart, 10, 64)
	if err != nil || cents < 0 || cents > 99 {
		return "", 0, fmt.Errorf("%w: invalid %s fractional digits", ErrInvalidInput, field)
	}

	minor := whole*100 + cents
	formatted := fmt.Sprintf("%d.%02d", whole, cents)
	return formatted, minor, nil
}

// ValidateCompareAtPrice ensures compareRaw is non-negative and >= priceRaw using exact minor units.
func ValidateCompareAtPrice(priceRaw, compareRaw string) (string, error) {
	_, priceMinor, err := ParseDecimalPrice(priceRaw, "price")
	if err != nil {
		return "", err
	}
	formattedCompare, compareMinor, err := ParseDecimalPrice(compareRaw, "compare_at_price")
	if err != nil {
		return "", err
	}
	if compareMinor < priceMinor {
		return "", fmt.Errorf("%w: compare_at_price must be greater than or equal to price", ErrInvalidInput)
	}
	return formattedCompare, nil
}

// NormalizeSKU trims and validates a stock-keeping unit identifier.
func NormalizeSKU(raw string) (string, error) {
	sku := strings.TrimSpace(raw)
	if len(sku) == 0 || len(sku) > maxSKULength || !skuRegex.MatchString(sku) {
		return "", fmt.Errorf("%w: sku must be 1-%d characters matching [A-Za-z0-9._-]", ErrInvalidInput, maxSKULength)
	}
	return sku, nil
}

// NormalizeImageURL validates an optional http/https image URL or canonical internal public media path.
func NormalizeImageURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > maxImageURLLength {
		return "", fmt.Errorf("%w: image_url must be 1-%d characters", ErrInvalidInput, maxImageURLLength)
	}
	if publicMediaPathPattern.MatchString(trimmed) {
		return trimmed, nil
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("%w: image_url must be a valid http:// or https:// URL", ErrInvalidInput)
	}
	return trimmed, nil
}

// NormalizeVariantOptions cleans option keys/values, serializes canonical JSON, and builds a
// deterministic, case-insensitive, order-independent signature for uniqueness per product.
func NormalizeVariantOptions(opts map[string]string) ([]byte, string, error) {
	if len(opts) == 0 || len(opts) > maxVariantOptions {
		return nil, "", fmt.Errorf("%w: variant options must contain between 1 and %d entries", ErrInvalidInput, maxVariantOptions)
	}

	cleaned := make(map[string]string, len(opts))
	lowerKeySeen := make(map[string]struct{}, len(opts))
	pairs := make([]string, 0, len(opts))

	for rawK, rawV := range opts {
		k := strings.TrimSpace(rawK)
		v := strings.TrimSpace(rawV)
		if k == "" || len([]rune(k)) > maxOptionTextLength {
			return nil, "", fmt.Errorf("%w: option key must be 1-%d characters", ErrInvalidInput, maxOptionTextLength)
		}
		if v == "" || len([]rune(v)) > maxOptionTextLength {
			return nil, "", fmt.Errorf("%w: option value must be 1-%d characters", ErrInvalidInput, maxOptionTextLength)
		}
		lk := strings.ToLower(k)
		if _, dup := lowerKeySeen[lk]; dup {
			return nil, "", fmt.Errorf("%w: duplicate option key %q", ErrInvalidInput, k)
		}
		lowerKeySeen[lk] = struct{}{}
		cleaned[k] = v
		pairs = append(pairs, url.QueryEscape(lk)+"="+url.QueryEscape(strings.ToLower(v)))
	}

	sort.Strings(pairs)
	signature := strings.Join(pairs, "&")

	rawJSON, err := json.Marshal(cleaned)
	if err != nil {
		return nil, "", fmt.Errorf("%w: invalid variant options", ErrInvalidInput)
	}
	return rawJSON, signature, nil
}

// NormalizeProductStatus validates product status values.
func NormalizeProductStatus(raw string) (ProductStatus, error) {
	s := ProductStatus(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case ProductStatusDraft, ProductStatusActive, ProductStatusArchived:
		return s, nil
	default:
		return "", fmt.Errorf("%w: status must be draft, active, or archived", ErrInvalidInput)
	}
}

// NormalizeProductType validates product type values.
func NormalizeProductType(raw string) (ProductType, error) {
	t := ProductType(strings.ToLower(strings.TrimSpace(raw)))
	switch t {
	case ProductTypeSimple, ProductTypeVariable:
		return t, nil
	default:
		return "", fmt.Errorf("%w: product_type must be simple or variable", ErrInvalidInput)
	}
}

// NormalizeVariantStatus validates variant status values.
func NormalizeVariantStatus(raw string) (VariantStatus, error) {
	s := VariantStatus(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case VariantStatusActive, VariantStatusArchived:
		return s, nil
	default:
		return "", fmt.Errorf("%w: variant status must be active or archived", ErrInvalidInput)
	}
}

// NormalizeProductFilter validates and applies sane defaults to list/search queries.
func NormalizeProductFilter(f ProductFilter, allowStatusFilter bool) (ProductFilter, error) {
	out := ProductFilter{
		Page:   f.Page,
		Limit:  f.Limit,
		Search: strings.TrimSpace(f.Search),
		Sort:   strings.ToLower(strings.TrimSpace(f.Sort)),
	}
	if out.Page <= 0 {
		out.Page = defaultPage
	}
	if out.Limit <= 0 {
		out.Limit = defaultPageLimit
	}
	if out.Limit > maxPageLimit {
		return ProductFilter{}, fmt.Errorf("%w: limit must not exceed %d", ErrInvalidInput, maxPageLimit)
	}
	if len([]rune(out.Search)) > 120 {
		return ProductFilter{}, fmt.Errorf("%w: search query must not exceed 120 characters", ErrInvalidInput)
	}

	if cat := strings.TrimSpace(f.CategorySlug); cat != "" {
		normCat, err := stores.NormalizeSlug(cat, "category")
		if err != nil {
			return ProductFilter{}, fmt.Errorf("%w: invalid category filter", ErrInvalidInput)
		}
		out.CategorySlug = normCat
	}

	if allowStatusFilter && strings.TrimSpace(f.Status) != "" {
		st, err := NormalizeProductStatus(f.Status)
		if err != nil {
			return ProductFilter{}, err
		}
		out.Status = string(st)
	}

	switch out.Sort {
	case "", "newest":
		out.Sort = "newest"
	case "name_asc", "price_asc", "price_desc":
	default:
		return ProductFilter{}, fmt.Errorf("%w: sort must be newest, name_asc, price_asc, or price_desc", ErrInvalidInput)
	}

	var minMinor, maxMinor *int64
	if f.MinPrice != nil && strings.TrimSpace(*f.MinPrice) != "" {
		formatted, m, err := ParseDecimalPrice(*f.MinPrice, "min_price")
		if err != nil {
			return ProductFilter{}, err
		}
		out.MinPrice = &formatted
		minMinor = &m
	}
	if f.MaxPrice != nil && strings.TrimSpace(*f.MaxPrice) != "" {
		formatted, m, err := ParseDecimalPrice(*f.MaxPrice, "max_price")
		if err != nil {
			return ProductFilter{}, err
		}
		out.MaxPrice = &formatted
		maxMinor = &m
	}
	if minMinor != nil && maxMinor != nil && *minMinor > *maxMinor {
		return ProductFilter{}, fmt.Errorf("%w: min_price must not exceed max_price", ErrInvalidInput)
	}

	return out, nil
}

func normalizeOptionalText(raw string, field string, maxLen int) (string, error) {
	s := strings.TrimSpace(raw)
	if len([]rune(s)) > maxLen {
		return "", fmt.Errorf("%w: %s must not exceed %d characters", ErrInvalidInput, field, maxLen)
	}
	return s, nil
}

func normalizeOptionalPointer(raw *string, field string, maxLen int) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	s := strings.TrimSpace(*raw)
	if s == "" {
		return nil, nil
	}
	if len([]rune(s)) > maxLen {
		return nil, fmt.Errorf("%w: %s must not exceed %d characters", ErrInvalidInput, field, maxLen)
	}
	return &s, nil
}

func normalizeCategoryIDs(rawIDs []string) ([]string, error) {
	if len(rawIDs) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(rawIDs))
	out := make([]string, 0, len(rawIDs))
	for _, raw := range rawIDs {
		id, ok := stores.NormalizeUUID(raw)
		if !ok {
			return nil, fmt.Errorf("%w: category_ids must contain valid UUIDs", ErrInvalidInput)
		}
		if _, exists := seen[id]; !exists {
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	return out, nil
}
