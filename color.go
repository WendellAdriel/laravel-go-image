package image

import (
	"encoding/hex"
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"
)

// Color is a color with straight, non-premultiplied alpha. It implements
// [color.Color].
type Color struct {
	R, G, B, A uint8
}

// ParseColor reads a color written as hex (f00, #ff0000, #ff000080), rgb()
// or rgba(), hsl() or hsla(), a CSS color name, or transparent.
func ParseColor(value string) (Color, error) {
	input := strings.ToLower(strings.TrimSpace(value))

	var (
		c   Color
		err error
	)
	name, _, isFunction := strings.Cut(input, "(")
	switch {
	case input == "transparent":
		return Color{}, nil
	case isFunction:
		c, err = parseFunction(strings.TrimSpace(name), input)
	case namedColors[input] != "":
		c, err = parseHex(namedColors[input])
	default:
		c, err = parseHex(input)
	}
	if err != nil {
		return Color{}, fmt.Errorf("image: %q isn't a color: %w: use hex, rgb(), hsl(), or a color name", value, err)
	}

	return c, nil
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

func parseHex(input string) (Color, error) {
	digits := strings.TrimPrefix(input, "#")
	switch len(digits) {
	case 3, 4:
		var long strings.Builder
		for _, digit := range digits {
			long.WriteString(strings.Repeat(string(digit), 2))
		}
		digits = long.String()
	case 6, 8:
	default:
		return Color{}, fmt.Errorf("hex colors have 3, 4, 6, or 8 digits")
	}

	bytes, err := hex.DecodeString(digits)
	if err != nil {
		return Color{}, err
	}
	if len(bytes) == 3 {
		bytes = append(bytes, 255)
	}

	return Color{R: bytes[0], G: bytes[1], B: bytes[2], A: bytes[3]}, nil
}

func parseFunction(name, input string) (Color, error) {
	switch name {
	case "rgb", "rgba", "srgb", "srgba":
		return parseRGB(input)
	case "hsl", "hsla":
		return parseHSL(input)
	default:
		return Color{}, fmt.Errorf("%s() isn't a color function", name)
	}
}

func parseRGB(input string) (Color, error) {
	values, alpha, err := functionArguments(input)
	if err != nil {
		return Color{}, err
	}

	var channels [3]uint8
	for i, value := range values {
		channel, err := rgbChannel(value)
		if err != nil {
			return Color{}, err
		}
		channels[i] = channel
	}

	return Color{R: channels[0], G: channels[1], B: channels[2], A: alpha}, nil
}

func parseHSL(input string) (Color, error) {
	values, alpha, err := functionArguments(input)
	if err != nil {
		return Color{}, err
	}

	hue, err := number(strings.TrimSuffix(values[0], "deg"), 0, 360)
	if err != nil {
		return Color{}, err
	}
	saturation, err := number(strings.TrimSuffix(values[1], "%"), 0, 100)
	if err != nil {
		return Color{}, err
	}
	lightness, err := number(strings.TrimSuffix(values[2], "%"), 0, 100)
	if err != nil {
		return Color{}, err
	}

	r, g, b := hslToRGB(hue, saturation/100, lightness/100)

	return Color{R: r, G: g, B: b, A: alpha}, nil
}

// functionArguments splits the three channels and the optional alpha of a
// color function written with commas, rgb(10, 20, 30, 0.5), or spaces,
// rgb(10 20 30 / 0.5).
func functionArguments(input string) ([]string, uint8, error) {
	open, close := strings.IndexByte(input, '('), strings.LastIndexByte(input, ')')
	if close != len(input)-1 {
		return nil, 0, fmt.Errorf("color functions end with a parenthesis")
	}

	channels, slashed, hasSlash := strings.Cut(input[open+1:close], "/")
	var values []string
	if strings.Contains(channels, ",") {
		values = strings.Split(channels, ",")
	} else {
		values = strings.Fields(channels)
	}
	if hasSlash {
		values = append(values, slashed)
	}
	for i, value := range values {
		values[i] = strings.TrimSpace(value)
		if values[i] == "" {
			return nil, 0, fmt.Errorf("color functions have no empty values")
		}
	}

	switch {
	case len(values) == 3 && !hasSlash:
		return values, 255, nil
	case len(values) == 4:
		alpha, err := alphaChannel(values[3])

		return values[:3], alpha, err
	default:
		return nil, 0, fmt.Errorf("color functions have three values and an optional alpha")
	}
}

func rgbChannel(value string) (uint8, error) {
	if percent, ok := strings.CutSuffix(value, "%"); ok {
		n, err := number(percent, 0, 100)

		return uint8(math.Round(n / 100 * 255)), err
	}

	n, err := strconv.ParseUint(value, 10, 8)

	return uint8(n), err
}

func alphaChannel(value string) (uint8, error) {
	if percent, ok := strings.CutSuffix(value, "%"); ok {
		n, err := number(percent, 0, 100)

		return uint8(math.Round(n / 100 * 255)), err
	}

	n, err := number(value, 0, 1)

	return uint8(math.Round(n * 255)), err
}

func number(value string, low, high float64) (float64, error) {
	n, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, err
	}
	if math.IsNaN(n) || n < low || n > high {
		return 0, fmt.Errorf("%v is outside %v to %v", n, low, high)
	}

	return n, nil
}

func hslToRGB(hue, saturation, lightness float64) (r, g, b uint8) {
	chroma := (1 - math.Abs(2*lightness-1)) * saturation
	x := chroma * (1 - math.Abs(math.Mod(hue/60, 2)-1))
	m := lightness - chroma/2

	var red, green, blue float64
	switch {
	case hue < 60:
		red, green = chroma, x
	case hue < 120:
		red, green = x, chroma
	case hue < 180:
		green, blue = chroma, x
	case hue < 240:
		green, blue = x, chroma
	case hue < 300:
		red, blue = x, chroma
	default:
		red, blue = chroma, x
	}

	channel := func(v float64) uint8 { return uint8(math.Round((v + m) * 255)) }

	return channel(red), channel(green), channel(blue)
}
