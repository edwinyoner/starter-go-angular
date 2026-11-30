package imaging

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/apperr/apperrtest"
)

func pngOf(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		img.Set(x, 0, color.RGBA{R: uint8(x), A: 255})
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

// jpegWithEXIF inserta un segmento APP1 "Exif" (como el de una foto de
// celular, que puede llevar la ubicación GPS) justo después del inicio.
func jpegWithEXIF(w, h int) []byte {
	var b bytes.Buffer
	_ = jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h)), nil)
	raw := b.Bytes()
	payload := append([]byte("Exif\x00\x00"), []byte("GPS-LATITUD-SECRETA")...)
	seg := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(seg[2:], uint16(len(payload)+2))
	seg = append(seg, payload...)
	return append(append(append([]byte{}, raw[:2]...), seg...), raw[2:]...)
}

// pngHeaderOnly declara dimensiones enormes con casi ningún dato: una
// "bomba de descompresión".
func pngHeaderOnly(w, h uint32) []byte {
	chunk := func(typ string, data []byte) []byte {
		out := make([]byte, 4)
		binary.BigEndian.PutUint32(out, uint32(len(data)))
		out = append(out, typ...)
		out = append(out, data...)
		crc := make([]byte, 4)
		binary.BigEndian.PutUint32(crc, crc32.ChecksumIEEE(append([]byte(typ), data...)))
		return append(out, crc...)
	}
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], w)
	binary.BigEndian.PutUint32(ihdr[4:], h)
	ihdr[8], ihdr[9] = 8, 2
	out := []byte("\x89PNG\r\n\x1a\n")
	out = append(out, chunk("IHDR", ihdr)...)
	out = append(out, chunk("IDAT", []byte{0x78, 0x9c, 0x03, 0x00, 0x00, 0x00, 0x00, 0x01})...)
	return append(out, chunk("IEND", nil)...)
}

func dims(t *testing.T, data []byte) (int, int) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	require.NoError(t, err)
	return cfg.Width, cfg.Height
}

func TestProcessAvatar(t *testing.T) {
	t.Run("PNG grande se reduce sin deformar", func(t *testing.T) {
		a, err := ProcessAvatar(pngOf(1200, 800))
		require.NoError(t, err)
		assert.Equal(t, ".png", a.Ext)
		w, h := dims(t, a.Data)
		assert.Equal(t, [2]int{512, 341}, [2]int{w, h})
	})
	t.Run("vertical", func(t *testing.T) {
		a, err := ProcessAvatar(pngOf(300, 900))
		require.NoError(t, err)
		w, h := dims(t, a.Data)
		assert.Equal(t, [2]int{170, 512}, [2]int{w, h})
	})
	t.Run("pequeña no se agranda", func(t *testing.T) {
		a, err := ProcessAvatar(pngOf(100, 50))
		require.NoError(t, err)
		w, h := dims(t, a.Data)
		assert.Equal(t, [2]int{100, 50}, [2]int{w, h})
	})
	t.Run("JPEG pierde el EXIF", func(t *testing.T) {
		in := jpegWithEXIF(64, 64)
		require.Contains(t, string(in), "GPS-LATITUD-SECRETA")
		a, err := ProcessAvatar(in)
		require.NoError(t, err)
		assert.Equal(t, ".jpg", a.Ext)
		assert.NotContains(t, string(a.Data), "Exif")
		assert.NotContains(t, string(a.Data), "GPS-LATITUD-SECRETA")
	})
	t.Run("HTML con extensión de imagen", func(t *testing.T) {
		_, err := ProcessAvatar([]byte("<html><script>alert(1)</script></html>"))
		apperrtest.Field(t, err, "file")
	})
	t.Run("bomba de descompresión", func(t *testing.T) {
		_, err := ProcessAvatar(pngHeaderOnly(50000, 50000))
		apperrtest.Field(t, err, "file")
	})
	t.Run("PNG dañado", func(t *testing.T) {
		data := pngOf(50, 50)
		_, err := ProcessAvatar(data[:len(data)/2])
		apperrtest.Field(t, err, "file")
	})
	t.Run("vacío y demasiado grande", func(t *testing.T) {
		_, err := ProcessAvatar(nil)
		apperrtest.Field(t, err, "file")
		_, err = ProcessAvatar(append(pngOf(10, 10), make([]byte, AvatarMaxBytes)...))
		apperrtest.Field(t, err, "file")
	})
}
