package png

import (
	"bytes"
	"image"
	"image/color"
	stdpng "image/png"
	"runtime"
	"testing"
)

// TestDecodeBytesMatchesTheStandardLibrary decodes images whose data spans
// many IDAT chunks and readahead blocks, on one CPU and on several, in
// each common color type, and compares every pixel with image/png.
func TestDecodeBytesMatchesTheStandardLibrary(t *testing.T) {
	bounds := image.Rect(0, 0, 523, 301)
	noisy := func(i int) uint8 { return uint8(i*7919 + i/523*31) }
	sources := map[string]image.Image{}
	rgb := image.NewRGBA(bounds)
	nrgba := image.NewNRGBA(bounds)
	gray := image.NewGray(bounds)
	for i := range bounds.Dx() * bounds.Dy() {
		x, y := i%bounds.Dx(), i/bounds.Dx()
		rgb.SetRGBA(x, y, color.RGBA{R: noisy(i), G: noisy(i + 1), B: noisy(i + 2), A: 255})
		nrgba.SetNRGBA(x, y, color.NRGBA{R: noisy(i), G: noisy(i + 3), B: noisy(i + 5), A: noisy(i + 9)})
		gray.SetGray(x, y, color.Gray{Y: noisy(i)})
	}
	sources["rgb"], sources["rgba"], sources["gray"] = rgb, nrgba, gray

	for name, source := range sources {
		var buf bytes.Buffer
		if err := stdpng.Encode(&buf, source); err != nil {
			t.Fatal(err)
		}
		want, err := stdpng.Decode(bytes.NewReader(buf.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		for _, procs := range []int{4, 1} {
			previous := runtime.GOMAXPROCS(procs)
			got, err := DecodeBytes(buf.Bytes())
			runtime.GOMAXPROCS(previous)
			if err != nil {
				t.Fatalf("%s on %d CPUs: %v", name, procs, err)
			}
			for y := range bounds.Dy() {
				for x := range bounds.Dx() {
					a := color.NRGBAModel.Convert(got.At(x, y))
					b := color.NRGBAModel.Convert(want.At(x, y))
					if a != b {
						t.Fatalf("%s on %d CPUs: pixel %d,%d = %v, want %v", name, procs, x, y, a, b)
					}
				}
			}
		}
	}
}

// TestDecodeBytesRejectsDamagedData flips a byte in the image data, which
// a checksum catches, and cuts the file short.
func TestDecodeBytesRejectsDamagedData(t *testing.T) {
	var buf bytes.Buffer
	if err := stdpng.Encode(&buf, image.NewGray(image.Rect(0, 0, 300, 300))); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	damaged := bytes.Clone(data)
	damaged[len(damaged)/2] ^= 0xff
	for name, input := range map[string][]byte{"damaged": damaged, "short": data[:len(data)/2]} {
		if _, err := DecodeBytes(input); err == nil {
			t.Errorf("%s: decoded without an error", name)
		}
	}
}
