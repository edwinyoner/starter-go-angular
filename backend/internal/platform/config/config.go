// Package config carga la configuración de la aplicación desde variables de entorno.
//
// Por qué variables de entorno: es la forma estándar (12-factor) de que el mismo
// binario corra en desarrollo, pruebas y producción sin recompilar, y evita que
// los secretos queden dentro del código o del repositorio.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"regexp"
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
	Mail     MailConfig
	Account  AccountConfig
	Limits   LimitsConfig
	Captcha  CaptchaConfig
}

// Proveedores de captcha admitidos (CAPTCHA_PROVIDER).
const (
	CaptchaNone      = "none"
	CaptchaTurnstile = "turnstile" // Cloudflare Turnstile
	CaptchaRecaptcha = "recaptcha" // reCAPTCHA de Google Cloud (Enterprise, v3 con puntaje)
)

// CaptchaConfig protege el login de bots. Cada proyecto elige el proveedor;
// en desarrollo queda en "none".
type CaptchaConfig struct {
	Provider  string  // none | turnstile | recaptcha
	SiteKey   string  // clave pública: la usa el panel
	SecretKey string  // Turnstile: clave secreta; reCAPTCHA: API key de Google Cloud
	ProjectID string  // solo reCAPTCHA: id del proyecto de Google Cloud
	MinScore  float64 // solo reCAPTCHA: puntaje mínimo (0 = bot, 1 = persona)
	// Hostnames: dominios del panel desde los que se acepta un token (el
	// proveedor informa en cuál se resolvió). Por defecto, el de FRONTEND_URL.
	Hostnames []string
	// AllowTestKeys acepta resultados de las claves de prueba de Turnstile
	// (siempre aprueban): solo fuera de producción.
	AllowTestKeys bool
}

// Enabled indica si hay un proveedor configurado.
func (c CaptchaConfig) Enabled() bool { return c.Provider != "" && c.Provider != CaptchaNone }

// AppConfig contiene datos generales y de marca, configurables por cliente.
type AppConfig struct {
	Name        string // nombre visible del sistema (correos, títulos)
	Env         string // development | production | test
	FrontendURL string // URL del panel: los enlaces de los correos apuntan aquí
}

// MailConfig controla el envío de correos y su apariencia.
type MailConfig struct {
	Driver       string // smtp | log
	SMTPHost     string
	SMTPPort     int
	SMTPUsername string
	SMTPPassword string
	SMTPTLS      string // none | starttls | tls
	From         string
	FromName     string
	BrandColor   string // #RRGGBB
	LogoURL      string // opcional
}

// AccountConfig controla la vigencia de los enlaces enviados por correo.
type AccountConfig struct {
	VerificationTTL time.Duration
	ResetTTL        time.Duration
}

// LimitsConfig son los límites por IP de las rutas públicas.
type LimitsConfig struct {
	LoginPerMinute    int // intentos de login por minuto
	EmailPer15Minutes int // solicitudes que envían correo cada 15 minutos
	// Fallos de contraseña por CUENTA cada 15 minutos (aunque cambie la IP).
	LoginFailuresPerAccount int
	// Peticiones por minuto de una IP a TODA la API (0 = sin límite).
	APIPerMinute int
	// Logins atendidos a la vez (0 = el doble de los núcleos de la CPU).
	LoginMaxConcurrent int
}

// HTTPConfig controla el servidor HTTP.
type HTTPConfig struct {
	Port            int
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	ShutdownTimeout time.Duration
	CORSOrigins     []string // orígenes permitidos del frontend
	// TrustedProxies: IPs o rangos CIDR de los proxies inversos (nginx, balanceador)
	// de los que se acepta X-Forwarded-For para conocer la IP real del cliente.
	// Vacío = no se confía en nadie y se usa la IP de la conexión.
	TrustedProxies []string
}

// DatabaseConfig controla la conexión a PostgreSQL.
type DatabaseConfig struct {
	URL              string
	MaxConns         int32
	MinConns         int32
	MigrateOnStartup bool // aplica migraciones pendientes al arrancar la API
	// StatementTimeout corta cualquier consulta que tarde más (0 = sin tope).
	StatementTimeout time.Duration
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

	// Datos de la empresa para el PRIMER arranque (luego se editan en el panel
	// y estos valores ya no se usan). Si se omiten, el nombre comercial es
	// APP_NAME, el del sistema es "System" y el RUC queda pendiente de
	// completar en el panel.
	CompanyLegalName  string
	CompanyTradeName  string
	CompanySystemName string
	CompanyTaxID      string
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
			Name:        p.str("APP_NAME", "Starter"),
			Env:         p.str("APP_ENV", EnvDevelopment),
			FrontendURL: strings.TrimRight(p.str("FRONTEND_URL", "http://localhost:4200"), "/"),
		},
		HTTP: HTTPConfig{
			Port:            p.int("HTTP_PORT", 8080),
			ReadTimeout:     p.duration("HTTP_READ_TIMEOUT", 15*time.Second),
			WriteTimeout:    p.duration("HTTP_WRITE_TIMEOUT", 15*time.Second),
			ShutdownTimeout: p.duration("HTTP_SHUTDOWN_TIMEOUT", 10*time.Second),
			CORSOrigins:     p.list("CORS_ALLOWED_ORIGINS", []string{"http://localhost:4200"}),
			TrustedProxies:  p.list("TRUSTED_PROXIES", nil),
		},
		Database: DatabaseConfig{
			URL:              p.required("DATABASE_URL"),
			MaxConns:         int32(p.int("DATABASE_MAX_CONNS", 10)),
			MinConns:         int32(p.int("DATABASE_MIN_CONNS", 1)),
			MigrateOnStartup: p.bool("DATABASE_MIGRATE_ON_STARTUP", true),
			StatementTimeout: p.duration("DATABASE_STATEMENT_TIMEOUT", 10*time.Second),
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
			AdminEmail:        strings.ToLower(p.str("ADMIN_EMAIL", "")),
			AdminPassword:     os.Getenv("ADMIN_PASSWORD"), // sin recortar: los espacios cuentan
			AdminFirstName:    p.str("ADMIN_FIRST_NAME", "Admin"),
			AdminLastName:     p.str("ADMIN_LAST_NAME", "Sistema"),
			CompanyLegalName:  p.str("COMPANY_LEGAL_NAME", ""),
			CompanyTradeName:  p.str("COMPANY_TRADE_NAME", ""),
			CompanySystemName: p.str("COMPANY_SYSTEM_NAME", "System"),
			CompanyTaxID:      p.str("COMPANY_TAX_ID", ""),
		},
		Storage: StorageConfig{
			Dir:           p.str("STORAGE_DIR", "storage"),
			PublicBaseURL: p.str("PUBLIC_BASE_URL", "http://localhost:8080"),
		},
		Mail: MailConfig{
			Driver:       strings.ToLower(p.str("MAIL_DRIVER", "smtp")),
			SMTPHost:     p.str("SMTP_HOST", "localhost"),
			SMTPPort:     p.int("SMTP_PORT", 1025),
			SMTPUsername: p.str("SMTP_USERNAME", ""),
			SMTPPassword: os.Getenv("SMTP_PASSWORD"),
			SMTPTLS:      strings.ToLower(p.str("SMTP_TLS", "none")),
			From:         p.str("MAIL_FROM", "no-reply@example.com"),
			FromName:     p.str("MAIL_FROM_NAME", ""),
			BrandColor:   p.str("BRAND_COLOR", "#0B1F3A"),
			LogoURL:      p.str("BRAND_LOGO_URL", ""),
		},
		Account: AccountConfig{
			VerificationTTL: p.duration("EMAIL_VERIFICATION_TTL", 24*time.Hour),
			ResetTTL:        p.duration("PASSWORD_RESET_TTL", time.Hour),
		},
		Limits: LimitsConfig{
			LoginPerMinute:          p.int("RATE_LIMIT_LOGIN_PER_MINUTE", 10),
			EmailPer15Minutes:       p.int("RATE_LIMIT_EMAIL_PER_15M", 5),
			LoginFailuresPerAccount: p.int("RATE_LIMIT_LOGIN_FAILURES_PER_ACCOUNT", 10),
			APIPerMinute:            p.int("RATE_LIMIT_API_PER_MINUTE", 1200),
			LoginMaxConcurrent:      p.int("LOGIN_MAX_CONCURRENT", 0),
		},
		Captcha: CaptchaConfig{
			Provider:  strings.ToLower(p.str("CAPTCHA_PROVIDER", CaptchaNone)),
			SiteKey:   p.str("CAPTCHA_SITE_KEY", ""),
			SecretKey: os.Getenv("CAPTCHA_SECRET_KEY"),
			ProjectID: p.str("RECAPTCHA_PROJECT_ID", ""),
			MinScore:  p.float("RECAPTCHA_MIN_SCORE", 0.5),
			Hostnames: p.list("CAPTCHA_HOSTNAMES", nil),
		},
	}
	cfg.Captcha.AllowTestKeys = !cfg.IsProduction()
	if len(cfg.Captcha.Hostnames) == 0 {
		if u, err := url.Parse(cfg.App.FrontendURL); err == nil && u.Hostname() != "" {
			cfg.Captcha.Hostnames = []string{u.Hostname()}
		}
	}
	if cfg.Mail.FromName == "" {
		cfg.Mail.FromName = cfg.App.Name
	}
	if cfg.Seed.CompanyTradeName == "" {
		cfg.Seed.CompanyTradeName = cfg.App.Name
	}
	if cfg.Seed.CompanyLegalName == "" {
		cfg.Seed.CompanyLegalName = cfg.Seed.CompanyTradeName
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
	errs = append(errs, validateMail(cfg)...)
	errs = append(errs, validateTrustedProxies(cfg.HTTP.TrustedProxies)...)
	errs = append(errs, validateProductionURLs(cfg)...)
	errs = append(errs, validateCaptcha(cfg.Captcha)...)
	if cfg.IsProduction() && cfg.Captcha.Enabled() {
		for _, h := range cfg.Captcha.Hostnames {
			if h == "localhost" || h == "127.0.0.1" || h == "::1" {
				errs = append(errs, errors.New("en producción CAPTCHA_HOSTNAMES no puede incluir localhost"))
			}
		}
	}
	if cfg.Limits.APIPerMinute < 0 || cfg.Limits.LoginMaxConcurrent < 0 {
		errs = append(errs, errors.New("RATE_LIMIT_API_PER_MINUTE y LOGIN_MAX_CONCURRENT no pueden ser negativos"))
	}
	if cfg.Database.StatementTimeout < 0 {
		errs = append(errs, errors.New("DATABASE_STATEMENT_TIMEOUT no puede ser negativo"))
	}
	if !isHTTPURL(cfg.App.FrontendURL) {
		errs = append(errs, errors.New("FRONTEND_URL debe ser una URL http(s), p. ej. https://panel.cliente.com"))
	}
	if cfg.Account.VerificationTTL <= 0 || cfg.Account.ResetTTL <= 0 {
		errs = append(errs, errors.New("EMAIL_VERIFICATION_TTL y PASSWORD_RESET_TTL deben ser mayores que cero"))
	}
	if cfg.Limits.LoginPerMinute < 1 || cfg.Limits.EmailPer15Minutes < 1 || cfg.Limits.LoginFailuresPerAccount < 1 {
		errs = append(errs, errors.New("RATE_LIMIT_LOGIN_PER_MINUTE, RATE_LIMIT_EMAIL_PER_15M y RATE_LIMIT_LOGIN_FAILURES_PER_ACCOUNT deben ser al menos 1"))
	}
	if cfg.Database.MinConns > cfg.Database.MaxConns {
		errs = append(errs, errors.New("DATABASE_MIN_CONNS no puede ser mayor que DATABASE_MAX_CONNS"))
	}

	if len(errs) > 0 {
		return Config{}, fmt.Errorf("configuración inválida: %w", errors.Join(errs...))
	}
	return cfg, nil
}

var hexColor = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// validateMail revisa la configuración de correo.
//
// En producción se exige SMTP real y cifrado: con MAIL_DRIVER=log nadie
// recibiría los enlaces de verificación, y sin TLS la contraseña del SMTP y
// los enlaces de un solo uso viajarían en claro.
func validateMail(cfg Config) []error {
	var errs []error
	m := cfg.Mail
	switch m.Driver {
	case "smtp", "log":
	default:
		errs = append(errs, errors.New("MAIL_DRIVER debe ser smtp o log"))
	}
	switch m.SMTPTLS {
	case "none", "starttls", "tls":
	default:
		errs = append(errs, errors.New("SMTP_TLS debe ser none, starttls o tls"))
	}
	if !hexColor.MatchString(m.BrandColor) {
		errs = append(errs, errors.New("BRAND_COLOR debe tener el formato #RRGGBB"))
	}
	if m.LogoURL != "" && !isHTTPURL(m.LogoURL) {
		errs = append(errs, errors.New("BRAND_LOGO_URL debe ser una URL http(s)"))
	}
	if cfg.IsProduction() {
		if m.Driver != "smtp" {
			errs = append(errs, errors.New("en producción MAIL_DRIVER debe ser smtp"))
		}
		if m.SMTPTLS == "none" && m.SMTPHost != "localhost" && m.SMTPHost != "127.0.0.1" {
			errs = append(errs, errors.New("en producción SMTP_TLS debe ser starttls o tls"))
		}
	}
	return errs
}

// validateTrustedProxies exige IPs o rangos CIDR válidos y rechaza los que
// abarcan todo Internet: confiar en cualquiera permitiría a un cliente
// inventarse la IP con X-Forwarded-For y saltarse los límites de intentos.
func validateTrustedProxies(entries []string) []error {
	var errs []error
	for _, e := range entries {
		if ip := net.ParseIP(e); ip != nil {
			if ip.IsUnspecified() {
				errs = append(errs, fmt.Errorf("TRUSTED_PROXIES: %q no es la IP de un proxy", e))
			}
			continue
		}
		_, network, err := net.ParseCIDR(e)
		if err != nil {
			errs = append(errs, fmt.Errorf("TRUSTED_PROXIES: %q no es una IP ni un rango CIDR (p. ej. 10.0.0.5 o 10.0.0.0/24)", e))
			continue
		}
		if ones, _ := network.Mask.Size(); ones == 0 {
			errs = append(errs, fmt.Errorf("TRUSTED_PROXIES: %q confía en todo Internet; indica solo la red de tus proxies", e))
		}
	}
	return errs
}

// validateCaptcha exige las claves del proveedor elegido: un captcha a medio
// configurar dejaría a todos sin poder iniciar sesión.
func validateCaptcha(c CaptchaConfig) []error {
	var errs []error
	switch c.Provider {
	case CaptchaNone:
	case CaptchaTurnstile:
		if c.SiteKey == "" || c.SecretKey == "" {
			errs = append(errs, errors.New("con CAPTCHA_PROVIDER=turnstile, CAPTCHA_SITE_KEY y CAPTCHA_SECRET_KEY son obligatorias"))
		}
	case CaptchaRecaptcha:
		if c.SiteKey == "" || c.SecretKey == "" || c.ProjectID == "" {
			errs = append(errs, errors.New("con CAPTCHA_PROVIDER=recaptcha, CAPTCHA_SITE_KEY, CAPTCHA_SECRET_KEY (API key) y RECAPTCHA_PROJECT_ID son obligatorias"))
		}
		if c.MinScore < 0 || c.MinScore > 1 {
			errs = append(errs, errors.New("RECAPTCHA_MIN_SCORE debe estar entre 0 y 1"))
		}
	default:
		errs = append(errs, errors.New("CAPTCHA_PROVIDER debe ser none, turnstile o recaptcha"))
	}
	return errs
}

// validateProductionURLs: en producción el panel y los orígenes de CORS van
// por HTTPS y nunca apuntan a localhost. Con HTTP, los tokens y las
// contraseñas viajarían en claro; un origen localhost olvidado dejaría que
// cualquier página servida en la máquina del usuario llame a la API.
func validateProductionURLs(cfg Config) []error {
	if !cfg.IsProduction() {
		return nil
	}
	var errs []error
	if !isPublicHTTPS(cfg.App.FrontendURL) {
		errs = append(errs, errors.New("en producción FRONTEND_URL debe ser https y no localhost"))
	}
	for _, o := range cfg.HTTP.CORSOrigins {
		if o == "*" || !isPublicHTTPS(o) {
			errs = append(errs, fmt.Errorf("en producción CORS_ALLOWED_ORIGINS solo admite orígenes https públicos (no %q)", o))
		}
	}
	return errs
}

func isPublicHTTPS(s string) bool {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return false
	}
	h := u.Hostname()
	return h != "localhost" && h != "127.0.0.1" && h != "::1"
}

func isHTTPURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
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

func (p parser) float(key string, def float64) float64 {
	raw := p.str(key, "")
	if raw == "" {
		return def
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		*p.errs = append(*p.errs, fmt.Errorf("%s debe ser un número (ej. 0.5)", key))
		return def
	}
	return f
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
