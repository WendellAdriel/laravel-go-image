package raster

import (
	"image"
	"image/color"
	"testing"
)

// TestYCbCrConvertsLikeTheStandardLibrary converts every subsample ratio,
// at an odd offset, and compares with color.YCbCrToRGB.
func TestYCbCrConvertsLikeTheStandardLibrary(t *testing.T) {
	ratios := []image.YCbCrSubsampleRatio{
		image.YCbCrSubsampleRatio444, image.YCbCrSubsampleRatio422, image.YCbCrSubsampleRatio420,
		image.YCbCrSubsampleRatio440, image.YCbCrSubsampleRatio411, image.YCbCrSubsampleRatio410,
	}
	for _, ratio := range ratios {
		full := image.NewYCbCr(image.Rect(0, 0, 37, 23), ratio)
		for i := range full.Y {
			full.Y[i] = uint8(i * 7)
		}
		for i := range full.Cb {
			full.Cb[i], full.Cr[i] = uint8(i*13), uint8(255-i*5)
		}
		src := full.SubImage(image.Rect(3, 5, 37, 23)).(*image.YCbCr)

		got := ToNRGBA(src)
		for y := 5; y < 23; y++ {
			for x := 3; x < 37; x++ {
				r, g, b := color.YCbCrToRGB(src.Y[src.YOffset(x, y)], src.Cb[src.COffset(x, y)], src.Cr[src.COffset(x, y)])
				if want := (color.NRGBA{R: r, G: g, B: b, A: 255}); got.NRGBAAt(x-3, y-5) != want {
					t.Fatalf("%v at %d,%d = %v, want %v", ratio, x, y, got.NRGBAAt(x-3, y-5), want)
				}
			}
		}
	}
}
