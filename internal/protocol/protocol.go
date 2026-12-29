// Package protocol decodes the box input protocol: JSON Lines on stdin, one
// message per line, told apart by the type field. Decode turns one line into
// a typed Message and enforces the protocol rules, so the rest of the tool
// only sees valid values. DecodeLine does the same for one line of text.
//
// Both replace every control character in the strings they keep with a space.
// An id and a run action's argv are never drawn and pass verbatim (docs/adr/0001).
//
// A card's actions are keyed by the key that fires them: enter, or one of
// the letter keys a to z. A key name outside that set is a rule violation,
// unlike an unknown field, so a mistyped key does not leave a card silently
// without its action.
package protocol

import (
	"strings"
	"time"
)

// Message is one decoded protocol line. Its concrete type is Header, Card,
// Remove, Snapshot, Clear or Flow.
type Message interface{ isMessage() }

// Header sets the line drawn above the cards.
type Header struct {
	Text Line
}

// Card is one card: up to three lines of text plus optional styling, match
// text, timestamp and actions. A card with the id of an existing card
// replaces it.
type Card struct {
	// ID keys the card for upserts, removes, the cursor and marks. It is
	// kept as sent, control characters included, so two ids stay apart and
	// an emit action reports the id the producer sent; it is never drawn.
	// Decode accepts an empty ID; list mode rejects it.
	ID string
	// Lines holds 1 to 3 lines.
	Lines []Line
	// Tone colors the whole card. Never empty: an omitted tone is
	// ColorDefault.
	Tone Color
	// Edge colors the border of the card where a list draws pictures; empty
	// when the producer sent none.
	Edge HexColor
	// Row is the card as one row of a table, for a list that draws pictures:
	// nil, or 2 to 8 cells, some of them maybe empty.
	Row []Line
	// Group is the title of the panel the card is in where a list draws rows;
	// empty for a panel without one.
	Group string
	// Match is the text the filter runs against, as sent. Empty means the
	// filter uses the line texts; MatchText resolves that.
	Match string
	// At is when the card's event happened; zero when omitted.
	At time.Time
	// Scope names the set the card belongs to, such as "ignored": a short
	// lowercase name the filter selects by prefix. Empty means the default
	// set, the one the empty filter shows.
	Scope string
	// Enter is the action for the enter key; nil when none.
	Enter *Action
	// Letters maps a letter key, "a" to "z", to its action; nil when the
	// card has none. It never holds a nil action.
	Letters map[string]*Action
}

// Remove drops the card with ID.
type Remove struct {
	ID string
}

// Snapshot replaces every card at once, in the snapshot's order.
type Snapshot struct {
	Cards []Card
	// Empty is the text a list shows while it has no card; "" when none was
	// sent.
	Empty string
}

// Clear drops every card.
type Clear struct{}

// Flow is the whole picture of a flow block: the stages from first to last,
// and the cards in them. The next one replaces it, and a card that left one
// stage for another moves there.
type Flow struct {
	Title  string
	Stages []Stage
	Cards  []FlowCard
	// Key says what the colors of the cards mean, empty for no key.
	Key []KeyEntry
}

// KeyEntry is one color of a Flow's key and what it means.
type KeyEntry struct {
	Color Color
	Text  string
}

// Stage is one step of a flow.
type Stage struct {
	ID, Title string
	// Note is a few words under the title.
	Note string
}

// FlowCard is a card of a flow. Unlike a Card it has a fixed form.
type FlowCard struct {
	// ID tells the card from one Flow to the next. It is never drawn, and is
	// kept as sent. A flow may have it once in each stage.
	ID string
	// Stage is the ID of the stage the card is in.
	Stage string
	// Name is what the card shows, and Note a word or two at its end, empty for
	// none.
	Name, Note string
	// Color is the one of the dot and the note.
	Color Color
	// Click is what a click on the card does, nil for nothing.
	Click *Action
}

// SameLook reports whether c and other are drawn the same.
func (c FlowCard) SameLook(other FlowCard) bool {
	return c.Name == other.Name && c.Note == other.Note && c.Color == other.Color
}

// HexColor is a color as #rrggbb, for what is drawn as an image, which the
// terminal's theme does not reach.
type HexColor string

func (Header) isMessage()   {}
func (Card) isMessage()     {}
func (Remove) isMessage()   {}
func (Snapshot) isMessage() {}
func (Clear) isMessage()    {}
func (Flow) isMessage()     {}

// Line is one line of text as styled spans. A plain-string line decodes to a
// single span in ColorDefault.
type Line []Span

// Span is a run of text with one style.
type Span struct {
	Text string
	// Color is never empty: an omitted color is ColorDefault.
	Color Color
	Bold  bool
	// Link is the http or https URL the span opens in a terminal that knows
	// hyperlinks; empty when it has none (docs/adr/0002).
	Link string
	// Hit marks text the filter matched. Decode never sets it: list mode
	// does, on the copy of a line it draws.
	Hit bool
	// The rest is for text in images; text in cells ignores it, but for Right
	// and Tab on a page.
	Size  Size
	Badge Badge
	// Right puts the span, and those after it, at the right end of its line or
	// cell.
	Right bool
	// Tab is the least number of columns from the start of the line to the span.
	// The rows it wraps to start there too.
	Tab int
}

// Size is how large text is next to the usual text.
type Size string

// The sizes the protocol accepts.
const (
	SizeNormal Size = ""
	SizeSmall  Size = "small"
	SizeLarge  Size = "large"
)

// Badge is a pill around text, in the color of the text.
type Badge string

// The badges the protocol accepts.
const (
	BadgeNone Badge = ""
	BadgeFill Badge = "fill"
	BadgeLine Badge = "line"
)

// Color names one of the 16 terminal colors, so the user's terminal theme
// decides the actual shade. ColorDim is the faint attribute, not a hue.
type Color string

// The colors the protocol accepts.
const (
	ColorDefault Color = "default"
	ColorRed     Color = "red"
	ColorGreen   Color = "green"
	ColorYellow  Color = "yellow"
	ColorBlue    Color = "blue"
	ColorMagenta Color = "magenta"
	ColorCyan    Color = "cyan"
	ColorWhite   Color = "white"
	ColorDim     Color = "dim"
)

// Action is what a key does on a card. Exactly one of Run and Emit is set:
// Run, a non-empty argv to execute, or Emit, an event name to report.
type Action struct {
	Run  []string
	Emit string
	// Label names the action where list mode draws its key; empty when the
	// producer sent none.
	Label string
}

// Text returns the line's span texts joined without a separator.
func (l Line) Text() string {
	var b strings.Builder
	for _, s := range l {
		b.WriteString(s.Text)
	}
	return b.String()
}

// MatchText returns the text the filter runs against: Match when set, else
// Text.
func (c Card) MatchText() string {
	if c.Match != "" {
		return c.Match
	}
	return c.Text()
}

// Text returns every line's text joined with single spaces: the text the
// card draws, as one string.
func (c Card) Text() string {
	texts := make([]string, len(c.Lines))
	for i, l := range c.Lines {
		texts[i] = l.Text()
	}
	return strings.Join(texts, " ")
}
