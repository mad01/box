// Package picture draws boxes of styled text as images, in the look of a flow,
// and keeps them on a terminal over the text they stand for. A view stays a
// view of cells, with all its keys and its text; it only says which Pictures
// go on top.
package picture

import (
	"fmt"
	"image"
	"math"
	"sync"

	"golang.org/x/image/font"

	"github.com/mad01/box/internal/pixel"
	"github.com/mad01/box/internal/protocol"
)

// Sizes in pixels at a cell of baseCell, as a flow has them.
const (
	baseCell  = 36
	padding   = 18
	radius    = 11
	edgeWidth = 2
	// The cursor's box has a thicker edge, and a marked one a bar at its left.
	cursorEdge = 4
	markX      = 6
	markWidth  = 5
	opaque     = 255

	pagePadding = 28
	panelRadius = 13
	barWidth    = 6
	barSpace    = 9 // above and below the bar of a row
	badgePad    = 15
	badgeHeight = 29
	badgeEdge   = 1.8
)

// How large text is next to the usual text.
const (
	smallText = 0.86
	largeText = 1.3
)

// The rows a line of a page takes.
const (
	emptyRows = 0.5
	largeRows = 1.4
)

// RuleText is the only text of a line that is a thin line across the page.
const RuleText = "─"

// Shape is what a picture is drawn as.
type Shape int

const (
	// ShapeCard is a box with an edge, which the cursor makes thicker.
	ShapeCard Shape = iota
	// ShapeRow is a row of a panel, which is the rows below each other.
	ShapeRow
	// ShapePage is a box of a page, with an edge only when it has a color.
	ShapePage
)

// Look is all of a picture but its place, so two with the same one are the
// same image.
type Look struct {
	Shape Shape
	// First and Last say which ends of its panel a ShapeRow is.
	First, Last bool
	// Columns and Rows are the size in cells. Rows can be a part of a cell.
	Columns int
	Rows    float64
	// Lead is the space above the first line, in rows.
	Lead float64
	// Lines are the rows of text, already wrapped.
	Lines []protocol.Line
	// Cells are texts with a place of their own, as a Table gives them.
	Cells []Cell
	// Tone colors the text that has no color of its own.
	Tone protocol.Color
	// Edge colors the border; empty is gray for a card.
	Edge           protocol.HexColor
	Cursor, Marked bool
}

// Pen draws pictures for one cell size. It is safe for several goroutines.
type Pen struct {
	cell   pixel.Cell
	scale  float64
	colors palette

	mu    sync.Mutex // a font.Face is for one goroutine at a time
	faces map[faceKey]font.Face
}

type faceKey struct {
	size protocol.Size
	bold bool
}

// NewPen returns a pen that writes in the size text on a terminal with cells of
// the size given, in the colors for its scheme, or an error when the terminal did not say how large they are.
func NewPen(cell pixel.Cell, text pixel.TextSize, scheme pixel.Scheme) (*Pen, error) {
	if cell.W <= 0 || cell.H <= 0 {
		return nil, fmt.Errorf("picture: no cell size")
	}
	p := &Pen{
		cell: cell, scale: cell.H / baseCell, colors: paletteOf(scheme), faces: map[faceKey]font.Face{},
	}
	for size, times := range map[protocol.Size]float64{
		protocol.SizeSmall: smallText, protocol.SizeNormal: 1, protocol.SizeLarge: largeText,
	} {
		regular, err := pixel.Regular(text.In(cell) * times)
		if err != nil {
			return nil, err
		}
		bold, err := pixel.Bold(text.In(cell) * times)
		if err != nil {
			return nil, err
		}
		p.faces[faceKey{size, false}], p.faces[faceKey{size, true}] = regular, bold
	}
	return p, nil
}

// Sized returns a pen for the same terminal that writes in another size.
func (p *Pen) Sized(text pixel.TextSize) (*Pen, error) {
	return NewPen(p.cell, text, p.colors.scheme)
}

// Cell returns the size of the cells p draws for.
func (p *Pen) Cell() pixel.Cell { return p.cell }

func (p *Pen) face(s protocol.Span) font.Face { return p.faces[faceKey{s.Size, s.Bold}] }

func (p *Pen) badgePad(s protocol.Span) float64 {
	if s.Badge == protocol.BadgeNone {
		return 0
	}
	return badgePad * p.scale
}

// room is the width of the text in a picture as wide as columns.
func (p *Pen) room(columns int) float64 {
	return float64(columns)*p.cell.W - 2*padding*p.scale
}

func (p *Pen) ruler(room float64) Ruler {
	return Ruler{Room: room, Column: p.cell.W, Width: p.measure}
}

// WrapPage is Wrap for a ShapePage.
func (p *Pen) WrapPage(l protocol.Line, columns int, hang string) []protocol.Line {
	p.mu.Lock()
	defer p.mu.Unlock()
	return Wrap(l, hang, p.ruler(float64(columns)*p.cell.W-2*pagePadding*p.scale))
}

// LineRows returns the rows a line of a page takes.
func LineRows(l protocol.Line) float64 {
	if l.Text() == "" {
		return emptyRows
	}
	for _, s := range l {
		if s.Size == protocol.SizeLarge {
			return largeRows
		}
	}
	return 1
}

// Wrap breaks a line at its spaces into rows that fit a picture as wide as
// columns. A row after the first starts with hang, and a word wider than a row
// is broken.
func (p *Pen) Wrap(l protocol.Line, columns int, hang string) []protocol.Line {
	p.mu.Lock()
	defer p.mu.Unlock()
	return Wrap(l, hang, p.ruler(p.room(columns)))
}

// WrapLast gives the last of lines a second row when it is too wide for a
// picture as wide as columns.
func (p *Pen) WrapLast(lines []protocol.Line, columns int) []protocol.Line {
	last := len(lines) - 1
	rows := joinRest(p.Wrap(lines[last], columns, ""), 2)
	return append(append([]protocol.Line{}, lines[:last]...), rows...)
}

// Draw draws a picture.
func (p *Pen) Draw(l Look) image.Image {
	p.mu.Lock()
	defer p.mu.Unlock()
	w, h := float64(l.Columns)*p.cell.W, l.Rows*p.cell.H
	c := pixel.NewCanvas(w, math.Ceil(h))
	switch l.Shape {
	case ShapeRow:
		p.row(c, l, w, math.Ceil(h))
	case ShapePage:
		p.page(c, l, w, h)
	default:
		p.card(c, l, w, h)
	}
	return c.Image()
}

func (p *Pen) card(c pixel.Canvas, l Look, w, h float64) {
	s := p.scale
	edge, width, inside := p.colors.edge, float64(edgeWidth), p.colors.fill
	if l.Edge != "" {
		edge = p.colors.edgeOf(l.Edge)
	}
	if l.Cursor {
		width, inside = cursorEdge, p.colors.fillCursor
	}
	box := pixel.Box{W: w, H: h, Radius: radius * s}
	c.Fill(box, pixel.Hex(inside, opaque))
	c.Border(box, width*s, pixel.Hex(edge, opaque))
	if l.Marked {
		c.Fill(pixel.Box{
			X: markX * s, Y: 2 * markX * s,
			W: markWidth * s, H: h - 4*markX*s, Radius: markWidth * s / 2,
		}, pixel.Hex(p.colors.mark, opaque))
	}
	first := (l.Lead + 0.5) * p.cell.H
	for i, line := range l.Lines {
		p.line(c, line, l.Tone, padding*s, first+float64(i)*p.cell.H, w-padding*s)
	}
}

// row draws a row of a panel: round only at the ends of the panel, with a thin
// line above it inside.
func (p *Pen) row(c pixel.Canvas, l Look, w, h float64) {
	s, inside := p.scale, pixel.Hex(p.colors.panel, opaque)
	if l.Cursor {
		inside = pixel.Hex(p.colors.row, opaque)
	}
	c.Fill(pixel.Box{W: w, H: h, Radius: panelRadius * s}, inside)
	if !l.First {
		c.Fill(pixel.Box{W: w, H: h / 2}, inside)
		c.Fill(pixel.Box{W: w, H: max(1, math.Round(s))}, pixel.Hex(p.colors.divider, opaque))
	}
	if !l.Last {
		c.Fill(pixel.Box{Y: h / 2, W: w, H: h - h/2}, inside)
	}
	bar := ""
	if l.Cursor {
		bar = p.colors.cursor
	}
	if l.Marked {
		bar = p.colors.mark
	}
	if bar != "" {
		c.Fill(pixel.Box{
			Y: barSpace * s, W: barWidth * s, H: h - 2*barSpace*s, Radius: barWidth * s / 2,
		}, pixel.Hex(bar, opaque))
	}
	for _, cell := range l.Cells {
		p.line(c, cell.Line, l.Tone, cell.X, h/2, cell.X+cell.Room)
	}
}

func (p *Pen) page(c pixel.Canvas, l Look, w, h float64) {
	s := p.scale
	box := pixel.Box{W: w, H: h, Radius: panelRadius * s}
	c.Fill(box, pixel.Hex(p.colors.panel, opaque))
	if l.Edge != "" {
		c.Border(box, edgeWidth*s, pixel.Hex(p.colors.edgeOf(l.Edge), opaque))
	}
	y, left, right := l.Lead*p.cell.H, pagePadding*s, w-pagePadding*s
	for _, line := range l.Lines {
		high := LineRows(line) * p.cell.H
		if line.Text() == RuleText {
			c.Fill(pixel.Box{X: left, Y: y + high/2, W: right - left, H: max(1, math.Round(s))},
				pixel.Hex(p.colors.divider, opaque))
		} else {
			p.line(c, line, l.Tone, left, y+high/2, right)
		}
		y += high
	}
}

// line draws a row of text from x with its middle at y, cut at right.
func (p *Pen) line(c pixel.Canvas, l protocol.Line, tone protocol.Color, x, y, right float64) {
	const rounding = 0.5 // a cell as wide as its text is not cut
	start, atRight := x, false
	for i, span := range l {
		x = max(x, start+float64(span.Tab)*p.cell.W)
		if span.Right && !atRight {
			x, atRight = max(x, right-p.width(l[i:])), true
		}
		if span.Color == protocol.ColorDefault && tone != "" {
			span.Color = tone
		}
		face, col, pad := p.face(span), pixel.Hex(p.colors.hues[span.Color], opaque), p.badgePad(span)
		text := pixel.Fit(face, span.Text, right+rounding-x-2*pad)
		width := pixel.Width(face, text)
		if span.Badge != protocol.BadgeNone && text != "" {
			high := badgeHeight * p.scale
			box := pixel.Box{X: x, Y: y - high/2, W: width + 2*pad, H: high, Radius: high / 2}
			if span.Badge == protocol.BadgeFill {
				c.Fill(box, col)
				col = pixel.Hex(p.colors.onBadge, opaque)
			} else {
				c.Border(box, badgeEdge*p.scale, col)
			}
		}
		c.Text(face, x+pad, y, text, col)
		if span.Hit {
			c.Fill(pixel.Box{X: x, Y: y + 11*p.scale, W: width, H: 2 * p.scale}, col)
		}
		x += width + 2*pad
		if text != span.Text {
			return
		}
	}
}
