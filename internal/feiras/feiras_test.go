package feiras

import (
	"bytes"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/leandrowanderley/feiragado-back/internal/armazenamento"
)

func TestCodigo(t *testing.T) {
	c := gerarTextoCodigo()
	if len(c) != 14 || c[4] != '-' || c[9] != '-' || strings.Trim(c, alfabeto+"-") != "" {
		t.Fatalf("código %q", c)
	}
	if !bytes.Equal(hashCodigo("dema dema-2345"), hashCodigo("DEMADEMA2345")) {
		t.Fatal("normalização do código")
	}
}

func valido() Dados {
	return Dados{Nome: " Feira Teste ", Detalhes: Detalhes{CidadeID: 2704302, Endereco: "Rua X", HorarioAbertura: "06:00"}}
}

func TestValidar(t *testing.T) {
	d, vazio := valido(), "  "
	d.Descricao = &vazio
	if msg := d.validar(); msg != "" || d.Nome != "Feira Teste" || d.Descricao != nil {
		t.Fatalf("%q %+v", msg, d)
	}
	lat, oito, longo := 1.0, int16(8), strings.Repeat("a", 2001)
	for i, estragar := range []func(*Dados){
		func(d *Dados) { d.Nome = "ab" },
		func(d *Dados) { d.CidadeID = 0 },
		func(d *Dados) { d.Endereco = "" },
		func(d *Dados) { d.HorarioAbertura = "24:00" },
		func(d *Dados) { d.Latitude = &lat },
		func(d *Dados) { d.DiaSemana = &oito },
		func(d *Dados) { d.Estrutura = &longo },
	} {
		d := valido()
		estragar(&d)
		if d.validar() == "" {
			t.Errorf("caso %d passou", i)
		}
	}
	if s := slug("Feira do Sertão (fictícia)"); s != "feira-do-sertao-ficticia" {
		t.Errorf("slug %q", s)
	}
}

func fotoPNG() []byte {
	var b bytes.Buffer
	png.Encode(&b, image.NewGray(image.Rect(0, 0, 2, 2)))
	return b.Bytes()
}

func enviar(partes map[string][]byte, comDados bool) (envio, error) {
	var b bytes.Buffer
	m := multipart.NewWriter(&b)
	for nome, conteudo := range partes {
		p, _ := m.CreateFormFile(nome, "a.jpg")
		p.Write(conteudo)
	}
	m.Close()
	r := httptest.NewRequest("POST", "/", &b)
	r.Header.Set("Content-Type", m.FormDataContentType())
	return lerEnvio(httptest.NewRecorder(), r, comDados)
}

func TestEnvio(t *testing.T) {
	e, err := enviar(map[string][]byte{"capa": fotoPNG(), "dados": []byte(`{"nome":"Feira"}`)}, true)
	if err != nil || e.ext != ".png" || e.dados.Nome != "Feira" {
		t.Fatalf("%v %+v", err, e)
	}
	casos := []struct {
		partes   map[string][]byte
		comDados bool
		quero    error
	}{
		{map[string][]byte{"capa": []byte("GIF89a....")}, false, errFotoInvalida},
		{map[string][]byte{"capa": []byte("\xff\xd8\xff nada")}, false, errFotoInvalida},
		{map[string][]byte{"capa": make([]byte, fotoMaxima+1)}, false, errFotoGrande},
		{map[string][]byte{"capa": make([]byte, 2*fotoMaxima)}, false, errFotoGrande},
		{map[string][]byte{"capa": fotoPNG()}, true, errEnvio},
		{map[string][]byte{"outra": fotoPNG()}, false, errEnvio},
		{map[string][]byte{"capa": fotoPNG(), "dados": []byte("null")}, true, errEnvio},
	}
	for i, c := range casos {
		if _, err := enviar(c.partes, c.comDados); err != c.quero {
			t.Errorf("caso %d: %v, quero %v", i, err, c.quero)
		}
	}
}

func TestCapaESessao(t *testing.T) {
	d := armazenamento.NovoDisco(t.TempDir())
	d.Gravar(t.Context(), "capas/abc.png", fotoPNG())
	d.Gravar(t.Context(), "segredo.png", fotoPNG())
	mux := http.NewServeMux()
	Novo(nil, d).Registrar(mux)
	for caminho, status := range map[string]int{
		"/api/v1/fotos/capas/abc.png":              200,
		"/api/v1/fotos/capas/nao.png":              404,
		"/api/v1/fotos/capas/ABC.png":              404,
		"/api/v1/fotos/capas/..%2Fsegredo.png":     404,
		"/api/v1/fotos/capas/%2e%2e%2fsegredo.png": 404,
		"/api/v1/minhas-feiras":                    401,
		"/api/v1/feiras/x/gestao":                  401,
	} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", caminho, nil))
		if w.Code != status {
			t.Errorf("%s: %d %s", caminho, w.Code, w.Body)
		}
	}
}
