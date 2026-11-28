package users

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/edwinyoner/starter-go-angular/backend/internal/permissions"
	"github.com/edwinyoner/starter-go-angular/backend/internal/platform/apperr"
	"github.com/edwinyoner/starter-go-angular/backend/internal/platform/authz"
	"github.com/edwinyoner/starter-go-angular/backend/internal/platform/httpx"
	"github.com/edwinyoner/starter-go-angular/backend/internal/platform/imaging"
	"github.com/edwinyoner/starter-go-angular/backend/internal/platform/pagination"
)

type Handler struct {
	svc        *Service
	authn      gin.HandlerFunc
	pictureURL func(*string) *string // clave guardada -> URL pública (la resuelve el almacenamiento)
}

func NewHandler(svc *Service, authn gin.HandlerFunc, pictureURL func(*string) *string) *Handler {
	return &Handler{svc: svc, authn: authn, pictureURL: pictureURL}
}

func (h *Handler) RegisterRoutes(api *gin.RouterGroup) {
	g := api.Group("/users", h.authn)
	g.GET("", h.list) // users.read, o users.restore para la papelera
	g.GET("/me", h.me)
	g.GET("/:id", h.get)    // users.read, o el propio usuario
	g.PUT("/:id", h.update) // users.update, o el propio usuario (con límites)
	g.POST("", authz.Require(permissions.UsersCreate), h.create)
	g.DELETE("/:id", authz.Require(permissions.UsersDelete), h.delete)
	g.POST("/:id/restore", authz.Require(permissions.UsersRestore), h.restore)
	g.POST("/:id/resend-credentials", authz.Require(permissions.UsersUpdate), h.resendCredentials)
	g.PUT("/:id/picture", h.setPicture)       // users.update, o el propio usuario
	g.DELETE("/:id/picture", h.removePicture) // users.update, o el propio usuario

	// "Mi perfil" vive en /auth como en auth-service, para que el panel Angular
	// use las mismas rutas. Solo requieren sesión: cada uno se edita a sí mismo.
	me := api.Group("/auth", h.authn)
	me.PUT("/profile", h.updateProfile)
	me.POST("/change-password", h.changePassword)
	me.PUT("/profile/picture", h.setOwnPicture)
	me.DELETE("/profile/picture", h.removeOwnPicture)
}

// --- Contrato ---

type createRequest struct {
	FirstName   string   `json:"firstName" binding:"required"`
	LastName    string   `json:"lastName" binding:"required"`
	Email       string   `json:"email" binding:"required"`
	Password    string   `json:"password" binding:"required"`
	PhoneNumber *string  `json:"phoneNumber"`
	Roles       []string `json:"roles" binding:"max=50"`
}

// La foto no viaja en estos formularios: se sube como archivo en /picture.
// Si el cliente envía "profilePicture", se ignora.
type updateRequest struct {
	FirstName   *string   `json:"firstName"`
	LastName    *string   `json:"lastName"`
	Email       *string   `json:"email"`
	PhoneNumber *string   `json:"phoneNumber"`
	Status      *bool     `json:"status"`
	Roles       *[]string `json:"roles"`
}

type profileRequest struct {
	FirstName   string  `json:"firstName" binding:"required"`
	LastName    string  `json:"lastName" binding:"required"`
	PhoneNumber *string `json:"phoneNumber"`
}

type resendCredentialsRequest struct {
	Password string `json:"password" binding:"required,max=72"`
}

type changePasswordRequest struct {
	CurrentPassword string `json:"currentPassword" binding:"required"`
	NewPassword     string `json:"newPassword" binding:"required"`
	ConfirmPassword string `json:"confirmPassword" binding:"required"`
}

type roleInfo struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	DisplayName string  `json:"displayName"`
	Description *string `json:"description"`
}

// userResponse es UserResponse de auth-service (más el id de cada rol).
type userResponse struct {
	ID             int64      `json:"id"`
	FirstName      string     `json:"firstName"`
	LastName       string     `json:"lastName"`
	FullName       string     `json:"fullName"`
	Email          string     `json:"email"`
	PhoneNumber    *string    `json:"phoneNumber"`
	ProfilePicture *string    `json:"profilePicture"`
	Status         bool       `json:"status"`
	EmailVerified  bool       `json:"emailVerified"`
	Roles          []roleInfo `json:"roles"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
	DeletedAt      *time.Time `json:"deletedAt"`
}

// meResponse: los datos del usuario "aplanados" junto al rol activo y sus
// permisos ACTUALES (CurrentUserResponse con @JsonUnwrapped en auth-service).
// El panel lo consulta periódicamente para refiltrar el menú en vivo.
type meResponse struct {
	userResponse
	ActiveRole        string   `json:"activeRole"`
	ActivePermissions []string `json:"activePermissions"`
}

type messageResponse struct {
	Message string `json:"message"`
}

func (h *Handler) toResponse(u User) userResponse {
	roles := make([]roleInfo, len(u.Roles))
	for i, r := range u.Roles {
		roles[i] = roleInfo{ID: r.ID, Name: r.Name, DisplayName: displayName(r.Name), Description: r.Description}
	}
	return userResponse{
		ID: u.ID, FirstName: u.FirstName, LastName: u.LastName, FullName: u.FullName(), Email: u.Email,
		PhoneNumber: u.PhoneNumber, ProfilePicture: h.pictureURL(u.ProfilePicture), Status: u.Active, EmailVerified: u.EmailVerified,
		Roles: roles, CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt, DeletedAt: u.DeletedAt,
	}
}

// displayName: "JEFE_DE_CAJA" -> "Jefe De Caja", para mostrar en el panel.
func displayName(name string) string {
	words := strings.Split(strings.ToLower(name), "_")
	for i, w := range words {
		if w != "" {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

// --- Handlers ---

func (h *Handler) list(c *gin.Context) {
	actor, _ := authz.FromContext(c)
	deleted := c.Query("deleted") == "true"
	required := permissions.UsersRead
	if deleted {
		required = permissions.UsersRestore
	}
	if !actor.Has(required) {
		httpx.Fail(c, httpx.Forbidden("No tienes permiso para realizar esta acción").WithCode("PERMISSION_DENIED"))
		return
	}

	p, err := pagination.FromQuery(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	f, err := parseFilter(c, deleted)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	items, total, err := h.svc.List(c.Request.Context(), f, p)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	out := make([]userResponse, len(items))
	for i, u := range items {
		out[i] = h.toResponse(u)
	}
	c.JSON(http.StatusOK, pagination.New(out, p, total))
}

func parseFilter(c *gin.Context, deleted bool) (Filter, error) {
	f := Filter{Search: c.Query("search"), Deleted: deleted}
	fields := map[string]string{}
	parseBool := func(key string) *bool {
		raw := c.Query(key)
		if raw == "" {
			return nil
		}
		b, err := strconv.ParseBool(raw)
		if err != nil {
			fields[key] = "Debe ser true o false"
			return nil
		}
		return &b
	}
	f.Status = parseBool("status")
	f.EmailVerified = parseBool("emailVerified")
	if raw := c.Query("roleId"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			fields["roleId"] = "Debe ser un identificador válido"
		} else {
			f.RoleID = &id
		}
	}
	if sortBy := c.Query("sortBy"); sortBy != "" {
		if !ValidSortBy(sortBy) {
			fields["sortBy"] = "Debe ser id, firstName, lastName, email o createdAt"
		}
		f.SortBy = sortBy
	}
	switch strings.ToLower(c.DefaultQuery("sortDirection", "desc")) {
	case "desc":
		f.SortDesc = true
	case "asc":
	default:
		fields["sortDirection"] = "Debe ser asc o desc"
	}
	if len(fields) > 0 {
		return Filter{}, httpx.Validation(fields)
	}
	return f, nil
}

func (h *Handler) me(c *gin.Context) {
	actor, _ := authz.FromContext(c)
	u, err := h.svc.Get(c.Request.Context(), actor.UserID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	perms := actor.Permissions
	if perms == nil {
		perms = []string{}
	}
	c.JSON(http.StatusOK, meResponse{userResponse: h.toResponse(u), ActiveRole: actor.RoleName, ActivePermissions: perms})
}

func (h *Handler) get(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	actor, _ := authz.FromContext(c)
	if id != actor.UserID && !actor.Has(permissions.UsersRead) {
		httpx.Fail(c, httpx.Forbidden("No tienes permiso para realizar esta acción").WithCode("PERMISSION_DENIED"))
		return
	}
	u, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, h.toResponse(u))
}

func (h *Handler) create(c *gin.Context) {
	var req createRequest
	if !httpx.BindJSON(c, &req) {
		return
	}
	actor, _ := authz.FromContext(c)
	u, err := h.svc.Create(c.Request.Context(), actor, CreateInput{
		FirstName: req.FirstName, LastName: req.LastName, Email: req.Email,
		Password: req.Password, PhoneNumber: req.PhoneNumber, Roles: req.Roles,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, h.toResponse(u))
}

func (h *Handler) update(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	actor, _ := authz.FromContext(c)
	if id != actor.UserID && !actor.Has(permissions.UsersUpdate) {
		httpx.Fail(c, httpx.Forbidden("No tienes permiso para realizar esta acción").WithCode("PERMISSION_DENIED"))
		return
	}
	var req updateRequest
	if !httpx.BindJSON(c, &req) {
		return
	}
	if req.Roles != nil && len(*req.Roles) > 50 {
		httpx.Fail(c, httpx.Validation(map[string]string{"roles": "Demasiados roles"}))
		return
	}
	u, err := h.svc.Update(c.Request.Context(), actor, id, UpdateInput{
		FirstName: req.FirstName, LastName: req.LastName, Email: req.Email, PhoneNumber: req.PhoneNumber,
		Status: req.Status, Roles: req.Roles,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, h.toResponse(u))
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
	c.JSON(http.StatusOK, messageResponse{Message: "Usuario eliminado exitosamente"})
}

// resendCredentials: la contraseña la elige el administrador (como en
// auth-service) y viaja solo en el correo; nunca se registra en logs.
func (h *Handler) resendCredentials(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req resendCredentialsRequest
	if !httpx.BindJSON(c, &req) {
		return
	}
	actor, _ := authz.FromContext(c)
	if err := h.svc.ResendCredentials(c.Request.Context(), actor, id, req.Password); err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, messageResponse{Message: "Credenciales enviadas exitosamente por correo"})
}

func (h *Handler) restore(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	actor, _ := authz.FromContext(c)
	u, err := h.svc.Restore(c.Request.Context(), actor, id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, h.toResponse(u))
}

func (h *Handler) updateProfile(c *gin.Context) {
	var req profileRequest
	if !httpx.BindJSON(c, &req) {
		return
	}
	actor, _ := authz.FromContext(c)
	u, err := h.svc.UpdateProfile(c.Request.Context(), actor, ProfileInput{
		FirstName: req.FirstName, LastName: req.LastName, PhoneNumber: req.PhoneNumber,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, h.toResponse(u))
}

func (h *Handler) changePassword(c *gin.Context) {
	var req changePasswordRequest
	if !httpx.BindJSON(c, &req) {
		return
	}
	actor, _ := authz.FromContext(c)
	if err := h.svc.ChangePassword(c.Request.Context(), actor, req.CurrentPassword, req.NewPassword, req.ConfirmPassword); err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, messageResponse{Message: "Contraseña cambiada exitosamente. Por favor, inicia sesión nuevamente."})
}

// --- Foto de perfil ---

func (h *Handler) setOwnPicture(c *gin.Context) {
	actor, _ := authz.FromContext(c)
	h.doSetPicture(c, actor, actor.UserID)
}

func (h *Handler) removeOwnPicture(c *gin.Context) {
	actor, _ := authz.FromContext(c)
	h.doRemovePicture(c, actor, actor.UserID)
}

func (h *Handler) setPicture(c *gin.Context) {
	id, actor, ok := h.pictureTarget(c)
	if ok {
		h.doSetPicture(c, actor, id)
	}
}

func (h *Handler) removePicture(c *gin.Context) {
	id, actor, ok := h.pictureTarget(c)
	if ok {
		h.doRemovePicture(c, actor, id)
	}
}

// pictureTarget: la foto de otro usuario requiere users.update (las reglas
// de ADMIN se aplican después, en el servicio).
func (h *Handler) pictureTarget(c *gin.Context) (int64, authz.Principal, bool) {
	id, ok := pathID(c)
	if !ok {
		return 0, authz.Principal{}, false
	}
	actor, _ := authz.FromContext(c)
	if id != actor.UserID && !actor.Has(permissions.UsersUpdate) {
		httpx.Fail(c, httpx.Forbidden("No tienes permiso para realizar esta acción").WithCode("PERMISSION_DENIED"))
		return 0, actor, false
	}
	return id, actor, true
}

// doSetPicture lee el campo "file" de un formulario multipart.
//
// MaxBytesReader corta la lectura del cuerpo apenas supera el límite: sin él,
// alguien podría enviar un archivo de varios GB y llenar memoria o disco.
func (h *Handler) doSetPicture(c *gin.Context, actor authz.Principal, targetID int64) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, imaging.AvatarMaxBytes+64<<10)
	fh, err := c.FormFile("file")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			httpx.Fail(c, httpx.Validation(map[string]string{"file": "La imagen no puede superar 2 MB"}))
			return
		}
		httpx.Fail(c, httpx.Validation(map[string]string{"file": "Adjunta la imagen en el campo \"file\" (multipart/form-data)"}))
		return
	}
	f, err := fh.Open()
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, imaging.AvatarMaxBytes+1))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	u, err := h.svc.SetPicture(c.Request.Context(), actor, targetID, data)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, h.toResponse(u))
}

func (h *Handler) doRemovePicture(c *gin.Context, actor authz.Principal, targetID int64) {
	u, err := h.svc.RemovePicture(c.Request.Context(), actor, targetID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, h.toResponse(u))
}

func pathID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.Fail(c, apperr.NotFound("Usuario no encontrado"))
		return 0, false
	}
	return id, true
}
