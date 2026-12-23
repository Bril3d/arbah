package inventory

import (
	"context"
	"errors"
	"testing"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
)

type stubRepo struct{}

func (s *stubRepo) GetProductInventory(context.Context, middleware.StoreContext, string) ([]InventoryItem, error) {
	return nil, nil
}
func (s *stubRepo) AdjustInventory(context.Context, middleware.StoreContext, string, AdjustInventoryInput) (AdjustmentResult, error) {
	return AdjustmentResult{}, nil
}
func (s *stubRepo) UpdateConfig(context.Context, middleware.StoreContext, string, UpdateConfigInput) (InventoryItem, error) {
	return InventoryItem{}, nil
}
func (s *stubRepo) ListMovements(context.Context, middleware.StoreContext, string, *string, int, int) ([]InventoryMovement, PageMeta, error) {
	return nil, PageMeta{}, nil
}

func TestServiceInputValidation(t *testing.T) {
	svc, err := NewService(&stubRepo{})
	if err != nil {
		t.Fatalf("NewService() error: %v", err)
	}
	sc := middleware.StoreContext{
		TenantID: "11111111-1111-4111-8111-111111111111",
		StoreID:  "22222222-2222-4222-8222-222222222222",
		UserID:   "33333333-3333-4333-8333-333333333333",
		Role:     "owner",
	}
	prodID := "44444444-4444-4444-8444-444444444444"

	if _, err := svc.AdjustInventory(context.Background(), sc, prodID, AdjustInventoryInput{Delta: 0, Reason: "restock"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for zero delta, got %v", err)
	}
	if _, err := svc.AdjustInventory(context.Background(), sc, prodID, AdjustInventoryInput{Delta: 5, Reason: "  "}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for blank reason, got %v", err)
	}
	badVar := "not-a-uuid"
	if _, err := svc.AdjustInventory(context.Background(), sc, prodID, AdjustInventoryInput{VariantID: &badVar, Delta: 5, Reason: "restock"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for invalid variant_id, got %v", err)
	}
}
