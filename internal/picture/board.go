package picture

import (
	"fmt"

	"github.com/mad01/box/internal/pixel"
)

// Picture is a Look in its place on the screen.
type Picture struct {
	Look
	// ID tells the picture from the others from one screen to the next.
	ID string
	// Column and Top are its top left corner, in cells. Top can be a part of a
	// cell, and above the first row.
	Column int
	Top    float64
	// From and To are the rows of the screen it may cover. The rest is cut off.
	From, To float64
}

// Board keeps pictures on one terminal.
type Board struct {
	pen    *Pen
	screen pixel.Screen
	shown  map[string]*shown
	nextID int
}

type shown struct {
	image int
	look  string
}

// NewBoard returns a board for a terminal that shows no images.
func NewBoard(pen *Pen) *Board {
	return &Board{
		pen:    pen,
		screen: pixel.Screen{Cell: pen.cell},
		shown:  map[string]*shown{},
		nextID: 1,
	}
}

// Show returns what makes pictures the ones on the terminal. It sends an image
// only when its look changed, but puts every one in its place again, because
// text that scrolls takes the images along.
func (b *Board) Show(pictures []Picture) (string, error) {
	b.screen.Reset()
	wanted := map[string]bool{}
	for _, p := range pictures {
		top, bottom := max(p.Top, p.From), min(p.Top+p.Rows, p.To)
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
		if look := fmt.Sprintf("%v", p.Look); s.look != look {
			if err := b.screen.Upload(s.image, b.pen.Draw(p.Look)); err != nil {
				return "", err
			}
			s.look = look
		}
		cell := b.pen.cell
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
