# Delivery Credentials Encryption — Key Management Runbook

This runbook covers operational procedures for `DELIVERY_CREDENTIALS_KEY`, `DELIVERY_CREDENTIALS_KEY_ID`, and `DELIVERY_CREDENTIALS_LEGACY_KEYS` protecting merchant carrier API secrets in `public.store_delivery_integrations`.

> **Never commit real keys to Git, Docker images, CI logs, or PostgreSQL backups stored unencrypted alongside the database.**

---

## 1. Encryption Design

- **Algorithm:** AES-256-GCM (Go standard library `crypto/aes` + `crypto/cipher`).
- **Key size:** Exactly **32 raw bytes** (256 bits), encoded as base64.
- **Nonce:** Fresh random 96-bit nonce (`crypto/rand`) per encryption operation.
- **Ciphertext format:** `v1:<key_id>:<base64(nonce|ciphertext|tag)>`.
- **Associated Authenticated Data (AAD):** `<tenant_id>:<store_id>:<integration_id>` — prevents transplanting an encrypted secret from one tenant/store/row to another.
- **Failure mode:** When `DELIVERY_CREDENTIALS_KEY` is absent, `crypto.UnconfiguredSealer` fails closed (`503 encryption_unavailable`). Existing API endpoints continue serving unrelated traffic safely.

---

## 2. Key Generation

Generate a cryptographically secure 256-bit key on a trusted workstation or secrets manager:

```bash
openssl rand -base64 32
```

Assign a monotonic, colon-free key identifier (up to 64 chars), e.g. `k2026_01`, `k2026_02`.

---

## 3. Secure Environment Configuration

Store outside the repository and database (e.g. `/opt/arbah/.env.production` with `chmod 600 root:root`, or a dedicated secret manager):

```dotenv
DELIVERY_CREDENTIALS_KEY_ID=k2026_01
DELIVERY_CREDENTIALS_KEY=<base64-encoded-32-byte-key>
# Optional during rotation only:
DELIVERY_CREDENTIALS_LEGACY_KEYS=
```

Verify that:
- The Go API container receives these variables via runtime environment, never Dockerfile `ENV`/`ARG`.
- Backups of `.env.production` are encrypted independently via Restic (`backup-config.sh`) with an offsite password **separate** from the database backup role.

---

## 4. Backup and Recovery

- Back up `DELIVERY_CREDENTIALS_KEY` and `DELIVERY_CREDENTIALS_KEY_ID` (plus any active `DELIVERY_CREDENTIALS_LEGACY_KEYS`) inside your encrypted config backup **and** your team password manager / hardware-backed vault.
- Test restoring a staging copy of `.env.production` periodically and verifying that an encrypted test integration decrypts cleanly (`POST /api/v1/delivery/integrations/:id/test`).

---

## 5. Zero-Downtime Key Rotation

Arbah's AES-256-GCM keyring decrypts existing rows by their stored `credentials_key_id` prefix while sealing all new/updated rows under the active primary key:

1. Generate a new 32-byte key (`k2026_02`).
2. Move the previous primary key into `DELIVERY_CREDENTIALS_LEGACY_KEYS`:
   ```dotenv
   DELIVERY_CREDENTIALS_KEY_ID=k2026_02
   DELIVERY_CREDENTIALS_KEY=<new-base64-key>
   DELIVERY_CREDENTIALS_LEGACY_KEYS=k2026_01:<old-base64-key>
   ```
3. Restart `api` (and `worker` once tracking sync runs there). New writes seal under `k2026_02`; existing `k2026_01` rows remain readable seamlessly.
4. Re-encrypt all rows still referencing `k2026_01` (via merchant credential update or a privileged maintenance re-seal job executing `Open` → `Seal` under `k2026_02` inside `WithTenantTx`).
5. Confirm zero active rows remain on the old key:
   ```sql
   SELECT credentials_key_id, COUNT(*)
   FROM public.store_delivery_integrations
   WHERE credentials_ciphertext IS NOT NULL
   GROUP BY credentials_key_id;
   ```
6. Remove `k2026_01` from `DELIVERY_CREDENTIALS_LEGACY_KEYS` and restart `api`.

---

## 6. Emergency Key Compromise Procedure

1. **Contain immediately:** Generate a new key (`k_emerg_1`), move the compromised key to `DELIVERY_CREDENTIALS_LEGACY_KEYS` only temporarily if needed to identify affected integrations (or remove it outright to stop all carrier API calls immediately).
2. **Audit scope:** Inspect `store_delivery_integrations` for all rows with `credentials_key_id = '<compromised>'` and review access logs for unauthorized exports or anomalous carrier calls.
3. **Notify affected merchants:** Instruct every merchant with an active integration on the compromised key to **revoke and regenerate their API key inside their carrier portal** (Navex / First Delivery Group).
4. **Rotate carrier tokens:** Merchants re-enter the newly issued carrier keys via **Settings → Delivery Companies → Rotate / Edit** (or Arbah disconnects compromised integrations via `POST /disconnect` to wipe ciphertext immediately).
5. **Retire compromised key:** Remove it from `DELIVERY_CREDENTIALS_LEGACY_KEYS` and rotate any co-located infrastructure secrets (`DB_APP_PASSWORD`, `CSRF_SECRET`, `REDIS_PASSWORD`, `S3_SECRET_ACCESS_KEY`) if the host environment itself was exposed.

---

## 7. What Happens If the Key Is Lost Permanently

- Stored `credentials_ciphertext` values **cannot be decrypted** (AES-256-GCM provides no backdoor).
- Orders, historical `shipments`, `tracking_number`s, `cod_*` amounts, `shipment_events`, and `payment_transactions` remain **100% intact and readable** (they are not encrypted with this key).
- **Recovery steps:**
  1. Generate and deploy a new `DELIVERY_CREDENTIALS_KEY` + new `DELIVERY_CREDENTIALS_KEY_ID`.
  2. Merchants disconnect affected integrations (or run a maintenance update clearing `credentials_ciphertext`, `credentials_key_id`, and setting `connection_status = 'disconnected'`, `enabled = false`).
  3. Merchants reconnect their accounts by re-entering their API credentials from their carrier portal.
