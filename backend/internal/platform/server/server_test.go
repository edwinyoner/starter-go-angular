package server

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/config"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/httpx"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/middleware"
)

// ipModule expone la IP que ve la API (la misma que usan los límites por IP).
type ipModule struct{}

func (ipModule) RegisterRoutes(api *gin.RouterGroup) {
	api.GET("/ip", func(c *gin.Context) { c.String(http.StatusOK, c.ClientIP()) })
}

// clientIP hace una petición que llega desde remote con X-Forwarded-For.
func clientIP(t *testing.T, trusted []string, remote, forwarded string) string {
	t.Helper()
	cfg := config.Config{}
	cfg.HTTP.CORSOrigins = []string{"http://localhost:4200"} // siempre presente en la configuración real
	cfg.HTTP.TrustedProxies = trusted
	r := NewRouter(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, ipModule{})

	req := httptest.NewRequest(http.MethodGet, APIPrefix+"/ip", nil)
	req.RemoteAddr = remote + ":40000"
	req.Header.Set("X-Forwarded-For", forwarded)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w.Body.String()
}

func TestClientIPWithoutTrustedProxies(t *testing.T) {
	gin.SetMode(gin.TestMode)
	// Sin proxies declarados, un cliente no puede inventarse la IP.
	assert.Equal(t, "203.0.113.7", clientIP(t, nil, "203.0.113.7", "1.2.3.4"))
}

func TestClientIPBehindTrustedProxy(t *testing.T) {
	gin.SetMode(gin.TestMode)
	trusted := []string{"10.0.0.0/24"}
	// Desde el proxy declarado: se usa la IP real del cliente.
	assert.Equal(t, "198.51.100.20", clientIP(t, trusted, "10.0.0.5", "198.51.100.20"))
	// Desde otra IP: la cabecera se ignora aunque venga.
	assert.Equal(t, "203.0.113.7", clientIP(t, trusted, "203.0.113.7", "198.51.100.20"))
}

func TestBodyLimit(t *testing.T) {
	r := gin.New()
	r.Use(middleware.BodyLimit())
	r.POST("/x", func(c *gin.Context) {
		var v map[string]any
		if !httpx.BindJSON(c, &v) {
			return
		}
		c.Status(http.StatusOK)
	})
	big := `{"a":"` + strings.Repeat("x", middleware.MaxJSONBody) + `"}`
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(big))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusRequestEntityTooLarge, w.Code)

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(`{"a":"b"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
}
