package payments

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/config"
	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/orders"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/Bril3d/arbah/services/api/internal/platform/logging"
	"github.com/Bril3d/arbah/services/api/internal/server"
	"github.com/jackc/pgx/v5"
)

func TestCODProviderAndStatusNormalization(t *testing.T) {
	cod := NewCODProvider()
	if cod.Name() != ProviderCOD || !cod.SupportsMethod(MethodTypeCOD) || cod.SupportsMethod("card") {
		t.Fatalf("unexpected CODProvider capabilities")
	}

	initRes, err := cod.InitiatePayment(context.Background(), InitiationRequest{
		StoreID:      "11111111-1111-4111-8111-111111111111",
		OrderID:      "22222222-2222-4222-8222-222222222222",
		OrderNumber:  "ORD-000001",
		MethodType:   "cod",
		Amount:       "45.50",
		CurrencyCode: "usd",
	})
	if err != nil {
		t.Fatalf("InitiatePayment() error: %v", err)
	}
	if initRes.Status != PaymentStatusPending || initRes.OrderPaymentStatus != orders.PaymentStatusPending {
		t.Fatalf("expected pending COD initiation, got %+v", initRes)
	}

	// VerifyPayment catches amount/currency mismatches.
	if _, err := cod.VerifyPayment(context.Background(), VerificationRequest{
		ExpectedAmount: "45.50", ExpectedCurrencyCode: "USD",
		ReportedAmount: "45.00", ReportedCurrencyCode: "USD",
	}); !errors.Is(err, ErrAmountMismatch) {
		t.Fatalf("expected ErrAmountMismatch for wrong amount, got %v", err)
	}
	if _, err := cod.VerifyPayment(context.Background(), VerificationRequest{
		ExpectedAmount: "45.50", ExpectedCurrencyCode: "USD",
		ReportedAmount: "45.50", ReportedCurrencyCode: "EUR",
	}); !errors.Is(err, ErrAmountMismatch) {
		t.Fatalf("expected ErrAmountMismatch for wrong currency, got %v", err)
	}

	// Refund calculations in minor units.
	partial, err := cod.RefundPayment(context.Background(), RefundRequest{
		Amount: "15.25", CurrencyCode: "USD", Reason: "damaged item",
		PreviouslyRefunded: "0.00", TotalCapturedAmount: "45.50",
	})
	if err != nil || partial.Status != PaymentStatusPartiallyRefunded || partial.NewRefundedTotal != "15.25" {
		t.Fatalf("unexpected partial refund result: %+v err=%v", partial, err)
	}
	full, err := cod.RefundPayment(context.Background(), RefundRequest{
		Amount: "30.25", CurrencyCode: "USD", Reason: "rest refunded",
		PreviouslyRefunded: "15.25", TotalCapturedAmount: "45.50",
	})
	if err != nil || full.Status != PaymentStatusRefunded || full.NewRefundedTotal != "45.50" {
		t.Fatalf("unexpected full refund result: %+v err=%v", full, err)
	}
	if _, err := cod.RefundPayment(context.Background(), RefundRequest{
		Amount: "0.01", CurrencyCode: "USD", Reason: "over",
		PreviouslyRefunded: "45.50", TotalCapturedAmount: "45.50",
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict for over-refund, got %v", err)
	}
}

func TestSafeMetadataRejectsSecretsAndCardData(t *testing.T) {
	if _, _, err := NormalizeSafeMetadataJSON(map[string]any{"instructions": "Collect exact change"}, "configuration"); err != nil {
		t.Fatalf("expected safe config accepted, got %v", err)
	}
	for _, key := range []string{"secret_key", "api_key", "webhook_secret", "card_number", "cvv", "pan"} {
		if _, _, err := NormalizeSafeMetadataJSON(map[string]any{key: "sensitive"}, "configuration"); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("expected key %q rejected with ErrInvalidInput, got %v", key, err)
		}
	}
	if _, _, err := NormalizeSafeMetadataJSON(map[string]any{"nested": map[string]any{"private_key": "abc"}}, "configuration"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected nested secret rejected")
	}
}

type testHMACVerifier struct{}

func (testHMACVerifier) ProviderName() string { return "stripe" }
func (testHMACVerifier) VerifySignature(payload []byte, headers map[string]string, secret string) error {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(payload)
	expected := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(strings.ToLower(headers["X-Signature"])), []byte(expected)) {
		return errors.New("signature mismatch")
	}
	return nil
}
func (testHMACVerifier) ParseEvent(_ context.Context, payload []byte) (NormalizedWebhookEvent, error) {
	var evt NormalizedWebhookEvent
	if err := json.Unmarshal(payload, &evt); err != nil {
		return NormalizedWebhookEvent{}, err
	}
	return evt, nil
}

type stubRepo struct{}

func (stubRepo) ListPublicPaymentMethods(context.Context, database.TenantContext) ([]PublicPaymentMethod, error) {
	return nil, nil
}
func (stubRepo) ListPaymentMethods(context.Context, middleware.StoreContext) ([]PaymentMethod, error) {
	return nil, nil
}
func (stubRepo) CreatePaymentMethod(context.Context, middleware.StoreContext, string, string, string, bool, []byte, int) (PaymentMethod, error) {
	return PaymentMethod{}, nil
}
func (stubRepo) UpdatePaymentMethod(context.Context, middleware.StoreContext, string, *string, *bool, []byte, *int) (PaymentMethod, error) {
	return PaymentMethod{}, ErrNotFound
}
func (stubRepo) ListPayments(context.Context, middleware.StoreContext, PaymentFilter) ([]Payment, PageMeta, error) {
	return nil, PageMeta{}, nil
}
func (stubRepo) GetPaymentByID(context.Context, middleware.StoreContext, string) (Payment, error) {
	return Payment{}, ErrNotFound
}
func (stubRepo) ConfirmCODCollection(context.Context, middleware.StoreContext, string, string, string) (Payment, error) {
	return Payment{}, ErrNotFound
}
func (stubRepo) ApplyRefund(context.Context, middleware.StoreContext, string, Provider, RefundRequest, string) (Payment, error) {
	return Payment{}, ErrNotFound
}
func (stubRepo) ListTransactions(context.Context, middleware.StoreContext, TransactionFilter) ([]PaymentTransaction, PageMeta, error) {
	return nil, PageMeta{}, nil
}
func (stubRepo) GetTransactionByID(context.Context, middleware.StoreContext, string) (PaymentTransaction, error) {
	return PaymentTransaction{}, ErrNotFound
}
func (stubRepo) RecordReversal(context.Context, middleware.StoreContext, string, RecordReversalInput) (PaymentTransaction, bool, error) {
	return PaymentTransaction{}, false, ErrNotFound
}
func (stubRepo) RecordFee(context.Context, middleware.StoreContext, string, RecordFeeInput) (PaymentTransaction, bool, error) {
	return PaymentTransaction{}, false, ErrNotFound
}
func (stubRepo) RecordAdjustment(context.Context, middleware.StoreContext, string, RecordAdjustmentInput) (PaymentTransaction, bool, error) {
	return PaymentTransaction{}, false, ErrNotFound
}
func (stubRepo) ReconcileStore(context.Context, middleware.StoreContext) (ReconciliationReport, error) {
	return ReconciliationReport{}, nil
}
func (stubRepo) GetEnabledPaymentMethodInTx(context.Context, pgx.Tx, string, string) (PaymentMethod, error) {
	return PaymentMethod{}, ErrMethodUnavailable
}
func (stubRepo) CreatePaymentInTx(context.Context, pgx.Tx, string, string, string, *string, InitiationResult, string, string, []byte, time.Time) (Payment, error) {
	return Payment{}, nil
}
func (stubRepo) HandleOrderCancelledInTx(context.Context, pgx.Tx, string, string, string, string) error {
	return nil
}
func (stubRepo) ProcessWebhookInTx(context.Context, database.TenantContext, string, NormalizedWebhookEvent, []byte) (Payment, bool, error) {
	return Payment{}, false, nil
}

type fakeResolver struct{}

func (fakeResolver) ResolvePublicStore(context.Context, string) (stores.PublicStoreResolution, error) {
	return stores.PublicStoreResolution{
		StoreID:      "11111111-1111-4111-8111-111111111111",
		TenantID:     "22222222-2222-4222-8222-222222222222",
		CurrencyCode: "USD",
	}, nil
}

type stubAuthN struct{}

func (stubAuthN) AuthenticateToken(context.Context, string) (middleware.AuthPrincipal, error) {
	return middleware.AuthPrincipal{}, errors.New("unauthenticated")
}

type stubAuthZ struct{}

func (stubAuthZ) AuthorizeStoreAccess(context.Context, string, string, string) (middleware.StoreContext, error) {
	return middleware.StoreContext{}, errors.New("forbidden")
}

func TestWebhookSignatureRejectionAndHandlerValidation(t *testing.T) {
	reg, err := NewProviderRegistry(NewCODProvider())
	if err != nil {
		t.Fatalf("NewProviderRegistry() error: %v", err)
	}
	if err := reg.RegisterWebhookVerifier(testHMACVerifier{}); err != nil {
		t.Fatalf("RegisterWebhookVerifier() error: %v", err)
	}
	svc, err := NewService(stubRepo{}, fakeResolver{}, reg)
	if err != nil {
		t.Fatalf("NewService() error: %v", err)
	}

	_, _, err = svc.ProcessVerifiedWebhook(
		context.Background(),
		"22222222-2222-4222-8222-222222222222",
		"11111111-1111-4111-8111-111111111111",
		"stripe",
		[]byte(`{"event_reference":"evt_1","payment_id":"33333333-3333-4333-8333-333333333333","status":"paid","amount":"10.00","currency_code":"USD"}`),
		map[string]string{"X-Signature": "deadbeef"},
		"whsec_test",
	)
	if !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("expected ErrInvalidSignature, got %v", err)
	}

	csrf := middleware.NewCSRFManager("arbah_csrf", strings.Repeat("a", 32), false, time.Hour, nil)
	h, err := NewHandler(svc, stubAuthN{}, stubAuthZ{}, csrf, HandlerConfig{})
	if err != nil {
		t.Fatalf("NewHandler() error: %v", err)
	}
	srv, err := server.New(config.Config{
		Env: "test", HTTPAddr: ":0",
		HTTPReadTimeout: 5 * time.Second, HTTPWriteTimeout: 5 * time.Second,
		HTTPIdleTimeout: 30 * time.Second, HTTPShutdownTimeout: 5 * time.Second,
	}, logging.New(bytes.NewBuffer(nil), 0, "test"), nil, server.WithV1Routes(h))
	if err != nil {
		t.Fatalf("server.New() error: %v", err)
	}

	reqBadHost := httptest.NewRequest(http.MethodGet, "/api/v1/public/payment-methods", nil)
	reqBadHost.Host = "bad_host!"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, reqBadHost)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad host status = %d, want 400", rec.Code)
	}
}

func TestWebhookTransitionStateMachine(t *testing.T) {
	// Valid forward transitions
	valid := []struct {
		from, to PaymentStatus
		late     bool
	}{
		{PaymentStatusPending, PaymentStatusPaid, false},
		{PaymentStatusPending, PaymentStatusAuthorized, false},
		{PaymentStatusAuthorized, PaymentStatusPaid, false},
		{PaymentStatusPaid, PaymentStatusPaid, false}, // idempotent replay
		{PaymentStatusPaid, PaymentStatusRefunded, false},
		{PaymentStatusPaid, PaymentStatusPartiallyRefunded, false},
		{PaymentStatusPartiallyRefunded, PaymentStatusRefunded, false},
		{PaymentStatusCancelled, PaymentStatusPaid, true}, // late capture on cancelled order flags refund_required
	}
	for _, tc := range valid {
		if !isValidWebhookTransition(tc.from, tc.to, tc.late) {
			t.Errorf("expected transition %s -> %s (late=%v) valid", tc.from, tc.to, tc.late)
		}
	}

	// Disallowed regressions & terminal exits
	invalid := []struct {
		from, to PaymentStatus
		late     bool
	}{
		{PaymentStatusRefunded, PaymentStatusPaid, false},
		{PaymentStatusRefunded, PaymentStatusAuthorized, false},
		{PaymentStatusPaid, PaymentStatusPending, false},
		{PaymentStatusPaid, PaymentStatusFailed, false},
		{PaymentStatusCancelled, PaymentStatusPending, false},
		{PaymentStatusCancelled, PaymentStatusPaid, false},
	}
	for _, tc := range invalid {
		if isValidWebhookTransition(tc.from, tc.to, tc.late) {
			t.Errorf("expected transition %s -> %s (late=%v) rejected", tc.from, tc.to, tc.late)
		}
	}
}

func TestLedgerValidationAndRefundEligibility(t *testing.T) {
	caps := NewCODProvider().Capabilities()
	if !caps.SupportsPartialRefunds || caps.SupportsWebhooks || caps.ReportsProviderFees || caps.RequiresRedirect {
		t.Fatalf("unexpected COD capabilities: %+v", caps)
	}

	validCombos := []struct {
		typ TransactionType
		st  TransactionStatus
		dir TransactionDirection
	}{
		{TxTypeCollection, TxStatusPending, TxDirectionInflow},
		{TxTypeCollection, TxStatusSucceeded, TxDirectionInflow},
		{TxTypeCollection, TxStatusFailed, TxDirectionInflow},
		{TxTypeRefund, TxStatusPending, TxDirectionOutflow},
		{TxTypeRefund, TxStatusSucceeded, TxDirectionOutflow},
		{TxTypeReversal, TxStatusSucceeded, TxDirectionOutflow},
		{TxTypeFee, TxStatusSucceeded, TxDirectionOutflow},
		{TxTypeAdjustment, TxStatusSucceeded, TxDirectionInflow},
		{TxTypeAdjustment, TxStatusSucceeded, TxDirectionOutflow},
	}
	for _, tc := range validCombos {
		if err := ValidateTransactionCombination(tc.typ, tc.st, tc.dir); err != nil {
			t.Errorf("expected valid combo (%s, %s, %s), got %v", tc.typ, tc.st, tc.dir, err)
		}
	}

	invalidCombos := []struct {
		typ TransactionType
		st  TransactionStatus
		dir TransactionDirection
	}{
		{TxTypeCollection, TxStatusSucceeded, TxDirectionOutflow},
		{TxTypeRefund, TxStatusSucceeded, TxDirectionInflow},
		{TxTypeFee, TxStatusPending, TxDirectionOutflow},
		{TxTypeAdjustment, TxStatusPending, TxDirectionInflow},
		{TxTypeReversal, TxStatusReversed, TxDirectionOutflow},
	}
	for _, tc := range invalidCombos {
		if err := ValidateTransactionCombination(tc.typ, tc.st, tc.dir); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("expected ErrInvalidInput for (%s, %s, %s), got %v", tc.typ, tc.st, tc.dir, err)
		}
	}

	// Refund eligibility: succeeded(40.00) + pending(30.00) + request(30.01) > collected(100.00) -> ErrConflict.
	if err := ValidateRefundEligibility(10000, 4000, 3000, 3000); err != nil {
		t.Fatalf("expected exact remaining refund allowed, got %v", err)
	}
	if err := ValidateRefundEligibility(10000, 4000, 3000, 3001); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict when pending+succeeded+requested > collected, got %v", err)
	}
	if err := ValidateRefundEligibility(0, 0, 0, 100); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("expected ErrInvalidTransition when nothing collected, got %v", err)
	}

	if _, err := NormalizeIdempotencyKey("  "); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected blank idempotency key rejected")
	}
	if _, err := NormalizeIdempotencyKey("key with spaces"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected spaced idempotency key rejected")
	}
	if k, err := NormalizeIdempotencyKey("cod-ui-123"); err != nil || k != "cod-ui-123" {
		t.Fatalf("unexpected idempotency key result: %q err=%v", k, err)
	}

	// LEDGER-004: collection + reversed is disallowed.
	if err := ValidateTransactionCombination(TxTypeCollection, TxStatusReversed, TxDirectionInflow); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected collection+reversed rejected, got %v", err)
	}
}

func TestUnifiedFinancialTruthTable(t *testing.T) {
	cases := []struct {
		name      string
		coll      int64
		refSucc   int64
		revSucc   int64
		refPend   int64
		revPend   int64
		wantRem   int64
		wantState string
		reqOp     OutflowOperation
		reqAmt    int64
		wantErr   error
	}{
		{"fresh collected 100", 10000, 0, 0, 0, 0, 10000, "paid", OutflowRefund, 10000, nil},
		{"refund 60 -> rem 40", 10000, 6000, 0, 0, 0, 4000, "partially_refunded", OutflowReversal, 4000, nil},
		{"refund 60 + rev 40 -> rem 0", 10000, 6000, 4000, 0, 0, 0, "refunded_and_reversed", OutflowRefund, 1, ErrConflict},
		{"20 ref + 30 rev + 10 pend ref + 10 pend rev -> rem 30", 10000, 2000, 3000, 1000, 1000, 3000, "partially_refunded_and_reversed", OutflowRefund, 3000, nil},
		{"full reversal 100 -> rem 0", 10000, 0, 10000, 0, 0, 0, "reversed", OutflowRefund, 3000, ErrConflict},
		{"full refund 100 -> rem 0", 10000, 10000, 0, 0, 0, 0, "refunded", OutflowReversal, 100, ErrConflict},
		{"pending refund 60 -> rem 40", 10000, 0, 0, 6000, 0, 4000, "paid", OutflowReversal, 6000, ErrConflict},
		{"pending reversal 60 -> rem 40", 10000, 0, 0, 0, 6000, 4000, "paid", OutflowRefund, 6000, ErrConflict},
		{"refund 60 then rev 60 -> invalid", 10000, 6000, 0, 0, 0, 4000, "partially_refunded", OutflowReversal, 6000, ErrConflict},
		{"partial reversal 30 -> partially_reversed", 10000, 0, 3000, 0, 0, 7000, "partially_reversed", OutflowRefund, 7000, nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			elig := ComputePaymentEligibility(tc.coll, tc.refSucc, PaymentStatusPaid, PaymentLedgerTotals{
				CollectionRows:          1,
				CollectedMinor:          tc.coll,
				RefundsSucceededMinor:   tc.refSucc,
				RefundsPendingMinor:     tc.refPend,
				ReversalsSucceededMinor: tc.revSucc,
				ReversalsPendingMinor:   tc.revPend,
			})
			if elig.RemainingOutflowMinor != tc.wantRem {
				t.Fatalf("remaining = %d, want %d", elig.RemainingOutflowMinor, tc.wantRem)
			}
			if elig.EffectiveState != tc.wantState {
				t.Fatalf("effective_state = %q, want %q", elig.EffectiveState, tc.wantState)
			}
			err := ValidateOutflowEligibility(elig, tc.reqOp, tc.reqAmt)
			if tc.wantErr == nil && err != nil {
				t.Fatalf("expected nil err, got %v", err)
			}
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Fatalf("expected %v, got %v", tc.wantErr, err)
			}
		})
	}
}
