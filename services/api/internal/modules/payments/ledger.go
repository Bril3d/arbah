package payments

import (
	"fmt"
	"strings"
	"time"
)

const (
	maxIdempotencyKeyLen = 128
	maxProviderRefLen    = 128
)

// TransactionType classifies an immutable financial ledger entry.
type TransactionType string

const (
	TxTypeCollection TransactionType = "collection"
	TxTypeRefund     TransactionType = "refund"
	TxTypeReversal   TransactionType = "reversal"
	TxTypeFee        TransactionType = "fee"
	TxTypeAdjustment TransactionType = "adjustment"
)

// TransactionStatus tracks the execution state of a financial ledger entry.
type TransactionStatus string

const (
	TxStatusPending   TransactionStatus = "pending"
	TxStatusSucceeded TransactionStatus = "succeeded"
	TxStatusFailed    TransactionStatus = "failed"
	TxStatusReversed  TransactionStatus = "reversed"
)

// TransactionDirection expresses signed cash-flow impact while keeping amount > 0.
type TransactionDirection string

const (
	TxDirectionInflow  TransactionDirection = "inflow"
	TxDirectionOutflow TransactionDirection = "outflow"
)

// PaymentTransaction represents one immutable money-movement record in public.payment_transactions.
// Terminal rows (status != pending) are immutable at the database level via trigger.
type PaymentTransaction struct {
	ID                   string               `json:"id"`
	TenantID             string               `json:"tenant_id"`
	StoreID              string               `json:"store_id"`
	PaymentID            string               `json:"payment_id"`
	OrderID              string               `json:"order_id"`
	OrderNumber          string               `json:"order_number,omitempty"`
	TransactionType      TransactionType      `json:"transaction_type"`
	Status               TransactionStatus    `json:"status"`
	Direction            TransactionDirection `json:"direction"`
	Amount               string               `json:"amount"`
	CurrencyCode         string               `json:"currency_code"`
	Provider             string               `json:"provider"`
	ProviderReference    *string              `json:"provider_reference,omitempty"`
	IdempotencyKey       string               `json:"idempotency_key"`
	RelatedTransactionID *string              `json:"related_transaction_id,omitempty"`
	ActorUserID          *string              `json:"actor_user_id,omitempty"`
	Reason               string               `json:"reason,omitempty"`
	OccurredAt           time.Time            `json:"occurred_at"`
	CreatedAt            time.Time            `json:"created_at"`
	Metadata             map[string]any       `json:"metadata"`
}

// TransactionFilter holds validated store-scoped ledger query filters.
type TransactionFilter struct {
	Page            int
	Limit           int
	PaymentID       string
	OrderID         string
	TransactionType string
	Status          string
	Provider        string
	From            *time.Time
	To              *time.Time
}

// RecordReversalInput records an actual financial reversal (e.g. chargeback) against a
// prior succeeded collection without mutating or deleting the original collection.
type RecordReversalInput struct {
	RelatedTransactionID string
	Amount               string
	Reason               string
	ProviderReference    string
	IdempotencyKey       string
	OccurredAt           *time.Time
}

// RecordFeeInput records an actual provider fee when verified fee data is available.
type RecordFeeInput struct {
	Amount            string
	ProviderReference string
	IdempotencyKey    string
	Note              string
	OccurredAt        *time.Time
}

// RecordAdjustmentInput records an authorized, reasoned compensating ledger adjustment.
type RecordAdjustmentInput struct {
	Direction      string
	Amount         string
	Reason         string
	IdempotencyKey string
	OccurredAt     *time.Time
}

// ReconciliationAnomalyType identifies a specific discrepancy detected during reconciliation.
type ReconciliationAnomalyType string

const (
	AnomalyPaidWithoutCollectionTx    ReconciliationAnomalyType = "paid_without_collection_tx"
	AnomalyRefundAmountMismatch       ReconciliationAnomalyType = "refund_amount_mismatch"
	AnomalyOverRefunded               ReconciliationAnomalyType = "over_refunded"
	AnomalyDuplicateProviderReference ReconciliationAnomalyType = "duplicate_provider_reference"
	AnomalyDuplicateCODCollection     ReconciliationAnomalyType = "duplicate_cod_collection"
	AnomalyNegativeRetainedAmount     ReconciliationAnomalyType = "negative_retained_amount"
	AnomalyCurrencyMismatch           ReconciliationAnomalyType = "currency_mismatch"
	AnomalyMissingTransactionRecords  ReconciliationAnomalyType = "missing_transaction_records"
)

// ReconciliationFinding represents one auditable discrepancy without silently modifying state.
type ReconciliationFinding struct {
	AnomalyType ReconciliationAnomalyType `json:"anomaly_type"`
	Severity    string                    `json:"severity"` // "high" | "medium" | "info"
	PaymentID   *string                   `json:"payment_id,omitempty"`
	OrderID     *string                   `json:"order_id,omitempty"`
	OrderNumber string                    `json:"order_number,omitempty"`
	Legacy      bool                      `json:"legacy_pre_ledger"`
	Message     string                    `json:"message"`
	Expected    string                    `json:"expected,omitempty"`
	Actual      string                    `json:"actual,omitempty"`
}

// ReconciliationSummary aggregates exact ledger totals and point-in-time payment obligations.
type ReconciliationSummary struct {
	CurrencyCode              string     `json:"currency_code"`
	TotalCollections          string     `json:"total_collections"`
	TotalRefunds              string     `json:"total_refunds"`
	TotalReversals            string     `json:"total_reversals"`
	TotalFees                 string     `json:"total_fees"`
	TotalAdjustmentsInflow    string     `json:"total_adjustments_inflow"`
	TotalAdjustmentsOutflow   string     `json:"total_adjustments_outflow"`
	NetCashRetained           string     `json:"net_cash_retained"`
	PendingCollections        string     `json:"pending_collections"`
	PendingCODCollections     string     `json:"pending_cod_collections"`
	PendingRefunds            string     `json:"pending_refunds"`
	OutstandingRefundAmount   string     `json:"outstanding_refund_amount"`
	UnreconciledPaymentsCount int64      `json:"unreconciled_payments_count"`
	LegacyPaidWithoutLedger   int64      `json:"legacy_paid_without_ledger"`
	LedgerCoverageStartedAt   *time.Time `json:"ledger_coverage_started_at,omitempty"`
	HistoricalDataNote        string     `json:"historical_data_note,omitempty"`
}

// ReconciliationReport is returned by GET /api/v1/admin/payments/reconciliation.
type ReconciliationReport struct {
	GeneratedAt time.Time               `json:"generated_at"`
	Summary     ReconciliationSummary   `json:"summary"`
	Findings    []ReconciliationFinding `json:"findings"`
}

// NormalizeTransactionType validates a ledger transaction_type string.
func NormalizeTransactionType(raw string) (TransactionType, error) {
	t := TransactionType(strings.ToLower(strings.TrimSpace(raw)))
	switch t {
	case TxTypeCollection, TxTypeRefund, TxTypeReversal, TxTypeFee, TxTypeAdjustment:
		return t, nil
	default:
		return "", fmt.Errorf("%w: unsupported transaction_type", ErrInvalidInput)
	}
}

// NormalizeTransactionStatus validates a ledger transaction status string.
func NormalizeTransactionStatus(raw string) (TransactionStatus, error) {
	s := TransactionStatus(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case TxStatusPending, TxStatusSucceeded, TxStatusFailed, TxStatusReversed:
		return s, nil
	default:
		return "", fmt.Errorf("%w: unsupported transaction status", ErrInvalidInput)
	}
}

// NormalizeTransactionDirection validates inflow/outflow direction.
func NormalizeTransactionDirection(raw string) (TransactionDirection, error) {
	d := TransactionDirection(strings.ToLower(strings.TrimSpace(raw)))
	switch d {
	case TxDirectionInflow, TxDirectionOutflow:
		return d, nil
	default:
		return "", fmt.Errorf("%w: direction must be 'inflow' or 'outflow'", ErrInvalidInput)
	}
}

// ValidateTransactionCombination mirrors the PostgreSQL CHECK constraint for type/status/direction.
func ValidateTransactionCombination(txType TransactionType, status TransactionStatus, dir TransactionDirection) error {
	switch txType {
	case TxTypeCollection:
		if dir == TxDirectionInflow && (status == TxStatusPending || status == TxStatusSucceeded || status == TxStatusFailed || status == TxStatusReversed) {
			return nil
		}
	case TxTypeRefund:
		if dir == TxDirectionOutflow && (status == TxStatusPending || status == TxStatusSucceeded || status == TxStatusFailed) {
			return nil
		}
	case TxTypeReversal:
		if dir == TxDirectionOutflow && (status == TxStatusPending || status == TxStatusSucceeded || status == TxStatusFailed) {
			return nil
		}
	case TxTypeFee:
		if dir == TxDirectionOutflow && (status == TxStatusSucceeded || status == TxStatusFailed) {
			return nil
		}
	case TxTypeAdjustment:
		if (dir == TxDirectionInflow || dir == TxDirectionOutflow) && status == TxStatusSucceeded {
			return nil
		}
	}
	return fmt.Errorf("%w: invalid combination type=%s status=%s direction=%s", ErrInvalidInput, txType, status, dir)
}

// NormalizeIdempotencyKey validates a caller-supplied or server-generated idempotency key.
func NormalizeIdempotencyKey(raw string) (string, error) {
	k := strings.TrimSpace(raw)
	if k == "" || len(k) > maxIdempotencyKeyLen {
		return "", fmt.Errorf("%w: idempotency_key must be between 1 and %d characters", ErrInvalidInput, maxIdempotencyKeyLen)
	}
	for _, r := range k {
		if r < 0x21 || r > 0x7e {
			return "", fmt.Errorf("%w: idempotency_key must contain only printable ASCII characters without spaces", ErrInvalidInput)
		}
	}
	return k, nil
}

// NormalizeProviderReference validates an optional external provider reference.
func NormalizeProviderReference(raw string) (*string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return nil, nil
	}
	if len(v) > maxProviderRefLen {
		return nil, fmt.Errorf("%w: provider_reference must not exceed %d characters", ErrInvalidInput, maxProviderRefLen)
	}
	return &v, nil
}

// ValidateRefundEligibility verifies in exact integer minor units that:
// succeededRefunds + pendingRefunds + requested <= eligibleCollected.
func ValidateRefundEligibility(eligibleCollectedMinor, succeededRefundsMinor, pendingRefundsMinor, requestedMinor int64) error {
	if requestedMinor <= 0 {
		return fmt.Errorf("%w: refund amount must be greater than zero", ErrInvalidInput)
	}
	if eligibleCollectedMinor <= 0 {
		return fmt.Errorf("%w: payment has no eligible collected balance to refund", ErrInvalidTransition)
	}
	committed := succeededRefundsMinor + pendingRefundsMinor
	remaining := eligibleCollectedMinor - committed
	if requestedMinor > remaining {
		return fmt.Errorf("%w: refund amount exceeds available collected balance (accounting for pending and completed refunds)", ErrConflict)
	}
	return nil
}

func normalizeTransactionFilter(f TransactionFilter) (TransactionFilter, error) {
	out := TransactionFilter{
		Page:      f.Page,
		Limit:     f.Limit,
		PaymentID: strings.TrimSpace(f.PaymentID),
		OrderID:   strings.TrimSpace(f.OrderID),
		Provider:  strings.ToLower(strings.TrimSpace(f.Provider)),
		From:      f.From,
		To:        f.To,
	}
	if out.Page <= 0 {
		out.Page = 1
	}
	if out.Limit <= 0 {
		out.Limit = defaultPaymentLimit
	}
	if out.Limit > maxPaymentLimit {
		return TransactionFilter{}, fmt.Errorf("%w: limit must not exceed %d", ErrInvalidInput, maxPaymentLimit)
	}
	if strings.TrimSpace(f.TransactionType) != "" {
		t, err := NormalizeTransactionType(f.TransactionType)
		if err != nil {
			return TransactionFilter{}, err
		}
		out.TransactionType = string(t)
	}
	if strings.TrimSpace(f.Status) != "" {
		s, err := NormalizeTransactionStatus(f.Status)
		if err != nil {
			return TransactionFilter{}, err
		}
		out.Status = string(s)
	}
	if out.From != nil && out.To != nil && !out.To.After(*out.From) {
		return TransactionFilter{}, fmt.Errorf("%w: 'to' must be after 'from'", ErrInvalidInput)
	}
	return out, nil
}
