// CLI mínima de migraciones, para no exigir instalar la CLI de golang-migrate.
//
// Uso (desde backend/):
//
//	go run ./cmd/migrate up            aplica todas las pendientes
//	go run ./cmd/migrate down [n]      revierte n migraciones (por defecto 1)
//	go run ./cmd/migrate version       muestra la versión actual
//	go run ./cmd/migrate force V       marca la versión V como limpia (tras un fallo)
//	go run ./cmd/migrate new nombre    crea el par .up.sql / .down.sql siguiente
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"

	"github.com/golang-migrate/migrate/v4"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/config"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/database"
)

const migrationsDir = "migrations"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("comando requerido: up | down [n] | version | force V | new nombre")
	}

	// "new" solo crea archivos: no necesita base de datos ni configuración.
	if args[0] == "new" {
		if len(args) < 2 {
			return errors.New("uso: new nombre_de_la_migracion")
		}
		return newMigration(args[1])
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	m, err := database.NewMigrator(cfg.Database.URL)
	if err != nil {
		return err
	}
	defer m.Close()

	switch args[0] {
	case "up":
		err = m.Up()
	case "down":
		n := 1
		if len(args) > 1 {
			if n, err = strconv.Atoi(args[1]); err != nil || n < 1 {
				return errors.New("n debe ser un entero positivo")
			}
		}
		// Por seguridad solo se revierte un número explícito de pasos, nunca
		// "todo" sin querer (m.Down() borraría el esquema completo).
		err = m.Steps(-n)
	case "version":
	case "force":
		if len(args) < 2 {
			return errors.New("uso: force VERSION")
		}
		v, convErr := strconv.Atoi(args[1])
		if convErr != nil {
			return errors.New("VERSION debe ser un entero")
		}
		err = m.Force(v)
	default:
		return fmt.Errorf("comando desconocido: %s", args[0])
	}
	if err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}

	version, dirty, verr := m.Version()
	switch {
	case errors.Is(verr, migrate.ErrNilVersion):
		fmt.Println("sin migraciones aplicadas")
	case verr != nil:
		return verr
	default:
		fmt.Printf("versión actual: %d (dirty=%t)\n", version, dirty)
	}
	return nil
}

var validName = regexp.MustCompile(`^[a-z0-9_]+$`)
var seqPrefix = regexp.MustCompile(`^(\d{6})_`)

// newMigration calcula el siguiente número secuencial a partir de los archivos
// existentes. Se usan secuencias (000002) y no fechas para que el orden sea
// obvio al revisar la carpeta.
func newMigration(name string) error {
	if !validName.MatchString(name) {
		return errors.New("el nombre solo admite minúsculas, números y guion bajo")
	}
	entries, err := os.ReadDir(migrationsDir)
	if err != nil {
		return fmt.Errorf("ejecuta el comando desde backend/: %w", err)
	}
	var seqs []int
	for _, e := range entries {
		if mm := seqPrefix.FindStringSubmatch(e.Name()); mm != nil {
			n, _ := strconv.Atoi(mm[1])
			seqs = append(seqs, n)
		}
	}
	sort.Ints(seqs)
	next := 1
	if len(seqs) > 0 {
		next = seqs[len(seqs)-1] + 1
	}
	for _, dir := range []string{"up", "down"} {
		path := filepath.Join(migrationsDir, fmt.Sprintf("%06d_%s.%s.sql", next, name, dir))
		if err := os.WriteFile(path, []byte("-- "+dir+": "+name+"\n"), 0o644); err != nil {
			return err
		}
		fmt.Println("creado", path)
	}
	return nil
}
