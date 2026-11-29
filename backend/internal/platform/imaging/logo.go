package imaging

import (
	"image"
	"image/color"
)

// LogoSize es el lado mayor del logo guardado. Más que el avatar porque los
// logos suelen ser anchos (texto) y se muestran grandes en el login.
const LogoSize = 800

// ProcessLogo aplica las mismas validaciones que ProcessAvatar y además
// RECORTA el margen vacío alrededor del logo.
//
// Por qué: muchos logos vienen en un cuadrado con mucho margen (transparente
// o blanco) y el texto en una franja del medio. Mostrado en una caja de alto
// fijo (login, menú lateral, correos), el logo quedaría diminuto. Recortado,
// ocupa todo el espacio que el panel le da.
func ProcessLogo(data []byte) (Avatar, error) {
	return process(data, LogoSize, true)
}

// trimMargins recorta los bordes que son "fondo":
//   - transparentes, si la imagen tiene transparencia en las esquinas;
//   - si no, del mismo color que la esquina superior izquierda (p. ej. un
//     JPG con fondo blanco), con una pequeña tolerancia por la compresión.
//
// Si la imagen es toda fondo, se devuelve tal cual.
func trimMargins(src image.Image) image.Image {
	b := src.Bounds()
	if b.Empty() {
		return src
	}
	bg := color.NRGBAModel.Convert(src.At(b.Min.X, b.Min.Y)).(color.NRGBA)
	transparent := bg.A < 16
	isBackground := func(c color.Color) bool {
		p := color.NRGBAModel.Convert(c).(color.NRGBA)
		if transparent {
			return p.A < 16
		}
		return p.A >= 240 && near(p.R, bg.R) && near(p.G, bg.G) && near(p.B, bg.B)
	}

	minX, minY, maxX, maxY := b.Max.X, b.Max.Y, b.Min.X-1, b.Min.Y-1
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if isBackground(src.At(x, y)) {
				continue
			}
			minX, maxX = min(minX, x), max(maxX, x)
			minY, maxY = min(minY, y), max(maxY, y)
		}
	}
	if maxX < minX || maxY < minY {
		return src // toda la imagen es fondo
	}
	crop := image.Rect(minX, minY, maxX+1, maxY+1)
	if crop == b {
		return src
	}
	dst := image.NewNRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
	for y := 0; y < crop.Dy(); y++ {
		for x := 0; x < crop.Dx(); x++ {
			dst.Set(x, y, src.At(crop.Min.X+x, crop.Min.Y+y))
		}
	}
	return dst
}

func near(a, b uint8) bool {
	d := int(a) - int(b)
	return d > -24 && d < 24
}
