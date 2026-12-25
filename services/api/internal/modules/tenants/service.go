package tenants

import (
	"context"
	"errors"
	"fmt"

	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
)

// Service coordinates validated merchant tenant onboarding.
type Service struct {
	repo Repository
}

// NewService constructs a tenants Service.
func NewService(repo Repository) (*Service, error) {
	if repo == nil {
		return nil, errors.New("tenants: repository must not be nil")
	}
	return &Service{repo: repo}, nil
}

// Onboard validates onboarding inputs, generates server-side tenant and store UUIDs,
// and creates the tenant, initial store, and owner membership for the authenticated userID.
func (s *Service) Onboard(ctx context.Context, userID string, input OnboardInput) (OnboardResult, error) {
	normUserID, ok := stores.NormalizeUUID(userID)
	if !ok {
		return OnboardResult{}, fmt.Errorf("%w: valid authenticated user is required", ErrInvalidInput)
	}

	tenantName, err := stores.NormalizeName(input.TenantName, "tenant_name")
	if err != nil {
		return OnboardResult{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	tenantSlug, err := stores.NormalizeSlug(input.TenantSlug, "tenant_slug")
	if err != nil {
		return OnboardResult{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	storeName, err := stores.NormalizeName(input.StoreName, "store_name")
	if err != nil {
		return OnboardResult{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	storeSlug, err := stores.NormalizeSlug(input.StoreSlug, "store_slug")
	if err != nil {
		return OnboardResult{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	currency, err := stores.NormalizeCurrencyCode(input.CurrencyCode)
	if err != nil {
		return OnboardResult{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	tz, err := stores.ValidateTimeZone(input.TimeZone)
	if err != nil {
		return OnboardResult{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}

	tenantID, err := stores.NewUUIDv4()
	if err != nil {
		return OnboardResult{}, err
	}
	storeID, err := stores.NewUUIDv4()
	if err != nil {
		return OnboardResult{}, err
	}

	return s.repo.OnboardTenant(ctx, normUserID, tenantID, storeID, OnboardInput{
		TenantName:   tenantName,
		TenantSlug:   tenantSlug,
		StoreName:    storeName,
		StoreSlug:    storeSlug,
		CurrencyCode: currency,
		TimeZone:     tz,
	})
}
