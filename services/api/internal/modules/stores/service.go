package stores

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
	"github.com/Bril3d/arbah/services/api/internal/platform/cache"
)

const defaultDNSLookupTimeout = 5 * time.Second

// ServiceConfig tunes domain verification expirations, caching, and clock injection.
type ServiceConfig struct {
	VerificationTTL  time.Duration
	CacheTTL         time.Duration
	DNSLookupTimeout time.Duration
	Clock            func() time.Time
}

// Service implements business rules for store management, memberships, custom domains,
// DNS verification, and public storefront resolution.
type Service struct {
	repo             Repository
	dns              DNSResolver
	cache            *ResolutionCache
	cacheHelper      *cache.Helper
	verificationTTL  time.Duration
	dnsLookupTimeout time.Duration
	now              func() time.Time
}

// NewService constructs a stores Service with validated defaults.
func NewService(repo Repository, dns DNSResolver, cfg ServiceConfig) (*Service, error) {
	if repo == nil {
		return nil, errors.New("stores: repository must not be nil")
	}
	if dns == nil {
		dns = NewNetDNSResolver()
	}
	if cfg.VerificationTTL <= 0 {
		cfg.VerificationTTL = 24 * time.Hour
	}
	if cfg.CacheTTL <= 0 {
		cfg.CacheTTL = time.Minute
	}
	if cfg.DNSLookupTimeout <= 0 {
		cfg.DNSLookupTimeout = defaultDNSLookupTimeout
	}
	if cfg.Clock == nil {
		cfg.Clock = func() time.Time { return time.Now().UTC() }
	}

	return &Service{
		repo:             repo,
		dns:              dns,
		cache:            NewResolutionCache(cfg.CacheTTL, cfg.Clock),
		verificationTTL:  cfg.VerificationTTL,
		dnsLookupTimeout: cfg.DNSLookupTimeout,
		now:              cfg.Clock,
	}, nil
}

// SetCache configures optional post-commit invalidation for shared Redis public theme & catalog caches.
func (s *Service) SetCache(helper *cache.Helper) {
	s.cacheHelper = helper
}

func (s *Service) bumpPublicCaches(ctx context.Context, storeID string) {
	if s.cacheHelper != nil && s.cacheHelper.Enabled() {
		_ = s.cacheHelper.BumpVersion(ctx, "theme", storeID, "theme")
		_ = s.cacheHelper.BumpVersion(ctx, "product_list", storeID, "catalog")
	}
}

// ListStoresByTenant lists stores in tenantID accessible to userID.
func (s *Service) ListStoresByTenant(ctx context.Context, tenantID, userID string) ([]Store, error) {
	normTenantID, ok := NormalizeUUID(tenantID)
	if !ok {
		return nil, fmt.Errorf("%w: valid tenant_id is required", ErrInvalidInput)
	}
	normUserID, ok := NormalizeUUID(userID)
	if !ok {
		return nil, ErrForbidden
	}
	return s.repo.ListStoresByTenant(ctx, normTenantID, normUserID)
}

// CreateStoreInTenant validates input and creates a new store owned by userID inside tenantID.
func (s *Service) CreateStoreInTenant(ctx context.Context, tenantID, userID string, input CreateStoreInput) (Store, error) {
	normTenantID, ok := NormalizeUUID(tenantID)
	if !ok {
		return Store{}, fmt.Errorf("%w: valid tenant_id is required", ErrInvalidInput)
	}
	normUserID, ok := NormalizeUUID(userID)
	if !ok {
		return Store{}, ErrForbidden
	}

	name, err := NormalizeName(input.Name, "name")
	if err != nil {
		return Store{}, err
	}
	slug, err := NormalizeSlug(input.Slug, "slug")
	if err != nil {
		return Store{}, err
	}
	currency, err := NormalizeCurrencyCode(input.CurrencyCode)
	if err != nil {
		return Store{}, err
	}
	tz, err := ValidateTimeZone(input.TimeZone)
	if err != nil {
		return Store{}, err
	}
	storeID, err := NewUUIDv4()
	if err != nil {
		return Store{}, err
	}

	return s.repo.CreateStoreInTenant(ctx, normTenantID, normUserID, storeID, CreateStoreInput{
		Name:         name,
		Slug:         slug,
		CurrencyCode: currency,
		TimeZone:     tz,
	})
}

// GetStore returns store metadata for an authorized store member.
func (s *Service) GetStore(ctx context.Context, sc middleware.StoreContext, storeID string) (Store, error) {
	normStoreID, ok := NormalizeUUID(storeID)
	if !ok || normStoreID != sc.StoreID {
		return Store{}, ErrForbidden
	}
	return s.repo.GetStore(ctx, sc, normStoreID)
}

// UpdateStore validates and updates permitted fields on the authorized store and evicts cached public entries.
func (s *Service) UpdateStore(ctx context.Context, sc middleware.StoreContext, storeID string, input UpdateStoreInput) (Store, error) {
	normStoreID, ok := NormalizeUUID(storeID)
	if !ok || normStoreID != sc.StoreID {
		return Store{}, ErrForbidden
	}
	if input.Name == nil && input.Slug == nil && input.CurrencyCode == nil && input.TimeZone == nil {
		return Store{}, fmt.Errorf("%w: at least one updatable field is required", ErrInvalidInput)
	}

	var sanitized UpdateStoreInput
	if input.Name != nil {
		v, err := NormalizeName(*input.Name, "name")
		if err != nil {
			return Store{}, err
		}
		sanitized.Name = &v
	}
	if input.Slug != nil {
		v, err := NormalizeSlug(*input.Slug, "slug")
		if err != nil {
			return Store{}, err
		}
		sanitized.Slug = &v
	}
	if input.CurrencyCode != nil {
		v, err := NormalizeCurrencyCode(*input.CurrencyCode)
		if err != nil {
			return Store{}, err
		}
		sanitized.CurrencyCode = &v
	}
	if input.TimeZone != nil {
		v, err := ValidateTimeZone(*input.TimeZone)
		if err != nil {
			return Store{}, err
		}
		sanitized.TimeZone = &v
	}

	updated, err := s.repo.UpdateStore(ctx, sc, normStoreID, sanitized)
	if err != nil {
		return Store{}, err
	}
	s.cache.InvalidateStore(normStoreID)
	s.bumpPublicCaches(ctx, normStoreID)
	return updated, nil
}

// GetStoreLocaleSettings returns normalized storefront locale preferences for the authorized store.
func (s *Service) GetStoreLocaleSettings(ctx context.Context, sc middleware.StoreContext, storeID string) (LocaleSettings, error) {
	normStoreID, ok := NormalizeUUID(storeID)
	if !ok || normStoreID != sc.StoreID {
		return LocaleSettings{}, ErrForbidden
	}
	return s.repo.GetStoreLocaleSettings(ctx, sc, normStoreID)
}

// UpdateStoreLocaleSettings validates, persists, and invalidates cached public storefront responses
// when a merchant updates enabled languages, default locale, or switcher visibility.
func (s *Service) UpdateStoreLocaleSettings(ctx context.Context, sc middleware.StoreContext, storeID string, input UpdateLocaleSettingsInput) (LocaleSettings, error) {
	normStoreID, ok := NormalizeUUID(storeID)
	if !ok || normStoreID != sc.StoreID {
		return LocaleSettings{}, ErrForbidden
	}
	normalized, err := NormalizeLocaleSettings(input)
	if err != nil {
		return LocaleSettings{}, err
	}
	updated, err := s.repo.UpdateStoreLocaleSettings(ctx, sc, normStoreID, normalized)
	if err != nil {
		return LocaleSettings{}, err
	}
	s.cache.InvalidateStore(normStoreID)
	s.bumpPublicCaches(ctx, normStoreID)
	return updated, nil
}

// ListMembers returns memberships for the authorized store.
func (s *Service) ListMembers(ctx context.Context, sc middleware.StoreContext, storeID string) ([]Member, error) {
	normStoreID, ok := NormalizeUUID(storeID)
	if !ok || normStoreID != sc.StoreID {
		return nil, ErrForbidden
	}
	return s.repo.ListMembers(ctx, sc, normStoreID)
}

// AddMember creates a pending verified invitation without querying public.users,
// preventing email enumeration and unconsented account attachment (AUD-002).
func (s *Service) AddMember(ctx context.Context, sc middleware.StoreContext, storeID string, input AddMemberInput) (CreateInvitationResult, error) {
	normStoreID, ok := NormalizeUUID(storeID)
	if !ok || normStoreID != sc.StoreID {
		return CreateInvitationResult{}, ErrForbidden
	}

	email, err := identity.NormalizeEmail(input.Email)
	if err != nil {
		return CreateInvitationResult{}, fmt.Errorf("%w: valid email is required", ErrInvalidInput)
	}
	role, err := identity.ParseRole(input.Role)
	if err != nil {
		return CreateInvitationResult{}, fmt.Errorf("%w: role must be owner, admin, or staff", ErrInvalidInput)
	}
	if role == identity.RoleOwner && sc.Role != string(identity.RoleOwner) {
		return CreateInvitationResult{}, fmt.Errorf("%w: only store owners can grant owner role", ErrForbidden)
	}

	rawToken, tokenHash, err := GenerateVerificationToken()
	if err != nil {
		return CreateInvitationResult{}, err
	}
	now := s.now()
	expiresAt := now.Add(72 * time.Hour)

	inv, err := s.repo.CreateInvitation(ctx, sc, normStoreID, email, string(role), tokenHash, now, expiresAt)
	if err != nil {
		return CreateInvitationResult{}, err
	}
	return CreateInvitationResult{
		Invitation:  inv,
		InviteToken: rawToken,
	}, nil
}

// ListInvitations returns pending invitations for the authorized store.
func (s *Service) ListInvitations(ctx context.Context, sc middleware.StoreContext, storeID string) ([]Invitation, error) {
	normStoreID, ok := NormalizeUUID(storeID)
	if !ok || normStoreID != sc.StoreID {
		return nil, ErrForbidden
	}
	return s.repo.ListInvitations(ctx, sc, normStoreID)
}

// RevokeInvitation revokes a pending store invitation.
func (s *Service) RevokeInvitation(ctx context.Context, sc middleware.StoreContext, storeID, invitationID string) error {
	normStoreID, ok := NormalizeUUID(storeID)
	if !ok || normStoreID != sc.StoreID {
		return ErrForbidden
	}
	normInvID, ok := NormalizeUUID(invitationID)
	if !ok {
		return fmt.Errorf("%w: valid invitation_id is required", ErrInvalidInput)
	}
	return s.repo.RevokeInvitation(ctx, sc, normStoreID, normInvID)
}

// AcceptInvitation verifies a raw invitation token for the authenticated user and grants membership
// only when the token is valid, unexpired, unrevoked, and matches the user's account email (AUD-002).
func (s *Service) AcceptInvitation(ctx context.Context, userID, rawToken string) (AcceptInvitationResult, error) {
	normUserID, ok := NormalizeUUID(userID)
	if !ok {
		return AcceptInvitationResult{}, ErrForbidden
	}
	if len(rawToken) < 16 || len(rawToken) > 256 {
		return AcceptInvitationResult{}, fmt.Errorf("%w: valid invitation token is required", ErrInvalidInput)
	}
	tokenHash := HashVerificationToken(rawToken)
	return s.repo.AcceptInvitation(ctx, tokenHash, normUserID, s.now())
}

// UpdateMemberRole changes a store member's role according to owner/admin rules revalidated in DB (AUD-003).
func (s *Service) UpdateMemberRole(ctx context.Context, sc middleware.StoreContext, storeID, targetUserID string, input UpdateMemberInput) (Member, error) {
	normStoreID, ok := NormalizeUUID(storeID)
	if !ok || normStoreID != sc.StoreID {
		return Member{}, ErrForbidden
	}
	normTargetID, ok := NormalizeUUID(targetUserID)
	if !ok {
		return Member{}, fmt.Errorf("%w: valid user_id is required", ErrInvalidInput)
	}
	role, err := identity.ParseRole(input.Role)
	if err != nil {
		return Member{}, fmt.Errorf("%w: role must be owner, admin, or staff", ErrInvalidInput)
	}
	if role == identity.RoleOwner && sc.Role != string(identity.RoleOwner) {
		return Member{}, fmt.Errorf("%w: only store owners can grant owner role", ErrForbidden)
	}

	return s.repo.UpdateMemberRole(ctx, sc, normStoreID, normTargetID, string(role))
}

// RemoveMember removes a user's membership from the store while preserving at least one owner (AUD-003).
func (s *Service) RemoveMember(ctx context.Context, sc middleware.StoreContext, storeID, targetUserID string) error {
	normStoreID, ok := NormalizeUUID(storeID)
	if !ok || normStoreID != sc.StoreID {
		return ErrForbidden
	}
	normTargetID, ok := NormalizeUUID(targetUserID)
	if !ok {
		return fmt.Errorf("%w: valid user_id is required", ErrInvalidInput)
	}
	return s.repo.RemoveMember(ctx, sc, normStoreID, normTargetID)
}

// ListDomains lists custom domains configured for the store.
func (s *Service) ListDomains(ctx context.Context, sc middleware.StoreContext, storeID string) ([]Domain, error) {
	normStoreID, ok := NormalizeUUID(storeID)
	if !ok || normStoreID != sc.StoreID {
		return nil, ErrForbidden
	}
	return s.repo.ListDomains(ctx, sc, normStoreID)
}

// RegisterDomain normalizes a custom domain, stores only its SHA-256 verification token digest,
// and returns the one-time DNS TXT challenge to the authorized administrator.
func (s *Service) RegisterDomain(ctx context.Context, sc middleware.StoreContext, storeID string, input RegisterDomainInput) (RegisterDomainResult, error) {
	normStoreID, ok := NormalizeUUID(storeID)
	if !ok || normStoreID != sc.StoreID {
		return RegisterDomainResult{}, ErrForbidden
	}

	domainName, err := NormalizeDomain(input.Domain)
	if err != nil {
		return RegisterDomainResult{}, err
	}

	rawToken, tokenHash, err := GenerateVerificationToken()
	if err != nil {
		return RegisterDomainResult{}, err
	}
	expiresAt := s.now().Add(s.verificationTTL)

	created, err := s.repo.CreateDomain(ctx, sc, normStoreID, domainName, tokenHash, expiresAt)
	if err != nil {
		return RegisterDomainResult{}, err
	}

	return RegisterDomainResult{
		Domain: created,
		Challenge: DomainChallenge{
			TXTRecordName:  TXTRecordName(created.Domain),
			TXTRecordValue: TXTRecordValue(rawToken),
			Token:          rawToken,
			ExpiresAt:      expiresAt,
		},
	}, nil
}

// UpdateDomain updates primary-domain status or regenerates an unverified domain's DNS challenge.
func (s *Service) UpdateDomain(ctx context.Context, sc middleware.StoreContext, storeID, domainID string, input UpdateDomainInput) (Domain, *DomainChallenge, error) {
	normStoreID, ok := NormalizeUUID(storeID)
	if !ok || normStoreID != sc.StoreID {
		return Domain{}, nil, ErrForbidden
	}
	normDomainID, ok := NormalizeUUID(domainID)
	if !ok {
		return Domain{}, nil, fmt.Errorf("%w: valid domain_id is required", ErrInvalidInput)
	}
	if input.IsPrimary == nil && !input.RegenerateVerification {
		return Domain{}, nil, fmt.Errorf("%w: at least one domain update operation is required", ErrInvalidInput)
	}

	var rawToken string
	var tokenHash *string
	var expiresAt *time.Time
	if input.RegenerateVerification {
		tok, hash, err := GenerateVerificationToken()
		if err != nil {
			return Domain{}, nil, err
		}
		exp := s.now().Add(s.verificationTTL)
		rawToken = tok
		tokenHash = &hash
		expiresAt = &exp
	}

	updated, err := s.repo.UpdateDomain(ctx, sc, normStoreID, normDomainID, input.IsPrimary, tokenHash, expiresAt)
	if err != nil {
		return Domain{}, nil, err
	}
	s.cache.InvalidateStore(normStoreID)
	s.cache.InvalidateDomain(updated.Domain)

	if input.RegenerateVerification {
		ch := &DomainChallenge{
			TXTRecordName:  TXTRecordName(updated.Domain),
			TXTRecordValue: TXTRecordValue(rawToken),
			Token:          rawToken,
			ExpiresAt:      *expiresAt,
		}
		return updated, ch, nil
	}
	return updated, nil, nil
}

// VerifyDomain verifies ownership of a registered domain by checking its DNS TXT record.
func (s *Service) VerifyDomain(ctx context.Context, sc middleware.StoreContext, storeID, domainID string) (Domain, error) {
	normStoreID, ok := NormalizeUUID(storeID)
	if !ok || normStoreID != sc.StoreID {
		return Domain{}, ErrForbidden
	}
	normDomainID, ok := NormalizeUUID(domainID)
	if !ok {
		return Domain{}, fmt.Errorf("%w: valid domain_id is required", ErrInvalidInput)
	}

	rec, err := s.repo.GetDomainChallenge(ctx, sc, normStoreID, normDomainID)
	if err != nil {
		return Domain{}, err
	}
	if rec.Domain.VerificationStatus == VerificationStatusVerified {
		return rec.Domain, nil
	}

	if rec.VerificationTokenHash == "" || rec.Domain.VerificationExpiresAt == nil || !s.now().Before(*rec.Domain.VerificationExpiresAt) {
		if rec.VerificationTokenHash != "" {
			_ = s.repo.MarkDomainFailed(ctx, sc, normStoreID, normDomainID, rec.VerificationTokenHash)
		}
		return Domain{}, ErrVerificationExpired
	}

	dnsCtx, cancel := context.WithTimeout(ctx, s.dnsLookupTimeout)
	defer cancel()

	records, err := s.dns.LookupTXT(dnsCtx, TXTRecordName(rec.Domain.Domain))
	if err != nil {
		if isTransientDNSError(err) {
			return Domain{}, ErrVerificationTransient
		}
		_ = s.repo.MarkDomainFailed(ctx, sc, normStoreID, normDomainID, rec.VerificationTokenHash)
		return Domain{}, ErrVerificationFailed
	}
	if !matchesVerificationTXTRecords(records, rec.VerificationTokenHash) {
		_ = s.repo.MarkDomainFailed(ctx, sc, normStoreID, normDomainID, rec.VerificationTokenHash)
		return Domain{}, ErrVerificationFailed
	}

	verified, err := s.repo.MarkDomainVerified(ctx, sc, normStoreID, normDomainID, rec.VerificationTokenHash, s.now())
	if err != nil {
		return Domain{}, err
	}
	s.cache.InvalidateDomain(verified.Domain)
	s.bumpPublicCaches(ctx, normStoreID)
	return verified, nil
}

// DeleteDomain deletes a custom domain from the store and evicts any cached resolution entry.
func (s *Service) DeleteDomain(ctx context.Context, sc middleware.StoreContext, storeID, domainID string) error {
	normStoreID, ok := NormalizeUUID(storeID)
	if !ok || normStoreID != sc.StoreID {
		return ErrForbidden
	}
	normDomainID, ok := NormalizeUUID(domainID)
	if !ok {
		return fmt.Errorf("%w: valid domain_id is required", ErrInvalidInput)
	}

	deletedDomain, err := s.repo.DeleteDomain(ctx, sc, normStoreID, normDomainID)
	if err != nil {
		return err
	}
	s.cache.InvalidateDomain(deletedDomain)
	s.bumpPublicCaches(ctx, normStoreID)
	return nil
}

// ResolvePublicStore resolves a verified, active storefront by strict hostname using the TTL cache.
func (s *Service) ResolvePublicStore(ctx context.Context, host string) (PublicStoreResolution, error) {
	domainName, err := NormalizeDomain(host)
	if err != nil {
		return PublicStoreResolution{}, err
	}

	if cached, ok := s.cache.Get(domainName); ok {
		return cached, nil
	}
	if s.cache.IsNegativeCached(domainName) {
		return PublicStoreResolution{}, ErrNotFound
	}

	res, err := s.repo.ResolvePublicStoreByDomain(ctx, domainName)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			s.cache.SetNotFound(domainName)
		}
		return PublicStoreResolution{}, err
	}
	s.cache.Set(res)
	return res, nil
}

// InvalidateStoreCache evicts all cached public domain entries for storeID.
func (s *Service) InvalidateStoreCache(storeID string) {
	s.cache.InvalidateStore(storeID)
}

// InvalidateTenantCache evicts all cached public domain entries for tenantID.
func (s *Service) InvalidateTenantCache(tenantID string) {
	s.cache.InvalidateTenant(tenantID)
}
