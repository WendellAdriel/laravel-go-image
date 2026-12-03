package image

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// Format is an image file format. The zero Format stands for the format an
// image was decoded from.
type Format string

// The formats this package knows. AVIF and HEIC are recognized but can't be
// decoded or encoded in pure Go.
const (
	JPEG Format = "jpeg"
	PNG  Format = "png"
	GIF  Format = "gif"
	WEBP Format = "webp"
	BMP  Format = "bmp"
	TIFF Format = "tiff"
	AVIF Format = "avif"
	HEIC Format = "heic"
)

var (
	// ErrDecoder is the error for data that isn't an image this package can
	// decode.
	ErrDecoder = errors.New("image: the data isn't a decodable image")
	// ErrNotSupported is the error for a format this package can't decode or
	// encode, such as AVIF.
	ErrNotSupported = errors.New("image: the format isn't supported")
)

// formats lists each format's media type and file extensions, the first
// extension being the one it saves with.
var formats = map[Format]struct {
	mediaType  string
	extensions []string
}{
	JPEG: {"image/jpeg", []string{"jpg", "jpeg", "jpe", "jfif"}},
	PNG:  {"image/png", []string{"png"}},
	GIF:  {"image/gif", []string{"gif"}},
	WEBP: {"image/webp", []string{"webp"}},
	BMP:  {"image/bmp", []string{"bmp"}},
	TIFF: {"image/tiff", []string{"tiff", "tif"}},
	AVIF: {"image/avif", []string{"avif"}},
	HEIC: {"image/heic", []string{"heic", "heif"}},
}

// FormatOf returns the format named by a format, file extension, media type,
// or file path, such as "webp", ".jpg", "image/png", or "photos/cat.gif".
func FormatOf(name string) (Format, error) {
	lower := strings.ToLower(strings.TrimSpace(name))
	if _, ok := formats[Format(lower)]; ok {
		return Format(lower), nil
	}

	extension := strings.TrimPrefix(filepath.Ext(lower), ".")
	if extension == "" {
		extension = lower
	}
	for format, known := range formats {
		if lower == known.mediaType || lower == "image/x-ms-bmp" && format == BMP {
			return format, nil
		}
		for _, candidate := range known.extensions {
			if extension == candidate {
				return format, nil
			}
		}
	}

	return "", fmt.Errorf("%w: %q names no image format: use one such as jpg, png, gif, or webp", ErrNotSupported, name)
}

// MediaType returns the format's media type, such as image/png.
func (f Format) MediaType() string {
	return formats[f].mediaType
}

// Extension returns the file extension the format saves with, such as jpg.
func (f Format) Extension() string {
	if known, ok := formats[f]; ok {
		return known.extensions[0]
	}

	return ""
}

// detect returns the format of data by its leading bytes.
func detect(data []byte) (Format, bool) {
	switch {
	case bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff}):
		return JPEG, true
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return PNG, true
	case bytes.HasPrefix(data, []byte("GIF8")):
		return GIF, true
	case bytes.HasPrefix(data, []byte("BM")):
		return BMP, true
	case bytes.HasPrefix(data, []byte("II*\x00")), bytes.HasPrefix(data, []byte("MM\x00*")):
		return TIFF, true
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return WEBP, true
	case len(data) >= 12 && string(data[4:8]) == "ftyp":
		switch string(data[8:12]) {
		case "avif", "avis":
			return AVIF, true
		case "heic", "heix", "hevc", "heim", "heis", "mif1", "msf1":
			return HEIC, true
		}
	}

	return "", false
}
