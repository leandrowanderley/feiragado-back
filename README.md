# feiragado-back

API do Feira Gado em Go: REST em /api/v1 e telas SDUI em /api/v1/telas. Contrato em api/openapi.yaml e api/sdui/.

## Rodar local
1. Banco: make -C ../feiragado-db configurar (escreve DATABASE_URL no .env daqui).
2. make dev (porta 8080). Saúde: curl http://localhost:8080/api/v1/saude

## Comandos
make dev, make build, make test, make lint, make sqlc (gera o código de internal/*/consultas.sql lendo ../feiragado-db/migrations). Layout em ../docs/arquitetura.md.

O teste de Tx contra Postgres real usa TEST_DATABASE_URL ou DATABASE_URL e é pulado sem elas. O fluxo de autenticação contra o banco grava dados: usa só TEST_DATABASE_URL (papel feiragado_app, num Postgres descartável com as migrations). O fluxo de feiras também usa só TEST_DATABASE_URL e precisa do seed.

Imagem: docker build -t feiragado-back .
