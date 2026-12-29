package pageview

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/mad01/box/internal/picture"
	"github.com/mad01/box/internal/pixel"
)

// TestDrawStill writes the page in the file $BOX_PAGE to the folder
// $BOX_STILLS, to look at.
func TestDrawStill(t *testing.T) {
	dir, name := os.Getenv("BOX_STILLS"), os.Getenv("BOX_PAGE")
	if dir == "" || name == "" {
		t.Skip("BOX_STILLS and BOX_PAGE are not set")
	}
	in, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	parts, err := Read(in)
	if err != nil {
		t.Fatal(err)
	}
	cell := pixel.Cell{W: 17, H: 36}
	pen, err := picture.NewPen(cell, 0, stillScheme())
	if err != nil {
		t.Fatal(err)
	}
	const columns, rows = 105, 40
	m := New(Config{Parts: parts})
	m.Update(tea.WindowSizeMsg{Width: columns, Height: rows})
	m.SetPen(pen)
	screen := image.NewRGBA(image.Rect(0, 0, int(columns*cell.W), int(rows*cell.H)))
	draw.Draw(screen, screen.Bounds(), image.NewUniform(stillGround()), image.Point{}, draw.Src)
	for _, p := range m.Pictures() {
		img := pen.Draw(p.Look)
		at := image.Pt(int(float64(p.Column)*cell.W), int(p.Top*cell.H))
		draw.Draw(screen, img.Bounds().Add(at), img, image.Point{}, draw.Over)
	}
	out, err := os.Create(dir + "/page.png")
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(out, screen); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
}

// stillScheme is light when $BOX_LIGHT is set.
func stillScheme() pixel.Scheme {
	if os.Getenv("BOX_LIGHT") != "" {
		return pixel.Light
	}
	return pixel.Dark
}

func stillGround() color.Color {
	if stillScheme() == pixel.Light {
		return color.RGBA{248, 241, 224, 255}
	}
	return color.RGBA{40, 42, 54, 255}
}
