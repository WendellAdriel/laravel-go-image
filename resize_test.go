package image_test

import (
	"fmt"
	stdimage "image"
	"image/color"
	"math"
	"testing"

	image "github.com/WendellAdriel/laravel-go-image"
)

var white = image.Color{R: 255, G: 255, B: 255, A: 255}

type pixel struct {
	x, y int
	want image.Color
}

func assertModified(t testing.TB, img *image.Image, width, height int, pixels ...pixel) {
	t.Helper()

	if err := img.Err(); err != nil {
		t.Fatal(err)
	}
	if img.Width() != width || img.Height() != height {
		t.Fatalf("size = %dx%d, want %dx%d", img.Width(), img.Height(), width, height)
	}
	for _, p := range pixels {
		assertColor(t, img, p.x, p.y, p.want)
	}
}

func TestResizeAndScale(t *testing.T) {
	sizes := map[string]struct {
		modify        func(img *image.Image) *image.Image
		width, height int
	}{
		"resize width only":         {func(img *image.Image) *image.Image { return img.Resize(32, 0) }, 32, 48},
		"resize down":               {func(img *image.Image) *image.Image { return img.ResizeDown(100, 24) }, 64, 24},
		"scale by width":            {func(img *image.Image) *image.Image { return img.Scale(32, 0) }, 32, 24},
		"scale by height":           {func(img *image.Image) *image.Image { return img.Scale(0, 24) }, 32, 24},
		"scale within a box":        {func(img *image.Image) *image.Image { return img.Scale(100, 100) }, 100, 75},
		"scale down never upscales": {func(img *image.Image) *image.Image { return img.ScaleDown(100, 100) }, 64, 48},
		"scale down within a box":   {func(img *image.Image) *image.Image { return img.ScaleDown(32, 100) }, 32, 24},
	}
	for name, size := range sizes {
		t.Run(name, func(t *testing.T) {
			assertModified(t, size.modify(open(t, "quadrants.png")), size.width, size.height,
				pixel{2, 2, red}, pixel{size.width - 3, size.height - 3, yellow})
		})
	}
}

func TestCoverCropsToTheAlignment(t *testing.T) {
	assertModified(t, open(t, "quadrants.png").Cover(20, 20, image.Center), 20, 20,
		pixel{3, 3, red}, pixel{11, 3, green}, pixel{3, 16, blue}, pixel{16, 16, yellow})
	assertModified(t, open(t, "quadrants.png").Cover(20, 20, image.Left), 20, 20,
		pixel{11, 3, red}, pixel{17, 3, green})
	assertModified(t, open(t, "quadrants.png").CoverDown(100, 30, image.Center), 64, 19)
}

func TestContainPadsWithTheBackground(t *testing.T) {
	assertModified(t, open(t, "quadrants.png").Contain(80, 80, image.Center), 80, 80,
		pixel{40, 5, white}, pixel{5, 15, red}, pixel{75, 65, yellow}, pixel{40, 75, white})
	assertModified(t, open(t, "quadrants.png").SetBackground("00f").Contain(80, 80, image.Top), 80, 80,
		pixel{5, 5, red}, pixel{40, 75, blue})
	assertModified(t, open(t, "quadrants.png").ContainDown(100, 100, image.Center), 100, 100,
		pixel{17, 30, white}, pixel{20, 28, red}, pixel{80, 72, yellow})

	transparent := open(t, "transparent.png").Contain(40, 10, image.Center)
	assertModified(t, transparent, 40, 10, pixel{5, 5, white}, pixel{14, 5, red}, pixel{25, 5, image.Color{}})
}

func TestCropAndResizeCanvas(t *testing.T) {
	assertModified(t, open(t, "quadrants.png").Crop(40, 30, image.TopLeft.Offset(10, 5)), 40, 30,
		pixel{2, 2, red}, pixel{30, 2, green}, pixel{2, 25, blue})
	assertModified(t, open(t, "quadrants.png").Crop(20, 20, image.BottomRight), 20, 20,
		pixel{5, 5, yellow})
	assertModified(t, open(t, "quadrants.png").Crop(80, 60, image.TopLeft.Offset(-8, -6)), 80, 60,
		pixel{2, 2, white}, pixel{10, 10, red})
	assertModified(t, open(t, "quadrants.png").Crop(20, 20, image.BottomRight.Offset(30, 0)), 20, 20,
		pixel{5, 5, blue}, pixel{19, 5, yellow})

	assertModified(t, open(t, "quadrants.png").ResizeCanvas(80, 60, image.TopLeft), 80, 60,
		pixel{70, 50, white}, pixel{60, 40, yellow})
	assertModified(t, open(t, "quadrants.png").ResizeCanvas(80, 0, image.Center), 80, 48,
		pixel{4, 4, white}, pixel{10, 4, red})
	assertModified(t, open(t, "quadrants.png").ResizeCanvasRelative(10, -8, image.Right), 74, 40,
		pixel{5, 5, white}, pixel{15, 5, red})
}

func TestTrimRemovesBordersOfTheCornerColor(t *testing.T) {
	assertModified(t, open(t, "trim.png").Trim(0), 64, 48, pixel{2, 2, red}, pixel{61, 45, yellow})

	// A 20x20 border of gray 230 around a 4x4 black square: 25 levels on
	// three channels is a distance of about 43, or 8.5% of 510, and black is
	// 86.6% away from white, the corners rounded to web-safe steps.
	source := stdimage.NewNRGBA(stdimage.Rect(0, 0, 20, 20))
	for i := 0; i < len(source.Pix); i += 4 {
		copy(source.Pix[i:], []uint8{230, 230, 230, 255})
	}
	for y := 8; y < 12; y++ {
		for x := 8; x < 12; x++ {
			source.SetNRGBA(x, y, color.NRGBA{A: 255})
		}
	}
	tolerances := map[int]int{0: 20, 8: 20, 9: 4, 86: 4, 87: 1}
	for tolerance, size := range tolerances {
		assertModified(t, image.New().FromImage(source).Trim(tolerance), size, size)
	}
	assertModified(t, image.New().FromImage(source).Trim(100), 1, 1, pixel{0, 0, image.Color{}})

	if err := open(t, "quadrants.png").Trim(101).Err(); err == nil {
		t.Fatal("Trim(101) succeeded, want an error")
	}

	if err := open(t, "animation.gif").Trim(0).Err(); err == nil {
		t.Fatal("Trim on an animation succeeded, want an error")
	}
}

func TestPositionsPlaceTheAreaOnOddSizes(t *testing.T) {
	// Each pixel of a 7x5 image holds its own coordinates, so the first
	// pixel of a 4x2 crop tells where the crop started. Centers round up:
	// 7 and 4 wide put the center at 4 and 2, so it starts at x 2.
	source := stdimage.NewNRGBA(stdimage.Rect(0, 0, 7, 5))
	for y := range 5 {
		for x := range 7 {
			source.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 30), G: uint8(y * 40), A: 255}) // #nosec G115 -- small coordinates.
		}
	}
	starts := map[image.Position]stdimage.Point{
		nil:                            {2, 2},
		image.Alignment(42):            {2, 2},
		image.TopLeft.Offset(1, 1):     {1, 1},
		image.Top.Offset(1, 1):         {3, 1},
		image.TopRight.Offset(1, 1):    {2, 1},
		image.Left.Offset(1, 1):        {1, 3},
		image.Center.Offset(1, 1):      {3, 3},
		image.Right.Offset(1, 1):       {2, 3},
		image.BottomLeft.Offset(1, 1):  {1, 2},
		image.Bottom.Offset(1, 1):      {3, 2},
		image.BottomRight.Offset(1, 1): {2, 2},
	}
	for position, start := range starts {
		got := image.New().FromImage(source).Crop(4, 2, position).ColorAt(0, 0)
		if want := (image.Color{R: uint8(start.X * 30), G: uint8(start.Y * 40), A: 255}); got != want { // #nosec G115 -- small coordinates.
			t.Errorf("Crop at %v starts at %v, want pixel %v", position, got, start)
		}
	}
}

func TestCoverKeepsOffsetsInsideTheImage(t *testing.T) {
	assertModified(t, open(t, "quadrants.png").SetBackground("00f").Cover(20, 20, image.Left.Offset(-30, 0)), 20, 20,
		pixel{3, 3, red}, pixel{17, 3, green})
	assertModified(t, open(t, "quadrants.png").Cover(20, 20, image.TopLeft.Offset(1000, 1000)), 20, 20,
		pixel{3, 3, red}, pixel{16, 16, yellow})
}

func TestHugeSizesFailInsteadOfAllocating(t *testing.T) {
	huge := map[string]func(img *image.Image) *image.Image{
		"resize":          func(img *image.Image) *image.Image { return img.Resize(math.MaxInt, 1) },
		"resize square":   func(img *image.Image) *image.Image { return img.Resize(1<<31, 1<<31) },
		"scale":           func(img *image.Image) *image.Image { return img.Scale(math.MaxInt/2, 0) },
		"scale too big":   func(img *image.Image) *image.Image { return img.Scale(20000, 0) },
		"cover":           func(img *image.Image) *image.Image { return img.Cover(20000, 20000, image.Center) },
		"contain":         func(img *image.Image) *image.Image { return img.Contain(20000, 20000, image.Center) },
		"crop":            func(img *image.Image) *image.Image { return img.Crop(20000, 20000, image.Center) },
		"canvas relative": func(img *image.Image) *image.Image { return img.ResizeCanvasRelative(math.MaxInt-64, 0, image.Center) },
	}
	for name, modify := range huge {
		t.Run(name, func(t *testing.T) {
			if err := modify(open(t, "quadrants.png")).Err(); err == nil {
				t.Fatal("no error, want the size refused")
			}
		})
	}
}

func TestModifiersChangeEveryFrame(t *testing.T) {
	img := open(t, "animation.gif").Resize(5, 4)
	for i, frame := range img.Frames() {
		if frame.Image.Rect.Dx() != 5 || frame.Image.Rect.Dy() != 4 {
			t.Errorf("frame %d is %v, want 5x4", i, frame.Image.Rect)
		}
	}
}

func TestInvalidSizesKeepTheFirstError(t *testing.T) {
	invalid := map[string]func(img *image.Image) *image.Image{
		"negative resize": func(img *image.Image) *image.Image { return img.Resize(-1, 10) },
		"zero cover":      func(img *image.Image) *image.Image { return img.Cover(0, 10, image.Center) },
		"zero crop":       func(img *image.Image) *image.Image { return img.Crop(0, 10, image.TopLeft) },
		"shrunk canvas":   func(img *image.Image) *image.Image { return img.ResizeCanvasRelative(-64, 0, image.Center) },
	}
	for name, modify := range invalid {
		t.Run(name, func(t *testing.T) {
			img := modify(open(t, "quadrants.png"))
			first := img.Err()
			if first == nil {
				t.Fatal("no error, want one")
			}
			if img.Resize(-5, -5).Err() != first || img.Width() != 64 {
				t.Fatal("a later modifier ran or replaced the first error")
			}
		})
	}
}

func TestParseAlignment(t *testing.T) {
	names := map[string]image.Alignment{
		"":             image.Center,
		"top-left":     image.TopLeft,
		"TOP_RIGHT":    image.TopRight,
		"center-top":   image.Top,
		"bottomcenter": image.Bottom,
		"middle":       image.Center,
		"Right_Bottom": image.BottomRight,
		"left-center":  image.Left,
		"middle right": image.Right,
		"leftbottom":   image.BottomLeft,
	}
	for name, want := range names {
		if got, err := image.ParseAlignment(name); err != nil || got != want {
			t.Errorf("ParseAlignment(%q) = %q, %v; want %q", name, got, err, want)
		}
	}
	if got := image.TopRight.String(); got != "top-right" {
		t.Errorf("TopRight.String() = %q, want top-right", got)
	}
	if _, err := image.ParseAlignment("sideways"); err == nil {
		t.Error("ParseAlignment(sideways) succeeded, want an error")
	}
}

// TestJPEGDownscalesMatchFullDecoding runs each downscale on a JPEG, which
// renders it smaller, and on the same JPEG rendered at full size first,
// and checks the results are the same size and close in color.
func TestJPEGDownscalesMatchFullDecoding(t *testing.T) {
	source := stdimage.NewNRGBA(stdimage.Rect(0, 0, 641, 359))
	for y := range 359 {
		for x := range 641 {
			source.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 255 / 640), G: uint8(y * 255 / 358), B: uint8(128 + 100*math.Sin(float64(x+y)/40)), A: 255})
		}
	}
	encoded, err := image.New().FromImage(source).Encode(image.JPEG, image.Quality(90))
	if err != nil {
		t.Fatal(err)
	}

	modifiers := map[string]func(img *image.Image) *image.Image{
		"scale":       func(img *image.Image) *image.Image { return img.Scale(100, 0) },
		"resize-down": func(img *image.Image) *image.Image { return img.ResizeDown(150, 80) },
		"cover":       func(img *image.Image) *image.Image { return img.Cover(70, 90, image.Center) },
		"cover-right": func(img *image.Image) *image.Image { return img.Cover(40, 40, image.Right) },
		"cover-down":  func(img *image.Image) *image.Image { return img.CoverDown(300, 300, image.TopLeft) },
		"contain":     func(img *image.Image) *image.Image { return img.Contain(90, 90, image.Bottom) },
	}
	// Rendering smaller must not move the edges of the contained image.
	for _, size := range [][2]int{{37, 29}, {53, 61}, {91, 90}, {120, 47}, {41, 113}} {
		modifiers[fmt.Sprintf("contain %dx%d", size[0], size[1])] = func(img *image.Image) *image.Image {
			return img.Contain(size[0], size[1], image.Center)
		}
	}
	for name, modify := range modifiers {
		lazy, err := image.New().Decode(encoded.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		full, err := image.New().Decode(encoded.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		_ = full.Frames()

		got, want := modify(lazy), modify(full)
		if got.Size() != want.Size() {
			t.Fatalf("%s: size = %v, want %v", name, got.Size(), want.Size())
		}
		for y := range want.Height() {
			for x := range want.Width() {
				// The photo has no white, so white is the contain background.
				if (got.ColorAt(x, y) == white) != (want.ColorAt(x, y) == white) {
					t.Fatalf("%s: background at %d,%d differs: %v, want %v", name, x, y, got.ColorAt(x, y), want.ColorAt(x, y))
				}
			}
		}
		for y := 0; y < want.Height(); y += 3 {
			for x := 0; x < want.Width(); x += 3 {
				assertNear(t, name, got.ColorAt(x, y), want.ColorAt(x, y), 24)
			}
		}
	}

	oriented := open(t, "oriented.jpg")
	full := open(t, "oriented.jpg")
	_ = full.Frames()
	if got, want := oriented.Cover(12, 16, image.Center), full.Cover(12, 16, image.Center); got.Size() != want.Size() {
		t.Fatalf("oriented cover size = %v, want %v", got.Size(), want.Size())
	} else {
		for y := range 16 {
			for x := range 12 {
				assertNear(t, "oriented", got.ColorAt(x, y), want.ColorAt(x, y), 24)
			}
		}
	}
}

func assertNear(t testing.TB, name string, got, want image.Color, tolerance int) {
	t.Helper()
	for _, pair := range [][2]uint8{{got.R, want.R}, {got.G, want.G}, {got.B, want.B}, {got.A, want.A}} {
		if diff := int(pair[0]) - int(pair[1]); diff < -tolerance || diff > tolerance {
			t.Fatalf("%s: color %v, want about %v", name, got, want)
		}
	}
}
