// Package audit registra quién hizo qué, cuándo y desde dónde (tabla
// audit_logs).
//
// Cómo se usa desde un módulo:
//
//	return tx.Audit(ctx, audit.Entry{
//		Action: "user.update", Entity: "users", EntityID: &id,
//		Changes: audit.Changes{}.Set("email", before.Email, after.Email),
//	})
//
// Decisiones:
//   - El registro se escribe DENTRO de la transacción del cambio: si la
//     auditoría falla, el cambio se deshace, y al revés. Nunca queda un cambio
//     sin rastro ni un rastro de algo que no pasó.
//   - Quién y desde dónde (actor, perfil, IP, navegador) viajan en el
//     context.Context de la petición: el middleware de la API pone la IP y el
//     navegador, y la autenticación agrega al actor. Así los servicios no
//     tienen que recibir esos datos en cada función.
//   - Changes guarda solo lo que cambió, como [antes, después]. Nunca
//     contraseñas, hashes ni tokens: quien lo agrega decide qué campos van.
package audit

import (
	"context"
	"encoding/json"
	"reflect"

	"github.com/gin-gonic/gin"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/database/db"
)

// Entry es una acción a registrar.
type Entry struct {
	Action   string // "<entidad>.<acción>": user.create, role.update, auth.login...
	Entity   string // tabla afectada: users, roles, company...
	EntityID *int64
	Changes  Changes
}

// Changes son los campos que cambiaron: nombre -> [antes, después]. También
// admite datos de contexto con Note (p. ej. el perfil con el que se entró).
type Changes map[string]any

// Set agrega el campo solo si cambió. Los punteros se comparan por su valor
// (nil y una cadena vacía se tratan como distintos a propósito: "sin
// teléfono" y "teléfono vacío" no son lo mismo en la base).
func (c Changes) Set(field string, before, after any) Changes {
	b, a := deref(before), deref(after)
	if !reflect.DeepEqual(b, a) {
		c[field] = [2]any{b, a}
	}
	return c
}

// Note agrega un dato de contexto que no es un antes/después.
func (c Changes) Note(key string, value any) Changes {
	c[key] = deref(value)
	return c
}

func deref(v any) any {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil
		}
		return rv.Elem().Interface()
	}
	return v
}

// --- Quién y desde dónde (viaja en el contexto de la petición) ---

type meta struct {
	actorID    *int64
	actorEmail string
	activeRole string
	ip         string
	userAgent  string
}

type ctxKey struct{}

func from(ctx context.Context) meta {
	m, _ := ctx.Value(ctxKey{}).(meta)
	return m
}

// WithActor agrega a quien hace la acción. Lo llama la autenticación en cada
// petición privada y el login, que aún no tiene sesión.
func WithActor(ctx context.Context, id int64, email, role string) context.Context {
	m := from(ctx)
	m.actorID, m.actorEmail, m.activeRole = &id, email, role
	return context.WithValue(ctx, ctxKey{}, m)
}

// WithClient agrega la IP y el navegador.
func WithClient(ctx context.Context, ip, userAgent string) context.Context {
	m := from(ctx)
	m.ip, m.userAgent = ip, userAgent
	return context.WithValue(ctx, ctxKey{}, m)
}

// Middleware pone la IP (ya resuelta con TRUSTED_PROXIES) y el navegador en
// el contexto de cada petición, también en las públicas (login,
// restablecer contraseña).
func Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request = c.Request.WithContext(WithClient(c.Request.Context(), c.ClientIP(), c.Request.UserAgent()))
		c.Next()
	}
}

// --- Escritura ---

// Record inserta la entrada con los datos de la petición. q debe ser el de la
// transacción del cambio (ver el comentario del paquete).
func Record(ctx context.Context, q *db.Queries, e Entry) error {
	m := from(ctx)
	var changes []byte
	if len(e.Changes) > 0 {
		var err error
		if changes, err = json.Marshal(e.Changes); err != nil {
			return err
		}
	}
	return q.InsertAuditLog(ctx, db.InsertAuditLogParams{
		ActorID:    m.actorID,
		ActorEmail: optional(m.actorEmail, 255),
		ActiveRole: optional(m.activeRole, 100),
		Action:     e.Action,
		Entity:     e.Entity,
		EntityID:   e.EntityID,
		Changes:    changes,
		IpAddress:  optional(m.ip, 45),
		UserAgent:  optional(m.userAgent, 500),
	})
}

// optional recorta al largo de la columna (en runas, sin partir un carácter)
// y devuelve nil si está vacío.
func optional(s string, max int) *string {
	if s == "" {
		return nil
	}
	if r := []rune(s); len(r) > max {
		s = string(r[:max])
	}
	return &s
}
