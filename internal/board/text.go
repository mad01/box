package board

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/mad01/box/internal/boardconfig"
	"github.com/mad01/box/internal/frame"
	"github.com/mad01/box/internal/input"
	"github.com/mad01/box/internal/textview"
)

// viewChord, before the letter of a view, is the keystroke that shows the view
// from either panel.
const viewChord = "ctrl+"

// textPanel is the model of a text panel: one or more views of the card under
// the cursor of the list panel beside it, one of them on screen. Only that one
// has its command run.
type textPanel struct {
	launcher Launcher
	// panel is its index on the board, and follows that of the list panel.
	panel, follows int
	views          []textView
	// current indexes the view on screen.
	current int
	// id is the card under the cursor, and shown whether there is one.
	id    string
	shown bool
	// run is the number of the run the view on screen waits for or shows, 0
	// for none. A text with another number came too late.
	run uint64
}

// textView is one view of a text panel. A panel whose file sets no views has
// one, with no title and no key.
type textView struct {
	title, key string
	command    boardconfig.Command
	text       *textview.Model
	// done is set while text is all a run that went well gave for the card.
	done bool
}

// newTextPanel returns the model of p, text panel i.
func newTextPanel(i int, p boardconfig.Panel, launcher Launcher) *textPanel {
	t := &textPanel{launcher: launcher, panel: i, follows: p.Input.Cursor.Panel}
	views := p.Views
	if views == nil {
		views = []boardconfig.View{{Run: *p.Input.Run, Syntax: p.Style.Syntax}}
	}
	for _, v := range views {
		t.views = append(t.views, textView{
			title:   v.Title,
			key:     v.Key,
			command: v.Run,
			text:    textview.New(textview.Config{Syntax: v.Syntax}),
		})
	}
	return t
}

// Init starts nothing: a view runs its command once there is a card.
func (t *textPanel) Init() tea.Cmd { return nil }

// Update applies one message and returns the model, never with a command. A
// size and a mode report go to every view, so a view keeps its place while
// another is on screen. A text goes to the view on screen, unless it is of a
// run the panel no longer waits for, and so does any other message.
func (t *textPanel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	view := &t.views[t.current]
	switch msg := msg.(type) {
	case tea.WindowSizeMsg, tea.ModeReportMsg:
		for _, v := range t.views {
			v.text.Update(msg)
		}
	case input.TextMsg:
		if msg.Run == t.run {
			view.done = msg.Err == nil
			view.text.Update(msg)
		}
	default:
		view.text.Update(msg)
	}
	return t, nil
}

// View draws the view on screen.
func (t *textPanel) View() tea.View { return t.views[t.current].text.View() }

// EscClears reports whether Esc has something to clear, which it never has.
func (t *textPanel) EscClears() bool { return t.views[t.current].text.EscClears() }

// follow shows the card with id, or none when shown is false, unless the panel
// shows it already. A card whose text changes under the same id is not run
// again.
func (t *textPanel) follow(id string, shown bool) {
	if shown == t.shown && id == t.id {
		return
	}
	t.id, t.shown = id, shown
	for i := range t.views {
		t.views[i].done = false
	}
	t.show()
}

// show fills the view on screen for the card and stops the run of any other
// view or card. A view whose last run for this card went well keeps that text
// and its place in it: a flip back is instant and asks no server twice. One
// whose run failed or was stopped runs again.
func (t *textPanel) show() {
	view := &t.views[t.current]
	switch {
	case !t.shown:
		view.text.Update(input.TextMsg{})
	case !view.done:
		view.text.Load()
		t.run = t.launcher.Preview(t.panel, Event{Command: view.command, ID: t.id})
		return
	}
	t.run = 0
	t.launcher.StopPreview(t.panel)
}

// press shows the view that key k is for and reports whether it is for one:
// Ctrl and the letter of a view, or the letter alone when focused is set, as
// it is while the panel has the focus.
func (t *textPanel) press(k tea.KeyPressMsg, focused bool) bool {
	key, ok := strings.CutPrefix(k.Keystroke(), viewChord)
	if !ok && focused {
		key, ok = frame.Typed(k)
	}
	if !ok {
		return false
	}
	i := slices.IndexFunc(t.views, func(v textView) bool { return v.key == key })
	if i < 0 {
		return false
	}
	if next := t.target(i); next != t.current {
		t.current = next
		t.show()
	}
	return true
}

// target returns the view that the key of view i shows now: view i, or the
// first when view i is on screen.
func (t *textPanel) target(i int) int {
	if i == t.current {
		return 0
	}
	return i
}

// hints returns each key that shows another view now, with the title of that
// view: the letter alone when focused is set, else with Ctrl.
func (t *textPanel) hints(focused bool) []string {
	chord := viewChord
	if focused {
		chord = ""
	}
	var hints []string
	for i, v := range t.views {
		if next := t.target(i); v.key != "" && next != t.current {
			hints = append(hints, chord+v.key+" "+t.views[next].title)
		}
	}
	return hints
}

// heading returns the title of the panel, called title in the board file: that
// and the title of the view on screen, or the one of the two that is set.
func (t *textPanel) heading(title string) string {
	view := t.views[t.current].title
	if title == "" || view == "" {
		return title + view
	}
	return title + ": " + view
}
