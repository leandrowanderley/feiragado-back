package foto

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

// exif monta um TIFF com a orientação e um texto que faz o papel do GPS.
func exif(o int) []byte {
	t := []byte("MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x00\x00\x00\x00\x00\x00\x00")
	t[19] = byte(o)
	return append(t, "GPS-FICTICIO"...)
}

// canto é uma imagem 32x16 preta com o quadrante superior esquerdo branco.
func canto() image.Image {
	img := image.NewGray(image.Rect(0, 0, 32, 16))
	for y := range 8 {
		for x := range 16 {
			img.SetGray(x, y, color.Gray{Y: 255})
		}
	}
	return img
}

func jpegComExif(o int) []byte {
	var b bytes.Buffer
	jpeg.Encode(&b, canto(), nil)
	corpo := append([]byte("Exif\x00\x00"), exif(o)...)
	app1 := append([]byte{0xff, 0xe1, 0, byte(len(corpo) + 2)}, corpo...)
	return append(append([]byte{0xff, 0xd8}, app1...), b.Bytes()[2:]...)
}

func pngComExif(o int) []byte {
	var b bytes.Buffer
	png.Encode(&b, canto())
	bloco := append([]byte("eXIf"), exif(o)...)
	c := binary.BigEndian.AppendUint32(nil, uint32(len(bloco)-4))
	c = binary.BigEndian.AppendUint32(append(c, bloco...), crc32.ChecksumIEEE(bloco))
	// Depois do IHDR, que termina no byte 33.
	return append(append(append([]byte{}, b.Bytes()[:33]...), c...), b.Bytes()[33:]...)
}

func TestPrepararTiraExifEOrienta(t *testing.T) {
	casos := []struct {
		orientacao, largura, altura int
		// canto branco na saída: 0 ou 1 em cada eixo.
		x, y int
	}{
		{1, 32, 16, 0, 0}, {2, 32, 16, 1, 0}, {3, 32, 16, 1, 1}, {4, 32, 16, 0, 1},
		{5, 16, 32, 0, 0}, {6, 16, 32, 1, 0}, {7, 16, 32, 1, 1}, {8, 16, 32, 0, 1},
	}
	for ext, montar := range map[string]func(int) []byte{".jpg": jpegComExif, ".png": pngComExif} {
		for _, c := range casos {
			saida, got, err := Preparar(context.Background(), montar(c.orientacao), 1<<20)
			if err != nil || got != ext {
				t.Fatalf("%s %d: %q %v", ext, c.orientacao, got, err)
			}
			if bytes.Contains(saida, []byte("GPS-FICTICIO")) || bytes.Contains(saida, []byte("Exif")) || bytes.Contains(saida, []byte("eXIf")) {
				t.Errorf("%s %d: sobrou metadado", ext, c.orientacao)
			}
			img, _, err := image.Decode(bytes.NewReader(saida))
			if err != nil || img.Bounds().Dx() != c.largura || img.Bounds().Dy() != c.altura {
				t.Fatalf("%s %d: %v %v", ext, c.orientacao, img.Bounds(), err)
			}
			luz, _, _, _ := img.At(c.x*(c.largura-1), c.y*(c.altura-1)).RGBA()
			if luz < 0x8000 {
				t.Errorf("%s %d: canto branco fora do lugar", ext, c.orientacao)
			}
		}
	}
}

func TestPrepararRecusa(t *testing.T) {
	// PNG que só declara o tamanho: a recusa vem antes de decodificar.
	enorme := func(w, h uint32) []byte {
		ihdr := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32([]byte("IHDR"), w), h)
		ihdr = append(ihdr, 8, 0, 0, 0, 0)
		b := append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0d"), ihdr...)
		return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(ihdr))
	}
	casos := []struct {
		dados  []byte
		maximo int
		quero  error
	}{
		{enorme(9000, 10), 1 << 20, ErrGrande},
		{enorme(6000, 6000), 1 << 20, ErrGrande},
		{enorme(10, 10), 1 << 20, ErrInvalida},
		{[]byte("GIF89a"), 1 << 20, ErrInvalida},
		{jpegComExif(1), 10, ErrGrande},
		{pngComExif(1), 10, ErrGrande},
	}
	for i, c := range casos {
		if _, _, err := Preparar(context.Background(), c.dados, c.maximo); !errors.Is(err, c.quero) {
			t.Errorf("caso %d: %v, quero %v", i, err, c.quero)
		}
	}
}
