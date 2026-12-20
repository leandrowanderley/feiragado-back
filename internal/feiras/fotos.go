package feiras

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/leandrowanderley/feiragado-back/internal/armazenamento"
	httpapi "github.com/leandrowanderley/feiragado-back/internal/http"
)

const (
	fotoMaxima  = 4 << 20
	dadosMaximo = 64 << 10
	pastaCapas  = "capas/"
)

var (
	errFotoGrande   = &recusa{http.StatusRequestEntityTooLarge, "foto_grande", "A foto precisa ter até 4 MB."}
	errFotoInvalida = &recusa{http.StatusBadRequest, "foto_invalida", "Envie uma foto JPEG ou PNG."}
	errEnvio        = &recusa{http.StatusBadRequest, "dados_invalidos", "Envio inválido."}
)

var formatoCapa = regexp.MustCompile(`^[a-z0-9-]+\.(jpg|png)$`)

type envio struct {
	dados *Dados
	capa  []byte
	// ext vem do conteúdo, nunca do nome ou do tipo que o cliente declarou.
	ext string
}

// lerEnvio lê o multipart com a capa e, se comDados, o JSON da feira.
func lerEnvio(w http.ResponseWriter, r *http.Request, comDados bool) (e envio, err error) {
	tipo, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || tipo != "multipart/form-data" {
		return e, errEnvio
	}
	r.Body = http.MaxBytesReader(w, r.Body, fotoMaxima+2*dadosMaximo)
	partes, err := r.MultipartReader()
	if err != nil {
		return e, errEnvio
	}
	falha := func(err error) error {
		var grande *http.MaxBytesError
		if errors.As(err, &grande) {
			return errFotoGrande
		}
		return errEnvio
	}
	for {
		parte, err := partes.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return e, falha(err)
		}
		switch {
		case parte.FormName() == "capa" && e.capa == nil:
			if e.capa, err = io.ReadAll(io.LimitReader(parte, fotoMaxima+1)); err != nil {
				return e, falha(err)
			}
			if len(e.capa) > fotoMaxima {
				return e, errFotoGrande
			}
		case parte.FormName() == "dados" && comDados && e.dados == nil:
			b, err := io.ReadAll(io.LimitReader(parte, dadosMaximo+1))
			if err != nil {
				return e, falha(err)
			}
			if len(b) > dadosMaximo || json.Unmarshal(b, &e.dados) != nil || e.dados == nil {
				return e, errEnvio
			}
		default:
			return e, errEnvio
		}
	}
	if e.capa == nil || (comDados && e.dados == nil) {
		return e, errEnvio
	}
	if e.ext, err = extensao(e.capa); err != nil {
		return e, err
	}
	return e, nil
}

func extensao(foto []byte) (string, error) {
	_, formato, err := image.DecodeConfig(bytes.NewReader(foto))
	switch {
	case err == nil && formato == "jpeg":
		return ".jpg", nil
	case err == nil && formato == "png":
		return ".png", nil
	}
	return "", errFotoInvalida
}

// gravarCapa devolve o nome novo do arquivo, que é o que o banco guarda.
func (m *Modulo) gravarCapa(r *http.Request, e envio) (string, error) {
	b := make([]byte, 16)
	rand.Read(b)
	nome := fmt.Sprintf("%x%s", b, e.ext)
	return nome, m.fotos.Gravar(r.Context(), pastaCapas+nome, e.capa)
}

func (m *Modulo) apagarCapa(r *http.Request, nome string) {
	if err := m.fotos.Apagar(r.Context(), pastaCapas+nome); err != nil {
		slog.Warn("apagar capa", "erro", err)
	}
}

func (m *Modulo) capa(w http.ResponseWriter, r *http.Request) {
	falta := func() {
		httpapi.Falha(w, http.StatusNotFound, "foto_nao_encontrada", "Foto não encontrada.")
	}
	nome := r.PathValue("arquivo")
	if !formatoCapa.MatchString(nome) {
		falta()
		return
	}
	f, err := m.fotos.Abrir(r.Context(), pastaCapas+nome)
	if errors.Is(err, armazenamento.ErrNaoEncontrado) {
		falta()
		return
	}
	if err != nil {
		responderErro(w, "abrir capa", err)
		return
	}
	defer f.Close()
	tipo := "image/jpeg"
	if strings.HasSuffix(nome, ".png") {
		tipo = "image/png"
	}
	w.Header().Set("Content-Type", tipo)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// Capa nova tem nome novo.
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeContent(w, r, nome, time.Time{}, f)
}
