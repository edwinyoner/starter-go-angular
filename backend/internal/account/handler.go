package account

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/httpx"
)

// Handler expone las rutas públicas de la cuenta bajo /api/v1/auth, igual
// que auth-service. Ninguna requiere sesión: quien olvidó su contraseña o no
// ha verificado el correo no puede iniciarla.
type Handler struct {
	svc     *Service
	limiter gin.HandlerFunc // límite por IP (las solicitudes envían correos)
}

func NewHandler(svc *Service, limiter gin.HandlerFunc) *Handler {
	return &Handler{svc: svc, limiter: limiter}
}

func (h *Handler) RegisterRoutes(api *gin.RouterGroup) {
	g := api.Group("/auth", noStore)
	g.GET("/verify-email", h.verifyEmail)
	g.POST("/resend-verification", h.limiter, h.resendVerification)
	g.POST("/forgot-password", h.limiter, h.forgotPassword)
	g.POST("/reset-password", h.limiter, h.resetPassword)
}

// noStore: las URLs llevan tokens de un solo uso; que no queden en cachés.
func noStore(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
	c.Next()
}

type emailRequest struct {
	Email string `json:"email" binding:"required,email,max=255"`
}

type resetRequest struct {
	Token           string `json:"token" binding:"required,max=100"`
	NewPassword     string `json:"newPassword" binding:"required,max=72"`
	ConfirmPassword string `json:"confirmPassword" binding:"required,max=72"`
}

type messageResponse struct {
	Message string `json:"message"`
}

// verifyEmail: GET como en auth-service (el panel lo llama desde la página
// /verify-email del enlace). Con ?redirect=true responde 302 al login, para
// clientes que abren la API directamente.
func (h *Handler) verifyEmail(c *gin.Context) {
	if err := h.svc.VerifyEmail(c.Request.Context(), c.Query("token")); err != nil {
		httpx.Fail(c, err)
		return
	}
	if c.Query("redirect") == "true" {
		c.Redirect(http.StatusFound, h.svc.LoginURL()+"?verified=true")
		return
	}
	c.JSON(http.StatusOK, messageResponse{Message: "Correo verificado exitosamente. Ya puedes iniciar sesión."})
}

func (h *Handler) resendVerification(c *gin.Context) {
	var req emailRequest
	if !httpx.BindJSON(c, &req) {
		return
	}
	if err := h.svc.ResendVerification(c.Request.Context(), strings.TrimSpace(req.Email), origin(c)); err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, messageResponse{
		Message: "Si el correo está registrado y pendiente de verificar, recibirás un enlace nuevo.",
	})
}

func (h *Handler) forgotPassword(c *gin.Context) {
	var req emailRequest
	if !httpx.BindJSON(c, &req) {
		return
	}
	if err := h.svc.ForgotPassword(c.Request.Context(), strings.TrimSpace(req.Email), origin(c)); err != nil {
		httpx.Fail(c, err)
		return
	}
	// SIEMPRE el mismo mensaje: no se revela si el correo existe.
	c.JSON(http.StatusOK, messageResponse{
		Message: "Si el correo está registrado, recibirás un enlace para restablecer tu contraseña.",
	})
}

func (h *Handler) resetPassword(c *gin.Context) {
	var req resetRequest
	if !httpx.BindJSON(c, &req) {
		return
	}
	if err := h.svc.ResetPassword(c.Request.Context(), req.Token, req.NewPassword, req.ConfirmPassword); err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, messageResponse{Message: "Contraseña restablecida exitosamente. Ya puedes iniciar sesión."})
}

func origin(c *gin.Context) Request {
	return Request{IP: c.ClientIP(), UserAgent: c.Request.UserAgent()}
}
