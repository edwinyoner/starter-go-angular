// Package app arma la aplicación completa: crea las dependencias, conecta los
// módulos y devuelve el router listo para servir.
//
// Por qué vive aquí y no en main.go: las pruebas de integración necesitan la
// MISMA aplicación que corre en producción (mismas rutas, middleware y
// reglas). Si el cableado estuviera solo en main.go, las pruebas tendrían que
// copiarlo y, con el tiempo, probarían algo distinto de lo que se despliega.
package app

import (
	"context"
	"fmt"
	"log/slog"
	"runtime"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/account"
	auditlog "github.com/edwinyoner/starter-go-angular-classic/backend/internal/audit"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/auth"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/company"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/notify"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/permissions"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/authz"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/captcha"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/config"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/jwt"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/mail"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/password"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/ratelimit"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/server"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/storage"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/roles"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/seed"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/users"
)

// App es la aplicación armada.
type App struct {
	Router *gin.Engine
	Mailer *mail.Dispatcher // Wait() al apagar: termina los correos en curso

	auth    *auth.Service
	account *account.Service
}

// NewSender elige el envío de correo según la configuración: SMTP (Mailpit en
// local) o "log" para trabajar sin servidor de correo.
func NewSender(cfg config.MailConfig, log *slog.Logger) (mail.Sender, error) {
	if cfg.Driver != "smtp" {
		return mail.NewLog(log), nil
	}
	return mail.NewSMTP(mail.SMTPConfig{
		Host: cfg.SMTPHost, Port: cfg.SMTPPort,
		Username: cfg.SMTPUsername, Password: cfg.SMTPPassword,
		TLS: cfg.SMTPTLS, FromAddr: cfg.From, FromName: cfg.FromName,
	})
}

// Build crea todo sobre una base ya migrada. sender se recibe como parámetro
// para que las pruebas usen uno falso que guarda los correos en memoria.
func Build(ctx context.Context, cfg config.Config, db *pgxpool.Pool, sender mail.Sender, log *slog.Logger) (*App, error) {
	// Dependencias compartidas.
	hasher, err := password.NewHasher(cfg.Auth.BcryptCost)
	if err != nil {
		return nil, err
	}
	tokens := jwt.NewManager(cfg.Auth.JWTSecret, cfg.Auth.JWTIssuer, cfg.Auth.AccessTTL)
	files, err := storage.NewLocal(cfg.Storage.Dir, cfg.Storage.PublicBaseURL)
	if err != nil {
		return nil, err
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

	mailer := mail.NewDispatcher(sender, log)
	// Los correos toman el nombre y el logo de la empresa (módulo company); el
	// color y el respaldo salen del entorno.
	envBrand := mail.Brand{AppName: cfg.App.Name, Color: cfg.Mail.BrandColor, LogoURL: cfg.Mail.LogoURL}
	companySvc := company.NewService(company.NewPostgresRepository(db), files, envBrand, log)
	notifier := notify.New(companySvc, mailer)

	// Límites por IP de las rutas públicas.
	loginLimit := ratelimit.New(cfg.Limits.LoginPerMinute, time.Minute).Middleware()
	emailLimit := ratelimit.New(cfg.Limits.EmailPer15Minutes, 15*time.Minute).Middleware()

	// Datos base (permisos, rol ADMIN, usuario ADMIN inicial). Va antes de abrir
	// el servidor: si falla, la API no arranca a medias.
	createdAdminID, err := seed.Run(ctx, db, cfg.Seed, hasher, log)
	if err != nil {
		return nil, fmt.Errorf("seeder: %w", err)
	}

	// Módulo auth. Su Handler también expone Authenticate(), el middleware que
	// protege las rutas privadas de los demás módulos.
	authSvc := auth.NewService(auth.NewPostgresRepository(db), tokens, hasher, auth.Config{
		RefreshTTL:         cfg.Auth.RefreshTTL,
		RefreshRememberTTL: cfg.Auth.RefreshRememberTTL,
	}, log)
	// Defensas del login, en este orden (de la más barata a la más cara):
	//   1. límite por IP;
	//   2. captcha (un bot sin token no llega a gastar CPU en bcrypt);
	//   3. tope de logins simultáneos (bcrypt no puede ocupar toda la CPU).
	// El bloqueo por cuenta (loginFailures) lo aplica el handler.
	loginMax := cfg.Limits.LoginMaxConcurrent
	if loginMax <= 0 {
		loginMax = 2 * runtime.NumCPU()
	}
	loginGuards := []gin.HandlerFunc{
		loginLimit,
		captcha.Middleware(captcha.New(cfg.Captcha), "login", log),
		ratelimit.Concurrency(loginMax, 2*time.Second),
	}
	loginFailures := ratelimit.NewFailures(cfg.Limits.LoginFailuresPerAccount, 15*time.Minute)
	authHandler := auth.NewHandler(authSvc, pictureURL, loginGuards, loginFailures)

	// Módulo account: verificación de correo y recuperación de contraseña.
	accountSvc := account.NewService(account.NewPostgresRepository(db), notifier, authSvc, hasher, account.Config{
		FrontendURL:     cfg.App.FrontendURL,
		VerificationTTL: cfg.Account.VerificationTTL,
		ResetTTL:        cfg.Account.ResetTTL,
	}, log)
	accountHandler := account.NewHandler(accountSvc, emailLimit)

	// El ADMIN inicial nace sin verificar (como en auth-service). Recibe el
	// mismo correo de bienvenida que "Enviar credenciales": su contraseña
	// (ADMIN_PASSWORD) y el enlace para verificar y activar la cuenta, así
	// puede entrar sin abrir el .env.
	//
	// Si el correo falla, la API arranca igual: la contraseña sigue siendo la
	// de ADMIN_PASSWORD y desde el login se puede pedir otro enlace
	// ("reenviar verificación"). Nunca se registra la contraseña en el log.
	if createdAdminID != 0 {
		sendAdminWelcome(ctx, accountSvc, notifier, cfg, createdAdminID, log)
	}

	authn := authHandler.Authenticate()
	permissionsHandler := permissions.NewHandler(permissions.NewPostgresRepository(db), authn)
	rolesHandler := roles.NewHandler(roles.NewService(roles.NewPostgresRepository(db)), authn)
	// users recibe authSvc como "Sessions" y accountSvc como "Verifier": así
	// cierra sesiones y emite enlaces sin depender de cómo lo hacen.
	usersHandler := users.NewHandler(users.NewService(users.Deps{
		Repo: users.NewPostgresRepository(db), Hasher: hasher, Sessions: authSvc,
		Files: files, Mailer: notifier, Verifier: accountSvc, Log: log,
	}), authn, pictureURL)

	companyHandler := company.NewHandler(companySvc, authn)
	auditHandler := auditlog.NewHandler(auditlog.NewPostgresRepository(db), authn)

	router := server.NewRouter(cfg, log, db, authHandler, captcha.NewModule(cfg.Captcha), accountHandler, permissionsHandler, rolesHandler, usersHandler, companyHandler, auditHandler)
	files.Mount(router) // GET /uploads/... sirve las fotos de perfil y el logo

	return &App{Router: router, Mailer: mailer, auth: authSvc, account: accountSvc}, nil
}

// RunBackground inicia las tareas periódicas (limpieza de tokens vencidos).
// Terminan cuando se cancela ctx.
func (a *App) RunBackground(ctx context.Context) {
	go a.auth.RunCleanup(ctx, time.Hour)
	go a.account.RunCleanup(ctx, time.Hour)
}

// sendAdminWelcome envía al ADMIN recién sembrado su contraseña y el enlace de
// verificación. Espera el envío (máximo 30 s) para registrar si falló.
func sendAdminWelcome(ctx context.Context, accountSvc *account.Service, notifier *notify.Notifier, cfg config.Config, adminID int64, log *slog.Logger) {
	link, err := accountSvc.IssueVerificationLink(ctx, adminID, nil)
	if err != nil {
		log.Error("no se pudo emitir la verificación del ADMIN inicial", "error", err)
		return
	}
	sendCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	to := notify.Recipient{
		UserID: adminID,
		Email:  cfg.Seed.AdminEmail,
		Name:   strings.TrimSpace(cfg.Seed.AdminFirstName + " " + cfg.Seed.AdminLastName),
	}
	if err := notifier.WelcomeWithCredentials(sendCtx, to, cfg.Seed.AdminPassword, []string{authz.AdminRole}, link, cfg.Account.VerificationTTL); err != nil {
		log.Error("no se pudo enviar el correo de bienvenida del ADMIN inicial", "error", err)
		return
	}
	log.Info("correo de bienvenida enviado al ADMIN inicial", "user_id", adminID)
}
