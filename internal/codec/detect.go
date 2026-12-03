package codec

import "bytes"

// Detect returns the name of data's format by its leading bytes, as the
// image package's Format constants spell it.
func Detect(data []byte) (string, bool) {
	switch {
	case bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff}):
		return "jpeg", true
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return "png", true
	case bytes.HasPrefix(data, []byte("GIF8")):
		return "gif", true
	case bytes.HasPrefix(data, []byte("BM")):
		return "bmp", true
	case bytes.HasPrefix(data, []byte("II*\x00")), bytes.HasPrefix(data, []byte("MM\x00*")):
		return "tiff", true
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return "webp", true
	case len(data) >= 12 && string(data[4:8]) == "ftyp":
		switch string(data[8:12]) {
		case "avif", "avis":
			return "avif", true
		case "heic", "heix", "hevc", "heim", "heis", "mif1", "msf1":
			return "heic", true
		}
	}

	return "", false
}
