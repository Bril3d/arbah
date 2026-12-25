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

// Repository defines persistence operations for identity, sessions, and memberships.
type Repository interface {
	CreateUserWithCredential(ctx context.Context, email, name, passwordHash string) (User, error)
	GetUserCredentialByEmail(ctx context.Context, email string) (User, string, error)
	RotateSession(ctx context.Context, previousTokenHash, userID, newTokenHash string, now, expiresAt time.Time) (Session, error)
	GetValidSessionAndUser(ctx context.Context, tokenHash string, now time.Time) (Session, User, error)
	TouchSessionActivity(ctx context.Context, sessionID string, now time.Time, minInterval time.Duration) error
	RevokeSessionByID(ctx context.Context, sessionID string, now time.Time) error
	RevokeAllUserSessions(ctx context.Context, userID string, now time.Time) error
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
		RETURNING id::text, email, name, created_at, updated_at
	`, email, name).Scan(&user.ID, &user.Email, &user.Name, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation {
			return User{}, ErrEmailAlreadyExists
		}
		return User{}, fmt.Errorf("insert user: %w", err)
	}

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

// GetUserCredentialByEmail fetches a user and their Argon2id password hash by normalized email.
func (r *PostgresRepository) GetUserCredentialByEmail(ctx context.Context, email string) (User, string, error) {
	var user User
	var passwordHash string

	err := r.db.Pool().QueryRow(ctx, `
		SELECT u.id::text, u.email, u.name, u.created_at, u.updated_at, c.password_hash
		FROM users u
		JOIN user_credentials c ON c.user_id = u.id
		WHERE u.email = $1
	`, email).Scan(&user.ID, &user.Email, &user.Name, &user.CreatedAt, &user.UpdatedAt, &passwordHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, "", ErrInvalidCredentials
		}
		return User{}, "", fmt.Errorf("query user credentials: %w", err)
	}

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
			u.id::text, u.email, u.name, u.created_at, u.updated_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1
		  AND s.revoked_at IS NULL
		  AND s.expires_at > $2
	`, tokenHash, now).Scan(
		&sess.ID, &sess.UserID, &sess.ExpiresAt, &sess.CreatedAt, &sess.LastActivityAt, &sess.RevokedAt,
		&user.ID, &user.Email, &user.Name, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Session{}, User{}, ErrUnauthenticated
		}
		return Session{}, User{}, fmt.Errorf("query session: %w", err)
	}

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
