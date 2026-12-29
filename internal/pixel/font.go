package pixel

import (
	"fmt"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
)

var (
	regular = sync.OnceValues(
		func() (*opentype.Font, error) { return opentype.Parse(goregular.TTF) },
	)
	bold = sync.OnceValues(func() (*opentype.Font, error) { return opentype.Parse(gobold.TTF) })
)

// Regular returns the Go font at a size in pixels. A face is for one goroutine
// at a time.
func Regular(size float64) (font.Face, error) { return newFace(regular, size) }

// Bold returns the bold Go font, as Regular does.
func Bold(size float64) (font.Face, error) { return newFace(bold, size) }

func newFace(load func() (*opentype.Font, error), size float64) (font.Face, error) {
	f, err := load()
	if err != nil {
		return nil, fmt.Errorf("pixel: read the font: %w", err)
	}
	// At 72 dots per inch a point is a pixel.
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72})
	if err != nil {
		return nil, fmt.Errorf("pixel: a font of %g pixels: %w", size, err)
	}
	return face, nil
}
