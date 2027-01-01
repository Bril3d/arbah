package identity

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/Bril3d/arbah/services/api/internal/platform/mail"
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

// ServiceConfig tunes session expiration, activity throttling, token TTLs, and transactional email delivery.
type ServiceConfig struct {
	SessionTTL            time.Duration
	SessionActivityWindow time.Duration
	VerificationTTL       time.Duration
	ResetTTL              time.Duration
	ResendCooldown        time.Duration
	ResendHourlyCap       int
	Mailer                mail.Mailer
	MailBaseURL           string
	Logger                *slog.Logger
	Clock                 func() time.Time
}

// Service implements platform authentication, session lifecycle, account recovery, and store RBAC authorization.
type Service struct {
	repo            Repository
	hasher          *PasswordHasher
	sessionTTL      time.Duration
	activityWindow  time.Duration
	verificationTTL time.Duration
	resetTTL        time.Duration
	resendCooldown  time.Duration
	resendHourlyCap int
	mailer          mail.Mailer
	mailBaseURL     string
	logger          *slog.Logger
	mailSem         chan struct{}
	mailWG          sync.WaitGroup
	dummyHash       string
	now             func() time.Time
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
	if cfg.VerificationTTL <= 0 {
		cfg.VerificationTTL = DefaultEmailVerificationTTL
	}
	if cfg.ResetTTL <= 0 {
		cfg.ResetTTL = DefaultPasswordResetTTL
	}
	if cfg.ResendCooldown <= 0 {
		cfg.ResendCooldown = DefaultVerificationResendCooldown
	}
	if cfg.ResendHourlyCap <= 0 {
		cfg.ResendHourlyCap = DefaultVerificationResendHourlyCap
	}
	if cfg.Clock == nil {
		cfg.Clock = func() time.Time { return time.Now().UTC() }
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}

	dummyHash, err := hasher.Hash("dummy-timing-equalization-secret")
	if err != nil {
		return nil, fmt.Errorf("identity: initialize dummy hash: %w", err)
	}

	return &Service{
		repo:            repo,
		hasher:          hasher,
		sessionTTL:      cfg.SessionTTL,
		activityWindow:  cfg.SessionActivityWindow,
		verificationTTL: cfg.VerificationTTL,
		resetTTL:        cfg.ResetTTL,
		resendCooldown:  cfg.ResendCooldown,
		resendHourlyCap: cfg.ResendHourlyCap,
		mailer:          cfg.Mailer,
		mailBaseURL:     strings.TrimSuffix(strings.TrimSpace(cfg.MailBaseURL), "/"),
		logger:          cfg.Logger,
		mailSem:         make(chan struct{}, 8),
		dummyHash:       dummyHash,
		now:             cfg.Clock,
	}, nil
}

// WaitPendingEmails blocks until all queued asynchronous email dispatches have finished.
// Intended for graceful shutdown and deterministic tests.
func (s *Service) WaitPendingEmails() {
	s.mailWG.Wait()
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

// SendInitialVerificationEmail issues a fresh verification token after account creation
// and queues the verification email asynchronously. Failures are logged without failing signup.
func (s *Service) SendInitialVerificationEmail(ctx context.Context, user User, locale string) {
	if user.ID == "" || user.Email == "" || user.EmailVerified {
		return
	}
	if _, err := s.issueAndQueueVerification(ctx, user, locale, false); err != nil {
		s.logger.Warn("failed to queue initial verification email",
			slog.String("event", "auth.email_verification_dispatch_failed"),
			slog.String("user_id", user.ID),
			slog.String("error", err.Error()),
		)
	}
}

// RequestEmailVerification enforces verification status, resend cooldown, and hourly cap
// for an authenticated user, rotates prior verification tokens, and dispatches a fresh email.
func (s *Service) RequestEmailVerification(ctx context.Context, userID, locale string) error {
	normID, ok := normalizeUUIDString(userID)
	if !ok {
		return ErrUnauthenticated
	}
	user, err := s.repo.GetUserByID(ctx, normID)
	if err != nil {
		return err
	}
	if user.EmailVerified {
		return ErrEmailAlreadyVerified
	}
	_, err = s.issueAndQueueVerification(ctx, user, locale, true)
	return err
}

func (s *Service) issueAndQueueVerification(ctx context.Context, user User, locale string, enforceLimits bool) (AccountToken, error) {
	now := s.now()
	if enforceLimits {
		latest, err := s.repo.GetLatestAccountTokenTime(ctx, user.ID, TokenPurposeEmailVerification)
		if err != nil {
			return AccountToken{}, err
		}
		if latest != nil && now.Sub(*latest) < s.resendCooldown {
			return AccountToken{}, ErrCooldownActive
		}
		count, err := s.repo.CountRecentAccountTokens(ctx, user.ID, TokenPurposeEmailVerification, now.Add(-time.Hour))
		if err != nil {
			return AccountToken{}, err
		}
		if count >= s.resendHourlyCap {
			return AccountToken{}, ErrResendLimitExceeded
		}
	}

	rawToken, tokenHash, err := GenerateAccountToken()
	if err != nil {
		return AccountToken{}, err
	}
	tok, err := s.repo.IssueAccountToken(ctx, user.ID, TokenPurposeEmailVerification, tokenHash, now, now.Add(s.verificationTTL))
	if err != nil {
		return AccountToken{}, err
	}

	s.logger.Info("email verification requested",
		slog.String("event", "auth.email_verification_requested"),
		slog.String("user_id", user.ID),
		slog.String("email_digest", HashEmailDigest(user.Email)),
		slog.String("purpose", TokenPurposeEmailVerification),
	)

	verifyURL := s.buildActionURL("/verify-email", rawToken)
	expiresLabel := formatDurationLabel(s.verificationTTL, locale)
	msg, mErr := mail.RenderVerificationEmail(locale, user.Name, verifyURL, expiresLabel)
	if mErr != nil {
		return tok, fmt.Errorf("render verification email: %w", mErr)
	}
	msg.To = user.Email
	s.dispatchEmailAsync(ctx, msg, user.ID, TokenPurposeEmailVerification)
	return tok, nil
}

// VerifyEmail atomically validates and consumes a single-use email verification token.
func (s *Service) VerifyEmail(ctx context.Context, rawToken string) (User, error) {
	tokenHash := HashAccountToken(rawToken)
	if tokenHash == "" {
		s.logger.Warn("email verification failed",
			slog.String("event", "auth.email_verification_failed"),
			slog.String("reason", "malformed_token"),
		)
		return User{}, ErrTokenInvalid
	}

	user, err := s.repo.ConsumeEmailVerificationToken(ctx, tokenHash, s.now())
	if err != nil {
		if errors.Is(err, ErrTokenInvalid) {
			s.logger.Warn("email verification failed",
				slog.String("event", "auth.email_verification_failed"),
				slog.String("reason", "invalid_or_expired"),
			)
		}
		return User{}, err
	}

	s.logger.Info("email verified",
		slog.String("event", "auth.email_verified"),
		slog.String("user_id", user.ID),
		slog.String("email_digest", HashEmailDigest(user.Email)),
	)
	return user, nil
}

// RequestPasswordReset issues a single-use password reset token for existing accounts
// without revealing whether the email address is registered.
func (s *Service) RequestPasswordReset(ctx context.Context, rawEmail, locale string) error {
	email, err := NormalizeEmail(rawEmail)
	if err != nil {
		return err
	}
	emailDigest := HashEmailDigest(email)

	user, _, err := s.repo.GetUserCredentialByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			s.logger.Info("password reset requested for unknown account",
				slog.String("event", "auth.password_reset_requested"),
				slog.String("email_digest", emailDigest),
				slog.Bool("account_found", false),
			)
			return nil
		}
		return err
	}

	now := s.now()
	latest, err := s.repo.GetLatestAccountTokenTime(ctx, user.ID, TokenPurposePasswordReset)
	if err != nil {
		return err
	}
	if latest != nil && now.Sub(*latest) < s.resendCooldown {
		s.logger.Info("password reset suppressed by cooldown",
			slog.String("event", "auth.password_reset_requested"),
			slog.String("user_id", user.ID),
			slog.String("email_digest", emailDigest),
			slog.Bool("suppressed", true),
		)
		return nil
	}
	count, err := s.repo.CountRecentAccountTokens(ctx, user.ID, TokenPurposePasswordReset, now.Add(-time.Hour))
	if err != nil {
		return err
	}
	if count >= s.resendHourlyCap {
		s.logger.Info("password reset suppressed by hourly cap",
			slog.String("event", "auth.password_reset_requested"),
			slog.String("user_id", user.ID),
			slog.String("email_digest", emailDigest),
			slog.Bool("suppressed", true),
		)
		return nil
	}

	rawToken, tokenHash, err := GenerateAccountToken()
	if err != nil {
		return err
	}
	if _, err := s.repo.IssueAccountToken(ctx, user.ID, TokenPurposePasswordReset, tokenHash, now, now.Add(s.resetTTL)); err != nil {
		return err
	}

	s.logger.Info("password reset requested",
		slog.String("event", "auth.password_reset_requested"),
		slog.String("user_id", user.ID),
		slog.String("email_digest", emailDigest),
		slog.Bool("account_found", true),
	)

	resetURL := s.buildActionURL("/reset-password", rawToken)
	expiresLabel := formatDurationLabel(s.resetTTL, locale)
	msg, mErr := mail.RenderPasswordResetEmail(locale, user.Name, resetURL, expiresLabel)
	if mErr != nil {
		return fmt.Errorf("render password reset email: %w", mErr)
	}
	msg.To = user.Email
	s.dispatchEmailAsync(ctx, msg, user.ID, TokenPurposePasswordReset)
	return nil
}

// ValidatePasswordResetToken performs a read-only validity check without consuming the token.
func (s *Service) ValidatePasswordResetToken(ctx context.Context, rawToken string) error {
	tokenHash := HashAccountToken(rawToken)
	if tokenHash == "" {
		return ErrTokenInvalid
	}
	valid, err := s.repo.HasValidAccountToken(ctx, tokenHash, TokenPurposePasswordReset, s.now())
	if err != nil {
		return err
	}
	if !valid {
		return ErrTokenInvalid
	}
	return nil
}

// ResetPassword validates the password, verifies the token before spending Argon2id CPU,
// atomically consumes the token, updates the password hash, and revokes every active session.
func (s *Service) ResetPassword(ctx context.Context, rawToken, newPassword, locale string) error {
	if err := ValidatePassword(newPassword); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}

	tokenHash := HashAccountToken(rawToken)
	if tokenHash == "" {
		s.logger.Warn("password reset failed",
			slog.String("event", "auth.password_reset_failed"),
			slog.String("reason", "malformed_token"),
		)
		return ErrTokenInvalid
	}

	// Reject invalid/expired/consumed tokens before consuming Argon2id concurrency budget (AUD-008).
	valid, err := s.repo.HasValidAccountToken(ctx, tokenHash, TokenPurposePasswordReset, s.now())
	if err != nil {
		return err
	}
	if !valid {
		s.logger.Warn("password reset failed",
			slog.String("event", "auth.password_reset_failed"),
			slog.String("reason", "invalid_or_expired"),
		)
		return ErrTokenInvalid
	}

	passwordHash, err := s.hasher.HashContext(ctx, newPassword)
	if err != nil {
		if errors.Is(err, ErrPasswordHasherBusy) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		return fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}

	user, revokedCount, err := s.repo.ResetPasswordWithToken(ctx, tokenHash, passwordHash, s.now())
	if err != nil {
		if errors.Is(err, ErrTokenInvalid) {
			s.logger.Warn("password reset failed",
				slog.String("event", "auth.password_reset_failed"),
				slog.String("reason", "concurrent_or_expired"),
			)
		}
		return err
	}

	s.logger.Info("password reset completed",
		slog.String("event", "auth.password_reset_completed"),
		slog.String("user_id", user.ID),
		slog.String("email_digest", HashEmailDigest(user.Email)),
	)
	s.logger.Info("all user sessions revoked",
		slog.String("event", "auth.sessions_revoked"),
		slog.String("user_id", user.ID),
		slog.String("reason", "password_reset"),
		slog.Int64("revoked_count", revokedCount),
	)

	if msg, mErr := mail.RenderPasswordChangedEmail(locale, user.Name); mErr == nil {
		msg.To = user.Email
		s.dispatchEmailAsync(ctx, msg, user.ID, "password_changed")
	}
	return nil
}

func (s *Service) buildActionURL(path, rawToken string) string {
	base := s.mailBaseURL
	if base == "" {
		base = "http://localhost:5173"
	}
	return fmt.Sprintf("%s%s?token=%s", base, path, url.QueryEscape(rawToken))
}

func (s *Service) dispatchEmailAsync(ctx context.Context, msg mail.Message, userID, purpose string) {
	if s.mailer == nil {
		return
	}
	bgCtx := context.WithoutCancel(ctx)
	s.mailWG.Add(1)
	go func() {
		defer s.mailWG.Done()
		select {
		case s.mailSem <- struct{}{}:
			defer func() { <-s.mailSem }()
		case <-time.After(5 * time.Second):
			s.logger.Warn("email dispatch dropped: concurrency limit saturated",
				slog.String("event", "auth.email_dispatch_failed"),
				slog.String("user_id", userID),
				slog.String("purpose", purpose),
			)
			return
		}

		backoffs := []time.Duration{200 * time.Millisecond, 600 * time.Millisecond}
		var lastErr error
		for attempt := 1; attempt <= 3; attempt++ {
			attemptCtx, cancel := context.WithTimeout(bgCtx, 10*time.Second)
			lastErr = s.mailer.Send(attemptCtx, msg)
			cancel()
			if lastErr == nil {
				s.logger.Info("transactional email dispatched",
					slog.String("event", "auth.email_dispatched"),
					slog.String("user_id", userID),
					slog.String("purpose", purpose),
					slog.Int("attempt", attempt),
				)
				return
			}
			if attempt <= len(backoffs) {
				time.Sleep(backoffs[attempt-1])
			}
		}
		s.logger.Error("transactional email failed after retries",
			slog.String("event", "auth.email_dispatch_failed"),
			slog.String("user_id", userID),
			slog.String("purpose", purpose),
			slog.String("error", lastErr.Error()),
		)
	}()
}

func formatDurationLabel(d time.Duration, locale string) string {
	loc := mail.NormalizeLocale(locale)
	hours := int(d.Round(time.Hour).Hours())
	if hours >= 1 {
		switch loc {
		case "fr":
			if hours == 1 {
				return "1 heure"
			}
			return fmt.Sprintf("%d heures", hours)
		case "ar":
			if hours == 1 {
				return "ساعة واحدة"
			}
			if hours == 24 {
				return "24 ساعة"
			}
			return fmt.Sprintf("%d ساعات", hours)
		default:
			if hours == 1 {
				return "1 hour"
			}
			return fmt.Sprintf("%d hours", hours)
		}
	}
	mins := int(d.Round(time.Minute).Minutes())
	if mins < 1 {
		mins = 1
	}
	switch loc {
	case "fr":
		return fmt.Sprintf("%d minutes", mins)
	case "ar":
		return fmt.Sprintf("%d دقيقة", mins)
	default:
		return fmt.Sprintf("%d minutes", mins)
	}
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
