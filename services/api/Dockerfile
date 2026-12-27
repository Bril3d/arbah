# syntax=docker/dockerfile:1

FROM golang:1.26.12-bookworm AS build
WORKDIR /src

RUN --mount=type=bind,source=go.mod,target=go.mod \
    --mount=type=bind,source=go.sum,target=go.sum \
    --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY . .

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker

FROM gcr.io/distroless/static-debian12:nonroot AS runtime
LABEL org.opencontainers.image.source="https://github.com/Bril3d/arbah"
WORKDIR /app

COPY --from=build --chown=65532:65532 --link /out/api /usr/local/bin/api

USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/api"]

FROM gcr.io/distroless/static-debian12:nonroot AS worker
LABEL org.opencontainers.image.source="https://github.com/Bril3d/arbah"
WORKDIR /app

COPY --from=build --chown=65532:65532 --link /out/worker /usr/local/bin/worker

USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/worker"]

FROM golang:1.26.12-bookworm AS migrate-build
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    GOBIN=/out CGO_ENABLED=0 GOOS=linux go install -trimpath -ldflags="-s -w" github.com/pressly/goose/v3/cmd/goose@v3.30.2

FROM alpine:3.21 AS migrate
LABEL org.opencontainers.image.source="https://github.com/Bril3d/arbah"
RUN addgroup -S -g 1001 appgroup && adduser -S -u 1001 -G appgroup appuser
WORKDIR /app

COPY --from=migrate-build --chown=1001:1001 --link /out/goose /usr/local/bin/goose
COPY --chown=1001:1001 --link migrations /migrations

USER appuser
ENTRYPOINT ["/bin/sh", "-c", "exec /usr/local/bin/goose -dir /migrations postgres \"$MIGRATION_DATABASE_URL\" \"$@\"", "--"]
