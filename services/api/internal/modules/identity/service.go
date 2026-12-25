package identity

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/platform/database"
)

// RegisterInput holds user registration data from the API boundary.
type RegisterInput struct {
	Email    string
	Name     string
	Password string
}

// LoginInput holds user login credentials and optional prior session token for rotation.
type LoginInput struct {
	Email            string
	Password         string
	PreviousRawToken string
}

// LoginResult holds the authenticated user, opaque session token (for HttpOnly cookie), and session metadata.
type LoginResult struct {
	User     User
	Session  Session
	RawToken string
}

// ServiceConfig tunes session expiration and activity write throttling.
type ServiceConfig struct {
	SessionTTL            time.Duration
	SessionActivityWindow time.Duration
	Clock                 func() time.Time
}

// Service implements platform authentication, session lifecycle, and store RBAC authorization.
type Service struct {
	repo           Repository
	hasher         *PasswordHasher
	sessionTTL     time.Duration
	activityWindow time.Duration
	dummyHash      string
	now            func() time.Time
}

// NewService constructs an identity Service with validated defaults.
func NewService(repo Repository, hasher *PasswordHasher, cfg ServiceConfig) (*Service, error) {
	if repo == nil {
		return nil, errors.New("identity: repository must not be nil")
	}
	if hasher == nil {
		hasher = NewPasswordHasher(nil)
	}
	if cfg.SessionTTL <= 0 {
		cfg.SessionTTL = 24 * time.Hour
	}
	if cfg.SessionActivityWindow <= 0 {
		cfg.SessionActivityWindow = 5 * time.Minute
	}
	if cfg.Clock == nil {
		cfg.Clock = func() time.Time { return time.Now().UTC() }
	}

	dummyHash, err := hasher.Hash("dummy-timing-equalization-secret")
	if err != nil {
		return nil, fmt.Errorf("identity: initialize dummy hash: %w", err)
	}

	return &Service{
		repo:           repo,
		hasher:         hasher,
		sessionTTL:     cfg.SessionTTL,
		activityWindow: cfg.SessionActivityWindow,
		dummyHash:      dummyHash,
		now:            cfg.Clock,
	}, nil
}

// Register normalizes user details, hashes the password with Argon2id, and creates the user and credential atomically.
func (s *Service) Register(ctx context.Context, input RegisterInput) (User, error) {
	email, err := NormalizeEmail(input.Email)
	if err != nil {
		return User{}, err
	}
	name, err := NormalizeName(input.Name)
	if err != nil {
		return User{}, err
	}

	passwordHash, err := s.hasher.HashContext(ctx, input.Password)
	if err != nil {
		if errors.Is(err, ErrPasswordHasherBusy) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return User{}, err
		}
		return User{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}

	user, err := s.repo.CreateUserWithCredential(ctx, email, name, passwordHash)
	if err != nil {
		return User{}, err
	}
	return user, nil
}

// Login verifies email/password credentials, rotates any existing session, and issues a new opaque session.
func (s *Service) Login(ctx context.Context, input LoginInput) (LoginResult, error) {
	email, err := NormalizeEmail(input.Email)
	if err != nil {
		if _, vErr := s.hasher.VerifyContext(ctx, input.Password, s.dummyHash); errors.Is(vErr, ErrPasswordHasherBusy) {
			return LoginResult{}, vErr
		}
		return LoginResult{}, ErrInvalidCredentials
	}
	if input.Password == "" || len(input.Password) > maxPasswordLength {
		if _, vErr := s.hasher.VerifyContext(ctx, "dummy-invalid", s.dummyHash); errors.Is(vErr, ErrPasswordHasherBusy) {
			return LoginResult{}, vErr
		}
		return LoginResult{}, ErrInvalidCredentials
	}

	user, passwordHash, err := s.repo.GetUserCredentialByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			if _, vErr := s.hasher.VerifyContext(ctx, input.Password, s.dummyHash); errors.Is(vErr, ErrPasswordHasherBusy) {
				return LoginResult{}, vErr
			}
			return LoginResult{}, ErrInvalidCredentials
		}
		return LoginResult{}, err
	}

	match, err := s.hasher.VerifyContext(ctx, input.Password, passwordHash)
	if err != nil {
		return LoginResult{}, err
	}
	if !match {
		return LoginResult{}, ErrInvalidCredentials
	}

	rawToken, tokenHash, err := GenerateSessionToken()
	if err != nil {
		return LoginResult{}, err
	}

	now := s.now()
	expiresAt := now.Add(s.sessionTTL)
	previousHash := HashSessionToken(input.PreviousRawToken)

	sess, err := s.repo.RotateSession(ctx, previousHash, user.ID, tokenHash, now, expiresAt)
	if err != nil {
		return LoginResult{}, err
	}

	return LoginResult{
		User:     user,
		Session:  sess,
		RawToken: rawToken,
	}, nil
}

// Authenticate validates a raw session token, loads the user, and throttles activity updates.
func (s *Service) Authenticate(ctx context.Context, rawToken string) (AuthenticatedPrincipal, error) {
	tokenHash := HashSessionToken(rawToken)
	if tokenHash == "" {
		return AuthenticatedPrincipal{}, ErrUnauthenticated
	}

	now := s.now()
	sess, user, err := s.repo.GetValidSessionAndUser(ctx, tokenHash, now)
	if err != nil {
		return AuthenticatedPrincipal{}, err
	}

	if sess.LastActivityAt.Add(s.activityWindow).Before(now) || sess.LastActivityAt.Add(s.activityWindow).Equal(now) {
		if err := s.repo.TouchSessionActivity(ctx, sess.ID, now, s.activityWindow); err == nil {
			sess.LastActivityAt = now
		}
	}

	return AuthenticatedPrincipal{
		User:    user,
		Session: sess,
	}, nil
}

// Logout revokes the active session by ID.
func (s *Service) Logout(ctx context.Context, sessionID string) error {
	if _, ok := normalizeUUIDString(sessionID); !ok {
		return ErrUnauthenticated
	}
	return s.repo.RevokeSessionByID(ctx, sessionID, s.now())
}

// RevokeAllSessions revokes every active session belonging to userID.
func (s *Service) RevokeAllSessions(ctx context.Context, userID string) error {
	if _, ok := normalizeUUIDString(userID); !ok {
		return ErrInvalidInput
	}
	return s.repo.RevokeAllUserSessions(ctx, userID, s.now())
}

// AuthorizeStore verifies that userID is an active member of storeID and holds perm,
// returning trusted server-resolved TenantContext values for downstream RLS transactions.
func (s *Service) AuthorizeStore(
	ctx context.Context,
	userID, storeID string,
	perm Permission,
) (StoreAuthorization, error) {
	if _, ok := normalizeUUIDString(userID); !ok {
		return StoreAuthorization{}, ErrUnauthenticated
	}
	normalizedStoreID, ok := normalizeUUIDString(storeID)
	if !ok {
		return StoreAuthorization{}, fmt.Errorf("%w: valid store ID is required", ErrInvalidInput)
	}

	membership, err := s.repo.GetStoreMembership(ctx, userID, normalizedStoreID)
	if err != nil {
		return StoreAuthorization{}, err
	}

	if !HasPermission(membership.Role, perm) {
		return StoreAuthorization{}, ErrForbidden
	}

	// Enforce active tenant & store status on non-read operations (AUD-005).
	if perm != PermStoreRead {
		tenantStatus, storeStatus, err := s.repo.GetStoreAccessStatus(ctx, membership.TenantID, membership.StoreID)
		if err != nil {
			return StoreAuthorization{}, err
		}
		if tenantStatus != "active" || storeStatus != "active" {
			return StoreAuthorization{}, ErrForbidden
		}
	}

	return StoreAuthorization{
		TenantID: membership.TenantID,
		StoreID:  membership.StoreID,
		UserID:   membership.UserID,
		Role:     membership.Role,
	}, nil
}

// ListUserStores returns minimal workspace metadata for every store userID belongs to.
func (s *Service) ListUserStores(ctx context.Context, userID string) ([]UserStoreSummary, error) {
	normalizedUserID, ok := normalizeUUIDString(userID)
	if !ok {
		return nil, ErrUnauthenticated
	}
	return s.repo.ListUserStores(ctx, normalizedUserID)
}

// StoreAuthorization carries verified store membership and role alongside a ready TenantContext.
type StoreAuthorization struct {
	TenantID string
	StoreID  string
	UserID   string
	Role     Role
}

// TenantContext converts the verified store authorization into a database.TenantContext for RLS transactions.
func (a StoreAuthorization) TenantContext() database.TenantContext {
	return database.TenantContext{
		TenantID: a.TenantID,
		UserID:   a.UserID,
		StoreID:  a.StoreID,
	}
}
