package audit

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestChangesSet(t *testing.T) {
	phone := "987654321"
	other := "912345678"
	c := Changes{}.
		Set("same", "a", "a").
		Set("name", "Ana", "Eva").
		Set("phone_same", &phone, &phone).
		Set("phone", &phone, &other).
		Set("phone_removed", &phone, (*string)(nil)).
		Set("roles_same", []string{"ADMIN"}, []string{"ADMIN"}).
		Set("roles", []string{"ADMIN"}, []string{"ADMIN", "CAJA"}).
		Set("created", nil, "x")

	assert.NotContains(t, c, "same", "lo que no cambió no se registra")
	assert.NotContains(t, c, "phone_same", "los punteros se comparan por valor")
	assert.NotContains(t, c, "roles_same")
	assert.Equal(t, [2]any{"Ana", "Eva"}, c["name"])
	assert.Equal(t, [2]any{"987654321", "912345678"}, c["phone"])
	assert.Equal(t, [2]any{"987654321", nil}, c["phone_removed"])
	assert.Equal(t, [2]any{[]string{"ADMIN"}, []string{"ADMIN", "CAJA"}}, c["roles"])
	assert.Equal(t, [2]any{nil, "x"}, c["created"])
}

func TestMetaInContext(t *testing.T) {
	ctx := WithClient(context.Background(), "10.0.0.1", "Chrome")
	ctx = WithActor(ctx, 7, "ana@test.local", "ADMIN")
	m := from(ctx)
	assert.Equal(t, int64(7), *m.actorID)
	assert.Equal(t, "ana@test.local", m.actorEmail)
	assert.Equal(t, "ADMIN", m.activeRole)
	assert.Equal(t, "10.0.0.1", m.ip, "el actor no borra la IP")
	assert.Equal(t, "Chrome", m.userAgent)
	assert.Nil(t, from(context.Background()).actorID, "sin actor = sistema")
}

func TestOptionalTruncates(t *testing.T) {
	assert.Nil(t, optional("", 10))
	assert.Equal(t, "ñandú", *optional("ñandúes", 5), "corta por caracteres, no por bytes")
}
