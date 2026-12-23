# Product Media & S3-Compatible Object Storage

This document describes the provider-independent S3-compatible object storage layer, local MinIO setup, Cloudflare R2 production compatibility, database schema, and secure upload verification workflow implemented in Milestone 9 (`feat/product-media-storage`).

---

## 1. Architecture Overview

- **Storage abstraction (`services/api/internal/platform/storage`):** Defines `storage.ObjectStorage` (`PresignPutObject`, `PresignGetObject`, `HeadObject`, `GetObjectBounded`, `DeleteObject`, `ObjectExists`, `ObjectURL`) backed by `aws-sdk-go-v2/service/s3`.
- **Business isolation (`services/api/internal/modules/media`):** Interacts solely with `storage.ObjectStorage` — zero direct MinIO or Cloudflare R2 dependencies.
- **No binaries in PostgreSQL:** PostgreSQL stores only verified metadata and server-generated object keys in `public.media`; image files live exclusively in S3-compatible object storage.

### Local MinIO vs. Production Cloudflare R2

| Setting | Local Development (MinIO) | Production (Cloudflare R2) |
| --- | --- | --- |
| `S3_PROVIDER` | `minio` | `r2` |
| `S3_ENDPOINT` | `http://minio:9000` (inside Docker) / `http://127.0.0.1:9000` (host) | `https://<ACCOUNT_ID>.r2.cloudflarestorage.com` |
| `S3_PRESIGN_ENDPOINT` | `http://127.0.0.1:9000` (browser-reachable SigV4 host) | *(unset — defaults to `S3_ENDPOINT`)* |
| `S3_REGION` | `us-east-1` | `auto` |
| `S3_USE_PATH_STYLE` | `true` | `false` |
| `S3_BUCKET` | `arbah-media` | Production R2 bucket |

---

## 2. Local MinIO Operations (Docker Compose)

Local MinIO (`cgr.dev/chainguard/minio`, pinned by SHA-256 digest, non-root UID `65532`) and its idempotent bucket initializer (`minio-init`) are configured in [compose.override.yaml](file:///d:/Dev/Arbah/compose.override.yaml) and bypassed in production ([compose.prod.yaml](file:///d:/Dev/Arbah/compose.prod.yaml)).

- **Start stack (including MinIO & bucket init):**
  ```powershell
  docker compose up -d --build
  ```
- **Inspect MinIO health & bucket:**
  ```powershell
  docker compose ps minio minio-init
  docker compose exec -T minio /bin/sh -c 'mc --config-dir /tmp/mc alias set local http://127.0.0.1:9000 "$MINIO_ROOT_USER" "$MINIO_ROOT_PASSWORD" >/dev/null && mc --config-dir /tmp/mc ls local && mc --config-dir /tmp/mc anonymous get local/arbah-media'
  ```
- **Localhost-only ports:** S3 API on `127.0.0.1:9000`, MinIO Console on `127.0.0.1:9001` (never exposed publicly). Bucket `arbah-media` is initialized as `private` (`mc anonymous set none`).
- **Stop without deleting `minio_data` volume:**
  ```powershell
  docker compose down
  ```

---

## 3. Secure Upload Workflow

1. Client calls `POST /api/v1/media/upload-authorizations` (`RequireAuth` + `RequireValidCSRF` + `store:manage`) with `filename`, `mime_type` (`image/jpeg`, `image/png`, `image/webp`, `image/gif`), `file_size_bytes` (`<= MEDIA_MAX_FILE_SIZE_BYTES`), and optional `alt_text`.
2. API generates a server-side UUIDv4 `id` and `object_key = tenants/<tenantID>/stores/<storeID>/media/<id><ext>`, creates a `pending` row in `public.media` with `expires_at`, and issues a short-lived (`S3_PRESIGN_TTL`, default `5m`) presigned `PUT` URL bound to `Content-Type` and `Content-Length`.
3. Client uploads the image bytes directly to MinIO/R2 using the presigned `PUT` URL.
4. Client calls `POST /api/v1/media/:id/complete`.
5. API verifies the media record is owned by the authorized store, unexpired, and not failed (`ready` returns idempotently), checks object existence and exact byte size via `HeadObject`, reads bounded bytes via `GetObjectBounded`, validates actual magic bytes (`http.DetectContentType`) and image dimensions (`image.DecodeConfig`), and transitions the record to `ready` (or marks `failed` and deletes invalid/spoofed objects from storage).

### Endpoints

| Endpoint | Method | Permission | Purpose |
| --- | --- | --- | --- |
| `/api/v1/media/upload-authorizations` | `POST` | `store:manage` | Authorize upload & return presigned PUT URL |
| `/api/v1/media/:id/complete` | `POST` | `store:manage` | Verify uploaded object & mark `ready` (idempotent if already `ready`) |
| `/api/v1/media` | `GET` | `store:read` | List store media (`?status=`, `?page=`, `?limit=`) |
| `/api/v1/media/:id` | `GET` | `store:read` | Retrieve single store media record |
| `/api/v1/media/:id` | `PATCH` | `store:manage` | Update `alt_text` |
| `/api/v1/media/:id` | `DELETE` | `store:manage` | Delete DB record and underlying object atomically |
