package telas

import "github.com/leandrowanderley/feiragado-back/internal/catalogo"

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

// montarHome ainda não lista feiras: elas não existem no banco.
func montarHome(tipos []catalogo.Tipo) tela {
	itens := []itemTipo{}
	for _, t := range tipos {
		item := itemTipo{Slug: t.Slug, Nome: t.Nome,
			Acao: acao{Tipo: "abrir_busca", Parametros: map[string]string{"tipoAnimal": t.Slug}}}
		if t.Icone != nil {
			item.Icone = *t.Icone
		}
		itens = append(itens, item)
	}
	return tela{ID: "home", Titulo: "Início", Secoes: []secao{
		{ID: "busca", Tipo: "busca_topo",
			Dados: map[string]string{"placeholder": "Buscar boi, cidade, feira"},
			Acao:  &acao{Tipo: "abrir_busca"}},
		{ID: "tipos", Tipo: "faixa_tipos_animal", Dados: map[string]any{"itens": itens}},
		{ID: "dica", Tipo: "dica_seguranca",
			Dados: textos{"Negocie com segurança", "Veja os animais e os documentos antes de pagar."}},
		{ID: "sem-feiras", Tipo: "vazio",
			Dados: textos{"Ainda não há feiras", "Volte em breve para ver as próximas feiras."},
			Acao:  &acao{Tipo: "recarregar"}},
	}}
}
