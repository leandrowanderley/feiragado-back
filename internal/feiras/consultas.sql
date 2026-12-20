-- name: InserirCodigo :one
insert into app.codigos_dono (codigo_hash, observacao)
values (sqlc.arg(codigo_hash), sqlc.narg(observacao))
returning expira_em;

-- name: CodigoValido :one
select app.codigo_dono_valido(sqlc.arg(codigo_hash))::boolean as valido;

-- name: ResgatarCodigo :one
select app.resgatar_codigo_dono(sqlc.arg(codigo_hash))::boolean as resgatado;

-- name: EhDonoAprovado :one
select app.dono_aprovado()::boolean as dono;

-- name: Hoje :one
select app.hoje()::text as hoje;

-- name: Acesso :one
select app.eh_gestor(sqlc.arg(feira_id))::boolean as gestor,
  app.pode(sqlc.arg(feira_id), 'editar_feira')::boolean as editar,
  app.pode(sqlc.arg(feira_id), 'datas')::boolean as datas;

-- name: Cidade :many
select c.uf::text as uf, exists (select 1 from app.ufs_ativas a where a.uf = c.uf) as ativa
from app.cidades c where c.codigo_ibge = sqlc.arg(codigo_ibge);

-- name: InserirFeira :exec
insert into app.feiras (id, dono_id, nome, slug, descricao, cidade_id, uf, endereco, horario_abertura, capa_caminho,
  latitude, longitude, como_chegar, estrutura, regras_taxas, documentos_exigidos, dia_semana)
values (sqlc.arg(id), app.usuario_id(), sqlc.arg(nome), sqlc.arg(slug), sqlc.narg(descricao), sqlc.arg(cidade_id),
  sqlc.arg(uf)::text, sqlc.arg(endereco), sqlc.arg(horario_abertura)::text::time, sqlc.arg(capa_caminho),
  sqlc.narg(latitude)::float8, sqlc.narg(longitude)::float8, sqlc.narg(como_chegar), sqlc.narg(estrutura),
  sqlc.narg(regras_taxas), sqlc.narg(documentos_exigidos), sqlc.narg(dia_semana));

-- name: EditarFeira :execrows
update app.feiras set nome = sqlc.arg(nome), descricao = sqlc.narg(descricao), cidade_id = sqlc.arg(cidade_id),
  uf = sqlc.arg(uf)::text, endereco = sqlc.arg(endereco), horario_abertura = sqlc.arg(horario_abertura)::text::time,
  latitude = sqlc.narg(latitude)::float8, longitude = sqlc.narg(longitude)::float8,
  como_chegar = sqlc.narg(como_chegar), estrutura = sqlc.narg(estrutura), regras_taxas = sqlc.narg(regras_taxas),
  documentos_exigidos = sqlc.narg(documentos_exigidos), dia_semana = sqlc.narg(dia_semana)
where id = sqlc.arg(id);

-- name: CapaDaFeira :one
select capa_caminho from app.feiras where id = sqlc.arg(id) for update;

-- name: TrocarCapa :execrows
update app.feiras set capa_caminho = sqlc.arg(capa_caminho) where id = sqlc.arg(id);

-- name: GerarDatas :exec
select app.gerar_datas(sqlc.arg(feira_id));

-- name: GerarDatasDasMinhas :exec
select app.gerar_datas(f.id) from app.feiras f where app.eh_gestor(f.id);

-- name: Gerenciadas :many
select f.id, f.nome, c.nome as cidade, f.uf::text as uf, f.capa_caminho, f.status,
  (f.dono_id is not distinct from app.usuario_id())::boolean as dono,
  coalesce(g.pode_editar_feira, false)::boolean as pode_editar_feira,
  coalesce(g.pode_datas, false)::boolean as pode_datas,
  coalesce(g.pode_convidar, false)::boolean as pode_convidar,
  coalesce(g.pode_remover, false)::boolean as pode_remover,
  coalesce(g.pode_ver_lotes, false)::boolean as pode_ver_lotes,
  coalesce(g.pode_bloquear_lotes, false)::boolean as pode_bloquear_lotes,
  coalesce((select min(d.data) from app.feira_datas d
    where d.feira_id = f.id and d.status = 'agendada' and d.data >= app.hoje())::text, '')::text as proxima_data,
  f.cidade_id, f.endereco, to_char(f.horario_abertura, 'HH24:MI')::text as horario_abertura, f.descricao,
  f.latitude, f.longitude, f.como_chegar, f.estrutura, f.regras_taxas, f.documentos_exigidos, f.dia_semana
from app.feiras f
join app.cidades c on c.codigo_ibge = f.cidade_id
left join app.feira_gerentes g on g.feira_id = f.id and g.usuario_id = app.usuario_id()
where app.eh_gestor(f.id) and (sqlc.narg(feira_id)::uuid is null or f.id = sqlc.narg(feira_id)::uuid)
order by f.nome, f.id;

-- name: DatasFuturas :many
select id, data::text as data, origem, status, motivo_cancelamento
from app.feira_datas where feira_id = sqlc.arg(feira_id) and data >= app.hoje()
order by data;

-- name: BuscarData :one
select id, data::text as data, origem, status, motivo_cancelamento, (data < app.hoje())::boolean as passada
from app.feira_datas where id = sqlc.arg(id) and feira_id = sqlc.arg(feira_id) for update;

-- name: InserirData :one
insert into app.feira_datas (feira_id, data, origem)
values (sqlc.arg(feira_id), sqlc.arg(data)::text::date, 'calendario')
returning id, data::text as data, origem, status, motivo_cancelamento;

-- name: MudarData :one
update app.feira_datas set status = sqlc.arg(status), motivo_cancelamento = sqlc.narg(motivo)
where id = sqlc.arg(id)
returning id, data::text as data, origem, status, motivo_cancelamento;

-- name: ApagarData :execrows
delete from app.feira_datas where id = sqlc.arg(id);

-- name: Eu :one
select p.usuario_id as id, p.nome, u.email
from app.perfis p join autenticacao.usuarios u on u.id = p.usuario_id
where p.usuario_id = app.usuario_id();
