package cart

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math"
	"strings"

	"github.com/Bril3d/arbah/services/api/internal/modules/catalog"
	"github.com/Bril3d/arbah/services/api/internal/modules/pricing"
)

const (
	cartTokenBytes   = 32
	maxItemQuantity  = 1000
	maxCartLineItems = 100
)

// GenerateCartToken generates a 256-bit cryptographically random opaque cart token
// alongside its SHA-256 hex digest for server-side persistence.
func GenerateCartToken() (rawToken, tokenHash string, err error) {
	buf := make([]byte, cartTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("cart: generate random token: %w", err)
	}
	rawToken = base64.RawURLEncoding.EncodeToString(buf)
	tokenHash, _ = HashCartToken(rawToken)
	return rawToken, tokenHash, nil
}

// HashCartToken validates a raw opaque cart token's encoding and returns its SHA-256 hex digest.
func HashCartToken(rawToken string) (string, bool) {
	trimmed := strings.TrimSpace(rawToken)
	if trimmed == "" || len(trimmed) > 128 {
		return "", false
	}
	decoded, err := base64.RawURLEncoding.DecodeString(trimmed)
	if err != nil || len(decoded) != cartTokenBytes {
		return "", false
	}
	sum := sha256.Sum256([]byte(trimmed))
	return hex.EncodeToString(sum[:]), true
}

// NormalizeQuantity validates an item quantity within safe integer bounds.
func NormalizeQuantity(qty int) (int, error) {
	if qty < 1 || qty > maxItemQuantity {
		return 0, fmt.Errorf("%w: quantity must be between 1 and %d", ErrInvalidInput, maxItemQuantity)
	}
	return qty, nil
}

// FormatMinorUnits renders exact non-negative minor units (cents) as a 2-decimal string.
func FormatMinorUnits(minor int64) (string, error) {
	if minor < 0 {
		return "", fmt.Errorf("%w: negative monetary value", ErrInvalidInput)
	}
	whole := minor / 100
	cents := minor % 100
	return fmt.Sprintf("%d.%02d", whole, cents), nil
}

// BuildCartResponse projects raw cart and catalog/inventory rows into a server-priced public Cart.
func BuildCartResponse(rec cartRecord, lines []cartLineRecord) (Cart, error) {
	items := make([]CartItem, 0, len(lines))
	var cartSubtotalMinor int64
	totalItemCount := 0

	currency := strings.TrimSpace(rec.CurrencyCode)
	for _, line := range lines {
		if storeCur := strings.TrimSpace(line.CurrentStoreCurCode); storeCur != "" {
			currency = storeCur
		}

		item, lineMinor, err := hydrateCartItem(line)
		if err != nil {
			return Cart{}, err
		}
		if lineMinor > math.MaxInt64-cartSubtotalMinor {
			return Cart{}, fmt.Errorf("%w: cart subtotal exceeds numeric bounds", ErrInvalidInput)
		}
		cartSubtotalMinor += lineMinor
		totalItemCount += line.Quantity
		items = append(items, item)
	}

	subtotalStr, err := FormatMinorUnits(cartSubtotalMinor)
	if err != nil {
		return Cart{}, err
	}

	var estDest *pricing.Destination
	if rec.EstimatedCountryCode != nil && strings.TrimSpace(*rec.EstimatedCountryCode) != "" {
		d := pricing.Destination{
			CountryCode: strings.TrimSpace(*rec.EstimatedCountryCode),
			RegionCode:  strings.TrimSpace(rec.EstimatedRegionCode),
			PostalCode:  strings.TrimSpace(rec.EstimatedPostalCode),
		}
		estDest = &d
	}

	discTotal := "0.00"
	shipTotal := "0.00"
	taxTotal := "0.00"
	taxIncl := false
	grandTotal := subtotalStr
	if rec.Breakdown != nil {
		discTotal = rec.Breakdown.DiscountTotal
		shipTotal = rec.Breakdown.ShippingTotal
		taxTotal = rec.Breakdown.TaxTotal
		taxIncl = rec.Breakdown.TaxInclusive
		grandTotal = rec.Breakdown.GrandTotal
	}

	return Cart{
		ID:                        rec.ID,
		StoreID:                   rec.StoreID,
		Status:                    rec.Status,
		CurrencyCode:              currency,
		ItemCount:                 totalItemCount,
		Subtotal:                  subtotalStr,
		DiscountTotal:             discTotal,
		ShippingTotal:             shipTotal,
		TaxTotal:                  taxTotal,
		TaxInclusive:              taxIncl,
		GrandTotal:                grandTotal,
		AppliedDiscountCode:       rec.AppliedDiscountCode,
		DiscountFeedback:          rec.DiscountFeedback,
		EstimatedDestination:      estDest,
		EstimatedShippingMethodID: rec.EstimatedShippingMethodID,
		Pricing:                   rec.Breakdown,
		Items:                     items,
		ExpiresAt:                 rec.ExpiresAt,
		CreatedAt:                 rec.CreatedAt,
		UpdatedAt:                 rec.UpdatedAt,
	}, nil
}

func hydrateCartItem(line cartLineRecord) (CartItem, int64, error) {
	var rawUnitPrice string
	var currentCurrency string
	var sku string
	var variantActive bool

	if line.VariantID != nil {
		if line.VariantPrice != nil {
			rawUnitPrice = *line.VariantPrice
		}
		if line.VariantCurrency != nil {
			currentCurrency = strings.TrimSpace(*line.VariantCurrency)
		}
		if line.VariantSKU != nil {
			sku = *line.VariantSKU
		}
		variantActive = line.VariantStatus != nil && *line.VariantStatus == string(catalog.VariantStatusActive)
	} else {
		if line.ProductPrice != nil {
			rawUnitPrice = *line.ProductPrice
		}
		currentCurrency = strings.TrimSpace(line.ProductCurrency)
		if line.ProductSKU != nil {
			sku = *line.ProductSKU
		}
		variantActive = true
	}

	if currentCurrency == "" {
		currentCurrency = strings.TrimSpace(line.AddedCurrencyCode)
	}
	if rawUnitPrice == "" {
		rawUnitPrice = line.AddedUnitPrice
	}

	unitPriceStr, unitMinor, err := catalog.ParseDecimalPrice(rawUnitPrice, "unit_price")
	if err != nil {
		return CartItem{}, 0, err
	}
	addedPriceStr, addedMinor, err := catalog.ParseDecimalPrice(line.AddedUnitPrice, "added_unit_price")
	if err != nil {
		return CartItem{}, 0, err
	}

	qty := int64(line.Quantity)
	if qty <= 0 || (unitMinor > 0 && qty > math.MaxInt64/unitMinor) {
		return CartItem{}, 0, fmt.Errorf("%w: line subtotal exceeds numeric bounds", ErrInvalidInput)
	}
	lineMinor := unitMinor * qty
	lineSubtotalStr, err := FormatMinorUnits(lineMinor)
	if err != nil {
		return CartItem{}, 0, err
	}

	inStock := true
	var availPtr *int
	if line.HasInventoryRecord {
		if line.TrackInventory {
			avail := line.AvailableQuantity
			availPtr = &avail
			inStock = line.AllowNegative || avail > 0
		}
	} else {
		avail := 0
		availPtr = &avail
		inStock = false
	}

	available := true
	var reasonPtr *string
	switch {
	case line.ProductStatus != string(catalog.ProductStatusActive):
		available = false
		r := "product_unavailable"
		reasonPtr = &r
	case !variantActive:
		available = false
		r := "variant_unavailable"
		reasonPtr = &r
	case line.TrackInventory && (!line.HasInventoryRecord || (!line.AllowNegative && line.Quantity > line.AvailableQuantity)):
		available = false
		r := "insufficient_stock"
		reasonPtr = &r
	}

	priceChanged := unitMinor != addedMinor || !strings.EqualFold(currentCurrency, strings.TrimSpace(line.AddedCurrencyCode))

	return CartItem{
		ID:                line.ID,
		ProductID:         line.ProductID,
		VariantID:         line.VariantID,
		Name:              line.ProductName,
		ProductSlug:       line.ProductSlug,
		SKU:               sku,
		ImageURL:          nil,
		VariantOptions:    line.VariantOptions,
		UnitPrice:         unitPriceStr,
		AddedUnitPrice:    addedPriceStr,
		PriceChanged:      priceChanged,
		CurrencyCode:      currentCurrency,
		Quantity:          line.Quantity,
		LineSubtotal:      lineSubtotalStr,
		Available:         available,
		UnavailableReason: reasonPtr,
		InStock:           inStock,
		AvailableQuantity: availPtr,
	}, lineMinor, nil
}
