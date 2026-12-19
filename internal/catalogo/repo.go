// Package catalogo lê os cadastros que o app lista, como os tipos de animal.
package catalogo

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/leandrowanderley/feiragado-back/internal/banco"
)

type Tipo struct {
	ID    string  `json:"id"`
	Slug  string  `json:"slug"`
	Nome  string  `json:"nome"`
	Icone *string `json:"icone"`
}

type Repo struct{ bd *banco.Banco }

func NovoRepo(bd *banco.Banco) *Repo { return &Repo{bd} }

// Tipos devolve todos os tipos ativos, na ordem de exibição.
func (r *Repo) Tipos(ctx context.Context, usuario, papel string) (tipos []Tipo, err error) {
	err = r.bd.Tx(ctx, usuario, papel, func(tx pgx.Tx) error {
		linhas, err := New(tx).TiposAtivos(ctx)
		for _, l := range linhas {
			tipos = append(tipos, tipo(l.ID, l.Slug, l.Nome, l.Icone.String, l.Icone.Valid))
		}
		return err
	})
	return tipos, err
}

func (r *Repo) pagina(ctx context.Context, usuario, papel string, limite, pular int64) (tipos []Tipo, total int64, err error) {
	err = r.bd.Tx(ctx, usuario, papel, func(tx pgx.Tx) error {
		q := New(tx)
		if total, err = q.ContarTiposAtivos(ctx); err != nil {
			return err
		}
		linhas, err := q.PaginaTiposAtivos(ctx, PaginaTiposAtivosParams{Limite: limite, Pular: pular})
		for _, l := range linhas {
			tipos = append(tipos, tipo(l.ID, l.Slug, l.Nome, l.Icone.String, l.Icone.Valid))
		}
		return err
	})
	return tipos, total, err
}

func tipo(id, slug, nome, icone string, temIcone bool) Tipo {
	t := Tipo{ID: id, Slug: slug, Nome: nome}
	if temIcone {
		t.Icone = &icone
	}
	return t
}
