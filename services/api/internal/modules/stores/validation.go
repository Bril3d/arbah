package stores

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"
	_ "time/tzdata"

	"golang.org/x/net/idna"
)

const (
	maxNameLength   = 120
	maxSlugLength   = 63
	maxDomainLength = 253
)

var (
	slugRegex          = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	currencyRegex      = regexp.MustCompile(`^[A-Z]{3}$`)
	asciiHostnameRegex = regexp.MustCompile(`^[a-z0-9.-]+$`)
	idnaLookupProfile  = idna.New(
		idna.MapForLookup(),
		idna.StrictDomainName(true),
		idna.ValidateLabels(true),
		idna.VerifyDNSLength(true),
	)
)

// NewUUIDv4 generates a random RFC 4122 version 4 UUID string using crypto/rand.
func NewUUIDv4() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate uuid: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80

	buf := make([]byte, 36)
	hex.Encode(buf[0:8], b[0:4])
	buf[8] = '-'
	hex.Encode(buf[9:13], b[4:6])
	buf[13] = '-'
	hex.Encode(buf[14:18], b[6:8])
	buf[18] = '-'
	hex.Encode(buf[19:23], b[8:10])
	buf[23] = '-'
	hex.Encode(buf[24:36], b[10:16])
	return string(buf), nil
}

// NormalizeUUID validates and lowercases a standard non-zero UUID string.
func NormalizeUUID(raw string) (string, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if len(s) != 36 || s == "00000000-0000-0000-0000-000000000000" {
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
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
				return "", false
			}
		}
	}
	return s, true
}

// NormalizeName trims and validates a non-blank display name.
func NormalizeName(raw, field string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || len([]rune(name)) > maxNameLength {
		return "", fmt.Errorf("%w: %s must be between 1 and %d characters", ErrInvalidInput, field, maxNameLength)
	}
	return name, nil
}

// NormalizeSlug trims, lowercases, and validates a URL-safe slug matching database constraints.
func NormalizeSlug(raw, field string) (string, error) {
	slug := strings.ToLower(strings.TrimSpace(raw))
	if len(slug) == 0 || len(slug) > maxSlugLength || !slugRegex.MatchString(slug) {
		return "", fmt.Errorf("%w: %s must be 1-%d lowercase alphanumeric characters separated by single hyphens", ErrInvalidInput, field, maxSlugLength)
	}
	return slug, nil
}

// NormalizeCurrencyCode trims, uppercases, and validates a 3-letter ISO 4217 currency code.
func NormalizeCurrencyCode(raw string) (string, error) {
	code := strings.ToUpper(strings.TrimSpace(raw))
	if !currencyRegex.MatchString(code) {
		return "", fmt.Errorf("%w: currency_code must be a 3-letter ISO 4217 code", ErrInvalidInput)
	}
	return code, nil
}

// ValidateTimeZone trims and verifies an IANA time zone identifier.
func ValidateTimeZone(raw string) (string, error) {
	tz := strings.TrimSpace(raw)
	if tz == "" || strings.EqualFold(tz, "Local") {
		return "", fmt.Errorf("%w: time_zone must be a valid IANA time zone", ErrInvalidInput)
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return "", fmt.Errorf("%w: time_zone must be a valid IANA time zone", ErrInvalidInput)
	}
	return tz, nil
}

// NormalizeDomain converts an arbitrary domain input (including IDNs) to canonical ASCII lowercase.
// It rejects schemes, credentials, paths, queries, fragments, ports, wildcards, raw IP addresses,
// single-label hostnames, and malformed DNS labels.
func NormalizeDomain(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("%w: domain must not be empty", ErrInvalidInput)
	}
	if strings.ContainsAny(s, " \t\r\n/?#@:\\*") || strings.Contains(s, "..") {
		return "", fmt.Errorf("%w: domain must be a plain hostname without scheme, port, credentials, or path", ErrInvalidInput)
	}
	if strings.HasPrefix(s, ".") {
		return "", fmt.Errorf("%w: domain must not begin with a dot", ErrInvalidInput)
	}
	s = strings.TrimSuffix(s, ".")
	if s == "" || len(s) > maxDomainLength {
		return "", fmt.Errorf("%w: invalid domain length", ErrInvalidInput)
	}
	if net.ParseIP(s) != nil {
		return "", fmt.Errorf("%w: IP addresses are not permitted as custom domains", ErrInvalidInput)
	}

	ascii, err := idnaLookupProfile.ToASCII(s)
	if err != nil {
		return "", fmt.Errorf("%w: invalid domain name", ErrInvalidInput)
	}
	ascii = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(ascii), "."))
	if ascii == "" || len(ascii) > maxDomainLength {
		return "", fmt.Errorf("%w: invalid domain length", ErrInvalidInput)
	}
	if net.ParseIP(ascii) != nil {
		return "", fmt.Errorf("%w: IP addresses are not permitted as custom domains", ErrInvalidInput)
	}
	if !asciiHostnameRegex.MatchString(ascii) || strings.HasPrefix(ascii, ".") || strings.HasSuffix(ascii, ".") || strings.Contains(ascii, "..") {
		return "", fmt.Errorf("%w: invalid domain format", ErrInvalidInput)
	}

	labels := strings.Split(ascii, ".")
	if len(labels) < 2 {
		return "", fmt.Errorf("%w: domain must contain at least two labels", ErrInvalidInput)
	}
	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 {
			return "", fmt.Errorf("%w: invalid domain label length", ErrInvalidInput)
		}
		if strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return "", fmt.Errorf("%w: domain labels cannot begin or end with a hyphen", ErrInvalidInput)
		}
	}
	// Reject all-numeric TLD (e.g., decimal/hex IP obfuscations).
	tld := labels[len(labels)-1]
	allDigits := true
	for i := 0; i < len(tld); i++ {
		if tld[i] < '0' || tld[i] > '9' {
			allDigits = false
			break
		}
	}
	if allDigits {
		return "", fmt.Errorf("%w: invalid top-level domain", ErrInvalidInput)
	}

	return ascii, nil
}

// ParseTrustedProxyNets parses IP addresses and CIDR strings into net.IPNet masks for proxy verification.
func ParseTrustedProxyNets(entries []string) ([]*net.IPNet, error) {
	if len(entries) == 0 {
		return nil, nil
	}
	nets := make([]*net.IPNet, 0, len(entries))
	for _, raw := range entries {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		if ip := net.ParseIP(entry); ip != nil {
			bits := 32
			if ip.To4() == nil {
				bits = 128
			} else {
				ip = ip.To4()
			}
			nets = append(nets, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
			continue
		}
		_, ipNet, err := net.ParseCIDR(entry)
		if err != nil {
			return nil, fmt.Errorf("invalid trusted proxy entry %q: %w", entry, err)
		}
		nets = append(nets, ipNet)
	}
	return nets, nil
}

// ExtractHostFromRequest extracts and strictly normalizes the target storefront hostname.
// Forwarded host headers (X-Forwarded-Host) are honored only when RemoteAddr belongs to
// a configured trusted proxy; otherwise untrusted X-Forwarded-Host headers are ignored
// and raw Host is validated.
func ExtractHostFromRequest(r *http.Request, trustedProxies []*net.IPNet) (string, error) {
	if r == nil {
		return "", fmt.Errorf("%w: request is required", ErrInvalidInput)
	}

	if hostHeaders := r.Header.Values("Host"); len(hostHeaders) > 1 {
		return "", fmt.Errorf("%w: multiple Host headers are rejected", ErrInvalidInput)
	}

	rawHost := strings.TrimSpace(r.Host)
	if isTrustedProxyPeer(r.RemoteAddr, trustedProxies) {
		xfhValues := r.Header.Values("X-Forwarded-Host")
		if len(xfhValues) > 1 {
			return "", fmt.Errorf("%w: multiple X-Forwarded-Host headers are rejected", ErrInvalidInput)
		}
		if len(xfhValues) == 1 {
			xfh := strings.TrimSpace(xfhValues[0])
			if xfh == "" || strings.Contains(xfh, ",") {
				return "", fmt.Errorf("%w: malformed X-Forwarded-Host header", ErrInvalidInput)
			}
			rawHost = xfh
		}
	}

	if rawHost == "" {
		return "", fmt.Errorf("%w: Host header is required", ErrInvalidInput)
	}
	if strings.ContainsAny(rawHost, " \t\r\n,/\\@?#") {
		return "", fmt.Errorf("%w: malformed Host header", ErrInvalidInput)
	}

	hostname := rawHost
	// Strip an explicit port only from Host/X-Forwarded-Host (e.g. storefront.example:8080),
	// rejecting bracketed IPv6 literals or unparseable host:port pairs.
	if strings.Contains(rawHost, ":") {
		hostOnly, portStr, err := net.SplitHostPort(rawHost)
		if err != nil || portStr == "" || hostOnly == "" {
			return "", fmt.Errorf("%w: malformed Host header", ErrInvalidInput)
		}
		for i := 0; i < len(portStr); i++ {
			if portStr[i] < '0' || portStr[i] > '9' {
				return "", fmt.Errorf("%w: invalid Host port", ErrInvalidInput)
			}
		}
		hostname = hostOnly
	}

	return NormalizeDomain(hostname)
}

func isTrustedProxyPeer(remoteAddr string, trustedProxies []*net.IPNet) bool {
	if len(trustedProxies) == 0 || strings.TrimSpace(remoteAddr) == "" {
		return false
	}
	ipStr := strings.TrimSpace(remoteAddr)
	if host, _, err := net.SplitHostPort(ipStr); err == nil {
		ipStr = host
	}
	ip := net.ParseIP(ipStr)
	if ip == nil {
		return false
	}
	for _, n := range trustedProxies {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}
