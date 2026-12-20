package feiras

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	httpapi "github.com/leandrowanderley/feiragado-back/internal/http"
)

type Permissoes struct {
	EditarFeira   bool `json:"editarFeira"`
	Datas         bool `json:"datas"`
	Convidar      bool `json:"convidar"`
	Remover       bool `json:"remover"`
	VerLotes      bool `json:"verLotes"`
	BloquearLotes bool `json:"bloquearLotes"`
}

type Resumo struct {
	ID          string     `json:"id"`
	Nome        string     `json:"nome"`
	Cidade      string     `json:"cidade"`
	UF          string     `json:"uf"`
	CapaURL     string     `json:"capaUrl"`
	Status      string     `json:"status"`
	Papel       string     `json:"papel"`
	Permissoes  Permissoes `json:"permissoes"`
	ProximaData *string    `json:"proximaData"`
}

type Gestao struct {
	Resumo
	Detalhes
	Datas []Data `json:"datas"`
}

func resumo(l GerenciadasRow) Resumo {
	r := Resumo{
		ID: l.ID, Nome: l.Nome, Cidade: l.Cidade, UF: l.Uf, Status: l.Status,
		CapaURL: "/api/v1/fotos/capas/" + l.CapaCaminho, Papel: "gerente",
		Permissoes: Permissoes{l.PodeEditarFeira, l.PodeDatas, l.PodeConvidar, l.PodeRemover, l.PodeVerLotes, l.PodeBloquearLotes},
	}
	if l.Dono {
		r.Papel, r.Permissoes = "dono", Permissoes{true, true, true, true, true, true}
	}
	if l.ProximaData != "" {
		r.ProximaData = &l.ProximaData
	}
	return r
}

// lerGestao devolve errSemFeira para quem não é dono nem gerente.
func lerGestao(ctx context.Context, q *Queries, id string) (g Gestao, err error) {
	var uuid pgtype.UUID
	if err := uuid.Scan(id); err != nil {
		return g, errSemFeira
	}
	if err := q.GerarDatas(ctx, id); err != nil {
		return g, err
	}
	linhas, err := q.Gerenciadas(ctx, uuid)
	if err != nil {
		return g, err
	}
	if len(linhas) == 0 {
		return g, errSemFeira
	}
	l := linhas[0]
	g.Resumo = resumo(l)
	g.Detalhes = Detalhes{
		CidadeID: l.CidadeID, Endereco: l.Endereco, HorarioAbertura: l.HorarioAbertura,
		Descricao: opcional(l.Descricao), ComoChegar: opcional(l.ComoChegar), Estrutura: opcional(l.Estrutura),
		RegrasTaxas: opcional(l.RegrasTaxas), DocumentosExigidos: opcional(l.DocumentosExigidos),
	}
	g.Latitude, g.Longitude = decimal(l.Latitude), decimal(l.Longitude)
	if l.DiaSemana.Valid {
		g.DiaSemana = &l.DiaSemana.Int16
	}
	datas, err := q.DatasFuturas(ctx, id)
	g.Datas = []Data{}
	for _, d := range datas {
		g.Datas = append(g.Datas, data(d.ID, d.Data, d.Origem, d.Status, d.MotivoCancelamento))
	}
	return g, err
}

func (m *Modulo) minhas(w http.ResponseWriter, r *http.Request) {
	itens := []Resumo{}
	err := m.tx(r.Context(), func(q *Queries) error {
		if err := q.GerarDatasDasMinhas(r.Context()); err != nil {
			return err
		}
		linhas, err := q.Gerenciadas(r.Context(), pgtype.UUID{})
		for _, l := range linhas {
			itens = append(itens, resumo(l))
		}
		return err
	})
	if err != nil {
		responderErro(w, "listar minhas feiras", err)
		return
	}
	httpapi.JSON(w, http.StatusOK, struct {
		Itens     []Resumo `json:"itens"`
		Total     int      `json:"total"`
		Pagina    int      `json:"pagina"`
		PorPagina int      `json:"porPagina"`
	}{itens, len(itens), 1, max(len(itens), 20)})
}

func (m *Modulo) gestao(w http.ResponseWriter, r *http.Request) {
	id, err := idDaRota(r, "feiraId", errSemFeira)
	var g Gestao
	if err == nil {
		err = m.tx(r.Context(), func(q *Queries) (err error) {
			g, err = lerGestao(r.Context(), q, id)
			return err
		})
	}
	if err != nil {
		responderErro(w, "abrir gestão da feira", err)
		return
	}
	httpapi.JSON(w, http.StatusOK, g)
}

func (m *Modulo) criar(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	// Antes de ler o arquivo: quem não é dono não precisa subir foto.
	err := m.tx(ctx, func(q *Queries) error {
		dono, err := q.EhDonoAprovado(ctx)
		if err == nil && !dono {
			return errSemPermissao
		}
		return err
	})
	if err != nil {
		responderErro(w, "conferir dono", err)
		return
	}
	e, err := lerEnvio(w, r, true)
	if err != nil {
		responderErro(w, "ler envio", err)
		return
	}
	d := *e.dados
	if msg := d.validar(); msg != "" {
		httpapi.DadosInvalidos(w, msg)
		return
	}
	capa, err := m.gravarCapa(r, e)
	if err != nil {
		responderErro(w, "gravar capa", err)
		return
	}
	id, nomeSlug := novoID(), slug(d.Nome)
	var g Gestao
	for range 3 {
		err = m.tx(ctx, func(q *Queries) (err error) {
			cidade, err := cidadeAtendida(ctx, q, d.CidadeID, "")
			if err != nil {
				return err
			}
			err = q.InserirFeira(ctx, InserirFeiraParams{
				ID: id, Nome: d.Nome, Slug: nomeSlug, Descricao: texto(d.Descricao), CidadeID: d.CidadeID, Uf: cidade,
				Endereco: d.Endereco, HorarioAbertura: d.HorarioAbertura, CapaCaminho: capa,
				Latitude: numero(d.Latitude), Longitude: numero(d.Longitude), ComoChegar: texto(d.ComoChegar),
				Estrutura: texto(d.Estrutura), RegrasTaxas: texto(d.RegrasTaxas),
				DocumentosExigidos: texto(d.DocumentosExigidos), DiaSemana: dia(d.DiaSemana),
			})
			if err != nil {
				return err
			}
			g, err = lerGestao(ctx, q, id)
			return err
		})
		if !violaUnico(err, "feiras_slug_key") {
			break
		}
		b := make([]byte, 3)
		rand.Read(b)
		nomeSlug = fmt.Sprintf("%s-%x", strings.TrimRight(slug(d.Nome), "-"), b)
	}
	if err != nil {
		m.apagarCapa(r, capa)
		responderErro(w, "criar feira", err)
		return
	}
	httpapi.JSON(w, http.StatusCreated, g)
}

// cidadeAtendida devolve a UF da cidade. A cidade que a feira já tem (mesma UF) continua valendo.
func cidadeAtendida(ctx context.Context, q *Queries, id int32, ufAtual string) (string, error) {
	linhas, err := q.Cidade(ctx, id)
	if err != nil {
		return "", err
	}
	if len(linhas) == 0 || (!linhas[0].Ativa && linhas[0].Uf != ufAtual) {
		return "", errCidade
	}
	return linhas[0].Uf, nil
}

// podeEditar separa quem não é gestor (404) de quem não tem a permissão (403).
func podeEditar(ctx context.Context, q *Queries, id string) (AcessoRow, error) {
	a, err := q.Acesso(ctx, id)
	switch {
	case err != nil:
		return a, err
	case !a.Gestor:
		return a, errSemFeira
	case !a.Editar:
		return a, errSemPermissao
	}
	return a, nil
}

func (m *Modulo) editar(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, err := idDaRota(r, "feiraId", errSemFeira)
	var acesso AcessoRow
	if err == nil {
		err = m.tx(ctx, func(q *Queries) (err error) {
			acesso, err = podeEditar(ctx, q, id)
			return err
		})
	}
	if err != nil {
		responderErro(w, "editar feira", err)
		return
	}
	var d Dados
	if !httpapi.LerJSON(w, r, dadosMaximo, &d) {
		return
	}
	if msg := d.validar(); msg != "" {
		httpapi.DadosInvalidos(w, msg)
		return
	}
	var g Gestao
	err = m.tx(ctx, func(q *Queries) error {
		atual, err := lerGestao(ctx, q, id)
		if err != nil {
			return err
		}
		if !acesso.Datas && dia(d.DiaSemana) != dia(atual.DiaSemana) {
			return errSemPermissao
		}
		uf, err := cidadeAtendida(ctx, q, d.CidadeID, atual.UF)
		if err != nil {
			return err
		}
		n, err := q.EditarFeira(ctx, EditarFeiraParams{
			ID: id, Nome: d.Nome, Descricao: texto(d.Descricao), CidadeID: d.CidadeID, Uf: uf,
			Endereco: d.Endereco, HorarioAbertura: d.HorarioAbertura,
			Latitude: numero(d.Latitude), Longitude: numero(d.Longitude), ComoChegar: texto(d.ComoChegar),
			Estrutura: texto(d.Estrutura), RegrasTaxas: texto(d.RegrasTaxas),
			DocumentosExigidos: texto(d.DocumentosExigidos), DiaSemana: dia(d.DiaSemana),
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return errSemPermissao
		}
		g, err = lerGestao(ctx, q, id)
		return err
	})
	if err != nil {
		responderErro(w, "editar feira", err)
		return
	}
	httpapi.JSON(w, http.StatusOK, g)
}

func (m *Modulo) trocarCapa(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, err := idDaRota(r, "feiraId", errSemFeira)
	if err == nil {
		err = m.tx(ctx, func(q *Queries) error {
			_, err := podeEditar(ctx, q, id)
			return err
		})
	}
	var e envio
	if err == nil {
		e, err = lerEnvio(w, r, false)
	}
	var nova, antiga string
	if err == nil {
		nova, err = m.gravarCapa(r, e)
	}
	if err != nil {
		responderErro(w, "trocar capa", err)
		return
	}
	var g Gestao
	err = m.tx(ctx, func(q *Queries) (err error) {
		if antiga, err = q.CapaDaFeira(ctx, id); err != nil {
			return err
		}
		if _, err = q.TrocarCapa(ctx, TrocarCapaParams{CapaCaminho: nova, ID: id}); err != nil {
			return err
		}
		g, err = lerGestao(ctx, q, id)
		return err
	})
	if err != nil {
		m.apagarCapa(r, nova)
		responderErro(w, "trocar capa", err)
		return
	}
	m.apagarCapa(r, antiga)
	httpapi.JSON(w, http.StatusOK, g)
}

func decimal(n pgtype.Numeric) *float64 {
	f, err := n.Float64Value()
	if err != nil || !f.Valid {
		return nil
	}
	return &f.Float64
}
