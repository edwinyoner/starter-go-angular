package database

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSearchTerms(t *testing.T) {
	assert.Equal(t, []string{"%ana%", "%perez%"}, SearchTerms("  Ana   PÉREZ "))
	assert.Equal(t, []string{"%nunez%"}, SearchTerms("Núñez"))
	// Los comodines de LIKE que escribe el usuario se buscan literalmente.
	assert.Equal(t, []string{`%50\%%`, `%a\_b%`, `%c\\d%`}, SearchTerms(`50% a_b c\d`))
	assert.Empty(t, SearchTerms("   "))
}
