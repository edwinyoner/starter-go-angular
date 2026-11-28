// Package password encapsula bcrypt para guardar y comparar contraseñas.
package password

import (
	"errors"
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

// MaxLength: bcrypt solo usa los primeros 72 bytes; más allá los ignora en
// silencio (dos contraseñas largas distintas podrían coincidir). Por eso se
// rechazan explícitamente en vez de truncarlas.
const MaxLength = 72

var ErrTooLong = errors.New("la contraseña supera 72 bytes")

// Hasher genera y verifica hashes con un costo configurable.
type Hasher struct {
	cost int
	// dummy es un hash real que se compara cuando el usuario no existe. Así el
	// login tarda lo mismo exista o no el correo, y un atacante no puede
	// averiguar qué correos están registrados midiendo tiempos de respuesta.
	dummy []byte
}

func NewHasher(cost int) (*Hasher, error) {
	dummy, err := bcrypt.GenerateFromPassword([]byte("dummy-password-for-timing"), cost)
	if err != nil {
		return nil, fmt.Errorf("inicializando bcrypt: %w", err)
	}
	return &Hasher{cost: cost, dummy: dummy}, nil
}

// Hash devuelve el hash bcrypt (incluye sal aleatoria y el costo).
func (h *Hasher) Hash(plain string) (string, error) {
	if len(plain) > MaxLength {
		return "", ErrTooLong
	}
	b, err := bcrypt.GenerateFromPassword([]byte(plain), h.cost)
	if err != nil {
		return "", fmt.Errorf("generando hash: %w", err)
	}
	return string(b), nil
}

// Matches compara en tiempo constante una contraseña con su hash.
func (h *Hasher) Matches(hash, plain string) bool {
	if len(plain) > MaxLength {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}

// SimulateCheck consume el mismo tiempo que Matches sin un usuario real.
func (h *Hasher) SimulateCheck(plain string) {
	_ = bcrypt.CompareHashAndPassword(h.dummy, []byte(plain))
}
