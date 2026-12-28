package delivery

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// DefaultWebhookMaxSkew bounds acceptable webhook timestamp drift for replay protection.
const DefaultWebhookMaxSkew = 5 * time.Minute

// VerifyHMACSHA256Signature performs constant-time verification of a hex-encoded HMAC-SHA256
// signature (optionally prefixed with "sha256="). Always fails closed when secret or signature is empty.
func VerifyHMACSHA256Signature(payload []byte, secret, providedSig string) error {
	sec := strings.TrimSpace(secret)
	sig := strings.ToLower(strings.TrimSpace(providedSig))
	sig = strings.TrimPrefix(sig, "sha256=")
	if sec == "" || sig == "" {
		return ErrInvalidSignature
	}
	if _, err := hex.DecodeString(sig); err != nil {
		return ErrInvalidSignature
	}
	mac := hmac.New(sha256.New, []byte(sec))
	mac.Write(payload)
	expected := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(sig), []byte(expected)) {
		return ErrInvalidSignature
	}
	return nil
}

// VerifyTimestampReplayWindow checks an RFC3339 or Unix-seconds webhook timestamp header
// against now +/- maxSkew to reject replayed requests.
func VerifyTimestampReplayWindow(rawTimestamp string, now time.Time, maxSkew time.Duration) error {
	ts := strings.TrimSpace(rawTimestamp)
	if ts == "" {
		return fmt.Errorf("%w: missing webhook timestamp", ErrInvalidSignature)
	}
	if maxSkew <= 0 {
		maxSkew = DefaultWebhookMaxSkew
	}
	var parsed time.Time
	if unixSec, err := strconv.ParseInt(ts, 10, 64); err == nil {
		parsed = time.Unix(unixSec, 0).UTC()
	} else {
		var pErr error
		parsed, pErr = time.Parse(time.RFC3339, ts)
		if pErr != nil {
			return fmt.Errorf("%w: invalid webhook timestamp", ErrInvalidSignature)
		}
		parsed = parsed.UTC()
	}
	delta := now.UTC().Sub(parsed)
	if delta < 0 {
		delta = -delta
	}
	if delta > maxSkew {
		return fmt.Errorf("%w: webhook timestamp outside replay window", ErrInvalidSignature)
	}
	return nil
}
