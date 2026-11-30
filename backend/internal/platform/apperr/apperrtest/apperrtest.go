// Package apperrtest ayuda a las pruebas a revisar errores de negocio.
package apperrtest

import (
	"errors"
	"testing"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/apperr"
)

// Require falla la prueba si err no es un *apperr.Error del tipo y código
// esperados. code vacío significa "sin código". Devuelve el error para
// revisar más detalles (p. ej. Fields).
func Require(t *testing.T, err error, kind apperr.Kind, code string) *apperr.Error {
	t.Helper()
	var e *apperr.Error
	if !errors.As(err, &e) {
		t.Fatalf("se esperaba un error de negocio, se obtuvo %v", err)
	}
	if e.Kind != kind {
		t.Fatalf("tipo de error: se esperaba %d, se obtuvo %d (%s)", kind, e.Kind, e.Message)
	}
	if e.Code != code {
		t.Fatalf("código: se esperaba %q, se obtuvo %q (%s)", code, e.Code, e.Message)
	}
	return e
}

// Field falla si err no marca el campo indicado.
func Field(t *testing.T, err error, field string) {
	t.Helper()
	e := Require(t, err, apperr.KindInvalid, "")
	if _, ok := e.Fields[field]; !ok {
		t.Fatalf("se esperaba error en el campo %q, se obtuvo %v", field, e.Fields)
	}
}
