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
	// rendered holds the frames' pixels. A JPEG keeps it empty and holds
	// its coefficients in pending until the pixels are needed, so the
	// first downscale can render it at a fraction of its size.
	rendered   []Frame
	pending    *pendingJPEG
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
	return img.Size().X
}

// Height returns the image's height in pixels.
func (img *Image) Height() int {
	return img.Size().Y
}

// Size returns the image's width and height.
func (img *Image) Size() stdimage.Point {
	if img.pending != nil {
		return img.pending.size(1)
	}

	return img.rendered[0].Image.Rect.Size()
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
	return Color(img.readFrames()[0].Image.NRGBAAt(x, y))
}

// Frames returns the image's frames. Changing their pixels changes the image.
func (img *Image) Frames() []Frame {
	return img.readFrames()
}

// IsAnimated reports whether the image has more than one frame.
func (img *Image) IsAnimated() bool {
	return img.frameCount() > 1
}

// frameCount returns how many frames the image has, without rendering it.
func (img *Image) frameCount() int {
	if img.pending != nil {
		return 1
	}

	return len(img.rendered)
}

// frames returns the image's frames for a modifier to change, rendering a
// pending JPEG at its full size first.
func (img *Image) frames() []Frame {
	img.render(1)

	return img.rendered
}

// readFrames returns the image's frames without changing the image, so
// several goroutines may read one image. A pending JPEG renders once, and
// the next modifier keeps those pixels.
func (img *Image) readFrames() []Frame {
	if img.pending != nil {
		return []Frame{{Image: img.pending.full()}}
	}

	return img.rendered
}

// unrendered returns the pending JPEG, or nil once its pixels exist. Pixels
// a read rendered become the image's frames here, so modifiers keep any
// change made to them through [Image.Frames].
func (img *Image) unrendered() *pendingJPEG {
	if img.pending == nil {
		return nil
	}
	if full := img.pending.rendered.Load(); full != nil {
		img.rendered = []Frame{{Image: full}}
		img.pending = nil
	}

	return img.pending
}

// renderFor renders a pending JPEG at the smallest scale at which the area
// of size area, in full size pixels, still holds at least need pixels.
func (img *Image) renderFor(area, need stdimage.Point) {
	img.render(img.scaleFor(area, need))
}

// scaleFor returns the smallest scale, 1, 2, 4, or 8, at which the area of
// size area, in full size pixels, still holds at least need pixels, or 1
// for an image that isn't a pending JPEG.
func (img *Image) scaleFor(area, need stdimage.Point) int {
	if img.unrendered() == nil {
		return 1
	}
	scale := 8
	for scale > 1 && (need.X <= 0 || need.Y <= 0 || area.X/scale < need.X || area.Y/scale < need.Y) {
		scale /= 2
	}

	return scale
}

// render turns a pending JPEG into pixels at 1/scale of its size.
func (img *Image) render(scale int) {
	if img.unrendered() == nil {
		return
	}
	img.rendered = []Frame{{Image: img.pending.render(scale)}}
	img.pending = nil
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
	return stdimage.Rectangle{Max: img.Size()}
}

// At returns the color of the first frame's pixel at x and y.
func (img *Image) At(x, y int) color.Color {
	return img.readFrames()[0].Image.NRGBAAt(x, y)
}

// Clone returns a copy of the image that changes independently of it, with
// its frames, Exif tags, background, and error.
func (img *Image) Clone() *Image {
	clone := *img
	frames := img.rendered
	if p := img.pending; p != nil {
		if full := p.rendered.Load(); full != nil {
			frames, clone.pending = []Frame{{Image: full}}, nil
		} else {
			clone.pending = &pendingJPEG{coefficients: p.coefficients, orientation: p.orientation}
		}
	}
	clone.rendered = make([]Frame, len(frames))
	for i, frame := range frames {
		clone.rendered[i] = Frame{Image: raster.Clone(frame.Image), Delay: frame.Delay}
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
