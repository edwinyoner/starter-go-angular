package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/apperr"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/audit"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/authz"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/jwt"
)

// Interfaces declaradas donde se usan (idiomático en Go): el servicio solo
// pide lo que necesita, y en las pruebas se reemplazan por dobles.

// TokenManager emite y valida access tokens.
type TokenManager interface {
	Issue(userID int64, email string, roleID int64, roleName string) (string, error)
	Parse(token string) (jwt.Claims, error)
	AccessTTL() time.Duration
}

// PasswordChecker compara contraseñas con su hash.
type PasswordChecker interface {
	Matches(hash, plain string) bool
	SimulateCheck(plain string)
}

// Config son los parámetros del servicio.
type Config struct {
	RefreshTTL         time.Duration
	RefreshRememberTTL time.Duration
}

type Service struct {
	repo   Repository
	tokens TokenManager
	pwd    PasswordChecker
	cfg    Config
	log    *slog.Logger
	now    func() time.Time
}

func NewService(repo Repository, tokens TokenManager, pwd PasswordChecker, cfg Config, log *slog.Logger) *Service {
	return &Service{repo: repo, tokens: tokens, pwd: pwd, cfg: cfg, log: log, now: time.Now}
}

// LoginInput son los datos del formulario de login más el contexto de la petición.
type LoginInput struct {
	Email        string
	Password     string
	SelectedRole string // vacío = primer rol activo asignado
	RememberMe   bool
	UserAgent    string
	IP           string
}

// Session es el resultado de un login o refresh.
type Session struct {
	AccessToken  string
	RefreshToken string // en claro: solo viaja al cliente, en la base va su hash
	ExpiresIn    time.Duration
	Role         Role
	Account      Account
}

// Login valida credenciales y rol, y abre una sesión nueva (familia nueva de refresh).
func (s *Service) Login(ctx context.Context, in LoginInput) (Session, error) {
	acc, err := s.repo.FindAccountByEmail(ctx, in.Email)
	if errors.Is(err, ErrNotFound) {
		// Se gasta el mismo tiempo que con un usuario real (ver password.SimulateCheck).
		s.pwd.SimulateCheck(in.Password)
		return Session{}, ErrInvalidCredentials
	}
	if err != nil {
		return Session{}, err
	}
	if !s.pwd.Matches(acc.PasswordHash, in.Password) {
		return Session{}, ErrInvalidCredentials
	}
	if err := acc.EnsureCanLogin(); err != nil {
		return Session{}, err
	}

	role, err := s.resolveLoginRole(ctx, acc.ID, in.SelectedRole)
	if err != nil {
		return Session{}, err
	}

	ttl := s.cfg.RefreshTTL
	if in.RememberMe {
		ttl = s.cfg.RefreshRememberTTL
	}
	raw, hash, err := newRefreshToken()
	if err != nil {
		return Session{}, err
	}
	// El login aún no tiene sesión: el actor de la auditoría es la cuenta que
	// acaba de entrar, con el perfil que eligió. Solo se registran los
	// ingresos exitosos (decisión del proyecto: los fallidos no).
	ctx = audit.WithActor(ctx, acc.ID, acc.Email, role.Name)
	err = s.repo.WithTx(ctx, func(tx Repository) error {
		if _, err := tx.CreateRefreshToken(ctx, NewRefreshToken{
			UserID:    acc.ID,
			FamilyID:  uuid.New(),
			TokenHash: hash,
			RoleID:    role.ID,
			ExpiresAt: s.now().Add(ttl),
			UserAgent: truncate(in.UserAgent, 500),
			IP:        truncate(in.IP, 45),
		}); err != nil {
			return err
		}
		return tx.Audit(ctx, audit.Entry{
			Action: "auth.login", Entity: "users", EntityID: &acc.ID,
			Changes: audit.Changes{}.Note("remember_me", in.RememberMe),
		})
	})
	if err != nil {
		return Session{}, err
	}

	access, err := s.tokens.Issue(acc.ID, acc.Email, role.ID, role.Name)
	if err != nil {
		return Session{}, err
	}
	s.log.InfoContext(ctx, "inicio de sesión", "user_id", acc.ID, "role", role.Name)
	return Session{AccessToken: access, RefreshToken: raw, ExpiresIn: s.tokens.AccessTTL(), Role: role, Account: acc}, nil
}

// resolveLoginRole: el rol con el que se entra es obligatorio y debe estar
// asignado y activo. Antes, sin rol se usaba el primero asignado (como
// auth-service); se decidió que siempre se elija explícitamente, para que
// nadie entre con permisos que no escogió.
func (s *Service) resolveLoginRole(ctx context.Context, userID int64, selected string) (Role, error) {
	if strings.TrimSpace(selected) == "" {
		return Role{}, apperr.InvalidField("selectedRole", "Elige el perfil con el que vas a ingresar")
	}
	role, err := s.repo.FindAssignedRoleByName(ctx, userID, selected)
	if errors.Is(err, ErrNotFound) {
		return Role{}, ErrRoleNotAssigned
	}
	return role, err
}

// Refresh rota el refresh token: invalida el presentado y entrega uno nuevo de
// la misma familia, conservando el rol activo y el vencimiento original.
//
// Todo ocurre en una transacción con la fila bloqueada (FOR UPDATE), para que
// dos renovaciones simultáneas no rompan la cadena de rotación.
func (s *Service) Refresh(ctx context.Context, rawToken, userAgent, ip string) (Session, error) {
	var out Session
	// Cuando hay que revocar la familia, el error se devuelve DESPUÉS de
	// confirmar la transacción: si se devolviera dentro, el rollback desharía
	// la revocación.
	var endErr error

	err := s.repo.WithTx(ctx, func(tx Repository) error {
		tok, err := tx.FindRefreshTokenForUpdate(ctx, hashToken(rawToken))
		if errors.Is(err, ErrNotFound) {
			endErr = sessionEnded(ReasonSessionExpired)
			return nil
		}
		if err != nil {
			return err
		}

		// 1. Estado de la cuenta: da el motivo más útil para el usuario.
		acc, err := tx.FindAccountByID(ctx, tok.UserID)
		if errors.Is(err, ErrNotFound) {
			endErr = sessionEnded(ReasonAccountDeleted)
			return tx.RevokeFamily(ctx, tok.FamilyID)
		}
		if err != nil {
			return err
		}
		if reason, ok := acc.SessionEndReasonFor(tok.CreatedAt, 0); !ok {
			endErr = sessionEnded(reason)
			return tx.RevokeFamily(ctx, tok.FamilyID)
		}

		// 2. Reglas de rotación.
		replacementRevoked := false
		if tok.ReplacedByID != nil {
			if replacementRevoked, err = tx.IsRefreshTokenRevoked(ctx, *tok.ReplacedByID); err != nil {
				return err
			}
		}
		switch tok.Decide(s.now(), replacementRevoked) {
		case RefreshReject:
			endErr = sessionEnded(ReasonSessionExpired)
			return nil
		case RefreshReuseAttack:
			// No se registra el token, solo ids: los tokens nunca van a los logs.
			s.log.WarnContext(ctx, "reutilización de refresh token: se revoca la sesión completa",
				"user_id", tok.UserID, "family_id", tok.FamilyID)
			endErr = sessionEnded(ReasonSessionExpired)
			return tx.RevokeFamily(ctx, tok.FamilyID)
		}

		// 3. El rol con el que se inició sesión debe seguir asignado y activo.
		role, err := tx.FindAssignedRole(ctx, tok.UserID, tok.RoleID)
		if errors.Is(err, ErrNotFound) {
			endErr = sessionEnded(ReasonRoleRemoved)
			return tx.RevokeFamily(ctx, tok.FamilyID)
		}
		if err != nil {
			return err
		}

		// 4. Rotación.
		raw, hash, err := newRefreshToken()
		if err != nil {
			return err
		}
		newID, err := tx.CreateRefreshToken(ctx, NewRefreshToken{
			UserID:    tok.UserID,
			FamilyID:  tok.FamilyID,
			TokenHash: hash,
			RoleID:    tok.RoleID,
			ExpiresAt: tok.ExpiresAt,
			UserAgent: truncate(userAgent, 500),
			IP:        truncate(ip, 45),
		})
		if err != nil {
			return err
		}
		if err := tx.MarkRotated(ctx, tok.ID, newID); err != nil {
			return err
		}

		access, err := s.tokens.Issue(acc.ID, acc.Email, role.ID, role.Name)
		if err != nil {
			return err
		}
		out = Session{AccessToken: access, RefreshToken: raw, ExpiresIn: s.tokens.AccessTTL(), Role: role, Account: acc}
		return nil
	})
	if err != nil {
		return Session{}, err
	}
	if endErr != nil {
		return Session{}, endErr
	}
	return out, nil
}

// SwitchRoleInput es el pedido de cambiar el rol activo sin cerrar sesión.
type SwitchRoleInput struct {
	UserID       int64  // dueño de la sesión (del access token)
	RefreshToken string // la sesión actual, que se cierra
	RoleID       int64  // rol que pasa a estar activo
	UserAgent    string
	IP           string
}

// SwitchRole cambia el rol activo de la sesión: cierra la sesión actual (su
// familia de refresh) y abre otra con el rol elegido.
//
// Por qué una familia nueva y no solo cambiar el rol del refresh: así ningún
// token anterior (por ejemplo, uno copiado) puede volver a abrir la sesión
// con el rol de antes. Se conserva el vencimiento del refresh actual: cambiar
// de rol no alarga la sesión, y "Recordarme" sigue como estaba.
//
// El access token anterior sigue siendo válido hasta que vence (unos minutos,
// los tokens no se guardan en la base), pero el panel lo descarta al momento y
// solo da los permisos de un rol que el usuario tiene asignado.
func (s *Service) SwitchRole(ctx context.Context, in SwitchRoleInput) (Session, error) {
	var out Session
	var endErr error // como en Refresh: se devuelve después de confirmar la transacción

	err := s.repo.WithTx(ctx, func(tx Repository) error {
		tok, err := tx.FindRefreshTokenForUpdate(ctx, hashToken(in.RefreshToken))
		if errors.Is(err, ErrNotFound) || (err == nil && tok.UserID != in.UserID) {
			// Un refresh de otra persona no se toca: solo se rechaza.
			endErr = sessionEnded(ReasonSessionExpired)
			return nil
		}
		if err != nil {
			return err
		}
		replacementRevoked := false
		if tok.ReplacedByID != nil {
			if replacementRevoked, err = tx.IsRefreshTokenRevoked(ctx, *tok.ReplacedByID); err != nil {
				return err
			}
		}
		switch tok.Decide(s.now(), replacementRevoked) {
		case RefreshReject:
			endErr = sessionEnded(ReasonSessionExpired)
			return nil
		case RefreshReuseAttack:
			s.log.WarnContext(ctx, "reutilización de refresh token al cambiar de rol: se revoca la sesión completa",
				"user_id", tok.UserID, "family_id", tok.FamilyID)
			endErr = sessionEnded(ReasonSessionExpired)
			return tx.RevokeFamily(ctx, tok.FamilyID)
		}

		acc, err := tx.FindAccountByID(ctx, tok.UserID)
		if errors.Is(err, ErrNotFound) {
			endErr = sessionEnded(ReasonAccountDeleted)
			return tx.RevokeFamily(ctx, tok.FamilyID)
		}
		if err != nil {
			return err
		}
		if reason, ok := acc.SessionEndReasonFor(tok.CreatedAt, 0); !ok {
			endErr = sessionEnded(reason)
			return tx.RevokeFamily(ctx, tok.FamilyID)
		}

		// El rol elegido debe estar asignado y activo (mismo control que el login).
		// Este error no cierra la sesión: se sigue con el rol actual.
		role, err := tx.FindAssignedRole(ctx, acc.ID, in.RoleID)
		if errors.Is(err, ErrNotFound) {
			endErr = ErrRoleNotAssigned
			return nil
		}
		if err != nil {
			return err
		}
		if role.ID == tok.RoleID {
			endErr = apperr.InvalidField("roleId", "Ya estás usando ese perfil")
			return nil
		}
		previous := ""
		if r, err := tx.FindAssignedRole(ctx, acc.ID, tok.RoleID); err == nil {
			previous = r.Name
		}

		if err := tx.RevokeFamily(ctx, tok.FamilyID); err != nil {
			return err
		}
		raw, hash, err := newRefreshToken()
		if err != nil {
			return err
		}
		if _, err := tx.CreateRefreshToken(ctx, NewRefreshToken{
			UserID:    acc.ID,
			FamilyID:  uuid.New(),
			TokenHash: hash,
			RoleID:    role.ID,
			ExpiresAt: tok.ExpiresAt,
			UserAgent: truncate(in.UserAgent, 500),
			IP:        truncate(in.IP, 45),
		}); err != nil {
			return err
		}
		// El actor es quien cambia, con el rol que tenía al pedirlo.
		actx := audit.WithActor(ctx, acc.ID, acc.Email, previous)
		if err := tx.Audit(actx, audit.Entry{
			Action: "auth.role_switch", Entity: "users", EntityID: &acc.ID,
			Changes: audit.Changes{}.Set("active_role", previous, role.Name),
		}); err != nil {
			return err
		}

		access, err := s.tokens.Issue(acc.ID, acc.Email, role.ID, role.Name)
		if err != nil {
			return err
		}
		out = Session{AccessToken: access, RefreshToken: raw, ExpiresIn: s.tokens.AccessTTL(), Role: role, Account: acc}
		return nil
	})
	if err != nil {
		return Session{}, err
	}
	if endErr != nil {
		return Session{}, endErr
	}
	s.log.InfoContext(ctx, "cambio de rol activo", "user_id", out.Account.ID, "role", out.Role.Name)
	return out, nil
}

// Logout revoca la sesión completa (la familia del refresh presentado).
// Es idempotente: un token desconocido o ya revocado también responde éxito,
// porque el objetivo del cliente (quedar sin sesión) ya se cumple.
func (s *Service) Logout(ctx context.Context, rawToken string) error {
	return s.repo.WithTx(ctx, func(tx Repository) error {
		tok, err := tx.FindRefreshTokenForUpdate(ctx, hashToken(rawToken))
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := tx.RevokeFamily(ctx, tok.FamilyID); err != nil {
			return err
		}
		if tok.RevokedAt != nil {
			return nil // esa sesión ya había terminado: no es un cierre nuevo
		}
		// Sin access token válido no hay actor en el contexto: se toma de la
		// sesión que se cierra.
		actx := ctx
		if acc, err := tx.FindAccountByID(ctx, tok.UserID); err == nil {
			roleName := ""
			if r, err := tx.FindAssignedRole(ctx, tok.UserID, tok.RoleID); err == nil {
				roleName = r.Name
			}
			actx = audit.WithActor(ctx, acc.ID, acc.Email, roleName)
		}
		return tx.Audit(actx, audit.Entry{Action: "auth.logout", Entity: "users", EntityID: &tok.UserID})
	})
}

// LoginRoles devuelve los nombres de roles activos para la pantalla de login.
func (s *Service) LoginRoles(ctx context.Context) ([]string, error) {
	return s.repo.ListLoginRoles(ctx)
}

// Authenticate valida un access token y arma el Principal con los permisos
// ACTUALES del rol activo (leídos de la base, no del token).
func (s *Service) Authenticate(ctx context.Context, accessToken string) (authz.Principal, error) {
	claims, err := s.tokens.Parse(accessToken)
	if err != nil {
		// Vencido o inválido: el frontend intenta el refresh, que dará el
		// motivo real si la sesión terminó por otra causa.
		return authz.Principal{}, sessionEnded(ReasonSessionExpired)
	}
	userID, _ := claims.UserID() // ya validado en Parse

	acc, err := s.repo.FindAccountByID(ctx, userID)
	if errors.Is(err, ErrNotFound) {
		return authz.Principal{}, sessionEnded(ReasonAccountDeleted)
	}
	if err != nil {
		return authz.Principal{}, err
	}
	if reason, ok := acc.SessionEndReasonFor(claims.IssuedAtPrecise(), time.Millisecond); !ok {
		return authz.Principal{}, sessionEnded(reason)
	}

	role, err := s.repo.FindAssignedRole(ctx, userID, claims.RoleID)
	if errors.Is(err, ErrNotFound) {
		return authz.Principal{}, sessionEnded(ReasonRoleRemoved)
	}
	if err != nil {
		return authz.Principal{}, err
	}

	perms, err := s.repo.RolePermissions(ctx, role.ID)
	if err != nil {
		return authz.Principal{}, err
	}
	return authz.Principal{
		UserID:      acc.ID,
		Email:       acc.Email,
		RoleID:      role.ID,
		RoleName:    role.Name,
		Permissions: perms,
	}, nil
}

// RevokeAllSessions cierra todas las sesiones de un usuario. Lo usa el módulo
// users al cambiar contraseña, correo, estado o roles.
//
// Es una medida adicional: aunque fallara, esas sesiones igual serían
// rechazadas en el siguiente refresh por las reglas de SessionEndReasonFor.
func (s *Service) RevokeAllSessions(ctx context.Context, userID int64) error {
	return s.repo.RevokeUserRefreshTokens(ctx, userID)
}

// RunCleanup borra periódicamente los refresh tokens vencidos o revocados, para
// que la tabla no crezca sin límite. Termina cuando se cancela ctx.
func (s *Service) RunCleanup(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		n, err := s.repo.DeleteStaleRefreshTokens(ctx)
		switch {
		case err != nil && ctx.Err() == nil:
			s.log.Error("limpiando refresh tokens", "error", err)
		case n > 0:
			s.log.Info("refresh tokens antiguos eliminados", "cantidad", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// newRefreshToken genera 32 bytes aleatorios (256 bits, imposibles de adivinar)
// y devuelve el valor en claro para el cliente y su hash para la base.
func newRefreshToken() (raw, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", fmt.Errorf("generando refresh token: %w", err)
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, hashToken(raw), nil
}

// hashToken usa SHA-256 y no bcrypt: el token ya es aleatorio y largo, así que
// no hace falta un hash lento, y SHA-256 permite buscarlo por índice.
func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) > max {
		return string(r[:max])
	}
	return s
}
