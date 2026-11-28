// Package jwt emite y valida los access tokens (JWT firmados con HS256).
//
// Qué lleva el token y qué no:
//   - Lleva solo identidad y rol activo (sub, email, roleId, activeRole).
//   - NO lleva permisos: se leen de la base en cada petición ("permisos en
//     vivo"). Si un administrador quita un permiso a un rol, el cambio aplica
//     de inmediato, sin esperar a que venza el token.
package jwt

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	gojwt "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// ErrExpired distingue un token vencido (el cliente debe usar el refresh) de
// uno inválido (firma alterada, emisor ajeno, formato roto).
var (
	ErrExpired = errors.New("token vencido")
	ErrInvalid = errors.New("token inválido")
)

// Claims del access token.
type Claims struct {
	Email      string `json:"email"`
	RoleID     int64  `json:"roleId"`
	ActiveRole string `json:"activeRole"`
	// IssuedAtMs es la hora de emisión en milisegundos. El "iat" estándar solo
	// tiene segundos: con él, un token emitido en el mismo segundo pero ANTES
	// de un cambio de contraseña o correo seguiría valiendo hasta vencer.
	IssuedAtMs int64 `json:"iatMs"`
	gojwt.RegisteredClaims
}

// IssuedAtPrecise devuelve la hora de emisión con precisión de milisegundos.
func (c Claims) IssuedAtPrecise() time.Time { return time.UnixMilli(c.IssuedAtMs) }

// UserID convierte el "sub" (siempre string en JWT) al id numérico del usuario.
func (c Claims) UserID() (int64, error) {
	return strconv.ParseInt(c.Subject, 10, 64)
}

// Manager concentra la clave y los parámetros; se crea una vez al arrancar.
type Manager struct {
	secret    []byte
	issuer    string
	accessTTL time.Duration
	now       func() time.Time // inyectable para pruebas
}

func NewManager(secret []byte, issuer string, accessTTL time.Duration) *Manager {
	return &Manager{secret: secret, issuer: issuer, accessTTL: accessTTL, now: time.Now}
}

// AccessTTL se expone para devolver "expiresIn" al cliente.
func (m *Manager) AccessTTL() time.Duration { return m.accessTTL }

// Issue firma un access token nuevo.
func (m *Manager) Issue(userID int64, email string, roleID int64, roleName string) (string, error) {
	now := m.now()
	claims := Claims{
		Email:      email,
		RoleID:     roleID,
		ActiveRole: roleName,
		IssuedAtMs: now.UnixMilli(),
		RegisteredClaims: gojwt.RegisteredClaims{
			Issuer:    m.issuer,
			Subject:   strconv.FormatInt(userID, 10),
			IssuedAt:  gojwt.NewNumericDate(now),
			NotBefore: gojwt.NewNumericDate(now),
			ExpiresAt: gojwt.NewNumericDate(now.Add(m.accessTTL)),
			ID:        uuid.NewString(), // jti: identifica el token en logs y auditoría
		},
	}
	signed, err := gojwt.NewWithClaims(gojwt.SigningMethodHS256, claims).SignedString(m.secret)
	if err != nil {
		return "", fmt.Errorf("firmando access token: %w", err)
	}
	return signed, nil
}

// Parse valida firma, algoritmo, emisor y vigencia.
//
// WithValidMethods es clave: sin él, un atacante podría mandar un token con
// "alg": "none" o cambiar a otro algoritmo y saltarse la firma.
func (m *Manager) Parse(token string) (Claims, error) {
	var claims Claims
	_, err := gojwt.ParseWithClaims(token, &claims,
		func(*gojwt.Token) (any, error) { return m.secret, nil },
		gojwt.WithValidMethods([]string{gojwt.SigningMethodHS256.Alg()}),
		gojwt.WithIssuer(m.issuer),
		gojwt.WithIssuedAt(),
		gojwt.WithExpirationRequired(),
		gojwt.WithTimeFunc(m.now),
	)
	switch {
	case err == nil:
	case errors.Is(err, gojwt.ErrTokenExpired):
		return Claims{}, ErrExpired
	default:
		return Claims{}, ErrInvalid
	}
	if _, err := claims.UserID(); err != nil || claims.RoleID <= 0 || claims.IssuedAt == nil || claims.IssuedAtMs <= 0 {
		return Claims{}, ErrInvalid
	}
	return claims, nil
}
