package image_test

import (
	"strings"
	"sync"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	image "github.com/WendellAdriel/laravel-go-image"
)

func newApp(t testing.TB, pkg *image.Manager, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{pkg},
		Routes: laravel.Routes{
			Bare: func(route *routing.Router, _ *config.Config) {
				route.Get("/config", func(r *web.Request) *web.Response {
					return web.JSON(image.From(r).Config())
				})
			},
		},
	}, with...)
}

// withRoutes adds bare routes to the test application.
func withRoutes(add func(route *routing.Router)) laraveltest.Option {
	return laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		previous := options.Routes.Bare
		options.Routes.Bare = func(route *routing.Router, cfg *config.Config) {
			if previous != nil {
				previous(route, cfg)
			}
			add(route)
		}
	})
}

func TestTheManagerUsesTheDefaults(t *testing.T) {
	client := newApp(t, image.New())

	client.GetJSON("/config").AssertOK().AssertJSON(image.Config{
		AutoOrientation: true,
		DecodeAnimation: true,
		BackgroundColor: "ffffff",
	})
}

func TestTheManagerReadsTheEnvironmentAndThenTheConfigureFunctions(t *testing.T) {
	pkg := image.New(func(cfg *image.Config) {
		cfg.DecodeAnimation = true
	})
	client := newApp(t, pkg, laraveltest.Env(map[string]string{
		"IMAGE_AUTO_ORIENTATION": "false",
		"IMAGE_DECODE_ANIMATION": "false",
		"IMAGE_BACKGROUND_COLOR": "#000",
	}))

	client.GetJSON("/config").AssertOK().AssertJSON(image.Config{
		AutoOrientation: false,
		DecodeAnimation: true,
		BackgroundColor: "#000",
	})
}

func TestAnInvalidBackgroundColorStopsTheApplication(t *testing.T) {
	tests := map[string]laravel.Options{
		"environment": {
			Env:      config.NewEnv(map[string]string{"IMAGE_BACKGROUND_COLOR": "not-a-color"}),
			Packages: []laravel.Package{image.New()},
		},
		"configure function": {
			Env: config.NewEnv(nil),
			Packages: []laravel.Package{image.New(func(cfg *image.Config) {
				cfg.BackgroundColor = "rgb(300, 0, 0)"
			})},
		},
	}

	for name, options := range tests {
		t.Run(name, func(t *testing.T) {
			options.Config = laraveltest.Config()

			_, err := laravel.New(options)
			if err == nil || !strings.Contains(err.Error(), "IMAGE_BACKGROUND_COLOR") {
				t.Fatalf("got %v, want an error naming IMAGE_BACKGROUND_COLOR", err)
			}
		})
	}
}

func TestParseColor(t *testing.T) {
	valid := map[string]image.Color{
		"f00":                       {R: 255, A: 255},
		"#F00":                      {R: 255, A: 255},
		"#f008":                     {R: 255, A: 136},
		"00ff0080":                  {G: 255, A: 128},
		"#1a2b3c":                   {R: 0x1a, G: 0x2b, B: 0x3c, A: 255},
		"rgb(10, 20, 30)":           {R: 10, G: 20, B: 30, A: 255},
		"rgb(10 20 30)":             {R: 10, G: 20, B: 30, A: 255},
		"rgba(10, 20, 30, 0.5)":     {R: 10, G: 20, B: 30, A: 128},
		"rgb(10 20 30 / 25%)":       {R: 10, G: 20, B: 30, A: 64},
		"hsl(120, 100%, 50%)":       {G: 255, A: 255},
		"hsla(240deg 100% 25% / 0)": {B: 128},
		"Tomato":                    {R: 0xff, G: 0x63, B: 0x47, A: 255},
		"transparent":               {},
	}
	for input, want := range valid {
		got, err := image.ParseColor(input)
		if err != nil || got != want {
			t.Errorf("ParseColor(%q) = %v, %v; want %v", input, got, err, want)
		}
		if again, err := image.ParseColor(want.Hex()); err != nil || again != want {
			t.Errorf("ParseColor(%q.Hex() = %q) = %v, %v", input, want.Hex(), again, err)
		}
	}
	if hex := (image.Color{R: 255, G: 136, A: 255}).Hex(); hex != "ff8800" {
		t.Errorf("Hex() = %q, want ff8800 for an opaque color", hex)
	}

	invalid := []string{
		"", "ff", "#ggg", "notacolor",
		"rgb(256, 0, 0)", "rgb(1, 2)", "rgb(127.6, 0, 0)", "rgbfoo(1, 2, 3)",
		"rgb(1,,2,,3)", "rgb(10, 20, 30,)", "rgb(1 2, 3)", "rgb(10 20 30 /)",
		"rgb(nan, 0, 0)", "rgba(1, 2, 3, nan)", "hsl(nan, 50%, 50%)", "hsl(10, 200%, 50%)",
	}
	for _, input := range invalid {
		if _, err := image.ParseColor(input); err == nil {
			t.Errorf("ParseColor(%q) succeeded, want an error", input)
		}
	}
}

func TestCloneChangesIndependently(t *testing.T) {
	original := open(t, "animation.gif")
	clone := original.Clone().Invert().SetLoops(3)
	clone.Exif()["IFD0.Make"] = "Go"

	if got := original.ColorAt(5, 5); got != red {
		t.Errorf("original = %v after changing the clone, want red", got)
	}
	if original.Loops() != 0 || original.Exif()["IFD0.Make"] != nil {
		t.Errorf("original loops %d and Exif %v changed with the clone", original.Loops(), original.Exif())
	}
	if len(clone.Frames()) != 3 || clone.ColorAt(5, 5) != cyan {
		t.Errorf("clone has %d frames and %v, want 3 inverted frames", len(clone.Frames()), clone.ColorAt(5, 5))
	}

	// A JPEG whose pixels aren't rendered yet clones without them.
	stored, err := image.New(func(cfg *image.Config) { cfg.AutoOrientation = false }).Open("testdata/oriented.jpg")
	if err != nil {
		t.Fatal(err)
	}
	before := stored.Size()
	if turned := stored.Clone().Orient(); turned.Size() == before {
		t.Fatalf("oriented clone kept the size %v", before)
	}
	if got := stored.Size(); got != before {
		t.Errorf("original size = %v after orienting the clone, want %v", got, before)
	}
}

// TestReadingAnImageFromSeveralGoroutines reads a JPEG whose pixels aren't
// rendered yet from several goroutines at once, which go test -race checks,
// and modifies it afterwards.
func TestReadingAnImageFromSeveralGoroutines(t *testing.T) {
	img := open(t, "quadrants.jpg")
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			_ = img.ColorAt(2, 2)
			_ = img.Clone()
			if _, err := img.Encode(image.PNG); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()

	img.Frames()[0].Image.Pix[0] = 7
	if got := img.Clone().Invert().ColorAt(0, 0).R; got != 248 {
		t.Errorf("red after a change through Frames and Invert = %d, want 248", got)
	}
}
