package cardlist

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/mad01/box/internal/host"
	"github.com/mad01/box/internal/pixel"
)

// The cells of the recorded terminal, in pixels.
const cellWidth, cellHeight = 8, 16

// titled is a parent with top rows of its own above the list. It is a value, so
// it counts only when the runner keeps what Update returns.
type titled struct {
	list    *Model
	top     int
	updates int
}

var _ Pictured = titled{}

func (p titled) Init() tea.Cmd { return p.list.Init() }

func (p titled) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	p.updates++
	_, cmd := p.list.Update(Below(msg, p.top))
	return p, cmd
}

func (p titled) View() tea.View {
	v := p.list.View()
	v.Content = strings.Repeat("parent\n", p.top) + v.Content
	return v
}

func (p titled) SetPen(pen Pen)      { p.list.SetPen(pen) }
func (p titled) Pictures() []Picture { return p.list.Pictures(p.top) }

// recorded is a terminal that shows images and keeps what is written to it, with
// a program on it.
type recorded struct {
	out     bytes.Buffer
	writer  *host.PictureWriter
	view    *runView
	program tea.Model
}

// record runs model, a Pictured or a Model with pictures, on a terminal of
// height rows, sends it cards and has the terminal say that it shows images.
func record(t *testing.T, model tea.Model, height int, cards ...string) *recorded {
	t.Helper()
	r := recordText(t, model, height, cards...)
	r.send(uv.KittyGraphicsEvent{Payload: []byte("OK")})
	return r
}

// recordText is record on a terminal that does not answer, so it gets text.
func recordText(t *testing.T, model tea.Model, height int, cards ...string) *recorded {
	t.Helper()
	if picturedOf(model) == nil {
		t.Fatalf("Run would draw a %T without its pictures", model)
	}
	r := &recorded{view: &runView{model: model}}
	r.writer = host.NewPictureWriter(&r.out, host.NewSharedView(r.view),
		pixel.Cell{W: cellWidth, H: cellHeight})
	r.program = r.writer.Model()
	r.send(tea.WindowSizeMsg{Width: 50, Height: height})
	Read(strings.NewReader(strings.Join(cards, "\n")), func(msg tea.Msg) { r.send(msg) })
	return r
}

func (r *recorded) send(msg tea.Msg) { r.program, _ = r.program.Update(msg) }

// drawn returns what the terminal gets when the program next writes.
func (r *recorded) drawn(t *testing.T) string {
	t.Helper()
	r.out.Reset()
	if _, err := r.writer.Write([]byte("text")); err != nil {
		t.Fatal(err)
	}
	return r.out.String()
}

// placed is where a picture lies, in pixels from the top of the screen.
type placed struct{ image, top, bottom int }

var placement = regexp.MustCompile(
	`\x1b\[(\d+);\d+H\x1b_Ga=p,i=(\d+),p=1,y=\d+,h=(\d+),X=\d+,Y=(\d+)`)

func placements(t *testing.T, written string) []placed {
	t.Helper()
	var all []placed
	for _, m := range placement.FindAllStringSubmatch(written, -1) {
		var n [4]int
		for i := range n {
			var err error
			if n[i], err = strconv.Atoi(m[i+1]); err != nil {
				t.Fatal(err)
			}
		}
		row, image, high, offset := n[0], n[1], n[2], n[3]
		top := (row-1)*cellHeight + offset
		all = append(all, placed{image: image, top: top, bottom: top + high})
	}
	if want := strings.Count(written, "a=p,"); len(all) != want {
		t.Fatalf("read %d of %d placements in %q", len(all), want, written)
	}
	return all
}

func uploads(written string) int { return strings.Count(written, "a=t,f=100") }

// numbered returns n cards with the ids c0, c1 and so on.
func numbered(n int) []string {
	cards := make([]string, n)
	for i := range cards {
		cards[i] = fmt.Sprintf(`{"type":"card","id":"c%d","lines":["card %d","more of it"]}`, i, i)
	}
	return cards
}

func TestPicturesMoveDownWithTheList(t *testing.T) {
	const top, height = 5, 20
	cards := numbered(4)
	alone := record(t, New(Config{Pictures: true}), height, cards...)
	below := record(t, titled{list: New(Config{Pictures: true}), top: top}, height+top, cards...)
	if got := uploads(below.out.String()); got != len(cards) {
		t.Errorf("the first pictures are %d images, want %d", got, len(cards))
	}

	want := placements(t, alone.drawn(t))
	if len(want) != len(cards) {
		t.Fatalf("a list alone has %d pictures, want %d", len(want), len(cards))
	}
	for i := range want {
		want[i].top += top * cellHeight
		want[i].bottom += top * cellHeight
	}
	if got := placements(t, below.drawn(t)); !slices.Equal(got, want) {
		t.Errorf("below %d rows the pictures are at %v, want %v", top, got, want)
	}
}

// The cursor goes down through more cards than fit and up again.
func TestScrolledPicturesStayOffTheParentsRows(t *testing.T) {
	const top, height, cards = 3, 14, 12
	r := record(t, titled{list: New(Config{Pictures: true}), top: top}, height, numbered(cards)...)
	scrolled := false
	first := placements(t, r.drawn(t))[0].image
	for _, key := range []rune{tea.KeyDown, tea.KeyUp} {
		for range cards {
			r.send(tea.KeyPressMsg{Code: key})
			all := placements(t, r.drawn(t))
			if len(all) == 0 {
				t.Fatal("no pictures after a key")
			}
			scrolled = scrolled || all[0].image != first
			for _, p := range all {
				// The last row is the footer of the list.
				if p.top < top*cellHeight || p.bottom > (height-1)*cellHeight {
					t.Errorf("a picture goes from %d to %d, want it within %d to %d",
						p.top, p.bottom, top*cellHeight, (height-1)*cellHeight)
				}
			}
		}
	}
	if !scrolled {
		t.Error("the list did not scroll")
	}
}

// slid is a titled parent whose pictures are slid rows further up, as if the list
// scrolled by part of a card.
type slid struct {
	titled
	slid float64
}

func (p slid) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	_, cmd := p.titled.Update(msg)
	return p, cmd
}

func (p slid) Pictures() []Picture {
	all := p.titled.Pictures()
	for i := range all {
		all[i].picture.Top -= p.slid
	}
	return all
}

func TestPictureAboveTheListIsCut(t *testing.T) {
	const top, height = 5, 30
	parent := titled{list: New(Config{Pictures: true}), top: top}
	whole := placements(t, record(t, parent, height, numbered(2)...).drawn(t))
	// The first picture starts 1.9 rows down the list.
	got := placements(t, record(t, slid{parent, 3}, height, numbered(2)...).drawn(t))
	if len(got) != 2 || got[0].top != top*cellHeight {
		t.Fatalf("the pictures are at %v, want 2, the first from %d on", got, top*cellHeight)
	}
	if want := whole[0].bottom - 3*cellHeight; got[0].bottom != want {
		t.Errorf("the cut picture ends at %d, want %d", got[0].bottom, want)
	}
	gone := placements(t, record(t, slid{parent, 5}, height, numbered(2)...).drawn(t))
	if len(gone) != 1 {
		t.Errorf("with the first card above the list, the pictures are at %v, want 1", gone)
	}
}

func TestMouseBelowAParent(t *testing.T) {
	const top = 5
	r := record(t, titled{list: New(Config{Pictures: true}), top: top}, 30, numbered(3)...)
	if got := r.program.View().MouseMode; got != tea.MouseModeCellMotion {
		t.Errorf("the mouse mode of the program is %v, want that of the list", got)
	}
	middle := func(p placed) int { return (p.top + p.bottom) / 2 / cellHeight }
	all := placements(t, r.drawn(t))
	for _, tt := range []struct {
		name string
		y    int
		want string
	}{
		{"the last card", middle(all[2]), "c2"},
		{"a row of the parent", top - 1, "c2"},
		{"the row of the parent a card of the list has", middle(all[0]) - top, "c2"},
		{"the second card", middle(all[1]), "c1"},
		{"the first card", middle(all[0]), "c0"},
	} {
		r.send(tea.MouseClickMsg{X: 4, Y: tt.y, Button: tea.MouseLeft})
		if got, _ := r.view.model.(titled).list.CursorID(); got != tt.want {
			t.Errorf("after a click on %s the cursor is on %s, want %s", tt.name, got, tt.want)
		}
	}
	r.send(tea.MouseWheelMsg{X: 4, Y: middle(all[0]), Button: tea.MouseWheelDown})
	if got, _ := r.view.model.(titled).list.CursorID(); got != "c1" {
		t.Errorf("after a step of the wheel the cursor is on %s, want c1", got)
	}
}

func TestBelow(t *testing.T) {
	key := tea.KeyPressMsg{Code: tea.KeyDown}
	for _, tt := range []struct{ msg, want tea.Msg }{
		{tea.WindowSizeMsg{Width: 80, Height: 24}, tea.WindowSizeMsg{Width: 80, Height: 20}},
		{tea.MouseClickMsg{X: 3, Y: 9}, tea.MouseClickMsg{X: 3, Y: 5}},
		{tea.MouseReleaseMsg{X: 3, Y: 9}, tea.MouseReleaseMsg{X: 3, Y: 5}},
		{tea.MouseWheelMsg{X: 3, Y: 9}, tea.MouseWheelMsg{X: 3, Y: 5}},
		{tea.MouseMotionMsg{X: 3, Y: 9}, tea.MouseMotionMsg{X: 3, Y: 5}},
		{tea.MouseClickMsg{X: 3, Y: 1}, tea.MouseClickMsg{X: 3, Y: -3}},
		{key, key},
	} {
		if got := Below(tt.msg, 4); got != tt.want {
			t.Errorf("Below(%#v, 4) = %#v, want %#v", tt.msg, got, tt.want)
		}
	}
}

// twoLists is a parent with one list above the other.
type twoLists struct{ upper, lower *Model }

const upperRows = 10

func (p twoLists) Init() tea.Cmd { return nil }

func (p twoLists) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	upper := msg
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		upper = tea.WindowSizeMsg{Width: size.Width, Height: upperRows}
	}
	p.upper.Update(upper)
	p.lower.Update(Below(msg, upperRows))
	return p, nil
}

func (p twoLists) View() tea.View {
	v := p.upper.View()
	v.Content += "\n" + p.lower.View().Content
	return v
}

func (p twoLists) SetPen(pen Pen) {
	p.upper.SetPen(pen)
	p.lower.SetPen(pen)
}

func (p twoLists) Pictures() []Picture {
	return append(p.upper.Pictures(0), p.lower.Pictures(upperRows)...)
}

// An image has one place on the screen, so the same card in both lists is two.
func TestTwoListsWithTheSameCards(t *testing.T) {
	cfg := Config{Pictures: true}
	r := record(t, twoLists{New(cfg), New(cfg)}, 2*upperRows, numbered(2)...)
	images := map[int]bool{}
	for _, p := range placements(t, r.drawn(t)) {
		images[p.image] = true
	}
	if len(images) != 4 {
		t.Errorf("2 cards in 2 lists are %d images, want 4", len(images))
	}
}

func TestTextSize(t *testing.T) {
	written := func(size int) string {
		r := record(t, New(Config{Pictures: true, TextSize: size}), 20, numbered(1)...)
		return r.out.String()
	}
	usual := written(0)
	for _, tt := range []struct {
		size, like int
		same       bool
	}{{100, 0, true}, {60, 0, false}, {1, 50, true}, {900, 150, true}} {
		if got := written(tt.size) == written(tt.like); got != tt.same {
			t.Errorf("the images of %d and %d percent are the same: %t, want %t",
				tt.size, tt.like, got, tt.same)
		}
	}
	if a, b := placements(t, usual), placements(t, written(60)); !slices.Equal(a, b) {
		t.Errorf("text of 60 percent moves the pictures from %v to %v", a, b)
	}
}

// A parent cannot know whether its list has pictures, and passes the pen on.
func TestListOfTextHasNoPictures(t *testing.T) {
	list := New(Config{})
	r := record(t, titled{list: list, top: 2}, 20, numbered(2)...)
	if got := r.drawn(t); got != "text" {
		t.Errorf("wrote %q, want the text alone", got)
	}
	if got := r.program.View().MouseMode; got != tea.MouseModeNone {
		t.Errorf("the mouse mode is %v, want none", got)
	}
	if picturedOf(list) != nil {
		t.Error("Run would ask the terminal for images for a list of text")
	}
}

func TestRunKeepsTheModelOfTheLastUpdate(t *testing.T) {
	r := record(t, titled{list: New(Config{Pictures: true})}, 20)
	before := r.view.model.(titled).updates
	r.send(tea.KeyPressMsg{Code: tea.KeyDown})
	if got := r.view.model.(titled).updates; got != before+1 {
		t.Errorf("the parent counted %d updates after one more than %d", got, before)
	}
}

// swapped is a parent whose Update returns the next model on a key.
type swapped struct {
	*screenOf
	next tea.Model
}

// screenOf is a parent that counts the pens it gets.
type screenOf struct {
	titled
	pens []Pen
}

func newScreenOf() *screenOf {
	s := &screenOf{titled: titled{list: New(Config{Pictures: true})}}
	s.list.Update(tea.WindowSizeMsg{Width: 50, Height: 20})
	Read(strings.NewReader(numbered(1)[0]), func(msg tea.Msg) { s.list.Update(msg) })
	return s
}

func (s *screenOf) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	s.titled.Update(msg)
	return s, nil
}

func (s *screenOf) SetPen(pen Pen) {
	s.pens = append(s.pens, pen)
	s.titled.SetPen(pen)
}

func (s *swapped) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(tea.KeyPressMsg); ok {
		return s.next, nil
	}
	s.screenOf.Update(msg)
	return s, nil
}

// A program may have a model per screen, and Update returns that of the next one.
func TestTheNextModelGetsThePen(t *testing.T) {
	second := newScreenOf()
	first := &swapped{screenOf: newScreenOf(), next: second}
	r := record(t, first, 20)
	r.send(tea.KeyPressMsg{Code: tea.KeyDown})
	if got := len(placements(t, r.drawn(t))); got != 1 {
		t.Errorf("the next model has %d pictures, want 1", got)
	}
	r.send(tea.KeyPressMsg{Code: tea.KeyDown})
	if len(second.pens) != 1 || len(first.pens) != 1 {
		t.Errorf("the models got %d and %d pens, want 1 each", len(first.pens), len(second.pens))
	}

	// The first one comes back after the pictures went, so it has an old pen.
	r.view.SetPen(nil)
	r.view.model = &swapped{screenOf: second, next: first}
	r.send(tea.KeyPressMsg{Code: tea.KeyDown})
	if last := first.pens[len(first.pens)-1]; last != (Pen{}) {
		t.Error("the first model still has a pen after the pictures went")
	}
}

// Before the terminal answers, a call of SetPen would say that it did.
func TestTheNextModelGetsNoPenBeforeTheFirst(t *testing.T) {
	second := newScreenOf()
	r := recordText(t, &swapped{screenOf: newScreenOf(), next: second}, 20)
	r.send(tea.KeyPressMsg{Code: tea.KeyDown})
	if len(second.pens) != 0 {
		t.Errorf("the next model got %d pens, want none", len(second.pens))
	}
}

// A parent may scroll its rows with the list, so that the list starts above the
// screen.
func TestListAboveTheScreenIsCut(t *testing.T) {
	const height = 30
	at := func(top int) []placed {
		list := New(Config{Pictures: true})
		return placements(t, record(t, titled{list: list, top: top}, height, numbered(3)...).drawn(t))
	}
	whole := at(0)
	rows := whole[0].top/cellHeight + 1 // into the first card
	got := at(-rows)
	if len(got) != len(whole) {
		t.Fatalf("the pictures are at %v, want %d", got, len(whole))
	}
	for i := range whole {
		top, bottom := whole[i].top-rows*cellHeight, whole[i].bottom-rows*cellHeight
		if got[i].top != max(0, top) || got[i].bottom != bottom {
			t.Errorf("picture %d goes from %d to %d, want %d to %d",
				i, got[i].top, got[i].bottom, max(0, top), bottom)
		}
	}
}

// A parent sizes the place of its own image by the cells of the terminal, which can
// change while the program runs.
func TestPenTellsTheCellSize(t *testing.T) {
	parent := newScreenOf()
	r := record(t, parent, 20)
	r.writer.SetCell(pixel.Cell{W: 2 * cellWidth, H: 2 * cellHeight})
	r.drawn(t)
	r.view.SetPen(nil) // the runner does this when it can show none after all

	want := [][2]int{{cellWidth, cellHeight}, {2 * cellWidth, 2 * cellHeight}, {0, 0}}
	var got [][2]int
	for _, pen := range parent.pens {
		width, height := pen.Cell()
		got = append(got, [2]int{width, height})
	}
	if !slices.Equal(got, want) {
		t.Errorf("the pens have cells of %v, want %v", got, want)
	}
}

func TestPenForTest(t *testing.T) {
	pen := PenForTest(10, 22)
	if width, height := pen.Cell(); width != 10 || height != 22 {
		t.Errorf("the cells are %d by %d, want 10 by 22", width, height)
	}

	list := New(Config{Pictures: true})
	list.Update(tea.WindowSizeMsg{Width: 50, Height: 20})
	Read(strings.NewReader(strings.Join(numbered(2), "\n")), func(msg tea.Msg) { list.Update(msg) })
	list.SetPen(pen)
	if got := len(list.Pictures(0)); got != 2 {
		t.Errorf("a list with the pen has %d pictures, want 2", got)
	}

	for _, size := range [][2]int{{0, 0}, {0, 22}, {10, 0}, {-1, 22}} {
		if PenForTest(size[0], size[1]) != (Pen{}) {
			t.Errorf("cells of %v give a pen, want the zero Pen", size)
		}
	}
}
