package exif_test

import (
	"encoding/binary"
	"testing"

	"github.com/WendellAdriel/laravel-go-image/internal/exif"
)

// tiff builds a little-endian TIFF with an IFD0 holding Orientation and
// Make, and an Exif IFD holding DateTimeOriginal.
func tiff() []byte {
	b := []byte("II*\x00\x08\x00\x00\x00")
	le := binary.LittleEndian
	entry := func(tag, kind uint16, count, value uint32) {
		b = le.AppendUint16(b, tag)
		b = le.AppendUint16(b, kind)
		b = le.AppendUint32(b, count)
		b = le.AppendUint32(b, value)
	}

	b = le.AppendUint16(b, 3)
	entry(0x0112, 3, 1, 6)
	entry(0x010f, 2, 8, 50)
	entry(0x8769, 4, 1, 58)
	b = le.AppendUint32(b, 0)
	b = append(b, "Laravel\x00"...)

	b = le.AppendUint16(b, 1)
	entry(0x9003, 2, 20, 76)
	b = le.AppendUint32(b, 0)
	b = append(b, "2026:12:03 10:00:00\x00"...)

	return b
}

func jpegWith(app1 []byte) []byte {
	segment := append([]byte("Exif\x00\x00"), app1...)
	data := []byte{0xff, 0xd8, 0xff, 0xe1}
	data = binary.BigEndian.AppendUint16(data, uint16(len(segment)+2)) // #nosec G115 -- test segments are tiny.

	return append(append(data, segment...), 0xff, 0xd9)
}

func TestReadFindsTagsInTIFFAndJPEG(t *testing.T) {
	for name, data := range map[string][]byte{"tiff": tiff(), "jpeg": jpegWith(tiff())} {
		got := exif.Read(data)
		if got["IFD0.Orientation"] != 6 || got["IFD0.Make"] != "Laravel" || got["EXIF.DateTimeOriginal"] != "2026:12:03 10:00:00" {
			t.Errorf("%s: Read() = %v", name, got)
		}
	}
}

func TestReadSurvivesHostileData(t *testing.T) {
	inputs := map[string][]byte{
		"empty":                 nil,
		"zero length segment":   {0xff, 0xd8, 0xff, 0xd0, 0x00, 0x00, 0xff, 0xd9},
		"one length segment":    {0xff, 0xd8, 0xff, 0xe1, 0x00, 0x01, 0xff, 0xd9},
		"segment past the end":  {0xff, 0xd8, 0xff, 0xe1, 0xff, 0xff, 'E'},
		"truncated tiff":        tiff()[:20],
		"ifd offset past end":   []byte("II*\x00\xff\xff\xff\xff"),
		"huge entry count":      append([]byte("II*\x00\x08\x00\x00\x00"), 0xff, 0xff),
		"text offset past end":  append(tiff()[:24], 0xff, 0xff, 0xff, 0xff),
		"unknown byte order":    []byte("XX*\x00\x08\x00\x00\x00"),
		"exif in a broken jpeg": jpegWith([]byte("MM\x00*\xff\xff\xff\xff")),
	}
	for name, data := range inputs {
		t.Run(name, func(t *testing.T) {
			exif.Read(data)
		})
	}
}
