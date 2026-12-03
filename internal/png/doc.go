// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package png implements a PNG image decoder, as defined at
// https://www.w3.org/TR/PNG/.
//
// It is the standard library's image/png decoder from Go 1.27.4, changed to
// decode faster:
//
//   - Image data inflates with github.com/klauspost/compress/zlib, which is
//     faster than compress/zlib.
//   - DecodeBytes gathers the IDAT chunks of a file in memory, and
//     non-interlaced images inflate ahead on another goroutine while rows
//     are filtered.
//   - Opaque truecolor images decode to NRGBA, which the image package uses
//     without converting.
//
// It doesn't register itself with the image package, and it doesn't
// encode; PNG encoding uses image/png.
//
// golangci-lint skips this directory so the code stays close to upstream.
package png
