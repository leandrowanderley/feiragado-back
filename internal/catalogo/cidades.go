package catalogo

import (
	"context"
	"log/slog"
	"math"
	"net/http"
	"regexp"

	"github.com/jackc/pgx/v5"

	httpapi "github.com/leandrowanderley/feiragado-back/internal/http"
)

type Cidade struct {
	ID   int32  `json:"id"`
	Nome string `json:"nome"`
	UF   string `json:"uf"`
}

var formatoUF = regexp.MustCompile(`^[A-Z]{2}$`)

func (r *Repo) cidades(ctx context.Context, usuario, papel, uf string, limite, pular int64) (cidades []Cidade, total int64, err error) {
	err = r.bd.Tx(ctx, usuario, papel, func(tx pgx.Tx) error {
		q := New(tx)
		if total, err = q.ContarCidades(ctx, uf); err != nil {
			return err
		}
		linhas, err := q.PaginaCidades(ctx, PaginaCidadesParams{Uf: uf, Limite: limite, Pular: pular})
		for _, l := range linhas {
			cidades = append(cidades, Cidade{l.CodigoIbge, l.Nome, l.Uf})
		}
		return err
	})
	return cidades, total, err
}

func (m *Modulo) listarCidades(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	uf := q.Get("uf")
	if q.Has("uf") && (len(q["uf"]) != 1 || !formatoUF.MatchString(uf)) {
		httpapi.DadosInvalidos(w, "O campo uf é inválido.")
		return
	}
	pagina, ok := inteiro(q, "pagina", 1, math.MaxInt32)
	if !ok {
		httpapi.DadosInvalidos(w, "O campo pagina é inválido.")
		return
	}
	porPagina, ok := inteiro(q, "porPagina", 200, 200)
	if !ok {
		httpapi.DadosInvalidos(w, "O campo porPagina é inválido.")
		return
	}
	s := httpapi.SessaoDe(r.Context())
	cidades, total, err := m.repo.cidades(r.Context(), s.UsuarioID, s.Papel, uf, porPagina, (pagina-1)*porPagina)
	if err != nil {
		slog.Error("listar cidades", "erro", err)
		httpapi.ErroInterno(w)
		return
	}
	httpapi.JSON(w, http.StatusOK, struct {
		Itens     []Cidade `json:"itens"`
		Total     int64    `json:"total"`
		Pagina    int64    `json:"pagina"`
		PorPagina int64    `json:"porPagina"`
	}{append([]Cidade{}, cidades...), total, pagina, porPagina})
}
