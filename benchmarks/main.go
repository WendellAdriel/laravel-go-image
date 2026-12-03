// Command benchmarks compares this package with Intervention Image on PHP.
//
//	go run . prepare inputs    # writes photo.jpg, photo.png, logo.png, and font.ttf
//	go run . run inputs        # prints each operation's median time as JSON
//	go run . chart 'go-*.json' 'php-*.json' ../art
//
// chart takes each operation's median across the files a pattern matches.
// run.sh runs all three steps, three runs of each side.
package main

import (
	"encoding/json"
	"fmt"
	stdimage "image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"time"

	"golang.org/x/image/font/gofont/goregular"

	image "github.com/WendellAdriel/laravel-go-image"
)

func main() {
	if len(os.Args) < 3 {
		fail(fmt.Errorf("usage: go run . prepare|run <inputs> or go run . chart <go pattern> <php pattern> <dir>"))
	}

	var err error
	switch os.Args[1] {
	case "prepare":
		err = prepare(os.Args[2])
	case "run":
		err = run(os.Args[2])
	case "chart":
		if len(os.Args) < 5 {
			fail(fmt.Errorf("usage: go run . chart <go pattern> <php pattern> <dir>"))
		}
		err = chart(os.Args[2], os.Args[3], os.Args[4])
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "benchmarks:", err)
	os.Exit(1)
}

// prepare writes a 1920x1080 photo-like image as JPEG and PNG, a 200x100
// translucent logo, and the Go Regular font, so both runtimes read the
// same files.
func prepare(dir string) error {
	if err := os.MkdirAll(dir, 0o750); err != nil { // #nosec G703 -- the caller names the inputs directory.
		return err
	}

	random := rand.New(rand.NewPCG(1, 2)) // #nosec G404 -- deterministic test input, not secrets.
	photo := stdimage.NewNRGBA(stdimage.Rect(0, 0, 1920, 1080))
	for y := range 1080 {
		for x := range 1920 {
			fx, fy := float64(x)/1920, float64(y)/1080
			wave := math.Sin(fx*18+math.Cos(fy*7)*3) * 40
			noise := random.Float64()*24 - 12
			photo.SetNRGBA(x, y, color.NRGBA{
				R: channel(60 + fx*150 + wave + noise),
				G: channel(90 + fy*120 - wave/2 + noise),
				B: channel(170 - fx*90 + math.Sin(fy*25)*30 + noise),
				A: 255,
			})
		}
	}
	logo := stdimage.NewNRGBA(stdimage.Rect(0, 0, 200, 100))
	for y := range 100 {
		for x := range 200 {
			logo.SetNRGBA(x, y, color.NRGBA{R: 255, G: 45, B: 32, A: channel(80 + float64(x)/2)})
		}
	}

	files := map[string]func(f *os.File) error{
		"photo.jpg": func(f *os.File) error { return jpeg.Encode(f, photo, &jpeg.Options{Quality: 90}) },
		"photo.png": func(f *os.File) error { return png.Encode(f, photo) },
		"logo.png":  func(f *os.File) error { return png.Encode(f, logo) },
		"font.ttf":  func(f *os.File) error { _, err := f.Write(goregular.TTF); return err },
	}
	for name, write := range files {
		f, err := os.Create(filepath.Join(dir, name)) // #nosec G304 G703 -- the caller names the inputs directory.
		if err != nil {
			return err
		}
		if err := write(f); err != nil {
			_ = f.Close()

			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
	}

	return nil
}

func channel(v float64) uint8 {
	return uint8(math.Round(min(max(v, 0), 255))) // #nosec G115 -- clamped to a byte.
}

// operation is one timed step. Operations that modify start from a clone
// of the decoded photo, as the PHP side starts from a clone.
type operation struct {
	name string
	run  func(in inputs) error
}

type inputs struct {
	manager  *image.Manager
	jpeg     []byte
	png      []byte
	photo    *image.Image
	logo     *image.Image
	fontFile string
}

// decode decodes a file and reads its pixels, since a JPEG renders its
// pixels only when they are first needed and GD decodes them right away.
func decode(file func(in inputs) []byte) func(in inputs) error {
	return func(in inputs) error {
		img, err := in.manager.Decode(file(in))
		if err != nil {
			return err
		}
		_ = img.Frames()

		return nil
	}
}

func modify(change func(img *image.Image, in inputs) *image.Image) func(in inputs) error {
	return func(in inputs) error { return change(in.photo.Clone(), in).Err() }
}

func encode(format image.Format) func(in inputs) error {
	return func(in inputs) error {
		_, err := in.photo.Encode(format, image.Quality(75))

		return err
	}
}

// operations lists what both runtimes time, in chart order. php/bench.php
// keeps the same names.
var operations = []operation{
	{"decode JPEG", decode(func(in inputs) []byte { return in.jpeg })},
	{"decode PNG", decode(func(in inputs) []byte { return in.png })},
	{"encode JPEG", encode(image.JPEG)},
	{"encode PNG", encode(image.PNG)},
	{"encode WebP", encode(image.WEBP)},
	{"encode GIF", encode(image.GIF)},
	{"thumbnail", func(in inputs) error {
		img, err := in.manager.Decode(in.jpeg)
		if err != nil {
			return err
		}
		_, err = img.Cover(300, 300, image.Center).Encode(image.JPEG, image.Quality(75))

		return err
	}},
	{"scale", modify(func(img *image.Image, _ inputs) *image.Image { return img.Scale(800, 0) })},
	{"cover", modify(func(img *image.Image, _ inputs) *image.Image { return img.Cover(300, 300, image.Center) })},
	{"contain", modify(func(img *image.Image, _ inputs) *image.Image { return img.Contain(800, 800, image.Center) })},
	{"crop", modify(func(img *image.Image, _ inputs) *image.Image { return img.Crop(800, 600, image.Center) })},
	{"rotate 90°", modify(func(img *image.Image, _ inputs) *image.Image { return img.Rotate(90) })},
	{"rotate 45°", modify(func(img *image.Image, _ inputs) *image.Image { return img.Rotate(45) })},
	{"flip", modify(func(img *image.Image, _ inputs) *image.Image { return img.Flip(image.Horizontal) })},
	{"grayscale", modify(func(img *image.Image, _ inputs) *image.Image { return img.Grayscale() })},
	{"brightness", modify(func(img *image.Image, _ inputs) *image.Image { return img.Brightness(20) })},
	{"contrast", modify(func(img *image.Image, _ inputs) *image.Image { return img.Contrast(20) })},
	{"gamma", modify(func(img *image.Image, _ inputs) *image.Image { return img.Gamma(1.5) })},
	{"colorize", modify(func(img *image.Image, _ inputs) *image.Image { return img.Colorize(20, 0, 0) })},
	{"invert", modify(func(img *image.Image, _ inputs) *image.Image { return img.Invert() })},
	{"blur", modify(func(img *image.Image, _ inputs) *image.Image { return img.Blur(5) })},
	{"sharpen", modify(func(img *image.Image, _ inputs) *image.Image { return img.Sharpen(10) })},
	{"pixelate", modify(func(img *image.Image, _ inputs) *image.Image { return img.Pixelate(12) })},
	{"reduce colors", modify(func(img *image.Image, _ inputs) *image.Image { return img.ReduceColors(64) })},
	{"insert", modify(func(img *image.Image, in inputs) *image.Image {
		return img.Insert(in.logo, image.BottomRight.Offset(20, 20))
	})},
	{"draw shapes", modify(func(img *image.Image, _ inputs) *image.Image {
		return img.Draw(
			image.Rectangle{X: 100, Y: 100, Width: 600, Height: 300, Background: "#ff2d2080", Border: image.Border{Color: "fff", Width: 4}},
			image.Ellipse{X: 1200, Y: 500, Width: 500, Height: 300, Background: "#22c55e"},
		)
	})},
	{"text", modify(func(img *image.Image, in inputs) *image.Image {
		return img.Text("Laravel Go Image", 960, 540, image.Font{File: in.fontFile, Size: 64, Color: "fff"})
	})},
}

// run times every operation and prints the medians in milliseconds.
func run(dir string) error {
	read := func(name string) ([]byte, error) { return os.ReadFile(filepath.Join(dir, name)) } // #nosec G304 G703 -- the caller names the inputs directory.
	in := inputs{manager: image.New(), fontFile: filepath.Join(dir, "font.ttf")}
	var err error
	if in.jpeg, err = read("photo.jpg"); err != nil {
		return err
	}
	if in.png, err = read("photo.png"); err != nil {
		return err
	}
	if in.photo, err = in.manager.Decode(in.jpeg); err != nil {
		return err
	}
	// Render the photo's pixels now, so no operation measures decoding it.
	_ = in.photo.Frames()
	if in.logo, err = in.manager.Open(filepath.Join(dir, "logo.png")); err != nil {
		return err
	}

	results := map[string]float64{}
	for _, op := range operations {
		median, err := measure(func() error { return op.run(in) })
		if err != nil {
			return fmt.Errorf("%s: %w", op.name, err)
		}
		results[op.name] = median
		fmt.Fprintf(os.Stderr, "%-14s %8.2f ms\n", op.name, median)
	}

	return json.NewEncoder(os.Stdout).Encode(results)
}

// measure runs f once to warm up, then until it has run for a second or 50
// times, at least 5, and returns the median in milliseconds.
func measure(f func() error) (float64, error) {
	if err := f(); err != nil {
		return 0, err
	}
	var times []float64
	started := time.Now()
	for len(times) < 5 || (len(times) < 50 && time.Since(started) < time.Second) {
		start := time.Now()
		if err := f(); err != nil {
			return 0, err
		}
		times = append(times, float64(time.Since(start).Microseconds())/1000)
	}
	slices.Sort(times)

	return times[len(times)/2], nil
}
