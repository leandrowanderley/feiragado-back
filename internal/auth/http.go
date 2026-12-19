package auth

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	httpapi "github.com/leandrowanderley/feiragado-back/internal/http"
)

const corpoMaximo = 8 << 10

var formatoEmail = regexp.MustCompile(`^[^\s\p{Z}\p{C}@]+@[^\s\p{Z}\p{C}@]+\.[^\s\p{Z}\p{C}@]+$`)

func (s *Servico) Registrar(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/cadastro", semCache(s.rotaCadastro))
	mux.HandleFunc("POST /api/v1/login", semCache(s.rotaLogin))
	mux.HandleFunc("POST /api/v1/logout", semCache(s.rotaLogout))
	mux.HandleFunc("GET /api/v1/eu", semCache(s.rotaEu))
	mux.HandleFunc("DELETE /api/v1/eu", semCache(s.rotaExcluir))
}

func semCache(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		h(w, r)
	}
}

type usuarioJSON struct {
	ID          string `json:"id"`
	Nome        string `json:"nome"`
	Email       string `json:"email"`
	Papel       string `json:"papel"`
	DonoDeFeira bool   `json:"donoDeFeira"`
}

func publico(c conta) usuarioJSON {
	papel := "usuario"
	if c.Admin {
		papel = "admin"
	}
	return usuarioJSON{ID: c.ID, Nome: c.Nome, Email: c.Email, Papel: papel, DonoDeFeira: c.Dono}
}

type pedido struct {
	Nome  *string `json:"nome"`
	Email *string `json:"email"`
	Senha *string `json:"senha"`
}

func invalido(w http.ResponseWriter, mensagem string) {
	httpapi.Falha(w, http.StatusBadRequest, "dados_invalidos", mensagem)
}

func lerPedido(w http.ResponseWriter, r *http.Request) (p pedido, ok bool) {
	// Barra formulário de outro site, que não consegue mandar este tipo sem preflight.
	if tipo, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || tipo != "application/json" {
		invalido(w, "Envie os dados em JSON válido.")
		return p, false
	}
	corpo, err := io.ReadAll(http.MaxBytesReader(w, r.Body, corpoMaximo))
	if err == nil {
		err = json.Unmarshal(corpo, &p)
	}
	if err != nil {
		invalido(w, "Envie os dados em JSON válido.")
		return p, false
	}
	return p, true
}

func validarEmail(w http.ResponseWriter, v *string) (string, bool) {
	switch {
	case v == nil:
		invalido(w, "Informe o e-mail.")
	case utf8.RuneCountInString(*v) > 254:
		invalido(w, "O campo email passa de 254 caracteres.")
	case !formatoEmail.MatchString(*v):
		invalido(w, "E-mail inválido.")
	default:
		return strings.ToLower(*v), true
	}
	return "", false
}

func validarNome(w http.ResponseWriter, v *string) (string, bool) {
	nome := ""
	if v != nil {
		nome = strings.TrimSpace(*v)
	}
	switch {
	case nome == "":
		invalido(w, "Informe o nome.")
	case utf8.RuneCountInString(nome) > 120:
		invalido(w, "O campo nome passa de 120 caracteres.")
	case strings.IndexFunc(nome, unicode.IsControl) >= 0:
		invalido(w, "O nome tem caracteres inválidos.")
	default:
		return nome, true
	}
	return "", false
}

func validarSenha(w http.ResponseWriter, v *string, minimo int) (string, bool) {
	switch {
	case v == nil:
		invalido(w, "Informe a senha.")
	case utf8.RuneCountInString(*v) < minimo:
		invalido(w, "A senha precisa ter pelo menos 8 caracteres.")
	case utf8.RuneCountInString(*v) > 128:
		invalido(w, "O campo senha passa de 128 caracteres.")
	default:
		return *v, true
	}
	return "", false
}

// origem é o IP da conexão; IPv6 conta por /64, que costuma ser de um assinante só.
// Atrás de proxy (VPS) será preciso ler o IP repassado por ele.
func origem(remoto string) string {
	ap, err := netip.ParseAddrPort(remoto)
	if err != nil {
		return remoto
	}
	ip := ap.Addr().Unmap().WithZone("")
	if ip.Is4() {
		return ip.String()
	}
	rede, _ := ip.Prefix(64)
	return rede.String()
}

// tentativa é a reserva nos dois limites: o do IP e o do IP com o e-mail.
type tentativa struct{ ip, email string }

func (s *Servico) reservar(rota string, maximoIP int, r *http.Request, email string) (tentativa, bool) {
	ip := rota + " " + origem(r.RemoteAddr)
	t := tentativa{ip: ip, email: ip + " " + email}
	if !s.limite.tentar(t.ip, maximoIP) {
		return t, false
	}
	if !s.limite.tentar(t.email, maximoFalhas) {
		s.limite.devolver(t.ip)
		return t, false
	}
	return t, true
}

// desistir trata falha que não é do cliente. Quem cancela o pedido não recupera a tentativa.
func (s *Servico) desistir(w http.ResponseWriter, r *http.Request, t tentativa, acao string, err error) {
	if r.Context().Err() == nil {
		s.limite.devolver(t.ip)
		s.limite.devolver(t.email)
	}
	if errors.Is(err, errOcupado) {
		muitasTentativas(w)
		return
	}
	falhaInterna(w, acao, err)
}

func muitasTentativas(w http.ResponseWriter) {
	httpapi.Falha(w, http.StatusTooManyRequests, "muitas_tentativas", "Muitas tentativas. Espere um pouco e tente de novo.")
}

func falhaInterna(w http.ResponseWriter, acao string, err error) {
	slog.Error(acao, "erro", err)
	httpapi.ErroInterno(w)
}

func (s *Servico) cookie(token string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name: httpapi.CookieSessao, Value: token, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: s.cookieSeguro, SameSite: http.SameSiteLaxMode,
	}
}

func (s *Servico) abrir(w http.ResponseWriter, status int, c conta, token string) {
	http.SetCookie(w, s.cookie(token, int(duracaoSessao.Seconds())))
	httpapi.JSON(w, status, publico(c))
}

func (s *Servico) expirarCookie(w http.ResponseWriter) {
	http.SetCookie(w, s.cookie("", -1))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Servico) rotaCadastro(w http.ResponseWriter, r *http.Request) {
	p, ok := lerPedido(w, r)
	if !ok {
		return
	}
	nome, ok := validarNome(w, p.Nome)
	if !ok {
		return
	}
	email, ok := validarEmail(w, p.Email)
	if !ok {
		return
	}
	senha, ok := validarSenha(w, p.Senha, 8)
	if !ok {
		return
	}
	t, ok := s.reservar("cadastro", maximoCadastroIP, r, email)
	if !ok {
		muitasTentativas(w)
		return
	}
	c, token, err := s.cadastrar(r.Context(), nome, email, senha)
	if errors.Is(err, errEmailEmUso) {
		httpapi.Falha(w, http.StatusConflict, "email_em_uso", "Este e-mail já tem cadastro.")
		return
	}
	if err != nil {
		s.desistir(w, r, t, "cadastrar", err)
		return
	}
	// No IP o sucesso continua contando.
	s.limite.devolver(t.email)
	s.abrir(w, http.StatusCreated, c, token)
}

func (s *Servico) rotaLogin(w http.ResponseWriter, r *http.Request) {
	p, ok := lerPedido(w, r)
	if !ok {
		return
	}
	email, ok := validarEmail(w, p.Email)
	if !ok {
		return
	}
	senha, ok := validarSenha(w, p.Senha, 0)
	if !ok {
		return
	}
	t, ok := s.reservar("login", maximoLoginIP, r, email)
	if !ok {
		muitasTentativas(w)
		return
	}
	c, token, err := s.entrar(r.Context(), email, senha)
	if errors.Is(err, errCredenciais) {
		httpapi.Falha(w, http.StatusUnauthorized, "credenciais_invalidas", "E-mail ou senha incorretos.")
		return
	}
	if err != nil {
		s.desistir(w, r, t, "entrar", err)
		return
	}
	// Login certo zera o e-mail, mas no IP só não conta.
	s.limite.devolver(t.ip)
	s.limite.limpar(t.email)
	s.abrir(w, http.StatusOK, c, token)
}

func (s *Servico) rotaLogout(w http.ResponseWriter, r *http.Request) {
	sessao := httpapi.SessaoDe(r.Context())
	if c, err := r.Cookie(httpapi.CookieSessao); err == nil && sessao.UsuarioID != "" {
		if err := s.repo.apagarSessao(r.Context(), sessao.UsuarioID, sessao.Papel, hashToken(c.Value)); err != nil {
			falhaInterna(w, "sair", err)
			return
		}
	}
	s.expirarCookie(w)
}

func naoAutenticado(w http.ResponseWriter) {
	httpapi.Falha(w, http.StatusUnauthorized, "nao_autenticado", "Entre para continuar.")
}

func (s *Servico) rotaEu(w http.ResponseWriter, r *http.Request) {
	sessao := httpapi.SessaoDe(r.Context())
	if sessao.UsuarioID == "" {
		naoAutenticado(w)
		return
	}
	c, err := s.repo.buscar(r.Context(), sessao.UsuarioID, sessao.Papel)
	if errors.Is(err, errNaoEncontrado) {
		naoAutenticado(w)
		return
	}
	if err != nil {
		falhaInterna(w, "buscar usuário", err)
		return
	}
	httpapi.JSON(w, http.StatusOK, publico(c))
}

func (s *Servico) rotaExcluir(w http.ResponseWriter, r *http.Request) {
	sessao := httpapi.SessaoDe(r.Context())
	if sessao.UsuarioID == "" {
		naoAutenticado(w)
		return
	}
	if err := s.repo.apagarUsuario(r.Context(), sessao.UsuarioID, sessao.Papel); err != nil {
		falhaInterna(w, "excluir conta", err)
		return
	}
	s.expirarCookie(w)
}
