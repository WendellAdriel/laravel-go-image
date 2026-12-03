package raster

import (
	"image"
	"slices"
)

// rgb is a color without alpha.
type rgb [3]uint8

// entry is a color and how many pixels have it.
type entry struct {
	color rgb
	count int
}

// ReduceColors replaces the colors of frame's visible pixels with at most
// limit colors chosen by median cut, in place, keeping each pixel's alpha.
// A frame that already has limit colors or fewer stays as it is.
func ReduceColors(frame *image.NRGBA, limit int) *image.NRGBA {
	counts := map[rgb]int{}
	pix := frame.Pix
	for i := 0; i+3 < len(pix); i += 4 {
		if pix[i+3] > 0 {
			counts[rgb{pix[i], pix[i+1], pix[i+2]}]++
		}
	}
	if len(counts) <= limit {
		return frame
	}

	entries := make([]entry, 0, len(counts))
	for c, count := range counts {
		entries = append(entries, entry{c, count})
	}
	palette := medianCut(entries, limit)
	nearest := make(map[rgb]rgb, len(counts))
	for c := range counts {
		nearest[c] = closest(palette, c)
	}
	for i := 0; i+3 < len(pix); i += 4 {
		if pix[i+3] > 0 {
			c := nearest[rgb{pix[i], pix[i+1], pix[i+2]}]
			pix[i], pix[i+1], pix[i+2] = c[0], c[1], c[2]
		}
	}

	return frame
}

// medianCut splits the colors into at most limit boxes, each time halving
// the box with the widest channel at its pixel median, and returns each
// box's average color.
func medianCut(entries []entry, limit int) []rgb {
	boxes := [][]entry{entries}
	for len(boxes) < limit {
		widest, channel, span := -1, 0, 0
		for i, box := range boxes {
			if len(box) < 2 {
				continue
			}
			if c, s := widestChannel(box); s > span {
				widest, channel, span = i, c, s
			}
		}
		if widest < 0 {
			break
		}

		box := boxes[widest]
		slices.SortFunc(box, func(a, b entry) int { return int(a.color[channel]) - int(b.color[channel]) })
		total := 0
		for _, e := range box {
			total += e.count
		}
		split, seen := 1, 0
		for i, e := range box[:len(box)-1] {
			seen += e.count
			split = i + 1
			if seen*2 >= total {
				break
			}
		}
		boxes[widest] = box[:split]
		boxes = append(boxes, box[split:])
	}

	palette := make([]rgb, len(boxes))
	for i, box := range boxes {
		var sums [3]int
		total := 0
		for _, e := range box {
			for c := range sums {
				sums[c] += int(e.color[c]) * e.count
			}
			total += e.count
		}
		for c := range sums {
			palette[i][c] = uint8((sums[c] + total/2) / total) // #nosec G115 -- an average of bytes.
		}
	}

	return palette
}

// widestChannel returns the channel whose values spread the most across
// box, and how far they spread.
func widestChannel(box []entry) (channel, span int) {
	for c := range 3 {
		low, high := 255, 0
		for _, e := range box {
			low, high = min(low, int(e.color[c])), max(high, int(e.color[c]))
		}
		if high-low > span {
			channel, span = c, high-low
		}
	}

	return channel, span
}

// closest returns the palette color nearest to c.
func closest(palette []rgb, c rgb) rgb {
	best, distance := palette[0], -1
	for _, p := range palette {
		d := 0
		for i := range c {
			diff := int(p[i]) - int(c[i])
			d += diff * diff
		}
		if distance < 0 || d < distance {
			best, distance = p, d
		}
	}

	return best
}
