package auth

import (
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/audit"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/authz"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/httpx"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/ratelimit"
)

// Handler expone el módulo por HTTP. Implementa server.Module.
type Handler struct {
	svc         *Service
	pictureURL  func(*string) *string // clave de la foto -> URL pública
	loginGuards []gin.HandlerFunc     // defensas previas al login (límite por IP, captcha, tope simultáneo)
	failures    *ratelimit.Failures   // intentos fallidos por cuenta (correo)
}

// pictureURL convierte la foto guardada en URL pública (lo resuelve el
// almacenamiento; auth no sabe dónde viven los archivos). loginGuards son las
// defensas que corren antes del login (ver app.go): frenan la fuerza bruta.
// failures bloquea por un tiempo una cuenta tras varios fallos seguidos,
// aunque lleguen desde IPs distintas.
func NewHandler(svc *Service, pictureURL func(*string) *string, loginGuards []gin.HandlerFunc, failures *ratelimit.Failures) *Handler {
	return &Handler{svc: svc, pictureURL: pictureURL, loginGuards: loginGuards, failures: failures}
}

// RegisterRoutes monta las rutas de autenticación en /api/v1/auth.
// Login, refresh y logout no requieren access token: el login no lo tiene
// aún, y refresh/logout se autorizan con el refresh token del cuerpo.
func (h *Handler) RegisterRoutes(api *gin.RouterGroup) {
	g := api.Group("/auth", noStore)
	g.POST("/login", append(append([]gin.HandlerFunc{}, h.loginGuards...), h.login)...)
	g.GET("/login-roles", h.loginRoles)
	g.POST("/refresh", h.refresh)
	g.POST("/logout", h.logout)

	// Cambiar el rol activo sin salir del panel: este sí exige sesión.
	private := api.Group("/auth", noStore, h.Authenticate())
	private.POST("/switch-role", h.switchRole)
}

// noStore evita que navegadores o proxies guarden en caché respuestas con tokens.
func noStore(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	c.Next()
}

// --- Petición y respuesta (contrato del panel Angular, igual que auth-service) ---

type loginRequest struct {
	Email        string `json:"email" binding:"required,email,max=255"`
	Password     string `json:"password" binding:"required,max=72"`
	SelectedRole string `json:"selectedRole" binding:"required,max=100"` // obligatorio: el usuario elige con qué rol entra
	RememberMe   bool   `json:"rememberMe"`
}

type refreshRequest struct {
	RefreshToken string `json:"refreshToken" binding:"required,max=200"`
}

type switchRoleRequest struct {
	RefreshToken string `json:"refreshToken" binding:"required,max=200"`
	RoleID       int64  `json:"roleId" binding:"required,min=1"`
}

type userInfo struct {
	ID             int64   `json:"id"`
	FirstName      string  `json:"firstName"`
	LastName       string  `json:"lastName"`
	FullName       string  `json:"fullName"`
	Email          string  `json:"email"`
	ProfilePicture *string `json:"profilePicture"`
	Status         string  `json:"status"` // ACTIVE | INACTIVE
}

type sessionResponse struct {
	AccessToken  string   `json:"accessToken"`
	RefreshToken string   `json:"refreshToken"`
	TokenType    string   `json:"tokenType"`
	ExpiresIn    int64    `json:"expiresIn"` // segundos
	ActiveRole   string   `json:"activeRole"`
	User         userInfo `json:"user"`
}

type messageResponse struct {
	Message string `json:"message"`
}

func (h *Handler) toSessionResponse(s Session) sessionResponse {
	status := "INACTIVE"
	if s.Account.Active {
		status = "ACTIVE"
	}
	return sessionResponse{
		AccessToken:  s.AccessToken,
		RefreshToken: s.RefreshToken,
		TokenType:    "Bearer",
		ExpiresIn:    int64(s.ExpiresIn.Seconds()),
		ActiveRole:   s.Role.Name,
		User: userInfo{
			ID:             s.Account.ID,
			FirstName:      s.Account.FirstName,
			LastName:       s.Account.LastName,
			FullName:       s.Account.FullName(),
			Email:          s.Account.Email,
			ProfilePicture: h.pictureURL(s.Account.ProfilePicture),
			Status:         status,
		},
	}
}

// --- Handlers ---

func (h *Handler) login(c *gin.Context) {
	var req loginRequest
	if !httpx.BindJSON(c, &req) {
		return
	}
	key := strings.ToLower(strings.TrimSpace(req.Email))
	if blocked, retry := h.failures.Blocked(key); blocked {
		c.Header("Retry-After", strconv.Itoa(int(math.Ceil(retry.Seconds()))))
		httpx.Fail(c, httpx.TooManyRequests("Demasiados intentos fallidos. Espera unos minutos y vuelve a intentarlo.").WithCode("TOO_MANY_REQUESTS"))
		return
	}
	s, err := h.svc.Login(c.Request.Context(), LoginInput{
		Email:        strings.TrimSpace(req.Email),
		Password:     req.Password,
		SelectedRole: strings.TrimSpace(req.SelectedRole),
		RememberMe:   req.RememberMe,
		UserAgent:    c.Request.UserAgent(),
		IP:           c.ClientIP(),
	})
	if err != nil {
		// Solo la contraseña equivocada cuenta como fallo (no un rol mal elegido).
		if errors.Is(err, ErrInvalidCredentials) {
			h.failures.Fail(key)
		}
		httpx.Fail(c, toHTTPError(err))
		return
	}
	h.failures.Reset(key)
	c.JSON(http.StatusOK, h.toSessionResponse(s))
}

func (h *Handler) loginRoles(c *gin.Context) {
	roles, err := h.svc.LoginRoles(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, roles)
}

func (h *Handler) refresh(c *gin.Context) {
	var req refreshRequest
	if !httpx.BindJSON(c, &req) {
		return
	}
	s, err := h.svc.Refresh(c.Request.Context(), req.RefreshToken, c.Request.UserAgent(), c.ClientIP())
	if err != nil {
		httpx.Fail(c, toHTTPError(err))
		return
	}
	c.JSON(http.StatusOK, h.toSessionResponse(s))
}

func (h *Handler) switchRole(c *gin.Context) {
	var req switchRoleRequest
	if !httpx.BindJSON(c, &req) {
		return
	}
	p, _ := authz.FromContext(c)
	s, err := h.svc.SwitchRole(c.Request.Context(), SwitchRoleInput{
		UserID:       p.UserID,
		RefreshToken: req.RefreshToken,
		RoleID:       req.RoleID,
		UserAgent:    c.Request.UserAgent(),
		IP:           c.ClientIP(),
	})
	if err != nil {
		httpx.Fail(c, toHTTPError(err))
		return
	}
	c.JSON(http.StatusOK, h.toSessionResponse(s))
}

func (h *Handler) logout(c *gin.Context) {
	var req refreshRequest
	if !httpx.BindJSON(c, &req) {
		return
	}
	if err := h.svc.Logout(c.Request.Context(), req.RefreshToken); err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, messageResponse{Message: "Sesión cerrada exitosamente"})
}

// Authenticate es el middleware que protege las rutas privadas de TODOS los
// módulos. Valida el access token, comprueba que la sesión siga vigente y deja
// el Principal en el contexto para authz.Require.
//
//	private := api.Group("", authHandler.Authenticate())
func (h *Handler) Authenticate() gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := bearerToken(c.GetHeader("Authorization"))
		if !ok {
			httpx.Fail(c, toHTTPError(sessionEnded(ReasonSessionExpired)))
			return
		}
		p, err := h.svc.Authenticate(c.Request.Context(), token)
		if err != nil {
			httpx.Fail(c, toHTTPError(err))
			return
		}
		authz.Set(c, p)
		// Quién hace la petición, para la auditoría de cualquier módulo.
		c.Request = c.Request.WithContext(audit.WithActor(c.Request.Context(), p.UserID, p.Email, p.RoleName))
		c.Next()
	}
}

func bearerToken(header string) (string, bool) {
	const prefix = "Bearer "
	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return "", false
	}
	return strings.TrimSpace(header[len(prefix):]), true
}

// toHTTPError traduce los errores del dominio. Aquí, y solo aquí, se decide el
// código HTTP: el servicio no sabe nada de HTTP.
func toHTTPError(err error) error {
	var ended *SessionEndedError
	switch {
	case errors.As(err, &ended):
		e := httpx.Unauthorized(ended.Reason.Message()).WithCode(string(ended.Reason))
		e.Title = "Sesión finalizada"
		return e
	case errors.Is(err, ErrInvalidCredentials):
		return httpx.Unauthorized("Correo o contraseña incorrectos").WithCode("INVALID_CREDENTIALS")
	case errors.Is(err, ErrAccountDisabled):
		return httpx.Forbidden(ReasonAccountDisabled.Message()).WithCode(string(ReasonAccountDisabled))
	case errors.Is(err, ErrEmailNotVerified):
		return httpx.Forbidden("Debes verificar tu correo antes de iniciar sesión. Revisa tu bandeja de entrada.").WithCode("EMAIL_NOT_VERIFIED")
	case errors.Is(err, ErrRoleNotAssigned):
		return httpx.Forbidden("No tienes el perfil seleccionado").WithCode("ROLE_NOT_ASSIGNED")
	default:
		return err // httpx.Fail lo convierte en 500 y lo registra
	}
}
