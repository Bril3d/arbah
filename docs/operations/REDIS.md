# Redis Operations Runbook

## Deployment & Isolation

- **Image:** `redis:7.4-alpine` (pinned, no `latest`).
- **Persistence:** Disabled (`--save "" --appendonly no`). Redis stores disposable cache entries only.
- **Authentication:** Protected by `REDIS_PASSWORD` via `--requirepass`. Healthcheck passes `REDISCLI_AUTH` via environment (not command line args).
- **Network:** Attached solely to the internal `backend` Docker network in production. Never publish port `6379` publicly.
- **Memory policy:** Conservative single-VPS default `REDIS_MAXMEMORY=256mb` with `allkeys-lru` eviction (`mem_limit: 320m` container cap).

## Local Development

```powershell
# Start PostgreSQL, Redis, MinIO, API, and worker
docker compose up -d

# Check Redis connectivity
docker compose exec redis redis-cli ping

# Inspect memory and keyspace stats (avoid KEYS * in production)
docker compose exec redis redis-cli info memory
docker compose exec redis redis-cli info keyspace
```

## Production Operations

- **Outage behavior:** If Redis stops or becomes unreachable, `arbah_cache_up` drops to `0` and the API logs a warning and falls back to PostgreSQL automatically. Customers experience higher DB load but no hard outage.
- **Flush cache safely:** Flushing Redis is non-destructive because PostgreSQL is authoritative:
  ```bash
  docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml exec redis redis-cli FLUSHDB
  ```
- **Rotate `REDIS_PASSWORD`:** Update `.env.production`, recreate `redis`, then recreate `api` and `worker` so all clients authenticate with the new password.

## Key Metrics (`:9091/metrics` on internal network)

- `arbah_cache_up` — `1` when healthy, `0` when unreachable.
- `arbah_cache_requests_total{cache,outcome}` — `hit`, `miss`, `error`, `bypass`.
- `arbah_cache_operation_duration_seconds{cache,op}` — latency histogram per op.
- `arbah_cache_invalidations_total{cache}` — post-commit invalidation count.

All cache labels are strictly low-cardinality (`cache`, `outcome`, `op`). No tenant, store, or product IDs are exported.
