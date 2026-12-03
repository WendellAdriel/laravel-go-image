package raster

import (
	"image"
	"math"
	"testing"

	"golang.org/x/image/math/f64"
)

func TestMaskCoversOnlyWhatThePiecesReach(t *testing.T) {
	bounds := image.Rect(0, 0, 4000, 4000)
	mask := Mask(bounds, []Piece{{Rect(10, 10, 20, 20)}})
	if mask.Rect != image.Rect(10, 10, 20, 20) {
		t.Fatalf("mask covers %v, want only the 10x10 square", mask.Rect)
	}
	if got := mask.AlphaAt(15, 15).A; got != 255 {
		t.Fatalf("inside the square = %d, want 255", got)
	}
}

func TestMaskClipsFarCoordinates(t *testing.T) {
	// A triangle with a vertex a billion pixels away covers the top-left
	// half of the 64x64 image along the diagonal from 0,64 to 64,0 only if
	// clipping keeps its edges exact.
	far := 1e9
	triangle := Piece{{{0, 0}, {far, 0}, {0, far}}}
	mask := Mask(image.Rect(0, 0, 64, 64), []Piece{triangle})
	for _, p := range []image.Point{{0, 0}, {63, 0}, {0, 63}, {40, 20}} {
		if got := mask.AlphaAt(p.X, p.Y).A; got != 255 {
			t.Errorf("pixel %v = %d, want covered", p, got)
		}
	}

	ring := Piece{Ellipse(32, 32, 1e7, 1e7), Ellipse(32, 32, 1e7-100, 1e7-100).Reversed()}
	if got := Mask(image.Rect(0, 0, 64, 64), []Piece{ring}).AlphaAt(32, 32).A; got != 0 {
		t.Errorf("the hole of a huge ring = %d, want uncovered", got)
	}
}

func TestStrokeEndsSquareAndJoinsRound(t *testing.T) {
	line := Stroke([]f64.Vec2{{2.5, 5.5}, {12.5, 5.5}}, 1, false)
	mask := Mask(image.Rect(0, 0, 16, 16), []Piece{line})
	for _, x := range []int{2, 7, 12} {
		if got := mask.AlphaAt(x, 5).A; got != 255 {
			t.Errorf("pixel %d,5 = %d, want covered to the end pixels", x, got)
		}
	}
	if got := mask.AlphaAt(1, 5).A; got != 0 {
		t.Errorf("pixel 1,5 = %d, want nothing past the end", got)
	}

	dot := Mask(image.Rect(0, 0, 16, 16), []Piece{Stroke([]f64.Vec2{{5.5, 5.5}, {5.5, 5.5}}, 1, false)})
	if got := dot.AlphaAt(5, 5).A; got != 255 {
		t.Errorf("a zero-length line = %d, want its pixel covered", got)
	}

	// The two segments overlap at the corner; one winding keeps it covered.
	corner := Mask(image.Rect(0, 0, 16, 16), []Piece{Stroke([]f64.Vec2{{2.5, 2.5}, {10.5, 2.5}, {10.5, 10.5}}, 3, false)})
	if got := corner.AlphaAt(10, 2).A; got != 255 {
		t.Errorf("the corner = %d, want covered", got)
	}
}

func TestExtentSurvivesHugeAndBrokenPoints(t *testing.T) {
	if got := extent(Piece{{{math.NaN(), 0}, {1, 1}, {2, 2}}}); got.Dx() < 0 {
		t.Fatalf("extent with NaN = %v", got)
	}
	if got := extent(Piece{{{-1e300, 0}, {1e300, 1}}}); got.Min.X != math.MinInt32 || got.Max.X != math.MaxInt32 {
		t.Fatalf("extent = %v, want it clamped to int32", got)
	}
}
