// Package mail provides a provider-independent transactional email interface,
// safe SMTP adapter (plain, STARTTLS, implicit TLS), and localized EN/FR/AR templates.
package mail

import (
	"context"
	"errors"
	"log/slog"
	"strings"
)

// Message represents a single multipart transactional email.
type Message struct {
	To       string
	Subject  string
	TextBody string
	HTMLBody string
}

// Mailer delivers transactional emails. Implementations must never log raw tokens or secrets.
type Mailer interface {
	Send(ctx context.Context, msg Message) error
}

// ErrDisabled indicates outbound email delivery is intentionally disabled.
var ErrDisabled = errors.New("mail: provider disabled")

// NoopMailer silently drops emails when MAIL_PROVIDER=disabled (never used in production).
type NoopMailer struct {
	logger *slog.Logger
}

// NewNoopMailer constructs a NoopMailer logging only non-sensitive metadata.
func NewNoopMailer(logger *slog.Logger) *NoopMailer {
	return &NoopMailer{logger: logger}
}

// Send records that email delivery is disabled without logging message bodies or addresses.
func (m *NoopMailer) Send(_ context.Context, msg Message) error {
	if m.logger != nil {
		m.logger.Warn("mail delivery skipped: provider disabled",
			slog.Bool("has_html", strings.TrimSpace(msg.HTMLBody) != ""),
			slog.Bool("has_text", strings.TrimSpace(msg.TextBody) != ""),
		)
	}
	return nil
}

// sanitizeHeader strips CR/LF characters to prevent SMTP header injection.
func sanitizeHeader(raw string) string {
	r := strings.NewReplacer("\r", "", "\n", "")
	return strings.TrimSpace(r.Replace(raw))
}
