package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestAllow(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	l := New(2, time.Minute)
	l.now = func() time.Time { return now }

	ok, _ := l.allow("login|1.1.1.1")
	assert.True(t, ok)
	ok, _ = l.allow("login|1.1.1.1")
	assert.True(t, ok)
	ok, retry := l.allow("login|1.1.1.1")
	assert.False(t, ok, "el tercero en la misma ventana se rechaza")
	assert.Equal(t, time.Minute, retry)

	ok, _ = l.allow("login|2.2.2.2")
	assert.True(t, ok, "otra IP tiene su propio cupo")

	now = now.Add(time.Minute)
	ok, _ = l.allow("login|1.1.1.1")
	assert.True(t, ok, "la ventana se reinicia")

	// El barrido elimina ventanas vencidas para que el mapa no crezca sin fin.
	now = now.Add(2 * time.Minute)
	l.allow("otra|3.3.3.3")
	assert.Len(t, l.hits, 1)
}

func TestMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	_ = r.SetTrustedProxies(nil) // como server.go
	r.POST("/login", New(1, time.Minute).Middleware(), func(c *gin.Context) { c.Status(http.StatusOK) })

	send := func(forwardedFor string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/login", nil)
		req.RemoteAddr = "10.0.0.1:5000"
		if forwardedFor != "" {
			req.Header.Set("X-Forwarded-For", forwardedFor)
		}
		r.ServeHTTP(w, req)
		return w
	}
	assert.Equal(t, http.StatusOK, send("").Code)
	w := send("9.9.9.9") // cabecera falsa: no debe dar un cupo nuevo
	assert.Equal(t, http.StatusTooManyRequests, w.Code)
	assert.Equal(t, "60", w.Header().Get("Retry-After"))
	assert.Contains(t, w.Body.String(), "TOO_MANY_REQUESTS")
}
