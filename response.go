package image

import (
	"net/http"

	"go.laravel.com/web"
)

// Response encodes img and returns it as a 200 OK [*web.Response] with the
// format's Content-Type. Format "" keeps the format the image was decoded
// from, or JPEG for an image created in code:
//
//	return image.Response(img, image.WEBP, image.Quality(65))
//
// When encoding fails, the response renders the error as web.Fail does.
func Response(img *Image, format Format, opts ...Option) *web.Response {
	encoded, err := img.Encode(format, opts...)
	if err != nil {
		return web.Fail(err)
	}

	return &web.Response{
		Status: http.StatusOK,
		Header: http.Header{"Content-Type": {encoded.MediaType()}},
		Body:   encoded.data,
	}
}
