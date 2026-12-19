package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

type Erro struct {
	Codigo   string `json:"codigo"`
	Mensagem string `json:"mensagem"`
}

func JSON(w http.ResponseWriter, status int, corpo any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(corpo); err != nil {
		slog.Warn("escrever resposta", "erro", err)
	}
}

func Falha(w http.ResponseWriter, status int, codigo, mensagem string) {
	JSON(w, status, struct {
		Erro Erro `json:"erro"`
	}{Erro{codigo, mensagem}})
}

func ErroInterno(w http.ResponseWriter) {
	Falha(w, http.StatusInternalServerError, "erro_interno", "Algo deu errado. Tente de novo.")
}
