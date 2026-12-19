package banco

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const usuarioFicticio = "00000000-0000-4000-8000-000000000010"

type txFalsa struct {
	pgx.Tx
	passos []string
	args   []any
}

func (t *txFalsa) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	t.passos = append(t.passos, sql)
	t.args = args
	return pgconn.CommandTag{}, nil
}
func (t *txFalsa) Commit(context.Context) error {
	t.passos = append(t.passos, "commit")
	return nil
}
func (t *txFalsa) Rollback(context.Context) error {
	t.passos = append(t.passos, "rollback")
	return nil
}

type poolFalso struct{ tx *txFalsa }

func (p poolFalso) Begin(context.Context) (pgx.Tx, error) { return p.tx, nil }
func (poolFalso) Ping(context.Context) error              { return nil }
func (poolFalso) Close()                                  {}

func TestTxGravaSessaoAntesDeFn(t *testing.T) {
	tx := &txFalsa{}
	b := &Banco{pool: poolFalso{tx}}
	err := b.Tx(context.Background(), usuarioFicticio, PapelAdmin, func(pgx.Tx) error {
		tx.passos = append(tx.passos, "fn")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	quero := []string{"select set_config('app.user_id', $1, true), set_config('app.papel', $2, true)", "fn", "commit"}
	if len(tx.passos) < 3 || !slices.Equal(tx.passos[:3], quero) {
		t.Fatalf("passos = %q", tx.passos)
	}
	if !slices.Equal(tx.args, []any{usuarioFicticio, PapelAdmin}) {
		t.Fatalf("args = %v", tx.args)
	}
}

func TestTxVisitanteNaoDefineNada(t *testing.T) {
	tx := &txFalsa{}
	b := &Banco{pool: poolFalso{tx}}
	if err := b.Tx(context.Background(), "", "", func(pgx.Tx) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if len(tx.passos) == 0 || tx.passos[0] != "commit" {
		t.Fatalf("passos = %q", tx.passos)
	}
}

func TestTxErroDesfaz(t *testing.T) {
	tx := &txFalsa{}
	b := &Banco{pool: poolFalso{tx}}
	falha := errors.New("falha")
	err := b.Tx(context.Background(), "", "", func(pgx.Tx) error { return falha })
	if !errors.Is(err, falha) || slices.Contains(tx.passos, "commit") || !slices.Contains(tx.passos, "rollback") {
		t.Fatalf("erro = %v, passos = %q", err, tx.passos)
	}
}

func TestTxPapelInvalido(t *testing.T) {
	b := &Banco{pool: poolFalso{&txFalsa{}}}
	err := b.Tx(context.Background(), usuarioFicticio, "postgres", func(pgx.Tx) error {
		t.Fatal("fn não devia rodar")
		return nil
	})
	if err == nil {
		t.Fatal("quero erro")
	}
}

// Precisa de um Postgres de verdade, qualquer um: não usa tabelas.
func TestTxNoPostgres(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		url = os.Getenv("DATABASE_URL")
	}
	if url == "" {
		t.Skip("sem TEST_DATABASE_URL nem DATABASE_URL")
	}
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal("URL de teste inválida")
	}
	// Uma conexão só, para a consulta de fora reusar a mesma da transação.
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	b := &Banco{pool: pool}

	const consulta = "select coalesce(current_setting('app.user_id', true), ''), coalesce(current_setting('app.papel', true), '')"
	conferir := func(onde string, linha pgx.Row, usuario, papel string) {
		t.Helper()
		var u, p string
		if err := linha.Scan(&u, &p); err != nil {
			t.Fatal(err)
		}
		if u != usuario || p != papel {
			t.Errorf("%s: user_id = %q, papel = %q", onde, u, p)
		}
	}

	for _, falha := range []error{nil, errors.New("desfazer")} {
		err := b.Tx(ctx, usuarioFicticio, PapelUsuario, func(tx pgx.Tx) error {
			conferir("dentro", tx.QueryRow(ctx, consulta), usuarioFicticio, PapelUsuario)
			return falha
		})
		if !errors.Is(err, falha) {
			t.Fatal(err)
		}
		conferir("fora", pool.QueryRow(ctx, consulta), "", "")
	}
}
