package image

import (
	stdimage "image"
	"image/color"
	"testing"
)

// TestTransformTurnsEveryOrientationUpright stores a 3x2 image as a camera
// would for each Exif orientation and checks that transform restores it.
func TestTransformTurnsEveryOrientationUpright(t *testing.T) {
	upright := [][]uint8{{1, 2, 3}, {4, 5, 6}}
	stored := map[int][][]uint8{
		2: {{3, 2, 1}, {6, 5, 4}},
		3: {{6, 5, 4}, {3, 2, 1}},
		4: {{4, 5, 6}, {1, 2, 3}},
		5: {{1, 4}, {2, 5}, {3, 6}},
		6: {{3, 6}, {2, 5}, {1, 4}},
		7: {{6, 3}, {5, 2}, {4, 1}},
		8: {{4, 1}, {5, 2}, {6, 3}},
	}

	for orientation, rows := range stored {
		source := stdimage.NewNRGBA(stdimage.Rect(0, 0, len(rows[0]), len(rows)))
		for y, row := range rows {
			for x, value := range row {
				source.SetNRGBA(x, y, color.NRGBA{R: value, A: 255})
			}
		}

		got := transform(source, orientation)
		for y, row := range upright {
			for x, want := range row {
				if value := got.NRGBAAt(x, y).R; value != want {
					t.Errorf("orientation %d: pixel (%d, %d) = %d, want %d", orientation, x, y, value, want)
				}
			}
		}
	}
}
