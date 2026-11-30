package ratelimit

import (
	"time"

	"github.com/gin-gonic/gin"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/httpx"
)

// Concurrency deja pasar como mucho max peticiones A LA VEZ por la ruta.
//
// Para qué: comprobar una contraseña con bcrypt cuesta ~100 ms de CPU a
// propósito. Miles de logins por segundo desde miles de IPs (cada una dentro
// de su límite) podrían ocupar toda la CPU y dejar sin servicio al resto del
// panel. Con este tope, el login se satura solo, y los usuarios que ya
// están dentro siguen trabajando.
//
// Una petición espera hasta wait por un lugar; si no lo consigue, recibe 503
// enseguida (sin gastar CPU) y el panel puede reintentar.
func Concurrency(max int, wait time.Duration) gin.HandlerFunc {
	slots := make(chan struct{}, max)
	return func(c *gin.Context) {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case slots <- struct{}{}:
		case <-timer.C:
			busy(c)
			return
		case <-c.Request.Context().Done():
			busy(c)
			return
		}
		defer func() { <-slots }()
		c.Next()
	}
}

func busy(c *gin.Context) {
	c.Header("Retry-After", "2")
	httpx.Fail(c, httpx.ServiceUnavailable("El sistema está atendiendo muchas solicitudes. Vuelve a intentarlo en unos segundos.").WithCode("SERVER_BUSY"))
}
