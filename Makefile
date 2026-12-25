.PHONY: up down logs api-logs build test migrate-up migrate-status clean seed-moto-demo seed-moto-demo-reset

up:
	docker compose up -d --build

down:
	docker compose down

logs:
	docker compose logs -f

api-logs:
	docker compose logs -f api

build:
	docker compose build

test:
	docker compose --profile test up -d postgres-test
	cd services/api && go test -count=1 ./... && go test -tags=integration -count=1 ./...

migrate-up:
	docker compose --profile migrate run --rm migrate up

migrate-status:
	docker compose --profile migrate run --rm migrate status

# Stops containers and cleans orphans without touching persistent PostgreSQL volumes.
clean:
	docker compose --profile test --profile migrate down --remove-orphans

seed-moto-demo:
	cd services/api && go run ./cmd/seed-moto-demo

seed-moto-demo-reset:
	cd services/api && go run ./cmd/seed-moto-demo -reset -confirm-reset
