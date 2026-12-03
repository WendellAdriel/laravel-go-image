package image_test

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/font/gofont/gobold"

	image "github.com/WendellAdriel/laravel-go-image"
)

func TestInsertPlacesAnImageAtAPosition(t *testing.T) {
	stamp := image.New().Canvas(10, 10).Fill("00f")

	assertModified(t, open(t, "quadrants.png").Insert(stamp, image.TopLeft), 64, 48,
		pixel{5, 5, blue}, pixel{11, 5, red})
	assertModified(t, open(t, "quadrants.png").Insert(stamp, image.BottomRight.Offset(2, 2)), 64, 48,
		pixel{55, 40, blue}, pixel{62, 46, yellow}, pixel{51, 40, yellow})
	// Half of blue over yellow is (127.5, 127.5, 127.5).
	assertModified(t, open(t, "quadrants.png").InsertWithOpacity(stamp, image.BottomRight, 50), 64, 48,
		pixel{60, 45, image.Color{R: 128, G: 128, B: 128, A: 255}})

	// Transparent parts of the inserted image show what's under them.
	assertModified(t, open(t, "quadrants.png").Insert(open(t, "transparent.png"), image.TopLeft), 64, 48,
		pixel{3, 5, red}, pixel{16, 5, red}, pixel{40, 5, green})

	// A 4x4 white stamp at the top-left of every frame leaves the rest of
	// the red, green, and blue frames as they were.
	dot := image.New().Canvas(4, 4).Fill("fff")
	animation := open(t, "animation.gif").Insert(dot, image.TopLeft)
	for i, want := range []image.Color{red, green, blue} {
		frame := animation.Frames()[i].Image
		if got := image.Color(frame.NRGBAAt(1, 1)); got != white {
			t.Errorf("frame %d under the stamp = %v, want white", i, got)
		}
		if got := image.Color(frame.NRGBAAt(7, 7)); got != want {
			t.Errorf("frame %d outside the stamp = %v, want %v", i, got, want)
		}
	}

	failed := image.New().Canvas(0, 0)
	if err := open(t, "quadrants.png").Insert(failed, image.Center).Err(); err == nil {
		t.Error("inserting a failed image succeeded, want its error")
	}
	if err := open(t, "quadrants.png").InsertWithOpacity(stamp, image.Center, 101).Err(); err == nil {
		t.Error("opacity 101 succeeded, want an error")
	}
}

func TestDrawShapes(t *testing.T) {
	assertModified(t, open(t, "quadrants.png").DrawPixel(1, 1, "00f"), 64, 48, pixel{1, 1, blue}, pixel{2, 2, red})

	assertModified(t, open(t, "quadrants.png").Draw(image.Rectangle{X: 10, Y: 10, Width: 20, Height: 10, Background: "00f"}), 64, 48,
		pixel{10, 10, blue}, pixel{29, 19, blue}, pixel{30, 15, red}, pixel{15, 20, red})
	assertModified(t, open(t, "quadrants.png").Draw(image.Rectangle{X: 4, Y: 4, Width: 20, Height: 20, Border: image.Border{Color: "00f", Width: 2}}), 64, 48,
		pixel{4, 12, blue}, pixel{23, 12, blue}, pixel{12, 4, blue}, pixel{14, 14, red})

	assertModified(t, open(t, "quadrants.png").Draw(image.Ellipse{X: 32, Y: 24, Width: 20, Height: 10, Background: "fff"}), 64, 48,
		pixel{32, 24, white}, pixel{39, 24, white}, pixel{32, 27, white}, pixel{31, 31, blue}, pixel{43, 24, yellow})
	assertModified(t, open(t, "quadrants.png").Draw(image.Circle{X: 16, Y: 12, Diameter: 10, Border: image.Border{Color: "fff", Width: 2}}), 64, 48,
		pixel{16, 7, white}, pixel{21, 12, white}, pixel{16, 12, red})

	assertModified(t, open(t, "quadrants.png").Draw(image.Line{From: image.Pt(0, 24), To: image.Pt(63, 24), Color: "fff", Width: 3}), 64, 48,
		pixel{10, 24, white}, pixel{50, 23, white}, pixel{10, 20, red})

	triangle := image.Polygon{Points: []image.Point{image.Pt(2, 2), image.Pt(30, 2), image.Pt(2, 30)}, Background: "fff"}
	assertModified(t, open(t, "quadrants.png").Draw(triangle), 64, 48,
		pixel{6, 6, white}, pixel{26, 26, blue}, pixel{5, 24, white})

	curve := image.Bezier{Points: []image.Point{image.Pt(0, 40), image.Pt(32, 0), image.Pt(63, 40)}, Border: image.Border{Color: "fff", Width: 3}}
	assertModified(t, open(t, "quadrants.png").Draw(curve), 64, 48,
		pixel{32, 20, white}, pixel{31, 30, blue})

	several := open(t, "quadrants.png").Draw(
		image.Rectangle{X: 0, Y: 0, Width: 4, Height: 4, Background: "fff"},
		image.Rectangle{X: 60, Y: 44, Width: 4, Height: 4, Background: "00f"},
	)
	assertModified(t, several, 64, 48, pixel{1, 1, white}, pixel{62, 46, blue})
}

func TestLinesCoverTheirEndPixels(t *testing.T) {
	black := image.Color{A: 255}
	assertModified(t, image.New().Canvas(16, 16).Fill("fff").Draw(image.Line{From: image.Pt(2, 5), To: image.Pt(12, 5)}), 16, 16,
		pixel{2, 5, black}, pixel{12, 5, black}, pixel{1, 5, white}, pixel{13, 5, white})
	assertModified(t, image.New().Canvas(16, 16).Fill("fff").Draw(image.Line{From: image.Pt(5, 5), To: image.Pt(5, 5)}), 16, 16,
		pixel{5, 5, black}, pixel{6, 5, white})
}

func TestShapesFarOutsideTheImageStayCheap(t *testing.T) {
	far := image.Polygon{Points: []image.Point{image.Pt(0, 0), image.Pt(2_000_000_000, 0), image.Pt(0, 2_000_000_000)}, Background: "00f"}
	assertModified(t, open(t, "quadrants.png").Draw(far, image.Line{From: image.Pt(0, 47), To: image.Pt(63, 47), Width: 1 << 30, Color: "fff"}), 64, 48,
		pixel{2, 2, white}, pixel{61, 45, white})
}

func TestDrawChangesEveryFrame(t *testing.T) {
	img := open(t, "animation.gif").Draw(image.Rectangle{X: 0, Y: 0, Width: 10, Height: 5, Background: "fff"})
	for i, frame := range img.Frames() {
		if got := image.Color(frame.Image.NRGBAAt(5, 2)); got != white {
			t.Errorf("frame %d = %v, want white", i, got)
		}
	}
}

func TestInvalidShapesFail(t *testing.T) {
	invalid := map[string]image.Shape{
		"background color": image.Rectangle{Width: 4, Height: 4, Background: "nope"},
		"border color":     image.Ellipse{Width: 4, Height: 4, Border: image.Border{Color: "nope"}},
		"empty rectangle":  image.Rectangle{Width: 0, Height: 4, Background: "fff"},
		"negative border":  image.Circle{Diameter: 4, Border: image.Border{Color: "fff", Width: -1}},
		"short polygon":    image.Polygon{Points: []image.Point{image.Pt(0, 0), image.Pt(1, 1)}, Background: "fff"},
		"short bezier":     image.Bezier{Points: []image.Point{image.Pt(0, 0), image.Pt(1, 1)}, Border: image.Border{Color: "fff"}},
		"line color":       image.Line{To: image.Pt(4, 4), Color: "nope"},
	}
	for name, shape := range invalid {
		t.Run(name, func(t *testing.T) {
			if err := open(t, "quadrants.png").Draw(shape).Err(); err == nil {
				t.Fatal("no error, want one")
			}
		})
	}
	var missing *image.Rectangle
	if err := open(t, "quadrants.png").Draw(missing).Err(); err == nil {
		t.Error("drawing a nil *Rectangle succeeded, want an error")
	}
	if err := open(t, "quadrants.png").DrawPixel(0, 0, "nope").Err(); err == nil {
		t.Error("DrawPixel with a bad color succeeded, want an error")
	}
}

// changed returns the bounds of the pixels that differ between two images
// of the same size.
func changed(before, after *image.Image) (minX, minY, maxX, maxY int) {
	minX, minY, maxX, maxY = after.Width(), after.Height(), -1, -1
	for y := range after.Height() {
		for x := range after.Width() {
			if before.ColorAt(x, y) != after.ColorAt(x, y) {
				minX, minY, maxX, maxY = min(minX, x), min(minY, y), max(maxX, x), max(maxY, y)
			}
		}
	}

	return minX, minY, maxX, maxY
}

func TestTextIsPlacedByItsAlignment(t *testing.T) {
	blank := func() *image.Image { return image.New().Canvas(200, 100).Fill("fff") }

	centered := blank().Text("Laravel", 100, 50, image.Font{Size: 20, Color: "000"})
	if err := centered.Err(); err != nil {
		t.Fatal(err)
	}
	minX, minY, maxX, maxY := changed(blank(), centered)
	if maxX < 0 {
		t.Fatal("Text drew nothing")
	}
	if middle := (minX + maxX) / 2; middle < 95 || middle > 105 {
		t.Errorf("centered text spans x %d to %d, want it around 100", minX, maxX)
	}
	if middle := (minY + maxY) / 2; middle < 44 || middle > 56 {
		t.Errorf("centered text spans y %d to %d, want it around 50", minY, maxY)
	}

	topLeft := blank().Text("Laravel", 10, 10, image.Font{Size: 20, Color: "f00", Align: image.TopLeft})
	minX, minY, _, _ = changed(blank(), topLeft)
	if minX < 10 || minX > 14 || minY < 10 || minY > 18 {
		t.Errorf("top-left text starts at %d,%d, want just right of and below 10,10", minX, minY)
	}
	_, _, maxX, maxY = changed(blank(), blank().Text("Laravel", 190, 90, image.Font{Size: 20, Align: image.BottomRight}))
	if maxX > 190 || maxX < 180 || maxY > 90 || maxY < 80 {
		t.Errorf("bottom-right text ends at %d,%d, want just left of and above 190,90", maxX, maxY)
	}

	one := blank().Text("Go image package", 100, 50, image.Font{Size: 16})
	wrapped := blank().Text("Go image package", 100, 50, image.Font{Size: 16, Wrap: 80})
	_, oneTop, _, oneBottom := changed(blank(), one)
	wrapLeft, wrapTop, wrapRight, wrapBottom := changed(blank(), wrapped)
	if wrapBottom-wrapTop < 2*(oneBottom-oneTop) || wrapRight-wrapLeft > 80 {
		t.Errorf("wrapped text is %dx%d, want it narrower than 80 and taller than one line", wrapRight-wrapLeft, wrapBottom-wrapTop)
	}
	_, lineTop, _, lineBottom := changed(blank(), blank().Text("Go\nimage", 100, 50, image.Font{Size: 16}))
	if lineBottom-lineTop < 2*(oneBottom-oneTop) {
		t.Errorf("text with a newline is %d tall, want two lines", lineBottom-lineTop)
	}
}

func TestTextUsesAFontFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bold.ttf")
	if err := os.WriteFile(path, gobold.TTF, 0o600); err != nil {
		t.Fatal(err)
	}
	blank := func() *image.Image { return image.New().Canvas(200, 100).Fill("fff") }

	regular := blank().Text("Laravel", 100, 50, image.Font{Size: 30})
	bold := blank().Text("Laravel", 100, 50, image.Font{File: path, Size: 30})
	if err := bold.Err(); err != nil {
		t.Fatal(err)
	}
	regularLeft, _, regularRight, _ := changed(blank(), regular)
	boldLeft, _, boldRight, _ := changed(blank(), bold)
	if boldRight-boldLeft <= regularRight-regularLeft {
		t.Errorf("bold text is %d wide and regular %d, want bold wider", boldRight-boldLeft, regularRight-regularLeft)
	}

	invalid := map[string]image.Font{
		"missing file": {File: filepath.Join(t.TempDir(), "missing.ttf")},
		"not a font":   {File: "testdata/quadrants.png"},
		"color":        {Color: "nope"},
		"size":         {Size: -1},
		"huge size":    {Size: 1e300},
	}
	for name, font := range invalid {
		if err := blank().Text("x", 10, 10, font).Err(); err == nil {
			t.Errorf("%s succeeded, want an error", name)
		}
	}
}
