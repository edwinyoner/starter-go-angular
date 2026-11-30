// Package ratelimit limita cuántas peticiones hace una misma IP a una ruta.
//
// Protege las rutas públicas que no tienen sesión: el login (adivinar
// contraseñas por fuerza bruta) y las que envían correos (llenar la bandeja
// de alguien o gastar el envío del servidor SMTP).
//
// Ventana fija en memoria: simple y suficiente para una instancia. Si un
// cliente despliega varias instancias detrás de un balanceador, este es el
// lugar para cambiarlo por Redis sin tocar los módulos.
package ratelimit

import (
	"math"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/httpx"
)

type window struct {
	start time.Time
	count int
}

type Limiter struct {
	limit  int
	period time.Duration
	now    func() time.Time

	mu        sync.Mutex
	hits      map[string]*window
	lastSweep time.Time
}

// New permite limit peticiones por IP y ruta en cada period.
func New(limit int, period time.Duration) *Limiter {
	return &Limiter{limit: limit, period: period, now: time.Now, hits: map[string]*window{}}
}

// Middleware rechaza con 429 y la cabecera Retry-After cuando se supera el límite.
//
// La clave es ruta + IP: así los intentos de login no gastan el cupo de
// "olvidé mi contraseña". La IP sale de ClientIP(), que NO confía en
// X-Forwarded-For (server.go no declara proxies): un atacante no puede
// cambiar de "IP" con solo enviar esa cabecera.
func (l *Limiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		ok, retry := l.allow(c.FullPath() + "|" + c.ClientIP())
		if !ok {
			c.Header("Retry-After", strconv.Itoa(int(math.Ceil(retry.Seconds()))))
			httpx.Fail(c, httpx.TooManyRequests("Demasiados intentos. Espera unos minutos y vuelve a intentarlo.").WithCode("TOO_MANY_REQUESTS"))
			return
		}
		c.Next()
	}
}

// MiddlewareByIP es el límite GENERAL: cuenta todas las peticiones de una IP,
// sin importar la ruta. Frena a quien inunda la API (listas, archivos,
// rutas públicas) desde pocas IPs. Las sondas de salud no cuentan: las usa
// el orquestador cada pocos segundos.
func (l *Limiter) MiddlewareByIP() gin.HandlerFunc {
	return func(c *gin.Context) {
		if p := c.Request.URL.Path; p == "/health" || p == "/ready" {
			c.Next()
			return
		}
		ok, retry := l.allow("*|" + c.ClientIP())
		if !ok {
			c.Header("Retry-After", strconv.Itoa(int(math.Ceil(retry.Seconds()))))
			httpx.Fail(c, httpx.TooManyRequests("Demasiadas solicitudes. Espera un momento y vuelve a intentarlo.").WithCode("TOO_MANY_REQUESTS"))
			return
		}
		c.Next()
	}
}

func (l *Limiter) allow(key string) (bool, time.Duration) {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()

	// Barrido ocasional de ventanas vencidas: sin él, el mapa crecería con
	// cada IP que alguna vez llamó.
	if now.Sub(l.lastSweep) > l.period {
		for k, w := range l.hits {
			if now.Sub(w.start) >= l.period {
				delete(l.hits, k)
			}
		}
		l.lastSweep = now
	}

	w, ok := l.hits[key]
	if !ok || now.Sub(w.start) >= l.period {
		l.hits[key] = &window{start: now, count: 1}
		return true, 0
	}
	if w.count >= l.limit {
		return false, w.start.Add(l.period).Sub(now)
	}
	w.count++
	return true, 0
}
