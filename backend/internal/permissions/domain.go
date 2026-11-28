// Package permissions expone el catálogo de permisos (solo lectura).
package permissions

import (
	"strings"
	"time"
)

// Permission es un permiso de la base.
type Permission struct {
	ID          int64
	Name        string
	Description *string
	CreatedAt   time.Time
}

// Module devuelve el prefijo del permiso ("users.create" -> "users"). La
// matriz de permisos del panel agrupa por este valor.
func (p Permission) Module() string {
	module, _, _ := strings.Cut(p.Name, ".")
	return module
}
