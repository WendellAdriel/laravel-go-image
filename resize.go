package image

import (
	"fmt"
	stdimage "image"
	"image/color"

	"github.com/WendellAdriel/laravel-go-image/internal/geometry"
	"github.com/WendellAdriel/laravel-go-image/internal/raster"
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

	return img.scaleTo(geometry.Resized(img.Size(), width, height))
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

	return img.scaleTo(geometry.Capped(geometry.Resized(img.Size(), width, height), img.Size()))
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

	return img.scaleTo(geometry.Scaled(img.Size(), width, height))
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

	return img.scaleTo(geometry.Capped(geometry.Scaled(img.Size(), width, height), img.Size()))
}

// Cover crops the largest area with the aspect ratio of width and height
// at position, and scales it to exactly width and height. An offset slides
// the area, but never past the image's edges.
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
	scale := 1
	if _, plain := position.(Alignment); plain || position == nil {
		// Offsets are in full size pixels, so only a plain alignment may
		// crop from a JPEG rendered smaller.
		need := target
		if down {
			need = geometry.Capped(target, geometry.Contained(target, img.Size()))
		}
		scale = img.scaleFor(geometry.Contained(target, img.Size()), need)
	}
	crop := geometry.Contained(target, img.Size())
	origin := originOf(position, img.Size(), crop)
	limit := img.Size().Sub(crop)
	area := stdimage.Rectangle{Min: stdimage.Pt(min(max(origin.X, 0), limit.X), min(max(origin.Y, 0), limit.Y))}
	area.Max = area.Min.Add(crop)
	if down {
		target = geometry.Capped(target, crop)
	}
	if err := img.checkPixels(target); err != nil {
		return img.fail(err)
	}
	if scale > 1 {
		// Find the same area in the image rendered at 1/scale.
		bounds := stdimage.Rectangle{Max: img.pending.size(scale)}
		area = stdimage.Rect(
			(area.Min.X+scale/2)/scale, (area.Min.Y+scale/2)/scale,
			(area.Max.X+scale/2)/scale, (area.Max.Y+scale/2)/scale,
		).Intersect(bounds)
	}
	if p := img.unrendered(); p != nil && p.orientation <= 1 {
		// Render only the area the cover keeps.
		img.rendered = []Frame{{Image: p.coefficients.Render(scale, area)}}
		img.pending = nil
		area = img.rendered[0].Image.Rect
	}
	img.render(scale)

	return img.eachFrame(func(frame *stdimage.NRGBA) *stdimage.NRGBA {
		return raster.Resized(frame, area, target)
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
	if err := img.checkPixels(canvas); err != nil {
		return img.fail(err)
	}
	inner := geometry.Contained(img.Size(), canvas)
	if down {
		inner = geometry.Capped(inner, img.Size())
	}
	// The placement comes from the full size, so rendering smaller
	// doesn't move or resize the image on the canvas.
	img.renderFor(img.Size(), inner)
	area := stdimage.Rectangle{Min: originOf(position, canvas, inner)}
	area.Max = area.Min.Add(inner)

	return img.eachFrame(func(frame *stdimage.NRGBA) *stdimage.NRGBA {
		modified := raster.Filled(canvas, color.NRGBA(img.background))
		raster.Scale(modified, area, frame, frame.Rect)

		return modified
	})
}

// Crop cuts an area of width and height out of the image at position, such
// as image.TopLeft.Offset(10, 20). An offset moves away from the edges the
// alignment names, so image.BottomRight.Offset(10, 10) ends 10 pixels left
// of and above the bottom-right corner. Parts of the area outside the image
// get the image's background color.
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

	return img.crop(geometry.Resized(img.Size(), width, height), position)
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
// corners. Tolerance is how far, from 0 to 100 percent of the largest RGBA
// distance, a color may differ from the corners' color and still be
// trimmed; 0 trims only near-identical colors, and 100 trims every color,
// leaving a 1x1 transparent image. Animations can't be trimmed.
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

	kept := raster.TrimBounds(img.frames()[0].Image, tolerance)
	if kept.Empty() {
		img.frames()[0].Image = stdimage.NewNRGBA(stdimage.Rect(0, 0, 1, 1))

		return img
	}

	return img.crop(kept.Size(), TopLeft.Offset(kept.Min.X, kept.Min.Y))
}

// crop cuts an area of size out of every frame at position, filling the
// parts outside the image with the background color.
func (img *Image) crop(size stdimage.Point, position Position) *Image {
	if err := img.checkPixels(size); err != nil {
		return img.fail(err)
	}
	origin := originOf(position, img.Size(), size)

	return img.eachFrame(func(frame *stdimage.NRGBA) *stdimage.NRGBA {
		return raster.Cropped(frame, origin, size, color.NRGBA(img.background))
	})
}

// scaleTo scales every frame to size.
func (img *Image) scaleTo(size stdimage.Point) *Image {
	if size == img.Size() {
		return img
	}
	if err := img.checkPixels(size); err != nil {
		return img.fail(err)
	}
	img.renderFor(img.Size(), size)
	if size == img.Size() {
		return img
	}

	return img.eachFrame(func(frame *stdimage.NRGBA) *stdimage.NRGBA {
		return raster.Resized(frame, frame.Rect, size)
	})
}

// eachFrame replaces every frame with what modify returns for it, unless
// the image already failed.
func (img *Image) eachFrame(modify func(frame *stdimage.NRGBA) *stdimage.NRGBA) *Image {
	if img.err != nil {
		return img
	}
	for i := range img.frames() {
		img.frames()[i].Image = modify(img.frames()[i].Image)
	}

	return img
}

// checkPixels refuses a size whose frames together would hold more pixels
// than decoding allows, so a modifier can't exhaust memory.
func (img *Image) checkPixels(size stdimage.Point) error {
	if size.X > maxPixels || size.Y > maxPixels || int64(size.X)*int64(size.Y)*int64(img.frameCount()) > maxPixels {
		return fmt.Errorf("image: %dx%d with %d frame(s) is more than %d pixels: pass a smaller size", size.X, size.Y, img.frameCount(), maxPixels)
	}

	return nil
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
