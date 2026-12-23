package cart

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/modules/pricing"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
)

const defaultCartTTL = 168 * time.Hour

// ServiceConfig configures cart expiration, token rotation, and clock injection.
type ServiceConfig struct {
	CartTTL          time.Duration
	CleanupRetention time.Duration
	TokenRotateAfter time.Duration
	Clock            func() time.Time
}

// Service implements domain-scoped guest cart business rules, pricing calculation, and cleanup.
type Service struct {
	repo             Repository
	resolver         StoreResolver
	cartTTL          time.Duration
	cleanupRetention time.Duration
	tokenRotateAfter time.Duration
	now              func() time.Time
}

// NewService constructs a cart Service with safe defaults.
func NewService(repo Repository, resolver StoreResolver, cfg ServiceConfig) (*Service, error) {
	if repo == nil {
		return nil, errors.New("cart: repository must not be nil")
	}
	if resolver == nil {
		return nil, errors.New("cart: store resolver must not be nil")
	}
	if cfg.CartTTL <= 0 {
		cfg.CartTTL = defaultCartTTL
	}
	if cfg.TokenRotateAfter <= 0 {
		cfg.TokenRotateAfter = cfg.CartTTL / 2
	}
	if cfg.Clock == nil {
		cfg.Clock = func() time.Time { return time.Now().UTC() }
	}
	return &Service{
		repo:             repo,
		resolver:         resolver,
		cartTTL:          cfg.CartTTL,
		cleanupRetention: cfg.CleanupRetention,
		tokenRotateAfter: cfg.TokenRotateAfter,
		now:              cfg.Clock,
	}, nil
}

// GetCart retrieves an active guest cart for the verified storefront host or creates a new cart
// when no cookie token was presented.
func (s *Service) GetCart(ctx context.Context, host string, rawToken *string) (MutationResult, error) {
	storeRes, err := s.resolveStore(ctx, host)
	if err != nil {
		return MutationResult{}, err
	}
	tc := storeTenantContext(storeRes)
	now := s.now()
	expiresAt := now.Add(s.cartTTL)

	if rawToken == nil || strings.TrimSpace(*rawToken) == "" {
		raw, hash, err := GenerateCartToken()
		if err != nil {
			return MutationResult{}, err
		}
		rec, err := s.repo.CreateCart(ctx, tc, storeRes.CurrencyCode, hash, now, expiresAt)
		if err != nil {
			return MutationResult{}, err
		}
		cartView, err := BuildCartResponse(rec, nil)
		if err != nil {
			return MutationResult{}, err
		}
		return MutationResult{
			Cart:     cartView,
			RawToken: raw,
			SetToken: true,
		}, nil
	}

	tokenHash, ok := HashCartToken(*rawToken)
	if !ok {
		return MutationResult{ClearToken: true}, ErrCartTokenInvalid
	}

	rec, lines, err := s.repo.GetCart(ctx, tc, tokenHash, now, nil, nil)
	if err != nil {
		return MutationResult{ClearToken: errors.Is(err, ErrCartTokenInvalid) || errors.Is(err, ErrCartExpired)}, err
	}

	if s.tokenRotateAfter > 0 && !now.Before(rec.UpdatedAt.Add(s.tokenRotateAfter)) {
		newRaw, newHash, err := GenerateCartToken()
		if err != nil {
			return MutationResult{}, err
		}
		rotatedRec, rotatedLines, rotErr := s.repo.GetCart(ctx, tc, tokenHash, now, &newHash, &expiresAt)
		if rotErr != nil {
			return MutationResult{ClearToken: errors.Is(rotErr, ErrCartTokenInvalid) || errors.Is(rotErr, ErrCartExpired)}, rotErr
		}
		cartView, err := BuildCartResponse(rotatedRec, rotatedLines)
		if err != nil {
			return MutationResult{}, err
		}
		return MutationResult{
			Cart:     cartView,
			RawToken: newRaw,
			SetToken: true,
		}, nil
	}

	cartView, err := BuildCartResponse(rec, lines)
	if err != nil {
		return MutationResult{}, err
	}
	return MutationResult{Cart: cartView}, nil
}

// AddItem validates product/variant/quantity input, auto-creates a cart when needed,
// enforces stock availability without reserving stock, and returns the recalculated cart.
func (s *Service) AddItem(ctx context.Context, host string, rawToken *string, input AddItemInput) (MutationResult, error) {
	storeRes, err := s.resolveStore(ctx, host)
	if err != nil {
		return MutationResult{}, err
	}

	productID, ok := stores.NormalizeUUID(input.ProductID)
	if !ok {
		return MutationResult{}, fmt.Errorf("%w: valid product_id is required", ErrInvalidInput)
	}

	var variantID *string
	if input.VariantID != nil && strings.TrimSpace(*input.VariantID) != "" {
		vid, ok := stores.NormalizeUUID(*input.VariantID)
		if !ok {
			return MutationResult{}, fmt.Errorf("%w: valid variant_id is required", ErrInvalidInput)
		}
		variantID = &vid
	}

	qty, err := NormalizeQuantity(input.Quantity)
	if err != nil {
		return MutationResult{}, err
	}

	var existingHash *string
	var newRawToken, newTokenHash string
	if rawToken != nil && strings.TrimSpace(*rawToken) != "" {
		h, valid := HashCartToken(*rawToken)
		if !valid {
			return MutationResult{ClearToken: true}, ErrCartTokenInvalid
		}
		existingHash = &h
	} else {
		newRawToken, newTokenHash, err = GenerateCartToken()
		if err != nil {
			return MutationResult{}, err
		}
	}

	now := s.now()
	expiresAt := now.Add(s.cartTTL)
	rec, lines, issued, err := s.repo.AddOrIncrementItem(
		ctx,
		storeTenantContext(storeRes),
		storeRes.CurrencyCode,
		existingHash,
		newTokenHash,
		productID,
		variantID,
		qty,
		now,
		expiresAt,
	)
	if err != nil {
		return MutationResult{ClearToken: errors.Is(err, ErrCartTokenInvalid) || errors.Is(err, ErrCartExpired)}, err
	}

	cartView, err := BuildCartResponse(rec, lines)
	if err != nil {
		return MutationResult{}, err
	}
	res := MutationResult{Cart: cartView}
	if issued {
		res.RawToken = newRawToken
		res.SetToken = true
	}
	return res, nil
}

// UpdateItemQuantity sets an item's quantity in the guest's active cart after stock validation.
func (s *Service) UpdateItemQuantity(ctx context.Context, host string, rawToken *string, itemID string, input UpdateItemInput) (MutationResult, error) {
	storeRes, err := s.resolveStore(ctx, host)
	if err != nil {
		return MutationResult{}, err
	}

	if rawToken == nil || strings.TrimSpace(*rawToken) == "" {
		return MutationResult{}, ErrCartTokenInvalid
	}
	tokenHash, valid := HashCartToken(*rawToken)
	if !valid {
		return MutationResult{ClearToken: true}, ErrCartTokenInvalid
	}

	normItemID, ok := stores.NormalizeUUID(itemID)
	if !ok {
		return MutationResult{}, fmt.Errorf("%w: valid cart item id is required", ErrInvalidInput)
	}
	qty, err := NormalizeQuantity(input.Quantity)
	if err != nil {
		return MutationResult{}, err
	}

	now := s.now()
	expiresAt := now.Add(s.cartTTL)
	rec, lines, err := s.repo.UpdateItemQuantity(ctx, storeTenantContext(storeRes), tokenHash, normItemID, qty, now, expiresAt)
	if err != nil {
		return MutationResult{ClearToken: errors.Is(err, ErrCartTokenInvalid) || errors.Is(err, ErrCartExpired)}, err
	}

	cartView, err := BuildCartResponse(rec, lines)
	if err != nil {
		return MutationResult{}, err
	}
	return MutationResult{Cart: cartView}, nil
}

// RemoveItem removes one line item from the guest's active cart.
func (s *Service) RemoveItem(ctx context.Context, host string, rawToken *string, itemID string) (MutationResult, error) {
	storeRes, err := s.resolveStore(ctx, host)
	if err != nil {
		return MutationResult{}, err
	}

	if rawToken == nil || strings.TrimSpace(*rawToken) == "" {
		return MutationResult{}, ErrCartTokenInvalid
	}
	tokenHash, valid := HashCartToken(*rawToken)
	if !valid {
		return MutationResult{ClearToken: true}, ErrCartTokenInvalid
	}

	normItemID, ok := stores.NormalizeUUID(itemID)
	if !ok {
		return MutationResult{}, fmt.Errorf("%w: valid cart item id is required", ErrInvalidInput)
	}

	now := s.now()
	expiresAt := now.Add(s.cartTTL)
	rec, lines, err := s.repo.RemoveItem(ctx, storeTenantContext(storeRes), tokenHash, normItemID, now, expiresAt)
	if err != nil {
		return MutationResult{ClearToken: errors.Is(err, ErrCartTokenInvalid) || errors.Is(err, ErrCartExpired)}, err
	}

	cartView, err := BuildCartResponse(rec, lines)
	if err != nil {
		return MutationResult{}, err
	}
	return MutationResult{Cart: cartView}, nil
}

// ClearCart empties all items from the guest's cart and rotates the guest cart token.
func (s *Service) ClearCart(ctx context.Context, host string, rawToken *string) (MutationResult, error) {
	storeRes, err := s.resolveStore(ctx, host)
	if err != nil {
		return MutationResult{}, err
	}

	if rawToken == nil || strings.TrimSpace(*rawToken) == "" {
		now := s.now()
		return MutationResult{
			Cart: Cart{
				StoreID:      storeRes.StoreID,
				Status:       CartStatusActive,
				CurrencyCode: storeRes.CurrencyCode,
				ItemCount:    0,
				Subtotal:     "0.00",
				Items:        []CartItem{},
				ExpiresAt:    now.Add(s.cartTTL),
				CreatedAt:    now,
				UpdatedAt:    now,
			},
		}, nil
	}

	tokenHash, valid := HashCartToken(*rawToken)
	if !valid {
		return MutationResult{ClearToken: true}, ErrCartTokenInvalid
	}

	newRaw, newHash, err := GenerateCartToken()
	if err != nil {
		return MutationResult{}, err
	}

	now := s.now()
	expiresAt := now.Add(s.cartTTL)
	rec, err := s.repo.ClearCart(ctx, storeTenantContext(storeRes), tokenHash, newHash, now, expiresAt)
	if err != nil {
		return MutationResult{ClearToken: errors.Is(err, ErrCartTokenInvalid) || errors.Is(err, ErrCartExpired)}, err
	}

	cartView, err := BuildCartResponse(rec, nil)
	if err != nil {
		return MutationResult{}, err
	}
	return MutationResult{
		Cart:     cartView,
		RawToken: newRaw,
		SetToken: true,
	}, nil
}

// ApplyDiscount validates and applies a discount code to the guest's cart without consuming usage.
func (s *Service) ApplyDiscount(ctx context.Context, host string, rawToken *string, input ApplyDiscountInput) (MutationResult, error) {
	storeRes, err := s.resolveStore(ctx, host)
	if err != nil {
		return MutationResult{}, err
	}
	if rawToken == nil || strings.TrimSpace(*rawToken) == "" {
		return MutationResult{}, ErrCartTokenInvalid
	}
	tokenHash, valid := HashCartToken(*rawToken)
	if !valid {
		return MutationResult{ClearToken: true}, ErrCartTokenInvalid
	}

	code, err := pricing.NormalizeDiscountCode(input.Code)
	if err != nil {
		return MutationResult{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}

	now := s.now()
	expiresAt := now.Add(s.cartTTL)
	rec, lines, err := s.repo.ApplyDiscountCode(ctx, storeTenantContext(storeRes), tokenHash, code, now, expiresAt)
	if err != nil {
		return MutationResult{ClearToken: errors.Is(err, ErrCartTokenInvalid) || errors.Is(err, ErrCartExpired)}, err
	}

	cartView, err := BuildCartResponse(rec, lines)
	if err != nil {
		return MutationResult{}, err
	}
	return MutationResult{Cart: cartView}, nil
}

// RemoveDiscount clears any coupon code applied to the guest's cart and recalculates totals.
func (s *Service) RemoveDiscount(ctx context.Context, host string, rawToken *string) (MutationResult, error) {
	storeRes, err := s.resolveStore(ctx, host)
	if err != nil {
		return MutationResult{}, err
	}
	if rawToken == nil || strings.TrimSpace(*rawToken) == "" {
		return MutationResult{}, ErrCartTokenInvalid
	}
	tokenHash, valid := HashCartToken(*rawToken)
	if !valid {
		return MutationResult{ClearToken: true}, ErrCartTokenInvalid
	}

	now := s.now()
	expiresAt := now.Add(s.cartTTL)
	rec, lines, err := s.repo.RemoveDiscountCode(ctx, storeTenantContext(storeRes), tokenHash, now, expiresAt)
	if err != nil {
		return MutationResult{ClearToken: errors.Is(err, ErrCartTokenInvalid) || errors.Is(err, ErrCartExpired)}, err
	}

	cartView, err := BuildCartResponse(rec, lines)
	if err != nil {
		return MutationResult{}, err
	}
	return MutationResult{Cart: cartView}, nil
}

// EstimateShipping resolves shipping rates for the destination, validates method selection,
// updates cart shipping estimates, and returns recalculated tax & totals.
func (s *Service) EstimateShipping(ctx context.Context, host string, rawToken *string, input EstimateShippingInput) (EstimateShippingResult, error) {
	storeRes, err := s.resolveStore(ctx, host)
	if err != nil {
		return EstimateShippingResult{}, err
	}
	if rawToken == nil || strings.TrimSpace(*rawToken) == "" {
		return EstimateShippingResult{}, ErrCartTokenInvalid
	}
	tokenHash, valid := HashCartToken(*rawToken)
	if !valid {
		return EstimateShippingResult{ClearToken: true}, ErrCartTokenInvalid
	}

	dest, err := pricing.NormalizeDestination(pricing.Destination{
		CountryCode: input.CountryCode,
		RegionCode:  input.RegionCode,
		PostalCode:  input.PostalCode,
	})
	if err != nil {
		return EstimateShippingResult{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}

	var methodIDPtr *string
	if input.ShippingMethodID != nil && strings.TrimSpace(*input.ShippingMethodID) != "" {
		mid, ok := stores.NormalizeUUID(*input.ShippingMethodID)
		if !ok {
			return EstimateShippingResult{}, fmt.Errorf("%w: valid shipping_method_id is required", ErrInvalidInput)
		}
		methodIDPtr = &mid
	}

	now := s.now()
	expiresAt := now.Add(s.cartTTL)
	rec, lines, zone, methods, err := s.repo.EstimateShipping(ctx, storeTenantContext(storeRes), tokenHash, dest, methodIDPtr, now, expiresAt)
	if err != nil {
		return EstimateShippingResult{ClearToken: errors.Is(err, ErrCartTokenInvalid) || errors.Is(err, ErrCartExpired)}, err
	}

	cartView, err := BuildCartResponse(rec, lines)
	if err != nil {
		return EstimateShippingResult{}, err
	}
	return EstimateShippingResult{
		Cart:            cartView,
		Zone:            zone,
		ShippingMethods: methods,
	}, nil
}

// ListCartAwareShippingMethods implements pricing.CartShippingMethodLookup so GET /public/shipping-methods
// reflects live cart subtotal and weights when a valid guest cart cookie is provided.
func (s *Service) ListCartAwareShippingMethods(
	ctx context.Context,
	host, rawCartToken string,
	dest pricing.Destination,
) (*pricing.ShippingZone, []pricing.PublicShippingMethod, error) {
	storeRes, err := s.resolveStore(ctx, host)
	if err != nil {
		return nil, nil, err
	}
	normDest, err := pricing.NormalizeDestination(dest)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	var tokenHashPtr *string
	if h, ok := HashCartToken(rawCartToken); ok {
		tokenHashPtr = &h
	}
	return s.repo.GetShippingMethodsForCart(ctx, storeTenantContext(storeRes), tokenHashPtr, normDest, s.now())
}

// CleanupExpiredCarts deletes batches of expired carts safely without touching active carts.
func (s *Service) CleanupExpiredCarts(ctx context.Context, batchLimit int) (int64, error) {
	return s.repo.CleanupExpiredCartsGlobal(ctx, s.cleanupRetention, batchLimit)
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

func storeTenantContext(res stores.PublicStoreResolution) database.TenantContext {
	return database.TenantContext{
		TenantID: res.TenantID,
		StoreID:  res.StoreID,
	}
}
