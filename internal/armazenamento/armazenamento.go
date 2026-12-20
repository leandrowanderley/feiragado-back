// Package armazenamento guarda os arquivos de foto.
package armazenamento

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// ErrNaoEncontrado também vale para nome que sai da pasta.
var ErrNaoEncontrado = errors.New("arquivo não encontrado")

// Armazenamento recebe nomes relativos, como capas/abc.jpg.
type Armazenamento interface {
	Gravar(ctx context.Context, nome string, dados []byte) error
	Abrir(ctx context.Context, nome string) (io.ReadSeekCloser, error)
	Apagar(ctx context.Context, nome string) error
}

type Disco struct{ pasta string }

func NovoDisco(pasta string) Disco { return Disco{pasta} }

func (d Disco) caminho(nome string) (string, error) {
	if !filepath.IsLocal(nome) {
		return "", ErrNaoEncontrado
	}
	return filepath.Join(d.pasta, nome), nil
}

// Gravar escreve num temporário e renomeia, para ninguém ler arquivo pela metade.
func (d Disco) Gravar(_ context.Context, nome string, dados []byte) error {
	destino, err := d.caminho(nome)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(destino), 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(destino), ".envio-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(dados)
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), destino)
}

func (d Disco) Abrir(_ context.Context, nome string) (io.ReadSeekCloser, error) {
	caminho, err := d.caminho(nome)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(caminho)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNaoEncontrado
	}
	return f, err
}

func (d Disco) Apagar(_ context.Context, nome string) error {
	caminho, err := d.caminho(nome)
	if err != nil {
		return err
	}
	if err := os.Remove(caminho); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
