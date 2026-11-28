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

	"github.com/edwinyoner/starter-go-angular/backend/internal/account"
	"github.com/edwinyoner/starter-go-angular/backend/internal/auth"
	"github.com/edwinyoner/starter-go-angular/backend/internal/notify"
	"github.com/edwinyoner/starter-go-angular/backend/internal/permissions"
	"github.com/edwinyoner/starter-go-angular/backend/internal/platform/config"
	"github.com/edwinyoner/starter-go-angular/backend/internal/platform/database"
	"github.com/edwinyoner/starter-go-angular/backend/internal/platform/jwt"
	"github.com/edwinyoner/starter-go-angular/backend/internal/platform/logger"
	"github.com/edwinyoner/starter-go-angular/backend/internal/platform/mail"
	"github.com/edwinyoner/starter-go-angular/backend/internal/platform/password"
	"github.com/edwinyoner/starter-go-angular/backend/internal/platform/ratelimit"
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

	// Correo: SMTP (Mailpit en local) o "log" para trabajar sin servidor.
	var sender mail.Sender = mail.NewLog(log)
	if cfg.Mail.Driver == "smtp" {
		if sender, err = mail.NewSMTP(mail.SMTPConfig{
			Host: cfg.Mail.SMTPHost, Port: cfg.Mail.SMTPPort,
			Username: cfg.Mail.SMTPUsername, Password: cfg.Mail.SMTPPassword,
			TLS: cfg.Mail.SMTPTLS, FromAddr: cfg.Mail.From, FromName: cfg.Mail.FromName,
		}); err != nil {
			return err
		}
	}
	mailer := mail.NewDispatcher(sender, log)
	notifier := notify.New(mail.Brand{AppName: cfg.App.Name, Color: cfg.Mail.BrandColor, LogoURL: cfg.Mail.LogoURL}, mailer)

	// Límites por IP de las rutas públicas.
	loginLimit := ratelimit.New(cfg.Limits.LoginPerMinute, time.Minute).Middleware()
	emailLimit := ratelimit.New(cfg.Limits.EmailPer15Minutes, 15*time.Minute).Middleware()

	// Datos base (permisos, rol ADMIN, usuario ADMIN inicial). Va antes de abrir
	// el servidor: si falla, la API no arranca a medias.
	createdAdminID, err := seed.Run(ctx, db, cfg.Seed, hasher, log)
	if err != nil {
		return fmt.Errorf("seeder: %w", err)
	}

	// Módulo auth. Su Handler también expone Authenticate(), el middleware que
	// protege las rutas privadas de los demás módulos.
	authSvc := auth.NewService(auth.NewPostgresRepository(db), tokens, hasher, auth.Config{
		RefreshTTL:         cfg.Auth.RefreshTTL,
		RefreshRememberTTL: cfg.Auth.RefreshRememberTTL,
	}, log)
	authHandler := auth.NewHandler(authSvc, pictureURL, loginLimit)
	go authSvc.RunCleanup(ctx, time.Hour)

	// Módulo account: verificación de correo y recuperación de contraseña.
	accountSvc := account.NewService(account.NewPostgresRepository(db), notifier, authSvc, hasher, account.Config{
		FrontendURL:     cfg.App.FrontendURL,
		VerificationTTL: cfg.Account.VerificationTTL,
		ResetTTL:        cfg.Account.ResetTTL,
	}, log)
	accountHandler := account.NewHandler(accountSvc, emailLimit)
	go accountSvc.RunCleanup(ctx, time.Hour)

	// El ADMIN inicial nace sin verificar (como en auth-service): recibe su
	// enlace al crearse. Si el correo no llega, puede pedir otro desde el
	// login ("reenviar verificación").
	if createdAdminID != 0 {
		if err := accountSvc.SendVerification(ctx, createdAdminID, nil); err != nil {
			log.Error("no se pudo emitir la verificación del ADMIN inicial", "error", err)
		}
	}

	authn := authHandler.Authenticate()

	permissionsHandler := permissions.NewHandler(permissions.NewPostgresRepository(db), authn)
	rolesHandler := roles.NewHandler(roles.NewService(roles.NewPostgresRepository(db)), authn)
	// users recibe authSvc como "Sessions": así puede cerrar sesiones sin
	// depender de cómo auth maneja los tokens.
	usersHandler := users.NewHandler(users.NewService(users.Deps{
		Repo: users.NewPostgresRepository(db), Hasher: hasher, Sessions: authSvc,
		Files: files, Mailer: notifier, Verifier: accountSvc, Log: log,
	}), authn, pictureURL)

	router := server.NewRouter(cfg, log, db, authHandler, accountHandler, permissionsHandler, rolesHandler, usersHandler)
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
	// Los correos en segundo plano terminan antes de salir.
	mailer.Wait(shutdownCtx)
	log.Info("API detenida")
	return nil
}
