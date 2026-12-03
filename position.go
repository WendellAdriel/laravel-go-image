package image

import (
	"fmt"
	stdimage "image"
	"strings"

	"github.com/WendellAdriel/laravel-go-image/internal/geometry"
)

// Alignment names the point of an image that another image or area lines up
// with, such as its top-left corner or its center. The zero Alignment is
// Center, and values other than the named constants act as Center.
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
// image.BottomRight.Offset(10, 10). A nil Position is Center.
type Position interface {
	// origin returns where an area of size inner starts inside outer.
	origin(outer, inner stdimage.Point) stdimage.Point
}

func (a Alignment) origin(outer, inner stdimage.Point) stdimage.Point {
	return a.anchor(outer).Sub(a.anchor(inner))
}

// anchor returns the alignment's point on an area of the given size.
func (a Alignment) anchor(size stdimage.Point) stdimage.Point {
	across, down := a.places()

	return geometry.Anchor(size, across, down)
}

// places returns where the alignment sits across and down an area.
func (a Alignment) places() (across, down geometry.Place) {
	across, down = geometry.Middle, geometry.Middle
	switch a {
	case TopLeft, Left, BottomLeft:
		across = geometry.Start
	case TopRight, Right, BottomRight:
		across = geometry.End
	}
	switch a {
	case TopLeft, Top, TopRight:
		down = geometry.Start
	case BottomLeft, Bottom, BottomRight:
		down = geometry.End
	}

	return across, down
}

// originOf returns where an area of size inner starts inside outer at
// position, treating a nil position as Center.
func originOf(position Position, outer, inner stdimage.Point) stdimage.Point {
	if position == nil {
		position = Center
	}

	return position.origin(outer, inner)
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
