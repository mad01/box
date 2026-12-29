package picture

import (
	"testing"

	"github.com/mad01/box/internal/protocol"
)

func wrapped(l protocol.Line, hang string, room float64) []string {
	var got []string
	for _, row := range Wrap(l, hang, Ruler{
		Room: room, Column: 1,
		Width: func(s protocol.Span) float64 { return float64(len(s.Text)) },
	}) {
		got = append(got, row.Text())
	}
	return got
}

func TestWrap(t *testing.T) {
	badge := protocol.Span{Text: "HIGH RISK", Badge: protocol.BadgeFill}
	for name, c := range map[string]struct {
		line protocol.Line
		hang string
		room float64
		want []string
	}{
		"at a space":               {protocol.Line{{Text: "one two three"}}, "", 8, []string{"one two", "three"}},
		"with a hang":              {protocol.Line{{Text: "- one two"}}, "  ", 6, []string{"- one", "  two"}},
		"a word too long":          {protocol.Line{{Text: "abcdef"}}, "", 4, []string{"abcd", "ef"}},
		"a tab narrows the row":    {protocol.Line{{Text: "1"}, {Text: "one two", Tab: 4}}, "", 8, []string{"1one", "two"}},
		"a badge stays in a piece": {protocol.Line{{Text: "a "}, badge, {Text: " why"}}, "", 10, []string{"a", "HIGH RISK", "why"}},
	} {
		got := wrapped(c.line, c.hang, c.room)
		if len(got) != len(c.want) {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
			continue
		}
		for i := range got {
			if trimmed := trimRight(got[i]); trimmed != c.want[i] {
				t.Errorf("%s: row %d is %q, want %q", name, i, trimmed, c.want[i])
			}
		}
	}
}

func trimRight(s string) string {
	for len(s) > 0 && s[len(s)-1] == ' ' {
		s = s[:len(s)-1]
	}
	return s
}
