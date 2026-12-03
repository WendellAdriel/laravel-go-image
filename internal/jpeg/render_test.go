package jpeg

import (
	"bytes"
	"image"
	"image/color"
	stdjpeg "image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

// TestRenderMatchesTheStandardLibrary renders every fixture at full size
// and compares each pixel with image/jpeg's decoding, and renders smaller
// scales and compares them with the average of the pixels they cover.
func TestRenderMatchesTheStandardLibrary(t *testing.T) {
	files, err := filepath.Glob("testdata/*.jpg")
	if err != nil || len(files) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			coefficients, decoded, err := DecodeLazy(data)
			if err != nil {
				t.Fatal(err)
			}
			if coefficients == nil {
				t.Fatalf("decoded as %T, want coefficients to render", decoded)
			}
			want, err := stdjpeg.Decode(bytesReader(data))
			if err != nil {
				t.Fatal(err)
			}

			full := coefficients.Render(1, image.Rectangle{Max: coefficients.Size(1)})
			if full.Rect != want.Bounds() {
				t.Fatalf("bounds = %v, want %v", full.Rect, want.Bounds())
			}
			for y := range full.Rect.Dy() {
				for x := range full.Rect.Dx() {
					r, g, b, _ := want.At(x, y).RGBA()
					w := color.NRGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 255}
					if got := full.NRGBAAt(x, y); got != w {
						t.Fatalf("pixel %d,%d = %v, want %v", x, y, got, w)
					}
				}
			}

			for _, scale := range []int{2, 4, 8} {
				small := coefficients.Render(scale, image.Rectangle{Max: coefficients.Size(scale)})
				size := image.Pt((full.Rect.Dx()+scale-1)/scale, (full.Rect.Dy()+scale-1)/scale)
				if small.Rect.Size() != size {
					t.Fatalf("scale %d size = %v, want %v", scale, small.Rect.Size(), size)
				}
				// Compare whole areas only: edge areas average fewer pixels.
				for y := range full.Rect.Dy() / scale {
					for x := range full.Rect.Dx() / scale {
						avg := average(full, image.Rect(x*scale, y*scale, (x+1)*scale, (y+1)*scale))
						got := small.NRGBAAt(x, y)
						for c, pair := range [][2]uint8{{got.R, avg.R}, {got.G, avg.G}, {got.B, avg.B}} {
							if diff := int(pair[0]) - int(pair[1]); diff < -40 || diff > 40 {
								t.Fatalf("scale %d pixel %d,%d channel %d = %d, want about %d", scale, x, y, c, pair[0], pair[1])
							}
						}
					}
				}
			}
		})
	}
}

func average(m *image.NRGBA, area image.Rectangle) color.NRGBA {
	var r, g, b, n int
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			c := m.NRGBAAt(x, y)
			r, g, b, n = r+int(c.R), g+int(c.G), b+int(c.B), n+1
		}
	}

	return color.NRGBA{R: uint8(r / n), G: uint8(g / n), B: uint8(b / n), A: 255}
}

func bytesReader(data []byte) *bytes.Reader { return bytes.NewReader(data) }

// TestRenderAreaMatchesTheWholeImage renders areas that start and end
// inside blocks and checks each equals the same area of a whole render.
func TestRenderAreaMatchesTheWholeImage(t *testing.T) {
	files, _ := filepath.Glob("testdata/*.jpg")
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		coefficients, _, err := DecodeLazy(data)
		if err != nil {
			t.Fatal(err)
		}
		for _, scale := range []int{1, 2, 4, 8} {
			whole := coefficients.Render(scale, image.Rectangle{Max: coefficients.Size(scale)})
			size := coefficients.Size(scale)
			area := image.Rect(size.X/3, size.Y/4, size.X-size.X/5, size.Y)
			got := coefficients.Render(scale, area)
			if got.Rect.Size() != area.Size() {
				t.Fatalf("%s scale %d: size = %v, want %v", file, scale, got.Rect.Size(), area.Size())
			}
			for y := range area.Dy() {
				for x := range area.Dx() {
					if a, b := got.NRGBAAt(x, y), whole.NRGBAAt(area.Min.X+x, area.Min.Y+y); a != b {
						t.Fatalf("%s scale %d: pixel %d,%d = %v, want %v", file, scale, x, y, a, b)
					}
				}
			}
		}
	}
}
