package orders

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/cart"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/platform/cache"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
)

// ServiceConfig configures order clock and optional event publishing.
type ServiceConfig struct {
	Clock     func() time.Time
	Publisher EventPublisher
}

// Service implements order creation, inventory reservation coordination, lifecycle transitions,
// and secure guest order retrieval.
type Service struct {
	repo        Repository
	resolver    StoreResolver
	cacheHelper *cache.Helper
	now         func() time.Time
	publisher   EventPublisher
}

// SetCache configures optional post-commit invalidation for public catalog caches when stock changes.
func (s *Service) SetCache(helper *cache.Helper) {
	s.cacheHelper = helper
}

func (s *Service) invalidateCatalogCache(ctx context.Context, storeID string) {
	if s.cacheHelper != nil && s.cacheHelper.Enabled() {
		_ = s.cacheHelper.BumpVersion(ctx, "product_list", storeID, "catalog")
	}
}

// NewService constructs an orders Service.
func NewService(repo Repository, resolver StoreResolver, cfg ServiceConfig) (*Service, error) {
	if repo == nil {
		return nil, errors.New("orders: repository must not be nil")
	}
	if resolver == nil {
		return nil, errors.New("orders: store resolver must not be nil")
	}
	if cfg.Clock == nil {
		cfg.Clock = func() time.Time { return time.Now().UTC() }
	}
	if cfg.Publisher == nil {
		cfg.Publisher = NoopEventPublisher{}
	}
	return &Service{
		repo:      repo,
		resolver:  resolver,
		now:       cfg.Clock,
		publisher: cfg.Publisher,
	}, nil
}

// CreatePublicOrder converts an authenticated guest cart on the verified storefront domain
// into an immutable order with server-calculated totals and atomic inventory reservations.
func (s *Service) CreatePublicOrder(
	ctx context.Context,
	host string,
	rawCartToken *string,
	input CreatePublicOrderInput,
) (CreatePublicOrderResult, error) {
	storeRes, err := s.resolveStore(ctx, host)
	if err != nil {
		return CreatePublicOrderResult{}, err
	}

	if rawCartToken == nil || strings.TrimSpace(*rawCartToken) == "" {
		return CreatePublicOrderResult{}, ErrCartRequired
	}
	cartTokenHash, validCart := cart.HashCartToken(*rawCartToken)
	if !validCart {
		return CreatePublicOrderResult{}, ErrCartRequired
	}

	sanitized, err := validateCreateOrderInput(input)
	if err != nil {
		return CreatePublicOrderResult{}, err
	}

	idempKeyHash, err := HashIdempotencyKey(input.IdempotencyKey)
	if err != nil {
		return CreatePublicOrderResult{}, err
	}
	var idempReqHash string
	if idempKeyHash != "" {
		idempReqHash = ComputeCheckoutRequestHash(cartTokenHash, sanitized)
	}

	rawGuestToken, guestTokenHash, err := GenerateOrderAccessToken()
	if err != nil {
		return CreatePublicOrderResult{}, err
	}

	now := s.now()
	created, replayed, err := s.repo.CreateOrderFromCart(
		ctx,
		database.TenantContext{TenantID: storeRes.TenantID, StoreID: storeRes.StoreID},
		cartTokenHash,
		idempKeyHash,
		idempReqHash,
		guestTokenHash,
		sanitized,
		now,
	)
	if err != nil {
		return CreatePublicOrderResult{}, err
	}

	res := CreatePublicOrderResult{
		Order:               toPublicOrder(created),
		IdempotencyReplayed: replayed,
	}
	if !replayed {
		res.GuestAccessToken = rawGuestToken
		s.invalidateCatalogCache(ctx, created.StoreID)
		s.publisher.PublishOrderCreated(ctx, created.ID, created.StoreID, created.OrderNumber)
	}
	return res, nil
}

// GetPublicOrder authenticates a guest order lookup using both exact order_number and unguessable access token.
func (s *Service) GetPublicOrder(ctx context.Context, host, rawOrderNumber, rawAccessToken string) (PublicOrder, error) {
	storeRes, err := s.resolveStore(ctx, host)
	if err != nil {
		return PublicOrder{}, err
	}

	orderNumber, err := NormalizeOrderNumber(rawOrderNumber)
	if err != nil {
		return PublicOrder{}, ErrNotFound
	}
	tokenHash, valid := HashOrderAccessToken(rawAccessToken)
	if !valid {
		return PublicOrder{}, ErrNotFound
	}

	ord, err := s.repo.GetPublicOrderByNumberAndToken(
		ctx,
		database.TenantContext{TenantID: storeRes.TenantID, StoreID: storeRes.StoreID},
		orderNumber,
		tokenHash,
	)
	if err != nil {
		return PublicOrder{}, err
	}
	return toPublicOrder(ord), nil
}

// GetPublicOrderStatus returns customer-facing order status and timeline for an authenticated guest lookup.
func (s *Service) GetPublicOrderStatus(ctx context.Context, host, rawOrderNumber, rawAccessToken string) (PublicOrderStatusView, error) {
	pub, err := s.GetPublicOrder(ctx, host, rawOrderNumber, rawAccessToken)
	if err != nil {
		return PublicOrderStatusView{}, err
	}
	return PublicOrderStatusView{
		OrderNumber:       pub.OrderNumber,
		OrderStatus:       pub.OrderStatus,
		PaymentStatus:     pub.PaymentStatus,
		FulfillmentStatus: pub.FulfillmentStatus,
		RefundRequired:    pub.RefundRequired,
		TrackingNumber:    pub.TrackingNumber,
		ShippingCarrier:   pub.ShippingCarrier,
		Timeline:          pub.Timeline,
		UpdatedAt:         pub.UpdatedAt,
	}, nil
}

// ListOrders returns paginated orders belonging to the authorized store.
func (s *Service) ListOrders(ctx context.Context, sc middleware.StoreContext, filter OrderFilter) ([]Order, PageMeta, error) {
	norm, err := normalizeOrderFilter(filter)
	if err != nil {
		return nil, PageMeta{}, err
	}
	return s.repo.ListOrders(ctx, sc, norm)
}

// GetOrder returns full details of an order belonging to the authorized store.
func (s *Service) GetOrder(ctx context.Context, sc middleware.StoreContext, orderID string) (Order, error) {
	normID, ok := stores.NormalizeUUID(orderID)
	if !ok {
		return Order{}, fmt.Errorf("%w: valid order id is required", ErrInvalidInput)
	}
	return s.repo.GetOrderByID(ctx, sc, normID)
}

// ListOrderHistory returns chronological status transitions for orderID.
func (s *Service) ListOrderHistory(ctx context.Context, sc middleware.StoreContext, orderID string) ([]OrderStatusEvent, error) {
	normID, ok := stores.NormalizeUUID(orderID)
	if !ok {
		return nil, fmt.Errorf("%w: valid order id is required", ErrInvalidInput)
	}
	return s.repo.ListOrderHistory(ctx, sc, normID)
}

// UpdateOrderStatus validates operational status and fulfillment changes and applies them atomically.
func (s *Service) UpdateOrderStatus(ctx context.Context, sc middleware.StoreContext, orderID string, input UpdateOrderStatusInput) (Order, error) {
	normID, ok := stores.NormalizeUUID(orderID)
	if !ok {
		return Order{}, fmt.Errorf("%w: valid order id is required", ErrInvalidInput)
	}

	if input.OrderStatus == nil && input.FulfillmentStatus == nil &&
		input.TrackingNumber == nil && !input.ClearTracking &&
		input.ShippingCarrier == nil && !input.ClearCarrier &&
		input.FulfillmentNote == nil {
		return Order{}, fmt.Errorf("%w: at least one status or fulfillment field is required", ErrInvalidInput)
	}

	var nextOrd *OrderStatus
	if input.OrderStatus != nil {
		st, err := NormalizeOrderStatus(*input.OrderStatus)
		if err != nil {
			return Order{}, err
		}
		if st == OrderStatusCancelled {
			return Order{}, fmt.Errorf("%w: use POST /orders/:id/cancel to cancel an order", ErrInvalidInput)
		}
		nextOrd = &st
	}

	var nextFul *FulfillmentStatus
	if input.FulfillmentStatus != nil {
		fst, err := NormalizeFulfillmentStatus(*input.FulfillmentStatus)
		if err != nil {
			return Order{}, err
		}
		nextFul = &fst
	}

	tracking, err := normalizeOptionalPointer(input.TrackingNumber, "tracking_number", maxTrackingLength)
	if err != nil {
		return Order{}, err
	}
	carrier, err := normalizeOptionalPointer(input.ShippingCarrier, "shipping_carrier", maxCarrierLength)
	if err != nil {
		return Order{}, err
	}
	var notePtr *string
	if input.FulfillmentNote != nil {
		n, err := normalizeOptionalText(*input.FulfillmentNote, "fulfillment_note", maxNoteLength)
		if err != nil {
			return Order{}, err
		}
		notePtr = &n
	}
	reason, err := normalizeOptionalText(input.Reason, "reason", maxReasonLength)
	if err != nil {
		return Order{}, err
	}

	updated, prevStatus, err := s.repo.UpdateOrderStatus(
		ctx, sc, normID, nextOrd, nextFul,
		tracking, input.ClearTracking, carrier, input.ClearCarrier, notePtr, reason,
	)
	if err != nil {
		return Order{}, err
	}
	if updated.OrderStatus != prevStatus {
		s.publisher.PublishOrderStatusChanged(ctx, updated.ID, updated.StoreID, updated.OrderNumber, prevStatus, updated.OrderStatus)
	}
	return updated, nil
}

// CancelOrder cancels an eligible order and releases its reserved inventory exactly once.
func (s *Service) CancelOrder(ctx context.Context, sc middleware.StoreContext, orderID string, input CancelOrderInput) (Order, error) {
	normID, ok := stores.NormalizeUUID(orderID)
	if !ok {
		return Order{}, fmt.Errorf("%w: valid order id is required", ErrInvalidInput)
	}
	reason, err := normalizeOptionalText(input.Reason, "reason", maxReasonLength)
	if err != nil {
		return Order{}, err
	}

	cancelled, _, err := s.repo.CancelOrder(ctx, sc, normID, reason)
	if err != nil {
		return Order{}, err
	}
	s.invalidateCatalogCache(ctx, cancelled.StoreID)
	s.publisher.PublishOrderCancelled(ctx, cancelled.ID, cancelled.StoreID, cancelled.OrderNumber, cancelled.RefundRequired)
	return cancelled, nil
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

func toPublicOrder(o Order) PublicOrder {
	timeline := make([]PublicStatusEvent, 0, len(o.History))
	for _, ev := range o.History {
		timeline = append(timeline, PublicStatusEvent{
			EventType:         ev.EventType,
			OrderStatus:       ev.NewOrderStatus,
			FulfillmentStatus: ev.NewFulfillmentStatus,
			Reason:            ev.Reason,
			CreatedAt:         ev.CreatedAt,
		})
	}
	items := o.Items
	if items == nil {
		items = []OrderItem{}
	}
	addrs := o.Addresses
	if addrs == nil {
		addrs = []OrderAddress{}
	}
	return PublicOrder{
		StoreID:            o.StoreID,
		OrderNumber:        o.OrderNumber,
		CustomerName:       o.CustomerName,
		CurrencyCode:       o.CurrencyCode,
		Subtotal:           o.Subtotal,
		DiscountTotal:      o.DiscountTotal,
		TaxTotal:           o.TaxTotal,
		ShippingTotal:      o.ShippingTotal,
		GrandTotal:         o.GrandTotal,
		TaxInclusive:       o.TaxInclusive,
		ShippingMethodID:   o.ShippingMethodID,
		ShippingMethodName: o.ShippingMethodName,
		AppliedDiscounts:   o.AppliedDiscounts,
		AppliedTaxes:       o.AppliedTaxes,
		OrderStatus:        o.OrderStatus,
		PaymentStatus:      o.PaymentStatus,
		FulfillmentStatus:  o.FulfillmentStatus,
		RefundRequired:     o.RefundRequired,
		CustomerNote:       o.CustomerNote,
		TrackingNumber:     o.TrackingNumber,
		ShippingCarrier:    o.ShippingCarrier,
		Items:              items,
		Addresses:          addrs,
		Timeline:           timeline,
		CreatedAt:          o.CreatedAt,
		UpdatedAt:          o.UpdatedAt,
	}
}
