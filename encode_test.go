package image_test

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	image "github.com/WendellAdriel/laravel-go-image"
)

func open(t testing.TB, name string) *image.Image {
	t.Helper()

	img, err := image.New().Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}

	return img
}

func TestEncodeRoundTripsEveryEncodableFormat(t *testing.T) {
	for _, format := range []image.Format{image.JPEG, image.PNG, image.GIF, image.WEBP, image.BMP, image.TIFF} {
		t.Run(string(format), func(t *testing.T) {
			encoded, err := open(t, "quadrants.png").Encode(format, image.Quality(100))
			if err != nil {
				t.Fatal(err)
			}
			if encoded.Format() != format || encoded.MediaType() != format.MediaType() {
				t.Fatalf("encoded as %s (%s), want %s", encoded.Format(), encoded.MediaType(), format)
			}

			decoded, err := image.New().Decode(encoded.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			assertQuadrants(t, decoded)
			if format == image.WEBP && decoded.ColorAt(8, 8) != red {
				t.Fatalf("WebP at quality 100 decoded %v, want the lossless %v", decoded.ColorAt(8, 8), red)
			}
			if decoded.Origin().Format != format {
				t.Fatalf("decoded format = %s, want %s", decoded.Origin().Format, format)
			}
		})
	}
}

func TestEncodeChoosesTheOriginFormatThenJPEG(t *testing.T) {
	fromWebP, err := open(t, "quadrants.webp").Encode("")
	if err != nil {
		t.Fatal(err)
	}
	fromCanvas, err := image.New().Canvas(4, 4).Encode("")
	if err != nil {
		t.Fatal(err)
	}

	if fromWebP.Format() != image.WEBP || fromCanvas.Format() != image.JPEG {
		t.Fatalf("got %s and %s, want webp for a WebP file and jpeg for a canvas", fromWebP.Format(), fromCanvas.Format())
	}
	if !strings.HasPrefix(fromWebP.DataURI(), "data:image/webp;base64,UklGR") {
		t.Fatalf("DataURI() = %.40s, want a WebP data URI", fromWebP.DataURI())
	}
}

func TestQualityShrinksJPEGsAndIsValidated(t *testing.T) {
	img := open(t, "oriented.jpg")
	low, err := img.Encode(image.JPEG, image.Quality(5))
	if err != nil {
		t.Fatal(err)
	}
	high, err := img.Encode(image.JPEG, image.Quality(100))
	if err != nil {
		t.Fatal(err)
	}
	if len(low.Bytes()) >= len(high.Bytes()) {
		t.Fatalf("quality 5 is %d bytes and 100 is %d, want quality 5 smaller", len(low.Bytes()), len(high.Bytes()))
	}

	for _, quality := range []int{-1, 101} {
		if _, err := img.Encode(image.JPEG, image.Quality(quality)); err == nil {
			t.Errorf("Quality(%d) succeeded, want an error", quality)
		}
	}
	if _, err := img.Encode(image.AVIF); !errors.Is(err, image.ErrNotSupported) {
		t.Errorf("Encode(AVIF) = %v, want ErrNotSupported", err)
	}
}

func TestFormatsWithoutTransparencyUseTheBackground(t *testing.T) {
	img := open(t, "transparent.png").SetBackground("00f")

	for _, format := range []image.Format{image.JPEG, image.BMP, image.GIF} {
		encoded, err := img.Encode(format)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := image.New().Decode(encoded.Bytes())
		if err != nil {
			t.Fatal(err)
		}

		assertColor(t, decoded, 3, 5, red)
		if format == image.GIF {
			if decoded.ColorAt(16, 5) != (image.Color{}) {
				t.Fatalf("GIF pixel = %v, want it still transparent", decoded.ColorAt(16, 5))
			}

			continue
		}
		assertColor(t, decoded, 16, 5, blue)
	}

	png, err := img.Encode(image.PNG)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := image.New().Decode(png.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if decoded.ColorAt(16, 5) != (image.Color{}) {
		t.Fatalf("PNG pixel = %v, want it still transparent", decoded.ColorAt(16, 5))
	}
}

func TestAnimatedGIFsRoundTrip(t *testing.T) {
	encoded, err := open(t, "animation.gif").Encode(image.GIF)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := image.New().Decode(encoded.Bytes())
	if err != nil {
		t.Fatal(err)
	}

	frames := decoded.Frames()
	if len(frames) != 3 || decoded.Loops() != 0 || frames[2].Delay != 300*time.Millisecond {
		t.Fatalf("got %d frames, %d loops, last delay %v; want 3 frames looping forever, 300ms last", len(frames), decoded.Loops(), frames[2].Delay)
	}
	if got := image.Color(frames[1].Image.NRGBAAt(5, 5)); got != green {
		t.Fatalf("frame 1 = %v, want green", got)
	}
}

func TestSaveWritesByExtensionOrToTheOrigin(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "photo.png")
	if err := os.WriteFile(source, fixture(t, "quadrants.png"), 0o600); err != nil {
		t.Fatal(err)
	}
	img, err := image.New().Open(source)
	if err != nil {
		t.Fatal(err)
	}

	if err := img.Save(filepath.Join(dir, "photo.webp")); err != nil {
		t.Fatal(err)
	}
	if err := img.Save(""); err != nil {
		t.Fatal(err)
	}

	for name, format := range map[string]image.Format{"photo.webp": image.WEBP, "photo.png": image.PNG} {
		saved, err := image.New().Open(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if saved.Origin().Format != format {
			t.Errorf("%s holds %s, want %s", name, saved.Origin().Format, format)
		}
	}

	upload := filepath.Join(dir, "upload")
	if err := os.WriteFile(upload, fixture(t, "quadrants.png"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := open(t, "quadrants.png").Save(upload); !errors.Is(err, image.ErrNotSupported) {
		t.Errorf("Save(upload) = %v, want ErrNotSupported for a path without an extension", err)
	}
	extensionless, err := image.New().Open(upload)
	if err != nil {
		t.Fatal(err)
	}
	if err := extensionless.Save(""); err != nil {
		t.Errorf("Save(\"\") on a file without an extension = %v, want it saved as its origin format", err)
	}

	if err := image.New().Canvas(2, 2).Save(""); err == nil {
		t.Error("Save(\"\") on a canvas succeeded, want an error about the missing path")
	}
	if err := img.Save(filepath.Join(dir, "photo.txt")); !errors.Is(err, image.ErrNotSupported) {
		t.Errorf("Save(photo.txt) = %v, want ErrNotSupported", err)
	}
}

func TestStoreAndResponse(t *testing.T) {
	png := fixture(t, "quadrants.png")
	client := newApp(t, image.New(), laraveltest.FakeDisk(), withRoutes(func(route *routing.Router) {
		route.Get("/store", func(r *web.Request) *web.Response {
			img, err := image.From(r).Decode(png)
			if err != nil {
				return web.Fail(err)
			}
			if err := img.Store(r, storage.From(r), "thumbs/photo.jpg", image.Quality(60)); err != nil {
				return web.Fail(err)
			}

			return web.NoContent()
		})
		route.Get("/show/{format?}", func(r *web.Request) *web.Response {
			img, err := image.From(r).Decode(png)
			if err != nil {
				return web.Fail(err)
			}

			return image.Response(img, image.Format(r.PathValue("format")))
		})
		route.Get("/broken", func(r *web.Request) *web.Response {
			return image.Response(image.From(r).Canvas(2, 2).SetBackground("nope"), image.PNG)
		})
	}))

	client.Get("/store").AssertNoContent()
	data, err := storage.Get(client.Context(), "thumbs/photo.jpg")
	if err != nil {
		t.Fatal(err)
	}
	stored, err := image.New().Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Origin().Format != image.JPEG {
		t.Fatalf("stored %s, want jpeg", stored.Origin().Format)
	}

	client.Get("/show/webp").AssertOK().AssertHeader("Content-Type", "image/webp")
	client.Get("/show/JPG").AssertOK().AssertHeader("Content-Type", "image/jpeg")
	client.Get("/show").AssertOK().AssertHeader("Content-Type", "image/png")
	client.Get("/show/avif").AssertStatus(http.StatusUnsupportedMediaType)
	client.Get("/broken").AssertStatus(http.StatusInternalServerError)
}
