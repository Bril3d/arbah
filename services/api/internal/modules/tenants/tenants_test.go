package tenants

import (
	"context"
	"errors"
	"testing"
)

type stubRepo struct {
	called   bool
	userID   string
	tenantID string
	storeID  string
	input    OnboardInput
	result   OnboardResult
	err      error
}

func (r *stubRepo) OnboardTenant(_ context.Context, userID, tenantID, storeID string, input OnboardInput) (OnboardResult, error) {
	r.called = true
	r.userID = userID
	r.tenantID = tenantID
	r.storeID = storeID
	r.input = input
	return r.result, r.err
}

func TestServiceOnboardValidationAndNormalization(t *testing.T) {
	repo := &stubRepo{}
	svc, err := NewService(repo)
	if err != nil {
		t.Fatalf("NewService() error: %v", err)
	}

	userID := "11111111-1111-4111-8111-111111111111"

	t.Run("normalizes inputs and generates distinct UUIDs", func(t *testing.T) {
		res, err := svc.Onboard(context.Background(), userID, OnboardInput{
			TenantName:   "  Acme Corp ",
			TenantSlug:   " ACME-CORP ",
			StoreName:    " Flagship ",
			StoreSlug:    " flagship ",
			CurrencyCode: " usd ",
			TimeZone:     " UTC ",
		})
		if err != nil {
			t.Fatalf("Onboard() error: %v", err)
		}
		_ = res
		if !repo.called {
			t.Fatal("expected repository OnboardTenant to be called")
		}
		if repo.tenantID == "" || repo.storeID == "" || repo.tenantID == repo.storeID {
			t.Fatalf("expected distinct generated UUIDs, got tenant=%q store=%q", repo.tenantID, repo.storeID)
		}
		if repo.input.TenantSlug != "acme-corp" || repo.input.CurrencyCode != "USD" || repo.input.TimeZone != "UTC" {
			t.Fatalf("unexpected normalized input: %+v", repo.input)
		}
	})

	t.Run("rejects invalid slug without calling repository", func(t *testing.T) {
		repo.called = false
		_, err := svc.Onboard(context.Background(), userID, OnboardInput{
			TenantName:   "Acme",
			TenantSlug:   "BAD SLUG!",
			StoreName:    "Flagship",
			StoreSlug:    "flagship",
			CurrencyCode: "USD",
			TimeZone:     "UTC",
		})
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err = %v, want ErrInvalidInput", err)
		}
		if repo.called {
			t.Fatal("repository should not be called on invalid input")
		}
	})
}
