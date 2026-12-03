package image

import (
	"context"
	"fmt"

	laravel "go.laravel.com"
)

// Config is the package's settings, applied to every image the [Manager]
// reads or creates.
type Config struct {
	// AutoOrientation rotates decoded images by their Exif orientation.
	// IMAGE_AUTO_ORIENTATION sets it, and it is on unless set.
	AutoOrientation bool
	// DecodeAnimation keeps every frame of animated images instead of the first.
	// IMAGE_DECODE_ANIMATION sets it, and it is on unless set.
	DecodeAnimation bool
	// BackgroundColor fills new areas and replaces transparency in formats
	// without it. IMAGE_BACKGROUND_COLOR sets it, and it is ffffff unless set.
	BackgroundColor string
}

// Manager reads and creates images with the application's [Config]. Install
// it with laravel.Options.Packages and reach it with [From]:
//
//	laravel.Options{
//		Packages: []laravel.Package{image.New()},
//	}
type Manager struct {
	configure []func(cfg *Config)
	config    Config
}

// New returns the package. Each configure function changes the settings that
// the package read from the environment. Outside an application, the manager
// uses the defaults changed by configure.
func New(configure ...func(cfg *Config)) *Manager {
	m := &Manager{configure: configure}
	m.config = m.apply(defaults())

	return m
}

// From returns the Manager installed on ctx's application.
func From(ctx context.Context) *Manager {
	return laravel.ServicesOf[*Manager](ctx)
}

// Register installs the package in an application.
func (m *Manager) Register(app *laravel.Registrar) error {
	env := app.Env()
	fallback := defaults()
	m.config = m.apply(Config{
		AutoOrientation: env.Bool("IMAGE_AUTO_ORIENTATION", fallback.AutoOrientation),
		DecodeAnimation: env.Bool("IMAGE_DECODE_ANIMATION", fallback.DecodeAnimation),
		BackgroundColor: env.String("IMAGE_BACKGROUND_COLOR", fallback.BackgroundColor),
	})

	if _, err := ParseColor(m.config.BackgroundColor); err != nil {
		return fmt.Errorf("set IMAGE_BACKGROUND_COLOR or Config.BackgroundColor to a color such as ffffff: %w", err)
	}
	app.Services(m)

	return nil
}

// Config returns the settings the manager applies to images.
func (m *Manager) Config() Config {
	return m.config
}

// background returns the configured background color, or white when it
// doesn't parse, which Register refuses at startup.
func (m *Manager) background() Color {
	c, err := ParseColor(m.config.BackgroundColor)
	if err != nil {
		return Color{R: 255, G: 255, B: 255, A: 255}
	}

	return c
}

func (m *Manager) apply(cfg Config) Config {
	for _, change := range m.configure {
		change(&cfg)
	}

	return cfg
}

func defaults() Config {
	return Config{
		AutoOrientation: true,
		DecodeAnimation: true,
		BackgroundColor: "ffffff",
	}
}
