// Package captcha comprueba que quien inicia sesión es una persona y no un bot.
//
// El proveedor se elige por proyecto con CAPTCHA_PROVIDER, sin tocar código:
//   - turnstile: Cloudflare Turnstile (gratis y sin límite de uso).
//   - recaptcha: reCAPTCHA de Google Cloud (v3 con puntaje, API Enterprise).
//   - none: sin captcha (desarrollo y pruebas).
//
// Ambos son invisibles casi siempre: el panel obtiene un token del proveedor
// y lo manda en la cabecera X-Captcha-Token; la API lo valida con el
// proveedor ANTES de comprobar la contraseña. Así un bot sin token válido no
// llega a gastar CPU en bcrypt.
package captcha

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/config"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/httpx"
)

// Header es la cabecera donde el panel envía el token del proveedor.
const Header = "X-Captcha-Token"

// Los tokens de ambos proveedores miden menos de 2 KB; uno más largo es basura.
const maxTokenLen = 4096

var (
	// ErrInvalid: el token falta, es falso, ya se usó, venció, es de otra
	// acción o (reCAPTCHA) el puntaje es de bot.
	ErrInvalid = errors.New("captcha inválido")
	// ErrUnavailable: no se pudo consultar al proveedor (caída, red o clave mal
	// configurada). Se rechaza el login igual: aceptar sin verificar dejaría
	// pasar a los bots justo cuando alguien tumba la verificación.
	ErrUnavailable = errors.New("proveedor de captcha no disponible")
)

// Verifier valida un token para una acción (p. ej. "login").
type Verifier interface {
	Verify(ctx context.Context, token, action, remoteIP string) error
}

// New devuelve el verificador del proveedor configurado, o nil si es "none".
func New(cfg config.CaptchaConfig) Verifier {
	client := &http.Client{Timeout: 10 * time.Second}
	hosts := make(map[string]bool, len(cfg.Hostnames))
	for _, h := range cfg.Hostnames {
		hosts[strings.ToLower(h)] = true
	}
	switch cfg.Provider {
	case config.CaptchaTurnstile:
		return &turnstile{secret: cfg.SecretKey, endpoint: turnstileURL, client: client, hostnames: hosts, allowTest: cfg.AllowTestKeys}
	case config.CaptchaRecaptcha:
		return &recaptcha{apiKey: cfg.SecretKey, project: cfg.ProjectID, siteKey: cfg.SiteKey,
			minScore: cfg.MinScore, hostnames: hosts, endpoint: recaptchaURL, client: client}
	default:
		return nil
	}
}

// Middleware exige un token válido para la acción. Con v == nil (proveedor
// "none") no hace nada.
func Middleware(v Verifier, action string, log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		if v == nil {
			c.Next()
			return
		}
		token := c.GetHeader(Header)
		err := ErrInvalid
		if token != "" && len(token) <= maxTokenLen {
			err = v.Verify(c.Request.Context(), token, action, c.ClientIP())
		}
		switch {
		case err == nil:
			c.Next()
		case errors.Is(err, ErrInvalid):
			httpx.Fail(c, httpx.Forbidden("No pudimos confirmar que eres una persona. Vuelve a intentarlo.").WithCode("CAPTCHA_FAILED"))
		default:
			// Nunca se registra el token; sí la causa, para detectar una clave mal puesta.
			log.ErrorContext(c.Request.Context(), "captcha: no se pudo verificar", "error", err)
			httpx.Fail(c, httpx.ServiceUnavailable("No pudimos verificar el inicio de sesión en este momento. Vuelve a intentarlo en unos minutos.").WithCode("CAPTCHA_UNAVAILABLE"))
		}
	}
}

// PublicConfig es lo que el panel necesita para mostrar el captcha. La
// clave del sitio es pública por diseño (va en el navegador); la secreta, nunca.
type PublicConfig struct {
	Provider string `json:"provider"`
	SiteKey  string `json:"siteKey,omitempty"`
}

// Module expone GET /api/v1/auth/captcha (público: lo usa el login).
type Module struct{ cfg PublicConfig }

func NewModule(cfg config.CaptchaConfig) *Module {
	if !cfg.Enabled() {
		return &Module{cfg: PublicConfig{Provider: config.CaptchaNone}}
	}
	return &Module{cfg: PublicConfig{Provider: cfg.Provider, SiteKey: cfg.SiteKey}}
}

func (m *Module) RegisterRoutes(api *gin.RouterGroup) {
	api.GET("/auth/captcha", func(c *gin.Context) { c.JSON(http.StatusOK, m.cfg) })
}
