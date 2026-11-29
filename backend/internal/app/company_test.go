package app_test

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// companyBody arma un PUT /company completo (la API reemplaza todos los datos).
// El nombre del sistema es el comercial + " App", para distinguirlos.
func companyBody(trade string) obj {
	return obj{
		"legalName": "Winner Systems S.A.C.", "tradeName": trade, "systemName": trade + " App", "taxId": "20131312955",
		"tagline": "Software a medida", "country": "Perú", "department": "Lima", "province": "Lima",
		"district": "Miraflores", "fiscalAddress": "Av. Principal 123", "email": "contacto@empresa.pe",
		"phone": "01 6123456", "website": "https://empresa.pe", "timezone": "America/Lima",
	}
}

func TestCompany(t *testing.T) {
	skipShort(t)
	admin := adminToken(t)
	// La empresa es única: al terminar se deja con el nombre original para no
	// afectar a otras pruebas que lean la marca.
	t.Cleanup(func() { call("PUT", "/company", adminToken(t), companyBody("Starter Pruebas")) })

	t.Run("el seeder crea la empresa con el nombre del entorno y sin RUC", func(t *testing.T) {
		s, b := call("GET", "/company", admin, nil)
		require.Equal(t, 200, s, "%v", b)
		assert.Equal(t, "Starter Pruebas", b["tradeName"])
		assert.Equal(t, "Sistema Pruebas", b["systemName"])
		assert.Equal(t, "SP", b["initials"], "iniciales del nombre del sistema")
		assert.Nil(t, b["logoUrl"])
		assert.Equal(t, "America/Lima", b["timezone"])
		assert.Equal(t, "Perú", b["country"])
		assert.NotContains(t, b, "currency")
	})

	t.Run("pública sin sesión: solo la marca", func(t *testing.T) {
		s, b := call("GET", "/company/public", "", nil)
		require.Equal(t, 200, s)
		assert.Equal(t, "Panel administrativo", b["tagline"], "sin eslogan se usa el texto por defecto")
		for _, private := range []string{"taxId", "legalName", "email", "phone", "fiscalAddress"} {
			assert.NotContains(t, b, private, "la ruta pública no expone %s", private)
		}
	})

	t.Run("permisos: leer y editar por separado", func(t *testing.T) {
		newRole(t, admin, "empresa_lector", "company.read")
		_, reader := activeUser(t, "empresa.lia@test.local", "EMPRESA_LECTOR")
		s, _ := call("GET", "/company", reader, nil)
		assert.Equal(t, 200, s)
		s, b := call("PUT", "/company", reader, companyBody("Intruso"))
		assert.Equal(t, 403, s)
		assert.Equal(t, "PERMISSION_DENIED", code(b))
		s, _ = upload("PUT", "/company/logo", reader, pngBytes(10, 10))
		assert.Equal(t, 403, s)
		s, _ = call("GET", "/company", "", nil)
		assert.Equal(t, 401, s)
	})

	t.Run("validación por campo, con RUC peruano", func(t *testing.T) {
		body := companyBody("Winner Systems")
		body["taxId"] = "20131312954" // dígito verificador equivocado
		body["email"] = "no-es-correo"
		body["website"] = "javascript:alert(1)"
		s, b := call("PUT", "/company", admin, body)
		assert.Equal(t, 400, s)
		errs, _ := b["validationErrors"].(map[string]any)
		assert.Contains(t, errs, "taxId")
		assert.Contains(t, errs, "email")
		assert.Contains(t, errs, "website")
	})

	t.Run("guardar y que la marca se use en todos lados", func(t *testing.T) {
		s, b := call("PUT", "/company", admin, companyBody("Winner Systems"))
		require.Equal(t, 200, s, "%v", b)
		assert.Equal(t, "20131312955", b["taxId"])
		assert.Equal(t, "WS", b["initials"])
		assert.NotNil(t, b["updatedBy"])

		_, pub := call("GET", "/company/public", "", nil)
		assert.Equal(t, "Winner Systems", pub["tradeName"])
		assert.Equal(t, "Winner Systems App", pub["systemName"])
		assert.Equal(t, "Software a medida", pub["tagline"])

		// El siguiente correo ya sale con el nombre nuevo, sin reiniciar la API.
		id := newUser(t, admin, "empresa.marca@test.local", "ADMIN")
		s, _ = call("POST", fmt.Sprintf("/users/%d/resend-credentials", id), admin, obj{"password": defaultPass})
		require.Equal(t, 200, s)
		m, ok := mailbox.waitFor("empresa.marca@test.local", "welcome_credentials")
		require.True(t, ok)
		assert.Contains(t, m.Subject, "Winner Systems App", "los correos usan el nombre del sistema")
		assert.Contains(t, m.Text, "Winner Systems App")

		// Vaciar un opcional lo borra.
		body := companyBody("Winner Systems")
		body["tagline"] = ""
		_, b = call("PUT", "/company", admin, body)
		assert.Nil(t, b["tagline"])
	})

	t.Run("logo: subir, reemplazar y quitar", func(t *testing.T) {
		dir := filepath.Join(baseCfg.Storage.Dir, "company")
		countFiles := func() int {
			entries, _ := os.ReadDir(dir)
			return len(entries)
		}

		s, b := upload("PUT", "/company/logo", admin, pngBytes(1000, 300))
		require.Equal(t, 200, s, "%v", b)
		url1 := b["logoUrl"].(string)
		assert.True(t, strings.HasPrefix(url1, "http://api.test/uploads/company/logo-"), url1)
		assert.Equal(t, 2, countFiles(), "el original y su copia recortada")

		_, pub := call("GET", "/company/public", "", nil)
		assert.Equal(t, url1, pub["logoUrl"], "el login recibe el logo")
		trimmed := pub["logoTrimmedUrl"].(string)
		assert.Equal(t, strings.TrimSuffix(url1, ".png")+"-trim.png", trimmed)
		for _, u := range []string{url1, trimmed} {
			res, err := http.Get(api.URL + strings.TrimPrefix(u, "http://api.test"))
			require.NoError(t, err)
			res.Body.Close()
			assert.Equal(t, 200, res.StatusCode, "la API sirve %s", u)
		}

		s, b = upload("PUT", "/company/logo", admin, pngBytes(200, 200))
		require.Equal(t, 200, s)
		assert.NotEqual(t, url1, b["logoUrl"])
		assert.Equal(t, 2, countFiles(), "el logo anterior y su copia se borran")

		s, b = upload("PUT", "/company/logo", admin, []byte("<svg onload=alert(1)>"))
		assert.Equal(t, 400, s, "SVG u otro contenido no se acepta")
		assert.Contains(t, b["validationErrors"], "file")

		s, b = call("DELETE", "/company/logo", admin, nil)
		require.Equal(t, 200, s)
		assert.Nil(t, b["logoUrl"])
		assert.Equal(t, 0, countFiles())
	})

	t.Run("una sola empresa: la base rechaza una segunda fila", func(t *testing.T) {
		_, err := pool.Exec(t.Context(), `INSERT INTO company (id, legal_name, trade_name) VALUES (2, 'Otra', 'Otra')`)
		assert.Error(t, err, "CHECK (id = 1)")
		var n int
		require.NoError(t, pool.QueryRow(t.Context(), `SELECT count(*) FROM company`).Scan(&n))
		assert.Equal(t, 1, n)
	})
}
