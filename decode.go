package image

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	stdimage "image"
	"image/gif"
	"image/png"
	"io"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
	"golang.org/x/image/webp"

	"go.laravel.com/storage"
	"go.laravel.com/web"

	"github.com/WendellAdriel/laravel-go-image/internal/codec"
	"github.com/WendellAdriel/laravel-go-image/internal/exif"
	"github.com/WendellAdriel/laravel-go-image/internal/jpeg"
	fastpng "github.com/WendellAdriel/laravel-go-image/internal/png"
	"github.com/WendellAdriel/laravel-go-image/internal/raster"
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
	name, ok := codec.Detect(data)
	format := Format(name)
	if !ok {
		return nil, fmt.Errorf("%w: its first bytes match no image format: send a JPEG, PNG, GIF, WebP, BMP, or TIFF file", ErrDecoder)
	}

	frames, pending, loops, err := decodeFrames(format, data, m.config.DecodeAnimation)
	if err != nil {
		return nil, err
	}

	img := m.newImage(frames)
	img.pending = pending
	img.loops = loops
	img.origin.Format = format
	img.exif = exif.Read(data)
	if m.config.AutoOrientation {
		img.Orient()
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
	return m.newImage([]Frame{{Image: raster.ToNRGBA(source)}})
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
	return &Image{rendered: frames, background: m.background(), exif: map[string]any{}}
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

// decodeFrames decodes data's frames, or, for most JPEG files, its
// coefficients to render once the pixels are needed.
func decodeFrames(format Format, data []byte, animation bool) ([]Frame, *pendingJPEG, int, error) {
	decodeConfig, ok := decodeConfigs[format]
	if !ok {
		return nil, nil, 0, fmt.Errorf("%w: decoding %s needs a C library: convert it to JPEG, PNG, or WebP first", ErrNotSupported, format)
	}
	cfg, err := decodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, nil, 0, fmt.Errorf("%w: %s: %w", ErrDecoder, format, err)
	}
	if err := checkSize(cfg.Width, cfg.Height, 1); err != nil {
		return nil, nil, 0, err
	}

	var decoded stdimage.Image
	switch format {
	case GIF:
		frames, loops, err := decodeGIF(data, animation)
		return frames, nil, loops, err
	case JPEG:
		var coefficients *jpeg.Coefficients
		coefficients, decoded, err = jpeg.DecodeLazy(data)
		if coefficients != nil {
			return nil, &pendingJPEG{coefficients: coefficients}, 0, nil
		}
	case PNG:
		decoded, err = fastpng.DecodeBytes(data)
	case BMP:
		decoded, err = bmp.Decode(bytes.NewReader(data))
	case TIFF:
		decoded, err = tiff.Decode(bytes.NewReader(data))
	case WEBP:
		decoded, err = webp.Decode(bytes.NewReader(data))
	}
	if err != nil {
		return nil, nil, 0, fmt.Errorf("%w: %s: %w", ErrDecoder, format, err)
	}

	if frame, ok := decoded.(*stdimage.NRGBA); ok && frame.Rect.Min == (stdimage.Point{}) {
		// A freshly decoded NRGBA frame belongs to no one else.
		return []Frame{{Image: frame}}, nil, 0, nil
	}

	return []Frame{{Image: raster.ToNRGBA(decoded)}}, nil, 0, nil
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

	composited := codec.Composite(decoded, count)
	frames := make([]Frame, len(composited))
	for i, frame := range composited {
		frames[i] = Frame{Image: frame, Delay: time.Duration(decoded.Delay[i]) * 10 * time.Millisecond}
	}

	return frames, decoded.LoopCount, nil
}

func checkSize(width, height, frames int) error {
	if width > 0 && height > 0 && int64(width)*int64(height)*int64(frames) > maxPixels {
		return fmt.Errorf("%w: %dx%d with %d frame(s) is more than %d pixels: send a smaller image", ErrDecoder, width, height, frames, maxPixels)
	}

	return nil
}

// pendingJPEG is a decoded JPEG whose pixels aren't rendered yet, and the
// Exif orientation to turn them by once they are. Reads render it at full
// size once, into rendered.
type pendingJPEG struct {
	coefficients *jpeg.Coefficients
	orientation  int
	once         sync.Once
	rendered     atomic.Pointer[stdimage.NRGBA]
}

// full returns the pixels at full size, oriented, rendering them on the
// first call.
func (p *pendingJPEG) full() *stdimage.NRGBA {
	p.once.Do(func() { p.rendered.Store(p.render(1)) })

	return p.rendered.Load()
}

// size returns the image's size once rendered at 1/scale and oriented.
func (p *pendingJPEG) size(scale int) stdimage.Point {
	size := p.coefficients.Size(scale)
	if p.orientation >= 5 && p.orientation <= 8 {
		size.X, size.Y = size.Y, size.X
	}

	return size
}

// render returns the pixels at 1/scale of the image's size, oriented.
func (p *pendingJPEG) render(scale int) *stdimage.NRGBA {
	frame := p.coefficients.Render(scale, stdimage.Rectangle{Max: p.coefficients.Size(scale)})
	if p.orientation > 1 {
		frame = raster.Orient(frame, p.orientation)
	}

	return frame
}
