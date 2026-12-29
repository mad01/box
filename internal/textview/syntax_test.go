package textview

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mad01/box/internal/frame"
	"github.com/mad01/box/internal/input"
	"github.com/mad01/box/internal/protocol"
	"github.com/mad01/box/internal/render"
)

// newDiffModel is newModel for a panel that shows a diff.
func newDiffModel(width, rows int) *Model {
	m := New(Config{Syntax: SyntaxDiff})
	m.Update(tea.WindowSizeMsg{Width: width, Height: rows + topRow})
	return m
}

// drawn returns the rows of m's body as they go to the terminal, colors
// included, without the frame indent.
func drawn(m *Model) []string {
	rows := strings.Split(m.View().Content, "\n")
	rows = rows[m.topRows() : len(rows)-1]
	for i, r := range rows {
		rows[i] = strings.TrimPrefix(r, frame.Indent)
	}
	return rows
}

func assertDrawn(t *testing.T, m *Model, want ...string) {
	t.Helper()
	if got := drawn(m); !slices.Equal(got, want) {
		t.Errorf("body = %q, want %q", got, want)
	}
}

func header(s string) string  { return render.Paint(s, protocol.ColorDefault, true) }
func hunk(s string) string    { return render.Paint(s, protocol.ColorCyan, false) }
func added(s string) string   { return render.Paint(s, protocol.ColorGreen, false) }
func removed(s string) string { return render.Paint(s, protocol.ColorRed, false) }

func TestSyntaxNames(t *testing.T) {
	for _, s := range []Syntax{SyntaxNone, SyntaxDiff, SyntaxSpans} {
		var got Syntax
		if err := got.UnmarshalText([]byte(s.String())); err != nil || got != s {
			t.Errorf("UnmarshalText(%q) = %d, %v; want %d", s, got, err, s)
		}
	}
	if err := new(Syntax).UnmarshalText([]byte("go")); err == nil {
		t.Error("UnmarshalText(go) = nil, want an error")
	}
}

func TestDiffColors(t *testing.T) {
	// row is a line of a diff and what the panel draws for it.
	type row struct{ line, want string }
	plain := func(s string) string { return s }
	r := func(line string, tone func(string) string) row { return row{line, tone(line)} }
	for _, tc := range []struct {
		name string
		rows []row
	}{
		{"git diff of two files", []row{
			r("diff --git a/a.go b/a.go", header),
			r("index 1111111..2222222 100644", header),
			r("--- a/a.go", header),
			r("+++ b/a.go", header),
			r("@@ -1,3 +1,3 @@ func a() {", hunk),
			r(" context", plain),
			r("-old", removed),
			r("+new", added),
			r("\\ No newline at end of file", plain),
			r("diff --git a/b.go b/c.go", header),
			r("similarity index 90%", header),
			r("rename from b.go", header),
			r("--- a/b.go", header),
			r("+++ b/c.go", header),
			r("@@ -1 +1 @@", hunk),
			r("+", added),
			r("-", removed),
		}},
		{"a changed line that looks like a header", []row{
			r("diff --git a/a.sql b/a.sql", header),
			r("--- a/a.sql", header),
			r("+++ b/a.sql", header),
			r("@@ -1,2 +1,2 @@", hunk),
			r("--- drop the table", removed),
			r("+++ b/other.sql", added),
			r(" diff --git a/x b/x", plain),
			r(" @@ -1 +1 @@", plain),
		}},
		{"diff -u with a message before it", []row{
			r("fix the login", plain),
			r("", plain),
			r("--- a.txt", header),
			r("+++ b.txt", header),
			r("@@ -1 +1 @@", hunk),
			r("-old", removed),
			r("+new", added),
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lines, want := make([]string, len(tc.rows)), make([]string, len(tc.rows))
			for i, r := range tc.rows {
				lines[i], want[i] = r.line, r.want
			}
			m := newDiffModel(60, len(tc.rows)+1)
			show(m, strings.Join(lines, "\n"))
			assertDrawn(t, m, want...)
		})
	}
}

func TestAWrappedDiffLineKeepsItsColor(t *testing.T) {
	m := newDiffModel(14, 7) // 12 cells of text after the indent
	show(m, "@@ -1 +1 @@\n+the quick brown fox jumps\n plain and longer")
	assertDrawn(t, m,
		hunk("@@ -1 +1 @@"),
		added("+the quick"), added("brown fox"), added("jumps"),
		" plain and", "longer")

	// The color stays when the line's first row is off screen.
	m.Update(tea.WindowSizeMsg{Width: 14, Height: 3 + topRow})
	press(m, keyDown, keyDown)
	assertDrawn(t, m, added("brown fox"), added("jumps"))
}

// TestADiffCannotSendEscapes also checks that a line is colored by its own
// first character, not by one an escape sequence hides.
func TestADiffCannotSendEscapes(t *testing.T) {
	m := newDiffModel(60, 6)
	show(m, strings.Join([]string{
		"@@ -1 +1 @@ \x1b[2J",
		"+\x1b[31mred\x1b[0m \x1b]8;;http://x\x07link\u009b1m",
		"\x1b[32m+not added",
	}, "\n"))
	assertDrawn(t, m,
		hunk("@@ -1 +1 @@  [2J"),
		added("+ [31mred [0m  ]8;;http://x link 1m"),
		" [32m+not added",
		"", "")
}

func TestWithoutSyntaxADiffIsPlain(t *testing.T) {
	m := newModel(60, 6)
	lines := []string{"diff --git a/a b/a", "@@ -1 +1 @@", "-old", "+new", ""}
	show(m, strings.Join(lines, "\n"))
	assertDrawn(t, m, lines...)
}

// TestDiffColorsTakeNoCells checks that the colors change neither the text nor
// the size of the screen.
func TestDiffColorsTakeNoCells(t *testing.T) {
	text := "diff --git a/" + family + " b/x\n@@ -1 +1 @@\n+\tfix " + family + " login\n-" +
		strings.Repeat("日本", 10) + "\n\n+" + strings.Repeat("word ", 30)
	for _, report := range reports {
		for width := range 24 {
			for height := range 8 {
				var screens [2]string
				for i, syntax := range []Syntax{SyntaxNone, SyntaxDiff} {
					m := New(Config{Syntax: syntax})
					m.Update(report)
					m.Update(input.TextMsg{Text: text, Err: errors.New("exit status 1")})
					m.Update(tea.WindowSizeMsg{Width: width, Height: height})
					press(m, keyDown, keyDown)
					screens[i] = ansi.Strip(m.View().Content)
					if width > 0 && height > 0 {
						name := fmt.Sprintf(
							"%s method %d %dx%d",
							syntax,
							m.cells.Method,
							width,
							height,
						)
						assertContract(t, m, name, width, height)
					}
				}
				if screens[0] != screens[1] {
					t.Errorf("%dx%d: a diff shows %q, want %q", width, height,
						strings.Split(screens[1], "\n"), strings.Split(screens[0], "\n"))
				}
			}
		}
	}
}
