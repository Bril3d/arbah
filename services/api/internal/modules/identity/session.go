package identity

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
)

const sessionTokenBytes = 32

var (
	// ErrInvalidInput indicates malformed registration or request input.
	ErrInvalidInput = errors.New("invalid input")
	// ErrEmailAlreadyExists indicates the normalized email is already registered.
	ErrEmailAlreadyExists = errors.New("email already registered")
	// ErrInvalidCredentials indicates failed email/password verification without revealing account existence.
	ErrInvalidCredentials = errors.New("invalid email or password")
	// ErrUnauthenticated indicates a missing, expired, or revoked session.
	ErrUnauthenticated = errors.New("authentication required")
	// ErrForbidden indicates the authenticated user lacks membership or permission for the requested store.
	ErrForbidden = errors.New("forbidden")
)

// User represents safe public identity fields for a platform user.
type User struct {
	ID              string     `json:"id"`
	Email           string     `json:"email"`
	Name            string     `json:"name"`
	EmailVerified   bool       `json:"email_verified"`
	EmailVerifiedAt *time.Time `json:"email_verified_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// Session represents server-side session metadata stored in PostgreSQL.
type Session struct {
	ID             string     `json:"id"`
	UserID         string     `json:"user_id"`
	ExpiresAt      time.Time  `json:"expires_at"`
	CreatedAt      time.Time  `json:"created_at"`
	LastActivityAt time.Time  `json:"last_activity_at"`
	RevokedAt      *time.Time `json:"revoked_at,omitempty"`
}

// AuthenticatedPrincipal represents the verified user and active session attached to a request.
type AuthenticatedPrincipal struct {
	User    User
	Session Session
}

// GenerateSessionToken generates a cryptographically random opaque session token
// alongside its SHA-256 hex digest for server-side persistence.
func GenerateSessionToken() (rawToken, tokenHash string, err error) {
	buf := make([]byte, sessionTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("generate random session token: %w", err)
	}

	rawToken = base64.RawURLEncoding.EncodeToString(buf)
	tokenHash = HashSessionToken(rawToken)
	return rawToken, tokenHash, nil
}

// HashSessionToken computes the SHA-256 hex digest of a raw session token.
func HashSessionToken(rawToken string) string {
	trimmed := strings.TrimSpace(rawToken)
	if trimmed == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(trimmed))
	return hex.EncodeToString(sum[:])
}

// NormalizeEmail trims, lowercases, and validates an email address.
func NormalizeEmail(raw string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(raw))
	if normalized == "" || len(normalized) > 254 {
		return "", fmt.Errorf("%w: invalid email address", ErrInvalidInput)
	}

	addr, err := mail.ParseAddress(normalized)
	if err != nil || addr.Address != normalized {
		return "", fmt.Errorf("%w: invalid email address", ErrInvalidInput)
	}

	at := strings.IndexByte(normalized, '@')
	if at <= 0 || at == len(normalized)-1 || !strings.Contains(normalized[at+1:], ".") {
		return "", fmt.Errorf("%w: invalid email address", ErrInvalidInput)
	}

	return normalized, nil
}

// NormalizeName trims and validates a user's display name.
func NormalizeName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || len(name) > 120 {
		return "", fmt.Errorf("%w: name must be between 1 and 120 characters", ErrInvalidInput)
	}
	return name, nil
}
