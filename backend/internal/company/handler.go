package company

import (
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/edwinyoner/starter-go-angular/backend/internal/permissions"
	"github.com/edwinyoner/starter-go-angular/backend/internal/platform/authz"
	"github.com/edwinyoner/starter-go-angular/backend/internal/platform/httpx"
	"github.com/edwinyoner/starter-go-angular/backend/internal/platform/imaging"
)

// Handler expone la empresa por HTTP.
type Handler struct {
	svc   *Service
	authn gin.HandlerFunc
}

func NewHandler(svc *Service, authn gin.HandlerFunc) *Handler {
	return &Handler{svc: svc, authn: authn}
}

func (h *Handler) RegisterRoutes(api *gin.RouterGroup) {
	// Pública: el login la necesita antes de que exista una sesión. Solo
	// devuelve la marca (nombres, eslogan, iniciales, logo); el RUC y los
	// datos de contacto requieren sesión y permiso.
	api.GET("/company/public", h.public)

	g := api.Group("/company", h.authn)
	g.GET("", authz.Require(permissions.CompanyRead), h.get)
	g.PUT("", authz.Require(permissions.CompanyUpdate), h.update)
	g.PUT("/logo", authz.Require(permissions.CompanyUpdate), h.setLogo)
	g.DELETE("/logo", authz.Require(permissions.CompanyUpdate), h.removeLogo)
}

// --- Contrato ---

type publicResponse struct {
	TradeName  string  `json:"tradeName"`  // empresa: pie con los derechos
	SystemName string  `json:"systemName"` // sistema: login, menú y pestaña
	Tagline    string  `json:"tagline"`    // eslogan, o "Panel administrativo" si no hay
	Initials   string  `json:"initials"`
	LogoURL    *string `json:"logoUrl"`
	// Copia sin margen vacío, solo para la cabecera del login.
	LogoTrimmedURL *string `json:"logoTrimmedUrl"`
}

type response struct {
	LegalName     string    `json:"legalName"`
	TradeName     string    `json:"tradeName"`
	SystemName    string    `json:"systemName"`
	TaxID         *string   `json:"taxId"`
	Tagline       *string   `json:"tagline"`
	Country       string    `json:"country"`
	Department    *string   `json:"department"`
	Province      *string   `json:"province"`
	District      *string   `json:"district"`
	FiscalAddress *string   `json:"fiscalAddress"`
	Email         *string   `json:"email"`
	Phone         *string   `json:"phone"`
	Website       *string   `json:"website"`
	LogoURL       *string   `json:"logoUrl"`
	Initials      string    `json:"initials"`
	Timezone      string    `json:"timezone"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
	UpdatedBy     *int64    `json:"updatedBy"`
}

// updateRequest reemplaza todos los datos editables. Los opcionales se envían
// vacíos para borrarlos. Los límites de largo fino los valida el dominio; aquí
// solo se corta lo absurdo antes de procesarlo.
type updateRequest struct {
	LegalName     string `json:"legalName" binding:"max=500"`
	TradeName     string `json:"tradeName" binding:"max=500"`
	SystemName    string `json:"systemName" binding:"max=500"`
	TaxID         string `json:"taxId" binding:"max=50"`
	Tagline       string `json:"tagline" binding:"max=500"`
	Country       string `json:"country" binding:"max=500"`
	Department    string `json:"department" binding:"max=500"`
	Province      string `json:"province" binding:"max=500"`
	District      string `json:"district" binding:"max=500"`
	FiscalAddress string `json:"fiscalAddress" binding:"max=500"`
	Email         string `json:"email" binding:"max=500"`
	Phone         string `json:"phone" binding:"max=100"`
	Website       string `json:"website" binding:"max=500"`
	Timezone      string `json:"timezone" binding:"max=100"`
}

func (h *Handler) toResponse(c Company) response {
	return response{
		LegalName: c.LegalName, TradeName: c.TradeName, SystemName: c.SystemName, TaxID: c.TaxID, Tagline: c.Tagline,
		Country: c.Country, Department: c.Department, Province: c.Province, District: c.District,
		FiscalAddress: c.FiscalAddress, Email: c.Email, Phone: c.Phone, Website: c.Website,
		LogoURL: h.svc.LogoURL(c), Initials: c.Initials(), Timezone: c.Timezone, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt, UpdatedBy: c.UpdatedBy,
	}
}

// --- Rutas ---

func (h *Handler) public(c *gin.Context) {
	co, err := h.svc.Get(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, publicResponse{
		TradeName: co.TradeName, SystemName: co.SystemName, Tagline: co.TaglineOrDefault(), Initials: co.Initials(), LogoURL: h.svc.LogoURL(co),
		LogoTrimmedURL: h.svc.LogoTrimmedURL(co),
	})
}

func (h *Handler) get(c *gin.Context) {
	co, err := h.svc.Get(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, h.toResponse(co))
}

func (h *Handler) update(c *gin.Context) {
	var req updateRequest
	if !httpx.BindJSON(c, &req) {
		return
	}
	actor, _ := authz.FromContext(c)
	co, err := h.svc.Update(c.Request.Context(), actor.UserID, Input(req))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, h.toResponse(co))
}

// setLogo lee el campo "file" de un formulario multipart, con el mismo límite
// de tamaño que la foto de perfil (MaxBytesReader corta antes de leer de más).
func (h *Handler) setLogo(c *gin.Context) {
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
	actor, _ := authz.FromContext(c)
	co, err := h.svc.SetLogo(c.Request.Context(), actor.UserID, data)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, h.toResponse(co))
}

func (h *Handler) removeLogo(c *gin.Context) {
	actor, _ := authz.FromContext(c)
	co, err := h.svc.RemoveLogo(c.Request.Context(), actor.UserID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, h.toResponse(co))
}
