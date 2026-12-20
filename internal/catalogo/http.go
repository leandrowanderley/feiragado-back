package catalogo

import (
	"context"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"strconv"

	httpapi "github.com/leandrowanderley/feiragado-back/internal/http"
)

type paginador interface {
	pagina(ctx context.Context, usuario, papel string, limite, pular int64) ([]Tipo, int64, error)
	cidades(ctx context.Context, usuario, papel, uf string, limite, pular int64) ([]Cidade, int64, error)
}

type Modulo struct{ repo paginador }

func Novo(repo *Repo) *Modulo { return &Modulo{repo} }

func (m *Modulo) Registrar(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/tipos-animal", m.listar)
	mux.HandleFunc("GET /api/v1/cidades", m.listarCidades)
}

func inteiro(q url.Values, campo string, padrao, maximo int64) (int64, bool) {
	if !q.Has(campo) {
		return padrao, true
	}
	n, err := strconv.ParseUint(q.Get(campo), 10, 63)
	return int64(n), err == nil && len(q[campo]) == 1 && n >= 1 && int64(n) <= maximo
}

func (m *Modulo) listar(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	pagina, ok := inteiro(q, "pagina", 1, math.MaxInt32)
	if !ok {
		httpapi.Falha(w, http.StatusBadRequest, "dados_invalidos", "O campo pagina é inválido.")
		return
	}
	porPagina, ok := inteiro(q, "porPagina", 20, 100)
	if !ok {
		httpapi.Falha(w, http.StatusBadRequest, "dados_invalidos", "O campo porPagina é inválido.")
		return
	}
	s := httpapi.SessaoDe(r.Context())
	tipos, total, err := m.repo.pagina(r.Context(), s.UsuarioID, s.Papel, porPagina, (pagina-1)*porPagina)
	if err != nil {
		slog.Error("listar tipos de animal", "erro", err)
		httpapi.ErroInterno(w)
		return
	}
	httpapi.JSON(w, http.StatusOK, struct {
		Itens     []Tipo `json:"itens"`
		Total     int64  `json:"total"`
		Pagina    int64  `json:"pagina"`
		PorPagina int64  `json:"porPagina"`
	}{append([]Tipo{}, tipos...), total, pagina, porPagina})
}
