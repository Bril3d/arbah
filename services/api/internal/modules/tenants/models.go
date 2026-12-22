// Package tenants implements secure multi-tenant merchant onboarding.
package tenants

import (
	"errors"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
)

var (
	// ErrInvalidInput indicates invalid tenant or initial store onboarding input.
	ErrInvalidInput = errors.New("invalid input")
	// ErrConflict indicates a unique constraint conflict such as a duplicate tenant slug.
	ErrConflict = errors.New("conflict")
)

// Tenant represents a merchant business account.
type Tenant struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// MembershipSummary represents the initial store owner membership created during onboarding.
type MembershipSummary struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"tenant_id"`
	StoreID   string    `json:"store_id"`
	UserID    string    `json:"user_id"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

// OnboardInput holds validated inputs to atomically create a tenant, initial store, and owner membership.
type OnboardInput struct {
	TenantName   string
	TenantSlug   string
	StoreName    string
	StoreSlug    string
	CurrencyCode string
	TimeZone     string
}

// OnboardResult returns the newly created tenant, initial store, and owner membership.
type OnboardResult struct {
	Tenant     Tenant            `json:"tenant"`
	Store      stores.Store      `json:"store"`
	Membership MembershipSummary `json:"membership"`
}
