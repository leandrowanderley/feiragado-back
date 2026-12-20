// Package auth cuida de cadastro, login, sessão e exclusão de conta.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/leandrowanderley/feiragado-back/internal/banco"
	httpapi "github.com/leandrowanderley/feiragado-back/internal/http"
	"github.com/leandrowanderley/feiragado-back/internal/limite"
)

const (
	duracaoSessao = 30 * 24 * time.Hour

	maximoFalhas = 5 // por rota, IP e e-mail

	// Tetos por IP, com folga para várias pessoas atrás do mesmo NAT de celular.
	maximoLoginIP    = 20 // falhas
	maximoCadastroIP = 10 // tentativas, inclusive as que criam conta
)

var errCredenciais = errors.New("credenciais inválidas")

type Servico struct {
	repo         repositorio
	limite       *limite.Limitador
	cookieSeguro bool
	// hashFalso iguala o tempo de resposta quando o e-mail não existe.
	hashFalso string
}

func Novo(r repositorio, cookieSeguro bool) *Servico {
	// Sem concorrência na subida, o hash não falha.
	hashFalso, err := gerarHash(context.Background(), "")
	if err != nil {
		panic(err)
	}
	return &Servico{repo: r, limite: limite.Novo(), cookieSeguro: cookieSeguro, hashFalso: hashFalso}
}

func novoID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

func novaSessao() (token string, s sessaoNova) {
	b := make([]byte, 32)
	rand.Read(b)
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, sessaoNova{hash: hashToken(token), expira: time.Now().Add(duracaoSessao)}
}

func (s *Servico) cadastrar(ctx context.Context, nome, email, senha string) (conta, string, error) {
	id := novoID()
	token, sessao := novaSessao()
	hash, err := gerarHash(ctx, senha)
	if err != nil {
		return conta{}, "", err
	}
	if err := s.repo.criar(ctx, id, nome, email, hash, sessao); err != nil {
		return conta{}, "", err
	}
	return conta{ID: id, Nome: nome, Email: email}, token, nil
}

func (s *Servico) entrar(ctx context.Context, email, senha string) (conta, string, error) {
	id, hash, err := s.repo.credencial(ctx, email)
	if errors.Is(err, errNaoEncontrado) {
		if _, err := conferirSenha(ctx, senha, s.hashFalso); err != nil {
			return conta{}, "", err
		}
		return conta{}, "", errCredenciais
	}
	if err != nil {
		return conta{}, "", err
	}
	ok, err := conferirSenha(ctx, senha, hash)
	if err != nil {
		return conta{}, "", err
	}
	if !ok {
		return conta{}, "", errCredenciais
	}
	token, sessao := novaSessao()
	if err := s.repo.abrirSessao(ctx, id, sessao); err != nil {
		return conta{}, "", err
	}
	c, err := s.repo.buscar(ctx, id, banco.PapelUsuario)
	if err != nil {
		return conta{}, "", err
	}
	return c, token, nil
}

func (s *Servico) Resolver(ctx context.Context, token string) (httpapi.Sessao, error) {
	id, err := s.repo.usuarioDaSessao(ctx, hashToken(token))
	if err != nil || id == "" {
		return httpapi.Sessao{}, err
	}
	admin, err := s.repo.ehAdmin(ctx, id)
	if err != nil {
		return httpapi.Sessao{}, err
	}
	papel := banco.PapelUsuario
	if admin {
		papel = banco.PapelAdmin
	}
	return httpapi.Sessao{UsuarioID: id, Papel: papel}, nil
}
