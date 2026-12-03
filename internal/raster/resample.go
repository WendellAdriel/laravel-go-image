package raster

import (
	"image"
	"math"
)

// tap is one source pixel's weight in a resampled pixel.
type tap struct {
	index  int
	weight float32
}

// catmullRom is the Catmull-Rom cubic kernel, which keeps edges sharper
// than bilinear filtering without ringing much.
func catmullRom(x float64) float64 {
	x = math.Abs(x)
	switch {
	case x < 1:
		return (1.5*x-2.5)*x*x + 1
	case x < 2:
		return ((-0.5*x+2.5)*x-4)*x + 2
	default:
		return 0
	}
}

// taps returns, for each of length target pixels, the source pixels from
// start to start+span that make it up and their weights. Shrinking widens
// the kernel so every source pixel counts.
func taps(start, span, length int) [][]tap {
	scale := float64(span) / float64(length)
	stretch := max(scale, 1)
	radius := 2 * stretch
	all := make([][]tap, length)
	for i := range all {
		center := (float64(i)+0.5)*scale - 0.5
		first, last := int(math.Ceil(center-radius)), int(math.Floor(center+radius))
		var total float64
		var weights []tap
		for j := first; j <= last; j++ {
			w := catmullRom((float64(j) - center) / stretch)
			if w == 0 {
				continue
			}
			weights = append(weights, tap{start + min(max(j, 0), span-1), float32(w)})
			total += w
		}
		for k := range weights {
			weights[k].weight /= float32(total)
		}
		all[i] = weights
	}

	return all
}

// Resized returns the area from of source resampled to size with a
// separable Catmull-Rom filter, weighting colors by alpha so transparent
// pixels don't bleed into their neighbors.
func Resized(source *image.NRGBA, from image.Rectangle, size image.Point) *image.NRGBA {
	target := image.NewNRGBA(image.Rectangle{Max: size})
	if size.X <= 0 || size.Y <= 0 || from.Empty() {
		return target
	}

	across := taps(from.Min.X-source.Rect.Min.X, from.Dx(), size.X)
	down := taps(from.Min.Y-source.Rect.Min.Y, from.Dy(), size.Y)

	// The first pass resamples each needed source row across into
	// premultiplied floats; the second resamples those rows down.
	rows := from.Dy()
	wide := make([]float32, rows*size.X*4)
	Rows(size.X, rows, func(startRow, endRow int) {
		for row := startRow; row < endRow; row++ {
			line := source.Pix[(from.Min.Y-source.Rect.Min.Y+row)*source.Stride:]
			out := wide[row*size.X*4:]
			for x, weights := range across {
				var r, g, b, a float32
				for _, t := range weights {
					p := line[t.index*4 : t.index*4+4 : t.index*4+4]
					alpha := float32(p[3]) * t.weight
					r += float32(p[0]) * alpha
					g += float32(p[1]) * alpha
					b += float32(p[2]) * alpha
					a += alpha
				}
				o := out[x*4 : x*4+4 : x*4+4]
				o[0], o[1], o[2], o[3] = r, g, b, a
			}
		}
	})

	top := from.Min.Y - source.Rect.Min.Y
	Rows(size.X, size.Y, func(startRow, endRow int) {
		sums := make([]float32, size.X*4)
		for y := startRow; y < endRow; y++ {
			clear(sums)
			for _, t := range down[y] {
				line := wide[(t.index-top)*size.X*4:][:size.X*4]
				for i, v := range line {
					sums[i] += v * t.weight
				}
			}
			out := target.Pix[y*target.Stride:][:size.X*4]
			for i := 0; i < len(sums); i += 4 {
				a := sums[i+3]
				if a <= 0 {
					out[i], out[i+1], out[i+2], out[i+3] = 0, 0, 0, 0

					continue
				}
				out[i] = clampByte(sums[i] / a)
				out[i+1] = clampByte(sums[i+1] / a)
				out[i+2] = clampByte(sums[i+2] / a)
				out[i+3] = clampByte(a)
			}
		}
	})

	return target
}

// clampByte rounds v to the nearest byte, clamping it to 0 to 255.
func clampByte(v float32) uint8 {
	switch {
	case v <= 0:
		return 0
	case v >= 255:
		return 255
	default:
		return uint8(v + 0.5)
	}
}

// Scale resamples the area from of source into the area of target,
// replacing what target held there.
func Scale(target *image.NRGBA, area image.Rectangle, source *image.NRGBA, from image.Rectangle) {
	resized := Resized(source, from, area.Size())
	visible := area.Intersect(target.Rect)
	for y := visible.Min.Y; y < visible.Max.Y; y++ {
		copy(target.Pix[target.PixOffset(visible.Min.X, y):][:visible.Dx()*4], resized.Pix[resized.PixOffset(visible.Min.X-area.Min.X, y-area.Min.Y):])
	}
}
