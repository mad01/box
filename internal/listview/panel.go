package listview

import (
	"fmt"
	"math"

	"github.com/mad01/box/internal/picture"
	"github.com/mad01/box/internal/protocol"
	"github.com/mad01/box/internal/render"
)

// Cards with a row are drawn as panels: one for each group, its title above it,
// and in it a row for each card. Sizes in rows of the screen.
const (
	// panelRow is the height of a card. Two of them take three rows.
	panelRow = 1.5
	// panelGap is the least space between a panel and the next title.
	panelGap = 0.4
	// titleRows is a panel's title, and titleGap the space below it.
	titleRows = 1
	titleGap  = 0.5
)

// panelCard is a card in its place in the body.
type panelCard struct {
	index int
	card  protocol.Card
	top   float64
	// first and last say that it is at that end of its panel, or of the part of
	// it on screen.
	first, last bool
}

// title returns the row of the title above c, if it has one there.
func (c panelCard) title() (row int, ok bool) {
	return int(c.top-titleGap) - titleRows, c.first && c.card.Group != ""
}

// panels places the cards from top on that fit in body rows, one at least. A
// title is at a whole row and a card at a whole or a half one, so each card has
// a row of text of its own under its picture.
func (g grid) panels(top, body int) []panelCard {
	var all []panelCard
	y := 0.0
	for i := top; i < g.store.VisibleLen(); i++ {
		c := panelCard{index: i, card: g.store.VisibleCard(i)}
		n := len(all)
		c.first = n == 0 || all[n-1].card.Group != c.card.Group
		if c.first {
			if n > 0 {
				y = math.Ceil(y + panelGap)
			}
			if c.card.Group != "" {
				y += titleRows + titleGap
			}
		}
		if n > 0 && y+panelRow > float64(body) {
			break
		}
		if n > 0 && c.first {
			all[n-1].last = true
		}
		c.top = y
		all = append(all, c)
		y += panelRow
	}
	if len(all) > 0 {
		all[len(all)-1].last = true
	}
	return all
}

// rowPictures returns the pictures of the cards in panels.
func (m *Model) rowPictures(g grid) []picture.Picture {
	var all []picture.Picture
	start, body := headerRows+m.margin(), m.bodyHeight()
	for _, c := range g.panels(m.top, body) {
		all = append(all, picture.Picture{
			ID:  c.card.ID,
			Top: float64(start) + c.top,
			To:  float64(start + body + m.margin()),
			Look: picture.Look{
				Shape: picture.ShapeRow, First: c.first, Last: c.last,
				Columns: m.width, Rows: panelRow,
				Cells: g.table.Cells(m.markedRow(c.card)),
				Tone:  c.card.Tone, Cursor: c.index == m.store.Cursor(), Marked: m.store.IsMarked(c.card.ID),
			},
		})
	}
	return all
}

// panelBody draws the body under the pictures of rows: the titles, which show,
// and the text of each card, which its picture covers.
func (m *Model) panelBody(g grid) []string {
	rows := make([]string, m.bodyHeight())
	put := func(row int, text string) {
		if row >= 0 && row < len(rows) {
			rows[row] = noGutter + text // screen takes the gutter off again
		}
	}
	for _, c := range g.panels(m.top, len(rows)) {
		if row, ok := c.title(); ok {
			put(row, render.Paint(c.card.Group, protocol.ColorDim, true)+" "+
				render.Paint(fmt.Sprint(m.groupLen(c.card.Group)), protocol.ColorDefault, true))
		}
		// Further in than the picture, as a sign wider than its cell would show
		// beside it.
		put(int(math.Ceil(c.top)), gap+m.cells.Line(rowText(c.card), c.card.Tone, m.width-2*len(gap)))
	}
	return rows
}

// groupLen returns how many of the cards the filter shows are in a group.
func (m *Model) groupLen(group string) int {
	n := 0
	for i := range m.store.VisibleLen() {
		if m.store.VisibleCard(i).Group == group {
			n++
		}
	}
	return n
}

// rowText is the row of c as one line of text.
func rowText(c protocol.Card) protocol.Line {
	var line protocol.Line
	for _, cell := range tableRow(c) {
		if len(cell) > 0 && len(line) > 0 {
			line = append(line, protocol.Span{Text: gap, Color: protocol.ColorDefault})
		}
		line = append(line, cell...)
	}
	return line
}

// panelCardAt returns the index of the card at a row of the body.
func (m *Model) panelCardAt(g grid, row int) (i int, ok bool) {
	const middle = 0.5
	y := float64(row) + middle
	for _, c := range g.panels(m.top, m.bodyHeight()) {
		if y >= c.top && y < c.top+panelRow {
			return c.index, true
		}
	}
	return 0, false
}
