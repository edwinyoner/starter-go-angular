// Package authz define quién hace la petición (Principal) y la protección de
// rutas por permiso.
//
// Por qué vive en platform y no en auth: cualquier módulo (users, roles, los
// módulos de negocio de cada cliente) necesita proteger sus rutas. Si
// dependieran del paquete auth, quedarían acoplados a cómo se autentica. Así,
// auth solo "llena" el Principal y el resto solo lo lee.
package authz

import (
	"slices"

	"github.com/gin-gonic/gin"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/httpx"
)

// Principal es el usuario autenticado de la petición en curso.
type Principal struct {
	UserID      int64
	Email       string
	RoleID      int64  // rol activo elegido en el login
	RoleName    string // nombre del rol activo
	Permissions []string
}

// Has indica si el rol activo concede el permiso. Se protege siempre por
// permiso y nunca por nombre de rol: así un rol nuevo creado desde la interfaz
// funciona sin tocar código.
func (p Principal) Has(permission string) bool {
	return slices.Contains(p.Permissions, permission)
}

const contextKey = "authz.principal"

// Set guarda el Principal en el contexto de Gin (lo llama el middleware de auth).
func Set(c *gin.Context, p Principal) { c.Set(contextKey, p) }

// FromContext devuelve el Principal. ok=false si la ruta no pasó por la
// autenticación (error de configuración de rutas).
func FromContext(c *gin.Context) (Principal, bool) {
	v, ok := c.Get(contextKey)
	if !ok {
		return Principal{}, false
	}
	p, ok := v.(Principal)
	return p, ok
}

// Require exige TODOS los permisos indicados. Va después del middleware de
// autenticación:
//
//	g.GET("", authz.Require("users.read"), h.list)
func Require(permissions ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, ok := FromContext(c)
		if !ok {
			httpx.Fail(c, httpx.Unauthorized("Debes iniciar sesión").WithCode("SESSION_EXPIRED"))
			return
		}
		for _, perm := range permissions {
			if !p.Has(perm) {
				httpx.Fail(c, httpx.Forbidden("No tienes permiso para realizar esta acción").WithCode("PERMISSION_DENIED"))
				return
			}
		}
		c.Next()
	}
}

// RequireAny exige AL MENOS UNO de los permisos. Útil para listas de apoyo
// (p. ej. el selector de roles lo necesita tanto quien gestiona roles como
// quien gestiona usuarios).
func RequireAny(permissions ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, ok := FromContext(c)
		if !ok {
			httpx.Fail(c, httpx.Unauthorized("Debes iniciar sesión").WithCode("SESSION_EXPIRED"))
			return
		}
		for _, perm := range permissions {
			if p.Has(perm) {
				c.Next()
				return
			}
		}
		httpx.Fail(c, httpx.Forbidden("No tienes permiso para realizar esta acción").WithCode("PERMISSION_DENIED"))
	}
}

// AdminRole es el nombre del rol del sistema con acceso total. Solo se usa
// para las reglas de protección de cuentas ADMIN (quién puede administrar a un
// ADMIN), nunca para autorizar rutas: las rutas se protegen por permiso.
const AdminRole = "ADMIN"

// IsActiveAdmin indica si la sesión actual entró con el rol ADMIN.
func (p Principal) IsActiveAdmin() bool { return p.RoleName == AdminRole }
