package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// base define lo mínimo para que Load funcione. t.Setenv restaura el entorno
// al terminar cada prueba.
func base(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://u:p@localhost:5432/db")
	t.Setenv("JWT_SECRET", "una-clave-de-prueba-con-mas-de-32-caracteres")
	t.Setenv("APP_ENV", "development")
	t.Setenv("MAIL_DRIVER", "smtp")
	t.Setenv("SMTP_TLS", "none")
	t.Setenv("SMTP_HOST", "localhost")
	t.Setenv("BRAND_COLOR", "#0B1F3A")
	t.Setenv("FRONTEND_URL", "http://localhost:4200")
}

func TestLoadDefaults(t *testing.T) {
	base(t)
	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, "http://localhost:4200", cfg.App.FrontendURL)
	assert.Equal(t, cfg.App.Name, cfg.Mail.FromName, "el remitente usa APP_NAME si no se define")
	assert.Equal(t, 10, cfg.Limits.LoginPerMinute)
	assert.Positive(t, cfg.Account.VerificationTTL)
}

func TestLoadRejects(t *testing.T) {
	cases := map[string]map[string]string{
		"sin DATABASE_URL":               {"DATABASE_URL": ""},
		"JWT_SECRET corto":               {"JWT_SECRET": "corta"},
		"JWT_SECRET de ejemplo en prod":  {"APP_ENV": "production", "JWT_SECRET": "reemplaza-por-una-clave-aleatoria-de-al-menos-32-caracteres", "SMTP_TLS": "tls"},
		"BCRYPT_COST bajo":               {"BCRYPT_COST": "8"},
		"APP_ENV desconocido":            {"APP_ENV": "staging"},
		"MAIL_DRIVER desconocido":        {"MAIL_DRIVER": "sendgrid"},
		"BRAND_COLOR con CSS":            {"BRAND_COLOR": "red;background:url(x)"},
		"FRONTEND_URL sin esquema":       {"FRONTEND_URL": "panel.cliente.com"},
		"producción con MAIL_DRIVER=log": {"APP_ENV": "production", "MAIL_DRIVER": "log", "SMTP_TLS": "tls"},
		"producción sin TLS":             {"APP_ENV": "production", "SMTP_HOST": "smtp.cliente.com"},
		"producción con panel en http":   {"APP_ENV": "production", "SMTP_TLS": "tls", "CORS_ALLOWED_ORIGINS": "https://panel.cliente.com", "FRONTEND_URL": "http://panel.cliente.com"},
		"producción con CORS localhost":  {"APP_ENV": "production", "SMTP_TLS": "tls", "FRONTEND_URL": "https://panel.cliente.com", "CORS_ALLOWED_ORIGINS": "https://panel.cliente.com,http://localhost:4200"},
		"captcha desconocido":            {"CAPTCHA_PROVIDER": "hcaptcha"},
		"turnstile sin clave secreta":    {"CAPTCHA_PROVIDER": "turnstile", "CAPTCHA_SITE_KEY": "sitio"},
		"recaptcha sin proyecto":         {"CAPTCHA_PROVIDER": "recaptcha", "CAPTCHA_SITE_KEY": "sitio", "CAPTCHA_SECRET_KEY": "api"},
		"recaptcha con puntaje inválido": {"CAPTCHA_PROVIDER": "recaptcha", "CAPTCHA_SITE_KEY": "s", "CAPTCHA_SECRET_KEY": "a", "RECAPTCHA_PROJECT_ID": "p", "RECAPTCHA_MIN_SCORE": "1.5"},
		"captcha con localhost en prod":  {"APP_ENV": "production", "SMTP_TLS": "tls", "FRONTEND_URL": "https://panel.cliente.com", "CORS_ALLOWED_ORIGINS": "https://panel.cliente.com", "CAPTCHA_PROVIDER": "turnstile", "CAPTCHA_SITE_KEY": "s", "CAPTCHA_SECRET_KEY": "k", "CAPTCHA_HOSTNAMES": "panel.cliente.com,localhost"},
		"límite general negativo":        {"RATE_LIMIT_API_PER_MINUTE": "-1"},
		"límite en cero":                 {"RATE_LIMIT_LOGIN_PER_MINUTE": "0"},
		"duración inválida":              {"JWT_ACCESS_TTL": "media hora"},
		"proxy que no es IP":             {"TRUSTED_PROXIES": "nginx.local"},
		"proxy: todo Internet IPv4":      {"TRUSTED_PROXIES": "10.0.0.1, 0.0.0.0/0"},
		"proxy: todo Internet IPv6":      {"TRUSTED_PROXIES": "::/0"},
		"proxy: IP sin especificar":      {"TRUSTED_PROXIES": "0.0.0.0"},
	}
	for name, vars := range cases {
		t.Run(name, func(t *testing.T) {
			base(t)
			for k, v := range vars {
				t.Setenv(k, v)
			}
			_, err := Load()
			assert.Error(t, err)
		})
	}
}

func TestLoadProductionOK(t *testing.T) {
	base(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("SMTP_HOST", "smtp.cliente.com")
	t.Setenv("SMTP_TLS", "starttls")
	t.Setenv("FRONTEND_URL", "https://panel.cliente.com")
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://panel.cliente.com")
	_, err := Load()
	assert.NoError(t, err)
}

func TestLoadTrustedProxies(t *testing.T) {
	base(t)
	t.Setenv("TRUSTED_PROXIES", " 10.0.0.5 , 172.16.0.0/12,::1")
	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, []string{"10.0.0.5", "172.16.0.0/12", "::1"}, cfg.HTTP.TrustedProxies)
}

func TestCaptchaHostnamesDefault(t *testing.T) {
	base(t)
	t.Setenv("FRONTEND_URL", "http://localhost:4200")
	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, []string{"localhost"}, cfg.Captcha.Hostnames, "por defecto, el dominio del panel")
	assert.True(t, cfg.Captcha.AllowTestKeys, "fuera de producción se aceptan las claves de prueba")
}
