package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
)

const (
	argonMemoria   = 19 * 1024 // KiB
	argonPassadas  = 2
	argonParalelas = 1
	argonSal       = 16
	argonChave     = 32
	// Cada cálculo reserva argonMemoria: o limite evita estourar a máquina.
	calculosSimultaneos = 4
	filaMaxima          = 16
)

var (
	vagasArgon  = make(chan struct{}, calculosSimultaneos)
	filaArgon   = make(chan struct{}, filaMaxima)
	esperaArgon = 2 * time.Second
)

var errOcupado = errors.New("fila de senhas cheia")

// reservarArgon espera uma vaga por tempo limitado, com no máximo filaMaxima esperando.
func reservarArgon(ctx context.Context) error {
	select {
	case vagasArgon <- struct{}{}:
		return nil
	default:
	}
	select {
	case filaArgon <- struct{}{}:
		defer func() { <-filaArgon }()
	default:
		return errOcupado
	}
	prazo := time.NewTimer(esperaArgon)
	defer prazo.Stop()
	select {
	case vagasArgon <- struct{}{}:
		return nil
	case <-prazo.C:
		return errOcupado
	case <-ctx.Done():
		return ctx.Err()
	}
}

func argon(ctx context.Context, senha string, sal []byte, passadas, memoria uint32, paralelas uint8, tamanho uint32) ([]byte, error) {
	if err := reservarArgon(ctx); err != nil {
		return nil, err
	}
	defer func() { <-vagasArgon }()
	return argon2.IDKey([]byte(senha), sal, passadas, memoria, paralelas, tamanho), nil
}

var base64PHC = base64.RawStdEncoding

// gerarHash devolve o argon2id no formato PHC.
func gerarHash(ctx context.Context, senha string) (string, error) {
	sal := make([]byte, argonSal)
	rand.Read(sal)
	chave, err := argon(ctx, senha, sal, argonPassadas, argonMemoria, argonParalelas, argonChave)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version,
		argonMemoria, argonPassadas, argonParalelas,
		base64PHC.EncodeToString(sal), base64PHC.EncodeToString(chave)), nil
}

var errHash = errors.New("hash de senha inválido")

// conferirSenha usa os parâmetros gravados no hash, que podem ser mais antigos que os atuais.
func conferirSenha(ctx context.Context, senha, phc string) (bool, error) {
	partes := strings.Split(phc, "$")
	if len(partes) != 6 || partes[1] != "argon2id" || partes[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return false, errHash
	}
	var memoria, passadas uint32
	var paralelas uint8
	if _, err := fmt.Sscanf(partes[3], "m=%d,t=%d,p=%d", &memoria, &passadas, &paralelas); err != nil || passadas < 1 || paralelas < 1 {
		return false, errHash
	}
	sal, errSal := base64PHC.DecodeString(partes[4])
	chave, errChave := base64PHC.DecodeString(partes[5])
	if errSal != nil || errChave != nil || len(chave) == 0 {
		return false, errHash
	}
	outra, err := argon(ctx, senha, sal, passadas, memoria, paralelas, uint32(len(chave)))
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare(chave, outra) == 1, nil
}
