package config

import (
	"strings"
	"testing"
)

func ambiente(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestCarregarSemDatabaseURL(t *testing.T) {
	_, err := Carregar(ambiente(nil))
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("erro = %v, quero menção a DATABASE_URL", err)
	}
}

func TestCarregarErroNaoRepeteValores(t *testing.T) {
	for _, nome := range []string{"PORTA", "COOKIE_SEGURO"} {
		_, err := Carregar(ambiente(map[string]string{"DATABASE_URL": "postgres://segredo", nome: "segredo"}))
		if err == nil || strings.Contains(err.Error(), "segredo") {
			t.Errorf("%s: erro = %v", nome, err)
		}
	}
}

func TestCarregarPadroes(t *testing.T) {
	c, err := Carregar(ambiente(map[string]string{"DATABASE_URL": "postgres://x"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Porta != "8080" || c.Ambiente != "dev" || c.CookieSeguro {
		t.Fatalf("padrões inesperados: porta %s, ambiente %s, cookie %v", c.Porta, c.Ambiente, c.CookieSeguro)
	}
}

func TestCarregarCookieSeguroPorAmbiente(t *testing.T) {
	casos := []struct {
		ambiente, cookie string
		quero            bool
	}{{"", "", false}, {"dev", "true", true}, {"prod", "", true}, {"outro", "", true}, {"prod", "false", false}}
	for _, caso := range casos {
		c, err := Carregar(ambiente(map[string]string{"DATABASE_URL": "postgres://x", "AMBIENTE": caso.ambiente, "COOKIE_SEGURO": caso.cookie}))
		if err != nil || c.CookieSeguro != caso.quero {
			t.Errorf("%+v: cookie %v, erro %v", caso, c.CookieSeguro, err)
		}
	}
}
