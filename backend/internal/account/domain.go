// Package account maneja los enlaces que se envían por correo: verificar el
// correo y restablecer la contraseña. Replica AuthService de auth-service
// (verifyEmail, resendVerification, forgotPassword, resetPassword).
//
// Este archivo contiene solo las reglas (sin Gin ni SQL).
package account

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"time"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/apperr"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/mail"
)

// Purpose es para qué sirve el enlace.
type Purpose string

const (
	PurposeVerification Purpose = "EMAIL_VERIFICATION"
	PurposeReset        Purpose = "PASSWORD_RESET"
)

// MaxRequestsPerHour limita los correos de cada tipo por usuario, como en
// auth-service: evita usar el sistema para llenar la bandeja de alguien.
const MaxRequestsPerHour = 3

// Account es lo que este módulo necesita de un usuario.
type Account struct {
	ID            int64
	FirstName     string
	LastName      string
	Email         string
	Active        bool
	EmailVerified bool
	DeletedAt     *time.Time
}

func (a Account) Recipient() mail.Recipient {
	return mail.Recipient{UserID: a.ID, Email: a.Email, Name: a.FirstName}
}

// Token es un enlace emitido (de él solo se conoce el hash).
type Token struct {
	ID        int64
	Purpose   Purpose
	UserID    int64
	Email     string // correo al que se envió
	ExpiresAt time.Time
	UsedAt    *time.Time
	RevokedAt *time.Time
}

// Errores de enlace. Códigos HTTP acordados: usado = 409; inválido o
// vencido = 400. No se usa 401: el panel lo interpretaría como "sesión
// expirada" y mandaría al login (el mismo problema que corrigió auth-service).
var (
	ErrLinkInvalid = apperr.Invalid("El enlace no es válido. Solicita uno nuevo.").WithCode("TOKEN_INVALID")
	ErrLinkExpired = apperr.Invalid("El enlace venció. Solicita uno nuevo.").WithCode("TOKEN_EXPIRED")
	ErrLinkUsed    = apperr.Conflict("Este enlace ya se usó. Si lo necesitas, solicita uno nuevo.").WithCode("TOKEN_USED")
	// ErrAlreadyVerified: abrir otra vez el enlace de verificación no es un
	// "error de token": el correo ya está confirmado y puede iniciar sesión.
	ErrAlreadyVerified = apperr.Conflict("Este correo ya fue verificado. Ya puedes iniciar sesión.").WithCode("EMAIL_ALREADY_VERIFIED")
)

// CheckVerification decide si el enlace de verificación se puede usar.
//
// El orden importa:
//  1. Ya usado: 409, aunque además esté vencido (lo útil es saber que ya se verificó).
//  2. La cuenta ya no existe, o el correo cambió desde que se envió: inválido.
//     Así un enlace enviado al correo ANTERIOR no verifica el nuevo.
//  3. La cuenta ya está verificada (p. ej. con otro enlace): 409.
//  4. Reemplazado por uno más nuevo: inválido. Vencido: vencido.
func (t Token) CheckVerification(acc Account, now time.Time) error {
	if t.UsedAt != nil {
		return ErrAlreadyVerified
	}
	if acc.DeletedAt != nil || !strings.EqualFold(acc.Email, t.Email) {
		return ErrLinkInvalid
	}
	if acc.EmailVerified {
		return ErrAlreadyVerified
	}
	return t.checkFresh(now)
}

// CheckReset decide si el enlace de restablecimiento se puede usar.
func (t Token) CheckReset(acc Account, now time.Time) error {
	if t.UsedAt != nil {
		return ErrLinkUsed
	}
	if acc.DeletedAt != nil || !strings.EqualFold(acc.Email, t.Email) {
		return ErrLinkInvalid
	}
	return t.checkFresh(now)
}

func (t Token) checkFresh(now time.Time) error {
	if t.RevokedAt != nil {
		return ErrLinkInvalid
	}
	if !now.Before(t.ExpiresAt) {
		return ErrLinkExpired
	}
	return nil
}

// newRawToken genera el valor que viaja en el enlace: 32 bytes aleatorios
// (256 bits), imposible de adivinar. Base64 URL para que no haya que escaparlo.
func newRawToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// hashToken es lo que se guarda y se busca en la base.
func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// validRawToken descarta antes de ir a la base lo que no puede ser un token
// propio (vacío, demasiado largo o con caracteres fuera de base64 URL).
func validRawToken(raw string) bool {
	if len(raw) != 43 {
		return false
	}
	for _, c := range raw {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}
