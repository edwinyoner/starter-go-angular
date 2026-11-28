package app_test

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateUser(t *testing.T) {
	skipShort(t)
	admin := adminToken(t)
	newRole(t, admin, "alta_gestor", "users.read", "users.create")
	base := obj{"firstName": "Lucía", "lastName": "Prueba", "password": defaultPass, "roles": []string{"ALTA_GESTOR"}}
	with := func(kv ...any) obj {
		o := obj{}
		for k, v := range base {
			o[k] = v
		}
		for i := 0; i < len(kv); i += 2 {
			o[kv[i].(string)] = kv[i+1]
		}
		return o
	}

	s, b := call("POST", "/users", admin, with("email", "Lucia.Alta@test.local", "phoneNumber", "987654321"))
	require.Equal(t, 201, s, "%v", b)
	assert.Equal(t, false, b["status"], "nace inactivo")
	assert.Equal(t, false, b["emailVerified"], "y sin verificar")
	assert.Equal(t, "ALTA_GESTOR", b["roles"].([]any)[0].(obj)["name"])
	assert.Empty(t, mailbox.all("lucia.alta@test.local"), "crear no envía correo")
	id := int64(b["id"].(float64))

	s, b = call("POST", "/users", admin, with("email", "LUCIA.ALTA@TEST.LOCAL"))
	assert.Equal(t, 409, s)
	assert.Equal(t, "EMAIL_TAKEN", code(b), "único sin distinguir mayúsculas")

	s, _ = call("DELETE", fmt.Sprintf("/users/%d", id), admin, nil)
	require.Equal(t, 200, s)
	s, b = call("POST", "/users", admin, with("email", "lucia.alta@test.local"))
	assert.Equal(t, 409, s)
	assert.Equal(t, "EMAIL_IN_TRASH", code(b), "la unicidad incluye la papelera")

	for name, body := range map[string]obj{
		"teléfono con prefijo": with("email", "x1@test.local", "phoneNumber", "+51 987 654 321"),
		"sin roles":            with("email", "x2@test.local", "roles", []string{}),
		"rol inexistente":      with("email", "x3@test.local", "roles", []string{"NO_EXISTE"}),
		"contraseña débil":     with("email", "x4@test.local", "password", "123456"),
		"correo inválido":      with("email", "no-es-correo"),
	} {
		s, _ := call("POST", "/users", admin, body)
		assert.Equal(t, 400, s, name)
	}

	_, gestor := activeUser(t, "alta.gestor@test.local", "ALTA_GESTOR")
	s, b = call("POST", "/users", gestor, with("email", "x5@test.local", "roles", []string{"ADMIN"}))
	assert.Equal(t, 403, s)
	assert.Equal(t, "ADMIN_PROTECTED", code(b), "solo un ADMIN activo concede ADMIN")
}

func TestUserProtections(t *testing.T) {
	skipShort(t)
	admin := adminToken(t)
	_, me := call("GET", "/users/me", admin, nil)
	adminID := int64(me["id"].(float64))
	newRole(t, admin, "prot_gestor", "users.read", "users.update", "users.delete")
	gestorID, gestor := activeUser(t, "prot.gestor@test.local", "PROT_GESTOR")

	cases := []struct {
		name, method, path, token string
		body                      obj
		code                      string
	}{
		{"desactivarse a sí mismo", "PUT", fmt.Sprintf("/users/%d", adminID), admin, obj{"status": false}, "SELF_ACTION"},
		{"eliminarse a sí mismo", "DELETE", fmt.Sprintf("/users/%d", adminID), admin, nil, "SELF_ACTION"},
		{"cambiarse los roles", "PUT", fmt.Sprintf("/users/%d", gestorID), gestor, obj{"roles": []string{"ADMIN"}}, "SELF_ACTION"},
		{"cambiarse el correo", "PUT", fmt.Sprintf("/users/%d", gestorID), gestor, obj{"email": "otro@test.local"}, "SELF_ACTION"},
		{"gestor edita al ADMIN", "PUT", fmt.Sprintf("/users/%d", adminID), gestor, obj{"firstName": "Hack"}, "ADMIN_PROTECTED"},
		{"gestor elimina al ADMIN", "DELETE", fmt.Sprintf("/users/%d", adminID), gestor, nil, "ADMIN_PROTECTED"},
	}
	for _, tc := range cases {
		s, b := call(tc.method, tc.path, tc.token, tc.body)
		assert.Equal(t, 403, s, tc.name)
		assert.Equal(t, tc.code, code(b), tc.name)
	}

	// Con ADMIN activo puede sumarse roles, pero nunca quitarse ADMIN.
	s, b := call("PUT", fmt.Sprintf("/users/%d", adminID), admin, obj{"roles": []string{"PROT_GESTOR"}})
	assert.Equal(t, 403, s)
	assert.Equal(t, "ADMIN_ROLE_LOCKED", code(b))
	s, b = call("PUT", fmt.Sprintf("/users/%d", adminID), admin, obj{"roles": []string{"ADMIN", "PROT_GESTOR"}})
	require.Equal(t, 200, s, "%v", b)
	assert.Len(t, b["roles"], 2)
	s, _ = call("PUT", fmt.Sprintf("/users/%d", adminID), admin, obj{"roles": []string{"ADMIN"}})
	require.Equal(t, 200, s)

	// Editar el nombre propio sí se permite, aunque el formulario reenvíe los
	// mismos roles y estado.
	s, b = call("PUT", fmt.Sprintf("/users/%d", gestorID), gestor, obj{"firstName": "Gestor Editado", "roles": []string{"PROT_GESTOR"}, "status": true})
	assert.Equal(t, 200, s, "%v", b)
	assert.Equal(t, "Gestor Editado", b["firstName"])
}

func TestUserList(t *testing.T) {
	skipShort(t)
	admin := adminToken(t)
	newRole(t, admin, "lista_rol", "users.read")
	s, _ := call("POST", "/users", admin, obj{"firstName": "José", "lastName": "Núñez Lista", "email": "jose.lista@test.local",
		"password": defaultPass, "roles": []string{"LISTA_ROL"}})
	require.Equal(t, 201, s)

	s, b := call("GET", "/users?search=jose%20nunez", admin, nil)
	require.Equal(t, 200, s)
	assert.EqualValues(t, 1, b["totalElements"], "búsqueda sin tildes y con todas las palabras")
	for _, k := range []string{"content", "pageNumber", "pageSize", "totalElements", "totalPages"} {
		assert.Contains(t, b, k)
	}

	s, b = call("GET", "/users?search=lista&emailVerified=false&status=false&sortBy=createdAt&sortDirection=desc", admin, nil)
	require.Equal(t, 200, s)
	assert.EqualValues(t, 1, b["totalElements"])

	s, b = call("GET", "/users?sortBy=password_hash", admin, nil)
	assert.Equal(t, 400, s, "el orden solo admite columnas de una lista blanca")
	assert.Contains(t, b["validationErrors"], "sortBy")
	s, _ = call("GET", "/users?size=101", admin, nil)
	assert.Equal(t, 400, s)

	_, lector := activeUser(t, "lista.lector@test.local", "LISTA_ROL")
	s, _ = call("GET", "/users?deleted=true", lector, nil)
	assert.Equal(t, 403, s, "la papelera pide users.restore")
}

func TestProfileAndPassword(t *testing.T) {
	skipShort(t)
	_, token := activeUser(t, "perfil.dani@test.local", "ADMIN")

	s, b := call("PUT", "/auth/profile", token, obj{"firstName": "Dani", "lastName": "Perfil", "phoneNumber": "912345678",
		"profilePicture": "javascript:alert(1)"})
	require.Equal(t, 200, s, "%v", b)
	assert.Equal(t, "Dani", b["firstName"])
	assert.Nil(t, b["profilePicture"], "la foto no se cambia por URL")

	// Con cualquier rol activo, el correo propio se cambia desde el perfil.
	admin := adminToken(t)
	newRole(t, admin, "perfil_lector", "users.read")
	_, lector := activeUser(t, "perfil.lector@test.local", "PERFIL_LECTOR")
	// Mismo correo (otras mayúsculas): no es un cambio, la sesión sigue.
	s, _ = call("PUT", "/auth/profile", lector, obj{"firstName": "Leo", "lastName": "Lector", "email": "PERFIL.LECTOR@test.local"})
	assert.Equal(t, 200, s)
	// Un correo de otra cuenta no se acepta.
	s, b = call("PUT", "/auth/profile", lector, obj{"firstName": "Leo", "lastName": "Lector", "email": adminEmail})
	assert.Equal(t, 409, s)
	assert.Equal(t, "EMAIL_TAKEN", code(b))
	s, b = call("PUT", "/auth/profile", lector, obj{"firstName": "Leo", "lastName": "Lector", "email": "otro.lector@test.local"})
	require.Equal(t, 200, s, "%v", b)
	assert.Equal(t, false, b["emailVerified"])
	s, b = call("GET", "/users/me", lector, nil)
	assert.Equal(t, 401, s)
	assert.Equal(t, "EMAIL_CHANGED", code(b))

	s, b = call("POST", "/auth/change-password", token, obj{"currentPassword": "Mala@Clave123", "newPassword": "Nueva@Clave123", "confirmPassword": "Nueva@Clave123"})
	assert.Equal(t, 400, s)
	assert.Contains(t, b["validationErrors"], "currentPassword")

	s, _ = call("POST", "/auth/change-password", token, obj{"currentPassword": defaultPass, "newPassword": "Nueva@Clave123", "confirmPassword": "Nueva@Clave123"})
	require.Equal(t, 200, s)
	s, b = call("GET", "/users/me", token, nil)
	assert.Equal(t, 401, s)
	assert.Equal(t, "PASSWORD_CHANGED", code(b))
	token = login(t, "perfil.dani@test.local", "Nueva@Clave123")["accessToken"].(string)
	_, ok := mailbox.waitFor("perfil.dani@test.local", "password_changed")
	assert.True(t, ok, "aviso de contraseña cambiada")

	// También con ADMIN activo cambia su propio correo: queda sin verificar y la sesión se cierra.
	s, b = call("PUT", "/auth/profile", token, obj{"firstName": "Dani", "lastName": "Perfil", "email": "perfil.dani2@test.local"})
	require.Equal(t, 200, s, "%v", b)
	assert.Equal(t, "perfil.dani2@test.local", b["email"])
	assert.Equal(t, false, b["emailVerified"])
	s, b = call("GET", "/users/me", token, nil)
	assert.Equal(t, 401, s)
	assert.Equal(t, "EMAIL_CHANGED", code(b))
	_, ok = mailbox.waitFor("perfil.dani@test.local", "email_changed")
	assert.True(t, ok, "aviso al correo anterior")
}

func pngBytes(w, h int) []byte {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h)))
	return b.Bytes()
}

func TestProfilePicture(t *testing.T) {
	skipShort(t)
	admin := adminToken(t)
	newRole(t, admin, "foto_lector", "users.read")
	userID, token := activeUser(t, "foto.eva@test.local", "FOTO_LECTOR")
	avatars := filepath.Join(baseCfg.Storage.Dir, "avatars")
	countFiles := func() int {
		entries, _ := os.ReadDir(avatars)
		n := 0
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), fmt.Sprintf("%d-", userID)) {
				n++
			}
		}
		return n
	}

	s, b := upload("PUT", "/auth/profile/picture", token, pngBytes(1200, 800))
	require.Equal(t, 200, s, "%v", b)
	url1 := b["profilePicture"].(string)
	assert.True(t, strings.HasPrefix(url1, "http://api.test/uploads/avatars/"), url1)
	assert.Equal(t, 1, countFiles())

	// La API sirve la foto (la URL pública apunta a otro dominio; aquí se pide al servidor de prueba).
	res, err := http.Get(api.URL + strings.TrimPrefix(url1, "http://api.test"))
	require.NoError(t, err)
	res.Body.Close()
	assert.Equal(t, 200, res.StatusCode)
	assert.Equal(t, "image/png", res.Header.Get("Content-Type"))

	s, b = upload("PUT", "/auth/profile/picture", token, pngBytes(50, 50))
	require.Equal(t, 200, s)
	assert.NotEqual(t, url1, b["profilePicture"])
	assert.Equal(t, 1, countFiles(), "la foto anterior se borra")

	s, b = upload("PUT", "/auth/profile/picture", token, []byte("<html><script>alert(1)</script></html>"))
	assert.Equal(t, 400, s)
	assert.Contains(t, b["validationErrors"], "file")

	// La foto solo la cambia su dueño: ni siquiera ADMIN (con todos los
	// permisos) puede subir ni quitar la de otro usuario.
	_, before := call("GET", fmt.Sprintf("/users/%d", userID), admin, nil)
	s, _ = upload("PUT", fmt.Sprintf("/users/%d/picture", userID), admin, pngBytes(10, 10))
	assert.Equal(t, 404, s, "no existe ruta para cambiar la foto de otro")
	s, _ = call("DELETE", fmt.Sprintf("/users/%d/picture", userID), admin, nil)
	assert.Equal(t, 404, s, "no existe ruta para quitar la foto de otro")
	_, after := call("GET", fmt.Sprintf("/users/%d", userID), admin, nil)
	assert.Equal(t, before["profilePicture"], after["profilePicture"], "la foto del dueño sigue igual")
	assert.Equal(t, 1, countFiles())

	s, b = call("DELETE", "/auth/profile/picture", token, nil)
	require.Equal(t, 200, s)
	assert.Nil(t, b["profilePicture"])
	assert.Equal(t, 0, countFiles())
}
