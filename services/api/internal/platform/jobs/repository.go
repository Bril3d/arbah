package jobs

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
)

// Repository defines durable background job persistence operations.
type Repository interface {
	EnqueueTx(ctx context.Context, tx pgx.Tx, input EnqueueInput) (jobID string, inserted bool, err error)
	Enqueue(ctx context.Context, input EnqueueInput) (jobID string, inserted bool, err error)
	ClaimNext(ctx context.Context, workerID string, lease time.Duration, jobTypes []string) (Job, bool, error)
	RecoverExpired(ctx context.Context, limit int) (int, error)
	Complete(ctx context.Context, jobID, workerID string) (bool, error)
	Fail(ctx context.Context, jobID, workerID, errMsg string, retryable bool, retryAfter time.Duration) (string, error)
	Metrics(ctx context.Context) (QueueMetrics, error)
}

// PostgresRepository implements Repository using PostgreSQL RLS for tenant-scoped enqueue
// and narrow SECURITY DEFINER functions strictly for cross-tenant queue mechanics.
type PostgresRepository struct {
	db *database.DB
}

// NewPostgresRepository constructs a PostgresRepository.
func NewPostgresRepository(db *database.DB) (*PostgresRepository, error) {
	if db == nil || db.Pool() == nil {
		return nil, errors.New("jobs: database must not be nil")
	}
	return &PostgresRepository{db: db}, nil
}

// EnqueueTx inserts a durable job inside an existing tenant-scoped PostgreSQL transaction.
// When an active or completed job already exists with the same (job_type, idempotency_key),
// insertion is skipped and inserted=false is returned without aborting the transaction.
func (r *PostgresRepository) EnqueueTx(ctx context.Context, tx pgx.Tx, input EnqueueInput) (string, bool, error) {
	jobType := strings.TrimSpace(input.Type)
	if jobType == "" || len(jobType) > maxJobTypeLength {
		return "", false, fmt.Errorf("%w: invalid job_type", ErrInvalidJob)
	}
	if strings.TrimSpace(input.TenantID) == "" || strings.TrimSpace(input.StoreID) == "" {
		return "", false, fmt.Errorf("%w: tenant_id and store_id are required", ErrInvalidJob)
	}
	payloadBytes, err := marshalAndValidatePayload(input.Payload)
	if err != nil {
		return "", false, err
	}
	maxAttempts := input.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = defaultMaxAttempts
	}
	if maxAttempts > maxAllowedAttempts {
		maxAttempts = maxAllowedAttempts
	}
	runAt := input.RunAt
	if runAt.IsZero() {
		runAt = time.Now().UTC()
	}
	var idempPtr *string
	if k := strings.TrimSpace(input.IdempotencyKey); k != "" {
		if len(k) > maxIdempotencyKeyLen {
			return "", false, fmt.Errorf("%w: idempotency_key too long", ErrInvalidJob)
		}
		idempPtr = &k
	}

	var id string
	err = tx.QueryRow(ctx, `
		INSERT INTO public.background_jobs (
			tenant_id, store_id, job_type, payload, priority, max_attempts, run_at, idempotency_key
		)
		VALUES ($1::uuid, $2::uuid, $3, $4::jsonb, $5, $6, $7, $8)
		ON CONFLICT (job_type, idempotency_key)
			WHERE idempotency_key IS NOT NULL AND status IN ('pending', 'processing', 'completed')
		DO NOTHING
		RETURNING id::text`,
		input.TenantID, input.StoreID, jobType, payloadBytes, input.Priority, maxAttempts, runAt.UTC(), idempPtr,
	).Scan(&id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("jobs: enqueue %q: %w", jobType, err)
	}
	return id, true, nil
}

// Enqueue opens a tenant-scoped transaction and inserts a durable job.
func (r *PostgresRepository) Enqueue(ctx context.Context, input EnqueueInput) (string, bool, error) {
	var id string
	var inserted bool
	err := r.db.WithTenantTx(ctx, database.TenantContext{
		TenantID: input.TenantID,
		StoreID:  input.StoreID,
	}, func(ctx context.Context, tx pgx.Tx) error {
		var txErr error
		id, inserted, txErr = r.EnqueueTx(ctx, tx, input)
		return txErr
	})
	if err != nil {
		return "", false, err
	}
	return id, inserted, nil
}

// ClaimNext atomically leases one highest-priority due job via claim_next_background_job.
func (r *PostgresRepository) ClaimNext(ctx context.Context, workerID string, lease time.Duration, jobTypes []string) (Job, bool, error) {
	var j Job
	var payload []byte
	err := r.db.Pool().QueryRow(ctx, `
		SELECT id::text, tenant_id::text, store_id::text, job_type, payload,
		       priority, attempt_count, max_attempts, run_at, created_at, started_at
		FROM public.claim_next_background_job($1, $2::interval, $3::text[])`,
		workerID, formatInterval(lease), jobTypes,
	).Scan(
		&j.ID, &j.TenantID, &j.StoreID, &j.Type, &payload,
		&j.Priority, &j.AttemptCount, &j.MaxAttempts, &j.RunAt, &j.CreatedAt, &j.StartedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Job{}, false, nil
		}
		return Job{}, false, fmt.Errorf("jobs: claim next: %w", err)
	}
	j.Payload = payload
	return j, true, nil
}

// RecoverExpired reschedules or dead-letters abandoned jobs whose lease expired.
func (r *PostgresRepository) RecoverExpired(ctx context.Context, limit int) (int, error) {
	var count int
	err := r.db.Pool().QueryRow(ctx, `SELECT public.recover_expired_background_jobs($1)`, limit).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("jobs: recover expired: %w", err)
	}
	return count, nil
}

// Complete marks a leased job completed if still owned by workerID.
func (r *PostgresRepository) Complete(ctx context.Context, jobID, workerID string) (bool, error) {
	var ok bool
	err := r.db.Pool().QueryRow(ctx, `SELECT public.complete_background_job($1::uuid, $2)`, jobID, workerID).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("jobs: complete %s: %w", jobID, err)
	}
	return ok, nil
}

// Fail records failure, scheduling retry with retryAfter when retryable and attempts remain.
func (r *PostgresRepository) Fail(ctx context.Context, jobID, workerID, errMsg string, retryable bool, retryAfter time.Duration) (string, error) {
	var status string
	err := r.db.Pool().QueryRow(ctx, `
		SELECT public.fail_background_job($1::uuid, $2, $3, $4, $5::interval)`,
		jobID, workerID, truncateSafeError(errMsg), retryable, formatInterval(retryAfter),
	).Scan(&status)
	if err != nil {
		return "", fmt.Errorf("jobs: fail %s: %w", jobID, err)
	}
	return status, nil
}

// Metrics returns aggregate job counts across statuses without tenant identifiers.
func (r *PostgresRepository) Metrics(ctx context.Context) (QueueMetrics, error) {
	var out QueueMetrics
	rows, err := r.db.Pool().Query(ctx, `SELECT status, job_count FROM public.get_background_job_metrics()`)
	if err != nil {
		return QueueMetrics{}, fmt.Errorf("jobs: metrics: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var status string
		var cnt int64
		if err := rows.Scan(&status, &cnt); err != nil {
			return QueueMetrics{}, err
		}
		switch status {
		case StatusPending:
			out.Pending = cnt
		case StatusProcessing:
			out.Processing = cnt
		case StatusFailed:
			out.Failed = cnt
		case StatusDeadLetter:
			out.DeadLetter = cnt
		}
	}
	return out, rows.Err()
}

func formatInterval(d time.Duration) string {
	secs := int64(d / time.Second)
	if secs < 1 {
		secs = 1
	}
	return fmt.Sprintf("%d seconds", secs)
}

func truncateSafeError(msg string) string {
	cleaned := strings.TrimSpace(msg)
	if len(cleaned) > 500 {
		return cleaned[:500]
	}
	return cleaned
}
