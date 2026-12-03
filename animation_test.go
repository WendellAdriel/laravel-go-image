package image_test

import (
	"testing"

	image "github.com/WendellAdriel/laravel-go-image"
)

func TestRemoveAnimationKeepsOneFrame(t *testing.T) {
	img := open(t, "animation.gif").RemoveAnimation(1)
	assertModified(t, img, 10, 10, pixel{5, 5, green})
	if img.IsAnimated() {
		t.Fatal("still animated after RemoveAnimation")
	}

	if err := open(t, "animation.gif").RemoveAnimation(3).Err(); err == nil {
		t.Fatal("RemoveAnimation(3) on 3 frames succeeded, want an error")
	}
}

func TestSliceAnimationKeepsARange(t *testing.T) {
	rest := open(t, "animation.gif").SliceAnimation(1, 0)
	if err := rest.Err(); err != nil {
		t.Fatal(err)
	}
	if len(rest.Frames()) != 2 || image.Color(rest.Frames()[1].Image.NRGBAAt(5, 5)) != blue {
		t.Fatalf("SliceAnimation(1, 0) kept %d frames, want green and blue", len(rest.Frames()))
	}

	img := open(t, "animation.gif")
	before := img.Frames()
	img.SliceAnimation(1, 1).Invert()
	if got := image.Color(before[0].Image.NRGBAAt(5, 5)); got != red {
		t.Fatalf("an earlier Frames() slice changed to %v, want it untouched by the slice", got)
	}

	one := open(t, "animation.gif").SliceAnimation(2, 5)
	assertModified(t, one, 10, 10, pixel{5, 5, blue})

	for name, modify := range map[string]func(img *image.Image) *image.Image{
		"offset past the end": func(img *image.Image) *image.Image { return img.SliceAnimation(3, 0) },
		"negative offset":     func(img *image.Image) *image.Image { return img.SliceAnimation(-1, 0) },
		"negative length":     func(img *image.Image) *image.Image { return img.SliceAnimation(0, -1) },
	} {
		if err := modify(open(t, "animation.gif")).Err(); err == nil {
			t.Errorf("%s succeeded, want an error", name)
		}
	}
}

func TestSetLoopsRoundTripsThroughGIF(t *testing.T) {
	for _, loops := range []int{-1, 0, 3} {
		encoded, err := open(t, "animation.gif").SetLoops(loops).Encode(image.GIF)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := image.New().Decode(encoded.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		if decoded.Loops() != loops {
			t.Errorf("loops = %d, want %d", decoded.Loops(), loops)
		}
	}

	if err := open(t, "animation.gif").SetLoops(-2).Err(); err == nil {
		t.Fatal("SetLoops(-2) succeeded, want an error")
	}
}
