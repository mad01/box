package listview

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/mad01/box/internal/input"
	"github.com/mad01/box/internal/picture"
	"github.com/mad01/box/internal/pixel"
	"github.com/mad01/box/internal/protocol"
)

const pictureCards = `{"type":"snapshot","cards":[
 {"id":"a","edge":"#ffb86c","lines":[[{"text":"api#112","color":"cyan","bold":true},{"text":"  me  0d","color":"dim"},{"text":"  checks failed","color":"red"}],"fix: close the idle streams"]},
 {"id":"b","lines":["web#111","a title that is really, truly, and by any measure at all of the size of a card, far too long for one row of a card, so it goes on in a second row below the first one, and then it ends here at last"]},
 {"id":"c","edge":"#50fa7b","lines":["docs#110","docs: a first page"]},
 {"id":"d","lines":["docs#109","docs: a second page"]}]}`

const rowCards = `{"type":"snapshot","cards":[
 {"id":"a","lines":["api#7","fix: close the idle streams"],"row":["api#7","fix: close the idle streams","me","2d","checks failed",""]},
 {"id":"b","lines":["website#111"],"row":["website#111","a title that is by any measure at all far too long for one row of a card, so it goes on below","someone","11d","",""]},
 {"id":"c","lines":["docs#110","no row of its own"]}]}`

func pictureModel(t *testing.T, height int) *Model {
	t.Helper()
	return modelOf(t, pictureCards, height)
}

func modelOf(t *testing.T, cards string, height int) *Model {
	t.Helper()
	m := New(Config{WrapLast: true, Pictures: true})
	msg, err := protocol.Decode([]byte(cards))
	m.Update(tea.WindowSizeMsg{Width: 85, Height: height})
	m.Update(input.LineMsg{Line: 1, Message: msg, Err: err})
	if err != nil {
		t.Fatal(err)
	}
	pen, err := picture.NewPen(pixel.Cell{W: 17, H: 36}, 0, pixel.Dark)
	if err != nil {
		t.Fatal(err)
	}
	m.SetPen(pen)
	return m
}

func TestPicturesLieOverTheirCards(t *testing.T) {
	m := pictureModel(t, 28)
	m.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	got := m.Pictures()
	want := []struct {
		id        string
		top, rows float64
		lines     int
	}{{"a", 1.9, 2.5, 2}, {"b", 4.9, 3.5, 3}, {"c", 8.9, 2.5, 2}, {"d", 11.9, 2.5, 2}}
	if len(got) != len(want) {
		t.Fatalf("got %d pictures, want %d", len(got), len(want))
	}
	for i, w := range want {
		p := got[i]
		if p.ID != w.id || p.Top != w.top || p.Rows != w.rows || len(p.Lines) != w.lines {
			t.Errorf("picture %d = %s at %v, %v rows, %d lines; want %+v",
				i, p.ID, p.Top, p.Rows, len(p.Lines), w)
		}
	}
	if !got[0].Cursor || !got[0].Marked || got[0].Edge != "#ffb86c" || got[1].Cursor {
		t.Errorf(
			"the first card is %+v; want it marked, under the cursor, with its edge",
			got[0].Look,
		)
	}
}

func TestPicturesStayAboveTheFooter(t *testing.T) {
	m := pictureModel(t, 6)
	for _, p := range m.Pictures() {
		if p.To != 5 {
			t.Errorf("picture %s may reach row %v, want 5", p.ID, p.To)
		}
	}
}

func TestPicturesStayInALowPane(t *testing.T) {
	for _, cards := range []string{pictureCards, rowCards} {
		for height := range 5 {
			for _, p := range modelOf(t, cards, height).Pictures() {
				if last := float64(max(height-1, 0)); p.To > last {
					t.Errorf("height %d: picture %s may reach row %v, want %v", height, p.ID, p.To, last)
				}
			}
		}
	}
}

func TestPicturesAreWhole(t *testing.T) {
	for height := 7; height < 20; height++ {
		m := pictureModel(t, height)
		for range 4 {
			for _, p := range m.Pictures() {
				if p.Top < 1.5 || p.Top+p.Rows > float64(height-1) {
					t.Errorf("height %d: picture %s goes from %v to %v, over the header or the footer",
						height, p.ID, p.Top, p.Top+p.Rows)
				}
			}
			m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		}
	}
}

func TestRowsLineUp(t *testing.T) {
	m := modelOf(t, rowCards, 28)
	got := m.Pictures()
	if len(got) != 3 {
		t.Fatalf("got %d pictures, want 3", len(got))
	}
	for i := range got[0].Cells {
		a, b := got[0].Cells[i], got[1].Cells[i]
		if a.X != b.X {
			t.Errorf("cell %d is at %v in a and at %v in b", i, a.X, b.X)
		}
	}
	for _, p := range got {
		if p.Column != 0 || p.Columns != 85 || p.Lines != nil {
			t.Errorf("%s is %d columns wide with lines %v; want the whole pane", p.ID, p.Columns, p.Lines)
		}
	}
}

func TestRowMarksTheFilter(t *testing.T) {
	m := modelOf(t, rowCards, 28)
	for _, r := range "idle" {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	got := m.Pictures()
	hit := ""
	for _, p := range got {
		for _, cell := range p.Cells {
			for _, s := range cell.Line {
				if s.Hit {
					hit += s.Text
				}
			}
		}
	}
	if hit != "idle" {
		t.Errorf("the marked text is %q, want idle", hit)
	}
}

func TestNarrowPaneHasNoTable(t *testing.T) {
	m := modelOf(t, rowCards, 28)
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 28})
	for _, p := range m.Pictures() {
		if p.Cells != nil {
			t.Errorf("%s has cells in a pane of 40 columns", p.ID)
		}
	}
}

func TestNoPicturesWithoutAPen(t *testing.T) {
	m := pictureModel(t, 28)
	m.SetPen(nil)
	if got := m.Pictures(); got != nil {
		t.Errorf("Pictures = %v, want none", got)
	}
}

// TestDrawStill writes the list to the folder $BOX_STILLS, to look at. It
// has the cards of the snapshot in the file $BOX_JSON, if there is one.
func TestDrawStill(t *testing.T) {
	dir := os.Getenv("BOX_STILLS")
	if dir == "" {
		t.Skip("BOX_STILLS is not set")
	}
	cards := pictureCards
	if name := os.Getenv("BOX_JSON"); name != "" {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		cards = string(b)
	}
	m := modelOf(t, cards, 42)
	ground := color.RGBA{40, 42, 54, 255}
	if os.Getenv("BOX_LIGHT") != "" {
		ground = color.RGBA{248, 241, 224, 255}
		pen, err := picture.NewPen(pixel.Cell{W: 17, H: 36}, 0, pixel.Light)
		if err != nil {
			t.Fatal(err)
		}
		m.SetPen(pen)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	for _, r := range "docs" {
		if os.Getenv("BOX_FILTER") != "" {
			m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
	}
	cell := pixel.Cell{W: 17, H: 36}
	screen := image.NewRGBA(image.Rect(0, 0, int(85*cell.W), int(42*cell.H)))
	draw.Draw(screen, screen.Bounds(), image.NewUniform(ground), image.Point{}, draw.Src)
	for _, p := range m.Pictures() {
		at := image.Pt(int(float64(p.Column)*cell.W), int(p.Top*cell.H))
		img := m.pen.Draw(p.Look)
		draw.Draw(screen, img.Bounds().Add(at), img, image.Point{}, draw.Over)
	}
	f, err := os.Create(dir + "/list.png")
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, screen); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}
