package permissions

import (
	"slices"
	"strings"
)

// Catálogo de permisos del sistema. Es la ÚNICA fuente de permisos: no se
// crean ni editan desde la interfaz (son de solo lectura). El seeder los
// sincroniza con la base en cada arranque.
//
// Cómo agregar un módulo de negocio de un cliente (p. ej. "productos"):
//  1. Agregar sus permisos aquí: productos.create, productos.read, ...
//  2. Si el módulo tiene papelera, agregar también productos.restore.
//  3. Reiniciar la API: el seeder los crea y se los concede a ADMIN.
//  4. Proteger sus rutas con authz.Require("productos.read"), etc.
//
// Convención de nombres: "<modulo>.<accion>", en minúsculas.

// CoreModules son los módulos que administran el acceso al sistema. Sus
// permisos no se le pueden quitar al rol ADMIN: sin ellos nadie podría volver
// a dar ni quitar acceso (decisión del proyecto).
var CoreModules = []string{"users", "roles", "permissions"}

// IsCore indica si un permiso ("<modulo>.<accion>") es de un módulo central.
func IsCore(name string) bool {
	module, _, _ := strings.Cut(name, ".")
	return slices.Contains(CoreModules, module)
}

// Definition es un permiso del catálogo.
type Definition struct {
	Name        string
	Description string
}

// Nombres usados por el código (evita errores de tipeo en las rutas).
const (
	UsersCreate  = "users.create"
	UsersRead    = "users.read"
	UsersUpdate  = "users.update"
	UsersDelete  = "users.delete"
	UsersRestore = "users.restore"

	RolesCreate  = "roles.create"
	RolesRead    = "roles.read"
	RolesUpdate  = "roles.update"
	RolesDelete  = "roles.delete"
	RolesRestore = "roles.restore"

	PermissionsRead = "permissions.read"

	CompanyRead   = "company.read"
	CompanyUpdate = "company.update"

	AuditRead = "audit.read"
)

// Catalog lista todos los permisos en el orden en que se muestran.
var Catalog = []Definition{
	{UsersCreate, "Crear nuevos usuarios en el sistema"},
	{UsersRead, "Ver información de usuarios"},
	{UsersUpdate, "Actualizar información de usuarios"},
	{UsersDelete, "Eliminar usuarios del sistema"},
	{UsersRestore, "Ver usuarios eliminados y restaurarlos"},

	{RolesCreate, "Crear nuevos roles"},
	{RolesRead, "Ver información de roles"},
	{RolesUpdate, "Actualizar roles existentes"},
	{RolesDelete, "Eliminar roles del sistema"},
	{RolesRestore, "Ver roles eliminados y restaurarlos"},

	{PermissionsRead, "Ver información de permisos"},

	// Empresa: una sola, no se crea ni se elimina (sin create, delete ni restore).
	{CompanyRead, "Ver los datos de la empresa"},
	{CompanyUpdate, "Actualizar los datos y el logo de la empresa"},

	// Auditoría: solo lectura; el registro no se edita ni se borra.
	{AuditRead, "Ver el registro de auditoría: quién hizo qué y cuándo"},
}
