// Package pixel draws shapes and text into images, and puts images on a
// terminal with the kitty graphics protocol. It knows nothing of cards, so any
// view that wants more than cells can use it.
package pixel

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"strconv"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

// arcHandle is how far a Bézier handle reaches for a quarter circle of
// radius 1.
const arcHandle = 0.5523

// Canvas is an image to draw on. It starts out transparent, so what is not
// drawn shows the terminal's own background.
type Canvas struct{ img *image.RGBA }

// NewCanvas returns a canvas of at least one pixel each way.
func NewCanvas(width, height float64) Canvas {
	return Canvas{image.NewRGBA(image.Rect(0, 0, max(1, int(width)), max(1, int(height))))}
}

// Image returns what was drawn.
func (c Canvas) Image() image.Image { return c.img }

// Hex returns the color of #rrggbb with the opacity given, 0 to 255. A string
// of another form is black.
func Hex(hex string, alpha uint8) color.Color {
	if len(hex) != 7 {
		return color.NRGBA{A: alpha}
	}
	v, err := strconv.ParseUint(hex[1:], 16, 32)
	if err != nil {
		return color.NRGBA{A: alpha}
	}
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: alpha}
}

// Box is a rectangle with round corners. A box as wide and as high as twice
// its radius is a circle.
type Box struct{ X, Y, W, H, Radius float64 }

// Circle returns the box of a circle around a point.
func Circle(x, y, radius float64) Box {
	return Box{x - radius, y - radius, 2 * radius, 2 * radius, radius}
}

// inset returns b made smaller by d on each side.
func (b Box) inset(d float64) Box {
	return Box{b.X + d, b.Y + d, b.W - 2*d, b.H - 2*d, max(0, b.Radius-d)}
}

// Fill draws b in one color.
func (c Canvas) Fill(b Box, col color.Color) {
	c.paint(col, func(r *vector.Rasterizer) { b.trace(r, false) })
}

// Border draws a line of the width given along the inside of b's edge.
func (c Canvas) Border(b Box, width float64, col color.Color) {
	c.paint(col, func(r *vector.Rasterizer) {
		b.trace(r, false)
		b.inset(width).trace(r, true) // the other way round, which cuts it out
	})
}

func (c Canvas) paint(col color.Color, trace func(*vector.Rasterizer)) {
	bounds := c.img.Bounds()
	r := vector.NewRasterizer(bounds.Dx(), bounds.Dy())
	trace(r)
	r.Draw(c.img, bounds, image.NewUniform(col), image.Point{})
}

// trace adds b's outline to r, clockwise, or the other way when reverse.
func (b Box) trace(r *vector.Rasterizer, reverse bool) {
	type point struct{ x, y float64 }
	k := b.Radius * (1 - arcHandle)
	left, top, right, bottom := b.X, b.Y, b.X+b.W, b.Y+b.H
	rad := b.Radius
	// Each corner: where its arc starts, the two handles, and where it ends.
	corners := [][4]point{
		{{right - rad, top}, {right - k, top}, {right, top + k}, {right, top + rad}},
		{{right, bottom - rad}, {right, bottom - k}, {right - k, bottom}, {right - rad, bottom}},
		{{left + rad, bottom}, {left + k, bottom}, {left, bottom - k}, {left, bottom - rad}},
		{{left, top + rad}, {left, top + k}, {left + k, top}, {left + rad, top}},
	}
	for i := range corners {
		p := corners[i]
		if reverse {
			p = corners[len(corners)-1-i]
			p[0], p[1], p[2], p[3] = p[3], p[2], p[1], p[0]
		}
		if i == 0 {
			r.MoveTo(float32(p[0].x), float32(p[0].y))
		} else {
			r.LineTo(float32(p[0].x), float32(p[0].y))
		}
		r.CubeTo(float32(p[1].x), float32(p[1].y), float32(p[2].x), float32(p[2].y),
			float32(p[3].x), float32(p[3].y))
	}
	r.ClosePath()
}

// Text draws s from x on, with the middle of its letters at y.
func (c Canvas) Text(face font.Face, x, y float64, s string, col color.Color) {
	d := font.Drawer{Dst: c.img, Src: image.NewUniform(col), Face: face}
	// Between the baseline and the top of a capital letter.
	capHeight := toFloat(face.Metrics().CapHeight)
	d.Dot = fixed.Point26_6{X: toFixed(x), Y: toFixed(y + capHeight/2)}
	d.DrawString(inFont.Replace(s))
}

// inFont puts a sign the Go font has in place of a like one it lacks, which
// would be an empty square.
var inFont = strings.NewReplacer("✖", "×", "✗", "×", "✘", "×", "✔", "√", "✓", "√", "⚠", "▲")

// Width returns how wide s is.
func Width(face font.Face, s string) float64 {
	return toFloat(font.MeasureString(face, inFont.Replace(s)))
}

// Fit returns s, cut with an ellipsis when it is wider than width. It is empty
// when not even the ellipsis fits.
func Fit(face font.Face, s string, width float64) string {
	if Width(face, s) <= width {
		return s
	}
	const ellipsis = "…"
	room := width - Width(face, ellipsis)
	if room < 0 {
		return ""
	}
	end, used := 0, 0.0
	for i, r := range s {
		used += Width(face, string(r))
		if used > room {
			break
		}
		end = i + len(string(r))
	}
	return s[:end] + ellipsis
}

func toFixed(v float64) fixed.Int26_6 { return fixed.Int26_6(v * 64) }
func toFloat(v fixed.Int26_6) float64 { return float64(v) / 64 }

// Faded returns img with the opacity given, 0 to 1.
func Faded(img image.Image, opacity float64) image.Image {
	if opacity >= 1 {
		return img
	}
	faded := image.NewRGBA(img.Bounds())
	mask := image.NewUniform(color.Alpha{A: uint8(math.Round(max(0, opacity) * math.MaxUint8))})
	draw.DrawMask(faded, faded.Bounds(), img, img.Bounds().Min, mask, image.Point{}, draw.Src)
	return faded
}
