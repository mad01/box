package cardlist

import (
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"maps"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// eraseScreen is what a program writes to draw its screen anew.
const eraseScreen = "\x1b[2J"

// framed is a titled parent with images of its own, which a test changes between
// two frames.
type framed struct {
	titled
	images *[]Picture
	shows  *bool // what SetPen last said
}

func newFramed(top int, images ...Picture) framed {
	list := New(Config{Pictures: true})
	return framed{titled{list: list, top: top}, &images, new(bool)}
}

var _ Pictured = framed{}

func (p framed) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	_, cmd := p.titled.Update(msg)
	return p, cmd
}

func (p framed) SetPen(pen Pen) {
	*p.shows = pen != (Pen{})
	p.titled.SetPen(pen)
}

func (p framed) Pictures() []Picture { return append(p.titled.Pictures(), *p.images...) }

// plain returns an image of one color.
func plain(width, height int, c color.Color) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			img.Set(x, y, c)
		}
	}
	return img
}

var green = color.NRGBA{G: 200, A: 255}

var upload = regexp.MustCompile(`\x1b_G(?:a=t,f=100,i=\d+,)?q=2,m=([01]);([^\x1b]*)\x1b`)

// sent returns the images the terminal got, as it decodes them.
func sent(t *testing.T, written string) []image.Image {
	t.Helper()
	var all []image.Image
	data := ""
	for _, chunk := range upload.FindAllStringSubmatch(written, -1) {
		data += chunk[2]
		if chunk[1] == "1" {
			continue // more of this image comes
		}
		img, err := png.Decode(base64.NewDecoder(base64.StdEncoding, strings.NewReader(data)))
		if err != nil {
			t.Fatal(err)
		}
		all, data = append(all, img), ""
	}
	if want := uploads(written); len(all) != want {
		t.Fatalf("read %d of %d images", len(all), want)
	}
	return all
}

// frame has the program write text, and checks how many images the terminal gets
// and how many it has in their places then. It returns what was written.
func (r *recorded) frame(t *testing.T, name, text string, images, places int) string {
	t.Helper()
	r.out.Reset()
	if _, err := r.writer.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
	got := r.out.String()
	if n := uploads(got); n != images {
		t.Errorf("%s: %d images sent, want %d", name, n, images)
	}
	if n := len(placements(t, got)); n != places {
		t.Errorf("%s: %d images in their places, want %d", name, n, places)
	}
	return got
}

func TestImageFromFrameToFrame(t *testing.T) {
	in := Place{Row: 1, Column: 2, Rows: 2, Columns: 4}
	logo := plain(20, 20, green)
	parent := newFramed(4, Image("logo", logo, in))
	r := record(t, parent, 20)
	if got := uploads(r.out.String()); got != 1 {
		t.Errorf("the first frame sent %d images, want 1", got)
	}
	r.frame(t, "the next frame", "text", 0, 1)
	r.frame(t, "one more", "text", 0, 1)

	*parent.images = []Picture{Image("logo", logo, Place{Row: 0, Column: 9, Rows: 2, Columns: 4})}
	moved := r.frame(t, "in another place", "text", 0, 1)
	if !strings.Contains(moved, "\x1b[1;10H\x1b_Ga=p,") {
		t.Errorf("the image did not move to row 1, column 10: %q", moved)
	}

	*parent.images = []Picture{Image("logo", plain(20, 20, color.White), in)}
	r.frame(t, "another image with the same id", "text", 1, 1)
	r.frame(t, "the frame after that", "text", 0, 1)

	r.frame(t, "a clear", eraseScreen, 1, 1)
	r.frame(t, "the frame after the clear", "text", 0, 1)

	*parent.images = nil
	if got := r.frame(t, "no longer returned", "text", 0, 0); !strings.Contains(got, "a=d,d=I,i=") {
		t.Errorf("the image was not taken off the terminal: %q", got)
	}
	if got := r.frame(t, "the frame after it went", "text", 0, 0); got != "text" {
		t.Errorf("wrote %q, want the text alone", got)
	}

	*parent.images = []Picture{Image("logo", logo, in)}
	r.frame(t, "back again", "text", 1, 1)
}

func TestImageFitsItsPlace(t *testing.T) {
	const height = 20
	in := Place{Row: 3, Column: 2, Rows: 4, Columns: 10} // 80 by 64 pixels
	tests := []struct {
		name        string
		img         image.Image
		in          Place
		size        image.Point // of the image the terminal gets
		top, bottom int         // in pixels from the top of the screen
	}{
		{"wider", plain(800, 320, green), in, image.Pt(80, 32), 48, 80},
		{"higher", plain(100, 640, green), in, image.Pt(10, 64), 48, 112},
		{"smaller", plain(20, 10, green), in, image.Pt(20, 10), 48, 58},
		{
			"larger than a program has time for",
			plain(4000, 3200, green),
			in,
			image.Pt(80, 64),
			48,
			112,
		},
		{
			"over the top of the screen", plain(64, 64, green),
			Place{Row: -1, Rows: 4, Columns: 10},
			image.Pt(64, 64), 0, 48,
		},
		{
			"over the bottom of the screen", plain(64, 64, green),
			Place{Row: height - 1, Rows: 4, Columns: 10},
			image.Pt(64, 64), 304, 320,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := record(t, newFramed(8, Image("a", tt.img, tt.in)), height)
			images := sent(t, r.out.String())
			if len(images) != 1 || images[0].Bounds().Size() != tt.size {
				t.Fatalf("the terminal got %d images, want one of %v", len(images), tt.size)
			}
			all := placements(t, r.drawn(t))
			if len(all) != 1 || all[0].top != tt.top || all[0].bottom != tt.bottom {
				t.Errorf("the image is at %v, want it from %d to %d", all, tt.top, tt.bottom)
			}
		})
	}
}

// A terminal puts an image for a cell it does not have in its last row or column.
func TestImageWithNothingToShow(t *testing.T) {
	const width, height = 50, 20 // of the recorded terminal
	img := plain(20, 20, green)
	for name, p := range map[string]Picture{
		"no image":             Image("a", nil, Place{Rows: 2, Columns: 4}),
		"a nil pointer":        Image("a", (*image.NRGBA)(nil), Place{Rows: 2, Columns: 4}),
		"an empty image":       Image("a", plain(0, 0, green), Place{Rows: 2, Columns: 4}),
		"no cells":             Image("a", img, Place{Row: 1}),
		"above the screen":     Image("a", img, Place{Row: -2, Rows: 2, Columns: 4}),
		"below the screen":     Image("a", img, Place{Row: height, Rows: 2, Columns: 4}),
		"left of the screen":   Image("a", img, Place{Column: -1, Rows: 2, Columns: 4}),
		"right of the screen":  Image("a", img, Place{Column: width, Rows: 2, Columns: 4}),
		"a Picture of nothing": {},
	} {
		t.Run(name, func(t *testing.T) {
			r := record(t, newFramed(4, p), height)
			if got := r.drawn(t); got != "text" {
				t.Errorf("wrote %q, want the text alone", got)
			}
		})
	}
}

// The left half is see-through, and the right half lets half of what is under it
// through.
func TestImageStaysTransparent(t *testing.T) {
	const side = 64
	half := color.NRGBA{R: 200, A: 128}
	img := image.NewNRGBA(image.Rect(0, 0, side, side))
	for y := range side {
		for x := side / 2; x < side; x++ {
			img.Set(x, y, half)
		}
	}
	for name, rows := range map[string]int{"its own size": 4, "made smaller": 2} {
		t.Run(name, func(t *testing.T) {
			in := Place{Rows: rows, Columns: 20}
			r := record(t, newFramed(4, Image("a", img, in)), 20)
			got := sent(t, r.out.String())[0]
			size := got.Bounds().Size()
			if size.Y != rows*cellHeight {
				t.Fatalf("the image is %v, want it %d high", size, rows*cellHeight)
			}
			left := color.NRGBAModel.Convert(got.At(size.X/8, size.Y/2)).(color.NRGBA)
			if left.A != 0 {
				t.Errorf("the transparent half is %v", left)
			}
			right := color.NRGBAModel.Convert(got.At(size.X*7/8, size.Y/2)).(color.NRGBA)
			if right.A != half.A || right.R < half.R-2 || right.R > half.R+2 || right.G != 0 {
				t.Errorf("the other half is %v, want %v", right, half)
			}
		})
	}
}

// A card with the id of an image is another picture.
func TestImagesAndCardsInOneFrame(t *testing.T) {
	const top, height = 4, 20
	logo := Image("c0", plain(20, 20, green), Place{Rows: 2, Columns: 4})
	face := Image("c1", plain(20, 20, color.White), Place{Row: 1, Column: 6, Rows: 2, Columns: 4})
	parent := newFramed(top, logo, face)
	r := record(t, parent, height, numbered(3)...)
	if got := uploads(r.out.String()); got != 5 {
		t.Errorf("3 cards and 2 images are %d images, want 5", got)
	}
	both := placements(t, r.frame(t, "the next frame", "text", 0, 5))
	images := map[int]bool{}
	above := 0
	for _, p := range both {
		images[p.image] = true
		if p.bottom <= top*cellHeight {
			above++
		}
	}
	if len(images) != 5 || above != 2 {
		t.Errorf("%d images with %d above the list, want 5 with 2: %v", len(images), above, both)
	}

	r.send(tea.KeyPressMsg{Code: tea.KeyDown})
	r.frame(t, "the cursor moved", "text", 2, 5) // the two cards it changed
	r.frame(t, "a clear", eraseScreen, 5, 5)

	*parent.images = []Picture{face}
	r.frame(t, "one image less", "text", 0, 4)
	alone := record(t, titled{list: New(Config{Pictures: true}), top: top}, height, numbered(3)...)
	*parent.images = nil
	got := rowsOf(placements(t, r.frame(t, "no images", "text", 0, 3)))
	if want := rowsOf(placements(t, alone.drawn(t))); !maps.Equal(got, want) {
		t.Errorf("after the images the cards are at %v, want %v", got, want)
	}
}

// rowsOf returns how many pictures start at each pixel row.
func rowsOf(all []placed) map[int]int {
	rows := map[int]int{}
	for _, p := range all {
		rows[p.top]++
	}
	return rows
}

// Where nothing says that the terminal shows images there is text alone, and the
// parent knows, so that it can have text where the image would be.
func TestParentKnowsWhetherImagesShow(t *testing.T) {
	logo := Image("logo", plain(20, 20, green), Place{Rows: 2, Columns: 4})
	parent := newFramed(4, logo)
	silent := recordText(t, parent, 20, numbered(2)...)
	if got := silent.drawn(t); got != "text" || *parent.shows {
		t.Errorf("with no answer wrote %q, and the parent has a pen: %t", got, *parent.shows)
	}

	r := record(t, parent, 20)
	if !*parent.shows {
		t.Error("on a terminal that shows images the parent got no pen")
	}
	r.view.SetPen(nil) // the runner does this when it can show none after all
	if *parent.shows {
		t.Error("with no more pictures the parent did not get the zero Pen")
	}
}
