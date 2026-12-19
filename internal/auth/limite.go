package auth

import (
	"sync"
	"time"
)

const (
	maximoFalhas = 5 // por rota, IP e e-mail
	janela       = 15 * time.Minute

	// Tetos por IP, com folga para várias pessoas atrás do mesmo NAT de celular.
	maximoLoginIP    = 20 // falhas
	maximoCadastroIP = 10 // tentativas, inclusive as que criam conta
)

// limitador conta falhas por chave, em memória (um processo só).
type limitador struct {
	mu      sync.Mutex
	falhas  map[string][]time.Time
	agora   func() time.Time
	limpeza time.Time
}

func novoLimitador() *limitador {
	return &limitador{falhas: map[string][]time.Time{}, agora: time.Now}
}

func (l *limitador) recentes(chave string, agora time.Time) []time.Time {
	ts := l.falhas[chave]
	for len(ts) > 0 && agora.Sub(ts[0]) >= janela {
		ts = ts[1:]
	}
	if len(ts) == 0 {
		delete(l.falhas, chave)
		return nil
	}
	l.falhas[chave] = ts
	return ts
}

// tentar reserva uma falha antes do trabalho, para requisições em paralelo não furarem o limite.
// Quem não falhou chama devolver ou limpar.
func (l *limitador) tentar(chave string, maximo int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	agora := l.agora()
	if agora.Sub(l.limpeza) >= janela {
		for c := range l.falhas {
			l.recentes(c, agora)
		}
		l.limpeza = agora
	}
	ts := l.recentes(chave, agora)
	if len(ts) >= maximo {
		return false
	}
	l.falhas[chave] = append(ts, agora)
	return true
}

func (l *limitador) devolver(chave string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if ts := l.falhas[chave]; len(ts) > 1 {
		l.falhas[chave] = ts[:len(ts)-1]
	} else {
		delete(l.falhas, chave)
	}
}

func (l *limitador) limpar(chave string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.falhas, chave)
}
