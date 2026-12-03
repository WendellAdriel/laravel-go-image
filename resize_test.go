package image_test

import (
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

	if err := open(t, "animation.gif").Trim(0).Err(); err == nil {
		t.Fatal("Trim on an animation succeeded, want an error")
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
	}
	for name, want := range names {
		if got, err := image.ParseAlignment(name); err != nil || got != want {
			t.Errorf("ParseAlignment(%q) = %q, %v; want %q", name, got, err, want)
		}
	}
	if _, err := image.ParseAlignment("sideways"); err == nil {
		t.Error("ParseAlignment(sideways) succeeded, want an error")
	}
}
