package feiras

import (
	"crypto/rand"
	"crypto/sha256"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/leandrowanderley/feiragado-back/internal/banco"
	httpapi "github.com/leandrowanderley/feiragado-back/internal/http"
	"github.com/leandrowanderley/feiragado-back/internal/limite"
)

const (
	// 32 símbolos sem os ambíguos (I, O, 0, 1): 12 deles dão 60 bits.
	alfabeto      = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	tamanhoCodigo = 12
	maximoErrados = 5
	corpoCodigo   = 4 << 10
)

var fusoBrasil = time.FixedZone("-03", -3*60*60)

func gerarTextoCodigo() string {
	b := make([]byte, tamanhoCodigo)
	rand.Read(b)
	var s strings.Builder
	for i, v := range b {
		if i > 0 && i%4 == 0 {
			s.WriteByte('-')
		}
		s.WriteByte(alfabeto[int(v)%len(alfabeto)])
	}
	return s.String()
}

func hashCodigo(codigo string) []byte {
	limpo := strings.NewReplacer("-", "", " ", "").Replace(codigo)
	h := sha256.Sum256([]byte(strings.ToUpper(limpo)))
	return h[:]
}

func codigoInvalido(w http.ResponseWriter) {
	httpapi.Falha(w, http.StatusNotFound, "codigo_invalido", "Código inválido ou já usado.")
}

// conferir reserva a tentativa no IP e na conta e só a mantém se o código estiver errado.
// Só devolve true depois do commit; em false a resposta de erro já foi escrita.
func (m *Modulo) conferir(w http.ResponseWriter, r *http.Request, fn func(q *Queries, hash []byte) (bool, error)) bool {
	var p struct {
		Codigo string `json:"codigo"`
	}
	if !httpapi.LerJSON(w, r, corpoCodigo, &p) {
		return false
	}
	if n := utf8.RuneCountInString(p.Codigo); n < 12 || n > 20 {
		httpapi.DadosInvalidos(w, "Informe o código completo.")
		return false
	}
	chaves := []string{"codigo ip " + limite.Origem(r.RemoteAddr)}
	if id := httpapi.SessaoDe(r.Context()).UsuarioID; id != "" {
		chaves = append(chaves, "codigo conta "+id)
	}
	for i, chave := range chaves {
		if !m.limite.Tentar(chave, maximoErrados) {
			for _, c := range chaves[:i] {
				m.limite.Devolver(c)
			}
			httpapi.Falha(w, http.StatusTooManyRequests, "muitas_tentativas", "Muitas tentativas. Espere um pouco e tente de novo.")
			return false
		}
	}
	var certo bool
	err := m.tx(r.Context(), func(q *Queries) (err error) {
		certo, err = fn(q, hashCodigo(p.Codigo))
		return err
	})
	if certo || (err != nil && r.Context().Err() == nil) {
		for _, c := range chaves {
			m.limite.Devolver(c)
		}
	}
	switch {
	case err != nil:
		responderErro(w, "conferir código de dono", err)
	case !certo:
		codigoInvalido(w)
	default:
		return true
	}
	return false
}

func (m *Modulo) validarCodigo(w http.ResponseWriter, r *http.Request) {
	if m.conferir(w, r, func(q *Queries, hash []byte) (bool, error) {
		return q.CodigoValido(r.Context(), hash)
	}) {
		w.WriteHeader(http.StatusNoContent)
	}
}

func (m *Modulo) resgatarCodigo(w http.ResponseWriter, r *http.Request) {
	s := httpapi.SessaoDe(r.Context())
	var usuario usuarioJSON
	if m.conferir(w, r, func(q *Queries, hash []byte) (bool, error) {
		ok, err := q.ResgatarCodigo(r.Context(), hash)
		if err != nil || !ok {
			return ok, err
		}
		u, err := q.Eu(r.Context())
		usuario = usuarioJSON{ID: u.ID, Nome: u.Nome, Email: u.Email, Papel: s.Papel, DonoDeFeira: true}
		return ok, err
	}) {
		httpapi.JSON(w, http.StatusOK, usuario)
	}
}

type usuarioJSON struct {
	ID          string `json:"id"`
	Nome        string `json:"nome"`
	Email       string `json:"email"`
	Papel       string `json:"papel"`
	DonoDeFeira bool   `json:"donoDeFeira"`
}

func (m *Modulo) gerarCodigo(w http.ResponseWriter, r *http.Request) {
	if httpapi.SessaoDe(r.Context()).Papel != banco.PapelAdmin {
		httpapi.SemPermissao(w)
		return
	}
	var p struct {
		Observacao *string `json:"observacao"`
	}
	if !httpapi.LerJSON(w, r, corpoCodigo, &p) {
		return
	}
	if p.Observacao != nil && (utf8.RuneCountInString(*p.Observacao) > 200 || strings.ContainsRune(*p.Observacao, 0)) {
		httpapi.DadosInvalidos(w, "O campo observacao passa de 200 caracteres ou tem caracteres inválidos.")
		return
	}
	codigo := gerarTextoCodigo()
	var expira pgtype.Timestamptz
	err := m.tx(r.Context(), func(q *Queries) (err error) {
		expira, err = q.InserirCodigo(r.Context(), InserirCodigoParams{CodigoHash: hashCodigo(codigo), Observacao: texto(p.Observacao)})
		return err
	})
	if err != nil {
		responderErro(w, "gerar código de dono", err)
		return
	}
	httpapi.JSON(w, http.StatusCreated, map[string]string{
		"codigo": codigo, "expiraEm": expira.Time.In(fusoBrasil).Format(time.RFC3339),
	})
}
