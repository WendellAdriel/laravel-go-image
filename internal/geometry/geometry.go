// Package geometry computes the sizes and anchor points that resizing,
// cropping, and placing images use.
package geometry

import (
	"image"
	"math"
)

// Place is where an anchor sits along one side of an area.
type Place int

// The places along a side: its start, its middle, and its end.
const (
	Start Place = iota
	Middle
	End
)

// Anchor returns the point of an area of size at the given places across
// and down, rounding the middle up as Intervention Image does.
func Anchor(size image.Point, across, down Place) image.Point {
	return image.Pt(along(size.X, across), along(size.Y, down))
}

func along(length int, place Place) int {
	switch place {
	case Middle:
		return (length + 1) / 2
	case End:
		return length
	default:
		return 0
	}
}

// Resized returns size with the sides that aren't 0 replaced.
func Resized(size image.Point, width, height int) image.Point {
	if width > 0 {
		size.X = width
	}
	if height > 0 {
		size.Y = height
	}

	return size
}

// Scaled returns size scaled to width, to height, or to fit within both,
// keeping its aspect ratio. A side of 0 isn't a target.
func Scaled(size image.Point, width, height int) image.Point {
	switch {
	case width > 0 && height > 0:
		return image.Pt(min(proportionalWidth(size, height), width), min(proportionalHeight(size, width), height))
	case width > 0:
		return image.Pt(width, proportionalHeight(size, width))
	case height > 0:
		return image.Pt(proportionalWidth(size, height), height)
	default:
		return size
	}
}

// Contained returns the largest size with size's aspect ratio that fits
// within bounds.
func Contained(size, bounds image.Point) image.Point {
	result := image.Pt(bounds.X, proportionalHeight(size, bounds.X))
	if result.Y > bounds.Y {
		result = image.Pt(proportionalWidth(size, bounds.Y), bounds.Y)
	}

	return result
}

// Capped returns size with each side no larger than limit's.
func Capped(size, limit image.Point) image.Point {
	return image.Pt(min(size.X, limit.X), min(size.Y, limit.Y))
}

func proportionalWidth(size image.Point, height int) int {
	return proportional(float64(height) * float64(size.X) / float64(size.Y))
}

func proportionalHeight(size image.Point, width int) int {
	return proportional(float64(width) * float64(size.Y) / float64(size.X))
}

// proportional rounds a side to at least 1, capping it at math.MaxInt32 so
// the conversion can't overflow; callers refuse sizes that large.
func proportional(side float64) int {
	return int(max(1, min(math.Round(side), math.MaxInt32)))
}

// Rotated returns the size of the box that holds an area of size turned by
// degrees, rounding up as GD does. The small margin keeps float error on
// exact sides from adding a pixel.
func Rotated(size image.Point, degrees float64) image.Point {
	sin, cos := math.Sincos(degrees * math.Pi / 180)
	sin, cos = math.Abs(sin), math.Abs(cos)
	width := float64(size.X)*cos + float64(size.Y)*sin
	height := float64(size.X)*sin + float64(size.Y)*cos

	return image.Pt(proportional(math.Ceil(width-1e-9)), proportional(math.Ceil(height-1e-9)))
}
