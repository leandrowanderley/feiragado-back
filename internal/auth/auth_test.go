package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/leandrowanderley/feiragado-back/internal/banco"
	httpapi "github.com/leandrowanderley/feiragado-back/internal/http"
	"github.com/leandrowanderley/feiragado-back/internal/limite"
)

const senha = "senha-ficticia-123"

type usuarioFalso struct {
	conta
	hash string
}

type memoria struct {
	usuarios map[string]usuarioFalso
	sessoes  map[string]string
	expira   map[string]time.Time
}

func novaMemoria() *memoria {
	return &memoria{map[string]usuarioFalso{}, map[string]string{}, map[string]time.Time{}}
}

func (m *memoria) criar(ctx context.Context, id, nome, email, hash string, s sessaoNova) error {
	if _, _, err := m.credencial(ctx, email); err == nil {
		return errEmailEmUso
	}
	m.usuarios[id] = usuarioFalso{conta{ID: id, Nome: nome, Email: email}, hash}
	return m.abrirSessao(ctx, id, s)
}

func (m *memoria) credencial(_ context.Context, email string) (string, string, error) {
	for id, u := range m.usuarios {
		if u.Email == email {
			return id, u.hash, nil
		}
	}
	return "", "", errNaoEncontrado
}

func (m *memoria) abrirSessao(_ context.Context, id string, s sessaoNova) error {
	m.sessoes[string(s.hash)] = id
	m.expira[string(s.hash)] = s.expira
	return nil
}

func (m *memoria) usuarioDaSessao(_ context.Context, hash []byte) (string, error) {
	if time.Now().After(m.expira[string(hash)]) {
		return "", nil
	}
	return m.sessoes[string(hash)], nil
}

func (m *memoria) ehAdmin(_ context.Context, id string) (bool, error) {
	return m.usuarios[id].Admin, nil
}

func (m *memoria) buscar(_ context.Context, id, _ string) (conta, error) {
	u, ok := m.usuarios[id]
	if !ok {
		return conta{}, errNaoEncontrado
	}
	return u.conta, nil
}

func (m *memoria) apagarSessao(_ context.Context, _, _ string, hash []byte) error {
	delete(m.sessoes, string(hash))
	return nil
}

func (m *memoria) apagarUsuario(_ context.Context, id, _ string) error {
	delete(m.usuarios, id)
	for h, dono := range m.sessoes {
		if dono == id {
			delete(m.sessoes, h)
		}
	}
	return nil
}

type semPing struct{}

func (semPing) Ping(context.Context) error { return nil }

type cliente struct {
	t      *testing.T
	h      http.Handler
	cookie *http.Cookie
	remoto string
}

func (c *cliente) pedir(metodo, caminho, corpo string, status int, trecho string) *httptest.ResponseRecorder {
	c.t.Helper()
	r := httptest.NewRequest(metodo, "/api/v1"+caminho, strings.NewReader(corpo))
	r.Header.Set("Content-Type", "application/json; charset=utf-8")
	if c.remoto != "" {
		r.RemoteAddr = c.remoto
	}
	if c.cookie != nil {
		r.AddCookie(c.cookie)
	}
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, r)
	if w.Code != status || !strings.Contains(w.Body.String(), trecho) {
		c.t.Fatalf("%s %s = %d %s, quero %d %s", metodo, caminho, w.Code, w.Body, status, trecho)
	}
	for _, ck := range w.Result().Cookies() {
		c.cookie = ck
	}
	return w
}

func corpo(campos map[string]string) string {
	b, _ := json.Marshal(campos)
	return string(b)
}

func cadastro(email string) string {
	return corpo(map[string]string{"nome": "Pessoa Exemplo (fictícia)", "email": email, "senha": senha})
}

func login(email, s string) string { return corpo(map[string]string{"email": email, "senha": s}) }

func novoCliente(t *testing.T, r repositorio) *cliente {
	return &cliente{t: t, h: httpapi.Rotas(semPing{}, Novo(r, false))}
}

// fluxo cobre os critérios do card contra qualquer repositório.
func fluxo(t *testing.T, r repositorio, email string) {
	c := novoCliente(t, r)
	w := c.pedir("POST", "/cadastro", cadastro(strings.ToUpper(email)), 201, `"email":"`+email+`","papel":"usuario","donoDeFeira":false`)
	ck := c.cookie
	if ck == nil || ck.Name != "feiragado_sessao" || ck.Value == "" || !ck.HttpOnly || ck.Path != "/" ||
		ck.SameSite != http.SameSiteLaxMode || ck.MaxAge != 30*24*60*60 || ck.Secure {
		t.Fatalf("cookie = %v", w.Header().Get("Set-Cookie"))
	}
	var u map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &u); err != nil || len(u) != 5 || len(u["id"].(string)) != 36 {
		t.Fatalf("corpo = %s", w.Body)
	}
	c.pedir("GET", "/eu", "", 200, w.Body.String())

	c.pedir("POST", "/cadastro", cadastro(email), 409, `"codigo":"email_em_uso"`)

	c.pedir("POST", "/logout", "", 204, "")
	if c.cookie.Value != "" || c.cookie.MaxAge >= 0 {
		t.Fatalf("cookie não expirou: %v", c.cookie)
	}
	c.cookie = ck
	c.pedir("GET", "/eu", "", 401, `"codigo":"nao_autenticado"`)
	c.cookie = nil
	c.pedir("POST", "/logout", "", 204, "")

	c.cookie = nil
	c.pedir("POST", "/login", login(email, "senha-errada"), 401, `"codigo":"credenciais_invalidas"`)
	c.pedir("POST", "/login", login("outra."+email, senha), 401, `"codigo":"credenciais_invalidas"`)
	c.pedir("POST", "/login", login(strings.ToUpper(email), senha), 200, `"email":"`+email+`"`)
	ck = c.cookie
	c.pedir("GET", "/eu", "", 200, `"nome":"Pessoa Exemplo (fictícia)"`)

	c.pedir("DELETE", "/eu", "", 204, "")
	if c.cookie.MaxAge >= 0 {
		t.Fatalf("cookie não expirou: %v", c.cookie)
	}
	c.cookie = ck
	c.pedir("GET", "/eu", "", 401, `"codigo":"nao_autenticado"`)
	c.pedir("DELETE", "/eu", "", 401, `"codigo":"nao_autenticado"`)
	c.cookie = nil
	c.pedir("POST", "/login", login(email, senha), 401, `"codigo":"credenciais_invalidas"`)
}

func TestFluxo(t *testing.T) { fluxo(t, novaMemoria(), "pessoa@exemplo.invalid") }

// Usa um Postgres com as migrations, conectando como feiragado_app. Só TEST_DATABASE_URL, pois grava dados.
func TestFluxoNoPostgres(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("sem TEST_DATABASE_URL")
	}
	bd, err := banco.Abrir(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer bd.Fechar()
	fluxo(t, NovoRepo(bd), "teste."+novoID()+"@exemplo.invalid")
}

func TestDadosInvalidos(t *testing.T) {
	c := novoCliente(t, novaMemoria())
	cad := func(nome, email, s string) string {
		return corpo(map[string]string{"nome": nome, "email": email, "senha": s})
	}
	const email = "pessoa@exemplo.invalid"
	for _, v := range []string{
		``, `{`, `null`, `[]`, cadastro(email) + `x`,
		cad("", email, senha), cad("   ", email, senha), cad(strings.Repeat("a", 121), email, senha), cad("a\x00b", email, senha),
		cad("Nome", "sem-arroba", senha), cad("Nome", " "+email, senha), cad("Nome", email, "1234567"),
		cad("Nome", email, strings.Repeat("a", 129)), cad("Nome", email, strings.Repeat("a", corpoMaximo)),
		`{"nome":1,"email":"pessoa@exemplo.invalid","senha":"12345678"}`,
	} {
		c.pedir("POST", "/cadastro", v, 400, `"codigo":"dados_invalidos"`)
	}
	c.pedir("POST", "/login", `{"email":"pessoa@exemplo.invalid"}`, 400, `"codigo":"dados_invalidos"`)
}

func TestMuitasTentativas(t *testing.T) {
	m := novaMemoria()
	s := Novo(m, false)
	agora := time.Now()
	s.limite.Agora = func() time.Time { return agora }
	c := &cliente{t: t, h: httpapi.Rotas(semPing{}, s)}
	const email = "pessoa@exemplo.invalid"
	const bloqueio = `"codigo":"muitas_tentativas"`
	c.pedir("POST", "/cadastro", cadastro(email), 201, "")
	c.cookie = nil

	for range maximoFalhas {
		c.pedir("POST", "/cadastro", cadastro(email), 409, "")
	}
	c.pedir("POST", "/cadastro", cadastro(email), 429, bloqueio)

	for range maximoFalhas - 1 {
		c.pedir("POST", "/login", login(email, "errada"), 401, "")
	}
	c.pedir("POST", "/login", login(email, senha), 200, "")
	c.cookie = nil
	for range maximoFalhas {
		c.pedir("POST", "/login", login(email, "errada"), 401, "")
	}
	c.pedir("POST", "/login", login(strings.ToUpper(email), senha), 429, bloqueio)
	c.pedir("POST", "/login", login("outra@exemplo.invalid", "errada"), 401, "")

	agora = agora.Add(limite.Janela)
	c.pedir("POST", "/login", login(email, senha), 200, "")
}

func TestCookieSeguroEAdmin(t *testing.T) {
	m := novaMemoria()
	s := Novo(m, true)
	c := &cliente{t: t, h: httpapi.Rotas(semPing{}, s)}
	c.pedir("POST", "/cadastro", cadastro("pessoa@exemplo.invalid"), 201, "")
	if !c.cookie.Secure {
		t.Fatal("quero Secure")
	}
	for id, u := range m.usuarios {
		u.Admin, u.Dono = true, true
		m.usuarios[id] = u
	}
	c.pedir("GET", "/eu", "", 200, `"papel":"admin","donoDeFeira":true`)
	got, err := s.Resolver(context.Background(), c.cookie.Value)
	if err != nil || got.Papel != banco.PapelAdmin {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestSenha(t *testing.T) {
	ctx := context.Background()
	h, err := gerarHash(ctx, senha)
	outro, _ := gerarHash(ctx, senha)
	if err != nil || !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") || h == outro {
		t.Fatalf("hash = %q", h)
	}
	for tentativa, quero := range map[string]bool{senha: true, "outra": false} {
		if ok, err := conferirSenha(ctx, tentativa, h); err != nil || ok != quero {
			t.Fatalf("%q: %v %v", tentativa, ok, err)
		}
	}
	if _, err := conferirSenha(ctx, senha, "x"); err == nil {
		t.Fatal("quero erro")
	}
}

const bloqueado = `"codigo":"muitas_tentativas"`

func TestTetoPorIPNoLogin(t *testing.T) {
	s := Novo(novaMemoria(), false)
	c := &cliente{t: t, h: httpapi.Rotas(semPing{}, s)}
	c.pedir("POST", "/cadastro", cadastro("certa@exemplo.invalid"), 201, "")
	c.cookie = nil
	for i := range maximoLoginIP {
		if i == maximoLoginIP-1 {
			// Acertar no meio não zera o contador do IP.
			c.pedir("POST", "/login", login("certa@exemplo.invalid", senha), 200, "")
			c.cookie = nil
		}
		c.pedir("POST", "/login", login(fmt.Sprintf("p%d@exemplo.invalid", i), "errada"), 401, "")
	}
	c.pedir("POST", "/login", login("mais@exemplo.invalid", "errada"), 429, bloqueado)
	c.pedir("POST", "/login", login("certa@exemplo.invalid", senha), 429, bloqueado)
	c.remoto = "198.51.100.7:1000"
	c.pedir("POST", "/login", login("certa@exemplo.invalid", senha), 200, "")
}

func TestTetoPorIPNoCadastro(t *testing.T) {
	c := novoCliente(t, novaMemoria())
	novo := func(i int) string { return cadastro(fmt.Sprintf("p%d@exemplo.invalid", i)) }
	for i := range maximoCadastroIP {
		c.remoto = fmt.Sprintf("[2001:db8:1:2::%x]:1000", i+1)
		c.pedir("POST", "/cadastro", novo(i), 201, "")
		c.cookie = nil
	}
	c.remoto = "[2001:db8:1:2:ffff::1]:1000"
	c.pedir("POST", "/cadastro", novo(100), 429, bloqueado)
	c.remoto = "[2001:db8:1:3::1]:1000"
	c.pedir("POST", "/cadastro", novo(100), 201, "")
}

func TestOrigem(t *testing.T) {
	for remoto, quero := range map[string]string{
		"192.0.2.1:80":              "192.0.2.1",
		"[::ffff:192.0.2.1]:80":     "192.0.2.1",
		"[2001:db8:1:2:3:4:5:6]:80": "2001:db8:1:2::/64",
		"[fe80::1%en0]:80":          "fe80::/64",
		"estranho":                  "estranho",
	} {
		if got := limite.Origem(remoto); got != quero {
			t.Errorf("origem(%q) = %q, quero %q", remoto, got, quero)
		}
	}
}

func TestFilaDoArgon(t *testing.T) {
	s := Novo(novaMemoria(), false)
	c := &cliente{t: t, h: httpapi.Rotas(semPing{}, s)}
	antes := esperaArgon
	esperaArgon = time.Millisecond
	defer func() { esperaArgon = antes }()
	for range calculosSimultaneos {
		vagasArgon <- struct{}{}
	}
	ocupado := true
	liberar := func() {
		if ocupado {
			ocupado = false
			for range calculosSimultaneos {
				<-vagasArgon
			}
		}
	}
	defer liberar()

	// Mais pedidos que o limite: servidor ocupado não gasta tentativa.
	for range maximoCadastroIP + 1 {
		c.pedir("POST", "/cadastro", cadastro("pessoa@exemplo.invalid"), 429, bloqueado)
		c.pedir("POST", "/login", login("pessoa@exemplo.invalid", senha), 429, bloqueado)
	}
	if s.limite.Chaves() != 0 {
		t.Fatalf("sobraram %d chaves", s.limite.Chaves())
	}

	esperaArgon = time.Minute
	ctx, cancelar := context.WithCancel(context.Background())
	cancelar()
	if err := reservarArgon(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelado: %v", err)
	}
	for range filaMaxima {
		filaArgon <- struct{}{}
	}
	err := reservarArgon(context.Background())
	for range filaMaxima {
		<-filaArgon
	}
	if !errors.Is(err, errOcupado) {
		t.Fatalf("fila cheia: %v", err)
	}
	liberar()
	c.pedir("POST", "/cadastro", cadastro("pessoa@exemplo.invalid"), 201, "")
}

func TestContentType(t *testing.T) {
	h := httpapi.Rotas(semPing{}, Novo(novaMemoria(), false))
	for _, rota := range []string{"/api/v1/cadastro", "/api/v1/login"} {
		for _, tipo := range []string{"", "text/plain", "application/x-www-form-urlencoded"} {
			r := httptest.NewRequest("POST", rota, strings.NewReader(cadastro("pessoa@exemplo.invalid")))
			r.Header.Set("Content-Type", tipo)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != 400 || !strings.Contains(w.Body.String(), `"codigo":"dados_invalidos"`) {
				t.Fatalf("%s %q = %d %s", rota, tipo, w.Code, w.Body)
			}
		}
	}
}
