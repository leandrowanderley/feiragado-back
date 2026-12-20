package telas

import (
	"strconv"
	"strings"
	"time"

	"github.com/leandrowanderley/feiragado-back/internal/feiras"
)

type proximaData struct {
	Data      string `json:"data"`
	Cancelada bool   `json:"cancelada"`
}

type cabecalho struct {
	FeiraID       string        `json:"feiraId"`
	Nome          string        `json:"nome"`
	Cidade        string        `json:"cidade"`
	UF            string        `json:"uf"`
	Endereco      string        `json:"endereco"`
	Horario       string        `json:"horario"`
	CapaURL       string        `json:"capaUrl"`
	ProximasDatas []proximaData `json:"proximasDatas"`
}

type aviso struct {
	textos
	Estilo string `json:"estilo"`
}

func textoCancelada(d feiras.DataPublica) string {
	dia := d.Data
	if t, err := time.Parse(time.DateOnly, d.Data); err == nil {
		dia = t.Format("02/01")
	}
	s := "Não haverá feira em " + dia + "."
	if d.Motivo != "" {
		s += " Motivo: " + d.Motivo
		if !strings.ContainsAny(d.Motivo[len(d.Motivo)-1:], ".!?") {
			s += "."
		}
	}
	return s
}

func montarFeira(f feiras.Publica) tela {
	datas := []proximaData{}
	avisos := []secao{}
	for _, d := range f.Datas {
		datas = append(datas, proximaData{d.Data, d.Cancelada})
		if !d.Cancelada {
			continue
		}
		id := "datas-canceladas"
		if n := len(avisos); n > 0 {
			id += "-" + strconv.Itoa(n+1)
		}
		avisos = append(avisos, secao{ID: id, Tipo: "aviso",
			Dados: aviso{textos{"Data cancelada", textoCancelada(d)}, "alerta"}})
	}
	secoes := append([]secao{{ID: "cabecalho", Tipo: "cabecalho_feira", Dados: cabecalho{
		f.ID, f.Nome, f.Cidade, f.UF, f.Endereco, f.Horario, f.CapaURL, datas}}}, avisos...)
	for _, b := range []struct{ id, titulo, texto string }{
		{"descricao", "Sobre a feira", f.Descricao},
		{"como-chegar", "Como chegar", f.ComoChegar},
		{"estrutura", "Estrutura", f.Estrutura},
		{"regras-taxas", "Regras e taxas", f.RegrasTaxas},
		{"documentos", "Documentos exigidos", f.DocumentosExigidos},
	} {
		if b.texto != "" {
			secoes = append(secoes, secao{ID: b.id, Tipo: "bloco_texto", Dados: textos{b.titulo, b.texto}})
		}
	}
	secoes = append(secoes, secao{ID: "sem-lotes", Tipo: "vazio",
		Dados: textos{"Ainda não há lotes", "Os lotes aparecem aqui antes do dia da feira."}})
	return tela{ID: "feira", Titulo: f.Nome, Secoes: secoes}
}
