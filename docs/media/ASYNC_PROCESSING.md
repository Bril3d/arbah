# Asynchronous Media Processing

## Upload & Processing Lifecycle

Arbah preserves every **AUD-001** and **AUD-012** upload security guarantee while moving CPU-intensive WebP variant generation out of the HTTP request path:

1. **Authorize (`POST /api/v1/media/upload-authorizations`):** Creates a `pending` media row and returns a short-lived presigned PUT URL targeting strictly the private `staging/...` key.
2. **Client Upload:** Browser uploads bytes directly to MinIO/R2 staging.
3. **Complete & Verify (`POST /api/v1/media/:id/complete`):**
   - Runs strict verification against the staged object: size check, `Content-Type` header check, ETag-bound conditional `If-Match` GET (TOCTOU protection), magic bytes, container structure, polyglot rejection, dimension/pixel/GIF frame limits, and full raster decode.
   - Promotes the exact verified original bytes to an immutable server-controlled key (`tenants/{t}/stores/{s}/media/{id}-{promotionID}.{ext}`).
   - **Animated GIFs or disabled optimization:** Transitions straight to `ready` (`200 OK`) with zero static WebP variants so animations are never flattened.
   - **Static JPEG / PNG / WebP with optimization enabled:** Atomically transitions `pending -> processing` **and** enqueues a durable `media.optimize` job inside the same PostgreSQL transaction, deletes the staging object, and returns `202 Accepted` with `upload_status: "processing"`.
4. **Background Worker (`media.optimize`):**
   - Executes strictly inside `WithTenantTx` using the claimed job's `(tenant_id, store_id)`.
   - Downloads and SHA-256 re-verifies the promoted original from S3.
   - Generates responsive metadata-stripped WebP variants (`160`, `400`, `800`, `1200`, `1600` px max width, never upscaled, EXIF orientation normalized, alpha preserved).
   - Uploads variants to deterministic immutable keys (`.../variants/{promotionID}/{name}.webp`) so retries are fully idempotent.
   - Inserts `media_variants` (`ON CONFLICT DO NOTHING`) and transitions `processing -> ready` atomically.
   - If the media record was deleted while processing, cleans up newly uploaded variant keys and exits without resurrecting deleted rows.
   - Invalidates the store's Redis `ver:catalog` generation counter after commit.

## Public Storefront Safety

`public.resolve_ready_media` (`00017`) strictly filters:

```sql
m.upload_status = 'ready' AND m.object_key NOT LIKE 'staging/%'
```

Therefore, `pending`, `processing`, and `failed` media assets are **never** exposed publicly until optimization finishes and all variants are committed.

## Failures & Safe Retries

- **Permanent failures** (missing promoted original, checksum mismatch, decode failure) immediately mark the media record `failed` with a bounded diagnostic `processing_error` (max 500 chars) and stop retrying.
- **Transient failures** (S3 timeout, temporary DB error) retry with exponential backoff + jitter up to `WORKER_MAX_ATTEMPTS`. Once exhausted, the record transitions to `failed` and the job moves to `dead_letter`.
- **Merchant retry (`POST /api/v1/media/:id/retry`):** Re-queues `media.optimize` only for `failed` assets that already have a verified, promoted non-staging `object_key` and `promotion_id`. Pre-promotion failures (invalid content or expired uploads) must be re-uploaded so verification can never be bypassed.

## Admin UI & Storefront Behavior

- **Admin Media Library:** Shows `processing` spinner (polls every 2.5s only while any displayed item is `processing`), `failed` status with diagnostic text and a **Retry** button, and `ready` previews with variant counts.
- **Media Picker:** Lists only `ready` assets.
- **Storefront:** Renders only `ready` product media; `ResponsiveImage.astro` degrades gracefully without client-side polling if an image is absent or fails to load.
