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
			Rotas(bancoFalso{c.ping}).ServeHTTP(w, httptest.NewRequest(c.metodo, c.caminho, nil))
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
