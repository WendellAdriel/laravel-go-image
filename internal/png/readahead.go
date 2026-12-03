package png

import (
	"io"
	"runtime"
)

// readaheadSize is the size of the blocks readahead inflates ahead.
const readaheadSize = 64 << 10

// readahead reads r on its own goroutine, a few blocks ahead of its
// caller, so inflating the image data overlaps with unfiltering it.
type readahead struct {
	full     chan aheadBlock
	free     chan []byte
	done     chan struct{}
	finished chan struct{}
	block    aheadBlock
	err      error
}

// aheadBlock is a block read from the source, the buffer that holds it,
// and the error that ended it.
type aheadBlock struct {
	data   []byte
	buffer []byte
	err    error
}

// newReadahead returns r itself on one CPU, where reading ahead can't
// overlap anything, and otherwise a reader that reads r ahead. The
// returned stop function ends the reading and waits until it has ended.
func newReadahead(r io.Reader) (io.Reader, func()) {
	if runtime.GOMAXPROCS(0) < 2 {
		return r, func() {}
	}
	ra := &readahead{
		full:     make(chan aheadBlock, 4),
		free:     make(chan []byte, 5),
		done:     make(chan struct{}),
		finished: make(chan struct{}),
	}
	for range 5 {
		ra.free <- make([]byte, readaheadSize)
	}
	go ra.fill(r)

	return ra, func() {
		close(ra.done)
		<-ra.finished
	}
}

func (ra *readahead) fill(r io.Reader) {
	defer close(ra.finished)
	for {
		var buf []byte
		select {
		case buf = <-ra.free:
		case <-ra.done:
			return
		}
		// Fill the block, keeping the error that stopped it as r
		// reported it, so a cut-off stream stays an error.
		var n int
		var err error
		for n < len(buf) && err == nil {
			var read int
			read, err = r.Read(buf[n:])
			n += read
		}
		select {
		case ra.full <- aheadBlock{data: buf[:n], buffer: buf, err: err}:
		case <-ra.done:
			return
		}
		if err != nil {
			return
		}
	}
}

// Read copies from the current block, waiting for the next one when it's
// used up.
func (ra *readahead) Read(p []byte) (int, error) {
	for len(ra.block.data) == 0 {
		if ra.err != nil {
			return 0, ra.err
		}
		if ra.block.buffer != nil {
			ra.free <- ra.block.buffer
		}
		ra.block = <-ra.full
		ra.err = ra.block.err
	}
	n := copy(p, ra.block.data)
	ra.block.data = ra.block.data[n:]

	return n, nil
}
