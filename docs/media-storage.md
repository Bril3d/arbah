# Product Media & S3-Compatible Object Storage

This document describes the provider-independent S3-compatible object storage layer, local MinIO setup, Cloudflare R2 production compatibility, database schema, and secure upload verification workflow implemented in Milestone 9 (`feat/product-media-storage`).

---

## 1. Architecture Overview

- **Storage abstraction (`services/api/internal/platform/storage`):** Defines `storage.ObjectStorage` (`PresignPutObject`, `PresignGetObject`, `HeadObject`, `GetObjectBounded`, `DeleteObject`, `ObjectExists`, `ObjectURL`) backed by `aws-sdk-go-v2/service/s3`.
- **Business isolation (`services/api/internal/modules/media`):** Interacts solely with `storage.ObjectStorage` — zero direct MinIO or Cloudflare R2 dependencies.
- **No binaries in PostgreSQL:** PostgreSQL stores only verified metadata and server-generated object keys in `public.media`; image files live exclusively in S3-compatible object storage.

### Local MinIO vs. Self-Hosted Production vs. Cloudflare R2

| Setting | Local Development (MinIO) | Initial VPS Production (No R2) | Future Production (Cloudflare R2) |
| --- | --- | --- | --- |
| `S3_PROVIDER` | `minio` | `minio` (`--profile selfhosted-media`) | `r2` |
| `S3_ENDPOINT` | `http://minio:9000` (inside Docker) / `http://127.0.0.1:9000` (host) | `http://minio:9000` | `https://<ACCOUNT_ID>.r2.cloudflarestorage.com` |
| `S3_PRESIGN_ENDPOINT` | `http://127.0.0.1:9000` (browser-reachable SigV4 host) | `https://upload.example.com` (via Caddy `staging/` PUT snippet) | *(unset — defaults to `S3_ENDPOINT`)* |
| `MEDIA_PUBLIC_BASE_URL` | `http://127.0.0.1:8080` | `https://api.example.com` | `https://api.example.com` *(or CDN)* |
| `S3_REGION` | `us-east-1` | `us-east-1` | `auto` |
| `S3_USE_PATH_STYLE` | `true` | `true` | `false` |
| `S3_BUCKET` | `arbah-media` | `arbah-prod-media` (private, `minio_prod_data` volume) | Production R2 bucket |

See [Backups & Persistent Media](operations/BACKUPS.md) for production media persistence, Restic backup/restore, and switching to R2/B2 later with zero code changes.

---

## 2. Local MinIO Operations (Docker Compose)

Local MinIO (`cgr.dev/chainguard/minio`, pinned by SHA-256 digest, non-root UID `65532`) and its idempotent bucket initializer (`minio-init`) are configured in [compose.override.yaml](file:///d:/Dev/Arbah/compose.override.yaml). For self-hosted staging/production (`--profile selfhosted-media` in [compose.prod.yaml](file:///d:/Dev/Arbah/compose.prod.yaml)), `minio-init` runs [infra/minio/init-minio.sh](file:///d:/Dev/Arbah/infra/minio/init-minio.sh).

### Self-Hosted Least-Privilege MinIO Identities

| Identity | Env Vars | Attached Policy | Allowed Containers |
| --- | --- | --- | --- |
| Root / Admin | `MINIO_ROOT_USER` / `MINIO_ROOT_PASSWORD` | Built-in root | `minio` and one-shot `minio-init` **only** (never `api`, `worker`, `admin`, or browser) |
| App Runtime | `S3_ACCESS_KEY_ID` / `S3_SECRET_ACCESS_KEY` | `arbah-app-policy`: `s3:GetBucketLocation`, `s3:ListBucket` (restricted to `staging/*` and `tenants/*` prefixes), `s3:GetObject`/`PutObject`/`DeleteObject` on `staging/*` and `tenants/*` only | `api`, `worker` (`init-minio.sh` rejects reuse of `MINIO_ROOT_USER`) |
| Optional Backup | `MINIO_BACKUP_USER` / `MINIO_BACKUP_PASSWORD` | `arbah-backup-policy`: `s3:GetBucketLocation`, `s3:ListBucket` (`tenants/*` only), `s3:GetObject` (`tenants/*` only) | `backup-media.sh` only (read-only, cannot read `staging/` or write/delete) |

### Credential Rotation Procedure (Self-Hosted MinIO)

1. Generate a new strong secret: `openssl rand -hex 24`.
2. Update `S3_SECRET_ACCESS_KEY` (or `MINIO_BACKUP_PASSWORD`) in `.env.staging` / `.env.production` (`chmod 600`).
3. Re-run `minio-init` to update the user password idempotently and keep the least-privilege policy attached:
   ```bash
   docker compose --env-file .env.staging \
     -f compose.yaml -f compose.prod.yaml -f compose.staging.yaml \
     --profile selfhosted-media up -d --force-recreate minio-init
   ```
4. Recreate `api` and `worker` so they load the rotated secret:
   ```bash
   docker compose --env-file .env.staging \
     -f compose.yaml -f compose.prod.yaml -f compose.staging.yaml \
     --profile selfhosted-media up -d --force-recreate api worker
   ```
5. Verify a test upload (`Admin → Media Library → Choose image`) and confirm old presigned URLs are invalidated.
6. To rotate `S3_ACCESS_KEY_ID` itself with zero downtime, add a new user with `arbah-app-policy`, roll `api`/`worker` onto the new key, verify uploads, then delete the old user with `mc admin user rm local <old-user>`.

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

## 3. Secure Two-Phase Upload Workflow (AUD-001 + AUD-012)

1. Client calls `POST /api/v1/media/upload-authorizations` (`RequireAuth` + `RequireValidCSRF` + `store:manage`) with `filename`, `mime_type` (`image/jpeg`, `image/png`, `image/webp`, `image/gif`), `file_size_bytes` (`<= MEDIA_MAX_FILE_SIZE_BYTES`), and optional `alt_text`.
2. API generates a server-side UUIDv4 `id`, placeholder final key (`tenants/<tenantID>/stores/<storeID>/media/<id><ext>`), and **private staging key** (`staging/tenants/<tenantID>/stores/<storeID>/media/<id><ext>`). It stores a `pending` row in `public.media` with `expires_at` and issues a short-lived (`S3_PRESIGN_TTL`, default `5m`) presigned `PUT` URL targeting **only `staging_object_key`** — never the final object key.
   - `storage.S3Storage.ObjectURL` always returns `""` for `staging/` keys, and buckets remain private (`mc anonymous set none` locally).
3. Client uploads the image bytes directly to MinIO/R2 using the presigned `PUT` URL.
4. Client calls `POST /api/v1/media/:id/complete`.
5. API runs verification **outside any PostgreSQL transaction**, bounded by a concurrency semaphore (`MaxConcurrentVerification=2`, returning `503` + `Retry-After: 2` when saturated):
   - Checks `HeadObject(staging_object_key)` for exact authorized size and `Content-Type` consistency.
   - Reads bytes via `GetObjectBoundedIfMatch(staging_object_key, headETag, maxFileBytes)` to prevent TOCTOU swaps between `HEAD` and `GET` (HTTP `412` / ETag mismatch returns `409` without promoting).
   - Validates actual magic bytes (`http.DetectContentType`), strict container structure (chunk CRCs for PNG, marker/EOI scan for JPEG, block/frame scan for GIF, RIFF size for WebP), **rejects trailing polyglot bytes after EOF**, rejects animated PNG (`acTL`) and animated WebP (`ANIM`/`ANMF`), enforces dimension (`<= 8192`) and pixel-area (`<= 16,000,000` px) caps, enforces GIF animation limits (`<= 64` frames, `<= 32,000,000` cumulative pixels), and executes a full raster decode verifying bounds match the header.
6. Exact verified bytes are uploaded directly by the server (`PutObject`) to a fresh, server-controlled **immutable final key** (`tenants/<tenantID>/stores/<storeID>/media/<id>-<promotionID><ext>`) with `SHA-256` digest stored in `verified_sha256`. Because clients only ever receive a presigned PUT URL for `staging/`, replaying that URL after completion can **never** overwrite the `ready` asset.
7. PostgreSQL atomically transitions `pending -> ready` (`MarkReady`, returning `Won=true/false`):
   - **Winner (`Won=true`):** owns deleting `staging_object_key` and clearing `staging_object_key = NULL` once deletion succeeds.
   - **Loser (`Won=false`) or DB error:** deletes **only its own newly promoted key** and never touches the winning `ready` object or staging state it does not own.
   - **Failed validation/expiry:** `MarkFailed` returns `(marked bool, err error)` using `WHERE upload_status = 'pending'`. Only when `marked == true` is `staging_object_key` deleted; a losing concurrent failure **never** deletes any object.

### Abandoned Staging Cleanup & Bucket Lifecycle

- Run periodically via CLI (same pattern as `-cleanup-carts`):
  ```bash
  /usr/local/bin/api -cleanup-media -cleanup-media-grace=5m -cleanup-batch=100
  ```
- Uses narrow `SECURITY DEFINER` helpers (`public.claim_abandoned_media_staging` and `public.clear_media_staging_key`, `search_path = pg_catalog, pg_temp`, `PUBLIC` execute revoked, `FOR UPDATE SKIP LOCKED`) that only ever return and clear `staging/` keys — never final `ready` objects.
- **Recommended S3/R2 bucket lifecycle rule (defense-in-depth):** configure an object-expiration rule deleting objects under the `staging/` prefix after `1 day` so post-completion replays of expired or active presigned URLs are purged automatically even if never re-claimed.

### Provider Compatibility Notes

- Two-phase promotion uploads verified bytes via standard `PutObject` to a unique immutable key rather than relying on `CopySourceIfMatch` or presigned `If-None-Match: *`, ensuring identical security guarantees across AWS S3, MinIO, and Cloudflare R2.
- `storage.S3Storage` enforces a default `30s` HTTP client timeout so hung object-storage requests cannot stall workers or database pools.
- `Delete` removes the DB row in a short transaction and issues S3 deletions outside PostgreSQL transactions.

### Endpoints

| Endpoint | Method | Permission | Purpose |
| --- | --- | --- | --- |
| `/api/v1/media/upload-authorizations` | `POST` | `store:manage` | Authorize upload & return presigned PUT URL targeting private `staging/` key |
| `/api/v1/media/:id/complete` | `POST` | `store:manage` | Verify staging object, promote immutable final key & mark `ready` (idempotent if already `ready`) |
| `/api/v1/media` | `GET` | `store:read` | List store media (`?status=`, `?page=`, `?limit=`) |
| `/api/v1/media/:id` | `GET` | `store:read` | Retrieve single store media record |
| `/api/v1/media/:id` | `PATCH` | `store:manage` | Update `alt_text` |
| `/api/v1/media/:id` | `DELETE` | `store:manage` | Delete DB record and remove final, variant, and leftover staging objects outside DB tx |

---

## 4. Automatic Image Optimization & Responsive Variants

Static `image/jpeg`, `image/png`, and `image/webp` uploads are automatically optimized into metadata-stripped WebP responsive variants synchronously inside `POST /api/v1/media/:id/complete` (using already-verified bytes, outside PostgreSQL transactions, bounded by `MEDIA_OPT_MAX_CONCURRENCY`).

- **Library:** Pure-Go `github.com/deepteams/webp` (`MIT`, zero external dependencies, `CGO_ENABLED=0` compatible with distroless static Docker images) paired with `golang.org/x/image/draw` (`CatmullRom`) and a zero-dependency JPEG APP1 EXIF Orientation (`0x0112`) reader/transform.
- **Original preserved:** Verified original bytes remain stored unchanged under `tenants/{tenantID}/stores/{storeID}/media/{mediaID}-{promotionID}{ext}`.
- **Variant keys (immutable, server-controlled):** `tenants/{tenantID}/stores/{storeID}/media/{mediaID}/variants/{promotionID}/{variantName}.webp`. Clients never receive presigned PUT URLs for variant paths.
- **Responsive tiers:** `thumbnail` (`160px`), `small` (`400px`), `medium` (`800px`), `large` (`1200px`), `xlarge` (`1600px`). Aspect ratio is preserved, images are never upscaled, and redundant identical-dimension tiers are skipped.
- **Metadata & transparency:** `webp.DefaultOptions()` enables lossless alpha compression (`AlphaCompression=1`) for transparent PNG/WebP sources while explicitly omitting `ICC`, `EXIF`, and `XMP` chunks.
- **Animated GIF limitation:** GIF uploads are preserved byte-for-byte with zero static variants so animations are never silently flattened.
- **Database & RLS:** Variants live in `public.media_variants` with composite `(tenant_id, store_id, media_id)` foreign key (`ON DELETE CASCADE`), `ENABLE` + `FORCE ROW LEVEL SECURITY`, unique `(media_id, variant_name)` and `object_key`, `object_key NOT LIKE 'staging/%'`, and `verified_sha256` format check.
- **Failure & concurrency safety:** Losing concurrent completions and DB/S3 failures delete only their own `promotionID` original and variant keys — never winning `ready` assets. Optimization runs synchronously (no Redis/message broker); if high-resolution completion latency grows at scale, optimization can move to a PostgreSQL job table without changing the schema or API contract.

### Configuration

| Variable | Default | Validation | Purpose |
| --- | --- | --- | --- |
| `MEDIA_OPT_ENABLED` | `true` | boolean | Enable/disable automatic WebP variant generation |
| `MEDIA_OPT_WEBP_QUALITY` | `82` | `1..100` | Lossy WebP encoding quality |
| `MEDIA_OPT_MAX_CONCURRENCY` | `2` | `1..16` | Max concurrent verification/optimization workers (`503 Retry-After: 2` when saturated) |

### Storefront Usage

Use the reusable `ResponsiveImage.astro` component (`apps/storefront/src/components/ResponsiveImage.astro`), which builds width-sorted `srcset`, filters unsafe URLs, sets explicit `width`/`height` + `decoding="async"`, falls back to the original `src` when `variants` are empty, and keeps below-the-fold cards `loading="lazy"` while primary product detail imagery loads `eager` with `fetchpriority="high"`.
