package jpeg

// fastBits is the number of bits fastScan's Huffman look-up tables cover.
const fastBits = 9

// scanComponent is a component of a scan and its Huffman table selectors.
type scanComponent struct {
	compIndex uint8
	td        uint8 // DC table selector.
	ta        uint8 // AC table selector.
}

// buildFast fills h.fast from the number of codes of each length, and
// reports whether the codes are valid, so a code never indexes past it.
func (h *huffman) buildFast(nCodes [maxCodeLength]int32) bool {
	clear(h.fast[:])
	var code uint32
	x := 0
	for i := range fastBits {
		for range nCodes[i] {
			if code >= 1<<(i+1) {
				return false
			}
			shift := fastBits - 1 - i
			value := uint16(h.vals[x])<<8 | uint16(i+1)
			for k := range uint32(1) << shift {
				h.fast[code<<shift|k] = value
			}
			code++
			x++
		}
		code <<= 1
	}

	return true
}

// bitReader reads the byte-stuffed bits of a scan from memory, most
// significant bit first. It stops at the first marker and pads with zeros
// from there, counting the padding so a scan that reads into it fails.
type bitReader struct {
	data    []byte
	pos     int
	acc     uint64
	n       uint
	padding uint
	marker  int
}

// fill loads bytes until acc holds more than 56 bits.
func (r *bitReader) fill() {
	for r.n <= 56 {
		var c uint64
		switch {
		case r.marker >= 0 || r.pos >= len(r.data):
			r.padding++
		case r.data[r.pos] != 0xff:
			c = uint64(r.data[r.pos])
			r.pos++
		case r.pos+1 < len(r.data) && r.data[r.pos+1] == 0x00:
			c = 0xff
			r.pos += 2
		default:
			r.marker = r.pos
			r.padding++
		}
		r.acc |= c << (56 - r.n)
		r.n += 8
	}
}

// ensure makes at least 32 bits available: a Huffman code and the bits
// that follow it.
func (r *bitReader) ensure() {
	if r.n < 32 {
		r.fill()
	}
}

// overrun reports whether the scan read past its data into the padding.
func (r *bitReader) overrun() bool {
	return r.n < 8*r.padding
}

// decode returns the next value coded with h, or false for a bad code.
func (r *bitReader) decode(h *huffman) (uint8, bool) {
	if v := h.fast[r.acc>>(64-fastBits)]; v != 0 {
		length := uint(v & 0xff)
		r.acc <<= length
		r.n -= length

		return uint8(v >> 8), true
	}

	peek := int32(r.acc >> 48)
	for i := fastBits; i < maxCodeLength; i++ {
		if code := peek >> (15 - i); code <= h.maxCodes[i] {
			r.acc <<= uint(i + 1)
			r.n -= uint(i + 1)

			return h.vals[h.valsIndices[i]+code-h.minCodes[i]], true
		}
	}

	return 0, false
}

// receiveExtend is decoder.receiveExtend for the next t bits, t <= 16.
func (r *bitReader) receiveExtend(t uint8) int32 {
	if t == 0 {
		return 0
	}
	x := int32(r.acc >> (64 - t))
	r.acc <<= t
	r.n -= uint(t)
	if x < 1<<(t-1) {
		x += -1<<t + 1
	}

	return x
}

// offset returns the position in d.data of the next byte d would read.
func (d *decoder) offset() int {
	return len(d.data) - d.src.Len() - (d.bytes.j - d.bytes.i)
}

// seek makes d read from pos in d.data next.
func (d *decoder) seek(pos int) {
	d.src.Reset(d.data[pos:])
	d.bytes.i, d.bytes.j, d.bytes.nUnreadable = 0, 0, 0
	d.bits = bits{}
}

// fastScan decodes a baseline scan straight from d.data, as processSOS
// does, and leaves d at the marker after it. For anything a well-formed
// scan doesn't hold, such as a bad code, missing data, or a restart marker
// out of place, it rewinds to the scan's start and returns false, so
// processSOS decodes the scan and reports its errors as the standard
// library does.
func (d *decoder) fastScan(scan []scanComponent, mxx, myy int) bool {
	start := d.offset()
	if d.decodeScan(scan, mxx, myy, start) {
		return true
	}
	d.seek(start)

	return false
}

func (d *decoder) decodeScan(scan []scanComponent, mxx, myy, start int) bool {
	for _, sc := range scan {
		if !d.huff[dcTable][sc.td].fastValid || !d.huff[acTable][sc.ta].fastValid {
			return false
		}
	}

	r := bitReader{data: d.data, pos: start, marker: -1}
	var (
		dc    [maxComponents]int32
		local block
	)
	expectedRST := uint8(rst0Marker)
	blockCount := 0
	for my := range myy {
		for mx := range mxx {
			for _, sc := range scan {
				compIndex := int(sc.compIndex)
				hi, vi := d.comp[compIndex].h, d.comp[compIndex].v
				dcHuff, acHuff := &d.huff[dcTable][sc.td], &d.huff[acTable][sc.ta]
				for j := range hi * vi {
					var bx, by int
					if len(scan) != 1 {
						bx, by = hi*mx+j%hi, vi*my+j/hi
					} else {
						bx, by = blockCount%(mxx*hi), blockCount/(mxx*hi)
						blockCount++
						if bx*8 >= d.width || by*8 >= d.height {
							continue
						}
					}

					// Decode into the block's saved slot, or a local block that
					// is reconstructed right away.
					b := &local
					if d.keepCoeffs {
						b = &d.progCoeffs[compIndex][by*mxx*hi+bx]
					}
					*b = block{}
					r.ensure()
					t, ok := r.decode(dcHuff)
					if !ok || t > 16 {
						return false
					}
					dc[compIndex] += r.receiveExtend(t)
					b[0] = dc[compIndex]
					for zig := 1; zig < blockSize; zig++ {
						r.ensure()
						value, ok := r.decode(acHuff)
						if !ok {
							return false
						}
						run, size := int(value>>4), value&0x0f
						if size == 0 {
							if run == 0 {
								break
							}
							if run != 0x0f {
								return false
							}
							zig += 0x0f
							continue
						}
						zig += run
						if zig >= blockSize {
							break
						}
						b[unzig[zig]] = r.receiveExtend(size)
					}
					if r.overrun() {
						return false
					}

					if !d.keepCoeffs {
						if err := d.reconstructBlock(b, bx, by, compIndex); err != nil {
							return false
						}
					}
				}
			}

			mcu := my*mxx + mx + 1
			if d.ri > 0 && mcu%d.ri == 0 && mcu < mxx*myy {
				if !r.atMarker(expectedRST) {
					return false
				}
				r = bitReader{data: d.data, pos: r.marker + 2, marker: -1}
				dc = [maxComponents]int32{}
				expectedRST++
				if expectedRST == rst7Marker+1 {
					expectedRST = rst0Marker
				}
			}
		}
	}

	if !r.atMarker(0) {
		return false
	}
	d.seek(r.marker)

	return true
}

// atMarker reports whether only padding bits are left before a marker,
// and, unless rst is 0, whether that marker is rst.
func (r *bitReader) atMarker(rst uint8) bool {
	r.fill()
	if r.marker < 0 || r.n-8*r.padding >= 8 || r.overrun() {
		return false
	}

	return rst == 0 || (r.marker+1 < len(r.data) && r.data[r.marker+1] == rst)
}
