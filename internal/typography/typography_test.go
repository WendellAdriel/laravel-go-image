package typography

import (
	"image"
	"strings"
	"testing"

	"github.com/WendellAdriel/laravel-go-image/internal/geometry"
)

func TestLayoutSplitsLinesAndWraps(t *testing.T) {
	face, err := Face("", 16)
	if err != nil {
		t.Fatal(err)
	}

	lines := map[string][]string{
		"one\ntwo":   {"one", "two"},
		"one\r\ntwo": {"one", "two"},
		"one\rtwo":   {"one", "two"},
		"a    b":     {"a    b"},
	}
	for text, want := range lines {
		if got := Layout(face, text, 20, 1000).lines; strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("Layout(%q) = %q, want %q", text, got, want)
		}
	}

	wrapped := Layout(face, "Go image package for Laravel", 20, 80)
	for i, width := range wrapped.widths {
		if width > 80 {
			t.Errorf("line %q is %v wide, want at most 80", wrapped.lines[i], width)
		}
	}
	if len(wrapped.lines) < 3 {
		t.Errorf("wrapped into %q, want at least 3 lines", wrapped.lines)
	}
	if got := Layout(face, "Supercalifragilistic", 20, 10).lines; len(got) != 1 {
		t.Errorf("a long word wrapped into %q, want it kept whole", got)
	}
}

func TestDrawAlignsLinesAndSkipsWhatsOutside(t *testing.T) {
	face, err := Face("", 16)
	if err != nil {
		t.Fatal(err)
	}
	block := Layout(face, "wide line here\nx", 20, 0)
	leftmost := func(across geometry.Place) int {
		mask := image.NewAlpha(image.Rect(0, 0, 200, 60))
		block.Draw(mask, image.Pt(0, 0), across)
		for x := range 200 {
			for y := 22; y < 45; y++ {
				if mask.AlphaAt(x, y).A > 0 {
					return x
				}
			}
		}

		return -1
	}
	start, middle, end := leftmost(geometry.Start), leftmost(geometry.Middle), leftmost(geometry.End)
	if start >= middle || middle >= end {
		t.Errorf("the short line starts at %d, %d, %d for start, middle, end; want them in order", start, middle, end)
	}

	far := image.NewAlpha(image.Rect(0, 1000, 10, 1010))
	block.Draw(far, image.Pt(0, 0), geometry.Start)
	for _, a := range far.Pix {
		if a != 0 {
			t.Fatal("drew lines outside the mask")
		}
	}
}
