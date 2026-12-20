package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/leandrowanderley/feiragado-back/internal/armazenamento"
	"github.com/leandrowanderley/feiragado-back/internal/auth"
	"github.com/leandrowanderley/feiragado-back/internal/banco"
	"github.com/leandrowanderley/feiragado-back/internal/catalogo"
	"github.com/leandrowanderley/feiragado-back/internal/config"
	"github.com/leandrowanderley/feiragado-back/internal/feiras"
	httpapi "github.com/leandrowanderley/feiragado-back/internal/http"
	"github.com/leandrowanderley/feiragado-back/internal/telas"
)

func main() {
	if err := rodar(); err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
}

func rodar() error {
	cfg, err := config.Carregar(os.Getenv)
	if err != nil {
		return err
	}
	ctx, parar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer parar()

	bd, err := banco.Abrir(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer bd.Fechar()

	tipos := catalogo.NovoRepo(bd)
	servidor := &http.Server{
		Addr: ":" + cfg.Porta,
		Handler: httpapi.Rotas(bd, auth.Novo(auth.NovoRepo(bd), cfg.CookieSeguro),
			catalogo.Novo(tipos), telas.Novo(tipos, feiras.NovoRepo(bd)),
			feiras.Novo(bd, armazenamento.NovoDisco(cfg.PastaFotos))),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	falha := make(chan error, 1)
	go func() { falha <- servidor.ListenAndServe() }()
	slog.Info("no ar", "porta", cfg.Porta, "ambiente", cfg.Ambiente)

	select {
	case err := <-falha:
		return err
	case <-ctx.Done():
	}
	prazo, cancelar := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelar()
	if err := servidor.Shutdown(prazo); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
