package database

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	nilUUID                = "00000000-0000-0000-0000-000000000000"
	defaultRollbackTimeout = 5 * time.Second
	setTenantContextSQL    = `
SELECT
	set_config('app.current_tenant_id', $1, true),
	set_config('app.current_user_id', $2, true),
	set_config('app.current_store_id', $3, true)`
)

// TenantContext carries trusted server-resolved tenant, user, and store identifiers
// applied transaction-locally for PostgreSQL Row-Level Security enforcement.
type TenantContext struct {
	TenantID string
	UserID   string
	StoreID  string
}

// Validate ensures TenantID is a valid non-zero UUID and any provided UserID or StoreID
// are valid non-zero UUIDs.
func (tc TenantContext) Validate() error {
	_, _, _, err := tc.normalized()
	return err
}

func (tc TenantContext) normalized() (tenantID, userID, storeID string, err error) {
	tenantID, ok := normalizeUUID(tc.TenantID)
	if !ok {
		return "", "", "", errors.New("database: valid non-zero tenant ID is required")
	}

	if strings.TrimSpace(tc.UserID) != "" {
		userID, ok = normalizeUUID(tc.UserID)
		if !ok {
			return "", "", "", errors.New("database: user ID must be a valid non-zero UUID")
		}
	}

	if strings.TrimSpace(tc.StoreID) != "" {
		storeID, ok = normalizeUUID(tc.StoreID)
		if !ok {
			return "", "", "", errors.New("database: store ID must be a valid non-zero UUID")
		}
	}

	return tenantID, userID, storeID, nil
}

// WithTenantTx executes fn inside a PostgreSQL transaction configured with transaction-local
// tenant, user, and store settings. It commits on success and rolls back on error or panic so
// pooled connections never retain tenant context across requests.
func (db *DB) WithTenantTx(
	ctx context.Context,
	tc TenantContext,
	fn func(ctx context.Context, tx pgx.Tx) error,
) (err error) {
	if db == nil || db.pool == nil {
		return errors.New("database: connection pool is not initialized")
	}
	if fn == nil {
		return errors.New("database: transaction callback must not be nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	tenantID, userID, storeID, err := tc.normalized()
	if err != nil {
		return err
	}

	tx, err := db.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("database: begin tenant tx: %w", err)
	}

	committed := false
	defer func() {
		if committed {
			return
		}
		rbCtx, rbCancel := context.WithTimeout(context.WithoutCancel(ctx), defaultRollbackTimeout)
		defer rbCancel()

		if rbErr := tx.Rollback(rbCtx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			err = errors.Join(err, fmt.Errorf("database: rollback tenant tx: %w", rbErr))
		}
	}()

	if _, err = tx.Exec(ctx, setTenantContextSQL, tenantID, userID, storeID); err != nil {
		return fmt.Errorf("database: apply tenant context: %w", err)
	}

	if err = fn(ctx, tx); err != nil {
		return err
	}

	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("database: commit tenant tx: %w", err)
	}

	committed = true
	return nil
}

// WithAuthUserTx executes fn inside a transaction where only app.current_user_id is set
// transaction-locally (app.current_tenant_id and app.current_store_id remain empty) for
// pre-tenant user membership verification.
func (db *DB) WithAuthUserTx(
	ctx context.Context,
	userID string,
	fn func(ctx context.Context, tx pgx.Tx) error,
) (err error) {
	if db == nil || db.pool == nil {
		return errors.New("database: connection pool is not initialized")
	}
	if fn == nil {
		return errors.New("database: transaction callback must not be nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	normalizedUserID, ok := normalizeUUID(userID)
	if !ok {
		return errors.New("database: valid non-zero user ID is required")
	}

	tx, err := db.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("database: begin auth user tx: %w", err)
	}

	committed := false
	defer func() {
		if committed {
			return
		}
		rbCtx, rbCancel := context.WithTimeout(context.WithoutCancel(ctx), defaultRollbackTimeout)
		defer rbCancel()

		if rbErr := tx.Rollback(rbCtx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			err = errors.Join(err, fmt.Errorf("database: rollback auth user tx: %w", rbErr))
		}
	}()

	if _, err = tx.Exec(ctx, setTenantContextSQL, "", normalizedUserID, ""); err != nil {
		return fmt.Errorf("database: apply auth user context: %w", err)
	}

	if err = fn(ctx, tx); err != nil {
		return err
	}

	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("database: commit auth user tx: %w", err)
	}

	committed = true
	return nil
}

func normalizeUUID(raw string) (string, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if len(s) != 36 || s == nilUUID {
		return "", false
	}

	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return "", false
			}
		default:
			isDigit := c >= '0' && c <= '9'
			isHexLower := c >= 'a' && c <= 'f'
			if !isDigit && !isHexLower {
				return "", false
			}
		}
	}

	return s, true
}
