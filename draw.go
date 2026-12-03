package image

import (
	"errors"
	"fmt"
	stdimage "image"
	"image/color"
	"reflect"

	"golang.org/x/image/math/f64"

	"github.com/WendellAdriel/laravel-go-image/internal/raster"
)

// Point is a pixel position, the standard library's image.Point.
type Point = stdimage.Point

// Pt returns the point at x and y.
func Pt(x, y int) Point {
	return stdimage.Pt(x, y)
}

// Shape is something [Image.Draw] draws. The set is closed: [Rectangle],
// [Ellipse], [Circle], [Line], [Polygon], and [Bezier], passed by value.
// Colors are written as [ParseColor] reads them, and an empty background or
// border color draws nothing.
type Shape interface {
	layers() ([]layer, error)
}

// layer is a color and the outlines it fills.
type layer struct {
	color  Color
	pieces []raster.Piece
}

// Border is the outline of a shape: its color and its width in pixels, 1
// when left at 0.
type Border struct {
	Color string
	Width int
}

// Rectangle is a rectangle whose top-left corner is at X and Y. Its border
// is drawn inside it.
type Rectangle struct {
	X, Y          int
	Width, Height int
	Background    string
	Border        Border
}

// Ellipse is an ellipse centered on the pixel at X and Y. Its border is
// drawn centered on its outline.
type Ellipse struct {
	X, Y          int
	Width, Height int
	Background    string
	Border        Border
}

// Circle is a circle centered on the pixel at X and Y. Its border is drawn
// centered on its outline.
type Circle struct {
	X, Y       int
	Diameter   int
	Background string
	Border     Border
}

// Line is a straight line through the centers of two pixels, Width pixels
// wide, 1 when left at 0, in Color, black when left at "". Its ends are
// square and cover both end pixels.
type Line struct {
	From, To Point
	Color    string
	Width    int
}

// Polygon is a closed shape through three or more points. A polygon that
// crosses itself is filled by the nonzero rule, so a pentagram's center is
// filled.
type Polygon struct {
	Points     []Point
	Background string
	Border     Border
}

// Bezier is a Bézier curve: three points draw a quadratic curve, four a
// cubic one, and more a curve of higher degree. The border draws the
// curve, and the background fills the area between it and the line that
// joins its ends.
type Bezier struct {
	Points     []Point
	Background string
	Border     Border
}

// Draw draws the shapes on every frame, in order, blending translucent
// colors over the image:
//
//	img.Draw(image.Rectangle{X: 10, Y: 10, Width: 200, Height: 50, Background: "#f005"})
func (img *Image) Draw(shapes ...Shape) *Image {
	if img.err != nil {
		return img
	}
	for _, shape := range shapes {
		if v := reflect.ValueOf(shape); shape == nil || v.Kind() == reflect.Pointer && v.IsNil() {
			return img.fail(errors.New("image: a shape is nil: pass a shape such as image.Rectangle{...}"))
		}
		layers, err := shape.layers()
		if err != nil {
			return img.fail(err)
		}
		for _, l := range layers {
			img.paint(raster.Mask(img.Bounds(), l.pieces), l.color)
		}
	}

	return img
}

// DrawPixel blends a color, written as [ParseColor] reads it, over the
// pixel at x and y on every frame. A pixel outside the image is skipped.
func (img *Image) DrawPixel(x, y int, value string) *Image {
	c, err := ParseColor(value)
	if err != nil {
		return img.fail(err)
	}
	if img.err != nil || !stdimage.Pt(x, y).In(img.Bounds()) {
		return img
	}

	return img.eachFrame(func(frame *stdimage.NRGBA) *stdimage.NRGBA {
		frame.SetNRGBA(x, y, raster.Over(color.NRGBA(c), frame.NRGBAAt(x, y)))

		return frame
	})
}

// Insert draws the first frame of source over every frame of the image at
// position, such as image.BottomRight.Offset(10, 10) for a watermark.
func (img *Image) Insert(source *Image, position Position) *Image {
	return img.InsertWithOpacity(source, position, 100)
}

// InsertWithOpacity inserts source like [Image.Insert], at opacity percent
// from 0, which leaves the image as it is, to 100.
func (img *Image) InsertWithOpacity(source *Image, position Position, opacity int) *Image {
	if img.err != nil {
		return img
	}
	if source == nil {
		return img.fail(errors.New("image: the image to insert is nil: pass one from a Manager"))
	}
	if source.err != nil {
		return img.fail(source.err)
	}
	if err := checkLevel("opacity", opacity, 0, 100); err != nil {
		return img.fail(err)
	}

	stamp := raster.Clone(source.readFrames()[0].Image)
	at := originOf(position, img.Size(), stamp.Rect.Size())

	return img.eachFrame(func(frame *stdimage.NRGBA) *stdimage.NRGBA {
		return raster.Composite(frame, stamp, at, float64(opacity)/100)
	})
}

// paint blends c over every frame where mask covers it.
func (img *Image) paint(mask *stdimage.Alpha, c Color) *Image {
	return img.eachFrame(func(frame *stdimage.NRGBA) *stdimage.NRGBA { return raster.Paint(frame, mask, color.NRGBA(c)) })
}

func (r Rectangle) layers() ([]layer, error) {
	if r.Width < 1 || r.Height < 1 {
		return nil, fmt.Errorf("image: a rectangle of %dx%d has no pixels: give it a width and height of at least 1", r.Width, r.Height)
	}
	x0, y0 := float64(r.X), float64(r.Y)
	x1, y1 := x0+float64(r.Width), y0+float64(r.Height)

	return shapeLayers(r.Background, []raster.Piece{{raster.Rect(x0, y0, x1, y1)}}, r.Border, func(width float64) []raster.Piece {
		piece := raster.Piece{raster.Rect(x0, y0, x1, y1)}
		if x1-x0 > 2*width && y1-y0 > 2*width {
			piece = append(piece, raster.Rect(x0+width, y0+width, x1-width, y1-width).Reversed())
		}

		return []raster.Piece{piece}
	})
}

func (e Ellipse) layers() ([]layer, error) {
	if e.Width < 1 || e.Height < 1 {
		return nil, fmt.Errorf("image: an ellipse of %dx%d has no pixels: give it a width and height of at least 1", e.Width, e.Height)
	}
	cx, cy := float64(e.X)+0.5, float64(e.Y)+0.5
	rx, ry := float64(e.Width)/2, float64(e.Height)/2

	return shapeLayers(e.Background, []raster.Piece{{raster.Ellipse(cx, cy, rx, ry)}}, e.Border, func(width float64) []raster.Piece {
		half := width / 2
		piece := raster.Piece{raster.Ellipse(cx, cy, rx+half, ry+half)}
		if rx > half && ry > half {
			piece = append(piece, raster.Ellipse(cx, cy, rx-half, ry-half).Reversed())
		}

		return []raster.Piece{piece}
	})
}

func (c Circle) layers() ([]layer, error) {
	if c.Diameter < 1 {
		return nil, fmt.Errorf("image: a circle of diameter %d has no pixels: give it a diameter of at least 1", c.Diameter)
	}

	return Ellipse{X: c.X, Y: c.Y, Width: c.Diameter, Height: c.Diameter, Background: c.Background, Border: c.Border}.layers()
}

func (l Line) layers() ([]layer, error) {
	value := l.Color
	if value == "" {
		value = "000"
	}

	return shapeLayers("", nil, Border{Color: value, Width: l.Width}, func(width float64) []raster.Piece {
		return []raster.Piece{raster.Stroke(centers([]Point{l.From, l.To}), width, false)}
	})
}

func (p Polygon) layers() ([]layer, error) {
	if len(p.Points) < 3 {
		return nil, fmt.Errorf("image: a polygon with %d point(s) has no area: give it at least 3 points", len(p.Points))
	}
	points := centers(p.Points)

	return shapeLayers(p.Background, []raster.Piece{{points}}, p.Border, func(width float64) []raster.Piece {
		return []raster.Piece{raster.Stroke(points, width, true)}
	})
}

func (b Bezier) layers() ([]layer, error) {
	if len(b.Points) < 3 {
		return nil, fmt.Errorf("image: a Bézier curve with %d point(s) is a line: give it at least 3 points", len(b.Points))
	}
	curve := raster.Bezier(centers(b.Points), 64*(len(b.Points)-1))

	return shapeLayers(b.Background, []raster.Piece{{curve}}, b.Border, func(width float64) []raster.Piece {
		return []raster.Piece{raster.Stroke(curve, width, false)}
	})
}

// shapeLayers returns the layers of a shape: its fill pieces in the
// background color, then the pieces outline returns for the border's width
// in the border's color.
func shapeLayers(background string, fill []raster.Piece, border Border, outline func(width float64) []raster.Piece) ([]layer, error) {
	if border.Width < 0 {
		return nil, fmt.Errorf("image: the border width %d is negative: pass 0 for 1 pixel, or a wider border", border.Width)
	}

	var layers []layer
	if background != "" {
		c, err := ParseColor(background)
		if err != nil {
			return nil, err
		}
		layers = append(layers, layer{c, fill})
	}
	if border.Color != "" {
		c, err := ParseColor(border.Color)
		if err != nil {
			return nil, err
		}
		layers = append(layers, layer{c, outline(float64(max(border.Width, 1)))})
	}

	return layers, nil
}

// centers returns the centers of the pixels at points.
func centers(points []Point) raster.Path {
	path := make(raster.Path, len(points))
	for i, p := range points {
		path[i] = f64.Vec2{float64(p.X) + 0.5, float64(p.Y) + 0.5}
	}

	return path
}
