// Package identity implements user registration, Argon2id credential management,
// opaque server-side sessions, and store-level role-based access control.
package identity

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/alexedwards/argon2id"
)

const (
	minPasswordLength = 8
	maxPasswordLength = 128

	// DefaultArgon2MaxConcurrent caps simultaneous 64 MiB Argon2id operations so
	// concurrent auth bursts cannot OOM-kill a 512 MiB API container (AUD-008).
	DefaultArgon2MaxConcurrent = 3
	defaultArgon2AcquireWait   = 2 * time.Second
)

// ErrInvalidPassword indicates that a candidate password failed validation rules.
var ErrInvalidPassword = errors.New("password must be between 8 and 128 characters and not blank")

// ErrPasswordHasherBusy indicates all Argon2id concurrency slots are saturated.
var ErrPasswordHasherBusy = errors.New("authentication service temporarily busy; please retry")

var defaultArgon2Params = &argon2id.Params{
	Memory:      64 * 1024,
	Iterations:  3,
	Parallelism: 2,
	SaltLength:  16,
	KeyLength:   32,
}

// PasswordHasher hashes and verifies passwords using Argon2id with bounded concurrency.
type PasswordHasher struct {
	params      *argon2id.Params
	sem         chan struct{}
	acquireWait time.Duration
}

// NewPasswordHasher creates a PasswordHasher with production-safe Argon2id defaults when params is nil.
func NewPasswordHasher(params *argon2id.Params) *PasswordHasher {
	return NewPasswordHasherWithLimit(params, DefaultArgon2MaxConcurrent, defaultArgon2AcquireWait)
}

// NewPasswordHasherWithLimit creates a PasswordHasher enforcing maxConcurrent simultaneous Argon2id ops.
func NewPasswordHasherWithLimit(params *argon2id.Params, maxConcurrent int, acquireWait time.Duration) *PasswordHasher {
	if params == nil {
		p := *defaultArgon2Params
		params = &p
	}
	if maxConcurrent < 1 {
		maxConcurrent = DefaultArgon2MaxConcurrent
	}
	if acquireWait <= 0 {
		acquireWait = defaultArgon2AcquireWait
	}
	return &PasswordHasher{
		params:      params,
		sem:         make(chan struct{}, maxConcurrent),
		acquireWait: acquireWait,
	}
}

func (h *PasswordHasher) acquire(ctx context.Context) (func(), error) {
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case h.sem <- struct{}{}:
		return func() { <-h.sem }, nil
	default:
	}

	timer := time.NewTimer(h.acquireWait)
	defer timer.Stop()

	select {
	case h.sem <- struct{}{}:
		return func() { <-h.sem }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return nil, ErrPasswordHasherBusy
	}
}

// ValidatePassword checks minimum/maximum length and rejects whitespace-only passwords.
func ValidatePassword(password string) error {
	if strings.TrimSpace(password) == "" {
		return ErrInvalidPassword
	}
	if len(password) < minPasswordLength || len(password) > maxPasswordLength {
		return ErrInvalidPassword
	}
	return nil
}

// Hash validates password and returns a PHC-formatted Argon2id hash.
func (h *PasswordHasher) Hash(password string) (string, error) {
	return h.HashContext(context.Background(), password)
}

// HashContext validates password and computes an Argon2id hash within the concurrency budget.
func (h *PasswordHasher) HashContext(ctx context.Context, password string) (string, error) {
	if err := ValidatePassword(password); err != nil {
		return "", err
	}
	release, err := h.acquire(ctx)
	if err != nil {
		return "", err
	}
	defer release()

	hash, err := argon2id.CreateHash(password, h.params)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return hash, nil
}

// Verify compares a candidate password against an Argon2id PHC hash in constant time.
func (h *PasswordHasher) Verify(password, encodedHash string) (bool, error) {
	return h.VerifyContext(context.Background(), password, encodedHash)
}

// VerifyContext compares a candidate password against an Argon2id PHC hash within the concurrency budget.
func (h *PasswordHasher) VerifyContext(ctx context.Context, password, encodedHash string) (bool, error) {
	if password == "" || len(password) > maxPasswordLength {
		return false, nil
	}
	release, err := h.acquire(ctx)
	if err != nil {
		return false, err
	}
	defer release()

	match, err := argon2id.ComparePasswordAndHash(password, encodedHash)
	if err != nil {
		return false, fmt.Errorf("verify password hash: %w", err)
	}
	return match, nil
}
