// Package limite conta tentativas falhas para barrar adivinhação.
package limite

import (
	"net/netip"
	"sync"
	"time"
)

// Janela é o período em que as falhas contam.
const Janela = 15 * time.Minute

// Limitador conta falhas por chave, em memória (um processo só).
type Limitador struct {
	mu      sync.Mutex
	falhas  map[string][]time.Time
	Agora   func() time.Time
	limpeza time.Time
}

func Novo() *Limitador {
	return &Limitador{falhas: map[string][]time.Time{}, Agora: time.Now}
}

func (l *Limitador) recentes(chave string, agora time.Time) []time.Time {
	ts := l.falhas[chave]
	for len(ts) > 0 && agora.Sub(ts[0]) >= Janela {
		ts = ts[1:]
	}
	if len(ts) == 0 {
		delete(l.falhas, chave)
		return nil
	}
	l.falhas[chave] = ts
	return ts
}

// Tentar reserva uma falha antes do trabalho, para requisições em paralelo não furarem o limite.
// Quem não falhou chama Devolver ou Limpar.
func (l *Limitador) Tentar(chave string, maximo int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	agora := l.Agora()
	if agora.Sub(l.limpeza) >= Janela {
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

func (l *Limitador) Devolver(chave string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if ts := l.falhas[chave]; len(ts) > 1 {
		l.falhas[chave] = ts[:len(ts)-1]
	} else {
		delete(l.falhas, chave)
	}
}

func (l *Limitador) Limpar(chave string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.falhas, chave)
}

// Chaves diz quantas chaves ainda têm falhas.
func (l *Limitador) Chaves() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.falhas)
}

// Origem é o IP da conexão; IPv6 conta por /64, que costuma ser de um assinante só.
// Atrás de proxy (VPS) será preciso ler o IP repassado por ele.
func Origem(remoto string) string {
	ap, err := netip.ParseAddrPort(remoto)
	if err != nil {
		return remoto
	}
	ip := ap.Addr().Unmap().WithZone("")
	if ip.Is4() {
		return ip.String()
	}
	rede, _ := ip.Prefix(64)
	return rede.String()
}
