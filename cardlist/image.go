package cardlist

import (
	"image"
	"reflect"

	"github.com/mad01/box/internal/picture"
)

// Place is a box of cells on the screen. Row and Column are its top left cell,
// counted from 0, and Rows and Columns its size.
type Place struct{ Row, Column, Rows, Columns int }

// Image returns a picture of the parent's own, such as a logo or a face, for its
// Pictures to return next to those of its lists. It is on the screen for as long
// as they return it. Images are told apart by id, so no two on the screen have the
// same one. The id of a card is never in the way.
//
// The image is made smaller to fit the place, keeps its shape, and lies in the top
// left corner. It is never made larger: a parent that wants that hands over a
// larger image. One of more than a million pixels is made smaller than that
// first, so a huge one cannot hold up the program.
//
// What is transparent in img stays so, and shows the background of the terminal,
// dark or light, and the text there. So the parent leaves those cells blank in
// its View. The image never covers a cell outside of its place. It is cut at the
// top and the bottom of the screen, and with its first column off the screen it
// does not show.
//
// img goes to the terminal once, and again only when img or the size of its place
// is another one, or when the terminal lost its images. So a parent decodes a PNG
// once and keeps the result. It never draws on an img it returned here: a changed
// image is a new one. Whether img is another one is what == says. An img of a type
// that == cannot compare, such as a struct with a slice in it, is another one each
// time, so it goes to the terminal for every frame. A pointer to it does not, and
// the pixel images of the standard library, such as *image.NRGBA, are pointers.
//
// A nil img shows nothing, and neither does a nil pointer in it.
//
// A terminal that shows no images gets nothing for it. SetPen of Pictured says
// which it is, so that the parent can have text there.
func Image(id string, img image.Image, place Place) Picture {
	if isNil(img) {
		return Picture{}
	}
	return Picture{picture.Picture{
		ID:     "image/" + id, // that of a card starts with a pointer, see Model.Pictures
		Image:  img,
		Column: place.Column,
		Top:    float64(place.Row),
		To:     float64(place.Row + place.Rows),
		Look:   picture.Look{Columns: place.Columns, Rows: float64(place.Rows)},
	}}
}

// isNil reports whether img is nil or holds a nil pointer, as an image a parent
// has not loaded does when its field has the type of the image.
func isNil(img image.Image) bool {
	if img == nil {
		return true
	}
	v := reflect.ValueOf(img)
	return v.Kind() == reflect.Pointer && v.IsNil()
}
