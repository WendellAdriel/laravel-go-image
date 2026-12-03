package image

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	stdimage "image"
	"image/color"
	"image/color/palette"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"time"

	"github.com/HugoSmits86/nativewebp"
	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"

	"go.laravel.com/storage"
)

// defaultQuality is the quality lossy formats encode with unless [Quality]
// sets one.
const defaultQuality = 75

// Option changes how an image encodes.
type Option func(o *options)

type options struct {
	quality int
}

// Quality sets the quality of lossy formats from 0 to 100. Only JPEG is
// lossy; the other formats ignore it.
func Quality(quality int) Option {
	return func(o *options) {
		o.quality = quality
	}
}

// Encoded is an image encoded in a format, ready to send or store.
type Encoded struct {
	data   []byte
	format Format
}

// Bytes returns the encoded file's contents.
func (e *Encoded) Bytes() []byte {
	return e.data
}

// Format returns the format the image was encoded in.
func (e *Encoded) Format() Format {
	return e.format
}

// MediaType returns the encoded file's media type, such as image/webp.
func (e *Encoded) MediaType() string {
	return e.format.MediaType()
}

// DataURI returns the encoded file as a Base64 data URI.
func (e *Encoded) DataURI() string {
	return "data:" + e.MediaType() + ";base64," + base64.StdEncoding.EncodeToString(e.data)
}

// Encode encodes the image in format, or in the format it was decoded from
// when format is "", or as JPEG for an image created in code. The format may
// also be any name [FormatOf] reads, such as "jpg". Formats other than GIF
// encode only the first frame of an animation. AVIF and HEIC return an error
// that matches [ErrNotSupported].
func (img *Image) Encode(format Format, opts ...Option) (*Encoded, error) {
	if img.err != nil {
		return nil, img.err
	}

	o := options{quality: defaultQuality}
	for _, apply := range opts {
		apply(&o)
	}
	if o.quality < 0 || o.quality > 100 {
		return nil, fmt.Errorf("image: the quality %d is outside 0 to 100: pass image.Quality a value in that range", o.quality)
	}

	format, err := img.targetFormat(format)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err = img.encodeTo(&buf, format, o); err != nil {
		return nil, err
	}

	return &Encoded{data: buf.Bytes(), format: format}, nil
}

// Save encodes the image in the format of path's extension and writes it to
// path. When path is "", it writes to the file the image was opened from, in
// that file's extension's format or else the format it was decoded from.
func (img *Image) Save(path string, opts ...Option) error {
	var encoded *Encoded
	var err error
	switch {
	case path != "":
		encoded, err = img.encodeFor(path, opts)
	case img.origin.Path == "":
		return errors.New("image: the image wasn't opened from a file: give Save a path")
	default:
		path = img.origin.Path
		format, unknown := FormatOf(path)
		if unknown != nil {
			format = img.origin.Format
		}
		encoded, err = img.Encode(format, opts...)
	}
	if err != nil {
		return err
	}

	// #nosec G306 -- saved images are meant to be read, like any other file the application writes.
	if err := os.WriteFile(path, encoded.data, 0o644); err != nil {
		return fmt.Errorf("image: saving %s: %w", path, err)
	}

	return nil
}

// Store encodes the image in the format of path's extension and writes it
// to path on a storage disk, such as storage.From(r) for the default disk.
func (img *Image) Store(ctx context.Context, disk *storage.Disk, path string, opts ...Option) error {
	encoded, err := img.encodeFor(path, opts)
	if err != nil {
		return err
	}

	if err := disk.Put(ctx, path, encoded.data); err != nil {
		return fmt.Errorf("image: storing %s: %w", path, err)
	}

	return nil
}

func (img *Image) encodeFor(path string, opts []Option) (*Encoded, error) {
	format, err := FormatOf(path)
	if err != nil {
		return nil, err
	}

	return img.Encode(format, opts...)
}

func (img *Image) targetFormat(format Format) (Format, error) {
	switch {
	case format == "" && img.origin.Format != "":
		return img.origin.Format, nil
	case format == "":
		return JPEG, nil
	default:
		return FormatOf(string(format))
	}
}

func (img *Image) encodeTo(buf *bytes.Buffer, format Format, o options) error {
	first := img.frames[0].Image

	var err error
	switch format {
	case JPEG:
		err = jpeg.Encode(buf, flatten(first, img.background), &jpeg.Options{Quality: o.quality})
	case PNG:
		err = png.Encode(buf, first)
	case GIF:
		err = gif.EncodeAll(buf, img.gif())
	case WEBP:
		err = nativewebp.Encode(buf, first, nil)
	case BMP:
		err = bmp.Encode(buf, flatten(first, img.background))
	case TIFF:
		err = tiff.Encode(buf, first, &tiff.Options{Compression: tiff.Deflate})
	case AVIF, HEIC:
		return fmt.Errorf("%w: encoding %s needs a C library: encode as WebP or JPEG instead", ErrNotSupported, format)
	}
	if err != nil {
		return fmt.Errorf("image: encoding %s: %w", format, err)
	}

	return nil
}

// gif quantizes every frame to the web-safe palette, keeping transparency.
// The palette is a 6x6x6 cube, so a color's index is its rounded position.
func (img *Image) gif() *gif.GIF {
	colors := append(color.Palette{color.Transparent}, palette.WebSafe...)
	animation := &gif.GIF{LoopCount: img.loops}
	for _, frame := range img.frames {
		paletted := stdimage.NewPaletted(frame.Image.Rect, colors)
		for y := range frame.Image.Rect.Dy() {
			for x := range frame.Image.Rect.Dx() {
				c := frame.Image.NRGBAAt(x, y)
				if c.A < 128 {
					continue
				}
				index := 1 + (int(c.R)+25)/51*36 + (int(c.G)+25)/51*6 + (int(c.B)+25)/51
				paletted.SetColorIndex(x, y, uint8(index)) // #nosec G115 -- the palette has 217 colors.
			}
		}
		animation.Image = append(animation.Image, paletted)
		animation.Delay = append(animation.Delay, int((frame.Delay+5*time.Millisecond)/(10*time.Millisecond)))
		animation.Disposal = append(animation.Disposal, gif.DisposalBackground)
	}

	return animation
}

// flatten draws source over background for formats without transparency.
func flatten(source *stdimage.NRGBA, background Color) *stdimage.NRGBA {
	target := stdimage.NewNRGBA(source.Rect)
	for i := 0; i < len(source.Pix); i += 4 {
		alpha := uint32(source.Pix[i+3])
		for channel, under := range []uint8{background.R, background.G, background.B} {
			over := uint32(source.Pix[i+channel])
			target.Pix[i+channel] = uint8((over*alpha + uint32(under)*(255-alpha) + 127) / 255) // #nosec G115 -- a weighted average of bytes.
		}
		target.Pix[i+3] = 255
	}

	return target
}
