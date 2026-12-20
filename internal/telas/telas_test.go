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
	"github.com/leandrowanderley/feiragado-back/internal/feiras"
)

type falso struct {
	tipos []catalogo.Tipo
	err   error
	fonte *feirasFalsas
}

type feirasFalsas struct {
	vitrine    []feiras.Vitrine
	publica    *feiras.Publica
	acessos    int
	falhaGrava error
}

func (f *feirasFalsas) Prateleira(context.Context, string, string) ([]feiras.Vitrine, error) {
	return f.vitrine, nil
}

func (f *feirasFalsas) Publica(context.Context, string, string, string) (feiras.Publica, bool, error) {
	if f.publica == nil {
		return feiras.Publica{}, false, nil
	}
	return *f.publica, true, nil
}

func (f *feirasFalsas) RegistrarAcesso(context.Context, string, string, string) error {
	f.acessos++
	return f.falhaGrava
}

func (f falso) Tipos(context.Context, string, string) ([]catalogo.Tipo, error) { return f.tipos, f.err }

func bovino() falso {
	icone := "bovino"
	return falso{tipos: []catalogo.Tipo{{Slug: "bovino", Nome: "Bovino", Icone: &icone}}}
}

func pedir(f falso, tela string, versao ...string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	if f.fonte == nil {
		f.fonte = &feirasFalsas{}
	}
	Novo(f, f.fonte).Registrar(mux)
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
		{bovino(), "feira", 400, "dados_invalidos"},
		{bovino(), "feira?feiraId=x", 404, "feira_nao_encontrada"},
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

func igualAoExemplo(t *testing.T, corpo []byte, arquivo string) {
	t.Helper()
	validar(t, corpo)
	exemplo, err := os.ReadFile("../../api/sdui/exemplos/" + arquivo)
	if err != nil {
		t.Fatal(err)
	}
	obtido, quero := ler(t, corpo), ler(t, exemplo)
	delete(obtido, "cacheAte")
	delete(quero, "cacheAte")
	if !reflect.DeepEqual(obtido, quero) {
		t.Fatalf("obtido %v\nquero %v", obtido, quero)
	}
}

const idAgreste = "00000000-0000-4000-8000-000000000101"

func TestHomeComFeiras(t *testing.T) {
	f := bovino()
	f.fonte = &feirasFalsas{vitrine: []feiras.Vitrine{{ID: idAgreste, Nome: "Feira do Agreste (fictícia)",
		Cidade: "Arapiraca", UF: "AL", CapaURL: "/api/v1/fotos/capas/feira-agreste.jpg", ProximaData: "2026-12-21"}}}
	igualAoExemplo(t, pedir(f, "home").Body.Bytes(), "home_com_feiras.json")
	f.fonte.vitrine[0].ProximaData = ""
	w := pedir(f, "home")
	validar(t, w.Body.Bytes())
	if strings.Contains(w.Body.String(), "proximaData") {
		t.Fatal(w.Body)
	}
}

func agreste() *feiras.Publica {
	return &feiras.Publica{ID: idAgreste, Nome: "Feira do Agreste (fictícia)", Cidade: "Arapiraca", UF: "AL",
		CapaURL: "/api/v1/fotos/capas/feira-agreste.jpg", Endereco: "Parque de Exposições, s/n (fictício)",
		Horario: "06:00", Descricao: "Feira fictícia para testes.", ComoChegar: "Rodovia AL-220, km 1 (fictício).",
		Estrutura: "Curral e embarcadouro.", RegrasTaxas: "Sem taxa de entrada (fictício).",
		DocumentosExigidos: "GTA e comprovante de vacinação.",
		Datas: []feiras.DataPublica{{Data: "2026-12-21"}, {Data: "2026-12-28", Cancelada: true, Motivo: "recesso (fictício)"},
			{Data: "2027-01-04"}, {Data: "2027-01-11"}}}
}

func TestTelaFeira(t *testing.T) {
	f := bovino()
	f.fonte = &feirasFalsas{publica: agreste(), falhaGrava: errors.New("sem banco")}
	w := pedir(f, "feira?feiraId="+idAgreste)
	if w.Code != 200 || f.fonte.acessos != 1 {
		t.Fatalf("%d %d %s", w.Code, f.fonte.acessos, w.Body)
	}
	igualAoExemplo(t, w.Body.Bytes(), "feira.json")

	f.fonte.publica = &feiras.Publica{ID: idAgreste, Nome: "Feira", Cidade: "Arapiraca", UF: "AL",
		Endereco: "Rua", Horario: "06:00", CapaURL: "/api/v1/fotos/capas/a.jpg"}
	w = pedir(f, "feira?feiraId="+idAgreste)
	validar(t, w.Body.Bytes())
	if !strings.Contains(w.Body.String(), `"proximasDatas":[]`) || strings.Contains(w.Body.String(), "bloco_texto") {
		t.Fatal(w.Body)
	}
}

func TestLimiteDeAcessos(t *testing.T) {
	fonte := &feirasFalsas{publica: agreste()}
	mux := http.NewServeMux()
	Novo(bovino(), fonte).Registrar(mux)
	for range acessosPorFeira + 2 {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/telas/feira?feiraId="+idAgreste, nil))
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
	}
	if fonte.acessos != acessosPorFeira {
		t.Fatal(fonte.acessos)
	}
}
