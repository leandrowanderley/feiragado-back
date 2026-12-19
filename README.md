# feiragado-back

API do Feira Gado em Go: REST em /api/v1 e telas SDUI em /api/v1/telas. Contrato em api/openapi.yaml e api/sdui/.

## Rodar local
1. Banco: make -C ../feiragado-db configurar (escreve DATABASE_URL no .env daqui).
2. make dev (porta 8080). Saúde: curl http://localhost:8080/api/v1/saude

## Comandos
make dev, make build, make test, make lint, make sqlc. Layout em ../docs/arquitetura.md.
