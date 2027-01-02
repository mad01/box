package picture

import (
	"fmt"
	"image"

	"github.com/mad01/box/internal/pixel"
)

// Picture is a Look in its place on the screen, or an image that was not drawn
// here.
type Picture struct {
	Look
	// Pen draws the Look. It is the one the Look was laid out for.
	Pen *Pen
	// Image is shown in place of the Look when it is not nil, and then needs no Pen.
	// Of the Look only Columns and Rows count, the box the Image is made to fit: it
	// keeps its shape, lies in the top left corner, and is never made larger.
	// Nothing may change its pixels: a changed image is another one.
	Image image.Image
	// ID tells the picture from the others from one screen to the next.
	ID string
	// Column and Top are its top left corner, in cells. Top can be a part of a
	// cell, and above the first row.
	Column int
	Top    float64
	// From and To are the rows of the screen it may cover. The rest is cut off.
	From, To float64
}

// Down returns p the given number of rows further down, for a view that is not
// at the top of the screen. It is still cut where the view starts and ends.
func (p Picture) Down(rows int) Picture {
	by := float64(rows)
	p.Top, p.From, p.To = p.Top+by, p.From+by, p.To+by
	return p
}

// Board keeps pictures on one terminal. It is the only one to put images there,
// since Clear takes off every image the terminal has.
type Board struct {
	screen pixel.Screen
	shown  map[string]*shown
	nextID int
}

type shown struct {
	image int
	// What it was drawn from.
	look   string
	source image.Image
}

// NewBoard returns a board for a terminal with cells of the size given, which
// shows no images yet.
func NewBoard(cell pixel.Cell) *Board {
	return &Board{
		screen: pixel.Screen{Cell: cell},
		shown:  map[string]*shown{},
		nextID: 1,
	}
}

// Show returns what makes pictures the ones on the terminal. It sends an image
// only when what it is drawn from changed, but puts every one in its place again,
// because text that scrolls takes the images along.
func (b *Board) Show(pictures []Picture) (string, error) {
	b.screen.Reset()
	cell := b.screen.Cell
	wanted := map[string]bool{}
	for _, p := range pictures {
		top, bottom := max(p.Top, p.From), min(p.Top+p.height(cell), p.To)
		if bottom <= top {
			continue
		}
		wanted[p.ID] = true
		s, known := b.shown[p.ID]
		if !known {
			s = &shown{image: b.nextID}
			b.nextID++
			b.shown[p.ID] = s
		}
		look := fmt.Sprintf("%v", p.Look)
		if s.look != look || !sameImage(s.source, p.Image) {
			if err := b.screen.Upload(s.image, p.draw(cell)); err != nil {
				return "", err
			}
			s.look, s.source = look, p.Image
		}
		b.screen.PlaceRows(s.image, 1, float64(p.Column)*cell.W, top*cell.H,
			pixel.Rows{From: (top - p.Top) * cell.H, Height: (bottom - top) * cell.H}, 1)
	}
	for id, s := range b.shown {
		if !wanted[id] {
			b.screen.Remove(s.image)
			delete(b.shown, id)
		}
	}
	return b.screen.String(), nil
}

// Clear returns what takes every image off the terminal. The next Show sends
// all of them, so it also helps after the terminal lost them.
func (b *Board) Clear() string {
	b.screen.Reset()
	b.screen.RemoveAll()
	b.shown = map[string]*shown{}
	return b.screen.String()
}
