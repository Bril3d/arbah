// Package jobs implements a durable PostgreSQL-backed background job queue
// using FOR UPDATE SKIP LOCKED, leases, exponential backoff retries, dead-letter
// visibility, panic recovery, and strict FORCE RLS execution context per job.
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"
)

const (
	// StatusPending indicates a job is waiting for execution.
	StatusPending = "pending"
	// StatusProcessing indicates a job is currently leased by a worker.
	StatusProcessing = "processing"
	// StatusCompleted indicates a job completed successfully.
	StatusCompleted = "completed"
	// StatusFailed indicates a job failed permanently (non-retryable).
	StatusFailed = "failed"
	// StatusDeadLetter indicates a job exhausted all retry attempts.
	StatusDeadLetter = "dead_letter"
	// StatusCancelled indicates a job was cancelled.
	StatusCancelled = "cancelled"

	defaultMaxAttempts   = 5
	maxAllowedAttempts   = 20
	maxBackoffDuration   = 15 * time.Minute
	baseBackoffDuration  = 5 * time.Second
	maxPayloadSizeBytes  = 65536
	maxJobTypeLength     = 100
	maxIdempotencyKeyLen = 200
)

var (
	// ErrInvalidJob indicates malformed job input or oversized payload.
	ErrInvalidJob = errors.New("jobs: invalid job")
	// ErrPermanent signals that a job failure must not be retried.
	ErrPermanent = errors.New("jobs: permanent failure")
)

// Permanent wraps err so the worker marks the job failed immediately instead of retrying.
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w: %v", ErrPermanent, err)
}

// Job represents one claimed durable background job.
type Job struct {
	ID           string          `json:"id"`
	TenantID     string          `json:"tenant_id"`
	StoreID      string          `json:"store_id"`
	Type         string          `json:"job_type"`
	Payload      json.RawMessage `json:"payload"`
	Priority     int             `json:"priority"`
	AttemptCount int             `json:"attempt_count"`
	MaxAttempts  int             `json:"max_attempts"`
	RunAt        time.Time       `json:"run_at"`
	CreatedAt    time.Time       `json:"created_at"`
	StartedAt    time.Time       `json:"started_at"`
}

// EnqueueInput describes a new tenant/store-scoped durable job to insert inside a transaction.
type EnqueueInput struct {
	TenantID       string
	StoreID        string
	Type           string
	Payload        any
	Priority       int
	MaxAttempts    int
	RunAt          time.Time
	IdempotencyKey string
}

// QueueMetrics holds aggregate counts of jobs by status without tenant identifiers.
type QueueMetrics struct {
	Pending    int64
	Processing int64
	Failed     int64
	DeadLetter int64
}

// Handler executes one idempotent job inside its tenant/store context.
type Handler func(ctx context.Context, job Job) error

// MetricsObserver receives low-cardinality job execution metrics.
type MetricsObserver interface {
	ObserveJobProcessed(jobType, outcome string, execDur, waitDur time.Duration)
	SetWorkerUp(up bool)
}

// BackoffDuration computes exponential backoff with ±20% jitter bounded to maxBackoffDuration.
func BackoffDuration(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	shift := attempt - 1
	if shift > 10 {
		shift = 10
	}
	d := baseBackoffDuration * time.Duration(1<<shift)
	if d > maxBackoffDuration {
		d = maxBackoffDuration
	}
	jitter := 0.8 + rand.Float64()*0.4 // [0.8, 1.2]
	out := time.Duration(float64(d) * jitter)
	if out < time.Second {
		return time.Second
	}
	return out
}

func marshalAndValidatePayload(raw any) ([]byte, error) {
	if raw == nil {
		return []byte("{}"), nil
	}
	if b, ok := raw.(json.RawMessage); ok {
		if len(b) == 0 {
			return []byte("{}"), nil
		}
		if len(b) > maxPayloadSizeBytes {
			return nil, fmt.Errorf("%w: payload exceeds %d bytes", ErrInvalidJob, maxPayloadSizeBytes)
		}
		return b, nil
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: marshal payload: %v", ErrInvalidJob, err)
	}
	if len(encoded) == 0 || encoded[0] != '{' {
		return nil, fmt.Errorf("%w: payload must serialize to a JSON object", ErrInvalidJob)
	}
	if len(encoded) > maxPayloadSizeBytes {
		return nil, fmt.Errorf("%w: payload exceeds %d bytes", ErrInvalidJob, maxPayloadSizeBytes)
	}
	return encoded, nil
}
