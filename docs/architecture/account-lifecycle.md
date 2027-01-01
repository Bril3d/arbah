# Account Lifecycle Architecture (Email Verification & Password Reset)

This document describes Arbah's production-minded merchant account lifecycle implemented in Milestone M1: email verification, resend verification, forgot password, reset password, secure token storage, transactional email delivery, and authoritative session revocation.

## 1. Schema (`00032_create_account_lifecycle_tokens.sql`)

- **`public.users.email_verified_at TIMESTAMPTZ NULL`**: Server-managed verification timestamp (`NULL` = unverified). API responses project `email_verified` (`boolean`) and `email_verified_at` (optional ISO-8601 timestamp).
- **`public.account_tokens`**: Pre-tenant platform identity table (same scope as `users`, `user_credentials`, and `sessions`; no tenant RLS because recovery precedes tenant context).
  - `purpose`: `CHECK (purpose IN ('email_verification', 'password_reset'))`
  - `token_hash`: 64-char lowercase SHA-256 hex digest (`UNIQUE`). Raw tokens are **never** persisted.
  - `expires_at > created_at`, `consumed_at`, `revoked_at`, `created_at`.
  - Partial index on active `(user_id, purpose, created_at DESC)` and expiry index for future cleanup.
  - Reversible `Down` migration drops `account_tokens` and `users.email_verified_at`.

## 2. Token Security & Lifecycle Policy

| Purpose | Entropy | Persistence | TTL | Resend Cooldown | Hourly Cap | Single-Use |
| --- | --- | --- | --- | --- | --- | --- |
| `email_verification` | 32 bytes CSPRNG (`crypto/rand`, base64url) | SHA-256 hex | 24 hours | 60 seconds | 5 / user / hour | Yes (atomic `UPDATE ... WHERE consumed_at IS NULL AND revoked_at IS NULL AND expires_at > NOW()`) |
| `password_reset` | 32 bytes CSPRNG (`crypto/rand`, base64url) | SHA-256 hex | 1 hour | 60 seconds (silent suppression) | 5 / user / hour (silent suppression) | Yes (atomic consume inside password update tx) |

- Issuing a new token atomically revokes prior unconsumed tokens for the same `(user_id, purpose)`.
- Verification tokens cannot be used for password reset, and reset tokens cannot verify email addresses.
- Password validation runs before consuming reset tokens; read-only token validation (`POST /auth/password/validate`) runs before Argon2id hashing to protect the bounded Argon2id concurrency budget (`AUD-008`).

## 3. API Endpoints (`/api/v1/auth`)

| Method & Path | Auth / CSRF | Rate Limit | Behavior |
| --- | --- | --- | --- |
| `POST /email/verify` | Public | IP bucket | Consumes valid `email_verification` token, sets `email_verified_at = COALESCE(email_verified_at, NOW())`, revokes sibling verification tokens. |
| `POST /email/resend` | Session + CSRF | IP bucket + DB 60s cooldown + 5/h cap | Returns `409 already_verified` if verified, `429` if cooling down or capped, otherwise rotates token and queues email. |
| `POST /password/forgot` | Public | IP bucket + SHA-256 hashed-email bucket | Always returns identical `200 OK` JSON for valid-syntax emails (known or unknown) and dispatches asynchronously to prevent enumeration. |
| `POST /password/validate` | Public | IP bucket | Read-only check returning `200 { valid: true }` or `400 invalid_token`. Never consumes the token. |
| `POST /password/reset` | Public | IP bucket | Validates password (`8–128` chars, non-blank), atomically consumes reset token, updates Argon2id hash, revokes sibling reset tokens, **authoritatively revokes all active PostgreSQL `sessions` for that user**, clears cookies, and sends a security notification email. |
| `GET /session` / `GET /me` | Optional / Required | — | Include live `email_verified` and `email_verified_at`. |

## 4. Session Revocation Authority

Arbah stores sessions strictly in **PostgreSQL `public.sessions`** (not Redis). On password reset, `UPDATE sessions SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL` runs inside the same transaction as the password hash update, immediately invalidating every existing device session.

## 5. Authorization Matrix (Unverified Merchants)

During the initial launch phase (while external production SMTP is pending), unverified merchants are **not blocked** from signing in, onboarding, managing stores/themes/products, previewing privately, or publishing. A non-blocking reminder banner (`EmailVerificationBanner`) with a 60-second resend cooldown is displayed in `AdminShell` and `StoreSelectorPage`.

## 6. Transactional Email Delivery (`internal/platform/mail`)

- Provider-independent `mail.Mailer` interface with:
  - `SMTPMailer` (Go stdlib `net/smtp`, supports `none`, `starttls`, `tls` with `TLS >= 1.2`, CRLF header sanitization, UTF-8 multipart/alternative plain-text + HTML).
  - `NoopMailer` (dev/test only when `MAIL_PROVIDER=disabled`).
- Localized EN, FR, and AR (`dir="rtl"`) templates escaped with `html/template`; zero external tracking pixels, fonts, or scripts.
- Bounded async dispatch (max 8 concurrent sends, `context.WithoutCancel`, 3 attempts with short backoff). SMTP failures are logged without failing signup or password reset requests.
- Audit events (`auth.email_verification_requested`, `auth.email_verified`, `auth.email_verification_failed`, `auth.password_reset_requested`, `auth.password_reset_completed`, `auth.password_reset_failed`, `auth.sessions_revoked`) log `user_id` and SHA-256 `email_digest` — never raw tokens, passwords, hashes, cookies, CSRF tokens, SMTP secrets, or plaintext emails.

## 7. Local Development (Mailpit) & Production Configuration

`compose.override.yaml` runs `axllent/mailpit:v1.22` bound to `127.0.0.1`:
- SMTP capture: `127.0.0.1:1025` (internal Docker hostname `mailpit:1025`)
- Web UI / JSON API: `http://127.0.0.1:8025` (`/api/v1/messages`)

Environment variables:
- `MAIL_PROVIDER`: `smtp` or `disabled` (must be `smtp` in `production`)
- `MAIL_FROM_ADDRESS`, `MAIL_FROM_NAME`
- `MAIL_BASE_URL`: Admin frontend origin (must be `https://` in `production`)
- `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_TIMEOUT`
- `SMTP_TLS_MODE`: `none` (dev/test only), `starttls`, or `tls` (required in `staging`/`production`)

## 8. Admin Frontend Routes

- `/forgot-password`, `/reset-password`, `/verify-email` are public routes in `apps/admin`.
- Reset/verify pages read `?token=` once into React state and immediately strip it from the URL via `window.history.replaceState` so tokens do not persist in browser history.
- Tokens are never stored in `localStorage` or `sessionStorage`.

## 9. Remaining Production Prerequisites (Not Yet Verified)

- **External SMTP provider credentials** (Resend, Postmark, AWS SES, Brevo, etc.) with SPF, DKIM, and DMARC records on the sending domain are not yet configured or live-tested. Only local Mailpit SMTP delivery has been verified.
- Production `compose.prod.yaml` must supply `MAIL_PROVIDER=smtp`, `SMTP_TLS_MODE=starttls|tls`, HTTPS `MAIL_BASE_URL`, and SMTP credentials.
- Automated periodic cleanup of expired `account_tokens` rows can be scheduled alongside cart cleanup.
