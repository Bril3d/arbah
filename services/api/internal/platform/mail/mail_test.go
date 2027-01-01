package mail

import (
	"strings"
	"testing"
)

func TestRenderTemplatesAndEscaping(t *testing.T) {
	msg, err := RenderVerificationEmail("en", "<script>alert(1)</script>", "https://admin.arbah.tn/verify-email?token=abc", "24 hours")
	if err != nil {
		t.Fatalf("render verification en: %v", err)
	}
	if strings.Contains(msg.HTMLBody, "<script>") {
		t.Fatalf("expected HTML escaping of recipient name")
	}
	if !strings.Contains(msg.HTMLBody, "https://admin.arbah.tn/verify-email?token=abc") {
		t.Fatalf("expected verify URL in HTML body")
	}
	if !strings.Contains(msg.TextBody, "https://admin.arbah.tn/verify-email?token=abc") {
		t.Fatalf("expected verify URL in text body")
	}

	arMsg, err := RenderPasswordResetEmail("ar", "أمين", "https://admin.arbah.tn/reset-password?token=xyz", "1 hour")
	if err != nil {
		t.Fatalf("render reset ar: %v", err)
	}
	if !strings.Contains(arMsg.HTMLBody, `dir="rtl"`) || !strings.Contains(arMsg.HTMLBody, `lang="ar"`) {
		t.Fatalf("expected RTL Arabic HTML attributes")
	}

	frMsg, err := RenderPasswordChangedEmail("fr", "Sami")
	if err != nil {
		t.Fatalf("render password changed fr: %v", err)
	}
	if !strings.Contains(frMsg.Subject, "modifié") {
		t.Fatalf("expected French subject, got %q", frMsg.Subject)
	}
}

func TestSMTPHeaderSanitizationAndConfig(t *testing.T) {
	if got := sanitizeHeader("Hello\r\nBcc: evil@example.com"); strings.ContainsAny(got, "\r\n") {
		t.Fatalf("header injection not stripped: %q", got)
	}
	if _, err := NewSMTPMailer(SMTPConfig{Host: "", Port: 1025, FromAddress: "a@b.com"}); err == nil {
		t.Fatalf("expected error for missing host")
	}
	if _, err := NewSMTPMailer(SMTPConfig{Host: "localhost", Port: 1025, FromAddress: "a@b.com", TLSMode: "bogus"}); err == nil {
		t.Fatalf("expected error for unsupported TLS mode")
	}
	if _, err := NewSMTPMailer(SMTPConfig{Host: "localhost", Port: 1025, FromAddress: "no-reply@arbah.local", TLSMode: TLSModeNone}); err != nil {
		t.Fatalf("unexpected error for valid local SMTP config: %v", err)
	}
}
