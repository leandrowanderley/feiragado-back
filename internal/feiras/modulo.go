// Package feiras cuida do código de dono, das feiras, das capas e das datas.
package feiras

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/leandrowanderley/feiragado-back/internal/armazenamento"
	"github.com/leandrowanderley/feiragado-back/internal/banco"
	httpapi "github.com/leandrowanderley/feiragado-back/internal/http"
	"github.com/leandrowanderley/feiragado-back/internal/limite"
)

type Modulo struct {
	bd     *banco.Banco
	fotos  armazenamento.Armazenamento
	limite *limite.Limitador
}

func Novo(bd *banco.Banco, fotos armazenamento.Armazenamento) *Modulo {
	return &Modulo{bd, fotos, limite.Novo()}
}

func (m *Modulo) Registrar(mux *http.ServeMux) {
	rota := func(padrao string, h http.HandlerFunc) {
		mux.HandleFunc(padrao, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			h(w, r)
		})
	}
	logado := func(padrao string, h http.HandlerFunc) {
		rota(padrao, func(w http.ResponseWriter, r *http.Request) {
			if httpapi.SessaoDe(r.Context()).UsuarioID == "" {
				httpapi.NaoAutenticado(w)
				return
			}
			h(w, r)
		})
	}
	rota("POST /api/v1/codigos-dono/validar", m.validarCodigo)
	logado("POST /api/v1/codigos-dono/resgatar", m.resgatarCodigo)
	logado("POST /api/v1/admin/codigos-dono", m.gerarCodigo)
	logado("GET /api/v1/minhas-feiras", m.minhas)
	logado("POST /api/v1/feiras", m.criar)
	logado("PUT /api/v1/feiras/{feiraId}", m.editar)
	logado("PUT /api/v1/feiras/{feiraId}/capa", m.trocarCapa)
	logado("GET /api/v1/feiras/{feiraId}/gestao", m.gestao)
	logado("POST /api/v1/feiras/{feiraId}/datas", m.marcarData)
	logado("PUT /api/v1/feiras/{feiraId}/datas/{dataId}", m.mudarData)
	logado("DELETE /api/v1/feiras/{feiraId}/datas/{dataId}", m.apagarData)
	logado("GET /api/v1/feiras/{feiraId}/gerentes", m.listarGerentes)
	logado("POST /api/v1/feiras/{feiraId}/gerentes", m.adicionarGerente)
	logado("PUT /api/v1/feiras/{feiraId}/gerentes/{usuarioId}", m.configurarGerente)
	logado("DELETE /api/v1/feiras/{feiraId}/gerentes/{usuarioId}", m.removerGerente)
	mux.HandleFunc("GET /api/v1/fotos/capas/{arquivo}", m.capa)
}

// recusa é um erro que já tem a resposta do contrato; sai da transação e desfaz o que houver.
type recusa struct {
	status           int
	codigo, mensagem string
}

func (e *recusa) Error() string { return e.codigo }

var (
	errSemPermissao = &recusa{http.StatusForbidden, "sem_permissao", "Você não tem permissão para isso."}
	errSemFeira     = &recusa{http.StatusNotFound, "feira_nao_encontrada", "Feira não encontrada."}
	errSemData      = &recusa{http.StatusNotFound, "data_nao_encontrada", "Data não encontrada."}
	errDataExiste   = &recusa{http.StatusConflict, "data_ja_existe", "Esta data já está marcada."}
	errDataPassada  = &recusa{http.StatusConflict, "data_passada", "Data passada não pode ser alterada."}
	errRecorrente   = &recusa{http.StatusConflict, "data_recorrente", "Data do dia fixo não é apagada, só cancelada."}
	errCidade       = &recusa{http.StatusBadRequest, "dados_invalidos", "Cidade inválida ou ainda não atendida."}
	errDataAntiga   = &recusa{http.StatusBadRequest, "dados_invalidos", "Escolha uma data de hoje em diante."}
)

func responderErro(w http.ResponseWriter, acao string, err error) {
	var r *recusa
	if errors.As(err, &r) {
		httpapi.Falha(w, r.status, r.codigo, r.mensagem)
		return
	}
	slog.Error(acao, "erro", err)
	httpapi.ErroInterno(w)
}

// tx roda fn como o usuário da sessão.
func (m *Modulo) tx(ctx context.Context, fn func(*Queries) error) error {
	s := httpapi.SessaoDe(ctx)
	return m.bd.Tx(ctx, s.UsuarioID, s.Papel, func(tx pgx.Tx) error { return fn(New(tx)) })
}

var formatoID = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

func idDaRota(r *http.Request, nome string, falta error) (string, error) {
	id := r.PathValue(nome)
	if !formatoID.MatchString(id) {
		return "", falta
	}
	return id, nil
}

func novoID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func violaUnico(err error, restricao string) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == restricao
}
