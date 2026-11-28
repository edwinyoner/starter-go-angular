package account

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCheckVerification(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	acc := Account{ID: 1, Email: "Ana@x.com"}
	fresh := Token{UserID: 1, Email: "ana@x.com", ExpiresAt: now.Add(time.Hour)}

	t.Run("vigente (correo sin distinguir mayúsculas)", func(t *testing.T) {
		assert.NoError(t, fresh.CheckVerification(acc, now))
	})
	t.Run("usado: 409 aunque además esté vencido", func(t *testing.T) {
		tk := fresh
		tk.UsedAt = &now
		tk.ExpiresAt = now.Add(-time.Hour)
		assert.ErrorIs(t, tk.CheckVerification(acc, now), ErrAlreadyVerified)
	})
	t.Run("enviado al correo anterior", func(t *testing.T) {
		changed := acc
		changed.Email = "nuevo@x.com"
		assert.ErrorIs(t, fresh.CheckVerification(changed, now), ErrLinkInvalid)
	})
	t.Run("cuenta en la papelera", func(t *testing.T) {
		deleted := acc
		deleted.DeletedAt = &now
		assert.ErrorIs(t, fresh.CheckVerification(deleted, now), ErrLinkInvalid)
	})
	t.Run("ya verificada con otro enlace", func(t *testing.T) {
		verified := acc
		verified.EmailVerified = true
		assert.ErrorIs(t, fresh.CheckVerification(verified, now), ErrAlreadyVerified)
	})
	t.Run("reemplazado por uno nuevo", func(t *testing.T) {
		tk := fresh
		tk.RevokedAt = &now
		assert.ErrorIs(t, tk.CheckVerification(acc, now), ErrLinkInvalid)
	})
	t.Run("vencido justo al límite", func(t *testing.T) {
		tk := fresh
		tk.ExpiresAt = now
		assert.ErrorIs(t, tk.CheckVerification(acc, now), ErrLinkExpired)
	})
}

func TestCheckReset(t *testing.T) {
	now := time.Now()
	acc := Account{ID: 1, Email: "ana@x.com", EmailVerified: true}
	fresh := Token{UserID: 1, Email: "ana@x.com", ExpiresAt: now.Add(time.Hour)}

	assert.NoError(t, fresh.CheckReset(acc, now))
	used := fresh
	used.UsedAt = &now
	assert.ErrorIs(t, used.CheckReset(acc, now), ErrLinkUsed)
	revoked := fresh
	revoked.RevokedAt = &now
	assert.ErrorIs(t, revoked.CheckReset(acc, now), ErrLinkInvalid)
	assert.ErrorIs(t, fresh.CheckReset(acc, now.Add(2*time.Hour)), ErrLinkExpired)
	other := acc
	other.Email = "otra@x.com"
	assert.ErrorIs(t, fresh.CheckReset(other, now), ErrLinkInvalid)
}

func TestRawTokens(t *testing.T) {
	a, err := newRawToken()
	require.NoError(t, err)
	b, err := newRawToken()
	require.NoError(t, err)
	assert.NotEqual(t, a, b)
	assert.True(t, validRawToken(a), a)

	// Se guarda el hash, nunca el token: 64 caracteres hex, determinista.
	assert.Len(t, hashToken(a), 64)
	assert.Equal(t, hashToken(a), hashToken(a))
	assert.NotEqual(t, hashToken(a), hashToken(b))

	for _, bad := range []string{"", "corto", a + "x", a[:42] + "=", a[:42] + "/", a[:42] + " "} {
		assert.False(t, validRawToken(bad), bad)
	}
}
