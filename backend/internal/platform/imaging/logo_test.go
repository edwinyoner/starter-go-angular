package imaging

import (
	"bytes"
	"image"
	"image/color"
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

func TestProcessLogoKeepsOriginal(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, canvas(512, 512, color.NRGBA{}, image.Rect(64, 180, 448, 332))))
	logo, err := ProcessLogo(buf.Bytes())
	require.NoError(t, err)
	assert.Equal(t, ".png", logo.Ext, "PNG conserva la transparencia")
	w, h := size(t, logo)
	assert.Equal(t, 512, w, "el logo conserva su margen: no se recorta")
	assert.Equal(t, 512, h)
}

func TestProcessLogoReducesToLogoSize(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, canvas(1600, 400, color.White, image.Rect(0, 0, 10, 10))))
	logo, err := ProcessLogo(buf.Bytes())
	require.NoError(t, err)
	w, h := size(t, logo)
	assert.Equal(t, LogoSize, w)
	assert.Equal(t, 200, h, "sin deformarse")
}
