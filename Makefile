ENV_FILE ?= .env

.PHONY: dev build test lint sqlc

dev:
	@set -a; if [ -f $(ENV_FILE) ]; then . $(abspath $(ENV_FILE)); fi; set +a; exec go run ./cmd/api

build:
	go build -o bin/api ./cmd/api

test:
	go test ./...

lint:
	@test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }
	go vet ./...

sqlc:
	sqlc generate
