package flowview

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"testing"

	"github.com/mad01/box/internal/pixel"
	"github.com/mad01/box/internal/protocol"
)

// TestDrawStill writes the flow in the file $BOX_FLOW to the folder
// $BOX_STILLS, to look at.
func TestDrawStill(t *testing.T) {
	dir, name := os.Getenv("BOX_STILLS"), os.Getenv("BOX_FLOW")
	if dir == "" || name == "" {
		t.Skip("BOX_STILLS and BOX_FLOW are not set")
	}
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	msg, err := protocol.Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	flow, ok := msg.(protocol.Flow)
	if !ok {
		t.Fatalf("%s holds a %T, want a flow", name, msg)
	}
	l, ok := newLayout(split, flow)
	if !ok {
		t.Fatal("no layout")
	}
	p, err := newPen(l, stillScheme())
	if err != nil {
		t.Fatal(err)
	}
	screen := image.NewRGBA(image.Rect(0, 0, int(l.width), int(l.height)))
	draw.Draw(screen, screen.Bounds(), image.NewUniform(stillGround()), image.Point{}, draw.Src)
	put := func(img image.Image, at point) {
		draw.Draw(
			screen,
			img.Bounds().Add(image.Pt(int(at.x), int(at.y))),
			img,
			image.Point{},
			draw.Over,
		)
	}
	put(p.background(flow), point{})
	cards, hidden := p.arrange(flow)
	for _, c := range cards {
		if !c.hidden {
			put(p.card(c.card, c.width), c.at)
		}
	}
	for i, n := range hidden {
		note := flow.Stages[i].Note
		if n > 0 {
			note = moreText(n)
		}
		put(p.stageNote(note), l.note(i))
	}
	out, err := os.Create(dir + "/flow.png")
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
