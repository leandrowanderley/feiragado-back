package httpapi

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"
)

func DadosInvalidos(w http.ResponseWriter, mensagem string) {
	Falha(w, http.StatusBadRequest, "dados_invalidos", mensagem)
}

func NaoAutenticado(w http.ResponseWriter) {
	Falha(w, http.StatusUnauthorized, "nao_autenticado", "Entre para continuar.")
}

func SemPermissao(w http.ResponseWriter) {
	Falha(w, http.StatusForbidden, "sem_permissao", "Você não tem permissão para isso.")
}

// LerJSON exige o tipo application/json, que outro site não manda sem preflight.
func LerJSON(w http.ResponseWriter, r *http.Request, maximo int64, destino any) bool {
	tipo, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err == nil && tipo == "application/json" {
		var corpo []byte
		if corpo, err = io.ReadAll(http.MaxBytesReader(w, r.Body, maximo)); err == nil {
			err = json.Unmarshal(corpo, destino)
		}
		if err == nil {
			return true
		}
	}
	DadosInvalidos(w, "Envie os dados em JSON válido.")
	return false
}
