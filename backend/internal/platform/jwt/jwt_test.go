package jwt

import (
	"strings"
	"testing"
	"time"

	gojwt "github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var secret = []byte("clave-de-prueba-de-al-menos-32-bytes!!")

func managerAt(t time.Time) *Manager {
	m := NewManager(secret, "starter-api", 30*time.Minute)
	m.now = func() time.Time { return t }
	return m
}

func TestIssueAndParse(t *testing.T) {
	now := time.Date(2026, 1, 1, 10, 0, 0, 123_456_789, time.UTC)
	m := managerAt(now)

	token, err := m.Issue(42, "ana@x.com", 7, "CAJA")
	require.NoError(t, err)

	c, err := m.Parse(token)
	require.NoError(t, err)
	id, err := c.UserID()
	require.NoError(t, err)
	assert.Equal(t, int64(42), id)
	assert.Equal(t, "ana@x.com", c.Email)
	assert.Equal(t, int64(7), c.RoleID)
	assert.Equal(t, "CAJA", c.ActiveRole)
	assert.NotEmpty(t, c.ID, "jti")
	// iatMs conserva los milisegundos que el "iat" estándar pierde.
	assert.Equal(t, now.Truncate(time.Millisecond), c.IssuedAtPrecise().UTC())

	// Los permisos NO viajan en el token (se leen en vivo).
	payload := strings.Split(token, ".")[1]
	assert.NotContains(t, payload, "permissions")
}

func TestParseRejects(t *testing.T) {
	now := time.Now()
	m := managerAt(now)
	valid, err := m.Issue(1, "a@x.com", 1, "ADMIN")
	require.NoError(t, err)

	t.Run("vencido se distingue de inválido", func(t *testing.T) {
		_, err := managerAt(now.Add(31 * time.Minute)).Parse(valid)
		assert.ErrorIs(t, err, ErrExpired)
	})
	t.Run("firma alterada", func(t *testing.T) {
		parts := strings.Split(valid, ".")
		sig := []byte(parts[2])
		sig[0] ^= 1
		_, err := m.Parse(parts[0] + "." + parts[1] + "." + string(sig))
		assert.ErrorIs(t, err, ErrInvalid)
	})
	t.Run("otra clave", func(t *testing.T) {
		other := NewManager([]byte("otra-clave-distinta-de-32-bytes-o-mas"), "starter-api", time.Minute)
		tok, _ := other.Issue(1, "a@x.com", 1, "ADMIN")
		_, err := m.Parse(tok)
		assert.ErrorIs(t, err, ErrInvalid)
	})
	t.Run("otro emisor", func(t *testing.T) {
		other := NewManager(secret, "otro-sistema", time.Minute)
		tok, _ := other.Issue(1, "a@x.com", 1, "ADMIN")
		_, err := m.Parse(tok)
		assert.ErrorIs(t, err, ErrInvalid)
	})

	sign := func(method gojwt.SigningMethod, key any, c Claims) string {
		s, err := gojwt.NewWithClaims(method, c).SignedString(key)
		require.NoError(t, err)
		return s
	}
	base := Claims{
		RoleID: 1, IssuedAtMs: now.UnixMilli(),
		RegisteredClaims: gojwt.RegisteredClaims{
			Issuer: "starter-api", Subject: "1",
			IssuedAt: gojwt.NewNumericDate(now), ExpiresAt: gojwt.NewNumericDate(now.Add(time.Minute)),
		},
	}
	t.Run(`algoritmo "none"`, func(t *testing.T) {
		_, err := m.Parse(sign(gojwt.SigningMethodNone, gojwt.UnsafeAllowNoneSignatureType, base))
		assert.ErrorIs(t, err, ErrInvalid)
	})
	t.Run("otro algoritmo HMAC con la misma clave", func(t *testing.T) {
		_, err := m.Parse(sign(gojwt.SigningMethodHS512, secret, base))
		assert.ErrorIs(t, err, ErrInvalid)
	})
	t.Run("sin iatMs", func(t *testing.T) {
		c := base
		c.IssuedAtMs = 0
		_, err := m.Parse(sign(gojwt.SigningMethodHS256, secret, c))
		assert.ErrorIs(t, err, ErrInvalid)
	})
	t.Run("sin vencimiento", func(t *testing.T) {
		c := base
		c.ExpiresAt = nil
		_, err := m.Parse(sign(gojwt.SigningMethodHS256, secret, c))
		assert.ErrorIs(t, err, ErrInvalid)
	})
	t.Run("sub no numérico", func(t *testing.T) {
		c := base
		c.Subject = "admin"
		_, err := m.Parse(sign(gojwt.SigningMethodHS256, secret, c))
		assert.ErrorIs(t, err, ErrInvalid)
	})
}
