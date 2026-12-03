// Package exif reads Exif tags from JPEG and TIFF data.
package exif

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// tags names the tags Read reports, by section.
var tags = map[string]map[uint16]string{
	"IFD0": {
		0x010e: "ImageDescription",
		0x010f: "Make",
		0x0110: "Model",
		0x0112: "Orientation",
		0x011a: "XResolution",
		0x011b: "YResolution",
		0x0128: "ResolutionUnit",
		0x0131: "Software",
		0x0132: "DateTime",
		0x013b: "Artist",
		0x8298: "Copyright",
	},
	"EXIF": {
		0x829a: "ExposureTime",
		0x829d: "FNumber",
		0x8827: "ISOSpeedRatings",
		0x9003: "DateTimeOriginal",
		0x9004: "DateTimeDigitized",
		0x920a: "FocalLength",
		0xa002: "PixelXDimension",
		0xa003: "PixelYDimension",
		0xa434: "LensModel",
	},
}

const exifPointer = 0x8769

// Read returns the Exif tags of a JPEG or TIFF file keyed by section and
// name, such as IFD0.Orientation. Numbers are ints, and text and fractions
// are strings. Data without Exif returns an empty map.
func Read(data []byte) map[string]any {
	found := map[string]any{}
	header := tiffHeader(data)
	if header == nil {
		return found
	}

	r := reader{data: header}
	switch string(header[:2]) {
	case "II":
		r.order = binary.LittleEndian
	case "MM":
		r.order = binary.BigEndian
	default:
		return found
	}

	if pointer, ok := r.ifd(r.uint32(4), "IFD0", found); ok {
		r.ifd(pointer, "EXIF", found)
	}

	return found
}

// tiffHeader returns the TIFF structure holding the Exif tags: the file
// itself for TIFF, or the APP1 segment's for JPEG.
func tiffHeader(data []byte) []byte {
	if bytes.HasPrefix(data, []byte("II*\x00")) || bytes.HasPrefix(data, []byte("MM\x00*")) {
		return data
	}
	if !bytes.HasPrefix(data, []byte{0xff, 0xd8}) {
		return nil
	}

	for offset := 2; offset+4 <= len(data) && data[offset] == 0xff; {
		marker := data[offset+1]
		length := int(binary.BigEndian.Uint16(data[offset+2:]))
		end := offset + 2 + length
		if length < 2 || end > len(data) || marker == 0xda {
			return nil
		}
		segment := data[offset+4 : end]
		if marker == 0xe1 && bytes.HasPrefix(segment, []byte("Exif\x00\x00")) && len(segment) >= 14 {
			return segment[6:]
		}
		offset = end
	}

	return nil
}

type reader struct {
	data  []byte
	order binary.ByteOrder
}

// ifd reads the directory at offset into found under section, and returns
// the offset of the Exif sub-directory when it points to one.
func (r reader) ifd(offset uint32, section string, found map[string]any) (uint32, bool) {
	count := int(r.uint16(offset))
	var exif uint32
	var hasExif bool
	for i := range count {
		entry := offset + 2 + uint32(i)*12
		if int(entry)+12 > len(r.data) {
			break
		}
		tag := r.uint16(entry)
		if tag == exifPointer {
			exif, hasExif = r.uint32(entry+8), true
			continue
		}
		name, known := tags[section][tag]
		if !known {
			continue
		}
		if value, ok := r.value(entry); ok {
			found[section+"."+name] = value
		}
	}

	return exif, hasExif
}

// value reads an entry's value: ASCII as a string, SHORT and LONG as an int,
// and RATIONAL as an n/d string.
func (r reader) value(entry uint32) (any, bool) {
	kind, count := r.uint16(entry+2), r.uint32(entry+4)
	valueAt := entry + 8

	switch kind {
	case 2:
		if count > 4 {
			valueAt = r.uint32(valueAt)
		}
		end := uint64(valueAt) + uint64(count)
		if end > uint64(len(r.data)) {
			return nil, false
		}

		return string(bytes.TrimRight(r.data[valueAt:end], "\x00 ")), true
	case 3:
		return int(r.uint16(valueAt)), true
	case 4:
		return int(r.uint32(valueAt)), true
	case 5:
		at := r.uint32(valueAt)

		return fmt.Sprintf("%d/%d", r.uint32(at), r.uint32(at+4)), true
	default:
		return nil, false
	}
}

func (r reader) uint16(offset uint32) uint16 {
	if uint64(offset)+2 > uint64(len(r.data)) {
		return 0
	}

	return r.order.Uint16(r.data[offset:])
}

func (r reader) uint32(offset uint32) uint32 {
	if uint64(offset)+4 > uint64(len(r.data)) {
		return 0
	}

	return r.order.Uint32(r.data[offset:])
}
