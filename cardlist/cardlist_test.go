package cardlist_test

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mad01/box/cardlist"
)

var (
	keyDown  = tea.KeyPressMsg{Code: tea.KeyDown}
	keySpace = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	keyEnter = tea.KeyPressMsg{Code: tea.KeyEnter}
	keyEsc   = tea.KeyPressMsg{Code: tea.KeyEscape}
	keyCtrlC = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
)

func letter(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Text: string(r)} }

// fakeStarter records each argv instead of starting a process.
type fakeStarter struct{ started [][]string }

func (f *fakeStarter) Start(argv []string) error {
	f.started = append(f.started, argv)
	return nil
}

// parentRows is how many rows parent draws above the list.
const parentRows = 8

// parent is a model with parentRows rows of its own and the list below them.
type parent struct{ list *cardlist.Model }

func (p parent) Init() tea.Cmd { return p.list.Init() }

func (p parent) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		msg = tea.WindowSizeMsg{Width: size.Width, Height: size.Height - parentRows}
	}
	_, cmd := p.list.Update(msg)
	return p, cmd
}

func (p parent) View() tea.View {
	return tea.NewView(strings.Repeat("parent\n", parentRows) + p.list.View().Content)
}

// newParent returns a parent of a list with cfg, on a screen of width by height.
func newParent(cfg cardlist.Config, width, height int) parent {
	p := parent{list: cardlist.New(cfg)}
	p.Update(tea.WindowSizeMsg{Width: width, Height: height})
	return p
}

// feed sends lines through Read into p, as a program would.
func feed(p parent, lines ...string) {
	cardlist.Read(strings.NewReader(strings.Join(lines, "\n")), func(msg tea.Msg) { p.Update(msg) })
}

func press(p parent, keys ...tea.KeyPressMsg) {
	for _, k := range keys {
		p.Update(k)
	}
}

// rows returns the drawn rows with escape codes stripped.
func rows(p parent) []string { return strings.Split(ansi.Strip(p.View().Content), "\n") }

// rowOf returns the first row that has text, or -1.
func rowOf(p parent, text string) int {
	return slices.IndexFunc(rows(p), func(row string) bool { return strings.Contains(row, text) })
}

// runCard is a card with a run action on Enter and one on the letter x.
func runCard(id string) string {
	return fmt.Sprintf(`{"type":"card","id":%q,"lines":["card %s"],`+
		`"actions":{"enter":{"run":["open",%q]},"x":{"run":["drop",%q]}}}`, id, id, id, id)
}

func wantCursor(t *testing.T, p parent, want string) {
	t.Helper()
	if id, ok := p.list.CursorID(); !ok || id != want {
		t.Errorf("CursorID() = %q, %t, want %q, true", id, ok, want)
	}
}

func TestListUnderAParent(t *testing.T) {
	const width, height = 50, 20
	starter := &fakeStarter{}
	p := newParent(cardlist.Config{Starter: starter}, width, height)
	if id, ok := p.list.CursorID(); ok {
		t.Errorf("CursorID() of an empty list = %q, true, want false", id)
	}
	feed(p, `{"type":"header","text":"the header"}`, runCard("a"), runCard("b"), runCard("c"))

	drawn := rows(p)
	if len(drawn) != height {
		t.Errorf("drew %d rows, want %d:\n%s", len(drawn), height, strings.Join(drawn, "\n"))
	}
	for i, row := range drawn {
		if w := ansi.StringWidth(row); w > width {
			t.Errorf("row %d is %d cells wide, want at most %d: %q", i, w, width, row)
		}
	}
	if got := rowOf(p, "the header"); got != parentRows {
		t.Errorf("the list's header is on row %d, want %d", got, parentRows)
	}

	wantCursor(t, p, "a")
	press(p, keyDown)
	wantCursor(t, p, "b")

	press(p, keyEnter)
	press(p, keySpace, keyDown, keySpace, letter('x'))
	want := [][]string{{"open", "b"}, {"drop", "b"}, {"drop", "c"}}
	if !slices.EqualFunc(starter.started, want, slices.Equal) {
		t.Errorf("started %q, want %q", starter.started, want)
	}
}

func TestEscClears(t *testing.T) {
	p := newParent(cardlist.Config{}, 50, 20)
	feed(p, runCard("a"), runCard("b"))
	steps := []struct {
		name string
		key  tea.KeyPressMsg
		want bool
	}{
		{"a filter", letter('a'), true},
		{"a mark too", keySpace, true},
		{"the filter left", keyEsc, true},
		{"nothing left", keyEsc, false},
	}
	if p.list.EscClears() {
		t.Error("EscClears() of a new list = true, want false")
	}
	for _, s := range steps {
		press(p, s.key)
		if got := p.list.EscClears(); got != s.want {
			t.Errorf("%s: EscClears() = %t, want %t", s.name, got, s.want)
		}
	}
}

// A parent decides what Ctrl+C does by what it makes of the command.
func TestCtrlCIsTheParentsToTake(t *testing.T) {
	p := newParent(cardlist.Config{}, 50, 20)
	_, cmd := p.Update(keyCtrlC)
	if cmd == nil {
		t.Fatal("ctrl+c returned no command, want tea.Interrupt")
	}
	if msg, ok := cmd().(tea.InterruptMsg); !ok {
		t.Errorf("ctrl+c returned %T, want tea.InterruptMsg", msg)
	}
}

// A card with an action Config has no one for shows why in the footer.
func TestActionWithNoTaker(t *testing.T) {
	tests := []struct{ name, action, want string }{
		{"run", `{"run":["true"]}`, "1 failed: this list starts no commands"},
		{"emit", `{"emit":"pick"}`, "1 failed: this list takes no emit actions"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newParent(cardlist.Config{}, 100, 20)
			feed(p, `{"type":"card","id":"a","lines":["a"],"actions":{"enter":`+tt.action+`}}`)
			press(p, keyEnter)
			if rowOf(p, tt.want) < 0 {
				t.Errorf("no row has %q:\n%s", tt.want, strings.Join(rows(p), "\n"))
			}
		})
	}
}

// Card text stays clean on this way in too (docs/adr/0001).
func TestReadCleansCardText(t *testing.T) {
	p := newParent(cardlist.Config{}, 50, 20)
	feed(p, `{"type":"card","id":"a","lines":["one\u001b[31mtwo"]}`)
	if content := p.View().Content; !strings.Contains(content, "one [31mtwo") {
		t.Errorf("the escape character is not a space: %q", content)
	}
}

func TestReadGoesOnAfterABadLine(t *testing.T) {
	p := newParent(cardlist.Config{}, 100, 20)
	feed(p, `not json`, runCard("a"))
	wantCursor(t, p, "a")
	if rowOf(p, "line 1: protocol: bad JSON") < 0 {
		t.Errorf("the footer does not show the bad line:\n%s", strings.Join(rows(p), "\n"))
	}
}

// Each option reaches the list: the rows of two cards a and b, with a filter
// both match, tell it from the default.
func TestConfig(t *testing.T) {
	const wide = "one two three four five six seven eight"
	tests := []struct {
		name string
		cfg  cardlist.Config
		// first and second are on rows apart rows from each other.
		first, second string
		apart         int
	}{
		{"default", cardlist.Config{}, "card a", "card b", 2},
		{"space", cardlist.Config{Style: cardlist.CardSpace}, "card a", "card b", 3},
		{"line", cardlist.Config{Style: cardlist.CardLine}, "card a", "───", 2},
		{"box", cardlist.Config{Style: cardlist.CardBox}, "╭", "card a", 1},
		{"newest top", cardlist.Config{Newest: cardlist.NewestTop}, "card b", "card a", 2},
		{"wrap last", cardlist.Config{WrapLast: true}, "card a", "card b", 3},
		{"rank", cardlist.Config{Rank: true}, "card b", "card a", 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newParent(tt.cfg, 30, 30)
			feed(p,
				`{"type":"card","id":"a","lines":["card a","`+wide+`"],"match":"z-o-o"}`,
				`{"type":"card","id":"b","lines":["card b","short"],"match":"zoo"}`)
			press(p, letter('z'), letter('o'), letter('o'))
			first, second := rowOf(p, tt.first), rowOf(p, tt.second)
			if first < 0 || second-first != tt.apart {
				t.Errorf("%q is on row %d and %q on row %d, want them %d apart:\n%s",
					tt.first, first, tt.second, second, tt.apart, strings.Join(rows(p), "\n"))
			}
		})
	}
}

func TestProcessStarterReportsAMissingProgram(t *testing.T) {
	var starter cardlist.Starter = cardlist.ProcessStarter{}
	if err := starter.Start([]string{"/no/such/program"}); err == nil {
		t.Error("Start of a missing program returned nil, want an error")
	}
}

// An id reaches a program as the producer sent it, since commands take it, so the
// program cleans it before it draws it.
func TestAProgramDrawsAnID(t *testing.T) {
	const id = "a\x1b_Ga=d,d=A,q=2\x1b\\\n\u009b2Jb"
	s := newScreen()
	s.Update(tea.WindowSizeMsg{Width: 60, Height: 20})
	before := strings.Count(s.View().Content, "\n")
	line := fmt.Sprintf(`{"type":"card","id":%s,"lines":["x"],"actions":{"enter":{"emit":"go"}}}`,
		strconv.QuoteToASCII(id))
	line = strings.ReplaceAll(line, `\x1b`, `\u001b`)
	cardlist.Read(strings.NewReader(line), func(msg tea.Msg) { s.Update(msg) })

	if got, _ := s.list.CursorID(); got != id {
		t.Errorf("CursorID() = %q, want %q", got, id)
	}
	s.Update(keyEnter)
	if want := []string{"go " + id}; !slices.Equal(s.picked, want) {
		t.Errorf("picked %q, want %q", s.picked, want)
	}
	drawn := s.View().Content
	for _, bad := range []string{"\x1b_G", "\x1b\\", "\u009b"} {
		if strings.Contains(drawn, bad) {
			t.Errorf("the view has %q of the id", bad)
		}
	}
	if got := strings.Count(drawn, "\n"); got != before {
		t.Errorf("the view has %d line breaks with the card, want %d", got, before)
	}
}

// Bold text is wider in a picture, so a title that nearly fills its card takes a
// second row under the cursor only.
func TestATitleAtTheEdgeUnderTheCursor(t *testing.T) {
	const words = "fix: close the idle streams of a client before the server ends, then go on and on"
	title := strings.Repeat(words, 2)
	for _, cell := range [][2]int{{10, 22}, {17, 36}} {
		pen := cardlist.PenForTest(cell[0], cell[1])
		for n := 80; n <= 130; n++ {
			p := newParent(cardlist.Config{WrapLast: true, Pictures: true}, 86, 30)
			p.list.SetPen(pen)
			feed(p, fmt.Sprintf(`{"type":"card","id":"a","lines":[%q]}`, title[:n]),
				`{"type":"card","id":"b","lines":["the card below"]}`)
			top := rowOf(p, "the card below")
			press(p, keyDown)
			if moved := top - rowOf(p, "the card below"); moved < 0 || moved > 1 {
				t.Errorf("cell %v, %d characters: the card below moved up by %d rows", cell, n, moved)
			}
		}
	}
}
