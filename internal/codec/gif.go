// Package codec holds the format work the image package builds on: sniffing
// formats by their leading bytes and turning GIF frames into full frames and
// back.
package codec

import (
	"image"
	"image/color"
	"image/color/palette"
	"image/draw"
	"image/gif"

	"github.com/WendellAdriel/laravel-go-image/internal/raster"
)

// Composite draws the first count frames of decoded over what the previous
// frames left, as a browser plays the animation, and returns each result.
func Composite(decoded *gif.GIF, count int) []*image.NRGBA {
	canvas := image.NewNRGBA(image.Rect(0, 0, decoded.Config.Width, decoded.Config.Height))
	frames := make([]*image.NRGBA, 0, count)
	for i, paletted := range decoded.Image[:count] {
		var previous *image.NRGBA
		disposal := disposalOf(decoded, i)
		if disposal == gif.DisposalPrevious {
			previous = raster.Clone(canvas)
		}

		draw.Draw(canvas, paletted.Rect, paletted, paletted.Rect.Min, draw.Over)
		frames = append(frames, raster.Clone(canvas))

		switch disposal {
		case gif.DisposalBackground:
			draw.Draw(canvas, paletted.Rect, image.Transparent, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			canvas = previous
		}
	}

	return frames
}

func disposalOf(decoded *gif.GIF, i int) byte {
	if i < len(decoded.Disposal) {
		return decoded.Disposal[i]
	}

	return gif.DisposalNone
}

// webSafe is the web-safe palette after a transparent entry.
var webSafe = append(color.Palette{color.Transparent}, palette.WebSafe...)

// Paletted quantizes frame to the web-safe palette, keeping pixels that are
// mostly transparent transparent. The palette is a 6x6x6 cube, so a color's
// index is its rounded position.
func Paletted(frame *image.NRGBA) *image.Paletted {
	paletted := image.NewPaletted(frame.Rect, webSafe)
	for y := range frame.Rect.Dy() {
		for x := range frame.Rect.Dx() {
			c := frame.NRGBAAt(x, y)
			if c.A < 128 {
				continue
			}
			index := 1 + (int(c.R)+25)/51*36 + (int(c.G)+25)/51*6 + (int(c.B)+25)/51
			paletted.SetColorIndex(x, y, uint8(index)) // #nosec G115 -- the palette has 217 colors.
		}
	}

	return paletted
}
