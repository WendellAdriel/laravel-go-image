package image_test

import (
	stdimage "image"
	"image/color"
	"testing"

	image "github.com/WendellAdriel/laravel-go-image"
)

var cyan = image.Color{G: 255, B: 255, A: 255}

// paint returns an image whose pixels come from at.
func paint(width, height int, at func(x, y int) color.NRGBA) *image.Image {
	source := stdimage.NewNRGBA(stdimage.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			source.SetNRGBA(x, y, at(x, y))
		}
	}

	return image.New().FromImage(source)
}

func gray(level uint8) func(x, y int) color.NRGBA {
	return func(int, int) color.NRGBA { return color.NRGBA{R: level, G: level, B: level, A: 255} }
}

func TestRotateTurnsClockwise(t *testing.T) {
	assertModified(t, open(t, "quadrants.png").Rotate(90), 48, 64,
		pixel{2, 2, blue}, pixel{45, 2, red}, pixel{45, 61, green}, pixel{2, 61, yellow})
	assertModified(t, open(t, "quadrants.png").Rotate(-90), 48, 64,
		pixel{2, 2, green}, pixel{45, 2, yellow}, pixel{2, 61, red})
	assertModified(t, open(t, "quadrants.png").Rotate(540), 64, 48,
		pixel{2, 2, yellow}, pixel{61, 45, red})
	assertModified(t, open(t, "quadrants.png").Rotate(360), 64, 48, pixel{2, 2, red})

	tilted := open(t, "quadrants.png").SetBackground("00f").Rotate(45)
	if err := tilted.Err(); err != nil {
		t.Fatal(err)
	}
	// (64 + 48) * cos 45° is 79.2, rounded up to 80.
	if tilted.Width() != 80 || tilted.Height() != 80 {
		t.Fatalf("Rotate(45) size = %dx%d, want 80x80", tilted.Width(), tilted.Height())
	}
	assertColor(t, tilted, 1, 1, blue)
	assertColor(t, tilted, 40, 20, red)
	assertColor(t, tilted, 40, 60, yellow)
	assertColor(t, tilted, tilted.Width()-2, tilted.Height()-2, blue)
}

func TestFlipMirrorsTheImage(t *testing.T) {
	assertModified(t, open(t, "quadrants.png").Flip(image.Horizontal), 64, 48,
		pixel{2, 2, green}, pixel{61, 45, blue})
	assertModified(t, open(t, "quadrants.png").Flip(image.Vertical), 64, 48,
		pixel{2, 2, blue}, pixel{61, 45, green})
}

func TestOrientAppliesTheExifOrientationOnce(t *testing.T) {
	manual := image.New(func(cfg *image.Config) { cfg.AutoOrientation = false })
	img, err := manual.Open("testdata/oriented.jpg")
	if err != nil {
		t.Fatal(err)
	}
	if img.Width() != 48 {
		t.Fatalf("width = %d before Orient, want the stored 48", img.Width())
	}

	if got := img.Exif()["IFD0.Orientation"]; got != 6 {
		t.Fatalf("orientation = %v before Orient, want the stored 6", got)
	}
	assertQuadrants(t, img.Orient())
	if got := img.Exif()["IFD0.Orientation"]; got != 1 {
		t.Fatalf("orientation = %v after Orient, want 1", got)
	}
	assertQuadrants(t, img.Orient())

	auto, err := image.New().Open("testdata/oriented.jpg")
	if err != nil {
		t.Fatal(err)
	}
	assertQuadrants(t, auto.Orient())

	// A second orientation applies on top of the first, whether the
	// pixels are rendered yet or not.
	rendered, err := image.New().Open("testdata/oriented.jpg")
	if err != nil {
		t.Fatal(err)
	}
	_ = rendered.Frames()
	pending, err := image.New().Open("testdata/oriented.jpg")
	if err != nil {
		t.Fatal(err)
	}
	for _, img := range []*image.Image{pending, rendered} {
		img.Exif()["IFD0.Orientation"] = 3
		img.Orient()
	}
	for _, point := range [][2]int{{2, 2}, {61, 2}, {2, 45}, {61, 45}} {
		if got, want := pending.ColorAt(point[0], point[1]), rendered.ColorAt(point[0], point[1]); got != want {
			t.Fatalf("pixel %v = %v with a pending orientation, want %v", point, got, want)
		}
	}
}

func TestColorFilters(t *testing.T) {
	filters := map[string]struct {
		modify func(img *image.Image) *image.Image
		want   image.Color
	}{
		"grayscale":       {func(img *image.Image) *image.Image { return img.Grayscale() }, image.Color{R: 76, G: 76, B: 76, A: 255}},
		"invert":          {func(img *image.Image) *image.Image { return img.Invert() }, cyan},
		"brighter":        {func(img *image.Image) *image.Image { return img.Brightness(50) }, image.Color{R: 255, G: 127, B: 127, A: 255}},
		"darkest":         {func(img *image.Image) *image.Image { return img.Brightness(-100) }, image.Color{A: 255}},
		"no contrast":     {func(img *image.Image) *image.Image { return img.Contrast(-100) }, image.Color{R: 127, G: 127, B: 127, A: 255}},
		"colorize green":  {func(img *image.Image) *image.Image { return img.Colorize(0, 100, 0) }, yellow},
		"colorize darker": {func(img *image.Image) *image.Image { return img.Colorize(-50, 0, 0) }, image.Color{R: 128, A: 255}},
	}
	for name, filter := range filters {
		t.Run(name, func(t *testing.T) {
			img := filter.modify(open(t, "quadrants.png"))
			assertModified(t, img, 64, 48, pixel{2, 2, filter.want})
		})
	}

	// Contrast 50 scales the distance from the middle by 1.5 squared:
	// (100/255 - 0.5) * 2.25 + 0.5 is 0.257, or 65.
	assertModified(t, paint(4, 4, gray(100)).Contrast(50), 4, 4, pixel{1, 1, image.Color{R: 65, G: 65, B: 65, A: 255}})
	// Gamma 2 raises each channel to the power 1/2: 255 * sqrt(64/255) is 128.
	assertModified(t, paint(4, 4, gray(64)).Gamma(2), 4, 4, pixel{1, 1, image.Color{R: 128, G: 128, B: 128, A: 255}})

	transparent := open(t, "transparent.png").Invert()
	if got := transparent.ColorAt(16, 5).A; got != 0 {
		t.Fatalf("Invert changed alpha to %d, want it kept at 0", got)
	}
}

func TestBlurSharpenAndPixelate(t *testing.T) {
	// Blur spreads the 1-2-1 kernel across the red and green halves, so the
	// last red column takes a quarter of the green.
	blurred := open(t, "quadrants.png").Blur(1)
	assertModified(t, blurred, 64, 48, pixel{2, 2, red}, pixel{31, 2, image.Color{R: 191, G: 64, A: 255}})
	assertModified(t, open(t, "quadrants.png").Blur(0), 64, 48, pixel{31, 2, red})
	// Ten passes spread the 1-2-1 average into a binomial of 20, so green
	// reaches 5 columns into the red half with P(X >= 15), about 2%, and
	// 3 columns with P(X >= 13), about 13%.
	assertModified(t, open(t, "quadrants.png").Blur(10), 64, 48, pixel{2, 2, red},
		pixel{27, 2, image.Color{R: 250, G: 5, A: 255}}, pixel{29, 2, image.Color{R: 222, G: 33, A: 255}})

	// Sharpen 10 weighs the neighbors -0.25 at the sides and -0.1 at the
	// corners, so gray 100 next to gray 150 drops by 0.45 * 50 to 77.
	step := func(x, _ int) color.NRGBA {
		if x < 4 {
			return gray(100)(x, 0)
		}
		return gray(150)(x, 0)
	}
	assertModified(t, paint(8, 4, step).Sharpen(10), 8, 4,
		pixel{3, 1, image.Color{R: 77, G: 77, B: 77, A: 255}}, pixel{0, 1, image.Color{R: 100, G: 100, B: 100, A: 255}})

	checkers := func(x, y int) color.NRGBA {
		if (x+y)%2 == 0 {
			return gray(0)(x, y)
		}
		return gray(254)(x, y)
	}
	assertModified(t, paint(8, 8, checkers).Pixelate(2), 8, 8,
		pixel{0, 0, image.Color{R: 127, G: 127, B: 127, A: 255}}, pixel{7, 7, image.Color{R: 127, G: 127, B: 127, A: 255}})
	assertModified(t, open(t, "quadrants.png").Pixelate(16), 64, 48, pixel{2, 2, red}, pixel{61, 45, yellow})
}

func TestReduceColorsKeepsAtMostTheLimit(t *testing.T) {
	img := open(t, "quadrants.png").ReduceColors(2)
	if err := img.Err(); err != nil {
		t.Fatal(err)
	}
	colors := map[image.Color]bool{}
	for y := range img.Height() {
		for x := range img.Width() {
			colors[img.ColorAt(x, y)] = true
		}
	}
	if len(colors) > 2 {
		t.Fatalf("ReduceColors(2) left %d colors, want at most 2", len(colors))
	}

	assertModified(t, open(t, "quadrants.png").ReduceColors(256), 64, 48,
		pixel{2, 2, red}, pixel{61, 2, green}, pixel{2, 45, blue}, pixel{61, 45, yellow})
	// 4096 colors from a gradient reduce the same way on every run.
	gradient := func(x, y int) color.NRGBA {
		return color.NRGBA{R: uint8(x * 4), G: uint8(y * 4), B: uint8((x + y) * 2), A: 255} // #nosec G115 -- 64 steps of 4.
	}
	first := paint(64, 64, gradient).ReduceColors(16)
	second := paint(64, 64, gradient).ReduceColors(16)
	reduced := map[image.Color]bool{}
	for y := range 64 {
		for x := range 64 {
			if first.ColorAt(x, y) != second.ColorAt(x, y) {
				t.Fatalf("ReduceColors(16) differs between runs at %d,%d", x, y)
			}
			reduced[first.ColorAt(x, y)] = true
		}
	}
	if len(reduced) > 16 || len(reduced) < 8 {
		t.Fatalf("ReduceColors(16) left %d colors, want close to 16", len(reduced))
	}

	transparent := open(t, "transparent.png").ReduceColors(4)
	assertModified(t, transparent, 20, 10, pixel{3, 5, red}, pixel{16, 5, image.Color{}})
}

func TestFillPaintsTheImageOrAnArea(t *testing.T) {
	assertModified(t, open(t, "quadrants.png").Fill("00f"), 64, 48, pixel{2, 2, blue}, pixel{61, 45, blue})
	assertModified(t, open(t, "quadrants.png").FillAt("00f", 2, 2), 64, 48,
		pixel{2, 2, blue}, pixel{31, 23, blue}, pixel{32, 2, green}, pixel{2, 24, blue})
	assertModified(t, open(t, "transparent.png").SetBackground("00f").FillTransparentAreas(), 20, 10,
		pixel{3, 5, red}, pixel{16, 5, blue})
}

func TestEffectsChangeEveryFrame(t *testing.T) {
	img := open(t, "animation.gif").Invert()
	if err := img.Err(); err != nil {
		t.Fatal(err)
	}
	if got := image.Color(img.Frames()[1].Image.NRGBAAt(5, 5)); got != (image.Color{R: 255, B: 255, A: 255}) {
		t.Fatalf("frame 1 = %v, want inverted green", got)
	}
}

func TestInvalidEffectLevelsFail(t *testing.T) {
	invalid := map[string]func(img *image.Image) *image.Image{
		"brightness":     func(img *image.Image) *image.Image { return img.Brightness(101) },
		"contrast":       func(img *image.Image) *image.Image { return img.Contrast(-101) },
		"colorize":       func(img *image.Image) *image.Image { return img.Colorize(0, 0, 101) },
		"gamma":          func(img *image.Image) *image.Image { return img.Gamma(0) },
		"blur":           func(img *image.Image) *image.Image { return img.Blur(-1) },
		"sharpen":        func(img *image.Image) *image.Image { return img.Sharpen(101) },
		"pixelate":       func(img *image.Image) *image.Image { return img.Pixelate(0) },
		"reduce colors":  func(img *image.Image) *image.Image { return img.ReduceColors(0) },
		"fill color":     func(img *image.Image) *image.Image { return img.Fill("nope") },
		"fill outside":   func(img *image.Image) *image.Image { return img.FillAt("00f", 64, 0) },
		"flip direction": func(img *image.Image) *image.Image { return img.Flip(image.Direction(7)) },
	}
	for name, modify := range invalid {
		t.Run(name, func(t *testing.T) {
			if err := modify(open(t, "quadrants.png")).Err(); err == nil {
				t.Fatal("no error, want one")
			}
		})
	}
}
