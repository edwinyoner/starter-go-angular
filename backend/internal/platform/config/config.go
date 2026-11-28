// Package config carga la configuración de la aplicación desde variables de entorno.
//
// Por qué variables de entorno: es la forma estándar (12-factor) de que el mismo
// binario corra en desarrollo, pruebas y producción sin recompilar, y evita que
// los secretos queden dentro del código o del repositorio.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Entornos admitidos. Se usan para decidir el formato de logs y el modo de Gin.
const (
	EnvDevelopment = "development"
	EnvProduction  = "production"
	EnvTest        = "test"
)

// Config agrupa toda la configuración. Se construye una sola vez al arrancar y
// se pasa explícitamente a quien la necesite (sin variables globales).
type Config struct {
	App      AppConfig
	HTTP     HTTPConfig
	Database DatabaseConfig
	Log      LogConfig
	Auth     AuthConfig
	Seed     SeedConfig
	Storage  StorageConfig
}

// AppConfig contiene datos generales y de marca, configurables por cliente.
type AppConfig struct {
	Name string // nombre visible del sistema (correos, títulos)
	Env  string // development | production | test
}

// HTTPConfig controla el servidor HTTP.
type HTTPConfig struct {
	Port            int
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	ShutdownTimeout time.Duration
	CORSOrigins     []string // orígenes permitidos del frontend
}

// DatabaseConfig controla la conexión a PostgreSQL.
type DatabaseConfig struct {
	URL              string
	MaxConns         int32
	MinConns         int32
	MigrateOnStartup bool // aplica migraciones pendientes al arrancar la API
}

// AuthConfig controla tokens y contraseñas.
type AuthConfig struct {
	JWTSecret          []byte        // clave HMAC; mínimo 32 bytes
	JWTIssuer          string        // claim "iss": identifica al emisor
	AccessTTL          time.Duration // vida del access token (corto)
	RefreshTTL         time.Duration // vida de la sesión sin "recordarme"
	RefreshRememberTTL time.Duration // vida de la sesión con "recordarme"
	BcryptCost         int
}

// SeedConfig son los datos del ADMIN inicial. Solo se usan si ese correo no
// existe todavía; nunca sobrescriben una cuenta existente.
type SeedConfig struct {
	AdminEmail     string
	AdminPassword  string
	AdminFirstName string
	AdminLastName  string
}

// StorageConfig controla dónde se guardan los archivos subidos.
type StorageConfig struct {
	Dir           string // carpeta en disco (fuera del repositorio en producción)
	PublicBaseURL string // URL pública de la API, para armar los enlaces a los archivos
}

// LogConfig controla el nivel de logs.
type LogConfig struct {
	Level string // debug | info | warn | error
}

// IsProduction indica si la aplicación corre en producción.
func (c Config) IsProduction() bool { return c.App.Env == EnvProduction }

// Load lee el archivo .env (si existe) y luego las variables de entorno.
//
// Paso a paso:
//  1. godotenv.Load no sobrescribe variables ya definidas: en producción manda
//     el entorno real y el .env solo ayuda en desarrollo local.
//  2. Cada valor tiene un valor por defecto razonable, salvo los que no pueden
//     adivinarse (DATABASE_URL), que son obligatorios.
//  3. Se validan todos los errores juntos para que quien configura vea la
//     lista completa de una vez, no uno por arranque.
func Load() (Config, error) {
	// Se busca .env en el directorio actual y en el padre (raíz del repositorio),
	// porque el backend puede ejecutarse desde backend/ o desde la raíz.
	// Se carga cada archivo por separado: godotenv.Load con varios archivos se
	// detiene en el primero que no existe y no leería el siguiente. Como Load
	// no sobrescribe, si existieran ambos gana el del directorio actual.
	for _, path := range []string{".env", "../.env"} {
		_ = godotenv.Load(path)
	}

	var errs []error
	p := parser{errs: &errs}

	cfg := Config{
		App: AppConfig{
			Name: p.str("APP_NAME", "Starter"),
			Env:  p.str("APP_ENV", EnvDevelopment),
		},
		HTTP: HTTPConfig{
			Port:            p.int("HTTP_PORT", 8080),
			ReadTimeout:     p.duration("HTTP_READ_TIMEOUT", 15*time.Second),
			WriteTimeout:    p.duration("HTTP_WRITE_TIMEOUT", 15*time.Second),
			ShutdownTimeout: p.duration("HTTP_SHUTDOWN_TIMEOUT", 10*time.Second),
			CORSOrigins:     p.list("CORS_ALLOWED_ORIGINS", []string{"http://localhost:4200"}),
		},
		Database: DatabaseConfig{
			URL:              p.required("DATABASE_URL"),
			MaxConns:         int32(p.int("DATABASE_MAX_CONNS", 10)),
			MinConns:         int32(p.int("DATABASE_MIN_CONNS", 1)),
			MigrateOnStartup: p.bool("DATABASE_MIGRATE_ON_STARTUP", true),
		},
		Log: LogConfig{
			Level: p.str("LOG_LEVEL", "info"),
		},
		Auth: AuthConfig{
			JWTSecret: []byte(p.required("JWT_SECRET")),
			JWTIssuer: p.str("JWT_ISSUER", "starter-api"),
			// Mismos valores que auth-service: 30 min, 7 días y 30 días.
			AccessTTL:          p.duration("JWT_ACCESS_TTL", 30*time.Minute),
			RefreshTTL:         p.duration("JWT_REFRESH_TTL", 7*24*time.Hour),
			RefreshRememberTTL: p.duration("JWT_REFRESH_REMEMBER_TTL", 30*24*time.Hour),
			BcryptCost:         p.int("BCRYPT_COST", 12),
		},
		Seed: SeedConfig{
			AdminEmail:     strings.ToLower(p.str("ADMIN_EMAIL", "")),
			AdminPassword:  os.Getenv("ADMIN_PASSWORD"), // sin recortar: los espacios cuentan
			AdminFirstName: p.str("ADMIN_FIRST_NAME", "Admin"),
			AdminLastName:  p.str("ADMIN_LAST_NAME", "Sistema"),
		},
		Storage: StorageConfig{
			Dir:           p.str("STORAGE_DIR", "storage"),
			PublicBaseURL: p.str("PUBLIC_BASE_URL", "http://localhost:8080"),
		},
	}

	switch cfg.App.Env {
	case EnvDevelopment, EnvProduction, EnvTest:
	default:
		errs = append(errs, fmt.Errorf("APP_ENV debe ser %s, %s o %s", EnvDevelopment, EnvProduction, EnvTest))
	}
	// Una clave HMAC corta se puede adivinar por fuerza bruta y permitiría
	// fabricar tokens válidos. 32 bytes = 256 bits, lo que pide HS256.
	if n := len(cfg.Auth.JWTSecret); n > 0 && n < 32 {
		errs = append(errs, errors.New("JWT_SECRET debe tener al menos 32 caracteres (genera una con: openssl rand -base64 48)"))
	}
	// El valor de ejemplo de .env.example es público (está en GitHub): con él
	// cualquiera podría firmar tokens. En producción se rechaza explícitamente.
	if cfg.IsProduction() && strings.HasPrefix(string(cfg.Auth.JWTSecret), "reemplaza-") {
		errs = append(errs, errors.New("JWT_SECRET usa el valor de ejemplo; genera una clave propia"))
	}
	if cfg.Auth.AccessTTL <= 0 || cfg.Auth.RefreshTTL <= 0 || cfg.Auth.RefreshRememberTTL <= 0 {
		errs = append(errs, errors.New("JWT_ACCESS_TTL, JWT_REFRESH_TTL y JWT_REFRESH_REMEMBER_TTL deben ser mayores que cero"))
	}
	// bcrypt acepta 4..31; menos de 10 es débil y más de 14 hace el login muy lento.
	if cfg.Auth.BcryptCost < 10 || cfg.Auth.BcryptCost > 14 {
		errs = append(errs, errors.New("BCRYPT_COST debe estar entre 10 y 14"))
	}
	if cfg.Database.MinConns > cfg.Database.MaxConns {
		errs = append(errs, errors.New("DATABASE_MIN_CONNS no puede ser mayor que DATABASE_MAX_CONNS"))
	}

	if len(errs) > 0 {
		return Config{}, fmt.Errorf("configuración inválida: %w", errors.Join(errs...))
	}
	return cfg, nil
}

// parser acumula errores de conversión en lugar de cortar en el primero.
type parser struct{ errs *[]error }

func (p parser) str(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

func (p parser) required(key string) string {
	v := p.str(key, "")
	if v == "" {
		*p.errs = append(*p.errs, fmt.Errorf("%s es obligatoria", key))
	}
	return v
}

func (p parser) int(key string, def int) int {
	raw := p.str(key, "")
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		*p.errs = append(*p.errs, fmt.Errorf("%s debe ser un número entero", key))
		return def
	}
	return n
}

func (p parser) bool(key string, def bool) bool {
	raw := p.str(key, "")
	if raw == "" {
		return def
	}
	b, err := strconv.ParseBool(raw)
	if err != nil {
		*p.errs = append(*p.errs, fmt.Errorf("%s debe ser true o false", key))
		return def
	}
	return b
}

func (p parser) duration(key string, def time.Duration) time.Duration {
	raw := p.str(key, "")
	if raw == "" {
		return def
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		*p.errs = append(*p.errs, fmt.Errorf("%s debe ser una duración válida (ej. 15s, 5m)", key))
		return def
	}
	return d
}

func (p parser) list(key string, def []string) []string {
	raw := p.str(key, "")
	if raw == "" {
		return def
	}
	var out []string
	for _, item := range strings.Split(raw, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}
