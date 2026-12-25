package payments

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/Bril3d/arbah/services/api/internal/modules/catalog"
)

const (
	maxDisplayNameLength  = 100
	maxNoteLength         = 500
	maxConfigKeys         = 20
	maxConfigDepth        = 3
	maxPaymentPage        = 1
	defaultPaymentLimit   = 20
	maxPaymentLimit       = 100
	maxPaymentEventRefLen = 128
)

var (
	slugTokenRegex = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,49}$`)
	forbiddenKeys  = []string{
		"secret", "api_key", "apikey", "private_key", "access_token", "refresh_token",
		"webhook_secret", "password", "cvv", "cvc", "card_number", "pan", "expiry", "pin",
	}
)

// NormalizePaymentStatus validates and normalizes a provider-neutral PaymentStatus.
func NormalizePaymentStatus(raw string) (PaymentStatus, error) {
	s := PaymentStatus(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case PaymentStatusPending, PaymentStatusAuthorized, PaymentStatusPaid, PaymentStatusFailed,
		PaymentStatusCancelled, PaymentStatusRefundPending, PaymentStatusRefunded, PaymentStatusPartiallyRefunded:
		return s, nil
	default:
		return "", fmt.Errorf("%w: unsupported payment status", ErrInvalidInput)
	}
}

// VerifyExpectedAmountAndCurrency strictly compares amounts in integer minor units and ISO currencies.
func VerifyExpectedAmountAndCurrency(expectedAmount, expectedCurrency, reportedAmount, reportedCurrency string) error {
	_, expMinor, err := catalog.ParseDecimalPrice(expectedAmount, "expected_amount")
	if err != nil {
		return err
	}
	_, repMinor, err := catalog.ParseDecimalPrice(reportedAmount, "reported_amount")
	if err != nil {
		return fmt.Errorf("%w: invalid reported payment amount", ErrAmountMismatch)
	}
	expCur := strings.ToUpper(strings.TrimSpace(expectedCurrency))
	repCur := strings.ToUpper(strings.TrimSpace(reportedCurrency))
	if expCur == "" || expCur != repCur || expMinor != repMinor {
		return fmt.Errorf("%w: payment amount or currency does not match order", ErrAmountMismatch)
	}
	return nil
}

// NormalizeSafeMetadataJSON validates and marshals non-secret JSON configuration or event metadata,
// rejecting sensitive credential or cardholder keys recursively.
func NormalizeSafeMetadataJSON(input map[string]any, field string) ([]byte, map[string]any, error) {
	if input == nil {
		return []byte("{}"), map[string]any{}, nil
	}
	if err := inspectSafeMap(input, field, 1); err != nil {
		return nil, nil, err
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: invalid %s JSON", ErrInvalidInput, field)
	}
	return raw, input, nil
}

func inspectSafeMap(m map[string]any, field string, depth int) error {
	if depth > maxConfigDepth {
		return fmt.Errorf("%w: %s exceeds maximum nesting depth", ErrInvalidInput, field)
	}
	if len(m) > maxConfigKeys {
		return fmt.Errorf("%w: %s exceeds maximum key count", ErrInvalidInput, field)
	}
	for k, v := range m {
		lk := strings.ToLower(strings.TrimSpace(k))
		if lk == "" {
			return fmt.Errorf("%w: %s contains empty key", ErrInvalidInput, field)
		}
		for _, bad := range forbiddenKeys {
			if strings.Contains(lk, bad) {
				return fmt.Errorf("%w: %s must not store secret or cardholder field %q", ErrInvalidInput, field, k)
			}
		}
		if sub, ok := v.(map[string]any); ok {
			if err := inspectSafeMap(sub, field, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func normalizeProviderAndMethod(provider, methodType string) (string, string, error) {
	p := strings.ToLower(strings.TrimSpace(provider))
	m := strings.ToLower(strings.TrimSpace(methodType))
	if !slugTokenRegex.MatchString(p) {
		return "", "", fmt.Errorf("%w: provider must be lowercase alphanumeric/hyphen/underscore", ErrInvalidInput)
	}
	if !slugTokenRegex.MatchString(m) {
		return "", "", fmt.Errorf("%w: method_type must be lowercase alphanumeric/hyphen/underscore", ErrInvalidInput)
	}
	if p != ProviderCOD {
		return "", "", fmt.Errorf("%w: only cod payment method creation is supported in this milestone", ErrInvalidInput)
	}
	if m != MethodTypeCOD {
		return "", "", fmt.Errorf("%w: cod provider requires method_type=cod", ErrInvalidInput)
	}
	return p, m, nil
}

func normalizeDisplayName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || len([]rune(name)) > maxDisplayNameLength {
		return "", fmt.Errorf("%w: display_name must be between 1 and %d characters", ErrInvalidInput, maxDisplayNameLength)
	}
	return name, nil
}

func normalizeNote(raw, field string, required bool) (string, error) {
	v := strings.TrimSpace(raw)
	if required && v == "" {
		return "", fmt.Errorf("%w: %s is required", ErrInvalidInput, field)
	}
	if len([]rune(v)) > maxNoteLength {
		return "", fmt.Errorf("%w: %s must not exceed %d characters", ErrInvalidInput, field, maxNoteLength)
	}
	return v, nil
}

func normalizePaymentFilter(f PaymentFilter) (PaymentFilter, error) {
	out := PaymentFilter{
		Page:     f.Page,
		Limit:    f.Limit,
		Provider: strings.ToLower(strings.TrimSpace(f.Provider)),
		OrderID:  strings.TrimSpace(f.OrderID),
	}
	if out.Page <= 0 {
		out.Page = maxPaymentPage
	}
	if out.Limit <= 0 {
		out.Limit = defaultPaymentLimit
	}
	if out.Limit > maxPaymentLimit {
		return PaymentFilter{}, fmt.Errorf("%w: limit must not exceed %d", ErrInvalidInput, maxPaymentLimit)
	}
	if strings.TrimSpace(f.Status) != "" {
		st, err := NormalizePaymentStatus(f.Status)
		if err != nil {
			return PaymentFilter{}, err
		}
		out.Status = string(st)
	}
	return out, nil
}
