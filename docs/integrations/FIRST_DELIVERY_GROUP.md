# First Delivery Group Tunisia Integration (`first_delivery_group`)

**Status:** `IMPLEMENTED — SANDBOX / LIVE CREDENTIAL VERIFICATION PENDING`  
**Official Docs:** `https://www.firstdeliverygroup.com/api/v2/documentation`  
**Production Base URL:** `https://www.firstdeliverygroup.com/api/v2` (fixed in code; merchants cannot supply arbitrary base URLs)  
**Authentication:** `Authorization: Bearer <merchant_token>` (store-owned, encrypted with AES-256-GCM keyring, bound via AAD to `(tenant_id, store_id, integration_id)`)

---

## 1. Architecture & Multi-Tenant Model

- Each Arbah merchant connects their **own** First Delivery Group account via **Settings → Delivery Companies**.
- Arbah never stores centralized carrier tokens, shares credentials across merchants, logs raw tokens, passes tokens in URLs, or follows HTTP redirects that could forward `Authorization` headers.
- Provider capability flags accurately reflect the official v2 documentation:
  - `test_connection`: `true` (`GET /localities`)
  - `create_shipment`: `true` (`POST /create`)
  - `cancel_shipment`: `true` (`PUT /bulk-cancellation`)
  - `track_shipment`: `true` (`POST /etat`)
  - `get_label`: `false` (label `link` returned on creation; standalone retrieval endpoint unconfirmed)
  - `webhooks`: `false` (API v2 uses polling, not webhooks — no fake webhook endpoint is registered)
  - `cod_collection_tracking`: `false` (manual reconciliation required)
  - `cod_remittance_tracking`: `false` (manual reconciliation required)
  - `idempotency_keys`: `false` (enforced server-side by Arbah attempt idempotency)

---

## 2. Implemented Endpoints

| Operation | Method & Path | Notes |
| --- | --- | --- |
| Load localities & test auth | `GET /localities` | Supports top-level array or `{isError, result}` envelope. Empty/malformed responses are rejected without wiping cached rows in `delivery_provider_localities`. |
| Create single COD shipment | `POST /create` | Sends `Client` (including mandatory `locality_id`) and `Produit` (`prix`, `estFragile: "oui"/"non"`, `ouvrirColis: "oui"/"non"`, `nombreEchange`, `commentaire`). No automatic retry on timeout/network failure. |
| Track shipment | `POST /etat` | Sends `{"barCode": "..."}`. Parses numeric `state`, string `state`, or `stateCode`. All 21 documented codes mapped; unknown codes map to `unknown` (never `delivered`). |
| Reconciliation filter | `POST /filter` | Implemented in `FDGClient.FilterShipments` for batch reconciliation queries. |
| Cancel pending parcel(s) | `PUT /bulk-cancellation` | Max 100 barcodes. Checks returned processed list; omitted/locked barcodes fail closed with `409 Conflict`. |
| Request pickup manifest | `POST /pickup` | Persists batch in `public.delivery_pickup_batches` (`FORCE RLS`), moves eligible shipments to `pending_pickup`, prevents duplicate assignment. |
| Print pickup receipt | `POST /request-print/{pickupId}` | Strictly validates returned `link` (`https://www.firstdeliverygroup.com` only, no credential query params). |

### Intentionally Deferred
- **`POST /bulk-create`**: Explicitly deferred in favor of single-order reliability and explicit idempotency/timeout safety.

---

## 3. Documented Rate Limits (Distributed per Integration)

Shared across API and background worker instances via `public.delivery_provider_rate_limits` and `SECURITY DEFINER` function `public.try_acquire_delivery_rate_limit`:

| Bucket | Interval | Enforcement |
| --- | --- | --- |
| `create` | 1 request / 10 seconds | Enforced before calling `POST /create` |
| `etat` | 1 request / 1 second | Enforced before calling `POST /etat` |
| `filter` | 2 requests / 10 seconds (1 / 5s) | Defined for reconciliation queries |

When rate-limited, Arbah returns `ErrProviderTransient` (`502`) with retry guidance and never blindly retries non-idempotent shipment creation.

---

## 4. Documented State Code Mapping (All 21 Codes)

| Code(s) | Normalized Arbah Status |
| --- | --- |
| `0` | `pending` |
| `1` | `in_transit` |
| `2` | `delivered` |
| `3` | `exchange` |
| `5`, `7`, `11`, `30`, `31`, `201`, `202`, `203` | `returned` |
| `6`, `104` | `cancelled` |
| `8`, `20`, `204` | `exception` |
| `100`, `101`, `102` | `pending_pickup` |
| `103` | `picked_up` |
| Anything else | `unknown` (preserves previous known status; records immutable event) |

---

## 5. Known Limitations, Discrepancies & Questions for First Delivery Group

1. **`/create` vs `/order/create` endpoint discrepancy:** Primary API documentation specifies `POST /create`, while a changelog entry mentions `/order/create`. Arbah calls `POST /create`; confirm against a live merchant account.
2. **Prepaid zero-COD parcels (`prix: 0`):** Because API v2 does not explicitly confirm prepaid zero-collection behavior, Arbah rejects non-COD orders with `400 order_ineligible` (`ErrOrderIneligible`).
3. **COD ceiling (`999.00 DT`):** `Produit.prix` is validated server-side against `0.00–999.00 DT`; orders above `999.00 DT` fail closed before calling the carrier.
4. **No webhooks / no COD remittance API:** Active polling runs via `delivery.tracking_sync` in `cmd/worker`; COD collection and remittance must be reconciled manually via `POST /api/v1/delivery/shipments/:id/cod-reconcile` (which never mutates the customer `payment_transactions` ledger).
5. **Label/receipt link lifetime:** All returned links must match `https://www.firstdeliverygroup.com` with no userinfo, non-443 port, or credential query parameters (`token`, `api_key`, `authorization`, `bearer`). Confirm whether links expire or require merchant cookies.
6. **Sandbox credentials:** Confirm whether a dedicated staging host or test token exists before live merchant rollout.
