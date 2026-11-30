package roles

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/permissions"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/apperr"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/authz"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/httpx"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/pagination"
)

type Handler struct {
	svc   *Service
	authn gin.HandlerFunc
}

// NewHandler recibe el middleware de autenticación del módulo auth.
func NewHandler(svc *Service, authn gin.HandlerFunc) *Handler {
	return &Handler{svc: svc, authn: authn}
}

// RegisterRoutes: todas las rutas requieren sesión y se protegen por permiso.
func (h *Handler) RegisterRoutes(api *gin.RouterGroup) {
	g := api.Group("/roles", h.authn)
	g.GET("", h.list) // el permiso depende de ?deleted (ver list)
	g.GET("/all", authz.RequireAny(permissions.RolesRead, permissions.UsersRead), h.listActive)
	g.GET("/:id", authz.Require(permissions.RolesRead), h.get)
	g.POST("", authz.Require(permissions.RolesCreate), h.create)
	g.PUT("/:id", authz.Require(permissions.RolesUpdate), h.update)
	g.DELETE("/:id", authz.Require(permissions.RolesDelete), h.delete)
	g.POST("/:id/restore", authz.Require(permissions.RolesRestore), h.restore)
}

// --- Contrato (RoleDto de auth-service) ---

type createRequest struct {
	Name          string  `json:"name" binding:"required"`
	Description   *string `json:"description"`
	Status        *bool   `json:"status"`
	PermissionIDs []int64 `json:"permissionIds" binding:"max=500"`
}

// En la actualización todo es opcional: lo que no llega no se cambia.
type updateRequest struct {
	Name          *string  `json:"name"`
	Description   *string  `json:"description"`
	Status        *bool    `json:"status"`
	PermissionIDs *[]int64 `json:"permissionIds"`
}

type roleResponse struct {
	ID                  int64                  `json:"id"`
	Name                string                 `json:"name"`
	Description         *string                `json:"description"`
	Status              bool                   `json:"status"`
	SystemRole          bool                   `json:"systemRole"`
	PermissionsEditable bool                   `json:"permissionsEditable"`
	LockedPermissions   []string               `json:"lockedPermissions"` // los que no se pueden quitar (ADMIN)
	UserCount           int64                  `json:"userCount"`
	Permissions         []permissions.Response `json:"permissions"`
	CreatedAt           time.Time              `json:"createdAt"`
	CreatedBy           *int64                 `json:"createdBy"`
	UpdatedAt           time.Time              `json:"updatedAt"`
	UpdatedBy           *int64                 `json:"updatedBy"`
	DeletedAt           *time.Time             `json:"deletedAt"`
	DeletedBy           *int64                 `json:"deletedBy"`
}

func toResponse(v View) roleResponse {
	perms := make([]permissions.Response, len(v.Permissions))
	for i, p := range v.Permissions {
		perms[i] = permissions.ToResponse(p)
	}
	r := v.Role
	locked := []string{}
	for _, p := range v.Permissions {
		if r.LockedPermission(p.Name) {
			locked = append(locked, p.Name)
		}
	}
	return roleResponse{
		ID: r.ID, Name: r.Name, Description: r.Description, Status: r.Active,
		SystemRole: r.IsSystem, PermissionsEditable: r.PermissionsEditable(), LockedPermissions: locked,
		UserCount: v.UserCount, Permissions: perms,
		CreatedAt: r.CreatedAt, CreatedBy: r.CreatedBy, UpdatedAt: r.UpdatedAt, UpdatedBy: r.UpdatedBy,
		DeletedAt: r.DeletedAt, DeletedBy: r.DeletedBy,
	}
}

func toResponses(views []View) []roleResponse {
	out := make([]roleResponse, len(views))
	for i, v := range views {
		out[i] = toResponse(v)
	}
	return out
}

// --- Handlers ---

// list sirve la lista normal y la papelera (?deleted=true). Cada una pide su
// permiso: ver la papelera es parte de "restaurar", como en auth-service.
func (h *Handler) list(c *gin.Context) {
	principal, _ := authz.FromContext(c)
	deleted := c.Query("deleted") == "true"
	required := permissions.RolesRead
	if deleted {
		required = permissions.RolesRestore
	}
	if !principal.Has(required) {
		httpx.Fail(c, httpx.Forbidden("No tienes permiso para realizar esta acción").WithCode("PERMISSION_DENIED"))
		return
	}

	p, err := pagination.FromQuery(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	f := Filter{Search: c.Query("search"), Deleted: deleted}
	if raw := c.Query("status"); raw != "" && !deleted {
		status, err := strconv.ParseBool(raw)
		if err != nil {
			httpx.Fail(c, httpx.Validation(map[string]string{"status": "Debe ser true o false"}))
			return
		}
		f.Status = &status
	}
	switch dir := strings.ToLower(c.Query("sortDirection")); dir {
	case "", "asc", "desc":
		f.Order = dir
	default:
		httpx.Fail(c, httpx.Validation(map[string]string{"sortDirection": "Debe ser asc o desc"}))
		return
	}
	views, total, err := h.svc.List(c.Request.Context(), f, p)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, pagination.New(toResponses(views), p, total))
}

func (h *Handler) listActive(c *gin.Context) {
	views, err := h.svc.ListActive(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, toResponses(views))
}

func (h *Handler) get(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	v, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, toResponse(v))
}

func (h *Handler) create(c *gin.Context) {
	var req createRequest
	if !httpx.BindJSON(c, &req) {
		return
	}
	actor, _ := authz.FromContext(c)
	v, err := h.svc.Create(c.Request.Context(), actor, CreateInput{
		Name: req.Name, Description: req.Description, Status: req.Status, PermissionIDs: req.PermissionIDs,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, toResponse(v))
}

func (h *Handler) update(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req updateRequest
	if !httpx.BindJSON(c, &req) {
		return
	}
	if req.PermissionIDs != nil && len(*req.PermissionIDs) > 500 {
		httpx.Fail(c, httpx.Validation(map[string]string{"permissionIds": "Demasiados permisos"}))
		return
	}
	actor, _ := authz.FromContext(c)
	v, err := h.svc.Update(c.Request.Context(), actor, id, UpdateInput{
		Name: req.Name, Description: req.Description, Status: req.Status, PermissionIDs: req.PermissionIDs,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, toResponse(v))
}

func (h *Handler) delete(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	actor, _ := authz.FromContext(c)
	if err := h.svc.Delete(c.Request.Context(), actor, id); err != nil {
		httpx.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) restore(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	actor, _ := authz.FromContext(c)
	v, err := h.svc.Restore(c.Request.Context(), actor, id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, toResponse(v))
}

// pathID lee :id. Un id no numérico es simplemente un rol que no existe.
func pathID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.Fail(c, apperr.NotFound("Rol no encontrado"))
		return 0, false
	}
	return id, true
}
