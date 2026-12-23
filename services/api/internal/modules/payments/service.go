package payments

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/catalog"
	"github.com/Bril3d/arbah/services/api/internal/modules/orders"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
)

// Service orchestrates payment methods, COD initiation/collection, manual refunds,
// and provider-neutral webhook verification.
type Service struct {
	repo     Repository
	resolver StoreResolver
	registry *ProviderRegistry
}

// NewService constructs a payments Service.
func NewService(repo Repository, resolver StoreResolver, registry *ProviderRegistry) (*Service, error) {
	if repo == nil {
		return nil, errors.New("payments: repository must not be nil")
	}
	if resolver == nil {
		return nil, errors.New("payments: store resolver must not be nil")
	}
	if registry == nil {
		var err error
		registry, err = NewProviderRegistry(NewCODProvider())
		if err != nil {
			return nil, err
		}
	}
	return &Service{
		repo:     repo,
		resolver: resolver,
		registry: registry,
	}, nil
}

// ListPublicPaymentMethods returns enabled safe payment methods for the verified storefront host.
func (s *Service) ListPublicPaymentMethods(ctx context.Context, host string) ([]PublicPaymentMethod, error) {
	res, err := s.resolveStore(ctx, host)
	if err != nil {
		return nil, err
	}
	return s.repo.ListPublicPaymentMethods(ctx, database.TenantContext{
		TenantID: res.TenantID,
		StoreID:  res.StoreID,
	})
}

// ListPaymentMethods returns all configured payment methods for the authorized store.
func (s *Service) ListPaymentMethods(ctx context.Context, sc middleware.StoreContext) ([]PaymentMethod, error) {
	return s.repo.ListPaymentMethods(ctx, sc)
}

// CreatePaymentMethod configures a supported payment method (such as COD) for the authorized store.
func (s *Service) CreatePaymentMethod(ctx context.Context, sc middleware.StoreContext, input CreatePaymentMethodInput) (PaymentMethod, error) {
	provider, methodType, err := normalizeProviderAndMethod(input.Provider, input.MethodType)
	if err != nil {
		return PaymentMethod{}, err
	}
	if _, err := s.registry.GetProvider(provider); err != nil {
		return PaymentMethod{}, err
	}
	name, err := normalizeDisplayName(input.DisplayName)
	if err != nil {
		return PaymentMethod{}, err
	}
	cfgJSON, _, err := NormalizeSafeMetadataJSON(input.Configuration, "configuration")
	if err != nil {
		return PaymentMethod{}, err
	}
	return s.repo.CreatePaymentMethod(ctx, sc, provider, methodType, name, input.Enabled, cfgJSON, input.SortOrder)
}

// UpdatePaymentMethod updates display name, enabled status, safe config, or sort order.
func (s *Service) UpdatePaymentMethod(ctx context.Context, sc middleware.StoreContext, methodID string, input UpdatePaymentMethodInput) (PaymentMethod, error) {
	normID, ok := stores.NormalizeUUID(methodID)
	if !ok {
		return PaymentMethod{}, fmt.Errorf("%w: valid payment method id is required", ErrInvalidInput)
	}
	if input.DisplayName == nil && input.Enabled == nil && input.Configuration == nil && input.SortOrder == nil {
		return PaymentMethod{}, fmt.Errorf("%w: at least one updatable field is required", ErrInvalidInput)
	}

	var namePtr *string
	if input.DisplayName != nil {
		n, err := normalizeDisplayName(*input.DisplayName)
		if err != nil {
			return PaymentMethod{}, err
		}
		namePtr = &n
	}
	var cfgBytes []byte
	if input.Configuration != nil {
		raw, _, err := NormalizeSafeMetadataJSON(input.Configuration, "configuration")
		if err != nil {
			return PaymentMethod{}, err
		}
		cfgBytes = raw
	}
	return s.repo.UpdatePaymentMethod(ctx, sc, normID, namePtr, input.Enabled, cfgBytes, input.SortOrder)
}

// ListPayments returns paginated store-scoped payment records.
func (s *Service) ListPayments(ctx context.Context, sc middleware.StoreContext, filter PaymentFilter) ([]Payment, PageMeta, error) {
	norm, err := normalizePaymentFilter(filter)
	if err != nil {
		return nil, PageMeta{}, err
	}
	if norm.OrderID != "" {
		oid, ok := stores.NormalizeUUID(norm.OrderID)
		if !ok {
			return nil, PageMeta{}, fmt.Errorf("%w: valid order_id is required", ErrInvalidInput)
		}
		norm.OrderID = oid
	}
	return s.repo.ListPayments(ctx, sc, norm)
}

// GetPayment returns one store payment record with its immutable payment event trail.
func (s *Service) GetPayment(ctx context.Context, sc middleware.StoreContext, paymentID string) (Payment, error) {
	normID, ok := stores.NormalizeUUID(paymentID)
	if !ok {
		return Payment{}, fmt.Errorf("%w: valid payment id is required", ErrInvalidInput)
	}
	return s.repo.GetPaymentByID(ctx, sc, normID)
}

// ConfirmCODCollection marks an uncancelled pending COD payment paid once cash is collected by authorized staff.
func (s *Service) ConfirmCODCollection(ctx context.Context, sc middleware.StoreContext, paymentID string, input ConfirmCODInput) (Payment, error) {
	normID, ok := stores.NormalizeUUID(paymentID)
	if !ok {
		return Payment{}, fmt.Errorf("%w: valid payment id is required", ErrInvalidInput)
	}
	note, err := normalizeNote(input.Note, "note", false)
	if err != nil {
		return Payment{}, err
	}
	return s.repo.ConfirmCODCollection(ctx, sc, normID, note)
}

// RefundPayment records an authorized refund (e.g. manual COD refund) when supported by the provider.
func (s *Service) RefundPayment(ctx context.Context, sc middleware.StoreContext, paymentID string, input RefundPaymentInput) (Payment, error) {
	normID, ok := stores.NormalizeUUID(paymentID)
	if !ok {
		return Payment{}, fmt.Errorf("%w: valid payment id is required", ErrInvalidInput)
	}
	amountStr, minor, err := catalog.ParseDecimalPrice(input.Amount, "amount")
	if err != nil {
		return Payment{}, err
	}
	if minor <= 0 {
		return Payment{}, fmt.Errorf("%w: refund amount must be greater than zero", ErrInvalidInput)
	}
	reason, err := normalizeNote(input.Reason, "reason", true)
	if err != nil {
		return Payment{}, err
	}

	pay, err := s.repo.GetPaymentByID(ctx, sc, normID)
	if err != nil {
		return Payment{}, err
	}
	prov, err := s.registry.GetProvider(pay.Provider)
	if err != nil {
		return Payment{}, err
	}

	return s.repo.ApplyRefund(ctx, sc, normID, prov, RefundRequest{
		Amount: amountStr,
		Reason: reason,
	}, reason)
}

// InitiateCheckoutPaymentInTx implements atomic order-checkout payment initiation inside orders.CreateOrderFromCart.
func (s *Service) InitiateCheckoutPaymentInTx(
	ctx context.Context,
	tx pgx.Tx,
	tenantID, storeID, orderID, orderNumber, methodType, amount, currency string,
	now time.Time,
) (orders.PaymentStatus, error) {
	normMethod := strings.ToLower(strings.TrimSpace(methodType))
	if !slugTokenRegex.MatchString(normMethod) {
		return "", fmt.Errorf("%w: invalid payment_method", orders.ErrInvalidInput)
	}

	pm, err := s.repo.GetEnabledPaymentMethodInTx(ctx, tx, storeID, normMethod)
	if err != nil {
		if errors.Is(err, ErrMethodUnavailable) {
			return "", fmt.Errorf("%w: payment method %q is not enabled for this store", orders.ErrConflict, normMethod)
		}
		return "", err
	}

	prov, err := s.registry.GetProvider(pm.Provider)
	if err != nil {
		return "", fmt.Errorf("%w: payment provider %q unavailable", orders.ErrConflict, pm.Provider)
	}
	if !prov.SupportsMethod(pm.MethodType) {
		return "", fmt.Errorf("%w: provider does not support %q", orders.ErrConflict, pm.MethodType)
	}

	initRes, err := prov.InitiatePayment(ctx, InitiationRequest{
		StoreID:       storeID,
		OrderID:       orderID,
		OrderNumber:   orderNumber,
		MethodType:    pm.MethodType,
		Amount:        amount,
		CurrencyCode:  currency,
		Configuration: pm.Configuration,
	})
	if err != nil {
		return "", err
	}

	metaBytes, _, err := NormalizeSafeMetadataJSON(initRes.Metadata, "metadata")
	if err != nil {
		return "", err
	}

	pmID := pm.ID
	if _, err := s.repo.CreatePaymentInTx(
		ctx, tx, tenantID, storeID, orderID, &pmID,
		initRes, amount, currency, metaBytes, now,
	); err != nil {
		return "", err
	}

	return initRes.OrderPaymentStatus, nil
}

// HandleOrderCancelledInTx cleanly cancels pending uncollected payments inside orders.CancelOrder.
func (s *Service) HandleOrderCancelledInTx(ctx context.Context, tx pgx.Tx, tenantID, storeID, orderID, userID string) error {
	return s.repo.HandleOrderCancelledInTx(ctx, tx, tenantID, storeID, orderID, userID)
}

func (s *Service) resolveStore(ctx context.Context, host string) (stores.PublicStoreResolution, error) {
	res, err := s.resolver.ResolvePublicStore(ctx, host)
	if err != nil {
		if errors.Is(err, stores.ErrInvalidInput) {
			return stores.PublicStoreResolution{}, ErrInvalidInput
		}
		if errors.Is(err, stores.ErrNotFound) {
			return stores.PublicStoreResolution{}, ErrNotFound
		}
		return stores.PublicStoreResolution{}, err
	}
	return res, nil
}
