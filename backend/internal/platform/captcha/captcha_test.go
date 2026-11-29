package captcha

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTurnstile(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		assert.Equal(t, "secreto", r.PostForm.Get("secret"))
		switch r.PostForm.Get("response") {
		case "ok":
			io.WriteString(w, `{"success":true,"action":"login","hostname":"panel.cliente.com"}`)
		case "otro-sitio":
			io.WriteString(w, `{"success":true,"action":"login","hostname":"sitio-ajeno.com"}`)
		case "prueba":
			io.WriteString(w, `{"success":true,"hostname":"example.com","metadata":{"result_with_testing_key":true}}`)
		case "otra-accion":
			io.WriteString(w, `{"success":true,"action":"signup","hostname":"panel.cliente.com"}`)
		case "clave-mala":
			io.WriteString(w, `{"success":false,"error-codes":["invalid-input-secret"]}`)
		case "caido":
			w.WriteHeader(http.StatusBadGateway)
		default:
			io.WriteString(w, `{"success":false,"error-codes":["invalid-input-response"]}`)
		}
	}))
	defer srv.Close()
	v := &turnstile{secret: "secreto", endpoint: srv.URL, client: srv.Client(), hostnames: map[string]bool{"panel.cliente.com": true}}
	ctx := context.Background()

	assert.NoError(t, v.Verify(ctx, "ok", "login", "1.2.3.4"))
	assert.ErrorIs(t, v.Verify(ctx, "otro-sitio", "login", ""), ErrInvalid, "token resuelto en otro dominio")
	assert.ErrorIs(t, v.Verify(ctx, "prueba", "login", ""), ErrUnavailable, "clave de prueba en producción")
	dev := *v
	dev.allowTest = true
	assert.NoError(t, dev.Verify(ctx, "prueba", "login", ""), "clave de prueba fuera de producción")
	assert.ErrorIs(t, v.Verify(ctx, "falso", "login", ""), ErrInvalid)
	assert.ErrorIs(t, v.Verify(ctx, "otra-accion", "login", ""), ErrInvalid, "token de otra acción")
	assert.ErrorIs(t, v.Verify(ctx, "clave-mala", "login", ""), ErrUnavailable, "clave secreta mal configurada")
	assert.ErrorIs(t, v.Verify(ctx, "caido", "login", ""), ErrUnavailable)
}

func TestRecaptcha(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/projects/mi-proyecto/assessments", r.URL.Path)
		if r.URL.Query().Get("key") != "api-key" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		var in struct{ Event map[string]string }
		require.NoError(t, json.NewDecoder(r.Body).Decode(&in))
		assert.Equal(t, "sitio", in.Event["siteKey"])
		assert.Equal(t, "login", in.Event["expectedAction"])
		switch in.Event["token"] {
		case "persona":
			io.WriteString(w, `{"tokenProperties":{"valid":true,"action":"login","hostname":"panel.cliente.com"},"riskAnalysis":{"score":0.9}}`)
		case "bot":
			io.WriteString(w, `{"tokenProperties":{"valid":true,"action":"login","hostname":"panel.cliente.com"},"riskAnalysis":{"score":0.1}}`)
		case "otro-sitio":
			io.WriteString(w, `{"tokenProperties":{"valid":true,"action":"login","hostname":"sitio-ajeno.com"},"riskAnalysis":{"score":0.9}}`)
		case "otra-accion":
			io.WriteString(w, `{"tokenProperties":{"valid":true,"action":"signup","hostname":"panel.cliente.com"},"riskAnalysis":{"score":0.9}}`)
		default:
			io.WriteString(w, `{"tokenProperties":{"valid":false,"invalidReason":"MALFORMED"}}`)
		}
	}))
	defer srv.Close()
	v := &recaptcha{apiKey: "api-key", project: "mi-proyecto", siteKey: "sitio", minScore: 0.5, hostnames: map[string]bool{"panel.cliente.com": true},
		endpoint: srv.URL + "/v1/projects/%s/assessments", client: srv.Client()}
	ctx := context.Background()

	assert.NoError(t, v.Verify(ctx, "persona", "login", ""))
	assert.ErrorIs(t, v.Verify(ctx, "bot", "login", ""), ErrInvalid, "puntaje bajo")
	assert.ErrorIs(t, v.Verify(ctx, "otro-sitio", "login", ""), ErrInvalid, "token de otro dominio")
	assert.ErrorIs(t, v.Verify(ctx, "otra-accion", "login", ""), ErrInvalid)
	assert.ErrorIs(t, v.Verify(ctx, "falso", "login", ""), ErrInvalid)

	bad := *v
	bad.apiKey = "otra"
	err := bad.Verify(ctx, "persona", "login", "")
	assert.ErrorIs(t, err, ErrUnavailable, "API key rechazada")
	assert.NotContains(t, err.Error(), "otra", "el error no expone la API key")
}

type fakeVerifier struct{ err error }

func (f fakeVerifier) Verify(context.Context, string, string, string) error { return f.err }

func TestMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	run := func(v Verifier, token string) (int, string) {
		r := gin.New()
		r.POST("/login", Middleware(v, "login", log), func(c *gin.Context) { c.Status(http.StatusOK) })
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/login", nil)
		if token != "" {
			req.Header.Set(Header, token)
		}
		r.ServeHTTP(w, req)
		var body struct{ Code string }
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		return w.Code, body.Code
	}

	code, _ := run(nil, "")
	assert.Equal(t, 200, code, "proveedor none: no exige nada")

	code, _ = run(fakeVerifier{}, "t")
	assert.Equal(t, 200, code)

	code, c := run(fakeVerifier{}, "")
	assert.Equal(t, 403, code, "sin token se rechaza sin llamar al proveedor")
	assert.Equal(t, "CAPTCHA_FAILED", c)

	code, c = run(fakeVerifier{err: ErrInvalid}, "t")
	assert.Equal(t, 403, code)
	assert.Equal(t, "CAPTCHA_FAILED", c)

	code, c = run(fakeVerifier{err: ErrUnavailable}, "t")
	assert.Equal(t, 503, code, "proveedor caído: se rechaza igual")
	assert.Equal(t, "CAPTCHA_UNAVAILABLE", c)
}
