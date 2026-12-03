package raster

import (
	"bytes"
	"image"
	"image/color"
	"runtime"
	"testing"
)

// TestParallelBandsMatchOneBand runs each parallel operation on an image
// large enough to split into bands and checks it matches one band.
func TestParallelBandsMatchOneBand(t *testing.T) {
	source := image.NewNRGBA(image.Rect(0, 0, 401, 299))
	for i := range source.Pix {
		source.Pix[i] = uint8(i*7 + i/1203)
	}
	paletted := image.NewPaletted(source.Rect, make(color.Palette, 300))
	for i := range paletted.Palette {
		paletted.Palette[i] = color.NRGBA{R: uint8(i), G: uint8(i * 3), B: 9, A: 200}
	}
	for i := range paletted.Pix {
		paletted.Pix[i] = uint8(i)
	}
	operations := map[string]func() *image.NRGBA{
		"resize":   func() *image.NRGBA { return Resized(source, source.Rect, image.Pt(173, 411)) },
		"blur":     func() *image.NRGBA { return Blur(source, 3) },
		"convolve": func() *image.NRGBA { return Convolve(source, [3][3]float64{{0, -1, 0}, {-1, 5, -1}, {0, -1, 0}}) },
		"rotate":   func() *image.NRGBA { return Rotated(source, 33, image.Pt(500, 450), color.NRGBA{}) },
		"map": func() *image.NRGBA {
			return Map(source, func(c color.NRGBA) color.NRGBA { return color.NRGBA{R: c.B, G: c.R, B: c.G, A: c.A} })
		},
		"paletted": func() *image.NRGBA { return ToNRGBA(paletted) },
	}
	for name, operation := range operations {
		previous := runtime.GOMAXPROCS(4)
		parallel := operation()
		runtime.GOMAXPROCS(1)
		single := operation()
		runtime.GOMAXPROCS(previous)
		if !bytes.Equal(parallel.Pix, single.Pix) {
			t.Errorf("%s: parallel bands differ from one band", name)
		}
	}
}
