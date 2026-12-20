package feiras

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/leandrowanderley/feiragado-back/internal/banco"
)

// Vitrine é o que aparece de uma feira na prateleira. ProximaData vazia é sem data.
type Vitrine struct {
	ID, Nome, Cidade, UF, CapaURL, ProximaData string
}

type DataPublica struct {
	Data      string
	Cancelada bool
	Motivo    string
}

// Publica é uma feira ativa; textos não preenchidos vêm vazios.
type Publica struct {
	ID, Nome, Cidade, UF, CapaURL, Endereco, Horario                  string
	Descricao, ComoChegar, Estrutura, RegrasTaxas, DocumentosExigidos string
	Datas                                                             []DataPublica
}

// Repo lê o que as telas mostram das feiras.
type Repo struct{ bd *banco.Banco }

func NovoRepo(bd *banco.Banco) *Repo { return &Repo{bd} }

func (r *Repo) tx(ctx context.Context, usuario, papel string, fn func(*Queries) error) error {
	return r.bd.Tx(ctx, usuario, papel, func(tx pgx.Tx) error { return fn(New(tx)) })
}

func urlDaCapa(arquivo string) string { return "/api/v1/fotos/capas/" + arquivo }

func (r *Repo) Prateleira(ctx context.Context, usuario, papel string) (itens []Vitrine, err error) {
	err = r.tx(ctx, usuario, papel, func(q *Queries) error {
		if err := q.GerarDatasDasAtivas(ctx); err != nil {
			return err
		}
		linhas, err := q.Prateleira(ctx)
		for _, l := range linhas {
			itens = append(itens, Vitrine{l.ID, l.Nome, l.Cidade, l.Uf, urlDaCapa(l.CapaCaminho), l.ProximaData})
		}
		return err
	})
	return itens, err
}

// Publica devolve achou falso para feira inexistente, suspensa ou id mal formado.
func (r *Repo) Publica(ctx context.Context, usuario, papel, id string) (f Publica, achou bool, err error) {
	if !formatoID.MatchString(id) {
		return f, false, nil
	}
	err = r.tx(ctx, usuario, papel, func(q *Queries) error {
		if err := q.GerarDatas(ctx, id); err != nil {
			return err
		}
		l, err := q.FeiraPublica(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		achou = true
		f = Publica{
			ID: l.ID, Nome: l.Nome, Cidade: l.Cidade, UF: l.Uf, CapaURL: urlDaCapa(l.CapaCaminho),
			Endereco: l.Endereco, Horario: l.HorarioAbertura, Descricao: l.Descricao.String,
			ComoChegar: l.ComoChegar.String, Estrutura: l.Estrutura.String, RegrasTaxas: l.RegrasTaxas.String,
			DocumentosExigidos: l.DocumentosExigidos.String,
		}
		datas, err := q.ProximasDatas(ctx, id)
		for _, d := range datas {
			f.Datas = append(f.Datas, DataPublica{d.Data, d.Cancelada, d.MotivoCancelamento.String})
		}
		return err
	})
	return f, achou, err
}

func (r *Repo) RegistrarAcesso(ctx context.Context, usuario, papel, id string) error {
	return r.tx(ctx, usuario, papel, func(q *Queries) error { return q.RegistrarAcesso(ctx, id) })
}
