// Package apperr define errores de negocio con un "tipo" (no encontrado,
// conflicto, prohibido, inválido) pero sin saber nada de HTTP.
//
// Por qué existe: las reglas de dominio (p. ej. "un rol del sistema no se
// elimina") deben poder decir QUÉ clase de error es, sin importar Gin ni
// códigos HTTP. Luego httpx.Fail traduce cada tipo a su código (404, 409...).
// Así el dominio sigue siendo puro y fácil de probar.
package apperr

import "fmt"

// Kind clasifica el error.
type Kind int

const (
	KindInvalid   Kind = iota + 1 // datos inválidos        -> 400
	KindForbidden                 // regla de protección    -> 403
	KindNotFound                  // no existe              -> 404
	KindConflict                  // choca con el estado    -> 409
)

// Error es un error de negocio con mensaje para el usuario final.
type Error struct {
	Kind    Kind
	Message string
	Code    string            // código estable opcional para el frontend
	Fields  map[string]string // errores por campo (solo KindInvalid)
}

func (e *Error) Error() string { return e.Message }

// WithCode devuelve una copia con un código estable (p. ej. "ROLE_IN_USE").
func (e *Error) WithCode(code string) *Error {
	c := *e
	c.Code = code
	return &c
}

func Invalid(format string, args ...any) *Error {
	return &Error{Kind: KindInvalid, Message: fmt.Sprintf(format, args...)}
}

// InvalidField marca un solo campo, para que el formulario lo resalte.
func InvalidField(field, format string, args ...any) *Error {
	msg := fmt.Sprintf(format, args...)
	return &Error{Kind: KindInvalid, Message: msg, Fields: map[string]string{field: msg}}
}

func Forbidden(format string, args ...any) *Error {
	return &Error{Kind: KindForbidden, Message: fmt.Sprintf(format, args...)}
}

func NotFound(format string, args ...any) *Error {
	return &Error{Kind: KindNotFound, Message: fmt.Sprintf(format, args...)}
}

func Conflict(format string, args ...any) *Error {
	return &Error{Kind: KindConflict, Message: fmt.Sprintf(format, args...)}
}
