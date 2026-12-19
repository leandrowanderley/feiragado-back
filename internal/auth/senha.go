package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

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
)

var vagasArgon = make(chan struct{}, calculosSimultaneos)

func argon(senha string, sal []byte, passadas, memoria uint32, paralelas uint8, tamanho uint32) []byte {
	vagasArgon <- struct{}{}
	defer func() { <-vagasArgon }()
	return argon2.IDKey([]byte(senha), sal, passadas, memoria, paralelas, tamanho)
}

var base64PHC = base64.RawStdEncoding

// gerarHash devolve o argon2id no formato PHC.
func gerarHash(senha string) string {
	sal := make([]byte, argonSal)
	rand.Read(sal)
	chave := argon(senha, sal, argonPassadas, argonMemoria, argonParalelas, argonChave)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version,
		argonMemoria, argonPassadas, argonParalelas,
		base64PHC.EncodeToString(sal), base64PHC.EncodeToString(chave))
}

var errHash = errors.New("hash de senha inválido")

// conferirSenha usa os parâmetros gravados no hash, que podem ser mais antigos que os atuais.
func conferirSenha(senha, phc string) (bool, error) {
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
	outra := argon(senha, sal, passadas, memoria, paralelas, uint32(len(chave)))
	return subtle.ConstantTimeCompare(chave, outra) == 1, nil
}
