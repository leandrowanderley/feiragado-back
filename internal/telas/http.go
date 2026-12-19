package telas

import (
	"context"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/leandrowanderley/feiragado-back/internal/catalogo"
	httpapi "github.com/leandrowanderley/feiragado-back/internal/http"
)

type tiposAnimal interface {
	Tipos(ctx context.Context, usuario, papel string) ([]catalogo.Tipo, error)
}

type Modulo struct{ tipos tiposAnimal }

func Novo(tipos tiposAnimal) *Modulo { return &Modulo{tipos} }

func (m *Modulo) Registrar(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/telas/{tela}", m.obter)
}

var nomeDeTela = regexp.MustCompile(`^[a-z_]+$`)

// versaoDoApp lê X-Esquema-Versao. Sem o cabeçalho, vale 1.
func versaoDoApp(h http.Header) (int, bool) {
	valores := h.Values("X-Esquema-Versao")
	if len(valores) == 0 {
		return 1, true
	}
	n, err := strconv.ParseUint(valores[0], 10, 31)
	return int(n), err == nil && len(valores) == 1
}

func (m *Modulo) obter(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	nome := r.PathValue("tela")
	if !nomeDeTela.MatchString(nome) {
		httpapi.Falha(w, http.StatusBadRequest, "dados_invalidos", "Nome de tela inválido.")
		return
	}
	versao, ok := versaoDoApp(r.Header)
	if !ok {
		httpapi.Falha(w, http.StatusBadRequest, "dados_invalidos", "O campo X-Esquema-Versao é inválido.")
		return
	}
	if nome != "home" {
		httpapi.Falha(w, http.StatusNotFound, "tela_nao_encontrada", "Tela não encontrada.")
		return
	}
	s := httpapi.SessaoDe(r.Context())
	tipos, err := m.tipos.Tipos(r.Context(), s.UsuarioID, s.Papel)
	if err != nil {
		slog.Error("montar tela home", "erro", err)
		httpapi.ErroInterno(w)
		return
	}
	montada := montarHome(tipos)
	montada.Secoes = filtrar(montada.Secoes, versaoMinima, versao)
	httpapi.JSON(w, http.StatusOK, struct {
		VersaoEsquema int    `json:"versaoEsquema"`
		Tela          tela   `json:"tela"`
		CacheAte      string `json:"cacheAte"`
	}{versaoEsquema, montada, time.Now().Add(time.Hour).UTC().Format(time.RFC3339)})
}
