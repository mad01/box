package picture

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mad01/box/internal/pixel"
)

// A view may hand out a picture that starts above its first row. Moved down, it
// is cut at that row still, and the rows above it stay as they are.
func TestDownKeepsTheCut(t *testing.T) {
	const top, above, rows, high = 3, 1, 4, 20
	cell := pixel.Cell{W: 10, H: 20}
	pen, err := NewPen(cell, 0, pixel.Dark)
	if err != nil {
		t.Fatal(err)
	}
	p := Picture{ID: "a", Pen: pen, Top: -above, To: high, Look: Look{Columns: 8, Rows: rows}}
	tests := []struct {
		name   string
		p      Picture
		row    int // on the screen, from 1
		y, cut int // the part of the image, in pixels
	}{
		{"at the top of the screen", p, 1, 20, 60},
		{"further down", p.Down(top), 1 + top, 20, 60},
		{"over its last row", Picture{
			ID: "a", Pen: pen, Top: high - 1, To: high, Look: p.Look,
		}.Down(top), high + top, 0, 20},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewBoard(cell).Show([]Picture{tt.p})
			if err != nil {
				t.Fatal(err)
			}
			want := fmt.Sprintf("\x1b[%d;1H\x1b_Ga=p,i=1,p=1,y=%d,h=%d,", tt.row, tt.y, tt.cut)
			if !strings.Contains(got, want) {
				_, place, _ := strings.Cut(got, "\x1b[")
				t.Errorf("placed at %q, want %q", place, want)
			}
		})
	}
}

func TestDownTakesAPictureAboveTheViewOffTheScreen(t *testing.T) {
	cell := pixel.Cell{W: 10, H: 20}
	pen, err := NewPen(cell, 0, pixel.Dark)
	if err != nil {
		t.Fatal(err)
	}
	p := Picture{ID: "a", Pen: pen, Top: -2, To: 9, Look: Look{Columns: 8, Rows: 2}}
	if got, err := NewBoard(cell).Show([]Picture{p.Down(5)}); err != nil || got != "" {
		t.Errorf("Show = %q, %v, want nothing", got, err)
	}
}
