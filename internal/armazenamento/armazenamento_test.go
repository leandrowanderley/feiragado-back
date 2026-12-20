package armazenamento

import (
	"context"
	"errors"
	"io"
	"testing"
)

func TestDisco(t *testing.T) {
	ctx, d := context.Background(), NovoDisco(t.TempDir())
	if err := d.Gravar(ctx, "capas/a.jpg", []byte("x")); err != nil {
		t.Fatal(err)
	}
	f, err := d.Abrir(ctx, "capas/a.jpg")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(f)
	f.Close()
	if string(b) != "x" {
		t.Fatalf("conteúdo %q", b)
	}
	for range 2 {
		if err := d.Apagar(ctx, "capas/a.jpg"); err != nil {
			t.Fatal(err)
		}
	}
	for _, nome := range []string{"capas/a.jpg", "../a.jpg", "/etc/hosts", "capas/../../a"} {
		if _, err := d.Abrir(ctx, nome); !errors.Is(err, ErrNaoEncontrado) {
			t.Errorf("Abrir(%q) = %v", nome, err)
		}
	}
}
