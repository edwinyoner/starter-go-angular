package app_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/app"
)

// TestRateLimits arma una segunda aplicación sobre la misma base, con límites
// bajos, para comprobar el rechazo sin afectar al resto de las pruebas.
func TestRateLimits(t *testing.T) {
	skipShort(t)
	cfg := baseCfg
	cfg.Limits.LoginPerMinute = 2
	cfg.Limits.EmailPer15Minutes = 2
	cfg.Limits.LoginFailuresPerAccount = 100000
	a, err := app.Build(context.Background(), cfg, pool, mailbox, quiet)
	require.NoError(t, err)
	srv := httptest.NewServer(a.Router)
	defer srv.Close()

	post := func(path, body string, headers ...string) *http.Response {
		req, _ := http.NewRequest("POST", srv.URL+"/api/v1"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		for i := 0; i < len(headers); i += 2 {
			req.Header.Set(headers[i], headers[i+1])
		}
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		res.Body.Close()
		return res
	}

	wrong := `{"email":"limite@test.local","password":"Mala@Clave123","selectedRole":"ADMIN"}`
	assert.Equal(t, 401, post("/auth/login", wrong).StatusCode)
	assert.Equal(t, 401, post("/auth/login", wrong).StatusCode)
	res := post("/auth/login", wrong, "X-Forwarded-For", "203.0.113.9")
	assert.Equal(t, 429, res.StatusCode, "falsear X-Forwarded-For no da un cupo nuevo")
	assert.NotEmpty(t, res.Header.Get("Retry-After"))

	forgot := `{"email":"limite@test.local"}`
	assert.Equal(t, 200, post("/auth/forgot-password", forgot).StatusCode)
	assert.Equal(t, 200, post("/auth/forgot-password", forgot).StatusCode)
	assert.Equal(t, 429, post("/auth/forgot-password", forgot).StatusCode)
	// Cada ruta tiene su propio cupo.
	assert.Equal(t, 200, post("/auth/resend-verification", forgot).StatusCode)
}

// TestLoginFailuresPerAccount: tras varios fallos, la cuenta queda bloqueada
// aunque los intentos lleguen desde IPs distintas (el límite por IP no basta
// contra una botnet), incluso con la contraseña correcta.
func TestLoginFailuresPerAccount(t *testing.T) {
	skipShort(t)
	_, _ = activeUser(t, "bloqueo@test.local", "ADMIN")
	cfg := baseCfg
	cfg.Limits.LoginFailuresPerAccount = 3
	a, err := app.Build(context.Background(), cfg, pool, mailbox, quiet)
	require.NoError(t, err)
	srv := httptest.NewServer(a.Router)
	defer srv.Close()

	login := func(password string) int {
		body := `{"email":"BLOQUEO@test.local","password":"` + password + `","selectedRole":"ADMIN"}`
		res, err := http.Post(srv.URL+"/api/v1/auth/login", "application/json", strings.NewReader(body))
		require.NoError(t, err)
		res.Body.Close()
		return res.StatusCode
	}
	for range 3 {
		assert.Equal(t, 401, login("Mala@Clave123"))
	}
	assert.Equal(t, 429, login(defaultPass), "bloqueada aun con la contraseña correcta")

	other, err := http.Post(srv.URL+"/api/v1/auth/login", "application/json",
		strings.NewReader(`{"email":"otra.cuenta@test.local","password":"Mala@Clave123","selectedRole":"ADMIN"}`))
	require.NoError(t, err)
	other.Body.Close()
	assert.Equal(t, 401, other.StatusCode, "otras cuentas siguen intentando")
}

// TestAPILimitAndCaptchaConfig: el límite general por IP cuenta todas las
// rutas (las sondas no), el login publica el proveedor de captcha y el pool
// aplica el tope por consulta.
func TestAPILimitAndCaptchaConfig(t *testing.T) {
	skipShort(t)
	cfg := baseCfg
	cfg.Limits.APIPerMinute = 3
	a, err := app.Build(context.Background(), cfg, pool, mailbox, quiet)
	require.NoError(t, err)
	srv := httptest.NewServer(a.Router)
	defer srv.Close()

	get := func(path string) *http.Response {
		res, err := http.Get(srv.URL + path)
		require.NoError(t, err)
		res.Body.Close()
		return res
	}
	assert.Equal(t, 200, get("/api/v1/auth/captcha").StatusCode)
	assert.Equal(t, 200, get("/api/v1/auth/login-roles").StatusCode)
	assert.Equal(t, 200, get("/api/v1/company/public").StatusCode)
	res := get("/api/v1/auth/captcha")
	assert.Equal(t, 429, res.StatusCode, "la cuarta petición de la misma IP, en otra ruta, ya no pasa")
	assert.NotEmpty(t, res.Header.Get("Retry-After"))
	assert.Equal(t, 200, get("/health").StatusCode, "las sondas no cuentan")

	// Sin proveedor, el panel sabe que no debe mostrar captcha.
	s, b := call("GET", "/auth/captcha", "", nil)
	assert.Equal(t, 200, s)
	assert.Equal(t, "none", b["provider"])
	assert.NotContains(t, b, "siteKey")

	var timeout string
	require.NoError(t, pool.QueryRow(context.Background(), "SHOW statement_timeout").Scan(&timeout))
	assert.Equal(t, "10s", timeout)
}
