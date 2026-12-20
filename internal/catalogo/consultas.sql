-- name: TiposAtivos :many
select id, slug, nome, icone from app.tipos_animal where ativo order by ordem, nome;

-- name: PaginaTiposAtivos :many
select id, slug, nome, icone from app.tipos_animal where ativo order by ordem, nome
limit sqlc.arg(limite)::bigint offset sqlc.arg(pular)::bigint;

-- name: ContarTiposAtivos :one
select count(*) from app.tipos_animal where ativo;

-- name: ContarCidades :one
select count(*) from app.cidades c join app.ufs_ativas a on a.uf = c.uf
where sqlc.arg(uf)::text = '' or c.uf::text = sqlc.arg(uf)::text;

-- name: PaginaCidades :many
select c.codigo_ibge, c.nome, c.uf::text as uf
from app.cidades c join app.ufs_ativas a on a.uf = c.uf
where sqlc.arg(uf)::text = '' or c.uf::text = sqlc.arg(uf)::text
order by c.nome, c.codigo_ibge
limit sqlc.arg(limite)::bigint offset sqlc.arg(pular)::bigint;
