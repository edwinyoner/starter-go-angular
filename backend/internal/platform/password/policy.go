package password

import (
	"strings"
	"unicode"
)

// Política de contraseñas, la misma de auth-service: de 8 a 72 caracteres, con
// mayúscula, minúscula, número y un carácter especial de @$!%*?&, y sin otros
// caracteres. El máximo es 72 (y no 128) porque bcrypt ignora lo que pasa de
// 72 bytes.
//
// Se implementa a mano porque el regexp de Go no admite "lookahead" (?=...).
const (
	MinLength = 8
	specials  = "@$!%*?&"
)

// PolicyMessage es el texto que ve el usuario cuando la contraseña no cumple.
const PolicyMessage = "La contraseña debe tener de 8 a 72 caracteres, con mayúscula, minúscula, número y un carácter especial (@$!%*?&)"

// MeetsPolicy indica si la contraseña cumple la política.
func MeetsPolicy(p string) bool {
	if len(p) < MinLength || len(p) > MaxLength {
		return false
	}
	var lower, upper, digit, special bool
	for _, r := range p {
		switch {
		case r > unicode.MaxASCII:
			return false
		case unicode.IsLower(r):
			lower = true
		case unicode.IsUpper(r):
			upper = true
		case unicode.IsDigit(r):
			digit = true
		case strings.ContainsRune(specials, r):
			special = true
		default:
			return false
		}
	}
	return lower && upper && digit && special
}
