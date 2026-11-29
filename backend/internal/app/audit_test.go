package app_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// auditPage trae la auditoría filtrada (lo más reciente primero).
func auditPage(t *testing.T, token, query string) []obj {
	t.Helper()
	s, b := call("GET", "/audit?size=100&"+query, token, nil)
	require.Equal(t, 200, s, "%v", b)
	out := []obj{}
	for _, v := range b["content"].([]any) {
		out = append(out, v.(obj))
	}
	return out
}

func actions(items []obj) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it["action"].(string)
	}
	return out
}

func TestAudit(t *testing.T) {
	skipShort(t)
	admin := adminToken(t)
	var adminID int64
	require.NoError(t, pool.QueryRow(context.Background(), `SELECT id FROM users WHERE email = $1`, adminEmail).Scan(&adminID))

	t.Run("usuarios: alta, edición con antes y después, sin contraseñas", func(t *testing.T) {
		id, _ := activeUser(t, "audit.ana@test.local", "ADMIN")
		s, b := call("PUT", fmt.Sprintf("/users/%d", id), admin, obj{"firstName": "Anabel", "phoneNumber": "987654321"})
		require.Equal(t, 200, s, "%v", b)
		// Guardar sin cambios no deja rastro.
		s, _ = call("PUT", fmt.Sprintf("/users/%d", id), admin, obj{"firstName": "Anabel"})
		require.Equal(t, 200, s)

		items := auditPage(t, admin, fmt.Sprintf("entity=users&entityId=%d", id))
		got := actions(items)
		assert.Equal(t, []string{"user.update", "auth.login", "account.email_verify", "user.credentials_send", "user.create"}, got)

		update := items[0]
		assert.Equal(t, float64(adminID), update["actorId"])
		assert.Equal(t, adminEmail, update["actorEmail"])
		assert.Equal(t, "ADMIN", update["activeRole"])
		assert.NotEmpty(t, update["ipAddress"])
		ch := update["changes"].(obj)
		assert.Equal(t, []any{"Usuario", "Anabel"}, ch["first_name"])
		assert.Equal(t, []any{nil, "987654321"}, ch["phone_number"])
		assert.NotContains(t, ch, "last_name", "solo lo que cambió")

		create := items[4]["changes"].(obj)
		assert.Equal(t, []any{nil, "audit.ana@test.local"}, create["email"])
		assert.Equal(t, []any{nil, []any{"ADMIN"}}, create["roles"])

		// El login lo hace la propia cuenta, con el perfil elegido.
		assert.Equal(t, float64(id), items[1]["actorId"])
		assert.Equal(t, "ADMIN", items[1]["activeRole"])

		// Ninguna fila lleva contraseñas ni hashes.
		var leaks int
		require.NoError(t, pool.QueryRow(context.Background(),
			`SELECT count(*) FROM audit_logs WHERE changes::text ILIKE '%password%' OR changes::text LIKE '%$2a$%'`).Scan(&leaks))
		assert.Zero(t, leaks)
	})

	t.Run("roles: permisos agregados y quitados por nombre", func(t *testing.T) {
		id := newRole(t, admin, "audit_rol", "users.read")
		s, b := call("PUT", fmt.Sprintf("/roles/%d", id), admin, obj{
			"description": "Para auditar", "permissionIds": permIDs(t, admin, "roles.read", "company.read"),
		})
		require.Equal(t, 200, s, "%v", b)
		s, _ = call("DELETE", fmt.Sprintf("/roles/%d", id), admin, nil)
		require.Equal(t, 204, s)

		items := auditPage(t, admin, fmt.Sprintf("entity=roles&entityId=%d", id))
		require.Equal(t, []string{"role.delete", "role.update", "role.create"}, actions(items))
		ch := items[1]["changes"].(obj)
		assert.Equal(t, []any{"company.read", "roles.read"}, ch["permissions_added"])
		assert.Equal(t, []any{"users.read"}, ch["permissions_removed"])
		assert.Equal(t, []any{nil, "Para auditar"}, ch["description"])
		assert.Equal(t, []any{"users.read"}, items[2]["changes"].(obj)["permissions_added"])
	})

	t.Run("empresa: solo los campos que cambiaron", func(t *testing.T) {
		// Se deja la fila EXACTAMENTE como estaba (TestCompany espera la del
		// seeder, sin RUC ni eslogan, y por la API no se puede volver a eso).
		var saved []byte
		require.NoError(t, pool.QueryRow(context.Background(), `SELECT row_to_json(c) FROM company c`).Scan(&saved))
		t.Cleanup(func() {
			_, err := pool.Exec(context.Background(), `
				UPDATE company c SET (legal_name, trade_name, system_name, tax_id, tagline, country, department, province, district,
				    fiscal_address, email, phone, website, logo, timezone, updated_at, updated_by) =
				  (o.legal_name, o.trade_name, o.system_name, o.tax_id, o.tagline, o.country, o.department, o.province, o.district,
				    o.fiscal_address, o.email, o.phone, o.website, o.logo, o.timezone, o.updated_at, o.updated_by)
				FROM json_populate_record(NULL::company, $1) o WHERE c.id = 1`, saved)
			require.NoError(t, err)
		})
		s, _ := call("PUT", "/company", admin, companyBody("Audit Uno"))
		require.Equal(t, 200, s)
		s, _ = call("PUT", "/company", admin, companyBody("Audit Dos"))
		require.Equal(t, 200, s)
		items := auditPage(t, admin, "entity=company&action=company.update")
		require.NotEmpty(t, items)
		assert.Equal(t, obj{
			"trade_name":  []any{"Audit Uno", "Audit Dos"},
			"system_name": []any{"Audit Uno App", "Audit Dos App"},
		}, items[0]["changes"])
	})

	t.Run("logout con la cuenta que cierra; filtros y orden", func(t *testing.T) {
		b := login(t, adminEmail, adminPassword)
		s, _ := call("POST", "/auth/logout", "", obj{"refreshToken": b["refreshToken"]})
		require.Equal(t, 200, s)
		s, _ = call("POST", "/auth/logout", "", obj{"refreshToken": b["refreshToken"]})
		require.Equal(t, 200, s)
		items := auditPage(t, admin, fmt.Sprintf("actorId=%d&action=auth.logout", adminID))
		require.Len(t, items, 1, "cerrar dos veces la misma sesión se registra una sola vez")
		assert.Equal(t, "ADMIN", items[0]["activeRole"])

		// Prefijo de acción y orden ascendente.
		asc := auditPage(t, admin, "action=role.&sortDirection=asc")
		require.NotEmpty(t, asc)
		assert.Equal(t, "role.create", asc[0]["action"])

		s, body := call("GET", "/audit?action=role%25&sortDirection=x&from=ayer", admin, nil)
		assert.Equal(t, 400, s)
		assert.Contains(t, body["validationErrors"], "action")
		assert.Contains(t, body["validationErrors"], "sortDirection")
		assert.Contains(t, body["validationErrors"], "from")
	})

	t.Run("solo con audit.read", func(t *testing.T) {
		newRole(t, admin, "audit_sin_permiso", "users.read")
		_, token := activeUser(t, "audit.sin@test.local", "AUDIT_SIN_PERMISO")
		s, b := call("GET", "/audit", token, nil)
		assert.Equal(t, 403, s, "%v", b)
	})

	t.Run("la base no permite editar ni borrar el registro", func(t *testing.T) {
		_, err := pool.Exec(context.Background(), `UPDATE audit_logs SET action = 'x'`)
		assert.ErrorContains(t, err, "solo admite INSERT")
		_, err = pool.Exec(context.Background(), `DELETE FROM audit_logs`)
		assert.ErrorContains(t, err, "solo admite INSERT")
	})
}
