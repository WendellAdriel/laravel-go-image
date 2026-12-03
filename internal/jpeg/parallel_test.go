package jpeg

import (
	"bytes"
	"image"
	"image/color"
	stdjpeg "image/jpeg"
	"runtime"
	"testing"
)

// gradient returns a smooth image large enough to encode in stripes.
func gradient(width, height int) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			m.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 255 / width), G: uint8(y * 255 / height), B: uint8((x + y) % 256), A: 255})
		}
	}

	return m
}

// TestStripesDecodeLikeOneScan encodes in parallel stripes with restart
// markers and checks the standard library reads back the same pixels as
// from a single-scan encoding.
func TestStripesDecodeLikeOneScan(t *testing.T) {
	if runtime.GOMAXPROCS(0) < 2 {
		t.Skip("needs two CPUs to encode in stripes")
	}
	source := gradient(1000, 700)

	var striped bytes.Buffer
	if err := Encode(&striped, source, &Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(striped.Bytes(), []byte{0xff, driMarker}) {
		t.Fatal("no DRI marker, want the image encoded in stripes")
	}
	decoded, err := stdjpeg.Decode(bytes.NewReader(striped.Bytes()))
	if err != nil {
		t.Fatal(err)
	}

	previous := runtime.GOMAXPROCS(1)
	var single bytes.Buffer
	err = Encode(&single, source, &Options{Quality: 90})
	runtime.GOMAXPROCS(previous)
	if err != nil {
		t.Fatal(err)
	}
	reference, err := stdjpeg.Decode(bytes.NewReader(single.Bytes()))
	if err != nil {
		t.Fatal(err)
	}

	for y := 0; y < 700; y += 7 {
		for x := 0; x < 1000; x += 7 {
			a, b := decoded.At(x, y).(color.YCbCr), reference.At(x, y).(color.YCbCr)
			if a != b {
				t.Fatalf("pixel %d,%d = %v striped and %v in one scan", x, y, a, b)
			}
		}
	}
}

// TestDecodeMatchesTheStandardLibrary decodes a baseline file with the
// parallel reconstruction and, on one CPU, block by block as it reads, and
// compares every pixel with the standard library.
func TestDecodeMatchesTheStandardLibrary(t *testing.T) {
	var buf bytes.Buffer
	if err := stdjpeg.Encode(&buf, gradient(333, 250), &stdjpeg.Options{Quality: 80}); err != nil {
		t.Fatal(err)
	}
	theirs, err := stdjpeg.Decode(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	b := theirs.(*image.YCbCr)

	for _, procs := range []int{4, 1} {
		previous := runtime.GOMAXPROCS(procs)
		ours, err := Decode(bytes.NewReader(buf.Bytes()))
		runtime.GOMAXPROCS(previous)
		if err != nil {
			t.Fatal(err)
		}
		a := ours.(*image.YCbCr)
		if !bytes.Equal(a.Y, b.Y) || !bytes.Equal(a.Cb, b.Cb) || !bytes.Equal(a.Cr, b.Cr) {
			t.Fatalf("decoded planes on %d CPUs differ from the standard library's", procs)
		}
	}
}

// TestZeroHeightRoundTrips encodes and decodes an image with no rows,
// which the standard library accepts.
func TestZeroHeightRoundTrips(t *testing.T) {
	var buf bytes.Buffer
	if err := Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 10, 0)), nil); err != nil {
		t.Fatal(err)
	}
	decoded, err := Decode(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	reference, err := stdjpeg.Decode(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds() != reference.Bounds() {
		t.Fatalf("bounds = %v, want the standard library's %v", decoded.Bounds(), reference.Bounds())
	}
}

// TestQuantizeMatchesDivision checks the reciprocal quantizer against div
// for every quantization entry, around zero, and up to past the largest
// coefficient fdct produces.
func TestQuantizeMatchesDivision(t *testing.T) {
	var e encoder
	for i := range e.quant {
		for j := range e.quant[i] {
			e.quant[i][j] = uint8(1 + (i*blockSize+j)*2%255)
		}
	}
	e.quant[0][0], e.quant[0][1], e.quant[1][0] = 1, 255, 254
	e.setReciprocals()

	for q := range quantIndex(nQuantIndex) {
		for zig := range blockSize {
			divisor := 8 * int32(e.quant[q][zig])
			for a := int32(-1 << 21); a <= 1<<21; a += 1 + (a&0xff)*37 {
				if got, want := quantize(a, int64(divisor/2), e.reciprocals[q][zig]), div(a, divisor); got != want {
					t.Fatalf("quantize(%d) by %d = %d, want %d", a, divisor, got, want)
				}
			}
			for a := -4 * divisor; a <= 4*divisor; a++ {
				if got, want := quantize(a, int64(divisor/2), e.reciprocals[q][zig]), div(a, divisor); got != want {
					t.Fatalf("quantize(%d) by %d = %d, want %d", a, divisor, got, want)
				}
			}
		}
	}
}

// TestOpaqueNRGBAConvertsLikeTheStandardLibrary converts every 8-bit color
// level per channel, including the extremes that need clamping.
func TestOpaqueNRGBAConvertsLikeTheStandardLibrary(t *testing.T) {
	m := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	var y, cb, cr block
	// Each mask turns some channels on; together the four passes cover
	// every level from 0 to 255 in those channels.
	for _, mask := range [][3]uint8{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {1, 1, 0}, {1, 0, 1}, {0, 1, 1}, {1, 1, 1}} {
		for base := 0; base < 256; base += 64 {
			for i := range 64 {
				level := uint8(base + i)
				m.SetNRGBA(i%8, i/8, color.NRGBA{R: level * mask[0], G: level * mask[1], B: level * mask[2], A: 255})
			}
			opaqueNRGBAToYCbCr(m, image.Point{}, &y, &cb, &cr)
			for i := range 64 {
				c := m.NRGBAAt(i%8, i/8)
				wy, wcb, wcr := color.RGBToYCbCr(c.R, c.G, c.B)
				if y[i] != int32(wy) || cb[i] != int32(wcb) || cr[i] != int32(wcr) {
					t.Fatalf("%v converted to %d %d %d, want %d %d %d", c, y[i], cb[i], cr[i], wy, wcb, wcr)
				}
			}
		}
	}
}
