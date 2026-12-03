// Package image reads, modifies, encodes, and serves images in Laravel for Go
// applications. It brings Intervention Image to Laravel for Go in pure Go.
package image

import (
	stdimage "image"
	"image/color"
	"maps"
	"time"

	"github.com/WendellAdriel/laravel-go-image/internal/raster"
)

// Image is an image with one frame, or several for an animation. Its
// modifiers change it in place and return it so calls chain, and the first
// error a modifier meets is kept and returned by [Image.Err]. An Image
// implements the standard library's image.Image with its first frame. Get
// images from a [Manager]; the zero Image has no pixels and isn't usable.
type Image struct {
	frames     []Frame
	loops      int
	origin     Origin
	exif       map[string]any
	background Color
	err        error
}

// Frame is one frame of an image and how long an animation shows it.
type Frame struct {
	Image *stdimage.NRGBA
	Delay time.Duration
}

// Origin describes where an image was decoded from.
type Origin struct {
	// Format is the format the image was decoded from, or "" for an image
	// created in code.
	Format Format
	// Path is the file the image was opened from, or "" for other sources.
	Path string
}

// Err returns the first error a modifier met, or nil.
func (img *Image) Err() error {
	return img.err
}

// Width returns the image's width in pixels.
func (img *Image) Width() int {
	return img.frames[0].Image.Rect.Dx()
}

// Height returns the image's height in pixels.
func (img *Image) Height() int {
	return img.frames[0].Image.Rect.Dy()
}

// Size returns the image's width and height.
func (img *Image) Size() stdimage.Point {
	return stdimage.Pt(img.Width(), img.Height())
}

// Origin returns where the image was decoded from.
func (img *Image) Origin() Origin {
	return img.origin
}

// Exif returns the image's Exif tags keyed by section and name, such as
// IFD0.Orientation or EXIF.DateTimeOriginal. Numbers are ints, and text and
// fractions are strings.
func (img *Image) Exif() map[string]any {
	return img.exif
}

// ColorAt returns the color of the first frame's pixel at x and y, or
// transparent outside the image.
func (img *Image) ColorAt(x, y int) Color {
	return Color(img.frames[0].Image.NRGBAAt(x, y))
}

// Frames returns the image's frames. Changing their pixels changes the image.
func (img *Image) Frames() []Frame {
	return img.frames
}

// IsAnimated reports whether the image has more than one frame.
func (img *Image) IsAnimated() bool {
	return len(img.frames) > 1
}

// Loops returns how often an animation repeats, as image/gif's LoopCount
// does: 0 repeats forever and -1 plays it once.
func (img *Image) Loops() int {
	return img.loops
}

// Background returns the color that fills new areas and replaces
// transparency in formats without it.
func (img *Image) Background() Color {
	return img.background
}

// SetBackground changes the image's background color, written as
// [ParseColor] reads it.
func (img *Image) SetBackground(value string) *Image {
	c, err := ParseColor(value)
	if err != nil {
		return img.fail(err)
	}
	img.background = c

	return img
}

// ColorModel returns the color model of the image's pixels.
func (img *Image) ColorModel() color.Model {
	return color.NRGBAModel
}

// Bounds returns the image's first frame's bounds.
func (img *Image) Bounds() stdimage.Rectangle {
	return img.frames[0].Image.Rect
}

// At returns the color of the first frame's pixel at x and y.
func (img *Image) At(x, y int) color.Color {
	return img.frames[0].Image.NRGBAAt(x, y)
}

// Clone returns a copy of the image that changes independently of it, with
// its frames, Exif tags, background, and error.
func (img *Image) Clone() *Image {
	clone := *img
	clone.frames = make([]Frame, len(img.frames))
	for i, frame := range img.frames {
		clone.frames[i] = Frame{Image: raster.Clone(frame.Image), Delay: frame.Delay}
	}
	clone.exif = maps.Clone(img.exif)

	return &clone
}

// fail keeps err unless the image already failed, and returns the image.
func (img *Image) fail(err error) *Image {
	if img.err == nil {
		img.err = err
	}

	return img
}
