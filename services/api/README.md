# Arbah API (`services/api`)

Go + Gin modular monolith backend for the Arbah multi-tenant white-label e-commerce platform.

> **Current Milestone (`feat/api-foundation`):** Foundational HTTP server, typed environment configuration, structured JSON logging (`log/slog`), core middleware (`RequestID`, `AccessLog`, `Recovery`), and liveness/readiness health endpoints. PostgreSQL, authentication, multi-tenancy, and commerce modules are intentionally deferred to upcoming milestones.

## Requirements

- **Go:** `1.21.3` or newer (`go 1.21.3` in [go.mod](go.mod))

## Directory Structure

```text
services/api/
├── cmd/
│   └── api/
│       ├── main.go             # Process entrypoint & signal-driven graceful shutdown
│       └── main_test.go
├── internal/
│   ├── config/                 # Typed env configuration & startup validation
│   ├── middleware/             # RequestID, AccessLog, and Panic Recovery
│   ├── platform/
│   │   └── logging/            # Structured JSON logger (log/slog)
│   └── server/                 # Gin engine, net/http.Server, health endpoints
├── go.mod
├── go.sum
└── README.md
```

## Configuration

Configuration is loaded from process environment variables at startup and validated before the HTTP server binds. Invalid values fail immediately with explicit variable errors (raw environment values are never echoed in logs or errors).

| Variable | Default | Allowed / Format | Description |
| --- | --- | --- | --- |
| `APP_ENV` | `development` | `development`, `test`, `staging`, `production` | Runtime environment (controls Gin mode and log `env` field) |
| `HTTP_ADDR` | `:8080` | `host:port` (port `0`–`65535`) | TCP bind address for the HTTP server |
| `HTTP_READ_TIMEOUT` | `5s` | Positive Go duration (e.g., `5s`) | Maximum duration for reading the entire request |
| `HTTP_WRITE_TIMEOUT` | `10s` | Positive Go duration (e.g., `10s`) | Maximum duration before timing out writes of the response |
| `HTTP_IDLE_TIMEOUT` | `60s` | Positive Go duration (e.g., `60s`) | Maximum idle keep-alive connection wait time |
| `HTTP_SHUTDOWN_TIMEOUT` | `10s` | Positive Go duration (e.g., `10s`) | Maximum grace period to drain active requests on `SIGINT`/`SIGTERM` |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` | Minimum structured log level |

See the root [`.env.example`](../../.env.example) for dummy local development defaults.

## Running Locally

From `services/api/`:

```sh
go run ./cmd/api
```

Or with explicit environment variables (PowerShell example):

```powershell
$env:APP_ENV="development"
$env:HTTP_ADDR=":8080"
$env:LOG_LEVEL="debug"
go run ./cmd/api
```

The server shuts down gracefully on `SIGINT` (`Ctrl+C`) or `SIGTERM`.

## Health Endpoints

All responses return `application/json` and include an `X-Request-ID` response header.

### `GET /health/live`

Reports whether the API process is running.

```json
{
  "status": "ok",
  "check": "live",
  "service": "arbah-api",
  "request_id": "9f86d081884c7d659a2feaa0c55ad015"
}
```

### `GET /health/ready`

Reports whether the API server is initialized and ready to accept HTTP requests. *(No database dependency exists at this milestone.)*

```json
{
  "status": "ok",
  "check": "ready",
  "service": "arbah-api",
  "request_id": "4b227777d4dd1fc61c6f884f48641d02"
}
```

## Verification & Testing

From `services/api/`:

```sh
gofmt -w .
go test -count=1 ./...
go vet ./...
go build ./...
```

## Building

Build the API binary into the ignored `bin/` output directory:

```sh
go build -o bin/api ./cmd/api
```

On Windows PowerShell:

```powershell
go build -o bin/api.exe ./cmd/api
```
