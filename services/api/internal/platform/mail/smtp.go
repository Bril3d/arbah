package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/smtp"
	"strings"
	"time"
)

const (
	TLSModeNone     = "none"
	TLSModeStartTLS = "starttls"
	TLSModeTLS      = "tls"
)

// SMTPConfig holds validated configuration for the standard-library SMTP adapter.
type SMTPConfig struct {
	Host        string
	Port        int
	Username    string
	Password    string
	TLSMode     string
	FromAddress string
	FromName    string
	Timeout     time.Duration
}

// SMTPMailer delivers transactional emails over SMTP (compatible with Mailpit locally and
// any production SMTP relay such as Resend, Postmark, SES, or Brevo).
type SMTPMailer struct {
	cfg SMTPConfig
}

// NewSMTPMailer validates cfg and returns a ready SMTPMailer.
func NewSMTPMailer(cfg SMTPConfig) (*SMTPMailer, error) {
	cfg.Host = strings.TrimSpace(cfg.Host)
	cfg.FromAddress = sanitizeHeader(cfg.FromAddress)
	cfg.FromName = sanitizeHeader(cfg.FromName)
	cfg.TLSMode = strings.ToLower(strings.TrimSpace(cfg.TLSMode))
	if cfg.TLSMode == "" {
		cfg.TLSMode = TLSModeStartTLS
	}
	if cfg.Host == "" {
		return nil, errors.New("mail: SMTP_HOST is required")
	}
	if cfg.Port <= 0 || cfg.Port > 65535 {
		return nil, errors.New("mail: SMTP_PORT must be between 1 and 65535")
	}
	if cfg.FromAddress == "" || !strings.Contains(cfg.FromAddress, "@") {
		return nil, errors.New("mail: valid MAIL_FROM_ADDRESS is required")
	}
	if cfg.FromName == "" {
		cfg.FromName = "Arbah"
	}
	switch cfg.TLSMode {
	case TLSModeNone, TLSModeStartTLS, TLSModeTLS:
	default:
		return nil, fmt.Errorf("mail: unsupported SMTP_TLS_MODE %q (expected none, starttls, or tls)", cfg.TLSMode)
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 10 * time.Second
	}
	return &SMTPMailer{cfg: cfg}, nil
}

// Send connects to the configured SMTP server with context-bounded timeout and transmits msg.
func (m *SMTPMailer) Send(ctx context.Context, msg Message) error {
	to := sanitizeHeader(msg.To)
	if to == "" || !strings.Contains(to, "@") {
		return errors.New("mail: invalid recipient email address")
	}
	subject := sanitizeHeader(msg.Subject)
	if subject == "" {
		subject = "Notification from " + m.cfg.FromName
	}

	rawMIME, err := buildMultipartMIME(m.cfg.FromName, m.cfg.FromAddress, to, subject, msg.TextBody, msg.HTMLBody)
	if err != nil {
		return err
	}

	sendCtx, cancel := context.WithTimeout(ctx, m.cfg.Timeout)
	defer cancel()

	addr := net.JoinHostPort(m.cfg.Host, fmt.Sprintf("%d", m.cfg.Port))
	dialer := &net.Dialer{Timeout: m.cfg.Timeout}
	var conn net.Conn
	if m.cfg.TLSMode == TLSModeTLS {
		tlsDialer := &tls.Dialer{
			NetDialer: dialer,
			Config:    &tls.Config{ServerName: m.cfg.Host, MinVersion: tls.VersionTLS12},
		}
		conn, err = tlsDialer.DialContext(sendCtx, "tcp", addr)
	} else {
		conn, err = dialer.DialContext(sendCtx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("mail: dial smtp: %w", err)
	}
	if deadline, ok := sendCtx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}

	client, err := smtp.NewClient(conn, m.cfg.Host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("mail: init smtp client: %w", err)
	}
	defer func() { _ = client.Close() }()

	if m.cfg.TLSMode == TLSModeStartTLS {
		ok, _ := client.Extension("STARTTLS")
		if !ok {
			return errors.New("mail: smtp server does not support STARTTLS")
		}
		if err := client.StartTLS(&tls.Config{ServerName: m.cfg.Host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("mail: starttls: %w", err)
		}
	}

	if m.cfg.Username != "" {
		auth := smtp.PlainAuth("", m.cfg.Username, m.cfg.Password, m.cfg.Host)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("mail: smtp auth: %w", err)
		}
	}

	if err := client.Mail(m.cfg.FromAddress); err != nil {
		return fmt.Errorf("mail: smtp MAIL FROM: %w", err)
	}
	if err := client.Rcpt(to); err != nil {
		return fmt.Errorf("mail: smtp RCPT TO: %w", err)
	}

	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("mail: smtp DATA: %w", err)
	}
	if _, err := w.Write(rawMIME); err != nil {
		_ = w.Close()
		return fmt.Errorf("mail: smtp write body: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("mail: smtp finalize body: %w", err)
	}

	_ = client.Quit()
	return nil
}

func buildMultipartMIME(fromName, fromAddr, to, subject, textBody, htmlBody string) ([]byte, error) {
	boundaryBuf := make([]byte, 12)
	if _, err := rand.Read(boundaryBuf); err != nil {
		return nil, fmt.Errorf("mail: generate boundary: %w", err)
	}
	boundary := "arbah_" + hex.EncodeToString(boundaryBuf)

	var buf bytes.Buffer
	encodedFrom := mime.QEncoding.Encode("UTF-8", fromName)
	encodedSubject := mime.QEncoding.Encode("UTF-8", subject)

	fmt.Fprintf(&buf, "From: %s <%s>\r\n", encodedFrom, fromAddr)
	fmt.Fprintf(&buf, "To: <%s>\r\n", to)
	fmt.Fprintf(&buf, "Subject: %s\r\n", encodedSubject)
	fmt.Fprintf(&buf, "Date: %s\r\n", time.Now().UTC().Format(time.RFC1123Z))
	buf.WriteString("MIME-Version: 1.0\r\n")
	fmt.Fprintf(&buf, "Content-Type: multipart/alternative; boundary=\"%s\"\r\n\r\n", boundary)

	// Plain-text part
	fmt.Fprintf(&buf, "--%s\r\n", boundary)
	buf.WriteString("Content-Type: text/plain; charset=\"UTF-8\"\r\n")
	buf.WriteString("Content-Transfer-Encoding: quoted-printable\r\n\r\n")
	qpText := quotedprintable.NewWriter(&buf)
	_, _ = qpText.Write([]byte(textBody))
	_ = qpText.Close()
	buf.WriteString("\r\n\r\n")

	// HTML part
	fmt.Fprintf(&buf, "--%s\r\n", boundary)
	buf.WriteString("Content-Type: text/html; charset=\"UTF-8\"\r\n")
	buf.WriteString("Content-Transfer-Encoding: quoted-printable\r\n\r\n")
	qpHTML := quotedprintable.NewWriter(&buf)
	_, _ = qpHTML.Write([]byte(htmlBody))
	_ = qpHTML.Close()
	buf.WriteString("\r\n\r\n")

	fmt.Fprintf(&buf, "--%s--\r\n", boundary)
	return buf.Bytes(), nil
}
