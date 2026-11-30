package pagination

import (
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/httpx"
)

func query(q string) *gin.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/x?"+q, nil)
	return c
}

func TestFromQuery(t *testing.T) {
	p, err := FromQuery(query(""))
	require.NoError(t, err)
	assert.Equal(t, Params{Page: 0, Size: DefaultSize}, p)

	p, err = FromQuery(query("page=2&size=50"))
	require.NoError(t, err)
	assert.Equal(t, 100, p.Offset())
	assert.Equal(t, 50, p.Limit())

	// Valores inválidos responden 400 con detalle por campo, no se corrigen en silencio.
	_, err = FromQuery(query("page=-1&size=101"))
	var appErr *httpx.AppError
	require.True(t, errors.As(err, &appErr))
	assert.Equal(t, 400, appErr.Status)
	assert.Contains(t, appErr.Fields, "page")
	assert.Contains(t, appErr.Fields, "size")

	_, err = FromQuery(query("size=abc"))
	assert.Error(t, err)
}

func TestNewPage(t *testing.T) {
	page := New[int](nil, Params{Page: 0, Size: 20}, 0)
	assert.NotNil(t, page.Content, `"content": [] y no null`)
	assert.Equal(t, 0, page.TotalPages)

	page = New([]int{1, 2}, Params{Page: 1, Size: 20}, 41)
	assert.Equal(t, 3, page.TotalPages)
	assert.Equal(t, 1, page.PageNumber)
	assert.Equal(t, int64(41), page.TotalElements)
}
