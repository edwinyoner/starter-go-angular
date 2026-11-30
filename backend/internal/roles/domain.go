// Package roles administra los roles dinámicos: creación desde la interfaz,
// permisos de cada rol, activación y papelera.
//
// Este archivo contiene solo las reglas (sin Gin ni SQL), replicadas de
// Role.java de auth-service.
package roles

import (
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/permissions"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/apperr"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/authz"
)

// Role es un rol con sus permisos.
type Role struct {
	ID            int64
	Name          string
	Description   *string
	IsSystem      bool // ADMIN y los que se definan: no se renombran, desactivan ni eliminan (sus permisos sí se editan)
	Active        bool
	PermissionIDs []int64
	CreatedAt     time.Time
	CreatedBy     *int64
	UpdatedAt     time.Time
	UpdatedBy     *int64
	DeletedAt     *time.Time
	DeletedBy     *int64
}

func (r Role) IsDeleted() bool { return r.DeletedAt != nil }

// IsAdmin identifica el rol con acceso total.
func (r Role) IsAdmin() bool { return strings.EqualFold(r.Name, authz.AdminRole) }

// PermissionsEditable: todos los roles, incluidos los del sistema, pueden
// cambiar sus permisos. En ADMIN hay límites (ver ReplacePermissions).
func (r Role) PermissionsEditable() bool { return true }

// LockedPermission indica si un permiso no se le puede quitar a este rol:
// en ADMIN, los de los módulos centrales (usuarios, roles y permisos).
func (r Role) LockedPermission(name string) bool {
	return r.IsAdmin() && permissions.IsCore(name)
}

// Nombre: letras sin tilde, números, espacios y guion bajo; empieza con letra.
// Se guarda normalizado (mayúsculas, espacios -> "_"), p. ej. "jefe de caja" -> "JEFE_DE_CAJA".
var (
	namePattern = regexp.MustCompile(`^[A-Za-zÑñ][A-Za-zÑñ0-9_ ]*$`)
	spaces      = regexp.MustCompile(`\s+`)
)

const (
	nameMin        = 3
	nameMax        = 50
	descriptionMax = 255
)

// NormalizeName valida y normaliza el nombre de un rol.
func NormalizeName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if n := utf8.RuneCountInString(name); n < nameMin || n > nameMax {
		return "", apperr.InvalidField("name", "El nombre debe tener entre %d y %d caracteres", nameMin, nameMax)
	}
	if !namePattern.MatchString(name) {
		return "", apperr.InvalidField("name", "El nombre solo admite letras sin tilde, números, espacios y guion bajo, y debe empezar con una letra")
	}
	return spaces.ReplaceAllString(strings.ToUpper(name), "_"), nil
}

// NormalizeDescription recorta espacios; una descripción vacía se guarda como NULL.
func NormalizeDescription(raw *string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	d := strings.TrimSpace(*raw)
	if d == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(d) > descriptionMax {
		return nil, apperr.InvalidField("description", "La descripción no puede exceder %d caracteres", descriptionMax)
	}
	return &d, nil
}

// UpdateDetails cambia nombre y descripción. A un rol del sistema no se le
// cambia ninguno de los dos (si llegan iguales, no es error: el formulario del
// panel siempre los envía).
func (r *Role) UpdateDetails(name string, description *string) error {
	if name == r.Name && equalPtr(description, r.Description) {
		return nil
	}
	if r.IsSystem {
		return apperr.Forbidden("El rol %s es del sistema: no se puede cambiar su nombre ni su descripción", r.Name).WithCode("SYSTEM_ROLE")
	}
	r.Name = name
	r.Description = description
	return nil
}

// ChangeStatus activa o desactiva. Desactivar un rol del sistema o uno con
// usuarios no está permitido: dejaría a esos usuarios sin poder entrar con él.
func (r *Role) ChangeStatus(active bool, userCount int64) error {
	if active == r.Active {
		return nil
	}
	if !active {
		if r.IsSystem {
			return apperr.Forbidden("El rol %s es del sistema: no se puede desactivar", r.Name).WithCode("SYSTEM_ROLE")
		}
		if err := ensureNotInUse(r.Name, userCount, "desactivarlo"); err != nil {
			return err
		}
	}
	r.Active = active
	return nil
}

// ReplacePermissions reemplaza el conjunto de permisos del rol.
//
// granterIsAdmin y granterHas son de quien hace el cambio: si no entró con
// ADMIN, solo puede conceder permisos que él mismo tiene. Sin esta regla,
// alguien con "roles.update" podría darse a sí mismo cualquier permiso
// (escalada de privilegios). nameOf traduce id a nombre ("users.read").
//
// El rol ADMIN además: solo lo cambia quien entró con ADMIN, y nunca pierde
// los permisos de usuarios, roles y permisos (LockedPermission).
func (r *Role) ReplacePermissions(ids []int64, granterIsAdmin bool, granterHas func(id int64) bool, nameOf func(id int64) string) error {
	ids = uniqueIDs(ids)
	if sameIDs(ids, r.PermissionIDs) {
		return nil
	}
	if r.IsAdmin() {
		if !granterIsAdmin {
			return apperr.Forbidden("Solo con el rol ADMIN activo se cambian los permisos de ADMIN").WithCode("ADMIN_PROTECTED")
		}
		next := toSet(ids)
		for _, id := range r.PermissionIDs {
			if !next[id] && r.LockedPermission(nameOf(id)) {
				return apperr.Forbidden("Al rol ADMIN no se le pueden quitar los permisos de usuarios, roles y permisos").WithCode("CORE_PERMISSION")
			}
		}
	}
	if len(ids) == 0 {
		return apperr.InvalidField("permissionIds", "El rol debe tener al menos un permiso")
	}
	if !granterIsAdmin {
		current := toSet(r.PermissionIDs)
		for _, id := range ids {
			// Conservar un permiso que el rol ya tenía no es concederlo.
			if !current[id] && !granterHas(id) {
				return apperr.Forbidden("Solo puedes conceder permisos que tú mismo tienes").WithCode("PERMISSION_ESCALATION")
			}
		}
	}
	r.PermissionIDs = ids
	return nil
}

// EnsureCanBeDeleted: ni roles del sistema ni roles con usuarios.
func (r Role) EnsureCanBeDeleted(userCount int64) error {
	if r.IsSystem {
		return apperr.Forbidden("El rol %s es del sistema: no se puede eliminar", r.Name).WithCode("SYSTEM_ROLE")
	}
	return ensureNotInUse(r.Name, userCount, "eliminarlo")
}

// EnsureCanBeRestored: solo se restaura lo que está en la papelera.
func (r Role) EnsureCanBeRestored() error {
	if !r.IsDeleted() {
		return apperr.Conflict("El rol no está eliminado")
	}
	return nil
}

func ensureNotInUse(name string, userCount int64, action string) error {
	if userCount <= 0 {
		return nil
	}
	noun := "usuarios"
	if userCount == 1 {
		noun = "usuario"
	}
	return apperr.Conflict("El rol %s está asignado a %d %s: quítalo antes de %s", name, userCount, noun, action).WithCode("ROLE_IN_USE")
}

// --- utilidades ---

func equalPtr(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func toSet(ids []int64) map[int64]bool {
	s := make(map[int64]bool, len(ids))
	for _, id := range ids {
		s[id] = true
	}
	return s
}

func uniqueIDs(ids []int64) []int64 {
	seen := make(map[int64]bool, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func sameIDs(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	set := toSet(b)
	for _, id := range a {
		if !set[id] {
			return false
		}
	}
	return true
}
