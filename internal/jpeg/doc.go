// Package jpeg implements a JPEG image decoder and encoder, as defined in
// ITU-T T.81: https://www.w3.org/Graphics/JPEG/itu-t81.pdf.
//
// It is the standard library's image/jpeg from Go 1.27.4, changed to use
// several CPUs:
//
//   - Baseline scans keep their coefficients when GOMAXPROCS is above 1, so
//     reconstructProgressiveImage runs the inverse DCT in parallel bands.
//   - writeSOS encodes large images in parallel stripes of MCU rows,
//     joined by DRI and RST restart markers, and writeRows reads NRGBA
//     frames directly.
//
// golangci-lint skips this directory so the code stays close to upstream.
package jpeg
