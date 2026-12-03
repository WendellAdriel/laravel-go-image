package image

import stdimage "image"

// orient turns every frame upright for an Exif orientation from 1 to 8.
func (img *Image) orient(orientation int) {
	if orientation < 2 || orientation > 8 {
		return
	}

	for i, frame := range img.frames {
		img.frames[i].Image = transform(frame.Image, orientation)
	}
}

// transform maps each pixel of source to where an Exif orientation shows it.
func transform(source *stdimage.NRGBA, orientation int) *stdimage.NRGBA {
	w, h := source.Rect.Dx(), source.Rect.Dy()
	width, height := w, h
	if orientation >= 5 {
		width, height = h, w
	}

	from := map[int]func(x, y int) (int, int){
		2: func(x, y int) (int, int) { return w - 1 - x, y },
		3: func(x, y int) (int, int) { return w - 1 - x, h - 1 - y },
		4: func(x, y int) (int, int) { return x, h - 1 - y },
		5: func(x, y int) (int, int) { return y, x },
		6: func(x, y int) (int, int) { return y, h - 1 - x },
		7: func(x, y int) (int, int) { return w - 1 - y, h - 1 - x },
		8: func(x, y int) (int, int) { return w - 1 - y, x },
	}[orientation]

	target := stdimage.NewNRGBA(stdimage.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			sx, sy := from(x, y)
			target.SetNRGBA(x, y, source.NRGBAAt(sx, sy))
		}
	}

	return target
}
