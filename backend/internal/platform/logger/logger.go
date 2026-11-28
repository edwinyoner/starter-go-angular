// Package logger configura log/slog para toda la aplicación.
package logger

import (
	"log/slog"
	"os"
	"strings"
)

// New crea el logger raíz.
//
// Por qué dos formatos: en producción se usa JSON porque los agregadores de
// logs (Loki, CloudWatch, Datadog) lo indexan por campo; en desarrollo se usa
// texto porque es más fácil de leer en la terminal.
//
// Regla del proyecto: nunca registrar contraseñas ni tokens. Los manejadores
// deben pasar solo identificadores (id de usuario, request id), no secretos.
func New(env, level string) *slog.Logger {
	opts := &slog.HandlerOptions{Level: parseLevel(level)}

	var handler slog.Handler
	if env == "production" {
		handler = slog.NewJSONHandler(os.Stdout, opts)
	} else {
		handler = slog.NewTextHandler(os.Stdout, opts)
	}
	return slog.New(handler)
}

func parseLevel(level string) slog.Level {
	switch strings.ToLower(level) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
