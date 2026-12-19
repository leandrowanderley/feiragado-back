// Package banco dá acesso ao Postgres. Toda consulta do app passa por Tx.
package banco

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	PapelUsuario = "usuario"
	PapelAdmin   = "admin"
)

type conexoes interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	Ping(ctx context.Context) error
	Close()
}

type Banco struct {
	pool conexoes
}

// Abrir cria o pool sem conectar: o back sobe mesmo com o banco fora do ar.
func Abrir(ctx context.Context, url string) (*Banco, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, errors.New("DATABASE_URL inválida")
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("criar pool: %w", err)
	}
	return &Banco{pool: pool}, nil
}

func (b *Banco) Fechar() { b.pool.Close() }

func (b *Banco) Ping(ctx context.Context) error { return b.pool.Ping(ctx) }

// Tx roda fn numa transação com app.user_id e app.papel locais a ela.
// Usuário vazio é visitante e não define nada.
func (b *Banco) Tx(ctx context.Context, usuario, papel string, fn func(pgx.Tx) error) error {
	if usuario != "" && papel != PapelUsuario && papel != PapelAdmin {
		return fmt.Errorf("papel inválido: %q", papel)
	}
	return pgx.BeginFunc(ctx, b.pool, func(tx pgx.Tx) error {
		if usuario != "" {
			_, err := tx.Exec(ctx,
				"select set_config('app.user_id', $1, true), set_config('app.papel', $2, true)",
				usuario, papel)
			if err != nil {
				return fmt.Errorf("gravar sessão do banco: %w", err)
			}
		}
		return fn(tx)
	})
}
