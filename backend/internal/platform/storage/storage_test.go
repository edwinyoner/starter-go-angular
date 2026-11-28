package storage

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLocal(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	l, err := NewLocal(dir, "http://api.test/")
	require.NoError(t, err)

	require.NoError(t, l.Put(ctx, "avatars/1-ab.png", []byte("datos")))
	got, err := os.ReadFile(filepath.Join(dir, "avatars", "1-ab.png"))
	require.NoError(t, err)
	assert.Equal(t, "datos", string(got))
	assert.Equal(t, "http://api.test/uploads/avatars/1-ab.png", l.URL("avatars/1-ab.png"))

	// Reemplazar no deja temporales.
	require.NoError(t, l.Put(ctx, "avatars/1-ab.png", []byte("nuevo")))
	entries, _ := os.ReadDir(filepath.Join(dir, "avatars"))
	assert.Len(t, entries, 1)

	require.NoError(t, l.Delete(ctx, "avatars/1-ab.png"))
	assert.NoError(t, l.Delete(ctx, "avatars/1-ab.png"), "borrar lo que no existe no es error")

	// Ninguna clave puede salir de la carpeta.
	for _, bad := range []string{"../fuera.txt", "avatars/../../fuera.txt", "/etc/passwd", "a//b", "a\\b", "", "./x"} {
		assert.Error(t, l.Put(ctx, bad, []byte("x")), bad)
		assert.Error(t, l.Delete(ctx, bad), bad)
	}
	_, err = os.Stat(filepath.Join(filepath.Dir(dir), "fuera.txt"))
	assert.True(t, os.IsNotExist(err))
}

func TestIsKey(t *testing.T) {
	assert.True(t, IsKey("avatars/1.png"))
	assert.False(t, IsKey("https://cdn.test/a.png"), "una URL externa antigua no se borra del disco")
	assert.False(t, IsKey(""))
}
