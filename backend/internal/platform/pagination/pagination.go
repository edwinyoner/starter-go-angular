// Package pagination implementa el contrato de paginación de la API, el mismo
// de auth-service para que el panel Angular lo reutilice sin cambios.
//
// Petición:  GET /recurso?page=0&size=20   (page empieza en 0)
// Respuesta: {"content": [...], "pageNumber": 0, "pageSize": 20,
//
//	"totalElements": 57, "totalPages": 3}
package pagination

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/httpx"
)

const (
	DefaultSize = 20
	// MaxSize evita que un cliente pida un millón de filas en una sola petición
	// y tumbe la base de datos o la memoria del servidor.
	MaxSize = 100
)

// Params son los parámetros ya validados.
type Params struct {
	Page int
	Size int
}

// Offset y Limit se usan directamente en SQL (LIMIT $1 OFFSET $2).
func (p Params) Offset() int { return p.Page * p.Size }
func (p Params) Limit() int  { return p.Size }

// FromQuery lee page y size. Valores ausentes toman el valor por defecto;
// valores inválidos responden 400 en lugar de corregirse en silencio, para que
// un error del frontend se note.
func FromQuery(c *gin.Context) (Params, error) {
	p := Params{Page: 0, Size: DefaultSize}
	fields := map[string]string{}

	if raw := c.Query("page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			fields["page"] = "Debe ser un entero mayor o igual a 0"
		} else {
			p.Page = n
		}
	}
	if raw := c.Query("size"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > MaxSize {
			fields["size"] = "Debe ser un entero entre 1 y " + strconv.Itoa(MaxSize)
		} else {
			p.Size = n
		}
	}
	if len(fields) > 0 {
		return Params{}, httpx.Validation(fields)
	}
	return p, nil
}

// Page es la respuesta paginada genérica.
type Page[T any] struct {
	Content       []T   `json:"content"`
	PageNumber    int   `json:"pageNumber"`
	PageSize      int   `json:"pageSize"`
	TotalElements int64 `json:"totalElements"`
	TotalPages    int   `json:"totalPages"`
}

// New arma la página. Garantiza "content": [] en vez de null cuando no hay
// filas, para que el frontend no tenga que validar null.
func New[T any](content []T, p Params, total int64) Page[T] {
	if content == nil {
		content = []T{}
	}
	totalPages := 0
	if p.Size > 0 {
		totalPages = int((total + int64(p.Size) - 1) / int64(p.Size))
	}
	return Page[T]{
		Content:       content,
		PageNumber:    p.Page,
		PageSize:      p.Size,
		TotalElements: total,
		TotalPages:    totalPages,
	}
}
