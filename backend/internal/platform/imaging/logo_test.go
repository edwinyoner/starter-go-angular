package imaging

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// canvas dibuja un rectángulo de "contenido" sobre un fondo.
func canvas(w, h int, bg color.Color, content image.Rectangle) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := bg
			if (image.Point{x, y}).In(content) {
				c = color.NRGBA{R: 11, G: 31, B: 58, A: 255}
			}
			img.Set(x, y, c)
		}
	}
	return img
}

func size(t *testing.T, a Avatar) (int, int) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(a.Data))
	require.NoError(t, err)
	return cfg.Width, cfg.Height
}

func TestProcessLogoTrimsTransparentMargin(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, canvas(512, 512, color.NRGBA{}, image.Rect(64, 180, 448, 332))))
	logo, err := ProcessLogo(buf.Bytes())
	require.NoError(t, err)
	assert.Equal(t, ".png", logo.Trimmed.Ext)
	w, h := size(t, logo.Trimmed)
	assert.Equal(t, 384, w)
	assert.Equal(t, 152, h)
	w, h = size(t, logo.Original)
	assert.Equal(t, 512, w, "el original conserva su margen")
	assert.Equal(t, 512, h)
}

func TestProcessLogoTrimsWhiteJPEG(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, jpeg.Encode(&buf, canvas(400, 300, color.White, image.Rect(100, 100, 300, 200)), &jpeg.Options{Quality: 90}))
	logo, err := ProcessLogo(buf.Bytes())
	require.NoError(t, err)
	w, h := size(t, logo.Trimmed)
	// La compresión JPEG difumina el borde: se admite un par de píxeles.
	assert.InDelta(t, 200, w, 4)
	assert.InDelta(t, 100, h, 4)
}

func TestProcessLogoBlankKeepsImage(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, canvas(50, 40, color.NRGBA{}, image.Rectangle{})))
	logo, err := ProcessLogo(buf.Bytes())
	require.NoError(t, err)
	w, h := size(t, logo.Trimmed)
	assert.Equal(t, 50, w)
	assert.Equal(t, 40, h)
}

func TestAvatarIsNotTrimmed(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, canvas(200, 200, color.NRGBA{}, image.Rect(50, 50, 150, 150))))
	a, err := ProcessAvatar(buf.Bytes())
	require.NoError(t, err)
	w, h := size(t, a)
	assert.Equal(t, 200, w, "la foto de perfil no se recorta")
	assert.Equal(t, 200, h)
}
