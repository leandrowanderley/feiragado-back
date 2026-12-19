package httpapi

import (
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"
)

type gravador struct {
	http.ResponseWriter
	status int
}

func (g *gravador) WriteHeader(status int) {
	if g.status == 0 {
		g.status = status
	}
	g.ResponseWriter.WriteHeader(status)
}

func (g *gravador) Write(b []byte) (int, error) {
	if g.status == 0 {
		g.status = http.StatusOK
	}
	return g.ResponseWriter.Write(b)
}

func (g *gravador) Unwrap() http.ResponseWriter { return g.ResponseWriter }

// registro não grava query nem cabeçalhos, que podem ter dados pessoais.
func registro(prox http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		inicio := time.Now()
		g := &gravador{ResponseWriter: w}
		prox.ServeHTTP(g, r)
		slog.Info("requisição", "metodo", r.Method, "caminho", r.URL.Path,
			"status", g.status, "duracao", time.Since(inicio))
	})
}

func recuperacao(prox http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g := &gravador{ResponseWriter: w}
		defer func() {
			v := recover()
			if v == nil {
				return
			}
			if v == http.ErrAbortHandler {
				panic(v)
			}
			slog.Error("pânico", "valor", v, "pilha", string(debug.Stack()))
			if g.status == 0 {
				ErroInterno(g)
			}
		}()
		prox.ServeHTTP(g, r)
	})
}
