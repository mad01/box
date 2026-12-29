package picture

import (
	"strings"
	"unicode/utf8"

	"github.com/mad01/box/internal/protocol"
)

// Ruler measures text, in pixels or in cells.
type Ruler struct {
	// Room is the width of a row, and Column that of one column of a tab.
	Room, Column float64
	Width        func(protocol.Span) float64
}

// Wrap breaks l at its spaces into rows that fit the ruler. A row after the
// first starts with hang, or at the tab of its first span, and a word wider
// than a row is broken. Every row has a rune at least.
func Wrap(l protocol.Line, hang string, ruler Ruler) []protocol.Line {
	room, measure := ruler.Room, ruler.Width
	var rows []protocol.Line
	var row protocol.Line
	used, empty := 0.0, true
	next := func() {
		rows = append(rows, row)
		row, used, empty = nil, 0, true
		if hang != "" {
			lead := protocol.Span{Text: hang, Color: protocol.ColorDefault}
			row, used = protocol.Line{lead}, measure(lead)
		}
	}
	put := func(s protocol.Span, width float64) {
		used, empty = used+width, false
		if n := len(row); n > 0 && sameStyle(row[n-1], s) {
			row[n-1].Text += s.Text
			return
		}
		row = append(row, s)
	}
	for _, word := range words(l) {
		width := 0.0
		for _, s := range word {
			width += measure(s)
		}
		blank := strings.TrimSpace(word.Text()) == ""
		tab := float64(word[0].Tab) * ruler.Column
		used = max(used, tab)
		if !empty && used+width > room {
			next()
			used = max(used, tab)
			if blank {
				continue // the space a row breaks at goes
			}
		} else if blank && empty && len(rows) > 0 {
			continue
		}
		for _, s := range word {
			if used+measure(s) <= room {
				put(s, measure(s))
				continue
			}
			for _, r := range s.Text {
				one := s
				one.Text = string(r)
				if w := measure(one); !empty && used+w > room {
					next()
					used = max(used, tab)
				}
				put(one, measure(one))
			}
		}
	}
	return append(rows, row)
}

// words splits l into runs of spaces and runs of other text, each with the
// styles it has. A badge is one word.
func words(l protocol.Line) []protocol.Line {
	var out []protocol.Line
	last := false // whether the last run is of spaces
	for _, s := range l {
		if s.Badge != protocol.BadgeNone {
			out, last = append(out, protocol.Line{s}), false
			continue
		}
		for s.Text != "" {
			r, _ := utf8.DecodeRuneInString(s.Text)
			space := r == ' '
			end := strings.IndexFunc(s.Text, func(r rune) bool { return (r == ' ') != space })
			if end < 0 {
				end = len(s.Text)
			}
			part := s
			part.Text, s.Text = s.Text[:end], s.Text[end:]
			if n := len(out); n > 0 && last == space && joins(out[n-1], part) {
				out[n-1] = append(out[n-1], part)
			} else {
				out = append(out, protocol.Line{part})
			}
			last = space
		}
	}
	return out
}

// joins reports whether s goes on with a word: not after a badge, nor when it
// has a place of its own.
func joins(word protocol.Line, s protocol.Span) bool {
	before := word[len(word)-1]
	return before.Badge == protocol.BadgeNone && before.Tab == s.Tab && before.Right == s.Right
}

func sameStyle(a, b protocol.Span) bool {
	a.Text, b.Text = "", ""
	return a == b
}
