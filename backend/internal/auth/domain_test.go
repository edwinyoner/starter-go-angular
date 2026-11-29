package auth

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func ptr[T any](v T) *T { return &v }

func TestEnsureCanLogin(t *testing.T) {
	// Un usuario recién creado está inactivo Y sin verificar: debe ver
	// "verifica tu correo", no "tu usuario fue desactivado".
	assert.ErrorIs(t, Account{Active: false, EmailVerified: false}.EnsureCanLogin(), ErrEmailNotVerified)
	assert.ErrorIs(t, Account{Active: false, EmailVerified: true}.EnsureCanLogin(), ErrAccountDisabled)
	assert.ErrorIs(t, Account{Active: true, EmailVerified: false}.EnsureCanLogin(), ErrEmailNotVerified)
	assert.NoError(t, Account{Active: true, EmailVerified: true}.EnsureCanLogin())
}

func TestSessionEndReasonFor(t *testing.T) {
	changed := time.Date(2026, 1, 1, 10, 0, 0, 123_456_000, time.UTC) // 10:00:00.123456
	active := Account{Active: true, EmailVerified: true}

	cases := []struct {
		name      string
		acc       Account
		issuedAt  time.Time
		precision time.Duration
		want      SessionEndReason // "" = sesión vigente
	}{
		{"cuenta normal", active, changed, time.Millisecond, ""},
		{"eliminada tiene prioridad sobre desactivada",
			Account{Active: false, DeletedAt: ptr(changed)}, changed, time.Millisecond, ReasonAccountDeleted},
		{"desactivada", Account{Active: false}, changed, time.Millisecond, ReasonAccountDisabled},
		{"token anterior al cambio de correo",
			Account{Active: true, EmailChangedAt: ptr(changed)}, changed.Add(-time.Second), time.Millisecond, ReasonEmailChanged},
		{"token anterior al cambio de contraseña",
			Account{Active: true, PasswordChangedAt: ptr(changed)}, changed.Add(-2 * time.Millisecond), time.Millisecond, ReasonPasswordChanged},
		// El access token guarda milisegundos (.123): emitido justo después del
		// cambio (.123456) en el mismo milisegundo, NO debe rechazarse.
		{"token del mismo milisegundo, emitido después",
			Account{Active: true, PasswordChangedAt: ptr(changed)}, changed.Truncate(time.Millisecond), time.Millisecond, ""},
		{"token un milisegundo antes",
			Account{Active: true, PasswordChangedAt: ptr(changed)}, changed.Truncate(time.Millisecond).Add(-time.Millisecond), time.Millisecond, ReasonPasswordChanged},
		// El refresh compara exacto (precisión 0) con microsegundos de la base.
		{"refresh creado un microsegundo antes",
			Account{Active: true, PasswordChangedAt: ptr(changed)}, changed.Add(-time.Microsecond), 0, ReasonPasswordChanged},
		{"refresh creado después", Account{Active: true, PasswordChangedAt: ptr(changed)}, changed.Add(time.Microsecond), 0, ""},
		// Token de otra cuenta que tuvo el mismo id (base recreada).
		{"token anterior a la creación de la cuenta",
			Account{Active: true, CreatedAt: changed}, changed.Add(-time.Second), time.Millisecond, ReasonSessionExpired},
		{"token posterior a la creación", Account{Active: true, CreatedAt: changed}, changed.Add(time.Millisecond), time.Millisecond, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reason, ok := tc.acc.SessionEndReasonFor(tc.issuedAt, tc.precision)
			assert.Equal(t, tc.want == "", ok)
			assert.Equal(t, tc.want, reason)
		})
	}
}

func TestRefreshTokenDecide(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	valid := RefreshToken{ExpiresAt: now.Add(time.Hour)}

	t.Run("vigente rota", func(t *testing.T) {
		assert.Equal(t, RefreshRotate, valid.Decide(now, false))
	})
	t.Run("vencido se rechaza", func(t *testing.T) {
		assert.Equal(t, RefreshReject, RefreshToken{ExpiresAt: now}.Decide(now, false))
	})
	t.Run("revocado por logout se rechaza", func(t *testing.T) {
		tk := valid
		tk.RevokedAt = ptr(now.Add(-time.Second))
		assert.Equal(t, RefreshReject, tk.Decide(now, false))
	})

	rotated := valid
	rotated.ReplacedByID = ptr(int64(2))
	t.Run("rotado dentro de la gracia (dos pestañas) vuelve a rotar", func(t *testing.T) {
		tk := rotated
		tk.RevokedAt = ptr(now.Add(-RotationGrace))
		assert.Equal(t, RefreshRotate, tk.Decide(now, false))
	})
	t.Run("rotado dentro de la gracia pero su reemplazo ya se cerró", func(t *testing.T) {
		tk := rotated
		tk.RevokedAt = ptr(now.Add(-time.Second))
		assert.Equal(t, RefreshReuseAttack, tk.Decide(now, true))
	})
	t.Run("rotado hace rato: reuso (robo)", func(t *testing.T) {
		tk := rotated
		tk.RevokedAt = ptr(now.Add(-RotationGrace - time.Second))
		assert.Equal(t, RefreshReuseAttack, tk.Decide(now, false))
	})
}

func TestSessionEndReasonMessage(t *testing.T) {
	for _, r := range []SessionEndReason{ReasonAccountDisabled, ReasonAccountDeleted, ReasonEmailChanged,
		ReasonPasswordChanged, ReasonRoleRemoved, ReasonSessionExpired} {
		assert.NotEmpty(t, r.Message(), r)
	}
	// Un motivo desconocido no deja al usuario sin mensaje.
	assert.Equal(t, ReasonSessionExpired.Message(), SessionEndReason("OTRO").Message())
}
