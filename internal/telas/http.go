package telas

import (
	"context"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/leandrowanderley/feiragado-back/internal/catalogo"
	"github.com/leandrowanderley/feiragado-back/internal/feiras"
	httpapi "github.com/leandrowanderley/feiragado-back/internal/http"
	"github.com/leandrowanderley/feiragado-back/internal/limite"
)

type tiposAnimal interface {
	Tipos(ctx context.Context, usuario, papel string) ([]catalogo.Tipo, error)
}

type fonteDeFeiras interface {
	Prateleira(ctx context.Context, usuario, papel string) ([]feiras.Vitrine, error)
	Publica(ctx context.Context, usuario, papel, id string) (feiras.Publica, bool, error)
	RegistrarAcesso(ctx context.Context, usuario, papel, id string) error
}

// Máximos de acessos gravados por janela, para o mesmo visitante ou conta.
const (
	acessosPorFeira  = 5
	acessosPorOrigem = 60
)

type Modulo struct {
	tipos  tiposAnimal
	feiras fonteDeFeiras
	limite *limite.Limitador
}

func Novo(tipos tiposAnimal, f fonteDeFeiras) *Modulo { return &Modulo{tipos, f, limite.Novo()} }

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
	var montada tela
	var err error
	switch nome {
	case "home":
		montada, err = m.home(r)
	case "feira":
		id := r.URL.Query().Get("feiraId")
		if id == "" {
			httpapi.Falha(w, http.StatusBadRequest, "dados_invalidos", "Informe o feiraId.")
			return
		}
		var achou bool
		if montada, achou, err = m.feira(r, id); err == nil && !achou {
			httpapi.Falha(w, http.StatusNotFound, "feira_nao_encontrada", "Feira não encontrada.")
			return
		}
	default:
		httpapi.Falha(w, http.StatusNotFound, "tela_nao_encontrada", "Tela não encontrada.")
		return
	}
	if err != nil {
		slog.Error("montar tela "+nome, "erro", err)
		httpapi.ErroInterno(w)
		return
	}
	montada.Secoes = filtrar(montada.Secoes, versaoMinima, versao)
	httpapi.JSON(w, http.StatusOK, struct {
		VersaoEsquema int    `json:"versaoEsquema"`
		Tela          tela   `json:"tela"`
		CacheAte      string `json:"cacheAte"`
	}{versaoEsquema, montada, time.Now().Add(time.Hour).UTC().Format(time.RFC3339)})
}

func (m *Modulo) home(r *http.Request) (tela, error) {
	s := httpapi.SessaoDe(r.Context())
	tipos, err := m.tipos.Tipos(r.Context(), s.UsuarioID, s.Papel)
	if err != nil {
		return tela{}, err
	}
	vitrine, err := m.feiras.Prateleira(r.Context(), s.UsuarioID, s.Papel)
	return montarHome(tipos, vitrine), err
}

func (m *Modulo) feira(r *http.Request, id string) (tela, bool, error) {
	s := httpapi.SessaoDe(r.Context())
	f, achou, err := m.feiras.Publica(r.Context(), s.UsuarioID, s.Papel, id)
	if err != nil || !achou {
		return tela{}, false, err
	}
	m.registrarAcesso(r, s, f.ID)
	return montarFeira(f), true, nil
}

// registrarAcesso não derruba a tela: acima do limite não grava, e falha só vai para o log.
func (m *Modulo) registrarAcesso(r *http.Request, s httpapi.Sessao, id string) {
	quem := s.UsuarioID
	if quem == "" {
		quem = limite.Origem(r.RemoteAddr)
	}
	if !m.limite.Tentar(quem, acessosPorOrigem) || !m.limite.Tentar(quem+" "+id, acessosPorFeira) {
		return
	}
	if err := m.feiras.RegistrarAcesso(r.Context(), s.UsuarioID, s.Papel, id); err != nil {
		slog.Error("registrar acesso à feira", "erro", err)
	}
}
