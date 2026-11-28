package database

import "strings"

// SearchTerms prepara el texto de búsqueda de una lista: lo pasa a minúsculas,
// le quita tildes (igual que la función SQL search_normalize), lo separa en
// palabras y escapa los comodines de LIKE.
//
// Cada palabra debe aparecer en el registro (búsqueda "todas las palabras",
// como en auth-service): "ana perez" encuentra "Ana María Pérez".
//
// Por qué escapar % y _: si el usuario escribe "50%", sin escapar el % se
// interpretaría como comodín y devolvería resultados inesperados.
func SearchTerms(raw string) []string {
	normalized := accentReplacer.Replace(strings.ToLower(strings.TrimSpace(raw)))
	words := strings.Fields(normalized)
	for i, w := range words {
		words[i] = "%" + likeEscaper.Replace(w) + "%"
	}
	return words
}

var accentReplacer = strings.NewReplacer(
	"á", "a", "à", "a", "ä", "a", "â", "a", "ã", "a",
	"é", "e", "è", "e", "ë", "e", "ê", "e",
	"í", "i", "ì", "i", "ï", "i", "î", "i",
	"ó", "o", "ò", "o", "ö", "o", "ô", "o", "õ", "o",
	"ú", "u", "ù", "u", "ü", "u", "û", "u",
	"ñ", "n", "ç", "c",
)

var likeEscaper = strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`)
