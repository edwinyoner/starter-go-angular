package database

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	// Registra el driver "pgx5://" de golang-migrate (usa pgx v5, igual que la API).
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"github.com/edwinyoner/starter-go-angular-classic/backend/migrations"
)

// NewMigrator construye el migrador a partir de los archivos SQL embebidos.
//
// Por qué embebidos (embed.FS): el binario lleva sus propias migraciones, así
// que en producción basta con desplegar un único ejecutable, sin copiar la
// carpeta migrations/ ni instalar la CLI de golang-migrate.
func NewMigrator(databaseURL string) (*migrate.Migrate, error) {
	src, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return nil, fmt.Errorf("leyendo migraciones embebidas: %w", err)
	}
	m, err := migrate.NewWithSourceInstance("iofs", src, toMigrateURL(databaseURL))
	if err != nil {
		return nil, fmt.Errorf("inicializando migraciones: %w", err)
	}
	return m, nil
}

// MigrateUp aplica todas las migraciones pendientes. Si no hay ninguna, no es error.
func MigrateUp(databaseURL string, log *slog.Logger) error {
	m, err := NewMigrator(databaseURL)
	if err != nil {
		return err
	}
	defer m.Close()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("aplicando migraciones: %w", err)
	}
	version, dirty, _ := m.Version()
	log.Info("migraciones al día", "version", version, "dirty", dirty)
	return nil
}

// toMigrateURL cambia el esquema postgres:// por pgx5://, que es como
// golang-migrate identifica a su driver basado en pgx v5. La API sigue usando
// la URL estándar, así que en .env solo se configura una.
func toMigrateURL(url string) string {
	for _, prefix := range []string{"postgresql://", "postgres://"} {
		if rest, ok := strings.CutPrefix(url, prefix); ok {
			return "pgx5://" + rest
		}
	}
	return url
}
