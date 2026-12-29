package cli

import (
	"bytes"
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
	view := newSharedView(list)
	msg, err := protocol.Decode([]byte(
		`{"type":"snapshot","cards":[{"id":"a","lines":["a"]},{"id":"b","lines":["b"]}]}`))
	view.Update(tea.WindowSizeMsg{Width: 40, Height: 20})
	view.Update(input.LineMsg{Line: 1, Message: msg, Err: err})
	var out bytes.Buffer
	w := newPictureWriter(&out, view, pixel.Cell{W: 8, H: 16})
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
		pictured{sharedView: view, writer: w}.Update(c.event)
		if got := uploads(out.String()); got != c.want {
			t.Errorf("%T sent %d images, want %d", c.event, got, c.want)
		}
	}
	out.Reset()
	pictured{sharedView: view, writer: w}.Update(tea.FocusMsg{})
	focused := out.String()
	if uploads(focused) != 2 || !strings.Contains(focused, "a=d,d=A") {
		t.Errorf("the focus sent %d images, want the old ones gone and 2 new", uploads(focused))
	}
	if !strings.HasPrefix(focused, syncStart) || !strings.HasSuffix(focused, syncEnd) ||
		strings.Count(focused, syncStart) != 1 {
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

func TestPictureWriterWithoutACellSizeStaysText(t *testing.T) {
	view := newSharedView(listview.New(listview.Config{Pictures: true}))
	var out bytes.Buffer
	w := newPictureWriter(&out, view, pixel.Cell{})
	w.allow()
	if _, err := w.Write([]byte("text")); err != nil || out.String() != "text" {
		t.Errorf("wrote %q, %v", out.String(), err)
	}
}
