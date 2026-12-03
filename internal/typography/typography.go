// Package typography loads fonts and lays out and draws blocks of text.
package typography

import (
	"image"
	"math"
	"os"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/WendellAdriel/laravel-go-image/internal/geometry"
)

// regular is Go Regular, the font text uses unless it names a file.
var regular = sync.OnceValues(func() (*opentype.Font, error) { return opentype.Parse(goregular.TTF) })

// Face loads the TrueType or OpenType font in file, or Go Regular when file
// is "", at size pixels.
func Face(file string, size float64) (font.Face, error) {
	parsed, err := regular()
	if file != "" {
		var data []byte
		data, err = os.ReadFile(file) // #nosec G304 -- applications name their own font files.
		if err != nil {
			return nil, err
		}
		parsed, err = opentype.Parse(data)
	}
	if err != nil {
		return nil, err
	}

	return opentype.NewFace(parsed, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
}

// Block is text split into lines, ready to draw.
type Block struct {
	face            font.Face
	lines           []string
	widths          []float64
	width           float64
	spacing         float64
	ascent, descent float64
}

// Layout splits text into lines at its newlines, \n, \r\n, or \r, and, when
// wrap is above 0, between words so no line is wider than wrap pixels.
// Baselines sit spacing pixels apart.
func Layout(face font.Face, text string, spacing float64, wrap int) Block {
	metrics := face.Metrics()
	block := Block{face: face, spacing: spacing, ascent: fromFixed(metrics.Ascent), descent: fromFixed(metrics.Descent)}
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text)
	for _, line := range strings.Split(text, "\n") {
		for _, wrapped := range wrapLine(face, line, wrap) {
			width := fromFixed(font.MeasureString(face, wrapped))
			block.lines = append(block.lines, wrapped)
			block.widths = append(block.widths, width)
			block.width = max(block.width, width)
		}
	}

	return block
}

// Size returns the block's width and height in whole pixels.
func (b Block) Size() image.Point {
	height := float64(len(b.lines)-1)*b.spacing + b.ascent + b.descent

	return image.Pt(int(math.Ceil(b.width)), int(math.Ceil(height)))
}

// Draw draws the block onto mask with its top-left corner at origin,
// placing each line at across within the block's width. Lines that fall
// outside the mask aren't drawn.
func (b Block) Draw(mask *image.Alpha, origin image.Point, across geometry.Place) {
	drawer := font.Drawer{Dst: mask, Src: image.Opaque, Face: b.face}
	reach := b.ascent + b.descent
	for i, line := range b.lines {
		top := float64(origin.Y) + float64(i)*b.spacing
		if top+2*reach < float64(mask.Rect.Min.Y) || top-reach > float64(mask.Rect.Max.Y) {
			continue
		}
		x := float64(origin.X)
		switch across {
		case geometry.Middle:
			x += (b.width - b.widths[i]) / 2
		case geometry.End:
			x += b.width - b.widths[i]
		}
		y := top + b.ascent
		drawer.Dot = fixed.Point26_6{X: toFixed(x), Y: toFixed(y)}
		drawer.DrawString(line)
	}
}

// wrapLine splits line at spaces so each part fits within width pixels,
// keeping a word wider than width on a line of its own and the spaces
// between words that stay on a line. It measures each word once.
func wrapLine(face font.Face, line string, width int) []string {
	if width <= 0 {
		return []string{line}
	}

	words := strings.Split(line, " ")
	limit := float64(width)
	var lines []string
	current, used := words[0], fromFixed(font.MeasureString(face, words[0]))
	for _, word := range words[1:] {
		added := fromFixed(font.MeasureString(face, " "+word))
		if used+added <= limit {
			current, used = current+" "+word, used+added
		} else {
			lines = append(lines, current)
			current, used = word, fromFixed(font.MeasureString(face, word))
		}
	}

	return append(lines, current)
}

func fromFixed(v fixed.Int26_6) float64 {
	return float64(v) / 64
}

func toFixed(v float64) fixed.Int26_6 {
	return fixed.Int26_6(math.Round(v * 64))
}
