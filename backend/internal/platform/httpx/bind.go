package httpx

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
)

// SetupValidator hace que los errores de validación usen el nombre JSON del
// campo ("email") en lugar del nombre Go ("Email"), que es lo que conoce el
// frontend para marcar el input correcto. Se llama una vez al arrancar.
func SetupValidator() {
	v, ok := binding.Validator.Engine().(*validator.Validate)
	if !ok {
		return
	}
	v.RegisterTagNameFunc(func(f reflect.StructField) string {
		name := strings.SplitN(f.Tag.Get("json"), ",", 2)[0]
		if name == "-" || name == "" {
			return f.Name
		}
		return name
	})
}

// BindJSON decodifica y valida el cuerpo. Si falla, responde 400 y devuelve
// false, para que el handler simplemente haga `if !httpx.BindJSON(c, &req) { return }`.
func BindJSON(c *gin.Context, dst any) bool {
	if err := c.ShouldBindJSON(dst); err != nil {
		Fail(c, bindError(err))
		return false
	}
	return true
}

func bindError(err error) *AppError {
	var verrs validator.ValidationErrors
	if errors.As(err, &verrs) {
		fields := make(map[string]string, len(verrs))
		for _, fe := range verrs {
			fields[fe.Field()] = validationMessage(fe)
		}
		return Validation(fields)
	}
	// Cuerpo más grande que el tope (middleware.BodyLimit): 413.
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return newErr(http.StatusRequestEntityTooLarge, "Solicitud demasiado grande", "La solicitud supera el tamaño permitido")
	}
	// JSON mal formado o de tipo incorrecto: no se devuelve el detalle del
	// parser porque no ayuda al usuario final.
	return BadRequest("El cuerpo de la solicitud no es un JSON válido")
}

// validationMessage traduce las reglas más comunes a mensajes en español.
func validationMessage(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return "Es obligatorio"
	case "email":
		return "Debe ser un correo válido"
	case "min":
		return fmt.Sprintf("Debe tener al menos %s caracteres", fe.Param())
	case "max":
		return fmt.Sprintf("Debe tener como máximo %s caracteres", fe.Param())
	case "len":
		return fmt.Sprintf("Debe tener exactamente %s caracteres", fe.Param())
	case "oneof":
		return fmt.Sprintf("Debe ser uno de: %s", fe.Param())
	case "uuid", "uuid4":
		return "Debe ser un identificador válido"
	default:
		return "Valor inválido"
	}
}
