package telas

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/leandrowanderley/feiragado-back/internal/catalogo"
)

type falso struct {
	tipos []catalogo.Tipo
	err   error
}

func (f falso) Tipos(context.Context, string, string) ([]catalogo.Tipo, error) { return f.tipos, f.err }

func bovino() falso {
	icone := "bovino"
	return falso{tipos: []catalogo.Tipo{{Slug: "bovino", Nome: "Bovino", Icone: &icone}}}
}

func pedir(f falso, tela string, versao ...string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	Novo(f).Registrar(mux)
	r := httptest.NewRequest("GET", "/api/v1/telas/"+tela, nil)
	for _, v := range versao {
		r.Header.Add("X-Esquema-Versao", v)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w
}

func validar(t *testing.T, corpo []byte) {
	t.Helper()
	esquema, err := jsonschema.NewCompiler().Compile("../../api/sdui/esquema-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(corpo))
	if err != nil {
		t.Fatal(err)
	}
	if err := esquema.Validate(doc); err != nil {
		t.Fatal(err)
	}
}

func ler(t *testing.T, corpo []byte) (r map[string]any) {
	t.Helper()
	if err := json.Unmarshal(corpo, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestHomeIgualAoExemplo(t *testing.T) {
	w := pedir(bovino(), "home", "1")
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	validar(t, w.Body.Bytes())
	exemplo, err := os.ReadFile("../../api/sdui/exemplos/home.json")
	if err != nil {
		t.Fatal(err)
	}
	obtido, quero := ler(t, w.Body.Bytes()), ler(t, exemplo)
	delete(obtido, "cacheAte")
	delete(quero, "cacheAte")
	if !reflect.DeepEqual(obtido, quero) {
		t.Fatalf("obtido %v\nquero %v", obtido, quero)
	}
}

func TestHomeSemTiposNemIcone(t *testing.T) {
	for _, f := range []falso{{}, {tipos: []catalogo.Tipo{{Slug: "bovino", Nome: "Bovino"}}}} {
		w := pedir(f, "home")
		validar(t, w.Body.Bytes())
		if strings.Contains(w.Body.String(), `"icone"`) || strings.Contains(w.Body.String(), "null") {
			t.Fatal(w.Body)
		}
	}
}

func TestVersaoDoApp(t *testing.T) {
	casos := []struct {
		versao []string
		status int
		secoes int
	}{
		{nil, 200, 4},
		{[]string{"2"}, 200, 4},
		{[]string{"0"}, 200, 0},
		{[]string{"-1"}, 400, 0},
		{[]string{"um"}, 400, 0},
		{[]string{""}, 400, 0},
		{[]string{"1", "1"}, 400, 0},
	}
	for _, c := range casos {
		w := pedir(bovino(), "home", c.versao...)
		if w.Code != c.status {
			t.Fatalf("%q: %d %s", c.versao, w.Code, w.Body)
		}
		if c.status != 200 {
			continue
		}
		validar(t, w.Body.Bytes())
		secoes, ok := ler(t, w.Body.Bytes())["tela"].(map[string]any)["secoes"].([]any)
		if !ok || len(secoes) != c.secoes {
			t.Fatalf("%q: %s", c.versao, w.Body)
		}
	}
}

func TestFiltrarComponenteMaisNovo(t *testing.T) {
	secoes := []secao{{Tipo: "antigo"}, {Tipo: "novo"}, {Tipo: "desconhecido"}}
	minimas := map[string]int{"antigo": 1, "novo": 2}
	obtido := filtrar(secoes, minimas, 1)
	if !slices.Equal(obtido, secoes[:1]) {
		t.Fatalf("%+v", obtido)
	}
}

func TestErros(t *testing.T) {
	casos := []struct {
		f      falso
		tela   string
		status int
		codigo string
	}{
		{bovino(), "busca", 404, "tela_nao_encontrada"},
		{bovino(), "Home", 400, "dados_invalidos"},
		{falso{err: errors.New("detalhe interno")}, "home", 500, "erro_interno"},
	}
	for _, c := range casos {
		w := pedir(c.f, c.tela)
		if w.Code != c.status || !strings.Contains(w.Body.String(), `"codigo":"`+c.codigo+`"`) ||
			strings.Contains(w.Body.String(), "detalhe") || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d %s", c.tela, w.Code, w.Body)
		}
	}
}
