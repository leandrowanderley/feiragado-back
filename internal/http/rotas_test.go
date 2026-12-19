package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type bancoFalso struct{ err error }

func (b bancoFalso) Ping(context.Context) error { return b.err }

type authFalso struct {
	sessao Sessao
	err    error
}

func (authFalso) Registrar(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/quem", func(w http.ResponseWriter, r *http.Request) {
		JSON(w, http.StatusOK, SessaoDe(r.Context()))
	})
}

func (a authFalso) Resolver(context.Context, string) (Sessao, error) { return a.sessao, a.err }

func TestSessao(t *testing.T) {
	casos := []struct {
		nome, cookie string
		auth         authFalso
		status       int
		corpo        string
	}{
		{"visitante", "", authFalso{err: errors.New("não devia consultar")}, 200, `{"UsuarioID":"","Papel":""}`},
		{"logado", "t", authFalso{sessao: Sessao{"u", "usuario"}}, 200, `{"UsuarioID":"u","Papel":"usuario"}`},
		{"falha", "t", authFalso{err: errors.New("detalhe interno")}, 500,
			`{"erro":{"codigo":"erro_interno","mensagem":"Algo deu errado. Tente de novo."}}`},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/api/v1/quem", nil)
			if c.cookie != "" {
				r.AddCookie(&http.Cookie{Name: CookieSessao, Value: c.cookie})
			}
			w := httptest.NewRecorder()
			Rotas(bancoFalso{}, c.auth).ServeHTTP(w, r)
			if w.Code != c.status || strings.TrimSpace(w.Body.String()) != c.corpo {
				t.Fatalf("%d %s", w.Code, w.Body)
			}
		})
	}
}

func TestRotas(t *testing.T) {
	casos := []struct {
		nome, metodo, caminho string
		ping                  error
		status                int
		corpo                 string
	}{
		{"saúde", "GET", "/api/v1/saude", nil, 200, `{"banco":"ok","status":"ok"}`},
		{"banco fora", "GET", "/api/v1/saude", errors.New("detalhe interno"), 503,
			`{"erro":{"codigo":"banco_indisponivel","mensagem":"Serviço indisponível. Tente de novo em instantes."}}`},
		{"rota inexistente", "GET", "/api/v1/nada", nil, 404,
			`{"erro":{"codigo":"rota_nao_encontrada","mensagem":"Rota não encontrada."}}`},
		{"método errado", "POST", "/api/v1/saude", nil, 404,
			`{"erro":{"codigo":"rota_nao_encontrada","mensagem":"Rota não encontrada."}}`},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			w := httptest.NewRecorder()
			Rotas(bancoFalso{c.ping}, authFalso{}).ServeHTTP(w, httptest.NewRequest(c.metodo, c.caminho, nil))
			if w.Code != c.status || strings.TrimSpace(w.Body.String()) != c.corpo {
				t.Fatalf("%d %s", w.Code, w.Body)
			}
			if tipo := w.Header().Get("Content-Type"); tipo != "application/json; charset=utf-8" {
				t.Fatalf("Content-Type = %q", tipo)
			}
		})
	}
}

func TestRecuperacao(t *testing.T) {
	h := recuperacao(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("x") }))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 500 || !strings.Contains(w.Body.String(), `"codigo":"erro_interno"`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}
