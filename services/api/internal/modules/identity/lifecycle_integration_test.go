//go:build integration

package identity_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/config"
	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/Bril3d/arbah/services/api/internal/platform/mail"
	"github.com/Bril3d/arbah/services/api/internal/server"
	"github.com/alexedwards/argon2id"
)

type captureMailer struct {
	mu       sync.Mutex
	messages []mail.Message
	failNext atomic.Bool
}

func (m *captureMailer) Send(_ context.Context, msg mail.Message) error {
	if m.failNext.Load() {
		return errors.New("smtp relay unavailable")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.messages = append(m.messages, msg)
	return nil
}

func (m *captureMailer) all() []mail.Message {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]mail.Message, len(m.messages))
	copy(out, m.messages)
	return out
}

func (m *captureMailer) lastTo(to string) (mail.Message, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := len(m.messages) - 1; i >= 0; i-- {
		if strings.EqualFold(m.messages[i].To, to) {
			return m.messages[i], true
		}
	}
	return mail.Message{}, false
}

var tokenURLRe = regexp.MustCompile(`token=([A-Za-z0-9\-_%]+)`)

func extractTokenFromEmail(t *testing.T, msg mail.Message) string {
	t.Helper()
	match := tokenURLRe.FindStringSubmatch(msg.TextBody)
	if len(match) < 2 {
		t.Fatalf("could not find token query param in email text body: %q", msg.TextBody)
	}
	decoded, err := url.QueryUnescape(match[1])
	if err != nil {
		t.Fatalf("unescape token: %v", err)
	}
	return decoded
}

func TestAccountLifecycleIntegration(t *testing.T) {
	ownerDB, runtimeDB := openAuthIntegrationDBs(t)
	ctx := context.Background()

	var logBuf bytes.Buffer
	var logMu sync.Mutex
	safeBuf := &syncBuffer{buf: &logBuf, mu: &logMu}
	logger := slog.New(slog.NewJSONHandler(safeBuf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	repo, err := identity.NewPostgresRepository(runtimeDB)
	if err != nil {
		t.Fatalf("NewPostgresRepository() failed: %v", err)
	}

	mailer := &captureMailer{}
	nowMu := sync.Mutex{}
	currentTime := time.Now().UTC().Truncate(time.Second)
	clock := func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return currentTime
	}
	advanceTime := func(d time.Duration) {
		nowMu.Lock()
		currentTime = currentTime.Add(d)
		nowMu.Unlock()
	}

	hasher := identity.NewPasswordHasher(&argon2id.Params{
		Memory: 8 * 1024, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32,
	})
	svc, err := identity.NewService(repo, hasher, identity.ServiceConfig{
		SessionTTL:            24 * time.Hour,
		SessionActivityWindow: 5 * time.Minute,
		VerificationTTL:       24 * time.Hour,
		ResetTTL:              time.Hour,
		ResendCooldown:        60 * time.Second,
		ResendHourlyCap:       5,
		Mailer:                mailer,
		MailBaseURL:           "http://localhost:5173",
		Logger:                logger,
		Clock:                 clock,
	})
	if err != nil {
		t.Fatalf("NewService() failed: %v", err)
	}

	csrf := middleware.NewCSRFManager("arbah_csrf", strings.Repeat("x", 32), false, 24*time.Hour, []string{"http://localhost:5173"})
	handler, err := identity.NewHandler(
		svc,
		identity.HandlerConfig{SessionCookieName: "arbah_session", SessionCookieSecure: false, SessionTTL: 24 * time.Hour},
		csrf,
		middleware.NewRateLimiter(1000, 1000),
	)
	if err != nil {
		t.Fatalf("NewHandler() failed: %v", err)
	}

	cfg := config.Config{
		Env:                 "test",
		HTTPAddr:            ":0",
		HTTPReadTimeout:     5 * time.Second,
		HTTPWriteTimeout:    10 * time.Second,
		HTTPIdleTimeout:     30 * time.Second,
		HTTPShutdownTimeout: 5 * time.Second,
		CORS:                config.CORSConfig{AllowedOrigins: []string{"http://localhost:5173"}},
	}
	srv, err := server.New(cfg, logger, runtimeDB, server.WithV1Routes(handler))
	if err != nil {
		t.Fatalf("server.New() failed: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	doJSON := func(client *http.Client, method, path string, body any, csrfTok string) (*http.Response, map[string]any) {
		t.Helper()
		var r bytes.Buffer
		if body != nil {
			if err := json.NewEncoder(&r).Encode(body); err != nil {
				t.Fatalf("encode json: %v", err)
			}
		}
		req, err := http.NewRequest(method, ts.URL+path, &r)
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://localhost:5173")
		if csrfTok != "" {
			req.Header.Set(middleware.CSRFHeader, csrfTok)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("do request %s %s: %v", method, path, err)
		}
		var payload map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&payload)
		_ = resp.Body.Close()
		return resp, payload
	}

	newClient := func() *http.Client {
		jar, _ := cookiejar.New(nil)
		return &http.Client{Jar: jar}
	}

	suffix := time.Now().UnixNano()
	emailA := "merchant-a-" + itoa(suffix) + "@example.tn"
	emailB := "merchant-b-" + itoa(suffix) + "@example.tn"
	emailFail := "merchant-fail-" + itoa(suffix) + "@example.tn"
	passwordA := "InitialPass#2026"
	newPasswordA := "UpdatedPass#2026"
	passwordB := "OtherUserPass#2026"

	t.Cleanup(func() {
		_, _ = ownerDB.Pool().Exec(context.Background(), `DELETE FROM users WHERE email = ANY($1)`, []string{emailA, emailB, emailFail})
	})

	// 1. Register user A (unverified) + verify token is hashed only + email sent.
	clientA1 := newClient()
	resp, payload := doJSON(clientA1, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email": emailA, "name": "Merchant A", "password": passwordA, "locale": "fr",
	}, "")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register A status = %d, payload=%v", resp.StatusCode, payload)
	}
	svc.WaitPendingEmails()
	userA := payload["user"].(map[string]any)
	userAID := userA["id"].(string)
	if verified, _ := userA["email_verified"].(bool); verified {
		t.Fatal("newly registered user must start unverified")
	}

	verifyMsgA, ok := mailer.lastTo(emailA)
	if !ok {
		t.Fatal("expected initial verification email to be dispatched")
	}
	if !strings.Contains(verifyMsgA.Subject, "Vérifiez") {
		t.Errorf("expected French subject, got %q", verifyMsgA.Subject)
	}
	verifyTok1 := extractTokenFromEmail(t, verifyMsgA)

	// Confirm raw token is NEVER persisted in account_tokens.
	var rawCount int
	if err := ownerDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM account_tokens WHERE token_hash = $1`, verifyTok1).Scan(&rawCount); err != nil {
		t.Fatalf("check raw token absent: %v", err)
	}
	if rawCount != 0 {
		t.Fatal("raw token must never be stored in DB")
	}
	var hashLen int
	if err := ownerDB.Pool().QueryRow(ctx, `SELECT char_length(token_hash) FROM account_tokens WHERE user_id = $1::uuid AND purpose = 'email_verification'`, userAID).Scan(&hashLen); err != nil {
		t.Fatalf("query stored hash: %v", err)
	}
	if hashLen != 64 {
		t.Fatalf("expected 64-hex token hash, got len %d", hashLen)
	}

	// Register user B so we can assert complete isolation across accounts.
	clientB := newClient()
	resp, _ = doJSON(clientB, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email": emailB, "name": "Merchant B", "password": passwordB,
	}, "")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register B status = %d", resp.StatusCode)
	}
	svc.WaitPendingEmails()
	resp, loginB := doJSON(clientB, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email": emailB, "password": passwordB,
	}, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login B status = %d", resp.StatusCode)
	}
	_ = loginB

	// Log A into two separate sessions (device 1 and device 2).
	resp, loginA1 := doJSON(clientA1, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email": emailA, "password": passwordA,
	}, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login A1 status = %d", resp.StatusCode)
	}
	csrfA1 := loginA1["csrf_token"].(string)

	clientA2 := newClient()
	resp, loginA2 := doJSON(clientA2, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email": emailA, "password": passwordA,
	}, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login A2 status = %d", resp.StatusCode)
	}
	_ = loginA2

	// Confirm /auth/session and /auth/me expose email_verified = false.
	resp, sessA := doJSON(clientA1, http.MethodGet, "/api/v1/auth/session", nil, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("session A status = %d", resp.StatusCode)
	}
	if sessA["user"].(map[string]any)["email_verified"].(bool) {
		t.Fatal("expected email_verified=false before verification")
	}

	// 6. Resend cooldown enforced immediately.
	resp, _ = doJSON(clientA1, http.MethodPost, "/api/v1/auth/email/resend", map[string]any{"locale": "en"}, csrfA1)
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 cooldown on immediate resend, got %d", resp.StatusCode)
	}

	// Advance past cooldown -> resend rotates prior token (invalidates verifyTok1).
	advanceTime(61 * time.Second)
	resp, _ = doJSON(clientA1, http.MethodPost, "/api/v1/auth/email/resend", map[string]any{"locale": "en"}, csrfA1)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on resend after cooldown, got %d", resp.StatusCode)
	}
	svc.WaitPendingEmails()
	verifyMsgA2, _ := mailer.lastTo(emailA)
	verifyTok2 := extractTokenFromEmail(t, verifyMsgA2)
	if verifyTok2 == verifyTok1 {
		t.Fatal("resend must issue a new distinct token")
	}

	// Superseded token verifyTok1 must fail.
	resp, _ = doJSON(newClient(), http.MethodPost, "/api/v1/auth/email/verify", map[string]any{"token": verifyTok1}, "")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for superseded verification token, got %d", resp.StatusCode)
	}

	// Wrong-purpose check: verification token must fail password/validate and password/reset.
	resp, _ = doJSON(newClient(), http.MethodPost, "/api/v1/auth/password/validate", map[string]any{"token": verifyTok2}, "")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("verification token must be rejected by password/validate, got %d", resp.StatusCode)
	}
	resp, _ = doJSON(newClient(), http.MethodPost, "/api/v1/auth/password/reset", map[string]any{"token": verifyTok2, "new_password": newPasswordA}, "")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("verification token must be rejected by password/reset, got %d", resp.StatusCode)
	}

	// Concurrent verification race: exactly 1 succeeds, others get ErrTokenInvalid.
	var verifyWins atomic.Int32
	var verifyLosses atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := svc.VerifyEmail(ctx, verifyTok2); err == nil {
				verifyWins.Add(1)
			} else if errors.Is(err, identity.ErrTokenInvalid) {
				verifyLosses.Add(1)
			} else {
				t.Errorf("unexpected concurrent VerifyEmail error: %v", err)
			}
		}()
	}
	wg.Wait()
	if verifyWins.Load() != 1 || verifyLosses.Load() != 3 {
		t.Fatalf("concurrent verify expected 1 win / 3 losses, got %d / %d", verifyWins.Load(), verifyLosses.Load())
	}

	// 3. Reused verification token rejected.
	resp, _ = doJSON(newClient(), http.MethodPost, "/api/v1/auth/email/verify", map[string]any{"token": verifyTok2}, "")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on reused verification token, got %d", resp.StatusCode)
	}

	// Confirm /auth/me shows email_verified = true for A, false for B.
	resp, meA := doJSON(clientA1, http.MethodGet, "/api/v1/auth/me", nil, "")
	if resp.StatusCode != http.StatusOK || !meA["user"].(map[string]any)["email_verified"].(bool) {
		t.Fatalf("expected A email_verified=true, got status=%d payload=%v", resp.StatusCode, meA)
	}
	resp, meB := doJSON(clientB, http.MethodGet, "/api/v1/auth/me", nil, "")
	if resp.StatusCode != http.StatusOK || meB["user"].(map[string]any)["email_verified"].(bool) {
		t.Fatalf("user B must remain unverified, got status=%d payload=%v", resp.StatusCode, meB)
	}

	// Resend on already-verified user returns 409.
	advanceTime(61 * time.Second)
	resp, _ = doJSON(clientA1, http.MethodPost, "/api/v1/auth/email/resend", map[string]any{}, csrfA1)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on resend for verified user, got %d", resp.StatusCode)
	}

	// 4. Expired verification token rejected (using user B).
	expRaw, expHash, _ := identity.GenerateAccountToken()
	if _, err := repo.IssueAccountToken(ctx, getUserID(t, ownerDB, emailB), identity.TokenPurposeEmailVerification, expHash, clock().Add(-25*time.Hour), clock().Add(-time.Hour)); err != nil {
		t.Fatalf("seed expired verification token: %v", err)
	}
	resp, _ = doJSON(newClient(), http.MethodPost, "/api/v1/auth/email/verify", map[string]any{"token": expRaw}, "")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on expired verification token, got %d", resp.StatusCode)
	}

	// Hourly resend cap enforced (5 tokens/hour) on user B.
	bID := getUserID(t, ownerDB, emailB)
	for i := 0; i < 4; i++ {
		_, h, _ := identity.GenerateAccountToken()
		if _, err := repo.IssueAccountToken(ctx, bID, identity.TokenPurposeEmailVerification, h, clock().Add(-time.Duration(10+i*5)*time.Minute), clock().Add(23*time.Hour)); err != nil {
			t.Fatalf("seed resend token %d: %v", i, err)
		}
	}
	// Already has 1 initial + 4 seeded = 5 in the last hour.
	if err := svc.RequestEmailVerification(ctx, bID, "en"); !errors.Is(err, identity.ErrResendLimitExceeded) {
		t.Fatalf("expected ErrResendLimitExceeded after 5/hour, got %v", err)
	}

	// 7. Forgot password: identical 200 JSON for existing vs unknown email.
	respKnown, bodyKnown := doJSON(newClient(), http.MethodPost, "/api/v1/auth/password/forgot", map[string]any{"email": emailA, "locale": "ar"}, "")
	svc.WaitPendingEmails()
	respUnknown, bodyUnknown := doJSON(newClient(), http.MethodPost, "/api/v1/auth/password/forgot", map[string]any{"email": "nonexistent-xyz@example.tn", "locale": "ar"}, "")
	if respKnown.StatusCode != http.StatusOK || respUnknown.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for both known (%d) and unknown (%d) forgot-password requests", respKnown.StatusCode, respUnknown.StatusCode)
	}
	if bodyKnown["status"] != bodyUnknown["status"] || bodyKnown["message"] != bodyUnknown["message"] {
		t.Fatalf("forgot-password response differed between known and unknown: %v vs %v", bodyKnown, bodyUnknown)
	}

	resetMsgA, ok := mailer.lastTo(emailA)
	if !ok {
		t.Fatal("expected password reset email")
	}
	if !strings.Contains(resetMsgA.HTMLBody, `dir="rtl"`) {
		t.Errorf("expected Arabic RTL HTML body for reset email")
	}
	resetTokA := extractTokenFromEmail(t, resetMsgA)

	// 12. Reset token rejected by email verification endpoint.
	resp, _ = doJSON(newClient(), http.MethodPost, "/api/v1/auth/email/verify", map[string]any{"token": resetTokA}, "")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("reset token must be rejected by email/verify, got %d", resp.StatusCode)
	}

	// 9. Validate reset token is read-only (calling twice still passes).
	for i := 0; i < 2; i++ {
		resp, valPayload := doJSON(newClient(), http.MethodPost, "/api/v1/auth/password/validate", map[string]any{"token": resetTokA}, "")
		if resp.StatusCode != http.StatusOK || valPayload["valid"] != true {
			t.Fatalf("validate attempt %d failed: status=%d payload=%v", i, resp.StatusCode, valPayload)
		}
	}

	// 10. Invalid password fails WITHOUT consuming reset token.
	resp, _ = doJSON(newClient(), http.MethodPost, "/api/v1/auth/password/reset", map[string]any{"token": resetTokA, "new_password": "short"}, "")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on short password, got %d", resp.StatusCode)
	}
	resp, _ = doJSON(newClient(), http.MethodPost, "/api/v1/auth/password/validate", map[string]any{"token": resetTokA}, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("reset token must remain valid after password validation failure, got %d", resp.StatusCode)
	}

	// 17. Concurrent password reset consumption: exactly 1 succeeds, others get ErrTokenInvalid.
	var resetWins atomic.Int32
	var resetLosses atomic.Int32
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := svc.ResetPassword(ctx, resetTokA, newPasswordA, "en"); err == nil {
				resetWins.Add(1)
			} else if errors.Is(err, identity.ErrTokenInvalid) {
				resetLosses.Add(1)
			} else {
				t.Errorf("unexpected concurrent ResetPassword error: %v", err)
			}
		}()
	}
	wg.Wait()
	svc.WaitPendingEmails()
	if resetWins.Load() != 1 || resetLosses.Load() != 3 {
		t.Fatalf("concurrent reset expected 1 win / 3 losses, got %d / %d", resetWins.Load(), resetLosses.Load())
	}

	// 11. Reusing reset token fails.
	resp, _ = doJSON(newClient(), http.MethodPost, "/api/v1/auth/password/reset", map[string]any{"token": resetTokA, "new_password": "AnotherPassword#2026"}, "")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("reused reset token must return 400, got %d", resp.StatusCode)
	}

	// Confirm password-changed notification was sent.
	changedMsg, ok := mailer.lastTo(emailA)
	if !ok || !strings.Contains(changedMsg.Subject, "changed") {
		t.Fatalf("expected password-changed notification email, got %+v", changedMsg)
	}

	// 14. All previous sessions for A are authoritatively revoked!
	resp, _ = doJSON(clientA1, http.MethodGet, "/api/v1/auth/me", nil, "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("session A1 must be revoked after password reset, got %d", resp.StatusCode)
	}
	resp, _ = doJSON(clientA2, http.MethodGet, "/api/v1/auth/me", nil, "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("session A2 must be revoked after password reset, got %d", resp.StatusCode)
	}

	// 15. User B's session remains completely active!
	resp, _ = doJSON(clientB, http.MethodGet, "/api/v1/auth/me", nil, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("user B session must stay active after A resets password, got %d", resp.StatusCode)
	}

	// 11b. Old password fails, new password succeeds, and email verification state preserved.
	resp, _ = doJSON(newClient(), http.MethodPost, "/api/v1/auth/login", map[string]any{"email": emailA, "password": passwordA}, "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old password must fail after reset, got %d", resp.StatusCode)
	}
	resp, loginAfterReset := doJSON(newClient(), http.MethodPost, "/api/v1/auth/login", map[string]any{"email": emailA, "password": newPasswordA}, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("new password login failed: status=%d payload=%v", resp.StatusCode, loginAfterReset)
	}
	if !loginAfterReset["user"].(map[string]any)["email_verified"].(bool) {
		t.Fatal("email_verified must remain true after password reset")
	}

	// 18. Email provider failure resilience: signup & forgot-password still succeed.
	mailer.failNext.Store(true)
	resp, _ = doJSON(newClient(), http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email": emailFail, "name": "Resilient User", "password": passwordA,
	}, "")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("registration must succeed even if SMTP fails, got %d", resp.StatusCode)
	}
	resp, _ = doJSON(newClient(), http.MethodPost, "/api/v1/auth/password/forgot", map[string]any{"email": emailFail}, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("forgot-password must succeed even if SMTP fails, got %d", resp.StatusCode)
	}
	svc.WaitPendingEmails()
	mailer.failNext.Store(false)

	// 20. Log hygiene: zero raw tokens, raw passwords, or plaintext emails in audit logs!
	logs := safeBuf.String()
	for _, secret := range []string{verifyTok1, verifyTok2, resetTokA, passwordA, newPasswordA, passwordB, emailA, emailB, emailFail} {
		if strings.Contains(logs, secret) {
			t.Fatalf("audit logs leaked sensitive value (len=%d)", len(secret))
		}
	}
}

type syncBuffer struct {
	mu  *sync.Mutex
	buf *bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func itoa(n int64) string {
	return strconv.FormatInt(n, 10)
}

func getUserID(t *testing.T, ownerDB *database.DB, email string) string {
	t.Helper()
	var id string
	if err := ownerDB.Pool().QueryRow(context.Background(), `SELECT id::text FROM users WHERE email = $1`, email).Scan(&id); err != nil {
		t.Fatalf("lookup user id for %s: %v", email, err)
	}
	return id
}
