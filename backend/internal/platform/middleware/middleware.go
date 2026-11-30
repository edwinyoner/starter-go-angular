// Package middleware contiene los middleware HTTP transversales de la API.
//
// Orden recomendado (ver server.NewRouter):
//
//	RequestID -> Recovery -> Logger -> SecurityHeaders -> CORS -> rutas
//
// RequestID va primero para que todo lo demás (incluido un panic) quede
// asociado a un id que el cliente también recibe en la cabecera X-Request-ID.
package middleware

import (
	"log/slog"
	"net/http"
	"regexp"
	"runtime/debug"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/httpx"
)

// HeaderRequestID es la cabecera estándar de facto para correlacionar peticiones.
const HeaderRequestID = "X-Request-ID"

// Solo se acepta un id entrante con caracteres seguros y longitud acotada:
// así un cliente no puede inyectar saltos de línea o textos enormes en los logs.
var validRequestID = regexp.MustCompile(`^[A-Za-z0-9\-_.]{8,64}$`)

// RequestID reutiliza el id que manda un proxy o el frontend, o genera uno nuevo.
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader(HeaderRequestID)
		if !validRequestID.MatchString(id) {
			id = uuid.NewString()
		}
		c.Set(httpx.RequestIDKey, id)
		c.Header(HeaderRequestID, id)
		c.Next()
	}
}

// Recovery captura cualquier panic, lo registra con su traza y responde 500 con
// el formato uniforme. Sin esto, un panic cerraría la conexión sin respuesta.
func Recovery(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				log.Error("panic recuperado",
					"request_id", c.GetString(httpx.RequestIDKey),
					"method", c.Request.Method,
					"path", c.FullPath(),
					"panic", r,
					"stack", string(debug.Stack()))
				httpx.Fail(c, httpx.Internal(nil))
			}
		}()
		c.Next()
	}
}

// Logger registra una línea por petición.
//
// Se registra la ruta sin query string a propósito: enlaces de verificación de
// correo o recuperación de contraseña llevan tokens en la query, y los tokens
// nunca deben quedar en los logs.
func Logger(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		status := c.Writer.Status()
		attrs := []any{
			"request_id", c.GetString(httpx.RequestIDKey),
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", status,
			"latency_ms", time.Since(start).Milliseconds(),
			"client_ip", c.ClientIP(),
		}
		switch {
		case status >= http.StatusInternalServerError:
			log.Error("petición", attrs...)
		case status >= http.StatusBadRequest:
			log.Warn("petición", attrs...)
		default:
			log.Info("petición", attrs...)
		}
	}
}

// MaxJSONBody es el tope de una petición que no sea de subida de archivos.
// Los formularios del panel pesan unos pocos KB; sin tope, alguien podría
// mandar cientos de MB y agotar la memoria del servidor.
const MaxJSONBody = 1 << 20 // 1 MB

// BodyLimit corta las peticiones más grandes que MaxJSONBody. Las subidas
// (multipart) se dejan pasar: cada handler de archivos aplica su propio tope
// (foto y logo: 2 MB), y uno global más chico las rompería.
func BodyLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Body != nil && !strings.HasPrefix(c.ContentType(), "multipart/form-data") {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, MaxJSONBody)
		}
		c.Next()
	}
}

// SecurityHeaders agrega cabeceras básicas de endurecimiento. La API solo
// devuelve JSON, así que se puede ser estricto.
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		// HSTS: el navegador solo usará HTTPS con la API durante un año. Se
		// ignora si la petición llegó por HTTP (como en desarrollo local).
		h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		c.Next()
	}
}

// CORS permite que el panel Angular (otro origen en desarrollo, p. ej.
// localhost:4200) llame a la API. Solo se aceptan los orígenes configurados en
// CORS_ALLOWED_ORIGINS; nunca "*", porque la API usa la cabecera Authorization.
func CORS(origins []string) gin.HandlerFunc {
	return cors.New(cors.Config{
		AllowOrigins: origins,
		AllowMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		// X-Captcha-Token: token del captcha en el login (paquete captcha).
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization", HeaderRequestID, "X-Captcha-Token"},
		ExposeHeaders:    []string{HeaderRequestID},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	})
}
