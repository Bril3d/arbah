package orders

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
	"github.com/Bril3d/arbah/services/api/internal/modules/pricing"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
)

const (
	orderTokenBytes       = 32
	maxNameLength         = 120
	maxPhoneLength        = 40
	maxNoteLength         = 1000
	maxAddressLineLength  = 200
	maxCityLength         = 100
	maxRegionLength       = 100
	maxPostalLength       = 32
	maxTrackingLength     = 120
	maxCarrierLength      = 80
	maxReasonLength       = 500
	maxIdempotencyKeyLen  = 128
	defaultOrderPage      = 1
	defaultOrderPageLimit = 20
	maxOrderPageLimit     = 100
)

var (
	countryCodeRegex = regexp.MustCompile(`^[A-Z]{2}$`)
	orderNumberRegex = regexp.MustCompile(`^ORD-[0-9]{6,18}$`)
)

// GenerateOrderAccessToken creates an unguessable 256-bit opaque guest access token
// paired with its SHA-256 hex digest for storage in PostgreSQL.
func GenerateOrderAccessToken() (rawToken, tokenHash string, err error) {
	buf := make([]byte, orderTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("orders: generate access token: %w", err)
	}
	rawToken = base64.RawURLEncoding.EncodeToString(buf)
	tokenHash, _ = HashOrderAccessToken(rawToken)
	return rawToken, tokenHash, nil
}

// HashOrderAccessToken validates format and returns the SHA-256 hex digest of a guest order token.
func HashOrderAccessToken(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 128 {
		return "", false
	}
	decoded, err := base64.RawURLEncoding.DecodeString(trimmed)
	if err != nil || len(decoded) != orderTokenBytes {
		return "", false
	}
	sum := sha256.Sum256([]byte(trimmed))
	return hex.EncodeToString(sum[:]), true
}

// HashIdempotencyKey validates an Idempotency-Key header value and returns its SHA-256 hex digest.
func HashIdempotencyKey(raw string) (string, error) {
	key := strings.TrimSpace(raw)
	if key == "" {
		return "", nil
	}
	if len(key) > maxIdempotencyKeyLen {
		return "", fmt.Errorf("%w: Idempotency-Key must not exceed %d characters", ErrInvalidInput, maxIdempotencyKeyLen)
	}
	for i := 0; i < len(key); i++ {
		if key[i] < 0x21 || key[i] > 0x7e {
			return "", fmt.Errorf("%w: Idempotency-Key must contain printable non-whitespace ASCII characters", ErrInvalidInput)
		}
	}
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:]), nil
}

// ComputeCheckoutRequestHash hashes canonicalized checkout inputs and cart token hash
// so mismatched idempotency-key replays are detected reliably.
func ComputeCheckoutRequestHash(cartTokenHash string, in sanitizedCreateOrderInput) string {
	type canonicalAddr struct {
		FullName     string `json:"full_name"`
		Phone        string `json:"phone"`
		Line1        string `json:"line1"`
		Line2        string `json:"line2"`
		City         string `json:"city"`
		StateRegion  string `json:"state_region"`
		PostalCode   string `json:"postal_code"`
		CountryCode  string `json:"country_code"`
		Instructions string `json:"instructions"`
	}
	toCanon := func(a OrderAddress) canonicalAddr {
		return canonicalAddr{
			FullName:     a.FullName,
			Phone:        a.Phone,
			Line1:        a.Line1,
			Line2:        a.Line2,
			City:         a.City,
			StateRegion:  a.StateRegion,
			PostalCode:   a.PostalCode,
			CountryCode:  a.CountryCode,
			Instructions: a.Instructions,
		}
	}
	payload := struct {
		CartTokenHash    string        `json:"cart_token_hash"`
		Name             string        `json:"name"`
		Email            string        `json:"email"`
		Phone            string        `json:"phone"`
		Note             string        `json:"note"`
		PaymentMethod    string        `json:"payment_method"`
		ShippingMethodID *string       `json:"shipping_method_id,omitempty"`
		DiscountCode     *string       `json:"discount_code,omitempty"`
		Shipping         canonicalAddr `json:"shipping"`
		Billing          canonicalAddr `json:"billing"`
	}{
		CartTokenHash:    cartTokenHash,
		Name:             in.CustomerName,
		Email:            in.CustomerEmail,
		Phone:            in.CustomerPhone,
		Note:             in.CustomerNote,
		PaymentMethod:    in.PaymentMethod,
		ShippingMethodID: in.ShippingMethodID,
		DiscountCode:     in.DiscountCode,
		Shipping:         toCanon(in.ShippingAddress),
		Billing:          toCanon(in.BillingAddress),
	}
	raw, _ := json.Marshal(payload)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// NormalizeOrderNumber validates a canonical store order number.
func NormalizeOrderNumber(raw string) (string, error) {
	num := strings.ToUpper(strings.TrimSpace(raw))
	if !orderNumberRegex.MatchString(num) {
		return "", fmt.Errorf("%w: invalid order_number format", ErrInvalidInput)
	}
	return num, nil
}

// FormatVariantDescription formats variant option key/value pairs in deterministic sorted order.
func FormatVariantDescription(opts map[string]string) string {
	if len(opts) == 0 {
		return ""
	}
	keys := make([]string, 0, len(opts))
	for k := range opts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+": "+opts[k])
	}
	return strings.Join(parts, ", ")
}

type sanitizedCreateOrderInput struct {
	CustomerName     string
	CustomerEmail    string
	CustomerPhone    string
	CustomerNote     string
	PaymentMethod    string
	ShippingMethodID *string
	DiscountCode     *string
	ShippingAddress  OrderAddress
	BillingAddress   OrderAddress
}

func validateCreateOrderInput(in CreatePublicOrderInput) (sanitizedCreateOrderInput, error) {
	name, err := normalizeRequiredText(in.CustomerName, "customer_name", maxNameLength)
	if err != nil {
		return sanitizedCreateOrderInput{}, err
	}
	email, err := identity.NormalizeEmail(in.CustomerEmail)
	if err != nil {
		return sanitizedCreateOrderInput{}, fmt.Errorf("%w: valid customer_email is required", ErrInvalidInput)
	}
	phone, err := normalizeOptionalText(in.CustomerPhone, "customer_phone", maxPhoneLength)
	if err != nil {
		return sanitizedCreateOrderInput{}, err
	}
	note, err := normalizeOptionalText(in.CustomerNote, "customer_note", maxNoteLength)
	if err != nil {
		return sanitizedCreateOrderInput{}, err
	}
	payMethod := strings.ToLower(strings.TrimSpace(in.PaymentMethod))
	if len(payMethod) > 50 {
		return sanitizedCreateOrderInput{}, fmt.Errorf("%w: payment_method must not exceed 50 characters", ErrInvalidInput)
	}

	var shipMethodPtr *string
	if in.ShippingMethodID != nil && strings.TrimSpace(*in.ShippingMethodID) != "" {
		mid, ok := stores.NormalizeUUID(*in.ShippingMethodID)
		if !ok {
			return sanitizedCreateOrderInput{}, fmt.Errorf("%w: valid shipping_method_id is required", ErrInvalidInput)
		}
		shipMethodPtr = &mid
	}

	var discCodePtr *string
	if in.DiscountCode != nil && strings.TrimSpace(*in.DiscountCode) != "" {
		code, err := pricing.NormalizeDiscountCode(*in.DiscountCode)
		if err != nil {
			return sanitizedCreateOrderInput{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
		discCodePtr = &code
	}

	shipping, err := normalizeAddress("shipping", in.ShippingAddress)
	if err != nil {
		return sanitizedCreateOrderInput{}, err
	}

	var billing OrderAddress
	if in.BillingSameAsShipping || in.BillingAddress == nil {
		billing = shipping
		billing.AddressType = "billing"
	} else {
		billing, err = normalizeAddress("billing", *in.BillingAddress)
		if err != nil {
			return sanitizedCreateOrderInput{}, err
		}
	}

	return sanitizedCreateOrderInput{
		CustomerName:     name,
		CustomerEmail:    email,
		CustomerPhone:    phone,
		CustomerNote:     note,
		PaymentMethod:    payMethod,
		ShippingMethodID: shipMethodPtr,
		DiscountCode:     discCodePtr,
		ShippingAddress:  shipping,
		BillingAddress:   billing,
	}, nil
}

func normalizeAddress(addrType string, in AddressInput) (OrderAddress, error) {
	fullName, err := normalizeRequiredText(in.FullName, addrType+".full_name", maxNameLength)
	if err != nil {
		return OrderAddress{}, err
	}
	phone, err := normalizeOptionalText(in.Phone, addrType+".phone", maxPhoneLength)
	if err != nil {
		return OrderAddress{}, err
	}
	line1, err := normalizeRequiredText(in.Line1, addrType+".line1", maxAddressLineLength)
	if err != nil {
		return OrderAddress{}, err
	}
	line2, err := normalizeOptionalText(in.Line2, addrType+".line2", maxAddressLineLength)
	if err != nil {
		return OrderAddress{}, err
	}
	city, err := normalizeRequiredText(in.City, addrType+".city", maxCityLength)
	if err != nil {
		return OrderAddress{}, err
	}
	region, err := normalizeOptionalText(in.StateRegion, addrType+".state_region", maxRegionLength)
	if err != nil {
		return OrderAddress{}, err
	}
	postal, err := normalizeOptionalText(in.PostalCode, addrType+".postal_code", maxPostalLength)
	if err != nil {
		return OrderAddress{}, err
	}
	country := strings.ToUpper(strings.TrimSpace(in.CountryCode))
	if !countryCodeRegex.MatchString(country) {
		return OrderAddress{}, fmt.Errorf("%w: %s.country_code must be a 2-letter ISO code", ErrInvalidInput, addrType)
	}
	instructions, err := normalizeOptionalText(in.Instructions, addrType+".instructions", maxNoteLength)
	if err != nil {
		return OrderAddress{}, err
	}

	return OrderAddress{
		AddressType:  addrType,
		FullName:     fullName,
		Phone:        phone,
		Line1:        line1,
		Line2:        line2,
		City:         city,
		StateRegion:  region,
		PostalCode:   postal,
		CountryCode:  country,
		Instructions: instructions,
	}, nil
}

func normalizeOrderFilter(f OrderFilter) (OrderFilter, error) {
	out := OrderFilter{
		Page:   f.Page,
		Limit:  f.Limit,
		Search: strings.TrimSpace(f.Search),
	}
	if out.Page <= 0 {
		out.Page = defaultOrderPage
	}
	if out.Limit <= 0 {
		out.Limit = defaultOrderPageLimit
	}
	if out.Limit > maxOrderPageLimit {
		return OrderFilter{}, fmt.Errorf("%w: limit must not exceed %d", ErrInvalidInput, maxOrderPageLimit)
	}
	if strings.TrimSpace(f.OrderStatus) != "" {
		st, err := NormalizeOrderStatus(f.OrderStatus)
		if err != nil {
			return OrderFilter{}, err
		}
		out.OrderStatus = string(st)
	}
	if strings.TrimSpace(f.PaymentStatus) != "" {
		pst, err := NormalizePaymentStatus(f.PaymentStatus)
		if err != nil {
			return OrderFilter{}, err
		}
		out.PaymentStatus = string(pst)
	}
	if strings.TrimSpace(f.FulfillmentStatus) != "" {
		fst, err := NormalizeFulfillmentStatus(f.FulfillmentStatus)
		if err != nil {
			return OrderFilter{}, err
		}
		out.FulfillmentStatus = string(fst)
	}
	return out, nil
}

func normalizeRequiredText(raw, field string, maxLen int) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" || len([]rune(v)) > maxLen {
		return "", fmt.Errorf("%w: %s must be between 1 and %d characters", ErrInvalidInput, field, maxLen)
	}
	return v, nil
}

func normalizeOptionalText(raw, field string, maxLen int) (string, error) {
	v := strings.TrimSpace(raw)
	if len([]rune(v)) > maxLen {
		return "", fmt.Errorf("%w: %s must not exceed %d characters", ErrInvalidInput, field, maxLen)
	}
	return v, nil
}

func normalizeOptionalPointer(raw *string, field string, maxLen int) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	v := strings.TrimSpace(*raw)
	if v == "" {
		return nil, nil
	}
	if len([]rune(v)) > maxLen {
		return nil, fmt.Errorf("%w: %s must not exceed %d characters", ErrInvalidInput, field, maxLen)
	}
	return &v, nil
}
