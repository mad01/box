package picture

import (
	"image"
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/mad01/box/internal/pixel"
)

func TestFit(t *testing.T) {
	tests := []struct {
		name           string
		img, box, want image.Point
	}{
		{"wider than the box", image.Pt(400, 100), image.Pt(100, 100), image.Pt(100, 25)},
		{"higher than the box", image.Pt(100, 400), image.Pt(100, 100), image.Pt(25, 100)},
		{"as large as the box", image.Pt(49, 49), image.Pt(49, 49), image.Pt(49, 49)},
		// 22 * (15.0/22) is a little less than 15.
		{"a size a float is short of", image.Pt(22, 22), image.Pt(15, 15), image.Pt(15, 15)},
		{"smaller than the box", image.Pt(10, 20), image.Pt(100, 100), image.Pt(10, 20)},
		{"a side of less than a pixel", image.Pt(5000, 1), image.Pt(100, 100), image.Pt(100, 1)},
		{"more than maxPixels", image.Pt(8000, 2000), image.Pt(9000, 9000), image.Pt(2000, 500)},
		{"a long row of pixels", image.Pt(3_000_000, 1), image.Pt(4_000_000, 9), image.Pt(maxPixels, 1)},
		{"a long column of pixels", image.Pt(1, 3_000_000), image.Pt(9, 4_000_000), image.Pt(1, maxPixels)},
		{"an empty image", image.Pt(0, 10), image.Pt(100, 100), image.Point{}},
		{"an empty box", image.Pt(10, 10), image.Pt(100, 0), image.Point{}},
		{"a box of less than nothing", image.Pt(10, 10), image.Pt(-5, 10), image.Point{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fit(tt.img, tt.box); got != tt.want {
				t.Errorf("fit(%v, %v) = %v, want %v", tt.img, tt.box, got, tt.want)
			}
		})
	}
}

// endless is an image of many more pixels than a program has time for. It counts
// those it is asked for.
type endless struct{ asked *int }

func (endless) ColorModel() color.Model   { return color.NRGBAModel }
func (endless) Bounds() image.Rectangle   { return image.Rect(0, 0, 20_000, 20_000) }
func (e endless) At(_, _ int) color.Color { *e.asked++; return color.White }

func TestAHugeImageIsNotReadWhole(t *testing.T) {
	asked := 0
	p := Picture{ID: "a", Image: endless{&asked}, To: 999, Look: Look{Columns: 999, Rows: 999}}
	got := p.draw(pixel.Cell{W: 10, H: 20}).Bounds().Size()
	if want := int(math.Sqrt(maxPixels)); got != image.Pt(want, want) {
		t.Errorf("drawn in %v, want %d each way", got, want)
	}
	if most := 4 * maxPixels; asked > most { // the 4 pixels around each one drawn
		t.Errorf("read %d pixels, want at most %d", asked, most)
	}
}

// pixels is an image of a type that == panics on.
type pixels []color.NRGBA

func (pixels) ColorModel() color.Model { return color.NRGBAModel }
func (p pixels) Bounds() image.Rectangle {
	return image.Rect(0, 0, len(p), 1)
}
func (p pixels) At(x, _ int) color.Color { return p[x] }

func TestImageOfATypeGoCannotCompare(t *testing.T) {
	img := make(pixels, 9)
	for _, tt := range []struct {
		name  string
		img   image.Image
		again int // how often the second Show sends it
	}{{"the image", img, 1}, {"a pointer to it", &img, 0}} {
		t.Run(tt.name, func(t *testing.T) {
			b := NewBoard(pixel.Cell{W: 10, H: 20})
			p := Picture{ID: "a", Image: tt.img, To: 1, Look: Look{Columns: 1, Rows: 1}}
			for _, want := range []int{1, tt.again} {
				got, err := b.Show([]Picture{p})
				if err != nil || strings.Count(got, "a=t,") != want {
					t.Errorf("Show = %q, %v, want the image sent %d times", got, err, want)
				}
			}
		})
	}
}
