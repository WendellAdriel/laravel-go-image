package image

import (
	"fmt"
	stdimage "image"
	"strings"
)

// Alignment names the point of an image that another image or area lines up
// with, such as its top-left corner or its center. The zero Alignment is
// Center.
type Alignment int

// The alignments, from the image's center to its corners and edges.
const (
	Center Alignment = iota
	TopLeft
	Top
	TopRight
	Left
	Right
	BottomLeft
	Bottom
	BottomRight
)

var alignmentNames = [...]string{"center", "top-left", "top", "top-right", "left", "right", "bottom-left", "bottom", "bottom-right"}

// String returns the alignment's name, such as "top-left".
func (a Alignment) String() string {
	if a < Center || a > BottomRight {
		return fmt.Sprintf("Alignment(%d)", int(a))
	}

	return alignmentNames[a]
}

// ParseAlignment reads an alignment's name, such as "top-left", "top_left",
// "left-top", or "center-top", in any case. "", "center", and "middle" are
// Center.
func ParseAlignment(name string) (Alignment, error) {
	words := strings.NewReplacer("-", "", "_", "", " ", "", "center", "", "middle", "").Replace(strings.ToLower(name))
	switch words {
	case "":
		return Center, nil
	case "topleft", "lefttop":
		return TopLeft, nil
	case "top":
		return Top, nil
	case "topright", "righttop":
		return TopRight, nil
	case "left":
		return Left, nil
	case "right":
		return Right, nil
	case "bottomleft", "leftbottom":
		return BottomLeft, nil
	case "bottom":
		return Bottom, nil
	case "bottomright", "rightbottom":
		return BottomRight, nil
	}

	return Center, fmt.Errorf("image: %q isn't an alignment: use a name such as top-left, top, center, or bottom-right", name)
}

// Offset returns a position x pixels across and y pixels down from the
// alignment, moving away from the edges it aligns to: from a right edge, x
// moves left, and from a bottom edge, y moves up.
func (a Alignment) Offset(x, y int) Position {
	return offset{alignment: a, x: x, y: y}
}

// Position places an area inside another: an [Alignment] alone, such as
// image.Center, or an alignment with an offset, such as
// image.BottomRight.Offset(10, 10).
type Position interface {
	// origin returns where an area of size inner starts inside outer.
	origin(outer, inner stdimage.Point) stdimage.Point
}

func (a Alignment) origin(outer, inner stdimage.Point) stdimage.Point {
	return a.anchor(outer).Sub(a.anchor(inner))
}

// anchor returns the alignment's point on an area of the given size,
// rounding the middle up as Intervention Image does.
func (a Alignment) anchor(size stdimage.Point) stdimage.Point {
	var point stdimage.Point
	switch a {
	case Top, Center, Bottom:
		point.X = (size.X + 1) / 2
	case TopRight, Right, BottomRight:
		point.X = size.X
	}
	switch a {
	case Left, Center, Right:
		point.Y = (size.Y + 1) / 2
	case BottomLeft, Bottom, BottomRight:
		point.Y = size.Y
	}

	return point
}

type offset struct {
	alignment Alignment
	x, y      int
}

func (o offset) origin(outer, inner stdimage.Point) stdimage.Point {
	point := o.alignment.origin(outer, inner)
	switch o.alignment {
	case TopRight, Right, BottomRight:
		point.X -= o.x
	default:
		point.X += o.x
	}
	switch o.alignment {
	case BottomLeft, Bottom, BottomRight:
		point.Y -= o.y
	default:
		point.Y += o.y
	}

	return point
}
