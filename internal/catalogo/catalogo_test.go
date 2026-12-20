package catalogo

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/leandrowanderley/feiragado-back/internal/banco"
)

type falso struct {
	limite, pular int64
	err           error
}

func (f *falso) pagina(_ context.Context, _, _ string, limite, pular int64) ([]Tipo, int64, error) {
	f.limite, f.pular = limite, pular
	icone := "bovino"
	if pular > 0 {
		return nil, 1, f.err
	}
	return []Tipo{{"00000000-0000-4000-8000-000000000001", "bovino", "Bovino", &icone}}, 1, f.err
}

func (f *falso) cidades(_ context.Context, _, _, uf string, limite, pular int64) ([]Cidade, int64, error) {
	f.limite, f.pular = limite, pular
	return []Cidade{{2704302, "Maceió", uf}}, 1, f.err
}

func TestListarCidades(t *testing.T) {
	casos := []struct {
		consulta string
		status   int
		corpo    string
	}{
		{"?uf=AL", 200, `{"itens":[{"id":2704302,"nome":"Maceió","uf":"AL"}],"total":1,"pagina":1,"porPagina":200}`},
		{"?uf=al", 400, `{"erro":{"codigo":"dados_invalidos","mensagem":"O campo uf é inválido."}}`},
		{"?porPagina=201", 400, `{"erro":{"codigo":"dados_invalidos","mensagem":"O campo porPagina é inválido."}}`},
	}
	for _, c := range casos {
		mux := http.NewServeMux()
		(&Modulo{&falso{}}).Registrar(mux)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/cidades"+c.consulta, nil))
		if w.Code != c.status || strings.TrimSpace(w.Body.String()) != c.corpo {
			t.Errorf("%q: %d %s", c.consulta, w.Code, w.Body)
		}
	}
}

func pedir(repo paginador, consulta string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	(&Modulo{repo}).Registrar(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/tipos-animal"+consulta, nil))
	return w
}

func TestListar(t *testing.T) {
	casos := []struct {
		consulta string
		status   int
		corpo    string
	}{
		{"", 200, `{"itens":[{"id":"00000000-0000-4000-8000-000000000001","slug":"bovino","nome":"Bovino","icone":"bovino"}],"total":1,"pagina":1,"porPagina":20}`},
		{"?pagina=3&porPagina=10", 200, `{"itens":[],"total":1,"pagina":3,"porPagina":10}`},
		{"?pagina=0", 400, `{"erro":{"codigo":"dados_invalidos","mensagem":"O campo pagina é inválido."}}`},
		{"?pagina=", 400, `{"erro":{"codigo":"dados_invalidos","mensagem":"O campo pagina é inválido."}}`},
		{"?pagina=99999999999999999999", 400, `{"erro":{"codigo":"dados_invalidos","mensagem":"O campo pagina é inválido."}}`},
		{"?porPagina=101", 400, `{"erro":{"codigo":"dados_invalidos","mensagem":"O campo porPagina é inválido."}}`},
		{"?porPagina=x", 400, `{"erro":{"codigo":"dados_invalidos","mensagem":"O campo porPagina é inválido."}}`},
	}
	for _, c := range casos {
		f := &falso{}
		w := pedir(f, c.consulta)
		if w.Code != c.status || strings.TrimSpace(w.Body.String()) != c.corpo {
			t.Errorf("%q: %d %s", c.consulta, w.Code, w.Body)
		}
		if c.consulta == "?pagina=3&porPagina=10" && (f.limite != 10 || f.pular != 20) {
			t.Errorf("limite %d, pular %d", f.limite, f.pular)
		}
	}
}

func TestListarFalha(t *testing.T) {
	w := pedir(&falso{err: errors.New("detalhe interno")}, "")
	if w.Code != 500 || strings.Contains(w.Body.String(), "detalhe") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

// Precisa de um Postgres com as migrations de feiragado-db, conectado como feiragado_app.
func TestRepoNoPostgres(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("sem TEST_DATABASE_URL")
	}
	ctx := context.Background()
	bd, err := banco.Abrir(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer bd.Fechar()
	r := NovoRepo(bd)

	tipos, err := r.Tipos(ctx, "", "")
	if err != nil {
		t.Fatal(err)
	}
	pagina, total, err := r.pagina(ctx, "", "", 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(tipos) == 0 || total != int64(len(tipos)) || len(pagina) != 1 || pagina[0].Slug != tipos[0].Slug {
		t.Fatalf("tipos = %+v, página = %+v, total = %d", tipos, pagina, total)
	}
}
