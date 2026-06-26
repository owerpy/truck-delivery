.PHONY: run build test lint docker-up docker-down migrate-up migrate-down

# ─── Разработка ───────────────────────────────────────────────────────────────
run:
	go run ./cmd/api

build:
	CGO_ENABLED=0 go build -ldflags="-w -s" -o bin/api ./cmd/api

test:
	go test -race ./...

lint:
	golangci-lint run ./...

# ─── Docker ───────────────────────────────────────────────────────────────────
docker-up:
	docker-compose up -d

docker-down:
	docker-compose down

docker-logs:
	docker-compose logs -f api

docker-rebuild:
	docker-compose up -d --build api

# ─── Миграции (без Docker) ────────────────────────────────────────────────────
DB_URL ?= postgres://tduser:tdpass@localhost:5432/truck_delivery?sslmode=disable

migrate-up:
	migrate -path ./migrations -database "$(DB_URL)" up

migrate-down:
	migrate -path ./migrations -database "$(DB_URL)" down

migrate-create:
	@read -p "Migration name: " name; \
	migrate create -ext sql -dir ./migrations -seq $$name

migrate-status:
	migrate -path ./migrations -database "$(DB_URL)" version

# ─── Утилиты ──────────────────────────────────────────────────────────────────
tidy:
	go mod tidy

.env:
	cp .env.example .env
