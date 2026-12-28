package delivery

import (
	"fmt"
	"math/big"
	"regexp"
	"strings"
)

var (
	providerIDRegex = regexp.MustCompile(`^[a-z][a-z0-9_]{1,49}$`)
	uuidRegex       = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	moneyRegex      = regexp.MustCompile(`^\d{1,10}(\.\d{1,2})?$`)
)

const (
	maxIntegrationNameLen = 120
	maxCredentialValueLen = 2048
	maxCredentialsCount   = 16
	maxErrorLen           = 500
	maxIdempotencyKeyLen  = 160
)

func normalizeUUID(raw string) (string, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if !uuidRegex.MatchString(s) {
		return "", false
	}
	return s, true
}

func normalizeIntegrationName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if len(name) < 1 || len(name) > maxIntegrationNameLen {
		return "", fmt.Errorf("%w: name must be between 1 and %d characters", ErrInvalidInput, maxIntegrationNameLen)
	}
	return name, nil
}

func normalizeCredentialsMap(raw map[string]string) (map[string]string, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("%w: credentials are required", ErrInvalidInput)
	}
	if len(raw) > maxCredentialsCount {
		return nil, fmt.Errorf("%w: too many credential fields", ErrInvalidInput)
	}
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		key := strings.TrimSpace(k)
		val := strings.TrimSpace(v)
		if key == "" || len(key) > 64 {
			return nil, fmt.Errorf("%w: invalid credential field name", ErrInvalidInput)
		}
		if val == "" || len(val) > maxCredentialValueLen {
			return nil, fmt.Errorf("%w: credential field %q must be between 1 and %d characters", ErrInvalidInput, key, maxCredentialValueLen)
		}
		out[key] = val
	}
	return out, nil
}

func sanitizeConfigMap(raw map[string]any) (map[string]any, error) {
	if raw == nil {
		return map[string]any{}, nil
	}
	if len(raw) > 20 {
		return nil, fmt.Errorf("%w: too many config fields", ErrInvalidInput)
	}
	forbidden := map[string]bool{
		"api_key": true, "apikey": true, "api_token": true, "token": true,
		"secret": true, "password": true, "authorization": true, "bearer": true,
		"webhook_secret": true, "private_key": true,
	}
	out := make(map[string]any, len(raw))
	for k, v := range raw {
		lk := strings.ToLower(strings.TrimSpace(k))
		if lk == "" || len(lk) > 64 {
			return nil, fmt.Errorf("%w: invalid config key", ErrInvalidInput)
		}
		if forbidden[lk] || strings.Contains(lk, "secret") || strings.Contains(lk, "token") || strings.Contains(lk, "password") {
			return nil, fmt.Errorf("%w: secret field %q must be submitted under credentials, not config", ErrInvalidInput, k)
		}
		out[k] = v
	}
	return out, nil
}

func sanitizeMetadataMap(raw map[string]any) map[string]any {
	if raw == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(raw))
	for k, v := range raw {
		lk := strings.ToLower(strings.TrimSpace(k))
		if strings.Contains(lk, "secret") || strings.Contains(lk, "token") ||
			strings.Contains(lk, "password") || strings.Contains(lk, "authorization") ||
			strings.Contains(lk, "phone") || strings.Contains(lk, "email") ||
			strings.Contains(lk, "address") || strings.Contains(lk, "line1") {
			out[k] = "[REDACTED]"
			continue
		}
		out[k] = v
	}
	return out
}

// SanitizeError truncates error text and strips obvious secret patterns before persisting or returning.
func SanitizeError(msg string) string {
	s := strings.TrimSpace(msg)
	if s == "" {
		return ""
	}
	// Strip bearer/token-like fragments.
	reBearer := regexp.MustCompile(`(?i)(bearer|token|api[_-]?key|secret|password)[=:\s]+\S+`)
	s = reBearer.ReplaceAllString(s, "$1=[REDACTED]")
	if len(s) > maxErrorLen {
		s = s[:maxErrorLen]
	}
	return s
}

func normalizeShipmentStatus(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case StatusPendingCreation, StatusPending, StatusCreated, StatusLabelGenerated,
		StatusPendingPickup, StatusPickedUp, StatusInTransit, StatusOutForDelivery,
		StatusDelivered, StatusDeliveryFailed, StatusExchange, StatusException,
		StatusUnknown, StatusReturned, StatusCancelled, StatusCreationFailed:
		return s, nil
	default:
		return "", fmt.Errorf("%w: invalid shipment status %q", ErrInvalidInput, raw)
	}
}

func normalizeCODStatus(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case CODStatusNotApplicable, CODStatusPendingCollection, CODStatusCollected,
		CODStatusDiscrepancy, CODStatusRemitted, CODStatusFailed, CODStatusManualReconciliationRequired:
		return s, nil
	default:
		return "", fmt.Errorf("%w: invalid cod_status %q", ErrInvalidInput, raw)
	}
}

// parseMoneyMinor parses a non-negative decimal string ("125.50") into integer minor units (12550).
func parseMoneyMinor(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, nil
	}
	if !moneyRegex.MatchString(s) {
		return 0, fmt.Errorf("%w: invalid monetary amount %q", ErrInvalidInput, raw)
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return 0, fmt.Errorf("%w: invalid monetary amount %q", ErrInvalidInput, raw)
	}
	scaled := new(big.Rat).Mul(r, big.NewRat(100, 1))
	if !scaled.IsInt() {
		return 0, fmt.Errorf("%w: monetary amount exceeds 2 decimal places", ErrInvalidInput)
	}
	v := scaled.Num()
	if !v.IsInt64() || v.Int64() < 0 {
		return 0, fmt.Errorf("%w: invalid monetary amount %q", ErrInvalidInput, raw)
	}
	return v.Int64(), nil
}

func formatMoneyMinor(minor int64) string {
	neg := minor < 0
	if neg {
		minor = -minor
	}
	out := fmt.Sprintf("%d.%02d", minor/100, minor%100)
	if neg {
		return "-" + out
	}
	return out
}

// EvaluateCODStatus compares expected vs reported collected/remitted amounts exactly (zero float64).
func EvaluateCODStatus(expectedStr, collectedStr, remittedStr string, supportsCODTrack bool) (string, error) {
	exp, err := parseMoneyMinor(expectedStr)
	if err != nil {
		return "", err
	}
	if exp == 0 {
		return CODStatusNotApplicable, nil
	}
	if strings.TrimSpace(remittedStr) != "" {
		rem, err := parseMoneyMinor(remittedStr)
		if err != nil {
			return "", err
		}
		if rem == exp {
			return CODStatusRemitted, nil
		}
		return CODStatusDiscrepancy, nil
	}
	if strings.TrimSpace(collectedStr) != "" {
		col, err := parseMoneyMinor(collectedStr)
		if err != nil {
			return "", err
		}
		if col == exp {
			return CODStatusCollected, nil
		}
		return CODStatusDiscrepancy, nil
	}
	if !supportsCODTrack {
		return CODStatusManualReconciliationRequired, nil
	}
	return CODStatusPendingCollection, nil
}
