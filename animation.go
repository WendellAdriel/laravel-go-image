package image

import (
	"fmt"
	"slices"
)

// RemoveAnimation keeps only the frame at index, counting from 0, so the
// image is no longer animated.
func (img *Image) RemoveAnimation(index int) *Image {
	if img.err != nil {
		return img
	}
	if index < 0 || index >= len(img.frames()) {
		return img.fail(fmt.Errorf("image: there's no frame %d in %d frame(s): pass an index from 0 to %d", index, len(img.frames()), len(img.frames())-1))
	}

	frame := img.frames()[index]
	frame.Delay = 0
	img.rendered = []Frame{frame}

	return img
}

// SliceAnimation keeps length frames from offset, counting from 0, or every
// frame from offset when length is 0. A length past the last frame stops
// there.
func (img *Image) SliceAnimation(offset, length int) *Image {
	if img.err != nil {
		return img
	}
	if offset < 0 || offset >= len(img.frames()) {
		return img.fail(fmt.Errorf("image: there's no frame %d in %d frame(s): pass an offset from 0 to %d", offset, len(img.frames()), len(img.frames())-1))
	}
	if length < 0 {
		return img.fail(fmt.Errorf("image: the slice length %d is negative: pass 0 for every frame from the offset, or a count", length))
	}

	end := len(img.frames())
	if length > 0 {
		end = min(offset+length, end)
	}
	img.rendered = slices.Clone(img.frames()[offset:end])

	return img
}

// SetLoops sets how often an animation repeats, as [Image.Loops] reports
// it: 0 repeats forever and -1 plays it once.
func (img *Image) SetLoops(loops int) *Image {
	if img.err != nil {
		return img
	}
	if loops < -1 {
		return img.fail(fmt.Errorf("image: %d loops isn't a loop count: pass 0 to repeat forever, -1 to play once, or a count", loops))
	}
	img.loops = loops

	return img
}
