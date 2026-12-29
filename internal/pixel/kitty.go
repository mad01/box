package pixel

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"math"
)

const (
	// maxChunk is the most image data one kitty escape sequence may carry.
	maxChunk = 4096
	// queryID is the id of the image Query asks about, which none is sent with.
	queryID = 4_000_000
)

// Query asks a terminal whether it shows images, and then for its device
// attributes. Every terminal answers the second, so an answer to that with
// none to the first before it means no.
const Query = "\x1b_Gi=4000000,s=1,v=1,a=q,t=d,f=24;AAAA\x1b\\\x1b[c"

// Answer reads the answer to Query out of what a terminal sent so far. known
// is false while it is not all there.
func Answer(input []byte) (shows, known bool) {
	if bytes.Contains(input, fmt.Appendf(nil, "\x1b_Gi=%d;OK", queryID)) {
		return true, true
	}
	i := bytes.Index(input, []byte("\x1b[?"))
	return false, i >= 0 && bytes.IndexByte(input[i:], 'c') > 0
}

// Cell is the size of a terminal cell in pixels.
type Cell struct{ W, H float64 }

// Screen collects the escape sequences that put images on a terminal. An image
// has an id above 0, and can be in several places at a time, each with a
// number above 0 of its own.
type Screen struct {
	bytes.Buffer
	Cell Cell
}

// Upload sends an image. One sent before with the same id goes, from every
// place it was in.
func (s *Screen) Upload(id int, img image.Image) error {
	var encoded bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&encoded, img); err != nil {
		return fmt.Errorf("pixel: encode an image: %w", err)
	}
	data := base64.StdEncoding.EncodeToString(encoded.Bytes())
	keys := fmt.Sprintf("a=t,f=100,i=%d,q=2,", id)
	for {
		chunk := data[:min(maxChunk, len(data))]
		data = data[len(chunk):]
		more := 0
		if data != "" {
			more = 1
		}
		fmt.Fprintf(s, "\x1b_G%sm=%d;%s\x1b\\", keys, more, chunk)
		if more == 0 {
			return nil
		}
		keys = "q=2,"
	}
}

// Place shows an image with its top left corner at a pixel. In the same place
// number it moves there. One with a higher layer covers one with a lower, and
// one below 0 is behind the text.
func (s *Screen) Place(id, place int, x, y float64, layer int) {
	s.place(id, place, x, y, layer, "")
}

func (s *Screen) place(id, place int, x, y float64, layer int, part string) {
	px, py := max(0, int(math.Round(x))), max(0, int(math.Round(y)))
	cw, ch := int(s.Cell.W), int(s.Cell.H)
	fmt.Fprintf(s, "\x1b[%d;%dH\x1b_Ga=p,i=%d,p=%d,%sX=%d,Y=%d,z=%d,C=1,q=2\x1b\\",
		py/ch+1, px/cw+1, id, place, part, px%cw, py%ch, layer)
}

// Unplace takes an image out of one place. The terminal keeps it.
func (s *Screen) Unplace(id, place int) {
	fmt.Fprintf(s, "\x1b_Ga=d,d=i,i=%d,p=%d,q=2\x1b\\", id, place)
}

// Remove takes an image off the screen and out of the terminal's memory.
func (s *Screen) Remove(id int) { fmt.Fprintf(s, "\x1b_Ga=d,d=I,i=%d,q=2\x1b\\", id) }

// RemoveAll removes every image.
func (s *Screen) RemoveAll() { s.WriteString("\x1b_Ga=d,d=A,q=2\x1b\\") }

// Rows is a part of an image as wide as the image: Height pixels from From on.
type Rows struct{ From, Height float64 }

// PlaceRows shows a part of an image, as Place shows all of it.
func (s *Screen) PlaceRows(id, place int, x, y float64, part Rows, layer int) {
	s.place(id, place, x, y, layer, fmt.Sprintf("y=%d,h=%d,",
		int(math.Round(part.From)), max(1, int(math.Round(part.Height)))))
}
