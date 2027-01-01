// Package onboarding implements atomic public merchant registration, plan catalog lookup,
// business-category validation, and safe tenant/store/owner/subscription provisioning.
package onboarding

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

const (
	DefaultCurrencyCode = "TND"
	DefaultTimeZone     = "Africa/Tunis"

	BillingMonthly = "monthly"
	BillingAnnual  = "annual"

	// StatusPendingActivation is ALWAYS assigned on self-service registration.
	// Clients can never mark a subscription active/paid without verified billing.
	StatusPendingActivation = "pending_activation"
)

var (
	// ErrInvalidInput indicates validation failed on registration fields.
	ErrInvalidInput = errors.New("invalid input")
	// ErrInvalidPlan indicates the requested plan ID does not exist or is inactive.
	ErrInvalidPlan = errors.New("invalid plan")
	// ErrEmailExists indicates an account already exists for the normalized email.
	ErrEmailExists = errors.New("email address is already registered")
	// ErrConflict indicates an unexpected unique constraint collision after retries.
	ErrConflict = errors.New("could not allocate unique store identifier; please retry")
)

var allowedBusinessTypes = map[string]struct{}{
	"fashion":          {},
	"electronics":      {},
	"food_groceries":   {},
	"beauty_cosmetics": {},
	"home_living":      {},
	"sports":           {},
	"accessories":      {},
	"automotive":       {},
	"health_wellness":  {},
	"gifts_handmade":   {},
	"other":            {},
}

var (
	tnPhoneDigitsRegex = regexp.MustCompile(`^\+216[0-9]{8}$`)
	intlPhoneRegex     = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)
	nonSlugCharsRegex  = regexp.MustCompile(`[^a-z0-9]+`)
)

// Plan represents a platform SaaS subscription plan loaded from PostgreSQL.
type Plan struct {
	ID                   string `json:"id"`
	Name                 string `json:"name"`
	Description          string `json:"description"`
	CurrencyCode         string `json:"currency_code"`
	MonthlyPriceMillimes int64  `json:"monthly_price_millimes"`
	AnnualPriceMillimes  int64  `json:"annual_price_millimes"`
	SortOrder            int    `json:"sort_order"`
}

// RegisterMerchantInput contains raw inputs submitted by a prospective merchant.
type RegisterMerchantInput struct {
	FullName        string
	Email           string
	Password        string
	Phone           string
	StoreName       string
	BusinessType    string
	PlanID          string
	BillingInterval string
	Locale          string
}

// CreateAdditionalStoreInput contains raw inputs for an already-authenticated merchant
// creating another store & tenant under their existing user account.
// Ownership is ALWAYS derived strictly from the server-verified session principal.
type CreateAdditionalStoreInput struct {
	Phone           string
	StoreName       string
	BusinessType    string
	PlanID          string
	BillingInterval string
}

// CreateAdditionalStoreResult returns the new tenant, store, pending_activation subscription, and safe redirect path.
type CreateAdditionalStoreResult struct {
	Tenant       TenantSummary       `json:"tenant"`
	Store        StoreSummary        `json:"store"`
	Subscription SubscriptionSummary `json:"subscription"`
	RedirectPath string              `json:"redirect_path"`
}

// UserSummary is the safe public subset of a newly created user account.
type UserSummary struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

// TenantSummary is the safe public subset of a newly provisioned tenant.
type TenantSummary struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Slug   string `json:"slug"`
	Status string `json:"status"`
}

// StoreSummary is the safe public subset of a newly provisioned store.
type StoreSummary struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Slug         string `json:"slug"`
	Status       string `json:"status"`
	CurrencyCode string `json:"currency_code"`
	TimeZone     string `json:"time_zone"`
}

// SubscriptionSummary returns the merchant's selected plan and non-paid activation state.
type SubscriptionSummary struct {
	PlanID          string `json:"plan_id"`
	BillingInterval string `json:"billing_interval"`
	Status          string `json:"status"`
	BusinessType    string `json:"business_type"`
}

// RegisterMerchantResult holds the committed onboarding result plus opaque session token
// (never serialized to JSON — placed strictly inside the HttpOnly cookie by the HTTP handler).
type RegisterMerchantResult struct {
	User         UserSummary         `json:"user"`
	Tenant       TenantSummary       `json:"tenant"`
	Store        StoreSummary        `json:"store"`
	Subscription SubscriptionSummary `json:"subscription"`
	RedirectPath string              `json:"redirect_path"`
	RawToken     string              `json:"-"`
}

// NormalizeBusinessType trims, lowercases, and checks against the canonical allowlist.
func NormalizeBusinessType(raw string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	if _, ok := allowedBusinessTypes[v]; !ok {
		return "", fmt.Errorf("%w: unsupported business_type", ErrInvalidInput)
	}
	return v, nil
}

// NormalizeBillingInterval validates monthly or annual billing selection.
func NormalizeBillingInterval(raw string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return BillingMonthly, nil
	}
	if v != BillingMonthly && v != BillingAnnual {
		return "", fmt.Errorf("%w: billing_interval must be monthly or annual", ErrInvalidInput)
	}
	return v, nil
}

// NormalizePhone normalizes Tunisian phone inputs (defaulting 8-digit local numbers to +216)
// and validates strict E.164 format. Rejects invalid characters or short/long numbers.
func NormalizePhone(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("%w: phone is required", ErrInvalidInput)
	}

	var b strings.Builder
	b.Grow(len(s) + 4)
	for i, r := range s {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '+' && i == 0:
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '(' || r == ')' || r == '.':
			// safe separator
		default:
			return "", fmt.Errorf("%w: phone contains invalid characters", ErrInvalidInput)
		}
	}

	clean := b.String()
	if strings.HasPrefix(clean, "00") {
		clean = "+" + clean[2:]
	}
	if !strings.HasPrefix(clean, "+") {
		// Assume Tunisian local 8-digit number (e.g. "22 123 456" -> "+21622123456").
		if len(clean) == 8 {
			clean = "+216" + clean
		} else if len(clean) == 11 && strings.HasPrefix(clean, "216") {
			clean = "+" + clean
		} else {
			return "", fmt.Errorf("%w: enter a valid Tunisian (+216) phone number", ErrInvalidInput)
		}
	}

	if strings.HasPrefix(clean, "+216") {
		if !tnPhoneDigitsRegex.MatchString(clean) {
			return "", fmt.Errorf("%w: Tunisian phone numbers must contain 8 digits after +216", ErrInvalidInput)
		}
		return clean, nil
	}

	if !intlPhoneRegex.MatchString(clean) {
		return "", fmt.Errorf("%w: enter a valid international phone number", ErrInvalidInput)
	}
	return clean, nil
}

// GenerateBaseSlug produces a valid lowercase ASCII hyphenated slug from a store display name.
func GenerateBaseSlug(storeName string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	ascii, _, err := transform.String(t, strings.ToLower(strings.TrimSpace(storeName)))
	if err != nil {
		ascii = strings.ToLower(strings.TrimSpace(storeName))
	}
	slug := nonSlugCharsRegex.ReplaceAllString(ascii, "-")
	slug = strings.Trim(slug, "-")
	if slug == "" {
		slug = "store"
	}
	if len(slug) > 54 {
		slug = strings.TrimRight(slug[:54], "-")
		if slug == "" {
			slug = "store"
		}
	}
	return slug
}

func randomHexSuffix(bytesLen int) (string, error) {
	buf := make([]byte, bytesLen)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
