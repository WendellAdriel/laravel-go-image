package image

import (
	"fmt"
	stdimage "image"
	"math"

	"github.com/WendellAdriel/laravel-go-image/internal/typography"
)

// maxFontSize is the largest font size Text draws, so a size from a request
// can't make it render glyphs larger than any image.
const maxFontSize = 4096

// Font describes how [Image.Text] writes text. Its zero value writes 12
// pixel black Go Regular centered on the point.
type Font struct {
	// File is a TrueType or OpenType font file, or "" for Go Regular.
	File string
	// Size is the font size in pixels, 12 when left at 0, up to 4096.
	Size float64
	// Color is the text color, written as ParseColor reads it, black when
	// left at "".
	Color string
	// Align is the point of the text block that lines up with the position
	// given to Text, such as image.TopLeft. It also aligns the lines of the
	// block: left, centered, or right.
	Align Alignment
	// LineHeight is the distance between baselines as a multiple of Size,
	// 1.25 when left at 0.
	LineHeight float64
	// Wrap is the widest a line may be in pixels before it breaks between
	// words, or 0 to break only at newlines.
	Wrap int
}

// Text writes text on every frame, aligning the text block to x and y by
// the font's Align. Newlines, including \r\n, start new lines. To place
// text in a corner, align it to that corner:
//
//	img.Text("© Laravel", img.Width()-10, img.Height()-10, image.Font{Size: 14, Color: "fff", Align: image.BottomRight})
func (img *Image) Text(text string, x, y int, font Font) *Image {
	if img.err != nil {
		return img
	}

	size := font.Size
	if size == 0 {
		size = 12
	}
	if !(size > 0) || size > maxFontSize {
		return img.fail(fmt.Errorf("image: the font size %v is outside 0 to %d: pass a size in pixels, such as 16", font.Size, maxFontSize))
	}
	lineHeight := font.LineHeight
	if lineHeight == 0 {
		lineHeight = 1.25
	}
	if !(lineHeight > 0) || math.IsInf(lineHeight, 0) {
		return img.fail(fmt.Errorf("image: the line height %v isn't positive: pass a multiple of the size, such as 1.5", font.LineHeight))
	}
	if font.Wrap < 0 {
		return img.fail(fmt.Errorf("image: the wrap width %d is negative: pass 0 to break only at newlines, or a width in pixels", font.Wrap))
	}
	value := font.Color
	if value == "" {
		value = "000"
	}
	c, err := ParseColor(value)
	if err != nil {
		return img.fail(err)
	}

	face, err := typography.Face(font.File, size)
	if err != nil {
		name := font.File
		if name == "" {
			name = "Go Regular"
		}

		return img.fail(fmt.Errorf("image: loading the font %s: %w: pass a TrueType or OpenType file", name, err))
	}

	block := typography.Layout(face, text, size*lineHeight, font.Wrap)
	across, _ := font.Align.places()
	origin := stdimage.Pt(x, y).Sub(font.Align.anchor(block.Size()))
	// Glyphs may reach past the block by their bearings, so the mask covers
	// the block, a font size around it, and nothing outside the image.
	margin := int(math.Ceil(size))
	area := stdimage.Rectangle{Min: origin, Max: origin.Add(block.Size())}.Inset(-margin).Intersect(img.Bounds())
	mask := stdimage.NewAlpha(area)
	block.Draw(mask, origin, across)

	return img.paint(mask, c)
}
