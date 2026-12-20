package feiras

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	httpapi "github.com/leandrowanderley/feiragado-back/internal/http"
)

const (
	corpoGerente = 4 << 10
	// buscasMaximas limita, por conta e por janela, a busca de usuário pelo e-mail.
	buscasMaximas = 20
)

var (
	errSemUsuario    = &recusa{http.StatusNotFound, "usuario_nao_encontrado", "Nenhuma conta com este e-mail."}
	errSemGerente    = &recusa{http.StatusNotFound, "gerente_nao_encontrado", "Gerente não encontrado."}
	errGerenteExiste = &recusa{http.StatusConflict, "gerente_ja_adicionado", "Esta pessoa já é gerente."}
	errDonoGerente   = &recusa{http.StatusBadRequest, "dados_invalidos", "O dono já gerencia a própria feira."}
	errMuitasBuscas  = &recusa{http.StatusTooManyRequests, "muitas_tentativas", "Muitas tentativas. Espere um pouco e tente de novo."}
)

type Gerente struct {
	UsuarioID  string     `json:"usuarioId"`
	Nome       string     `json:"nome"`
	Permissoes Permissoes `json:"permissoes"`
}

// comGestor roda fn numa transação para dono ou gerente; os demais recebem 404.
func (m *Modulo) comGestor(ctx context.Context, r *http.Request,
	fn func(q *Queries, feira string, p PapelNaFeiraRow) error,
) error {
	feira, err := idDaRota(r, "feiraId", errSemFeira)
	if err != nil {
		return err
	}
	return m.tx(ctx, func(q *Queries) error {
		p, err := q.PapelNaFeira(ctx, feira)
		if err != nil {
			return err
		}
		if !p.Gestor {
			return errSemFeira
		}
		return fn(q, feira, p)
	})
}

func (m *Modulo) listarGerentes(w http.ResponseWriter, r *http.Request) {
	itens := []Gerente{}
	err := m.comGestor(r.Context(), r, func(q *Queries, feira string, _ PapelNaFeiraRow) error {
		linhas, err := q.ListarGerentes(r.Context(), feira)
		for _, l := range linhas {
			itens = append(itens, Gerente{l.UsuarioID, l.Nome, Permissoes{l.PodeEditarFeira, l.PodeDatas,
				l.PodeConvidar, l.PodeRemover, l.PodeVerLotes, l.PodeBloquearLotes}})
		}
		return err
	})
	if err != nil {
		responderErro(w, "listar gerentes", err)
		return
	}
	httpapi.JSON(w, http.StatusOK, struct {
		Itens     []Gerente `json:"itens"`
		Total     int       `json:"total"`
		Pagina    int       `json:"pagina"`
		PorPagina int       `json:"porPagina"`
	}{itens, len(itens), 1, max(len(itens), 20)})
}

func soDono(p PapelNaFeiraRow) error {
	if !p.Dono {
		return errSemPermissao
	}
	return nil
}

func (m *Modulo) adicionarGerente(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	conferir := func(_ *Queries, _ string, p PapelNaFeiraRow) error { return soDono(p) }
	if err := m.comGestor(ctx, r, conferir); err != nil {
		responderErro(w, "adicionar gerente", err)
		return
	}
	var corpo struct {
		Email string `json:"email"`
	}
	if !httpapi.LerJSON(w, r, corpoGerente, &corpo) {
		return
	}
	email := strings.TrimSpace(corpo.Email)
	if len(email) > 254 || !strings.Contains(email, "@") || temControle(email, false) {
		httpapi.DadosInvalidos(w, "Informe um e-mail válido.")
		return
	}
	var g Gerente
	err := m.comGestor(ctx, r, func(q *Queries, feira string, p PapelNaFeiraRow) error {
		if err := soDono(p); err != nil {
			return err
		}
		if !m.limite.Tentar("gerente busca "+p.Eu, buscasMaximas) {
			return errMuitasBuscas
		}
		u, err := q.BuscarUsuario(ctx, email)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return errSemUsuario
		case err != nil:
			return err
		case u.ID == p.Eu:
			return errDonoGerente
		}
		g = Gerente{u.ID, u.Nome, Permissoes{true, true, true, true, true, true}}
		err = q.InserirGerente(ctx, InserirGerenteParams{FeiraID: feira, UsuarioID: u.ID})
		if violaUnico(err, "feira_gerentes_pkey") {
			return errGerenteExiste
		}
		return err
	})
	if err != nil {
		responderErro(w, "adicionar gerente", err)
		return
	}
	httpapi.JSON(w, http.StatusCreated, g)
}

func (m *Modulo) configurarGerente(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := m.comGestor(ctx, r, func(_ *Queries, _ string, p PapelNaFeiraRow) error { return soDono(p) }); err != nil {
		responderErro(w, "configurar gerente", err)
		return
	}
	var c struct {
		EditarFeira, Datas, Convidar, Remover, VerLotes, BloquearLotes *bool
	}
	if !httpapi.LerJSON(w, r, corpoGerente, &c) {
		return
	}
	for _, v := range []*bool{c.EditarFeira, c.Datas, c.Convidar, c.Remover, c.VerLotes, c.BloquearLotes} {
		if v == nil {
			httpapi.DadosInvalidos(w, "Informe todas as permissões.")
			return
		}
	}
	perm := Permissoes{*c.EditarFeira, *c.Datas, *c.Convidar, *c.Remover, *c.VerLotes, *c.BloquearLotes}
	var g Gerente
	err := m.comGestor(ctx, r, func(q *Queries, feira string, p PapelNaFeiraRow) error {
		if err := soDono(p); err != nil {
			return err
		}
		id, err := idDaRota(r, "usuarioId", errSemGerente)
		if err != nil {
			return err
		}
		nome, err := q.ConfigurarGerente(ctx, ConfigurarGerenteParams{
			FeiraID: feira, UsuarioID: id, EditarFeira: perm.EditarFeira, Datas: perm.Datas,
			Convidar: perm.Convidar, Remover: perm.Remover, VerLotes: perm.VerLotes, BloquearLotes: perm.BloquearLotes,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return errSemGerente
		}
		g = Gerente{strings.ToLower(id), nome, perm}
		return err
	})
	if err != nil {
		responderErro(w, "configurar gerente", err)
		return
	}
	httpapi.JSON(w, http.StatusOK, g)
}

func (m *Modulo) removerGerente(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	err := m.comGestor(ctx, r, func(q *Queries, feira string, p PapelNaFeiraRow) error {
		id, err := idDaRota(r, "usuarioId", errSemGerente)
		if !strings.EqualFold(r.PathValue("usuarioId"), p.Eu) {
			if err := soDono(p); err != nil {
				return err
			}
		}
		if err != nil {
			return err
		}
		n, err := q.RemoverGerente(ctx, RemoverGerenteParams{FeiraID: feira, UsuarioID: id})
		if err == nil && n == 0 {
			return errSemGerente
		}
		return err
	})
	if err != nil {
		responderErro(w, "remover gerente", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
