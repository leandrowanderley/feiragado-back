# feiragado-back

Dono: agente backend (api/ é do arquiteto). Regras gerais em ../CLAUDE.md, layout em ../docs/arquitetura.md.

- Go com net/http padrão, pgx v5, sqlc, argon2id. Sem framework web nem ORM.
- Toda consulta do app em transação com set_config de app.user_id e app.papel.
- Antes de entregar: gofmt, go vet, go test ./..., go build ./...
- Branch fg-NNN-descricao, commits tipo(FG-NNN): resumo, sem coautor.
- Nunca leia nem mostre .env.
