package flowview

import (
	"image"
	"strings"

	"golang.org/x/image/font"

	"github.com/mad01/box/internal/pixel"
	"github.com/mad01/box/internal/protocol"
)

const opaque = 255

// pen draws the images of one layout.
type pen struct {
	layout
	colors            colors
	text, stage, note font.Face
}

func newPen(l layout, scheme pixel.Scheme) (pen, error) {
	p := pen{layout: l, colors: colorsOf(scheme)}
	var err error
	if p.text, err = pixel.Regular(l.text); err != nil {
		return pen{}, err
	}
	if p.stage, err = pixel.Bold(stageSize * l.scale); err != nil {
		return pen{}, err
	}
	if p.note, err = pixel.Regular(noteSize * l.scale); err != nil {
		return pen{}, err
	}
	return p, nil
}

// titleRoom is the width the title and the note of a stage have.
func (p pen) titleRoom() float64 { return (cardX - titleX - titleGap) * p.scale }

// stageNote draws the line under the title of a stage.
func (p pen) stageNote(text string) image.Image {
	text = pixel.Fit(p.note, text, p.titleRoom())
	c := pixel.NewCanvas(pixel.Width(p.note, text)+1, noteH*p.scale)
	c.Text(p.note, 0, noteH*p.scale/2, text, pixel.Hex(p.colors.dim, opaque))
	return c.Image()
}

// background draws all that stands still: the lanes, their titles and the key.
func (p pen) background(flow protocol.Flow) image.Image {
	s := p.scale
	c := pixel.NewCanvas(p.width, p.height)
	for i, stage := range flow.Stages {
		c.Fill(pixel.Box{
			X: laneX * s, Y: p.laneTop(i) + laneGap*s,
			W: p.width - 2*laneX*s, H: p.laneH - 2*laneGap*s, Radius: 18 * s,
		}, pixel.Hex(p.colors.lane, opaque))
		c.Text(p.stage, titleX*s, p.titleMiddle(i),
			pixel.Fit(p.stage, stage.Title, p.titleRoom()), pixel.Hex(p.colors.text, opaque))
	}
	p.key(c, flow)
	return c.Image()
}

// key draws what the colors mean under the last stage, as much as fits.
func (p pen) key(c pixel.Canvas, flow protocol.Flow) {
	const space = 30.0
	s := p.scale
	x, y := titleX*s, p.laneTop(len(flow.Stages))+keyH*s/2
	for _, entry := range flow.Key {
		end := x + (dotSize+dotSpace)*s + pixel.Width(p.note, entry.Text)
		if end > p.width-marginR*s {
			return
		}
		c.Fill(
			pixel.Circle(x+dotSize/2*s, y, dotSize/2*s),
			pixel.Hex(p.colors.state(entry.Color), opaque),
		)
		c.Text(p.note, x+(dotSize+dotSpace)*s, y, entry.Text, pixel.Hex(p.colors.dim, opaque))
		x = end + space*s
	}
}

// What is on a card: a dot, a name and a note, with cardPad around each.
const (
	dotSize  = 13.0
	dotSpace = 9.0
	cardPad  = 14.0
	nameX    = cardPad + dotSize + dotSpace
)

// wants returns the widths a card needs.
func (p pen) wants(card protocol.FlowCard) want {
	const rounding = 1
	name := (nameX+cardPad)*p.scale + pixel.Width(p.text, card.Name) + rounding
	if card.Note == "" {
		return want{whole: name, name: name}
	}
	return want{whole: name + cardPad*p.scale + pixel.Width(p.text, card.Note), name: name}
}

// noteFor returns what a card of a width shows of its note. One made narrower than
// it wants has none: its dot has the color of it.
func (p pen) noteFor(card protocol.FlowCard, width float64) string {
	switch {
	case width >= p.wants(card).whole:
		return card.Note
	case width >= p.maxW:
		return pixel.Fit(p.text, card.Note, (width-(nameX+cardPad)*p.scale)/2)
	default:
		return ""
	}
}

// card draws one card: a dot in its color, its name, and in its color its note.
func (p pen) card(card protocol.FlowCard, w float64) image.Image {
	const outline = 3.0
	s := p.scale
	h, middle := p.cardH, p.cardH/2
	c := pixel.NewCanvas(w, h)
	box := pixel.Box{W: w, H: h, Radius: 11 * s}
	c.Fill(box, pixel.Hex(p.colors.card, opaque))
	c.Border(box, outline*s, pixel.Hex(p.colors.outline, opaque))
	state := pixel.Hex(p.colors.state(card.Color), opaque)
	c.Fill(pixel.Circle((cardPad+dotSize/2)*s, middle, dotSize/2*s), state)
	left := nameX * s
	room := w - left - cardPad*s
	if note := p.noteFor(card, w); note != "" {
		width := pixel.Width(p.text, note)
		c.Text(p.text, w-cardPad*s-width, middle, note, state)
		room -= width + cardPad*s
	}
	c.Text(p.text, left, middle, fitName(p.text, card.Name, room), pixel.Hex(p.colors.text, opaque))
	return c.Image()
}

// fitName cuts a name to width. The end from the last # on, a number that tells
// the card from the others, stays whole.
func fitName(face font.Face, name string, width float64) string {
	hash := strings.LastIndexByte(name, '#')
	if hash < 0 || pixel.Width(face, name) <= width {
		return pixel.Fit(face, name, width)
	}
	number := name[hash:]
	return pixel.Fit(face, name[:hash], width-pixel.Width(face, number)) + number
}
