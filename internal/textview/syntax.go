package textview

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mad01/box/internal/protocol"
)

// Syntax is what the text is, which says how its lines get their colors. The zero
// value is SyntaxNone.
type Syntax int

const (
	// SyntaxNone colors nothing.
	SyntaxNone Syntax = iota
	// SyntaxDiff colors a unified diff, as git diff and gh pr diff print it.
	SyntaxDiff
	// SyntaxSpans reads each line as a line of the card protocol, a JSON
	// string or an array of spans, which has the colors by name.
	SyntaxSpans
)

var syntaxNames = [...]string{SyntaxNone: "none", SyntaxDiff: "diff", SyntaxSpans: "spans"}

// SyntaxNames returns the names Syntax takes, in order.
func SyntaxNames() []string { return slices.Clone(syntaxNames[:]) }

// String returns the name of s. A Syntax outside the constants is none.
func (s Syntax) String() string {
	if s < 0 || int(s) >= len(syntaxNames) {
		return syntaxNames[SyntaxNone]
	}
	return syntaxNames[s]
}

// UnmarshalText sets s from its name, and leaves s as it was on an error.
func (s *Syntax) UnmarshalText(text []byte) error {
	i := slices.Index(syntaxNames[:], string(text))
	if i < 0 {
		return fmt.Errorf("textview: syntax %q is not one of %s", text,
			strings.Join(SyntaxNames(), ", "))
	}
	*s = Syntax(i)
	return nil
}

// diffPart is the part of a unified diff a line is in.
type diffPart int

const (
	// diffStart is before the first file, where text such as a commit
	// message can stand.
	diffStart diffPart = iota
	// diffHeader is from the diff line of a file to its first hunk.
	diffHeader
	diffHunk
)

// next returns line, the one after those next got before, in its style: a file
// header is bold, a hunk header cyan, an added line green and a removed one
// red. It goes by how line starts, and in a hunk that is the diff's own mark:
// a removed "-- x" shows as "--- x", and is a removed line, not a header.
func (p *diffPart) next(line string) protocol.Span {
	span := protocol.Span{Text: line, Color: protocol.ColorDefault}
	switch {
	case strings.HasPrefix(line, "@@"):
		*p = diffHunk
		span.Color = protocol.ColorCyan
		return span
	case strings.HasPrefix(line, "diff "):
		*p = diffHeader
	}
	header := *p == diffHeader ||
		*p == diffStart && (strings.HasPrefix(line, "---") || strings.HasPrefix(line, "+++"))
	switch {
	case header:
		span.Bold = true
	case strings.HasPrefix(line, "+"):
		span.Color = protocol.ColorGreen
	case strings.HasPrefix(line, "-"):
		span.Color = protocol.ColorRed
	}
	return span
}
