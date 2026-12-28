# Arbah — Tunisian Delivery Provider Requirements & Implementation Readiness

**Date:** 2026-12-28
**Branch:** `feat/multi-carrier-delivery`
**Business Model:** Each merchant connects their **own** carrier account and commercial agreement. Arbah does **not** operate centralized carrier accounts, share API keys across merchants, or collect delivery fees on behalf of merchants.

---

## 1. Navex Delivery (`navex.tn`)

**Status: `BLOCKED — CARRIER DOCUMENTATION REQUIRED`**

| Requirement | Status / Known Information |
| --- | --- |
| Official documentation URL | Not publicly published; Navex documents its API and webhooks inside the authenticated shipper portal (or via `contact@navex.tn` / `+216 31 26 26 26`). |
| Authentication method | Unverified — portal-issued headers/keys described publicly, exact header name and format unconfirmed. |
| Required credentials | Expected API key / token (exact field names require official spec). |
| Sandbox availability | Unknown — confirm whether a test environment or test-account flag exists. |
| Shipment creation requirements | Confirm endpoint, HTTP method, payload schema, item descriptions, fragile/exchange flags, and response fields (shipment ID, barcode/tracking number, delivery fee). |
| Address & phone formats | Confirm Tunisia governorate/delegation/locality enums and phone format (`+216XXXXXXXX` vs 8-digit local). |
| COD support & required fields | Confirm exact COD amount field name, decimal vs millimes (`TND`), and whether zero-COD prepaid parcels are supported. |
| Label generation support | Confirm PDF/URL format, expiration/auth requirements, and thermal A6 vs A4 options. |
| Tracking support | Confirm active polling endpoint, batch limits, and complete status-code enum mapping. |
| Webhook support & signature validation | Confirm payload format, retry schedule, custom-header auth or HMAC signing scheme, timestamp/replay protection, and event IDs. |
| Cancellation support | Confirm endpoint, allowed pre-pickup statuses, and error codes. |
| Return / exchange support | Confirm whether return parcels (`retour`) or exchanges (`échange`) use separate endpoints or flags. |
| Rate limits | Unknown — confirm requests/minute and burst ceilings. |
| Known limitations | No official spec or authorized sandbox/merchant credentials exist in the Arbah repository. |

### Exact Information Needed from Navex
1. Official OpenAPI / Postman / PDF API reference (production + sandbox base URLs).
2. Exact authentication headers and merchant credential issuance process.
3. Complete list of status codes, governorate/delegation reference lists, and COD field precision rules (dinars vs millimes).
4. Webhook signature/header verification specification and sample signed payloads.
5. Label retrieval contract (URL TTL vs binary PDF).
6. Authorized sandbox or test shipper credentials for end-to-end verification.

---

## 2. First Delivery Group Tunisia (`firstdeliverygroup.com`)

**Status: `IMPLEMENTED — SANDBOX / LIVE CREDENTIAL VERIFICATION PENDING`**

Registered provider ID: **`first_delivery_group`** (replaces the earlier unavailable `first_delivery` placeholder). See [FIRST_DELIVERY_GROUP.md](file:///d:/Dev/Arbah/docs/integrations/FIRST_DELIVERY_GROUP.md) for full endpoint documentation, discrepancy notes, rate limits, and open questions.

| Requirement | Status / Verified Information |
| --- | --- |
| Official documentation URL | `https://www.firstdeliverygroup.com/api/v2/documentation` |
| Production base URL | `https://www.firstdeliverygroup.com/api/v2` (fixed in code; merchant override disallowed) |
| Authentication method | `Authorization: Bearer <merchant_token>` stored per-store with AES-256-GCM encryption |
| Localities endpoint | `GET /localities` cached in `public.delivery_provider_localities` (preserved on carrier outage) |
| Shipment creation | `POST /create` (primary endpoint; changelog discrepancy `/order/create` documented) |
| COD ceiling & rules | `Produit.prix` = authoritative outstanding COD including delivery fees (`0.00–999.00 DT`); `> 999.00 DT` and unconfirmed prepaid zero-COD orders fail closed |
| Label generation | Creation returns `result.link`, validated strictly (`https://www.firstdeliverygroup.com` only, no token params) |
| Tracking support | Active polling via `POST /etat` (21 documented codes mapped; unknown → `unknown`, never `delivered`) + `POST /filter` helper + durable `delivery.tracking_sync` worker handler |
| Webhooks | Not documented in API v2 (`Capabilities.Webhooks = false`; no fake webhook endpoint) |
| Cancellation | `PUT /bulk-cancellation` (max 100 barcodes, pending-only, partial-success safe) |
| Pickup batches | `POST /pickup` and `POST /request-print/{pickupId}` persisted in `public.delivery_pickup_batches` (`FORCE RLS`) |
| Bulk creation | `POST /bulk-create` intentionally deferred in this milestone |
| COD collection/remittance | Not documented in API v2 (`CODCollectionTrack = false`, `CODRemittanceTrack = false`; manual reconciliation only) |
| Rate limits | Distributed per-integration PostgreSQL limiter (`create`: 1/10s, `etat`: 1/1s, `filter`: 2/10s) |
| Live verification | **PENDING** authorized merchant credentials (verified against `httptest` mock server and isolated PostgreSQL DB) |

---

## 3. Automated Test Provider (`mock_carrier`)

- Exists **exclusively** inside `services/api/internal/modules/delivery/integration_test.go` (`//go:build integration`).
- **Never** registered in production (`cmd/api/main.go` registers only `delivery.DefaultProviders()`).
- Used solely to verify encryption, RLS isolation, idempotency, COD derivation, failure handling, HMAC signature verification, duplicate event deduplication, and out-of-order status guards.
