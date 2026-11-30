package roles

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/apperr"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/apperr/apperrtest"
)

func TestNormalizeName(t *testing.T) {
	ok := map[string]string{
		"jefe de caja":   "JEFE_DE_CAJA",
		"  Supervisor  ": "SUPERVISOR",
		"turno   noche":  "TURNO_NOCHE",
		"año_2":          "AÑO_2",
		"abc":            "ABC",
	}
	for in, want := range ok {
		got, err := NormalizeName(in)
		require.NoError(t, err, in)
		assert.Equal(t, want, got, in)
	}
	for _, bad := range []string{"ab", "1rol", "_rol", "rol-caja", "José", "rol\ncaja", strings.Repeat("a", 51)} {
		_, err := NormalizeName(bad)
		apperrtest.Field(t, err, "name")
	}
}

func TestNormalizeDescription(t *testing.T) {
	d, err := NormalizeDescription(nil)
	assert.NoError(t, err)
	assert.Nil(t, d)

	blank := "   "
	d, err = NormalizeDescription(&blank)
	assert.NoError(t, err)
	assert.Nil(t, d, "una descripción vacía se guarda como NULL")

	long := string(make([]rune, 256))
	_, err = NormalizeDescription(&long)
	apperrtest.Field(t, err, "description")
}

func TestUpdateDetails(t *testing.T) {
	desc := "Acceso completo"
	admin := Role{Name: "ADMIN", Description: &desc, IsSystem: true}

	// El panel siempre envía nombre y descripción: iguales no es un error.
	assert.NoError(t, admin.UpdateDetails("ADMIN", &desc))
	apperrtest.Require(t, admin.UpdateDetails("SUPER", &desc), apperr.KindForbidden, "SYSTEM_ROLE")

	custom := Role{Name: "CAJA"}
	require.NoError(t, custom.UpdateDetails("CAJERO", nil))
	assert.Equal(t, "CAJERO", custom.Name)
}

func TestChangeStatus(t *testing.T) {
	admin := Role{Name: "ADMIN", IsSystem: true, Active: true}
	apperrtest.Require(t, admin.ChangeStatus(false, 0), apperr.KindForbidden, "SYSTEM_ROLE")

	inUse := Role{Name: "CAJA", Active: true}
	apperrtest.Require(t, inUse.ChangeStatus(false, 2), apperr.KindConflict, "ROLE_IN_USE")
	assert.True(t, inUse.Active)

	free := Role{Name: "CAJA", Active: true}
	require.NoError(t, free.ChangeStatus(false, 0))
	assert.False(t, free.Active)

	// Activar un rol con usuarios sí está permitido.
	require.NoError(t, free.ChangeStatus(true, 5))
	assert.True(t, free.Active)
}

func TestReplacePermissions(t *testing.T) {
	granterHas := func(owned ...int64) func(int64) bool {
		set := toSet(owned)
		return func(id int64) bool { return set[id] }
	}
	names := func(id int64) string {
		return map[int64]string{1: "users.read", 2: "company.read", 3: "company.update"}[id]
	}

	t.Run("ADMIN: se editan sus permisos, salvo los centrales y solo con ADMIN activo", func(t *testing.T) {
		// 1 = users.read (central), 2 = company.read, 3 = company.update.
		r := Role{Name: "ADMIN", IsSystem: true, PermissionIDs: []int64{1, 2, 3}}
		apperrtest.Require(t, r.ReplacePermissions([]int64{1, 2}, false, granterHas(1, 2, 3), names), apperr.KindForbidden, "ADMIN_PROTECTED")
		apperrtest.Require(t, r.ReplacePermissions([]int64{2, 3}, true, granterHas(), names), apperr.KindForbidden, "CORE_PERMISSION")
		require.NoError(t, r.ReplacePermissions([]int64{1, 2}, true, granterHas(), names), "quitar company.update sí")
		assert.Equal(t, []int64{1, 2}, r.PermissionIDs)
		// El mismo conjunto (aunque llegue duplicado o en otro orden) no es un cambio.
		assert.NoError(t, r.ReplacePermissions([]int64{2, 1, 1}, false, granterHas(), names))
	})
	t.Run("al menos un permiso", func(t *testing.T) {
		r := Role{Name: "CAJA", PermissionIDs: []int64{1}}
		apperrtest.Field(t, r.ReplacePermissions(nil, true, granterHas(), names), "permissionIds")
	})
	t.Run("sin ADMIN activo no concede permisos ajenos", func(t *testing.T) {
		r := Role{Name: "CAJA", PermissionIDs: []int64{1}}
		err := r.ReplacePermissions([]int64{1, 9}, false, granterHas(1, 2), names)
		apperrtest.Require(t, err, apperr.KindForbidden, "PERMISSION_ESCALATION")
		assert.Equal(t, []int64{1}, r.PermissionIDs, "no se modifica si falla")
	})
	t.Run("conservar un permiso que el rol ya tenía no es concederlo", func(t *testing.T) {
		r := Role{Name: "CAJA", PermissionIDs: []int64{1, 9}}
		require.NoError(t, r.ReplacePermissions([]int64{9, 2}, false, granterHas(2), names))
		assert.ElementsMatch(t, []int64{9, 2}, r.PermissionIDs)
	})
	t.Run("con ADMIN activo concede cualquiera", func(t *testing.T) {
		r := Role{Name: "CAJA", PermissionIDs: []int64{1}}
		require.NoError(t, r.ReplacePermissions([]int64{7, 8, 8}, true, granterHas(), names))
		assert.Equal(t, []int64{7, 8}, r.PermissionIDs, "sin duplicados")
	})
}

func TestEnsureCanBeDeletedAndRestored(t *testing.T) {
	apperrtest.Require(t, Role{Name: "ADMIN", IsSystem: true}.EnsureCanBeDeleted(0), apperr.KindForbidden, "SYSTEM_ROLE")
	e := apperrtest.Require(t, Role{Name: "CAJA"}.EnsureCanBeDeleted(1), apperr.KindConflict, "ROLE_IN_USE")
	assert.Contains(t, e.Message, "1 usuario:", "singular con un usuario")
	assert.NoError(t, Role{Name: "CAJA"}.EnsureCanBeDeleted(0))

	apperrtest.Require(t, Role{}.EnsureCanBeRestored(), apperr.KindConflict, "")
	now := time.Now()
	assert.NoError(t, Role{DeletedAt: &now}.EnsureCanBeRestored())
}
