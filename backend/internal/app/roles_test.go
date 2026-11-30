package app_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/permissions"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/password"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/seed"
)

// adminRoleID busca el id del rol ADMIN en la lista de roles activos.
func adminRoleID(t *testing.T, token string) int64 {
	t.Helper()
	req := mustGetList(t, "/roles/all", token)
	for _, r := range req {
		if r["name"] == "ADMIN" {
			return int64(r["id"].(float64))
		}
	}
	t.Fatal("no existe el rol ADMIN")
	return 0
}

func TestRolesCRUDAndTrash(t *testing.T) {
	skipShort(t)
	admin := adminToken(t)

	s, b := call("POST", "/roles", admin, obj{"name": "jefe de caja", "permissionIds": permIDs(t, admin, "users.read")})
	require.Equal(t, 201, s, "%v", b)
	assert.Equal(t, "JEFE_DE_CAJA", b["name"], "el nombre se normaliza")
	id := int64(b["id"].(float64))

	s, b = call("POST", "/roles", admin, obj{"name": "Jefe De Caja", "permissionIds": permIDs(t, admin, "users.read")})
	assert.Equal(t, 409, s)
	assert.Equal(t, "ROLE_NAME_TAKEN", code(b), "único sin distinguir mayúsculas")

	s, b = call("POST", "/roles", admin, obj{"name": "sin permisos"})
	assert.Equal(t, 400, s, "%v", b)

	s, _ = call("DELETE", fmt.Sprintf("/roles/%d", id), admin, nil)
	require.Equal(t, 204, s)
	s, _ = call("GET", fmt.Sprintf("/roles/%d", id), admin, nil)
	assert.Equal(t, 404, s, "en la papelera no aparece como vigente")

	s, b = call("GET", "/roles?deleted=true&search=caja", admin, nil)
	require.Equal(t, 200, s)
	assert.EqualValues(t, 1, b["totalElements"])

	s, b = call("POST", "/roles", admin, obj{"name": "jefe de caja", "permissionIds": permIDs(t, admin, "users.read")})
	assert.Equal(t, 409, s)
	assert.Equal(t, "ROLE_NAME_IN_TRASH", code(b))

	s, _ = call("POST", fmt.Sprintf("/roles/%d/restore", id), admin, nil)
	assert.Equal(t, 200, s)
	s, _ = call("POST", fmt.Sprintf("/roles/%d/restore", id), admin, nil)
	assert.Equal(t, 409, s, "restaurar lo que no está eliminado")

	// Orden por id: ascendente por defecto (ADMIN, el primero, arriba) y
	// sortDirection=desc lo invierte. Otro valor = 400.
	ids := func(b obj) []int64 {
		var out []int64
		for _, r := range b["content"].([]any) {
			out = append(out, int64(r.(map[string]any)["id"].(float64)))
		}
		return out
	}
	s, b = call("GET", "/roles", admin, nil)
	require.Equal(t, 200, s)
	asc := ids(b)
	require.GreaterOrEqual(t, len(asc), 2)
	assert.Less(t, asc[0], asc[len(asc)-1], "por defecto ascendente")
	s, b = call("GET", "/roles?sortDirection=desc", admin, nil)
	require.Equal(t, 200, s)
	desc := ids(b)
	assert.Greater(t, desc[0], desc[len(desc)-1], "desc lo invierte")
	s, b = call("GET", "/roles?sortDirection=sideways", admin, nil)
	assert.Equal(t, 400, s)
	assert.Contains(t, b["validationErrors"], "sortDirection")
}

func TestSystemRoleIsProtected(t *testing.T) {
	skipShort(t)
	admin := adminToken(t)
	id := adminRoleID(t, admin)
	path := fmt.Sprintf("/roles/%d", id)

	for name, body := range map[string]obj{
		"renombrar":   {"name": "SUPERADMIN"},
		"descripción": {"description": "Otra"},
		"desactivar":  {"status": false},
	} {
		s, b := call("PUT", path, admin, body)
		assert.Equal(t, 403, s, name)
		assert.Equal(t, "SYSTEM_ROLE", code(b), name)
	}
	s, b := call("DELETE", path, admin, nil)
	assert.Equal(t, 403, s)
	assert.Equal(t, "SYSTEM_ROLE", code(b))
}

// Los permisos de ADMIN sí se editan, menos los de usuarios, roles y permisos;
// y el seeder no le devuelve en el siguiente arranque lo que se le quitó.
func TestAdminRolePermissions(t *testing.T) {
	skipShort(t)
	admin := adminToken(t)
	path := fmt.Sprintf("/roles/%d", adminRoleID(t, admin))
	all := make([]string, 0, len(permissions.Catalog))
	for _, p := range permissions.Catalog {
		all = append(all, p.Name)
	}
	without := func(drop string) []int64 {
		return permIDs(t, admin, slices.DeleteFunc(slices.Clone(all), func(n string) bool { return n == drop })...)
	}

	s, b := call("PUT", path, admin, obj{"permissionIds": without("users.read")})
	assert.Equal(t, 403, s)
	assert.Equal(t, "CORE_PERMISSION", code(b))

	s, b = call("PUT", path, admin, obj{"permissionIds": without("company.update")})
	require.Equal(t, 200, s, "%v", b)
	assert.Len(t, b["permissions"], len(all)-1)
	assert.Contains(t, b["lockedPermissions"], "roles.update")
	assert.NotContains(t, b["lockedPermissions"], "company.read")

	// Un nuevo arranque (seeder) no le devuelve company.update.
	hasher, err := password.NewHasher(4)
	require.NoError(t, err)
	_, err = seed.Run(t.Context(), pool, baseCfg.Seed, hasher, quiet)
	require.NoError(t, err)
	_, b = call("GET", path, admin, nil)
	assert.Len(t, b["permissions"], len(all)-1, "el seeder respeta lo quitado")

	// Sin ADMIN activo no se tocan los permisos de ADMIN.
	newRole(t, admin, "admin_perm_gestor", "roles.read", "roles.update")
	_, gestor := activeUser(t, "admin.perm.gestor@test.local", "ADMIN_PERM_GESTOR")
	s, b = call("PUT", path, gestor, obj{"permissionIds": permIDs(t, admin, all...)})
	assert.Equal(t, 403, s)
	assert.Equal(t, "ADMIN_PROTECTED", code(b))

	s, _ = call("PUT", path, admin, obj{"permissionIds": permIDs(t, admin, all...)})
	require.Equal(t, 200, s)
}

func TestRoleInUse(t *testing.T) {
	skipShort(t)
	admin := adminToken(t)
	id := newRole(t, admin, "en_uso", "users.read")
	userID := newUser(t, admin, "en.uso@test.local", "EN_USO")
	path := fmt.Sprintf("/roles/%d", id)

	s, b := call("DELETE", path, admin, nil)
	assert.Equal(t, 409, s)
	assert.Equal(t, "ROLE_IN_USE", code(b))
	s, b = call("PUT", path, admin, obj{"status": false})
	assert.Equal(t, 409, s)
	assert.Equal(t, "ROLE_IN_USE", code(b))

	// Un usuario en la papelera no impide eliminar el rol.
	s, _ = call("DELETE", fmt.Sprintf("/users/%d", userID), admin, nil)
	require.Equal(t, 200, s)
	s, _ = call("DELETE", path, admin, nil)
	assert.Equal(t, 204, s)
}

func TestPermissionEscalation(t *testing.T) {
	skipShort(t)
	admin := adminToken(t)
	newRole(t, admin, "gestor_roles", "roles.read", "roles.create", "roles.update", "users.read")
	_, gestor := activeUser(t, "gestor.roles@test.local", "GESTOR_ROLES")

	s, b := call("POST", "/roles", gestor, obj{"name": "intento", "permissionIds": permIDs(t, admin, "users.read", "users.delete")})
	assert.Equal(t, 403, s)
	assert.Equal(t, "PERMISSION_ESCALATION", code(b), "no concede permisos que no tiene")

	s, b = call("POST", "/roles", gestor, obj{"name": "subordinado", "permissionIds": permIDs(t, admin, "users.read")})
	assert.Equal(t, 201, s, "%v", b)

	s, _ = call("DELETE", fmt.Sprintf("/roles/%d", int64(b["id"].(float64))), gestor, nil)
	assert.Equal(t, 403, s, "sin roles.delete")
}

func TestPermissionsAreReadOnly(t *testing.T) {
	skipShort(t)
	admin := adminToken(t)
	s, _ := call("POST", "/permissions", admin, obj{"name": "inventado.crear"})
	assert.Contains(t, []int{404, 405}, s, "los permisos nacen en el seeder, no por la API")

	s, b := call("GET", "/permissions?size=100", admin, nil)
	require.Equal(t, 200, s)
	names := map[any]bool{}
	for _, p := range b["content"].([]any) {
		names[p.(obj)["name"]] = true
	}
	for _, want := range []string{"users.restore", "roles.restore", "permissions.read"} {
		assert.True(t, names[want], want)
	}
}
