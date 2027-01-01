package identity

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	// AccountTokenBytes is the entropy size (256 bits) for account lifecycle tokens.
	AccountTokenBytes = 32

	// TokenPurposeEmailVerification identifies email-address ownership verification tokens.
	TokenPurposeEmailVerification = "email_verification"
	// TokenPurposePasswordReset identifies single-use password reset tokens.
	TokenPurposePasswordReset = "password_reset"

	// DefaultEmailVerificationTTL is the lifetime of an email verification link.
	DefaultEmailVerificationTTL = 24 * time.Hour
	// DefaultPasswordResetTTL is the lifetime of a password reset link.
	DefaultPasswordResetTTL = time.Hour
	// DefaultVerificationResendCooldown enforces a minimum delay between verification emails.
	DefaultVerificationResendCooldown = 60 * time.Second
	// DefaultVerificationResendHourlyCap limits verification tokens issued per user per hour.
	DefaultVerificationResendHourlyCap = 5
)

var (
	// ErrTokenInvalid indicates a missing, malformed, expired, consumed, revoked, or wrong-purpose token.
	ErrTokenInvalid = errors.New("token is invalid or expired")
	// ErrEmailAlreadyVerified indicates the user's email address is already verified.
	ErrEmailAlreadyVerified = errors.New("email address is already verified")
	// ErrCooldownActive indicates a verification email was sent too recently.
	ErrCooldownActive = errors.New("please wait before requesting another email")
	// ErrResendLimitExceeded indicates the hourly verification email quota has been reached.
	ErrResendLimitExceeded = errors.New("too many verification requests, please try again later")
)

// AccountToken represents persisted metadata for a hashed single-use lifecycle token.
type AccountToken struct {
	ID         string
	UserID     string
	Purpose    string
	TokenHash  string
	ExpiresAt  time.Time
	ConsumedAt *time.Time
	RevokedAt  *time.Time
	CreatedAt  time.Time
}

// GenerateAccountToken creates a CSPRNG URL-safe raw token and its SHA-256 hex digest.
// Only tokenHash is persisted in PostgreSQL; rawToken is transmitted strictly in email links.
func GenerateAccountToken() (rawToken, tokenHash string, err error) {
	buf := make([]byte, AccountTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("generate account token: %w", err)
	}
	rawToken = base64.RawURLEncoding.EncodeToString(buf)
	tokenHash = HashAccountToken(rawToken)
	return rawToken, tokenHash, nil
}

// HashAccountToken computes the SHA-256 lowercase hex digest of a raw lifecycle token.
// Returns an empty string for blank or obviously malformed values so lookups fail closed.
func HashAccountToken(rawToken string) string {
	trimmed := strings.TrimSpace(rawToken)
	if len(trimmed) < 16 || len(trimmed) > 256 {
		return ""
	}
	sum := sha256.Sum256([]byte(trimmed))
	return hex.EncodeToString(sum[:])
}

// HashEmailDigest computes a SHA-256 hex digest of a normalized email for safe logging
// and rate-limiting keys without retaining plaintext addresses.
func HashEmailDigest(normalizedEmail string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(normalizedEmail))))
	return hex.EncodeToString(sum[:])
}

// IsValidTokenPurpose verifies that purpose is one of the supported lifecycle token purposes.
func IsValidTokenPurpose(purpose string) bool {
	return purpose == TokenPurposeEmailVerification || purpose == TokenPurposePasswordReset
}
