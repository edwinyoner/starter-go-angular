// Package httpx define el formato uniforme de errores JSON de la API.
//
// Todas las respuestas de error tienen la misma forma (igual que el
// GlobalExceptionHandler de auth-service), para que el frontend las maneje con
// un único interceptor:
//
//	{
//	  "timestamp": "2026-11-27T20:00:00Z",
//	  "status": 409,
//	  "error": "Conflicto",
//	  "message": "El correo ya está registrado",
//	  "code": "EMAIL_ALREADY_EXISTS",        // opcional, para que el frontend decida
//	  "path": "/api/v1/users",
//	  "requestId": "4f1c...",                  // para cruzar con los logs
//	  "validationErrors": {"email": "..."}     // opcional, solo en 400 de validación
//	}
package httpx

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/apperr"
)

// AppError es un error que ya sabe cómo verse por HTTP.
//
// Por qué un tipo propio: los servicios devuelven errores de negocio
// (p. ej. "correo duplicado") sin conocer Gin; el handler solo llama a Fail y
// este paquete decide el código HTTP y el cuerpo. Así las reglas no se mezclan
// con detalles de transporte.
type AppError struct {
	Status  int               // código HTTP
	Title   string            // texto corto del campo "error"
	Message string            // mensaje para el usuario final
	Code    string            // código estable opcional (p. ej. SessionEndReason)
	Fields  map[string]string // errores de validación por campo
	Cause   error             // causa interna: se registra en logs, nunca se envía
}

func (e *AppError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Cause)
	}
	return e.Message
}

func (e *AppError) Unwrap() error { return e.Cause }

// WithCode devuelve una copia con un código estable para el frontend.
func (e *AppError) WithCode(code string) *AppError {
	c := *e
	c.Code = code
	return &c
}

// WithCause devuelve una copia que guarda la causa interna para los logs.
func (e *AppError) WithCause(err error) *AppError {
	c := *e
	c.Cause = err
	return &c
}

// Constructores por tipo de error. Los títulos están en español porque los
// lee el usuario final en el panel.
func BadRequest(msg string) *AppError {
	return newErr(http.StatusBadRequest, "Solicitud inválida", msg)
}
func Unauthorized(msg string) *AppError {
	return newErr(http.StatusUnauthorized, "No autenticado", msg)
}
func Forbidden(msg string) *AppError {
	return newErr(http.StatusForbidden, "Operación no permitida", msg)
}
func NotFound(msg string) *AppError { return newErr(http.StatusNotFound, "No encontrado", msg) }
func Conflict(msg string) *AppError { return newErr(http.StatusConflict, "Conflicto", msg) }
func ServiceUnavailable(msg string) *AppError {
	return newErr(http.StatusServiceUnavailable, "Servicio no disponible", msg)
}
func TooManyRequests(msg string) *AppError {
	return newErr(http.StatusTooManyRequests, "Demasiadas solicitudes", msg)
}

// Validation crea un 400 con el detalle por campo.
func Validation(fields map[string]string) *AppError {
	e := newErr(http.StatusBadRequest, "Error de validación", "Revisa los datos enviados")
	e.Fields = fields
	return e
}

// Internal envuelve un error inesperado. El mensaje al cliente es genérico a
// propósito: los detalles (SQL, rutas, trazas) podrían revelar información útil
// para un atacante, así que solo van al log.
func Internal(cause error) *AppError {
	e := newErr(http.StatusInternalServerError, "Error interno", "Ocurrió un error inesperado. Intenta nuevamente.")
	e.Cause = cause
	return e
}

func newErr(status int, title, msg string) *AppError {
	return &AppError{Status: status, Title: title, Message: msg}
}

// ErrorResponse es el cuerpo JSON de cualquier error.
type ErrorResponse struct {
	Timestamp        time.Time         `json:"timestamp"`
	Status           int               `json:"status"`
	Error            string            `json:"error"`
	Message          string            `json:"message"`
	Code             string            `json:"code,omitempty"`
	Path             string            `json:"path"`
	RequestID        string            `json:"requestId,omitempty"`
	ValidationErrors map[string]string `json:"validationErrors,omitempty"`
}

// RequestIDKey es la clave del contexto de Gin donde el middleware guarda el id.
const RequestIDKey = "requestId"

// Fail escribe la respuesta de error y corta la cadena de handlers.
//
// Si err no es un *AppError (un error que nadie clasificó), se trata como 500
// y se registra con su causa real. Los 5xx se registran como error y los 4xx no,
// porque un 4xx es un error del cliente, no una falla del sistema.
func Fail(c *gin.Context, err error) {
	var appErr *AppError
	var bizErr *apperr.Error
	switch {
	case errors.As(err, &appErr):
	case errors.As(err, &bizErr):
		appErr = fromBusiness(bizErr)
	default:
		appErr = Internal(err)
	}

	requestID := c.GetString(RequestIDKey)
	if appErr.Status >= http.StatusInternalServerError {
		slog.ErrorContext(c.Request.Context(), "error interno",
			"request_id", requestID,
			"method", c.Request.Method,
			"path", c.FullPath(),
			"error", appErr.Cause)
	}

	c.AbortWithStatusJSON(appErr.Status, ErrorResponse{
		Timestamp:        time.Now().UTC(),
		Status:           appErr.Status,
		Error:            appErr.Title,
		Message:          appErr.Message,
		Code:             appErr.Code,
		Path:             c.Request.URL.Path,
		RequestID:        requestID,
		ValidationErrors: appErr.Fields,
	})
}

// fromBusiness traduce un error de negocio (apperr) a su respuesta HTTP.
func fromBusiness(e *apperr.Error) *AppError {
	var out *AppError
	switch e.Kind {
	case apperr.KindInvalid:
		if len(e.Fields) > 0 {
			out = Validation(e.Fields)
			out.Message = e.Message
		} else {
			out = BadRequest(e.Message)
		}
	case apperr.KindForbidden:
		out = Forbidden(e.Message)
	case apperr.KindNotFound:
		out = NotFound(e.Message)
	case apperr.KindConflict:
		out = Conflict(e.Message)
	default:
		return Internal(e)
	}
	out.Code = e.Code
	return out
}

// NoRoute y NoMethod hacen que las rutas inexistentes también respondan con el
// formato uniforme, en vez del texto plano por defecto de Gin.
func NoRoute(c *gin.Context) { Fail(c, NotFound("El recurso solicitado no existe")) }

func NoMethod(c *gin.Context) {
	Fail(c, newErr(http.StatusMethodNotAllowed, "Método no permitido", "El método HTTP no está permitido para este recurso"))
}
