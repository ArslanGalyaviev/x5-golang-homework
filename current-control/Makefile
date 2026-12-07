.PHONY: run build test cover fmt vet check migrate-up migrate-down

run:
	go run ./cmd/api

build:
	go build ./...

test:
	go test ./...

cover:
	go test ./... -coverprofile=coverage.out
	go tool cover -func=coverage.out

fmt:
	gofmt -w .

vet:
	go vet ./...

check: fmt vet test build
	go test -race ./...

migrate-up:
	psql "$$DATABASE_URL" -v ON_ERROR_STOP=1 -f internal/repository/001_init.up.sql

migrate-down:
	psql "$$DATABASE_URL" -v ON_ERROR_STOP=1 -f internal/repository/001_init.down.sql
