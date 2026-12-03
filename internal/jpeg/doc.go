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
// It is also changed to do less work:
//
//   - DecodeBytes and DecodeLazy decode baseline scans from memory with a
//     64-bit bit reader and a 9-bit Huffman lookup table, and fall back to
//     the standard scan on anything unusual.
//   - DecodeLazy keeps the coefficients of gray and YCbCr images, and
//     Coefficients.Render renders only the blocks an area covers, at 1/1,
//     1/2, 1/4, or 1/8 scale, as libjpeg's scaled decoding does.
//   - The encoder quantizes by multiplying with reciprocals instead of
//     dividing.
//
// golangci-lint skips this directory so the code stays close to upstream.
package jpeg
