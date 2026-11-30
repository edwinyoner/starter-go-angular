// Punto de entrada de la API.
//
// Responsabilidad única: leer la configuración, crear las dependencias
// (logger, base de datos), conectar los módulos y arrancar/detener el servidor.
// Ninguna regla de negocio vive aquí.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/app"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/config"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/database"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/logger"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/server"
)

func main() {
	// "api healthcheck" lo usa el HEALTHCHECK de Docker. La imagen es distroless
	// (sin shell, curl ni wget), así que el propio binario hace la consulta.
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}

	// run devuelve error en lugar de llamar a os.Exit en varios lugares: así los
	// defer (cerrar la base, etc.) siempre se ejecutan antes de salir.
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	log := logger.New(cfg.App.Env, cfg.Log.Level)
	slog.SetDefault(log)

	// El contexto se cancela con Ctrl+C (SIGINT) o con SIGTERM (lo que envían
	// Docker y Kubernetes al detener un contenedor).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cfg.Database.MigrateOnStartup {
		if err := database.MigrateUp(cfg.Database.URL, log); err != nil {
			return err
		}
	}

	db, err := database.Connect(ctx, cfg.Database, log)
	if err != nil {
		return err
	}
	defer db.Close()

	// Armado de la aplicación (dependencias, módulos y rutas). Vive en
	// internal/app para que las pruebas de integración usen exactamente lo mismo.
	sender, err := app.NewSender(cfg.Mail, log)
	if err != nil {
		return err
	}
	application, err := app.Build(ctx, cfg, db, sender, log)
	if err != nil {
		return err
	}
	application.RunBackground(ctx)
	router := application.Router
	srv := server.NewHTTPServer(cfg.HTTP, router)

	// El servidor corre en otra goroutine para que esta pueda esperar la señal
	// de apagado.
	serverErr := make(chan error, 1)
	go func() {
		log.Info("API escuchando", "app", cfg.App.Name, "env", cfg.App.Env, "port", cfg.HTTP.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
		close(serverErr)
	}()

	select {
	case err := <-serverErr:
		if err != nil {
			return fmt.Errorf("servidor HTTP: %w", err)
		}
	case <-ctx.Done():
	}

	// Apagado ordenado: deja de aceptar conexiones nuevas y espera a que las
	// peticiones en curso terminen (hasta HTTP_SHUTDOWN_TIMEOUT).
	log.Info("apagando la API")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.HTTP.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("apagado del servidor: %w", err)
	}
	// Los correos en segundo plano terminan antes de salir.
	application.Mailer.Wait(shutdownCtx)
	log.Info("API detenida")
	return nil
}

// healthcheck consulta /health en el puerto local y devuelve 0 si responde 200.
// Usa solo /health (proceso vivo) y no /ready: un corte de PostgreSQL no debe
// marcar la API como caída y provocar reinicios en bucle.
func healthcheck() int {
	port := os.Getenv("HTTP_PORT")
	if port == "" {
		port = "8080"
	}
	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + port + "/health")
	if err != nil {
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
