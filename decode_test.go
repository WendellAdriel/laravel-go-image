package image_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	stdimage "image"
	"image/color"
	"image/gif"

	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/storage"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	image "github.com/WendellAdriel/laravel-go-image"
)

var (
	red    = image.Color{R: 255, A: 255}
	green  = image.Color{G: 255, A: 255}
	blue   = image.Color{B: 255, A: 255}
	yellow = image.Color{R: 255, G: 255, A: 255}
)

type photoForm struct {
	Photo *web.Upload `json:"photo"`
}

func fixture(t testing.TB, name string) []byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", name)) // #nosec G304 -- test fixtures.
	if err != nil {
		t.Fatal(err)
	}

	return data
}

// assertColor allows a small difference for lossy formats.
func assertColor(t testing.TB, img *image.Image, x, y int, want image.Color) {
	t.Helper()

	got := img.ColorAt(x, y)
	for _, pair := range [][2]uint8{{got.R, want.R}, {got.G, want.G}, {got.B, want.B}, {got.A, want.A}} {
		if diff := int(pair[0]) - int(pair[1]); diff < -12 || diff > 12 {
			t.Fatalf("ColorAt(%d, %d) = %v, want %v", x, y, got, want)
		}
	}
}

func assertQuadrants(t testing.TB, img *image.Image) {
	t.Helper()

	if img.Width() != 64 || img.Height() != 48 {
		t.Fatalf("size = %dx%d, want 64x48", img.Width(), img.Height())
	}
	assertColor(t, img, 8, 8, red)
	assertColor(t, img, 56, 8, green)
	assertColor(t, img, 8, 40, blue)
	assertColor(t, img, 56, 40, yellow)
}

func TestOpenReadsEveryDecodableFormat(t *testing.T) {
	formats := map[string]image.Format{
		"quadrants.jpg":  image.JPEG,
		"quadrants.png":  image.PNG,
		"quadrants.webp": image.WEBP,
		"quadrants.bmp":  image.BMP,
		"quadrants.tiff": image.TIFF,
	}
	for name, format := range formats {
		t.Run(name, func(t *testing.T) {
			img, err := image.New().Open("testdata/" + name)
			if err != nil {
				t.Fatal(err)
			}

			assertQuadrants(t, img)
			if origin := img.Origin(); origin.Format != format || origin.Path != "testdata/"+name {
				t.Fatalf("origin = %+v, want %s from testdata/%s", origin, format, name)
			}
		})
	}
}

func TestEverySourceDecodes(t *testing.T) {
	png := fixture(t, "quadrants.png")
	m := image.New()

	decoded, err := m.Decode(png)
	if err != nil {
		t.Fatal(err)
	}
	read, err := m.Read(bytes.NewReader(png))
	if err != nil {
		t.Fatal(err)
	}
	fromBase64, err := m.Base64(base64.StdEncoding.EncodeToString(png))
	if err != nil {
		t.Fatal(err)
	}
	fromDataURI, err := m.DataURI("data:image/png;base64," + base64.StdEncoding.EncodeToString(png))
	if err != nil {
		t.Fatal(err)
	}

	for _, img := range []*image.Image{decoded, read, fromBase64, fromDataURI, m.FromImage(decoded)} {
		assertQuadrants(t, img)
	}
	if decoded.Origin().Format != image.PNG {
		t.Fatalf("origin format = %q, want png", decoded.Origin().Format)
	}

	var std stdimage.Image = decoded
	if got := color.NRGBAModel.Convert(std.At(56, 40)); got != (color.NRGBA{R: 255, G: 255, A: 255}) {
		t.Fatalf("At(56, 40) = %v, want yellow", got)
	}
}

func TestUploadsAndDisksDecode(t *testing.T) {
	png := fixture(t, "quadrants.png")
	client := newApp(t, image.New(), laraveltest.FakeDisk(), withRoutes(func(route *routing.Router) {
		route.Post("/upload", func(r *web.Request) *web.Response {
			form, err := r.Bind[photoForm]()
			if err != nil {
				return web.Fail(err)
			}
			img, err := image.From(r).Upload(form.Photo)
			if err != nil {
				return web.Fail(err)
			}

			return web.JSON(img.Size())
		})
		route.Get("/disk", func(r *web.Request) *web.Response {
			if err := storage.Put(r, "photos/quadrants.png", png); err != nil {
				return web.Fail(err)
			}
			img, err := image.From(r).Load(r, storage.From(r), "photos/quadrants.png")
			if err != nil {
				return web.Fail(err)
			}

			return web.JSON(img.Size())
		})
	}))

	client.Upload("/upload", nil, webtest.File{Field: "photo", Name: "photo.png", Content: fixture(t, "quadrants.png")}).
		AssertOK().AssertJSON(stdimage.Pt(64, 48))
	client.Get("/disk").AssertOK().AssertJSON(stdimage.Pt(64, 48))
}

func TestDecodingErrors(t *testing.T) {
	m := image.New()

	if _, err := m.Open("testdata/missing.png"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Open(missing) = %v, want fs.ErrNotExist", err)
	}
	if _, err := m.Decode([]byte("not an image")); !errors.Is(err, image.ErrDecoder) {
		t.Errorf("Decode(text) = %v, want ErrDecoder", err)
	}
	if _, err := m.Decode(fixture(t, "quadrants.png")[:60]); !errors.Is(err, image.ErrDecoder) {
		t.Errorf("Decode(truncated) = %v, want ErrDecoder", err)
	}
	if _, err := m.Base64("!!!"); !errors.Is(err, image.ErrDecoder) {
		t.Errorf("Base64(invalid) = %v, want ErrDecoder", err)
	}
	if _, err := m.DataURI("image/png;base64,AAAA"); !errors.Is(err, image.ErrDecoder) {
		t.Errorf("DataURI(no scheme) = %v, want ErrDecoder", err)
	}
	for _, name := range []string{"quadrants.avif", "quadrants.heic"} {
		if _, err := m.Open("testdata/" + name); !errors.Is(err, image.ErrNotSupported) {
			t.Errorf("Open(%s) = %v, want ErrNotSupported", name, err)
		}
	}
}

func TestAutoOrientationFollowsExif(t *testing.T) {
	oriented, err := image.New().Open("testdata/oriented.jpg")
	if err != nil {
		t.Fatal(err)
	}
	assertQuadrants(t, oriented)

	exif := oriented.Exif()
	if exif["IFD0.Make"] != "Laravel" || exif["IFD0.Orientation"] != 1 {
		t.Fatalf("Exif() = %v, want Make Laravel and Orientation 1 once upright", exif)
	}

	stored, err := image.New(func(cfg *image.Config) { cfg.AutoOrientation = false }).Open("testdata/oriented.jpg")
	if err != nil {
		t.Fatal(err)
	}
	if stored.Width() != 48 || stored.Height() != 64 {
		t.Fatalf("size = %dx%d, want the stored 48x64", stored.Width(), stored.Height())
	}
}

func TestAnimationsKeepTheirFrames(t *testing.T) {
	img, err := image.New().Open("testdata/animation.gif")
	if err != nil {
		t.Fatal(err)
	}

	frames := img.Frames()
	if !img.IsAnimated() || len(frames) != 3 || img.Loops() != 0 {
		t.Fatalf("animated %v, %d frames, %d loops; want 3 frames looping forever", img.IsAnimated(), len(frames), img.Loops())
	}
	for i, want := range []image.Color{red, green, blue} {
		if got := image.Color(frames[i].Image.NRGBAAt(5, 5)); got != want {
			t.Errorf("frame %d color = %v, want %v", i, got, want)
		}
		if delay := time.Duration(i+1) * 100 * time.Millisecond; frames[i].Delay != delay {
			t.Errorf("frame %d delay = %v, want %v", i, frames[i].Delay, delay)
		}
	}

	still, err := image.New(func(cfg *image.Config) { cfg.DecodeAnimation = false }).Open("testdata/animation.gif")
	if err != nil {
		t.Fatal(err)
	}
	if still.IsAnimated() || len(still.Frames()) != 1 {
		t.Fatalf("got %d frames, want only the first", len(still.Frames()))
	}
}

func TestCanvasIsTransparent(t *testing.T) {
	canvas := image.New().Canvas(30, 20)
	if canvas.Err() != nil || canvas.Width() != 30 || canvas.Height() != 20 || canvas.ColorAt(5, 5) != (image.Color{}) {
		t.Fatalf("canvas = %dx%d, %v, err %v; want a transparent 30x20", canvas.Width(), canvas.Height(), canvas.ColorAt(5, 5), canvas.Err())
	}

	if err := image.New().Canvas(0, 10).Err(); err == nil {
		t.Fatal("Canvas(0, 10) succeeded, want an error")
	}
}

func encodeGIF(t testing.TB, animation *gif.GIF) []byte {
	t.Helper()

	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, animation); err != nil {
		t.Fatal(err)
	}

	return buf.Bytes()
}

func TestAnimationsFollowFrameDisposal(t *testing.T) {
	palette := color.Palette{color.Transparent, red, green, blue}
	frame := func(x int, index uint8) *stdimage.Paletted {
		p := stdimage.NewPaletted(stdimage.Rect(x, 0, x+1, 1), palette)
		p.Pix[0] = index

		return p
	}
	full := stdimage.NewPaletted(stdimage.Rect(0, 0, 4, 1), palette)
	for i := range full.Pix {
		full.Pix[i] = 1
	}

	img, err := image.New().Decode(encodeGIF(t, &gif.GIF{
		Image:    []*stdimage.Paletted{full, frame(0, 2), frame(3, 3)},
		Delay:    []int{1, 1, 1},
		Disposal: []byte{gif.DisposalBackground, gif.DisposalPrevious, gif.DisposalNone},
		Config:   stdimage.Config{ColorModel: palette, Width: 4, Height: 1},
	}))
	if err != nil {
		t.Fatal(err)
	}

	frames := img.Frames()
	checks := []struct {
		frame, x int
		want     image.Color
	}{
		{0, 1, red},
		{1, 0, green},
		{1, 1, image.Color{}},
		{2, 0, image.Color{}},
		{2, 3, blue},
	}
	for _, check := range checks {
		if got := image.Color(frames[check.frame].Image.NRGBAAt(check.x, 0)); got != check.want {
			t.Errorf("frame %d pixel %d = %v, want %v", check.frame, check.x, got, check.want)
		}
	}
}

func TestImagesTooLargeForMemoryAreRefused(t *testing.T) {
	palette := color.Palette{color.Transparent, red}
	bomb := encodeGIF(t, &gif.GIF{
		Image:  []*stdimage.Paletted{stdimage.NewPaletted(stdimage.Rect(0, 0, 1, 1), palette)},
		Delay:  []int{1},
		Config: stdimage.Config{ColorModel: palette, Width: 9000, Height: 9000},
	})

	if _, err := image.New().Decode(bomb); !errors.Is(err, image.ErrDecoder) {
		t.Fatalf("Decode(9000x9000 GIF) = %v, want ErrDecoder", err)
	}
}

func TestTextSourcesAcceptTheirVariants(t *testing.T) {
	png := fixture(t, "quadrants.png")
	m := image.New()

	unpadded, err := m.Base64(base64.RawStdEncoding.EncodeToString(png))
	if err != nil {
		t.Fatal(err)
	}
	escaped, err := m.DataURI("data:image/png," + url.PathEscape(string(png)))
	if err != nil {
		t.Fatal(err)
	}

	assertQuadrants(t, unpadded)
	assertQuadrants(t, escaped)
}

func TestFormatOf(t *testing.T) {
	names := map[string]image.Format{
		"webp":           image.WEBP,
		"JPG":            image.JPEG,
		".jpeg":          image.JPEG,
		"image/png":      image.PNG,
		"image/jpg":      image.JPEG,
		"image/x-ms-bmp": image.BMP,
		"photos/cat.gif": image.GIF,
		"scan.TIF":       image.TIFF,
	}
	for name, want := range names {
		if got, err := image.FormatOf(name); err != nil || got != want {
			t.Errorf("FormatOf(%q) = %q, %v; want %q", name, got, err, want)
		}
	}

	if _, err := image.FormatOf("notes.txt"); !errors.Is(err, image.ErrNotSupported) {
		t.Errorf("FormatOf(notes.txt) = %v, want ErrNotSupported", err)
	}
	if image.JPEG.MediaType() != "image/jpeg" || image.JPEG.Extension() != "jpg" {
		t.Errorf("JPEG = %s, .%s; want image/jpeg, .jpg", image.JPEG.MediaType(), image.JPEG.Extension())
	}
}

func TestUndecodableUploadsAreUnprocessable(t *testing.T) {
	client := newApp(t, image.New(), withRoutes(func(route *routing.Router) {
		route.Post("/upload", func(r *web.Request) *web.Response {
			form, err := r.Bind[photoForm]()
			if err != nil {
				return web.Fail(err)
			}
			if _, err := image.From(r).Upload(form.Photo); err != nil {
				return web.Fail(err)
			}

			return web.NoContent()
		})
	}))

	client.Upload("/upload", nil, webtest.File{Field: "photo", Name: "photo.png", Content: []byte("not an image")}).
		AssertStatus(http.StatusUnprocessableEntity)
	client.Upload("/upload", nil, webtest.File{Field: "photo", Name: "photo.avif", Content: fixture(t, "quadrants.avif")}).
		AssertStatus(http.StatusUnsupportedMediaType)
}

func TestTheBackgroundComesFromTheConfig(t *testing.T) {
	img := image.New(func(cfg *image.Config) { cfg.BackgroundColor = "f00" }).Canvas(1, 1)
	if img.Background() != red {
		t.Fatalf("Background() = %v, want the configured red", img.Background())
	}

	if img.SetBackground("00f").Background() != blue {
		t.Fatalf("Background() = %v after SetBackground, want blue", img.Background())
	}
	if img.SetBackground("nope").Err() == nil {
		t.Fatal("SetBackground(nope) kept no error")
	}
}
