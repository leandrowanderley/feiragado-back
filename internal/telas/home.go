package telas

import (
	"github.com/leandrowanderley/feiragado-back/internal/catalogo"
	"github.com/leandrowanderley/feiragado-back/internal/feiras"
)

type textos struct {
	Titulo string `json:"titulo"`
	Texto  string `json:"texto"`
}

type itemTipo struct {
	Slug  string `json:"slug"`
	Nome  string `json:"nome"`
	Icone string `json:"icone,omitempty"`
	Acao  acao   `json:"acao"`
}

type itemFeira struct {
	FeiraID     string `json:"feiraId"`
	Nome        string `json:"nome"`
	Cidade      string `json:"cidade"`
	UF          string `json:"uf"`
	CapaURL     string `json:"capaUrl"`
	ProximaData string `json:"proximaData,omitempty"`
	Acao        acao   `json:"acao"`
}

func montarHome(tipos []catalogo.Tipo, vitrine []feiras.Vitrine) tela {
	itens := []itemTipo{}
	for _, t := range tipos {
		item := itemTipo{Slug: t.Slug, Nome: t.Nome,
			Acao: acao{Tipo: "abrir_busca", Parametros: map[string]string{"tipoAnimal": t.Slug}}}
		if t.Icone != nil {
			item.Icone = *t.Icone
		}
		itens = append(itens, item)
	}
	secoes := []secao{
		{ID: "busca", Tipo: "busca_topo",
			Dados: map[string]string{"placeholder": "Buscar boi, cidade, feira"},
			Acao:  &acao{Tipo: "abrir_busca"}},
		{ID: "tipos", Tipo: "faixa_tipos_animal", Dados: map[string]any{"itens": itens}},
	}
	dica := secao{ID: "dica", Tipo: "dica_seguranca",
		Dados: textos{"Negocie com segurança", "Veja os animais e os documentos antes de pagar."}}
	if len(vitrine) == 0 {
		secoes = append(secoes, dica, secao{ID: "sem-feiras", Tipo: "vazio",
			Dados: textos{"Ainda não há feiras", "Volte em breve para ver as próximas feiras."},
			Acao:  &acao{Tipo: "recarregar"}})
	} else {
		lista := []itemFeira{}
		for _, f := range vitrine {
			lista = append(lista, itemFeira{f.ID, f.Nome, f.Cidade, f.UF, f.CapaURL, f.ProximaData,
				acao{Tipo: "abrir_feira", FeiraID: f.ID}})
		}
		secoes = append(secoes, secao{ID: "feiras", Tipo: "prateleira_feiras",
			Dados: map[string]any{"titulo": "Feiras", "itens": lista}}, dica)
	}
	return tela{ID: "home", Titulo: "Início", Secoes: secoes}
}
