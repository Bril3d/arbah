package payments

import (
	"context"
	"fmt"
	"strings"

	"github.com/Bril3d/arbah/services/api/internal/modules/cart"
	"github.com/Bril3d/arbah/services/api/internal/modules/catalog"
	"github.com/Bril3d/arbah/services/api/internal/modules/orders"
)

// CODProvider implements Cash on Delivery initiation, collection verification rules,
// and authorized manual refund calculations without external payment gateways.
type CODProvider struct{}

// NewCODProvider constructs the built-in COD payment provider adapter.
func NewCODProvider() *CODProvider {
	return &CODProvider{}
}

func (*CODProvider) Name() string {
	return ProviderCOD
}

func (*CODProvider) Capabilities() ProviderCapabilities {
	return ProviderCapabilities{
		SupportsPartialRefunds: true,
		SupportsWebhooks:       false,
		SupportsStatusPolling:  false,
		SupportsReversals:      true,
		ReportsProviderFees:    false,
		RequiresRedirect:       false,
	}
}

func (*CODProvider) SupportsMethod(methodType string) bool {
	return strings.EqualFold(strings.TrimSpace(methodType), MethodTypeCOD)
}

func (*CODProvider) InitiatePayment(_ context.Context, req InitiationRequest) (InitiationResult, error) {
	if !strings.EqualFold(strings.TrimSpace(req.MethodType), MethodTypeCOD) {
		return InitiationResult{}, fmt.Errorf("%w: COD provider only supports cod method_type", ErrInvalidInput)
	}
	amountStr, _, err := catalog.ParseDecimalPrice(req.Amount, "amount")
	if err != nil {
		return InitiationResult{}, err
	}
	cur := strings.ToUpper(strings.TrimSpace(req.CurrencyCode))
	if len(cur) != 3 {
		return InitiationResult{}, fmt.Errorf("%w: invalid currency_code", ErrInvalidInput)
	}

	return InitiationResult{
		Provider:           ProviderCOD,
		MethodType:         MethodTypeCOD,
		Status:             PaymentStatusPending,
		OrderPaymentStatus: orders.PaymentStatusPending,
		Metadata: map[string]any{
			"order_number":  req.OrderNumber,
			"amount":        amountStr,
			"currency_code": cur,
		},
	}, nil
}

func (*CODProvider) VerifyPayment(_ context.Context, req VerificationRequest) (VerificationResult, error) {
	if err := VerifyExpectedAmountAndCurrency(req.ExpectedAmount, req.ExpectedCurrencyCode, req.ReportedAmount, req.ReportedCurrencyCode); err != nil {
		return VerificationResult{}, err
	}
	return VerificationResult{
		Verified:               true,
		NormalizedStatus:       PaymentStatusPaid,
		OrderPaymentStatus:     orders.PaymentStatusPaid,
		ProviderTransactionRef: req.ProviderTransactionRef,
	}, nil
}

func (*CODProvider) RefundPayment(_ context.Context, req RefundRequest) (RefundResult, error) {
	_, refundMinor, err := catalog.ParseDecimalPrice(req.Amount, "amount")
	if err != nil {
		return RefundResult{}, err
	}
	if refundMinor <= 0 {
		return RefundResult{}, fmt.Errorf("%w: refund amount must be positive", ErrInvalidInput)
	}
	_, prevMinor, err := catalog.ParseDecimalPrice(req.PreviouslyRefunded, "previously_refunded")
	if err != nil {
		return RefundResult{}, err
	}
	_, capturedMinor, err := catalog.ParseDecimalPrice(req.TotalCapturedAmount, "captured_amount")
	if err != nil {
		return RefundResult{}, err
	}

	remainingMinor := capturedMinor - prevMinor
	if refundMinor > remainingMinor {
		return RefundResult{}, fmt.Errorf("%w: refund amount exceeds remaining captured balance", ErrConflict)
	}

	newTotalMinor := prevMinor + refundMinor
	newTotalStr, err := cart.FormatMinorUnits(newTotalMinor)
	if err != nil {
		return RefundResult{}, err
	}
	refundStr, err := cart.FormatMinorUnits(refundMinor)
	if err != nil {
		return RefundResult{}, err
	}

	status := PaymentStatusPartiallyRefunded
	orderStatus := orders.PaymentStatusPartiallyRefunded
	if newTotalMinor == capturedMinor {
		status = PaymentStatusRefunded
		orderStatus = orders.PaymentStatusRefunded
	}

	return RefundResult{
		Status:             status,
		OrderPaymentStatus: orderStatus,
		NewRefundedTotal:   newTotalStr,
		EventType:          "cod.refunded",
		SafeMetadata: map[string]any{
			"refund_amount":  refundStr,
			"refunded_total": newTotalStr,
			"currency_code":  strings.ToUpper(strings.TrimSpace(req.CurrencyCode)),
			"reason":         strings.TrimSpace(req.Reason),
		},
	}, nil
}
