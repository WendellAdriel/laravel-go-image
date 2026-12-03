package image

import (
	"fmt"
	stdimage "image"
	"image/color"
	"math"

	"golang.org/x/image/draw"
)

// Resize changes the image's size to width and height, stretching it. A
// width or height of 0 keeps that side as it is.
func (img *Image) Resize(width, height int) *Image {
	if img.err != nil {
		return img
	}
	if err := checkOptional(width, height); err != nil {
		return img.fail(err)
	}

	return img.scaleTo(resized(img.Size(), width, height))
}

// ResizeDown changes the image's size like [Image.Resize], but never makes
// a side larger than it is.
func (img *Image) ResizeDown(width, height int) *Image {
	if img.err != nil {
		return img
	}
	if err := checkOptional(width, height); err != nil {
		return img.fail(err)
	}

	return img.scaleTo(capped(resized(img.Size(), width, height), img.Size()))
}

// Scale changes the image's size and keeps its aspect ratio. Given one side
// and 0 for the other, it scales to that side; given both, it scales to fit
// within width and height.
func (img *Image) Scale(width, height int) *Image {
	if img.err != nil {
		return img
	}
	if err := checkOptional(width, height); err != nil {
		return img.fail(err)
	}

	return img.scaleTo(scaled(img.Size(), width, height))
}

// ScaleDown scales the image like [Image.Scale], but never makes it larger
// than it is.
func (img *Image) ScaleDown(width, height int) *Image {
	if img.err != nil {
		return img
	}
	if err := checkOptional(width, height); err != nil {
		return img.fail(err)
	}

	return img.scaleTo(capped(scaled(img.Size(), width, height), img.Size()))
}

// Cover crops the largest area with the aspect ratio of width and height
// at position, and scales it to exactly width and height.
func (img *Image) Cover(width, height int, position Position) *Image {
	return img.cover(width, height, position, false)
}

// CoverDown crops like [Image.Cover], but never makes the cropped area
// larger than it is.
func (img *Image) CoverDown(width, height int, position Position) *Image {
	return img.cover(width, height, position, true)
}

func (img *Image) cover(width, height int, position Position, down bool) *Image {
	if img.err != nil {
		return img
	}
	if err := checkRequired(width, height); err != nil {
		return img.fail(err)
	}

	target := stdimage.Pt(width, height)
	crop := contained(target, img.Size())
	area := stdimage.Rectangle{Min: originOf(position, img.Size(), crop)}
	area.Max = area.Min.Add(crop)
	if down {
		target = capped(target, crop)
	}

	return img.eachFrame(func(frame *stdimage.NRGBA) *stdimage.NRGBA {
		modified := stdimage.NewNRGBA(stdimage.Rectangle{Max: target})
		draw.CatmullRom.Scale(modified, modified.Rect, frame, area, draw.Src, nil)

		return modified
	})
}

// Contain scales the image to fit within width and height, and places it at
// position on a canvas of exactly width and height filled with the image's
// background color.
func (img *Image) Contain(width, height int, position Position) *Image {
	return img.contain(width, height, position, false)
}

// ContainDown places the image like [Image.Contain], but never makes it
// larger than it is.
func (img *Image) ContainDown(width, height int, position Position) *Image {
	return img.contain(width, height, position, true)
}

func (img *Image) contain(width, height int, position Position, down bool) *Image {
	if img.err != nil {
		return img
	}
	if err := checkRequired(width, height); err != nil {
		return img.fail(err)
	}

	canvas := stdimage.Pt(width, height)
	inner := contained(img.Size(), canvas)
	if down {
		inner = capped(inner, img.Size())
	}
	area := stdimage.Rectangle{Min: originOf(position, canvas, inner)}
	area.Max = area.Min.Add(inner)

	return img.eachFrame(func(frame *stdimage.NRGBA) *stdimage.NRGBA {
		modified := img.filled(canvas)
		draw.CatmullRom.Scale(modified, area, frame, frame.Rect, draw.Src, nil)

		return modified
	})
}

// Crop cuts an area of width and height out of the image at position, such
// as image.TopLeft.Offset(10, 20). Parts of the area outside the image get
// the image's background color.
func (img *Image) Crop(width, height int, position Position) *Image {
	if img.err != nil {
		return img
	}
	if err := checkRequired(width, height); err != nil {
		return img.fail(err)
	}

	return img.crop(stdimage.Pt(width, height), position)
}

// ResizeCanvas changes the image's size to width and height without scaling
// it, placing it at position. New areas get the image's background color. A
// width or height of 0 keeps that side as it is.
func (img *Image) ResizeCanvas(width, height int, position Position) *Image {
	if img.err != nil {
		return img
	}
	if err := checkOptional(width, height); err != nil {
		return img.fail(err)
	}

	return img.crop(resized(img.Size(), width, height), position)
}

// ResizeCanvasRelative grows the image's canvas by width and height, or
// shrinks it for negative values, placing the image at position. New areas
// get the image's background color.
func (img *Image) ResizeCanvasRelative(width, height int, position Position) *Image {
	if img.err != nil {
		return img
	}
	size := img.Size().Add(stdimage.Pt(width, height))
	if size.X < 1 || size.Y < 1 {
		return img.fail(fmt.Errorf("image: growing %dx%d by %dx%d leaves no pixels: shrink the canvas by less than its size", img.Width(), img.Height(), width, height))
	}

	return img.crop(size, position)
}

// Trim removes the borders that match the average color of the image's
// corners. Tolerance is how far, in percent, a color may differ from the
// corners' color and still be trimmed. Animations can't be trimmed.
func (img *Image) Trim(tolerance int) *Image {
	if img.err != nil {
		return img
	}
	if tolerance < 0 || tolerance > 100 {
		return img.fail(fmt.Errorf("image: the trim tolerance %d is outside 0 to 100: pass a percentage", tolerance))
	}
	if img.IsAnimated() {
		return img.fail(fmt.Errorf("%w: trimming an animation: trim a single frame image instead", ErrNotSupported))
	}

	frame := img.frames[0].Image
	corner := cornerColor(frame)
	limit := math.Max(float64(tolerance), 0.5) / 100 * math.Sqrt(4*255*255)
	var kept stdimage.Rectangle
	for y := range frame.Rect.Dy() {
		for x := range frame.Rect.Dx() {
			if distance(frame.NRGBAAt(x, y), corner) > limit {
				kept = kept.Union(stdimage.Rect(x, y, x+1, y+1))
			}
		}
	}
	if kept.Empty() {
		img.frames[0].Image = stdimage.NewNRGBA(stdimage.Rect(0, 0, 1, 1))

		return img
	}

	return img.crop(kept.Size(), TopLeft.Offset(kept.Min.X, kept.Min.Y))
}

// crop cuts an area of size out of every frame at position, filling the
// parts outside the image with the background color.
func (img *Image) crop(size stdimage.Point, position Position) *Image {
	origin := originOf(position, img.Size(), size)

	return img.eachFrame(func(frame *stdimage.NRGBA) *stdimage.NRGBA {
		modified := img.filled(size)
		draw.Draw(modified, modified.Rect, frame, origin, draw.Src)

		return modified
	})
}

// scaleTo scales every frame to size.
func (img *Image) scaleTo(size stdimage.Point) *Image {
	if size == img.Size() {
		return img
	}

	return img.eachFrame(func(frame *stdimage.NRGBA) *stdimage.NRGBA {
		modified := stdimage.NewNRGBA(stdimage.Rectangle{Max: size})
		draw.CatmullRom.Scale(modified, modified.Rect, frame, frame.Rect, draw.Src, nil)

		return modified
	})
}

// eachFrame replaces every frame with what modify returns for it.
func (img *Image) eachFrame(modify func(frame *stdimage.NRGBA) *stdimage.NRGBA) *Image {
	for i := range img.frames {
		img.frames[i].Image = modify(img.frames[i].Image)
	}

	return img
}

// filled returns a frame of size filled with the background color.
func (img *Image) filled(size stdimage.Point) *stdimage.NRGBA {
	frame := stdimage.NewNRGBA(stdimage.Rectangle{Max: size})
	draw.Draw(frame, frame.Rect, stdimage.NewUniform(color.NRGBA(img.background)), stdimage.Point{}, draw.Src)

	return frame
}

func originOf(position Position, outer, inner stdimage.Point) stdimage.Point {
	if position == nil {
		position = Center
	}

	return position.origin(outer, inner)
}

func checkOptional(width, height int) error {
	if width < 0 || height < 0 {
		return fmt.Errorf("image: the size %dx%d is negative: pass sizes of at least 1, or 0 to keep a side", width, height)
	}

	return nil
}

func checkRequired(width, height int) error {
	if width < 1 || height < 1 {
		return fmt.Errorf("image: the size %dx%d has no pixels: pass a width and height of at least 1", width, height)
	}

	return nil
}

// resized returns size with the sides that aren't 0 replaced.
func resized(size stdimage.Point, width, height int) stdimage.Point {
	if width > 0 {
		size.X = width
	}
	if height > 0 {
		size.Y = height
	}

	return size
}

// scaled returns size scaled to width, to height, or to fit within both,
// keeping its aspect ratio.
func scaled(size stdimage.Point, width, height int) stdimage.Point {
	switch {
	case width > 0 && height > 0:
		return stdimage.Pt(min(proportionalWidth(size, height), width), min(proportionalHeight(size, width), height))
	case width > 0:
		return stdimage.Pt(width, proportionalHeight(size, width))
	case height > 0:
		return stdimage.Pt(proportionalWidth(size, height), height)
	default:
		return size
	}
}

// contained returns the largest size with size's aspect ratio that fits
// within bounds.
func contained(size, bounds stdimage.Point) stdimage.Point {
	result := stdimage.Pt(bounds.X, proportionalHeight(size, bounds.X))
	if result.Y > bounds.Y {
		result = stdimage.Pt(proportionalWidth(size, bounds.Y), bounds.Y)
	}

	return result
}

// capped returns size with each side no larger than limit's.
func capped(size, limit stdimage.Point) stdimage.Point {
	return stdimage.Pt(min(size.X, limit.X), min(size.Y, limit.Y))
}

func proportionalWidth(size stdimage.Point, height int) int {
	return max(1, int(math.Round(float64(height)*float64(size.X)/float64(size.Y))))
}

func proportionalHeight(size stdimage.Point, width int) int {
	return max(1, int(math.Round(float64(width)*float64(size.Y)/float64(size.X))))
}

// cornerColor averages the four corners' colors, rounding each corner's
// channels to the web-safe steps so slight noise doesn't change it.
func cornerColor(frame *stdimage.NRGBA) color.NRGBA {
	last := frame.Rect.Size().Sub(stdimage.Pt(1, 1))
	var sum [4]int
	for _, point := range []stdimage.Point{{}, {X: last.X}, {Y: last.Y}, last} {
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
