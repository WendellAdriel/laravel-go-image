package image

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	stdimage "image"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/url"
	"os"
	"strings"
	"time"

	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
	"golang.org/x/image/webp"

	"go.laravel.com/storage"
	"go.laravel.com/web"

	"github.com/WendellAdriel/laravel-go-image/internal/exif"
)

// Open reads the image file at path. A missing file returns an error that
// matches fs.ErrNotExist.
func (m *Manager) Open(path string) (*Image, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- reading the caller's path is the point.
	if err != nil {
		return nil, fmt.Errorf("image: opening %s: %w", path, err)
	}

	img, err := m.Decode(data)
	if err != nil {
		return nil, err
	}
	img.origin.Path = path

	return img, nil
}

// Decode reads an image from its encoded bytes, such as a JPEG or PNG file's
// contents. Data that isn't an image returns an error that matches
// [ErrDecoder], and AVIF or HEIC data one that matches [ErrNotSupported].
func (m *Manager) Decode(data []byte) (*Image, error) {
	format, ok := detect(data)
	if !ok {
		return nil, fmt.Errorf("%w: its first bytes match no image format: send a JPEG, PNG, GIF, WebP, BMP, or TIFF file", ErrDecoder)
	}

	frames, loops, err := decodeFrames(format, data, m.config.DecodeAnimation)
	if err != nil {
		return nil, err
	}

	img := m.newImage(frames)
	img.loops = loops
	img.origin.Format = format
	img.exif = exif.Read(data)
	if orientation, ok := img.exif["IFD0.Orientation"].(int); ok && m.config.AutoOrientation {
		img.orient(orientation)
	}

	return img, nil
}

// Read reads an image from r, such as an HTTP response body.
func (m *Manager) Read(r io.Reader) (*Image, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("image: reading: %w", err)
	}

	return m.Decode(data)
}

// Upload reads an uploaded image from a request.
func (m *Manager) Upload(upload *web.Upload) (*Image, error) {
	if upload == nil {
		return nil, errors.New("image: no file was uploaded: require the form field with a validation rule before reading it")
	}
	file, err := upload.Open()
	if err != nil {
		return nil, fmt.Errorf("image: opening the upload %s: %w", upload.Name, err)
	}
	defer func() { _ = file.Close() }()

	return m.Read(file)
}

// Load reads the image at path on a storage disk, such as
// storage.From(r) for the default disk.
func (m *Manager) Load(ctx context.Context, disk *storage.Disk, path string) (*Image, error) {
	data, err := disk.Get(ctx, path)
	if err != nil {
		return nil, fmt.Errorf("image: loading %s: %w", path, err)
	}

	return m.Decode(data)
}

// Base64 reads an image from its Base64 encoding.
func (m *Manager) Base64(encoded string) (*Image, error) {
	data, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(strings.TrimSpace(encoded), "="))
	if err != nil {
		return nil, fmt.Errorf("%w: the text isn't Base64: %w", ErrDecoder, err)
	}

	return m.Decode(data)
}

// DataURI reads an image from a data URI, such as
// data:image/png;base64,iVBORw0KGgo...
func (m *Manager) DataURI(uri string) (*Image, error) {
	header, payload, found := strings.Cut(strings.TrimSpace(uri), ",")
	if !found || !strings.HasPrefix(header, "data:") {
		return nil, fmt.Errorf("%w: data URIs start with data: and hold their data after a comma", ErrDecoder)
	}

	if strings.HasSuffix(header, ";base64") {
		return m.Base64(payload)
	}
	data, err := url.PathUnescape(payload)
	if err != nil {
		return nil, fmt.Errorf("%w: the data URI's percent-encoding is invalid: %w", ErrDecoder, err)
	}

	return m.Decode([]byte(data))
}

// FromImage copies a standard library image into an Image.
func (m *Manager) FromImage(source stdimage.Image) *Image {
	return m.newImage([]Frame{{Image: toNRGBA(source)}})
}

// Canvas returns a transparent image of the given size.
func (m *Manager) Canvas(width, height int) *Image {
	if width < 1 || height < 1 {
		img := m.newImage([]Frame{{Image: stdimage.NewNRGBA(stdimage.Rectangle{})}})

		return img.fail(fmt.Errorf("image: a canvas of %dx%d has no pixels: give it a width and height of at least 1", width, height))
	}

	return m.newImage([]Frame{{Image: stdimage.NewNRGBA(stdimage.Rect(0, 0, width, height))}})
}

func (m *Manager) newImage(frames []Frame) *Image {
	return &Image{frames: frames, background: m.background(), exif: map[string]any{}}
}

// maxPixels caps the pixels an image may hold across its frames, so a small
// file that declares a huge size can't exhaust memory.
const maxPixels = 1 << 26

// decodeConfigs read each format's size without decoding its pixels.
var decodeConfigs = map[Format]func(io.Reader) (stdimage.Config, error){
	JPEG: jpeg.DecodeConfig,
	PNG:  png.DecodeConfig,
	GIF:  gif.DecodeConfig,
	BMP:  bmp.DecodeConfig,
	TIFF: tiff.DecodeConfig,
	WEBP: webp.DecodeConfig,
}

func decodeFrames(format Format, data []byte, animation bool) ([]Frame, int, error) {
	decodeConfig, ok := decodeConfigs[format]
	if !ok {
		return nil, 0, fmt.Errorf("%w: decoding %s needs a C library: convert it to JPEG, PNG, or WebP first", ErrNotSupported, format)
	}
	cfg, err := decodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, 0, fmt.Errorf("%w: %s: %w", ErrDecoder, format, err)
	}
	if err := checkSize(cfg.Width, cfg.Height, 1); err != nil {
		return nil, 0, err
	}

	var decoded stdimage.Image
	switch format {
	case GIF:
		return decodeGIF(data, animation)
	case JPEG:
		decoded, err = jpeg.Decode(bytes.NewReader(data))
	case PNG:
		decoded, err = png.Decode(bytes.NewReader(data))
	case BMP:
		decoded, err = bmp.Decode(bytes.NewReader(data))
	case TIFF:
		decoded, err = tiff.Decode(bytes.NewReader(data))
	case WEBP:
		decoded, err = webp.Decode(bytes.NewReader(data))
	}
	if err != nil {
		return nil, 0, fmt.Errorf("%w: %s: %w", ErrDecoder, format, err)
	}

	return []Frame{{Image: toNRGBA(decoded)}}, 0, nil
}

// decodeGIF draws each frame over what the previous frames left, as a
// browser plays the animation.
func decodeGIF(data []byte, animation bool) ([]Frame, int, error) {
	decoded, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		return nil, 0, fmt.Errorf("%w: gif: %w", ErrDecoder, err)
	}
	if len(decoded.Image) == 0 {
		return nil, 0, fmt.Errorf("%w: gif: %w", ErrDecoder, errors.New("no frames"))
	}

	count := len(decoded.Image)
	if !animation {
		count = 1
	}
	if err := checkSize(decoded.Config.Width, decoded.Config.Height, count); err != nil {
		return nil, 0, err
	}

	canvas := stdimage.NewNRGBA(stdimage.Rect(0, 0, decoded.Config.Width, decoded.Config.Height))
	frames := make([]Frame, 0, len(decoded.Image))
	for i, paletted := range decoded.Image {
		var previous *stdimage.NRGBA
		disposal := disposalOf(decoded, i)
		if disposal == gif.DisposalPrevious {
			previous = clone(canvas)
		}

		draw.Draw(canvas, paletted.Rect, paletted, paletted.Rect.Min, draw.Over)
		frames = append(frames, Frame{Image: clone(canvas), Delay: time.Duration(decoded.Delay[i]) * 10 * time.Millisecond})
		if !animation {
			break
		}

		switch disposal {
		case gif.DisposalBackground:
			draw.Draw(canvas, paletted.Rect, stdimage.Transparent, stdimage.Point{}, draw.Src)
		case gif.DisposalPrevious:
			canvas = previous
		}
	}

	return frames, decoded.LoopCount, nil
}

func checkSize(width, height, frames int) error {
	if width > 0 && height > 0 && int64(width)*int64(height)*int64(frames) > maxPixels {
		return fmt.Errorf("%w: %dx%d with %d frame(s) is more than %d pixels: send a smaller image", ErrDecoder, width, height, frames, maxPixels)
	}

	return nil
}

func disposalOf(decoded *gif.GIF, i int) byte {
	if i < len(decoded.Disposal) {
		return decoded.Disposal[i]
	}

	return gif.DisposalNone
}

func toNRGBA(source stdimage.Image) *stdimage.NRGBA {
	bounds := source.Bounds()
	target := stdimage.NewNRGBA(stdimage.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(target, target.Rect, source, bounds.Min, draw.Src)

	return target
}

func clone(source *stdimage.NRGBA) *stdimage.NRGBA {
	target := stdimage.NewNRGBA(source.Rect)
	copy(target.Pix, source.Pix)

	return target
}
