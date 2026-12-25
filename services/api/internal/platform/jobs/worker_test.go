package jobs

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

type fakeRepo struct {
	mu          sync.Mutex
	queue       []Job
	completed   []string
	failures    []fakeFailure
	recoverCall int
}

type fakeFailure struct {
	jobID     string
	errMsg    string
	retryable bool
	retryDur  time.Duration
}

func (f *fakeRepo) EnqueueTx(context.Context, pgx.Tx, EnqueueInput) (string, bool, error) {
	return "", false, nil
}
func (f *fakeRepo) Enqueue(context.Context, EnqueueInput) (string, bool, error) {
	return "", false, nil
}
func (f *fakeRepo) ClaimNext(context.Context, string, time.Duration, []string) (Job, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.queue) == 0 {
		return Job{}, false, nil
	}
	j := f.queue[0]
	f.queue = f.queue[1:]
	j.AttemptCount++
	j.StartedAt = time.Now().UTC()
	return j, true, nil
}
func (f *fakeRepo) RecoverExpired(context.Context, int) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.recoverCall++
	return 0, nil
}
func (f *fakeRepo) Complete(_ context.Context, jobID, _ string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.completed = append(f.completed, jobID)
	return true, nil
}
func (f *fakeRepo) Fail(_ context.Context, jobID, _, errMsg string, retryable bool, retryAfter time.Duration) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failures = append(f.failures, fakeFailure{jobID: jobID, errMsg: errMsg, retryable: retryable, retryDur: retryAfter})
	if !retryable {
		return StatusFailed, nil
	}
	return StatusPending, nil
}
func (f *fakeRepo) Metrics(context.Context) (QueueMetrics, error) { return QueueMetrics{}, nil }

func TestWorkerHandlesSuccessPermanentFailureRetryAndPanic(t *testing.T) {
	repo := &fakeRepo{
		queue: []Job{
			{ID: "j-ok", Type: "test.ok", MaxAttempts: 3, CreatedAt: time.Now().Add(-time.Second)},
			{ID: "j-retry", Type: "test.retry", MaxAttempts: 3, CreatedAt: time.Now().Add(-time.Second)},
			{ID: "j-perm", Type: "test.perm", MaxAttempts: 3, CreatedAt: time.Now().Add(-time.Second)},
			{ID: "j-panic", Type: "test.panic", MaxAttempts: 3, CreatedAt: time.Now().Add(-time.Second)},
		},
	}

	w, err := NewWorker(repo, WorkerConfig{
		WorkerID:    "test-w",
		Concurrency: 1,
		Backoff:     func(int) time.Duration { return 2 * time.Second },
	})
	if err != nil {
		t.Fatalf("NewWorker: %v", err)
	}
	_ = w.Register("test.ok", func(context.Context, Job) error { return nil })
	_ = w.Register("test.retry", func(context.Context, Job) error { return errors.New("transient s3 timeout") })
	_ = w.Register("test.perm", func(context.Context, Job) error { return Permanent(errors.New("bad image")) })
	_ = w.Register("test.panic", func(context.Context, Job) error { panic("boom") })

	for i := 0; i < 4; i++ {
		ran, err := w.RunOnce(context.Background())
		if err != nil || !ran {
			t.Fatalf("RunOnce %d: ran=%v err=%v", i, ran, err)
		}
	}

	if len(repo.completed) != 1 || repo.completed[0] != "j-ok" {
		t.Fatalf("expected only j-ok completed, got %+v", repo.completed)
	}
	if len(repo.failures) != 3 {
		t.Fatalf("expected 3 failures recorded, got %d", len(repo.failures))
	}
	if !repo.failures[0].retryable || repo.failures[0].jobID != "j-retry" {
		t.Fatalf("expected j-retry retryable, got %+v", repo.failures[0])
	}
	if repo.failures[1].retryable || repo.failures[1].jobID != "j-perm" {
		t.Fatalf("expected j-perm non-retryable, got %+v", repo.failures[1])
	}
	if !repo.failures[2].retryable || repo.failures[2].jobID != "j-panic" {
		t.Fatalf("expected j-panic isolated and retryable, got %+v", repo.failures[2])
	}
}

func TestBackoffDurationGrowsWithBounds(t *testing.T) {
	b1 := BackoffDuration(1)
	b3 := BackoffDuration(3)
	b20 := BackoffDuration(20)
	if b1 < 4*time.Second || b1 > 6*time.Second {
		t.Fatalf("attempt 1 backoff %v out of expected [4s,6s]", b1)
	}
	if b3 < 16*time.Second || b3 > 24*time.Second {
		t.Fatalf("attempt 3 backoff %v out of expected [16s,24s]", b3)
	}
	if b20 > time.Duration(float64(maxBackoffDuration)*1.21) {
		t.Fatalf("attempt 20 backoff %v exceeded cap", b20)
	}
}
