package delivery

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestRegistryAndDefaultProviders(t *testing.T) {
	reg, err := NewRegistry(DefaultProviders()...)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	list := reg.List()
	if len(list) != 2 {
		t.Fatalf("expected 2 default providers, got %d", len(list))
	}

	fdg, err := reg.Get(FDGProviderID)
	if err != nil {
		t.Fatalf("Get(%s): %v", FDGProviderID, err)
	}
	fdgInfo := fdg.Info()
	if !fdgInfo.Implemented || fdgInfo.AvailabilityStatus != "available" {
		t.Fatalf("first_delivery_group must be implemented and available, got %+v", fdgInfo)
	}
	if !fdgInfo.Capabilities.CreateShipment || !fdgInfo.Capabilities.TrackShipment || !fdgInfo.Capabilities.CancelShipment {
		t.Fatalf("first_delivery_group missing expected core capabilities: %+v", fdgInfo.Capabilities)
	}
	if fdgInfo.Capabilities.Webhooks || fdgInfo.Capabilities.CODCollectionTrack || fdgInfo.Capabilities.CODRemittanceTrack {
		t.Fatalf("first_delivery_group must not advertise undocumented webhooks/COD tracking: %+v", fdgInfo.Capabilities)
	}

	navex, err := reg.Get("navex")
	if err != nil {
		t.Fatalf("Get(navex): %v", err)
	}
	navexInfo := navex.Info()
	if navexInfo.Implemented || navexInfo.AvailabilityStatus != "coming_soon" {
		t.Fatalf("navex must remain honestly marked unavailable, got %+v", navexInfo)
	}
	if navexInfo.Capabilities.CreateShipment || navexInfo.Capabilities.Webhooks {
		t.Fatalf("unavailable provider navex must not advertise live capabilities")
	}
	if err := navex.ValidateCredentials(map[string]string{"api_key": "fake"}); !errors.Is(err, ErrProviderUnavailable) {
		t.Fatalf("expected ErrProviderUnavailable from navex, got %v", err)
	}
	if _, err := navex.NewClient(ProviderClientConfig{}); !errors.Is(err, ErrProviderUnavailable) {
		t.Fatalf("expected ErrProviderUnavailable from navex.NewClient, got %v", err)
	}

	if err := reg.Register(DefaultProviders()[0]); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict on duplicate provider registration, got %v", err)
	}
}

func TestStatusProgressionAndOutOfOrderGuard(t *testing.T) {
	cases := []struct {
		cur, next string
		want      bool
	}{
		{StatusCreated, StatusLabelGenerated, true},
		{StatusCreated, StatusPickedUp, true},
		{StatusPickedUp, StatusInTransit, true},
		{StatusInTransit, StatusOutForDelivery, true},
		{StatusOutForDelivery, StatusDelivered, true},
		{StatusInTransit, StatusCreated, false},            // regression blocked
		{StatusDelivered, StatusInTransit, false},          // terminal cannot regress
		{StatusDelivered, StatusCancelled, false},          // terminal cannot change
		{StatusPickedUp, StatusCancelled, false},           // cannot cancel after pickup
		{StatusCreated, StatusCancelled, true},             // can cancel before pickup
		{StatusDeliveryFailed, StatusOutForDelivery, true}, // retry delivery attempt
		{StatusDeliveryFailed, StatusReturned, true},
		{StatusDeliveryFailed, StatusDelivered, true},
		{StatusCreated, StatusCreated, false}, // identical no-op
	}
	for _, tc := range cases {
		if got := CanAdvanceStatus(tc.cur, tc.next); got != tc.want {
			t.Errorf("CanAdvanceStatus(%s, %s) = %v, want %v", tc.cur, tc.next, got, tc.want)
		}
	}
}

func TestEvaluateCODStatusExactDecimal(t *testing.T) {
	cases := []struct {
		name, exp, col, rem string
		track               bool
		want                string
		wantErr             bool
	}{
		{"non-COD", "0.00", "", "", true, CODStatusNotApplicable, false},
		{"COD tracked pending", "125.50", "", "", true, CODStatusPendingCollection, false},
		{"COD unsupported track", "125.50", "", "", false, CODStatusManualReconciliationRequired, false},
		{"COD collected exact", "125.50", "125.50", "", true, CODStatusCollected, false},
		{"COD collected discrepancy short", "125.50", "120.00", "", true, CODStatusDiscrepancy, false},
		{"COD remitted exact", "125.50", "125.50", "125.50", true, CODStatusRemitted, false},
		{"COD remitted discrepancy", "125.50", "125.50", "118.00", true, CODStatusDiscrepancy, false},
		{"invalid decimal", "12.345", "", "", true, "", true},
	}
	for _, tc := range cases {
		got, err := EvaluateCODStatus(tc.exp, tc.col, tc.rem, tc.track)
		if (err != nil) != tc.wantErr {
			t.Fatalf("%s: err=%v wantErr=%v", tc.name, err, tc.wantErr)
		}
		if !tc.wantErr && got != tc.want {
			t.Fatalf("%s: got %q want %q", tc.name, got, tc.want)
		}
	}
}

func TestCredentialConfigValidationAndRedaction(t *testing.T) {
	if _, err := sanitizeConfigMap(map[string]any{"api_key": "secret"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected secret in config rejected, got %v", err)
	}
	if _, err := sanitizeConfigMap(map[string]any{"webhook_secret": "secret"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected webhook_secret in config rejected, got %v", err)
	}
	cleanCfg, err := sanitizeConfigMap(map[string]any{"pickup_hub": "Tunis Nord"})
	if err != nil || cleanCfg["pickup_hub"] != "Tunis Nord" {
		t.Fatalf("expected clean config allowed, got %v %v", cleanCfg, err)
	}

	sanitized := SanitizeError("carrier returned 401 Authorization: Bearer sk_live_12345 api_key=abc999")
	if strings.Contains(sanitized, "sk_live_12345") || strings.Contains(sanitized, "abc999") {
		t.Fatalf("SanitizeError leaked secret: %q", sanitized)
	}

	meta := sanitizeMetadataMap(map[string]any{"hub": "Sfax", "phone": "+21655000000", "api_token": "tok_123"})
	if meta["hub"] != "Sfax" || meta["phone"] != "[REDACTED]" || meta["api_token"] != "[REDACTED]" {
		t.Fatalf("sanitizeMetadataMap failed: %+v", meta)
	}
}

func TestOrderEligibilityValidation(t *testing.T) {
	base := OrderDeliverySnapshot{
		OrderID: "1", OrderStatus: "confirmed", CustomerName: "Amira",
		CustomerPhone: "+21655123456", AddressLine1: "10 Av Habib Bourguiba",
		City: "Tunis", CountryCode: "TN",
	}
	if err := validateOrderForShipment(base); err != nil {
		t.Fatalf("expected valid order accepted, got %v", err)
	}
	cancelled := base
	cancelled.OrderStatus = "cancelled"
	if err := validateOrderForShipment(cancelled); !errors.Is(err, ErrOrderIneligible) {
		t.Fatalf("expected cancelled order rejected, got %v", err)
	}
	noPhone := base
	noPhone.CustomerPhone = ""
	if err := validateOrderForShipment(noPhone); !errors.Is(err, ErrOrderIneligible) {
		t.Fatalf("expected missing phone rejected, got %v", err)
	}
}

func TestHMACSignatureHelperAndErrorClassification(t *testing.T) {
	payload := []byte(`{"event":"delivered","id":"evt-1"}`)
	secret := "whsec_test_1234567890"
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	validSig := hex.EncodeToString(mac.Sum(nil))

	if err := VerifyHMACSHA256Signature(payload, secret, validSig); err != nil {
		t.Fatalf("expected valid HMAC accepted, got %v", err)
	}
	if err := VerifyHMACSHA256Signature(payload, secret, "sha256="+validSig); err != nil {
		t.Fatalf("expected sha256= prefixed HMAC accepted, got %v", err)
	}
	if err := VerifyHMACSHA256Signature(payload, "", validSig); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("expected empty secret rejected, got %v", err)
	}
	if err := VerifyHMACSHA256Signature(payload, secret, "deadbeef"); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("expected invalid HMAC rejected, got %v", err)
	}

	now := time.Now().UTC()
	if err := VerifyTimestampReplayWindow(now.Format(time.RFC3339), now, DefaultWebhookMaxSkew); err != nil {
		t.Fatalf("expected fresh RFC3339 timestamp accepted, got %v", err)
	}
	if err := VerifyTimestampReplayWindow(now.Add(-10*time.Minute).Format(time.RFC3339), now, DefaultWebhookMaxSkew); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("expected stale timestamp rejected, got %v", err)
	}
	if err := VerifyTimestampReplayWindow("", now, DefaultWebhookMaxSkew); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("expected missing timestamp rejected, got %v", err)
	}

	if !errors.Is(classifyProviderErr(ErrProviderTransient), ErrProviderTransient) {
		t.Fatal("expected transient classification preserved")
	}
	if !errors.Is(classifyProviderErr(errors.New("bad address")), ErrProviderPermanent) {
		t.Fatal("expected non-transient error classified permanent")
	}
	_ = context.Background()
}
