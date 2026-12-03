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

// Stroke returns the piece that draws a line of width through points,
// rounding the joins between segments. Open strokes end square, half the
// width past their end points; a closed stroke also joins the last point to
// the first. The quads and joins share one winding, so they rasterize
// together as their union.
func Stroke(points []f64.Vec2, width float64, closed bool) Piece {
	half := width / 2
	ends := slices.Clone(points)
	if !closed && !extendEnds(ends, half) {
		p := points[0]

		return Piece{Rect(p[0]-half, p[1]-half, p[0]+half, p[1]+half)}
	}

	segments := len(ends) - 1
	if closed {
		segments = len(ends)
	}
	var piece Piece
	for i := range segments {
		a, b := ends[i], ends[(i+1)%len(ends)]
		length := math.Hypot(b[0]-a[0], b[1]-a[1])
		if length == 0 {
			continue
		}
		nx, ny := -(b[1]-a[1])/length*half, (b[0]-a[0])/length*half
		piece = append(piece, Path{{a[0] - nx, a[1] - ny}, {b[0] - nx, b[1] - ny}, {b[0] + nx, b[1] + ny}, {a[0] + nx, a[1] + ny}})
	}
	for i, p := range ends {
		if closed || (i > 0 && i < len(ends)-1) {
			piece = append(piece, Ellipse(p[0], p[1], half, half))
		}
	}

	return piece
}

// extendEnds moves the first and last points of an open stroke half past
// themselves along the stroke, and reports false when the stroke has no
// length to extend along.
func extendEnds(points []f64.Vec2, half float64) bool {
	direction := func(from, to f64.Vec2) (f64.Vec2, bool) {
		length := math.Hypot(to[0]-from[0], to[1]-from[1])
		if length == 0 {
			return f64.Vec2{}, false
		}

		return f64.Vec2{(to[0] - from[0]) / length * half, (to[1] - from[1]) / length * half}, true
	}

	last := len(points) - 1
	for i := 1; i <= last; i++ {
		if d, ok := direction(points[i], points[0]); ok {
			points[0] = f64.Vec2{points[0][0] + d[0], points[0][1] + d[1]}

			break
		}
		if i == last {
			return false
		}
	}
	for i := last - 1; i >= 0; i-- {
		if d, ok := direction(points[i], points[last]); ok {
			points[last] = f64.Vec2{points[last][0] + d[0], points[last][1] + d[1]}

			break
		}
	}

	return true
}

// Mask rasterizes the pieces, anti-aliased, into a coverage mask covering
// only the part of bounds they reach. Each piece is clipped to bounds
// before rasterizing, so far-away coordinates cost nothing, and rasterized
// on its own, so overlapping pieces don't cancel.
func Mask(bounds image.Rectangle, pieces []Piece) *image.Alpha {
	type part struct {
		piece Piece
		box   image.Rectangle
	}
	var parts []part
	var union image.Rectangle
	largest := image.Point{}
	for _, piece := range pieces {
		box := extent(piece).Intersect(bounds)
		if box.Empty() {
			continue
		}
		var clipped Piece
		for _, path := range piece {
			if path = clip(path, box); len(path) >= 3 {
				clipped = append(clipped, path)
			}
		}
		parts = append(parts, part{clipped, box})
		union = union.Union(box)
		largest = image.Pt(max(largest.X, box.Dx()), max(largest.Y, box.Dy()))
	}

	mask := image.NewAlpha(union)
	var z vector.Rasterizer
	z.Reset(largest.X, largest.Y)
	for _, p := range parts {
		z.Reset(p.box.Dx(), p.box.Dy())
		x, y := float64(p.box.Min.X), float64(p.box.Min.Y)
		for _, path := range p.piece {
			z.MoveTo(float32(path[0][0]-x), float32(path[0][1]-y))
			for _, point := range path[1:] {
				z.LineTo(float32(point[0]-x), float32(point[1]-y))
			}
			z.ClosePath()
		}
		z.Draw(mask, p.box, image.Opaque, image.Point{})
	}

	return mask
}

// extent returns the pixels the piece's points reach.
func extent(piece Piece) image.Rectangle {
	low, high := f64.Vec2{math.Inf(1), math.Inf(1)}, f64.Vec2{math.Inf(-1), math.Inf(-1)}
	for _, path := range piece {
		for _, p := range path {
			low = f64.Vec2{min(low[0], p[0]), min(low[1], p[1])}
			high = f64.Vec2{max(high[0], p[0]), max(high[1], p[1])}
		}
	}
	if !(low[0] <= high[0]) || !(low[1] <= high[1]) {
		return image.Rectangle{}
	}
	clamp := func(v float64) int { return int(min(max(v, math.MinInt32), math.MaxInt32)) }

	return image.Rect(clamp(math.Floor(low[0])), clamp(math.Floor(low[1])), clamp(math.Ceil(high[0])), clamp(math.Ceil(high[1])))
}

// clip cuts path to box, edge by edge (Sutherland–Hodgman), keeping its
// winding so holes still cut.
func clip(path Path, box image.Rectangle) Path {
	edges := []struct {
		axis  int
		bound float64
		below bool
	}{
		{0, float64(box.Min.X), false}, {0, float64(box.Max.X), true},
		{1, float64(box.Min.Y), false}, {1, float64(box.Max.Y), true},
	}
	for _, edge := range edges {
		inside := func(p f64.Vec2) bool {
			if edge.below {
				return p[edge.axis] <= edge.bound
			}

			return p[edge.axis] >= edge.bound
		}
		cross := func(a, b f64.Vec2) f64.Vec2 {
			t := (edge.bound - a[edge.axis]) / (b[edge.axis] - a[edge.axis])

			return f64.Vec2{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t}
		}

		var kept Path
		for i, current := range path {
			previous := path[(i+len(path)-1)%len(path)]
			switch {
			case inside(current) && !inside(previous):
				kept = append(kept, cross(previous, current), current)
			case inside(current):
				kept = append(kept, current)
			case inside(previous):
				kept = append(kept, cross(previous, current))
			}
		}
		path = kept
	}

	return path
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
