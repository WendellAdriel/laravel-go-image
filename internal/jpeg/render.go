package jpeg

import (
	"bytes"
	"encoding/binary"
	"image"
	"math"

	"github.com/WendellAdriel/laravel-go-image/internal/raster"
)

// Coefficients is a decoded JPEG that keeps its DCT coefficients instead
// of pixels, so it can render them at full size or at 1/2, 1/4, or 1/8 of
// it. It never changes once decoded, so several goroutines may render it.
type Coefficients struct {
	d *decoder
}

// DecodeLazy reads every scan of data, so it reports the same errors as
// [DecodeBytes]. A grayscale or YCbCr image comes back as Coefficients to
// render later; other color models and subsamplings come back decoded.
func DecodeLazy(data []byte) (*Coefficients, image.Image, error) {
	d := &decoder{data: data, src: bytes.NewReader(data), lazy: true}
	decoded, err := d.decode(d.src, false)
	if err != nil {
		return nil, nil, err
	}
	if !d.renderable {
		return nil, decoded, nil
	}
	for i := range d.nComp {
		if d.progCoeffs[i] == nil {
			// A component no scan covered: let the standard decoder
			// report it.
			decoded, err := DecodeBytes(data)
			return nil, decoded, err
		}
	}

	return &Coefficients{d: d}, nil, nil
}

// Bounds returns the image's bounds at full size.
func (c *Coefficients) Bounds() image.Rectangle {
	return image.Rect(0, 0, c.d.width, c.d.height)
}

// Size returns the image's size at 1/scale of its full size, rounded up.
func (c *Coefficients) Size(scale int) image.Point {
	return image.Pt((c.d.width+scale-1)/scale, (c.d.height+scale-1)/scale)
}

// Render returns the area of the image at 1/scale of its size, for a scale
// of 1, 2, 4, or 8, with the area's top-left corner at 0, 0. The area is in
// the scaled image's pixels, inside [Coefficients.Size]. At full size the
// pixels equal [DecodeBytes]'s converted with color.YCbCrToRGB; smaller
// scales run a smaller inverse DCT on the low frequencies, as libjpeg does.
// Only the blocks the area covers are rendered.
func (c *Coefficients) Render(scale int, area image.Rectangle) *image.NRGBA {
	d := c.d
	n := 8 / scale
	area = area.Intersect(image.Rectangle{Max: c.Size(scale)})
	target := image.NewNRGBA(image.Rectangle{Max: area.Size()})
	mxx := (d.width + 8*d.maxH - 1) / (8 * d.maxH)
	mcuWidth, mcuHeight := d.maxH*n, d.maxV*n
	firstX, lastX := area.Min.X/mcuWidth, min((area.Max.X+mcuWidth-1)/mcuWidth, mxx)
	firstY, lastY := area.Min.Y/mcuHeight, (area.Max.Y+mcuHeight-1)/mcuHeight

	// Each block renders as sizes[i] samples. A subsampled chroma block
	// covers more pixels than a luma block, so below full size it renders
	// more samples, up to its 8, and the chroma planes repeat a sample
	// only over the pixels that shift covers.
	var sizes [maxComponents]image.Point
	for i := range d.nComp {
		sizes[i] = image.Pt(min(8, n*d.maxH/d.comp[i].h), min(8, n*d.maxV/d.comp[i].v))
	}
	var shiftX, shiftY int
	if d.nComp == 3 {
		for (d.comp[1].h*sizes[1].X)<<shiftX < mcuWidth {
			shiftX++
		}
		for (d.comp[1].v*sizes[1].Y)<<shiftY < mcuHeight {
			shiftY++
		}
	}

	raster.Rows(area.Dx()*mcuHeight, lastY-firstY, func(start, end int) {
		var planes [3][]uint8
		for i := range d.nComp {
			planes[i] = make([]uint8, d.comp[i].h*sizes[i].X*d.comp[i].v*sizes[i].Y)
		}
		for my := firstY + start; my < firstY+end; my++ {
			for mx := firstX; mx < lastX; mx++ {
				for i := range d.nComp {
					comp := &d.comp[i]
					quant := &d.quant[comp.tq]
					size := sizes[i]
					stride := comp.h * size.X
					for v := range comp.v {
						for h := range comp.h {
							inverseDCT(&d.progCoeffs[i][(my*comp.v+v)*mxx*comp.h+mx*comp.h+h], quant, size.X, size.Y, planes[i][v*size.Y*stride+h*size.X:], stride)
						}
					}
				}

				left, top := mx*mcuWidth, my*mcuHeight
				firstPX, lastPX := max(0, area.Min.X-left), min(mcuWidth, area.Max.X-left)
				for py := max(0, area.Min.Y-top); py < min(mcuHeight, area.Max.Y-top); py++ {
					offset := (top+py-area.Min.Y)*target.Stride + (left-area.Min.X)*4
					row := target.Pix[offset+firstPX*4 : offset+lastPX*4]
					lumas := planes[0][py*mcuWidth+firstPX : py*mcuWidth+lastPX]
					if d.nComp != 3 {
						for x, luma := range lumas {
							binary.LittleEndian.PutUint32(row[x*4:], uint32(luma)*0x10101|0xff000000)
						}

						continue
					}
					chroma := (py >> shiftY) * (mcuWidth >> shiftX)
					blues, reds := planes[1][chroma:], planes[2][chroma:]
					for x, luma := range lumas {
						ci := (firstPX + x) >> shiftX
						binary.LittleEndian.PutUint32(row[x*4:], yCbCrPixel(luma, blues[ci], reds[ci]))
					}
				}
			}
		}
	})

	return target
}

// yCbCrPixel converts a YCbCr color to an opaque NRGBA pixel, little-endian,
// with color.YCbCrToRGB's fixed-point formula.
func yCbCrPixel(y, cb, cr uint8) uint32 {
	luma := int32(y) * 0x10101

	return uint32(fixedByte(luma+redFromCr[cr])) |
		uint32(fixedByte(luma+greenFromCb[cb]+greenFromCr[cr]))<<8 |
		uint32(fixedByte(luma+blueFromCb[cb]))<<16 |
		0xff000000
}

// The chroma terms of color.YCbCrToRGB's formula, by Cb or Cr value, so
// converting a pixel only adds them.
var redFromCr, greenFromCb, greenFromCr, blueFromCb = func() (r, gb, gr, b [256]int32) {
	for i := range 256 {
		c := int32(i) - 128
		r[i], gb[i], gr[i], b[i] = 91881*c, -22554*c, -46802*c, 116130*c
	}

	return r, gb, gr, b
}()

// fixedByte returns a 16.16 fixed-point value as a byte, clamped.
func fixedByte(v int32) uint8 {
	if v>>24 == 0 {
		return uint8(v >> 16)
	}

	return uint8(^(v >> 31))
}

// scaledCosines[n][x*n+u] weighs the dequantized coefficient u of a row or
// column for output sample x of an n-point inverse DCT, n of 1, 2, 4, or
// 8: half of C(u)*cos((2x+1)uπ/2n), with C(0) = 1/√2 and C(u) = 1
// otherwise.
var scaledCosines = func() (tables [9][]float32) {
	for _, n := range []int{1, 2, 4, 8} {
		tables[n] = make([]float32, n*n)
		for x := range n {
			for u := range n {
				weight := math.Cos(float64((2*x+1)*u) * math.Pi / float64(2*n))
				if u == 0 {
					weight /= math.Sqrt2
				}
				tables[n][x*n+u] = float32(weight / 2)
			}
		}
	}

	return tables
}()

// inverseDCT dequantizes the coefficients with quant and writes width by
// height pixels of the block to dst, level shifted and clamped, each side
// 8, 4, 2, or 1. Below 8 a side uses only that many of the lowest
// frequencies, sampling the block at the centers of the areas it splits
// into, as libjpeg's scaled decoding does.
func inverseDCT(coefficients *block, quant *block, width, height int, dst []uint8, stride int) {
	var b block
	for zig := range blockSize {
		b[unzig[zig]] = coefficients[unzig[zig]] * quant[zig]
	}
	if width == 8 && height == 8 {
		idct(&b)
		for y := range 8 {
			for x := range 8 {
				dst[y*stride+x] = uint8(max(0, min(255, b[y*8+x]+128)))
			}
		}

		return
	}

	across, down := scaledCosines[width], scaledCosines[height]
	var rows [blockSize]float32
	for v := range height {
		for x := range width {
			var sum float32
			for u := range width {
				sum += across[x*width+u] * float32(b[v*8+u])
			}
			rows[v*width+x] = sum
		}
	}
	for y := range height {
		for x := range width {
			var sum float32
			for v := range height {
				sum += down[y*height+v] * rows[v*width+x]
			}
			dst[y*stride+x] = clampSample(sum)
		}
	}
}

// clampSample level shifts a sample by 128, rounds it, and clamps it to a
// byte.
func clampSample(v float32) uint8 {
	shifted := v + 128.5
	if shifted <= 0 {
		return 0
	}

	return uint8(min(shifted, 255))
}
