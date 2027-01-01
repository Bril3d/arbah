package identity

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const pgUniqueViolation = "23505"

// StoreMembership represents a verified user membership in a store and tenant.
type StoreMembership struct {
	ID        string
	TenantID  string
	StoreID   string
	UserID    string
	Role      Role
	CreatedAt time.Time
}

// UserStoreSummary represents minimal workspace metadata for a store a user belongs to.
type UserStoreSummary struct {
	ID           string    `json:"id"`
	TenantID     string    `json:"tenant_id"`
	TenantName   string    `json:"tenant_name"`
	TenantSlug   string    `json:"tenant_slug"`
	TenantStatus string    `json:"tenant_status"`
	Name         string    `json:"name"`
	Slug         string    `json:"slug"`
	Status       string    `json:"status"`
	CurrencyCode string    `json:"currency_code"`
	TimeZone     string    `json:"time_zone"`
	Role         Role      `json:"role"`
	CreatedAt    time.Time `json:"created_at"`
}

// Repository defines persistence operations for identity, sessions, lifecycle tokens, and memberships.
type Repository interface {
	CreateUserWithCredential(ctx context.Context, email, name, passwordHash string) (User, error)
	GetUserByID(ctx context.Context, userID string) (User, error)
	GetUserCredentialByEmail(ctx context.Context, email string) (User, string, error)
	RotateSession(ctx context.Context, previousTokenHash, userID, newTokenHash string, now, expiresAt time.Time) (Session, error)
	GetValidSessionAndUser(ctx context.Context, tokenHash string, now time.Time) (Session, User, error)
	TouchSessionActivity(ctx context.Context, sessionID string, now time.Time, minInterval time.Duration) error
	RevokeSessionByID(ctx context.Context, sessionID string, now time.Time) error
	RevokeAllUserSessions(ctx context.Context, userID string, now time.Time) error
	IssueAccountToken(ctx context.Context, userID, purpose, tokenHash string, now, expiresAt time.Time) (AccountToken, error)
	GetLatestAccountTokenTime(ctx context.Context, userID, purpose string) (*time.Time, error)
	CountRecentAccountTokens(ctx context.Context, userID, purpose string, since time.Time) (int, error)
	ConsumeEmailVerificationToken(ctx context.Context, tokenHash string, now time.Time) (User, error)
	HasValidAccountToken(ctx context.Context, tokenHash, purpose string, now time.Time) (bool, error)
	ResetPasswordWithToken(ctx context.Context, tokenHash, newPasswordHash string, now time.Time) (User, int64, error)
	GetStoreMembership(ctx context.Context, userID, storeID string) (StoreMembership, error)
	GetStoreAccessStatus(ctx context.Context, tenantID, storeID string) (tenantStatus, storeStatus string, err error)
	ListUserStores(ctx context.Context, userID string) ([]UserStoreSummary, error)
}

// PostgresRepository implements Repository backed by PostgreSQL via database.DB.
type PostgresRepository struct {
	db *database.DB
}

var _ Repository = (*PostgresRepository)(nil)

// NewPostgresRepository constructs a Repository using db.
func NewPostgresRepository(db *database.DB) (*PostgresRepository, error) {
	if db == nil || db.Pool() == nil {
		return nil, errors.New("identity: database pool must not be nil")
	}
	return &PostgresRepository{db: db}, nil
}

// CreateUserWithCredential atomically inserts a platform user and their Argon2id credential.
func (r *PostgresRepository) CreateUserWithCredential(
	ctx context.Context,
	email, name, passwordHash string,
) (user User, err error) {
	tx, err := r.db.Pool().Begin(ctx)
	if err != nil {
		return User{}, fmt.Errorf("begin create user tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(context.WithoutCancel(ctx))
		}
	}()

	err = tx.QueryRow(ctx, `
		INSERT INTO users (email, name)
		VALUES ($1, $2)
		RETURNING id::text, email, name, email_verified_at, created_at, updated_at
	`, email, name).Scan(&user.ID, &user.Email, &user.Name, &user.EmailVerifiedAt, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation {
			return User{}, ErrEmailAlreadyExists
		}
		return User{}, fmt.Errorf("insert user: %w", err)
	}
	user.EmailVerified = user.EmailVerifiedAt != nil

	if _, err := tx.Exec(ctx, `
		INSERT INTO user_credentials (user_id, password_hash)
		VALUES ($1::uuid, $2)
	`, user.ID, passwordHash); err != nil {
		return User{}, fmt.Errorf("insert user credentials: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return User{}, fmt.Errorf("commit create user tx: %w", err)
	}
	committed = true
	return user, nil
}

// GetUserByID fetches public user fields including email verification state.
func (r *PostgresRepository) GetUserByID(ctx context.Context, userID string) (User, error) {
	var user User
	err := r.db.Pool().QueryRow(ctx, `
		SELECT id::text, email, name, email_verified_at, created_at, updated_at
		FROM users
		WHERE id = $1::uuid
	`, userID).Scan(&user.ID, &user.Email, &user.Name, &user.EmailVerifiedAt, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrUnauthenticated
		}
		return User{}, fmt.Errorf("query user by id: %w", err)
	}
	user.EmailVerified = user.EmailVerifiedAt != nil
	return user, nil
}

// GetUserCredentialByEmail fetches a user and their Argon2id password hash by normalized email.
func (r *PostgresRepository) GetUserCredentialByEmail(ctx context.Context, email string) (User, string, error) {
	var user User
	var passwordHash string

	err := r.db.Pool().QueryRow(ctx, `
		SELECT u.id::text, u.email, u.name, u.email_verified_at, u.created_at, u.updated_at, c.password_hash
		FROM users u
		JOIN user_credentials c ON c.user_id = u.id
		WHERE u.email = $1
	`, email).Scan(&user.ID, &user.Email, &user.Name, &user.EmailVerifiedAt, &user.CreatedAt, &user.UpdatedAt, &passwordHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, "", ErrInvalidCredentials
		}
		return User{}, "", fmt.Errorf("query user credentials: %w", err)
	}
	user.EmailVerified = user.EmailVerifiedAt != nil

	return user, passwordHash, nil
}

// RotateSession revokes any previous session matching previousTokenHash and creates a new session atomically.
func (r *PostgresRepository) RotateSession(
	ctx context.Context,
	previousTokenHash, userID, newTokenHash string,
	now, expiresAt time.Time,
) (Session, error) {
	tx, err := r.db.Pool().Begin(ctx)
	if err != nil {
		return Session{}, fmt.Errorf("begin rotate session tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(context.WithoutCancel(ctx))
		}
	}()

	if previousTokenHash != "" {
		if _, err := tx.Exec(ctx, `
			UPDATE sessions
			SET revoked_at = $2
			WHERE token_hash = $1 AND revoked_at IS NULL
		`, previousTokenHash, now); err != nil {
			return Session{}, fmt.Errorf("revoke previous session: %w", err)
		}
	}

	var sess Session
	err = tx.QueryRow(ctx, `
		INSERT INTO sessions (user_id, token_hash, expires_at, created_at, last_activity_at)
		VALUES ($1::uuid, $2, $3, $4, $4)
		RETURNING id::text, user_id::text, expires_at, created_at, last_activity_at, revoked_at
	`, userID, newTokenHash, expiresAt, now).Scan(
		&sess.ID,
		&sess.UserID,
		&sess.ExpiresAt,
		&sess.CreatedAt,
		&sess.LastActivityAt,
		&sess.RevokedAt,
	)
	if err != nil {
		return Session{}, fmt.Errorf("insert session: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return Session{}, fmt.Errorf("commit rotate session tx: %w", err)
	}
	committed = true
	return sess, nil
}

// GetValidSessionAndUser returns an active, non-expired, non-revoked session and its user.
func (r *PostgresRepository) GetValidSessionAndUser(
	ctx context.Context,
	tokenHash string,
	now time.Time,
) (Session, User, error) {
	var sess Session
	var user User

	err := r.db.Pool().QueryRow(ctx, `
		SELECT
			s.id::text, s.user_id::text, s.expires_at, s.created_at, s.last_activity_at, s.revoked_at,
			u.id::text, u.email, u.name, u.email_verified_at, u.created_at, u.updated_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1
		  AND s.revoked_at IS NULL
		  AND s.expires_at > $2
	`, tokenHash, now).Scan(
		&sess.ID, &sess.UserID, &sess.ExpiresAt, &sess.CreatedAt, &sess.LastActivityAt, &sess.RevokedAt,
		&user.ID, &user.Email, &user.Name, &user.EmailVerifiedAt, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Session{}, User{}, ErrUnauthenticated
		}
		return Session{}, User{}, fmt.Errorf("query session: %w", err)
	}
	user.EmailVerified = user.EmailVerifiedAt != nil

	return sess, user, nil
}

// TouchSessionActivity updates last_activity_at only when the existing timestamp is older than minInterval.
func (r *PostgresRepository) TouchSessionActivity(
	ctx context.Context,
	sessionID string,
	now time.Time,
	minInterval time.Duration,
) error {
	cutoff := now.Add(-minInterval)
	if _, err := r.db.Pool().Exec(ctx, `
		UPDATE sessions
		SET last_activity_at = $2
		WHERE id = $1::uuid
		  AND revoked_at IS NULL
		  AND last_activity_at <= $3
	`, sessionID, now, cutoff); err != nil {
		return fmt.Errorf("update session activity: %w", err)
	}
	return nil
}

// RevokeSessionByID marks a single session revoked.
func (r *PostgresRepository) RevokeSessionByID(ctx context.Context, sessionID string, now time.Time) error {
	if _, err := r.db.Pool().Exec(ctx, `
		UPDATE sessions
		SET revoked_at = $2
		WHERE id = $1::uuid AND revoked_at IS NULL
	`, sessionID, now); err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	return nil
}

// RevokeAllUserSessions marks all active sessions belonging to userID revoked.
func (r *PostgresRepository) RevokeAllUserSessions(ctx context.Context, userID string, now time.Time) error {
	if _, err := r.db.Pool().Exec(ctx, `
		UPDATE sessions
		SET revoked_at = $2
		WHERE user_id = $1::uuid AND revoked_at IS NULL
	`, userID, now); err != nil {
		return fmt.Errorf("revoke user sessions: %w", err)
	}
	return nil
}

// IssueAccountToken atomically revokes prior unconsumed tokens for (userID, purpose)
// and inserts the new hashed token.
func (r *PostgresRepository) IssueAccountToken(
	ctx context.Context,
	userID, purpose, tokenHash string,
	now, expiresAt time.Time,
) (AccountToken, error) {
	tx, err := r.db.Pool().Begin(ctx)
	if err != nil {
		return AccountToken{}, fmt.Errorf("begin issue account token tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(context.WithoutCancel(ctx))
		}
	}()

	if _, err := tx.Exec(ctx, `
		UPDATE account_tokens
		SET revoked_at = $3
		WHERE user_id = $1::uuid
		  AND purpose = $2
		  AND consumed_at IS NULL
		  AND revoked_at IS NULL
	`, userID, purpose, now); err != nil {
		return AccountToken{}, fmt.Errorf("revoke prior account tokens: %w", err)
	}

	var tok AccountToken
	err = tx.QueryRow(ctx, `
		INSERT INTO account_tokens (user_id, purpose, token_hash, expires_at, created_at)
		VALUES ($1::uuid, $2, $3, $4, $5)
		RETURNING id::text, user_id::text, purpose, token_hash, expires_at, consumed_at, revoked_at, created_at
	`, userID, purpose, tokenHash, expiresAt, now).Scan(
		&tok.ID, &tok.UserID, &tok.Purpose, &tok.TokenHash,
		&tok.ExpiresAt, &tok.ConsumedAt, &tok.RevokedAt, &tok.CreatedAt,
	)
	if err != nil {
		return AccountToken{}, fmt.Errorf("insert account token: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return AccountToken{}, fmt.Errorf("commit issue account token tx: %w", err)
	}
	committed = true
	return tok, nil
}

// GetLatestAccountTokenTime returns the most recent created_at timestamp for (userID, purpose).
func (r *PostgresRepository) GetLatestAccountTokenTime(
	ctx context.Context,
	userID, purpose string,
) (*time.Time, error) {
	var ts *time.Time
	err := r.db.Pool().QueryRow(ctx, `
		SELECT created_at
		FROM account_tokens
		WHERE user_id = $1::uuid AND purpose = $2
		ORDER BY created_at DESC
		LIMIT 1
	`, userID, purpose).Scan(&ts)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("query latest account token time: %w", err)
	}
	return ts, nil
}

// CountRecentAccountTokens counts tokens issued for (userID, purpose) on or after since.
func (r *PostgresRepository) CountRecentAccountTokens(
	ctx context.Context,
	userID, purpose string,
	since time.Time,
) (int, error) {
	var count int
	if err := r.db.Pool().QueryRow(ctx, `
		SELECT COUNT(*)
		FROM account_tokens
		WHERE user_id = $1::uuid AND purpose = $2 AND created_at >= $3
	`, userID, purpose, since).Scan(&count); err != nil {
		return 0, fmt.Errorf("count recent account tokens: %w", err)
	}
	return count, nil
}

// ConsumeEmailVerificationToken atomically consumes an active email_verification token,
// revokes any other pending verification tokens for that user, and sets users.email_verified_at.
func (r *PostgresRepository) ConsumeEmailVerificationToken(
	ctx context.Context,
	tokenHash string,
	now time.Time,
) (User, error) {
	tx, err := r.db.Pool().Begin(ctx)
	if err != nil {
		return User{}, fmt.Errorf("begin verify email tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(context.WithoutCancel(ctx))
		}
	}()

	var userID string
	err = tx.QueryRow(ctx, `
		UPDATE account_tokens
		SET consumed_at = $2
		WHERE token_hash = $1
		  AND purpose = $3
		  AND consumed_at IS NULL
		  AND revoked_at IS NULL
		  AND expires_at > $2
		RETURNING user_id::text
	`, tokenHash, now, TokenPurposeEmailVerification).Scan(&userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrTokenInvalid
		}
		return User{}, fmt.Errorf("consume verification token: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE account_tokens
		SET revoked_at = $2
		WHERE user_id = $1::uuid
		  AND purpose = $3
		  AND consumed_at IS NULL
		  AND revoked_at IS NULL
	`, userID, now, TokenPurposeEmailVerification); err != nil {
		return User{}, fmt.Errorf("revoke remaining verification tokens: %w", err)
	}

	var user User
	err = tx.QueryRow(ctx, `
		UPDATE users
		SET email_verified_at = COALESCE(email_verified_at, $2),
		    updated_at = $2
		WHERE id = $1::uuid
		RETURNING id::text, email, name, email_verified_at, created_at, updated_at
	`, userID, now).Scan(&user.ID, &user.Email, &user.Name, &user.EmailVerifiedAt, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		return User{}, fmt.Errorf("mark user verified: %w", err)
	}
	user.EmailVerified = user.EmailVerifiedAt != nil

	if err := tx.Commit(ctx); err != nil {
		return User{}, fmt.Errorf("commit verify email tx: %w", err)
	}
	committed = true
	return user, nil
}

// HasValidAccountToken performs a read-only check for an active, unconsumed, unrevoked,
// unexpired token matching tokenHash and purpose.
func (r *PostgresRepository) HasValidAccountToken(
	ctx context.Context,
	tokenHash, purpose string,
	now time.Time,
) (bool, error) {
	var exists int
	err := r.db.Pool().QueryRow(ctx, `
		SELECT 1
		FROM account_tokens
		WHERE token_hash = $1
		  AND purpose = $2
		  AND consumed_at IS NULL
		  AND revoked_at IS NULL
		  AND expires_at > $3
		LIMIT 1
	`, tokenHash, purpose, now).Scan(&exists)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("check account token validity: %w", err)
	}
	return true, nil
}

// ResetPasswordWithToken atomically consumes a valid password_reset token, updates the user's
// password hash, revokes any other pending reset tokens, and authoritatively revokes all active
// sessions for that user in PostgreSQL.
func (r *PostgresRepository) ResetPasswordWithToken(
	ctx context.Context,
	tokenHash, newPasswordHash string,
	now time.Time,
) (User, int64, error) {
	tx, err := r.db.Pool().Begin(ctx)
	if err != nil {
		return User{}, 0, fmt.Errorf("begin password reset tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(context.WithoutCancel(ctx))
		}
	}()

	var userID string
	err = tx.QueryRow(ctx, `
		UPDATE account_tokens
		SET consumed_at = $2
		WHERE token_hash = $1
		  AND purpose = $3
		  AND consumed_at IS NULL
		  AND revoked_at IS NULL
		  AND expires_at > $2
		RETURNING user_id::text
	`, tokenHash, now, TokenPurposePasswordReset).Scan(&userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, 0, ErrTokenInvalid
		}
		return User{}, 0, fmt.Errorf("consume reset token: %w", err)
	}

	credTag, err := tx.Exec(ctx, `
		UPDATE user_credentials
		SET password_hash = $2,
		    updated_at = $3
		WHERE user_id = $1::uuid
	`, userID, newPasswordHash, now)
	if err != nil {
		return User{}, 0, fmt.Errorf("update user credential: %w", err)
	}
	if credTag.RowsAffected() != 1 {
		return User{}, 0, ErrTokenInvalid
	}

	if _, err := tx.Exec(ctx, `
		UPDATE account_tokens
		SET revoked_at = $2
		WHERE user_id = $1::uuid
		  AND purpose = $3
		  AND consumed_at IS NULL
		  AND revoked_at IS NULL
	`, userID, now, TokenPurposePasswordReset); err != nil {
		return User{}, 0, fmt.Errorf("revoke remaining reset tokens: %w", err)
	}

	sessTag, err := tx.Exec(ctx, `
		UPDATE sessions
		SET revoked_at = $2
		WHERE user_id = $1::uuid
		  AND revoked_at IS NULL
	`, userID, now)
	if err != nil {
		return User{}, 0, fmt.Errorf("revoke user sessions on reset: %w", err)
	}

	var user User
	err = tx.QueryRow(ctx, `
		SELECT id::text, email, name, email_verified_at, created_at, updated_at
		FROM users
		WHERE id = $1::uuid
	`, userID).Scan(&user.ID, &user.Email, &user.Name, &user.EmailVerifiedAt, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		return User{}, 0, fmt.Errorf("fetch user after password reset: %w", err)
	}
	user.EmailVerified = user.EmailVerifiedAt != nil

	if err := tx.Commit(ctx); err != nil {
		return User{}, 0, fmt.Errorf("commit password reset tx: %w", err)
	}
	committed = true
	return user, sessTag.RowsAffected(), nil
}

// GetStoreMembership looks up an authenticated user's membership in storeID inside a transaction
// where only app.current_user_id is set (using store_memberships_self_lookup RLS policy).
func (r *PostgresRepository) GetStoreMembership(
	ctx context.Context,
	userID, storeID string,
) (StoreMembership, error) {
	var m StoreMembership
	var rawRole string

	err := r.db.WithAuthUserTx(ctx, userID, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT id::text, tenant_id::text, store_id::text, user_id::text, role, created_at
			FROM store_memberships
			WHERE store_id = $1::uuid AND user_id = $2::uuid
		`, storeID, userID).Scan(&m.ID, &m.TenantID, &m.StoreID, &m.UserID, &rawRole, &m.CreatedAt)
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return StoreMembership{}, ErrForbidden
		}
		return StoreMembership{}, fmt.Errorf("query store membership: %w", err)
	}

	role, err := ParseRole(rawRole)
	if err != nil {
		return StoreMembership{}, fmt.Errorf("parse membership role: %w", err)
	}
	m.Role = role
	return m, nil
}

// GetStoreAccessStatus returns the live tenant and store status via the narrowly scoped
// public.get_store_access_status SECURITY DEFINER helper (AUD-005).
func (r *PostgresRepository) GetStoreAccessStatus(ctx context.Context, tenantID, storeID string) (string, string, error) {
	var tenantStatus, storeStatus string
	err := r.db.Pool().QueryRow(ctx, `
		SELECT tenant_status, store_status
		FROM public.get_store_access_status($1::uuid, $2::uuid)
	`, tenantID, storeID).Scan(&tenantStatus, &storeStatus)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", ErrForbidden
		}
		return "", "", fmt.Errorf("query store access status: %w", err)
	}
	return tenantStatus, storeStatus, nil
}

// ListUserStores returns all stores across tenants where userID holds a verified membership
// using the narrowly scoped public.list_user_stores SECURITY DEFINER function.
func (r *PostgresRepository) ListUserStores(ctx context.Context, userID string) ([]UserStoreSummary, error) {
	rows, err := r.db.Pool().Query(ctx, `
		SELECT
			store_id::text,
			tenant_id::text,
			tenant_name,
			tenant_slug,
			store_name,
			store_slug,
			store_status,
			tenant_status,
			currency_code,
			time_zone,
			role,
			created_at
		FROM public.list_user_stores($1::uuid)
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("query user stores: %w", err)
	}
	defer rows.Close()

	stores := make([]UserStoreSummary, 0)
	for rows.Next() {
		var s UserStoreSummary
		var rawRole string
		var currency string
		if err := rows.Scan(
			&s.ID,
			&s.TenantID,
			&s.TenantName,
			&s.TenantSlug,
			&s.Name,
			&s.Slug,
			&s.Status,
			&s.TenantStatus,
			&currency,
			&s.TimeZone,
			&rawRole,
			&s.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan user store: %w", err)
		}
		role, err := ParseRole(rawRole)
		if err != nil {
			return nil, fmt.Errorf("parse user store role: %w", err)
		}
		s.CurrencyCode = strings.TrimSpace(currency)
		s.Role = role
		stores = append(stores, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate user stores: %w", err)
	}
	return stores, nil
}
