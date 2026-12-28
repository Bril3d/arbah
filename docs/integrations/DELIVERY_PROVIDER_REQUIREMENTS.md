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

**Status: `BLOCKED — CARRIER DOCUMENTATION REQUIRED`**

> [!WARNING]
> Public web searches return API docs for **`api.firstdelivery.com`** (with `f1rst_k1_...` bearer keys). It is **NOT confirmed** whether `firstdelivery.com` is affiliated with Tunisian **First Delivery Group** (`firstdeliverygroup.com` / `fournisseur.firstdeliverygroup.com`). **Do NOT integrate against `api.firstdelivery.com` until First Delivery Group Tunisia confirms the authoritative base URL in writing.**

| Requirement | Status / Known Information |
| --- | --- |
| Official documentation URL | Postman collection / merchant docs referenced via First Delivery Group Tunisia merchant dashboard (`fournisseur.firstdeliverygroup.com`). Direct authoritative OpenAPI/Postman URL not supplied. |
| Authentication method | Unverified for `firstdeliverygroup.com` (confirm bearer token vs custom header vs login token). |
| Required credentials | Expected merchant API token from supplier portal (exact fields unconfirmed). |
| Sandbox availability | Unknown for `firstdeliverygroup.com`. |
| Shipment creation requirements | Confirm endpoint, request schema, parcel count, product designation, dimensions/weight, and exchange/return flags. |
| Address & phone formats | Confirm exact Tunisia governorate/delegation spellings/codes and required secondary phone fields. |
| COD support & required fields | Confirm exact currency/unit (`TND` decimals vs millimes), collection reporting, and remittance statement endpoints. |
| Label generation support | Confirm whether creation returns a printable PDF/URL (`bordereau`) and whether links expire or require auth. |
| Tracking support | Confirm tracking/barcode lookup endpoint, status dictionary, and history array format. |
| Webhook support & signature validation | Confirm availability, payload schema, HMAC/signature header, replay window, and delivery retries. |
| Cancellation support | Confirm deletion/cancellation endpoint and state restrictions. |
| Return / exchange support | Confirm return/exchange parcel flow and COD adjustment rules. |
| Rate limits | Unknown. |
| Known limitations | No official `firstdeliverygroup.com` spec or authorized credentials exist in the repository. |

### Exact Information Needed from First Delivery Group Tunisia
1. Official Postman collection / API documentation directly from `firstdeliverygroup.com` (confirming exact production & sandbox base URLs).
2. Exact auth mechanism and merchant credential acquisition flow.
3. Tunisia governorate/delegation accepted values and COD precision (`TND` 2 decimals vs 3 decimals vs integer millimes).
4. Tracking status mapping, label download contract, and cancellation rules.
5. Webhook documentation (if offered) with signature verification details, plus COD remittance reporting API (if offered).
6. Authorized test/sandbox merchant credentials.

---

## 3. Automated Test Provider (`mock_carrier`)

- Exists **exclusively** inside `services/api/internal/modules/delivery/integration_test.go` (`//go:build integration`).
- **Never** registered in production (`cmd/api/main.go` registers only `delivery.DefaultProviders()`).
- Used solely to verify encryption, RLS isolation, idempotency, COD derivation, failure handling, HMAC signature verification, duplicate event deduplication, and out-of-order status guards.
