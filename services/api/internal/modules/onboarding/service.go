package onboarding

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
)

const maxSlugAttempts = 5

// ServiceConfig configures session TTL and clock for onboarding.
type ServiceConfig struct {
	SessionTTL         time.Duration
	PlatformBaseDomain string
	Clock              func() time.Time
}

// VerificationHook sends an initial email verification message after merchant signup commits.
type VerificationHook func(ctx context.Context, user identity.User, locale string)

// Service coordinates validated public merchant registration and plan catalog lookup.
type Service struct {
	repo               Repository
	hasher             *identity.PasswordHasher
	sessionTTL         time.Duration
	platformBaseDomain string
	onUserRegistered   VerificationHook
	now                func() time.Time
}

// SetVerificationHook registers a post-commit hook for sending email verification links.
func (s *Service) SetVerificationHook(hook VerificationHook) {
	s.onUserRegistered = hook
}

// NewService constructs an onboarding Service reusing the identity PasswordHasher.
func NewService(repo Repository, hasher *identity.PasswordHasher, cfg ServiceConfig) (*Service, error) {
	if repo == nil {
		return nil, errors.New("onboarding: repository must not be nil")
	}
	if hasher == nil {
		hasher = identity.NewPasswordHasher(nil)
	}
	if cfg.SessionTTL <= 0 {
		cfg.SessionTTL = 24 * time.Hour
	}
	if cfg.Clock == nil {
		cfg.Clock = func() time.Time { return time.Now().UTC() }
	}
	return &Service{
		repo:               repo,
		hasher:             hasher,
		sessionTTL:         cfg.SessionTTL,
		platformBaseDomain: strings.TrimSuffix(strings.ToLower(strings.TrimSpace(cfg.PlatformBaseDomain)), "."),
		now:                cfg.Clock,
	}, nil
}

// ListPlans returns active public SaaS plans from PostgreSQL.
func (s *Service) ListPlans(ctx context.Context) ([]Plan, error) {
	return s.repo.ListActivePlans(ctx)
}

// RegisterMerchant validates every field server-side, verifies plan existence in PostgreSQL,
// hashes the password via Argon2id, and atomically provisions the merchant workspace with
// subscription status strictly locked to pending_activation.
func (s *Service) RegisterMerchant(ctx context.Context, input RegisterMerchantInput) (RegisterMerchantResult, error) {
	fullName, err := identity.NormalizeName(input.FullName)
	if err != nil {
		return RegisterMerchantResult{}, fmt.Errorf("%w: full_name must be between 1 and 120 characters", ErrInvalidInput)
	}
	email, err := identity.NormalizeEmail(input.Email)
	if err != nil {
		return RegisterMerchantResult{}, fmt.Errorf("%w: enter a valid email address", ErrInvalidInput)
	}
	if err := identity.ValidatePassword(input.Password); err != nil {
		return RegisterMerchantResult{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	storeName, err := stores.NormalizeName(input.StoreName, "store_name")
	if err != nil {
		return RegisterMerchantResult{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if len([]rune(storeName)) < 2 {
		return RegisterMerchantResult{}, fmt.Errorf("%w: store_name must be at least 2 characters", ErrInvalidInput)
	}
	businessType, err := NormalizeBusinessType(input.BusinessType)
	if err != nil {
		return RegisterMerchantResult{}, err
	}
	phone, err := NormalizePhone(input.Phone)
	if err != nil {
		return RegisterMerchantResult{}, err
	}
	billing, err := NormalizeBillingInterval(input.BillingInterval)
	if err != nil {
		return RegisterMerchantResult{}, err
	}

	planID := strings.ToLower(strings.TrimSpace(input.PlanID))
	if planID == "" {
		planID = "starter"
	}
	if _, err := s.repo.GetActivePlan(ctx, planID); err != nil {
		return RegisterMerchantResult{}, err
	}

	// Hash password once outside the slug-retry loop so Argon2id budget isn't wasted.
	passwordHash, err := s.hasher.HashContext(ctx, input.Password)
	if err != nil {
		if errors.Is(err, identity.ErrPasswordHasherBusy) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return RegisterMerchantResult{}, err
		}
		return RegisterMerchantResult{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}

	rawToken, tokenHash, err := identity.GenerateSessionToken()
	if err != nil {
		return RegisterMerchantResult{}, err
	}

	baseSlug := GenerateBaseSlug(storeName)
	now := s.now()
	expiresAt := now.Add(s.sessionTTL)

	for attempt := 0; attempt < maxSlugAttempts; attempt++ {
		slug := baseSlug
		if attempt > 0 {
			suffix, sErr := randomHexSuffix(2)
			if sErr != nil {
				return RegisterMerchantResult{}, sErr
			}
			slug = fmt.Sprintf("%s-%s", baseSlug, suffix)
		}

		tenantID, tErr := stores.NewUUIDv4()
		if tErr != nil {
			return RegisterMerchantResult{}, tErr
		}
		storeID, stErr := stores.NewUUIDv4()
		if stErr != nil {
			return RegisterMerchantResult{}, stErr
		}

		res, pErr := s.repo.ProvisionMerchant(ctx, ProvisionParams{
			TenantID:        tenantID,
			StoreID:         storeID,
			FullName:        fullName,
			Email:           email,
			PasswordHash:    passwordHash,
			Phone:           phone,
			StoreName:       storeName,
			Slug:            slug,
			PlatformDomain:  s.buildPlatformDomain(slug),
			BusinessType:    businessType,
			PlanID:          planID,
			BillingInterval: billing,
			CurrencyCode:    DefaultCurrencyCode,
			TimeZone:        DefaultTimeZone,
			TokenHash:       tokenHash,
			Now:             now,
			ExpiresAt:       expiresAt,
		})
		if pErr == nil {
			res.RawToken = rawToken
			if s.onUserRegistered != nil {
				s.onUserRegistered(ctx, identity.User{
					ID:    res.User.ID,
					Email: res.User.Email,
					Name:  res.User.Name,
				}, input.Locale)
			}
			return res, nil
		}
		if errors.Is(pErr, ErrConflict) {
			continue
		}
		return RegisterMerchantResult{}, pErr
	}

	return RegisterMerchantResult{}, ErrConflict
}

// CreateAdditionalStore validates inputs and atomically provisions another tenant & store
// owned by the already-authenticated userID. Creates NO new user account and ALWAYS sets
// subscription status to pending_activation.
func (s *Service) CreateAdditionalStore(ctx context.Context, userID string, input CreateAdditionalStoreInput) (CreateAdditionalStoreResult, error) {
	normUserID, ok := stores.NormalizeUUID(userID)
	if !ok {
		return CreateAdditionalStoreResult{}, fmt.Errorf("%w: valid authenticated user is required", ErrInvalidInput)
	}
	storeName, err := stores.NormalizeName(input.StoreName, "store_name")
	if err != nil {
		return CreateAdditionalStoreResult{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if len([]rune(storeName)) < 2 {
		return CreateAdditionalStoreResult{}, fmt.Errorf("%w: store_name must be at least 2 characters", ErrInvalidInput)
	}
	businessType, err := NormalizeBusinessType(input.BusinessType)
	if err != nil {
		return CreateAdditionalStoreResult{}, err
	}
	phone, err := NormalizePhone(input.Phone)
	if err != nil {
		return CreateAdditionalStoreResult{}, err
	}
	billing, err := NormalizeBillingInterval(input.BillingInterval)
	if err != nil {
		return CreateAdditionalStoreResult{}, err
	}

	planID := strings.ToLower(strings.TrimSpace(input.PlanID))
	if planID == "" {
		planID = "starter"
	}
	if _, err := s.repo.GetActivePlan(ctx, planID); err != nil {
		return CreateAdditionalStoreResult{}, err
	}

	baseSlug := GenerateBaseSlug(storeName)
	for attempt := 0; attempt < maxSlugAttempts; attempt++ {
		slug := baseSlug
		if attempt > 0 {
			suffix, sErr := randomHexSuffix(2)
			if sErr != nil {
				return CreateAdditionalStoreResult{}, sErr
			}
			slug = fmt.Sprintf("%s-%s", baseSlug, suffix)
		}

		tenantID, tErr := stores.NewUUIDv4()
		if tErr != nil {
			return CreateAdditionalStoreResult{}, tErr
		}
		storeID, stErr := stores.NewUUIDv4()
		if stErr != nil {
			return CreateAdditionalStoreResult{}, stErr
		}

		res, pErr := s.repo.ProvisionAdditionalStore(ctx, normUserID, ProvisionParams{
			TenantID:        tenantID,
			StoreID:         storeID,
			Phone:           phone,
			StoreName:       storeName,
			Slug:            slug,
			PlatformDomain:  s.buildPlatformDomain(slug),
			BusinessType:    businessType,
			PlanID:          planID,
			BillingInterval: billing,
			CurrencyCode:    DefaultCurrencyCode,
			TimeZone:        DefaultTimeZone,
		})
		if pErr == nil {
			return res, nil
		}
		if errors.Is(pErr, ErrConflict) {
			continue
		}
		return CreateAdditionalStoreResult{}, pErr
	}

	return CreateAdditionalStoreResult{}, ErrConflict
}

func (s *Service) buildPlatformDomain(slug string) string {
	if s.platformBaseDomain == "" || slug == "" {
		return ""
	}
	return slug + "." + s.platformBaseDomain
}
