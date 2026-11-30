package users

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/apperr"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/apperr/apperrtest"
)

var (
	adminActor  = Actor{UserID: 1, RoleName: "ADMIN"}
	gestorActor = Actor{UserID: 2, RoleName: "GESTOR"}
	// adminUserNormal es una cuenta con el rol ADMIN (el objetivo protegido).
	adminUserNormal = User{ID: 3, Roles: []RoleRef{{ID: 1, Name: "ADMIN"}}}
	normalUser      = User{ID: 4, Roles: []RoleRef{{ID: 2, Name: "CAJA"}}}
)

func TestProtections(t *testing.T) {
	self := User{ID: gestorActor.UserID, Roles: []RoleRef{{Name: "ADMIN"}}}

	type rule func(User, Actor) error
	rules := map[string]rule{
		"estado":       User.EnsureStatusCanBeChangedBy,
		"eliminar":     User.EnsureCanBeDeletedBy,
		"correo":       User.EnsureEmailCanBeChangedBy,
		"credenciales": User.EnsureCredentialsCanBeResetBy,
		"roles":        func(u User, a Actor) error { return u.EnsureRolesCanBeChangedBy(a, nil) },
	}
	for name, check := range rules {
		t.Run(name, func(t *testing.T) {
			apperrtest.Require(t, check(self, gestorActor), apperr.KindForbidden, "SELF_ACTION")
			apperrtest.Require(t, check(adminUserNormal, gestorActor), apperr.KindForbidden, "ADMIN_PROTECTED")
			assert.NoError(t, check(adminUserNormal, adminActor))
			assert.NoError(t, check(normalUser, gestorActor))
		})
	}

	t.Run("el ADMIN activo cambia su propio correo y roles, sin quitarse ADMIN", func(t *testing.T) {
		me := User{ID: adminActor.UserID, Roles: []RoleRef{{Name: "ADMIN"}}}
		assert.NoError(t, me.EnsureEmailCanBeChangedBy(adminActor))
		assert.NoError(t, me.EnsureRolesCanBeChangedBy(adminActor, []RoleRef{{Name: "ADMIN"}, {Name: "CAJA"}}))
		apperrtest.Require(t, me.EnsureRolesCanBeChangedBy(adminActor, []RoleRef{{Name: "CAJA"}}), apperr.KindForbidden, "ADMIN_ROLE_LOCKED")
		// El estado propio y eliminarse siguen prohibidos aun con ADMIN activo.
		apperrtest.Require(t, me.EnsureStatusCanBeChangedBy(adminActor), apperr.KindForbidden, "SELF_ACTION")
		apperrtest.Require(t, me.EnsureCanBeDeletedBy(adminActor), apperr.KindForbidden, "SELF_ACTION")
	})
	t.Run("editar datos propios siempre se permite", func(t *testing.T) {
		assert.NoError(t, self.EnsureCanBeEditedBy(gestorActor))
		apperrtest.Require(t, adminUserNormal.EnsureCanBeEditedBy(gestorActor), apperr.KindForbidden, "ADMIN_PROTECTED")
	})
	t.Run("restaurar", func(t *testing.T) {
		apperrtest.Require(t, normalUser.EnsureCanBeRestoredBy(adminActor), apperr.KindConflict, "")
		deleted := adminUserNormal
		deleted.DeletedAt = new(time.Time)
		apperrtest.Require(t, deleted.EnsureCanBeRestoredBy(gestorActor), apperr.KindForbidden, "ADMIN_PROTECTED")
		assert.NoError(t, deleted.EnsureCanBeRestoredBy(adminActor))
	})
}

func TestEnsureRolesCanBeGrantedBy(t *testing.T) {
	admin := []RoleRef{{Name: "admin"}} // sin distinguir mayúsculas
	apperrtest.Require(t, EnsureRolesCanBeGrantedBy(gestorActor, admin), apperr.KindForbidden, "ADMIN_PROTECTED")
	assert.NoError(t, EnsureRolesCanBeGrantedBy(adminActor, admin))
	assert.NoError(t, EnsureRolesCanBeGrantedBy(gestorActor, []RoleRef{{Name: "CAJA"}}))

	// Cambiar roles a otro usuario hacia ADMIN también pasa por esta regla.
	apperrtest.Require(t, normalUser.EnsureRolesCanBeChangedBy(gestorActor, admin), apperr.KindForbidden, "ADMIN_PROTECTED")
}

func TestEnsureNewRolesAreActive(t *testing.T) {
	inactive := RoleRef{ID: 5, Name: "APAGADO", Active: false}
	active := RoleRef{ID: 6, Name: "CAJA", Active: true}

	apperrtest.Field(t, EnsureNewRolesAreActive([]RoleRef{active, inactive}, nil), "roles")
	// Si ya lo tenía, se conserva (si no, editar su nombre fallaría).
	assert.NoError(t, EnsureNewRolesAreActive([]RoleRef{active, inactive}, []RoleRef{inactive}))
}

func TestChangeEmail(t *testing.T) {
	now := time.Now()

	u := User{Email: "ana@x.com", EmailVerified: true}
	assert.False(t, u.ChangeEmail("ana@x.com", now))

	assert.False(t, u.ChangeEmail("Ana@X.com", now), "solo mayúsculas: mismo buzón")
	assert.Equal(t, "Ana@X.com", u.Email)
	assert.True(t, u.EmailVerified)
	assert.Nil(t, u.EmailChangedAt)

	assert.True(t, u.ChangeEmail("otra@x.com", now))
	assert.False(t, u.EmailVerified, "el buzón nuevo queda sin verificar")
	require.NotNil(t, u.EmailChangedAt)
	assert.Equal(t, now, *u.EmailChangedAt)
}

func TestNormalizers(t *testing.T) {
	t.Run("nombre", func(t *testing.T) {
		v, err := NormalizeName("firstName", "  Ana   María ")
		require.NoError(t, err)
		assert.Equal(t, "Ana María", v)
		// Los saltos de línea se convierten en espacios: el nombre va en la
		// cabecera "To" de los correos y no debe poder inyectar otras cabeceras.
		v, err = NormalizeName("firstName", "Ana\r\nBcc: x@y.com")
		require.NoError(t, err)
		assert.NotContains(t, v, "\n")
		apperrtest.Field(t, func() error { _, err := NormalizeName("lastName", "A"); return err }(), "lastName")
		apperrtest.Field(t, func() error { _, err := NormalizeName("lastName", strings.Repeat("a", 101)); return err }(), "lastName")
	})
	t.Run("correo", func(t *testing.T) {
		v, err := NormalizeEmail(" Ana@Example.com ")
		require.NoError(t, err)
		assert.Equal(t, "Ana@Example.com", v, "se guarda como lo escribieron")
		for _, bad := range []string{"ana", "ana@local", "Ana <ana@x.com>", "ana@x.com\r\nBcc: y@z.com"} {
			_, err := NormalizeEmail(bad)
			apperrtest.Field(t, err, "email")
		}
	})
	t.Run("teléfono de Perú", func(t *testing.T) {
		v, err := NormalizePhone(ptr(" 987654321 "))
		require.NoError(t, err)
		assert.Equal(t, "987654321", *v)
		v, err = NormalizePhone(ptr("  "))
		assert.NoError(t, err)
		assert.Nil(t, v, "vacío = sin teléfono")
		for _, bad := range []string{"+51987654321", "887654321", "98765432", "9876543210", "987 654 321"} {
			_, err := NormalizePhone(ptr(bad))
			apperrtest.Field(t, err, "phoneNumber")
		}
	})
}

func ptr[T any](v T) *T { return &v }
