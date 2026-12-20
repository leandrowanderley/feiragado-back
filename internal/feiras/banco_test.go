package feiras_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/leandrowanderley/feiragado-back/internal/armazenamento"
	"github.com/leandrowanderley/feiragado-back/internal/auth"
	"github.com/leandrowanderley/feiragado-back/internal/banco"
	"github.com/leandrowanderley/feiragado-back/internal/feiras"
	httpapi "github.com/leandrowanderley/feiragado-back/internal/http"
)

type cliente struct {
	t    *testing.T
	http *http.Client
	url  string
}

func (c cliente) enviar(metodo, caminho, tipo string, corpo io.Reader, status int, codigo string) map[string]any {
	c.t.Helper()
	r, _ := http.NewRequest(metodo, c.url+"/api/v1"+caminho, corpo)
	r.Header.Set("Content-Type", tipo)
	resp, err := c.http.Do(r)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var v map[string]any
	json.Unmarshal(b, &v)
	erro, _ := v["erro"].(map[string]any)
	if resp.StatusCode != status || (codigo != "" && erro["codigo"] != codigo) {
		c.t.Fatalf("%s %s: %d %s, quero %d %s", metodo, caminho, resp.StatusCode, b, status, codigo)
	}
	return v
}

func (c cliente) json(metodo, caminho, corpo string, status int, codigo string) map[string]any {
	c.t.Helper()
	return c.enviar(metodo, caminho, "application/json", bytes.NewBufferString(corpo), status, codigo)
}

func (c cliente) foto(metodo, caminho, dados string, status int) map[string]any {
	c.t.Helper()
	var foto, b bytes.Buffer
	png.Encode(&foto, image.NewGray(image.Rect(0, 0, 2, 2)))
	m := multipart.NewWriter(&b)
	if dados != "" {
		m.WriteField("dados", dados)
	}
	p, _ := m.CreateFormFile("capa", "capa.png")
	p.Write(foto.Bytes())
	m.Close()
	return c.enviar(metodo, caminho, m.FormDataContentType(), &b, status, "")
}

// Precisa do Postgres de feiragado-db com o seed, conectado como feiragado_app.
func TestFluxoNoPostgres(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("sem TEST_DATABASE_URL")
	}
	bd, err := banco.Abrir(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(bd.Fechar)
	srv := httptest.NewServer(httpapi.Rotas(bd, auth.Novo(auth.NovoRepo(bd), false),
		feiras.Novo(bd, armazenamento.NovoDisco(t.TempDir()))))
	t.Cleanup(srv.Close)
	novo := func() cliente {
		jar, _ := cookiejar.New(nil)
		return cliente{t, &http.Client{Jar: jar}, srv.URL}
	}
	sufixo := time.Now().UnixNano()
	conta := func() (cliente, string, string) {
		c, email := novo(), fmt.Sprintf("t%d@exemplo.invalid", time.Now().UnixNano())
		u := c.json("POST", "/cadastro", `{"nome":"Teste (fictício)","email":"`+email+`","senha":"senha-ficticia-123"}`, 201, "")
		t.Cleanup(func() { c.json("DELETE", "/eu", "", 204, "") })
		return c, u["id"].(string), email
	}

	admin := novo()
	admin.json("POST", "/login", `{"email":"admin@exemplo.invalid","senha":"senha-ficticia-123"}`, 200, "")
	dono, donoID, donoEmail := conta()
	outro, outroID, outroEmail := conta()

	dono.json("POST", "/admin/codigos-dono", `{}`, 403, "sem_permissao")
	codigo := admin.json("POST", "/admin/codigos-dono", `{"observacao":"teste (fictício)"}`, 201, "")["codigo"].(string)
	novo().json("POST", "/codigos-dono/validar", `{"codigo":"`+codigo+`"}`, 204, "")
	dono.foto("POST", "/feiras", `{}`, 403)
	if u := dono.json("POST", "/codigos-dono/resgatar", `{"codigo":"`+codigo+`"}`, 200, ""); u["donoDeFeira"] != true {
		t.Fatal("resgate sem donoDeFeira")
	}
	if dono.json("GET", "/eu", "", 200, "")["donoDeFeira"] != true {
		t.Fatal("eu sem donoDeFeira")
	}
	dono.json("POST", "/codigos-dono/resgatar", `{"codigo":"`+codigo+`"}`, 404, "codigo_invalido")

	nome := fmt.Sprintf("Feira Teste %d (fictícia)", sufixo)
	dados := `{"nome":"` + nome + `","cidadeId":2704302,"endereco":"Rua Fictícia","horarioAbertura":"06:00","diaSemana":1,"latitude":-9.5,"longitude":-35.7}`
	t.Cleanup(func() {
		bd.Tx(context.Background(), donoID, banco.PapelUsuario, func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), "delete from app.feiras where dono_id = $1", donoID)
			return err
		})
	})
	dono.foto("POST", "/feiras", `{"nome":"Sem cidade"}`, 400)
	f := dono.foto("POST", "/feiras", dados, 201)
	if len(f["datas"].([]any)) != 4 || f["nome"] != nome || f["uf"] != "AL" || f["latitude"] != -9.5 || f["papel"] != "dono" {
		t.Fatalf("feira: %v", f)
	}
	gemea := dono.foto("POST", "/feiras", dados, 201)
	id := f["id"].(string)
	base := "/feiras/" + id
	dono.enviar("GET", f["capaUrl"].(string)[len("/api/v1"):], "", nil, 200, "")
	trocada := dono.foto("PUT", base+"/capa", "", 200)
	if trocada["capaUrl"] == f["capaUrl"] || gemea["id"] == id {
		t.Fatal("capa não trocou")
	}
	dono.enviar("GET", f["capaUrl"].(string)[len("/api/v1"):], "", nil, 404, "foto_nao_encontrada")

	outro.json("GET", base+"/gestao", "", 404, "feira_nao_encontrada")
	outro.json("PUT", base, dados, 404, "feira_nao_encontrada")
	outro.json("POST", base+"/datas", `{"data":"2099-01-02"}`, 404, "feira_nao_encontrada")
	dono.json("PUT", base, dados, 200, "")

	nova := dono.json("POST", base+"/datas", `{"data":"2099-01-02"}`, 201, "")["id"].(string)
	dono.json("POST", base+"/datas", `{"data":"2099-01-02"}`, 409, "data_ja_existe")
	dono.json("POST", base+"/datas", `{"data":"2020-01-02"}`, 400, "dados_invalidos")
	fixa := f["datas"].([]any)[0].(map[string]any)
	dono.json("POST", base+"/datas", `{"data":"`+fixa["data"].(string)+`"}`, 409, "data_ja_existe")
	d := dono.json("PUT", base+"/datas/"+nova, `{"status":"cancelada","motivo":"chuva"}`, 200, "")
	if d["motivoCancelamento"] != "chuva" {
		t.Fatalf("data: %v", d)
	}
	dono.json("PUT", base+"/datas/"+nova, `{"status":"agendada"}`, 200, "")
	dono.json("DELETE", base+"/datas/"+fixa["id"].(string), "", 409, "data_recorrente")
	dono.json("DELETE", base+"/datas/"+nova, "", 204, "")
	dono.json("DELETE", base+"/datas/"+nova, "", 404, "data_nao_encontrada")

	gerentes := base + "/gerentes"
	este := gerentes + "/" + outroID
	outro.json("GET", gerentes, "", 404, "feira_nao_encontrada")
	dono.json("POST", gerentes, `{"email":"ninguem@exemplo.invalid"}`, 404, "usuario_nao_encontrado")
	dono.json("POST", gerentes, `{"email":"`+donoEmail+`"}`, 400, "dados_invalidos")
	g := dono.json("POST", gerentes, `{"email":"`+outroEmail+`"}`, 201, "")
	for nome, v := range g["permissoes"].(map[string]any) {
		if v != true {
			t.Fatal("permissão desligada: " + nome)
		}
	}
	dono.json("POST", gerentes, `{"email":"`+outroEmail+`"}`, 409, "gerente_ja_adicionado")
	sem := `{"editarFeira":false,"datas":false,"convidar":true,"remover":true,"verLotes":true,"bloquearLotes":true}`
	outro.json("PUT", este, sem, 403, "sem_permissao")
	outro.json("POST", gerentes, `{"email":"`+outroEmail+`"}`, 403, "sem_permissao")
	outro.json("DELETE", gerentes+"/"+donoID, "", 403, "sem_permissao")
	dono.json("PUT", este, `{"datas":false}`, 400, "dados_invalidos")
	dono.json("PUT", este, sem, 200, "")
	if outro.json("GET", gerentes, "", 200, "")["total"] != 1.0 {
		t.Fatal("lista de gerentes")
	}
	minha := outro.json("GET", "/minhas-feiras", "", 200, "")["itens"].([]any)[0].(map[string]any)
	if minha["papel"] != "gerente" || minha["proximaData"] != fixa["data"] || minha["permissoes"].(map[string]any)["datas"] != false {
		t.Fatalf("minhas: %v", minha)
	}
	outro.json("PUT", base, dados, 403, "sem_permissao")
	outro.foto("PUT", base+"/capa", "", 403)
	outro.json("POST", base+"/datas", `{"data":"2099-01-02"}`, 403, "sem_permissao")

	outro.json("DELETE", este, "", 204, "")
	outro.json("GET", gerentes, "", 404, "feira_nao_encontrada")
	dono.json("DELETE", este, "", 404, "gerente_nao_encontrado")

	for range 4 { // o código repetido acima já contou uma no IP
		outro.json("POST", "/codigos-dono/resgatar", `{"codigo":"ZZZZ-ZZZZ-ZZZZ"}`, 404, "codigo_invalido")
	}
	outro.json("POST", "/codigos-dono/resgatar", `{"codigo":"ZZZZ-ZZZZ-ZZZZ"}`, 429, "muitas_tentativas")
	novo().json("POST", "/codigos-dono/validar", `{"codigo":"ZZZZ-ZZZZ-ZZZZ"}`, 429, "muitas_tentativas")
}
