ENV_FILE ?= .env

.PHONY: dev build test testar-banco lint sqlc

dev:
	@set -a; if [ -f $(ENV_FILE) ]; then . $(abspath $(ENV_FILE)); fi; set +a; exec go run ./cmd/api

build:
	go build -o bin/api ./cmd/api

test:
	go test ./...

# Roda os testes que gravam no banco local. O make carrega o ambiente, ninguém precisa ler o arquivo.
testar-banco:
	@set -a; if [ -f $(ENV_FILE) ]; then . $(abspath $(ENV_FILE)); fi; set +a; TEST_DATABASE_URL="$$DATABASE_URL" go test -count=1 ./...

lint:
	@test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }
	go vet ./...

sqlc:
	sqlc generate
