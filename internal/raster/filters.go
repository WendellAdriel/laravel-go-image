package raster

import (
	"image"
	"image/color"
	"math"

	"golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
)

// Channel rounds v to the nearest byte, clamping it to 0 to 255.
func Channel(v float64) uint8 {
	return uint8(math.Round(min(max(v, 0), 255))) // #nosec G115 -- clamped to a byte.
}

// Map replaces each pixel of frame with what change returns for it, in
// place, and returns frame.
func Map(frame *image.NRGBA, change func(c color.NRGBA) color.NRGBA) *image.NRGBA {
	pix := frame.Pix
	for i := 0; i+3 < len(pix); i += 4 {
		c := change(color.NRGBA{R: pix[i], G: pix[i+1], B: pix[i+2], A: pix[i+3]})
		pix[i], pix[i+1], pix[i+2], pix[i+3] = c.R, c.G, c.B, c.A
	}

	return frame
}

// Convolve applies a 3x3 kernel whose weights add up to 1 to frame,
// repeating its edge pixels and weighting colors by alpha so transparent
// pixels don't darken their neighbors. Each pixel keeps its own alpha, as
// GD does.
func Convolve(frame *image.NRGBA, kernel [3][3]float64) *image.NRGBA {
	width, height := frame.Rect.Dx(), frame.Rect.Dy()
	target := image.NewNRGBA(frame.Rect)
	for y := range height {
		for x := range width {
			var r, g, b, a float64
			for ky, row := range kernel {
				for kx, weight := range row {
					if weight == 0 {
						continue
					}
					c := frame.NRGBAAt(min(max(x+kx-1, 0), width-1), min(max(y+ky-1, 0), height-1))
					covered := weight * float64(c.A) / 255
					r += covered * float64(c.R)
					g += covered * float64(c.G)
					b += covered * float64(c.B)
					a += weight * float64(c.A)
				}
			}
			alpha := frame.NRGBAAt(x, y).A
			if a <= 0 || alpha == 0 {
				continue
			}
			cover := a / 255
			target.SetNRGBA(x, y, color.NRGBA{R: Channel(r / cover), G: Channel(g / cover), B: Channel(b / cover), A: alpha})
		}
	}

	return target
}

// Blur applies the 3x3 Gaussian kernel passes times. The kernel is
// separable, so each pass runs a 1-2-1 average across and then down over
// alpha-weighted channels, repeating edge pixels.
func Blur(frame *image.NRGBA, passes int) *image.NRGBA {
	width, height := frame.Rect.Dx(), frame.Rect.Dy()
	values := make([]float32, len(frame.Pix))
	for i := 0; i+3 < len(frame.Pix); i += 4 {
		alpha := float32(frame.Pix[i+3])
		for c := range 3 {
			values[i+c] = float32(frame.Pix[i+c]) * alpha / 255
		}
		values[i+3] = alpha
	}

	spare := make([]float32, len(values))
	for range passes {
		smoothRows(spare, values, width, height)
		smoothColumns(values, spare, width, height)
	}

	target := image.NewNRGBA(frame.Rect)
	for i := 0; i+3 < len(values); i += 4 {
		alpha := float64(values[i+3])
		if alpha <= 0 {
			continue
		}
		for c := range 3 {
			target.Pix[i+c] = Channel(float64(values[i+c]) * 255 / alpha)
		}
		target.Pix[i+3] = Channel(alpha)
	}

	return target
}

// smoothRows writes to target the 1-2-1 average of each pixel of source
// and its left and right neighbors, repeating each row's end pixels.
func smoothRows(target, source []float32, width, height int) {
	stride := 4 * width
	for row := range height {
		start := row * stride
		for i := range width {
			at := start + 4*i
			before, after := max(at-4, start), min(at+4, start+stride-4)
			for c := range 4 {
				target[at+c] = (source[before+c] + 2*source[at+c] + source[after+c]) / 4
			}
		}
	}
}

// smoothColumns writes to target the 1-2-1 average of each pixel of source
// and the pixels above and below it, repeating the top and bottom rows. It
// works a row at a time so it reads memory in order.
func smoothColumns(target, source []float32, width, height int) {
	stride := 4 * width
	for row := range height {
		above := source[max(row-1, 0)*stride:][:stride]
		middle := source[row*stride:][:stride]
		below := source[min(row+1, height-1)*stride:][:stride]
		out := target[row*stride:][:stride]
		for i := range out {
			out[i] = (above[i] + 2*middle[i] + below[i]) / 4
		}
	}
}

// Pixelate replaces each size by size block of frame, from its top-left
// corner, with the block's average color, in place.
func Pixelate(frame *image.NRGBA, size int) *image.NRGBA {
	width, height := frame.Rect.Dx(), frame.Rect.Dy()
	for top := 0; top < height; top += size {
		for left := 0; left < width; left += size {
			block := image.Rect(left, top, min(left+size, width), min(top+size, height))
			draw.Draw(frame, block, image.NewUniform(average(frame, block)), image.Point{}, draw.Src)
		}
	}

	return frame
}

// average returns the alpha-weighted average color of the block of frame.
func average(frame *image.NRGBA, block image.Rectangle) color.NRGBA {
	var r, g, b, a float64
	for y := block.Min.Y; y < block.Max.Y; y++ {
		for x := block.Min.X; x < block.Max.X; x++ {
			c := frame.NRGBAAt(x, y)
			alpha := float64(c.A)
			r += float64(c.R) * alpha
			g += float64(c.G) * alpha
			b += float64(c.B) * alpha
			a += alpha
		}
	}
	if a == 0 {
		return color.NRGBA{}
	}

	return color.NRGBA{R: Channel(r / a), G: Channel(g / a), B: Channel(b / a), A: Channel(a / float64(block.Dx()*block.Dy()))}
}

// FloodFill paints fill over the pixels connected to x, y that share its
// color, in place. It fills a row's whole run at once, so it remembers only
// the runs it still has to visit.
func FloodFill(frame *image.NRGBA, x, y int, fill color.NRGBA) *image.NRGBA {
	target := frame.NRGBAAt(x, y)
	if target == fill {
		return frame
	}

	width, height := frame.Rect.Dx(), frame.Rect.Dy()
	matches := func(x, y int) bool { return frame.NRGBAAt(x, y) == target }
	seeds := []image.Point{{X: x, Y: y}}
	for len(seeds) > 0 {
		seed := seeds[len(seeds)-1]
		seeds = seeds[:len(seeds)-1]
		if !matches(seed.X, seed.Y) {
			continue
		}

		left, right := seed.X, seed.X
		for left > 0 && matches(left-1, seed.Y) {
			left--
		}
		for right < width-1 && matches(right+1, seed.Y) {
			right++
		}
		for x := left; x <= right; x++ {
			frame.SetNRGBA(x, seed.Y, fill)
		}

		for _, row := range []int{seed.Y - 1, seed.Y + 1} {
			if row < 0 || row >= height {
				continue
			}
			inRun := false
			for x := left; x <= right; x++ {
				match := matches(x, row)
				if match && !inRun {
					seeds = append(seeds, image.Pt(x, row))
				}
				inRun = match
			}
		}
	}

	return frame
}

// Rotated returns frame turned clockwise by degrees on a frame of size,
// centered, with fill around it. The turned pixels replace the fill, so
// transparency inside the frame stays transparent.
func Rotated(frame *image.NRGBA, degrees float64, size image.Point, fill color.NRGBA) *image.NRGBA {
	target := Filled(size, fill)
	sin, cos := math.Sincos(degrees * math.Pi / 180)
	sourceX, sourceY := float64(frame.Rect.Dx())/2, float64(frame.Rect.Dy())/2
	targetX, targetY := float64(size.X)/2, float64(size.Y)/2
	toTarget := f64.Aff3{
		cos, -sin, targetX - (cos*sourceX - sin*sourceY),
		sin, cos, targetY - (sin*sourceX + cos*sourceY),
	}
	draw.CatmullRom.Transform(target, toTarget, frame, frame.Rect, draw.Src, nil)

	return target
}
