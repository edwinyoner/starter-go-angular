package audit

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/permissions"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/authz"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/httpx"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/pagination"
)

type Handler struct {
	repo  Repository
	authn gin.HandlerFunc
}

func NewHandler(repo Repository, authn gin.HandlerFunc) *Handler {
	return &Handler{repo: repo, authn: authn}
}

// RegisterRoutes: solo lectura. No hay rutas para editar ni borrar: la
// auditoría no se toca (además, la base lo impide con un trigger).
func (h *Handler) RegisterRoutes(api *gin.RouterGroup) {
	g := api.Group("/audit", h.authn, authz.Require(permissions.AuditRead))
	g.GET("", h.list)
}

type response struct {
	ID         int64           `json:"id"`
	OccurredAt time.Time       `json:"occurredAt"`
	ActorID    *int64          `json:"actorId"`
	ActorEmail *string         `json:"actorEmail"`
	ActorName  *string         `json:"actorName"`
	ActiveRole *string         `json:"activeRole"`
	Action     string          `json:"action"`
	Entity     string          `json:"entity"`
	EntityID   *int64          `json:"entityId"`
	Changes    json.RawMessage `json:"changes"`
	IPAddress  *string         `json:"ipAddress"`
	UserAgent  *string         `json:"userAgent"`
}

// GET /audit?page&size&actorId&entity&entityId&action&from&to&search&sortDirection
//
//	from y to: fecha y hora RFC 3339 (2026-11-29T00:00:00-05:00); el panel
//	envía el inicio del día elegido y el inicio del día siguiente.
func (h *Handler) list(c *gin.Context) {
	p, err := pagination.FromQuery(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	f, err := parseFilter(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	items, total, err := h.repo.List(c.Request.Context(), f, p)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	out := make([]response, len(items))
	for i, l := range items {
		out[i] = response{
			ID: l.ID, OccurredAt: l.OccurredAt, ActorID: l.ActorID, ActorEmail: l.ActorEmail, ActorName: l.ActorName,
			ActiveRole: l.ActiveRole, Action: l.Action, Entity: l.Entity, EntityID: l.EntityID,
			Changes: l.Changes, IPAddress: l.IPAddress, UserAgent: l.UserAgent,
		}
	}
	c.JSON(http.StatusOK, pagination.New(out, p, total))
}

// Solo letras minúsculas, guiones bajos y puntos: así un valor de acción o de
// entidad nunca lleva comodines de LIKE ni nada raro.
var namePattern = regexp.MustCompile(`^[a-z_]+(\.[a-z_]*)?$`)

func parseFilter(c *gin.Context) (Filter, error) {
	f := Filter{Search: c.Query("search")}
	fields := map[string]string{}

	parseID := func(key string) *int64 {
		raw := c.Query(key)
		if raw == "" {
			return nil
		}
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 1 {
			fields[key] = "Debe ser un número entero positivo"
			return nil
		}
		return &n
	}
	parseTime := func(key string) *time.Time {
		raw := c.Query(key)
		if raw == "" {
			return nil
		}
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			fields[key] = "Debe ser una fecha y hora RFC 3339"
			return nil
		}
		return &t
	}

	f.ActorID = parseID("actorId")
	f.EntityID = parseID("entityId")
	f.From = parseTime("from")
	f.To = parseTime("to")
	if v := c.Query("entity"); v != "" {
		if !namePattern.MatchString(v) || len(v) > 60 {
			fields["entity"] = "Valor no válido"
		}
		f.Entity = v
	}
	if v := c.Query("action"); v != "" {
		if !namePattern.MatchString(v) || len(v) > 60 {
			fields["action"] = "Valor no válido"
		}
		f.Action = v
	}
	switch c.Query("sortDirection") {
	case "", "desc":
	case "asc":
		f.Asc = true
	default:
		fields["sortDirection"] = "Debe ser asc o desc"
	}
	if len(c.Query("search")) > 100 {
		fields["search"] = "Máximo 100 caracteres"
	}
	if len(fields) > 0 {
		return Filter{}, httpx.Validation(fields)
	}
	return f, nil
}
