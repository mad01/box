// Package flowview draws a protocol.Flow: a lane for each stage, with the cards
// that are in it. View draws it as images, with cards that slide to their next
// stage, and Text as plain text for a terminal that shows none. Neither does
// any I/O.
package flowview

import (
	"time"

	"github.com/mad01/box/internal/pixel"
	"github.com/mad01/box/internal/protocol"
)

// Size is the size of a terminal in cells, and that of a cell in pixels.
type Size struct {
	Columns, Rows int
	Cell          pixel.Cell
	// Text is the size of the text on the cards, which grow with it.
	Text pixel.TextSize
	// Scheme picks the colors.
	Scheme pixel.Scheme
}

// Every length below is in pixels at a cell 36 high, and grows with the cell.
const (
	baseCell   = 36
	headerRows = 2 // cells above the first stage, for the title
	laneX      = 12
	laneGap    = 4 // above and below a lane
	lanePad    = 8 // above and below the cards in it
	titleX     = 36
	titleGap   = 12 // between a title and the cards
	cardX      = 292
	cardGapX   = 12
	cardGapY   = 8
	marginR    = 26
	stageSize  = 27
	noteSize   = 24
	noteH      = 32
	noteDown   = 33 // from the middle of a title to that of the note under it
	keyH       = 44 // of the key of the colors, under the last stage
)

// The size of a card, times that of its text. A card is as wide as what is on it,
// between cardMinW and cardMaxW.
const (
	cardMinW = 7
	cardMaxW = 18
	cardH    = 1.6
)

// mostRows is the most rows of cards a stage grows to.
const mostRows = 5

// moveTime is how long a card takes to its next place.
const moveTime = 900 * time.Millisecond

// fadeTime is how long a card takes to go into what a stage hides, or come out.
const fadeTime = 350 * time.Millisecond

type point struct{ x, y float64 }

// layout says where everything goes on a terminal of one size.
type layout struct {
	scale         float64
	width, height float64
	top, laneH    float64
	text          float64 // the size of the text on a card
	cardH         float64
	minW, maxW    float64 // of a card
	room          float64 // the width a stage has for its cards
	rows          int     // the rows of cards a stage has room for
}

// newLayout returns the layout for the stages of flow, and its key. ok is false
// when the terminal says no size in pixels, or is too small to draw on.
func newLayout(size Size, flow protocol.Flow) (l layout, ok bool) {
	stages := len(flow.Stages)
	if size.Cell.W < 1 || size.Cell.H < 1 || stages < 1 {
		return layout{}, false
	}
	s := size.Cell.H / baseCell
	l = layout{
		scale:  s,
		width:  float64(size.Columns) * size.Cell.W,
		height: float64(size.Rows) * size.Cell.H,
		top:    headerRows * size.Cell.H,
		text:   size.Text.In(size.Cell),
	}
	l.cardH = cardH * l.text
	const around = 2 * (laneGap + lanePad)
	l.room = l.width - (cardX+marginR)*s
	l.minW = cardMinW * l.text
	l.maxW = min(cardMaxW*l.text, l.room)
	below := 0.0
	if len(flow.Key) > 0 {
		below = keyH * s
	}
	l.laneH = min((l.height-l.top-below)/float64(stages), l.block(mostRows)+around*s)
	if l.laneH < l.block(1)/2+(noteDown+noteH/2+around)*s || l.room < l.minW {
		return layout{}, false
	}
	const rounding = 1e-6 // mostRows fit a lane made for them
	l.rows = int((l.laneH-(around-cardGapY)*s)/(l.cardH+cardGapY*s) + rounding)
	return l, true
}

// block returns the height of a number of rows of cards.
func (l layout) block(rows int) float64 {
	return float64(rows)*(l.cardH+cardGapY*l.scale) - cardGapY*l.scale
}

func (l layout) laneTop(stage int) float64 { return l.top + float64(stage)*l.laneH }

// firstRow returns the top of the first row of cards in a stage. As many rows as
// it has room for are in the middle of its height.
func (l layout) firstRow(stage int) float64 {
	used := max(l.block(l.rows), l.cardH/2+(noteDown+noteH/2)*l.scale)
	return l.laneTop(stage) + (l.laneH-used)/2
}

// titleMiddle returns the middle of the title of a stage, beside its first row.
func (l layout) titleMiddle(stage int) float64 { return l.firstRow(stage) + l.cardH/2 }

// corner returns the top left corner of a card in a stage.
func (l layout) corner(stage int, at spot) point {
	return point{
		x: cardX*l.scale + at.x,
		y: l.firstRow(stage) + float64(at.row)*(l.cardH+cardGapY*l.scale),
	}
}

// note returns the top left corner of the note of a stage.
func (l layout) note(stage int) point {
	return point{x: titleX * l.scale, y: l.titleMiddle(stage) + (noteDown-noteH/2)*l.scale}
}

// placed is a card and where it goes, unless its stage has no room for it.
type placed struct {
	card   protocol.FlowCard
	stage  int
	at     point
	width  float64
	hidden bool
}

// arrange places the cards of flow in its order. The ones a stage has no room
// for are hidden, and hidden has how many of each stage are.
func (p pen) arrange(flow protocol.Flow) (all []placed, hidden []int) {
	hidden = make([]int, len(flow.Stages))
	for i, stage := range flow.Stages {
		cards := cardsIn(flow, stage.ID)
		wants := make([]want, len(cards))
		for n, c := range cards {
			wants[n] = p.wants(c)
		}
		spots := p.pack(wants)
		hidden[i] = len(cards) - len(spots)
		for n, c := range cards {
			one := placed{card: c, stage: i, hidden: n >= len(spots)}
			if !one.hidden {
				one.at, one.width = p.corner(i, spots[n]), spots[n].width
			}
			all = append(all, one)
		}
	}
	return all, hidden
}

// cardsIn returns the cards of a stage, in the order of flow.
func cardsIn(flow protocol.Flow, stage string) []protocol.FlowCard {
	var cards []protocol.FlowCard
	for _, c := range flow.Cards {
		if c.Stage == stage {
			cards = append(cards, c)
		}
	}
	return cards
}

// ease turns the part of the time that is over into the part of the way that
// is done: slow at both ends.
func ease(t float64) float64 {
	if t < 0.5 {
		return 4 * t * t * t
	}
	left := 1 - t
	return 1 - 4*left*left*left
}
