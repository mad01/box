// Package cardlist is the card list of `box list`, for a Go program that wants
// it inside its own screen. The package example is such a program.
//
// A Model is a Bubble Tea model, and a parent model hosts it:
//
//   - It passes on every message it has no use for itself: keys, pastes, the
//     mouse, what Read sends, and what the terminal reports, which tells the list
//     how wide the terminal draws an emoji. Below makes the size of the screen
//     and the mouse fit the list's part of it.
//   - It returns the list's View, with its own rows put before the Content. So
//     what else the View asks for stays, such as the mouse. The Content is as
//     many rows as the list was given, each of them at most as wide, and not
//     padded. Until the first tea.WindowSizeMsg it is empty.
//
// With Config.Pictures the cards are images where the terminal shows images.
// That takes two things more: the parent is a Pictured, and Run runs the program.
// An Image puts one of the parent's own, such as a logo, next to them.
//
// Cards go in as JSON Lines, through Read, and not as Go values. So they pass
// the checks every card passes, and nothing the list draws of a card can send an
// escape sequence to the terminal (docs/adr/0001). `box docs` has the messages and
// their fields.
//
// Two things come out of the list as the feed sent them, for commands and not for
// the screen: the id of a card, from CursorID and to an Emitter, and the argv a
// Starter gets. Either can hold an escape sequence or a line break. A parent that
// draws one puts it through Sanitize first.
//
// This is one list and not a framework for terminal UIs. While box is on v0,
// any 0.x release may change this package, so pin a version. The messages are
// the stable part (docs/adr/0003).
package cardlist

import (
	"errors"
	"io"

	tea "charm.land/bubbletea/v2"

	"github.com/mad01/box/internal/input"
	"github.com/mad01/box/internal/listview"
	"github.com/mad01/box/internal/order"
	"github.com/mad01/box/internal/pixel"
	"github.com/mad01/box/internal/protocol"
	"github.com/mad01/box/internal/render"
)

// CardStyle is how the list sets each card apart from the next, the flag
// --card-style of `box list`. The zero CardStyle is CardNone; `box list` itself
// starts with CardSpace.
type CardStyle int

const (
	// CardNone draws the cards with nothing between them.
	CardNone CardStyle = CardStyle(render.CardNone)
	// CardSpace draws one blank row between two cards.
	CardSpace CardStyle = CardStyle(render.CardSpace)
	// CardLine draws a dim rule row under each card.
	CardLine CardStyle = CardStyle(render.CardLine)
	// CardBox draws a dim rounded border around each card.
	CardBox CardStyle = CardStyle(render.CardBox)
)

// Newest is the end of the list a card with a new id goes to, the flag --newest
// of `box list`. The zero Newest is NewestBottom.
type Newest int

const (
	// NewestBottom puts new cards below the others.
	NewestBottom Newest = Newest(order.Bottom)
	// NewestTop puts new cards above the others. The cursor stays on the newest
	// card until the first key or paste.
	NewestTop Newest = Newest(order.Top)
)

// Starter starts the argv of a card's run action, which is never empty. The
// list calls it from Update, so Start does not wait for the process to finish.
// The footer shows the error it returns. The argv is raw data from the feed: put
// it through Sanitize to draw it.
type Starter interface {
	Start(argv []string) error
}

// Emitter takes the name of a card's emit action, with the id of the card. The
// list calls it from Update, so Emit must not block, and a call of the
// program's Send there blocks for good. The footer shows the error it returns.
//
// The id is raw data from the feed, as it is in CursorID: put it through Sanitize
// to draw it. The name of the action is clean.
type Emitter interface {
	Emit(action, id string) error
}

// Config holds the options of a list.
type Config struct {
	// Starter starts the run actions. With a nil Starter the list starts
	// nothing, and the footer says so. ProcessStarter does what `box list` does.
	Starter Starter
	// Emitter takes the emit actions. With a nil Emitter the footer says that
	// the list takes none.
	Emitter Emitter
	// Style sets the cards apart.
	Style CardStyle
	// Newest is where a card with a new id goes.
	Newest Newest
	// WrapLast gives a card's last line a second row when it is too wide.
	WrapLast bool
	// Rank shows the best match first while the filter holds text.
	Rank bool
	// Pictures draws each card as an image in a program Run runs, on a terminal
	// that shows images. The cards are text everywhere else. A list of pictures
	// asks for the mouse: a click puts the cursor on a card, and the wheel moves it.
	Pictures bool
	// TextSize is the size of the text in the images, in percent of the
	// terminal's text, from 50 to 150. Zero is 100.
	TextSize int
}

// Model is a list of cards with its filter, marks and cursor. Construct with
// New. It is not safe for concurrent use: only the program that runs it, or the
// parent model in that program, calls its methods.
//
// Only Ctrl+C ends a program from in here, see Update. Esc never does; a parent
// that closes on it asks EscClears.
type Model struct {
	list *listview.Model // not embedded, so its other methods stay internal
	pen  Pen             // the last one SetPen got
}

// New returns a Model with no cards, waiting for its first tea.WindowSizeMsg.
func New(cfg Config) *Model {
	if cfg.Starter == nil {
		cfg.Starter = refuser{}
	}
	if cfg.Emitter == nil {
		cfg.Emitter = refuser{}
	}
	return &Model{list: listview.New(listview.Config{
		Starter:  cfg.Starter,
		Emitter:  cfg.Emitter,
		Style:    render.CardStyle(cfg.Style),
		Newest:   order.Newest(cfg.Newest),
		WrapLast: cfg.WrapLast,
		Rank:     cfg.Rank,
		Pictures: cfg.Pictures,
		TextSize: pixel.ClampTextSize(cfg.TextSize),
	})}
}

// Init starts nothing: cards come from Read.
func (m *Model) Init() tea.Cmd { return m.list.Init() }

// Update applies one message. It changes the list in place and returns the same
// Model, so a parent can leave the first result alone. The command is
// tea.Interrupt on Ctrl+C and nil otherwise; a parent that returns it ends its
// program on Ctrl+C, and one that drops it does not.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	_, cmd := m.list.Update(msg)
	return m, cmd
}

// Below returns msg for the Update of a list whose first row is top rows down the
// screen: the size of the screen without those rows, or the mouse counted from
// that first row. Any other message stays as it is. A parent with rows under the
// list too takes them off the size itself.
//
// A click on a row of the parent is then on no card. The wheel moves the cursor
// wherever the mouse is, unless the parent keeps the message.
func Below(msg tea.Msg, top int) tea.Msg {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		msg.Height -= top
		return msg
	case tea.MouseClickMsg:
		msg.Y -= top
		return msg
	case tea.MouseReleaseMsg:
		msg.Y -= top
		return msg
	case tea.MouseWheelMsg:
		msg.Y -= top
		return msg
	case tea.MouseMotionMsg:
		msg.Y -= top
		return msg
	}
	return msg
}

// View draws the list in the size of the last tea.WindowSizeMsg.
func (m *Model) View() tea.View { return m.list.View() }

// CursorID returns the id of the card under the cursor, and false when no card
// is shown.
//
// The id is raw data from the feed, kept as it was sent so that a command finds
// what it names. It can hold an escape sequence or a line break, so a parent never
// draws it as it is: put it through Sanitize for that.
func (m *Model) CursorID() (id string, ok bool) { return m.list.CursorID() }

// Sanitize returns s with a space for each control character, so that it can go
// into a View: no escape sequence and no line break is left. The list does this to
// all it draws. It is for drawing only. A command gets the id as it came, since two
// ids can look the same after this.
func Sanitize(s string) string { return protocol.Sanitize(s) }

// EscClears reports whether Esc still has something to clear in the list: marks,
// those on cards the filter hides included, or a filter. A parent that has a use
// of its own for Esc, such as closing, asks this first.
func (m *Model) EscClears() bool { return m.list.EscClears() }

// Read reads card messages from r, one JSON object per line, and passes each to
// send as a message for the list, most often with the Send of the program. A bad
// line does not stop it: the list counts it in the footer and shows why.
//
// Read returns at the end of r, so it runs in a goroutine of its own. The list
// then keeps its cards, and the footer says that the input ended. A program that
// will have more cards later keeps r open, such as the read end of an io.Pipe.
//
// A program with two lists wraps what it gets in a message that names the list:
// the messages themselves do not say which one they are for.
func Read(r io.Reader, send func(tea.Msg)) { input.Read(r, send) }

// ProcessStarter is the Starter of `box list`. It starts a card's argv as it is,
// with no shell, in a session of its own, so the process outlives the program.
// Its output is discarded.
type ProcessStarter struct{}

// Start starts argv and does not wait for it.
func (ProcessStarter) Start(argv []string) error { return listview.ProcessStarter{}.Start(argv) }

// The footer errors for an action Config has no one for.
var (
	errNoStarter = errors.New("this list starts no commands")
	errNoEmitter = errors.New("this list takes no emit actions")
)

// refuser stands in for a Starter or an Emitter that Config does not have.
// Cards come from elsewhere, so one with such an action must not end the
// program.
type refuser struct{}

func (refuser) Start([]string) error      { return errNoStarter }
func (refuser) Emit(string, string) error { return errNoEmitter }
