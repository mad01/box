package listview

import (
	"slices"

	"github.com/mad01/box/internal/picture"
	"github.com/mad01/box/internal/pixel"
	"github.com/mad01/box/internal/protocol"
	"github.com/mad01/box/internal/render"
)

// Where a card's picture is against its rows of text, in rows: it reaches into
// the blank row between two cards from both sides, and leaves a part of it.
const (
	pictureAbove = 0.1
	pictureBelow = 0.4
)

// headerRows are the rows above the body.
const headerRows = 1

// WantsPictures reports whether the list was made with Config.Pictures.
func (m *Model) WantsPictures() bool { return m.pictures }

// TextSize returns Config.TextSize.
func (m *Model) TextSize() pixel.TextSize { return m.textSize }

// SetPen has the list lay its cards out for the pictures pen draws, or as text
// alone with a nil pen.
func (m *Model) SetPen(pen *picture.Pen) {
	m.pen = pen
	m.scroll()
}

// Pictures returns a picture for each card on screen, over the text View
// draws. There are none without a pen.
func (m *Model) Pictures() []picture.Picture {
	if m.pen == nil || m.width <= 0 {
		return nil
	}
	g := m.grid()
	if g.table != nil {
		return m.rowPictures(g)
	}
	var all []picture.Picture
	start, end := headerRows+m.margin(), m.bodyHeight()
	for r, row := m.top, 0; r < g.rows() && row < end && !m.leftOut(g, r); r++ {
		height := g.height(r)
		first, last := g.bounds(r)
		for i := first; i < last; i++ {
			c := m.store.VisibleCard(i)
			isCursor := i == m.store.Cursor()
			look := picture.Look{
				Columns: g.cellWidth,
				Rows:    float64(height) + pictureAbove + pictureBelow,
				Lead:    (pictureAbove + pictureBelow) / 2,
				Tone:    c.Tone,
				Edge:    c.Edge,
				Cursor:  isCursor,
				Marked:  m.store.IsMarked(c.ID),
				Lines:   g.textLines(m.source(c, isCursor)),
			}
			all = append(all, picture.Picture{
				ID:     c.ID,
				Pen:    m.pen,
				Column: (i - first) * (g.cellWidth + columnGap),
				Top:    float64(start+row) - pictureAbove,
				To:     m.pictureEnd(),
				Look:   look,
			})
		}
		row += g.style.Rows(height) + g.style.Gap()
	}
	return all
}

// pictureEnd is the row the pictures end above: the footer, also in a pane with no
// room for a card, where they would lie over what is below the list.
func (m *Model) pictureEnd() float64 { return float64(max(m.height-1, 0)) }

// leftOut reports whether grid row r has no room for all of its pictures, which
// are never cut. The one at the top shows as far as it fits.
func (m *Model) leftOut(g grid, r int) bool {
	return m.pen != nil && r > m.top && !g.fits(m.top, r, m.bodyHeight())
}

// layTable makes the table of the cards the filter shows, when one of them has
// a row for it and the pane is wide enough. With no cards to show, the rows
// around them stay where they are, at the edge of the pane at the start.
func (m *Model) layTable() {
	m.table = nil
	if m.pen == nil || m.width <= 0 {
		m.flush = false
		return
	}
	defer func() { m.flush = !m.inset }()
	if m.store.VisibleLen() == 0 {
		return
	}
	rows, found := make([][]protocol.Line, m.store.VisibleLen()), false
	for i := range rows {
		c := m.store.VisibleCard(i)
		rows[i], found = tableRow(c), found || c.Row != nil
	}
	if found {
		m.table = m.pen.NewTable(rows, m.width)
	}
	m.inset = m.table == nil
}

// tableRow returns the cells of c in a table. A card with no row of its own has
// its lines there.
func tableRow(c protocol.Card) []protocol.Line {
	switch {
	case c.Row != nil:
		return c.Row
	case len(c.Lines) == 1:
		return []protocol.Line{nil, c.Lines[0]}
	}
	return c.Lines
}

// markedRow returns the cells of c with the text the filter matches marked. A
// cell with a badge stays as it is, since a mark would break the badge in two.
func (m *Model) markedRow(c protocol.Card) []protocol.Line {
	row := tableRow(c)
	text := protocol.Card{Lines: row}.Text()
	marked := slices.Clone(render.Mark(row, m.store.Query().Positions(text)))
	for i, cell := range row {
		if slices.ContainsFunc(cell, func(s protocol.Span) bool { return s.Badge != protocol.BadgeNone }) {
			marked[i] = cell
		}
	}
	return marked
}

// cardStyle is the style the cards have now. Pictures need the blank row of
// render.CardSpace between them.
func (m *Model) cardStyle() render.CardStyle {
	if m.pen != nil {
		return render.CardSpace
	}
	return m.style
}
