-- name: TiposAtivos :many
select id, slug, nome, icone from app.tipos_animal where ativo order by ordem, nome;

-- name: PaginaTiposAtivos :many
select id, slug, nome, icone from app.tipos_animal where ativo order by ordem, nome
limit sqlc.arg(limite)::bigint offset sqlc.arg(pular)::bigint;

-- name: ContarTiposAtivos :one
select count(*) from app.tipos_animal where ativo;
