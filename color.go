package image

import (
	"fmt"
	"image/color"
	"strings"

	"github.com/WendellAdriel/laravel-go-image/internal/colors"
)

// Color is a color with straight, non-premultiplied alpha. It implements
// [color.Color].
type Color struct {
	R, G, B, A uint8
}

// ParseColor reads a color written as hex (f00, #ff0000, #ff000080), rgb()
// or rgba(), hsl() or hsla(), a CSS color name, or transparent.
func ParseColor(value string) (Color, error) {
	c, err := colors.Parse(strings.ToLower(strings.TrimSpace(value)))
	if err != nil {
		return Color{}, fmt.Errorf("image: %q isn't a color: %w: use hex, rgb(), hsl(), or a color name", value, err)
	}

	return Color(c), nil
}

// Hex returns the color as hex without #, such as ff0000, with a fourth
// alpha byte when the color isn't opaque.
func (c Color) Hex() string {
	if c.A == 255 {
		return fmt.Sprintf("%02x%02x%02x", c.R, c.G, c.B)
	}

	return fmt.Sprintf("%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}

// RGBA returns the alpha-premultiplied red, green, blue, and alpha values.
func (c Color) RGBA() (r, g, b, a uint32) {
	return color.NRGBA(c).RGBA()
}
