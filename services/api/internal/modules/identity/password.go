// Package identity implements user registration, Argon2id credential management,
// opaque server-side sessions, and store-level role-based access control.
package identity

import (
	"errors"
	"fmt"
	"strings"

	"github.com/alexedwards/argon2id"
)

const (
	minPasswordLength = 8
	maxPasswordLength = 128
)

// ErrInvalidPassword indicates that a candidate password failed validation rules.
var ErrInvalidPassword = errors.New("password must be between 8 and 128 characters and not blank")

var defaultArgon2Params = &argon2id.Params{
	Memory:      64 * 1024,
	Iterations:  3,
	Parallelism: 2,
	SaltLength:  16,
	KeyLength:   32,
}

// PasswordHasher hashes and verifies passwords using Argon2id.
type PasswordHasher struct {
	params *argon2id.Params
}

// NewPasswordHasher creates a PasswordHasher with production-safe Argon2id defaults when params is nil.
func NewPasswordHasher(params *argon2id.Params) *PasswordHasher {
	if params == nil {
		p := *defaultArgon2Params
		params = &p
	}
	return &PasswordHasher{params: params}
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
	if err := ValidatePassword(password); err != nil {
		return "", err
	}
	hash, err := argon2id.CreateHash(password, h.params)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return hash, nil
}

// Verify compares a candidate password against an Argon2id PHC hash in constant time.
func (h *PasswordHasher) Verify(password, encodedHash string) (bool, error) {
	if password == "" || len(password) > maxPasswordLength {
		return false, nil
	}
	match, err := argon2id.ComparePasswordAndHash(password, encodedHash)
	if err != nil {
		return false, fmt.Errorf("verify password hash: %w", err)
	}
	return match, nil
}
