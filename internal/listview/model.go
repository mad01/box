// Package listview is the Bubble Tea model for list mode. The screen is one
// header row, the cards in a grid of one to three columns, and one footer row
// with the filter, the counts and the latest message. Each card sits behind
// a two-column gutter: a dim focus bar runs down the cursor card and a green
// mark bar down each marked card, in every card style.
//
// The model does no I/O of its own. Input arrives as input.LineMsg and
// input.EndMsg, which input.Read produces from a reader, and an action key
// hands each target's action to the Starter and Emitter in Config. A bad
// input line or a rejected message never stops the model: it is counted and
// shown in the footer.
//
// Space marks, so the filter is one word: typed text goes into it as it
// comes, and a paste goes in with its spaces dropped. The one exception is a
// letter key: while a marked card the filter shows has an action for the
// letter typed, the letter runs that action on the marked cards instead.
// Enter acts on the cursor card when nothing is marked; a letter never does,
// so typing a filter word cannot fire an action by accident. While cards are
// marked, the footer names the keys they offer.
package listview

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/mad01/box/internal/frame"
	"github.com/mad01/box/internal/input"
	"github.com/mad01/box/internal/liststore"
	"github.com/mad01/box/internal/order"
	"github.com/mad01/box/internal/picture"
	"github.com/mad01/box/internal/pixel"
	"github.com/mad01/box/internal/protocol"
	"github.com/mad01/box/internal/render"
)

// Starter starts a run action's argv without waiting for it to finish.
type Starter interface {
	Start(argv []string) error
}

// Emitter reports an emit action on the card with id.
type Emitter interface {
	Emit(action, id string) error
}

// errNoEmitter is the footer error for an emit action with no Emitter.
var errNoEmitter = errors.New("emit needs --out FILE")

type Config struct {
	Starter Starter
	// Emitter writes emit actions. Nil means there is nowhere to emit to,
	// and an emit action fails with a footer error.
	Emitter Emitter
	// Style sets the cards apart. The zero value is render.CardNone.
	Style render.CardStyle
	// Newest is where a card with a new id goes. The zero value is
	// order.Bottom. With order.Top, the cursor stays on the newest card
	// until the first key or paste.
	Newest order.Newest
	// EscQuits makes Esc quit, with no cancel reported, when it has nothing
	// to clear:
	// no marks, hidden ones included, and an empty filter. Each Esc before
	// that still clears the marks, then the filter.
	EscQuits bool
	// WrapLast gives a card's last line a second row when it is wider than
	// the card's text, broken at a space, as render.Cells.WrapLast does. A
	// card whose lines fit draws as without it.
	WrapLast bool
	// Rank shows the best match first while the filter holds text, as
	// liststore.Config.Rank does.
	Rank bool
	// Pictures says that the caller draws the cards as pictures where the
	// terminal shows images; see Model.SetPen. The model only passes it on.
	Pictures bool
	// TextSize is the size of the text in the pictures.
	TextSize pixel.TextSize
}

// Model is the list-mode state. Construct with New.
type Model struct {
	store    *liststore.Store
	starter  Starter
	emitter  Emitter
	style    render.CardStyle
	escQuits bool
	wrapLast bool
	pictures bool
	textSize pixel.TextSize
	// pen draws the cards as pictures; nil while they are text.
	pen *picture.Pen
	// table lines up the rows of the cards that have one; nil while they are
	// text, or have none.
	table *picture.Table
	// flush draws every row from the edge of the pane, as panels have no gutter.
	flush bool
	// inset is true when the cards last on screen had no table, so an empty
	// list keeps its rows where they were.
	inset bool
	// cells counts cells the way the renderer does; see render.Cells.
	cells  render.Cells
	query  string
	width  int
	height int
	// top is the first grid row on screen.
	top    int
	status frame.Status
}

// New returns a Model with no cards, waiting for its first WindowSizeMsg.
func New(cfg Config) *Model {
	return &Model{
		store:    liststore.NewWith(liststore.Config{Newest: cfg.Newest, Rank: cfg.Rank}),
		starter:  cfg.Starter,
		emitter:  cfg.Emitter,
		style:    cfg.Style,
		escQuits: cfg.EscQuits,
		wrapLast: cfg.WrapLast,
		pictures: cfg.Pictures,
		textSize: cfg.TextSize,
	}
}

// Init starts nothing: input arrives from input.Read through the program.
func (m *Model) Init() tea.Cmd { return nil }

// Update applies one message and returns the model, with tea.Interrupt on
// Ctrl+C, which the command reports as a cancel, and tea.Quit on an Esc that
// quits.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.ModeReportMsg:
		m.cells = m.cells.Report(msg.Mode, msg.Value)
	case tea.KeyPressMsg:
		if msg.Keystroke() == "ctrl+c" {
			return m, tea.Interrupt
		}
		if m.quits(msg) {
			return m, tea.Quit
		}
		m.store.Touch()
		m.key(msg)
	case tea.MouseClickMsg:
		m.store.Touch()
		m.click(tea.Mouse(msg))
	case tea.MouseWheelMsg:
		m.store.Touch()
		m.wheel(tea.Mouse(msg))
	case tea.PasteMsg:
		m.store.Touch()
		m.paste(msg.Content)
	case input.LineMsg:
		_ = m.Apply(msg) // the footer shows the error
		return m, nil
	case input.FailMsg:
		m.status.Fail(msg.Err)
	case input.EndMsg:
		m.status.End(msg.Err, msg.Quiet)
	}
	m.scroll()
	return m, nil
}

// Apply applies one decoded line. When the line did not decode or the store
// refuses its message, the cards stay as they are, the footer counts and
// shows the error, and Apply returns it. Update does the same for a LineMsg;
// a caller that wants the error calls Apply itself.
func (m *Model) Apply(line input.LineMsg) error {
	err := line.Err
	if err == nil {
		err = m.store.Apply(line.Message)
	}
	if err != nil {
		m.status.Fail(fmt.Errorf("line %d: %w", line.Line, err))
	}
	m.scroll()
	return err
}

func (m *Model) key(k tea.KeyPressMsg) {
	switch k.Keystroke() {
	case "up":
		m.moveRows(-1)
	case "down":
		m.moveRows(1)
	case "left":
		m.store.MoveCursor(-1)
	case "right":
		m.store.MoveCursor(1)
	case "pgup":
		m.moveRows(-m.pageRows())
	case "pgdown":
		m.moveRows(m.pageRows())
	case "space":
		m.store.ToggleMark()
	case "enter":
		m.enter()
	case "esc":
		m.escape()
	default:
		if m.letter(k) {
			return
		}
		if q, ok := frame.EditQuery(m.query, k); ok {
			m.setQuery(q)
		}
	}
}

func (m *Model) setQuery(q string) {
	m.query = q
	m.store.SetQuery(q)
}

// paste appends pasted text to the filter with every space dropped, since
// the filter is one word. Its control characters, line breaks among them,
// become spaces first (docs/adr/0001).
func (m *Model) paste(text string) {
	m.setQuery(m.query + strings.Join(strings.Fields(protocol.Sanitize(text)), ""))
}

// quits reports whether key k is an Esc that quits: with EscQuits set, once
// there is nothing for escape to clear.
func (m *Model) quits(k tea.KeyPressMsg) bool {
	return k.Keystroke() == "esc" && m.escQuits && !m.EscClears()
}

// EscClears reports whether Esc has something to clear: marks, hidden ones
// included, or a filter.
func (m *Model) EscClears() bool { return m.store.HasMarks() || m.query != "" }

// escape clears the marks when there are any, hidden ones included, else the
// filter.
func (m *Model) escape() {
	if m.store.HasMarks() {
		m.store.ClearMarks()
		return
	}
	m.setQuery("")
}

// moveRows moves the cursor n grid rows down, or up for a negative n,
// keeping its column. Past the first row it stops on the first row; past the
// last it stops on the last card, or stays put when already on the last row.
func (m *Model) moveRows(n int) {
	cur := m.store.Cursor()
	if cur < 0 || n == 0 {
		return
	}
	cols := m.columns()
	last := m.store.VisibleLen() - 1
	target := cur + n*cols
	switch {
	case target < 0:
		target = cur % cols
	case target > last && last/cols > cur/cols:
		target = last
	case target > last:
		target = cur
	}
	m.store.MoveCursor(target - cur)
}

// enter runs the enter action of every target card, then clears the marks
// and says in the footer what happened.
func (m *Model) enter() {
	targets := m.store.Targets()
	if len(targets) == 0 {
		return
	}
	var r result
	for _, c := range targets {
		r.add(m.act(c.Enter, c.ID))
	}
	m.store.ClearMarks()
	m.status.Note(r.summary("an action"), r.failed > 0)
}

// letter runs the action of the letter key k types on every marked card the
// filter shows, in screen order, when at least one of them has one. Then it
// clears the marks and says in the footer what happened, named by the key
// and the first such card's label. It reports whether it acted; when it did
// not, the key types into the filter as usual.
func (m *Model) letter(k tea.KeyPressMsg) bool {
	key, ok := frame.Typed(k)
	if !ok || !m.store.HasMarks() {
		return false
	}
	marked := m.store.Marked()
	first := slices.IndexFunc(marked, func(c protocol.Card) bool { return c.Letters[key] != nil })
	if first < 0 {
		return false
	}
	var r result
	for _, c := range marked {
		r.add(m.act(c.Letters[key], c.ID))
	}
	m.store.ClearMarks()
	name := key
	if label := m.label(marked[first].Letters[key]); label != "" {
		name += " " + label
	}
	m.status.Note(name+": "+r.summary(key), r.failed > 0)
	return true
}

// outcome is what one card's action did.
type outcome int

const (
	skipped outcome = iota
	ran
	emitted
)

// act runs action a of the card with id and reports what it did, or why it
// failed. A nil a is skipped: the card has no action for the key.
func (m *Model) act(a *protocol.Action, id string) (outcome, error) {
	switch {
	case a == nil:
		return skipped, nil
	case len(a.Run) > 0:
		return ran, m.starter.Start(a.Run)
	case m.emitter == nil:
		return emitted, errNoEmitter
	default:
		return emitted, m.emitter.Emit(a.Emit, id)
	}
}

// result tallies the outcomes of one action key.
type result struct {
	ran, emitted, skipped, failed int
	lastErr                       error
}

func (r *result) add(o outcome, err error) {
	switch {
	case err != nil:
		r.failed++
		r.lastErr = err
	case o == ran:
		r.ran++
	case o == emitted:
		r.emitted++
	default:
		r.skipped++
	}
}

// summary reads like "ran 2, emitted 1, 1 without an action", where missing
// names what a skipped card lacks.
func (r result) summary(missing string) string {
	var parts []string
	if r.ran > 0 {
		parts = append(parts, fmt.Sprintf("ran %d", r.ran))
	}
	if r.emitted > 0 {
		parts = append(parts, fmt.Sprintf("emitted %d", r.emitted))
	}
	if r.skipped > 0 {
		parts = append(parts, fmt.Sprintf("%d without %s", r.skipped, missing))
	}
	if r.failed > 0 {
		parts = append(parts, fmt.Sprintf("%d failed: %v", r.failed, r.lastErr))
	}
	return strings.Join(parts, ", ")
}

// Touch counts as a key that changes nothing: from then on the cursor stays on
// its card when newer ones come in, as after any key. A board calls it for a
// key it takes to show more of that card.
func (m *Model) Touch() { m.store.Touch() }

// CursorID returns the id of the card under the cursor, and false when no
// card is shown. A board reads it to show that card in a text panel.
func (m *Model) CursorID() (string, bool) {
	if m.store.VisibleLen() == 0 {
		return "", false
	}
	return m.store.VisibleCard(m.store.Cursor()).ID, true
}
