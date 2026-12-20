// Package httpapi tem as rotas, os middlewares e o formato das respostas.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

type Banco interface {
	Ping(ctx context.Context) error
}

// Modulo registra as rotas de um domínio.
type Modulo interface {
	Registrar(mux *http.ServeMux)
}

func Rotas(banco Banco, auth Autenticador, modulos ...Modulo) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/saude", saude(banco))
	for _, m := range append([]Modulo{auth}, modulos...) {
		m.Registrar(mux)
	}
	// Sem método no padrão: método errado também cai aqui, no formato do contrato.
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		Falha(w, http.StatusNotFound, "rota_nao_encontrada", "Rota não encontrada.")
	})
	return registro(recuperacao(sessao(auth, semPontos(mux))))
}

// semPontos evita que o mux redirecione caminho de foto com "..": a resposta é 404.
func semPontos(prox http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/v1/fotos/") && strings.Contains(r.URL.Path, "..") {
			Falha(w, http.StatusNotFound, "foto_nao_encontrada", "Foto não encontrada.")
			return
		}
		prox.ServeHTTP(w, r)
	})
}

func saude(banco Banco) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancelar := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancelar()
		if err := banco.Ping(ctx); err != nil {
			slog.Warn("banco indisponível", "erro", err)
			Falha(w, http.StatusServiceUnavailable, "banco_indisponivel", "Serviço indisponível. Tente de novo em instantes.")
			return
		}
		JSON(w, http.StatusOK, map[string]string{"status": "ok", "banco": "ok"})
	}
}
