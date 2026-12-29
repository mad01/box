package pixel

import "testing"

func TestSchemeIn(t *testing.T) {
	for _, c := range []struct {
		name, input string
		want        Scheme
		ok          bool
	}{
		{"nothing", "", Dark, false},
		{"a key", "r", Dark, false},
		{"dark", "\x1b[?997;1n", Dark, true},
		{"light, then the answer to Query", "\x1b[?997;2n\x1b_Gi=4000000;OK\x1b\\", Light, true},
		{"the last one counts", "\x1b[?997;2n\x1b[?997;1n", Dark, true},
	} {
		if got, ok := SchemeIn([]byte(c.input)); got != c.want || ok != c.ok {
			t.Errorf("%s: SchemeIn = %v, %v, want %v, %v", c.name, got, ok, c.want, c.ok)
		}
	}
}

func TestDarken(t *testing.T) {
	const ground = "#e6dfcd"
	for _, hex := range []string{"#8be9fd", "#f1c26b", "#50fa7b", "#ffffff", "#6b7394"} {
		if got := Darken(hex, ground); Contrast(got, ground) < readable {
			t.Errorf("Darken(%s) = %s, with a contrast of %.1f", hex, got, Contrast(got, ground))
		}
	}
	if got := Darken("#2b2a27", ground); got != "#2b2a27" {
		t.Errorf("a color that reads well became %s", got)
	}
}
