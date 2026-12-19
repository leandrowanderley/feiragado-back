package config

import (
	"errors"
	"strconv"
)

type Config struct {
	Porta        string
	Ambiente     string
	DatabaseURL  string
	PastaFotos   string
	CookieSeguro bool
}

// Carregar lê a configuração do ambiente. Os erros nunca repetem valores, que podem ser segredos.
func Carregar(env func(string) string) (Config, error) {
	ou := func(nome, padrao string) string {
		if v := env(nome); v != "" {
			return v
		}
		return padrao
	}
	c := Config{
		Porta:       ou("PORTA", "8080"),
		Ambiente:    ou("AMBIENTE", "dev"),
		DatabaseURL: env("DATABASE_URL"),
		PastaFotos:  ou("PASTA_FOTOS", "./dados/fotos"),
	}
	if c.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL não definida; rode make -C ../feiragado-db configurar ou defina a variável")
	}
	if p, err := strconv.Atoi(c.Porta); err != nil || p < 1 || p > 65535 {
		return Config{}, errors.New("PORTA inválida: use um número de 1 a 65535")
	}
	seguro, err := strconv.ParseBool(ou("COOKIE_SEGURO", strconv.FormatBool(c.Ambiente != "dev")))
	if err != nil {
		return Config{}, errors.New("COOKIE_SEGURO inválido: use true ou false")
	}
	c.CookieSeguro = seguro
	return c, nil
}
