package app_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSeededAdmin(t *testing.T) {
	skipShort(t)
	// TestMain ya recorrió el flujo: nació activo y sin verificar, recibió el
	// enlace y lo usó. Aquí se comprueba el resultado.
	var active, verified bool
	require.NoError(t, pool.QueryRow(context.Background(),
		"SELECT status, email_verified FROM users WHERE email = $1", adminEmail).Scan(&active, &verified))
	assert.True(t, active)
	assert.True(t, verified)
	assert.Contains(t, mailbox.tags(adminEmail), "email_verified", "aviso de correo verificado")
}

func TestVerifyEmailLinks(t *testing.T) {
	skipShort(t)
	admin := adminToken(t)
	id := newUser(t, admin, "enlace.fer@test.local", "ADMIN")
	s, _ := call("POST", fmt.Sprintf("/users/%d/resend-credentials", id), admin, obj{"password": defaultPass})
	require.Equal(t, 200, s)
	m, ok := mailbox.waitFor("enlace.fer@test.local", "welcome_credentials")
	require.True(t, ok)
	assert.Contains(t, m.Text, defaultPass, "la bienvenida trae la contraseña")
	assert.Contains(t, m.Text, "http://panel.test/verify-email?token=", "y el enlace completo al panel")

	s, b := call("POST", "/auth/login", "", obj{"email": "enlace.fer@test.local", "password": defaultPass, "selectedRole": "ADMIN"})
	assert.Equal(t, 403, s)
	assert.Equal(t, "EMAIL_NOT_VERIFIED", code(b))

	s, b = call("GET", "/auth/verify-email?redirect=true&token="+m.token(), "", nil)
	assert.Equal(t, 302, s)
	assert.Equal(t, "http://panel.test/login?verified=true", b["_location"])

	s, b = call("GET", "/auth/verify-email?token="+m.token(), "", nil)
	assert.Equal(t, 409, s, "enlace usado")
	assert.Equal(t, "EMAIL_ALREADY_VERIFIED", code(b))

	for name, tok := range map[string]string{"basura": "abc", "inexistente": strings.Repeat("A", 43), "vacío": ""} {
		s, b := call("GET", "/auth/verify-email?token="+tok, "", nil)
		assert.Equal(t, 400, s, name)
		assert.Equal(t, "TOKEN_INVALID", code(b), name)
	}
	login(t, "enlace.fer@test.local", defaultPass)
}

func TestResendCredentials(t *testing.T) {
	skipShort(t)
	admin := adminToken(t)
	id, token := activeUser(t, "cred.gabi@test.local", "ADMIN")
	path := fmt.Sprintf("/users/%d/resend-credentials", id)

	s, b := call("POST", path, admin, obj{"password": "debil"})
	assert.Equal(t, 400, s)
	assert.Contains(t, b["validationErrors"], "password")

	s, _ = call("POST", path, admin, obj{"password": "Otra@Clave1234"})
	require.Equal(t, 200, s)
	m, ok := mailbox.waitFor("cred.gabi@test.local", "new_credentials")
	require.True(t, ok, "cuenta verificada: solo la contraseña nueva")
	assert.Contains(t, m.Text, "Otra@Clave1234")
	_, b = call("GET", "/users/me", token, nil)
	assert.Equal(t, "PASSWORD_CHANGED", code(b), "las sesiones anteriores se cierran")

	t.Run("si el correo no sale, la contraseña no cambia", func(t *testing.T) {
		mailbox.setFailing(true)
		defer mailbox.setFailing(false)
		s, b := call("POST", path, admin, obj{"password": "Tercera@Clave1"})
		assert.Equal(t, 409, s)
		assert.Equal(t, "EMAIL_SEND_FAILED", code(b))
		mailbox.setFailing(false)
		login(t, "cred.gabi@test.local", "Otra@Clave1234")
	})
}

func TestForgotAndResetPassword(t *testing.T) {
	skipShort(t)
	_, token := activeUser(t, "olvido.hugo@test.local", "ADMIN")

	s, unknown := call("POST", "/auth/forgot-password", "", obj{"email": "nadie.olvido@test.local"})
	require.Equal(t, 200, s)
	s, known := call("POST", "/auth/forgot-password", "", obj{"email": "OLVIDO.HUGO@test.local"})
	require.Equal(t, 200, s)
	assert.Equal(t, unknown["message"], known["message"], "no revela si el correo existe")
	settle()
	assert.Empty(t, mailbox.all("nadie.olvido@test.local"))
	m, ok := mailbox.waitFor("olvido.hugo@test.local", "password_reset")
	require.True(t, ok)
	tok := m.token()

	reset := func(tok, next, confirm string) (int, obj) {
		return call("POST", "/auth/reset-password", "", obj{"token": tok, "newPassword": next, "confirmPassword": confirm})
	}
	s, b := reset(tok, "Reset@Clave123", "Otra@Cosa1234")
	assert.Equal(t, 400, s)
	assert.Contains(t, b["validationErrors"], "confirmPassword")
	s, b = reset(tok, "debil", "debil")
	assert.Equal(t, 400, s)
	assert.Contains(t, b["validationErrors"], "newPassword")

	s, b = reset(tok, "Reset@Clave123", "Reset@Clave123")
	require.Equal(t, 200, s, "los errores de formulario no gastan el enlace: %v", b)
	s, b = reset(tok, "Reset@Clave456", "Reset@Clave456")
	assert.Equal(t, 409, s)
	assert.Equal(t, "TOKEN_USED", code(b))
	_, b = call("GET", "/users/me", token, nil)
	assert.Equal(t, "PASSWORD_CHANGED", code(b))
	login(t, "olvido.hugo@test.local", "Reset@Clave123")

	t.Run("un enlace nuevo anula el anterior; el vencido no sirve", func(t *testing.T) {
		call("POST", "/auth/forgot-password", "", obj{"email": "olvido.hugo@test.local"})
		a, _ := mailbox.waitFor("olvido.hugo@test.local", "password_reset")
		exec(t, "UPDATE account_tokens SET created_at = now() - interval '2 hours' WHERE email = 'olvido.hugo@test.local'")
		call("POST", "/auth/forgot-password", "", obj{"email": "olvido.hugo@test.local"})
		var bMail sentMail
		require.Eventually(t, func() bool {
			bMail, _ = mailbox.waitFor("olvido.hugo@test.local", "password_reset")
			return bMail.token() != a.token()
		}, 3e9, 2e7)

		s, b := reset(a.token(), "Reset@Clave789", "Reset@Clave789")
		assert.Equal(t, 400, s)
		assert.Equal(t, "TOKEN_INVALID", code(b))

		exec(t, "UPDATE account_tokens SET expires_at = now() - interval '1 minute' WHERE email = 'olvido.hugo@test.local' AND used_at IS NULL AND revoked_at IS NULL")
		s, b = reset(bMail.token(), "Reset@Clave789", "Reset@Clave789")
		assert.Equal(t, 400, s)
		assert.Equal(t, "TOKEN_EXPIRED", code(b))
	})

	t.Run("máximo 3 correos por hora por usuario", func(t *testing.T) {
		exec(t, "UPDATE account_tokens SET created_at = now() - interval '2 hours' WHERE email = 'olvido.hugo@test.local'")
		before := len(mailbox.all("olvido.hugo@test.local"))
		for i := 0; i < 4; i++ {
			s, _ := call("POST", "/auth/forgot-password", "", obj{"email": "olvido.hugo@test.local"})
			assert.Equal(t, 200, s, "siempre responde igual")
		}
		settle()
		assert.Equal(t, 3, len(mailbox.all("olvido.hugo@test.local"))-before)
	})
}

func TestResendVerification(t *testing.T) {
	skipShort(t)
	admin := adminToken(t)
	newUser(t, admin, "reverif.ines@test.local", "ADMIN")
	activeUser(t, "reverif.ok@test.local", "ADMIN")

	_, generic := call("POST", "/auth/resend-verification", "", obj{"email": "nadie.reverif@test.local"})
	for _, email := range []string{"reverif.ok@test.local", "reverif.ines@test.local"} {
		s, b := call("POST", "/auth/resend-verification", "", obj{"email": email})
		assert.Equal(t, 200, s)
		assert.Equal(t, generic["message"], b["message"], "misma respuesta para %s", email)
	}
	_, ok := mailbox.waitFor("reverif.ines@test.local", "verification")
	assert.True(t, ok, "la pendiente recibe enlace")
	settle()
	assert.NotContains(t, mailbox.tags("reverif.ok@test.local"), "verification", "la verificada no")
}

func TestEmailChange(t *testing.T) {
	skipShort(t)
	admin := adminToken(t)
	id, token := activeUser(t, "correo.viejo@test.local", "ADMIN")

	// Un enlace pendiente para el correo viejo...
	exec(t, "UPDATE users SET email_verified = false WHERE id = $1", id)
	call("POST", "/auth/resend-verification", "", obj{"email": "correo.viejo@test.local"})
	old, ok := mailbox.waitFor("correo.viejo@test.local", "verification")
	require.True(t, ok)
	exec(t, "UPDATE users SET email_verified = true WHERE id = $1", id)

	s, b := call("PUT", fmt.Sprintf("/users/%d", id), admin, obj{"email": "correo.nuevo@test.local"})
	require.Equal(t, 200, s, "%v", b)
	assert.Equal(t, false, b["emailVerified"])

	_, b = call("GET", "/users/me", token, nil)
	assert.Equal(t, "EMAIL_CHANGED", code(b))
	_, ok = mailbox.waitFor("correo.viejo@test.local", "email_changed")
	assert.True(t, ok, "aviso al correo anterior")

	// ...no sirve para verificar el correo nuevo.
	s, b = call("GET", "/auth/verify-email?token="+old.token(), "", nil)
	assert.Equal(t, 400, s)
	assert.Equal(t, "TOKEN_INVALID", code(b))

	s, b = call("POST", "/auth/login", "", obj{"email": "correo.nuevo@test.local", "password": defaultPass, "selectedRole": "ADMIN"})
	assert.Equal(t, "EMAIL_NOT_VERIFIED", code(b))
	m, ok := mailbox.waitFor("correo.nuevo@test.local", "verification")
	require.True(t, ok)
	s, _ = call("GET", "/auth/verify-email?token="+m.token(), "", nil)
	require.Equal(t, 200, s)
	login(t, "correo.nuevo@test.local", defaultPass)
}

func TestDisabledAccountIsNotReactivatedByVerifying(t *testing.T) {
	skipShort(t)
	admin := adminToken(t)
	id := newUser(t, admin, "desact.juan@test.local", "ADMIN")
	call("PUT", fmt.Sprintf("/users/%d", id), admin, obj{"status": true})
	call("PUT", fmt.Sprintf("/users/%d", id), admin, obj{"status": false})

	call("POST", "/auth/resend-verification", "", obj{"email": "desact.juan@test.local"})
	m, ok := mailbox.waitFor("desact.juan@test.local", "verification")
	require.True(t, ok)
	s, _ := call("GET", "/auth/verify-email?token="+m.token(), "", nil)
	require.Equal(t, 200, s, "el correo sí queda verificado")

	s, b := call("POST", "/auth/login", "", obj{"email": "desact.juan@test.local", "password": defaultPass, "selectedRole": "ADMIN"})
	assert.Equal(t, 403, s)
	assert.Equal(t, "ACCOUNT_DISABLED", code(b), "pero la cuenta sigue desactivada")
}

func TestAccountNotices(t *testing.T) {
	skipShort(t)
	admin := adminToken(t)
	newRole(t, admin, "aviso_a", "users.read")
	newRole(t, admin, "aviso_b", "users.read")
	id, _ := activeUser(t, "aviso.kati@test.local", "AVISO_A")
	path := fmt.Sprintf("/users/%d", id)

	call("PUT", path, admin, obj{"status": false})
	_, ok := mailbox.waitFor("aviso.kati@test.local", "account_deactivated")
	assert.True(t, ok)
	call("PUT", path, admin, obj{"status": true})
	_, ok = mailbox.waitFor("aviso.kati@test.local", "account_activated")
	assert.True(t, ok)
	call("PUT", path, admin, obj{"roles": []string{"AVISO_A", "AVISO_B"}})
	m, ok := mailbox.waitFor("aviso.kati@test.local", "roles_changed")
	require.True(t, ok)
	assert.Contains(t, m.Text, "AVISO_B")
	assert.True(t, strings.HasPrefix(m.HTML, "<!DOCTYPE html>"))
	assert.Contains(t, m.HTML, "#0B1F3A", "color de marca configurable")
}
