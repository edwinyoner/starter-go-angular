// Package company guarda los datos de la empresa dueña del sistema: razón
// social, nombre comercial, RUC, contacto y logo. Hay una sola empresa por
// instalación (cada cliente tiene su propio despliegue).
//
// De aquí salen, de forma automática, el nombre del sistema y el logo que
// muestran el login, el menú lateral, el título de la pestaña y los correos.
//
// Este archivo contiene solo las reglas (sin Gin ni SQL).
package company

import (
	"fmt"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"time"
	_ "time/tzdata" // zonas horarias embebidas: la validación no depende del sistema operativo del servidor
	"unicode"
	"unicode/utf8"

	"github.com/edwinyoner/starter-go-angular/backend/internal/platform/apperr"
)

// DefaultTagline se muestra bajo el nombre cuando la empresa no tiene eslogan.
const DefaultTagline = "Panel administrativo"

// Company son los datos de la empresa.
type Company struct {
	LegalName     string  // razón social
	TradeName     string  // nombre comercial: el de la empresa (pie con los derechos, datos legales)
	SystemName    string  // nombre del sistema: login sin logo, menú lateral, pestaña y correos
	TaxID         *string // RUC; nil solo antes de completarlo por primera vez
	Tagline       *string // eslogan
	Country       string
	Department    *string
	Province      *string
	District      *string
	FiscalAddress *string // domicilio fiscal
	Email         *string
	Phone         *string
	Website       *string
	Logo          *string // clave del archivo en el almacenamiento
	Timezone      string
	CreatedAt     time.Time
	UpdatedAt     time.Time
	UpdatedBy     *int64
}

// Initials se calculan del nombre del sistema (no se guardan): con dos o más
// palabras, la primera letra de las dos primeras ("Winner Systems" = "WS");
// con una sola, sus dos primeras letras ("System" = "SY").
func (c Company) Initials() string { return Initials(c.SystemName) }

// Initials es la regla anterior aplicada a cualquier nombre.
func Initials(name string) string {
	words := strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	var out []rune
	switch {
	case len(words) >= 2:
		out = []rune{firstRune(words[0]), firstRune(words[1])}
	case len(words) == 1:
		out = []rune(words[0])
		if len(out) > 2 {
			out = out[:2]
		}
	}
	return strings.ToUpper(string(out))
}

func firstRune(s string) rune {
	r, _ := utf8.DecodeRuneInString(s)
	return r
}

// TaglineOrDefault devuelve el eslogan o el texto por defecto.
func (c Company) TaglineOrDefault() string {
	if c.Tagline != nil && *c.Tagline != "" {
		return *c.Tagline
	}
	return DefaultTagline
}

// Input son los datos editables (todos menos el logo, que se sube aparte).
// Los opcionales llegan como texto: vacío significa "sin dato".
type Input struct {
	LegalName     string
	TradeName     string
	SystemName    string
	TaxID         string
	Tagline       string
	Country       string
	Department    string
	Province      string
	District      string
	FiscalAddress string
	Email         string
	Phone         string
	Website       string
	Timezone      string
}

var (
	// Teléfono fijo o celular: dígitos con +, espacios, guiones o paréntesis
	// opcionales ("01 6123456", "+51 987 654 321").
	phonePattern  = regexp.MustCompile(`^\+?[0-9(][0-9 ()-]{5,19}$`)
	digitsPattern = regexp.MustCompile(`^[0-9]{11}$`)

	// Contenido permitido por tipo de dato (\p{L} = cualquier letra, con
	// tildes y ñ; \p{N} = dígitos). Todos empiezan con letra o número.
	businessName = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} .,&'"()/-]*$`)  // "Winner Systems S.A.C."
	placeName    = regexp.MustCompile(`^\p{L}[\p{L} .'-]*$`)                    // "San Juan de Lurigancho"
	address      = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} .,#°º/()'-]*$`) // "Av. Arequipa 123, Of. 4°B"
	freeText     = regexp.MustCompile(`^[^\p{C}<>]*$`)                          // eslogan: sin < > ni caracteres de control
)

// Normalize recorta espacios y valida. Devuelve todos los errores juntos (uno
// por campo) para que el formulario los marque de una vez.
func (in Input) Normalize() (Company, error) {
	in = in.trimmed()
	errs := map[string]string{}

	// Cada campo tiene largo Y contenido permitido. El contenido se limita a lo
	// que ese dato puede llevar de verdad: así no se guardan caracteres de
	// control ni marcas HTML que luego se mostrarían en el panel y los correos.
	text(errs, "legalName", in.LegalName, true, 3, 200, businessName, "Solo letras, números, espacios y . , & ' \" ( ) / -")
	text(errs, "tradeName", in.TradeName, true, 2, 100, businessName, "Solo letras, números, espacios y . , & ' \" ( ) / -")
	text(errs, "systemName", in.SystemName, true, 2, 100, businessName, "Solo letras, números, espacios y . , & ' \" ( ) / -")
	if in.TaxID == "" {
		errs["taxId"] = "Es obligatorio"
	} else if !ValidRUC(in.TaxID) {
		errs["taxId"] = "No es un RUC válido: 11 dígitos, empieza con 10, 15, 16, 17 o 20 y con dígito verificador correcto"
	}
	text(errs, "tagline", in.Tagline, false, 3, 150, freeText, "No puede contener < > ni caracteres de control")
	text(errs, "country", in.Country, true, 3, 100, placeName, "Solo letras, espacios y . ' -")
	text(errs, "department", in.Department, false, 2, 100, placeName, "Solo letras, espacios y . ' -")
	text(errs, "province", in.Province, false, 2, 100, placeName, "Solo letras, espacios y . ' -")
	text(errs, "district", in.District, false, 2, 100, placeName, "Solo letras, espacios y . ' -")
	text(errs, "fiscalAddress", in.FiscalAddress, false, 5, 255, address, "Solo letras, números, espacios y . , # ° º / ( ) ' -")
	if in.Email != "" {
		// ParseAddress acepta "a@b" (válido en la norma, inútil en la práctica):
		// se exige además un dominio con punto, como empresa.pe.
		a, err := mail.ParseAddress(in.Email)
		domain := in.Email[strings.LastIndex(in.Email, "@")+1:]
		if err != nil || a.Address != in.Email || len(in.Email) > 255 || !strings.Contains(domain, ".") || strings.HasSuffix(domain, ".") {
			errs["email"] = "Debe ser un correo válido"
		}
	}
	if in.Phone != "" {
		// Formato y, además, cantidad real de dígitos (6 a 15, el máximo
		// internacional): "1-----" pasa el formato pero no es un teléfono.
		digits := strings.Count(strings.Map(keepDigits, in.Phone), "") - 1
		if !phonePattern.MatchString(in.Phone) || digits < 6 || digits > 15 {
			errs["phone"] = "Debe tener de 6 a 15 dígitos; se permiten espacios, guiones, paréntesis y + al inicio"
		}
	}
	if in.Website != "" && !validWebsite(in.Website) {
		errs["website"] = "Debe ser una dirección web completa, p. ej. https://empresa.pe"
	}
	if in.Timezone == "" {
		errs["timezone"] = "Es obligatorio"
	} else if _, err := time.LoadLocation(in.Timezone); err != nil || in.Timezone == "Local" {
		errs["timezone"] = "No es una zona horaria válida (p. ej. America/Lima)"
	}

	if len(errs) > 0 {
		return Company{}, &apperr.Error{Kind: apperr.KindInvalid, Message: "Revisa los datos de la empresa", Fields: errs}
	}
	return Company{
		LegalName:     in.LegalName,
		TradeName:     in.TradeName,
		SystemName:    in.SystemName,
		TaxID:         &in.TaxID,
		Tagline:       optional(in.Tagline),
		Country:       in.Country,
		Department:    optional(in.Department),
		Province:      optional(in.Province),
		District:      optional(in.District),
		FiscalAddress: optional(in.FiscalAddress),
		Email:         optional(in.Email),
		Phone:         optional(in.Phone),
		Website:       optional(in.Website),
		Timezone:      in.Timezone,
	}, nil
}

// ValidRUC valida un RUC peruano con el algoritmo de SUNAT:
//   - 11 dígitos;
//   - prefijo 10 (persona natural), 15 o 16 (otros), 17 o 20 (persona jurídica);
//   - el último dígito es el verificador: se multiplican los 10 primeros por
//     5,4,3,2,7,6,5,4,3,2, se suma, y 11 menos el resto de dividir entre 11
//     (10 pasa a 0 y 11 pasa a 1) debe ser igual al último dígito.
//
// Así se detectan errores de tipeo (un dígito cambiado o dos intercambiados)
// antes de guardar.
func ValidRUC(ruc string) bool {
	if !digitsPattern.MatchString(ruc) {
		return false
	}
	switch ruc[:2] {
	case "10", "15", "16", "17", "20":
	default:
		return false
	}
	weights := [10]int{5, 4, 3, 2, 7, 6, 5, 4, 3, 2}
	sum := 0
	for i, w := range weights {
		sum += int(ruc[i]-'0') * w
	}
	check := 11 - sum%11
	switch check {
	case 10:
		check = 0
	case 11:
		check = 1
	}
	return check == int(ruc[10]-'0')
}

func (in Input) trimmed() Input {
	t := strings.TrimSpace
	return Input{
		LegalName: t(in.LegalName), TradeName: t(in.TradeName), SystemName: t(in.SystemName), TaxID: t(in.TaxID), Tagline: t(in.Tagline),
		Country: t(in.Country), Department: t(in.Department), Province: t(in.Province), District: t(in.District),
		FiscalAddress: t(in.FiscalAddress), Email: strings.ToLower(t(in.Email)), Phone: t(in.Phone),
		Website: t(in.Website), Timezone: t(in.Timezone),
	}
}

// text valida un campo de texto: obligatorio o no, largo (en caracteres, no
// bytes: "Perú" son 4) y contenido. Vacío y opcional = sin dato, es válido.
func text(errs map[string]string, field, v string, required bool, minLen, maxLen int, allowed *regexp.Regexp, allowedMsg string) {
	n := utf8.RuneCountInString(v)
	switch {
	case n == 0:
		if required {
			errs[field] = "Es obligatorio"
		}
	case n < minLen:
		errs[field] = fmt.Sprintf("Debe tener al menos %d caracteres", minLen)
	case n > maxLen:
		errs[field] = fmt.Sprintf("Debe tener como máximo %d caracteres", maxLen)
	case !allowed.MatchString(v):
		errs[field] = allowedMsg
	}
}

func keepDigits(r rune) rune {
	if r >= '0' && r <= '9' {
		return r
	}
	return -1 // strings.Map descarta los runes negativos
}

// validWebsite exige http(s) con dominio: un "javascript:..." o una ruta
// relativa no se deben mostrar luego como enlace en el panel.
func validWebsite(s string) bool {
	if len(s) > 255 {
		return false
	}
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && strings.Contains(u.Host, ".")
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
