// Package foto recodifica as fotos enviadas, para nenhum metadado (EXIF, GPS) ser guardado.
package foto

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
)

const (
	// Conferidos antes de decodificar: arquivo pequeno pode declarar imagem enorme.
	ladoMaximo   = 8192
	pixelsMaximo = 25_000_000
)

var (
	ErrInvalida = errors.New("foto inválida")
	ErrGrande   = errors.New("foto grande")
)

// Cada decodificação pode passar de 100 MB de memória.
var vagas = make(chan struct{}, 2)

// Preparar aceita JPEG ou PNG, aplica a orientação do EXIF e devolve a imagem recodificada,
// com no máximo maximo bytes, e a extensão do arquivo.
func Preparar(ctx context.Context, dados []byte, maximo int) ([]byte, string, error) {
	cfg, formato, err := image.DecodeConfig(bytes.NewReader(dados))
	if err != nil || (formato != "jpeg" && formato != "png") {
		return nil, "", ErrInvalida
	}
	if cfg.Width > ladoMaximo || cfg.Height > ladoMaximo || cfg.Width*cfg.Height > pixelsMaximo {
		return nil, "", ErrGrande
	}
	select {
	case vagas <- struct{}{}:
		defer func() { <-vagas }()
	case <-ctx.Done():
		return nil, "", ctx.Err()
	}
	img, _, err := image.Decode(bytes.NewReader(dados))
	if err != nil {
		return nil, "", ErrInvalida
	}
	img = orientar(img, orientacao(dados, formato))

	var saida bytes.Buffer
	if formato == "png" {
		if err := png.Encode(&saida, img); err != nil {
			return nil, "", err
		}
		if saida.Len() > maximo {
			return nil, "", ErrGrande
		}
		return saida.Bytes(), ".png", nil
	}
	// A recodificação pode sair maior que o envio; baixa a qualidade até caber.
	for _, qualidade := range []int{90, 80, 70} {
		saida.Reset()
		if err := jpeg.Encode(&saida, img, &jpeg.Options{Quality: qualidade}); err != nil {
			return nil, "", err
		}
		if saida.Len() <= maximo {
			return saida.Bytes(), ".jpg", nil
		}
	}
	return nil, "", ErrGrande
}

// orientacao devolve de 1 a 8; 1 quando não há EXIF legível.
func orientacao(dados []byte, formato string) int {
	if formato == "png" {
		for i := 8; i+8 <= len(dados); {
			n := int(binary.BigEndian.Uint32(dados[i:]))
			if n < 0 || n > len(dados)-i-8 {
				break
			}
			if string(dados[i+4:i+8]) == "eXIf" {
				return orientacaoTIFF(dados[i+8 : i+8+n])
			}
			i += 12 + n
		}
		return 1
	}
	for i := 2; i+4 <= len(dados) && dados[i] == 0xff; {
		marca := dados[i+1]
		if marca == 0xff {
			i++
			continue
		}
		n := int(binary.BigEndian.Uint16(dados[i+2:]))
		if marca == 0xda || n < 2 || i+2+n > len(dados) {
			break
		}
		if corpo := dados[i+4 : i+2+n]; marca == 0xe1 && bytes.HasPrefix(corpo, []byte("Exif\x00\x00")) {
			return orientacaoTIFF(corpo[6:])
		}
		i += 2 + n
	}
	return 1
}

func orientacaoTIFF(t []byte) int {
	if len(t) < 8 {
		return 1
	}
	var ordem binary.ByteOrder = binary.BigEndian
	if t[0] == 'I' {
		ordem = binary.LittleEndian
	}
	ifd := int(ordem.Uint32(t[4:]))
	if ifd < 8 || ifd > len(t)-2 {
		return 1
	}
	for i, total := ifd+2, int(ordem.Uint16(t[ifd:])); total > 0 && i+12 <= len(t); i, total = i+12, total-1 {
		if ordem.Uint16(t[i:]) == 0x0112 {
			if v := int(ordem.Uint16(t[i+8:])); v >= 1 && v <= 8 {
				return v
			}
			break
		}
	}
	return 1
}

func orientar(img image.Image, o int) image.Image {
	if o == 1 {
		return img
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	origem := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(origem, origem.Bounds(), img, img.Bounds().Min, draw.Src)
	lw, lh := w, h
	if o >= 5 {
		lw, lh = h, w
	}
	destino := image.NewRGBA(image.Rect(0, 0, lw, lh))
	for y := range lh {
		for x := range lw {
			var sx, sy int
			switch o {
			case 2:
				sx, sy = w-1-x, y
			case 3:
				sx, sy = w-1-x, h-1-y
			case 4:
				sx, sy = x, h-1-y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, h-1-x
			case 7:
				sx, sy = w-1-y, h-1-x
			case 8:
				sx, sy = w-1-y, x
			}
			destino.SetRGBA(x, y, origem.RGBAAt(sx, sy))
		}
	}
	return destino
}
