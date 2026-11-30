package permissions

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/apperr"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/authz"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/httpx"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/pagination"
)

// Handler expone los permisos por HTTP. No hay service.go: el módulo es de
// solo lectura y no tiene reglas de negocio, así que una capa intermedia solo
// repetiría las llamadas al repositorio.
type Handler struct {
	repo  Repository
	authn gin.HandlerFunc
}

// NewHandler recibe el middleware de autenticación del módulo auth.
func NewHandler(repo Repository, authn gin.HandlerFunc) *Handler {
	return &Handler{repo: repo, authn: authn}
}

func (h *Handler) RegisterRoutes(api *gin.RouterGroup) {
	g := api.Group("/permissions", h.authn, authz.Require(PermissionsRead))
	g.GET("", h.list)
	g.GET("/all", h.all)
	g.GET("/:id", h.get)
}

// Response mantiene la forma de PermissionDto de auth-service. Los
// permisos no se editan ni eliminan, así que status siempre es true y los
// campos de auditoría de edición van vacíos. "module" es nuevo: facilita la
// matriz de permisos.
type Response struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Description *string    `json:"description"`
	Module      string     `json:"module"`
	Status      bool       `json:"status"`
	CreatedAt   time.Time  `json:"createdAt"`
	CreatedBy   *int64     `json:"createdBy"`
	UpdatedAt   time.Time  `json:"updatedAt"`
	UpdatedBy   *int64     `json:"updatedBy"`
	DeletedAt   *time.Time `json:"deletedAt"`
	DeletedBy   *int64     `json:"deletedBy"`
}

// ToResponse se exporta porque el módulo roles devuelve los permisos de cada
// rol con esta misma forma.
func ToResponse(p Permission) Response {
	return Response{
		ID:          p.ID,
		Name:        p.Name,
		Description: p.Description,
		Module:      p.Module(),
		Status:      true,
		CreatedAt:   p.CreatedAt,
		UpdatedAt:   p.CreatedAt,
	}
}

func toResponses(items []Permission) []Response {
	out := make([]Response, len(items))
	for i, p := range items {
		out[i] = ToResponse(p)
	}
	return out
}

func (h *Handler) list(c *gin.Context) {
	p, err := pagination.FromQuery(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	items, total, err := h.repo.List(c.Request.Context(), Filter{
		Search: c.Query("search"),
		Module: strings.TrimSpace(c.Query("module")),
	}, p)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, pagination.New(toResponses(items), p, total))
}

func (h *Handler) all(c *gin.Context) {
	items, err := h.repo.All(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, toResponses(items))
}

func (h *Handler) get(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.Fail(c, apperr.NotFound("Permiso no encontrado"))
		return
	}
	perm, err := h.repo.Get(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, ToResponse(perm))
}
