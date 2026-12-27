# Background Worker Operations Runbook

## Service Overview

The background worker runs as a separate container built from the `worker` stage of `services/api/Dockerfile` (`./cmd/worker`). It connects to PostgreSQL using the restricted `arbah_app` runtime role, S3-compatible object storage (MinIO or R2), and optionally Redis for post-processing cache invalidation.

## Configuration Defaults (4 vCPU / 8 GB VPS)

| Variable | Default | Purpose |
| --- | --- | --- |
| `WORKER_CONCURRENCY` | `2` | Max concurrent job goroutines |
| `WORKER_POLL_INTERVAL` | `500ms` | Idle poll delay |
| `WORKER_LEASE_DURATION` | `2m` | Claim lease before recovery considers job abandoned |
| `WORKER_RECOVERY_PERIOD` | `30s` | Interval between expired-lease sweeps |
| `WORKER_SHUTDOWN_TIMEOUT` | `15s` | Graceful drain window on SIGTERM |
| `WORKER_MAX_ATTEMPTS` | `5` | Default retry ceiling before `dead_letter` |
| `WORKER_METRICS_ADDR` | `:9092` | Internal health & Prometheus scrape address |

Container memory is capped at `512m` in `compose.prod.yaml` to leave headroom for PostgreSQL, API, storefront, Caddy, and Redis on a single VPS.

## Health & Monitoring

- `/health/live`: process liveness check.
- `/health/ready`: returns `200 OK` only when worker loops are running and PostgreSQL responds.
- `/metrics`: internal Prometheus endpoint (`arbah_worker_up`, `arbah_jobs_processed_total`, `arbah_jobs_duration_seconds`, `arbah_jobs_wait_duration_seconds`, `arbah_jobs_queue_depth{status}`, `arbah_media_processing_duration_seconds`, `arbah_media_variants_generated_total`, `arbah_media_processing_failures_total`).

## Inspecting Dead-Letter & Failed Jobs

Connect with read-only ops credentials (or migration role inside maintenance):

```sql
SELECT id, tenant_id, store_id, job_type, status, attempt_count, max_attempts, last_error, updated_at
FROM public.background_jobs
WHERE status IN ('failed', 'dead_letter')
ORDER BY updated_at DESC
LIMIT 50;
```

For failed media processing jobs, merchants can click **Retry** directly in the Admin Media Library (calls `POST /api/v1/media/:id/retry`).

## Graceful Restart & Scaling

- `docker compose restart worker` sends `SIGTERM`, stops claiming new jobs, waits for active jobs to finish, and closes DB/Redis pools cleanly.
- If a worker is killed with `SIGKILL` or OOM, its active jobs stay `processing` until `locked_until` expires, then any worker recovers them automatically on the next sweep.
- Multiple worker replicas can run safely side-by-side because `claim_next_background_job` uses `FOR UPDATE SKIP LOCKED`.
