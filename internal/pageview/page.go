// Package pageview is the Bubble Tea model of a page to read: lines of text
// and boxes of text, which scroll as one, over a row of keys. It wraps the
// text itself, since a picture holds more of it in a row than cells do.
package pageview

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/mad01/box/internal/protocol"
)

// Part is a piece of a page.
type Part struct {
	// Lines are lines of text, each wrapped to the width there is.
	Lines []protocol.Line
	// Edge is the color of the edge of the box around the lines.
	Edge protocol.HexColor
	// Box says that the lines are in a box, which has no edge without Edge.
	Box bool
	// Share is the part of the width a box takes, above 0 and at most 1. One
	// that has room beside the box before it goes there.
	Share float64
}

// maxPartLine is the longest line of a page file, in bytes.
const maxPartLine = 1 << 20

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Read reads a page: JSON Lines with one Part each, {"lines": ["TEXT"],
// "box": true, "edge": "#rrggbb", "share": 0.5}. A line is a string, which may
// hold the escape sequences that color it, or an array of spans as a card has.
func Read(r io.Reader) ([]Part, error) {
	var parts []Part
	in := bufio.NewScanner(r)
	in.Buffer(nil, maxPartLine)
	for n := 1; in.Scan(); n++ {
		var wire struct {
			Lines []json.RawMessage `json:"lines"`
			Box   bool              `json:"box"`
			Edge  string            `json:"edge"`
			Share *float64          `json:"share"`
		}
		if err := json.Unmarshal(in.Bytes(), &wire); err != nil {
			return nil, fmt.Errorf("page line %d: %w", n, err)
		}
		part := Part{Edge: protocol.HexColor(wire.Edge), Box: wire.Box || wire.Edge != "", Share: 1}
		if wire.Edge != "" && !hexColor.MatchString(wire.Edge) {
			return nil, fmt.Errorf("page line %d: edge %q, want #rrggbb", n, wire.Edge)
		}
		if wire.Share != nil {
			part.Share = *wire.Share
		}
		if part.Share <= 0 || part.Share > 1 {
			return nil, fmt.Errorf(
				"page line %d: share %v, want above 0 and at most 1",
				n,
				part.Share,
			)
		}
		for _, l := range wire.Lines {
			line, err := readLine(l)
			if err != nil {
				return nil, fmt.Errorf("page line %d: %w", n, err)
			}
			part.Lines = append(part.Lines, line)
		}
		parts = append(parts, part)
	}
	if err := in.Err(); err != nil {
		return nil, fmt.Errorf("read the page: %w", err)
	}
	return parts, nil
}

// readLine reads a line of a part.
func readLine(raw json.RawMessage) (protocol.Line, error) {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return parseLine(text), nil
	}
	return protocol.DecodeLine(raw)
}

// sgr is a color or style sequence.
var sgr = regexp.MustCompile("\x1b\\[([0-9;]*)m")

var sgrColors = map[string]protocol.Color{
	"2": protocol.ColorDim, "31": protocol.ColorRed, "32": protocol.ColorGreen,
	"33": protocol.ColorYellow, "34": protocol.ColorBlue, "35": protocol.ColorMagenta,
	"36": protocol.ColorCyan, "37": protocol.ColorWhite, "39": protocol.ColorDefault,
}

// parseLine turns text with color sequences into spans. It knows the colors of
// the protocol, bold and the reset, and drops every other sequence.
func parseLine(text string) protocol.Line {
	line := protocol.Line{}
	style := protocol.Span{Color: protocol.ColorDefault}
	add := func(s string) {
		if s = protocol.Sanitize(ansi.Strip(s)); s != "" {
			span := style
			span.Text = s
			line = append(line, span)
		}
	}
	for {
		at := sgr.FindStringSubmatchIndex(text)
		if at == nil {
			add(text)
			return line
		}
		add(text[:at[0]])
		for _, code := range strings.Split(text[at[2]:at[3]], ";") {
			switch color, ok := sgrColors[code]; {
			case ok:
				style.Color = color
			case code == "" || code == "0":
				style = protocol.Span{Color: protocol.ColorDefault}
			case code == "1":
				style.Bold = true
			case code == "22":
				style.Bold = false
			}
		}
		text = text[at[1]:]
	}
}

// listItem is the start of a line that the rows after its first line up behind.
var listItem = regexp.MustCompile(`^\s*(?:[•*-]\s+|\d+\.\s+)?`)

// hang returns what the rows of l after the first start with.
func hang(l protocol.Line) string {
	return strings.Repeat(" ", len([]rune(listItem.FindString(l.Text()))))
}
