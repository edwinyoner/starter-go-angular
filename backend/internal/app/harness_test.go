// Pruebas de integración: la aplicación completa (rutas, middleware, reglas y
// SQL) contra un PostgreSQL real que levanta testcontainers en Docker.
//
// Cómo funciona:
//  1. TestMain crea un contenedor PostgreSQL desechable y aplica las
//     migraciones reales.
//  2. app.Build arma la MISMA aplicación que corre en producción; solo cambia
//     el envío de correo, por uno falso (mailbox) que guarda los mensajes en
//     memoria. Así se leen los enlaces de verificación sin servidor SMTP.
//  3. Cada prueba usa correos y nombres propios: no se pisan entre sí.
//
// Con "go test -short" se omiten (no necesitan Docker las unitarias).
package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tclog "github.com/testcontainers/testcontainers-go/log"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/app"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/config"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/database"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/mail"
)

const (
	adminEmail    = "admin@test.local"
	adminPassword = "Admin@Prueba123" // solo existe dentro del contenedor de prueba
	defaultPass   = "Clave@Prueba123"
)

var (
	pool    *pgxpool.Pool
	api     *httptest.Server
	mailbox = &fakeMailbox{}
	baseCfg config.Config
	quiet   = slog.New(slog.NewTextHandler(io.Discard, nil))
)

func TestMain(m *testing.M) {
	flag.Parse() // testing.Short() necesita los flags ya leídos
	// Salida limpia: sin el listado de rutas de Gin en modo debug ni los
	// mensajes de testcontainers (que además usan emojis).
	gin.SetMode(gin.TestMode)
	tclog.SetDefault(tclog.NewNoopLogger())
	cleanup := func() {}
	if !testing.Short() {
		var err error
		if cleanup, err = setup(); err != nil {
			fmt.Fprintln(os.Stderr, "preparando pruebas de integración:", err)
			os.Exit(1)
		}
	}
	code := m.Run()
	// Explícito y no con defer: os.Exit no ejecuta los defer, y el contenedor
	// quedaría vivo.
	cleanup()
	os.Exit(code)
}

// setup levanta PostgreSQL, migra, arma la app y verifica al ADMIN inicial.
func setup() (cleanup func(), err error) {
	ctx := context.Background()
	pg, err := tcpostgres.Run(ctx, "postgres:18-alpine",
		tcpostgres.WithDatabase("starter_test"),
		tcpostgres.WithUsername("starter"),
		tcpostgres.WithPassword("starter"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		return nil, fmt.Errorf("iniciando PostgreSQL (¿Docker está corriendo?): %w", err)
	}
	url, err := pg.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return nil, err
	}
	if err := database.MigrateUp(url, quiet); err != nil {
		return nil, err
	}
	storageDir, err := os.MkdirTemp("", "starter-test-storage-")
	if err != nil {
		return nil, err
	}

	baseCfg = testConfig(url, storageDir)
	if pool, err = database.Connect(ctx, baseCfg.Database, quiet); err != nil {
		return nil, err
	}
	a, err := app.Build(ctx, baseCfg, pool, mailbox, quiet)
	if err != nil {
		return nil, err
	}
	api = httptest.NewServer(a.Router)

	cleanup = func() {
		api.Close()
		a.Mailer.Wait(ctx)
		pool.Close()
		_ = testcontainers.TerminateContainer(pg)
		_ = os.RemoveAll(storageDir)
	}
	if err := verifySeededAdmin(); err != nil {
		cleanup()
		return nil, err
	}
	return cleanup, nil
}

func testConfig(dbURL, storageDir string) config.Config {
	return config.Config{
		App:      config.AppConfig{Name: "Starter Pruebas", Env: config.EnvTest, FrontendURL: "http://panel.test"},
		HTTP:     config.HTTPConfig{CORSOrigins: []string{"http://panel.test"}},
		Database: config.DatabaseConfig{URL: dbURL, MaxConns: 10, MinConns: 1, StatementTimeout: 10 * time.Second},
		Log:      config.LogConfig{Level: "error"},
		Auth: config.AuthConfig{
			JWTSecret: []byte("clave-de-pruebas-de-integracion-32+"), JWTIssuer: "starter-test",
			AccessTTL: 15 * time.Minute, RefreshTTL: time.Hour, RefreshRememberTTL: 2 * time.Hour,
			BcryptCost: 10, // el mínimo permitido: las pruebas no necesitan lentitud
		},
		Seed: config.SeedConfig{AdminEmail: adminEmail, AdminPassword: adminPassword, AdminFirstName: "Admin", AdminLastName: "Pruebas",
			CompanyTradeName: "Starter Pruebas", CompanySystemName: "Sistema Pruebas"}, // sin RUC: queda pendiente, como en un primer arranque real
		Storage: config.StorageConfig{Dir: storageDir, PublicBaseURL: "http://api.test"},
		Mail:    config.MailConfig{Driver: "smtp", From: "no-reply@test.local", FromName: "Starter Pruebas", BrandColor: "#0B1F3A"},
		Account: config.AccountConfig{VerificationTTL: 24 * time.Hour, ResetTTL: time.Hour},
		// Límites altos: las pruebas hacen muchos logins desde la misma IP.
		// limits_test.go arma otra app con límites bajos.
		Limits: config.LimitsConfig{LoginPerMinute: 100000, EmailPer15Minutes: 100000, LoginFailuresPerAccount: 100000, APIPerMinute: 1000000},
	}
}

// verifySeededAdmin recorre el flujo real del primer arranque: el ADMIN nace
// sin verificar, no puede entrar, recibe su contraseña y el enlace en el
// correo de bienvenida, y verifica con ese enlace.
func verifySeededAdmin() error {
	if s, b := call("POST", "/auth/login", "", obj{"email": adminEmail, "password": adminPassword, "selectedRole": "ADMIN"}); s != 403 || b["code"] != "EMAIL_NOT_VERIFIED" {
		return fmt.Errorf("el ADMIN sembrado debería nacer sin verificar: %d %v", s, b)
	}
	m, ok := mailbox.waitFor(adminEmail, "welcome_credentials")
	if !ok {
		return fmt.Errorf("el ADMIN sembrado no recibió el correo de bienvenida; recibió: %v", mailbox.tags(adminEmail))
	}
	if !strings.Contains(m.Text, adminPassword) {
		return fmt.Errorf("el correo de bienvenida del ADMIN no incluye su contraseña")
	}
	if s, b := call("GET", "/auth/verify-email?token="+m.token(), "", nil); s != 200 {
		return fmt.Errorf("verificando al ADMIN sembrado: %d %v", s, b)
	}
	return nil
}

// --- Correo falso ---

type fakeMailbox struct {
	mu   sync.Mutex
	msgs []mail.Message
	fail bool // simula un SMTP caído
}

func (f *fakeMailbox) Send(_ context.Context, m mail.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return fmt.Errorf("SMTP caído (simulado)")
	}
	f.msgs = append(f.msgs, m)
	return nil
}

func (f *fakeMailbox) setFailing(v bool) {
	f.mu.Lock()
	f.fail = v
	f.mu.Unlock()
}

// all devuelve los correos recibidos por to (sin distinguir mayúsculas).
func (f *fakeMailbox) all(to string) []sentMail {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []sentMail
	for _, m := range f.msgs {
		if strings.EqualFold(m.To.Email, to) {
			out = append(out, sentMail(m))
		}
	}
	return out
}

func (f *fakeMailbox) tags(to string) []string {
	var tags []string
	for _, m := range f.all(to) {
		tags = append(tags, m.Tag)
	}
	return tags
}

// waitFor espera el correo más reciente de un tipo: los avisos salen en
// segundo plano, así que pueden llegar unos milisegundos después de la respuesta.
func (f *fakeMailbox) waitFor(to, tag string) (sentMail, bool) {
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		msgs := f.all(to)
		for i := len(msgs) - 1; i >= 0; i-- {
			if msgs[i].Tag == tag {
				return msgs[i], true
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	return sentMail{}, false
}

// settle da tiempo a que terminen los envíos en segundo plano antes de
// afirmar que NO llegó un correo.
func settle() { time.Sleep(200 * time.Millisecond) }

type sentMail mail.Message

var tokenInLink = regexp.MustCompile(`token=([A-Za-z0-9_-]{43})`)

func (m sentMail) token() string {
	if found := tokenInLink.FindStringSubmatch(m.Text); found != nil {
		return found[1]
	}
	return ""
}

// --- Cliente HTTP ---

type obj = map[string]any

// call hace una petición JSON y devuelve el código y el cuerpo decodificado.
func call(method, path, token string, body any) (int, obj) {
	var r io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		r = bytes.NewReader(raw)
	}
	req, _ := http.NewRequest(method, api.URL+"/api/v1"+path, r)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return do(req)
}

func do(req *http.Request) (int, obj) {
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		panic(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	out := obj{}
	_ = json.Unmarshal(raw, &out)
	if res.Header.Get("Location") != "" {
		out["_location"] = res.Header.Get("Location")
	}
	return res.StatusCode, out
}

// upload sube un archivo multipart en el campo "file".
func upload(method, path, token string, data []byte) (int, obj) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, _ := w.CreateFormFile("file", "foto.png")
	_, _ = part.Write(data)
	_ = w.Close()
	req, _ := http.NewRequest(method, api.URL+"/api/v1"+path, &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	return do(req)
}

// --- Ayudantes de escenario ---

func skipShort(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("prueba de integración (necesita Docker)")
	}
}

// login entra con el primer rol activo asignado al usuario (el login exige
// elegir rol; las pruebas que necesitan otro lo envían con call).
func login(t *testing.T, email, password string) obj {
	t.Helper()
	var role string
	err := pool.QueryRow(context.Background(), `
		SELECT r.name FROM user_roles ur
		JOIN users u ON u.id = ur.user_id
		JOIN roles r ON r.id = ur.role_id
		WHERE lower(u.email) = lower($1) AND u.deleted_at IS NULL AND r.status AND r.deleted_at IS NULL
		ORDER BY r.id LIMIT 1`, email).Scan(&role)
	require.NoError(t, err, "rol de %s", email)
	s, b := call("POST", "/auth/login", "", obj{"email": email, "password": password, "selectedRole": role})
	require.Equal(t, 200, s, "login de %s: %v", email, b)
	return b
}

func adminToken(t *testing.T) string {
	t.Helper()
	return login(t, adminEmail, adminPassword)["accessToken"].(string)
}

// permIDs traduce nombres de permiso a sus ids.
func permIDs(t *testing.T, token string, names ...string) []int64 {
	t.Helper()
	req, _ := http.NewRequest("GET", api.URL+"/api/v1/permissions/all", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer res.Body.Close()
	var all []struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&all))
	byName := map[string]int64{}
	for _, p := range all {
		byName[p.Name] = p.ID
	}
	ids := make([]int64, 0, len(names))
	for _, n := range names {
		id, ok := byName[n]
		require.True(t, ok, "permiso %s", n)
		ids = append(ids, id)
	}
	return ids
}

// newRole crea un rol con esos permisos y devuelve su id.
func newRole(t *testing.T, token, name string, perms ...string) int64 {
	t.Helper()
	s, b := call("POST", "/roles", token, obj{"name": name, "permissionIds": permIDs(t, token, perms...)})
	require.Equal(t, 201, s, "rol %s: %v", name, b)
	return int64(b["id"].(float64))
}

// newUser crea un usuario (inactivo y sin verificar) y devuelve su id.
func newUser(t *testing.T, token, email string, roles ...string) int64 {
	t.Helper()
	s, b := call("POST", "/users", token, obj{"firstName": "Usuario", "lastName": "Prueba", "email": email,
		"password": defaultPass, "roles": roles})
	require.Equal(t, 201, s, "usuario %s: %v", email, b)
	return int64(b["id"].(float64))
}

// activeUser recorre el flujo real: alta, reenvío de credenciales y
// verificación con el enlace del correo. Devuelve el id y su access token.
func activeUser(t *testing.T, email string, roles ...string) (int64, string) {
	t.Helper()
	admin := adminToken(t)
	id := newUser(t, admin, email, roles...)
	s, b := call("POST", fmt.Sprintf("/users/%d/resend-credentials", id), admin, obj{"password": defaultPass})
	require.Equal(t, 200, s, "%v", b)
	m, ok := mailbox.waitFor(email, "welcome_credentials")
	require.True(t, ok, "correo de bienvenida para %s", email)
	s, b = call("GET", "/auth/verify-email?token="+m.token(), "", nil)
	require.Equal(t, 200, s, "%v", b)
	return id, login(t, email, defaultPass)["accessToken"].(string)
}

func exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	_, err := pool.Exec(context.Background(), sql, args...)
	require.NoError(t, err)
}

func code(b obj) any { return b["code"] }

// mustGetList hace un GET cuya respuesta es una lista JSON.
func mustGetList(t *testing.T, path, token string) []obj {
	t.Helper()
	req, _ := http.NewRequest("GET", api.URL+"/api/v1"+path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer res.Body.Close()
	require.Equal(t, 200, res.StatusCode)
	var out []obj
	require.NoError(t, json.NewDecoder(res.Body).Decode(&out))
	return out
}
