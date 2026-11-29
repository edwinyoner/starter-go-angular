// Package auth implementa el inicio de sesión, la renovación y el cierre de
// sesión, y la validación del access token en cada petición.
//
// Este archivo contiene solo reglas de negocio (sin Gin ni SQL), para que se
// puedan probar de forma aislada.
package auth

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// SessionEndReason explica al frontend POR QUÉ terminó una sesión, para que
// muestre el mensaje correcto en la pantalla de login. Los valores son los de
// auth-service, así el panel Angular los reutiliza tal cual.
type SessionEndReason string

const (
	ReasonAccountDisabled SessionEndReason = "ACCOUNT_DISABLED"
	ReasonAccountDeleted  SessionEndReason = "ACCOUNT_DELETED"
	ReasonEmailChanged    SessionEndReason = "EMAIL_CHANGED"
	ReasonPasswordChanged SessionEndReason = "PASSWORD_CHANGED"
	ReasonRoleRemoved     SessionEndReason = "ROLE_REMOVED"
	ReasonSessionExpired  SessionEndReason = "SESSION_EXPIRED"
)

var reasonMessages = map[SessionEndReason]string{
	ReasonAccountDisabled: "Tu usuario fue desactivado. Comunícate con el administrador.",
	ReasonAccountDeleted:  "Tu usuario fue dado de baja. Comunícate con el administrador.",
	ReasonEmailChanged:    "Tu correo de acceso fue cambiado. Verifica el nuevo correo e inicia sesión con él.",
	ReasonPasswordChanged: "Tu contraseña fue cambiada. Inicia sesión con la nueva.",
	ReasonRoleRemoved:     "Ya no tienes el rol con el que iniciaste sesión. Vuelve a entrar con otro.",
	ReasonSessionExpired:  "Tu sesión ha expirado. Por favor, inicia sesión nuevamente.",
}

// Message devuelve el texto para el usuario final.
func (r SessionEndReason) Message() string {
	if m, ok := reasonMessages[r]; ok {
		return m
	}
	return reasonMessages[ReasonSessionExpired]
}

// SessionEndedError se devuelve cuando un token (access o refresh) ya no vale.
// Siempre se traduce a 401 con "code" = Reason.
type SessionEndedError struct{ Reason SessionEndReason }

func (e *SessionEndedError) Error() string { return "sesión finalizada: " + string(e.Reason) }

func sessionEnded(r SessionEndReason) error { return &SessionEndedError{Reason: r} }

// Errores del login. Se responden distinto para que el usuario sepa qué hacer,
// pero solo DESPUÉS de comprobar la contraseña: así nadie puede averiguar el
// estado de una cuenta ajena sin conocer su contraseña.
var (
	ErrInvalidCredentials = errors.New("correo o contraseña incorrectos")
	ErrAccountDisabled    = errors.New("usuario desactivado")
	ErrEmailNotVerified   = errors.New("correo no verificado")
	ErrRoleNotAssigned    = errors.New("rol no asignado")
	ErrNotFound           = errors.New("no encontrado")
)

// Account es la vista del usuario que necesita la autenticación.
type Account struct {
	ID                int64
	FirstName         string
	LastName          string
	Email             string
	PasswordHash      string
	ProfilePicture    *string
	Active            bool
	EmailVerified     bool
	PasswordChangedAt *time.Time
	EmailChangedAt    *time.Time
	DeletedAt         *time.Time
	CreatedAt         time.Time
}

func (a Account) FullName() string { return a.FirstName + " " + a.LastName }

// EnsureCanLogin se llama con la contraseña ya validada.
//
// El correo sin verificar se revisa primero: un usuario recién creado está
// inactivo Y sin verificar, y lo útil para él es "verifica tu correo", no
// "tu usuario fue desactivado".
func (a Account) EnsureCanLogin() error {
	switch {
	case !a.EmailVerified:
		return ErrEmailNotVerified
	case !a.Active:
		return ErrAccountDisabled
	}
	return nil
}

// SessionEndReasonFor decide si una sesión emitida en issuedAt sigue vigente
// para esta cuenta. ok=false significa que la sesión terminó por reason.
//
// precision es la precisión con la que se conoce issuedAt. Las fechas de
// cambio se truncan a esa precisión; sin eso, un token emitido justo después
// del cambio (en el mismo instante redondeado) se vería "anterior" y se
// rechazaría por error.
//   - Access token: time.Millisecond (claim "iatMs" del JWT).
//   - Refresh token: 0 (sin truncar), porque created_at viene de la base con
//     microsegundos y se puede comparar exacto.
func (a Account) SessionEndReasonFor(issuedAt time.Time, precision time.Duration) (reason SessionEndReason, ok bool) {
	invalidatedBy := func(changedAt *time.Time) bool {
		return changedAt != nil && issuedAt.Before(changedAt.Truncate(precision))
	}
	switch {
	case invalidatedBy(&a.CreatedAt):
		// Emitida ANTES de que existiera esta cuenta: era de otra cuenta que
		// tuvo el mismo id (la base se recreó o se restauró un respaldo con
		// el mismo JWT_SECRET). Sin esta regla, ese token abriría la cuenta
		// nueva sin contraseña.
		return ReasonSessionExpired, false
	case a.DeletedAt != nil:
		return ReasonAccountDeleted, false
	case !a.Active:
		return ReasonAccountDisabled, false
	case invalidatedBy(a.EmailChangedAt):
		return ReasonEmailChanged, false
	case invalidatedBy(a.PasswordChangedAt):
		return ReasonPasswordChanged, false
	}
	return "", true
}

// Role es el rol activo de una sesión.
type Role struct {
	ID   int64
	Name string
}

// RefreshToken es una fila de la tabla refresh_tokens (sin el token en claro).
type RefreshToken struct {
	ID           int64
	UserID       int64
	FamilyID     uuid.UUID
	RoleID       int64
	ExpiresAt    time.Time
	RevokedAt    *time.Time
	ReplacedByID *int64
	CreatedAt    time.Time
}

// RotationGrace es la ventana en la que se tolera reutilizar un refresh ya
// rotado. Caso real: dos pestañas del panel renuevan a la vez con el mismo
// token; la segunda no debe cerrar la sesión de ambas por "robo".
const RotationGrace = 30 * time.Second

// RefreshDecision es lo que hay que hacer con un refresh token presentado.
type RefreshDecision int

const (
	RefreshRotate      RefreshDecision = iota // válido: emitir uno nuevo
	RefreshReject                             // vencido o revocado: rechazar
	RefreshReuseAttack                        // rotado y reutilizado tarde: revocar la familia
)

// Decide aplica las reglas de rotación. replacementRevoked indica si el token
// que reemplazó a este ya fue revocado (p. ej. por un logout).
func (t RefreshToken) Decide(now time.Time, replacementRevoked bool) RefreshDecision {
	if !now.Before(t.ExpiresAt) {
		return RefreshReject
	}
	if t.RevokedAt == nil {
		return RefreshRotate
	}
	if t.ReplacedByID == nil {
		// Revocado por logout o por una regla (cambio de contraseña, etc.).
		return RefreshReject
	}
	if now.Sub(*t.RevokedAt) <= RotationGrace && !replacementRevoked {
		// Renovación concurrente legítima dentro de la ventana de gracia.
		return RefreshRotate
	}
	// Un token rotado hace rato se vuelve a presentar: alguien más lo tiene.
	return RefreshReuseAttack
}
