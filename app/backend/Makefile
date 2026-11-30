SQLC_VERSION := v1.31.1
.PHONY: generate tidy fmt fmt-check test test-integration test-race vet build up down logs

generate:
	go run github.com/sqlc-dev/sqlc/cmd/sqlc@$(SQLC_VERSION) generate

tidy:
	go mod tidy

fmt:
	gofmt -w cmd internal migrations

fmt-check:
	@test -z "$$(gofmt -l cmd internal migrations)" || (gofmt -l cmd internal migrations; exit 1)

test:
	TEST_DATABASE_URL= go test ./...

test-integration:
	@test -n "$$TEST_DATABASE_URL" || (echo 'TEST_DATABASE_URL must point to a disposable PostgreSQL database' >&2; exit 1)
	go test -count=1 ./internal/integration

test-race:
	go test -race -count=1 ./...

vet:
	go vet ./...

build:
	go build -trimpath -o bin/cardwise ./cmd/cardwise

up:
	docker compose up --build -d

down:
	docker compose down

logs:
	docker compose logs -f backend
