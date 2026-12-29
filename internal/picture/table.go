package picture

import (
	"github.com/mad01/box/internal/pixel"
	"github.com/mad01/box/internal/protocol"
)

// A table's sizes in pixels at a cell of baseCell.
const (
	tableGap = 26
	// tableText is the column that takes the room the others leave, and is cut.
	tableText = 1
	// minTableText is the least room for that column to have. With less, the
	// cards are better off with a row for each of their lines.
	minTableText = 260
)

// Cell is a text in its place in a picture: X pixels from the left, at most
// Room wide.
type Cell struct {
	Line    protocol.Line
	X, Room float64
}

// Table lines up the cells of several pictures below each other.
type Table struct {
	pen     *Pen
	x, room []float64
}

// NewTable returns a table for rows of cells in pictures as wide as columns. A
// column is as wide as its widest cell, but the second one takes the room that
// is left. It is nil when that is too little.
func (p *Pen) NewTable(rows [][]protocol.Line, columns int) *Table {
	p.mu.Lock()
	defer p.mu.Unlock()
	t := &Table{pen: p}
	for _, row := range rows {
		for len(t.room) < len(row) {
			t.room = append(t.room, 0)
		}
		for i, cell := range row {
			t.room[i] = max(t.room[i], p.width(cell))
		}
	}
	if len(t.room) <= tableText {
		return nil
	}
	left := p.room(columns)
	for i, w := range t.room {
		if i != tableText && w > 0 {
			left -= w + tableGap*p.scale
		}
	}
	if left < minTableText*p.scale {
		return nil
	}
	t.room[tableText] = left
	x := padding * p.scale
	for _, w := range t.room {
		t.x = append(t.x, x)
		if w > 0 {
			x += w + tableGap*p.scale
		}
	}
	return t
}

// Cells returns the cells of row in their places.
func (t *Table) Cells(row []protocol.Line) []Cell {
	cells := make([]Cell, len(row))
	for i, line := range row {
		cells[i] = Cell{Line: line, X: t.x[i], Room: t.room[i]}
	}
	return cells
}

// joinRest makes rows after the first most-1 one row, which is cut when drawn.
func joinRest(rows []protocol.Line, most int) []protocol.Line {
	if len(rows) <= most {
		return rows
	}
	last := protocol.Line{}
	for i, row := range rows[most-1:] {
		if i > 0 {
			last = append(last, protocol.Span{Text: " ", Color: protocol.ColorDefault})
		}
		last = append(last, row...)
	}
	return append(append([]protocol.Line{}, rows[:most-1]...), last)
}

func (p *Pen) measure(s protocol.Span) float64 {
	return pixel.Width(p.face(s), s.Text) + 2*p.badgePad(s)
}

func (p *Pen) width(l protocol.Line) float64 {
	w := 0.0
	for _, s := range l {
		w += p.measure(s)
	}
	return w
}
