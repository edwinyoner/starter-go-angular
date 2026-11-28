package password

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

func TestMeetsPolicy(t *testing.T) {
	valid := []string{"Clave@Segura1", "aB3$aaaa", "Aa1!" + strings.Repeat("x", 68)}
	for _, p := range valid {
		assert.True(t, MeetsPolicy(p), p)
	}
	invalid := map[string]string{
		"Cl@ve1a":                        "7 caracteres",
		"Aa1!" + strings.Repeat("x", 69): "73 caracteres (bcrypt ignora desde el 73)",
		"clave@segura1":                  "sin mayúscula",
		"CLAVE@SEGURA1":                  "sin minúscula",
		"Clave@Segura":                   "sin número",
		"ClaveSegura1":                   "sin especial",
		"Clave-Segura1":                  "especial fuera de la lista",
		"Clave Segura@1":                 "espacio",
		"Cláve@Segura1":                  "tilde (fuera de ASCII)",
	}
	for p, why := range invalid {
		assert.False(t, MeetsPolicy(p), why)
	}
}

func TestHasher(t *testing.T) {
	h, err := NewHasher(bcrypt.MinCost) // costo mínimo: las pruebas no necesitan lentitud
	require.NoError(t, err)

	hash, err := h.Hash("Clave@Segura1")
	require.NoError(t, err)
	assert.NotContains(t, hash, "Clave@Segura1")
	assert.True(t, h.Matches(hash, "Clave@Segura1"))
	assert.False(t, h.Matches(hash, "Clave@Segura2"))

	other, _ := h.Hash("Clave@Segura1")
	assert.NotEqual(t, hash, other, "cada hash lleva su propia sal")

	_, err = h.Hash(strings.Repeat("a", 73))
	assert.ErrorIs(t, err, ErrTooLong)
	assert.False(t, h.Matches(hash, strings.Repeat("a", 73)))

	h.SimulateCheck("lo que sea") // no debe entrar en pánico
}
