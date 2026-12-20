package feiras

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	httpapi "github.com/leandrowanderley/feiragado-back/internal/http"
)

const corpoData = 4 << 10

type Data struct {
	ID                 string  `json:"id"`
	Data               string  `json:"data"`
	Origem             string  `json:"origem"`
	Status             string  `json:"status"`
	MotivoCancelamento *string `json:"motivoCancelamento"`
}

func data(id, dia, origem, status string, motivo pgtype.Text) Data {
	return Data{id, dia, origem, status, opcional(motivo)}
}

// comDatas confere a permissão antes de ler o corpo e de novo na transação da mudança.
func (m *Modulo) comDatas(w http.ResponseWriter, r *http.Request, corpo any, validar func() string,
	fn func(ctx context.Context, q *Queries, feira string) error,
) bool {
	ctx := r.Context()
	feira, err := idDaRota(r, "feiraId", errSemFeira)
	conferir := func(q *Queries) error {
		a, err := q.Acesso(ctx, feira)
		switch {
		case err != nil:
			return err
		case !a.Gestor:
			return errSemFeira
		case !a.Datas:
			return errSemPermissao
		}
		return nil
	}
	if err == nil {
		err = m.tx(ctx, conferir)
	}
	if err == nil && corpo != nil {
		if !httpapi.LerJSON(w, r, corpoData, corpo) {
			return false
		}
		if msg := validar(); msg != "" {
			httpapi.DadosInvalidos(w, msg)
			return false
		}
	}
	if err == nil {
		err = m.tx(ctx, func(q *Queries) error {
			if err := conferir(q); err != nil {
				return err
			}
			return fn(ctx, q, feira)
		})
	}
	if err != nil {
		responderErro(w, "mudar datas", err)
		return false
	}
	return true
}

func (m *Modulo) marcarData(w http.ResponseWriter, r *http.Request) {
	var p struct {
		Data string `json:"data"`
	}
	var nova Data
	ok := m.comDatas(w, r, &p, func() string {
		if d, err := time.Parse(time.DateOnly, p.Data); err != nil || d.Year() < 2000 {
			return "Informe a data no formato 2027-01-31."
		}
		return ""
	}, func(ctx context.Context, q *Queries, feira string) error {
		hoje, err := q.Hoje(ctx)
		if err != nil {
			return err
		}
		if p.Data < hoje {
			return errDataAntiga
		}
		// Sem as datas do dia fixo geradas, uma delas entraria como de calendário.
		if err := q.GerarDatas(ctx, feira); err != nil {
			return err
		}
		l, err := q.InserirData(ctx, InserirDataParams{FeiraID: feira, Data: p.Data})
		if violaUnico(err, "feira_datas_feira_id_data_key") {
			return errDataExiste
		}
		nova = data(l.ID, l.Data, l.Origem, l.Status, l.MotivoCancelamento)
		return err
	})
	if ok {
		httpapi.JSON(w, http.StatusCreated, nova)
	}
}

func dataMutavel(ctx context.Context, r *http.Request, q *Queries, feira string) (BuscarDataRow, error) {
	id, err := idDaRota(r, "dataId", errSemData)
	if err != nil {
		return BuscarDataRow{}, err
	}
	l, err := q.BuscarData(ctx, BuscarDataParams{ID: id, FeiraID: feira})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return l, errSemData
	case err != nil:
		return l, err
	case l.Passada:
		return l, errDataPassada
	}
	return l, nil
}

func (m *Modulo) mudarData(w http.ResponseWriter, r *http.Request) {
	var p struct {
		Status string  `json:"status"`
		Motivo *string `json:"motivo"`
	}
	var nova Data
	ok := m.comDatas(w, r, &p, func() string {
		if p.Status != "agendada" && p.Status != "cancelada" {
			return "O campo status é agendada ou cancelada."
		}
		if p.Motivo != nil {
			v := strings.TrimSpace(*p.Motivo)
			if utf8.RuneCountInString(v) > 300 || temControle(v, true) {
				return "O campo motivo passa de 300 caracteres ou tem caracteres inválidos."
			}
			p.Motivo = &v
		}
		return ""
	}, func(ctx context.Context, q *Queries, feira string) error {
		antes, err := dataMutavel(ctx, r, q, feira)
		if err != nil {
			return err
		}
		l, err := q.MudarData(ctx, MudarDataParams{ID: antes.ID, Status: p.Status, Motivo: texto(p.Motivo)})
		nova = data(l.ID, l.Data, l.Origem, l.Status, l.MotivoCancelamento)
		return err
	})
	if ok {
		httpapi.JSON(w, http.StatusOK, nova)
	}
}

func (m *Modulo) apagarData(w http.ResponseWriter, r *http.Request) {
	ok := m.comDatas(w, r, nil, nil, func(ctx context.Context, q *Queries, feira string) error {
		l, err := dataMutavel(ctx, r, q, feira)
		if err != nil {
			return err
		}
		if l.Origem != "calendario" {
			return errRecorrente
		}
		n, err := q.ApagarData(ctx, l.ID)
		if err == nil && n == 0 {
			return errSemData
		}
		return err
	})
	if ok {
		w.WriteHeader(http.StatusNoContent)
	}
}
