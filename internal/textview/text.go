package textview

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"github.com/mad01/box/internal/frame"
	"github.com/mad01/box/internal/protocol"
	"github.com/mad01/box/internal/render"
)

const (
	// maxLines caps the lines one input.TextMsg keeps, so a huge output
	// cannot stall drawing. The footer says when lines were cut.
	maxLines = 5000
	// tabStop is the column count between tab stops, the terminal default.
	tabStop = 8
)

// text is the output of one run, split into lines.
type text struct {
	// lines holds at most maxLines lines, as the run wrote them.
	lines []string
	// spans holds what decode made of each line, or is nil before it.
	spans []protocol.Line
	// cut is set when the run wrote more than maxLines lines.
	cut bool
}

// split breaks s into lines at each "\n", a newline at its end not
// starting a line of its own, and keeps the first maxLines of them. The
// kept lines are copied when the rest is dropped, so the rest is not held.
func split(s string) text {
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return text{}
	}
	lines := strings.SplitN(s, "\n", maxLines+1)
	if len(lines) <= maxLines {
		return text{lines: lines}
	}
	kept := len(s) - len(lines[maxLines]) - len("\n")
	return text{lines: strings.Split(strings.Clone(s[:kept]), "\n"), cut: true}
}

// decode reads each line as protocol.DecodeLine does, which sanitizes it and
// takes a color only by name (docs/adr/0001). A blank line, and one that does not
// decode, keeps a nil Line and shows as the run wrote it. The status counts the
// ones that do not decode, for the footer.
func (t *text) decode() frame.Status {
	var bad frame.Status
	t.spans = make([]protocol.Line, len(t.lines))
	for i, line := range t.lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		l, err := protocol.DecodeLine([]byte(line))
		if err != nil {
			bad.Fail(fmt.Errorf("line %d: %w", i+1, err))
			continue
		}
		t.spans[i] = l
	}
	return bad
}

// layout is the text in screen rows for one width, as one Cells counts it.
type layout struct {
	// rows holds each row, sanitized and at most the width.
	rows []protocol.Line
	// starts holds the first row of each line. Every line takes at least one
	// row, so it rises strictly.
	starts []int
}

// lay wraps each line of t to width cells as c counts them: the spans decode
// gave it, or else the cleaned line, which syntax colors (docs/adr/0001).
func lay(c render.Cells, t text, width int, syntax Syntax) layout {
	l := layout{starts: make([]int, len(t.lines))}
	var part diffPart
	for i, raw := range t.lines {
		var line protocol.Line
		switch {
		case t.spans != nil && t.spans[i] != nil:
			line = t.spans[i]
		case syntax == SyntaxDiff:
			line = protocol.Line{part.next(clean(c, raw))}
		default:
			line = protocol.Line{{Text: clean(c, raw), Color: protocol.ColorDefault}}
		}
		l.starts[i] = len(l.rows)
		l.rows = wrap(c, line, width, l.rows)
	}
	return l
}

// lineAt returns the line that holds row, or 0 when there is none.
func (l layout) lineAt(row int) int {
	i, found := slices.BinarySearch(l.starts, row)
	if found || i == 0 {
		return i
	}
	return i - 1
}

// clean returns line with each control character replaced by a space
// (docs/adr/0001), except a tab, which becomes the spaces up to the next
// tab stop, columns counted in cells as c counts them.
func clean(c render.Cells, line string) string {
	parts := strings.Split(line, "\t")
	if len(parts) == 1 {
		return protocol.Sanitize(line)
	}
	var b strings.Builder
	col := 0
	for i, p := range parts {
		if i > 0 {
			pad := tabStop - col%tabStop
			b.WriteString(strings.Repeat(" ", pad))
			col += pad
		}
		p = protocol.Sanitize(p)
		b.WriteString(p)
		col += c.Width(p)
	}
	return b.String()
}

// wrap appends l, which holds no control characters, to rows as rows at most
// width cells wide, as rowEnd breaks its text. A span the break falls in keeps
// its style on every row. An empty line, or a width below one cell, takes one
// row.
func wrap(c render.Cells, l protocol.Line, width int, rows []protocol.Line) []protocol.Line {
	text := l.Text()
	if text == "" || width < 1 {
		return append(rows, l)
	}
	// l starts at byte start of text. The spans before the row are dropped
	// from it, so a line of many spans costs one pass and not one per row.
	for at, start := 0, 0; at < len(text); {
		for start+len(l[0].Text) <= at {
			start += len(l[0].Text)
			l = l[1:]
		}
		end, next := rowEnd(c, text[at:], width)
		rows = append(rows, render.Slice(l, at-start, at-start+end))
		at += next
	}
	return rows
}

// rowEnd returns the byte where the first row of s ends and the byte the
// next row starts at, for rows at most width cells wide, width at least one.
// The row breaks at the last space after a word that keeps it within width,
// and the spaces there are dropped, so the next row starts on a word. With
// no such space it breaks at width. A grapheme cluster is never split: one
// wider than width takes a row of its own. Spaces at the end of s are
// dropped when they alone do not fit. next is above zero for any s.
func rowEnd(c render.Cells, s string, width int) (end, next int) {
	used := 0
	// gap is the start of the last run of spaces after a word, or -1.
	gap := -1
	for i := 0; i < len(s); {
		size, cells := cluster(c, s[i:])
		if s[i] == ' ' && i > 0 && s[i-1] != ' ' {
			gap = i
		}
		if used+cells > width {
			switch {
			case i == 0:
				return size, size
			case gap > 0:
				return gap, skipSpaces(s, gap)
			}
			return i, i
		}
		used += cells
		i += size
	}
	return len(s), len(s)
}

// skipSpaces returns the first byte at or after i in s that is not a space.
func skipSpaces(s string, i int) int {
	for i < len(s) && s[i] == ' ' {
		i++
	}
	return i
}

// cluster returns the bytes and the cells of the grapheme cluster s starts
// with, s not empty. The cells are what c.Width counts for the cluster, as
// ansi.FirstGraphemeCluster counts them by c's method. An ASCII byte with
// ASCII after it is a cluster of its own, one cell wide, since s holds no
// control characters; that skips segmenting most text.
func cluster(c render.Cells, s string) (size, cells int) {
	if s[0] < utf8.RuneSelf && (len(s) == 1 || s[1] < utf8.RuneSelf) {
		return 1, 1
	}
	g, w := ansi.FirstGraphemeCluster(s, c.Method)
	return max(len(g), 1), w
}

// clampTop returns top kept in the range that shows no blank rows past the
// last of rows while some are off screen: 0 up to rows less page.
func clampTop(top, rows, page int) int { return max(min(top, rows-page), 0) }
