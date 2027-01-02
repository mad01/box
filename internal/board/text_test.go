package board

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/mad01/box/internal/boardconfig"
	"github.com/mad01/box/internal/input"
	"github.com/mad01/box/internal/protocol"
	"github.com/mad01/box/internal/render"
)

// viewsBoard is a board of a list and a text panel with two views of its
// cursor card.
const viewsBoard = `
layout: {columns: [todo, detail]}
panels:
  todo: {show: list, style: {newest: top}, input: {run: [true]}}
  detail:
    title: PR
    show: text
    input: {cursor: todo}
    views:
      - {title: SUMMARY, run: [sum.sh, "{id}"]}
      - {title: DIFF, key: d, run: [diff.sh, "{id}"], style: {syntax: diff}}
`

// newViewsBoard returns the board of text, a viewsBoard or one made from it,
// with the cards a and b and the cursor on b, the newest.
func newViewsBoard(t *testing.T, text string) (*Model, *fakeStarter) {
	t.Helper()
	cfg, err := boardconfig.Parse([]byte(text), t.TempDir())
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	starter := &fakeStarter{}
	m := New(cfg, starter)
	m.Update(tea.WindowSizeMsg{Width: 121, Height: 12})
	feed(m, 0, card("a", "alpha"), card("b", "beta"))
	starter.previews, starter.commands = nil, nil
	return m, starter
}

// flip presses Ctrl and the letter key.
func flip(m *Model, key string) {
	m.Update(tea.KeyPressMsg{Code: rune(key[0]), Mod: tea.ModCtrl})
}

// answer sends the output of the run the board asked for last.
func answer(m *Model, starter *fakeStarter, text string, err error) {
	m.Update(input.PanelMsg{Panel: 1, Msg: input.TextMsg{Text: text, Err: err, Run: starter.runs}})
}

// assertShows checks that the screen has every text in want, and none that
// starts with "no: ".
func assertShows(t *testing.T, m *Model, want ...string) {
	t.Helper()
	got := strings.Join(screen(m), "\n")
	for _, w := range want {
		text, not := strings.CutPrefix(w, "no: ")
		if strings.Contains(got, text) == not {
			t.Errorf("want %q on the screen:\n%s", w, got)
		}
	}
}

func assertCommands(t *testing.T, starter *fakeStarter, want ...string) {
	t.Helper()
	if !slices.Equal(starter.commands, want) {
		t.Errorf("commands = %q, want %q", starter.commands, want)
	}
}

func TestAKeyFlipsToItsViewAndBack(t *testing.T) {
	m, starter := newViewsBoard(t, viewsBoard)
	assertShows(t, m, "PR: SUMMARY", "loading", "  ctrl+d DIFF  tab next panel")
	answer(m, starter, "the summary", nil)

	flip(m, "d")
	assertCommands(t, starter, "diff.sh")
	assertShows(t, m, "PR: DIFF", "loading", "no: the summary", "  ctrl+d SUMMARY  tab next panel")
	answer(m, starter, "@@ -1 +1 @@\n+new", nil)
	if want := render.Paint("+new", protocol.ColorGreen, false); !strings.Contains(
		m.View().Content, want) {
		t.Errorf("screen = %q, want %q in it", m.View().Content, want)
	}

	// Both texts are of this card, so no command runs again.
	flip(m, "d")
	assertShows(t, m, "PR: SUMMARY", "the summary", "no: +new", "no: loading")
	flip(m, "d")
	assertShows(t, m, "PR: DIFF", "+new", "no: the summary")
	assertCommands(t, starter, "diff.sh")
}

func TestAViewDrawsItsSpansInColorAfterAFlipToo(t *testing.T) {
	m, starter := newViewsBoard(t, strings.Replace(viewsBoard,
		`run: [sum.sh, "{id}"]`, `run: [sum.sh, "{id}"], style: {syntax: spans}`, 1))
	answer(m, starter, `[{"text":"RISK","color":"red","bold":true},{"text":" of it"}]`, nil)
	want := render.Paint("RISK", protocol.ColorRed, true) + " of it"
	for _, when := range []string{"at the start", "after a flip to DIFF and back"} {
		if got := m.View().Content; !strings.Contains(got, want) {
			t.Errorf("%s: screen = %q, want %q in it", when, got, want)
		}
		flip(m, "d")
		flip(m, "d")
	}
}

func TestTheListFiltersOnTheLetterOfAView(t *testing.T) {
	m, starter := newViewsBoard(t, viewsBoard)
	typeText(m, "website")
	assertShows(t, m, "> website ", "PR: SUMMARY")
	assertCommands(t, starter)
}

func TestCtrlAndTheLetterFlipsFromBothPanels(t *testing.T) {
	m, _ := newViewsBoard(t, viewsBoard)
	typeText(m, "bet")
	mark(m)
	flip(m, "d")
	assertShows(t, m, "> bet ", "1 marked", "PR: DIFF", "  ctrl+d SUMMARY  tab")
	flip(m, "x") // no view has it
	assertShows(t, m, "> bet ", "1 marked", "PR: DIFF")

	tab(m)
	flip(m, "d")
	assertShows(t, m, "> bet ", "1 marked", "PR: SUMMARY")
}

func TestTheLetterAloneFlipsOnTheTextPanel(t *testing.T) {
	m, _ := newViewsBoard(t, viewsBoard)
	typeText(m, "bet")
	tab(m)
	assertShows(t, m, "  d DIFF  tab", "no: ctrl+d")
	typeText(m, "d")
	assertShows(t, m, "> bet ", "PR: DIFF", "  d SUMMARY  tab")
	typeText(m, "d")
	assertShows(t, m, "> bet ", "PR: SUMMARY")
}

func TestAMarkedCardKeepsTheLetterOfAView(t *testing.T) {
	m, starter := newViewsBoard(t, viewsBoard)
	feed(m, 0, `{"type":"card","id":"c","lines":["gamma"],"actions":{`+
		`"d":{"run":["drop","c"],"label":"drop"}}}`)
	mark(m)
	assertShows(t, m, "1 marked", "d drop")
	flip(m, "d")
	assertShows(t, m, "PR: DIFF", "1 marked")
	if len(starter.started) != 0 {
		t.Errorf("started %q on the flip, want nothing", starter.started)
	}
	typeText(m, "d")
	assertShows(t, m, "PR: DIFF")
	if len(starter.started) != 1 {
		t.Errorf("started %q, want the drop action of the card", starter.started)
	}
}

func TestAFlipKeepsTheCursorOnItsCard(t *testing.T) {
	for name, press := range map[string]func(*Model){
		"from the list":       func(m *Model) { flip(m, "d") },
		"from the text panel": func(m *Model) { tab(m); typeText(m, "d") },
	} {
		t.Run(name, func(t *testing.T) {
			m, starter := newViewsBoard(t, viewsBoard)
			press(m)
			starter.previews = nil
			feed(m, 0, card("c", "gamma"))
			if len(starter.previews) != 0 {
				t.Errorf("previews = %q after a new card, want the panel to stay on the card",
					starter.previews)
			}
		})
	}
}

func TestAViewThatDidNotFinishRunsAgain(t *testing.T) {
	m, starter := newViewsBoard(t, viewsBoard)
	// The summary is stopped by the flip, and the diff fails.
	flip(m, "d")
	answer(m, starter, "half", errors.New("exit status 1"))
	assertShows(t, m, "half", "exit status 1")
	flip(m, "d")
	assertShows(t, m, "loading", "no: half", "no: exit status 1")
	answer(m, starter, "the summary", nil)
	flip(m, "d")
	assertShows(t, m, "loading", "no: half")
	assertCommands(t, starter, "diff.sh", "sum.sh", "diff.sh")
}

func TestAFlipToAFinishedViewStopsTheRun(t *testing.T) {
	m, starter := newViewsBoard(t, viewsBoard)
	answer(m, starter, "the summary", nil)
	flip(m, "d")
	late := starter.runs
	flip(m, "d")
	if want := []string{"1:b", "1:stop"}; !slices.Equal(starter.previews, want) {
		t.Errorf("previews = %q, want %q", starter.previews, want)
	}
	m.Update(input.PanelMsg{Panel: 1, Msg: input.TextMsg{Text: "a late diff", Run: late}})
	assertShows(t, m, "the summary", "no: a late diff")
}

func TestACursorMoveRunsTheViewOnScreenOnly(t *testing.T) {
	m, starter := newViewsBoard(t, viewsBoard)
	answer(m, starter, "summary of b", nil)
	flip(m, "d")
	answer(m, starter, "diff of b", nil)
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	assertShows(t, m, "PR: DIFF", "loading", "no: diff of b")
	assertCommands(t, starter, "diff.sh", "diff.sh")
	answer(m, starter, "diff of a", nil)

	// The summary on file is of the other card.
	flip(m, "d")
	assertShows(t, m, "PR: SUMMARY", "loading", "no: summary of b")
	assertCommands(t, starter, "diff.sh", "diff.sh", "sum.sh")
}

// TestALoadingTextPanel checks a panel with one input: what it shows from the
// cursor move to the output, and that the output of the card before is dropped.
func TestALoadingTextPanel(t *testing.T) {
	m, starter := newTextBoard(t)
	feed(m, 0, card("a", "alpha"), card("b", "beta"))
	first := starter.runs
	answer(m, starter, "text of a", nil)
	assertShows(t, m, "text of a", "no: loading")

	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	assertShows(t, m, "loading", "no: text of a")
	if want := render.Paint("loading", protocol.ColorDim, false); !strings.Contains(
		m.View().Content, want) {
		t.Errorf("screen = %q, want a dim loading", m.View().Content)
	}
	m.Update(input.PanelMsg{Panel: 1, Msg: input.TextMsg{Text: "text of a", Run: first}})
	assertShows(t, m, "loading", "no: text of a")
	answer(m, starter, "text of b", nil)
	assertShows(t, m, "text of b", "no: loading")
}

func TestNoViewHasTextWithoutACard(t *testing.T) {
	m, starter := newViewsBoard(t, viewsBoard)
	answer(m, starter, "the summary", nil)
	typeText(m, "zzz")
	assertShows(t, m, "no output", "no: the summary")
	flip(m, "d")
	assertShows(t, m, "PR: DIFF", "no output")
	flip(m, "d")
	assertShows(t, m, "PR: SUMMARY", "no output", "no: the summary")
	assertCommands(t, starter)
}

func TestASizeReachesTheViewOffScreen(t *testing.T) {
	m, starter := newViewsBoard(t, viewsBoard)
	answer(m, starter, strings.Repeat("word ", 30), nil)
	flip(m, "d")
	m.Update(tea.WindowSizeMsg{Width: 61, Height: 12})
	flip(m, "d")
	assertShows(t, m, "word word word word word  │", "1-6/6")
}

func TestThreeViewsAndNoPanelTitle(t *testing.T) {
	text := strings.Replace(viewsBoard, "    title: PR\n", "", 1)
	text = strings.Replace(text, "title: SUMMARY", "title: SUMMARY, key: s", 1) +
		"      - {title: CHECKS, key: k, run: [checks.sh]}\n"
	m, _ := newViewsBoard(t, text)
	for _, step := range []struct{ key, title, hint string }{
		{"s", "─ SUMMARY ─", "  ctrl+d DIFF  ctrl+k CHECKS  tab"}, // already on screen
		{"k", "─ CHECKS ─", "  ctrl+s SUMMARY  ctrl+d DIFF  ctrl+k SUMMARY  tab"},
		{"d", "─ DIFF ─", "  ctrl+s SUMMARY  ctrl+d SUMMARY  ctrl+k CHECKS  tab"},
		{"s", "─ SUMMARY ─", "  ctrl+d DIFF  ctrl+k CHECKS  tab"},
	} {
		flip(m, step.key)
		assertShows(t, m, step.title, step.hint)
	}
}
