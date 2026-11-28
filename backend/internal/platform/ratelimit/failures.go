package ratelimit

import (
	"sync"
	"time"
)

// Failures cuenta intentos FALLIDOS por clave (p. ej. el correo del login).
//
// Complementa el límite por IP: un atacante con muchas IP (una botnet) podría
// probar contraseñas contra UNA cuenta sin chocar nunca con el límite por IP.
// Aquí, tras `limit` fallos en `period`, esa cuenta queda bloqueada hasta que
// venza la ventana. Un acierto borra el contador.
//
// Se bloquea la clave exista o no la cuenta: así la respuesta no revela qué
// correos están registrados.
type Failures struct {
	limit  int
	period time.Duration
	now    func() time.Time

	mu        sync.Mutex
	hits      map[string]*window
	lastSweep time.Time
}

func NewFailures(limit int, period time.Duration) *Failures {
	return &Failures{limit: limit, period: period, now: time.Now, hits: map[string]*window{}}
}

// Blocked dice si la clave superó el límite y cuánto falta para que se libere.
func (f *Failures) Blocked(key string) (bool, time.Duration) {
	now := f.now()
	f.mu.Lock()
	defer f.mu.Unlock()
	w, ok := f.hits[key]
	if !ok || now.Sub(w.start) >= f.period {
		return false, 0
	}
	if w.count >= f.limit {
		return true, w.start.Add(f.period).Sub(now)
	}
	return false, 0
}

// Fail suma un intento fallido.
func (f *Failures) Fail(key string) {
	now := f.now()
	f.mu.Lock()
	defer f.mu.Unlock()
	// Barrido ocasional para que el mapa no crezca sin fin.
	if now.Sub(f.lastSweep) > f.period {
		for k, w := range f.hits {
			if now.Sub(w.start) >= f.period {
				delete(f.hits, k)
			}
		}
		f.lastSweep = now
	}
	w, ok := f.hits[key]
	if !ok || now.Sub(w.start) >= f.period {
		f.hits[key] = &window{start: now, count: 1}
		return
	}
	w.count++
}

// Reset borra los fallos (inicio de sesión correcto).
func (f *Failures) Reset(key string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.hits, key)
}
