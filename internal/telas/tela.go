// Package telas monta as telas SDUI do contrato (api/sdui).
package telas

const versaoEsquema = 1

// versaoMinima é a versão de esquema em que cada componente entrou.
// Componente fora daqui não é enviado.
var versaoMinima = map[string]int{
	"busca_topo":         1,
	"faixa_tipos_animal": 1,
	"dica_seguranca":     1,
	"vazio":              1,
	"prateleira_feiras":  1,
	"cabecalho_feira":    1,
	"aviso":              1,
	"bloco_texto":        1,
}

type acao struct {
	Tipo       string            `json:"tipo"`
	Parametros map[string]string `json:"parametros,omitempty"`
	FeiraID    string            `json:"feiraId,omitempty"`
}

type secao struct {
	ID    string `json:"id"`
	Tipo  string `json:"tipo"`
	Dados any    `json:"dados"`
	Acao  *acao  `json:"acao,omitempty"`
}

type tela struct {
	ID     string  `json:"id"`
	Titulo string  `json:"titulo"`
	Secoes []secao `json:"secoes"`
}

func filtrar(secoes []secao, minimas map[string]int, versaoDoApp int) []secao {
	saida := []secao{}
	for _, s := range secoes {
		if minima, ok := minimas[s.Tipo]; ok && minima <= versaoDoApp {
			saida = append(saida, s)
		}
	}
	return saida
}
