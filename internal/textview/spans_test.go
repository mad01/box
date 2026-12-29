package textview

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mad01/box/internal/input"
	"github.com/mad01/box/internal/protocol"
	"github.com/mad01/box/internal/render"
)

// newSpansModel is newModel for a panel whose command prints lines of spans.
func newSpansModel(width, rows int) *Model {
	m := New(Config{Syntax: SyntaxSpans})
	m.Update(tea.WindowSizeMsg{Width: width, Height: rows + topRow})
	return m
}

func showLines(m *Model, lines ...string) { show(m, strings.Join(lines, "\n")) }

func cyan(s string) string    { return render.Paint(s, protocol.ColorCyan, false) }
func dim(s string) string     { return render.Paint(s, protocol.ColorDim, false) }
func redBold(s string) string { return render.Paint(s, protocol.ColorRed, true) }

func TestSpansDrawInTheirColors(t *testing.T) {
	m := newSpansModel(60, 8)
	showLines(m,
		`[{"text":"✖ RISK HIGH","color":"red","bold":true}]`,
		`"drops the retry"`,
		``,
		`[{"text":"by","color":"dim"},{"text":" alice "},{"text":"passed","color":"cyan"}]`,
		`""`,
		`[]`,
	)
	assertDrawn(t, m,
		redBold("✖ RISK HIGH"),
		"drops the retry",
		"",
		dim("by")+" alice "+cyan("passed"),
		"", "", "")
	assertFooter(t, m, "1-6/6")
	for _, code := range []string{"\x1b[1;31m", "\x1b[2m", "\x1b[36m"} {
		if got := m.View().Content; !strings.Contains(got, code) {
			t.Errorf("screen = %q, want the color code %q in it", got, code)
		}
	}
}

func TestAWrappedSpanKeepsItsColorOnEveryRow(t *testing.T) {
	m := newSpansModel(14, 6) // 12 cells of text after the indent
	showLines(
		m,
		`[{"text":"- "},{"text":"the quick brown fox jumps over","color":"red","bold":true},{"text":" it","color":"cyan"}]`,
	)
	assertDrawn(t, m,
		"- "+redBold("the quick"), redBold("brown fox"), redBold("jumps over"), cyan("it"), "")
	assertFooter(t, m, "1-4/4")

	// The color stays when the span's first row is off screen.
	m.Update(tea.WindowSizeMsg{Width: 14, Height: 3 + topRow})
	press(m, keyDown)
	assertDrawn(t, m, redBold("brown fox"), redBold("jumps over"))
}

func TestASpanCannotSendEscapes(t *testing.T) {
	m := newSpansModel(60, 4)
	showLines(m,
		`[{"text":"\u001b[31mred\u001b[0m\u009b1m","color":"cyan"}]`,
		// JSON allows no control character in a string, so this one is no line.
		"[{\"text\":\"\x1b[31mred\"}]",
	)
	assertDrawn(t, m, cyan(" [31mred [0m 1m"), `[{"text":" [31mred"}]`, "")
}

func TestALineThatIsNoLineOfSpansShowsAsText(t *testing.T) {
	m := newSpansModel(120, 6)
	pink := `[{"text":"x","color":"pink"}]`
	showLines(m, `"good"`, "plain\ttext", pink, `[{"text":"after","color":"cyan"}]`)
	assertDrawn(t, m, "good", "plain   text", pink, cyan("after"), "")
	assertFooter(t, m,
		`1-4/4  2 errors  line 3: protocol: invalid message: span 1: unknown color "pink"`)

	m.Load()
	assertFooter(t, m, "")
	showLines(m, `"good"`)
	assertFooter(t, m, "1-1/1")
}

func TestARunErrorComesBeforeTheLineErrors(t *testing.T) {
	m := newSpansModel(120, 3)
	m.Update(input.TextMsg{Text: "{}", Err: errors.New("exit status 1")})
	assertBody(t, m, "{}", "")
	if got := footer(m); !strings.HasPrefix(
		got,
		"  1-1/1  exit status 1  1 error  line 1: protocol: bad JSON: ",
	) {
		t.Errorf("footer = %q, want the run's error, then the line's", got)
	}
}

func TestASpanLinkStaysOnEveryRow(t *testing.T) {
	m := newSpansModel(12, 3)
	showLines(m, `[{"text":"acme/api pull","link":"https://example.com/1"}]`)
	if got := strings.Count(m.View().Content, "https://example.com/1"); got != 2 {
		t.Errorf("the link is on %d rows, want 2 in %q", got, m.View().Content)
	}
}

// TestSpansWrapAsPlainTextDoes checks that spans change neither the text nor
// the size of the screen, wherever they start and end.
func TestSpansWrapAsPlainTextDoes(t *testing.T) {
	lines := []string{
		"fix " + family + " login, and the retry of it",
		strings.Repeat("日本", 10), "", "    deep  gap   ", strings.Repeat("word ", 30),
	}
	spans := make([]string, len(lines))
	for i, l := range lines {
		// A span ends after each "o", in words and at their ends.
		var parts []string
		for j, part := range strings.SplitAfter(l, "o") {
			parts = append(parts, fmt.Sprintf(`{"text":%q,"color":%q}`, part,
				[]string{"red", "dim", "default"}[j%3]))
		}
		spans[i] = "[" + strings.Join(parts, ",") + "]"
	}
	for _, report := range reports {
		for width := 1; width < 40; width++ {
			var screens [2][]string
			for i, text := range [][]string{lines, spans} {
				m := New(Config{Syntax: []Syntax{SyntaxNone, SyntaxSpans}[i]})
				m.Update(report)
				showLines(m, text...)
				m.Update(tea.WindowSizeMsg{Width: width, Height: 9})
				press(m, keyDown, keyDown)
				screens[i] = strings.Split(ansi.Strip(m.View().Content), "\n")
				assertContract(t, m, fmt.Sprintf("%s method %d width %d", m.syntax,
					m.cells.Method, width), width, 9)
			}
			if !slices.Equal(screens[0], screens[1]) {
				t.Errorf("width %d: spans show %q, want %q", width, screens[1], screens[0])
			}
		}
	}
}
