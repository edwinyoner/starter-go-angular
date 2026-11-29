// Package imaging valida y normaliza las imágenes que suben los usuarios.
package imaging

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // registra el decodificador WebP en image.Decode

	"github.com/edwinyoner/starter-go-angular/backend/internal/platform/apperr"
)

const (
	// AvatarMaxBytes es el tamaño máximo del archivo subido.
	AvatarMaxBytes = 2 << 20 // 2 MB
	// AvatarSize es el lado máximo de la imagen guardada: suficiente para un
	// avatar nítido y mucho más liviana que una foto de celular.
	AvatarSize = 512
	// maxPixels protege contra "bombas de descompresión": un PNG de pocos KB
	// puede declarar 50000x50000 píxeles y agotar la memoria al decodificarlo.
	maxPixels = 40_000_000
)

// Avatar es la imagen ya procesada, lista para guardar.
type Avatar struct {
	Data []byte
	Ext  string // ".jpg" o ".png"
}

// ProcessAvatar valida y RE-CODIFICA la imagen.
//
// Por qué re-codificar en vez de guardar el archivo tal cual:
//   - Elimina los metadatos EXIF, que en fotos de celular suelen incluir la
//     ubicación GPS exacta de quien la tomó.
//   - Neutraliza archivos "políglotas" (una imagen que también es HTML o
//     script válido): lo que se guarda son píxeles generados por nosotros.
//   - Reduce el tamaño a AvatarSize, así el panel carga rápido.
//
// El tipo se decide por el contenido real (firma del archivo), nunca por la
// extensión ni por el Content-Type que envía el cliente, que se pueden falsear.
func ProcessAvatar(data []byte) (Avatar, error) {
	return process(data, AvatarSize, false)
}

// process valida, opcionalmente recorta el margen vacío (logos), reduce al
// lado máximo y re-codifica.
func process(data []byte, maxSide int, trim bool) (Avatar, error) {
	if len(data) == 0 {
		return Avatar{}, invalid("Selecciona una imagen")
	}
	if len(data) > AvatarMaxBytes {
		return Avatar{}, invalid("La imagen no puede superar 2 MB")
	}
	kind := http.DetectContentType(data)
	switch kind {
	case "image/jpeg", "image/png", "image/webp":
	default:
		return Avatar{}, invalid("Formato no permitido: usa JPG, PNG o WebP")
	}

	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return Avatar{}, invalid("La imagen está dañada o no se puede leer")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxPixels {
		return Avatar{}, invalid("La imagen tiene dimensiones demasiado grandes")
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return Avatar{}, invalid("La imagen está dañada o no se puede leer")
	}

	if trim {
		src = trimMargins(src)
	}
	img := fit(src, maxSide)

	// JPEG se mantiene en JPEG (fotos); PNG y WebP pasan a PNG para conservar
	// la transparencia (la librería estándar no codifica WebP).
	var buf bytes.Buffer
	if kind == "image/jpeg" {
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
			return Avatar{}, err
		}
		return Avatar{Data: buf.Bytes(), Ext: ".jpg"}, nil
	}
	if err := png.Encode(&buf, img); err != nil {
		return Avatar{}, err
	}
	return Avatar{Data: buf.Bytes(), Ext: ".png"}, nil
}

// fit reduce la imagen para que su lado mayor sea como máximo max, sin
// deformarla. Nunca la agranda. Siempre devuelve una imagen NUEVA: así lo que
// se codifica son solo píxeles, sin nada del archivo original.
func fit(src image.Image, max int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > max || h > max {
		if w >= h {
			h = h * max / w
			w = max
		} else {
			w = w * max / h
			h = max
		}
	}
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
	return dst
}

func invalid(msg string) error { return apperr.InvalidField("file", "%s", msg) }
