package inventory

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/platform/cache"
)

const (
	maxReasonLength  = 200
	defaultPage      = 1
	defaultPageLimit = 20
	maxPageLimit     = 100
)

// Service validates inventory operations and enforces domain invariants.
type Service struct {
	repo        Repository
	cacheHelper *cache.Helper
}

// NewService constructs an inventory Service.
func NewService(repo Repository) (*Service, error) {
	if repo == nil {
		return nil, errors.New("inventory: repository must not be nil")
	}
	return &Service{repo: repo}, nil
}

// SetCache configures optional post-commit invalidation for public catalog caches.
func (s *Service) SetCache(helper *cache.Helper) {
	s.cacheHelper = helper
}

func (s *Service) invalidateCatalogCache(ctx context.Context, storeID string) {
	if s.cacheHelper != nil && s.cacheHelper.Enabled() {
		_ = s.cacheHelper.BumpVersion(ctx, "product_list", storeID, "catalog")
	}
}

// GetProductInventory fetches inventory items for productID.
func (s *Service) GetProductInventory(ctx context.Context, sc middleware.StoreContext, productID string) ([]InventoryItem, error) {
	normProdID, ok := stores.NormalizeUUID(productID)
	if !ok {
		return nil, fmt.Errorf("%w: valid product id is required", ErrInvalidInput)
	}
	return s.repo.GetProductInventory(ctx, sc, normProdID)
}

// AdjustInventory validates delta, reason, and optional variantID, then updates inventory atomically.
func (s *Service) AdjustInventory(ctx context.Context, sc middleware.StoreContext, productID string, input AdjustInventoryInput) (AdjustmentResult, error) {
	normProdID, ok := stores.NormalizeUUID(productID)
	if !ok {
		return AdjustmentResult{}, fmt.Errorf("%w: valid product id is required", ErrInvalidInput)
	}
	if input.Delta == 0 {
		return AdjustmentResult{}, fmt.Errorf("%w: delta must be non-zero", ErrInvalidInput)
	}
	reason := strings.TrimSpace(input.Reason)
	if reason == "" || len([]rune(reason)) > maxReasonLength {
		return AdjustmentResult{}, fmt.Errorf("%w: reason must be between 1 and %d characters", ErrInvalidInput, maxReasonLength)
	}

	var variantID *string
	if input.VariantID != nil && strings.TrimSpace(*input.VariantID) != "" {
		vid, ok := stores.NormalizeUUID(*input.VariantID)
		if !ok {
			return AdjustmentResult{}, fmt.Errorf("%w: valid variant_id is required", ErrInvalidInput)
		}
		variantID = &vid
	}

	res, err := s.repo.AdjustInventory(ctx, sc, normProdID, AdjustInventoryInput{
		VariantID: variantID,
		Delta:     input.Delta,
		Reason:    reason,
	})
	if err != nil {
		return AdjustmentResult{}, err
	}
	s.invalidateCatalogCache(ctx, sc.StoreID)
	return res, nil
}

// UpdateConfig validates and updates tracking / negative-stock policy on an inventory item.
func (s *Service) UpdateConfig(ctx context.Context, sc middleware.StoreContext, productID string, input UpdateConfigInput) (InventoryItem, error) {
	normProdID, ok := stores.NormalizeUUID(productID)
	if !ok {
		return InventoryItem{}, fmt.Errorf("%w: valid product id is required", ErrInvalidInput)
	}
	if input.TrackInventory == nil && input.AllowNegative == nil {
		return InventoryItem{}, fmt.Errorf("%w: track_inventory or allow_negative is required", ErrInvalidInput)
	}

	var variantID *string
	if input.VariantID != nil && strings.TrimSpace(*input.VariantID) != "" {
		vid, ok := stores.NormalizeUUID(*input.VariantID)
		if !ok {
			return InventoryItem{}, fmt.Errorf("%w: valid variant_id is required", ErrInvalidInput)
		}
		variantID = &vid
	}

	item, err := s.repo.UpdateConfig(ctx, sc, normProdID, UpdateConfigInput{
		VariantID:      variantID,
		TrackInventory: input.TrackInventory,
		AllowNegative:  input.AllowNegative,
	})
	if err != nil {
		return InventoryItem{}, err
	}
	s.invalidateCatalogCache(ctx, sc.StoreID)
	return item, nil
}

// ListMovements returns paginated immutable inventory movement history for productID.
func (s *Service) ListMovements(ctx context.Context, sc middleware.StoreContext, productID string, rawVariantID string, page, limit int) ([]InventoryMovement, PageMeta, error) {
	normProdID, ok := stores.NormalizeUUID(productID)
	if !ok {
		return nil, PageMeta{}, fmt.Errorf("%w: valid product id is required", ErrInvalidInput)
	}

	var variantID *string
	if strings.TrimSpace(rawVariantID) != "" {
		vid, ok := stores.NormalizeUUID(rawVariantID)
		if !ok {
			return nil, PageMeta{}, fmt.Errorf("%w: valid variant_id filter is required", ErrInvalidInput)
		}
		variantID = &vid
	}

	if page <= 0 {
		page = defaultPage
	}
	if limit <= 0 {
		limit = defaultPageLimit
	}
	if limit > maxPageLimit {
		return nil, PageMeta{}, fmt.Errorf("%w: limit must not exceed %d", ErrInvalidInput, maxPageLimit)
	}

	return s.repo.ListMovements(ctx, sc, normProdID, variantID, page, limit)
}
