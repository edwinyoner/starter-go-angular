package company

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/apperr"
)

// RUC público de la propia SUNAT: un caso real del algoritmo, sin inventar datos.
const rucSUNAT = "20131312955"

func TestValidRUC(t *testing.T) {
	assert.True(t, ValidRUC(rucSUNAT))
	cases := map[string]string{
		"dígito verificador cambiado": "20131312954",
		"dos dígitos intercambiados":  "20131321955",
		"prefijo no permitido":        "30131312955",
		"diez dígitos":                "2013131295",
		"doce dígitos":                "201313129550",
		"con letras":                  "2013131295A",
		"con espacios":                "20131 12955",
		"vacío":                       "",
	}
	for name, ruc := range cases {
		assert.False(t, ValidRUC(ruc), name)
	}
}

// Con cada prefijo permitido existe un RUC válido: se calcula su verificador
// con el mismo algoritmo y debe aceptarse (y rechazarse con otro dígito).
func TestValidRUCPrefixes(t *testing.T) {
	for _, prefix := range []string{"10", "15", "16", "17", "20"} {
		base := prefix + "12345678"
		weights := []int{5, 4, 3, 2, 7, 6, 5, 4, 3, 2}
		sum := 0
		for i, w := range weights {
			sum += int(base[i]-'0') * w
		}
		check := (11 - sum%11) % 10 // 10 -> 0, 11 -> 1 (11 % 10 = 1)
		ruc := base + string(rune('0'+check))
		assert.True(t, ValidRUC(ruc), ruc)
		wrong := base + string(rune('0'+(check+1)%10))
		assert.False(t, ValidRUC(wrong), wrong)
	}
}

func TestInitials(t *testing.T) {
	assert.Equal(t, "ST", Initials("Starter"))
	assert.Equal(t, "WS", Initials("Winner Systems"))
	assert.Equal(t, "WS", Initials("winner systems S.A.C."))
	assert.Equal(t, "ÑA", Initials("ñandú Andino"))
	assert.Equal(t, "A", Initials("A"))
	assert.Equal(t, "", Initials("  "))
}

func validInput() Input {
	return Input{
		LegalName: "  Winner Systems S.A.C. ", TradeName: "Winner Systems", SystemName: " FlotaPro ", TaxID: rucSUNAT,
		Country: "Perú", Email: "Contacto@Empresa.PE", Phone: "51987654321", Website: "https://empresa.pe",
		Timezone: "America/Lima",
	}
}

func TestNormalizeValid(t *testing.T) {
	c, err := validInput().Normalize()
	require.NoError(t, err)
	assert.Equal(t, "Winner Systems S.A.C.", c.LegalName, "recorta espacios")
	assert.Equal(t, "contacto@empresa.pe", *c.Email, "correo en minúsculas")
	assert.Equal(t, "Perú", c.Country)
	assert.Equal(t, "FlotaPro", c.SystemName, "recorta espacios")
	assert.Equal(t, "FL", c.Initials(), "las iniciales salen del nombre del sistema")
	assert.Nil(t, c.Tagline, "vacío = sin dato")
	assert.Equal(t, DefaultTagline, c.TaglineOrDefault())
}

func TestNormalizeErrors(t *testing.T) {
	in := Input{
		LegalName: "AB", TaxID: "20131312954", Email: "no-es-correo", Phone: "abc",
		Website: "javascript:alert(1)", Timezone: "Marte/Olimpo",
	}
	_, err := in.Normalize()
	var e *apperr.Error
	require.ErrorAs(t, err, &e)
	assert.Equal(t, apperr.KindInvalid, e.Kind)
	for _, f := range []string{"legalName", "tradeName", "systemName", "taxId", "country", "email", "phone", "website", "timezone"} {
		assert.Contains(t, e.Fields, f, "debe marcar %s", f)
	}

	_, err = Input{LegalName: "Empresa", TradeName: "Empresa", SystemName: "System", Country: "Perú", Timezone: "America/Lima"}.Normalize()
	require.ErrorAs(t, err, &e)
	assert.Equal(t, map[string]string{"taxId": "Es obligatorio"}, e.Fields, "el RUC es obligatorio al guardar")

	in = validInput()
	in.Timezone = "Local"
	_, err = in.Normalize()
	require.ErrorAs(t, err, &e)
	assert.Contains(t, e.Fields, "timezone", "\"Local\" depende del servidor: no se acepta")
}

// Cada campo rechaza contenido que no le corresponde (y acepta casos reales).
func TestNormalizeFieldRules(t *testing.T) {
	cases := []struct {
		field string
		set   func(*Input, string)
		ok    []string
		bad   []string
	}{
		{"legalName", func(in *Input, v string) { in.LegalName = v },
			[]string{"Winner Systems S.A.C.", "Ñandú & Cía. E.I.R.L.", "Comercial \"El Sol\" (Perú)"},
			[]string{"AB", "<b>Empresa</b>", "-Empresa", "Empresa\x00"}},
		{"tradeName", func(in *Input, v string) { in.TradeName = v },
			[]string{"WS", "Starter 2"},
			[]string{"A", "Empresa;DROP", strings.Repeat("a", 101)}},
		{"systemName", func(in *Input, v string) { in.SystemName = v },
			[]string{"System", "FlotaPro 2", "Caja & Ventas"},
			[]string{"", "S", "<b>Sistema</b>", strings.Repeat("a", 101)}},
		{"tagline", func(in *Input, v string) { in.Tagline = v },
			[]string{"", "Software a medida: rápido y seguro!"},
			[]string{"ab", "<script>", "Hola\u0007"}},
		{"country", func(in *Input, v string) { in.Country = v },
			[]string{"Perú", "Costa Rica"},
			[]string{"", "PE", "Perú1", "<Perú>"}},
		{"department", func(in *Input, v string) { in.Department = v },
			[]string{"", "Lima", "Madre de Dios"},
			[]string{"L", "Lima 1", "Lima<"}},
		{"province", func(in *Input, v string) { in.Province = v },
			[]string{"", "Callao"},
			[]string{"C", "Callao#"}},
		{"district", func(in *Input, v string) { in.District = v },
			[]string{"", "San Juan de Lurigancho", "Jesús María"},
			[]string{"S", "Distrito 9"}},
		{"fiscalAddress", func(in *Input, v string) { in.FiscalAddress = v },
			[]string{"", "Av. Arequipa 123, Of. 4°B", "Jr. Unión 456 (2do piso)"},
			[]string{"Av 1", "<img src=x>", "Calle 1; DROP"}},
		{"email", func(in *Input, v string) { in.Email = v },
			[]string{"", "ventas@empresa.pe"},
			[]string{"empresa", "a@b", "Ana <ana@empresa.pe>"}},
		{"phone", func(in *Input, v string) { in.Phone = v },
			[]string{"", "016123456", "987654321", "51987654321"},
			[]string{"12345", "1234567890123456", "01 6123456", "+51987654321", "(01) 612-3456", "abc123456"}},
		{"website", func(in *Input, v string) { in.Website = v },
			[]string{"", "https://empresa.pe", "http://www.empresa.com.pe/contacto"},
			[]string{"empresa.pe", "javascript:alert(1)", "https://localhost", "ftp://empresa.pe"}},
		{"timezone", func(in *Input, v string) { in.Timezone = v },
			[]string{"America/Lima", "UTC"},
			[]string{"", "Local", "Lima"}},
	}
	for _, c := range cases {
		for _, v := range c.ok {
			in := validInput()
			c.set(&in, v)
			_, err := in.Normalize()
			assert.NoError(t, err, "%s debe aceptar %q", c.field, v)
		}
		for _, v := range c.bad {
			in := validInput()
			c.set(&in, v)
			_, err := in.Normalize()
			var e *apperr.Error
			if assert.ErrorAs(t, err, &e, "%s debe rechazar %q", c.field, v) {
				assert.Contains(t, e.Fields, c.field, "%s debe rechazar %q", c.field, v)
			}
		}
	}
}
