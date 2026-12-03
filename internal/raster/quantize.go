package raster

import (
	"image"
	"slices"
)

// rgb is a color without alpha.
type rgb [3]uint8

// entry is a histogram bucket: its number, the average color of its pixels,
// and how many pixels fell in it.
type entry struct {
	bucket int
	color  rgb
	count  int
}

// bucketOf returns the histogram bucket of a color, keeping 5 bits of each
// channel.
func bucketOf(r, g, b uint8) int {
	return int(r>>3)<<10 | int(g>>3)<<5 | int(b>>3)
}

// ReduceColors replaces the colors of frame's visible pixels with at most
// limit colors chosen by median cut, in place, keeping each pixel's alpha.
// A frame that already has limit colors or fewer stays as it is. Colors are
// grouped in a 32768-bucket histogram first, so the work grows with the
// pixels, not with how many colors they hold.
func ReduceColors(frame *image.NRGBA, limit int) *image.NRGBA {
	pix := frame.Pix
	if fewColors(pix, limit) {
		return frame
	}

	var counts [1 << 15]int
	var sums [1 << 15][3]int
	for i := 0; i+3 < len(pix); i += 4 {
		if pix[i+3] == 0 {
			continue
		}
		bucket := bucketOf(pix[i], pix[i+1], pix[i+2])
		counts[bucket]++
		for c := range 3 {
			sums[bucket][c] += int(pix[i+c])
		}
	}

	var entries []entry
	for bucket, count := range counts {
		if count == 0 {
			continue
		}
		var mean rgb
		for c := range 3 {
			mean[c] = uint8((sums[bucket][c] + count/2) / count) // #nosec G115 -- an average of bytes.
		}
		entries = append(entries, entry{bucket, mean, count})
	}

	var palette [1 << 15]rgb
	for _, group := range medianCut(entries, limit) {
		average := averageOf(group)
		for _, e := range group {
			palette[e.bucket] = average
		}
	}

	for i := 0; i+3 < len(pix); i += 4 {
		if pix[i+3] > 0 {
			c := palette[bucketOf(pix[i], pix[i+1], pix[i+2])]
			pix[i], pix[i+1], pix[i+2] = c[0], c[1], c[2]
		}
	}

	return frame
}

// fewColors reports whether the visible pixels hold limit colors or fewer,
// stopping as soon as they hold more.
func fewColors(pix []uint8, limit int) bool {
	seen := make(map[rgb]struct{}, limit+1)
	for i := 0; i+3 < len(pix); i += 4 {
		if pix[i+3] == 0 {
			continue
		}
		seen[rgb{pix[i], pix[i+1], pix[i+2]}] = struct{}{}
		if len(seen) > limit {
			return false
		}
	}

	return true
}

// box is a group of colors and the channel whose values spread the most
// across it.
type box struct {
	entries       []entry
	channel, span int
}

func newBox(entries []entry) box {
	b := box{entries: entries}
	for c := range 3 {
		low, high := 255, 0
		for _, e := range entries {
			low, high = min(low, int(e.color[c])), max(high, int(e.color[c]))
		}
		if high-low > b.span {
			b.channel, b.span = c, high-low
		}
	}

	return b
}

// medianCut splits the colors into at most limit boxes, each time halving
// the box with the widest channel at its pixel median. Entries arrive in
// bucket order and sort stably, so the result is the same on every run.
func medianCut(entries []entry, limit int) [][]entry {
	boxes := []box{newBox(entries)}
	for len(boxes) < limit {
		widest := -1
		for i, b := range boxes {
			if len(b.entries) > 1 && b.span > 0 && (widest < 0 || b.span > boxes[widest].span) {
				widest = i
			}
		}
		if widest < 0 {
			break
		}

		entries, channel := boxes[widest].entries, boxes[widest].channel
		slices.SortStableFunc(entries, func(a, b entry) int { return int(a.color[channel]) - int(b.color[channel]) })
		total := 0
		for _, e := range entries {
			total += e.count
		}
		split, seen := 1, 0
		for i, e := range entries[:len(entries)-1] {
			seen += e.count
			split = i + 1
			if seen*2 >= total {
				break
			}
		}
		boxes[widest] = newBox(entries[:split])
		boxes = append(boxes, newBox(entries[split:]))
	}

	groups := make([][]entry, len(boxes))
	for i, b := range boxes {
		groups[i] = b.entries
	}

	return groups
}

// averageOf returns the pixel-weighted average color of a group.
func averageOf(group []entry) rgb {
	var sums [3]int
	total := 0
	for _, e := range group {
		for c := range sums {
			sums[c] += int(e.color[c]) * e.count
		}
		total += e.count
	}
	var average rgb
	for c := range sums {
		average[c] = uint8((sums[c] + total/2) / total) // #nosec G115 -- an average of bytes.
	}

	return average
}
