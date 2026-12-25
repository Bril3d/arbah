package stores

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strings"
)

const (
	verificationTokenBytes  = 32
	verificationTXTPrefix   = "_arbah-verification."
	verificationValuePrefix = "arbah-domain-verification="
)

// DNSResolver abstracts DNS TXT lookups for domain ownership verification.
type DNSResolver interface {
	LookupTXT(ctx context.Context, name string) ([]string, error)
}

// NetDNSResolver implements DNSResolver using Go's standard library net.Resolver.
type NetDNSResolver struct {
	resolver *net.Resolver
}

// NewNetDNSResolver constructs a DNSResolver backed by Go's standard net.Resolver.
func NewNetDNSResolver() *NetDNSResolver {
	return &NetDNSResolver{resolver: &net.Resolver{}}
}

// LookupTXT queries DNS TXT records for name under ctx.
func (r *NetDNSResolver) LookupTXT(ctx context.Context, name string) ([]string, error) {
	res := r.resolver
	if res == nil {
		res = net.DefaultResolver
	}
	return res.LookupTXT(ctx, name)
}

// GenerateVerificationToken produces a CSPRNG domain verification token and its SHA-256 hex digest.
// Only the digest is persisted in PostgreSQL; the raw token is returned once to the store administrator.
func GenerateVerificationToken() (rawToken, tokenHash string, err error) {
	buf := make([]byte, verificationTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("generate domain verification token: %w", err)
	}
	rawToken = base64.RawURLEncoding.EncodeToString(buf)
	return rawToken, HashVerificationToken(rawToken), nil
}

// HashVerificationToken returns the lowercase SHA-256 hex digest of rawToken.
func HashVerificationToken(rawToken string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(rawToken)))
	return hex.EncodeToString(sum[:])
}

// TXTRecordName returns the expected DNS TXT hostname for domain verification.
func TXTRecordName(normalizedDomain string) string {
	return verificationTXTPrefix + normalizedDomain
}

// TXTRecordValue formats the expected DNS TXT record payload for rawToken.
func TXTRecordValue(rawToken string) string {
	return verificationValuePrefix + rawToken
}

func matchesVerificationTXTRecords(records []string, expectedTokenHash string) bool {
	if len(expectedTokenHash) != 64 {
		return false
	}
	expectedBytes := []byte(strings.ToLower(expectedTokenHash))
	for _, rec := range records {
		trimmed := strings.TrimSpace(rec)
		if !strings.HasPrefix(trimmed, verificationValuePrefix) {
			continue
		}
		candidateToken := strings.TrimSpace(strings.TrimPrefix(trimmed, verificationValuePrefix))
		if candidateToken == "" {
			continue
		}
		candidateHash := []byte(HashVerificationToken(candidateToken))
		if subtle.ConstantTimeCompare(candidateHash, expectedBytes) == 1 {
			return true
		}
	}
	return false
}

// isTransientDNSError reports whether a DNS lookup error reflects a temporary failure
// (timeout, SERVFAIL, network blip) rather than a missing/non-matching TXT record (AUD-006).
func isTransientDNSError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return !dnsErr.IsNotFound
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return netErr.Timeout()
	}
	return false
}
