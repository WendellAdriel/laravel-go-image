package raster

import (
	"runtime"
	"sync"
)

// pixelsPerWorker is the fewest pixels a goroutine takes on, so small images
// don't pay for goroutines they can't use.
const pixelsPerWorker = 1 << 15

// Rows calls work on bands of rows from 0 to height, in parallel on up to
// one goroutine per CPU when the image of width by height is large enough,
// and returns when every band is done.
func Rows(width, height int, work func(start, end int)) {
	workers := min(runtime.GOMAXPROCS(0), max(width*height/pixelsPerWorker, 1), max(height, 1))
	if workers <= 1 {
		work(0, height)

		return
	}

	band := (height + workers - 1) / workers
	var wg sync.WaitGroup
	for start := 0; start < height; start += band {
		wg.Go(func() { work(start, min(start+band, height)) })
	}
	wg.Wait()
}
