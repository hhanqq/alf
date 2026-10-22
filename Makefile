DATABASE_URL ?= postgres://alf:alf@localhost:5432/alf?sslmode=disable

.PHONY: up down reset build test test-integration lint import

up:
	docker compose up -d --build

down:
	docker compose down

# Удаляет том с БД
reset:
	docker compose down -v

build:
	go build -o bin/ ./cmd/...

test:
	go test ./...

# Нужен запущенный postgres (make up): тест создаёт и удаляет свою временную БД
test-integration: export TEST_DATABASE_URL ?= $(DATABASE_URL)
test-integration:
	go test -count=1 ./...

lint:
	go vet ./...

import:
	docker compose run --rm importer /app/importer -data /data -force
