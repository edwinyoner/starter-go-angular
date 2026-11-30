// Package users administra las cuentas: alta (solo por un administrador, no
// hay registro público), edición, papelera, perfil propio y contraseña.
//
// Este archivo contiene solo las reglas (sin Gin ni SQL), replicadas de
// User.java de auth-service.
package users

import (
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/apperr"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/authz"
)

// User es una cuenta con sus roles.
type User struct {
	ID             int64
	FirstName      string
	LastName       string
	Email          string
	PasswordHash   string
	PhoneNumber    *string
	ProfilePicture *string
	Active         bool
	EmailVerified  bool
	EmailChangedAt *time.Time
	Roles          []RoleRef
	CreatedAt      time.Time
	UpdatedAt      time.Time
	DeletedAt      *time.Time
	DeletedBy      *int64
}

// RoleRef es un rol asignado (lo mínimo que el módulo necesita de él).
type RoleRef struct {
	ID          int64
	Name        string
	Description *string
	Active      bool
}

func (u User) FullName() string { return u.FirstName + " " + u.LastName }
func (u User) IsDeleted() bool  { return u.DeletedAt != nil }

func (u User) HasRole(name string) bool {
	for _, r := range u.Roles {
		if strings.EqualFold(r.Name, name) {
			return true
		}
	}
	return false
}

func (u User) RoleIDs() []int64 {
	ids := make([]int64, len(u.Roles))
	for i, r := range u.Roles {
		ids[i] = r.ID
	}
	return ids
}

// --- Protecciones (quién puede hacer qué sobre esta cuenta) ---

// Actor es quien realiza la operación.
type Actor = authz.Principal

func protected(code, msg string) error { return apperr.Forbidden("%s", msg).WithCode(code) }

// ensureAdminManagedByAdmin: a una cuenta con rol ADMIN solo la administra
// quien entró con ADMIN como rol activo. Sin esto, alguien con users.update
// podría desactivar o cambiar la contraseña del administrador.
func (u User) ensureAdminManagedByAdmin(a Actor) error {
	if u.HasRole(authz.AdminRole) && !a.IsActiveAdmin() {
		return protected("ADMIN_PROTECTED", "Solo un usuario con el rol ADMIN activo puede administrar a un ADMIN")
	}
	return nil
}

func (u User) ensureNotSelf(a Actor, msg string) error {
	if u.ID == a.UserID {
		return protected("SELF_ACTION", msg)
	}
	return nil
}

// ensureNotSelfUnlessActiveAdmin: sobre su propia cuenta, solo quien entró
// con ADMIN como rol activo puede hacer esta operación (correo y roles).
func (u User) ensureNotSelfUnlessActiveAdmin(a Actor, msg string) error {
	if u.ID == a.UserID && !a.IsActiveAdmin() {
		return protected("SELF_ACTION", msg)
	}
	return nil
}

func (u User) EnsureCanBeEditedBy(a Actor) error {
	if u.ID == a.UserID {
		return nil // los datos propios (nombre, teléfono) sí se pueden editar
	}
	return u.ensureAdminManagedByAdmin(a)
}

func (u User) EnsureStatusCanBeChangedBy(a Actor) error {
	if err := u.ensureNotSelf(a, "No puedes cambiar el estado de tu propia cuenta"); err != nil {
		return err
	}
	return u.ensureAdminManagedByAdmin(a)
}

func (u User) EnsureCanBeDeletedBy(a Actor) error {
	if err := u.ensureNotSelf(a, "No puedes eliminar tu propia cuenta"); err != nil {
		return err
	}
	return u.ensureAdminManagedByAdmin(a)
}

func (u User) EnsureCanBeRestoredBy(a Actor) error {
	if !u.IsDeleted() {
		return apperr.Conflict("El usuario no está eliminado")
	}
	return u.ensureAdminManagedByAdmin(a)
}

// EnsureEmailCanBeChangedBy: el correo propio solo lo cambia quien tiene ADMIN
// como rol activo (queda sin verificar y se cierran sus sesiones).
func (u User) EnsureEmailCanBeChangedBy(a Actor) error {
	if err := u.ensureNotSelfUnlessActiveAdmin(a, "Tu propio correo solo lo puedes cambiar con el rol ADMIN activo"); err != nil {
		return err
	}
	return u.ensureAdminManagedByAdmin(a)
}

// EnsureCredentialsCanBeResetBy: la contraseña propia se cambia desde Mi
// perfil (pide la actual); la de un ADMIN solo la reinicia un ADMIN activo.
func (u User) EnsureCredentialsCanBeResetBy(a Actor) error {
	if err := u.ensureNotSelf(a, "Para cambiar tu propia contraseña usa Mi perfil"); err != nil {
		return err
	}
	return u.ensureAdminManagedByAdmin(a)
}

// EnsureRolesCanBeChangedBy: los roles propios solo los cambia quien tiene
// ADMIN como rol activo (otro podría darse más poder), y nunca puede quitarse
// el rol ADMIN (el sistema se quedaría sin quien lo administre). Sobre otras
// cuentas, el ADMIN se protege igual que en el resto de operaciones.
func (u User) EnsureRolesCanBeChangedBy(a Actor, newRoles []RoleRef) error {
	if err := u.ensureNotSelfUnlessActiveAdmin(a, "Tus propios roles solo los puedes cambiar con el rol ADMIN activo"); err != nil {
		return err
	}
	if u.ID == a.UserID && !hasRoleNamed(newRoles, authz.AdminRole) {
		return protected("ADMIN_ROLE_LOCKED", "No puedes quitarte el rol ADMIN")
	}
	if err := u.ensureAdminManagedByAdmin(a); err != nil {
		return err
	}
	return EnsureRolesCanBeGrantedBy(a, newRoles)
}

func hasRoleNamed(roles []RoleRef, name string) bool {
	for _, r := range roles {
		if strings.EqualFold(r.Name, name) {
			return true
		}
	}
	return false
}

// EnsureRolesCanBeGrantedBy: solo quien tiene ADMIN activo concede ADMIN.
func EnsureRolesCanBeGrantedBy(a Actor, roles []RoleRef) error {
	for _, r := range roles {
		if strings.EqualFold(r.Name, authz.AdminRole) && !a.IsActiveAdmin() {
			return protected("ADMIN_PROTECTED", "Solo un usuario con el rol ADMIN activo puede asignar el rol ADMIN")
		}
	}
	return nil
}

// EnsureNewRolesAreActive: un rol inactivo no se puede asignar, pero si el
// usuario ya lo tenía se conserva (si no, editar su nombre fallaría).
func EnsureNewRolesAreActive(newRoles, current []RoleRef) error {
	had := make(map[int64]bool, len(current))
	for _, r := range current {
		had[r.ID] = true
	}
	for _, r := range newRoles {
		if !r.Active && !had[r.ID] {
			return apperr.InvalidField("roles", "El rol %s está inactivo", r.Name)
		}
	}
	return nil
}

// ChangeEmail aplica el cambio de correo. Si solo cambian mayúsculas es el
// mismo buzón: sigue verificado. Si es otro buzón, queda sin verificar y la
// fecha de cambio cierra las sesiones abiertas (EMAIL_CHANGED).
// Devuelve true si cambió el buzón.
func (u *User) ChangeEmail(newEmail string, now time.Time) bool {
	if newEmail == u.Email {
		return false
	}
	sameMailbox := strings.EqualFold(newEmail, u.Email)
	u.Email = newEmail
	if sameMailbox {
		return false
	}
	u.EmailVerified = false
	u.EmailChangedAt = &now
	return true
}

// --- Validación de datos ---

const (
	nameMin  = 2
	nameMax  = 100
	emailMax = 255
)

// Teléfono móvil de Perú, como en auth-service: 9 dígitos que empiezan por 9.
// Si un cliente es de otro país, este es el único lugar que hay que cambiar.
var phonePattern = regexp.MustCompile(`^9\d{8}$`)

// NormalizeName valida nombre o apellido.
func NormalizeName(field, raw string) (string, error) {
	v := strings.Join(strings.Fields(raw), " ")
	if n := utf8.RuneCountInString(v); n < nameMin || n > nameMax {
		return "", apperr.InvalidField(field, "Debe tener entre %d y %d caracteres", nameMin, nameMax)
	}
	return v, nil
}

// NormalizeEmail valida el formato. Se guarda tal como lo escribieron (sin
// pasar a minúsculas): la unicidad ya ignora mayúsculas.
func NormalizeEmail(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	addr, err := mail.ParseAddress(v)
	if err != nil || addr.Address != v || utf8.RuneCountInString(v) > emailMax || !strings.Contains(v[strings.LastIndex(v, "@"):], ".") {
		return "", apperr.InvalidField("email", "Debe ser un correo válido")
	}
	return v, nil
}

// NormalizePhone: vacío significa "sin teléfono".
func NormalizePhone(raw *string) (*string, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, nil
	}
	v := strings.TrimSpace(*raw)
	if !phonePattern.MatchString(v) {
		return nil, apperr.InvalidField("phoneNumber", "El teléfono debe tener 9 dígitos y empezar por 9 (ej. 987654321)")
	}
	return &v, nil
}

func equalFold(a, b string) bool { return strings.EqualFold(a, b) }

func lowerTrim(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
