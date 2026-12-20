package feiras

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"
)

// Dados é o FeiraDados do contrato.
type Dados struct {
	Nome string `json:"nome"`
	Detalhes
}

// Detalhes são os Dados sem o nome, que na gestão já vem no resumo.
type Detalhes struct {
	CidadeID           int32    `json:"cidadeId"`
	Endereco           string   `json:"endereco"`
	HorarioAbertura    string   `json:"horarioAbertura"`
	Descricao          *string  `json:"descricao"`
	Latitude           *float64 `json:"latitude"`
	Longitude          *float64 `json:"longitude"`
	ComoChegar         *string  `json:"comoChegar"`
	Estrutura          *string  `json:"estrutura"`
	RegrasTaxas        *string  `json:"regrasTaxas"`
	DocumentosExigidos *string  `json:"documentosExigidos"`
	DiaSemana          *int16   `json:"diaSemana"`
}

var formatoHorario = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

func temControle(s string, quebraLinha bool) bool {
	return strings.IndexFunc(s, func(r rune) bool {
		return unicode.IsControl(r) && !(quebraLinha && (r == '\n' || r == '\r' || r == '\t'))
	}) >= 0
}

// validar apara os textos, troca opcional vazio por nulo e devolve a mensagem do primeiro erro.
func (d *Dados) validar() string {
	d.Nome, d.Endereco = strings.TrimSpace(d.Nome), strings.TrimSpace(d.Endereco)
	switch n := utf8.RuneCountInString(d.Nome); {
	case n < 3 || n > 120 || temControle(d.Nome, false):
		return "O nome precisa ter de 3 a 120 caracteres."
	case d.CidadeID <= 0:
		return "Informe a cidade."
	case d.Endereco == "" || utf8.RuneCountInString(d.Endereco) > 300 || temControle(d.Endereco, false):
		return "Informe o endereço, com até 300 caracteres."
	case !formatoHorario.MatchString(d.HorarioAbertura):
		return "Informe o horário de abertura no formato 06:00."
	case (d.Latitude == nil) != (d.Longitude == nil):
		return "Informe latitude e longitude juntas."
	case d.Latitude != nil && (*d.Latitude < -90 || *d.Latitude > 90 || *d.Longitude < -180 || *d.Longitude > 180):
		return "Localização inválida."
	case d.DiaSemana != nil && (*d.DiaSemana < 1 || *d.DiaSemana > 7):
		return "O campo diaSemana vai de 1 a 7."
	}
	for _, c := range []struct {
		nome  string
		valor **string
	}{
		{"descricao", &d.Descricao}, {"comoChegar", &d.ComoChegar}, {"estrutura", &d.Estrutura},
		{"regrasTaxas", &d.RegrasTaxas}, {"documentosExigidos", &d.DocumentosExigidos},
	} {
		if *c.valor == nil {
			continue
		}
		v := strings.TrimSpace(**c.valor)
		if utf8.RuneCountInString(v) > 2000 || temControle(v, true) {
			return "O campo " + c.nome + " passa de 2000 caracteres ou tem caracteres inválidos."
		}
		if v == "" {
			*c.valor = nil
		} else {
			*c.valor = &v
		}
	}
	return ""
}

func texto(s *string) pgtype.Text {
	if s == nil || *s == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

func numero(f *float64) pgtype.Float8 {
	if f == nil {
		return pgtype.Float8{}
	}
	return pgtype.Float8{Float64: *f, Valid: true}
}

func dia(d *int16) pgtype.Int2 {
	if d == nil {
		return pgtype.Int2{}
	}
	return pgtype.Int2{Int16: *d, Valid: true}
}

func opcional(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

var semAcento = strings.NewReplacer("á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a", "é", "e", "ê", "e", "è", "e",
	"í", "i", "î", "i", "ó", "o", "ô", "o", "õ", "o", "ö", "o", "ú", "u", "ü", "u", "ç", "c", "ñ", "n")

var foraDoSlug = regexp.MustCompile(`[^a-z0-9]+`)

// slug deixa folga no limite de 160 para o sufixo de desempate.
func slug(nome string) string {
	s := foraDoSlug.ReplaceAllString(semAcento.Replace(strings.ToLower(nome)), "-")
	if s = strings.Trim(s, "-"); s == "" {
		return "feira"
	}
	return s
}
