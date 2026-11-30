// Package server arma el router de Gin y el servidor HTTP.
package server

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/audit"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/config"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/httpx"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/middleware"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/ratelimit"
)

// APIPrefix es el prefijo versionado de todas las rutas de negocio. Versionar
// desde el inicio permite publicar una v2 sin romper clientes existentes.
const APIPrefix = "/api/v1"

// Module es lo que cada módulo de negocio (auth, users, roles...) implementa
// para registrar sus rutas. Así main.go no conoce los detalles de cada uno.
type Module interface {
	RegisterRoutes(api *gin.RouterGroup)
}

// NewRouter crea el engine de Gin con los middleware transversales, las rutas
// de salud y las rutas de cada módulo bajo /api/v1.
func NewRouter(cfg config.Config, log *slog.Logger, db *pgxpool.Pool, modules ...Module) *gin.Engine {
	if cfg.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}
	httpx.SetupValidator()

	// gin.New() y no gin.Default(): Default agrega su propio logger y recovery
	// en texto plano; aquí se usan los nuestros con slog y formato JSON uniforme.
	r := gin.New()
	r.HandleMethodNotAllowed = true
	// Proxies de confianza (TRUSTED_PROXIES). Por defecto ninguno: ClientIP()
	// usa la IP de la conexión y no un X-Forwarded-For que el cliente podría
	// falsear. Detrás de nginx o un balanceador hay que declararlo; si no,
	// todos los clientes comparten la IP del proxy y los límites de intentos
	// por IP se vuelven globales. La configuración ya validó los valores.
	if err := r.SetTrustedProxies(trustedOrNone(cfg.HTTP.TrustedProxies)); err != nil {
		log.Error("TRUSTED_PROXIES inválido: no se confía en ningún proxy", "error", err)
		_ = r.SetTrustedProxies(nil)
	}

	r.Use(
		middleware.RequestID(),
		middleware.Recovery(log),
		middleware.Logger(log),
		middleware.SecurityHeaders(),
		middleware.BodyLimit(),
		middleware.CORS(cfg.HTTP.CORSOrigins),
		// IP y navegador para la auditoría (después de resolver los proxies).
		audit.Middleware(),
	)
	// Límite general por IP (RATE_LIMIT_API_PER_MINUTE). Va después de CORS:
	// así un 429 también lleva las cabeceras CORS y el panel puede leerlo.
	if cfg.Limits.APIPerMinute > 0 {
		r.Use(ratelimit.New(cfg.Limits.APIPerMinute, time.Minute).MiddlewareByIP())
	}
	r.NoRoute(httpx.NoRoute)
	r.NoMethod(httpx.NoMethod)

	registerHealth(r, db)

	api := r.Group(APIPrefix)
	for _, m := range modules {
		m.RegisterRoutes(api)
	}
	return r
}

// registerHealth expone dos sondas, como esperan Docker y Kubernetes:
//   - /health (liveness): el proceso está vivo. No toca la base, para que un
//     corte de PostgreSQL no haga reiniciar la API en bucle.
//   - /ready (readiness): la API puede atender tráfico (la base responde).
func registerHealth(r *gin.Engine, db *pgxpool.Pool) {
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "UP"})
	})
	r.GET("/ready", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "DOWN", "database": "DOWN"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "UP", "database": "UP"})
	})
}

// NewHTTPServer configura timeouts explícitos. Por qué: el http.Server por
// defecto no tiene timeouts, y un cliente lento podría retener conexiones
// indefinidamente (ataque slowloris).
func NewHTTPServer(cfg config.HTTPConfig, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           handler,
		ReadTimeout:       cfg.ReadTimeout,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20, // 1 MB
	}
}

// trustedOrNone: Gin interpreta nil como "ningún proxy de confianza".
func trustedOrNone(proxies []string) []string {
	if len(proxies) == 0 {
		return nil
	}
	return proxies
}
