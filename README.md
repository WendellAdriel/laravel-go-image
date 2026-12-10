<div align="center">
    <img src="https://github.com/WendellAdriel/laravel-go-image/raw/main/docs/public/icon.png" alt="Image for Laravel Go" height="160"/>
    <p>
        <h1>Image for Laravel Go</h1>
        Intervention Image for Laravel Go
    </p>
</div>

<p align="center">
    <a href="https://pkg.go.dev/github.com/WendellAdriel/laravel-go-image"><img src="https://img.shields.io/badge/go.dev-reference-00ADD8?logo=go&logoColor=white&style=flat-square" alt="Go Reference"></a>
    <a href="https://github.com/WendellAdriel/laravel-go-image/tags"><img src="https://img.shields.io/github/v/tag/WendellAdriel/laravel-go-image?label=version&style=flat-square" alt="Version"></a>
    <a href="https://github.com/WendellAdriel/laravel-go-image/blob/main/go.mod"><img src="https://img.shields.io/github/go-mod/go-version/WendellAdriel/laravel-go-image?style=flat-square" alt="Go version"></a>
    <a href="https://github.com/WendellAdriel/laravel-go-image/actions"><img alt="GitHub Workflow Status (main)" src="https://img.shields.io/github/actions/workflow/status/WendellAdriel/laravel-go-image/checks.yml?branch=main&label=Checks&style=flat-square"></a>
    <a href="https://laravel-go-image.wendelladriel.com"><img src="https://img.shields.io/badge/docs-website-blue?logo=readthedocs&style=flat-square" alt="Documentation"></a>
    <a href="LICENSE.md"><img src="https://img.shields.io/github/license/WendellAdriel/laravel-go-image?style=flat-square" alt="License"></a>
</p>

## Installation

You can install the package with `go get`:

```bash
go get github.com/WendellAdriel/laravel-go-image
```

Then list it in your application's packages:

```go
laravel.Options{
	Packages: []laravel.Package{image.New()},
}
```

## Usage

Read an image, change it with chainable modifiers, and answer the request with it:

```go
import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	image "github.com/WendellAdriel/laravel-go-image"
)

type UpdateAvatar struct {
	Avatar *web.Upload `json:"avatar"`
}

func (f *UpdateAvatar) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Avatar, rule.Required, rule.Image))
}

func Show(r *web.Request) *web.Response {
	form, err := r.Validate[UpdateAvatar]()
	if err != nil {
		return web.Fail(err)
	}

	img, err := image.From(r).Upload(form.Avatar)
	if err != nil {
		return web.Fail(err)
	}

	return image.Response(img.Cover(256, 256, image.Center).Grayscale(), image.WEBP, image.Quality(80))
}
```

Save it to a file or a storage disk:

```go
err := img.Scale(800, 0).Save("storage/app/photos/cat-800.webp")
```

```go
err := img.Insert(logo, image.BottomRight.Offset(20, 20)).Store(r, storage.From(r), "photos/cat.jpg")
```

Modifiers keep the first error they meet, and `Encode`, `Save`, `Store`, and `image.Response` return it.

Access the full documentation [here](https://laravel-go-image.wendelladriel.com).

## Performance

Image for Laravel Go runs 25 of 27 benchmarked operations faster than Intervention Image with the GD driver, up to 28 times faster. See the [performance page](https://laravel-go-image.wendelladriel.com/reference/performance) for the details and how to run the benchmarks.

<img src="art/speedup.svg" alt="How many times faster Go is than PHP" width="720"/>

## Changelog

Please see the [changelog](https://laravel-go-image.wendelladriel.com/getting-started/changelog) for more information on what has changed recently.

## Contributing

Thank you for considering contributing to Image for Laravel Go! You can read the contribution guide [here](.github/CONTRIBUTING.md).

## Security Vulnerabilities

Please review [our security policy](.github/SECURITY.md) on how to report security vulnerabilities.

## Credits

- [Wendell Adriel](https://github.com/WendellAdriel)
- [Intervention Image](https://github.com/Intervention/image) by [Oliver Vogel](https://github.com/olivervogel), which this package ports
- [All Contributors](../../contributors)

## License

Image for Laravel Go is open-sourced software licensed under the [MIT license](LICENSE.md).
