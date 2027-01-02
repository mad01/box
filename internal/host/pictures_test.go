package host

import (
	"bytes"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/mad01/box/internal/input"
	"github.com/mad01/box/internal/listview"
	"github.com/mad01/box/internal/pixel"
	"github.com/mad01/box/internal/protocol"
)

// uploads counts the images sent, and places those put in their place.
func uploads(s string) int { return strings.Count(s, "a=t,f=100") }
func places(s string) int  { return strings.Count(s, "a=p,") }

func TestPictureWriter(t *testing.T) {
	list := listview.New(listview.Config{Pictures: true})
	view := NewSharedView(list)
	msg, err := protocol.Decode([]byte(
		`{"type":"snapshot","cards":[{"id":"a","lines":["a"]},{"id":"b","lines":["b"]}]}`))
	view.Update(tea.WindowSizeMsg{Width: 40, Height: 20})
	view.Update(input.LineMsg{Line: 1, Message: msg, Err: err})
	var out bytes.Buffer
	w := NewPictureWriter(&out, view, pixel.Cell{W: 8, H: 16})
	write := func(s string) string {
		t.Helper()
		out.Reset()
		if n, err := w.Write([]byte(s)); err != nil || n != len(s) {
			t.Fatalf("Write(%q) = %d, %v", s, n, err)
		}
		return out.String()
	}

	if got := write("text"); got != "text" {
		t.Errorf("before the terminal shows images, wrote %q", got)
	}
	w.allow()
	if got := out.String(); uploads(got) != 2 || places(got) != 2 {
		t.Errorf(
			"the first pictures are %d images in %d places, want 2 in 2",
			uploads(got),
			places(got),
		)
	}
	if got := write("text"); !strings.HasPrefix(got, "text") || uploads(got) != 0 ||
		places(got) != 2 {
		t.Errorf(
			"after more text, %d images and %d places, want 0 and 2",
			uploads(got),
			places(got),
		)
	}
	view.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if got := write("text"); uploads(got) != 2 {
		t.Errorf("a cursor move sends %d images, want the 2 cards it changed", uploads(got))
	}
	if got := write("\x1b[2J"); uploads(got) != 2 {
		t.Errorf("after an erase, %d images, want 2", uploads(got))
	}
	cell := pixel.Cell{W: 16, H: 32}
	w.cell.Store(&cell)
	if got := write("text"); uploads(got) != 2 {
		t.Errorf("with other cells, %d images, want 2", uploads(got))
	}
	for _, c := range []struct {
		event tea.Msg
		want  int
	}{{uv.LightColorSchemeEvent{}, 2}, {uv.LightColorSchemeEvent{}, 0}, {uv.DarkColorSchemeEvent{}, 2}} {
		out.Reset()
		pictured{SharedView: view, writer: w}.Update(c.event)
		if got := uploads(out.String()); got != c.want {
			t.Errorf("%T sent %d images, want %d", c.event, got, c.want)
		}
	}
	out.Reset()
	pictured{SharedView: view, writer: w}.Update(tea.FocusMsg{})
	focused := out.String()
	if uploads(focused) != 2 || !strings.Contains(focused, "a=d,d=A") {
		t.Errorf("the focus sent %d images, want the old ones gone and 2 new", uploads(focused))
	}
	if !strings.HasPrefix(focused, SyncStart) || !strings.HasSuffix(focused, SyncEnd) ||
		strings.Count(focused, SyncStart) != 1 {
		t.Error("the focus wrote more than one update, so the screen is empty in between")
	}
	got := write("\x1b[?1049l")
	if !strings.HasPrefix(got, "\x1b_Ga=d,d=A") || uploads(got) != 0 {
		t.Errorf("leaving the screen wrote %q, want the images gone first", got)
	}
	if !strings.HasSuffix(got, pixel.UnwatchScheme) {
		t.Errorf("leaving the screen wrote %q, want an end to the scheme reports", got)
	}
}

// A program leaves the screen for good when it ends, and for a while when it
// gives the terminal to another program, which may use the same screen.
func TestPicturesComeBackWithTheProgram(t *testing.T) {
	list := listview.New(listview.Config{Pictures: true})
	list.Update(tea.WindowSizeMsg{Width: 40, Height: 20})
	msg, err := protocol.Decode([]byte(`{"type":"card","id":"a","lines":["a"]}`))
	list.Update(input.LineMsg{Line: 1, Message: msg, Err: err})
	var out bytes.Buffer
	w := NewPictureWriter(&out, NewSharedView(list), pixel.Cell{W: 8, H: 16})
	program := w.Model()
	const enter, leave = "\x1b[?1049h", "\x1b[?1049l"
	shows := uv.KittyGraphicsEvent{Payload: []byte("OK")}
	for i, step := range []struct {
		event  any // a message for the program, or a string it writes
		images int // the terminal gets
		asks   bool
	}{
		{enter, 0, false},
		{shows, 1, false},
		{leave, 0, false},
		{enter + "the other program", 0, false},
		{leave, 0, false},
		{tea.WindowSizeMsg{Width: 40, Height: 20}, 0, true}, // the program is back
		{shows, 0, false},
		{enter, 1, false},
		{tea.KeyPressMsg{Code: tea.KeyDown}, 0, false},
		{"text", 0, false},
	} {
		out.Reset()
		var cmd tea.Cmd
		if text, ok := step.event.(string); ok {
			if _, err := w.Write([]byte(text)); err != nil {
				t.Fatal(err)
			}
		} else {
			_, cmd = program.Update(step.event)
		}
		if got := uploads(out.String()); got != step.images {
			t.Errorf("step %d, %#v, sends %d images, want %d", i, step.event, got, step.images)
		}
		if got := asksForImages(cmd); got != step.asks {
			t.Errorf("step %d, %#v, asks for images: %t, want %t", i, step.event, got, step.asks)
		}
	}
}

// asksForImages reports whether cmd asks the terminal if it shows images.
func asksForImages(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		return slices.ContainsFunc(msg, asksForImages)
	case tea.RawMsg:
		return strings.Contains(fmt.Sprint(msg.Msg), pixel.Query)
	}
	return false
}

// receiver is a view that keeps the messages it gets.
type receiver struct {
	tea.Model
	got []tea.Msg
}

func (r *receiver) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	r.got = append(r.got, msg)
	return r, nil
}

func TestViewGetsTheColorsAndTheFocusToo(t *testing.T) {
	view := &receiver{}
	w := NewPictureWriter(io.Discard, NewSharedView(view), pixel.Cell{W: 8, H: 16})
	want := []tea.Msg{uv.DarkColorSchemeEvent{}, uv.LightColorSchemeEvent{}, tea.FocusMsg{}}
	for _, msg := range want {
		w.Model().Update(msg)
	}
	if !slices.Equal(view.got, want) {
		t.Errorf("the view got %#v, want %#v", view.got, want)
	}
}

func TestPictureWriterWithoutACellSizeStaysText(t *testing.T) {
	view := NewSharedView(listview.New(listview.Config{Pictures: true}))
	var out bytes.Buffer
	w := NewPictureWriter(&out, view, pixel.Cell{})
	w.allow()
	if _, err := w.Write([]byte("text")); err != nil || out.String() != "text" {
		t.Errorf("wrote %q, %v", out.String(), err)
	}
}
