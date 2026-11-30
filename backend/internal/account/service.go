package account

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/apperr"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/audit"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/mail"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/password"
)

// Mailer son los correos que envía este módulo (implementado por notify).
type Mailer interface {
	Verification(to mail.Recipient, link string, ttl time.Duration)
	PasswordReset(to mail.Recipient, link string, ttl time.Duration)
	EmailVerified(to mail.Recipient, loginURL string)
	PasswordChanged(to mail.Recipient, at time.Time)
}

// Sessions cierra las sesiones de un usuario (implementado por auth).
type Sessions interface {
	RevokeAllSessions(ctx context.Context, userID int64) error
}

// Hasher genera el hash de la contraseña nueva (implementado por platform/password).
type Hasher interface {
	Hash(plain string) (string, error)
}

// Config son los parámetros del módulo.
type Config struct {
	FrontendURL     string        // los enlaces apuntan al panel, que llama a la API
	VerificationTTL time.Duration // 24 h, como auth-service
	ResetTTL        time.Duration // 1 h, como auth-service
}

type Service struct {
	repo     Repository
	mailer   Mailer
	sessions Sessions
	hasher   Hasher
	cfg      Config
	log      *slog.Logger
	now      func() time.Time
}

func NewService(repo Repository, mailer Mailer, sessions Sessions, hasher Hasher, cfg Config, log *slog.Logger) *Service {
	cfg.FrontendURL = strings.TrimRight(cfg.FrontendURL, "/")
	return &Service{repo: repo, mailer: mailer, sessions: sessions, hasher: hasher, cfg: cfg, log: log, now: time.Now}
}

// LoginURL es la página de inicio de sesión del panel.
func (s *Service) LoginURL() string { return s.cfg.FrontendURL + "/login" }

// VerificationTTL se expone para el texto del correo de credenciales.
func (s *Service) VerificationTTL() time.Duration { return s.cfg.VerificationTTL }

func (s *Service) link(path, raw string) string {
	return s.cfg.FrontendURL + path + "?token=" + url.QueryEscape(raw)
}

// Request es el origen de una solicitud pública (para auditoría).
type Request struct {
	IP        string
	UserAgent string
}

// --- Verificación de correo ---

// IssueVerificationLink crea un enlace de verificación nuevo para userID,
// anula los anteriores y devuelve la URL completa del panel. Lo usa users al
// reenviar credenciales (el enlace va dentro del correo de bienvenida).
func (s *Service) IssueVerificationLink(ctx context.Context, userID int64, actorID *int64) (string, error) {
	raw, err := s.issueVerification(ctx, userID, actorID)
	if err != nil {
		return "", err
	}
	return s.link("/verify-email", raw), nil
}

func (s *Service) issueVerification(ctx context.Context, userID int64, actorID *int64) (string, error) {
	var raw string
	err := s.repo.WithTx(ctx, func(tx Repository) error {
		acc, err := tx.GetAccountForUpdate(ctx, userID)
		if err != nil {
			return err
		}
		raw, err = s.issue(ctx, tx, acc, PurposeVerification, s.cfg.VerificationTTL, actorID, Request{})
		return err
	})
	return raw, err
}

// SendVerification emite el enlace y envía el correo de verificación. Lo usan
// el seeder (ADMIN inicial) y users al cambiar el correo de una cuenta.
func (s *Service) SendVerification(ctx context.Context, userID int64, actorID *int64) error {
	acc, err := s.repo.GetAccount(ctx, userID)
	if err != nil {
		return err
	}
	if acc.EmailVerified || acc.DeletedAt != nil {
		return nil
	}
	link, err := s.IssueVerificationLink(ctx, userID, actorID)
	if err != nil {
		return err
	}
	s.mailer.Verification(acc.Recipient(), link, s.cfg.VerificationTTL)
	return nil
}

// VerifyEmail consume el enlace: marca el correo como verificado y activa la
// cuenta (salvo que un administrador la haya desactivado).
//
// Todo en una transacción con la fila del token bloqueada: si el enlace se
// abre dos veces a la vez, la segunda ve el token usado y responde 409.
func (s *Service) VerifyEmail(ctx context.Context, raw string) error {
	if !validRawToken(raw) {
		return ErrLinkInvalid
	}
	var acc Account
	err := s.repo.WithTx(ctx, func(tx Repository) error {
		t, err := tx.GetTokenForUpdate(ctx, hashToken(raw), PurposeVerification)
		if errors.Is(err, errNotFound) {
			return ErrLinkInvalid
		}
		if err != nil {
			return err
		}
		if acc, err = tx.GetAccountForUpdate(ctx, t.UserID); err != nil {
			return err
		}
		if err := t.CheckVerification(acc, s.now()); err != nil {
			return err
		}
		if err := tx.MarkTokenUsed(ctx, t.ID); err != nil {
			return err
		}
		// Cualquier otro enlace pendiente de esta cuenta deja de servir.
		if err := tx.RevokePending(ctx, acc.ID, PurposeVerification); err != nil {
			return err
		}
		if err := tx.MarkEmailVerified(ctx, acc.ID); err != nil {
			return err
		}
		// Ruta pública: el actor es el dueño del enlace.
		actx := audit.WithActor(ctx, acc.ID, acc.Email, "")
		return tx.Audit(actx, audit.Entry{
			Action: "account.email_verify", Entity: "users", EntityID: &acc.ID,
			Changes: audit.Changes{}.Note("email", acc.Email),
		})
	})
	if err != nil {
		return err
	}
	s.log.InfoContext(ctx, "correo verificado", "user_id", acc.ID)
	s.mailer.EmailVerified(acc.Recipient(), s.LoginURL())
	return nil
}

// ResendVerification es pública (desde el login). Siempre responde igual,
// exista o no la cuenta, esté o no verificada: si respondiera distinto,
// serviría para averiguar qué correos están registrados. auth-service sí lo
// revelaba (404 / "ya verificado").
func (s *Service) ResendVerification(ctx context.Context, email string, r Request) error {
	acc, err := s.repo.FindByEmail(ctx, email)
	if errors.Is(err, errNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if acc.EmailVerified {
		return nil
	}
	raw, err := s.issueIfAllowed(ctx, acc, PurposeVerification, s.cfg.VerificationTTL, r)
	if err != nil || raw == "" {
		return err
	}
	s.mailer.Verification(acc.Recipient(), s.link("/verify-email", raw), s.cfg.VerificationTTL)
	return nil
}

// --- Recuperación de contraseña ---

// ForgotPassword envía el enlace para restablecer la contraseña. Igual que
// ResendVerification, la respuesta no revela si el correo existe.
func (s *Service) ForgotPassword(ctx context.Context, email string, r Request) error {
	acc, err := s.repo.FindByEmail(ctx, email)
	if errors.Is(err, errNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	raw, err := s.issueIfAllowed(ctx, acc, PurposeReset, s.cfg.ResetTTL, r)
	if err != nil || raw == "" {
		return err
	}
	s.mailer.PasswordReset(acc.Recipient(), s.link("/reset-password", raw), s.cfg.ResetTTL)
	return nil
}

// ResetPassword cambia la contraseña con el enlace del correo.
//
// Paso a paso:
//  1. Se validan las contraseñas antes de tocar el token: un error de
//     formulario no debe gastar el enlace.
//  2. bcrypt se calcula fuera de la transacción (~250 ms).
//  3. En la transacción: token bloqueado, reglas, contraseña nueva, token usado
//     y los demás enlaces de recuperación anulados.
//  4. Se cierran todas las sesiones (PASSWORD_CHANGED) y se avisa por correo.
func (s *Service) ResetPassword(ctx context.Context, raw, next, confirm string) error {
	if !validRawToken(raw) {
		return ErrLinkInvalid
	}
	if next != confirm {
		return apperr.InvalidField("confirmPassword", "Las contraseñas no coinciden")
	}
	if !password.MeetsPolicy(next) {
		return apperr.InvalidField("newPassword", "%s", password.PolicyMessage)
	}
	hash, err := s.hasher.Hash(next)
	if err != nil {
		return err
	}

	var acc Account
	err = s.repo.WithTx(ctx, func(tx Repository) error {
		t, err := tx.GetTokenForUpdate(ctx, hashToken(raw), PurposeReset)
		if errors.Is(err, errNotFound) {
			return ErrLinkInvalid
		}
		if err != nil {
			return err
		}
		if acc, err = tx.GetAccountForUpdate(ctx, t.UserID); err != nil {
			return err
		}
		if err := t.CheckReset(acc, s.now()); err != nil {
			return err
		}
		if err := tx.UpdatePassword(ctx, acc.ID, hash); err != nil {
			return err
		}
		if err := tx.MarkTokenUsed(ctx, t.ID); err != nil {
			return err
		}
		if err := tx.RevokePending(ctx, acc.ID, PurposeReset); err != nil {
			return err
		}
		actx := audit.WithActor(ctx, acc.ID, acc.Email, "")
		return tx.Audit(actx, audit.Entry{Action: "account.password_reset", Entity: "users", EntityID: &acc.ID})
	})
	if err != nil {
		return err
	}
	if err := s.sessions.RevokeAllSessions(ctx, acc.ID); err != nil {
		// No se revierte: password_changed_at ya invalida las sesiones anteriores.
		s.log.ErrorContext(ctx, "no se pudieron revocar las sesiones", "user_id", acc.ID, "error", err)
	}
	s.log.InfoContext(ctx, "contraseña restablecida por enlace", "user_id", acc.ID)
	s.mailer.PasswordChanged(acc.Recipient(), s.now())
	return nil
}

// --- Apoyo ---

// issueIfAllowed aplica el límite por hora. Si se superó, NO devuelve error
// (respondería distinto que con un correo inexistente): solo lo registra.
func (s *Service) issueIfAllowed(ctx context.Context, acc Account, p Purpose, ttl time.Duration, r Request) (string, error) {
	var raw string
	err := s.repo.WithTx(ctx, func(tx Repository) error {
		// Bloquear la cuenta serializa solicitudes simultáneas: sin esto, varias
		// a la vez pasarían el conteo antes de que ninguna se guarde.
		locked, err := tx.GetAccountForUpdate(ctx, acc.ID)
		if err != nil {
			return err
		}
		n, err := tx.CountRecent(ctx, acc.ID, p, s.now().Add(-time.Hour))
		if err != nil {
			return err
		}
		if n >= MaxRequestsPerHour {
			s.log.WarnContext(ctx, "límite de correos por hora alcanzado", "user_id", acc.ID, "purpose", string(p))
			return nil
		}
		raw, err = s.issue(ctx, tx, locked, p, ttl, nil, r)
		return err
	})
	return raw, err
}

// issue anula los enlaces pendientes del mismo tipo y guarda uno nuevo.
// Devuelve el valor en claro, que solo viaja en el correo.
func (s *Service) issue(ctx context.Context, tx Repository, acc Account, p Purpose, ttl time.Duration, actorID *int64, r Request) (string, error) {
	if acc.DeletedAt != nil {
		return "", errNotFound
	}
	raw, err := newRawToken()
	if err != nil {
		return "", err
	}
	if err := tx.RevokePending(ctx, acc.ID, p); err != nil {
		return "", err
	}
	err = tx.InsertToken(ctx, NewToken{
		Purpose: p, UserID: acc.ID, Email: acc.Email, Hash: hashToken(raw),
		ExpiresAt: s.now().Add(ttl), CreatedBy: actorID, IP: r.IP, UserAgent: r.UserAgent,
	})
	return raw, err
}

// RunCleanup borra cada cierto tiempo los enlaces vencidos hace más de 7
// días. Se conservan unos días para el conteo de solicitudes y la auditoría.
func (s *Service) RunCleanup(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			n, err := s.repo.DeleteStale(ctx, s.now().Add(-7*24*time.Hour))
			if err != nil {
				s.log.ErrorContext(ctx, "limpiando enlaces de cuenta", "error", err)
			} else if n > 0 {
				s.log.InfoContext(ctx, "enlaces de cuenta vencidos borrados", "cantidad", n)
			}
		}
	}
}
