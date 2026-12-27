# Background Jobs Architecture

## Design Choice: PostgreSQL-Backed Durable Queue

Arbah uses a **durable PostgreSQL-backed background job queue** (`public.background_jobs`, migration `00019_background_jobs_and_async_media.sql`) instead of Redis queues, Kafka, or RabbitMQ.

Why PostgreSQL fits a single-VPS multi-tenant SaaS:
- **Transactional enqueue:** A job is inserted inside the exact same ACID transaction as the state change (for example, `media.upload_status = 'processing'` + `media.optimize` job). Neither can commit without the other.
- **Zero lost jobs on Redis restart:** Redis remains strictly disposable cache.
- **Operational simplicity:** No additional queue broker to monitor, secure, back up, or scale on a 4 vCPU / 8 GB VPS.
- **Horizontal readiness:** `FOR UPDATE SKIP LOCKED` allows running multiple `cmd/worker` replicas safely without double-claiming jobs.

## Table & RLS Isolation

`public.background_jobs` enforces `ENABLE ROW LEVEL SECURITY` and `FORCE ROW LEVEL SECURITY` using the same `tenant_id` / `store_id` isolation policy as other tenant-owned tables.

Queue mechanics that must coordinate across tenants use narrowly scoped `SECURITY DEFINER` functions with `SET search_path = pg_catalog, pg_temp`, `PUBLIC` revoked, and `EXECUTE` granted only to `arbah_app`:
- `claim_next_background_job(worker_id, lease, job_types)` — claims one due job using `FOR UPDATE SKIP LOCKED`.
- `recover_expired_background_jobs(batch_limit)` — recovers abandoned jobs whose lease expired (or moves them to `dead_letter` after exhausting `max_attempts`).
- `complete_background_job(job_id, worker_id)` — marks a job completed only if still owned by `worker_id`.
- `fail_background_job(job_id, worker_id, err, retryable, retry_after)` — reschedules with backoff, marks `failed` for permanent errors, or moves to `dead_letter` after exhausting retries.
- `get_background_job_metrics()` — returns aggregate counts by status with no tenant or payload data.

**Handler execution:** Every job handler executes inside `db.WithTenantTx` scoped to the claimed job's `(tenant_id, store_id)`, preserving `FORCE ROW LEVEL SECURITY` end-to-end.

## Lifecycle & States

```text
pending -> processing -> completed
pending -> processing -> pending       (retryable error with exponential backoff + jitter)
pending -> processing -> failed        (non-retryable permanent error)
pending -> processing -> dead_letter   (retryable error exhausted max_attempts or expired lease)
```

## Idempotency & Reliability

- Partial unique index `background_jobs_type_idempotency_active_idx` prevents duplicate active or completed jobs with the same `(job_type, idempotency_key)` while permitting explicit merchant retries after `failed` / `dead_letter` / `cancelled`.
- Every handler must be idempotent because at-least-once delivery is inherent when a worker crashes right before calling `complete_background_job`.
- Panics inside handlers are recovered, logged safely, recorded as retryable failures, and never crash the worker process.
- Expired leases are swept immediately on worker startup and periodically (`WORKER_RECOVERY_PERIOD`).

## Adding a Future Job Type

1. Define a constant job type (e.g., `orders.send_email`) and a minimal JSON object payload (IDs only, no secrets or large blobs; payload limit is 64 KB).
2. Enqueue via `jobs.Repository.EnqueueTx` inside the business transaction that triggers the work.
3. Implement an idempotent `jobs.Handler` that runs inside `WithTenantTx` using `job.TenantID` and `job.StoreID`.
4. Register the handler in `services/api/cmd/worker/main.go`.
5. Update Prometheus alert thresholds if queue latency or dead-letter SLAs differ.
