package ratelimit

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestFailures(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	f := NewFailures(3, 15*time.Minute)
	f.now = func() time.Time { return now }

	for range 3 {
		blocked, _ := f.Blocked("a@x.com")
		assert.False(t, blocked)
		f.Fail("a@x.com")
	}
	blocked, retry := f.Blocked("a@x.com")
	assert.True(t, blocked, "tras 3 fallos se bloquea")
	assert.Equal(t, 15*time.Minute, retry)

	other, _ := f.Blocked("b@x.com")
	assert.False(t, other, "otras cuentas no se afectan")

	now = now.Add(15 * time.Minute)
	blocked, _ = f.Blocked("a@x.com")
	assert.False(t, blocked, "al vencer la ventana se libera")

	f.Fail("a@x.com")
	f.Fail("a@x.com")
	f.Reset("a@x.com")
	f.Fail("a@x.com")
	f.Fail("a@x.com")
	blocked, _ = f.Blocked("a@x.com")
	assert.False(t, blocked, "un acierto borra el contador")
}
