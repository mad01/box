package board

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/mad01/box/internal/boardconfig"
)

const listFeedBoard = `
layout: {columns: [todo, log]}
panels:
  todo: {show: list, input: {run: [true]}}
  log: {show: feed, input: {follow: log.jsonl}}
`

// newEscBoard returns the board of text with a card in its list, the first
// panel, and top above the rest of the file.
func newEscBoard(t *testing.T, top, text string) *Model {
	t.Helper()
	cfg, err := boardconfig.Parse([]byte(top+text), t.TempDir())
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	m := New(cfg, &fakeStarter{})
	m.Update(tea.WindowSizeMsg{Width: 81, Height: 12})
	feed(m, 0, card("a", "fix login"))
	return m
}

func filter(m *Model) { typeText(m, "fix") }

func mark(m *Model) { m.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}) }

func tab(m *Model) { m.Update(keyTab) }

func TestEscQuits(t *testing.T) {
	const on, presses = "esc-quits: true", 4
	cases := []struct {
		name, top, board string
		setup            []func(*Model)
		// quitsOn is the Esc press, from 1, that quits; 0 is none.
		quitsOn int
	}{
		{"list, nothing to clear", on, listFeedBoard, nil, 1},
		{"list, a filter", on, listFeedBoard, []func(*Model){filter}, 2},
		{"list, a mark", on, listFeedBoard, []func(*Model){mark}, 2},
		{"list, a filter and a mark", on, listFeedBoard, []func(*Model){filter, mark}, 3},
		{"feed, nothing to clear", on, listFeedBoard, []func(*Model){tab}, 1},
		{"feed, a filter", on, listFeedBoard, []func(*Model){tab, filter}, 2},
		{"feed, a filter in the list", on, listFeedBoard, []func(*Model){filter, tab}, 1},
		{"text, a filter in the list", on, textBoard, []func(*Model){filter, tab}, 1},
		{"no key, list", "", listFeedBoard, []func(*Model){filter, mark}, 0},
		{"no key, feed", "", listFeedBoard, []func(*Model){tab}, 0},
		{"no key, text", "", textBoard, []func(*Model){tab}, 0},
		{"key set to false", "esc-quits: false", listFeedBoard, nil, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newEscBoard(t, tc.top, tc.board)
			for _, do := range tc.setup {
				do(m)
			}
			for n := 1; n <= presses; n++ {
				_, cmd := m.Update(keyEsc)
				quit := false
				if cmd != nil {
					_, quit = cmd().(tea.QuitMsg)
				}
				if want := n == tc.quitsOn; quit != want {
					t.Fatalf("esc %d quit = %v, want %v", n, quit, want)
				}
				if quit {
					return
				}
			}
		})
	}
}

func TestEscQuitsClearsMarksThenTheFilterFirst(t *testing.T) {
	m := newEscBoard(t, "esc-quits: true", listFeedBoard)
	filter(m)
	mark(m)
	for _, want := range []string{"> fix  1/1  0 marked", ">   1/1  0 marked"} {
		m.Update(keyEsc)
		if got := strings.Join(screen(m), "\n"); !strings.Contains(got, want) {
			t.Errorf("after esc the screen has no %q:\n%s", want, got)
		}
	}
}

func TestTheHintNamesEscOnlyWhenItQuits(t *testing.T) {
	for top, want := range map[string]string{
		"":                "  tab next panel  ctrl+c quit",
		"esc-quits: true": "  tab next panel  esc quit  ctrl+c quit",
	} {
		rows := screen(newEscBoard(t, top, listFeedBoard))
		if got := strings.TrimRight(rows[len(rows)-1], " "); got != want {
			t.Errorf("with %q the last row = %q, want %q", top, got, want)
		}
	}
}
