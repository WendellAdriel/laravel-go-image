package raster

import (
	"image"
	"image/color"
	"math"
	"slices"

	"golang.org/x/image/math/f64"
	"golang.org/x/image/vector"
)

// Path is a closed outline.
type Path []f64.Vec2

// Piece is outlines rasterized together. A path wound the other way from
// the one around it cuts a hole in it.
type Piece []Path

// Rect returns the outline of a rectangle, wound like [Ellipse].
func Rect(x0, y0, x1, y1 float64) Path {
	return Path{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}}
}

// Ellipse returns the outline of an ellipse as a polygon fine enough that
// its edges don't show.
func Ellipse(cx, cy, rx, ry float64) Path {
	n := int(min(max(2*math.Pi*max(rx, ry), 32), 1024))
	path := make(Path, n)
	for i := range n {
		sin, cos := math.Sincos(2 * math.Pi * float64(i) / float64(n))
		path[i] = f64.Vec2{cx + rx*cos, cy + ry*sin}
	}

	return path
}

// Reversed returns the path wound the other way.
func (p Path) Reversed() Path {
	reversed := slices.Clone(p)
	slices.Reverse(reversed)

	return reversed
}

// Bezier returns steps+1 points along the Bézier curve with the given
// control points.
func Bezier(points []f64.Vec2, steps int) []f64.Vec2 {
	curve := make([]f64.Vec2, steps+1)
	work := make([]f64.Vec2, len(points))
	for i := range curve {
		t := float64(i) / float64(steps)
		copy(work, points)
		for n := len(work) - 1; n > 0; n-- {
			for j := range n {
				work[j] = f64.Vec2{work[j][0] + (work[j+1][0]-work[j][0])*t, work[j][1] + (work[j+1][1]-work[j][1])*t}
			}
		}
		curve[i] = work[0]
	}

	return curve
}

// Stroke returns the pieces that draw a line of width through points,
// rounding the joins between segments and leaving the ends square. A
// closed stroke also joins the last point to the first.
func Stroke(points []f64.Vec2, width float64, closed bool) []Piece {
	half := width / 2
	segments := len(points) - 1
	if closed {
		segments = len(points)
	}

	var pieces []Piece
	for i := range segments {
		a, b := points[i], points[(i+1)%len(points)]
		length := math.Hypot(b[0]-a[0], b[1]-a[1])
		if length == 0 {
			continue
		}
		nx, ny := -(b[1]-a[1])/length*half, (b[0]-a[0])/length*half
		pieces = append(pieces, Piece{{{a[0] + nx, a[1] + ny}, {b[0] + nx, b[1] + ny}, {b[0] - nx, b[1] - ny}, {a[0] - nx, a[1] - ny}}})
	}
	for i, p := range points {
		if closed || (i > 0 && i < len(points)-1) {
			pieces = append(pieces, Piece{Ellipse(p[0], p[1], half, half)})
		}
	}

	return pieces
}

// Mask rasterizes the pieces, anti-aliased, into a coverage mask of size.
// Each piece is rasterized on its own, so overlapping pieces don't cancel.
func Mask(size image.Point, pieces []Piece) *image.Alpha {
	mask := image.NewAlpha(image.Rectangle{Max: size})
	var z vector.Rasterizer
	for _, piece := range pieces {
		box := bounds(piece).Intersect(mask.Rect)
		if box.Empty() {
			continue
		}
		z.Reset(box.Dx(), box.Dy())
		x, y := float64(box.Min.X), float64(box.Min.Y)
		for _, path := range piece {
			if len(path) < 3 {
				continue
			}
			z.MoveTo(float32(path[0][0]-x), float32(path[0][1]-y))
			for _, p := range path[1:] {
				z.LineTo(float32(p[0]-x), float32(p[1]-y))
			}
			z.ClosePath()
		}
		z.Draw(mask, box, image.Opaque, image.Point{})
	}

	return mask
}

// bounds returns the pixels the piece's points reach.
func bounds(piece Piece) image.Rectangle {
	low, high := f64.Vec2{math.Inf(1), math.Inf(1)}, f64.Vec2{math.Inf(-1), math.Inf(-1)}
	for _, path := range piece {
		for _, p := range path {
			low = f64.Vec2{min(low[0], p[0]), min(low[1], p[1])}
			high = f64.Vec2{max(high[0], p[0]), max(high[1], p[1])}
		}
	}
	if low[0] > high[0] {
		return image.Rectangle{}
	}
	clamp := func(v float64) int { return int(min(max(v, math.MinInt32), math.MaxInt32)) }

	return image.Rect(clamp(math.Floor(low[0])), clamp(math.Floor(low[1])), clamp(math.Ceil(high[0])), clamp(math.Ceil(high[1])))
}

// Paint blends c over frame where mask covers it, in place. The mask has
// frame's size.
func Paint(frame *image.NRGBA, mask *image.Alpha, c color.NRGBA) *image.NRGBA {
	area := mask.Rect.Intersect(frame.Rect)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			coverage := mask.Pix[mask.PixOffset(x, y)]
			if coverage == 0 {
				continue
			}
			top := c
			top.A = uint8((int(c.A)*int(coverage) + 127) / 255) // #nosec G115 -- a product of bytes over 255.
			frame.SetNRGBA(x, y, Over(top, frame.NRGBAAt(x, y)))
		}
	}

	return frame
}

// Composite blends source over target with source's top-left corner at at,
// scaling source's alpha by opacity from 0 to 1, in place.
func Composite(target, source *image.NRGBA, at image.Point, opacity float64) *image.NRGBA {
	area := source.Rect.Add(at).Intersect(target.Rect)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			top := source.NRGBAAt(x-at.X, y-at.Y)
			top.A = Channel(float64(top.A) * opacity)
			if top.A == 0 {
				continue
			}
			target.SetNRGBA(x, y, Over(top, target.NRGBAAt(x, y)))
		}
	}

	return target
}

// Over blends top over bottom.
func Over(top, bottom color.NRGBA) color.NRGBA {
	if top.A == 255 {
		return top
	}
	alpha := float64(top.A) / 255
	under := float64(bottom.A) / 255 * (1 - alpha)
	total := alpha + under
	if total == 0 {
		return color.NRGBA{}
	}
	blend := func(a, b uint8) uint8 { return Channel((float64(a)*alpha + float64(b)*under) / total) }

	return color.NRGBA{R: blend(top.R, bottom.R), G: blend(top.G, bottom.G), B: blend(top.B, bottom.B), A: Channel(total * 255)}
}
