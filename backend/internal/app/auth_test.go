package app_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLogin(t *testing.T) {
	skipShort(t)
	newRole(t, adminToken(t), "login_gestor", "users.read")
	_, _ = activeUser(t, "login.ana@test.local", "LOGIN_GESTOR")

	t.Run("contraseña incorrecta y correo inexistente responden igual", func(t *testing.T) {
		s1, b1 := call("POST", "/auth/login", "", obj{"email": "login.ana@test.local", "password": "Otra@Clave123", "selectedRole": "ADMIN"})
		s2, b2 := call("POST", "/auth/login", "", obj{"email": "nadie@test.local", "password": "Otra@Clave123", "selectedRole": "ADMIN"})
		assert.Equal(t, 401, s1)
		assert.Equal(t, "INVALID_CREDENTIALS", code(b1))
		assert.Equal(t, s1, s2)
		assert.Equal(t, b1["message"], b2["message"], "no se revela qué correos existen")
	})
	t.Run("roles públicos para la pantalla de login", func(t *testing.T) {
		s, b := call("GET", "/auth/login-roles", "", nil)
		assert.Equal(t, 200, s)
		assert.NotNil(t, b) // es una lista; basta con que responda sin sesión
	})
	t.Run("sin rol elegido no se entra", func(t *testing.T) {
		for _, role := range []any{nil, "", "   "} {
			body := obj{"email": "login.ana@test.local", "password": defaultPass}
			if role != nil {
				body["selectedRole"] = role
			}
			s, b := call("POST", "/auth/login", "", body)
			assert.Equal(t, 400, s, "rol %q: %v", role, b)
			assert.Contains(t, b["validationErrors"], "selectedRole", "rol %q", role)
			assert.Nil(t, b["accessToken"])
		}
	})
	t.Run("elegir un rol que no tiene", func(t *testing.T) {
		s, b := call("POST", "/auth/login", "", obj{"email": "login.ana@test.local", "password": defaultPass, "selectedRole": "ADMIN"})
		assert.Equal(t, 403, s)
		assert.Equal(t, "ROLE_NOT_ASSIGNED", code(b))
	})
	t.Run("login correcto y /users/me con permisos en vivo", func(t *testing.T) {
		b := login(t, "login.ana@test.local", defaultPass)
		assert.Equal(t, "LOGIN_GESTOR", b["activeRole"])
		assert.Equal(t, "Bearer", b["tokenType"])
		s, me := call("GET", "/users/me", b["accessToken"].(string), nil)
		require.Equal(t, 200, s)
		assert.Equal(t, "LOGIN_GESTOR", me["activeRole"])
		assert.ElementsMatch(t, []any{"users.read"}, me["activePermissions"])
	})
	t.Run("sin token o con token falso", func(t *testing.T) {
		s, b := call("GET", "/users/me", "", nil)
		assert.Equal(t, 401, s)
		assert.Equal(t, "SESSION_EXPIRED", code(b))
		s, _ = call("GET", "/users/me", "no.es.jwt", nil)
		assert.Equal(t, 401, s)
	})
}

func TestRefreshRotation(t *testing.T) {
	skipShort(t)
	id, _ := activeUser(t, "refresh.beto@test.local", "ADMIN")
	first := login(t, "refresh.beto@test.local", defaultPass)
	r1 := first["refreshToken"].(string)

	s, b := call("POST", "/auth/refresh", "", obj{"refreshToken": r1})
	require.Equal(t, 200, s, "%v", b)
	r2 := b["refreshToken"].(string)
	assert.NotEqual(t, r1, r2, "cada renovación entrega un refresh nuevo")
	assert.Equal(t, "ADMIN", b["activeRole"], "el refresh conserva el rol activo")

	// Dos pestañas renuevan a la vez con el mismo token: dentro de la ventana
	// de gracia la segunda no cierra la sesión.
	s, b = call("POST", "/auth/refresh", "", obj{"refreshToken": r1})
	require.Equal(t, 200, s, "ventana de gracia: %v", b)
	r3 := b["refreshToken"].(string)

	// Pasada la ventana, reusar un token rotado se trata como robo: se revoca
	// toda la familia, incluido el más reciente.
	exec(t, `UPDATE refresh_tokens SET revoked_at = now() - interval '1 minute'
	         WHERE user_id = $1 AND replaced_by_id IS NOT NULL`, id)
	s, _ = call("POST", "/auth/refresh", "", obj{"refreshToken": r1})
	assert.Equal(t, 401, s, "reuso tardío")
	s, _ = call("POST", "/auth/refresh", "", obj{"refreshToken": r3})
	assert.Equal(t, 401, s, "la familia entera quedó revocada")
	_ = r2
}

func TestLogout(t *testing.T) {
	skipShort(t)
	_, _ = activeUser(t, "logout.caro@test.local", "ADMIN")
	r := login(t, "logout.caro@test.local", defaultPass)["refreshToken"].(string)

	s, _ := call("POST", "/auth/logout", "", obj{"refreshToken": r})
	assert.Equal(t, 200, s)
	s, _ = call("POST", "/auth/logout", "", obj{"refreshToken": r})
	assert.Equal(t, 200, s, "cerrar sesión dos veces no es error")
	s, _ = call("POST", "/auth/refresh", "", obj{"refreshToken": r})
	assert.Equal(t, 401, s, "un refresh cerrado no renueva")
}

func TestSessionEndReasons(t *testing.T) {
	skipShort(t)
	admin := adminToken(t)
	newRole(t, admin, "fin_uno", "users.read")
	newRole(t, admin, "fin_dos", "users.read")

	t.Run("cuenta desactivada", func(t *testing.T) {
		id, token := activeUser(t, "fin.desactivada@test.local", "FIN_UNO")
		s, _ := call("PUT", fmt.Sprintf("/users/%d", id), admin, obj{"status": false})
		require.Equal(t, 200, s)
		s, b := call("GET", "/users/me", token, nil)
		assert.Equal(t, 401, s)
		assert.Equal(t, "ACCOUNT_DISABLED", code(b))
	})
	t.Run("cuenta eliminada", func(t *testing.T) {
		id, token := activeUser(t, "fin.eliminada@test.local", "FIN_UNO")
		s, _ := call("DELETE", fmt.Sprintf("/users/%d", id), admin, nil)
		require.Equal(t, 200, s)
		_, b := call("GET", "/users/me", token, nil)
		assert.Equal(t, "ACCOUNT_DELETED", code(b))
	})
	t.Run("le quitan el rol con el que entró", func(t *testing.T) {
		id, _ := activeUser(t, "fin.rol@test.local", "FIN_UNO", "FIN_DOS")
		token := func() string {
			s, b := call("POST", "/auth/login", "", obj{"email": "fin.rol@test.local", "password": defaultPass, "selectedRole": "FIN_UNO"})
			require.Equal(t, 200, s)
			return b["accessToken"].(string)
		}()
		s, _ := call("PUT", fmt.Sprintf("/users/%d", id), admin, obj{"roles": []string{"FIN_DOS"}})
		require.Equal(t, 200, s)
		_, b := call("GET", "/users/me", token, nil)
		assert.Equal(t, "ROLE_REMOVED", code(b))
	}) // Base recreada (o respaldo restaurado) con el mismo JWT_SECRET: un token
	// viejo del navegador trae un id que ahora es de OTRA cuenta, creada
	// después. No debe abrirla. Se simula moviendo created_at al futuro.
	t.Run("token emitido antes de que existiera la cuenta", func(t *testing.T) {
		id, token := activeUser(t, "fin.recreada@test.local", "FIN_UNO")
		_, err := pool.Exec(context.Background(), `UPDATE users SET created_at = now() + interval '1 second' WHERE id = $1`, id)
		require.NoError(t, err)
		s, b := call("GET", "/users/me", token, nil)
		assert.Equal(t, 401, s)
		assert.Equal(t, "SESSION_EXPIRED", code(b))
	})
}

func TestLivePermissions(t *testing.T) {
	skipShort(t)
	admin := adminToken(t)
	roleID := newRole(t, admin, "vivo_lector", "users.read")
	_, token := activeUser(t, "vivo.lector@test.local", "VIVO_LECTOR")

	s, _ := call("GET", "/users", token, nil)
	require.Equal(t, 200, s)

	// Quitar el permiso aplica en la siguiente petición, sin esperar a que
	// venza el token: los permisos no viajan en el JWT.
	s, b := call("PUT", fmt.Sprintf("/roles/%d", roleID), admin, obj{"permissionIds": permIDs(t, admin, "roles.read")})
	require.Equal(t, 200, s, "%v", b)
	s, b = call("GET", "/users", token, nil)
	assert.Equal(t, 403, s)
	assert.Equal(t, "PERMISSION_DENIED", code(b))
	_, me := call("GET", "/users/me", token, nil)
	assert.ElementsMatch(t, []any{"roles.read"}, me["activePermissions"])
}

func TestSwitchRole(t *testing.T) {
	skipShort(t)
	admin := adminToken(t)
	supID := newRole(t, admin, "SWITCH_SUP", "users.read")
	opID := newRole(t, admin, "SWITCH_OP", "roles.read")
	offID := newRole(t, admin, "SWITCH_OFF", "roles.read")
	uid, _ := activeUser(t, "switch.dani@test.local", "SWITCH_SUP", "SWITCH_OP", "SWITCH_OFF")
	exec(t, `UPDATE roles SET status = false WHERE id = $1`, offID)

	start := login(t, "switch.dani@test.local", defaultPass) // entra con SWITCH_SUP (primer rol)
	require.Equal(t, "SWITCH_SUP", start["activeRole"])
	access, refresh := start["accessToken"].(string), start["refreshToken"].(string)
	// La sesión es "recordada" o no según su vencimiento: cambiar de rol debe conservarlo.
	var expiresBefore string
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT expires_at::text FROM refresh_tokens WHERE user_id = $1 AND revoked_at IS NULL`, uid).Scan(&expiresBefore))

	t.Run("sin sesión no se puede", func(t *testing.T) {
		s, b := call("POST", "/auth/switch-role", "", obj{"refreshToken": refresh, "roleId": opID})
		assert.Equal(t, 401, s)
		assert.Equal(t, "SESSION_EXPIRED", code(b))
	})
	t.Run("un rol que no tiene o desactivado: 403 y la sesión sigue", func(t *testing.T) {
		for _, id := range []int64{offID, 1} { // 1 = ADMIN
			s, b := call("POST", "/auth/switch-role", access, obj{"refreshToken": refresh, "roleId": id})
			assert.Equal(t, 403, s, "rol %d: %v", id, b)
			assert.Equal(t, "ROLE_NOT_ASSIGNED", code(b))
		}
		s, me := call("GET", "/users/me", access, nil)
		require.Equal(t, 200, s)
		// El panel apaga en el selector los roles desactivados.
		active := map[string]any{}
		for _, r := range me["roles"].([]any) {
			active[r.(obj)["name"].(string)] = r.(obj)["active"]
		}
		assert.Equal(t, map[string]any{"SWITCH_SUP": true, "SWITCH_OP": true, "SWITCH_OFF": false}, active)
	})
	t.Run("el mismo rol activo: 400", func(t *testing.T) {
		s, b := call("POST", "/auth/switch-role", access, obj{"refreshToken": refresh, "roleId": supID})
		assert.Equal(t, 400, s)
		assert.Contains(t, b["validationErrors"], "roleId")
	})
	t.Run("el refresh de otra persona no sirve", func(t *testing.T) {
		other := login(t, adminEmail, adminPassword)["refreshToken"].(string)
		s, b := call("POST", "/auth/switch-role", access, obj{"refreshToken": other, "roleId": opID})
		assert.Equal(t, 401, s)
		assert.Equal(t, "SESSION_EXPIRED", code(b))
		s, _ = call("POST", "/auth/refresh", "", obj{"refreshToken": other})
		assert.Equal(t, 200, s, "la sesión ajena no se toca")
	})

	var next obj
	t.Run("cambia el rol, los permisos y cierra la sesión anterior", func(t *testing.T) {
		s, b := call("POST", "/auth/switch-role", access, obj{"refreshToken": refresh, "roleId": opID})
		require.Equal(t, 200, s, "%v", b)
		next = b
		assert.Equal(t, "SWITCH_OP", b["activeRole"])
		assert.NotEqual(t, refresh, b["refreshToken"])

		s, me := call("GET", "/users/me", b["accessToken"].(string), nil)
		require.Equal(t, 200, s)
		assert.Equal(t, "SWITCH_OP", me["activeRole"])
		assert.ElementsMatch(t, []any{"roles.read"}, me["activePermissions"])

		s, _ = call("POST", "/auth/refresh", "", obj{"refreshToken": refresh})
		assert.Equal(t, 401, s, "el refresh anterior ya no abre la sesión")
		s, r := call("POST", "/auth/refresh", "", obj{"refreshToken": b["refreshToken"]})
		require.Equal(t, 200, s)
		assert.Equal(t, "SWITCH_OP", r["activeRole"], "el refresh conserva el rol nuevo")
		next = r

		var expiresAfter string
		require.NoError(t, pool.QueryRow(context.Background(),
			`SELECT expires_at::text FROM refresh_tokens WHERE user_id = $1 AND revoked_at IS NULL`, uid).Scan(&expiresAfter))
		assert.Equal(t, expiresBefore, expiresAfter, "cambiar de rol no alarga la sesión")
	})
	t.Run("queda en la auditoría", func(t *testing.T) {
		var role, changes string
		require.NoError(t, pool.QueryRow(context.Background(), `
			SELECT active_role, changes::text FROM audit_logs
			WHERE action = 'auth.role_switch' AND actor_id = $1 ORDER BY id DESC LIMIT 1`, uid).Scan(&role, &changes))
		assert.Equal(t, "SWITCH_SUP", role, "el actor figura con el rol que tenía")
		assert.JSONEq(t, `{"active_role": ["SWITCH_SUP", "SWITCH_OP"]}`, changes)
	})
	t.Run("puede volver al rol anterior", func(t *testing.T) {
		s, b := call("POST", "/auth/switch-role", next["accessToken"].(string), obj{"refreshToken": next["refreshToken"], "roleId": supID})
		require.Equal(t, 200, s, "%v", b)
		assert.Equal(t, "SWITCH_SUP", b["activeRole"])
	})
}
