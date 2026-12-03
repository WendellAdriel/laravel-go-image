package image

import (
	"fmt"
	stdimage "image"
	"image/color"
	"math"

	"github.com/WendellAdriel/laravel-go-image/internal/geometry"
	"github.com/WendellAdriel/laravel-go-image/internal/raster"
)

// Direction is the axis [Image.Flip] mirrors an image across.
type Direction int

// The directions an image flips in.
const (
	// Horizontal swaps the image's left and right sides.
	Horizontal Direction = iota
	// Vertical swaps the image's top and bottom.
	Vertical
)

// Rotate turns the image clockwise by angle degrees, or counterclockwise for
// a negative angle. Quarter turns move pixels exactly; other angles grow the
// image to hold the turned image and fill the corners with the background
// color.
func (img *Image) Rotate(angle float64) *Image {
	if img.err != nil {
		return img
	}
	if math.IsNaN(angle) || math.IsInf(angle, 0) {
		return img.fail(fmt.Errorf("image: the angle %v isn't a number of degrees: pass a finite angle", angle))
	}

	degrees := math.Mod(angle, 360)
	if degrees < 0 {
		degrees += 360
	}
	// Exif orientations 6, 3, and 8 turn an image a quarter, a half, and
	// three quarters clockwise.
	quarterTurns := map[float64]int{90: 6, 180: 3, 270: 8}
	switch orientation, ok := quarterTurns[degrees]; {
	case degrees == 0:
		return img
	case ok:
		return img.eachFrame(func(frame *stdimage.NRGBA) *stdimage.NRGBA { return raster.Orient(frame, orientation) })
	}

	size := geometry.Rotated(img.Size(), degrees)
	if err := img.checkPixels(size); err != nil {
		return img.fail(err)
	}

	return img.eachFrame(func(frame *stdimage.NRGBA) *stdimage.NRGBA {
		return raster.Rotated(frame, degrees, size, color.NRGBA(img.background))
	})
}

// Orient turns the image upright by its Exif orientation and sets
// IFD0.Orientation to 1, so calling it again changes nothing. Decoding
// already orients images unless [Config] AutoOrientation is off.
func (img *Image) Orient() *Image {
	orientation, ok := img.exif["IFD0.Orientation"].(int)
	if img.err != nil || !ok || orientation == 1 {
		return img
	}
	img.exif["IFD0.Orientation"] = 1

	return img.eachFrame(func(frame *stdimage.NRGBA) *stdimage.NRGBA { return raster.Orient(frame, orientation) })
}

// Flip mirrors the image across direction: image.Horizontal swaps its left
// and right, and image.Vertical its top and bottom.
func (img *Image) Flip(direction Direction) *Image {
	if img.err != nil {
		return img
	}

	// Exif orientations 2 and 4 mirror an image horizontally and vertically.
	orientation := map[Direction]int{Horizontal: 2, Vertical: 4}[direction]
	if orientation == 0 {
		return img.fail(fmt.Errorf("image: %d isn't a direction: pass image.Horizontal or image.Vertical", direction))
	}

	return img.eachFrame(func(frame *stdimage.NRGBA) *stdimage.NRGBA { return raster.Orient(frame, orientation) })
}

// Grayscale turns the image's colors into shades of gray by their
// luminance, truncated as GD does.
func (img *Image) Grayscale() *Image {
	return img.mapColors(func(c color.NRGBA) color.NRGBA {
		level := raster.Channel(math.Trunc(0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)))

		return color.NRGBA{R: level, G: level, B: level, A: c.A}
	})
}

// Invert replaces the image's colors with their opposites, keeping their
// transparency.
func (img *Image) Invert() *Image {
	return img.mapColors(func(c color.NRGBA) color.NRGBA {
		return color.NRGBA{R: 255 - c.R, G: 255 - c.G, B: 255 - c.B, A: c.A}
	})
}

// Brightness lightens the image by level percent, from -100, which turns it
// black, to 100, which turns it white.
func (img *Image) Brightness(level int) *Image {
	if err := checkLevel("brightness level", level, -100, 100); err != nil {
		return img.fail(err)
	}
	shift := math.Trunc(float64(level) * 2.55)

	return img.mapChannels(func(v float64) float64 { return v + shift })
}

// Contrast raises the difference between light and dark by level percent,
// from -100, which turns the image an even gray, to 100.
func (img *Image) Contrast(level int) *Image {
	if err := checkLevel("contrast level", level, -100, 100); err != nil {
		return img.fail(err)
	}
	factor := math.Pow((100+float64(level))/100, 2)

	// Truncating, as GD does, keeps Contrast(-100) at 127 instead of 128.
	return img.mapChannels(func(v float64) float64 { return math.Trunc(((v/255-0.5)*factor + 0.5) * 255) })
}

// Gamma corrects the image's gamma: values above 1 lighten its midtones and
// values below 1 darken them.
func (img *Image) Gamma(gamma float64) *Image {
	if math.IsNaN(gamma) || math.IsInf(gamma, 0) {
		return img.fail(fmt.Errorf("image: the gamma %v isn't finite: pass a value such as 0.8 or 1.6", gamma))
	}
	if gamma <= 0 {
		return img.fail(fmt.Errorf("image: the gamma %v isn't positive: pass a value such as 0.8 or 1.6", gamma))
	}

	return img.mapChannels(func(v float64) float64 { return math.Pow(v/255, 1/gamma) * 255 })
}

// Colorize shifts the image's red, green, and blue channels by -100 to 100
// percent each.
func (img *Image) Colorize(red, green, blue int) *Image {
	for _, level := range []int{red, green, blue} {
		if err := checkLevel("colorize level", level, -100, 100); err != nil {
			return img.fail(err)
		}
	}
	shift := func(level int) float64 { return math.Round(float64(level) * 2.55) }
	r, g, b := shift(red), shift(green), shift(blue)

	return img.mapColors(func(c color.NRGBA) color.NRGBA {
		return color.NRGBA{R: raster.Channel(float64(c.R) + r), G: raster.Channel(float64(c.G) + g), B: raster.Channel(float64(c.B) + b), A: c.A}
	})
}

// Blur softens the image with a Gaussian blur applied level times, from 0
// to 100.
func (img *Image) Blur(level int) *Image {
	if err := checkLevel("blur level", level, 0, 100); err != nil {
		return img.fail(err)
	}

	if level == 0 {
		return img
	}

	return img.eachFrame(func(frame *stdimage.NRGBA) *stdimage.NRGBA { return raster.Blur(frame, level) })
}

// Sharpen sharpens the image's edges by level, from 0 to 100.
func (img *Image) Sharpen(level int) *Image {
	if err := checkLevel("sharpen level", level, 0, 100); err != nil {
		return img.fail(err)
	}

	corner := 0.0
	if level >= 10 {
		corner = float64(level) * -0.01
	}
	side := float64(level) * -0.025
	center := 1 - 4*corner - 4*side
	kernel := [3][3]float64{{corner, side, corner}, {side, center, side}, {corner, side, corner}}

	return img.eachFrame(func(frame *stdimage.NRGBA) *stdimage.NRGBA { return raster.Convolve(frame, kernel) })
}

// Pixelate replaces each size by size block of the image, from its top-left
// corner, with the block's average color.
func (img *Image) Pixelate(size int) *Image {
	if err := checkLevel("pixelate size", size, 1, math.MaxInt); err != nil {
		return img.fail(err)
	}

	return img.eachFrame(func(frame *stdimage.NRGBA) *stdimage.NRGBA { return raster.Pixelate(frame, size) })
}

// ReduceColors limits each frame to at most limit colors, from 1 to 256,
// keeping transparency. Frames with fewer colors stay as they are.
func (img *Image) ReduceColors(limit int) *Image {
	if err := checkLevel("color limit", limit, 1, 256); err != nil {
		return img.fail(err)
	}

	return img.eachFrame(func(frame *stdimage.NRGBA) *stdimage.NRGBA { return raster.ReduceColors(frame, limit) })
}

// Fill paints the whole image with a color written as [ParseColor] reads
// it, blending a translucent color over the image.
func (img *Image) Fill(value string) *Image {
	fill, err := ParseColor(value)
	if err != nil {
		return img.fail(err)
	}

	return img.mapColors(func(c color.NRGBA) color.NRGBA { return over(color.NRGBA(fill), c) })
}

// FillAt paints a color, written as [ParseColor] reads it, over the area
// around x and y that shares its pixel's color, as a paint bucket does.
func (img *Image) FillAt(value string, x, y int) *Image {
	fill, err := ParseColor(value)
	if err != nil {
		return img.fail(err)
	}
	if img.err == nil && !stdimage.Pt(x, y).In(img.Bounds()) {
		return img.fail(fmt.Errorf("image: %d,%d is outside the %dx%d image: pass a point inside it", x, y, img.Width(), img.Height()))
	}

	return img.eachFrame(func(frame *stdimage.NRGBA) *stdimage.NRGBA {
		return raster.FloodFill(frame, x, y, color.NRGBA(fill))
	})
}

// FillTransparentAreas fills the image's transparent and translucent pixels
// with its background color.
func (img *Image) FillTransparentAreas() *Image {
	return img.eachFrame(func(frame *stdimage.NRGBA) *stdimage.NRGBA {
		return raster.Flatten(frame, color.NRGBA(img.background))
	})
}

// mapColors replaces every pixel of every frame with what change returns
// for it.
func (img *Image) mapColors(change func(c color.NRGBA) color.NRGBA) *Image {
	return img.eachFrame(func(frame *stdimage.NRGBA) *stdimage.NRGBA { return raster.Map(frame, change) })
}

// mapChannels changes the red, green, and blue channels of every pixel,
// keeping its alpha.
func (img *Image) mapChannels(change func(v float64) float64) *Image {
	var table [256]uint8
	for v := range table {
		table[v] = raster.Channel(change(float64(v)))
	}

	return img.mapColors(func(c color.NRGBA) color.NRGBA {
		return color.NRGBA{R: table[c.R], G: table[c.G], B: table[c.B], A: c.A}
	})
}

// over blends top over bottom.
func over(top, bottom color.NRGBA) color.NRGBA {
	alpha := float64(top.A) / 255
	under := float64(bottom.A) / 255 * (1 - alpha)
	total := alpha + under
	if total == 0 {
		return color.NRGBA{}
	}
	blend := func(a, b uint8) uint8 { return raster.Channel((float64(a)*alpha + float64(b)*under) / total) }

	return color.NRGBA{R: blend(top.R, bottom.R), G: blend(top.G, bottom.G), B: blend(top.B, bottom.B), A: raster.Channel(total * 255)}
}

// checkLevel refuses a value outside low to high, naming it in the error,
// such as "blur level". A high of math.MaxInt means no upper bound.
func checkLevel(name string, value, low, high int) error {
	if value < low || value > high {
		if high == math.MaxInt {
			return fmt.Errorf("image: the %s %d is below %d: pass at least %d", name, value, low, low)
		}

		return fmt.Errorf("image: the %s %d is outside %d to %d: pass a value in that range", name, value, low, high)
	}

	return nil
}
