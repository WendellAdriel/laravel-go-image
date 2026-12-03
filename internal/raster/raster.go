// Package raster changes the pixels of NRGBA frames: converting, copying,
// filling, flattening, scaling, orienting, and finding trim bounds.
package raster

import (
	"image"
	"image/color"
	"math"

	"golang.org/x/image/draw"
)

// ToNRGBA copies source into a new NRGBA frame whose bounds start at 0, 0.
func ToNRGBA(source image.Image) *image.NRGBA {
	bounds := source.Bounds()
	target := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(target, target.Rect, source, bounds.Min, draw.Src)

	return target
}

// Clone copies source.
func Clone(source *image.NRGBA) *image.NRGBA {
	target := image.NewNRGBA(source.Rect)
	copy(target.Pix, source.Pix)

	return target
}

// Filled returns a frame of size filled with fill.
func Filled(size image.Point, fill color.NRGBA) *image.NRGBA {
	frame := image.NewNRGBA(image.Rectangle{Max: size})
	draw.Draw(frame, frame.Rect, image.NewUniform(fill), image.Point{}, draw.Src)

	return frame
}

// Flatten draws source over background for formats without transparency.
func Flatten(source *image.NRGBA, background color.NRGBA) *image.NRGBA {
	target := image.NewNRGBA(source.Rect)
	for i := 0; i < len(source.Pix); i += 4 {
		alpha := uint32(source.Pix[i+3])
		for channel, under := range []uint8{background.R, background.G, background.B} {
			over := uint32(source.Pix[i+channel])
			target.Pix[i+channel] = uint8((over*alpha + uint32(under)*(255-alpha) + 127) / 255) // #nosec G115 -- a weighted average of bytes.
		}
		target.Pix[i+3] = 255
	}

	return target
}

// Scale resamples the area of source into the area of target, replacing
// what target held there.
func Scale(target *image.NRGBA, area image.Rectangle, source *image.NRGBA, from image.Rectangle) {
	draw.CatmullRom.Scale(target, area, source, from, draw.Src, nil)
}

// Resized returns source resampled to size.
func Resized(source *image.NRGBA, from image.Rectangle, size image.Point) *image.NRGBA {
	target := image.NewNRGBA(image.Rectangle{Max: size})
	Scale(target, target.Rect, source, from)

	return target
}

// Cropped returns the area of size at origin in source, with fill where the
// area reaches outside source.
func Cropped(source *image.NRGBA, origin, size image.Point, fill color.NRGBA) *image.NRGBA {
	target := Filled(size, fill)
	draw.Draw(target, target.Rect, source, origin, draw.Src)

	return target
}

// TrimBounds returns the area of frame whose colors differ from the average
// of its corners by more than tolerance percent, or an empty rectangle when
// none do.
func TrimBounds(frame *image.NRGBA, tolerance int) image.Rectangle {
	corner := cornerColor(frame)
	limit := math.Max(float64(tolerance), 0.5) / 100 * math.Sqrt(4*255*255)
	var kept image.Rectangle
	for y := range frame.Rect.Dy() {
		for x := range frame.Rect.Dx() {
			if distance(frame.NRGBAAt(x, y), corner) > limit {
				kept = kept.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}

	return kept
}

// cornerColor averages the four corners' colors, rounding each corner's
// channels to the web-safe steps so slight noise doesn't change it.
func cornerColor(frame *image.NRGBA) color.NRGBA {
	last := frame.Rect.Size().Sub(image.Pt(1, 1))
	var sum [4]int
	for _, point := range []image.Point{{}, {X: last.X}, {Y: last.Y}, last} {
		c := frame.NRGBAAt(point.X, point.Y)
		for i, channel := range []uint8{c.R, c.G, c.B} {
			sum[i] += (int(channel) + 25) / 51 * 51
		}
		sum[3] += int(c.A)
	}

	average := func(total int) uint8 { return uint8((total + 2) / 4) } // #nosec G115 -- an average of bytes.

	return color.NRGBA{R: average(sum[0]), G: average(sum[1]), B: average(sum[2]), A: average(sum[3])}
}

// distance returns how far apart two colors are in RGBA space.
func distance(a, b color.NRGBA) float64 {
	var total float64
	for _, d := range []int{int(a.R) - int(b.R), int(a.G) - int(b.G), int(a.B) - int(b.B), int(a.A) - int(b.A)} {
		total += float64(d * d)
	}

	return math.Sqrt(total)
}
