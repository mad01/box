package picture

import (
	"image"
	"math"
	"reflect"

	"golang.org/x/image/draw"

	"github.com/mad01/box/internal/pixel"
)

// maxPixels is the most pixels of an image that are scaled and sent. The program
// draws nothing else for that long: about a tenth of a second when an image this
// large is all noise, and a few milliseconds for a logo.
const maxPixels = 1_000_000

// draw returns what p shows on a terminal with cells of the size given.
func (p Picture) draw(cell pixel.Cell) image.Image {
	if p.Image == nil {
		return p.Pen.Draw(p.Look)
	}
	img := p.Image
	if size := img.Bounds().Size(); size.X*size.Y > maxPixels {
		// How long this one takes goes by the size it makes, not by that of img.
		img = scaled(img, fit(size, size), draw.ApproxBiLinear)
	}
	return scaled(img, p.imageSize(cell), draw.CatmullRom)
}

// height returns the rows p takes, before it is cut.
func (p Picture) height(cell pixel.Cell) float64 {
	if p.Image == nil {
		return p.Rows
	}
	return float64(p.imageSize(cell).Y) / cell.H
}

// imageSize returns the size in pixels that p.Image is drawn in.
func (p Picture) imageSize(cell pixel.Cell) image.Point {
	box := image.Pt(int(float64(p.Columns)*cell.W), int(p.Rows*cell.H))
	return fit(p.Image.Bounds().Size(), box)
}

// fit returns the largest size of the shape of img that is in box, no larger than
// img, and at most maxPixels. An img too thin for that shape is a pixel wide or
// high. The size is zero when one of the two is empty.
func fit(img, box image.Point) image.Point {
	if min(img.X, img.Y, box.X, box.Y) <= 0 {
		return image.Point{}
	}
	w, h := float64(img.X), float64(img.Y)
	scale := min(1, float64(box.X)/w, float64(box.Y)/h, math.Sqrt(maxPixels/(w*h)))
	const rounding = 1e-6 // a side as long as that of the box is not a pixel short
	side := func(length float64) int {
		// With less than a pixel made one, the other side alone can be over the limit.
		return min(maxPixels, max(1, int(length*scale+rounding)))
	}
	return image.Pt(side(w), side(h))
}

// scaled returns img in another size. What is transparent in it stays so.
func scaled(img image.Image, size image.Point, by draw.Scaler) image.Image {
	to := image.NewRGBA(image.Rectangle{Max: size})
	by.Scale(to, to.Bounds(), img, img.Bounds(), draw.Src, nil)
	return to
}

// sameImage reports whether a and b are one image. It does not look at their
// pixels, which would take too long to do for every frame. Two of a type that Go
// cannot compare count as different.
func sameImage(a, b image.Image) bool {
	if a == nil || b == nil {
		return a == b
	}
	return reflect.ValueOf(a).Comparable() && reflect.ValueOf(b).Comparable() && a == b
}
