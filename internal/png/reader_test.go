package png

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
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

// TestDecodeBytesAcceptsWhatTheStandardLibraryAccepts changes the zlib
// stream in the image data and checks that DecodeBytes accepts or rejects
// each file as image/png does, on one CPU and on several.
func TestDecodeBytesAcceptsWhatTheStandardLibraryAccepts(t *testing.T) {
	var buf bytes.Buffer
	if err := stdpng.Encode(&buf, image.NewGray(image.Rect(0, 0, 300, 300))); err != nil {
		t.Fatal(err)
	}
	streams := map[string]func(zlib []byte) []byte{
		"unchanged":        func(zlib []byte) []byte { return zlib },
		"without checksum": func(zlib []byte) []byte { return zlib[:len(zlib)-4] },
		"half a checksum":  func(zlib []byte) []byte { return zlib[:len(zlib)-2] },
		"padded":           func(zlib []byte) []byte { return append(bytes.Clone(zlib), 0, 0, 0, 0) },
	}
	for name, change := range streams {
		data := withIDAT(t, buf.Bytes(), change)
		_, want := stdpng.Decode(bytes.NewReader(data))
		for _, procs := range []int{4, 1} {
			previous := runtime.GOMAXPROCS(procs)
			_, err := DecodeBytes(data)
			runtime.GOMAXPROCS(previous)
			if (err == nil) != (want == nil) {
				t.Errorf("%s on %d CPUs: error %v, image/png's %v", name, procs, err, want)
			}
		}
	}
}

// withIDAT returns the PNG file data with its single IDAT chunk's content
// replaced by what change returns for it.
func withIDAT(t *testing.T, data []byte, change func([]byte) []byte) []byte {
	t.Helper()
	out := bytes.Clone(data[:8])
	for at := 8; at < len(data); {
		length := int(binary.BigEndian.Uint32(data[at:]))
		kind, content := data[at+4:at+8], data[at+8:at+8+length]
		if string(kind) == "IDAT" {
			content = change(content)
		}
		out = binary.BigEndian.AppendUint32(out, uint32(len(content)))
		out = append(out, kind...)
		out = append(out, content...)
		out = binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(append(bytes.Clone(kind), content...)))
		at += 12 + length
	}
	if bytes.Count(out, []byte("IDAT")) != 1 {
		t.Fatal("the test image needs exactly one IDAT chunk")
	}

	return out
}
