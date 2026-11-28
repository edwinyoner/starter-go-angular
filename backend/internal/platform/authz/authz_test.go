package authz

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

// serve monta una ruta con el middleware y un Principal opcional.
func serve(p *Principal, mw gin.HandlerFunc) (int, string) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/x", func(c *gin.Context) {
		if p != nil {
			Set(c, *p)
		}
		c.Next()
	}, mw, func(c *gin.Context) { c.Status(http.StatusOK) })
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/x", nil))
	return w.Code, w.Body.String()
}

func TestRequire(t *testing.T) {
	gestor := &Principal{UserID: 2, RoleName: "GESTOR", Permissions: []string{"users.read", "users.update"}}

	code, body := serve(nil, Require("users.read"))
	assert.Equal(t, http.StatusUnauthorized, code)
	assert.Contains(t, body, "SESSION_EXPIRED")

	code, _ = serve(gestor, Require("users.read", "users.update"))
	assert.Equal(t, http.StatusOK, code)

	code, body = serve(gestor, Require("users.read", "users.delete"))
	assert.Equal(t, http.StatusForbidden, code, "exige TODOS")
	assert.Contains(t, body, "PERMISSION_DENIED")

	// El nombre del rol no da permisos: se protege por permiso, nunca por rol.
	adminSinPermiso := &Principal{UserID: 1, RoleName: AdminRole}
	code, _ = serve(adminSinPermiso, Require("users.read"))
	assert.Equal(t, http.StatusForbidden, code)
}

func TestRequireAny(t *testing.T) {
	lector := &Principal{Permissions: []string{"users.read"}}
	code, _ := serve(lector, RequireAny("roles.read", "users.read"))
	assert.Equal(t, http.StatusOK, code)
	code, _ = serve(lector, RequireAny("roles.read", "roles.update"))
	assert.Equal(t, http.StatusForbidden, code)
	code, _ = serve(nil, RequireAny("users.read"))
	assert.Equal(t, http.StatusUnauthorized, code)
}

func TestIsActiveAdmin(t *testing.T) {
	assert.True(t, Principal{RoleName: "ADMIN"}.IsActiveAdmin())
	assert.False(t, Principal{RoleName: "GESTOR"}.IsActiveAdmin(), "tener ADMIN asignado no basta: debe ser el rol activo")
}
