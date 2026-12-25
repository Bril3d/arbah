// Package stores implements multi-tenant store management, store memberships,
// custom domain registration, DNS TXT verification, and public storefront resolution.
package stores

import (
	"encoding/json"
	"errors"
	"time"
)

var (
	// ErrInvalidInput indicates malformed or out-of-policy request input.
	ErrInvalidInput = errors.New("invalid input")
	// ErrNotFound indicates the requested store, member, user, or domain does not exist in scope.
	ErrNotFound = errors.New("not found")
	// ErrConflict indicates a uniqueness or state-invariant conflict (e.g. duplicate slug/domain, last owner).
	ErrConflict = errors.New("conflict")
	// ErrForbidden indicates the authenticated caller lacks permission for the requested action.
	ErrForbidden = errors.New("forbidden")
	// ErrVerificationFailed indicates DNS TXT verification did not find the expected challenge record.
	ErrVerificationFailed = errors.New("dns verification failed")
	// ErrVerificationExpired indicates the domain verification challenge has expired and must be regenerated.
	ErrVerificationExpired = errors.New("domain verification challenge expired")
	// ErrVerificationTransient indicates a temporary DNS lookup error; status should remain retryable (AUD-006).
	ErrVerificationTransient = errors.New("dns verification temporarily unavailable")
	// ErrVerificationConflict indicates the verification token was rotated/expired or claimed concurrently (AUD-006).
	ErrVerificationConflict = errors.New("domain verification state changed; please retry")
)

// DomainVerificationStatus represents the lifecycle state of a custom domain's DNS verification.
type DomainVerificationStatus string

const (
	VerificationStatusPending  DomainVerificationStatus = "pending"
	VerificationStatusVerified DomainVerificationStatus = "verified"
	VerificationStatusFailed   DomainVerificationStatus = "failed"
)

// Store represents a merchant storefront belonging to a tenant.
type Store struct {
	ID           string    `json:"id"`
	TenantID     string    `json:"tenant_id"`
	Name         string    `json:"name"`
	Slug         string    `json:"slug"`
	Status       string    `json:"status"`
	CurrencyCode string    `json:"currency_code"`
	TimeZone     string    `json:"time_zone"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Member represents a user's role-scoped membership within a store.
type Member struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"tenant_id"`
	StoreID   string    `json:"store_id"`
	UserID    string    `json:"user_id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

// Domain represents a custom domain mapped to a store (never exposing verification token hashes).
type Domain struct {
	ID                    string                   `json:"id"`
	TenantID              string                   `json:"tenant_id"`
	StoreID               string                   `json:"store_id"`
	Domain                string                   `json:"domain"`
	VerificationStatus    DomainVerificationStatus `json:"verification_status"`
	IsPrimary             bool                     `json:"is_primary"`
	VerificationExpiresAt *time.Time               `json:"verification_expires_at,omitempty"`
	VerifiedAt            *time.Time               `json:"verified_at,omitempty"`
	CreatedAt             time.Time                `json:"created_at"`
	UpdatedAt             time.Time                `json:"updated_at"`
}

// DomainChallenge contains the DNS TXT instructions returned once when a domain challenge is issued.
type DomainChallenge struct {
	TXTRecordName  string    `json:"txt_record_name"`
	TXTRecordValue string    `json:"txt_record_value"`
	Token          string    `json:"token"`
	ExpiresAt      time.Time `json:"expires_at"`
}

// RegisterDomainResult combines the persisted Domain record with its one-time DNS TXT challenge.
type RegisterDomainResult struct {
	Domain    Domain          `json:"domain"`
	Challenge DomainChallenge `json:"challenge"`
}

// PublicStoreResolution represents safe, public storefront metadata resolved from a verified custom domain.
type PublicStoreResolution struct {
	StoreID        string          `json:"store_id"`
	TenantID       string          `json:"tenant_id"`
	StoreName      string          `json:"store_name"`
	StoreSlug      string          `json:"store_slug"`
	CurrencyCode   string          `json:"currency_code"`
	TimeZone       string          `json:"time_zone"`
	Domain         string          `json:"domain"`
	PublicSettings json.RawMessage `json:"public_settings"`
}

// CreateStoreInput holds validated inputs to create a store inside an existing tenant.
type CreateStoreInput struct {
	Name         string
	Slug         string
	CurrencyCode string
	TimeZone     string
}

// UpdateStoreInput holds permitted partial store update fields.
// Status and tenant ownership changes are intentionally excluded from generic PATCH updates.
type UpdateStoreInput struct {
	Name         *string
	Slug         *string
	CurrencyCode *string
	TimeZone     *string
}

// AddMemberInput holds parameters for adding an existing platform user to a store by email.
type AddMemberInput struct {
	Email string
	Role  string
}

// UpdateMemberInput holds parameters for updating an existing store member's role.
type UpdateMemberInput struct {
	Role string
}

// Invitation represents a pending, accepted, or revoked store membership invitation (AUD-002).
type Invitation struct {
	ID         string     `json:"id"`
	TenantID   string     `json:"tenant_id"`
	StoreID    string     `json:"store_id"`
	Email      string     `json:"email"`
	Role       string     `json:"role"`
	ExpiresAt  time.Time  `json:"expires_at"`
	AcceptedAt *time.Time `json:"accepted_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

// CreateInvitationResult returns a newly created pending invitation and its one-time raw token.
type CreateInvitationResult struct {
	Invitation  Invitation `json:"invitation"`
	InviteToken string     `json:"invite_token"`
}

// AcceptInvitationResult identifies the membership granted after accepting a verified invitation.
type AcceptInvitationResult struct {
	InvitationID string `json:"invitation_id"`
	TenantID     string `json:"tenant_id"`
	StoreID      string `json:"store_id"`
	Role         string `json:"role"`
}

// RegisterDomainInput holds the custom hostname to associate with a store.
type RegisterDomainInput struct {
	Domain string
}

// UpdateDomainInput holds permitted domain update fields.
type UpdateDomainInput struct {
	IsPrimary              *bool
	RegenerateVerification bool
}
