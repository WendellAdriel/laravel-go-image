package raster

import (
	"encoding/binary"
	"image"
	"image/color"

	"golang.org/x/image/draw"
)

// ToNRGBA copies source into a new NRGBA frame whose bounds start at 0, 0.
// The formats decoders return convert directly and in parallel; others go
// through image/draw.
func ToNRGBA(source image.Image) *image.NRGBA {
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	target := image.NewNRGBA(image.Rect(0, 0, width, height))

	var row func(y int, out []uint8)
	switch src := source.(type) {
	case *image.NRGBA:
		row = func(y int, out []uint8) { copy(out, src.Pix[src.PixOffset(bounds.Min.X, bounds.Min.Y+y):]) }
	case *image.RGBA:
		row = func(y int, out []uint8) {
			unpremultiply(out, src.Pix[src.PixOffset(bounds.Min.X, bounds.Min.Y+y):][:width*4])
		}
	case *image.YCbCr:
		row = yCbCrRow(src)
	case *image.Gray:
		row = func(y int, out []uint8) {
			line := src.Pix[src.PixOffset(bounds.Min.X, bounds.Min.Y+y):][:width]
			for x, v := range line {
				o := out[x*4 : x*4+4 : x*4+4]
				o[0], o[1], o[2], o[3] = v, v, v, 255
			}
		}
	case *image.Paletted:
		colors := make([]color.NRGBA, 256)
		for i, c := range src.Palette[:min(len(src.Palette), 256)] {
			colors[i] = color.NRGBAModel.Convert(c).(color.NRGBA)
		}
		row = func(y int, out []uint8) {
			line := src.Pix[src.PixOffset(bounds.Min.X, bounds.Min.Y+y):][:width]
			for x, index := range line {
				c := colors[index]
				o := out[x*4 : x*4+4 : x*4+4]
				o[0], o[1], o[2], o[3] = c.R, c.G, c.B, c.A
			}
		}
	default:
		draw.Draw(target, target.Rect, source, bounds.Min, draw.Src)

		return target
	}

	Rows(width, height, func(start, end int) {
		for y := start; y < end; y++ {
			row(y, target.Pix[y*target.Stride:][:width*4])
		}
	})

	return target
}

// unpremultiply writes the premultiplied RGBA pixels of in to out as
// straight NRGBA.
func unpremultiply(out, in []uint8) {
	for i := 0; i < len(in); i += 4 {
		a := in[i+3]
		switch a {
		case 255:
			copy(out[i:i+4], in[i:i+4])
		case 0:
			out[i], out[i+1], out[i+2], out[i+3] = 0, 0, 0, 0
		default:
			for c := range 3 {
				out[i+c] = uint8((uint32(in[i+c])*255 + uint32(a)/2) / uint32(a)) // #nosec G115 -- a premultiplied channel is at most its alpha.
			}
			out[i+3] = a
		}
	}
}

// yCbCrRow returns a function that converts row y of src to NRGBA, with
// the standard library's fixed-point YCbCr to RGB formula inlined.
func yCbCrRow(src *image.YCbCr) func(y int, out []uint8) {
	var shiftX, shiftY int
	switch src.SubsampleRatio {
	case image.YCbCrSubsampleRatio422:
		shiftX = 1
	case image.YCbCrSubsampleRatio420:
		shiftX, shiftY = 1, 1
	case image.YCbCrSubsampleRatio440:
		shiftY = 1
	case image.YCbCrSubsampleRatio411:
		shiftX = 2
	case image.YCbCrSubsampleRatio410:
		shiftX, shiftY = 2, 1
	}
	bounds := src.Rect

	return func(y int, out []uint8) {
		sy := bounds.Min.Y + y
		width := bounds.Dx()
		lumas := src.Y[(sy-bounds.Min.Y)*src.YStride:][:width]
		chromaRow := ((sy >> shiftY) - (bounds.Min.Y >> shiftY)) * src.CStride
		firstChroma := bounds.Min.X >> shiftX
		out = out[:width*4]
		for x := 0; x < width; {
			ci := chromaRow + ((bounds.Min.X + x) >> shiftX) - firstChroma
			cb, cr := int32(src.Cb[ci])-128, int32(src.Cr[ci])-128
			red, green, blue := 91881*cr, -22554*cb-46802*cr, 116130*cb
			// Every luma pixel up to the next chroma sample shares it.
			next := min(((bounds.Min.X+x)>>shiftX+1)<<shiftX-bounds.Min.X, width)
			for ; x < next; x++ {
				luma := int32(lumas[x]) * 0x10101
				pixel := uint32(fixedByte(luma+red)) | uint32(fixedByte(luma+green))<<8 | uint32(fixedByte(luma+blue))<<16 | 0xff000000
				binary.LittleEndian.PutUint32(out[x*4:], pixel)
			}
		}
	}
}

// fixedByte returns a 16.16 fixed-point value as a byte, clamped.
func fixedByte(v int32) uint8 {
	if v>>24 == 0 {
		return uint8(v >> 16) // #nosec G115 -- the check above keeps it below 256.
	}

	return uint8(^(v >> 31)) // #nosec G115 -- 0 for negative values, 255 for large ones.
}
