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

// Convolve applies a 3x3 kernel to frame, repeating its edge pixels and
// weighting colors by alpha so transparent pixels don't darken their
// neighbors.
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
			if a <= 0 {
				continue
			}
			cover := a / 255
			target.SetNRGBA(x, y, color.NRGBA{R: Channel(r / cover), G: Channel(g / cover), B: Channel(b / cover), A: Channel(a)})
		}
	}

	return target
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
// color, in place.
func FloodFill(frame *image.NRGBA, x, y int, fill color.NRGBA) *image.NRGBA {
	target := frame.NRGBAAt(x, y)
	if target == fill {
		return frame
	}

	frame.SetNRGBA(x, y, fill)
	stack := []image.Point{{X: x, Y: y}}
	for len(stack) > 0 {
		point := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, next := range []image.Point{point.Add(image.Pt(1, 0)), point.Sub(image.Pt(1, 0)), point.Add(image.Pt(0, 1)), point.Sub(image.Pt(0, 1))} {
			if next.In(frame.Rect) && frame.NRGBAAt(next.X, next.Y) == target {
				frame.SetNRGBA(next.X, next.Y, fill)
				stack = append(stack, next)
			}
		}
	}

	return frame
}

// Rotated returns frame turned clockwise by degrees on a frame of size,
// centered, with fill around it.
func Rotated(frame *image.NRGBA, degrees float64, size image.Point, fill color.NRGBA) *image.NRGBA {
	target := Filled(size, fill)
	sin, cos := math.Sincos(degrees * math.Pi / 180)
	sourceX, sourceY := float64(frame.Rect.Dx())/2, float64(frame.Rect.Dy())/2
	targetX, targetY := float64(size.X)/2, float64(size.Y)/2
	toTarget := f64.Aff3{
		cos, -sin, targetX - (cos*sourceX - sin*sourceY),
		sin, cos, targetY - (sin*sourceX + cos*sourceY),
	}
	draw.CatmullRom.Transform(target, toTarget, frame, frame.Rect, draw.Over, nil)

	return target
}
