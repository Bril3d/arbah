package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// WorkerConfig configures concurrency, polling, leases, recovery, and graceful shutdown.
type WorkerConfig struct {
	WorkerID       string
	Concurrency    int
	PollInterval   time.Duration
	LeaseDuration  time.Duration
	RecoveryPeriod time.Duration
	JobTimeout     time.Duration
	Backoff        func(attempt int) time.Duration
	Observer       MetricsObserver
	Logger         *slog.Logger
}

// Worker polls PostgreSQL for durable background jobs, dispatches typed handlers with
// bounded concurrency, recovers expired leases, isolates panics, and shuts down cleanly.
type Worker struct {
	repo     Repository
	cfg      WorkerConfig
	handlers map[string]Handler
	jobTypes []string
	running  atomic.Bool
	wg       sync.WaitGroup
}

// NewWorker constructs a Worker with validated defaults.
func NewWorker(repo Repository, cfg WorkerConfig) (*Worker, error) {
	if repo == nil {
		return nil, errors.New("jobs: repository must not be nil")
	}
	if cfg.WorkerID == "" {
		host, _ := os.Hostname()
		if host == "" {
			host = "worker"
		}
		cfg.WorkerID = fmt.Sprintf("%s-%d", host, os.Getpid())
	}
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = 2
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 500 * time.Millisecond
	}
	if cfg.LeaseDuration <= 0 {
		cfg.LeaseDuration = 2 * time.Minute
	}
	if cfg.RecoveryPeriod <= 0 {
		cfg.RecoveryPeriod = 30 * time.Second
	}
	if cfg.JobTimeout <= 0 {
		// Finish jobs safely before their lease expires.
		cfg.JobTimeout = cfg.LeaseDuration - 10*time.Second
		if cfg.JobTimeout < 10*time.Second {
			cfg.JobTimeout = cfg.LeaseDuration
		}
	}
	if cfg.Backoff == nil {
		cfg.Backoff = BackoffDuration
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}

	return &Worker{
		repo:     repo,
		cfg:      cfg,
		handlers: make(map[string]Handler),
	}, nil
}

// Register binds an idempotent handler to jobType before Run is called.
func (w *Worker) Register(jobType string, handler Handler) error {
	if jobType == "" {
		return fmt.Errorf("%w: job type must not be empty", ErrInvalidJob)
	}
	if handler == nil {
		return fmt.Errorf("%w: handler for %q must not be nil", ErrInvalidJob, jobType)
	}
	if _, exists := w.handlers[jobType]; exists {
		return fmt.Errorf("%w: duplicate handler for %q", ErrInvalidJob, jobType)
	}
	w.handlers[jobType] = handler
	w.jobTypes = append(w.jobTypes, jobType)
	sort.Strings(w.jobTypes)
	return nil
}

// IsRunning reports whether the worker loops are active.
func (w *Worker) IsRunning() bool {
	return w.running.Load()
}

// Run executes the recovery loop and bounded worker goroutines until ctx is cancelled,
// waiting for active jobs to finish cleanly.
func (w *Worker) Run(ctx context.Context) error {
	if len(w.handlers) == 0 {
		return errors.New("jobs: no handlers registered")
	}

	w.running.Store(true)
	if w.cfg.Observer != nil {
		w.cfg.Observer.SetWorkerUp(true)
	}
	defer func() {
		w.running.Store(false)
		if w.cfg.Observer != nil {
			w.cfg.Observer.SetWorkerUp(false)
		}
	}()

	// Perform an immediate expired-lease sweep on startup to recover jobs left by crashes.
	w.recoverOnce(ctx)

	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		w.recoveryLoop(ctx)
	}()

	for i := 0; i < w.cfg.Concurrency; i++ {
		workerID := fmt.Sprintf("%s-%d", w.cfg.WorkerID, i+1)
		w.wg.Add(1)
		go func(id string) {
			defer w.wg.Done()
			w.pollLoop(ctx, id)
		}(workerID)
	}

	w.wg.Wait()
	return nil
}

// RunOnce claims and executes at most one due job. Useful for deterministic integration tests.
func (w *Worker) RunOnce(ctx context.Context) (bool, error) {
	job, claimed, err := w.repo.ClaimNext(ctx, w.cfg.WorkerID, w.cfg.LeaseDuration, w.jobTypes)
	if err != nil || !claimed {
		return false, err
	}
	w.executeJob(ctx, w.cfg.WorkerID, job)
	return true, nil
}

func (w *Worker) recoveryLoop(ctx context.Context) {
	ticker := time.NewTicker(w.cfg.RecoveryPeriod)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.recoverOnce(ctx)
		}
	}
}

func (w *Worker) recoverOnce(ctx context.Context) {
	recCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	n, err := w.repo.RecoverExpired(recCtx, 100)
	if err != nil {
		if ctx.Err() == nil {
			w.cfg.Logger.Error("failed to recover expired background jobs", slog.String("error", err.Error()))
		}
		return
	}
	if n > 0 {
		w.cfg.Logger.Warn("recovered expired background jobs", slog.Int("count", n))
	}
}

func (w *Worker) pollLoop(ctx context.Context, workerID string) {
	for {
		if ctx.Err() != nil {
			return
		}
		job, claimed, err := w.repo.ClaimNext(ctx, workerID, w.cfg.LeaseDuration, w.jobTypes)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			w.cfg.Logger.Error("failed to claim background job", slog.String("worker_id", workerID), slog.String("error", err.Error()))
			sleepWithContext(ctx, w.cfg.PollInterval)
			continue
		}
		if !claimed {
			sleepWithContext(ctx, w.cfg.PollInterval)
			continue
		}
		w.executeJob(ctx, workerID, job)
	}
}

func (w *Worker) executeJob(parentCtx context.Context, workerID string, job Job) {
	start := time.Now()
	waitDur := time.Duration(0)
	if !job.CreatedAt.IsZero() && !job.StartedAt.IsZero() && job.StartedAt.After(job.CreatedAt) {
		waitDur = job.StartedAt.Sub(job.CreatedAt)
	}

	handler, ok := w.handlers[job.Type]
	if !ok {
		w.failJob(parentCtx, workerID, job, fmt.Errorf("no handler registered for job type %q", job.Type), false, start, waitDur, "failed")
		return
	}

	// Keep active jobs alive briefly during graceful shutdown (up to JobTimeout).
	execCtx, cancel := context.WithTimeout(context.WithoutCancel(parentCtx), w.cfg.JobTimeout)
	defer cancel()

	var (
		err      error
		panicked bool
	)
	func() {
		defer func() {
			if r := recover(); r != nil {
				panicked = true
				err = fmt.Errorf("handler panic: %v", r)
			}
		}()
		err = handler(execCtx, job)
	}()

	if err == nil {
		doneCtx, doneCancel := context.WithTimeout(context.Background(), 5*time.Second)
		completed, compErr := w.repo.Complete(doneCtx, job.ID, workerID)
		doneCancel()
		if compErr != nil {
			w.cfg.Logger.Error("failed to mark background job completed",
				slog.String("job_id", job.ID),
				slog.String("job_type", job.Type),
				slog.String("error", compErr.Error()),
			)
			if w.cfg.Observer != nil {
				w.cfg.Observer.ObserveJobProcessed(job.Type, "complete_error", time.Since(start), waitDur)
			}
			return
		}
		if !completed {
			w.cfg.Logger.Warn("background job lease lost before completion",
				slog.String("job_id", job.ID),
				slog.String("job_type", job.Type),
				slog.String("worker_id", workerID),
				slog.Int("attempt", job.AttemptCount),
			)
			if w.cfg.Observer != nil {
				w.cfg.Observer.ObserveJobProcessed(job.Type, "lease_lost", time.Since(start), waitDur)
			}
			return
		}
		if w.cfg.Observer != nil {
			w.cfg.Observer.ObserveJobProcessed(job.Type, "completed", time.Since(start), waitDur)
		}
		w.cfg.Logger.Info("background job completed",
			slog.String("job_id", job.ID),
			slog.String("job_type", job.Type),
			slog.Int("attempt", job.AttemptCount),
			slog.Duration("duration", time.Since(start)),
		)
		return
	}

	retryable := !errors.Is(err, ErrPermanent)
	outcome := "retried"
	if panicked {
		outcome = "panic"
	} else if !retryable {
		outcome = "failed"
	} else if job.AttemptCount >= job.MaxAttempts {
		outcome = "dead_letter"
	}
	w.failJob(parentCtx, workerID, job, err, retryable, start, waitDur, outcome)
}

func (w *Worker) failJob(_ context.Context, workerID string, job Job, execErr error, retryable bool, start time.Time, waitDur time.Duration, outcome string) {
	retryAfter := w.cfg.Backoff(job.AttemptCount)
	failCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	finalStatus, dbErr := w.repo.Fail(failCtx, job.ID, workerID, execErr.Error(), retryable, retryAfter)
	cancel()
	if dbErr != nil {
		w.cfg.Logger.Error("failed to record background job failure",
			slog.String("job_id", job.ID),
			slog.String("job_type", job.Type),
			slog.String("error", dbErr.Error()),
		)
	}
	if finalStatus == StatusDeadLetter {
		outcome = "dead_letter"
	}
	if w.cfg.Observer != nil {
		w.cfg.Observer.ObserveJobProcessed(job.Type, outcome, time.Since(start), waitDur)
	}
	w.cfg.Logger.Warn("background job failed",
		slog.String("job_id", job.ID),
		slog.String("job_type", job.Type),
		slog.Int("attempt", job.AttemptCount),
		slog.Int("max_attempts", job.MaxAttempts),
		slog.Bool("retryable", retryable),
		slog.String("final_status", finalStatus),
		slog.Duration("retry_after", retryAfter),
		slog.String("error", truncateSafeError(execErr.Error())),
	)
}

func sleepWithContext(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
