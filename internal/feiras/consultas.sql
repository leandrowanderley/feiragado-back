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

-- name: PapelNaFeira :one
select app.eh_gestor(sqlc.arg(feira_id))::boolean as gestor, app.eh_dono(sqlc.arg(feira_id))::boolean as dono,
  coalesce(app.usuario_id()::text, '')::text as eu;

-- name: BuscarUsuario :one
select u.id::text as id, u.nome::text as nome from app.buscar_usuario(sqlc.arg(termo)) as u(id, nome);

-- name: ListarGerentes :many
select g.usuario_id, p.nome, g.pode_editar_feira, g.pode_datas, g.pode_convidar, g.pode_remover,
  g.pode_ver_lotes, g.pode_bloquear_lotes
from app.feira_gerentes g
join app.perfis p on p.usuario_id = g.usuario_id
where g.feira_id = sqlc.arg(feira_id)
order by p.nome, g.usuario_id;

-- name: InserirGerente :exec
insert into app.feira_gerentes (feira_id, usuario_id) values (sqlc.arg(feira_id), sqlc.arg(usuario_id));

-- name: ConfigurarGerente :one
update app.feira_gerentes g set pode_editar_feira = sqlc.arg(editar_feira), pode_datas = sqlc.arg(datas),
  pode_convidar = sqlc.arg(convidar), pode_remover = sqlc.arg(remover), pode_ver_lotes = sqlc.arg(ver_lotes),
  pode_bloquear_lotes = sqlc.arg(bloquear_lotes)
from app.perfis p
where g.feira_id = sqlc.arg(feira_id) and g.usuario_id = sqlc.arg(usuario_id) and p.usuario_id = g.usuario_id
returning p.nome;

-- name: RemoverGerente :execrows
delete from app.feira_gerentes where feira_id = sqlc.arg(feira_id) and usuario_id = sqlc.arg(usuario_id);

-- name: GerarDatasDasAtivas :exec
select app.gerar_datas(f.id) from app.feiras f where f.status = 'ativa' and f.dia_semana is not null;

-- name: Prateleira :many
select f.id, f.nome, c.nome as cidade, f.uf::text as uf, f.capa_caminho,
  coalesce(p.data::text, '')::text as proxima_data
from app.feiras f
join app.cidades c on c.codigo_ibge = f.cidade_id
left join lateral (select min(d.data) as data from app.feira_datas d
  where d.feira_id = f.id and d.status = 'agendada' and d.data >= app.hoje()) p on true
where f.status = 'ativa'
order by p.data nulls last, f.nome, f.id
limit 20;

-- name: FeiraPublica :one
select f.id, f.nome, c.nome as cidade, f.uf::text as uf, f.capa_caminho, f.endereco,
  to_char(f.horario_abertura, 'HH24:MI')::text as horario_abertura, f.descricao, f.como_chegar, f.estrutura,
  f.regras_taxas, f.documentos_exigidos
from app.feiras f
join app.cidades c on c.codigo_ibge = f.cidade_id
where f.id = sqlc.arg(id) and f.status = 'ativa';

-- name: ProximasDatas :many
select data::text as data, (status = 'cancelada')::boolean as cancelada, motivo_cancelamento
from app.feira_datas where feira_id = sqlc.arg(feira_id) and data >= app.hoje()
order by data
limit 4;

-- name: RegistrarAcesso :exec
select app.registrar_evento('acesso_feira', sqlc.arg(feira_id), null);
