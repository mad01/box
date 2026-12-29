package pixel

import (
	"testing"

	"golang.org/x/image/font/sfnt"
)

func TestSignsAreInTheFont(t *testing.T) {
	f, err := regular()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range inFont.Replace("✖✗✘✔✓⚠▲•…") {
		if i, err := f.GlyphIndex(new(sfnt.Buffer), r); err != nil || i == 0 {
			t.Errorf("the font has no %c", r)
		}
	}
}
