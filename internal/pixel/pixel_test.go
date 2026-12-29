package pixel

import (
	"bytes"
	"encoding/base64"
	"image/color"
	"image/png"
	"regexp"
	"strings"
	"testing"
)

func TestAnswer(t *testing.T) {
	for name, tc := range map[string]struct {
		input        string
		shows, known bool
	}{
		"nothing yet":              {"", false, false},
		"a key first":              {"x", false, false},
		"images":                   {"\x1b_Gi=4000000;OK\x1b\\\x1b[?62;22c", true, true},
		"only the attributes":      {"\x1b[?62;22c", false, true},
		"an error":                 {"\x1b_Gi=4000000;EINVAL:x\x1b\\\x1b[?62c", false, true},
		"half of the attributes":   {"\x1b[?62;", false, false},
		"the answer after a c key": {"c\x1b[?6", false, false},
	} {
		t.Run(name, func(t *testing.T) {
			if shows, known := Answer([]byte(tc.input)); shows != tc.shows || known != tc.known {
				t.Errorf("Answer = %v, %v, want %v, %v", shows, known, tc.shows, tc.known)
			}
		})
	}
}

func TestUploadSendsThePictureInChunks(t *testing.T) {
	c := NewCanvas(300, 200)
	for i := range 40 { // enough edges for more than one chunk
		c.Border(Circle(float64(7*i), float64(5*i), 60), 1, Hex("#8be9fd", 200))
	}
	var s Screen
	if err := s.Upload(7, c.Image()); err != nil {
		t.Fatal(err)
	}
	var data strings.Builder
	parts := regexp.MustCompile("\x1b_G([^;]*);([^\x1b]*)\x1b\\\\").
		FindAllStringSubmatch(s.String(), -1)
	if len(parts) < 2 || !strings.HasPrefix(parts[0][1], "a=t,f=100,i=7,") {
		t.Fatalf("Upload sent %d parts: %.80q", len(parts), s.String())
	}
	for i, p := range parts {
		if last := i == len(parts)-1; strings.HasSuffix(p[1], "m=0") != last || len(p[2]) > 4096 {
			t.Errorf("part %d of %d has the keys %q and %d bytes", i+1, len(parts), p[1], len(p[2]))
		}
		data.WriteString(p[2])
	}
	raw, err := base64.StdEncoding.DecodeString(data.String())
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if size := img.Bounds().Size(); size.X != 300 || size.Y != 200 {
		t.Errorf("the parts make a picture of %v, want 300 by 200", size)
	}
}

func TestPlaceSplitsAPixelIntoCellAndRest(t *testing.T) {
	s := Screen{Cell: Cell{W: 17, H: 36}}
	s.Place(3, 1, 35.4, 72, 2)
	want := "\x1b[3;3H\x1b_Ga=p,i=3,p=1,X=1,Y=0,z=2,C=1,q=2\x1b\\"
	if s.String() != want {
		t.Errorf("Place wrote %q, want %q", s.String(), want)
	}
}

func TestBorderLeavesTheInsideOut(t *testing.T) {
	c := NewCanvas(40, 40)
	c.Border(Box{W: 40, H: 40, Radius: 10}, 4, Hex("#ff0000", 255))
	at := func(x, y int) color.NRGBA {
		return color.NRGBAModel.Convert(c.Image().At(x, y)).(color.NRGBA)
	}
	if got := at(20, 2); got.R != 255 || got.A != 255 {
		t.Errorf("the edge is %v, want red", got)
	}
	if got := at(20, 20); got.A != 0 {
		t.Errorf("the inside is %v, want nothing", got)
	}
	if got := at(0, 0); got.A != 0 {
		t.Errorf("the corner is %v, want nothing", got)
	}
}

func TestFit(t *testing.T) {
	face, err := Regular(20)
	if err != nil {
		t.Fatal(err)
	}
	const text = "chore: move Go to the néw version"
	full := Width(face, text)
	if got := Fit(face, text, full); got != text {
		t.Errorf("Fit = %q where the text fits", got)
	}
	for width := 0.0; width < full; width += 7 {
		got := Fit(face, text, width)
		if Width(face, got) > width ||
			got != "" && !strings.HasPrefix(text, strings.TrimSuffix(got, "…")) {
			t.Errorf("Fit to %g = %q, which is %g wide", width, got, Width(face, got))
		}
	}
}
