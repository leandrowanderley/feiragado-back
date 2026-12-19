package auth

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/leandrowanderley/feiragado-back/internal/banco"
)

var (
	errEmailEmUso    = errors.New("e-mail em uso")
	errNaoEncontrado = errors.New("não encontrado")
)

type sessaoNova struct {
	hash   []byte
	expira time.Time
}

type conta struct {
	ID, Nome, Email string
	Admin, Dono     bool
}

type repositorio interface {
	criar(ctx context.Context, id, nome, email, senhaHash string, s sessaoNova) error
	credencial(ctx context.Context, email string) (id, senhaHash string, err error)
	abrirSessao(ctx context.Context, id string, s sessaoNova) error
	usuarioDaSessao(ctx context.Context, hash []byte) (string, error)
	ehAdmin(ctx context.Context, id string) (bool, error)
	buscar(ctx context.Context, id, papel string) (conta, error)
	apagarSessao(ctx context.Context, id, papel string, hash []byte) error
	apagarUsuario(ctx context.Context, id, papel string) error
}

type repo struct{ bd *banco.Banco }

func NovoRepo(bd *banco.Banco) *repo { return &repo{bd} }

func (r *repo) tx(ctx context.Context, usuario, papel string, fn func(*Queries) error) error {
	err := r.bd.Tx(ctx, usuario, papel, func(tx pgx.Tx) error { return fn(New(tx)) })
	if errors.Is(err, pgx.ErrNoRows) {
		return errNaoEncontrado
	}
	return err
}

func gravarSessao(ctx context.Context, q *Queries, id string, s sessaoNova) error {
	return q.InserirSessao(ctx, InserirSessaoParams{
		TokenHash: s.hash,
		UsuarioID: id,
		ExpiraEm:  pgtype.Timestamptz{Time: s.expira, Valid: true},
	})
}

func (r *repo) criar(ctx context.Context, id, nome, email, senhaHash string, s sessaoNova) error {
	return r.tx(ctx, id, banco.PapelUsuario, func(q *Queries) error {
		err := q.InserirUsuario(ctx, InserirUsuarioParams{ID: id, Email: email, SenhaHash: senhaHash})
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == "usuarios_email_key" {
			return errEmailEmUso
		}
		if err != nil {
			return err
		}
		if err := q.InserirPerfil(ctx, InserirPerfilParams{UsuarioID: id, Nome: nome}); err != nil {
			return err
		}
		return gravarSessao(ctx, q, id, s)
	})
}

func (r *repo) credencial(ctx context.Context, email string) (id, senhaHash string, err error) {
	err = r.tx(ctx, "", "", func(q *Queries) error {
		linha, err := q.CredencialPorEmail(ctx, email)
		id, senhaHash = linha.ID, linha.SenhaHash
		return err
	})
	return id, senhaHash, err
}

func (r *repo) abrirSessao(ctx context.Context, id string, s sessaoNova) error {
	return r.tx(ctx, id, banco.PapelUsuario, func(q *Queries) error { return gravarSessao(ctx, q, id, s) })
}

func (r *repo) usuarioDaSessao(ctx context.Context, hash []byte) (id string, err error) {
	err = r.tx(ctx, "", "", func(q *Queries) error {
		id, err = q.UsuarioDaSessao(ctx, hash)
		return err
	})
	return id, err
}

func (r *repo) ehAdmin(ctx context.Context, id string) (admin bool, err error) {
	err = r.tx(ctx, id, banco.PapelUsuario, func(q *Queries) error {
		admin, err = q.EhAdmin(ctx, id)
		return err
	})
	return admin, err
}

func (r *repo) buscar(ctx context.Context, id, papel string) (c conta, err error) {
	err = r.tx(ctx, id, papel, func(q *Queries) error {
		linha, err := q.BuscarUsuario(ctx, id)
		c = conta{ID: linha.ID, Nome: linha.Nome, Email: linha.Email, Admin: linha.Admin, Dono: linha.Dono}
		return err
	})
	return c, err
}

func (r *repo) apagarSessao(ctx context.Context, id, papel string, hash []byte) error {
	return r.tx(ctx, id, papel, func(q *Queries) error { return q.ApagarSessao(ctx, hash) })
}

func (r *repo) apagarUsuario(ctx context.Context, id, papel string) error {
	return r.tx(ctx, id, papel, func(q *Queries) error { return q.ApagarUsuario(ctx, id) })
}
