package httpapi

import (
	"context"
	"log/slog"
	"net/http"
)

const CookieSessao = "feiragado_sessao"

// Sessao é quem fez a requisição. Valor zero é visitante.
type Sessao struct {
	UsuarioID string
	Papel     string
}

type Autenticador interface {
	Modulo
	// Resolver devolve a sessão vazia quando o token não vale mais.
	Resolver(ctx context.Context, token string) (Sessao, error)
}

type chaveSessao struct{}

func SessaoDe(ctx context.Context) Sessao {
	s, _ := ctx.Value(chaveSessao{}).(Sessao)
	return s
}

func sessao(auth Autenticador, prox http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(CookieSessao)
		if err != nil || c.Value == "" || r.URL.Path == "/api/v1/saude" {
			prox.ServeHTTP(w, r)
			return
		}
		s, err := auth.Resolver(r.Context(), c.Value)
		if err != nil {
			slog.Error("ler sessão", "erro", err)
			ErroInterno(w)
			return
		}
		prox.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), chaveSessao{}, s)))
	})
}
