package raster

import (
	"image"
	"image/color"
	"math"

	"golang.org/x/image/draw"
)

// Channel rounds v to the nearest byte, clamping it to 0 to 255.
func Channel(v float64) uint8 {
	return uint8(math.Round(min(max(v, 0), 255))) // #nosec G115 -- clamped to a byte.
}

// Map replaces each pixel of frame with what change returns for it, in
// place and in parallel bands of rows, and returns frame. change must be
// safe to call from several goroutines.
func Map(frame *image.NRGBA, change func(c color.NRGBA) color.NRGBA) *image.NRGBA {
	width := frame.Rect.Dx()
	Rows(width, frame.Rect.Dy(), func(start, end int) {
		for y := start; y < end; y++ {
			pix := frame.Pix[y*frame.Stride:][:width*4]
			for i := 0; i < len(pix); i += 4 {
				c := change(color.NRGBA{R: pix[i], G: pix[i+1], B: pix[i+2], A: pix[i+3]})
				pix[i], pix[i+1], pix[i+2], pix[i+3] = c.R, c.G, c.B, c.A
			}
		}
	})

	return frame
}

// Convolve applies a 3x3 kernel whose weights add up to 1 to frame,
// repeating its edge pixels and weighting colors by alpha so transparent
// pixels don't darken their neighbors. Each pixel keeps its own alpha, as
// GD does.
func Convolve(frame *image.NRGBA, kernel [3][3]float64) *image.NRGBA {
	width, height := frame.Rect.Dx(), frame.Rect.Dy()
	values := premultiplied(frame)
	var weights [9]float32
	for i := range weights {
		weights[i] = float32(kernel[i/3][i%3])
	}

	target := image.NewNRGBA(frame.Rect)
	Rows(width, height, func(start, end int) {
		for y := start; y < end; y++ {
			var lines [3][]float32
			for k := range lines {
				lines[k] = values[min(max(y+k-1, 0), height-1)*width*4:][:width*4]
			}
			own := frame.Pix[y*frame.Stride:]
			out := target.Pix[y*target.Stride:]
			for x := range width {
				alpha := own[x*4+3]
				if alpha == 0 {
					continue
				}
				var sums [4]float32
				for k, line := range lines {
					for d := range 3 {
						weight := weights[k*3+d]
						if weight == 0 {
							continue
						}
						p := line[min(max(x+d-1, 0), width-1)*4:][:4]
						sums[0] += p[0] * weight
						sums[1] += p[1] * weight
						sums[2] += p[2] * weight
						sums[3] += p[3] * weight
					}
				}
				if sums[3] <= 0 {
					continue
				}
				o := out[x*4 : x*4+4 : x*4+4]
				scale := 255 / sums[3]
				o[0], o[1], o[2], o[3] = clampByte(sums[0]*scale), clampByte(sums[1]*scale), clampByte(sums[2]*scale), alpha
			}
		}
	})

	return target
}

// premultiplied returns frame's pixels as floats with the color channels
// multiplied by alpha, from 0 to 255 each.
func premultiplied(frame *image.NRGBA) []float32 {
	width, height := frame.Rect.Dx(), frame.Rect.Dy()
	values := make([]float32, width*height*4)
	Rows(width, height, func(start, end int) {
		for y := start; y < end; y++ {
			pix := frame.Pix[y*frame.Stride:][:width*4]
			out := values[y*width*4:][:width*4]
			for i := 0; i < len(pix); i += 4 {
				alpha := float32(pix[i+3])
				out[i] = float32(pix[i]) * alpha / 255
				out[i+1] = float32(pix[i+1]) * alpha / 255
				out[i+2] = float32(pix[i+2]) * alpha / 255
				out[i+3] = alpha
			}
		}
	})

	return values
}

// Blur applies the 3x3 Gaussian kernel passes times. The kernel is
// separable, so each pass runs a 1-2-1 average across and then down over
// alpha-weighted channels, repeating edge pixels.
func Blur(frame *image.NRGBA, passes int) *image.NRGBA {
	width, height := frame.Rect.Dx(), frame.Rect.Dy()
	values := premultiplied(frame)
	spare := make([]float32, len(values))
	for range passes {
		Rows(width, height, func(start, end int) { smoothRows(spare, values, width, start, end) })
		Rows(width, height, func(start, end int) { smoothColumns(values, spare, width, height, start, end) })
	}

	target := image.NewNRGBA(frame.Rect)
	Rows(width, height, func(start, end int) {
		for i := start * width * 4; i < end*width*4; i += 4 {
			alpha := values[i+3]
			if alpha <= 0 {
				continue
			}
			target.Pix[i] = clampByte(values[i] * 255 / alpha)
			target.Pix[i+1] = clampByte(values[i+1] * 255 / alpha)
			target.Pix[i+2] = clampByte(values[i+2] * 255 / alpha)
			target.Pix[i+3] = clampByte(alpha)
		}
	})

	return target
}

// smoothRows writes to target the 1-2-1 average of each pixel of source
// and its left and right neighbors, for rows start to end, repeating each
// row's end pixels.
func smoothRows(target, source []float32, width, start, end int) {
	stride := 4 * width
	for row := start; row < end; row++ {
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
// and the pixels above and below it, for rows start to end, repeating the
// top and bottom rows. It works a row at a time so it reads memory in
// order.
func smoothColumns(target, source []float32, width, height, start, end int) {
	stride := 4 * width
	for row := start; row < end; row++ {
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
// centered, with fill around it. Each pixel samples the source bilinearly,
// weighting colors by alpha, and transparency inside the frame stays
// transparent.
func Rotated(frame *image.NRGBA, degrees float64, size image.Point, fill color.NRGBA) *image.NRGBA {
	target := Filled(size, fill)
	sin, cos := math.Sincos(degrees * math.Pi / 180)
	width, height := frame.Rect.Dx(), frame.Rect.Dy()
	sourceX, sourceY := float64(width)/2, float64(height)/2
	targetX, targetY := float64(size.X)/2, float64(size.Y)/2

	Rows(size.X, size.Y, func(start, end int) {
		for y := start; y < end; y++ {
			dy := float64(y) + 0.5 - targetY
			out := target.Pix[y*target.Stride:]
			for x := range size.X {
				// Turning back by the angle finds where the pixel came from.
				dx := float64(x) + 0.5 - targetX
				fx := cos*dx + sin*dy + sourceX - 0.5
				fy := -sin*dx + cos*dy + sourceY - 0.5
				if fx < -0.5 || fy < -0.5 || fx > float64(width)-0.5 || fy > float64(height)-0.5 {
					continue
				}
				c := bilinear(frame, fx, fy)
				o := out[x*4 : x*4+4 : x*4+4]
				o[0], o[1], o[2], o[3] = c.R, c.G, c.B, c.A
			}
		}
	})

	return target
}

// bilinear samples frame at x and y, between pixel centers, repeating its
// edge pixels.
func bilinear(frame *image.NRGBA, x, y float64) color.NRGBA {
	width, height := frame.Rect.Dx(), frame.Rect.Dy()
	x0, y0 := math.Floor(x), math.Floor(y)
	tx, ty := float32(x-x0), float32(y-y0)
	left, top := int(x0), int(y0)
	var sums [4]float32
	for _, corner := range [4]struct {
		dx, dy int
		weight float32
	}{{0, 0, (1 - tx) * (1 - ty)}, {1, 0, tx * (1 - ty)}, {0, 1, (1 - tx) * ty}, {1, 1, tx * ty}} {
		px, py := min(max(left+corner.dx, 0), width-1), min(max(top+corner.dy, 0), height-1)
		p := frame.Pix[py*frame.Stride+px*4:][:4]
		alpha := float32(p[3]) * corner.weight
		sums[0] += float32(p[0]) * alpha
		sums[1] += float32(p[1]) * alpha
		sums[2] += float32(p[2]) * alpha
		sums[3] += alpha
	}
	if sums[3] <= 0 {
		return color.NRGBA{}
	}

	return color.NRGBA{R: clampByte(sums[0] / sums[3]), G: clampByte(sums[1] / sums[3]), B: clampByte(sums[2] / sums[3]), A: clampByte(sums[3])}
}
