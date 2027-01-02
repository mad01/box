package listview

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/mad01/box/internal/picture"
	"github.com/mad01/box/internal/pixel"
)

// titleOf returns a title of n characters, with words to break at.
func titleOf(n int) string {
	const words = "fix: close the idle streams of a client before the server ends "
	return strings.Repeat(words, n/len(words)+1)[:n-1] + "x"
}

// edgeModel returns a list with pictures whose cards a and b each have title as
// their last line, below the lines above it. The cursor is on a.
func edgeModel(t *testing.T, pen *picture.Pen, width int, wrap bool, title string, above ...string) *Model {
	t.Helper()
	m := New(Config{WrapLast: wrap, Pictures: true})
	m.Update(tea.WindowSizeMsg{Width: width, Height: 24})
	m.SetPen(pen)
	lines := append(above, title)
	feed(m, cardLine("a", lines...), cardLine("b", lines...))
	return m
}

func penOf(t *testing.T, cell pixel.Cell) *picture.Pen {
	t.Helper()
	pen, err := picture.NewPen(cell, 0, pixel.Dark)
	if err != nil {
		t.Fatal(err)
	}
	return pen
}

// checkRows fails unless each picture on screen has the height of the lines in
// it, and none reaches into the next. View must not panic either.
func checkRows(t *testing.T, m *Model, name string) {
	t.Helper()
	m.View()
	end := 0.0
	for _, p := range m.Pictures() {
		if want := float64(len(p.Lines)) + pictureAbove + pictureBelow; p.Rows != want {
			t.Errorf("%s: picture %s has %d lines in %v rows, want %v", name, p.ID, len(p.Lines), p.Rows, want)
		}
		if p.Top < end {
			t.Errorf("%s: picture %s starts at %v, over the one that ends at %v", name, p.ID, p.Top, end)
		}
		end = p.Top + p.Rows
	}
}

// A picture's text is in a font where bold is wider, so a title can take a second
// row under the cursor only.
func TestRowsFitTheDrawnText(t *testing.T) {
	for _, cell := range []pixel.Cell{{W: 10, H: 22}, {W: 17, H: 36}} {
		pen := penOf(t, cell)
		for _, wrap := range []bool{true, false} {
			for _, above := range [][]string{nil, {"api#7"}, {"api#7", "me"}} {
				differ := 0
				for width := 84; width <= 88; width++ {
					for n := 78; n <= 125; n++ {
						m := edgeModel(t, pen, width, wrap, titleOf(n), above...)
						name := fmt.Sprintf("cell %v, wrap %v, %d lines, %d columns, %d characters",
							cell, wrap, len(above)+1, width, n)
						checkRows(t, m, name)
						got := m.Pictures()
						if len(got[0].Lines) != len(got[1].Lines) {
							differ++
						}
						m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
						checkRows(t, m, name+", cursor on b")
					}
				}
				// Only a card of one line has its last line bold.
				if want := wrap && above == nil; (differ > 0) != want {
					t.Errorf("cell %v, wrap %v, %d lines: %d titles wrap under the cursor only, want some: %v",
						cell, wrap, len(above)+1, differ, want)
				}
			}
		}
	}
}

// A filter mark inside a badge makes it two, each with its own padding. So a title
// can take a second row while the filter matches it, also without the cursor.
func TestRowsFitTheMarkedText(t *testing.T) {
	const badged = `{"type":"card","id":%q,"lines":["api#7",[{"text":%q},{"text":"AT RISK","badge":"fill"}]]}`
	pen := penOf(t, pixel.Cell{W: 10, H: 22})
	differ := 0
	for n := 60; n <= 100; n++ {
		m := New(Config{WrapLast: true, Pictures: true})
		m.Update(tea.WindowSizeMsg{Width: 86, Height: 24})
		m.SetPen(pen)
		title := titleOf(n) + " "
		feed(m, fmt.Sprintf(badged, "a", title), fmt.Sprintf(badged, "b", title))
		before := len(m.Pictures()[1].Lines)
		for _, r := range "risk" {
			m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
			checkRows(t, m, fmt.Sprintf("%d characters, filter %q", n, m.query))
		}
		if len(m.Pictures()[1].Lines) != before {
			differ++
		}
	}
	if differ == 0 {
		t.Error("no title wraps because of the filter, so the test shows nothing")
	}
}

// One grid row can hold a card that wraps only in bold beside one that does not.
func TestGridRowFitsTheDrawnText(t *testing.T) {
	pen := penOf(t, pixel.Cell{W: 10, H: 22})
	for n := 50; n <= 75; n++ {
		m := edgeModel(t, pen, 124, true, titleOf(n))
		for range 2 {
			m.View()
			got := m.Pictures()
			if most := max(len(got[0].Lines), len(got[1].Lines)); got[0].Rows != got[1].Rows ||
				got[0].Rows != float64(most)+pictureAbove+pictureBelow {
				t.Errorf("%d characters: pictures of %v and %v rows for %d lines", n, got[0].Rows, got[1].Rows, most)
			}
			m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
		}
	}
}
