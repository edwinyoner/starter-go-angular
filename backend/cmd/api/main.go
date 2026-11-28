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

	"github.com/edwinyoner/starter-go-angular/backend/internal/auth"
	"github.com/edwinyoner/starter-go-angular/backend/internal/permissions"
	"github.com/edwinyoner/starter-go-angular/backend/internal/platform/config"
	"github.com/edwinyoner/starter-go-angular/backend/internal/platform/database"
	"github.com/edwinyoner/starter-go-angular/backend/internal/platform/jwt"
	"github.com/edwinyoner/starter-go-angular/backend/internal/platform/logger"
	"github.com/edwinyoner/starter-go-angular/backend/internal/platform/password"
	"github.com/edwinyoner/starter-go-angular/backend/internal/platform/server"
	"github.com/edwinyoner/starter-go-angular/backend/internal/platform/storage"
	"github.com/edwinyoner/starter-go-angular/backend/internal/roles"
	"github.com/edwinyoner/starter-go-angular/backend/internal/seed"
	"github.com/edwinyoner/starter-go-angular/backend/internal/users"
)

func main() {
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

	// Dependencias compartidas.
	hasher, err := password.NewHasher(cfg.Auth.BcryptCost)
	if err != nil {
		return err
	}
	tokens := jwt.NewManager(cfg.Auth.JWTSecret, cfg.Auth.JWTIssuer, cfg.Auth.AccessTTL)
	files, err := storage.NewLocal(cfg.Storage.Dir, cfg.Storage.PublicBaseURL)
	if err != nil {
		return err
	}
	// pictureURL convierte la foto guardada (clave) en su URL pública. Una URL
	// externa antigua se devuelve tal cual.
	pictureURL := func(key *string) *string {
		if key == nil || *key == "" {
			return nil
		}
		if !storage.IsKey(*key) {
			return key
		}
		u := files.URL(*key)
		return &u
	}

	// Datos base (permisos, rol ADMIN, usuario ADMIN inicial). Va antes de abrir
	// el servidor: si falla, la API no arranca a medias.
	if err := seed.Run(ctx, db, cfg.Seed, hasher, log); err != nil {
		return fmt.Errorf("seeder: %w", err)
	}

	// Módulo auth. Su Handler también expone Authenticate(), el middleware que
	// protege las rutas privadas de los demás módulos.
	authSvc := auth.NewService(auth.NewPostgresRepository(db), tokens, hasher, auth.Config{
		RefreshTTL:         cfg.Auth.RefreshTTL,
		RefreshRememberTTL: cfg.Auth.RefreshRememberTTL,
	}, log)
	authHandler := auth.NewHandler(authSvc, pictureURL)
	go authSvc.RunCleanup(ctx, time.Hour)

	authn := authHandler.Authenticate()

	permissionsHandler := permissions.NewHandler(permissions.NewPostgresRepository(db), authn)
	rolesHandler := roles.NewHandler(roles.NewService(roles.NewPostgresRepository(db)), authn)
	// users recibe authSvc como "Sessions": así puede cerrar sesiones sin
	// depender de cómo auth maneja los tokens.
	usersHandler := users.NewHandler(users.NewService(users.NewPostgresRepository(db), hasher, authSvc, files, log), authn, pictureURL)

	router := server.NewRouter(cfg, log, db, authHandler, permissionsHandler, rolesHandler, usersHandler)
	files.Mount(router) // GET /uploads/... sirve las fotos de perfil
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
	log.Info("API detenida")
	return nil
}
