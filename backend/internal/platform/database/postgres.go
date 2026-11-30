// Package database administra la conexión a PostgreSQL (pgx) y las migraciones.
package database

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/config"
)

// Connect abre el pool de conexiones y verifica que la base responda.
//
// Por qué un pool: cada petición HTTP toma una conexión prestada y la devuelve,
// en vez de abrir una nueva (lo que cuesta un viaje de red y autenticación).
//
// Por qué reintentos: con Docker Compose la API puede arrancar antes de que
// PostgreSQL acepte conexiones; reintentar unos segundos evita fallos falsos.
func Connect(ctx context.Context, cfg config.DatabaseConfig, log *slog.Logger) (*pgxpool.Pool, error) {
	poolCfg, err := pgxpool.ParseConfig(cfg.URL)
	if err != nil {
		// No se incluye la URL en el error: contiene la contraseña.
		return nil, fmt.Errorf("DATABASE_URL inválida: %w", err)
	}
	poolCfg.MaxConns = cfg.MaxConns
	poolCfg.MinConns = cfg.MinConns
	poolCfg.MaxConnIdleTime = 5 * time.Minute
	poolCfg.HealthCheckPeriod = 30 * time.Second
	// Tope por consulta: una consulta lenta (o forzada por un atacante) no
	// puede quedarse con una conexión del pool indefinidamente. Las
	// migraciones usan su propia conexión y no lo heredan.
	if cfg.StatementTimeout > 0 {
		poolCfg.ConnConfig.RuntimeParams["statement_timeout"] = strconv.FormatInt(cfg.StatementTimeout.Milliseconds(), 10)
	}

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("creando pool de PostgreSQL: %w", err)
	}

	const attempts = 10
	for i := 1; i <= attempts; i++ {
		pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		err = pool.Ping(pingCtx)
		cancel()
		if err == nil {
			log.Info("conectado a PostgreSQL",
				"host", poolCfg.ConnConfig.Host,
				"database", poolCfg.ConnConfig.Database)
			return pool, nil
		}
		log.Warn("PostgreSQL aún no responde, reintentando", "intento", i, "de", attempts)
		select {
		case <-ctx.Done():
			pool.Close()
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
	pool.Close()
	return nil, fmt.Errorf("no se pudo conectar a PostgreSQL tras %d intentos: %w", attempts, err)
}
