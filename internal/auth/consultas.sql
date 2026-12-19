-- name: InserirUsuario :exec
insert into autenticacao.usuarios (id, email, senha_hash) values ($1, $2, $3);

-- name: InserirPerfil :exec
insert into app.perfis (usuario_id, nome) values ($1, $2);

-- name: InserirSessao :exec
insert into autenticacao.sessoes (token_hash, usuario_id, expira_em) values ($1, $2, $3);

-- name: CredencialPorEmail :one
select c.id::uuid as id, c.senha_hash::text as senha_hash
from autenticacao.credencial_por_email($1) c;

-- name: UsuarioDaSessao :one
select coalesce(autenticacao.usuario_da_sessao($1)::text, '')::text as id;

-- name: EhAdmin :one
select exists (select 1 from app.administradores where usuario_id = $1);

-- name: BuscarUsuario :one
select u.id, u.email, p.nome,
  exists (select 1 from app.administradores a where a.usuario_id = u.id) as admin,
  exists (select 1 from app.donos d where d.usuario_id = u.id) as dono
from autenticacao.usuarios u
join app.perfis p on p.usuario_id = u.id
where u.id = $1;

-- name: ApagarSessao :exec
delete from autenticacao.sessoes where token_hash = $1;

-- name: ApagarUsuario :exec
delete from autenticacao.usuarios where id = $1;
